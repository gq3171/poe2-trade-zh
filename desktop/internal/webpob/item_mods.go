package webpob

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// SpawnWeight is one ordered generation-weight pair from poe2-item-mods.json `wk`.
// PoE walks these in order; the first tag the item has wins, including weight 0.
type SpawnWeight struct {
	Tag    string
	Weight int
}

// ItemMod is one explicit/implicit/corruption entry from poe2-item-mods.json.
type ItemMod struct {
	ID         string
	Pool       string
	Affix      string
	Kind       string
	Group      string
	Level      int
	Stats      []string
	StatsTW    []string
	Weights    map[string]int
	WeightKeys []SpawnWeight
}

var (
	itemModMu      sync.Mutex
	itemModCatalog []*ItemMod
	itemModTpl     map[string][]*ItemMod
)

var affixNumRe = regexp.MustCompile(`\(?[+\-]?[0-9]+(?:\.[0-9]+)?(?:\s*[-–—~至到]+\s*[+\-]?[0-9]+(?:\.[0-9]+)?)?\)?`)

var itemTypeSpawnTag = map[string]string{
	"Helmet":         "helmet",
	"Body Armour":    "body_armour",
	"Gloves":         "gloves",
	"Boots":          "boots",
	"Belt":           "belt",
	"Amulet":         "amulet",
	"Ring":           "ring",
	"Shield":         "shield",
	"Focus":          "focus",
	"Quiver":         "quiver",
	"Crossbow":       "crossbow",
	"Bow":            "bow",
	"Wand":           "wand",
	"Staff":          "staff",
	"Sceptre":        "sceptre",
	"Spear":          "spear",
	"Dagger":         "dagger",
	"Claw":           "claw",
	"Flail":          "flail",
	"One Hand Sword": "sword",
	"Two Hand Sword": "sword",
	"One Hand Axe":   "axe",
	"Two Hand Axe":   "axe",
	"One Hand Mace":  "mace",
	"Two Hand Mace":  "mace",
	"Quarterstaff":   "warstaff",
	"Jewel":          "jewel",
}

type itemModsFile struct {
	Mods []itemModJSON `json:"mods"`
}

type itemModJSON struct {
	ID  string          `json:"id"`
	P   string          `json:"p"`
	A   string          `json:"a"`
	T   string          `json:"t"`
	G   string          `json:"g"`
	Lv  int             `json:"lv"`
	S   []string        `json:"s"`
	Stw []string        `json:"stw"`
	W   map[string]int  `json:"w"`
	WK  json.RawMessage `json:"wk"`
}

func LoadItemModCatalogFS(root fs.FS) error {
	raw, err := fs.ReadFile(root, "data/poe2-item-mods.json")
	if err != nil {
		return err
	}
	return setItemModCatalog(raw)
}

func ensureItemModCatalog() {
	itemModMu.Lock()
	n := len(itemModCatalog)
	itemModMu.Unlock()
	if n > 0 {
		return
	}
	_ = LoadItemModCatalogFS(embeddedWebPoB())
}

func resetItemModCatalogForTest() {
	itemModMu.Lock()
	itemModCatalog = nil
	itemModTpl = nil
	itemModMu.Unlock()
}

func setItemModCatalog(raw []byte) error {
	itemModMu.Lock()
	defer itemModMu.Unlock()
	if len(itemModCatalog) > 0 {
		return nil
	}
	var file itemModsFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return err
	}
	out := make([]*ItemMod, 0, len(file.Mods))
	tpl := map[string][]*ItemMod{}
	put := func(key string, m *ItemMod) {
		key = strings.TrimSpace(key)
		if key == "" || len([]rune(key)) < 4 {
			return
		}
		tpl[key] = append(tpl[key], m)
	}
	for i := range file.Mods {
		src := file.Mods[i]
		if strings.TrimSpace(src.ID) == "" {
			continue
		}
		m := &ItemMod{
			ID:         src.ID,
			Pool:       strings.TrimSpace(src.P),
			Affix:      src.A,
			Kind:       src.T,
			Group:      strings.TrimSpace(src.G),
			Level:      src.Lv,
			Stats:      append([]string(nil), src.S...),
			StatsTW:    append([]string(nil), src.Stw...),
			Weights:    src.W,
			WeightKeys: parseSpawnWeightKeys(src.WK),
		}
		out = append(out, m)
		for _, line := range m.Stats {
			put(affixTemplate(line), m)
		}
		for _, line := range m.StatsTW {
			put(affixTemplate(line), m)
		}
	}
	itemModCatalog = out
	itemModTpl = tpl
	return nil
}

func affixTemplate(s string) string {
	s = tradify(strings.TrimSpace(s))
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "％", "%")
	s = strings.ReplaceAll(s, "+", "")
	s = strings.ReplaceAll(s, "critical strike chance", "critical hit chance")
	s = strings.ReplaceAll(s, "critical strike multiplier", "critical damage bonus")
	s = strings.ReplaceAll(s, "crit strike chance", "critical hit chance")
	s = strings.ReplaceAll(s, "to level of projectile skills", "to level of all projectile skills")
	s = affixNumRe.ReplaceAllString(s, "#")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || r == '(' || r == ')' || r == '（' || r == '）' || r == ',' || r == '，' || r == '"' {
			continue
		}
		b.WriteRune(r)
	}
	t := b.String()
	t = strings.ReplaceAll(t, "criticalstrikechance", "criticalhitchance")
	t = strings.ReplaceAll(t, "criticalstrikemultiplier", "criticaldamagebonus")
	t = strings.ReplaceAll(t, "levelofprojectileskills", "levelofallprojectileskills")
	return t
}

func itemSpawnTags(base *ItemBase) []string {
	if base == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(t string) {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
	}
	add(itemTypeSpawnTag[base.Type])
	for _, t := range base.Tags {
		add(t)
	}
	return out
}

func parseSpawnWeightKeys(raw json.RawMessage) []SpawnWeight {
	raw = bytesTrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var rows [][]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil
	}
	out := make([]SpawnWeight, 0, len(rows))
	for _, row := range rows {
		if len(row) < 2 {
			continue
		}
		tag := strings.ToLower(strings.TrimSpace(asString(row[0])))
		if tag == "" {
			continue
		}
		out = append(out, SpawnWeight{Tag: tag, Weight: anyInt(row[1])})
	}
	return out
}

func anyInt(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	default:
		n, _ := strconv.Atoi(strings.TrimSpace(asString(v)))
		return n
	}
}

func tagSetOf(tags []string) map[string]bool {
	out := map[string]bool{}
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" {
			out[t] = true
		}
	}
	return out
}

func firstSpawnHit(m *ItemMod, tags []string) (tag string, weight int, hit bool) {
	if m == nil {
		return "", 0, false
	}
	set := tagSetOf(tags)
	if len(m.WeightKeys) > 0 {
		for _, kw := range m.WeightKeys {
			if kw.Tag == "default" {
				return kw.Tag, kw.Weight, true
			}
			if set[kw.Tag] {
				return kw.Tag, kw.Weight, true
			}
		}
		return "", 0, false
	}
	if len(m.Weights) == 0 {
		return "", 0, false
	}
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if w, ok := m.Weights[t]; ok {
			return t, w, true
		}
	}
	if w, ok := m.Weights["default"]; ok {
		return "default", w, true
	}
	return "", 0, false
}

func modSpawnsOn(m *ItemMod, tags []string) bool {
	_, w, hit := firstSpawnHit(m, tags)
	return hit && w > 0
}

func modPoolFitsBase(pool string, base *ItemBase) bool {
	pool = strings.ToLower(strings.TrimSpace(pool))
	if pool == "" || pool == "item" {
		return true
	}
	if base == nil {
		return false
	}
	t := strings.ToLower(strings.TrimSpace(base.Type))
	switch pool {
	case "flask":
		return strings.Contains(t, "flask")
	case "charm":
		return strings.Contains(t, "charm")
	case "jewel":
		return strings.Contains(t, "jewel")
	default:
		return false
	}
}

func skipAffixSlot(slot string) bool {
	s := strings.ToLower(strings.TrimSpace(slot))
	return s == "" || strings.Contains(s, "jewel") || strings.Contains(s, "flask") ||
		strings.Contains(s, "charm") || strings.Contains(s, "socket")
}

func skipAffixLine(line string) bool {
	s := strings.TrimSpace(line)
	if s == "" || s == "--------" {
		return true
	}
	if isExtraAffixSlotLine(s) {
		return true
	}
	low := strings.ToLower(s)
	if strings.HasPrefix(low, "rarity:") || strings.HasPrefix(low, "requires") ||
		strings.HasPrefix(low, "sockets:") || strings.HasPrefix(low, "quality:") ||
		strings.HasPrefix(low, "item level:") || strings.HasPrefix(low, "rune:") ||
		strings.HasPrefix(low, "grants skill") || strings.HasPrefix(low, "corrupted") ||
		strings.HasPrefix(low, "{") {
		return true
	}
	if strings.HasPrefix(s, "需求") || strings.HasPrefix(s, "品質") || strings.HasPrefix(s, "物品等級") {
		return true
	}
	if isRawBaseStatLine(s) {
		return true
	}
	return !isItemModLine(s)
}

var (
	reAttacksPerSecond = regexp.MustCompile(`(?i)^\d+(\.\d+)?\s+attacks?\s+per\s+second$`)
	reRawDamageRange   = regexp.MustCompile(`(?i)^\d+(\.\d+)?\s*[-–]\s*\d+(\.\d+)?\s+(physical|fire|cold|lightning|chaos)?\s*damage$`)
	reRawCritChance    = regexp.MustCompile(`(?i)^\d+(\.\d+)?%\s+critical\s+strike\s+chance$`)
)

