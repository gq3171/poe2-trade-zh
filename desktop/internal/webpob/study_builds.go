package webpob

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"poe2-price-checker/internal/version"
)

const (
	studyPublicBuildsURL  = "https://poe.ninja/poe2/builds"
	studyDefaultLeague    = "conquerorsofwraeclast"
	studyFetchTimeout     = 8 * time.Second
	studyRenderTimeout    = 6 * time.Second
	studyCacheTTL         = 30 * time.Minute
	studyMaxCache         = 32
	studyMaxSamples       = 6
	studyMaxCharacterGets = 2
)

var (
	studyMinGap = 1500 * time.Millisecond

	studyMu        sync.Mutex
	studyLastFetch time.Time
	studyCache     = map[string]studyCacheEntry{}

	studyLiveFetch  = httpStudyFetch
	studyRenderPage = chromeDumpDOM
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
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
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
	playstyle := strings.TrimSpace(firstArg(args, "playstyle", "style", "tag"))
	weapon := strings.TrimSpace(firstArg(args, "weapon", "weaponType"))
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
	if class == "" && skill == "" && playstyle == "" && weapon == "" && direction == "" {
		return toolFail("webpob_study_builds requires a research direction you chose (class, ascendancy, skill, or playstyle).")
	}
	ensureGemCatalog()

	key := strings.ToLower(strings.Join([]string{class, ascend, skill, playstyle, weapon, direction}, "|"))
	now := time.Now()
	studyMu.Lock()
	if ent, ok := studyCache[key]; ok && now.Sub(ent.at) < studyCacheTTL {
		cached := cloneAnyMap(ent.out)
		studyMu.Unlock()
		cached["cached"] = true
		s.rememberStudyFrom(cached)
		return cached
	}
	studyMu.Unlock()

	out := map[string]any{
		"ok":         true,
		"operation":  OpInspect,
		"tool":       ToolStudyBuilds,
		"importable": false,
		"source":     "poe.ninja public rendered page",
		"direction": map[string]any{
			"class":      class,
			"ascendancy": ascend,
			"skill":      skill,
			"playstyle":  playstyle,
			"weapon":     weapon,
			"text":       direction,
		},
		"hint": "這不是可匯入的成品，也沒有 PoB 碼。樣本只是分析用參考，不要整組複製其中一個的技能套餐，也不要從天梯共識當起點。先比較兩個以上機制方向、選 unusedInteractions，呼叫 webpob_set_blueprint，再組 BD。不要呼叫 webpob_import_build 套樣本。",
		"next": "Call webpob_set_blueprint with comparedDirections, unusedInteraction, chosenVsSamples, and coverage (damage_delivery, clear, boss, defense, sustain, spirit) before assembling skills, passives, or gear.",
	}

	ctx, cancel := context.WithTimeout(context.Background(), studyFetchTimeout+studyRenderTimeout+2*time.Second)
	defer cancel()
	targets := studyListURLs(class, ascend, skill)
	out["url"] = targets[0]

	var (
		samples   []map[string]any
		seenURL   = map[string]bool{}
		lastStat  int
		blocked   bool
		blockErr  string
		shellOnly bool
		fetched   []string
	)
	get := func(rawURL string) (int, []byte, error) {
		return studyGetPublicPage(ctx, rawURL)
	}
	consume := func(rawURL string, status int, body []byte, fetchErr error) {
		fetched = append(fetched, rawURL)
		seenURL[rawURL] = true
		if fetchErr != nil {
			blocked = true
			blockErr = "poe.ninja 目前無法連線（" + fetchErr.Error() + "）。沒有 poe.ninja 樣本。"
			return
		}
		lastStat = status
		if status == 403 || status == 429 || status == 503 || looksLikeCloudflareChallenge(status, body) {
			blocked = true
			blockErr = fmt.Sprintf("poe.ninja 目前被擋住（HTTP %d）。沒有 poe.ninja 樣本。", status)
			return
		}
		if status < 200 || status >= 300 {
			blocked = true
			blockErr = fmt.Sprintf("poe.ninja 公開頁回 HTTP %d。沒有 poe.ninja 樣本。", status)
			return
		}
		if !hasPublicBuildContent(body) {
			shellOnly = true
		}
		samples = append(samples, parsePublicBuildPage(body, class, skill)...)
		for _, cu := range characterURLsFromPage(body, "") {
			if len(seenURL) >= 1+studyMaxCharacterGets {
				break
			}
			if seenURL[cu] {
				continue
			}
			st, b, err := get(cu)
			if err != nil || st < 200 || st >= 300 || looksLikeCloudflareChallenge(st, b) {
				continue
			}
			seenURL[cu] = true
			fetched = append(fetched, cu)
			lastStat = st
			samples = append(samples, parsePublicBuildPage(b, class, skill)...)
			if sampleCountWithSkills(samples) >= studyMaxSamples {
				break
			}
		}
	}

	for _, u := range targets {
		if blocked || sampleCountWithSkills(samples) >= studyMaxSamples {
			break
		}
		st, body, err := get(u)
		consume(u, st, body, err)
	}

	out["httpStatus"] = lastStat
	out["fetched"] = fetched
	samples = filterStudySamples(dedupeStudyRows(samples))
	unavailable := blocked || (len(samples) == 0 && (shellOnly || lastStat == 200))
	if unavailable && len(samples) == 0 {
		reason := blockErr
		if reason == "" {
			if shellOnly {
				reason = "poe.ninja 公開頁是 HTTP 200 空殼，沒有角色／技能列表。"
			} else {
				reason = "poe.ninja 公開頁沒有配裝列表。"
			}
		}
		cleaned := studyUnavailableResult(out, key, class, ascend, skill, playstyle, weapon, direction, reason, lastStat)
		s.rememberStudyFrom(cleaned)
		return cleaned
	}

	out["reachable"] = true
	if len(samples) > 0 {
		out["samples"] = samples
		out["analysis"] = studyAnalysisFromSamples(samples)
	}
	cleaned := cacheStudy(key, stripImportableCodes(out).(map[string]any))
	s.rememberStudyFrom(cleaned)
	return cleaned
}

