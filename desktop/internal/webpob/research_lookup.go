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

func researchLooksLikeShockQuery(q string) bool {
	q = strings.TrimSpace(q)
	if q == "" {
		return false
	}
	low := strings.ToLower(q)
	return strings.Contains(q, "感電") || strings.Contains(low, "shock")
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

func normalizeResearchDashes(s string) string {
	s = strings.ReplaceAll(s, "\u2212", "-")
	s = strings.ReplaceAll(s, "\u2013", "-")
	s = strings.ReplaceAll(s, "\u2014", "-")
	s = strings.ReplaceAll(s, "－", "-")
	return s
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
	if strings.Contains(low, "maximum life") || strings.Contains(query, "最大生命") {
		add("maximum life")
		add("to maximum life")
	} else if strings.Contains(query, "生命") && !strings.Contains(query, "魔力") {
		add("maximum life")
	}
	if strings.Contains(low, "projectile") || strings.Contains(query, "投射") {
		add("projectile")
	}
	if queryAsksArea(query) {
		add("area")
		add("area damage")
		add("area of effect")
	}
	if strings.Contains(low, "grenade") || strings.Contains(query, "擲彈") {
		add("grenade")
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
		if !modPoolFitsBase(m.Pool, base) {
			continue
		}
		if modIsDesecratedOrAbyss(m) && !researchLooksLikeDesecratedQuery(query) {
			continue
		}
		blob := strings.ToLower(stat + " " + statW)
		hits := affixFamilyScore(query, needles, blob, stat, m)
		if hits <= 0 && len(needles) > 0 {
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
			if !modPoolFitsBase(m.Pool, base) {
				continue
			}
			if modIsDesecratedOrAbyss(m) && !researchLooksLikeDesecratedQuery(query) {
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
	if impl := strings.TrimSpace(base.Implicit); impl != "" {
		blob := strings.ToLower(impl)
		hits := affixFamilyScore(query, needles, blob, impl, nil)
		if hits > 0 {
			matched = append(matched, row{
				group: "implicit",
				kind:  "I",
				lv:    base.Level,
				stat:  impl,
				hits:  hits + 2,
			})
		}
	}
	if len(matched) == 0 {
		return nil
	}
	byGroup := map[string][]row{}
	for _, r := range matched {
		byGroup[r.group] = append(byGroup[r.group], r)
	}
	type fam struct {
		group string
		rows  []row
		top   int
		hits  int
	}
	var fams []fam
	for g, rows := range byGroup {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].lv > rows[j].lv })
		h := 0
		for _, r := range rows {
			if r.hits > h {
				h = r.hits
			}
		}
		fams = append(fams, fam{group: g, rows: rows, top: rows[0].lv, hits: h})
	}
	sort.SliceStable(fams, func(i, j int) bool {
		if fams[i].hits != fams[j].hits {
			return fams[i].hits > fams[j].hits
		}
		return fams[i].top > fams[j].top
	})
	lowQ := strings.ToLower(query)
	wantLife := strings.Contains(lowQ, "maximum life") || strings.Contains(query, "最大生命") ||
		(strings.Contains(query, "生命") && !strings.Contains(query, "魔力"))
	wantArea := queryAsksArea(query)
	wantGrenade := strings.Contains(lowQ, "grenade") || strings.Contains(query, "擲彈")
	if wantLife {
		var keep []fam
		for _, f := range fams {
			st := strings.ToLower(f.rows[0].stat)
			if strings.Contains(st, "to maximum life") && !strings.Contains(st, "flask") &&
				!strings.Contains(st, "regenerate") {
				keep = append(keep, f)
			}
		}
		if len(keep) > 0 {
			fams = keep
		}
	}
	if wantArea || wantGrenade {
		var keep []fam
		for _, f := range fams {
			st := strings.ToLower(f.rows[0].stat)
			if strings.Contains(st, "cooldown") || (strings.Contains(st, "grenade") && strings.Contains(st, "uses")) {
				continue
			}
			keep = append(keep, f)
		}
		if len(keep) > 0 {
			fams = keep
		}
	}
	if wantArea {
		hasArea := false
		for _, f := range fams {
			if familyIsAreaDamage(f.rows[0].stat) {
				hasArea = true
				break
			}
		}
		if !hasArea {
			var keep []fam
			for _, f := range fams {
				if familyIsUnrelatedProjectileSkill(f.rows[0].stat) {
					continue
				}
				keep = append(keep, f)
			}
			note := fam{
				group: "catalog",
				hits:  1000,
				rows: []row{{
					group: "catalog",
					kind:  "N",
					stat:  base.Name + " has no area-damage affix family in embedded mods",
					statW: base.Name + "（嵌入詞綴目錄沒有範圍傷害家族）",
					hits:  1000,
				}},
			}
			fams = append([]fam{note}, keep...)
		}
	}
	if len(fams) > 4 {
		fams = fams[:4]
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
		if f.group == "catalog" {
			item["catalogNote"] = f.rows[0].stat
			if f.rows[0].statW != "" {
				item["catalogNoteTw"] = f.rows[0].statW
			}
			delete(item, "tiers")
			delete(item, "affix")
		}
		if tw := strings.TrimSpace(base.ZhTw); tw != "" {
			item["zhTw"] = tw
		}
		out = append(out, item)
	}
	return out
}

func queryAsksArea(q string) bool {
	low := strings.ToLower(q)
	return strings.Contains(low, "area") || strings.Contains(q, "範圍") || strings.Contains(q, "范围")
}

func familyIsAreaDamage(stat string) bool {
	low := strings.ToLower(stat)
	if strings.Contains(low, "cooldown") {
		return false
	}
	return strings.Contains(low, "area damage") || strings.Contains(low, "area of effect")
}

func familyIsUnrelatedProjectileSkill(stat string) bool {
	low := strings.ToLower(stat)
	if strings.Contains(low, "level of") && strings.Contains(low, "projectile") {
		return true
	}
	if strings.Contains(low, "additional projectile") {
		return true
	}
	if strings.Contains(low, "grenade") && (strings.Contains(low, "projectile") || strings.Contains(low, "fire")) {
		return true
	}
	return false
}

func researchLooksLikeDesecratedQuery(q string) bool {
	low := strings.ToLower(q)
	return strings.Contains(low, "desecrat") || strings.Contains(q, "褻瀆") ||
		strings.Contains(q, "深淵") || strings.Contains(low, "abyss") ||
		strings.Contains(low, "unveiled")
}

func modIsDesecratedOrAbyss(m *ItemMod) bool {
	if m == nil {
		return false
	}
	id := strings.ToLower(m.ID)
	if strings.Contains(id, "abyss") || strings.Contains(id, "desecr") || strings.Contains(id, "unveiled") {
		return true
	}
	blob := strings.ToLower(m.Affix + " " + m.Group)
	if strings.Contains(blob, "amanamu") || strings.Contains(blob, "ulaman") ||
		strings.Contains(blob, "kurgal") || strings.Contains(blob, "lightless") {
		return true
	}
	for _, wk := range m.WeightKeys {
		t := strings.ToLower(wk.Tag)
		if strings.Contains(t, "amanamu") || strings.Contains(t, "ulaman") ||
			strings.Contains(t, "kurgal") || strings.Contains(t, "unveiled") {
			return true
		}
	}
	return false
}

func affixFamilyScore(query string, needles []string, blob, stat string, m *ItemMod) int {
	score := 0
	lowQ := strings.ToLower(query)
	wantLife := strings.Contains(lowQ, "maximum life") || strings.Contains(query, "最大生命") ||
		(strings.Contains(query, "生命") && !strings.Contains(query, "魔力"))
	wantArea := queryAsksArea(query)
	wantGrenade := strings.Contains(lowQ, "grenade") || strings.Contains(query, "擲彈")
	wantProj := strings.Contains(lowQ, "projectile") || strings.Contains(query, "投射")
	for _, n := range needles {
		if n == "life" && wantLife {
			continue
		}
		if strings.Contains(blob, n) {
			score++
		}
	}
	low := strings.ToLower(stat)
	if wantLife {
		if strings.Contains(low, "to maximum life") &&
			!strings.Contains(low, "regenerate") &&
			!strings.Contains(low, "per second") &&
			!strings.Contains(low, "energy shield") &&
			!strings.Contains(low, "as extra") {
			score += 8
		}
		if strings.Contains(low, "flask") || strings.Contains(low, "charges") {
			score -= 12
		}
		if strings.Contains(low, "regenerate") || strings.Contains(low, "per second") {
			score -= 5
		}
		if strings.Contains(low, "energy shield") {
			score -= 4
		}
	}
	if wantArea {
		if strings.Contains(low, "area damage") {
			score += 10
		}
		if strings.Contains(low, "area of effect") {
			score += 8
		}
		if strings.Contains(low, "cooldown") || strings.Contains(low, "cooldown use") ||
			(strings.Contains(low, "grenade") && strings.Contains(low, "uses")) {
			score -= 8
		}
		if strings.Contains(low, "increased physical damage") ||
			strings.Contains(low, "elemental damage with attacks") {
			score -= 4
		}
	}
	if wantGrenade && !wantArea {
		if strings.Contains(low, "cooldown") || strings.Contains(low, "cooldown use") ||
			(strings.Contains(low, "grenade") && strings.Contains(low, "uses")) {
			score -= 8
		} else if strings.Contains(low, "grenade") {
			score += 6
		}
	}
	if wantProj && strings.Contains(low, "projectile") {
		score += 3
		if strings.Contains(low, "level of all projectile") {
			score += 2
		}
	}
	if strings.Contains(low, "increased physical damage") && strings.Contains(lowQ, "damage") && !wantLife {
		score += 2
	}
	if modIsDesecratedOrAbyss(m) {
		score -= 6
	}
	return score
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
		strings.Count(low, "chapter") + strings.Count(low, "act ") +
		strings.Count(low, "elemental resistance penalties")
	return affixN >= 8 && ruleN == 0
}

func excerptHead(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if n < 1 || len(r) <= n {
		return s
	}
	return string(r[:n])
}

func looksLikeShockUniqueException(s string) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, "instead of shock") ||
		strings.Contains(low, "freeze buildup") ||
		strings.Contains(low, "the three dragons")
}

