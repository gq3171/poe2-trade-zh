package webpob

import (
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	defaultCatalogLimit = 24
	maxCatalogLimit     = 40
	catalogDescMaxRunes = 140
)

var catalogClassAliases = map[string]string{
	"mercenary": "Mercenary",
	"傭兵":        "Mercenary",
	"佣兵":        "Mercenary",
	"witchhunter":        "Mercenary",
	"witch hunter":       "Mercenary",
	"女巫獵人":               "Mercenary",
	"女巫猎人":               "Mercenary",
	"gemling legionnaire": "Mercenary",
	"古靈軍團":                "Mercenary",
	"古灵军团":                "Mercenary",
	"tactician":           "Mercenary",
	"戰術家":                 "Mercenary",
	"战术家":                 "Mercenary",

	"monk":     "Monk",
	"僧侶":       "Monk",
	"武僧":       "Monk",
	"invoker":  "Monk",
	"祈靈者":      "Monk",
	"祈灵者":      "Monk",
	"acolyte of chayula": "Monk",
	"夏烏拉侍僧":    "Monk",

	"ranger":     "Ranger",
	"遊俠":         "Ranger",
	"游侠":         "Ranger",
	"deadeye":    "Ranger",
	"銳眼":         "Ranger",
	"锐眼":         "Ranger",
	"pathfinder": "Ranger",
	"追獵者":        "Ranger",
	"追猎者":        "Ranger",

	"warrior":   "Warrior",
	"戰士":        "Warrior",
	"战士":        "Warrior",
	"titan":     "Warrior",
	"泰坦":        "Warrior",
	"warbringer": "Warrior",
	"戰爭使者":      "Warrior",
	"战争使者":      "Warrior",
	"smith of kitava": "Warrior",
	"奇塔弗工匠":     "Warrior",

	"witch":         "Witch",
	"女巫":            "Witch",
	"blood mage":    "Witch",
	"血法師":           "Witch",
	"血法师":           "Witch",
	"infernalist":   "Witch",
	"獄火師":           "Witch",
	"狱火师":           "Witch",
	"lich":          "Witch",
	"巫妖":            "Witch",

	"sorceress":   "Sorceress",
	"魔巫":          "Sorceress",
	"女術士":         "Sorceress",
	"女术士":         "Sorceress",
	"stormweaver": "Sorceress",
	"風暴編織者":       "Sorceress",
	"风暴编织者":       "Sorceress",
	"chronomancer": "Sorceress",
	"時空術師":        "Sorceress",
	"时空术师":        "Sorceress",

	"huntress":  "Huntress",
	"女獵人":       "Huntress",
	"女猎人":       "Huntress",
	"amazon":    "Huntress",
	"亞馬遜":       "Huntress",
	"亚马逊":       "Huntress",
	"ritualist": "Huntress",
	"儀式師":       "Huntress",
	"仪式师":       "Huntress",

	"druid":   "Druid",
	"德魯伊":     "Druid",
	"德鲁伊":     "Druid",
	"duelist": "Duelist",
	"決鬥者":     "Duelist",
	"决斗者":     "Duelist",
	"shadow":  "Shadow",
	"暗影刺客":    "Shadow",
	"暗影":      "Shadow",
}

type catalogTagRule struct {
	tag      string
	keywords []string
}

