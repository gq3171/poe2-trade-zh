package webpob

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var reClaimedStages = regexp.MustCompile(`(?i)((?:1\s*[-–到至]\s*99.{0,16})?(?:已)?抽查)\s*([0-9]+(?:\s*[/／、,，]\s*[0-9]+)*)`)

func researchLooksLikePenaltyQuery(q string) bool {
	q = strings.TrimSpace(q)
	if q == "" {
		return false
	}
	low := strings.ToLower(q)
	return strings.Contains(q, "懲罰") || strings.Contains(q, "章節抗") ||
		strings.Contains(low, "penalty") || (strings.Contains(low, "chapter") && strings.Contains(low, "resist"))
}

func researchLooksLikeAffixQuery(q string) bool {
	q = strings.TrimSpace(q)
	if q == "" {
		return false
	}
	low := strings.ToLower(q)
	return strings.Contains(low, "affix") || strings.Contains(low, "tier") ||
		strings.Contains(low, "rolled") || strings.Contains(q, "詞綴") ||
		strings.Contains(q, "階層") || strings.Contains(q, "層級") ||
		strings.Contains(q, "骰")
}

func campaignPenaltyTableText() string {
	return "戰役章節元素抗性懲罰（混沌無戰役懲罰），依地區／章節而非角色等級單獨計算：" +
		"Act 1（Lv 1–15）0；Act 2（Lv 16–30）-10；Act 3（Lv 31–44）-20；Act 4（Lv 45–53）-30；" +
		"Act 5（Lv 54–59）-40；Act 5/6（Lv 60–64）-50；地圖／終局（Lv 65+）-60。"
}

func researchPenaltyRule(query string) map[string]any {
	if !researchLooksLikePenaltyQuery(query) {
		return nil
	}
	text := campaignPenaltyTableText()
	return map[string]any{
		"source":   "embedded-calc",
		"kind":     "rule",
		"en":       "Campaign resistance penalty",
		"zhTw":     "章節抗性懲罰",
		"desc":     text,
		"descZhTw": text,
	}
}

func findItemBaseInQuery(query string) *ItemBase {
	ensureBaseCatalog()
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	baseMu.Lock()
	defer baseMu.Unlock()
	var best *ItemBase
	bestN := 0
	for _, b := range baseCatalog {
		if b == nil {
			continue
		}
		for _, name := range []string{b.Name, b.ZhTw, b.Zh} {
			n := strings.TrimSpace(name)
			if n == "" {
				continue
			}
			if !strings.Contains(q, strings.ToLower(n)) {
				continue
			}
			rn := len([]rune(n))
			if rn > bestN {
				best = b
				bestN = rn
			}
		}
	}
	return best
}

func affixQueryNeedles(query string) []string {
	stop := map[string]bool{
		"poe2": true, "affix": true, "affixes": true, "tier": true, "tiers": true,
		"rolled": true, "value": true, "values": true, "the": true, "and": true,
		"or": true, "of": true, "to": true, "on": true, "for": true, "with": true,
		"詞綴": true, "階層": true, "層級": true, "骰值": true,
	}
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || stop[s] || len([]rune(s)) < 3 {
			return
		}
		if seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	low := strings.ToLower(query)
	if strings.Contains(low, "maximum life") || strings.Contains(query, "最大生命") || strings.Contains(query, "生命") {
		add("maximum life")
		add("life")
	}
	if strings.Contains(low, "projectile") || strings.Contains(query, "投射") {
		add("projectile")
	}
	if strings.Contains(low, "area") || strings.Contains(query, "範圍") || strings.Contains(query, "范围") {
		add("area")
	}
	for _, tok := range strings.Fields(low) {
		tok = strings.Trim(tok, ",.;:()[]")
		add(tok)
	}
	return out
}

