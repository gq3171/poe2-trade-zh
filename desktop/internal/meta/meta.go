package meta

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	DefaultUserAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	OverviewCacheTTL   = 10 * time.Minute
	ResultCacheTTL     = 6 * time.Hour
	PerSourceTimeout   = 3500 * time.Millisecond
	TotalSearchTimeout = 5 * time.Second
	SpikeChange7dMin   = 60.0 // >= +60% 7-day change triggers spike
	SpikeJumpRatioMin  = 2.0  // >= 2.0x recent 2d/older ratio triggers spike
)

// Request describes an item to investigate for a meta/price spike.
type Request struct {
	ItemNameEN string `json:"item_name_en"`
	ItemNameCN string `json:"item_name_cn,omitempty"`
	ItemNameTW string `json:"item_name_tw,omitempty"`
	BaseType   string `json:"base_type,omitempty"`
	League     string `json:"league"`
	Reason     string `json:"reason,omitempty"`
}

// PriceTrend summarizes Tier 1 price-spike confirmation from poe2scout / poe.ninja.
type PriceTrend struct {
	Source       string  `json:"source"`
	Unit         string  `json:"unit"`
	Before       float64 `json:"before,omitempty"`
	After        float64 `json:"after,omitempty"`
	Change7dPct  float64 `json:"change7dPct"`
	JumpRatio    float64 `json:"jumpRatio,omitempty"`
	SpikeStart   string  `json:"spikeStart,omitempty"`
	VolumeBefore int     `json:"volumeBefore,omitempty"`
	VolumeAfter  int     `json:"volumeAfter,omitempty"`
	IsSpiking    bool    `json:"isSpiking"`
}