var catalogTagRules = []catalogTagRule{
	{tag: "area", keywords: []string{"area", "aoe", "範圍", "范围", "群攻", "清圖", "清图"}},
	{tag: "projectile", keywords: []string{"projectile", "投射物", "遠程", "远程"}},
	{tag: "melee", keywords: []string{"melee", "近戰", "近战"}},
	{tag: "spell", keywords: []string{"spell", "法術", "法术"}},
	{tag: "attack", keywords: []string{"attack", "攻擊", "攻击"}},
	{tag: "fire", keywords: []string{"fire", "ignite", "火焰", "火傷", "火系", "點燃", "点燃"}},
	{tag: "cold", keywords: []string{"cold", "freeze", "chill", "冰冷", "冰霜", "冰凍", "冰冻", "寒冰"}},
	{tag: "lightning", keywords: []string{"lightning", "shock", "閃電", "闪电", "雷電", "雷电", "感電", "感电"}},
	{tag: "chaos", keywords: []string{"chaos", "poison", "混沌", "中毒", "毒素"}},
	{tag: "physical", keywords: []string{"physical", "bleed", "物理", "流血"}},
	{tag: "minion", keywords: []string{"minion", "summon", "召喚", "召唤", "僕從", "仆从"}},
	{tag: "totem", keywords: []string{"totem", "ballista", "圖騰", "图腾", "砲塔", "炮塔", "炮台"}},
	{tag: "grenade", keywords: []string{"grenade", "擲彈", "掷弹", "手雷"}},
	{tag: "ammunition", keywords: []string{"ammunition", "ammo", "bolt", "rounds", "彈藥", "弹药", "弩箭"}},
	{tag: "persistent", keywords: []string{"persistent", "spirit", "精魂", "持續保留", "持续保留"}},
	{tag: "aura", keywords: []string{"aura", "光環", "光环"}},
	{tag: "buff", keywords: []string{"buff", "增益", "捷"}},
	{tag: "herald", keywords: []string{"herald", "之捷"}},
	{tag: "banner", keywords: []string{"banner", "之旗", "戰旗", "战旗"}},
	{tag: "slam", keywords: []string{"slam", "猛擊", "猛击"}},
	{tag: "strike", keywords: []string{"strike", "打擊", "打击"}},
	{tag: "channelling", keywords: []string{"channelling", "channeling", "引導", "引导"}},
	{tag: "repeatable", keywords: []string{"repeatable", "連發", "连发", "速射"}},
	{tag: "duration", keywords: []string{"duration", "持續時間", "持续时间"}},
	{tag: "payoff", keywords: []string{"payoff", "消耗觸發", "終結", "终结"}},
	{tag: "detonator", keywords: []string{"detonator", "引爆"}},
}

var catalogWeaponKeywords = map[string][]string{
	"crossbow":     {"crossbow", "十字弓", "弩"},
	"bow":          {"bow", "弓"},
	"quarterstaff": {"quarterstaff", "細杖", "细杖", "長杖", "长杖"},
	"spear":        {"spear", "長矛", "长矛"},
	"mace":         {"mace", "錘", "锤"},
	"sword":        {"sword", "劍", "剑"},
	"axe":          {"axe", "斧"},
	"dagger":       {"dagger", "匕首"},
	"claw":         {"claw", "爪"},
	"wand":         {"wand", "法杖"},
	"staff":        {"staff", "長杖", "长杖"},
	"flail":        {"flail", "連枷", "连枷"},
	"sceptre":      {"sceptre", "短杖"},
}

func normalizeCatalogClass(class, ascend string) string {
	for _, raw := range []string{class, ascend} {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if hit, ok := catalogClassAliases[strings.ToLower(s)]; ok {
			return hit
		}
		if hit, ok := catalogClassAliases[s]; ok {
			return hit
		}
		low := strings.ToLower(s)
		for k, v := range catalogClassAliases {
			if len(k) >= 2 && (strings.Contains(low, k) || strings.Contains(s, k)) {
				return v
			}
		}
	}
	return ""
}

func extractCatalogTagFilters(parts ...string) []string {
	blob := strings.ToLower(strings.Join(parts, " "))
	rawBlob := strings.Join(parts, " ")
	if strings.TrimSpace(blob) == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, rule := range catalogTagRules {
		for _, kw := range rule.keywords {
			if strings.Contains(blob, kw) || strings.Contains(rawBlob, kw) {
				if !seen[rule.tag] {
					seen[rule.tag] = true
					out = append(out, rule.tag)
				}
				break
			}
		}
	}
	return out
}

func gemHasClass(g *GemInfo, canonClass string) bool {
	if g == nil || canonClass == "" {
		return true
	}
	for _, c := range g.Cls {
		if strings.EqualFold(strings.TrimSpace(c), canonClass) {
			return true
		}
	}
	return false
}

func gemHasTag(g *GemInfo, tag string) bool {
	if g == nil || tag == "" {
		return false
	}
	low := strings.ToLower(tag)
	for _, t := range g.Tags {
		if strings.EqualFold(strings.TrimSpace(t), low) {
			return true
		}
	}
	for _, st := range g.Stypes {
		if strings.Contains(strings.ToLower(st), low) {
			return true
		}
	}
	return false
}