func isRawBaseStatLine(line string) bool {
	s := strings.TrimSpace(line)
	if s == "" {
		return false
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "increased") || strings.Contains(low, "reduced") ||
		strings.Contains(low, "more ") || strings.Contains(low, "less ") ||
		strings.HasPrefix(low, "adds ") || strings.HasPrefix(low, "added ") {
		return false
	}
	if reAttacksPerSecond.MatchString(low) || strings.HasPrefix(low, "attacks per second:") {
		return true
	}
	if reRawDamageRange.MatchString(low) {
		return true
	}
	if reRawCritChance.MatchString(low) || strings.HasPrefix(low, "critical strike chance:") {
		return true
	}
	switch {
	case strings.HasPrefix(low, "armour:"), strings.HasPrefix(low, "armor:"),
		strings.HasPrefix(low, "evasion"), strings.HasPrefix(low, "energy shield:"),
		strings.HasPrefix(low, "weapon range"), strings.HasPrefix(low, "block chance:"):
		return true
	}
	return false
}

func itemWriteFingerprint(it Item) string {
	slot := normalizeEquipmentSlot(it.Slot)
	base := itemDeclaredBase(it.Lines)
	if base == "" {
		base = itemRareName(it.Lines)
	}
	mods := itemExplicitModLines(it.Lines)
	return strings.ToLower(strings.TrimSpace(slot) + "|" + strings.TrimSpace(base) + "|" + strings.Join(mods, "|"))
}

func itemExplicitModLines(lines []string) []string {
	var out []string
	for _, line := range lines {
		if skipAffixLine(line) {
			continue
		}
		out = append(out, strings.TrimSpace(line))
	}
	return out
}

func itemRarityIsUnique(lines []string) bool {
	return itemRarityKind(lines) == "unique"
}

func itemRarityKind(lines []string) string {
	rarity, _, _ := itemHeaderParts(lines)
	r := strings.ToLower(strings.TrimSpace(rarity))
	switch {
	case r == "unique" || r == "傳奇" || r == "传奇":
		return "unique"
	case r == "magic" || r == "魔法":
		return "magic"
	case r == "normal" || r == "普通":
		return "normal"
	default:
		return "rare"
	}
}

var extraAffixSlotRe = regexp.MustCompile(`(?i)([+\-]\d+)\s+(Prefix|Suffix)\s+Modifier allowed`)

func isExtraAffixSlotLine(line string) bool {
	return extraAffixSlotRe.MatchString(strings.TrimSpace(line))
}

