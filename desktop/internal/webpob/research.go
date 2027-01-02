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
	"sort"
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

	reHTMLScript   = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	reHTMLStyle    = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	reHTMLTag      = regexp.MustCompile(`(?is)<[^>]+>`)
	reHTMLSpace    = regexp.MustCompile(`\s+`)
	reHTMLRowEnd   = regexp.MustCompile(`(?i)</tr>`)
	reHTMLCellEnd  = regexp.MustCompile(`(?i)</t[dh]>`)
	reHTMLHSpace   = regexp.MustCompile(`[^\S\n]+`)
	reHTMLNewlines = regexp.MustCompile(`[ \t]*\n[ \t]*`)
	rePatchVersion = regexp.MustCompile(`\b0\.\d+(\.\d+)?\b`)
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
	s = reHTMLRowEnd.ReplaceAllString(s, "\n")
	s = reHTMLCellEnd.ReplaceAllString(s, " | ")
	s = reHTMLTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = normalizeResearchDashes(s)
	s = reHTMLHSpace.ReplaceAllString(s, " ")
	s = reHTMLNewlines.ReplaceAllString(s, "\n")
	s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	return strings.TrimSpace(s)
}

func clipExcerpt(s string, query string) string {
	s = strings.TrimSpace(skipPatchNotesPreamble(s))
	if s == "" {
		return ""
	}
	if got := bestRuleExcerpt(s, query); got != "" {
		return got
	}
	s = skipUniqueDumpPreamble(s, query)
	runes := []rune(s)
	if len(runes) > researchExcerptRunes {
		return strings.TrimSpace(string(runes[:researchExcerptRunes])) + "…"
	}
	return s
}

func skipUniqueDumpPreamble(s, query string) string {
	s = strings.TrimSpace(s)
	if s == "" || !looksLikeUniqueItemDump(s) {
		return s
	}
	if i := indexShockRule(s); i >= 0 {
		return strings.TrimSpace(s[i:])
	}
	low := strings.ToLower(s)
	for _, m := range []string{
		"elemental resistance penalties",
		"point of progression",
	} {
		if i := strings.Index(low, m); i >= 0 {
			return strings.TrimSpace(s[i:])
		}
	}
	if researchLooksLikeShockQuery(query) {
		return ""
	}
	return s
}

func shortResearchFinding(excerpt string) string {
	ex := strings.TrimSpace(excerpt)
	if ex == "" {
		return ""
	}
	cut := ex
	for _, sep := range []string{"\n\n", "\n", ". "} {
		if i := strings.Index(ex, sep); i > 40 && i < 420 {
			cut = strings.TrimSpace(ex[:i+len(strings.TrimRight(sep, " "))])
			break
		}
	}
	r := []rune(cut)
	if len(r) > 420 {
		return strings.TrimSpace(string(r[:420])) + "…"
	}
	return cut
}

func windowAround(s string, at, n int) string {
	if at < 0 {
		at = 0
	}
	start := at - n
	if start < 0 {
		start = 0
	}
	end := at + n
	if end > len(s) {
		end = len(s)
	}
	return s[start:end]
}

func indexQueryInText(low, query string) int {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return -1
	}
	if at := strings.Index(low, q); at >= 0 {
		return at
	}
	best := -1
	for _, tok := range researchQueryTokens(query) {
		at := strings.Index(low, strings.ToLower(tok))
		if at >= 0 && (best < 0 || at < best) {
			best = at
		}
	}
	return best
}

func indexNonPatchQuery(s, query string) int {
	low := strings.ToLower(s)
	q := strings.ToLower(strings.TrimSpace(query))
	from := 0
	for from < len(s) {
		at := -1
		if q != "" {
			at = strings.Index(low[from:], q)
		}
		if at < 0 {
			at = indexQueryInText(low[from:], query)
		}
		if at < 0 {
			return -1
		}
		at += from
		if !looksLikePatchNote(windowAround(s, at, 160)) {
			return at
		}
		from = at + 1
	}
	return -1
}