func gemMatchesWeaponFilter(g *GemInfo, weapon string) bool {
	w := strings.ToLower(strings.TrimSpace(weapon))
	if w == "" {
		return true
	}
	req := weaponRequirementTypes(g)
	blob := strings.ToLower(strings.Join(req, " ") + " " + strings.Join(g.Tags, " ") + " " + g.Desc + " " + g.DescZhTw)
	for canon, kws := range catalogWeaponKeywords {
		matchedFilter := strings.Contains(w, canon)
		if !matchedFilter {
			for _, kw := range kws {
				if strings.Contains(w, kw) || strings.Contains(weapon, kw) {
					matchedFilter = true
					break
				}
			}
		}
		if matchedFilter {
			if strings.Contains(blob, canon) {
				return true
			}
			for _, kw := range kws {
				if strings.Contains(blob, kw) || strings.Contains(g.DescZhTw, kw) {
					return true
				}
			}
			// Crossbow skills in poe2-gems.json use ammunition/grenade/crossbow tags.
			if canon == "crossbow" && (gemHasTag(g, "ammunition") || gemHasTag(g, "grenade")) {
				return true
			}
			return false
		}
	}
	return strings.Contains(blob, w) || strings.Contains(g.DescZhTw, weapon)
}

func isPersistentUtilityGem(g *GemInfo) bool {
	if g == nil {
		return false
	}
	if g.SpiritReserve > 0 {
		return true
	}
	return gemHasTag(g, "persistent") || gemHasTag(g, "aura") || gemHasTag(g, "banner")
}

func conciseCatalogTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		low := strings.ToLower(strings.TrimSpace(t))
		switch low {
		case "", "grants_active_skill", "strength", "dexterity", "intelligence":
			continue
		}
		out = append(out, low)
	}
	return out
}

func trimCatalogDesc(s string, maxRunes int) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " "))
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}

func wantsUtilitySkills(tags []string, raw string) bool {
	for _, t := range tags {
		switch t {
		case "persistent", "aura", "buff", "herald", "banner":
			return true
		}
	}
	low := strings.ToLower(raw)
	return strings.Contains(low, "spirit") || strings.Contains(raw, "精魂") || strings.Contains(raw, "光環") || strings.Contains(raw, "光环")
}