func extraAffixSlotsFromText(text string) (prefixes, suffixes int) {
	for _, m := range extraAffixSlotRe.FindAllStringSubmatch(text, -1) {
		if len(m) < 3 {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		switch strings.ToLower(m[2]) {
		case "prefix":
			prefixes += n
		case "suffix":
			suffixes += n
		}
	}
	return prefixes, suffixes
}

func affixCountLimits(it Item, base *ItemBase) (prefixes, suffixes int) {
	switch itemRarityKind(it.Lines) {
	case "unique":
		return 99, 99
	case "magic":
		prefixes, suffixes = 1, 1
	case "normal":
		return 0, 0
	default:
		prefixes, suffixes = 3, 3
	}
	blob := strings.Join(it.Lines, "\n")
	if base != nil && strings.TrimSpace(base.Implicit) != "" {
		blob += "\n" + base.Implicit
	}
	dp, ds := extraAffixSlotsFromText(blob)
	prefixes += dp
	suffixes += ds
	if prefixes < 0 {
		prefixes = 0
	}
	if suffixes < 0 {
		suffixes = 0
	}
	return prefixes, suffixes
}

func formatAffixBucketTW(n, max int, lines []string) string {
	inner := "[]"
	if len(lines) > 0 {
		inner = "[" + strings.Join(lines, "、") + "]"
	}
	return strconv.Itoa(n) + "/" + strconv.Itoa(max) + "：" + inner
}

func affixKindOnBase(line string, tags []string) string {
	mods := matchItemMods(line)
	fallback := ""
	for _, m := range mods {
		if m == nil {
			continue
		}
		k := strings.ToUpper(strings.TrimSpace(m.Kind))
		if k != "P" && k != "S" {
			continue
		}
		if fallback == "" {
			fallback = k
		}
		if modSpawnsOn(m, tags) {
			return k
		}
	}
	return fallback
}

func formatAffixNum(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatAffixUnion(union [][2]float64) string {
	parts := make([]string, 0, len(union))
	for _, u := range union {
		if u[0] == u[1] {
			parts = append(parts, formatAffixNum(u[0]))
		} else {
			parts = append(parts, "("+formatAffixNum(u[0])+"-"+formatAffixNum(u[1])+")")
		}
	}
	return strings.Join(parts, " to ")
}

func affixLegalRangeOnBase(line string, tags []string) string {
	return strings.Join(affixLegalTiersOnBase(line, tags), "; ")
}

func rollCatalogStat(stat string) string {
	s := strings.TrimSpace(stat)
	if s == "" {
		return ""
	}
	return affixCatalogRangeRe.ReplaceAllStringFunc(s, func(raw string) string {
		rs := extractAffixRanges(raw)
		if len(rs) == 0 {
			return raw
		}
		mid := (rs[0][0] + rs[0][1]) / 2
		out := formatAffixNum(mid)
		if strings.Contains(raw, "+") && !strings.HasPrefix(out, "+") && !strings.HasPrefix(out, "-") {
			out = "+" + out
		}
		return out
	})
}

func affixLooksMinion(t string) bool {
	t = strings.ToLower(strings.TrimSpace(t))
	if t == "" {
		return false
	}
	for _, kw := range []string{"minion", "召唤", "召喚", "仆从", "僕從", "魔侍", "spectre", "skeleton"} {
		if strings.Contains(t, kw) {
			return true
		}
	}
	return false
}

func affixStatFamilies(s string) []string {
	t := affixTemplate(s)
	if t == "" {
		return nil
	}
	var out []string
	add := func(f string, ok bool) {
		if !ok {
			return
		}
		for _, have := range out {
			if have == f {
				return
			}
		}
		out = append(out, f)
	}
	add("minion", affixLooksMinion(t))
	add("life", strings.Contains(t, "maximumlife") || strings.Contains(t, "tolife") || (strings.Contains(t, "life") && !affixLooksMinion(t)))
	add("resist", strings.Contains(t, "resistance") || strings.Contains(t, "allresistan"))
	add("fire", strings.Contains(t, "fire"))
	add("cold", strings.Contains(t, "cold"))
	add("lightning", strings.Contains(t, "lightning"))
	add("chaos", strings.Contains(t, "chaos"))
	add("damage", strings.Contains(t, "damage") && !affixLooksMinion(t))
	add("attackspeed", strings.Contains(t, "attackspeed"))
	add("critical", strings.Contains(t, "critical"))
	add("attributes", strings.Contains(t, "strength") || strings.Contains(t, "dexterity") || strings.Contains(t, "intelligence") ||
		strings.Contains(t, "allattributes") || strings.Contains(t, "toallattributes") || strings.Contains(t, "tostrength") ||
		strings.Contains(t, "todexterity") || strings.Contains(t, "tointelligence"))
	add("armour", strings.Contains(t, "armour") || strings.Contains(t, "armor"))
	add("evasion", strings.Contains(t, "evasion"))
	return out
}

func affixRelatedScore(refused, candidate string) int {
	rt := affixTemplate(refused)
	ct := affixTemplate(candidate)
	if ct == "" {
		return 0
	}
	if affixLooksMinion(ct) && !affixLooksMinion(rt) {
		return 0
	}
	score := 0
	if rt != "" {
		stripped := strings.ReplaceAll(rt, "toattacks", "")
		stripped = strings.ReplaceAll(stripped, "toattack", "")
		if stripped != rt && stripped != "" && (ct == stripped || strings.Contains(ct, stripped) || strings.Contains(stripped, ct)) {
			score = 100
		}
		if affixLooksSkillLevel(rt) && affixLooksSkillLevel(ct) {
			score += 120
			for _, sub := range []string{"projectile", "melee", "spell", "minion", "trap", "fire", "cold", "lightning", "chaos", "physical"} {
				if strings.Contains(rt, sub) && strings.Contains(ct, sub) {
					score += 60
				}
			}
			if (strings.Contains(rt, "crossbow") || strings.Contains(rt, "bow") || strings.Contains(rt, "quiver")) && strings.Contains(ct, "projectile") {
				score += 60
			}
		}
		for _, kw := range []string{"firedamage", "colddamage", "lightningdamage", "physicaldamage", "chaosdamage", "maximumlife", "fireresistance", "coldresistance", "lightningresistance", "attackspeed", "armour", "evasion"} {
			if strings.Contains(rt, kw) && strings.Contains(ct, kw) {
				score += 80
			}
		}
	}
	rf := affixStatFamilies(refused)
	cf := affixStatFamilies(candidate)
	for _, a := range rf {
		if a == "minion" && !affixLooksMinion(rt) {
			continue
		}
		for _, b := range cf {
			if a == b {
				score += 80
			}
		}
	}
	return score
}

func affixRoleBucket(rolled string) string {
	t := affixTemplate(rolled)
	if affixLooksMinion(t) {
		return "minion"
	}
	switch {
	case strings.Contains(t, "firedamage"), strings.Contains(t, "colddamage"), strings.Contains(t, "lightningdamage"),
		strings.Contains(t, "physicaldamage"), strings.Contains(t, "chaosdamage"), strings.Contains(t, "increaseddamage"),
		strings.Contains(t, "attackspeed"), strings.Contains(t, "castspeed"), strings.Contains(t, "criticalstrikemultiplier"),
		strings.Contains(t, "criticalstrikechance"), strings.Contains(t, "criticalhitchance"),
		strings.Contains(t, "criticaldamagebonus"), strings.Contains(t, "accuracy"),
		strings.Contains(t, "levelofall"):
		return "damage"
	case strings.Contains(t, "maximumlife"), strings.Contains(t, "maximumenergyshield"), strings.Contains(t, "toarmour"),
		strings.Contains(t, "toevasion"), strings.Contains(t, "increasedarmour"), strings.Contains(t, "increasedevasion"),
		strings.Contains(t, "armourandevasion"), strings.Contains(t, "energyshield"), strings.Contains(t, "block"):
		return "defense"
	case strings.Contains(t, "fireresistance"), strings.Contains(t, "coldresistance"), strings.Contains(t, "lightningresistance"),
		strings.Contains(t, "chaosresistance"), strings.Contains(t, "allresistan"):
		return "resist"
	case strings.Contains(t, "strength"), strings.Contains(t, "dexterity"), strings.Contains(t, "intelligence"),
		strings.Contains(t, "allattributes"), strings.Contains(t, "toallattributes"):
		return "attributes"
	default:
		return "other"
	}
}

func affixBuildRoleScore(rolled string) int {
	switch affixRoleBucket(rolled) {
	case "damage":
		return 40
	case "defense":
		return 35
	case "resist":
		return 35
	case "attributes":
		return 35
	case "minion":
		return 0
	default:
		return 0
	}
}

func legalRolledAffixesOnBase(base *ItemBase, refusedLine string, limit int) []string {
	return legalRolledAffixesOnBaseAtLevel(base, refusedLine, limit, 0)
}

func legalRolledSuffixesOnBaseAtLevel(base *ItemBase, refusedLine string, limit, charLevel int) []string {
	return legalRolledAffixesOnBaseAtLevelKind(base, refusedLine, limit, charLevel, "S")
}

func legalRolledPrefixesOnBaseAtLevel(base *ItemBase, refusedLine string, limit, charLevel int) []string {
	return legalRolledAffixesOnBaseAtLevelKind(base, refusedLine, limit, charLevel, "P")
}

func affixResistKind(rolled string) string {
	t := affixTemplate(rolled)
	switch {
	case strings.Contains(t, "lightningresistance"):
		return "lightning"
	case strings.Contains(t, "fireresistance"):
		return "fire"
	case strings.Contains(t, "coldresistance"):
		return "cold"
	case strings.Contains(t, "chaosresistance"):
		return "chaos"
	default:
		return ""
	}
}

func catalogSuffixResistExamples(base *ItemBase, charLevel int) map[string]string {
	if base == nil {
		return nil
	}
	ensureItemModCatalog()
	tags := itemSpawnTags(base)
	type hit struct {
		line string
		lvl  int
		mag  float64
	}
	best := map[string]hit{}
	itemModMu.Lock()
	mods := itemModCatalog
	itemModMu.Unlock()
	for _, m := range mods {
		if m == nil || strings.ToUpper(strings.TrimSpace(m.Kind)) != "S" {
			continue
		}
		if charLevel > 0 && m.Level > charLevel {
			continue
		}
		if !modSpawnsOn(m, tags) {
			continue
		}
		stat := ""
		for _, s := range m.Stats {
			if strings.TrimSpace(s) != "" {
				stat = s
				break
			}
		}
		if stat == "" {
			continue
		}
		rolled := rollCatalogStat(stat)
		if rolled == "" || affixLineIsCatalogRange(rolled) {
			continue
		}
		k := affixResistKind(rolled)
		if k == "" {
			continue
		}
		mag := 0.0
		for _, r := range extractAffixRanges(stat) {
			mag += r[1]
		}
		prev, ok := best[k]
		if !ok || m.Level > prev.lvl || (m.Level == prev.lvl && mag > prev.mag) {
			best[k] = hit{line: rolled, lvl: m.Level, mag: mag}
		}
	}
	out := make(map[string]string, len(best))
	for k, h := range best {
		out[k] = h.line
	}
	return out
}

func missingElementalResistKinds(calc LiveCalc) []string {
	if !calcLooksLive(calc) {
		return []string{"fire", "cold", "lightning"}
	}
	var out []string
	if calc.FireRes < elementalResCap {
		out = append(out, "fire")
	}
	if calc.ColdRes < elementalResCap {
		out = append(out, "cold")
	}
	if calc.LightningRes < elementalResCap {
		out = append(out, "lightning")
	}
	return out
}

func suffixIsCappedElementalResist(rolled string, calc LiveCalc) bool {
	if !calcLooksLive(calc) {
		return false
	}
	switch affixResistKind(rolled) {
	case "fire":
		return calc.FireRes >= elementalResCap
	case "cold":
		return calc.ColdRes >= elementalResCap
	case "lightning":
		return calc.LightningRes >= elementalResCap
	default:
		return false
	}
}

func suffixPriorityWhenEleCapped(rolled string) int {
	t := affixTemplate(rolled)
	switch {
	case affixResistKind(rolled) == "chaos":
		return 6
	case strings.Contains(t, "attackspeed"):
		return 5
	case strings.Contains(t, "criticalstrikemultiplier"), strings.Contains(t, "criticalstrikechance"),
		strings.Contains(t, "criticalhitchance"), strings.Contains(t, "criticaldamagebonus"),
		strings.Contains(t, "critical"):
		return 4
	case affixRoleBucket(rolled) == "attributes":
		return 3
	case strings.Contains(t, "accuracy"):
		return 2
	case affixRoleBucket(rolled) == "damage":
		return 1
	default:
		return 0
	}
}

func legalSuffixExamplesCoveringResists(base *ItemBase, charLevel int, calc LiveCalc) []string {
	const limit = 7
	ranked := legalRolledSuffixesOnBaseAtLevel(base, "", 16, charLevel)
	resists := catalogSuffixResistExamples(base, charLevel)
	out := make([]string, 0, limit)
	seen := map[string]bool{}
	add := func(s string) {
		if s == "" || seen[s] || len(out) >= limit {
			return
		}
		if suffixIsCappedElementalResist(s, calc) {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	missing := missingElementalResistKinds(calc)
	for _, k := range missing {
		add(resists[k])
	}
	add(resists["chaos"])
	if calcLooksLive(calc) && len(missing) == 0 {
		sort.SliceStable(ranked, func(i, j int) bool {
			pi, pj := suffixPriorityWhenEleCapped(ranked[i]), suffixPriorityWhenEleCapped(ranked[j])
			return pi > pj
		})
	}
	for _, s := range ranked {
		add(s)
	}
	return out
}

func attachLegalAffixExamples(row map[string]any, base *ItemBase, charLevel int) {
	attachLegalAffixExamplesCalc(row, base, charLevel, LiveCalc{})
}

func attachLegalAffixExamplesCalc(row map[string]any, base *ItemBase, charLevel int, calc LiveCalc) {
	if row == nil || base == nil {
		return
	}
	prefs := legalRolledPrefixesOnBaseAtLevel(base, "", 4, charLevel)
	sfx := legalSuffixExamplesCoveringResists(base, charLevel, calc)
	if len(prefs) > 0 {
		row["legalPrefixes"] = append([]string(nil), prefs...)
	}
	if len(sfx) > 0 {
		row["legalSuffixes"] = append([]string(nil), sfx...)
	}
}

func legalPrefixSuffixHintTW(prefs, sfx []string) string {
	var parts []string
	if len(prefs) > 0 {
		parts = append(parts, "此欄可寫前綴例如："+strings.Join(prefs, "；"))
	}
	if len(sfx) > 0 {
		parts = append(parts, "此欄可寫後綴例如："+strings.Join(sfx, "；"))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "。") + "。請用這些成品詞綴一次寫入（護符／戒指／腰帶尤其不要對同一格重寫幾十次）。"
}

func legalRolledAffixesOnBaseAtLevel(base *ItemBase, refusedLine string, limit, charLevel int) []string {
	return legalRolledAffixesOnBaseAtLevelKind(base, refusedLine, limit, charLevel, "")
}

func legalRolledAffixesOnBaseAtLevelKind(base *ItemBase, refusedLine string, limit, charLevel int, wantKind string) []string {
	if base == nil || limit <= 0 {
		return nil
	}
	ensureItemModCatalog()
	tags := itemSpawnTags(base)
	exclude := affixGroupOnBase(refusedLine, tags)
	type hit struct {
		group  string
		rolled string
		kind   string
		score  int
		role   int
		lvl    int
		mag    float64
	}
	best := map[string]hit{}
	itemModMu.Lock()
	mods := itemModCatalog
	itemModMu.Unlock()
	for _, m := range mods {
		if m == nil {
			continue
		}
		k := strings.ToUpper(strings.TrimSpace(m.Kind))
		if k != "P" && k != "S" {
			continue
		}
		if wantKind != "" && k != strings.ToUpper(wantKind) {
			continue
		}
		if charLevel > 0 && m.Level > charLevel {
			continue
		}
		if !modSpawnsOn(m, tags) {
			continue
		}
		g := strings.TrimSpace(m.Group)
		if g != "" && g == exclude {
			continue
		}
		if g == "" {
			g = m.ID
		}
		stat := ""
		for _, s := range m.Stats {
			if strings.TrimSpace(s) != "" {
				stat = s
				break
			}
		}
		if stat == "" {
			continue
		}
		rolled := rollCatalogStat(stat)
		if rolled == "" || affixLineIsCatalogRange(rolled) {
			continue
		}
		mag := 0.0
		for _, r := range extractAffixRanges(stat) {
			mag += r[1]
		}
		score := affixRelatedScore(refusedLine, rolled)
		role := affixBuildRoleScore(rolled)
		if affixLooksMinion(affixTemplate(rolled)) && !affixLooksMinion(affixTemplate(refusedLine)) {
			score = 0
			role = 0
		}
		prev, ok := best[g]
		better := !ok ||
			score > prev.score ||
			(score == prev.score && m.Level > prev.lvl) ||
			(score == prev.score && m.Level == prev.lvl && role > prev.role) ||
			(score == prev.score && m.Level == prev.lvl && role == prev.role && mag > prev.mag)
		if better {
			best[g] = hit{group: g, rolled: rolled, kind: affixRoleBucket(rolled), score: score, role: role, lvl: m.Level, mag: mag}
		}
	}
	rows := make([]hit, 0, len(best))
	for _, h := range best {
		rows = append(rows, h)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].score != rows[j].score {
			return rows[i].score > rows[j].score
		}
		if rows[i].role != rows[j].role {
			return rows[i].role > rows[j].role
		}
		if rows[i].lvl != rows[j].lvl {
			return rows[i].lvl > rows[j].lvl
		}
		if rows[i].mag != rows[j].mag {
			return rows[i].mag > rows[j].mag
		}
		return rows[i].rolled < rows[j].rolled
	})
	out := make([]string, 0, limit)
	seen := map[string]bool{}
	bucketN := map[string]int{}
	addHit := func(h hit) {
		if len(out) >= limit || seen[h.rolled] {
			return
		}
		seen[h.rolled] = true
		bucketN[h.kind]++
		out = append(out, h.rolled)
	}
	refusedMinion := affixLooksMinion(affixTemplate(refusedLine))
	related := 0
	for _, h := range rows {
		if h.score <= 0 {
			continue
		}
		if h.kind == "minion" && !refusedMinion {
			continue
		}
		before := len(out)
		addHit(h)
		if len(out) > before {
			related++
		}
		if related >= 2 {
			break
		}
	}
	// Fallback high-value combat/defense rolls when the refused line has no
	// family match: Life / Elemental Resistance / Attributes, then damage.
	// Never lead with niche Minion mods for a non-minion request.
	for _, want := range []string{"defense", "resist", "attributes", "damage"} {
		n := 0
		seenResist := map[string]bool{}
		for _, h := range rows {
			if h.kind != want {
				continue
			}
			if h.kind == "minion" && !refusedMinion {
				continue
			}
			rk := ""
			if want == "resist" {
				rk = affixResistKind(h.rolled)
				if rk != "" && seenResist[rk] {
					continue
				}
			}
			before := len(out)
			addHit(h)
			if len(out) > before {
				n++
				if rk != "" {
					seenResist[rk] = true
				}
			}
			if want == "resist" {
				if len(seenResist) >= 4 {
					break
				}
				continue
			}
			if n >= 2 {
				break
			}
		}
	}
	for _, h := range rows {
		if h.kind == "minion" && !refusedMinion {
			continue
		}
		addHit(h)
	}
	return out
}

func affixLegalTiersOnBase(line string, tags []string) []string {
	tpl := affixTemplate(line)
	mods := matchItemMods(line)
	seen := map[string]bool{}
	var tiers []string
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
		for _, stat := range m.Stats {
			if affixTemplate(stat) != tpl {
				continue
			}
			ranges := extractAffixRanges(stat)
			if len(ranges) == 0 {
				continue
			}
			s := formatAffixUnion(ranges)
			if s == "" || seen[s] {
				continue
			}
			seen[s] = true
			tiers = append(tiers, s)
		}
	}
	return tiers
}

func matchItemMods(line string) []*ItemMod {
	ensureItemModCatalog()
	tpl := affixTemplate(line)
	if tpl == "" || len([]rune(tpl)) < 4 {
		return nil
	}
	itemModMu.Lock()
	defer itemModMu.Unlock()
	return itemModTpl[tpl]
}

func affixCanRollOnBase(line string, tags []string) (ok bool, matched bool) {
	ok, matched, _ = affixCanRollOnBaseDetail(line, tags)
	return ok, matched
}

func affixCanRollOnBaseDetail(line string, tags []string) (ok bool, matched bool, outOfRange bool) {
	mods := matchItemMods(line)
	if len(mods) == 0 {
		return false, false, false
	}
	tpl := affixTemplate(line)
	spawned := false
	for _, m := range mods {
		if !modSpawnsOn(m, tags) {
			continue
		}
		spawned = true
		for _, stat := range append(append([]string(nil), m.Stats...), m.StatsTW...) {
			if affixTemplate(stat) != tpl {
				continue
			}
			if affixIntervalFits(line, stat) {
				return true, true, false
			}
			outOfRange = true
		}
	}
	return false, spawned || len(mods) > 0, spawned && outOfRange
}

func modStatCoversLine(m *ItemMod, line string) bool {
	if m == nil {
		return false
	}
	tpl := affixTemplate(line)
	for _, stat := range append(append([]string(nil), m.Stats...), m.StatsTW...) {
		if affixTemplate(stat) != tpl {
			continue
		}
		if affixIntervalFits(line, stat) {
			return true
		}
	}
	return false
}

func affixSpawnExclusion(line string, tags []string) (tag string, weight int, hit bool) {
	best := -1
	for _, m := range matchItemMods(line) {
		t, w, ok := firstSpawnHit(m, tags)
		if !ok || w > 0 {
			continue
		}
		rank := 0
		if modStatCoversLine(m, line) {
			rank += 2
		}
		if t != "default" {
			rank++
		}
		if rank > best {
			best = rank
			tag, weight, hit = t, w, true
		}
	}
	return tag, weight, hit
}

var affixRangePairRe = regexp.MustCompile(`\(?([+\-]?\d+(?:\.\d+)?)\s*[-–—~至到]+\s*([+\-]?\d+(?:\.\d+)?)\)?`)
var affixOneNumRe = regexp.MustCompile(`[+\-]?\d+(?:\.\d+)?`)
var affixCatalogRangeRe = regexp.MustCompile(`\(\s*[+\-]?\d+(?:\.\d+)?\s*[-–—~至到]+\s*[+\-]?\d+(?:\.\d+)?\s*\)`)

func affixLineIsCatalogRange(line string) bool {
	return affixCatalogRangeRe.MatchString(tradify(strings.TrimSpace(line)))
}

func affixBareKey(s string) string {
	t := affixTemplate(s)
	t = strings.ReplaceAll(t, "increases", "increased")
	t = strings.ReplaceAll(t, "decreases", "decreased")
	t = strings.ReplaceAll(t, "#", "")
	t = strings.ReplaceAll(t, "%", "")
	return t
}

func affixLineLacksRequiredNumber(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" || affixLineIsCatalogRange(line) {
		return false
	}
	if affixOneNumRe.MatchString(tradify(line)) {
		return false
	}
	bare := affixBareKey(line)
	if len(bare) < 8 {
		return false
	}
	ensureItemModCatalog()
	itemModMu.Lock()
	defer itemModMu.Unlock()
	for tpl := range itemModTpl {
		if !strings.Contains(tpl, "#") {
			continue
		}
		if affixBareKey(tpl) == bare {
			return true
		}
	}
	return false
}