func skipPatchNotesPreamble(s string) string {
	s = strings.TrimSpace(normalizeResearchDashes(s))
	if s == "" {
		return s
	}
	lines := strings.Split(s, "\n")
	li := 0
	for li < len(lines) && looksLikePatchNote(lines[li]) {
		li++
	}
	if li > 0 && li < len(lines) {
		s = strings.TrimSpace(strings.Join(lines[li:], "\n"))
	}
	parts := splitResearchSentences(s)
	start := 0
	for start < len(parts) && looksLikePatchNote(parts[start]) {
		start++
	}
	if start > 0 && start < len(parts) {
		return strings.TrimSpace(strings.Join(parts[start:], " "))
	}
	return s
}

func splitResearchSentences(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var out []string
	var buf strings.Builder
	flush := func() {
		piece := strings.TrimSpace(buf.String())
		buf.Reset()
		if piece != "" {
			out = append(out, piece)
		}
	}
	rs := []rune(s)
	for i, r := range rs {
		buf.WriteRune(r)
		if r == '。' {
			flush()
			continue
		}
		if r == '.' && (i+1 >= len(rs) || rs[i+1] == ' ' || rs[i+1] == '\n') {
			flush()
		}
	}
	flush()
	if len(out) == 0 {
		return []string{s}
	}
	return out
}

func looksLikePatchNote(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" {
		return false
	}
	if strings.Contains(s, "版本歷史") || strings.Contains(s, "版本历史") ||
		strings.Contains(s, "更新說明") || strings.Contains(s, "更新说明") ||
		strings.Contains(s, "熱修") || strings.Contains(s, "热修") {
		return true
	}
	if strings.Contains(low, "patch notes") || strings.Contains(low, "hotfix") {
		return true
	}
	ver := rePatchVersion.MatchString(low)
	if ver && (strings.HasPrefix(low, "0.") || len([]rune(low)) < 48) {
		return true
	}
	if strings.HasPrefix(low, "now ") || strings.Contains(low, " has been ") {
		return true
	}
	if ver && (strings.Contains(s, "現已") || strings.Contains(s, "現在改為") ||
		strings.Contains(s, "调整为") || strings.Contains(s, "調整為") ||
		strings.Contains(s, "改為") || strings.Contains(s, "改为")) {
		return true
	}
	return false
}

func excerptHash(s string) string {
	sum := sha1.Sum([]byte(strings.Join(strings.Fields(strings.ToLower(s)), " ")))
	return hex.EncodeToString(sum[:8])
}

func wikiSlug(s string) string {
	return researchWikiSlug(s)
}

func researchWikiSlug(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "_")
	var parts []string
	for _, p := range strings.Split(s, "_") {
		var b strings.Builder
		for _, r := range p {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
				b.WriteRune(r)
			}
		}
		p = b.String()
		if p == "" {
			continue
		}
		if isAllLowerASCII(p) || isAllUpperASCII(p) {
			p = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, "_")
}

func isAllLowerASCII(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			return false
		}
	}
	return true
}

func isAllUpperASCII(s string) bool {
	if s == "" {
		return false
	}
	has := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			return false
		}
		if c >= 'A' && c <= 'Z' {
			has = true
		}
	}
	return has
}

func researchStopWord(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "how", "does", "work", "the", "a", "an", "of", "to", "for", "with",
		"from", "and", "or", "is", "in", "on", "by", "what", "why", "when",
		"chapter":
		return true
	}
	switch strings.TrimSpace(s) {
	case "章節", "的", "如何", "怎麼", "規則", "什麼", "為何", "怎麽":
		return true
	}
	return false
}

func researchQueryTokens(query string) []string {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	var out []string
	var buf strings.Builder
	flush := func() {
		tok := strings.TrimSpace(buf.String())
		buf.Reset()
		if tok == "" || researchStopWord(tok) || len([]rune(tok)) < 2 {
			return
		}
		out = append(out, tok)
	}
	for _, r := range q {
		if unicode.IsSpace(r) || r == '_' || r == '-' || r == '/' {
			flush()
			continue
		}
		if unicode.In(r, unicode.Han) {
			flush()
			buf.WriteRune(r)
			continue
		}
		buf.WriteRune(r)
	}
	flush()
	if len(out) == 0 {
		for _, tok := range strings.Fields(q) {
			if !researchStopWord(tok) {
				out = append(out, tok)
			}
		}
	}
	return out
}

