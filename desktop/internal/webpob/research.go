package webpob

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"poe2-price-checker/internal/version"
)

const (
	researchFetchTimeout = 8 * time.Second
	researchMaxBody      = 2 << 20
	researchMaxHits      = 8
	researchMaxPages     = 3
	researchExcerptRunes = 2800
)

var (
	researchMinGap = 800 * time.Millisecond

	researchMu        sync.Mutex
	researchLastFetch time.Time
	researchLiveFetch = httpResearchFetch

	reHTMLScript = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	reHTMLStyle  = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	reHTMLTag    = regexp.MustCompile(`(?is)<[^>]+>`)
	reHTMLSpace  = regexp.MustCompile(`\s+`)
)

type ResearchFinding struct {
	Query       string `json:"query"`
	QueryKey    string `json:"queryKey"`
	Finding     string `json:"finding,omitempty"`
	Source      string `json:"source,omitempty"`
	URL         string `json:"url,omitempty"`
	Excerpt     string `json:"excerpt,omitempty"`
	ExcerptHash string `json:"excerptHash,omitempty"`
	KeptAt      string `json:"keptAt,omitempty"`
	ReuseCount  int    `json:"reuseCount,omitempty"`
}

type ResearchStore struct {
	mu    sync.Mutex
	path  string
	items map[string]ResearchFinding
}

var (
	researchStoreMu sync.Mutex
	activeResearch  *ResearchStore
	researchOnce    sync.Once
)

func defaultResearchPath() string {
	if v := strings.TrimSpace(os.Getenv("POE2_WEBPOB_RESEARCH")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("POE2_CONFIG_DIR")); v != "" {
		return filepath.Join(v, "webpob-agent-research.json")
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "PoE2PriceChecker", "webpob-agent-research.json")
}

func OpenResearchStore(path string) *ResearchStore {
	s := &ResearchStore{path: path, items: map[string]ResearchFinding{}}
	s.load()
	return s
}

func (s *ResearchStore) load() {
	if s == nil || strings.TrimSpace(s.path) == "" {
		return
	}
	b, err := os.ReadFile(s.path)
	if err != nil || len(b) == 0 {
		return
	}
	var list []ResearchFinding
	if json.Unmarshal(b, &list) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range list {
		key := strings.TrimSpace(f.QueryKey)
		if key == "" {
			key = researchQueryKey(f.Query)
		}
		if key == "" {
			continue
		}
		f.QueryKey = key
		s.items[key] = f
	}
}

func (s *ResearchStore) persist() {
	if s == nil || strings.TrimSpace(s.path) == "" {
		return
	}
	s.mu.Lock()
	list := make([]ResearchFinding, 0, len(s.items))
	for _, f := range s.items {
		list = append(list, f)
	}
	path := s.path
	s.mu.Unlock()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "webpob-agent-research-*.tmp")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmpName)
		return
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(path)
		if err := os.Rename(tmpName, path); err != nil {
			_ = os.Remove(tmpName)
		}
	}
}

func (s *ResearchStore) lookup(key string) (ResearchFinding, bool) {
	if s == nil || key == "" {
		return ResearchFinding{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.items[key]
	return f, ok
}

func (s *ResearchStore) remember(f ResearchFinding) {
	if s == nil {
		return
	}
	key := strings.TrimSpace(f.QueryKey)
	if key == "" {
		key = researchQueryKey(f.Query)
	}
	if key == "" {
		return
	}
	f.QueryKey = key
	if strings.TrimSpace(f.KeptAt) == "" {
		f.KeptAt = time.Now().UTC().Format(time.RFC3339)
	}
	s.mu.Lock()
	if prev, ok := s.items[key]; ok {
		f.ReuseCount = prev.ReuseCount
	}
	s.items[key] = f
	s.mu.Unlock()
	s.persist()
}

func (s *ResearchStore) bumpReuse(key string) {
	if s == nil || key == "" {
		return
	}
	s.mu.Lock()
	f, ok := s.items[key]
	if ok {
		f.ReuseCount++
		s.items[key] = f
	}
	s.mu.Unlock()
	if ok {
		s.persist()
	}
}

func (s *ResearchStore) list() []ResearchFinding {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ResearchFinding, 0, len(s.items))
	for _, f := range s.items {
		out = append(out, f)
	}
	return out
}

func currentResearchStore() *ResearchStore {
	researchStoreMu.Lock()
	defer researchStoreMu.Unlock()
	if activeResearch != nil {
		return activeResearch
	}
	researchOnce.Do(func() {})
	activeResearch = OpenResearchStore(defaultResearchPath())
	return activeResearch
}

func UseResearchStore(s *ResearchStore) *ResearchStore {
	researchStoreMu.Lock()
	prev := activeResearch
	activeResearch = s
	researchStoreMu.Unlock()
	return prev
}

func ResetResearchStore(path string) *ResearchStore {
	s := OpenResearchStore(path)
	UseResearchStore(s)
	return s
}

func researchQueryKey(q string) string {
	q = strings.ToLower(strings.TrimSpace(tradify(q)))
	q = strings.Join(strings.Fields(q), " ")
	return q
}

func researchURLForbidden(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return true
	}
	if u.Scheme != "https" {
		return true
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "poe2db.tw", "www.poe2db.tw", "poe2wiki.net", "www.poe2wiki.net":
		return false
	default:
		return true
	}
}