// discoverCatalogActiveSkills lists real embedded PoE2 active skills matching
// the requested class, playstyle/tags, weapon, and optional free-text query.
// It is class-agnostic and reads directly from poe2-gems.json.
func discoverCatalogActiveSkills(class, ascend, playstyle, weapon, query string, offset, limit int) map[string]any {
	ensureGemCatalog()
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = defaultCatalogLimit
	}
	if limit > maxCatalogLimit {
		limit = maxCatalogLimit
	}

	canonClass := normalizeCatalogClass(class, ascend)
	tagFilters := extractCatalogTagFilters(playstyle, weapon, query)
	preferUtility := wantsUtilitySkills(tagFilters, playstyle+" "+query)
	qLow := strings.ToLower(strings.TrimSpace(query))

	type scoredGem struct {
		gem      *GemInfo
		tagHits  int
		textHit  bool
		utility  bool
		hasTier  bool
	}

	var allClassGems []*GemInfo
	tagCounts := map[string]int{}
	for _, g := range allGems() {
		if g == nil || !strings.EqualFold(g.Cat, "active") || strings.TrimSpace(g.En) == "" {
			continue
		}
		if canonClass != "" && !gemHasClass(g, canonClass) {
			continue
		}
		if weapon != "" && !gemMatchesWeaponFilter(g, weapon) {
			continue
		}
		allClassGems = append(allClassGems, g)
		for _, t := range conciseCatalogTags(g.Tags) {
			tagCounts[t]++
		}
	}

	scoreList := func(requireAllTags bool) []scoredGem {
		var rows []scoredGem
		for _, g := range allClassGems {
			hits := 0
			for _, tf := range tagFilters {
				if gemHasTag(g, tf) {
					hits++
				}
			}
			if len(tagFilters) > 0 {
				if requireAllTags && hits < len(tagFilters) {
					continue
				}
				if !requireAllTags && hits == 0 {
					continue
				}
			}
			textHit := false
			if qLow != "" {
				blob := strings.ToLower(g.ID + " " + g.En + " " + g.ZhTw + " " + g.Zh + " " + g.Desc + " " + g.DescZhTw)
				if strings.Contains(blob, qLow) || strings.Contains(g.ZhTw, query) || strings.Contains(g.DescZhTw, query) {
					textHit = true
				} else if len(tagFilters) == 0 {
					// Pure text search with no recognized tag tokens: require text match.
					continue
				}
			}
			rows = append(rows, scoredGem{
				gem:     g,
				tagHits: hits,
				textHit: textHit,
				utility: isPersistentUtilityGem(g),
				hasTier: g.Tier > 0,
			})
		}
		return rows
	}

	scored := scoreList(true)
	if len(scored) == 0 && len(tagFilters) > 1 {
		scored = scoreList(false)
	}
	if len(scored) == 0 && len(tagFilters) > 0 && canonClass != "" {
		// Fall back to all active skills for the class so the Agent still sees real candidates.
		tagFilters = nil
		scored = scoreList(false)
	}

	sort.Slice(scored, func(i, j int) bool {
		a, b := scored[i], scored[j]
		if a.utility != b.utility {
			if preferUtility {
				return a.utility && !b.utility
			}
			return !a.utility && b.utility
		}
		if a.hasTier != b.hasTier {
			return a.hasTier && !b.hasTier
		}
		if a.tagHits != b.tagHits {
			return a.tagHits > b.tagHits
		}
		if a.textHit != b.textHit {
			return a.textHit && !b.textHit
		}
		if a.gem.Tier != b.gem.Tier {
			return a.gem.Tier < b.gem.Tier
		}
		return a.gem.En < b.gem.En
	})

	total := len(scored)
	start := offset
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}

	candidates := make([]map[string]any, 0, end-start)
	for _, sc := range scored[start:end] {
		g := sc.gem
		row := map[string]any{
			"id":   playerSkillID(g),
			"en":   g.En,
			"zhTw": displayNameTW(g),
			"tags": conciseCatalogTags(g.Tags),
		}
		if g.Tier > 0 {
			row["tier"] = g.Tier
		}
		if weap := weaponRequirementTypes(g); len(weap) > 0 {
			row["weaponRequirements"] = weap
		}
		if g.SpiritReserve > 0 {
			row["spiritReserve"] = g.SpiritReserve
		}
		if desc := trimCatalogDesc(scrubForbidden(g.DescZhTw), catalogDescMaxRunes); desc != "" {
			row["descZhTw"] = desc
		}
		candidates = append(candidates, row)
	}

	type tagCount struct {
		tag string
		n   int
	}
	var tc []tagCount
	for t, n := range tagCounts {
		tc = append(tc, tagCount{tag: t, n: n})
	}
	sort.Slice(tc, func(i, j int) bool {
		if tc[i].n != tc[j].n {
			return tc[i].n > tc[j].n
		}
		return tc[i].tag < tc[j].tag
	})
	availTags := make([]string, 0, 16)
	for _, x := range tc {
		availTags = append(availTags, x.tag)
		if len(availTags) >= 16 {
			break
		}
	}

	out := map[string]any{
		"class":         canonClass,
		"matchedTags":   tagFilters,
		"candidates":    candidates,
		"total":         total,
		"offset":        start,
		"limit":         limit,
		"truncated":     end < total,
		"availableTags": availTags,
	}
	return out
}

var uniqueNoiseTokens = map[string]bool{
	"unique": true, "uniques": true, "item": true, "items": true,
	"gear": true, "equipment": true, "傳奇": true, "传奇": true,
	"裝備": true, "装备": true, "all": true, "list": true, "browse": true,
}

