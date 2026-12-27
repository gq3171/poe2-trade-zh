package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var htmlTagRE = regexp.MustCompile("<[^>]*>")

func stripHTML(s string) string {
	return strings.TrimSpace(html.UnescapeString(htmlTagRE.ReplaceAllString(s, "")))
}

func (r *Researcher) doGet(ctx context.Context, client *http.Client, rawURL string, headers map[string]string, maxBytes int64) (int, string, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, "", nil, err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", nil, err
	}
	defer resp.Body.Close()
	if maxBytes <= 0 {
		maxBytes = 2 << 20
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return resp.StatusCode, resp.Header.Get("Content-Type"), nil, err
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
}

// doGetTier1 tries direct first, and if unreachable/blocked and a proxy is configured, retries via ProxyClient.
func (r *Researcher) doGetTier1(ctx context.Context, rawURL string, headers map[string]string, maxBytes int64) (int, string, []byte, error) {
	status, ct, body, err := r.doGet(ctx, r.directHTTP(), rawURL, headers, maxBytes)
	if err == nil && status >= 200 && status < 300 && !strings.Contains(strings.ToLower(ct), "text/html") {
		return status, ct, body, nil
	}
	if (r.HasProxy || CachedSystemProxy() != nil) && r.ProxyClient != nil && r.ProxyClient != r.DirectClient {
		return r.doGet(ctx, r.proxyHTTP(), rawURL, headers, maxBytes)
	}
	return status, ct, body, err
}

// --- Tier 1a: poe2scout ---

type scoutDailyResp struct {
	DailyStats []struct {
		Time    string  `json:"Time"`
		Open    float64 `json:"Open"`
		High    float64 `json:"High"`
		Low     float64 `json:"Low"`
		Close   float64 `json:"Close"`
		Average float64 `json:"Average"`
		Volume  int     `json:"Volume"`
	} `json:"DailyStats"`
}

func (r *Researcher) getScoutItems(ctx context.Context, league string) ([]scoutItem, error) {
	key := strings.ToLower(league)
	r.mu.Lock()
	if r.scoutCache != nil {
		if ce, ok := r.scoutCache[key]; ok && time.Since(ce.fetchedAt) < OverviewCacheTTL {
			items := ce.items
			r.mu.Unlock()
			return items, nil
		}
	}
	r.mu.Unlock()

	base := strings.TrimRight(r.Poe2ScoutBaseURL, "/")
	u := fmt.Sprintf("%s/poe2/Leagues/%s/Items", base, url.PathEscape(league))
	status, ct, body, err := r.doGetTier1(ctx, u, map[string]string{"Accept": "application/json"}, 4<<20)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK || strings.Contains(strings.ToLower(ct), "text/html") {
		return nil, fmt.Errorf("poe2scout items HTTP %d", status)
	}
	var items []scoutItem
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, err
	}
	r.mu.Lock()
	if r.scoutCache == nil {
		r.scoutCache = map[string]scoutCacheEntry{}
	}
	r.scoutCache[key] = scoutCacheEntry{fetchedAt: time.Now(), items: items}
	r.mu.Unlock()
	return items, nil
}

