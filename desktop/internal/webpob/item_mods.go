package webpob

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"strings"
	"sync"
	"unicode"
)

// ItemMod is one explicit/implicit/corruption entry from poe2-item-mods.json.
type ItemMod struct {
	ID      string
	Affix   string
	Kind    string
	Stats   []string
	StatsTW []string
	Weights map[string]int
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
	ID  string         `json:"id"`
	A   string         `json:"a"`
	T   string         `json:"t"`
	S   []string       `json:"s"`
	Stw []string       `json:"stw"`
	W   map[string]int `json:"w"`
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
			ID:      src.ID,
			Affix:   src.A,
			Kind:    src.T,
			Stats:   append([]string(nil), src.S...),
			StatsTW: append([]string(nil), src.Stw...),
			Weights: src.W,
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
	s = affixNumRe.ReplaceAllString(s, "#")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || r == '(' || r == ')' || r == '（' || r == '）' || r == ',' || r == '，' || r == '"' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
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

func modSpawnsOn(m *ItemMod, tags []string) bool {
	if m == nil || len(m.Weights) == 0 {
		return false
	}
	for _, tag := range tags {
		if m.Weights[tag] > 0 {
			return true
		}
	}
	return false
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
	return !isItemModLine(s)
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
	rarity, _, _ := itemHeaderParts(lines)
	return strings.EqualFold(strings.TrimSpace(rarity), "UNIQUE") || strings.EqualFold(rarity, "傳奇")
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
	mods := matchItemMods(line)
	if len(mods) == 0 {
		return false, false
	}
	for _, m := range mods {
		if modSpawnsOn(m, tags) {
			return true, true
		}
	}
	return false, true
}

func itemAffixWarningsFor(it Item) []map[string]any {
	slot := normalizeEquipmentSlot(it.Slot)
	if skipAffixSlot(slot) || itemRarityIsUnique(it.Lines) {
		return nil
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
	for _, line := range itemExplicitModLines(it.Lines) {
		ok, matched := affixCanRollOnBase(line, tags)
		if ok {
			continue
		}
		detail := "詞綴「" + line + "」不能在 " + base.Name + " 上取得。"
		if !matched {
			detail = "詞綴「" + line + "」不在嵌入的 PoE2 詞綴資料裡，不能當成有效詞綴。"
		} else {
			detail += "請改成這個底材能骰出的詞綴。"
		}
		out = append(out, map[string]any{
			"slot":     slot,
			"base":     base.Name,
			"line":     line,
			"reason":   "unobtainableAffix",
			"detailTw": detail,
		})
	}
	return out
}

func itemAffixWarnings(snap Snapshot) []map[string]any {
	var out []map[string]any
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		out = append(out, itemAffixWarningsFor(it)...)
	}
	return out
}