func shockRuleWindow(s string, at int) string {
	if at < 0 {
		at = 0
	}
	if at >= len(s) {
		return ""
	}
	end := at + 140
	if end > len(s) {
		end = len(s)
	}
	return s[at:end]
}

func looksLikeShockRuleText(s string) bool {
	low := strings.ToLower(s)
	if strings.Contains(low, "shock is an ailment") {
		return true
	}
	if strings.Contains(low, "contributes to chance to shock") {
		return true
	}
	at := 0
	needle := "lightning damage from hits contributes"
	for {
		i := strings.Index(low[at:], needle)
		if i < 0 {
			return false
		}
		i += at
		w := shockRuleWindow(low, i)
		if !strings.Contains(w, "instead of") && !strings.Contains(w, "freeze buildup") &&
			strings.Contains(w, "shock") {
			return true
		}
		at = i + len(needle)
	}
}

func indexShockRule(s string) int {
	low := strings.ToLower(s)
	best := -1
	consider := func(i int) {
		if i < 0 {
			return
		}
		w := shockRuleWindow(low, i)
		if strings.Contains(w, "instead of") || strings.Contains(w, "freeze buildup") {
			return
		}
		if best < 0 || i < best {
			best = i
		}
	}
	consider(strings.Index(low, "shock is an ailment"))
	consider(strings.Index(low, "contributes to chance to shock"))
	at := 0
	needle := "lightning damage from hits contributes"
	for {
		i := strings.Index(low[at:], needle)
		if i < 0 {
			break
		}
		i += at
		w := shockRuleWindow(low, i)
		if !strings.Contains(w, "instead of") && !strings.Contains(w, "freeze buildup") {
			consider(i)
		}
		at = i + len(needle)
	}
	return best
}