func (r *Researcher) queryPoe2Scout(ctx context.Context, req Request) (*PriceTrend, error) {
	items, err := r.getScoutItems(ctx, req.League)
	if err != nil {
		return nil, err
	}
	target := strings.ToLower(firstNonEmpty(req.ItemNameEN, req.BaseType))
	if target == "" {
		return nil, errors.New("no english name")
	}
	var matched *scoutItem
	for i := range items {
		it := &items[i]
		if strings.EqualFold(it.Name, target) || strings.EqualFold(it.Text, target) {
			matched = it
			break
		}
	}
	// Only fall back to substring matching when an explicit item name was given (>= 4 chars),
	// and pick the shortest unambiguous candidate to avoid cross-item mismatches.
	if matched == nil && strings.TrimSpace(req.ItemNameEN) != "" && len(target) >= 4 {
		var best *scoutItem
		bestLen := 1 << 30
		matchCount := 0
		for i := range items {
			it := &items[i]
			lnName := strings.ToLower(it.Name)
			lnText := strings.ToLower(it.Text)
			if strings.Contains(lnName, target) || strings.Contains(lnText, target) {
				matchCount++
				candLen := len(lnName)
				if candLen == 0 || (len(lnText) > 0 && len(lnText) < candLen) {
					candLen = len(lnText)
				}
				if best == nil || candLen < bestLen {
					best = it
					bestLen = candLen
				}
			}
		}
		if best != nil && matchCount <= 3 {
			matched = best
		}
	}
	if matched == nil {
		return nil, errors.New("item not found")
	}

	base := strings.TrimRight(r.Poe2ScoutBaseURL, "/")
	u := fmt.Sprintf("%s/poe2/Leagues/%s/Items/%d/DailyStatsHistory?dayCount=8", base, url.PathEscape(req.League), matched.ItemID)
	status, ct, body, err := r.doGetTier1(ctx, u, map[string]string{"Accept": "application/json"}, 1<<20)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK || strings.Contains(strings.ToLower(ct), "text/html") {
		return nil, fmt.Errorf("poe2scout history HTTP %d", status)
	}
	var daily scoutDailyResp
	if err := json.Unmarshal(body, &daily); err != nil {
		return nil, err
	}
	if len(daily.DailyStats) < 2 {
		return &PriceTrend{
			Source: "poe2scout",
			Unit:   "exalted",
			After:  matched.CurrentPrice,
		}, nil
	}

	// DailyStats may be oldest-first or newest-first; sort chronologically by Time string (YYYY-MM-DD).
	stats := daily.DailyStats
	if stats[0].Time > stats[len(stats)-1].Time {
		for i, j := 0, len(stats)-1; i < j; i, j = i+1, j-1 {
			stats[i], stats[j] = stats[j], stats[i]
		}
	}

	priceOf := func(idx int) float64 {
		if stats[idx].Close > 0 {
			return stats[idx].Close
		}
		if stats[idx].Average > 0 {
			return stats[idx].Average
		}
		return stats[idx].Open
	}

	before := priceOf(0)
	after := priceOf(len(stats) - 1)
	if matched.CurrentPrice > 0 && after == 0 {
		after = matched.CurrentPrice
	}
	var changePct float64
	if before > 0 && after > 0 {
		changePct = math.Round(((after-before)/before)*1000) / 10
	}

	// Compute recent 2d average vs earlier days average for jump ratio.
	var recentSum, olderSum float64
	recentN, olderN := 0, 0
	split := len(stats) - 2
	if split < 1 {
		split = 1
	}
	for i := 0; i < len(stats); i++ {
		p := priceOf(i)
		if p <= 0 {
			continue
		}
		if i < split {
			olderSum += p
			olderN++
		} else {
			recentSum += p
			recentN++
		}
	}
	var jumpRatio float64
	if olderN > 0 && recentN > 0 {
		olderAvg := olderSum / float64(olderN)
		recentAvg := recentSum / float64(recentN)
		if olderAvg > 0 {
			jumpRatio = math.Round((recentAvg/olderAvg)*100) / 100
		}
	}

	// Detect spike start date (first day >= 1.5x before).
	spikeStart := ""
	if before > 0 {
		for i := 1; i < len(stats); i++ {
			if priceOf(i) >= before*1.5 {
				spikeStart = stats[i].Time
				break
			}
		}
	}

	isSpiking := changePct >= SpikeChange7dMin || jumpRatio >= SpikeJumpRatioMin
	return &PriceTrend{
		Source:       "poe2scout",
		Unit:         "exalted",
		Before:       math.Round(before*10) / 10,
		After:        math.Round(after*10) / 10,
		Change7dPct:  changePct,
		JumpRatio:    jumpRatio,
		SpikeStart:   spikeStart,
		VolumeBefore: stats[0].Volume,
		VolumeAfter:  stats[len(stats)-1].Volume,
		IsSpiking:    isSpiking,
	}, nil
}

// --- Tier 1b: poe.ninja ---

type ninjaStashResp struct {
	Lines []struct {
		Name         string  `json:"name"`
		BaseType     string  `json:"baseType"`
		PrimaryValue float64 `json:"primaryValue"`
		SparkLine    struct {
			TotalChange float64    `json:"totalChange"`
			Data        []*float64 `json:"data"`
		} `json:"sparkLine"`
	} `json:"lines"`
}

