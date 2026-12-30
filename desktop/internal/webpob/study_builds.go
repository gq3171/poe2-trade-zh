package webpob

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"poe2-price-checker/internal/version"
)

const (
	studyPublicBuildsURL = "https://poe.ninja/poe2/builds"
	studyFetchTimeout    = 8 * time.Second
	studyCacheTTL        = 30 * time.Minute
	studyMaxCache        = 32
	studyMaxSamples      = 6
)

var (
	studyMinGap = 1500 * time.Millisecond

	studyMu        sync.Mutex
	studyLastFetch time.Time
	studyCache     = map[string]studyCacheEntry{}

	studyLiveFetch = httpStudyFetch
)

type studyCacheEntry struct {
	at  time.Time
	out map[string]any
}

type studyFetcher func(ctx context.Context, rawURL string) (status int, body []byte, err error)

func studyURLForbidden(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return true
	}
	host := strings.ToLower(u.Hostname())
	if host != "poe.ninja" && host != "www.poe.ninja" {
		return true
	}
	path := strings.ToLower(u.EscapedPath())
	if strings.Contains(path, "/api/protected") {
		return true
	}
	if strings.HasPrefix(path, "/api/") {
		return true
	}
	return false
}

func httpStudyFetch(ctx context.Context, rawURL string) (int, []byte, error) {
	if studyURLForbidden(rawURL) {
		return 0, nil, fmt.Errorf("refused non-public or protected poe.ninja URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("User-Agent", "ExileAppraiser/"+version.AppVersion+" (+https://github.com/gq3171/poe2-trade-zh)")
	client := &http.Client{
		Timeout: studyFetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if studyURLForbidden(req.URL.String()) {
				return fmt.Errorf("redirect to protected poe.ninja API refused")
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
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

func resetStudyStateForTest() {
	studyMu.Lock()
	studyCache = map[string]studyCacheEntry{}
	studyLastFetch = time.Time{}
	studyMu.Unlock()
}

func (s *MCPSession) toolStudyBuilds(args map[string]any) map[string]any {
	if args == nil {
		args = map[string]any{}
	}
	class := strings.TrimSpace(firstArg(args, "class", "className"))
	ascend := strings.TrimSpace(firstArg(args, "ascendancy", "ascend"))
	skill := strings.TrimSpace(firstArg(args, "skill", "mainSkill", "skillId"))
	playstyle := strings.TrimSpace(firstArg(args, "playstyle", "style"))
	direction := strings.TrimSpace(firstArg(args, "direction", "query", "request"))
	if class == "" || skill == "" {
		if s != nil {
			live := s.live()
			if class == "" {
				class = live.ClassName
			}
			if ascend == "" {
				ascend = live.Ascendancy
			}
			if skill == "" {
				skill = mainSkillID(live)
			}
		}
	}
	if class == "" && skill == "" && playstyle == "" && direction == "" {
		return toolFail("webpob_study_builds requires a research direction you chose (class, ascendancy, skill, or playstyle).")
	}

	key := strings.ToLower(strings.Join([]string{class, ascend, skill, playstyle, direction}, "|"))
	now := time.Now()
	studyMu.Lock()
	if ent, ok := studyCache[key]; ok && now.Sub(ent.at) < studyCacheTTL {
		cached := cloneAnyMap(ent.out)
		studyMu.Unlock()
		cached["cached"] = true
		return cached
	}
	gap := studyMinGap - now.Sub(studyLastFetch)
	studyMu.Unlock()
	if gap > 0 {
		if gap > studyFetchTimeout {
			gap = studyFetchTimeout
		}
		time.Sleep(gap)
	}

	ctx, cancel := context.WithTimeout(context.Background(), studyFetchTimeout)
	defer cancel()
	status, body, fetchErr := studyLiveFetch(ctx, studyPublicBuildsURL)
	studyMu.Lock()
	studyLastFetch = time.Now()
	studyMu.Unlock()

	out := map[string]any{
		"ok":         true,
		"operation":  OpInspect,
		"tool":       ToolStudyBuilds,
		"importable": false,
		"source":     "poe.ninja public page",
		"url":        studyPublicBuildsURL,
		"direction": map[string]any{
			"class":      class,
			"ascendancy": ascend,
			"skill":      skill,
			"playstyle":  playstyle,
			"text":       direction,
		},
		"hint": "這不是可匯入的成品，也沒有 PoB 碼。理解機制後請自己組一套新 BD，用 webpob_read_description 與 webpob_calc 核對攻速／冷卻／DPS。不要呼叫 webpob_import_build 套樣本。",
	}
	local := localMechanicStudy(class, ascend, skill, playstyle)
	if local != nil {
		out["localMechanics"] = local
	}

	if fetchErr != nil {
		out["reachable"] = false
		out["error"] = "poe.ninja 目前無法連線（" + fetchErr.Error() + "）。沒有樣本配裝。請用內嵌寶石敘述繼續設計新 BD，不要發明天梯樣本。"
		return cacheStudy(key, stripImportableCodes(out).(map[string]any))
	}
	if status == 403 || status == 503 || status == 429 {
		out["reachable"] = false
		out["httpStatus"] = status
		out["error"] = fmt.Sprintf("poe.ninja 目前無法連線（HTTP %d Cloudflare／限流）。沒有樣本配裝。請用內嵌寶石敘述繼續設計新 BD，不要發明天梯樣本。", status)
		return cacheStudy(key, stripImportableCodes(out).(map[string]any))
	}
	if status < 200 || status >= 300 {
		out["reachable"] = false
		out["httpStatus"] = status
		out["error"] = fmt.Sprintf("poe.ninja 公開頁回 HTTP %d。沒有樣本配裝。請用內嵌寶石敘述繼續，不要發明樣本。", status)
		return cacheStudy(key, stripImportableCodes(out).(map[string]any))
	}
	if looksLikeCloudflareChallenge(body) {
		out["reachable"] = false
		out["httpStatus"] = status
		out["error"] = "poe.ninja 目前被 Cloudflare 挑戰擋住。沒有樣本配裝。請用內嵌寶石敘述繼續設計新 BD，不要發明天梯樣本。"
		return cacheStudy(key, stripImportableCodes(out).(map[string]any))
	}

	out["reachable"] = true
	out["httpStatus"] = status
	samples := parsePublicBuildPage(body, class, skill)
	if len(samples) > 0 {
		out["samples"] = samples
	} else {
		out["note"] = "公開頁沒有可用的結構化配裝列表。下面只有內嵌寶石機制分析，沒有發明的樣本。"
	}
	return cacheStudy(key, stripImportableCodes(out).(map[string]any))
}

func cacheStudy(key string, out map[string]any) map[string]any {
	studyMu.Lock()
	defer studyMu.Unlock()
	if len(studyCache) >= studyMaxCache {
		studyCache = map[string]studyCacheEntry{}
	}
	studyCache[key] = studyCacheEntry{at: time.Now(), out: cloneAnyMap(out)}
	return out
}

func looksLikeCloudflareChallenge(body []byte) bool {
	low := strings.ToLower(string(body))
	if strings.Contains(low, "just a moment") {
		return true
	}
	if strings.Contains(low, "cf-mitigated") || strings.Contains(low, "managed-challenge") {
		return true
	}
	return strings.Contains(low, "cloudflare") && strings.Contains(low, "challenge")
}

func parsePublicBuildPage(body []byte, class, skill string) []map[string]any {
	html := string(body)
	raw := extractNextDataJSON(html)
	var samples []map[string]any
	if len(raw) > 0 {
		var root any
		if json.Unmarshal(raw, &root) == nil {
			samples = collectBuildSamples(root, class, skill)
		}
	}
	if len(samples) == 0 {
		samples = collectBuildSamplesFromText(html, class, skill)
	}
	if len(samples) > studyMaxSamples {
		samples = samples[:studyMaxSamples]
	}
	return samples
}

func extractNextDataJSON(html string) []byte {
	const mark = `id="__NEXT_DATA__"`
	i := strings.Index(html, mark)
	if i < 0 {
		i = strings.Index(html, "id='__NEXT_DATA__'")
	}
	if i < 0 {
		return nil
	}
	gt := strings.Index(html[i:], ">")
	if gt < 0 {
		return nil
	}
	start := i + gt + 1
	end := strings.Index(html[start:], "</script>")
	if end < 0 {
		return nil
	}
	return []byte(strings.TrimSpace(html[start : start+end]))
}

func collectBuildSamples(v any, class, skill string) []map[string]any {
	var rows []map[string]any
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case map[string]any:
			if row, ok := sampleFromMap(t, class, skill); ok {
				rows = append(rows, row)
			}
			for _, child := range t {
				walk(child)
			}
		case []any:
			for _, child := range t {
				walk(child)
			}
		}
	}
	walk(v)
	return dedupeStudyRows(rows)
}

func sampleFromMap(m map[string]any, class, skill string) (map[string]any, bool) {
	skillName := studyFirst(
		asString(m["skill"]), asString(m["mainSkill"]), asString(m["skillName"]),
		asString(m["activeSkill"]), asString(m["coreSkill"]),
	)
	className := studyFirst(asString(m["class"]), asString(m["className"]))
	asc := studyFirst(asString(m["ascendancy"]), asString(m["ascendancyName"]))
	if skillName == "" && className == "" {
		return nil, false
	}
	if looksLikePoBCode(skillName) || looksLikePoBCode(className) {
		return nil, false
	}
	if skill != "" && skillName != "" && !studyNameMatch(skillName, skill) && !studyNameMatch(skill, skillName) {
		if class == "" || className == "" || !studyNameMatch(className, class) {
			return nil, false
		}
	}
	row := map[string]any{
		"coreSkill":  skillName,
		"class":      className,
		"ascendancy": asc,
	}
	if uniques := studyStringList(m["uniques"], m["uniqueItems"], m["items"]); len(uniques) > 0 {
		row["keyUniques"] = uniques
	}
	if supports := studyStringList(m["supports"], m["gems"], m["links"]); len(supports) > 0 {
		row["supportLinks"] = supports
	}
	if n := asFloat(m["dps"]); n > 0 {
		row["panelDps"] = n
	}
	if n := asFloat(m["life"]); n > 0 {
		row["panelLife"] = n
	}
	row["why"] = studyWhy(skillName, supportsOf(row), uniquesOf(row))
	row["amplifies"] = studyAmplifies(skillName, supportsOf(row))
	row["hurts"] = studyHurts(skillName, supportsOf(row))
	return row, true
}

func supportsOf(row map[string]any) []string {
	return studyStringList(row["supportLinks"])
}

func uniquesOf(row map[string]any) []string {
	return studyStringList(row["keyUniques"])
}

func collectBuildSamplesFromText(html, class, skill string) []map[string]any {
	return nil
}

func studyFirst(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func studyNameMatch(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == "" || b == "" {
		return false
	}
	return a == b || strings.Contains(a, b) || strings.Contains(b, a)
}

func studyStringList(vals ...any) []string {
	var out []string
	seen := map[string]bool{}
	var add func(any)
	add = func(v any) {
		switch t := v.(type) {
		case nil:
			return
		case string:
			s := strings.TrimSpace(t)
			if s == "" || looksLikePoBCode(s) || seen[strings.ToLower(s)] {
				return
			}
			seen[strings.ToLower(s)] = true
			out = append(out, s)
		case []string:
			for _, s := range t {
				add(s)
			}
		case []any:
			for _, x := range t {
				add(x)
			}
		case map[string]any:
			add(studyFirst(asString(t["name"]), asString(t["en"]), asString(t["zhTw"]), asString(t["id"])))
		}
	}
	for _, v := range vals {
		add(v)
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func localMechanicStudy(class, ascend, skill, playstyle string) map[string]any {
	info := LookupGem(skill)
	if info == nil && skill != "" {
		info = LookupDescribed(skill)
	}
	out := map[string]any{
		"class":      class,
		"ascendancy": ascend,
		"playstyle":  playstyle,
		"source":     "embedded gem descriptions",
	}
	if info == nil {
		out["note"] = "沒有對應的內嵌技能敘述。請先用 webpob_read_description 指定一個真實技能。"
		return out
	}
	out["coreSkill"] = map[string]any{
		"id":         info.ID,
		"en":         info.En,
		"zhTw":       displayNameTW(info),
		"tags":       append([]string(nil), info.Tags...),
		"skillTypes": append([]string(nil), info.Stypes...),
		"descZhTw":   scrubForbidden(info.DescZhTw),
	}
	var amplify, hurt []map[string]any
	for _, row := range compatibleSupports(info, maxCompatibleSupports) {
		id := asString(row["id"])
		sup := LookupGem(id)
		if sup == nil {
			continue
		}
		item := map[string]any{
			"id":   sup.ID,
			"en":   sup.En,
			"zhTw": displayNameTW(sup),
			"why":  supportMechanicNote(sup, info),
		}
		if supportImposesCooldown(sup) || supportHurtsRateOrArea(sup) {
			hurt = append(hurt, item)
		} else {
			amplify = append(amplify, item)
		}
	}
	out["amplifies"] = amplify
	out["hurts"] = hurt
	out["why"] = "內嵌敘述：" + displayNameTW(info) + " 的 tags 是 " + strings.Join(gemTypeList(info), "、") + "。放大這些標籤的輔助才有用；加上長冷卻或大幅 less damage 的輔助會把頻率／DPS 壓垮。"
	return out
}

func supportMechanicNote(sup, skill *GemInfo) string {
	if sup == nil {
		return ""
	}
	if supportImposesCooldown(sup) {
		return displayNameTW(sup) + " 會給技能加上冷卻，頻率可能掉到約 0.13/s（例如 8 秒冷卻）。清圖／持續輸出不要掛。"
	}
	if supportHurtsRateOrArea(sup) {
		return displayNameTW(sup) + " 會降低傷害或縮小範圍，只在你明確換爆發時才考慮。"
	}
	if skill != nil {
		return displayNameTW(sup) + " 匹配 " + displayNameTW(skill) + " 的 tags／skillTypes。"
	}
	return displayNameTW(sup)
}

func studyWhy(skill string, supports, uniques []string) string {
	parts := []string{"核心技能 " + skill}
	if len(supports) > 0 {
		parts = append(parts, "輔助連繫："+strings.Join(supports, "、"))
	}
	if len(uniques) > 0 {
		parts = append(parts, "關鍵傳奇："+strings.Join(uniques, "、"))
	}
	parts = append(parts, "用來理解機制，不要整套複製。")
	return strings.Join(parts, "。")
}

func studyAmplifies(skill string, supports []string) []string {
	var out []string
	for _, name := range supports {
		g := LookupGem(name)
		if g == nil {
			continue
		}
		if supportImposesCooldown(g) || supportHurtsRateOrArea(g) {
			continue
		}
		out = append(out, displayNameTW(g))
	}
	return out
}

func studyHurts(skill string, supports []string) []string {
	var out []string
	for _, name := range supports {
		g := LookupGem(name)
		if g == nil {
			low := strings.ToLower(name)
			if strings.Contains(low, "nova") || strings.Contains(name, "新星") {
				out = append(out, name+"（可能加冷卻／少傷害）")
			}
			continue
		}
		if supportImposesCooldown(g) || supportHurtsRateOrArea(g) {
			out = append(out, displayNameTW(g))
		}
	}
	return out
}

func supportImposesCooldown(g *GemInfo) bool {
	if g == nil {
		return false
	}
	blob := strings.ToLower(strings.Join([]string{g.En, g.Desc, g.DescZhTw, g.ZhTw}, "\n"))
	if strings.Contains(g.DescZhTw, "新增一個冷卻") || strings.Contains(g.DescZhTw, "加上冷卻") ||
		strings.Contains(g.Desc, "新增一个冷却") {
		return true
	}
	if strings.Contains(blob, "gaining a cooldown") || strings.Contains(blob, "gain a cooldown") ||
		strings.Contains(blob, "gains a cooldown") || strings.Contains(blob, "adds a cooldown") {
		return true
	}
	return false
}

func supportHurtsRateOrArea(g *GemInfo) bool {
	if g == nil {
		return false
	}
	blob := strings.ToLower(g.Desc + "\n" + g.DescZhTw + "\n" + g.En)
	if strings.Contains(g.DescZhTw, "傷害較低") || strings.Contains(g.DescZhTw, "降低傷害") ||
		strings.Contains(g.DescZhTw, "集中範圍") {
		return true
	}
	if strings.Contains(blob, "less damage") || strings.Contains(blob, "less area") ||
		strings.Contains(blob, "concentrated") {
		return true
	}
	return supportImposesCooldown(g)
}

func cooldownSupportsOnMain(snap Snapshot) []string {
	idx := mainSkillGroupIndex(snap)
	if idx < 0 || idx >= len(snap.Skills) {
		return nil
	}
	var out []string
	for _, g := range snap.Skills[idx].Gems {
		info := LookupGem(g.SkillID)
		if info == nil {
			info = LookupGem(g.NameSpec)
		}
		if info == nil || !isSupportGem(g) {
			continue
		}
		if supportImposesCooldown(info) {
			out = append(out, displayNameTW(info))
		}
	}
	return out
}

func looksLikePoBCode(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "pob://") || strings.Contains(low, "pastebin.com") {
		return true
	}
	if strings.HasPrefix(s, "eNq") || strings.HasPrefix(s, "eNqr") || strings.HasPrefix(s, "eNp") {
		return true
	}
	if len(s) >= 80 {
		n := 0
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' || r == '/' || r == '=' {
				n++
			} else {
				return false
			}
		}
		return n >= 80
	}
	return false
}

func forbiddenStudyKey(k string) bool {
	k = strings.ToLower(strings.TrimSpace(k))
	switch k {
	case "pob", "code", "hash", "xml", "export", "import", "pobcode", "sharecode",
		"importcode", "pastebin", "pobcode64", "buildcode":
		return true
	default:
		return strings.Contains(k, "pob") && (strings.Contains(k, "code") || strings.Contains(k, "import"))
	}
}

func stripImportableCodes(v any) any {
	switch t := v.(type) {
	case string:
		if looksLikePoBCode(t) {
			return ""
		}
		return t
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			if forbiddenStudyKey(k) {
				continue
			}
			out[k] = stripImportableCodes(val)
		}
		return out
	case []any:
		out := make([]any, 0, len(t))
		for _, x := range t {
			out = append(out, stripImportableCodes(x))
		}
		return out
	case []map[string]any:
		out := make([]map[string]any, 0, len(t))
		for _, x := range t {
			if m, ok := stripImportableCodes(x).(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	default:
		return v
	}
}

func cloneAnyMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	b, err := json.Marshal(in)
	if err != nil {
		out := make(map[string]any, len(in))
		for k, v := range in {
			out[k] = v
		}
		return out
	}
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func dedupeStudyRows(rows []map[string]any) []map[string]any {
	seen := map[string]bool{}
	var out []map[string]any
	for _, r := range rows {
		key := strings.ToLower(asString(r["coreSkill"]) + "|" + asString(r["class"]) + "|" + asString(r["ascendancy"]))
		if key == "||" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
		if len(out) >= studyMaxSamples {
			break
		}
	}
	return out
}
