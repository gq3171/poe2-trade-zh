package webpob

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

var (
	uniqueIndexOnce  sync.Once
	uniqueByNormLine map[string][]*GemInfo
	uniqueByName     map[string]*GemInfo
)

func ensureUniqueIndex() {
	ensureContentCatalog()
	uniqueIndexOnce.Do(func() {
		uniqueByNormLine = map[string][]*GemInfo{}
		uniqueByName = map[string]*GemInfo{}
		for _, g := range allUniques() {
			if g == nil {
				continue
			}
			putUniqueName(g.En, g)
			putUniqueName(g.ZhTw, g)
			putUniqueName(g.ID, g)
			for _, line := range g.StatLines {
				k := normalizeModLine(line)
				if k == "" {
					continue
				}
				uniqueByNormLine[k] = append(uniqueByNormLine[k], g)
			}
		}
	})
}

func putUniqueName(name string, g *GemInfo) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" || g == nil {
		return
	}
	if _, ok := uniqueByName[key]; !ok {
		uniqueByName[key] = g
	}
}

func normalizeModLine(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	s = affixNumRe.ReplaceAllString(s, "#")
	return strings.Join(strings.Fields(s), " ")
}

func isGrantsSkillLine(line string) bool {
	low := strings.ToLower(strings.TrimSpace(line))
	return strings.HasPrefix(low, "grants skill")
}

func skipUniqueScanLine(line string) bool {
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
		strings.HasPrefix(low, "corrupted") || strings.HasPrefix(low, "{") {
		return true
	}
	if strings.HasPrefix(s, "需求") || strings.HasPrefix(s, "品質") || strings.HasPrefix(s, "物品等級") {
		return true
	}
	if isRawBaseStatLine(s) {
		return true
	}
	return false
}

func uniqueFromItem(it Item) *GemInfo {
	if g := lookupUniqueByName(itemRareName(it.Lines)); g != nil {
		return g
	}
	if g := lookupUniqueByName(itemDeclaredBase(it.Lines)); g != nil {
		return g
	}
	for _, line := range it.Lines {
		if skipUniqueScanLine(line) {
			continue
		}
		if g := uniqueHitForLine(line); g != nil {
			return g
		}
		if g := lookupUniqueByName(strings.TrimSpace(line)); g != nil {
			return g
		}
	}
	return nil
}

func uniqueCatalogIdentity(it Item) *GemInfo {
	if g := lookupUniqueByName(itemRareName(it.Lines)); g != nil {
		return g
	}
	if g := lookupUniqueByName(itemDeclaredBase(it.Lines)); g != nil {
		return g
	}
	_, headers, _ := itemHeaderParts(it.Lines)
	for _, h := range headers {
		if g := lookupUniqueByName(stripItemFieldPrefix(h)); g != nil {
			return g
		}
		if g := lookupUniqueByName(h); g != nil {
			return g
		}
	}
	for _, line := range it.Lines {
		key, val, ok := parsePrefixedItemLine(line)
		if !ok {
			continue
		}
		if key == "name" || key == "base" || key == "base type" || key == "basetype" {
			if g := lookupUniqueByName(val); g != nil {
				return g
			}
		}
	}
	return nil
}

func parsePrefixedItemLine(s string) (key, value string, ok bool) {
	s = strings.TrimSpace(s)
	i := strings.Index(s, ":")
	if i <= 0 {
		return "", "", false
	}
	key = strings.ToLower(strings.TrimSpace(s[:i]))
	value = strings.TrimSpace(s[i+1:])
	if value == "" {
		return "", "", false
	}
	switch key {
	case "rarity", "name", "base", "base type", "basetype", "item class":
		return key, value, true
	default:
		return "", "", false
	}
}

func stripItemFieldPrefix(s string) string {
	if _, val, ok := parsePrefixedItemLine(s); ok {
		return val
	}
	return strings.TrimSpace(s)
}

func peelPrefixedItemFields(lines []string) (rarity, name, base string, rest []string, prefixed bool) {
	rest = make([]string, 0, len(lines))
	var rarityLine string
	for _, line := range lines {
		key, val, ok := parsePrefixedItemLine(line)
		if !ok {
			rest = append(rest, line)
			continue
		}
		switch key {
		case "rarity":
			rarity = val
			rarityLine = line
		case "name":
			name = val
			prefixed = true
		case "base", "base type", "basetype":
			base = val
			prefixed = true
		default:
			rest = append(rest, line)
		}
	}
	if !prefixed && rarityLine != "" {
		rest = append([]string{rarityLine}, rest...)
	}
	return rarity, name, base, rest, prefixed
}