func extractAffixRanges(s string) [][2]float64 {
	s = tradify(strings.TrimSpace(s))
	if s == "" {
		return nil
	}
	type span struct {
		a, b float64
		lo   int
		hi   int
	}
	var pairs []span
	covered := make([]bool, len(s))
	for _, loc := range affixRangePairRe.FindAllStringSubmatchIndex(s, -1) {
		if len(loc) < 6 {
			continue
		}
		a, err1 := strconv.ParseFloat(s[loc[2]:loc[3]], 64)
		b, err2 := strconv.ParseFloat(s[loc[4]:loc[5]], 64)
		if err1 != nil || err2 != nil {
			continue
		}
		if a > b {
			a, b = b, a
		}
		pairs = append(pairs, span{a: a, b: b, lo: loc[0], hi: loc[1]})
		for i := loc[0]; i < loc[1] && i < len(covered); i++ {
			covered[i] = true
		}
	}
	var out [][2]float64
	for _, p := range pairs {
		out = append(out, [2]float64{p.a, p.b})
	}
	for _, loc := range affixOneNumRe.FindAllStringIndex(s, -1) {
		skip := false
		for i := loc[0]; i < loc[1] && i < len(covered); i++ {
			if covered[i] {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		v, err := strconv.ParseFloat(s[loc[0]:loc[1]], 64)
		if err != nil {
			continue
		}
		out = append(out, [2]float64{v, v})
	}
	return out
}

func ensureDeclaredItemLevel(it Item, charLevel int) Item {
	if len(it.Lines) == 0 {
		return it
	}
	if itemDeclaredItemLevel(it) > 0 {
		return it
	}
	if charLevel < 1 {
		return it
	}
	it.Lines = insertItemLevelLine(it.Lines, charLevel)
	return it
}

func insertItemLevelLine(lines []string, lv int) []string {
	line := "Item Level: " + strconv.Itoa(lv)
	i := 0
	if i < len(lines) && isRarityLine(lines[i]) {
		i++
	}
	skipName := func(s string) bool {
		s = strings.TrimSpace(s)
		if s == "" {
			return false
		}
		if strings.Contains(s, ":") {
			return false
		}
		return true
	}
	if i < len(lines) && skipName(lines[i]) {
		i++
	}
	if i < len(lines) && skipName(lines[i]) {
		i++
	}
	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:i]...)
	out = append(out, line)
	out = append(out, lines[i:]...)
	return out
}

func itemDeclaredItemLevel(it Item) int {
	for _, line := range it.Lines {
		s := strings.TrimSpace(line)
		low := strings.ToLower(s)
		idx := -1
		if i := strings.Index(low, "item level"); i >= 0 {
			idx = i + len("item level")
		} else if i := strings.Index(s, "物品等級"); i >= 0 {
			idx = i + len("物品等級")
		} else if i := strings.Index(s, "物品等级"); i >= 0 {
			idx = i + len("物品等级")
		}
		if idx >= 0 {
			if n := leadingInt(s[idx:]); n > 0 {
				return n
			}
		}
	}
	return 0
}

func affixRequiredItemLevel(line string, tags []string) int {
	tpl := affixTemplate(line)
	if tpl == "" {
		return 1
	}
	bestLv := 0
	for _, m := range matchItemMods(line) {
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
		covers := false
		for _, stat := range append(append([]string(nil), m.Stats...), m.StatsTW...) {
			if affixTemplate(stat) == tpl && affixIntervalFits(line, stat) {
				covers = true
				break
			}
		}
		if !covers {
			continue
		}
		lv := m.Level
		if lv < 1 {
			lv = 1
		}
		if bestLv == 0 || lv < bestLv {
			bestLv = lv
		}
	}
	if bestLv == 0 {
		return 1
	}
	return bestLv
}