// Evidence is a single community post or build video corroborating a meta shift.
type Evidence struct {
	Source string `json:"source"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Date   string `json:"date,omitempty"`
	Author string `json:"author,omitempty"`
	Views  int    `json:"views,omitempty"`
}

// SourceStatus records per-source telemetry so failures are non-fatal and transparent.
type SourceStatus struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Ms     int64  `json:"ms"`
	Reason string `json:"reason,omitempty"`
}

// Result is returned to the AI Agent by the research_meta_spike tool.
type Result struct {
	Item      string         `json:"item"`
	IsSpiking bool           `json:"isSpiking"`
	Price     *PriceTrend    `json:"price,omitempty"`
	Evidence  []Evidence     `json:"evidence,omitempty"`
	Sources   []SourceStatus `json:"sources,omitempty"`
	Hint      string         `json:"hint,omitempty"`
}

type ninjaCacheEntry struct {
	fetchedAt time.Time
	items     []ninjaItem
}

type ninjaItem struct {
	Name         string
	BaseType     string
	PrimaryValue float64
	Change7dPct  float64
	SparkData    []float64
}

type scoutItem struct {
	ItemID        int     `json:"ItemId"`
	Name          string  `json:"Name"`
	Type          string  `json:"Type"`
	Text          string  `json:"Text"`
	CategoryApiID string  `json:"CategoryApiId"`
	CurrentPrice  float64 `json:"CurrentPrice"`
}

type scoutCacheEntry struct {
	fetchedAt time.Time
	items     []scoutItem
}

type resultCacheEntry struct {
	fetchedAt time.Time
	result    *Result
}

// Researcher executes the 3-tier mainland-China-friendly meta-spike lookup.
type Researcher struct {
	DirectClient *http.Client
	ProxyClient  *http.Client
	HasProxy     bool

	PoeNinjaBaseURL  string
	Poe2ScoutBaseURL string
	BilibiliBaseURL  string
	CaimoguBaseURL   string
	BingBaseURL      string
	YouTubeBaseURL   string

	PerSourceTimeout   time.Duration
	TotalSearchTimeout time.Duration
	CaimoguRetryDelay  time.Duration

	mu          sync.Mutex
	ninjaCache  map[string]ninjaCacheEntry
	scoutCache  map[string]scoutCacheEntry
	resultCache map[string]resultCacheEntry
}

// NewResearcher creates a Researcher with automatic Windows/env proxy detection.
func NewResearcher() *Researcher {
	proxyURL := DetectSystemProxy()
	directTransport := &http.Transport{
		Proxy:               nil,
		MaxIdleConns:        16,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 4 * time.Second,
	}
	var proxyFunc func(*http.Request) (*url.URL, error)
	if proxyURL != nil {
		proxyFunc = http.ProxyURL(proxyURL)
	} else {
		proxyFunc = http.ProxyFromEnvironment
	}
	proxyTransport := &http.Transport{
		Proxy:               proxyFunc,
		MaxIdleConns:        16,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 4 * time.Second,
	}

	return &Researcher{
		DirectClient:       &http.Client{Transport: directTransport, Timeout: 6 * time.Second},
		ProxyClient:        &http.Client{Transport: proxyTransport, Timeout: 6 * time.Second},
		HasProxy:           proxyURL != nil,
		PoeNinjaBaseURL:    "https://poe.ninja",
		Poe2ScoutBaseURL:   "https://api.poe2scout.com",
		BilibiliBaseURL:    "https://api.bilibili.com",
		CaimoguBaseURL:     "https://www.caimogu.cc",
		BingBaseURL:        "https://www.bing.com",
		YouTubeBaseURL:     "https://www.youtube.com",
		PerSourceTimeout:   PerSourceTimeout,
		TotalSearchTimeout: TotalSearchTimeout,
		CaimoguRetryDelay:  1200 * time.Millisecond,
		ninjaCache:         map[string]ninjaCacheEntry{},
		scoutCache:         map[string]scoutCacheEntry{},
		resultCache:        map[string]resultCacheEntry{},
	}
}

func (r *Researcher) perSourceTimeout() time.Duration {
	if r.PerSourceTimeout > 0 {
		return r.PerSourceTimeout
	}
	return PerSourceTimeout
}

func (r *Researcher) totalTimeout() time.Duration {
	if r.TotalSearchTimeout > 0 {
		return r.TotalSearchTimeout
	}
	return TotalSearchTimeout
}

func (r *Researcher) directHTTP() *http.Client {
	if r.DirectClient != nil {
		return r.DirectClient
	}
	return http.DefaultClient
}

func (r *Researcher) proxyHTTP() *http.Client {
	if r.ProxyClient != nil {
		return r.ProxyClient
	}
	return r.directHTTP()
}

// ResearchMetaSpike runs Tier 1 (poe2scout + poe.ninja), Tier 2 (Bilibili, caimogu, Bing RSS),
// and Tier 3 (YouTube, proxy-optional) concurrently within a tight timeout budget.
func (r *Researcher) ResearchMetaSpike(ctx context.Context, req Request) (*Result, error) {
	req.ItemNameEN = strings.TrimSpace(req.ItemNameEN)
	req.ItemNameCN = strings.TrimSpace(req.ItemNameCN)
	req.ItemNameTW = strings.TrimSpace(req.ItemNameTW)
	req.BaseType = strings.TrimSpace(req.BaseType)
	req.League = strings.TrimSpace(req.League)
	if req.League == "" {
		req.League = "Conquerors of Wraeclast"
	}

	displayName := firstNonEmpty(req.ItemNameEN, req.ItemNameTW, req.ItemNameCN, req.BaseType)
	if displayName == "" {
		return &Result{
			Hint: "缺少物品名稱，無法執行異動溯源。",
		}, nil
	}

	cacheKey := strings.ToLower(fmt.Sprintf("%s|%s|%s|%s", req.League, req.ItemNameEN, req.ItemNameCN, req.ItemNameTW))
	r.mu.Lock()
	if r.resultCache != nil {
		if ce, ok := r.resultCache[cacheKey]; ok && time.Since(ce.fetchedAt) < ResultCacheTTL && ce.result != nil {
			cp := *ce.result
			r.mu.Unlock()
			return &cp, nil
		}
	}
	r.mu.Unlock()

	runCtx, cancel := context.WithTimeout(ctx, r.totalTimeout())
	defer cancel()

	var (
		wg         sync.WaitGroup
		mu         sync.Mutex
		scoutTrend *PriceTrend
		ninjaTrend *PriceTrend
		evidence   []Evidence
		sources    []SourceStatus
	)

	addStatus := func(st SourceStatus) {
		mu.Lock()
		sources = append(sources, st)
		mu.Unlock()
	}
	addEvidence := func(evs []Evidence) {
		if len(evs) == 0 {
			return
		}
		mu.Lock()
		evidence = append(evidence, evs...)
		mu.Unlock()
	}

	// Tier 1a: poe2scout
	if req.ItemNameEN != "" || req.BaseType != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			sctx, scancel := context.WithTimeout(runCtx, r.perSourceTimeout())
			defer scancel()
			trend, err := r.queryPoe2Scout(sctx, req)
			st := SourceStatus{Name: "poe2scout", Ms: time.Since(t0).Milliseconds()}
			if err != nil {
				st.Reason = err.Error()
			} else {
				st.OK = true
				mu.Lock()
				scoutTrend = trend
				mu.Unlock()
			}
			addStatus(st)
		}()
	}

	// Tier 1b: poe.ninja
	if req.ItemNameEN != "" || req.BaseType != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			sctx, scancel := context.WithTimeout(runCtx, r.perSourceTimeout())
			defer scancel()
			trend, err := r.queryPoeNinja(sctx, req)
			st := SourceStatus{Name: "poe.ninja", Ms: time.Since(t0).Milliseconds()}
			if err != nil {
				st.Reason = err.Error()
			} else {
				st.OK = true
				mu.Lock()
				ninjaTrend = trend
				mu.Unlock()
			}
			addStatus(st)
		}()
	}

	cnQuery := firstNonEmpty(req.ItemNameCN, req.ItemNameTW, req.ItemNameEN)

	// Tier 2a: Bilibili (Mainland direct)
	if cnQuery != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			sctx, scancel := context.WithTimeout(runCtx, r.perSourceTimeout())
			defer scancel()
			evs, err := r.queryBilibili(sctx, req, cnQuery)
			st := SourceStatus{Name: "bilibili", Ms: time.Since(t0).Milliseconds()}
			if err != nil {
				st.Reason = err.Error()
			} else {
				st.OK = true
				addEvidence(evs)
			}
			addStatus(st)
		}()
	}

	// Tier 2b: caimogu (Mainland direct)
	if cnQuery != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			sctx, scancel := context.WithTimeout(runCtx, r.perSourceTimeout())
			defer scancel()
			evs, err := r.queryCaimogu(sctx, req, cnQuery)
			st := SourceStatus{Name: "caimogu", Ms: time.Since(t0).Milliseconds()}
			if err != nil {
				st.Reason = err.Error()
			} else {
				st.OK = true
				addEvidence(evs)
			}
			addStatus(st)
		}()
	}

	// Tier 2c: Bing RSS (Mainland direct)
	if cnQuery != "" || req.ItemNameEN != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			sctx, scancel := context.WithTimeout(runCtx, r.perSourceTimeout())
			defer scancel()
			evs, err := r.queryBingRSS(sctx, req)
			st := SourceStatus{Name: "bing", Ms: time.Since(t0).Milliseconds()}
			if err != nil {
				st.Reason = err.Error()
			} else {
				st.OK = true
				addEvidence(evs)
			}
			addStatus(st)
		}()
	}

	// Tier 3: YouTube (Proxy-optional overseas source; silently degrades on timeout/block)
	if req.ItemNameEN != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			sctx, scancel := context.WithTimeout(runCtx, r.perSourceTimeout())
			defer scancel()
			evs, err := r.queryYouTube(sctx, req)
			st := SourceStatus{Name: "youtube", Ms: time.Since(t0).Milliseconds()}
			if err != nil {
				st.Reason = "skipped/unreachable: " + err.Error()
			} else {
				st.OK = true
				addEvidence(evs)
			}
			addStatus(st)
		}()
	}

	wg.Wait()

	var bestPrice *PriceTrend
	if scoutTrend != nil && (scoutTrend.Change7dPct != 0 || scoutTrend.After > 0) {
		bestPrice = scoutTrend
		if ninjaTrend != nil && ninjaTrend.IsSpiking && !scoutTrend.IsSpiking {
			bestPrice = ninjaTrend
		}
	} else if ninjaTrend != nil {
		bestPrice = ninjaTrend
	}

	isSpiking := bestPrice != nil && bestPrice.IsSpiking
	evidence = dedupeEvidence(evidence, 8)

	hint := "以上僅為真實檢索到的價格走勢與近期影片／貼文標題；請據此推斷是哪個流派或改動帶動，並判斷「趁熱快出」（剛發影片情緒暴漲）或「剛需可掛耐心價」（穩健剛需）。若無相關證據，請誠實寫「原因不明」，禁止編造流派。"
	if len(evidence) == 0 && bestPrice == nil {
		hint = "未檢索到該物品的近期漲幅或相關流派討論，請勿編造漲價原因。"
	}

	res := &Result{
		Item:      displayName,
		IsSpiking: isSpiking,
		Price:     bestPrice,
		Evidence:  evidence,
		Sources:   sources,
		Hint:      hint,
	}

	anyOK := false
	for _, s := range sources {
		if s.OK {
			anyOK = true
			break
		}
	}
	if anyOK {
		r.storeResultCache(cacheKey, res)
	}

	return res, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func dedupeEvidence(in []Evidence, limit int) []Evidence {
	seen := make(map[string]bool, len(in))
	out := make([]Evidence, 0, len(in))
	for _, e := range in {
		key := strings.ToLower(strings.TrimSpace(e.URL))
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(e.Title))
		}
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
		if len(out) >= limit {
			break
		}
	}
	return out
}

const maxResultCacheEntries = 200

func (r *Researcher) storeResultCache(key string, res *Result) {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.resultCache == nil {
		r.resultCache = map[string]resultCacheEntry{}
	}
	// Evict expired entries first.
	for k, v := range r.resultCache {
		if now.Sub(v.fetchedAt) >= ResultCacheTTL {
			delete(r.resultCache, k)
		}
	}
	r.resultCache[key] = resultCacheEntry{fetchedAt: now, result: res}
	// Cap total entries by evicting oldest.
	for len(r.resultCache) > maxResultCacheEntries {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range r.resultCache {
			if oldestKey == "" || v.fetchedAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.fetchedAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(r.resultCache, oldestKey)
	}
}