func studyUnavailableResult(out map[string]any, key, class, ascend, skill, playstyle, weapon, direction, reason string, status int) map[string]any {
	out["reachable"] = false
	out["cached"] = false
	out["httpStatus"] = status
	out["source"] = "embedded PoE2 skill catalog (poe.ninja unavailable)"
	out["error"] = strings.TrimSpace(reason) + " 目前無法取得即時 poe.ninja 樣本，也沒有預設套裝樣本；改提供內嵌《流亡黯道 2》真實技能目錄候選（catalogCandidates），請自行挑選多種不同機制並用 webpob_calc 實算比較。"
	catalog := discoverCatalogActiveSkills(class, ascend, playstyle, weapon, direction, 0, defaultCatalogLimit)
	if rows, ok := catalog["candidates"].([]map[string]any); ok && len(rows) > 0 {
		out["catalogCandidates"] = rows
		out["catalogTotal"] = catalog["total"]
		out["catalogTruncated"] = catalog["truncated"]
		out["catalogTags"] = catalog["availableTags"]
		if matched, ok := catalog["matchedTags"].([]string); ok && len(matched) > 0 {
			out["catalogMatchedTags"] = matched
		}
	}
	if skill != "" {
		if local := localMechanicStudy(class, ascend, skill, playstyle); local != nil {
			local["source"] = "embedded gem descriptions — not poe.ninja samples"
			out["localMechanics"] = local
		}
	}
	out["hint"] = "即時 poe.ninja 不可用，已回傳符合此職業／玩法標籤的真實內嵌主動技能目錄（catalogCandidates）。不要預設綁定第一個技能；請挑出兩個以上不同機制方向（例如高頻／連發彈藥或快速施法 vs 冷卻／爆發／圖騰／異常觸發），用 webpob_read_description 查相容輔助與傳奇，再用 webpob_calc 實算比較後選出最強方案。"
	out["next"] = "Inspect diverse candidates from catalogCandidates (or browse more via webpob_read_description kind=skill), compare at least two distinct mechanisms in webpob_set_blueprint, and benchmark them with webpob_calc before committing."
	return cacheStudy(key, stripImportableCodes(out).(map[string]any))
}

func studyListURLs(class, ascend, skill string) []string {
	classParam := strings.TrimSpace(ascend)
	if classParam == "" {
		classParam = strings.TrimSpace(class)
	}
	if g := LookupGem(classParam); g != nil {
		classParam = g.En
	}
	list := studyPublicBuildsURL + "/" + studyDefaultLeague
	if classParam != "" {
		list += "?class=" + url.QueryEscape(classParam)
	}
	_ = skill
	return []string{list}
}

func studyGetPublicPage(ctx context.Context, rawURL string) (int, []byte, error) {
	if studyURLForbidden(rawURL) {
		return 0, nil, fmt.Errorf("refused non-public or protected poe.ninja URL")
	}
	waitStudyGap()
	status, body, err := studyLiveFetch(ctx, rawURL)
	studyMu.Lock()
	studyLastFetch = time.Now()
	studyMu.Unlock()
	if err != nil {
		return status, body, err
	}
	if status == 403 || looksLikeCloudflareChallenge(status, body) {
		return status, body, nil
	}
	if status >= 200 && status < 300 && hasPublicBuildContent(body) {
		return status, body, nil
	}
	if status >= 200 && status < 300 && studyRenderPage != nil {
		waitStudyGap()
		rendered, rerr := studyRenderPage(ctx, rawURL)
		studyMu.Lock()
		studyLastFetch = time.Now()
		studyMu.Unlock()
		if rerr == nil && len(rendered) > 0 && !looksLikeCloudflareChallenge(200, rendered) {
			return 200, rendered, nil
		}
	}
	return status, body, nil
}