func itemHighestAffixItemLevel(it Item) int {
	if skipAffixSlot(normalizeEquipmentSlot(it.Slot)) || itemRarityIsUnique(it.Lines) {
		return 0
	}
	baseName := itemDeclaredBase(it.Lines)
	if baseName == "" {
		baseName = itemRareName(it.Lines)
	}
	base := LookupItemBase(baseName)
	if base == nil {
		return 0
	}
	tags := itemSpawnTags(base)
	best := 0
	for _, line := range itemExplicitModLines(it.Lines) {
		if affixLineIsCatalogRange(line) {
			continue
		}
		if n := affixRequiredItemLevel(line, tags); n > best {
			best = n
		}
	}
	return best
}

func affixFamilyLevelsOnTags(group string, tags []string) []int {
	group = strings.TrimSpace(group)
	if group == "" {
		return nil
	}
	ensureItemModCatalog()
	itemModMu.Lock()
	mods := itemModCatalog
	itemModMu.Unlock()
	seen := map[int]bool{}
	var lvls []int
	for _, m := range mods {
		if m == nil || strings.TrimSpace(m.Group) != group {
			continue
		}
		k := strings.ToUpper(strings.TrimSpace(m.Kind))
		if k != "P" && k != "S" {
			continue
		}
		if !modSpawnsOn(m, tags) {
			continue
		}
		lv := m.Level
		if lv < 1 {
			lv = 1
		}
		if seen[lv] {
			continue
		}
		seen[lv] = true
		lvls = append(lvls, lv)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(lvls)))
	return lvls
}

func affixTierFromLevels(need int, levels []int) int {
	if need < 1 {
		need = 1
	}
	for i, lv := range levels {
		if lv == need {
			return i + 1
		}
	}
	for i, lv := range levels {
		if need >= lv {
			return i + 1
		}
	}
	if len(levels) == 0 {
		return 0
	}
	return len(levels)
}

func affixTooHighIlvlWarning(slot string, base *ItemBase, line string, need, tier, declared, charLevel, cap int, tags []string) map[string]any {
	baseName := ""
	if base != nil {
		baseName = base.Name
	}
	detail := "詞綴「" + line + "」需要物品等級 " + strconv.Itoa(need)
	if tier > 0 {
		detail += "（T" + strconv.Itoa(tier) + "）"
	}
	if declared > 0 && need > declared {
		detail += "，這件物品等級只有 " + strconv.Itoa(declared)
	} else {
		detail += "，目前角色只有 " + strconv.Itoa(charLevel)
	}
	detail += "，不能寫入。此件合法 ilvl 上限是 " + strconv.Itoa(cap) + "。"
	legalRange, rolled, legalNeed, legalTier := affixHighestLegalAtCap(line, tags, cap)
	if legalTier > 0 {
		detail += " 此上限能骰的最高階層是 T" + strconv.Itoa(legalTier)
		if legalNeed > 0 {
			detail += "（需物等 " + strconv.Itoa(legalNeed) + "）"
		}
		detail += "。"
	}
	if legalRange != "" {
		detail += " 合法層級範圍：" + legalRange + "。"
	}
	if rolled != "" {
		detail += " 可寫成品例如 " + rolled + "。"
	} else {
		detail += " 請改用該上限能骰的較低 T 階層單一骰值。"
	}
	row := map[string]any{
		"slot":              slot,
		"base":              baseName,
		"line":              line,
		"reason":            "affixTooHighIlvl",
		"requiredItemLevel": need,
		"itemLevel":         declared,
		"characterLevel":    charLevel,
		"legalIlvlCap":      cap,
		"tier":              tier,
		"detailTw":          detail,
	}
	if legalTier > 0 {
		row["bestLegalTier"] = legalTier
	}
	if legalNeed > 0 {
		row["maxLegalIlvl"] = legalNeed
	}
	if legalRange != "" {
		row["legalRange"] = legalRange
	}
	if rolled != "" {
		row["legalRolled"] = []string{rolled}
	} else if base != nil {
		if alts := legalRolledAffixesOnBaseAtLevel(base, line, 3, cap); len(alts) > 0 {
			row["legalRolled"] = append([]string(nil), alts...)
		}
	}
	return row
}

func affixHighestLegalAtCap(line string, tags []string, cap int) (legalRange, rolled string, need, tier int) {
	group := affixGroupOnBase(line, tags)
	levels := affixFamilyLevelsOnTags(group, tags)
	if cap < 1 || len(levels) == 0 {
		return
	}
	for _, lv := range levels {
		if lv <= cap {
			need = lv
			break
		}
	}
	if need == 0 {
		return
	}
	tier = affixTierFromLevels(need, levels)
	ensureItemModCatalog()
	itemModMu.Lock()
	mods := itemModCatalog
	itemModMu.Unlock()
	for _, m := range mods {
		if m == nil || strings.TrimSpace(m.Group) != group || m.Level != need {
			continue
		}
		k := strings.ToUpper(strings.TrimSpace(m.Kind))
		if k != "P" && k != "S" {
			continue
		}
		if !modSpawnsOn(m, tags) {
			continue
		}
		for _, stat := range m.Stats {
			stat = strings.TrimSpace(stat)
			if stat == "" {
				continue
			}
			if ranges := extractAffixRanges(stat); len(ranges) > 0 {
				legalRange = strings.TrimSpace(stat)
			} else {
				legalRange = stat
			}
			rolled = rollCatalogStat(stat)
			return
		}
	}
	return
}

func bestLegalAffixTier(levels []int, cap int) int {
	if cap < 1 {
		return 0
	}
	for i, lv := range levels {
		if lv <= cap {
			return i + 1
		}
	}
	return 0
}

func itemLevelCapForAffixes(it Item, charLevel int) int {
	if charLevel < 1 {
		charLevel = 1
	}
	if ilvl := itemDeclaredItemLevel(it); ilvl > 0 {
		if ilvl < charLevel {
			return ilvl
		}
		return ilvl
	}
	return charLevel
}

func itemGearTierReport(it Item, charLevel int) map[string]any {
	if !itemSlotFilled(it) || skipAffixSlot(normalizeEquipmentSlot(it.Slot)) || itemRarityIsUnique(it.Lines) {
		return nil
	}
	base := itemBaseOf(it)
	if base == nil {
		return nil
	}
	tags := itemSpawnTags(base)
	declared := itemDeclaredItemLevel(it)
	cap := itemLevelCapForAffixes(it, charLevel)
	req := itemRequiredLevel(it)
	if req == 0 {
		req = base.Level
	}
	row := map[string]any{
		"slot":           normalizeEquipmentSlot(it.Slot),
		"base":           base.Name,
		"baseLevel":      base.Level,
		"requiredLevel":  req,
		"itemLevel":      declared,
		"itemLevelCap":   cap,
		"characterLevel": charLevel,
	}
	if tw := strings.TrimSpace(base.ZhTw); tw != "" {
		row["zhTw"] = tw
	}
	var affixes []map[string]any
	low := false
	var hints []string
	for _, line := range itemExplicitModLines(it.Lines) {
		if affixLineIsCatalogRange(line) {
			continue
		}
		need := affixRequiredItemLevel(line, tags)
		group := affixGroupOnBase(line, tags)
		levels := affixFamilyLevelsOnTags(group, tags)
		tier := affixTierFromLevels(need, levels)
		best := bestLegalAffixTier(levels, cap)
		hit := map[string]any{
			"line":              line,
			"kind":              affixKindOnBase(line, tags),
			"group":             group,
			"requiredItemLevel": need,
			"tier":              tier,
			"bestLegalTier":     best,
			"familyTiers":       len(levels),
		}
		if tier > 0 {
			hit["tierLabel"] = "T" + strconv.Itoa(tier)
		}
		if best > 0 {
			hit["bestLegalTierLabel"] = "T" + strconv.Itoa(best)
		}
		if best > 0 && tier > best {
			hit["lowTier"] = true
			low = true
			hints = append(hints, fmt.Sprintf("%s 是 T%d（需物等 %d），這件物品等級上限 %d 能骰到 T%d", line, tier, need, cap, best))
		}
		affixes = append(affixes, hit)
	}
	if len(affixes) > 0 {
		row["affixes"] = affixes
	}
	if low {
		row["lowAffixTier"] = true
		row["hint"] = "高物品等級底材配低 T 詞綴不一定比較強。T1 是該家族最高階層。請用 gearTiers 的 itemLevel／baseLevel 與每條 tier／bestLegalTier 一起判斷，改成這件物品等級能骰的更高 T。"
		if len(hints) > 0 {
			row["lowTierLines"] = hints
		}
	}
	return row
}

func isHeadroomRareGearSlot(slot string) bool {
	switch normalizeEquipmentSlot(slot) {
	case "Weapon 1", "Weapon 2", "Helmet", "Body Armour", "Gloves", "Boots", "Belt", "Amulet", "Ring 1", "Ring 2":
		return true
	default:
		return false
	}
}