func researchEnglishSlugs(query string) []string {
	ensureGemCatalog()
	ensureContentCatalog()
	var slugs []string
	seen := map[string]bool{}
	add := func(s string) {
		s = researchWikiSlug(s)
		if s == "" || researchGenericStatSlug(s) {
			return
		}
		key := strings.ToLower(s)
		if seen[key] {
			return
		}
		seen[key] = true
		slugs = append(slugs, s)
	}
	q := strings.TrimSpace(query)
	if mostlyLatinQuery(q) {
		add(q)
		for _, w := range strings.Fields(q) {
			if researchStopWord(w) {
				continue
			}
			add(w)
		}
	}
	type named struct {
		en string
		n  int
		ex int
	}
	var hits []named
	consider := func(g *GemInfo) {
		if g == nil || strings.TrimSpace(g.En) == "" {
			return
		}
		if strings.EqualFold(g.En, q) || g.ZhTw == q || g.Zh == q || strings.EqualFold(g.ID, q) {
			add(g.En)
			return
		}
		zh := strings.TrimSpace(g.ZhTw)
		if zh == "" {
			zh = strings.TrimSpace(g.Zh)
		}
		if zh != "" && strings.Contains(q, zh) && len([]rune(zh)) >= 2 {
			hits = append(hits, named{en: g.En, n: len([]rune(zh)), ex: 1})
		} else if zh != "" && !mostlyLatinQuery(q) && len(strings.Fields(g.En)) <= 2 {
			if n := catalogAffixOverlap(q, zh); n >= 2 {
				hits = append(hits, named{en: g.En, n: n, ex: 0})
			}
		}
		if mostlyLatinQuery(q) && strings.Contains(strings.ToLower(q), strings.ToLower(g.En)) && len(strings.Fields(g.En)) <= 3 {
			hits = append(hits, named{en: g.En, n: len(g.En), ex: 0})
		}
	}
	for _, g := range allGems() {
		consider(g)
	}
	for _, g := range allUniques() {
		consider(g)
	}
	for _, g := range allPassives() {
		consider(g)
	}
	for _, g := range allAscendancies() {
		consider(g)
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].n != hits[j].n {
			return hits[i].n > hits[j].n
		}
		return len(hits[i].en) < len(hits[j].en)
	})
	for _, h := range hits {
		add(h.en)
	}
	slugs = expandMechanicSlugs(slugs)
	if researchLooksLikeQuestion(query) {
		sort.SliceStable(slugs, func(i, j int) bool {
			si, sj := strings.Count(slugs[i], "_"), strings.Count(slugs[j], "_")
			if si != sj {
				return si < sj
			}
			return len(slugs[i]) < len(slugs[j])
		})
	} else {
		sort.SliceStable(slugs, func(i, j int) bool {
			return len(slugs[i]) > len(slugs[j])
		})
	}
	if len(slugs) > 4 {
		slugs = slugs[:4]
	}
	return slugs
}

func expandMechanicSlugs(slugs []string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = researchWikiSlug(s)
		if s == "" || researchGenericStatSlug(s) {
			return
		}
		key := strings.ToLower(s)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, s)
	}
	for _, s := range slugs {
		add(s)
		parts := strings.Split(s, "_")
		if len(parts) < 2 {
			continue
		}
		last := parts[len(parts)-1]
		add(last)
		if strings.HasSuffix(last, "s") && len(last) > 4 {
			add(strings.TrimSuffix(last, "s"))
		}
	}
	return out
}

func catalogAffixOverlap(query, name string) int {
	nr := []rune(name)
	if len(nr) < 2 || len(nr) > 8 {
		return 0
	}
	best := 0
	limit := 4
	if len(nr) < limit {
		limit = len(nr)
	}
	for n := limit; n >= 2; n-- {
		head := string(nr[:n])
		tail := string(nr[len(nr)-n:])
		if strings.Contains(query, head) || strings.Contains(query, tail) {
			return n
		}
	}
	return best
}

func mostlyLatinQuery(q string) bool {
	letters := 0
	latin := 0
	for _, r := range q {
		if unicode.IsLetter(r) {
			letters++
			if r <= unicode.MaxASCII {
				latin++
			}
		}
	}
	return letters > 0 && latin*2 >= letters
}