type ninjaExchangeResp struct {
	Items []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"items"`
	Lines []struct {
		ID           string  `json:"id"`
		PrimaryValue float64 `json:"primaryValue"`
		Sparkline    struct {
			TotalChange float64    `json:"totalChange"`
			Data        []*float64 `json:"data"`
		} `json:"sparkline"`
	} `json:"lines"`
}

func (r *Researcher) getNinjaItems(ctx context.Context, league string) ([]ninjaItem, error) {
	key := strings.ToLower(league)
	r.mu.Lock()
	if r.ninjaCache != nil {
		if ce, ok := r.ninjaCache[key]; ok && time.Since(ce.fetchedAt) < OverviewCacheTTL {
			items := ce.items
			r.mu.Unlock()
			return items, nil
		}
	}
	r.mu.Unlock()

	base := strings.TrimRight(r.PoeNinjaBaseURL, "/")
	stashTypes := []string{"UniqueArmours", "UniqueWeapons", "UniqueAccessories", "UniqueJewels", "UniqueFlasks"}
	exchTypes := []string{"Currency", "Essences"}

	var (
		out     []ninjaItem
		mu      sync.Mutex
		wg      sync.WaitGroup
		okCount int
	)
	totalReqs := len(stashTypes) + len(exchTypes)

	for _, t := range stashTypes {
		t := t
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			u := fmt.Sprintf("%s/poe2/api/economy/stash/current/item/overview?league=%s&type=%s", base, url.QueryEscape(league), url.QueryEscape(t))
			status, ct, body, err := r.doGetTier1(ctx, u, map[string]string{"Accept": "application/json"}, 4<<20)
			if err != nil || status != http.StatusOK || strings.Contains(strings.ToLower(ct), "text/html") {
				return
			}
			var parsed ninjaStashResp
			if json.Unmarshal(body, &parsed) != nil {
				return
			}
			var local []ninjaItem
			for _, ln := range parsed.Lines {
				var pts []float64
				for _, p := range ln.SparkLine.Data {
					if p != nil {
						pts = append(pts, *p)
					}
				}
				local = append(local, ninjaItem{
					Name:         ln.Name,
					BaseType:     ln.BaseType,
					PrimaryValue: ln.PrimaryValue,
					Change7dPct:  ln.SparkLine.TotalChange,
					SparkData:    pts,
				})
			}
			mu.Lock()
			okCount++
			out = append(out, local...)
			mu.Unlock()
		}()
	}

	for _, t := range exchTypes {
		t := t
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			u := fmt.Sprintf("%s/poe2/api/economy/exchange/current/overview?league=%s&type=%s", base, url.QueryEscape(league), url.QueryEscape(t))
			status, ct, body, err := r.doGetTier1(ctx, u, map[string]string{"Accept": "application/json"}, 2<<20)
			if err != nil || status != http.StatusOK || strings.Contains(strings.ToLower(ct), "text/html") {
				return
			}
			var parsed ninjaExchangeResp
			if json.Unmarshal(body, &parsed) != nil {
				return
			}
			names := map[string]string{}
			for _, it := range parsed.Items {
				names[it.ID] = it.Name
			}
			var local []ninjaItem
			for _, ln := range parsed.Lines {
				nm := names[ln.ID]
				if nm == "" {
					continue
				}
				var pts []float64
				for _, p := range ln.Sparkline.Data {
					if p != nil {
						pts = append(pts, *p)
					}
				}
				local = append(local, ninjaItem{
					Name:         nm,
					PrimaryValue: ln.PrimaryValue,
					Change7dPct:  ln.Sparkline.TotalChange,
					SparkData:    pts,
				})
			}
			mu.Lock()
			okCount++
			out = append(out, local...)
			mu.Unlock()
		}()
	}

	wg.Wait()

	if okCount == 0 {
		return nil, errors.New("poe.ninja unavailable")
	}

	// Only cache complete snapshots so partial failures don't poison the cache for 10 minutes.
	if okCount == totalReqs {
		r.mu.Lock()
		if r.ninjaCache == nil {
			r.ninjaCache = map[string]ninjaCacheEntry{}
		}
		r.ninjaCache[key] = ninjaCacheEntry{fetchedAt: time.Now(), items: out}
		r.mu.Unlock()
	}
	return out, nil
}

func (r *Researcher) queryPoeNinja(ctx context.Context, req Request) (*PriceTrend, error) {
	items, err := r.getNinjaItems(ctx, req.League)
	if err != nil {
		return nil, err
	}
	target := strings.ToLower(firstNonEmpty(req.ItemNameEN, req.BaseType))
	if target == "" {
		return nil, errors.New("no english name")
	}
	var matched *ninjaItem
	for i := range items {
		if strings.EqualFold(items[i].Name, target) {
			if req.BaseType != "" && items[i].BaseType != "" && !strings.EqualFold(items[i].BaseType, req.BaseType) {
				if matched == nil {
					matched = &items[i]
				}
				continue
			}
			matched = &items[i]
			break
		}
	}
	if matched == nil {
		return nil, errors.New("item not found")
	}
	isSpiking := matched.Change7dPct >= SpikeChange7dMin
	return &PriceTrend{
		Source:      "poe.ninja",
		Unit:        "divine",
		After:       math.Round(matched.PrimaryValue*100) / 100,
		Change7dPct: math.Round(matched.Change7dPct*10) / 10,
		IsSpiking:   isSpiking,
	}, nil
}

// --- Keyword relevance helpers ---

func itemKeywords(req Request) []string {
	var kws []string
	add := func(s string) {
		s = strings.TrimSpace(strings.ToLower(s))
		if len([]rune(s)) >= 2 {
			kws = append(kws, s)
		}
	}
	add(req.ItemNameCN)
	add(req.ItemNameTW)
	add(req.ItemNameEN)
	if len(kws) == 0 {
		add(req.BaseType)
	}
	return kws
}

func containsAnyKeyword(text string, kws []string) bool {
	low := strings.ToLower(text)
	for _, kw := range kws {
		if kw != "" && strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

var bdWordRe = regexp.MustCompile(`(?i)(^|[^a-z0-9])bd([^a-z0-9]|$)`)

func containsPoE2Context(text string) bool {
	low := strings.ToLower(text)
	for _, marker := range []string{"poe2", "poe 2", "path of exile 2", "流放之路2", "流放之路 2", "流亡黯道2", "流亡黯道 2", "流放2", "build", "流派", "攻略"} {
		if strings.Contains(low, marker) {
			return true
		}
	}
	return bdWordRe.MatchString(low)
}

// --- Tier 2a: Bilibili (Mainland direct) ---

type biliResp struct {
	Code int `json:"code"`
	Data struct {
		Result []struct {
			BVID        string `json:"bvid"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Tag         string `json:"tag"`
			Author      string `json:"author"`
			Pubdate     int64  `json:"pubdate"`
			Play        int    `json:"play"`
			ArcURL      string `json:"arcurl"`
		} `json:"result"`
	} `json:"data"`
}