func gearTierAffixRows(row map[string]any) []map[string]any {
	if row == nil {
		return nil
	}
	switch v := row["affixes"].(type) {
	case []map[string]any:
		return v
	case []any:
		var out []map[string]any
		for _, x := range v {
			if m, ok := x.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	default:
		return nil
	}
}

// rareSlotHasMidLowTiers is true when a high-ilvl rare still has T4 or worse
// rolls while that item level could legally roll a better tier (typically T1/T2).
func rareSlotHasMidLowTiers(it Item, charLevel int) bool {
	return midLowTierAffixOnItem(it, charLevel) != nil
}

func midLowTierAffixOnItem(it Item, charLevel int) map[string]any {
	if itemRarityKind(it.Lines) != "rare" {
		return nil
	}
	row := itemGearTierReport(it, charLevel)
	if row == nil {
		return nil
	}
	var bestAffix map[string]any
	bestGap := 0
	for _, a := range gearTierAffixRows(row) {
		tier := asInt(a["tier"])
		best := asInt(a["bestLegalTier"])
		if tier < 4 || best < 1 || tier <= best {
			continue
		}
		gap := tier - best
		if gap > bestGap {
			bestGap = gap
			bestAffix = a
		}
	}
	return bestAffix
}

func affixFamilyLabelTW(line string) string {
	low := strings.ToLower(line)
	switch {
	case strings.Contains(low, "armour and evasion") || strings.Contains(low, "armor and evasion"):
		return "護甲閃避"
	case strings.Contains(low, "armour and energy shield") || strings.Contains(low, "armor and energy shield"):
		return "護甲能量護盾"
	case strings.Contains(low, "evasion and energy shield"):
		return "閃避能量護盾"
	case strings.Contains(low, "physical damage"):
		return "物理傷害"
	case strings.Contains(low, "increased armour") || strings.Contains(low, "increased armor"):
		return "護甲"
	case strings.Contains(low, "increased evasion"):
		return "閃避"
	case strings.Contains(low, "energy shield"):
		return "能量護盾"
	case strings.Contains(low, "maximum life"):
		return "生命"
	case strings.Contains(low, "maximum mana"):
		return "魔力"
	case strings.Contains(low, "attack speed"):
		return "攻速"
	case strings.Contains(low, "critical"):
		return "暴擊"
	case strings.Contains(low, "lightning resistance"):
		return "電抗"
	case strings.Contains(low, "fire resistance"):
		return "火抗"
	case strings.Contains(low, "cold resistance"):
		return "冰抗"
	case strings.Contains(low, "chaos resistance"):
		return "混沌抗"
	default:
		return "詞綴"
	}
}

func midLowTierRareSlots(snap Snapshot) []string {
	var slots []string
	for _, up := range midLowTierRareUpgrades(snap) {
		slots = append(slots, up.slot)
	}
	return slots
}

type lowTierRareUpgrade struct {
	slot        string
	family      string
	currentTier int
	topTier     int
	rolled      string
}

const maxLowTierRareUpgradeHints = 3

func midLowTierRareUpgrades(snap Snapshot) []lowTierRareUpgrade {
	if snap.Level < 90 {
		return nil
	}
	var out []lowTierRareUpgrade
	seen := map[string]bool{}
	for _, it := range snap.Items {
		if len(out) >= maxLowTierRareUpgradeHints {
			break
		}
		slot := normalizeEquipmentSlot(it.Slot)
		if slot == "" || skipAffixSlot(slot) || !itemSlotFilled(it) || !isHeadroomRareGearSlot(slot) || seen[slot] {
			continue
		}
		a := midLowTierAffixOnItem(it, snap.Level)
		if a == nil {
			continue
		}
		base := itemBaseOf(it)
		var tags []string
		if base != nil {
			tags = itemSpawnTags(base)
		}
		cap := itemLevelCapForAffixes(it, snap.Level)
		line := asString(a["line"])
		_, rolled, _, legalTier := affixHighestLegalAtCap(line, tags, cap)
		if rolled == "" {
			continue
		}
		top := legalTier
		if top < 1 {
			top = asInt(a["bestLegalTier"])
		}
		if top < 1 {
			top = 1
		}
		seen[slot] = true
		out = append(out, lowTierRareUpgrade{
			slot:        slot,
			family:      affixFamilyLabelTW(line),
			currentTier: asInt(a["tier"]),
			topTier:     top,
			rolled:      rolled,
		})
	}
	return out
}

func midLowTierRareUpgradeLines(snap Snapshot) []string {
	ups := midLowTierRareUpgrades(snap)
	if len(ups) == 0 {
		return nil
	}
	out := make([]string, 0, len(ups))
	for _, up := range ups {
		out = append(out, fmt.Sprintf("%s 的%s為 T%d → T%d 可到 %s", up.slot, up.family, up.currentTier, up.topTier, up.rolled))
	}
	return out
}

func snapshotGearTiers(snap Snapshot) []map[string]any {
	var out []map[string]any
	for _, it := range snap.Items {
		if row := itemGearTierReport(it, snap.Level); row != nil {
			out = append(out, row)
		}
	}
	return out
}

func attachGearTiers(out map[string]any, snap Snapshot) {
	if out == nil {
		return
	}
	rows := snapshotGearTiers(snap)
	if len(rows) == 0 {
		return
	}
	out["gearTiers"] = rows
	var low []string
	for _, row := range rows {
		if !asBool(row["lowAffixTier"]) {
			continue
		}
		slot := asString(row["slot"])
		base := asString(row["base"])
		if slot == "" {
			continue
		}
		if base != "" {
			low = append(low, slot+" "+base)
		} else {
			low = append(low, slot)
		}
	}
	if len(low) == 0 {
		return
	}
	out["lowAffixTier"] = true
	extra := "裝備判斷請同時看物品等級與詞綴 T 階層（T1 最高）：" + strings.Join(low, "、") + " 目前 T 低於這件物品等級能骰的最高 T。高物等底材配低 T 不一定比較強；可穿底材裡較高等級通常更強，但仍要看每條 T。戰役 12／30／60 用該階段能穿的底材與能骰的 T，不要寫終局專屬高 T，也不要把 leftover 低等飾品當完成。"
	prev := strings.TrimSpace(asString(out["hint"]))
	if prev == "" {
		out["hint"] = extra
	} else if !strings.Contains(prev, "詞綴 T 階層") {
		out["hint"] = prev + " " + extra
	}
}

func itemStageLevelWarnings(it Item, charLevel int) []map[string]any {
	if charLevel < 1 {
		charLevel = 1
	}
	if skipAffixSlot(normalizeEquipmentSlot(it.Slot)) || itemRarityIsUnique(it.Lines) {
		return nil
	}
	slot := normalizeEquipmentSlot(it.Slot)
	var out []map[string]any
	if ilvl := itemDeclaredItemLevel(it); ilvl > charLevel {
		out = append(out, map[string]any{
			"slot":              slot,
			"line":              "Item Level: " + strconv.Itoa(ilvl),
			"reason":            "itemLevelTooHigh",
			"requiredItemLevel": ilvl,
			"characterLevel":    charLevel,
			"detailTw":          "物品等級 " + strconv.Itoa(ilvl) + " 高過目前角色等級 " + strconv.Itoa(charLevel) + "，不能寫入這個戰役階段。請用該等級能掉的底材／詞綴。",
		})
	}
	baseName := itemDeclaredBase(it.Lines)
	if baseName == "" {
		baseName = itemRareName(it.Lines)
	}
	base := LookupItemBase(baseName)
	if base == nil {
		return out
	}
	tags := itemSpawnTags(base)
	declared := itemDeclaredItemLevel(it)
	for _, line := range itemExplicitModLines(it.Lines) {
		if affixLineIsCatalogRange(line) {
			continue
		}
		need := affixRequiredItemLevel(line, tags)
		group := affixGroupOnBase(line, tags)
		levels := affixFamilyLevelsOnTags(group, tags)
		tier := affixTierFromLevels(need, levels)
		if declared > 0 && need > declared {
			cap := declared
			if charLevel > 0 && charLevel < cap {
				cap = charLevel
			}
			row := affixTooHighIlvlWarning(slot, base, line, need, tier, declared, charLevel, cap, tags)
			out = append(out, row)
			continue
		}
		if need > charLevel {
			cap := charLevel
			if declared > 0 && declared < cap {
				cap = declared
			}
			row := affixTooHighIlvlWarning(slot, base, line, need, tier, declared, charLevel, cap, tags)
			out = append(out, row)
		}
	}
	return out
}

func affixIntervalFits(written, catalog string) bool {
	have := extractAffixRanges(written)
	want := extractAffixRanges(catalog)
	if len(want) == 0 {
		return len(have) == 0
	}
	if len(have) != len(want) {
		return false
	}
	const eps = 0.001
	for i := range have {
		if have[i][0] < want[i][0]-eps || have[i][1] > want[i][1]+eps {
			return false
		}
	}
	return true
}

func itemAffixWarningsFor(it Item) []map[string]any {
	return itemAffixWarningsForLevel(it, 0, LiveCalc{})
}

func itemAffixWarningsForJewel(it Item, charLevel int) []map[string]any {
	it.Slot = ""
	return itemAffixWarningsForLevel(it, charLevel, LiveCalc{})
}

func itemAffixWarningsForLevel(it Item, charLevel int, calc LiveCalc) []map[string]any {
	slot := normalizeEquipmentSlot(it.Slot)
	if itemRarityIsUnique(it.Lines) {
		return nil
	}
	if hits := uniqueOnlyHitsOnRare(it); len(hits) > 0 {
		return hits
	}
	if skipAffixSlot(slot) {
		baseName := itemDeclaredBase(it.Lines)
		if baseName == "" {
			baseName = itemRareName(it.Lines)
		}
		if !isJewelItemBase(LookupItemBase(baseName)) {
			return nil
		}
	}
	baseName := itemDeclaredBase(it.Lines)
	if baseName == "" {
		baseName = itemRareName(it.Lines)
	}
	base := LookupItemBase(baseName)
	if base == nil {
		return nil
	}
	tags := itemSpawnTags(base)
	var out []map[string]any
	explicits := itemExplicitModLines(it.Lines)
	for _, line := range explicits {
		if affixLineLacksRequiredNumber(line) {
			out = append(out, map[string]any{
				"slot":     slot,
				"base":     base.Name,
				"line":     line,
				"reason":   "invalidAffixFormat",
				"detailTw": "詞綴「" + line + "」缺少必要數值，不能寫入。請寫骰出的成品，例如 18% increased Attack Speed，不要寫 Increases Attack Speed。",
			})
		}
	}
	for _, line := range it.Lines {
		if !isRawBaseStatLine(line) {
			continue
		}
		out = append(out, map[string]any{
			"slot":     slot,
			"base":     base.Name,
			"line":     strings.TrimSpace(line),
			"reason":   "rawBaseStat",
			"detailTw": "「" + strings.TrimSpace(line) + "」是底材固有數值，不是可骰詞綴，不能當 lines 寫入。請刪掉這一行，改寫該底材能骰出的成品詞綴。",
		})
	}
	for _, line := range explicits {
		if affixLineIsCatalogRange(line) {
			tiers := affixLegalTiersOnBase(line, tags)
			legal := strings.Join(tiers, "; ")
			detail := "詞綴「" + line + "」還是詞綴層級範圍，不是骰出的成品數值，不能寫入。請寫單一數值，例如 +72 to maximum Life 或 Adds 100 to 180 Fire Damage，不要寫 +(60-79) 或 Adds (93-119) to (142-182)。"
			if legal != "" {
				detail += "可骰層級：" + legal + "。"
			}
			row := map[string]any{
				"slot":     slot,
				"base":     base.Name,
				"line":     line,
				"reason":   "unrolledAffix",
				"detailTw": detail,
			}
			if legal != "" {
				row["legalRange"] = legal
			}
			if len(tiers) > 0 {
				row["legalTiers"] = append([]string(nil), tiers...)
			}
			out = append(out, row)
			continue
		}
		ok, matched, outOfRange := affixCanRollOnBaseDetail(line, tags)
		if ok {
			continue
		}
		tiers := affixLegalTiersOnBase(line, tags)
		legal := strings.Join(tiers, "; ")
		spawnTag, spawnWeight, spawnHit := affixSpawnExclusion(line, tags)
		detail := "詞綴「" + line + "」不能在 " + base.Name + " 上取得，不能寫入。"
		if !matched {
			detail = "詞綴「" + line + "」不在嵌入的 PoE2 詞綴資料裡，不能寫入。"
		} else if outOfRange {
			detail = "詞綴「" + line + "」的數值不是 " + base.Name + " 上任何一個可骰層級，不能寫入。每個數字必須落在同一層裡，不要把不同層的上下限拼成一條。"
			if legal != "" {
				detail += "可骰層級：" + legal + "。"
			} else {
				detail += "請改成該底材實際層級內的數值。"
			}
		} else if spawnHit && spawnWeight <= 0 && legal == "" {
			detail += "第一個命中的生成權重是 " + spawnTag + "=" + strconv.Itoa(spawnWeight) + "（含 0 的排除，不是後面的正權重）。"
			detail += "此底材骰不出這條詞綴家族。不要改同一個數字再送。"
			legal = "none (spawn weight 0 on " + spawnTag + ")"
		} else {
			detail += "請改成這個底材能骰出的詞綴。"
		}
		alts := legalRolledAffixesOnBaseAtLevel(base, line, 3, charLevel)
		if len(alts) > 0 {
			detail += " 可寫入例如：" + strings.Join(alts, "；") + "。"
		}
		row := map[string]any{
			"slot":     slot,
			"base":     base.Name,
			"line":     line,
			"reason":   "unobtainableAffix",
			"detailTw": detail,
		}
		if len(alts) > 0 {
			row["legalRolled"] = append([]string(nil), alts...)
		}
		attachLegalAffixExamplesCalc(row, base, charLevel, calc)
		if spawnHit && (legal == "" || strings.HasPrefix(legal, "none ")) {
			row["spawnTag"] = spawnTag
			row["spawnWeight"] = spawnWeight
		}
		if legal != "" {
			row["legalRange"] = legal
		}
		if len(tiers) > 0 {
			row["legalTiers"] = append([]string(nil), tiers...)
		}
		out = append(out, row)
	}
	maxP, maxS := affixCountLimits(it, base)
	var prefixLines, suffixLines []string
	for _, line := range explicits {
		switch affixKindOnBase(line, tags) {
		case "P":
			prefixLines = append(prefixLines, line)
		case "S":
			suffixLines = append(suffixLines, line)
		}
	}
	nP, nS := len(prefixLines), len(suffixLines)
	legalCount := strconv.Itoa(maxP) + " prefixes, " + strconv.Itoa(maxS) + " suffixes"
	rarityTW := "稀有"
	switch itemRarityKind(it.Lines) {
	case "magic":
		rarityTW = "魔法"
	case "normal":
		rarityTW = "普通"
	}
	splitTW := "前綴 " + formatAffixBucketTW(nP, maxP, prefixLines) + "，後綴 " + formatAffixBucketTW(nS, maxS, suffixLines)
	if nP > maxP {
		keepP := append([]string(nil), prefixLines[:maxP]...)
		illegalP := append([]string(nil), prefixLines[maxP:]...)
		row := map[string]any{
			"slot":            slot,
			"base":            base.Name,
			"reason":          "tooManyPrefixes",
			"count":           nP,
			"limit":           maxP,
			"legalCount":      maxP,
			"legalRange":      legalCount,
			"prefixLines":     append([]string(nil), prefixLines...),
			"suffixLines":     append([]string(nil), suffixLines...),
			"keepPrefixes":    keepP,
			"illegalPrefixes": illegalP,
			"illegalLines":    illegalP,
			"detailTw":        rarityTW + "裝備最多 " + strconv.Itoa(maxP) + " 個前綴與 " + strconv.Itoa(maxS) + " 個後綴（除非底材資料另有規定）。" + splitTW + "。不合法的多餘前綴：" + strings.Join(illegalP, "、") + "。請刪掉這 " + strconv.Itoa(len(illegalP)) + " 條前綴再送；合法是最多 " + strconv.Itoa(maxP) + " 前綴／" + strconv.Itoa(maxS) + " 後綴。host 不會幫你選裝。",
		}
		attachLegalAffixExamplesCalc(row, base, charLevel, calc)
		prefs, _ := row["legalPrefixes"].([]string)
		sfxEx, _ := row["legalSuffixes"].([]string)
		if extra := legalPrefixSuffixHintTW(prefs, sfxEx); extra != "" {
			row["detailTw"] = asString(row["detailTw"]) + extra
		}
		out = append(out, row)
	}
	if nS > maxS {
		keepS := append([]string(nil), suffixLines[:maxS]...)
		illegalS := append([]string(nil), suffixLines[maxS:]...)
		row := map[string]any{
			"slot":            slot,
			"base":            base.Name,
			"reason":          "tooManySuffixes",
			"count":           nS,
			"limit":           maxS,
			"legalCount":      maxS,
			"legalRange":      legalCount,
			"prefixLines":     append([]string(nil), prefixLines...),
			"suffixLines":     append([]string(nil), suffixLines...),
			"keepSuffixes":    keepS,
			"illegalSuffixes": illegalS,
			"illegalLines":    illegalS,
			"detailTw":        rarityTW + "裝備最多 " + strconv.Itoa(maxP) + " 個前綴與 " + strconv.Itoa(maxS) + " 個後綴（除非底材資料另有規定）。" + splitTW + "。不合法的多餘後綴：" + strings.Join(illegalS, "、") + "。請刪掉這 " + strconv.Itoa(len(illegalS)) + " 條後綴再送；合法是最多 " + strconv.Itoa(maxP) + " 前綴／" + strconv.Itoa(maxS) + " 後綴。host 不會幫你選裝。",
		}
		attachLegalAffixExamplesCalc(row, base, charLevel, calc)
		prefs, _ := row["legalPrefixes"].([]string)
		sfxEx, _ := row["legalSuffixes"].([]string)
		if extra := legalPrefixSuffixHintTW(prefs, sfxEx); extra != "" {
			row["detailTw"] = asString(row["detailTw"]) + extra
		}
		out = append(out, row)
	}
	seenGroup := map[string]string{}
	for _, line := range explicits {
		g := affixGroupOnBase(line, tags)
		if g == "" {
			continue
		}
		if prev, ok := seenGroup[g]; ok {
			out = append(out, map[string]any{
				"slot":       slot,
				"base":       base.Name,
				"reason":     "duplicateModGroup",
				"group":      g,
				"line":       line,
				"otherLine":  prev,
				"legalRange": "one affix from group " + g,
				"detailTw":   "同一詞綴家族 " + g + " 不能在同一件上出現兩次（「" + prev + "」與「" + line + "」）。不能寫入，請只留一條該家族詞綴。",
			})
			continue
		}
		seenGroup[g] = line
	}
	for _, row := range out {
		attachDefensiveAffixFeedback(row, it, base, charLevel)
	}
	return out
}

func affixGroupOnBase(line string, tags []string) string {
	mods := matchItemMods(line)
	fallback := ""
	for _, m := range mods {
		if m == nil {
			continue
		}
		g := strings.TrimSpace(m.Group)
		if g == "" {
			continue
		}
		if fallback == "" {
			fallback = g
		}
		if !modSpawnsOn(m, tags) {
			continue
		}
		if modStatCoversLine(m, line) {
			return g
		}
		fallback = g
	}
	return fallback
}

func itemAffixWarnings(snap Snapshot) []map[string]any {
	return itemAffixWarningsWithCalc(snap, LiveCalc{})
}

func itemAffixWarningsWithCalc(snap Snapshot, calc LiveCalc) []map[string]any {
	var out []map[string]any
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		out = append(out, itemAffixWarningsForLevel(it, snap.Level, calc)...)
	}
	return out
}