var uniqueTokenAliases = map[string][]string{
	"十字弓":   {"crossbow"},
	"弩":     {"crossbow"},
	"弓":     {"bow"},
	"細杖":    {"quarterstaff"},
	"细杖":    {"quarterstaff"},
	"長矛":    {"spear"},
	"长矛":    {"spear"},
	"錘":     {"mace"},
	"锤":     {"mace"},
	"法杖":    {"wand"},
	"長杖":    {"staff"},
	"长杖":    {"staff"},
	"短杖":    {"sceptre"},
	"頭盔":    {"helmet"},
	"头盔":    {"helmet"},
	"胸甲":    {"body armour"},
	"手套":    {"gloves"},
	"鞋子":    {"boots"},
	"腰帶":    {"belt"},
	"腰带":    {"belt"},
	"護符":    {"amulet"},
	"护符":    {"amulet"},
	"項鍊":    {"amulet"},
	"项链":    {"amulet"},
	"戒指":    {"ring"},
	"珠寶":    {"jewel"},
	"珠宝":    {"jewel"},
	"藥劑":    {"flask"},
	"药剂":    {"flask"},
	"符咒":    {"charm"},
	"盾":     {"shield", "buckler"},
	"箭袋":    {"quiver"},
	"物理":    {"physical"},
	"火焰":    {"fire"},
	"冰冷":    {"cold"},
	"閃電":    {"lightning"},
	"闪电":    {"lightning"},
	"混沌":    {"chaos"},
	"元素":    {"elemental"},
	"擲彈":    {"grenade"},
	"掷弹":    {"grenade"},
	"投射物":   {"projectile"},
	"範圍":    {"area"},
	"范围":    {"area"},
	"暴擊":    {"critical"},
	"暴击":    {"critical"},
	"攻速":    {"attack speed"},
	"生命":    {"life"},
	"能量護盾":  {"energy shield"},
	"護盾":    {"energy shield"},
	"護甲":    {"armour"},
	"閃避":    {"evasion"},
	"精魂":    {"spirit"},
	"點燃":    {"ignite"},
	"点燃":    {"ignite"},
	"冰凍":    {"freeze"},
	"冰冻":    {"freeze"},
	"感電":    {"shock"},
	"感电":    {"shock"},
	"流血":    {"bleed"},
	"中毒":    {"poison"},
	"穿透":    {"penetrat", "pierce"},
	"冷卻":    {"cooldown"},
	"冷却":    {"cooldown"},
	"授予技能":  {"grants skill"},
	"技能等級":  {"to level of"},
	"主手":    {"weapon 1"},
	"副手":    {"weapon 2"},
	"helm":  {"helmet"},
	"chest": {"body armour"},
	"body":  {"body armour"},
	"main":  {"weapon 1"},
	"mainhand": {"weapon 1"},
	"offhand":  {"weapon 2"},
	"weapon":   {"weapon 1", "weapon 2"},
}

func tokenizeUniqueQuery(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case ' ', '\t', '\n', '\r', ',', '，', '、', '/', '|', ';', '；', '+', '(', ')', '（', '）':
			return true
		}
		return false
	})
	var out []string
	seen := map[string]bool{}
	for _, p := range parts {
		tok := strings.ToLower(strings.TrimSpace(p))
		if tok == "" || uniqueNoiseTokens[tok] || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out
}

func uniqueTokenMatches(blob, rawBlob, tok string) bool {
	if strings.Contains(blob, tok) || strings.Contains(rawBlob, tok) {
		return true
	}
	if alts, ok := uniqueTokenAliases[tok]; ok {
		for _, a := range alts {
			if strings.Contains(blob, a) {
				return true
			}
		}
	}
	return false
}

func uniqueSlotMatches(g *GemInfo, slotRaw string) bool {
	s := strings.ToLower(strings.TrimSpace(slotRaw))
	if s == "" {
		return true
	}
	sBlob := strings.ToLower(g.Slot + " " + g.Base)
	if strings.Contains(sBlob, s) || strings.Contains(g.Slot+" "+g.Base, slotRaw) {
		return true
	}
	if alts, ok := uniqueTokenAliases[s]; ok {
		for _, a := range alts {
			if strings.Contains(sBlob, a) {
				return true
			}
		}
	}
	// Handle e.g. "ring" matching "Ring 1", "flask" matching "Flask 1", "charm" matching "Charm 1".
	for _, tok := range tokenizeUniqueQuery(slotRaw) {
		if uniqueTokenMatches(sBlob, g.Slot+" "+g.Base, tok) {
			return true
		}
	}
	return false
}

func uniqueGrantedSkill(g *GemInfo) string {
	if g == nil {
		return ""
	}
	for _, line := range g.StatLines {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(l), "grants skill:") {
			return strings.TrimSpace(l[len("Grants Skill:"):])
		}
	}
	return ""
}