func (r *Researcher) queryBilibili(ctx context.Context, req Request, cnQuery string) ([]Evidence, error) {
	base := strings.TrimRight(r.BilibiliBaseURL, "/")
	kw := "流放之路2 " + cnQuery
	u := fmt.Sprintf("%s/x/web-interface/search/type?search_type=video&keyword=%s&order=pubdate", base, url.QueryEscape(kw))
	status, ct, body, err := r.doGet(ctx, r.directHTTP(), u, map[string]string{
		"Referer": "https://www.bilibili.com/",
		"Accept":  "application/json",
	}, 2<<20)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK || strings.Contains(strings.ToLower(ct), "text/html") {
		return nil, fmt.Errorf("bilibili HTTP %d", status)
	}
	var parsed biliResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if parsed.Code != 0 {
		return nil, fmt.Errorf("bilibili code %d", parsed.Code)
	}

	kws := itemKeywords(req)
	var out []Evidence
	for _, v := range parsed.Data.Result {
		title := stripHTML(v.Title)
		haystack := title + " " + stripHTML(v.Description) + " " + v.Tag
		if !containsAnyKeyword(haystack, kws) {
			continue
		}
		link := strings.TrimSpace(v.ArcURL)
		if link == "" && v.BVID != "" {
			link = "https://www.bilibili.com/video/" + v.BVID
		}
		if strings.HasPrefix(link, "http://") {
			link = "https://" + strings.TrimPrefix(link, "http://")
		}
		dateStr := ""
		if v.Pubdate > 0 {
			dateStr = time.Unix(v.Pubdate, 0).Format("2006-01-02")
		}
		out = append(out, Evidence{
			Source: "bilibili",
			Title:  title,
			URL:    link,
			Date:   dateStr,
			Author: v.Author,
			Views:  v.Play,
		})
		if len(out) >= 4 {
			break
		}
	}
	return out, nil
}