func affixLooksSkillLevel(tpl string) bool {
	if tpl == "" {
		return false
	}
	return strings.Contains(tpl, "levelofall") ||
		(strings.Contains(tpl, "levelof") && (strings.Contains(tpl, "skill") || strings.Contains(tpl, "gem")))
}

// legalPlusSkillLevelExamplesOnBase returns highest-tier legal rolled
// "+N to Level of all ... Skills" lines that actually spawn on base at charLevel.
func legalPlusSkillLevelExamplesOnBase(base *ItemBase, charLevel int, preferredKeywords []string, limit int) []string {
	if base == nil || limit <= 0 {
		return nil
	}
	ensureItemModCatalog()
	tags := itemSpawnTags(base)
	type hit struct {
		group  string
		rolled string
		score  int
		lvl    int
		val    float64
	}
	best := map[string]hit{}
	itemModMu.Lock()
	mods := itemModCatalog
	itemModMu.Unlock()
	for _, m := range mods {
		if m == nil {
			continue
		}
		k := strings.ToUpper(strings.TrimSpace(m.Kind))
		if k != "P" && k != "S" {
			continue
		}
		if charLevel > 0 && m.Level > charLevel {
			continue
		}
		if !modSpawnsOn(m, tags) {
			continue
		}
		stat := ""
		for _, s := range m.Stats {
			if rePlusSkillLevelAffix.MatchString(s) {
				stat = s
				break
			}
		}
		if stat == "" {
			continue
		}
		rolled := rollCatalogStat(stat)
		if rolled == "" || affixLineIsCatalogRange(rolled) {
			continue
		}
		low := strings.ToLower(rolled)
		score := 0
		for _, kw := range preferredKeywords {
			if kw != "" && strings.Contains(low, strings.ToLower(kw)) {
				score += 10
			}
		}
		if strings.Contains(low, "all skills") {
			score += 5
		}
		val := 0.0
		for _, r := range extractAffixRanges(stat) {
			if r[1] > val {
				val = r[1]
			}
		}
		g := strings.TrimSpace(m.Group)
		if g == "" {
			g = m.ID
		}
		prev, ok := best[g]
		if !ok || m.Level > prev.lvl || (m.Level == prev.lvl && val > prev.val) {
			best[g] = hit{group: g, rolled: rolled, score: score, lvl: m.Level, val: val}
		}
	}
	rows := make([]hit, 0, len(best))
	for _, h := range best {
		rows = append(rows, h)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].score != rows[j].score {
			return rows[i].score > rows[j].score
		}
		if rows[i].val != rows[j].val {
			return rows[i].val > rows[j].val
		}
		if rows[i].lvl != rows[j].lvl {
			return rows[i].lvl > rows[j].lvl
		}
		return rows[i].rolled < rows[j].rolled
	})
	out := make([]string, 0, limit)
	seen := map[string]bool{}
	for _, h := range rows {
		if len(out) >= limit || seen[h.rolled] {
			continue
		}
		seen[h.rolled] = true
		out = append(out, h.rolled)
	}
	return out
}

