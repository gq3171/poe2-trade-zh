package webpob

import (
	"encoding/json"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var (
	studyCharPathRe = regexp.MustCompile(`/poe2/builds/([a-z0-9-]+)/character/([^/"'?#\s]+)/([^/"'?#\s]+)`)
	studyLeagueRe   = regexp.MustCompile(`/poe2/builds/([a-z0-9-]+)(?:[/?"]|$)`)
	studyLevelAscRe = regexp.MustCompile(`(?i)Level\s+(\d{1,3})\s+([A-Za-z][A-Za-z ]{2,40})`)
	studyLifeRe     = regexp.MustCompile(`(?i)(?:\bLife\b|panelLife)[^\d]{0,24}([\d,]+)`)
	studyESRe       = regexp.MustCompile(`(?i)Energy\s*shield[^\d-]{0,24}([\d,]+)`)
	studyEHPRe      = regexp.MustCompile(`(?i)Effective Health Pool[^\d]{0,24}([\d,.]+[kmb]?)`)
	studyDPSRe      = regexp.MustCompile(`(?i)(?:\bDPS\b|panelDps)[^\d]{0,24}([\d,.]+[kmb]?)`)
	htmlTagRe       = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>|<style[^>]*>.*?</style>|<[^>]+>`)
)

var skipStudyGem = map[string]bool{
	"aura": true, "hit": true, "cast": true, "spell": true, "attack": true,
	"fire": true, "cold": true, "chaos": true, "physical": true, "minion": true,
	"totem": true, "curse": true, "hex": true, "mark": true, "warcry": true,
}

type studyGemHit struct {
	info *GemInfo
	pos  int
	name string
}

var (
	studyGemOnce sync.Once
	studyGemList []studyGemHit
)

func studyCatalogGems() []studyGemHit {
	studyGemOnce.Do(func() {
		ensureGemCatalog()
		seen := map[string]bool{}
		for _, g := range allGems() {
			if g == nil {
				continue
			}
			for _, name := range []string{g.En, g.ZhTw, g.Zh} {
				name = strings.TrimSpace(name)
				if name == "" || skipStudyGem[strings.ToLower(name)] || len([]rune(name)) < 4 {
					continue
				}
				key := strings.ToLower(name)
				if seen[key] {
					continue
				}
				seen[key] = true
				studyGemList = append(studyGemList, studyGemHit{info: g, name: name})
			}
		}
		sort.Slice(studyGemList, func(i, j int) bool {
			return len(studyGemList[i].name) > len(studyGemList[j].name)
		})
	})
	return studyGemList
}

func htmlToStudyText(raw string) string {
	s := htmlTagRe.ReplaceAllString(raw, " ")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.Join(strings.Fields(s), " ")
}

func hasPublicBuildContent(body []byte) bool {
	s := string(body)
	if studyCharPathRe.FindString(s) != "" {
		return true
	}
	if strings.Contains(s, "Main Skills") || strings.Contains(s, "### Main Skills") {
		return true
	}
	return studyLevelAscRe.MatchString(htmlToStudyText(s))
}

func looksLikeCloudflareChallenge(status int, body []byte) bool {
	if status == 403 {
		return true
	}
	low := strings.ToLower(string(body))
	if strings.Contains(low, "<title>just a moment") {
		return true
	}
	if strings.Contains(low, "cf-mitigated") && strings.Contains(low, "challenge") && !hasPublicBuildContent(body) {
		return true
	}
	if strings.Contains(low, "managed-challenge page") && !hasPublicBuildContent(body) {
		return true
	}
	return false
}

func parsePublicBuildPage(body []byte, class, skill string) []map[string]any {
	html := string(body)
	var samples []map[string]any
	if raw := extractNextDataJSON(html); len(raw) > 0 {
		var root any
		if json.Unmarshal(raw, &root) == nil {
			samples = collectBuildSamples(root, class, skill)
		}
	}
	text := htmlToStudyText(html)
	if row, ok := parseRenderedCharacter(html, text, class, skill); ok {
		samples = append(samples, row)
	}
	return dedupeStudyRows(samples)
}

func characterURLsFromPage(body []byte, league string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range studyCharPathRe.FindAllStringSubmatch(string(body), 12) {
		if len(m) < 4 {
			continue
		}
		path := "/poe2/builds/" + m[1] + "/character/" + m[2] + "/" + m[3]
		abs := "https://poe.ninja" + path
		if seen[abs] {
			continue
		}
		seen[abs] = true
		out = append(out, abs)
		if len(out) >= 6 {
			break
		}
	}
	_ = league
	return out
}

func parseRenderedCharacter(rawHTML, text, class, skill string) (map[string]any, bool) {
	_ = skill
	level, asc := parseLevelAndAscendancy(text)
	if class != "" && asc == "" {
		asc = class
	}
	name := characterNameFromHTML(rawHTML, text)
	core, supports, others := studySkillGroups(text)
	if name == "" && core == "" && level == 0 {
		return nil, false
	}
	if core == "" && name == "" {
		return nil, false
	}
	row := map[string]any{
		"character":  name,
		"coreSkill":  core,
		"class":      classOfAscendancy(asc),
		"ascendancy": asc,
	}
	if level > 0 {
		row["level"] = level
	}
	if len(supports) > 0 {
		row["supportLinks"] = supports
	}
	if len(others) > 0 {
		row["otherSkills"] = others
	}
	if n := parseLooseNumber(studyLifeRe.FindStringSubmatch(text)); n > 0 {
		row["panelLife"] = n
	}
	if n := parseLooseNumber(studyESRe.FindStringSubmatch(text)); n > 0 {
		row["panelEnergyShield"] = n
	}
	if n := parseLooseNumber(studyEHPRe.FindStringSubmatch(text)); n > 0 {
		row["panelEHP"] = n
	}
	if n := parseLooseNumber(studyDPSRe.FindStringSubmatch(text)); n > 0 {
		row["panelDps"] = n
	}
	if acc := accountFromHTML(rawHTML, text); acc != "" {
		row["account"] = acc
	}
	if core == "" && name == "" {
		return nil, false
	}
	if core == "" && len(supports) == 0 && level == 0 {
		return nil, false
	}
	row["why"] = studyWhy(core, supports, nil)
	row["amplifies"] = studyAmplifies(core, supports)
	row["hurts"] = studyHurts(core, supports)
	row["notes"] = studyMechanicNotes(core, supports, others)
	return row, true
}

func characterNameFromHTML(raw, text string) string {
	if m := studyCharPathRe.FindStringSubmatch(raw); len(m) == 4 {
		return strings.ReplaceAll(m[3], "%20", " ")
	}
	for _, prefix := range []string{"Builds - ", "Build - "} {
		if i := strings.Index(text, prefix); i >= 0 {
			rest := text[i+len(prefix):]
			if j := strings.Index(rest, " - Path of Exile"); j > 0 {
				return strings.TrimSpace(rest[:j])
			}
		}
	}
	return ""
}

func accountFromHTML(raw, text string) string {
	if m := studyCharPathRe.FindStringSubmatch(raw); len(m) == 4 {
		acc := strings.ReplaceAll(m[2], "-", "#")
		return acc
	}
	if i := strings.Index(text, "Account "); i >= 0 {
		rest := strings.TrimSpace(text[i+len("Account "):])
		fields := strings.Fields(rest)
		if len(fields) > 0 {
			return fields[0]
		}
	}
	return ""
}

func classOfAscendancy(asc string) string {
	asc = strings.TrimSpace(asc)
	switch strings.ToLower(asc) {
	case "witchhunter", "tactician", "gemling legionnaire":
		return "Mercenary"
	case "stormweaver", "chronomancer", "disciple of varashta":
		return "Sorceress"
	case "deadeye", "pathfinder":
		return "Ranger"
	case "titan", "warbringer", "smith of kitava":
		return "Warrior"
	case "infernalist", "blood mage", "lich", "abyssal lich":
		return "Witch"
	case "invoker", "acolyte of chayula", "martial artist":
		return "Monk"
	case "amazon", "ritualist", "spirit walker":
		return "Huntress"
	case "oracle", "shaman":
		return "Druid"
	default:
		return ""
	}
}

var studyLevelPrefixRe = regexp.MustCompile(`(?i)Level\s+(\d{1,3})\s+`)

var studyAscStopWord = map[string]bool{
	"account": true, "life": true, "energy": true, "mana": true, "main": true,
	"skills": true, "defensive": true, "builds": true, "path": true,
	"effective": true, "resistances": true, "evasion": true,
}

func parseLevelAndAscendancy(text string) (int, string) {
	loc := studyLevelPrefixRe.FindStringSubmatchIndex(text)
	if loc == nil {
		if m := studyLevelAscRe.FindStringSubmatch(text); len(m) == 3 {
			level, _ := strconv.Atoi(m[1])
			return level, strings.TrimSpace(m[2])
		}
		return 0, ""
	}
	level, _ := strconv.Atoi(text[loc[2]:loc[3]])
	fields := strings.Fields(text[loc[1]:])
	var parts []string
	best := ""
	for _, f := range fields {
		word := strings.Trim(f, ".,;:#")
		if word == "" || studyAscStopWord[strings.ToLower(word)] {
			break
		}
		if !studyWordLetters(word) {
			break
		}
		parts = append(parts, word)
		cand := strings.Join(parts, " ")
		if classOfAscendancy(cand) != "" {
			best = cand
		}
		if len(parts) >= 4 {
			break
		}
	}
	if best == "" && len(parts) > 0 {
		best = parts[0]
	}
	return level, best
}

func studyWordLetters(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
			return false
		}
	}
	return true
}

func studySkillGroups(text string) (core string, supports []string, others []string) {
	mainSpan, supportSpan := splitStudySkillSections(text)
	for _, h := range findStudyGemHits(mainSpan) {
		if h.info != nil && !strings.EqualFold(h.info.Cat, "support") {
			core = h.name
			break
		}
	}
	if core == "" {
		for _, h := range findStudyGemHits(text) {
			if h.info != nil && !strings.EqualFold(h.info.Cat, "support") {
				core = h.name
				break
			}
		}
	}
	seenSup := map[string]bool{}
	seenOth := map[string]bool{}
	collecting := false
	for _, h := range findStudyGemHits(supportSpan) {
		if h.info == nil {
			continue
		}
		if core != "" && studyNameMatch(h.name, core) {
			collecting = true
			continue
		}
		if strings.EqualFold(h.info.Cat, "support") {
			if !collecting || seenSup[strings.ToLower(h.name)] {
				continue
			}
			seenSup[strings.ToLower(h.name)] = true
			supports = append(supports, h.name)
			if len(supports) >= 8 {
				collecting = false
			}
			continue
		}
		if collecting && core != "" && !studyNameMatch(h.name, core) {
			collecting = false
			if !seenOth[strings.ToLower(h.name)] {
				seenOth[strings.ToLower(h.name)] = true
				others = append(others, h.name)
			}
			continue
		}
		if !studyNameMatch(h.name, core) && !seenOth[strings.ToLower(h.name)] && !strings.EqualFold(h.info.Cat, "support") {
			seenOth[strings.ToLower(h.name)] = true
			others = append(others, h.name)
		}
	}
	return core, supports, others
}

func splitStudySkillSections(text string) (mainSpan, supportSpan string) {
	mainSpan, supportSpan = text, text
	i := strings.Index(text, "Main Skills")
	if i < 0 {
		return mainSpan, supportSpan
	}
	rest := text[i+len("Main Skills"):]
	if k := strings.Index(rest, " Skills "); k >= 0 {
		return strings.TrimSpace(rest[:k]), strings.TrimSpace(rest[k:])
	}
	if k := strings.Index(rest, " Skills"); k >= 0 {
		return strings.TrimSpace(rest[:k]), strings.TrimSpace(rest[k:])
	}
	return strings.TrimSpace(rest), text
}

func findStudyGemHits(text string) []studyGemHit {
	low := strings.ToLower(text)
	type hit struct {
		start, end int
		g          studyGemHit
	}
	var covered []hit
	for _, g := range studyCatalogGems() {
		needle := strings.ToLower(g.name)
		start := 0
		for {
			i := strings.Index(low[start:], needle)
			if i < 0 {
				break
			}
			i += start
			if !gemNameBoundary(low, i, i+len(needle)) {
				start = i + 1
				continue
			}
			overlap := false
			for _, c := range covered {
				if i < c.end && i+len(needle) > c.start {
					overlap = true
					break
				}
			}
			if !overlap {
				covered = append(covered, hit{start: i, end: i + len(needle), g: studyGemHit{info: g.info, pos: i, name: g.name}})
			}
			start = i + len(needle)
		}
	}
	sort.Slice(covered, func(i, j int) bool { return covered[i].start < covered[j].start })
	out := make([]studyGemHit, 0, len(covered))
	for _, c := range covered {
		out = append(out, c.g)
	}
	return out
}

func gemNameBoundary(low string, start, end int) bool {
	if start > 0 {
		r := low[start-1]
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return false
		}
	}
	if end < len(low) {
		r := low[end]
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return false
		}
	}
	return true
}

func parseLooseNumber(m []string) float64 {
	if len(m) < 2 {
		return 0
	}
	s := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(m[1], ",", "")))
	mult := 1.0
	switch {
	case strings.HasSuffix(s, "k"):
		mult = 1e3
		s = strings.TrimSuffix(s, "k")
	case strings.HasSuffix(s, "m"):
		mult = 1e6
		s = strings.TrimSuffix(s, "m")
	case strings.HasSuffix(s, "b"):
		mult = 1e9
		s = strings.TrimSuffix(s, "b")
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return n * mult
}

func studyMechanicNotes(core string, supports, others []string) string {
	var parts []string
	if core != "" {
		parts = append(parts, "核心技能是 "+core+"。")
	}
	if len(supports) > 0 {
		parts = append(parts, "輔助連繫："+strings.Join(supports, "、")+"。")
	}
	hurts := studyHurts(core, supports)
	if len(hurts) > 0 {
		parts = append(parts, "會傷害機制的輔助（長冷卻／less damage／縮小範圍）："+strings.Join(hurts, "、")+"。")
	}
	if len(others) > 0 {
		parts = append(parts, "同角色還有 "+strings.Join(others, "、")+" 作為協同，不要只抄主技能。")
	}
	parts = append(parts, "這是公開頁上的觀察，用來理解機制，不要整套複製。")
	return strings.Join(parts, "")
}

func discoverLeagueSlug(body []byte) string {
	for _, m := range studyLeagueRe.FindAllStringSubmatch(string(body), 12) {
		slug := m[1]
		if slug == "" || slug == "character" {
			continue
		}
		if strings.Contains(slug, "conqueror") || strings.Contains(slug, "wraeclast") {
			return slug
		}
	}
	for _, m := range studyLeagueRe.FindAllStringSubmatch(string(body), 8) {
		if m[1] != "" && m[1] != "character" {
			return m[1]
		}
	}
	return ""
}