// --- Tier 2b: caimogu.cc (Mainland direct) ---

type caimoguResp struct {
	Status int `json:"status"`
	Data   struct {
		List []struct {
			ID         int    `json:"id"`
			Title      string `json:"title"`
			Content    string `json:"content"`
			CreateTime string `json:"create_time"`
			CircleName string `json:"circle_name"`
			ViewNumber int    `json:"view_number"`
			UserName   string `json:"user_name"`
		} `json:"list"`
	} `json:"data"`
}

func (r *Researcher) queryCaimogu(ctx context.Context, req Request, cnQuery string) ([]Evidence, error) {
	base := strings.TrimRight(r.CaimoguBaseURL, "/")
	// Leave sort= empty (default) because sort=newly/hot ignores keyword!
	u := fmt.Sprintf("%s/search/act/list?type=post&kw=%s&area=&sort=&page=1", base, url.QueryEscape(cnQuery))
	headers := map[string]string{
		"Accept":  "application/json",
		"Referer": "https://www.caimogu.cc/",
	}

	status, ct, body, err := r.doGet(ctx, r.directHTTP(), u, headers, 2<<20)
	if err != nil {
		return nil, err
	}
	// Retry once if HTTP 200 with empty body (known caimogu quirk).
	if status == http.StatusOK && len(bytes.TrimSpace(body)) == 0 {
		delay := r.CaimoguRetryDelay
		if delay <= 0 {
			delay = 1200 * time.Millisecond
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		status, ct, body, err = r.doGet(ctx, r.directHTTP(), u, headers, 2<<20)
		if err != nil {
			return nil, err
		}
	}
	if status != http.StatusOK || len(bytes.TrimSpace(body)) == 0 || strings.Contains(strings.ToLower(ct), "text/html") {
		return nil, fmt.Errorf("caimogu HTTP %d (len=%d)", status, len(body))
	}

	var parsed caimoguResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	kws := itemKeywords(req)
	var out []Evidence
	for _, p := range parsed.Data.List {
		title := stripHTML(p.Title)
		content := stripHTML(p.Content)
		haystack := title + " " + content
		if !containsAnyKeyword(haystack, kws) {
			continue
		}
		if p.CircleName != "" && !strings.Contains(p.CircleName, "流放之路2") && !containsPoE2Context(haystack) {
			continue
		}
		dateStr := p.CreateTime
		if len(dateStr) >= 10 {
			dateStr = dateStr[:10]
		}
		out = append(out, Evidence{
			Source: "caimogu",
			Title:  title,
			URL:    fmt.Sprintf("https://www.caimogu.cc/post/%d.html", p.ID),
			Date:   dateStr,
			Author: p.UserName,
			Views:  p.ViewNumber,
		})
		if len(out) >= 3 {
			break
		}
	}
	return out, nil
}

// --- Tier 2c: Bing RSS (Mainland direct) ---

type bingRSSDoc struct {
	Channel struct {
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			Description string `xml:"description"`
			PubDate     string `xml:"pubDate"`
		} `xml:"item"`
	} `xml:"channel"`
}