func researchAffixTiers(query string) []map[string]any {
	if !researchLooksLikeAffixQuery(query) {
		return nil
	}
	base := findItemBaseInQuery(query)
	if base == nil {
		return nil
	}
	ensureItemModCatalog()
	tags := itemSpawnTags(base)
	needles := affixQueryNeedles(query)
	itemModMu.Lock()
	mods := itemModCatalog
	itemModMu.Unlock()
	type row struct {
		group string
		kind  string
		lv    int
		stat  string
		statW string
		hits  int
	}
	var matched []row
	for _, m := range mods {
		if m == nil {
			continue
		}
		k := strings.ToUpper(strings.TrimSpace(m.Kind))
		if k != "P" && k != "S" {
			continue
		}
		if !modSpawnsOn(m, tags) {
			continue
		}
		stat := ""
		if len(m.Stats) > 0 {
			stat = strings.TrimSpace(m.Stats[0])
		}
		statW := ""
		if len(m.StatsTW) > 0 {
			statW = strings.TrimSpace(m.StatsTW[0])
		}
		if stat == "" {
			continue
		}
		blob := strings.ToLower(stat + " " + statW)
		hits := 0
		for _, n := range needles {
			if strings.Contains(blob, n) {
				hits++
			}
		}
		if hits == 0 && len(needles) > 0 {
			continue
		}
		g := strings.TrimSpace(m.Group)
		if g == "" {
			g = m.ID
		}
		lv := m.Level
		if lv < 1 {
			lv = 1
		}
		matched = append(matched, row{group: g, kind: k, lv: lv, stat: stat, statW: statW, hits: hits})
	}
	if len(matched) == 0 && len(needles) > 0 {
		for _, m := range mods {
			if m == nil {
				continue
			}
			k := strings.ToUpper(strings.TrimSpace(m.Kind))
			if k != "P" && k != "S" {
				continue
			}
			if !modSpawnsOn(m, tags) {
				continue
			}
			stat := ""
			if len(m.Stats) > 0 {
				stat = strings.TrimSpace(m.Stats[0])
			}
			if stat == "" {
				continue
			}
			statW := ""
			if len(m.StatsTW) > 0 {
				statW = strings.TrimSpace(m.StatsTW[0])
			}
			g := strings.TrimSpace(m.Group)
			if g == "" {
				g = m.ID
			}
			lv := m.Level
			if lv < 1 {
				lv = 1
			}
			matched = append(matched, row{group: g, kind: k, lv: lv, stat: stat, statW: statW, hits: 0})
		}
	}
	if len(matched) == 0 {
		return nil
	}
	bestHits := 0
	for _, r := range matched {
		if r.hits > bestHits {
			bestHits = r.hits
		}
	}
	byGroup := map[string][]row{}
	for _, r := range matched {
		if bestHits > 0 && r.hits < bestHits {
			continue
		}
		byGroup[r.group] = append(byGroup[r.group], r)
	}
	type fam struct {
		group string
		rows  []row
		top   int
	}
	var fams []fam
	for g, rows := range byGroup {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].lv > rows[j].lv })
		fams = append(fams, fam{group: g, rows: rows, top: rows[0].lv})
	}
	sort.SliceStable(fams, func(i, j int) bool { return fams[i].top > fams[j].top })
	if len(fams) > 3 {
		fams = fams[:3]
	}
	out := make([]map[string]any, 0, len(fams))
	for _, f := range fams {
		levels := make([]int, 0, len(f.rows))
		seenLv := map[int]bool{}
		var tiers []map[string]any
		for _, r := range f.rows {
			if seenLv[r.lv] {
				continue
			}
			seenLv[r.lv] = true
			levels = append(levels, r.lv)
			tier := len(levels)
			rolled := rollCatalogStat(r.stat)
			row := map[string]any{
				"tier":              tier,
				"tierLabel":         "T" + strconv.Itoa(tier),
				"requiredItemLevel": r.lv,
				"range":             r.stat,
			}
			if rolled != "" {
				row["rolled"] = rolled
			}
			if r.statW != "" {
				row["rangeTw"] = r.statW
			}
			tiers = append(tiers, row)
		}
		item := map[string]any{
			"source": "embedded-mods",
			"kind":   "affix",
			"base":   base.Name,
			"family": f.group,
			"affix":  f.rows[0].kind,
			"tiers":  tiers,
		}
		if tw := strings.TrimSpace(base.ZhTw); tw != "" {
			item["zhTw"] = tw
		}
		out = append(out, item)
	}
	return out
}

func researchGenericStatSlug(s string) bool {
	s = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "_", " "))
	parts := strings.Fields(s)
	if len(parts) == 0 {
		return true
	}
	generic := map[string]bool{
		"maximum": true, "increased": true, "added": true, "damage": true,
		"area": true, "projectile": true, "life": true, "mana": true,
		"energy": true, "shield": true, "armour": true, "armor": true,
		"evasion": true, "affix": true, "tier": true, "value": true,
		"rolled": true, "poe2": true, "mail": true, "crossbow": true,
		"chance": true, "values": true, "tiers": true, "affixes": true,
	}
	for _, p := range parts {
		p = strings.Trim(p, ",.;:()[]")
		if p == "" || !generic[p] {
			return false
		}
	}
	return true
}

func looksLikeAffixCatalog(s string) bool {
	low := strings.ToLower(s)
	affixN := strings.Count(low, "adds ") + strings.Count(low, "increased ") +
		strings.Count(low, "to maximum ") + strings.Count(low, "+")
	ruleN := strings.Count(low, "contributes") + strings.Count(low, "ailment") +
		strings.Count(low, "penalty") + strings.Count(low, "cannot inflict") +
		strings.Count(low, "chapter") + strings.Count(low, "act ")
	return affixN >= 8 && ruleN == 0
}

func researchExcerptScore(window, query string) int {
	if strings.TrimSpace(window) == "" {
		return -1000
	}
	low := strings.ToLower(window)
	score := 0
	if looksLikePatchNote(window) {
		score -= 60
	}
	if looksLikeAffixCatalog(window) {
		score -= 50
	}
	for _, a := range []string{
		"contributes to", "is an ailment", "cannot inflict", "cannot shock",
		"resistance penalty", "elemental resistance", "chapter", "act ",
	} {
		if strings.Contains(low, a) {
			score += 25
		}
	}
	for _, n := range []string{"-10", "-20", "-30", "-40", "-50", "-60", "+0"} {
		if strings.Contains(window, n) {
			score += 15
		}
	}
	qhits := 0
	for _, tok := range researchQueryTokens(query) {
		if strings.Contains(low, strings.ToLower(tok)) {
			qhits++
			score += 4
		}
	}
	if qhits == 0 && strings.Contains(low, strings.ToLower(strings.TrimSpace(query))) {
		score += 8
	}
	return score
}