func httpResearchFetch(ctx context.Context, rawURL string) (int, []byte, error) {
	if researchURLForbidden(rawURL) {
		return 0, nil, fmt.Errorf("refused non-public reference URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("User-Agent", "ExileAppraiser/"+version.AppVersion+" (+https://github.com/gq3171/poe2-trade-zh)")
	client := &http.Client{
		Timeout: researchFetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if researchURLForbidden(req.URL.String()) {
				return fmt.Errorf("redirect to disallowed host refused")
			}
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, researchMaxBody))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

func htmlToVisibleText(raw []byte) string {
	s := string(raw)
	s = reHTMLScript.ReplaceAllString(s, " ")
	s = reHTMLStyle.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "<br>", "\n")
	s = strings.ReplaceAll(s, "<br/>", "\n")
	s = strings.ReplaceAll(s, "<br />", "\n")
	s = reHTMLTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = reHTMLSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func clipExcerpt(s string, query string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if q := strings.TrimSpace(query); q != "" {
		low := strings.ToLower(s)
		at := strings.Index(low, strings.ToLower(q))
		if at < 0 {
			for _, tok := range strings.Fields(q) {
				if len([]rune(tok)) < 2 {
					continue
				}
				at = strings.Index(low, strings.ToLower(tok))
				if at >= 0 {
					break
				}
			}
		}
		if at >= 0 {
			start := at - 280
			if start < 0 {
				start = 0
			}
			end := at + researchExcerptRunes
			if end > len(runes) {
				end = len(runes)
			}
			if start > 0 {
				// at is byte index; fall back to prefix clip
				if start < len(s) {
					s = s[start:]
					runes = []rune(s)
				}
			}
			if len(runes) > researchExcerptRunes {
				return strings.TrimSpace(string(runes[:researchExcerptRunes])) + "…"
			}
			return strings.TrimSpace(string(runes))
		}
	}
	if len(runes) > researchExcerptRunes {
		return strings.TrimSpace(string(runes[:researchExcerptRunes])) + "…"
	}
	return s
}

func excerptHash(s string) string {
	sum := sha1.Sum([]byte(strings.Join(strings.Fields(strings.ToLower(s)), " ")))
	return hex.EncodeToString(sum[:8])
}

func wikiSlug(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "_")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func researchCandidateURLs(query string, hits []map[string]any) []string {
	var slugs []string
	seen := map[string]bool{}
	add := func(s string) {
		s = wikiSlug(s)
		if s == "" || seen[strings.ToLower(s)] {
			return
		}
		seen[strings.ToLower(s)] = true
		slugs = append(slugs, s)
	}
	add(query)
	for _, h := range hits {
		add(asString(h["en"]))
		add(asString(h["zhTw"]))
	}
	if len(slugs) > 4 {
		slugs = slugs[:4]
	}
	var urls []string
	urlSeen := map[string]bool{}
	push := func(u string) {
		if u == "" || urlSeen[u] || researchURLForbidden(u) {
			return
		}
		urlSeen[u] = true
		urls = append(urls, u)
	}
	for _, slug := range slugs {
		push("https://poe2db.tw/us/" + slug)
		push("https://poe2db.tw/tw/" + slug)
		push("https://www.poe2wiki.net/wiki/" + slug)
	}
	return urls
}

func searchEmbeddedResearch(query string) []map[string]any {
	ensureGemCatalog()
	ensureContentCatalog()
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	type scored struct {
		row   map[string]any
		score int
	}
	var hit []scored
	seen := map[string]bool{}
	consider := func(g *GemInfo, scoreBonus int) {
		if g == nil {
			return
		}
		key := g.Kind + "|" + g.ID + "|" + g.En
		if seen[key] {
			return
		}
		blob := strings.ToLower(strings.Join([]string{g.En, g.ZhTw, g.Zh, g.ID, g.Desc, g.DescZhTw, strings.Join(g.StatLines, " ")}, "\n"))
		if !researchBlobMatches(blob, q) {
			return
		}
		seen[key] = true
		score := scoreBonus
		if strings.EqualFold(g.En, query) || g.ZhTw == query || strings.EqualFold(g.ID, query) {
			score += 50
		} else if strings.Contains(strings.ToLower(g.En), q) || strings.Contains(g.ZhTw, query) {
			score += 20
		}
		row := map[string]any{
			"source":   "embedded",
			"kind":     g.Kind,
			"id":       g.ID,
			"en":       g.En,
			"zhTw":     scrubForbidden(g.ZhTw),
			"desc":     scrubForbidden(g.Desc),
			"descZhTw": scrubForbidden(g.DescZhTw),
		}
		if len(g.StatLines) > 0 {
			row["statLines"] = append([]string(nil), g.StatLines...)
		}
		if g.NodeID != 0 {
			row["nodeId"] = g.NodeID
		}
		if strings.TrimSpace(g.Base) != "" {
			row["base"] = g.Base
		}
		hit = append(hit, scored{row: row, score: score})
	}
	for _, g := range allGems() {
		consider(g, 8)
	}
	for _, g := range allUniques() {
		consider(g, 6)
	}
	for _, g := range allPassives() {
		consider(g, 5)
	}
	for _, g := range allAscendancies() {
		consider(g, 7)
	}
	for i := 0; i < len(hit); i++ {
		for j := i + 1; j < len(hit); j++ {
			if hit[j].score > hit[i].score {
				hit[i], hit[j] = hit[j], hit[i]
			}
		}
	}
	limit := researchMaxHits
	if len(hit) < limit {
		limit = len(hit)
	}
	out := make([]map[string]any, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, hit[i].row)
	}
	return out
}

func researchBlobMatches(blob, q string) bool {
	if strings.Contains(blob, q) {
		return true
	}
	n := 0
	hit := 0
	for _, tok := range strings.Fields(q) {
		if len([]rune(tok)) < 2 {
			continue
		}
		n++
		if strings.Contains(blob, strings.ToLower(tok)) {
			hit++
		}
	}
	return n > 0 && hit*2 >= n
}

func embeddedSettles(query string, hits []map[string]any) bool {
	if len(hits) == 0 {
		return false
	}
	if researchLooksLikeQuestion(query) {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(query))
	for _, h := range hits {
		en := strings.ToLower(asString(h["en"]))
		tw := asString(h["zhTw"])
		id := strings.ToLower(asString(h["id"]))
		if en == q || tw == query || id == q || strings.Contains(en, q) || strings.Contains(tw, query) {
			if len(asString(h["desc"]))+len(asString(h["descZhTw"])) >= 40 {
				return true
			}
		}
	}
	return false
}

func researchLooksLikeQuestion(q string) bool {
	q = strings.TrimSpace(q)
	if q == "" {
		return false
	}
	low := strings.ToLower(q)
	return strings.ContainsAny(q, "？?") ||
		strings.Contains(q, "怎麼") || strings.Contains(q, "如何") ||
		strings.Contains(q, "規則") || strings.Contains(q, "懲罰") ||
		strings.Contains(q, "觸發") || strings.Contains(q, "差") ||
		strings.Contains(low, "how ") || strings.Contains(low, "why ") ||
		strings.Contains(low, "penalty") || strings.Contains(low, "trigger") ||
		strings.Contains(low, "chance")
}

func fetchPublicResearch(ctx context.Context, query string, hits []map[string]any, extraURL string) []map[string]any {
	urls := researchCandidateURLs(query, hits)
	if extra := strings.TrimSpace(extraURL); extra != "" {
		if researchURLForbidden(extra) {
			urls = append([]string{}, urls...)
		} else {
			urls = append([]string{extra}, urls...)
		}
	}
	var pages []map[string]any
	for _, rawURL := range urls {
		if len(pages) >= researchMaxPages {
			break
		}
		researchMu.Lock()
		wait := researchMinGap - time.Since(researchLastFetch)
		researchMu.Unlock()
		if wait > 0 {
			select {
			case <-ctx.Done():
				return pages
			case <-time.After(wait):
			}
		}
		researchMu.Lock()
		researchLastFetch = time.Now()
		fn := researchLiveFetch
		researchMu.Unlock()
		status, body, err := fn(ctx, rawURL)
		if err != nil || status < 200 || status >= 300 || len(body) == 0 {
			continue
		}
		text := htmlToVisibleText(body)
		if len([]rune(text)) < 40 {
			continue
		}
		excerpt := clipExcerpt(text, query)
		pages = append(pages, map[string]any{
			"source":  "public",
			"url":     rawURL,
			"excerpt": excerpt,
			"status":  status,
		})
	}
	return pages
}

func (s *MCPSession) toolResearch(args map[string]any) map[string]any {
	if args == nil {
		args = map[string]any{}
	}
	query := strings.TrimSpace(firstArg(args, "query", "q", "topic"))
	keep := asBool(args["keep"])
	finding := strings.TrimSpace(firstArg(args, "finding", "note", "summary"))
	extraURL := strings.TrimSpace(firstArg(args, "url", "page"))
	forceFetch := asBool(args["fetch"])
	store := currentResearchStore()
	key := researchQueryKey(query)

	out := map[string]any{
		"ok":        true,
		"operation": OpInspect,
		"note":      "webpob_research 不會改配裝、也不阻擋寫入。拿不準就查；查證後可 keep=true 連來源一起留下。若新查原文和記憶對不上，以新查為準，不要死記。",
	}
	if query == "" {
		var remembered []map[string]any
		for _, f := range store.list() {
			remembered = append(remembered, map[string]any{
				"query":   f.Query,
				"finding": f.Finding,
				"source":  f.Source,
				"url":     f.URL,
				"keptAt":  f.KeptAt,
			})
		}
		out["remembered"] = remembered
		out["hint"] = "請傳 query 查一條拿不準的規則。這不是寫入阻擋。"
		return out
	}
	out["query"] = query

	embedded := searchEmbeddedResearch(query)
	if len(embedded) > 0 {
		out["embedded"] = embedded
	}
	settled := embeddedSettles(query, embedded)
	out["settled"] = settled

	var pages []map[string]any
	needFetch := forceFetch || !settled
	if extraURL != "" {
		if researchURLForbidden(extraURL) {
			out["urlRefused"] = extraURL
			out["urlError"] = "只允許 poe2db.tw 與 poe2wiki.net 的公開頁，不抓其他網域。"
		} else {
			needFetch = true
		}
	}
	if needFetch {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		pages = fetchPublicResearch(ctx, query, embedded, extraURL)
		cancel()
		if len(pages) > 0 {
			out["public"] = pages
		} else if forceFetch || extraURL != "" {
			out["public"] = []map[string]any{}
			out["publicNote"] = "公開頁沒有抓到可用原文。請改 query 或換 poe2db／poe2wiki 網址，不要憑記憶猜。"
		}
	}

	freshExcerpt := researchCombinedExcerpt(embedded, pages)
	freshHash := excerptHash(freshExcerpt)
	out["excerptHash"] = freshHash

	if prev, ok := store.lookup(key); ok {
		out["rememberedFinding"] = map[string]any{
			"query":   prev.Query,
			"finding": prev.Finding,
			"source":  prev.Source,
			"url":     prev.URL,
			"excerpt": prev.Excerpt,
			"keptAt":  prev.KeptAt,
		}
		if prev.ExcerptHash != "" && freshHash != "" && prev.ExcerptHash != freshHash {
			out["conflict"] = true
			out["hint"] = "先前留下的說法與這次查到的原文不一致。不要死記舊結論，以這次 embedded／public 原文為準；若確認新說法，再 keep=true 覆寫。"
		} else {
			out["reused"] = true
			store.bumpReuse(key)
		}
	}

	if keep {
		src := "embedded"
		srcURL := ""
		if len(pages) > 0 {
			src = "public"
			srcURL = asString(pages[0]["url"])
		} else if extraURL != "" && !researchURLForbidden(extraURL) {
			srcURL = extraURL
			src = "public"
		}
		excerpt := freshExcerpt
		if finding == "" {
			finding = clipExcerpt(excerpt, query)
		}
		store.remember(ResearchFinding{
			Query:       query,
			QueryKey:    key,
			Finding:     finding,
			Source:      src,
			URL:         srcURL,
			Excerpt:     excerpt,
			ExcerptHash: freshHash,
		})
		out["kept"] = true
		out["finding"] = finding
		out["source"] = src
		if srcURL != "" {
			out["url"] = srcURL
		}
	}
	return out
}

func researchCombinedExcerpt(embedded, pages []map[string]any) string {
	var parts []string
	for _, h := range embedded {
		d := strings.TrimSpace(asString(h["descZhTw"]))
		if d == "" {
			d = strings.TrimSpace(asString(h["desc"]))
		}
		if d != "" {
			parts = append(parts, d)
		}
		if stats, ok := h["statLines"].([]string); ok {
			parts = append(parts, strings.Join(stats, " "))
		}
	}
	for _, p := range pages {
		if ex := strings.TrimSpace(asString(p["excerpt"])); ex != "" {
			parts = append(parts, ex)
		}
	}
	return clipExcerpt(strings.Join(parts, "\n"), "")
}