func (r *Researcher) queryBingRSS(ctx context.Context, req Request) ([]Evidence, error) {
	base := strings.TrimRight(r.BingBaseURL, "/")
	q := firstNonEmpty(req.ItemNameCN, req.ItemNameTW, req.ItemNameEN) + " 流放之路2 流派"
	if req.ItemNameCN == "" && req.ItemNameTW == "" && req.ItemNameEN != "" {
		q = req.ItemNameEN + " PoE 2 build"
	}
	u := fmt.Sprintf("%s/search?q=%s&format=rss", base, url.QueryEscape(q))
	status, _, body, err := r.doGet(ctx, r.directHTTP(), u, map[string]string{
		"Accept": "application/rss+xml, application/xml, text/xml",
	}, 2<<20)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("bing RSS HTTP %d", status)
	}
	var doc bingRSSDoc
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, err
	}

	kws := itemKeywords(req)
	var out []Evidence
	for _, it := range doc.Channel.Items {
		title := stripHTML(it.Title)
		desc := stripHTML(it.Description)
		haystack := title + " " + desc
		// Strict relevance filter: MUST contain item name AND PoE2/build context.
		if !containsAnyKeyword(haystack, kws) || !containsPoE2Context(haystack) {
			continue
		}
		out = append(out, Evidence{
			Source: "bing",
			Title:  title,
			URL:    strings.TrimSpace(it.Link),
		})
		if len(out) >= 3 {
			break
		}
	}
	return out, nil
}

// --- Tier 3: YouTube search HTML (Proxy-optional overseas source) ---

func (r *Researcher) queryYouTube(ctx context.Context, req Request) ([]Evidence, error) {
	base := strings.TrimRight(r.YouTubeBaseURL, "/")
	q := "poe2 " + req.ItemNameEN + " build"
	u := fmt.Sprintf("%s/results?search_query=%s", base, url.QueryEscape(q))
	status, _, body, err := r.doGet(ctx, r.proxyHTTP(), u, map[string]string{
		"Accept":          "text/html,application/xhtml+xml",
		"Accept-Language": "en-US,en;q=0.9",
	}, 3<<20)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("youtube HTTP %d", status)
	}

	rawJSON, ok := extractYTInitialData(body)
	if !ok {
		return nil, errors.New("ytInitialData not found")
	}
	var root any
	if err := json.Unmarshal(rawJSON, &root); err != nil {
		return nil, err
	}

	kws := itemKeywords(req)
	var found []Evidence
	walkYTNode(root, &found, kws)
	if len(found) > 3 {
		found = found[:3]
	}
	return found, nil
}

func extractYTInitialData(body []byte) ([]byte, bool) {
	markers := [][]byte{
		[]byte("var ytInitialData = "),
		[]byte(`window["ytInitialData"] = `),
	}
	for _, m := range markers {
		idx := bytes.Index(body, m)
		if idx < 0 {
			continue
		}
		start := idx + len(m)
		for start < len(body) && body[start] != '{' {
			start++
		}
		if start >= len(body) {
			continue
		}
		depth := 0
		inStr := false
		escaped := false
		for i := start; i < len(body); i++ {
			b := body[i]
			if inStr {
				if escaped {
					escaped = false
				} else if b == '\\' {
					escaped = true
				} else if b == '"' {
					inStr = false
				}
				continue
			}
			switch b {
			case '"':
				inStr = true
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					return body[start : i+1], true
				}
			}
		}
	}
	return nil, false
}

func walkYTNode(node any, out *[]Evidence, kws []string) {
	if len(*out) >= 6 {
		return
	}
	switch v := node.(type) {
	case map[string]any:
		if vr, ok := v["videoRenderer"].(map[string]any); ok {
			title := extractYTText(vr["title"])
			videoID, _ := vr["videoId"].(string)
			if title != "" && videoID != "" && containsAnyKeyword(title, kws) && containsPoE2Context(title) {
				*out = append(*out, Evidence{
					Source: "youtube",
					Title:  title,
					URL:    "https://www.youtube.com/watch?v=" + videoID,
					Date:   extractYTText(vr["publishedTimeText"]),
					Author: extractYTText(vr["ownerText"]),
				})
			}
			return
		}
		for _, child := range v {
			walkYTNode(child, out, kws)
		}
	case []any:
		for _, child := range v {
			walkYTNode(child, out, kws)
		}
	}
}

func extractYTText(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	if s, ok := m["simpleText"].(string); ok {
		return strings.TrimSpace(s)
	}
	if runs, ok := m["runs"].([]any); ok {
		var b strings.Builder
		for _, r := range runs {
			if rm, ok := r.(map[string]any); ok {
				if t, ok := rm["text"].(string); ok {
					b.WriteString(t)
				}
			}
		}
		return strings.TrimSpace(b.String())
	}
	return ""
}