func researchNameClose(query, en, tw string) bool {
	q := strings.TrimSpace(query)
	if q == "" {
		return false
	}
	if strings.EqualFold(en, q) || tw == q {
		return true
	}
	ql := strings.ToLower(q)
	el := strings.ToLower(strings.TrimSpace(en))
	if el != "" && (ql == el || strings.Contains(ql, el) || strings.Contains(el, ql)) && len(strings.Fields(el)) <= 4 {
		return true
	}
	if tw != "" && (strings.Contains(q, tw) || strings.Contains(tw, q)) && len([]rune(tw)) >= 2 {
		return true
	}
	return false
}

func researchCandidateURLs(query string, hits []map[string]any) []string {
	if researchLooksLikeAffixQuery(query) && findItemBaseInQuery(query) != nil {
		return nil
	}
	slugs := researchEnglishSlugs(query)
	if researchLooksLikePenaltyQuery(query) {
		slugs = []string{"Resistance", "Campaign"}
	}
	if researchLooksLikeShockQuery(query) && !researchLooksLikePenaltyQuery(query) {
		slugs = []string{"Shock", "Shock_Chance"}
	}
	seen := map[string]bool{}
	for _, s := range slugs {
		seen[strings.ToLower(s)] = true
	}
	addHit := func(s string) {
		s = researchWikiSlug(s)
		if s == "" || researchGenericStatSlug(s) || seen[strings.ToLower(s)] {
			return
		}
		seen[strings.ToLower(s)] = true
		slugs = append(slugs, s)
	}
	if !researchLooksLikePenaltyQuery(query) && !researchLooksLikeAffixQuery(query) && !researchLooksLikeShockQuery(query) {
		for _, h := range hits {
			if strings.EqualFold(asString(h["kind"]), "unique") && researchLooksLikeQuestion(query) {
				continue
			}
			en := asString(h["en"])
			tw := asString(h["zhTw"])
			if researchNameClose(query, en, tw) {
				addHit(en)
			}
		}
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
		push("https://www.poe2wiki.net/wiki/" + slug)
		push("https://poe2db.tw/us/" + slug)
		push("https://poe2db.tw/tw/" + slug)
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
	q := strings.TrimSpace(query)
	for _, h := range hits {
		kind := strings.ToLower(asString(h["kind"]))
		if kind == "passive" || kind == "support" || kind == "node" {
			continue
		}
		en := asString(h["en"])
		tw := asString(h["zhTw"])
		id := asString(h["id"])
		if !(strings.EqualFold(en, q) || tw == q || strings.EqualFold(id, q)) {
			continue
		}
		if len(asString(h["desc"]))+len(asString(h["descZhTw"])) >= 40 {
			return true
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
		strings.Contains(q, "機率") || strings.Contains(q, "抗性") ||
		strings.Contains(q, "感電") ||
		strings.Contains(low, "how ") || strings.Contains(low, "why ") ||
		strings.Contains(low, "penalty") || strings.Contains(low, "trigger") ||
		strings.Contains(low, "chance") || strings.Contains(low, "resistance")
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
	attempts := 0
	for _, rawURL := range urls {
		if attempts >= 8 {
			break
		}
		good := 0
		for _, p := range pages {
			if researchPageSatisfiesQuery(query, asString(p["excerpt"]), asInt(p["score"])) {
				good++
			}
		}
		if researchLooksLikePenaltyQuery(query) || researchLooksLikeShockQuery(query) {
			if good >= 1 {
				break
			}
		} else if good >= researchMaxPages {
			break
		}
		researchMu.Lock()
		wait := researchMinGap - time.Since(researchLastFetch)
		researchMu.Unlock()
		if wait > 0 {
			select {
			case <-ctx.Done():
				return rankedResearchPages(pages)
			case <-time.After(wait):
			}
		}
		researchMu.Lock()
		researchLastFetch = time.Now()
		fn := researchLiveFetch
		researchMu.Unlock()
		attempts++
		status, body, err := fn(ctx, rawURL)
		if err != nil || status < 200 || status >= 300 || len(body) == 0 {
			continue
		}
		text := htmlToVisibleText(body)
		if len([]rune(text)) < 40 {
			continue
		}
		excerpt := clipExcerpt(text, query)
		if strings.TrimSpace(excerpt) == "" {
			continue
		}
		score := researchExcerptScore(excerpt, query)
		if looksLikeUniqueItemDump(excerpt) && (researchLooksLikeShockQuery(query) || score < 20) {
			continue
		}
		if looksLikePatchNote(excerpt) && score < 0 {
			continue
		}
		pages = append(pages, map[string]any{
			"source":  "public",
			"url":     rawURL,
			"excerpt": excerpt,
			"status":  status,
			"score":   score,
		})
	}
	return rankedResearchPages(pages)
}

func researchPageSatisfiesQuery(query, excerpt string, score int) bool {
	if strings.TrimSpace(excerpt) == "" {
		return false
	}
	if researchLooksLikePenaltyQuery(query) {
		return penaltyAmountHits(excerpt) >= 3
	}
	if researchLooksLikeShockQuery(query) {
		low := strings.ToLower(excerpt)
		return strings.Contains(low, "lightning damage from hits contributes") ||
			strings.Contains(low, "is an ailment")
	}
	return score >= 20
}

func rankedResearchPages(pages []map[string]any) []map[string]any {
	sort.SliceStable(pages, func(i, j int) bool {
		return asInt(pages[i]["score"]) > asInt(pages[j]["score"])
	})
	if len(pages) > researchMaxPages {
		pages = pages[:researchMaxPages]
	}
	for i := range pages {
		delete(pages[i], "score")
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
		"note":      "webpob_research 不會改配裝、也不阻擋寫入。拿不準就可以查（不是必查清單）。看 excerpt 裡的原文；查證後可 keep=true 連來源一起留下，之後回合沿用你查到的。若新查原文和記憶對不上，以新查為準，不要死記。",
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
	if affix := researchAffixTiers(query); len(affix) > 0 {
		embedded = append(affix, embedded...)
	}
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

	freshExcerpt := researchCombinedExcerpt(query, embedded, pages)
	freshHash := excerptHash(freshExcerpt)
	out["excerptHash"] = freshHash
	if strings.TrimSpace(freshExcerpt) != "" {
		out["excerpt"] = freshExcerpt
	}

	if prev, ok := store.lookup(key); ok {
		out["rememberedFinding"] = map[string]any{
			"query":   prev.Query,
			"finding": prev.Finding,
			"source":  prev.Source,
			"url":     prev.URL,
			"excerpt": prev.Excerpt,
			"keptAt":  prev.KeptAt,
		}
		if researchConflict(prev, finding, freshExcerpt) {
			out["conflict"] = true
			out["hint"] = "先前留下的說法與這次查到的結論不一致。不要死記舊結論，以這次 embedded／public 原文為準；若確認新說法，再 keep=true 覆寫。"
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
		if findingContradictsExcerpt(finding, excerpt) {
			out["kept"] = false
			out["contradiction"] = true
			out["hint"] = "finding 與來源原文相反，沒有寫入記憶。請依原文改 finding，不要留下和 Cannot inflict／無法造成 相衝的說法。"
			return out
		}
		if finding == "" {
			finding = shortResearchFinding(excerpt)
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

func researchConclusionKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(tradify(s)))
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func researchConflict(prev ResearchFinding, newFinding, freshExcerpt string) bool {
	prevEx := researchConclusionKey(prev.Excerpt)
	newEx := researchConclusionKey(freshExcerpt)
	if prevEx == "" || newEx == "" {
		return false
	}
	if prevEx == newEx {
		return false
	}
	if strings.Contains(newEx, prevEx) || strings.Contains(prevEx, newEx) {
		return false
	}
	return true
}

func researchAffixCombinedExcerpt(embedded []map[string]any) string {
	var b strings.Builder
	for _, h := range embedded {
		if !strings.EqualFold(asString(h["kind"]), "affix") {
			continue
		}
		if note := strings.TrimSpace(asString(h["catalogNote"])); note != "" {
			b.WriteString(note)
			if tw := strings.TrimSpace(asString(h["catalogNoteTw"])); tw != "" {
				b.WriteByte('\n')
				b.WriteString(tw)
			}
			b.WriteByte('\n')
			continue
		}
		if base := strings.TrimSpace(asString(h["base"])); base != "" {
			b.WriteString(base)
			b.WriteByte(' ')
		}
		if fam := strings.TrimSpace(asString(h["family"])); fam != "" {
			b.WriteString(fam)
			b.WriteByte('\n')
		}
		if tiers, ok := h["tiers"].([]map[string]any); ok {
			for _, row := range tiers {
				b.WriteString(asString(row["tierLabel"]))
				b.WriteByte(' ')
				b.WriteString(asString(row["range"]))
				if tw := asString(row["rangeTw"]); tw != "" {
					b.WriteByte(' ')
					b.WriteString(tw)
				}
				b.WriteByte('\n')
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func namedEmbeddedSkillExcerpt(query string, embedded []map[string]any) string {
	q := strings.TrimSpace(query)
	if q == "" {
		return ""
	}
	for _, h := range embedded {
		kind := strings.ToLower(asString(h["kind"]))
		if kind == "unique" || kind == "passive" || kind == "affix" || kind == "support" || kind == "node" {
			continue
		}
		en := asString(h["en"])
		tw := asString(h["zhTw"])
		id := asString(h["id"])
		if !(strings.EqualFold(en, q) || tw == q || strings.EqualFold(id, q)) {
			continue
		}
		desc := strings.TrimSpace(asString(h["descZhTw"]))
		if desc == "" {
			desc = strings.TrimSpace(asString(h["desc"]))
		}
		if desc == "" {
			continue
		}
		var b strings.Builder
		b.WriteString(desc)
		if stats, ok := h["statLines"].([]string); ok {
			var extra []string
			seen := map[string]bool{desc: true}
			for _, st := range stats {
				st = strings.TrimSpace(st)
				if st == "" || seen[st] || strings.Contains(desc, st) {
					continue
				}
				seen[st] = true
				extra = append(extra, st)
			}
			if len(extra) > 0 {
				b.WriteByte('\n')
				b.WriteString(strings.Join(extra, " "))
			}
		}
		return strings.TrimSpace(b.String())
	}
	return ""
}

func researchCombinedExcerpt(query string, embedded, pages []map[string]any) string {
	if affix := researchAffixCombinedExcerpt(embedded); affix != "" && findItemBaseInQuery(query) != nil {
		return affix
	}
	if named := namedEmbeddedSkillExcerpt(query, embedded); named != "" &&
		!researchLooksLikeShockQuery(query) && !researchLooksLikeAffixQuery(query) &&
		!researchLooksLikePenaltyQuery(query) {
		return named
	}
	type part struct {
		text  string
		score int
	}
	var parts []part
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		s = skipUniqueDumpPreamble(s, query)
		if s == "" {
			return
		}
		score := researchExcerptScore(s, query)
		if looksLikeUniqueItemDump(s) {
			return
		}
		if looksLikePatchNote(s) && score < 0 {
			return
		}
		if researchLooksLikeShockQuery(query) {
			if looksLikeShockUniqueException(s) && !looksLikeShockRuleText(s) {
				return
			}
			if !looksLikeShockRuleText(s) {
				return
			}
		}
		parts = append(parts, part{text: s, score: score})
	}
	for _, p := range pages {
		add(asString(p["excerpt"]))
	}
	for _, h := range embedded {
		if strings.EqualFold(asString(h["kind"]), "unique") &&
			(researchLooksLikeQuestion(query) || researchLooksLikeShockQuery(query)) {
			continue
		}
		d := strings.TrimSpace(asString(h["descZhTw"]))
		if d == "" {
			d = strings.TrimSpace(asString(h["desc"]))
		}
		add(d)
		if stats, ok := h["statLines"].([]string); ok {
			add(strings.Join(stats, " "))
		}
		if tiers, ok := h["tiers"].([]map[string]any); ok {
			var b strings.Builder
			for _, row := range tiers {
				b.WriteString(asString(row["tierLabel"]))
				b.WriteByte(' ')
				b.WriteString(asString(row["range"]))
				b.WriteString(" ilvl ")
				b.WriteString(asString(row["requiredItemLevel"]))
				b.WriteByte('\n')
			}
			add(b.String())
		}
	}
	if len(parts) == 0 {
		return ""
	}
	sort.SliceStable(parts, func(i, j int) bool {
		return parts[i].score > parts[j].score
	})
	var joined []string
	best := parts[0].score
	for _, p := range parts {
		if p.score < 0 && best >= 20 {
			continue
		}
		if best-p.score > 40 && len(joined) > 0 {
			continue
		}
		joined = append(joined, p.text)
		if len(joined) >= 3 {
			break
		}
	}
	return clipExcerpt(strings.Join(joined, "\n"), query)
}