func rewritePrefixedItemLines(lines []string) []string {
	if len(lines) == 0 {
		return lines
	}
	rarity, name, base, rest, prefixed := peelPrefixedItemFields(lines)
	if !prefixed {
		return lines
	}
	return assembleItemLines(rarity, name, base, rest)
}

func itemSuppliesRareAffixes(it Item) bool {
	return len(itemExplicitModLines(it.Lines)) > 0
}

func uniqueWriteExampleArgs(slot string, g *GemInfo) map[string]any {
	slot = normalizeEquipmentSlot(slot)
	if slot == "" {
		slot = "Weapon 1"
	}
	if g != nil {
		name := strings.TrimSpace(g.En)
		if name == "" {
			name = strings.TrimSpace(g.ZhTw)
		}
		base := strings.TrimSpace(g.Base)
		return map[string]any{
			"slot":   slot,
			"rarity": "UNIQUE",
			"name":   name,
			"base":   base,
		}
	}
	return map[string]any{
		"slot":   slot,
		"rarity": "UNIQUE",
		"name":   "The Last Lament",
		"base":   "Desolate Crossbow",
	}
}

func uniqueWriteExampleJSON(slot string, g *GemInfo) string {
	raw, err := json.Marshal(uniqueWriteExampleArgs(slot, g))
	if err != nil {
		return `{"slot":"Weapon 1","rarity":"UNIQUE","name":"The Last Lament","base":"Desolate Crossbow"}`
	}
	return string(raw)
}

func attachUniqueWriteExample(row map[string]any, it Item, g *GemInfo) {
	if row == nil {
		return
	}
	slot := asString(row["slot"])
	if slot == "" {
		slot = it.Slot
	}
	if g == nil {
		g = uniqueCatalogIdentity(it)
	}
	row["exampleArgs"] = uniqueWriteExampleArgs(slot, g)
}