func looksLikeUniqueItemDump(s string) bool {
	head := strings.ToLower(excerptHead(s, 480))
	if looksLikeShockUniqueException(head) {
		return true
	}
	if strings.Contains(head, "shock is an ailment") ||
		strings.Contains(head, "elemental resistance penalties") ||
		strings.Contains(head, "contributes to chance to shock") ||
		strings.Contains(head, "characters receive a") {
		return false
	}
	if i := strings.Index(head, "lightning damage from hits contributes"); i >= 0 {
		w := shockRuleWindow(head, i)
		if !strings.Contains(w, "instead of") && !strings.Contains(w, "freeze buildup") {
			return false
		}
	}
	if strings.Contains(head, "related unique") || strings.Contains(head, "unique items") {
		return true
	}
	return strings.Contains(head, "inventory icon") && strings.Contains(head, "unique")
}

func penaltyAmountHits(s string) int {
	n := 0
	for _, a := range []string{"-10", "-20", "-30", "-40", "-50", "-60"} {
		if strings.Contains(s, a) {
			n++
		}
	}
	return n
}

func researchExcerptScore(window, query string) int {
	if strings.TrimSpace(window) == "" {
		return -1000
	}
	low := strings.ToLower(window)
	score := 0
	if looksLikePatchNote(window) {
		score -= 80
	}
	if looksLikeAffixCatalog(window) {
		score -= 70
	}
	if looksLikeUniqueItemDump(window) {
		score -= 90
	}
	if looksLikeShockUniqueException(window) && !looksLikeShockRuleText(window) {
		score -= 80
	}
	if looksLikeShockRuleText(window) {
		score += 40
	}
	for _, a := range []string{
		"contributes to chance to shock",
		"shock is an ailment",
		"elemental resistance penalties",
		"point of progression",
		"after the first",
		"each new act",
	} {
		if strings.Contains(low, a) {
			score += 40
		}
	}
	if researchLooksLikeShockQuery(query) && strings.Contains(low, "cannot inflict") &&
		!looksLikeShockRuleText(window) {
		score -= 20
	}
	for _, a := range []string{
		"contributes to", "resistance penalty", "elemental resistance",
		"chapter", "act 2", "act 3",
	} {
		if strings.Contains(low, a) {
			score += 12
		}
	}
	if n := penaltyAmountHits(window); n >= 3 {
		score += 80 + n*8
	} else if researchLooksLikePenaltyQuery(query) {
		score -= 40
		for _, amt := range []string{"-10", "-20", "-30", "-40", "-50", "-60"} {
			if strings.Contains(window, amt+"%") {
				score += 8
			}
		}
	} else {
		for _, amt := range []string{"-10", "-20", "-30", "-40", "-50", "-60"} {
			if strings.Contains(window, amt+"%") {
				score += 8
			}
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
		start := pullBackToSection(s, byteAt)
		window := s[start:]
		wr := []rune(window)
		if len(wr) > researchExcerptRunes {
			window = string(wr[:researchExcerptRunes])
		}
		cs = append(cs, cand{start: start, score: researchExcerptScore(window, query)})
	}
	add(0)
	low := strings.ToLower(s)
	needles := []string{
		"elemental resistance penalties",
		"point of progression",
		"after the first",
		"act 2",
		"-10%", "-20%", "-30%", "-40%", "-50%", "-60%",
	}
	if researchLooksLikeShockQuery(query) {
		needles = append([]string{
			"shock is an ailment",
			"contributes to chance to shock",
			"lightning damage from hits contributes",
		}, needles...)
	}
	for _, a := range needles {
		at := 0
		al := a
		for {
			i := strings.Index(low[at:], al)
			if i < 0 {
				break
			}
			pos := at + i
			if researchLooksLikeShockQuery(query) {
				w := shockRuleWindow(low, pos)
				if strings.Contains(w, "instead of") || strings.Contains(w, "freeze buildup") {
					at = pos + len(al)
					continue
				}
			}
			add(pos)
			at = pos + len(al)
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
		dump := looksLikeUniqueItemDump(windowAround(s, c.start, 240))
		bestDump := looksLikeUniqueItemDump(windowAround(s, best.start, 240))
		if dump && !bestDump {
			continue
		}
		if !dump && bestDump {
			best = c
			continue
		}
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
	window = skipUniqueDumpPreamble(window, query)
	if best.score < 0 && looksLikeAffixCatalog(window) {
		return ""
	}
	if looksLikeAffixCatalog(window) && researchLooksLikePenaltyQuery(query) {
		return ""
	}
	return strings.TrimSpace(window)
}

func pullBackToSection(s string, at int) int {
	if at <= 0 {
		return 0
	}
	if at > len(s) {
		at = len(s)
	}
	low := strings.ToLower(s)
	for _, m := range []string{
		"elemental resistance penalties",
		"point of progression",
		"lightning damage from hits contributes",
		"contributes to chance to shock",
		"shock is an ailment",
	} {
		if at+len(m) <= len(low) && low[at:at+len(m)] == m {
			return at
		}
	}
	look := at - 900
	if look < 0 {
		look = 0
	}
	region := low[look:at]
	for _, m := range []string{
		"elemental resistance penalties",
		"point of progression",
		"lightning damage from hits contributes",
		"contributes to chance to shock",
		"shock is an ailment",
		"shock is a non-damaging",
		"characters receive a",
	} {
		i := strings.LastIndex(region, m)
		if i >= 0 {
			if m == "characters receive a" {
				rest := s[look+i:]
				if penaltyAmountHits(rest) < 3 && strings.Contains(strings.ToLower(rest), "elemental resistance penalties") {
					if j := strings.Index(strings.ToLower(rest), "elemental resistance penalties"); j >= 0 {
						return look + i + j
					}
				}
			}
			return look + i
		}
	}
	if i := strings.LastIndex(s[look:at], "\n\n"); i >= 0 {
		return look + i + 2
	}
	if i := strings.LastIndex(s[look:at], "\n"); i >= 0 {
		return look + i + 1
	}
	return at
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