// defensiveAffixFamily classifies a rolled affix line as a defensive family
// (life / energyShield / armour / evasion / block) or "" when it is not a
// defensive stat. Classification uses the catalog text only.
func defensiveAffixFamily(rolled string) string {
	t := affixTemplate(rolled)
	if t == "" || affixLooksMinion(t) {
		return ""
	}
	switch {
	case strings.Contains(t, "energyshield"):
		return "energyShield"
	case strings.Contains(t, "maximumlife"), strings.Contains(t, "recoupedaslife"),
		strings.Contains(t, "lifeonkill"), strings.Contains(t, "liferegeneration"), strings.Contains(t, "tolife"):
		return "life"
	case strings.Contains(t, "armour") || strings.Contains(t, "armor"):
		return "armour"
	case strings.Contains(t, "evasion"):
		return "evasion"
	case strings.Contains(t, "block"):
		return "block"
	}
	return ""
}

func affixLineIsDefensive(line string) bool {
	return defensiveAffixFamily(line) != ""
}

// legalDefensiveAffixesOnBase lists the best legal rolled defensive affixes of
// one kind ("P" or "S") on base at charLevel: one per defensive family first
// (Life, Energy Shield, Armour, Evasion, Block), preferring the highest tier.
// Lines already on the item in the same mod group are skipped so the examples
// are affixes that can actually be added or swapped in.
func legalDefensiveAffixesOnBase(base *ItemBase, charLevel int, wantKind string, present []string, limit int) []string {
	if base == nil || limit <= 0 {
		return nil
	}
	ensureItemModCatalog()
	tags := itemSpawnTags(base)
	presentGroups := map[string]bool{}
	for _, line := range present {
		if g := affixGroupOnBase(line, tags); g != "" {
			presentGroups[g] = true
		}
	}
	type hit struct {
		rolled string
		family string
		lvl    int
	}
	best := map[string]hit{}
	itemModMu.Lock()
	mods := itemModCatalog
	itemModMu.Unlock()
	for _, m := range mods {
		if m == nil {
			continue
		}
		k := strings.ToUpper(strings.TrimSpace(m.Kind))
		if k != "P" && k != "S" {
			continue
		}
		if wantKind != "" && k != strings.ToUpper(wantKind) {
			continue
		}
		if charLevel > 0 && m.Level > charLevel {
			continue
		}
		if !modSpawnsOn(m, tags) {
			continue
		}
		g := strings.TrimSpace(m.Group)
		if g == "" {
			g = m.ID
		}
		if presentGroups[g] {
			continue
		}
		stat := ""
		for _, st := range m.Stats {
			if strings.TrimSpace(st) != "" {
				stat = st
				break
			}
		}
		rolled := rollCatalogStat(stat)
		if rolled == "" || affixLineIsCatalogRange(rolled) {
			continue
		}
		fam := defensiveAffixFamily(rolled)
		if fam == "" {
			continue
		}
		prev, ok := best[g]
		if !ok || m.Level > prev.lvl {
			best[g] = hit{rolled: rolled, family: fam, lvl: m.Level}
		}
	}
	var rows []hit
	for _, h := range best {
		rows = append(rows, h)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].lvl != rows[j].lvl {
			return rows[i].lvl > rows[j].lvl
		}
		return rows[i].rolled < rows[j].rolled
	})
	var out []string
	seenFam := map[string]bool{}
	seen := map[string]bool{}
	for _, fam := range []string{"life", "energyShield", "armour", "evasion", "block"} {
		for _, h := range rows {
			if h.family != fam || seenFam[fam] || len(out) >= limit {
				continue
			}
			seenFam[fam] = true
			seen[h.rolled] = true
			out = append(out, h.rolled)
		}
	}
	for _, h := range rows {
		if len(out) >= limit {
			break
		}
		if seen[h.rolled] {
			continue
		}
		seen[h.rolled] = true
		out = append(out, h.rolled)
	}
	return out
}

// attachDefensiveAffixFeedback adds objective legal defensive affix examples
// (Life / Energy Shield / Armour / Evasion) for the exact base when a defensive
// affix write fails, or when a prefix/suffix count failure happens on a write
// that was trying to add a defensive affix. It also states how many prefix and
// suffix slots the attempted item leaves open. It never writes the item.
func attachDefensiveAffixFeedback(row map[string]any, it Item, base *ItemBase, charLevel int) {
	if row == nil || base == nil {
		return
	}
	reason := asString(row["reason"])
	switch reason {
	case "unobtainableAffix", "unrolledAffix", "invalidAffixFormat", "tooManyPrefixes", "tooManySuffixes", "duplicateModGroup", "affixTooHighIlvl":
	default:
		return
	}
	tags := itemSpawnTags(base)
	explicits := itemExplicitModLines(it.Lines)
	var prefixes, suffixes []string
	defensiveAttempt := affixLineIsDefensive(asString(row["line"]))
	for _, line := range explicits {
		switch affixKindOnBase(line, tags) {
		case "P":
			prefixes = append(prefixes, line)
		case "S":
			suffixes = append(suffixes, line)
		}
		if affixLineIsDefensive(line) && (reason == "tooManyPrefixes" || reason == "tooManySuffixes") {
			// Only count as a defensive attempt when the defensive line is not
			// one of the plain life/armour lines already typical; any defensive
			// line still qualifies because the Agent is editing defense here.
			defensiveAttempt = true
		}
	}
	if !defensiveAttempt {
		return
	}
	maxP, maxS := affixCountLimits(it, base)
	openP := maxP - len(prefixes)
	openS := maxS - len(suffixes)
	if openP < 0 {
		openP = 0
	}
	if openS < 0 {
		openS = 0
	}
	defsP := legalDefensiveAffixesOnBase(base, charLevel, "P", prefixes, 5)
	defsS := legalDefensiveAffixesOnBase(base, charLevel, "S", suffixes, 5)
	if len(defsP) == 0 && len(defsS) == 0 {
		return
	}
	facts := map[string]any{
		"prefixCount":     len(prefixes),
		"suffixCount":     len(suffixes),
		"prefixLimit":     maxP,
		"suffixLimit":     maxS,
		"openPrefixSlots": openP,
		"openSuffixSlots": openS,
	}
	if len(defsP) > 0 {
		facts["legalDefensivePrefixes"] = defsP
	}
	if len(defsS) > 0 {
		facts["legalDefensiveSuffixes"] = defsS
	}
	var parts []string
	parts = append(parts, "這次寫入的前綴 "+strconv.Itoa(len(prefixes))+"/"+strconv.Itoa(maxP)+"、後綴 "+strconv.Itoa(len(suffixes))+"/"+strconv.Itoa(maxS)+"（空前綴 "+strconv.Itoa(openP)+"、空後綴 "+strconv.Itoa(openS)+"）")
	if len(defsP) > 0 {
		parts = append(parts, base.Name+" 可骰的防禦前綴例如："+strings.Join(defsP, "；"))
	}
	if len(defsS) > 0 {
		parts = append(parts, base.Name+" 可骰的防禦後綴例如："+strings.Join(defsS, "；"))
	}
	if openP > 0 && openS == 0 && len(defsP) > 0 {
		parts = append(parts, "後綴已滿但前綴還有空位，防禦可以加在前綴")
	} else if openS > 0 && openP == 0 && len(defsS) > 0 {
		parts = append(parts, "前綴已滿但後綴還有空位，防禦可以加在後綴")
	}
	note := "防禦詞綴事實：" + strings.Join(parts, "。") + "。這是該底材的客觀可骰資料，選哪條由你決定。"
	facts["noteTw"] = note
	row["defensiveAffixFacts"] = facts
	if d := asString(row["detailTw"]); !strings.Contains(d, "防禦詞綴事實") {
		row["detailTw"] = strings.TrimSpace(d + " " + note)
	}
}