func waitStudyGap() {
	now := time.Now()
	studyMu.Lock()
	gap := studyMinGap - now.Sub(studyLastFetch)
	studyMu.Unlock()
	if gap <= 0 {
		return
	}
	if gap > studyFetchTimeout {
		gap = studyFetchTimeout
	}
	time.Sleep(gap)
}

func sampleCountWithSkills(samples []map[string]any) int {
	n := 0
	for _, s := range samples {
		if asString(s["coreSkill"]) != "" || len(studyStringList(s["supportLinks"])) > 0 {
			n++
		}
	}
	return n
}

func filterStudySamples(samples []map[string]any) []map[string]any {
	var out []map[string]any
	for _, s := range samples {
		if asString(s["coreSkill"]) == "" && asString(s["character"]) == "" {
			continue
		}
		out = append(out, s)
	}
	if len(out) > studyMaxSamples {
		out = out[:studyMaxSamples]
	}
	return out
}

func chromeDumpDOM(ctx context.Context, rawURL string) ([]byte, error) {
	if studyURLForbidden(rawURL) {
		return nil, fmt.Errorf("refused non-public or protected poe.ninja URL")
	}
	bin := lookForChrome()
	if bin == "" {
		return nil, fmt.Errorf("no chrome/edge for public page render")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	rctx, cancel := context.WithTimeout(ctx, studyRenderTimeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "webpob-study-chrome-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(rctx, bin,
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--disable-dev-shm-usage",
		"--user-data-dir="+dir,
		"--virtual-time-budget=4000",
		"--timeout=5000",
		"--dump-dom",
		rawURL,
	)
	cmd.Env = os.Environ()
	out, err := cmd.Output()
	if len(out) > 0 {
		return out, nil
	}
	return nil, err
}

func lookForChrome() string {
	cands := []string{
		os.Getenv("CHROME_PATH"),
		os.Getenv("GOOGLE_CHROME_BIN"),
		"/usr/local/bin/google-chrome",
		"/usr/bin/google-chrome",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
	}
	for _, p := range cands {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	if w, err := exec.LookPath("google-chrome"); err == nil {
		return w
	}
	if w, err := exec.LookPath("msedge"); err == nil {
		return w
	}
	return ""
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

func studyAnalysisFromSamples(samples []map[string]any) map[string]any {
	if len(samples) == 0 {
		return nil
	}
	var mechanisms []string
	var helps []string
	var hurts []string
	var cores []string
	seenCore := map[string]bool{}
	for _, row := range samples {
		who := asString(row["character"])
		core := asString(row["coreSkill"])
		why := asString(row["why"])
		label := strings.TrimSpace(who + " " + core)
		if why != "" {
			mechanisms = append(mechanisms, strings.TrimSpace(label+"："+why))
		} else if core != "" {
			mechanisms = append(mechanisms, "核心技能 "+core+"，用來理解機制，不要整套複製。")
		}
		if core != "" && !seenCore[strings.ToLower(core)] {
			seenCore[strings.ToLower(core)] = true
			cores = append(cores, core)
		}
		for _, h := range studyStringList(row["amplifies"]) {
			helps = append(helps, h)
		}
		for _, h := range studyStringList(row["hurts"]) {
			hurts = append(hurts, h)
		}
	}
	unused := []string{}
	if len(cores) > 1 {
		unused = append(unused, "樣本主技能分別是 "+strings.Join(cores, "、")+"，不要只抄頻率最高的那一套輔助。")
	}
	if len(hurts) > 0 {
		unused = append(unused, "有樣本明確寫了會傷害範圍或頻率的輔助，清圖時不要照掛。")
	}
	return map[string]any{
		"why":                "比較這些樣本的機制差異，找出別人還沒用的互動，再自己組一套新 BD。",
		"mechanisms":         mechanisms,
		"supportsHelp":       helps,
		"supportsHurt":       hurts,
		"differences":        "每個樣本的核心技能、輔助連繫與防禦層都可能不同。把差異當研究材料，不要把其中一個的技能＋輔助＋裝備套餐整組複製。",
		"unusedInteractions": unused,
		"instruction":        "這些是分析用參考，不是可匯入成品，沒有 PoB 碼。結果 BD 的主技能＋輔助＋裝備組合不應整套複製其中一個樣本。不要把樣本的主技能當成預設答案；比較不同機制後自己選主技能，並自己組機制與輔助。",
	}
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
		key := strings.ToLower(asString(r["character"]) + "|" + asString(r["coreSkill"]) + "|" + asString(r["class"]) + "|" + asString(r["ascendancy"]))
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