func bestRuleExcerpt(s, query string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= researchExcerptRunes {
		if researchExcerptScore(s, query) < 0 && looksLikeAffixCatalog(s) {
			return ""
		}
		return s
	}
	type cand struct {
		start int
		score int
	}
	var cs []cand
	add := func(byteAt int) {
		if byteAt < 0 {
			byteAt = 0
		}
		if byteAt >= len(s) {
			return
		}
		start := byteAt - 40
		if start < 0 {
			start = 0
		}
		window := s[start:]
		wr := []rune(window)
		if len(wr) > researchExcerptRunes {
			window = string(wr[:researchExcerptRunes])
		}
		cs = append(cs, cand{start: start, score: researchExcerptScore(window, query)})
	}
	add(0)
	low := strings.ToLower(s)
	for _, a := range []string{
		"contributes to", "is an ailment", "cannot inflict", "cannot shock",
		"resistance penalty", "elemental resistance", "act 1", "act 2",
		"-10", "-20", "-30", "-40", "-50", "-60",
	} {
		at := 0
		al := a
		for {
			i := strings.Index(low[at:], al)
			if i < 0 {
				break
			}
			add(at + i)
			at += i + len(al)
			if len(cs) > 24 {
				break
			}
		}
	}
	if at := indexQueryInText(low, query); at >= 0 {
		add(at)
	}
	best := cs[0]
	for _, c := range cs[1:] {
		if c.score > best.score {
			best = c
		}
	}
	window := s[best.start:]
	wr := []rune(window)
	if len(wr) > researchExcerptRunes {
		window = string(wr[:researchExcerptRunes]) + "…"
	}
	window = skipPatchNotesPreamble(window)
	if best.score < 0 && looksLikeAffixCatalog(window) {
		return ""
	}
	if looksLikeAffixCatalog(window) && researchLooksLikePenaltyQuery(query) {
		return ""
	}
	return strings.TrimSpace(window)
}

func findingContradictsExcerpt(finding, excerpt string) bool {
	finding = strings.TrimSpace(finding)
	excerpt = strings.TrimSpace(excerpt)
	if finding == "" || excerpt == "" {
		return false
	}
	f := strings.ToLower(tradify(finding))
	e := strings.ToLower(tradify(excerpt))
	topics := [][]string{
		{"shock", "感電", "inflict shock", "造成感電"},
		{"freeze", "凍結", "inflict freeze"},
		{"ignite", "點燃"},
	}
	neg := func(s string) bool {
		return strings.Contains(s, "cannot") || strings.Contains(s, "can't") ||
			strings.Contains(s, "無法") || strings.Contains(s, "不能") ||
			strings.Contains(s, "不會") || strings.Contains(s, "不可")
	}
	pos := func(s string) bool {
		return strings.Contains(s, "可以") || strings.Contains(s, "能自己") ||
			strings.Contains(s, "自己造成") || strings.Contains(s, " can ")
	}
	for _, topic := range topics {
		inF, inE := false, false
		for _, t := range topic {
			if strings.Contains(f, strings.ToLower(t)) {
				inF = true
			}
			if strings.Contains(e, strings.ToLower(t)) {
				inE = true
			}
		}
		if !inF || !inE {
			continue
		}
		if neg(e) && pos(f) && !neg(f) {
			return true
		}
		if neg(f) && pos(e) && !neg(e) {
			return true
		}
	}
	return false
}

func rewriteUnmeasuredStageClaims(notes string, measured []int) string {
	notes = strings.TrimSpace(notes)
	if notes == "" {
		return notes
	}
	has := map[int]bool{}
	for _, lv := range measured {
		has[lv] = true
	}
	return reClaimedStages.ReplaceAllStringFunc(notes, func(m string) string {
		sub := reClaimedStages.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		var claimed []int
		for _, p := range strings.FieldsFunc(sub[2], func(r rune) bool {
			return r == '/' || r == '／' || r == '、' || r == ',' || r == '，' || r == ' '
		}) {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil || n <= 0 {
				continue
			}
			claimed = append(claimed, n)
		}
		if len(claimed) == 0 {
			return m
		}
		var ok, bad []int
		seen := map[int]bool{}
		for _, n := range claimed {
			if seen[n] {
				continue
			}
			seen[n] = true
			if has[n] {
				ok = append(ok, n)
			} else {
				bad = append(bad, n)
			}
		}
		if len(bad) == 0 {
			return m
		}
		if len(ok) == 0 {
			return "尚未抽查 " + joinInts(bad, "/")
		}
		return "已抽查 " + joinInts(ok, "/") + "；尚未抽查 " + joinInts(bad, "/")
	})
}