func uniqueReqLevel(g *GemInfo) int {
	if g == nil || strings.TrimSpace(g.Base) == "" {
		return 0
	}
	if b := lookupBaseLoose(g.Base); b != nil && b.Level > 0 {
		return b.Level
	}
	return 0
}

func browseCatalogItems(query, slot string, offset, limit int) map[string]any {
	return browseCatalogUniques(query, slot, false, false, offset, limit)
}

func browseCatalogUniques(query, slot string, grantedSkillOnly, allowEmpty bool, offset, limit int) map[string]any {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 16
	}
	if limit > maxCatalogLimit {
		limit = maxCatalogLimit
	}
	tokens := tokenizeUniqueQuery(query)
	slotTrim := strings.TrimSpace(slot)
	if len(tokens) == 0 && slotTrim == "" && !grantedSkillOnly && !allowEmpty {
		return nil
	}

	type scoredUnique struct {
		g     *GemInfo
		score int
	}
	var strictHits []*GemInfo
	var partialHits []scoredUnique

	for _, g := range allUniques() {
		if g == nil || strings.TrimSpace(g.En) == "" || strings.TrimSpace(g.Base) == "" || len(officialUniqueModLines(g)) == 0 {
			continue
		}
		if slotTrim != "" && !uniqueSlotMatches(g, slotTrim) {
			continue
		}
		granted := uniqueGrantedSkill(g)
		if grantedSkillOnly && granted == "" {
			continue
		}
		if len(tokens) == 0 {
			strictHits = append(strictHits, g)
			continue
		}
		rawBlob := g.ID + " " + g.En + " " + g.ZhTw + " " + g.Base + " " + g.Slot + " " + g.Desc + " " + g.DescZhTw
		blob := strings.ToLower(rawBlob)
		matched := 0
		for _, tok := range tokens {
			if uniqueTokenMatches(blob, rawBlob, tok) {
				matched++
			}
		}
		if matched == len(tokens) {
			strictHits = append(strictHits, g)
		} else if matched > 0 && len(tokens) >= 2 {
			partialHits = append(partialHits, scoredUnique{g: g, score: matched})
		}
	}

	var hits []*GemInfo
	matchMode := "all"
	if len(strictHits) > 0 {
		sort.Slice(strictHits, func(i, j int) bool {
			return strictHits[i].En < strictHits[j].En
		})
		hits = strictHits
	} else if len(partialHits) > 0 {
		matchMode = "partial"
		sort.Slice(partialHits, func(i, j int) bool {
			if partialHits[i].score != partialHits[j].score {
				return partialHits[i].score > partialHits[j].score
			}
			return partialHits[i].g.En < partialHits[j].g.En
		})
		hits = make([]*GemInfo, 0, len(partialHits))
		for _, p := range partialHits {
			hits = append(hits, p.g)
		}
	}
	if len(hits) == 0 {
		return nil
	}

	total := len(hits)
	start := offset
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	rows := make([]map[string]any, 0, end-start)
	for _, g := range hits[start:end] {
		row := map[string]any{
			"id":   g.ID,
			"en":   g.En,
			"zhTw": displayNameTW(g),
			"base": g.Base,
			"slot": g.Slot,
		}
		if reqLv := uniqueReqLevel(g); reqLv > 0 {
			row["reqLevel"] = reqLv
		}
		if gs := uniqueGrantedSkill(g); gs != "" {
			row["grantedSkill"] = gs
		}
		if desc := trimCatalogDesc(scrubForbidden(g.DescZhTw), catalogDescMaxRunes); desc != "" {
			row["summary"] = desc
			row["descZhTw"] = desc
		}
		rows = append(rows, row)
	}
	out := map[string]any{
		"ok":        true,
		"operation": OpInspect,
		"kind":      "unique",
		"query":     query,
		"matchMode": matchMode,
		"matches":   rows,
		"total":     total,
		"offset":    start,
		"limit":     limit,
		"truncated": end < total,
	}
	if slotTrim != "" {
		out["slot"] = slotTrim
	}
	if grantedSkillOnly {
		out["grantedSkillOnly"] = true
	}
	return out
}