func officialUniqueModLines(g *GemInfo) []string {
	if g == nil {
		return nil
	}
	if len(g.ItemLines) > 0 {
		_, _, rest := itemHeaderParts(g.ItemLines)
		class := uniqueItemClass(g.Slot)
		var mods []string
		for _, line := range rest {
			t := strings.TrimSpace(line)
			if t == "" {
				continue
			}
			if t == "--------" {
				if len(mods) > 0 && mods[len(mods)-1] != "--------" {
					mods = append(mods, "--------")
				}
				continue
			}
			if class != "" && strings.EqualFold(t, class) {
				continue
			}
			if strings.EqualFold(t, strings.TrimSpace(g.En)) || strings.EqualFold(t, strings.TrimSpace(g.ZhTw)) || strings.EqualFold(t, strings.TrimSpace(g.Base)) {
				continue
			}
			mods = append(mods, t)
		}
		if len(mods) > 0 {
			return mods
		}
	}
	out := make([]string, 0, len(g.StatLines))
	for _, line := range g.StatLines {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func officialUniquePaste(g *GemInfo) []string {
	if g == nil {
		return nil
	}
	tw := strings.TrimSpace(g.ZhTw)
	if tw == "" {
		tw = strings.TrimSpace(g.En)
	}
	base := strings.TrimSpace(g.Base)
	mods := officialUniqueModLines(g)
	if (tw == "" && base == "") || len(mods) == 0 {
		return nil
	}
	out := []string{"Rarity: UNIQUE"}
	if tw != "" {
		out = append(out, tw)
	}
	if base != "" && !strings.EqualFold(base, tw) {
		out = append(out, base)
	}
	out = append(out, "--------")
	out = append(out, mods...)
	return out
}

func canonicalizeUniqueItem(it Item) Item {
	it.Lines = rewritePrefixedItemLines(it.Lines)
	g := uniqueCatalogIdentity(it)
	if g == nil {
		return it
	}
	if !itemRarityIsUnique(it.Lines) && itemSuppliesRareAffixes(it) {
		return it
	}
	lines := officialUniquePaste(g)
	if len(lines) == 0 {
		return it
	}
	it.Lines = lines
	return it
}

func lookupUniqueByName(name string) *GemInfo {
	ensureUniqueIndex()
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return nil
	}
	if g := uniqueByName[key]; g != nil {
		return g
	}
	if g := LookupDescribed(name); g != nil && strings.EqualFold(g.Kind, KindUnique) {
		return g
	}
	return nil
}

func uniqueNamedAsRare(it Item) *GemInfo {
	if itemRarityIsUnique(it.Lines) {
		return nil
	}
	return lookupUniqueByName(itemRareName(it.Lines))
}

func uniqueHitForLine(line string) *GemInfo {
	ensureUniqueIndex()
	k := normalizeModLine(line)
	if k == "" {
		return nil
	}
	if hits := uniqueByNormLine[k]; len(hits) > 0 {
		return hits[0]
	}
	return nil
}

func uniqueOnlyHitsOnRare(it Item) []map[string]any {
	if itemRarityIsUnique(it.Lines) {
		return nil
	}
	ensureUniqueIndex()
	var out []map[string]any
	seen := map[string]bool{}
	if g := uniqueNamedAsRare(it); g != nil {
		name := strings.TrimSpace(itemRareName(it.Lines))
		out = append(out, uniqueOnlyRow(it, name, g, "uniqueNameOnRare"))
		seen["name:"+strings.ToLower(name)] = true
	}
	baseName := itemCatalogBase(it)
	if baseName == "" {
		baseName = itemDeclaredBase(it.Lines)
	}
	base := LookupItemBase(baseName)
	tags := itemSpawnTags(base)
	for _, line := range it.Lines {
		if skipUniqueScanLine(line) {
			continue
		}
		trim := strings.TrimSpace(line)
		key := strings.ToLower(trim)
		if seen[key] {
			continue
		}
		grants := isGrantsSkillLine(trim)
		if !grants {
			if _, matched, _ := affixCanRollOnBaseDetail(trim, tags); matched {
				continue
			}
		}
		g := uniqueHitForLine(trim)
		if g == nil && !grants {
			continue
		}
		seen[key] = true
		out = append(out, uniqueOnlyRow(it, trim, g, "uniqueOnlyMod"))
	}
	return out
}

func uniqueOnlyRow(it Item, line string, g *GemInfo, reason string) map[string]any {
	slot := normalizeEquipmentSlot(it.Slot)
	base := itemCatalogBase(it)
	if base == "" {
		base = itemDeclaredBase(it.Lines)
	}
	detail := "詞綴「" + line + "」是傳奇專屬，不能寫在 Rarity: RARE 上。請 webpob_read_description 查傳奇目錄，用 rarity: \"UNIQUE\" 寫入完整傳奇，不要把傳奇詞綴貼到稀有物品上。"
	if g != nil {
		tw := strings.TrimSpace(g.ZhTw)
		if tw == "" {
			tw = g.En
		}
		en := strings.TrimSpace(g.En)
		ubase := strings.TrimSpace(g.Base)
		example := uniqueWriteExampleJSON(slot, g)
		if reason == "uniqueNameOnRare" {
			detail = fmt.Sprintf("名稱「%s」是傳奇「%s」（%s），不能當稀有物品名。請改 rarity: \"UNIQUE\"、name: \"%s\"／%s、base: \"%s\" 裝備完整傳奇，例如 %s，或改用繁中稀有名加上能骰的稀有詞綴，不要把傳奇詞綴貼到稀有物品上。", line, tw, en, en, tw, ubase, example)
		} else {
			detail = fmt.Sprintf("詞綴「%s」是傳奇「%s」（%s）專屬，不能寫在 Rarity: RARE 上。請用 rarity: \"UNIQUE\"、name: \"%s\"／%s、base: \"%s\" 裝備完整傳奇，例如 %s，不要把傳奇詞綴貼到稀有物品上。", line, tw, en, en, tw, ubase, example)
		}
	}
	row := map[string]any{
		"slot":     slot,
		"base":     base,
		"line":     line,
		"reason":   reason,
		"detailTw": detail,
	}
	if g != nil {
		row["uniqueEn"] = g.En
		row["uniqueTw"] = g.ZhTw
		row["uniqueBase"] = g.Base
		row["uniqueSlot"] = g.Slot
	}
	attachUniqueWriteExample(row, it, g)
	return row
}
