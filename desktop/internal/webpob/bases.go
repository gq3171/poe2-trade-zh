package webpob

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// ItemBase is one WebPoB poe2-bases.json entry the calculator matches by English name.
type ItemBase struct {
	Name         string
	Type         string
	Tags         []string
	Zh           string
	ZhTw         string
	Level        int
	Armour       int
	Evasion      int
	EnergyShield int
	WeaponMin    float64
	WeaponMax    float64
	AttackSpeed  float64
	CritChance   float64
	TwoHanded    bool
	Implicit     string
	Str          int
	Dex          int
	Int          int
}

type BaseResolution struct {
	Slot   string
	From   string
	To     string
	Reason string // mapped | auto | unknown
}

type baseHint struct {
	Slot          string
	Class         string
	Skill         *GemInfo
	Level         int
	Name          string
	Text          string
	From          string
	Calc          LiveCalc
	RejectGeneric bool
}

type basesFile struct {
	Bases map[string]baseJSON `json:"bases"`
}

type baseJSON struct {
	Zh   string    `json:"zh"`
	ZhTw string    `json:"zhTw"`
	T    string    `json:"t"`
	G    []string  `json:"g"`
	RQ   []float64 `json:"rq"`
	A    []float64 `json:"a"`
	W    []any     `json:"w"`
	I    string    `json:"i"`
}

type i18nBasesFile struct {
	Bases map[string]string `json:"bases"`
}

var (
	baseMu      sync.Mutex
	baseCatalog []*ItemBase
	baseByKey   map[string]*ItemBase
)

var genericTypeAliases = []struct {
	typ     string
	needles []string
}{
	{typ: "Crossbow", needles: []string{"crossbow", "十字弓", "戰弩", "战弩"}},
	{typ: "Quarterstaff", needles: []string{"quarterstaff", "warstaff", "長杖", "长杖", "細杖", "细杖"}},
	{typ: "Two Hand Mace", needles: []string{"two hand mace", "two-hand mace", "雙手錘", "双手锤"}},
	{typ: "Two Hand Sword", needles: []string{"two hand sword", "two-hand sword", "雙手劍", "双手剑"}},
	{typ: "Two Hand Axe", needles: []string{"two hand axe", "two-hand axe", "雙手斧", "双手斧"}},
	{typ: "One Hand Mace", needles: []string{"one hand mace", "one-hand mace", "單手錘", "单手锤"}},
	{typ: "One Hand Sword", needles: []string{"one hand sword", "one-hand sword", "單手劍", "单手剑"}},
	{typ: "One Hand Axe", needles: []string{"one hand axe", "one-hand axe", "單手斧", "单手斧"}},
	{typ: "Body Armour", needles: []string{"body armour", "body armor", "胸甲", "鎧甲", "铠甲", "衣服", "袍"}},
	{typ: "Helmet", needles: []string{"helmet", "helm", "頭盔", "头盔", "頭冠", "头冠", "面罩", "巨盔"}},
	{typ: "Gloves", needles: []string{"gloves", "glove", "mitts", "gauntlets", "手套", "護手"}},
	{typ: "Boots", needles: []string{"boots", "slippers", "sabatons", "鞋子", "長靴", "短靴", "靴"}},
	{typ: "Shield", needles: []string{"shield", "buckler", "targe", "盾"}},
	{typ: "Focus", needles: []string{"focus", "法器", "焦點", "焦点"}},
	{typ: "Amulet", needles: []string{"amulet", "護符", "护符", "項鍊", "项链"}},
	{typ: "Belt", needles: []string{"belt", "腰帶", "腰带"}},
	{typ: "Ring", needles: []string{"ring", "戒指"}},
	{typ: "Wand", needles: []string{"wand", "法杖"}},
	{typ: "Staff", needles: []string{"staff", "法杖長杖"}},
	{typ: "Bow", needles: []string{"bow", "短弓", "長弓", "长弓", "戰弓", "战弓"}},
	{typ: "Spear", needles: []string{"spear", "長矛", "长矛", "矛"}},
	{typ: "Dagger", needles: []string{"dagger", "匕首"}},
	{typ: "Claw", needles: []string{"claw", "爪"}},
	{typ: "Flail", needles: []string{"flail", "連枷", "连枷"}},
	{typ: "Sceptre", needles: []string{"sceptre", "scepter", "權杖", "权杖"}},
	{typ: "Quiver", needles: []string{"quiver", "箭袋"}},
	{typ: "Jewel", needles: []string{"jewel", "珠寶", "珠宝"}},
	{typ: "Life Flask", needles: []string{"life flask", "生命藥劑", "生命药剂"}},
	{typ: "Mana Flask", needles: []string{"mana flask", "魔力藥劑", "魔力药剂"}},
}

var slotDefaultType = map[string]string{
	"Helmet":      "Helmet",
	"Body Armour": "Body Armour",
	"Gloves":      "Gloves",
	"Boots":       "Boots",
	"Belt":        "Belt",
	"Amulet":      "Amulet",
	"Ring 1":      "Ring",
	"Ring 2":      "Ring",
	"Weapon 2":    "Focus",
	"Flask 1":     "Life Flask",
	"Flask 2":     "Mana Flask",
	"Charm 1":     "Charm",
}

var classWeaponType = map[string]string{
	"Mercenary": "Crossbow",
	"Ranger":    "Bow",
	"Huntress":  "Spear",
	"Monk":      "Quarterstaff",
	"Warrior":   "Two Hand Mace",
	"Sorceress": "Wand",
	"Witch":     "Wand",
	"Druid":     "Talisman",
}

var classArmourTag = map[string]string{
	"Warrior":   "str_armour",
	"Mercenary": "str_dex_armour",
	"Ranger":    "dex_armour",
	"Huntress":  "dex_armour",
	"Monk":      "dex_int_armour",
	"Sorceress": "int_armour",
	"Witch":     "int_armour",
	"Druid":     "str_int_armour",
}

var expertPrefixes = []string{
	"expert ", "advanced ", "exceptional ", "fine ",
	"專家", "進階", "卓越", "精良", "精兵", "傭兵", "佣兵",
}

// LoadBaseCatalogFS reads poe2-bases.json plus zh-TW i18n base names from a WebPoB app/ root.
func LoadBaseCatalogFS(root fs.FS) error {
	raw, err := fs.ReadFile(root, "data/poe2-bases.json")
	if err != nil {
		return err
	}
	var i18n i18nBasesFile
	if tw, err := fs.ReadFile(root, "data/poe2-i18n-zh-TW.json"); err == nil {
		_ = json.Unmarshal(tw, &i18n)
	}
	if err := setBaseCatalog(raw, i18n.Bases); err != nil {
		return err
	}
	meta, err := fs.ReadFile(root, "data/poe2-metadata-index.json")
	if err != nil {
		return nil
	}
	return mergeFlaskBasesFromMetadata(meta, i18n.Bases)
}

func LoadBaseCatalogFromDisk() error {
	return LoadBaseCatalogFS(embeddedWebPoB())
}

func ensureBaseCatalog() {
	baseMu.Lock()
	n := len(baseCatalog)
	baseMu.Unlock()
	if n > 0 {
		return
	}
	_ = LoadBaseCatalogFS(embeddedWebPoB())
}

func setBaseCatalog(raw []byte, i18n map[string]string) error {
	baseMu.Lock()
	defer baseMu.Unlock()
	if len(baseCatalog) > 0 {
		return nil
	}
	var file basesFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return err
	}
	out := make([]*ItemBase, 0, len(file.Bases))
	idx := make(map[string]*ItemBase, len(file.Bases)*6)
	put := func(key string, b *ItemBase) {
		key = strings.ToLower(strings.TrimSpace(key))
		if key == "" {
			return
		}
		if _, ok := idx[key]; !ok {
			idx[key] = b
		}
		tw := tradify(key)
		if tw != key {
			if _, ok := idx[tw]; !ok {
				idx[tw] = b
			}
		}
	}
	for name, src := range file.Bases {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		b := &ItemBase{
			Name:     name,
			Type:     strings.TrimSpace(src.T),
			Tags:     append([]string(nil), src.G...),
			Zh:       strings.TrimSpace(src.Zh),
			ZhTw:     strings.TrimSpace(src.ZhTw),
			Implicit: src.I,
		}
		if tw := strings.TrimSpace(i18n[name]); tw != "" {
			b.ZhTw = tw
		}
		if len(src.RQ) > 0 {
			b.Level = int(src.RQ[0])
		}
		if len(src.RQ) > 1 {
			b.Str = int(src.RQ[1])
		}
		if len(src.RQ) > 2 {
			b.Dex = int(src.RQ[2])
		}
		if len(src.RQ) > 3 {
			b.Int = int(src.RQ[3])
		}
		if len(src.A) > 0 {
			b.Armour = int(src.A[0])
		}
		if len(src.A) > 1 {
			b.Evasion = int(src.A[1])
		}
		if len(src.A) > 2 {
			b.EnergyShield = int(src.A[2])
		}
		parseWeaponStats(src.W, b)
		for _, t := range b.Tags {
			switch strings.ToLower(t) {
			case "twohand", "two_hand_weapon", "two_hand":
				b.TwoHanded = true
			}
		}
		switch b.Type {
		case "Crossbow", "Bow", "Two Hand Sword", "Two Hand Mace", "Two Hand Axe", "Quarterstaff", "Staff":
			b.TwoHanded = true
		}
		out = append(out, b)
		put(b.Name, b)
		put(b.Zh, b)
		put(b.ZhTw, b)
		put(tradify(b.Zh), b)
	}
	baseCatalog = out
	baseByKey = idx
	return nil
}

func parseWeaponStats(w []any, b *ItemBase) {
	if b == nil || len(w) == 0 {
		return
	}
	nums := make([]float64, 0, 4)
	for _, v := range w {
		switch n := v.(type) {
		case float64:
			nums = append(nums, n)
		case json.Number:
			f, _ := n.Float64()
			nums = append(nums, f)
		}
		if len(nums) == 4 {
			break
		}
	}
	if len(nums) > 0 {
		b.WeaponMin = nums[0]
	}
	if len(nums) > 1 {
		b.WeaponMax = nums[1]
	}
	if len(nums) > 2 {
		b.AttackSpeed = nums[2]
	}
	if len(nums) > 3 {
		b.CritChance = nums[3]
	}
}

func resetBaseCatalogForTest() {
	baseMu.Lock()
	baseCatalog = nil
	baseByKey = nil
	baseMu.Unlock()
}

// LookupItemBase finds a WebPoB base by English or localized name.
func LookupItemBase(name string) *ItemBase {
	ensureBaseCatalog()
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return nil
	}
	baseMu.Lock()
	defer baseMu.Unlock()
	if b := baseByKey[key]; b != nil {
		return b
	}
	if b := baseByKey[tradify(key)]; b != nil {
		return b
	}
	return nil
}

func lookupBaseLoose(name string) *ItemBase {
	if b := LookupItemBase(name); b != nil {
		return b
	}
	stripped := stripExpertPrefix(name)
	if stripped != name {
		if b := LookupItemBase(stripped); b != nil {
			return b
		}
	}
	if u := lookupUniqueBase(name); u != nil {
		return u
	}
	return nil
}

func lookupUniqueBase(name string) *ItemBase {
	g := LookupDescribed(name)
	if g == nil || !strings.EqualFold(g.Kind, KindUnique) {
		return nil
	}
	if b := LookupItemBase(g.Base); b != nil {
		return b
	}
	return nil
}

func stripExpertPrefix(name string) string {
	s := strings.TrimSpace(name)
	low := strings.ToLower(s)
	for _, p := range expertPrefixes {
		if strings.HasPrefix(low, strings.ToLower(p)) {
			return strings.TrimSpace(s[len(p):])
		}
		if strings.HasPrefix(s, p) {
			return strings.TrimSpace(s[len([]byte(p)):])
		}
	}
	return s
}

func resolveItemBase(it Item, hint baseHint) (Item, *BaseResolution) {
	if len(it.Lines) == 0 {
		return it, nil
	}
	hint.Slot = normalizeEquipmentSlot(it.Slot)
	if hint.Text == "" {
		hint.Text = strings.Join(it.Lines, "\n")
	}
	if hint.Name == "" {
		hint.Name = itemRareName(it.Lines)
	}
	from := itemDeclaredBase(it.Lines)
	if from == "" {
		from = hint.Name
	}
	hint.From = from
	if isGenericJewelleryName(from) {
		return it, &BaseResolution{Slot: hint.Slot, From: from, Reason: "unknown"}
	}
	to, reason := resolveBaseName(from, hint)
	if reason == "wrongSlot" {
		return it, &BaseResolution{Slot: hint.Slot, From: from, To: to, Reason: "wrongSlot"}
	}
	if to == "" {
		if LookupItemBase(from) != nil {
			return it, nil
		}
		return it, &BaseResolution{Slot: hint.Slot, From: from, Reason: "unknown"}
	}
	if strings.EqualFold(to, from) {
		return it, nil
	}
	it.Lines = replaceItemBase(it.Lines, to)
	return it, &BaseResolution{Slot: hint.Slot, From: from, To: to, Reason: reason}
}

func resolveItemsForWrite(items []Item, hint baseHint) ([]Item, []map[string]any, []map[string]any) {
	if len(items) == 0 {
		return items, nil, nil
	}
	out := make([]Item, 0, len(items))
	var resolved []map[string]any
	var warns []map[string]any
	for _, it := range items {
		it = canonicalizeUniqueItem(it)
		var canonicalUnique *GemInfo
		if itemRarityIsUnique(it.Lines) {
			g := uniqueCatalogIdentity(it)
			if g == nil || len(officialUniqueModLines(g)) == 0 {
				example := uniqueWriteExampleJSON(it.Slot, nil)
				w := map[string]any{
					"slot":     normalizeEquipmentSlot(it.Slot),
					"reason":   "unknownUnique",
					"detailTw": "Rarity: UNIQUE 必須是傳奇目錄裡的真實傳奇，並寫入該傳奇的官方詞綴。請用 webpob_read_description 查該傳奇的官方名稱與正規底材，不要把自訂稀有詞綴或空白 lines 寫成 UNIQUE。可直接用 exampleArgs，例如 " + example + "。",
				}
				attachUniqueWriteExample(w, it, nil)
				warns = append(warns, w)
				continue
			}
			canonicalUnique = g
		}
		slotHint := hint
		slotHint.Slot = normalizeEquipmentSlot(it.Slot)
		canonicalUniqueBase := canonicalUnique != nil &&
			strings.TrimSpace(canonicalUnique.Base) != "" &&
			LookupItemBase(canonicalUnique.Base) == nil &&
			strings.EqualFold(strings.TrimSpace(itemDeclaredBase(it.Lines)), strings.TrimSpace(canonicalUnique.Base))
		if canonicalUniqueBase {
			if !canonicalUniqueSlotCompatible(canonicalUnique.Slot, slotHint.Slot) {
				suggest := suggestWearableBases(slotHint, 5)
				detail := "傳奇「" + displayNameTW(canonicalUnique) + "」底材「" + canonicalUnique.Base + "」不屬於欄位 " + slotHint.Slot + "（應裝備於 " + canonicalUnique.Slot + "），沒有寫入。"
				w := map[string]any{
					"slot":     slotHint.Slot,
					"from":     canonicalUnique.Base,
					"to":       "",
					"reason":   "wrongSlot",
					"detailTw": detail,
				}
				if len(suggest) > 0 {
					w["suggestedBases"] = suggest
				}
				warns = append(warns, w)
				continue
			}
			if hint.Level > 0 {
				if reqLv := uniqueReqLevel(canonicalUnique); reqLv > hint.Level {
					warns = append(warns, map[string]any{
						"slot":           slotHint.Slot,
						"from":           canonicalUnique.Base,
						"to":             "",
						"reason":         "itemReqLevelTooHigh",
						"requiredLevel":  reqLv,
						"characterLevel": hint.Level,
						"detailTw":       fmt.Sprintf("傳奇「%s」需求等級 %d，目前角色只有 %d，不能寫入。", displayNameTW(canonicalUnique), reqLv, hint.Level),
						"suggestedBases": suggestWearableBases(slotHint, 8),
					})
					continue
				}
			}
			out = append(out, ensureDeclaredItemLevel(it, hint.Level))
			continue
		}
		it, res := resolveItemBase(it, slotHint)
		if res != nil {
			row := map[string]any{
				"slot":   res.Slot,
				"from":   res.From,
				"to":     res.To,
				"reason": res.Reason,
			}
			if res.To != "" {
				resolved = append(resolved, row)
			}
			if res.Reason == "auto" || res.Reason == "unknown" || res.Reason == "wrongSlot" {
				suggest := suggestWearableBases(slotHint, 5)
				detail := "底材「" + res.From + "」不是 WebPoB 可計算的真實底材。"
				if res.Reason == "wrongSlot" {
					detail = "底材「" + res.From + "」不屬於欄位 " + res.Slot + "，沒有寫入。"
					if names := suggestedBasesWithLevels(suggest); names != "" {
						detail += "這個欄位的真實底材例如 " + names + "。請用屬於該欄的英文底材名再寫。"
					}
				} else if res.Reason == "unknown" {
					detail += "沒有改寫成高需求底材。"
					if names := suggestedBasesWithLevels(suggest); names != "" {
						if slotHint.Level > 0 {
							detail += fmt.Sprintf("角色等級 %d 可穿的真實底材例如 %s。請用其中一個英文底材名再寫。", slotHint.Level, names)
						} else {
							detail += "真實底材例如 " + names + "。請用其中一個英文底材名再寫。"
						}
					} else {
						detail += "請改用嵌入資料裡的真實 PoE2 英文底材。"
					}
				} else if res.To != "" {
					detail += "已改成目前等級可穿的 " + res.To + "，請之後沿用這個英文底材名。"
				}
				w := map[string]any{
					"slot":     res.Slot,
					"from":     res.From,
					"to":       res.To,
					"reason":   res.Reason,
					"detailTw": detail,
				}
				if res.Reason == "unknown" {
					w["reason"] = "unknownBase"
				}
				if res.Reason == "unknown" || res.Reason == "wrongSlot" {
					if len(suggest) > 0 {
						w["suggestedBases"] = suggest
					}
				}
				warns = append(warns, w)
			}
			if res.Reason == "unknown" || res.Reason == "wrongSlot" {
				continue
			}
		}
		if hint.Level > 0 {
			if base := LookupItemBase(itemCatalogBase(it)); base != nil && base.Level > hint.Level {
				warns = append(warns, map[string]any{
					"slot":           normalizeEquipmentSlot(it.Slot),
					"from":           base.Name,
					"to":             "",
					"reason":         "itemReqLevelTooHigh",
					"requiredLevel":  base.Level,
					"characterLevel": hint.Level,
					"detailTw":       fmt.Sprintf("底材「%s」需求等級 %d，目前角色只有 %d，不能寫入。請用該等級能穿的真實底材。", base.Name, base.Level, hint.Level),
					"suggestedBases": suggestWearableBases(slotHint, 8),
				})
				continue
			}
		}
		issues := itemAffixWarningsForLevel(it, hint.Level, hint.Calc)
		if len(issues) == 0 {
			issues = itemStageLevelWarnings(it, hint.Level)
		} else {
			issues = append(issues, itemStageLevelWarnings(it, hint.Level)...)
		}
		if len(issues) > 0 {
			for _, w := range issues {
				w["written"] = false
				warns = append(warns, w)
			}
			continue
		}
		out = append(out, ensureDeclaredItemLevel(it, hint.Level))
	}
	return out, resolved, warns
}

func canonicalUniqueSlotCompatible(uniqueSlot, targetSlot string) bool {
	u := normalizeEquipmentSlot(uniqueSlot)
	t := normalizeEquipmentSlot(targetSlot)
	if u == "" || t == "" {
		return true
	}
	if strings.EqualFold(u, t) {
		return true
	}
	if (u == "Ring 1" || u == "Ring 2") && (t == "Ring 1" || t == "Ring 2") {
		return true
	}
	if strings.HasPrefix(u, "Flask") && strings.HasPrefix(t, "Flask") {
		return true
	}
	if strings.HasPrefix(u, "Charm") && strings.HasPrefix(t, "Charm") {
		return true
	}
	if strings.HasPrefix(u, "Jewel") && strings.HasPrefix(t, "Jewel") {
		return true
	}
	return false
}

func attachResolvedBases(out map[string]any, resolved []map[string]any, warns []map[string]any) {
	if out == nil {
		return
	}
	if len(resolved) > 0 {
		out["resolvedBases"] = resolved
	}
	if len(warns) > 0 {
		out["itemWarnings"] = warns
	}
}

func isGenericJewelleryName(s string) bool {
	raw := tradify(strings.TrimSpace(s))
	if raw == "" {
		return false
	}
	switch strings.ToLower(raw) {
	case "ring", "戒指",
		"amulet", "護符", "护符", "項鍊", "项链",
		"belt", "腰帶", "腰带":
		return true
	}
	return false
}

func isGenericFlaskName(s string) bool {
	raw := tradify(strings.TrimSpace(s))
	if raw == "" {
		return false
	}
	switch strings.ToLower(raw) {
	case "life flask", "mana flask", "flask",
		"藥劑", "药剂", "生命藥劑", "生命药剂", "魔力藥劑", "魔力药剂",
		"charm", "符咒":
		return true
	}
	return false
}

func resolveBaseName(from string, hint baseHint) (string, string) {
	from = strings.TrimSpace(from)
	if isGenericJewelleryName(from) || isGenericFlaskName(from) {
		return "", "unknown"
	}
	if from == "" {
		if hint.RejectGeneric {
			return "", "unknown"
		}
		if !isExactGenericType(hint.Name) && wantedItemType(hint) == "" {
			return "", "unknown"
		}
		picked := pickWearableBase(hint)
		if picked == nil {
			return "", "unknown"
		}
		return picked.Name, "auto"
	}
	if b := LookupItemBase(from); b != nil {
		if !baseFitsSlot(b, hint.Slot) {
			return b.Name, "wrongSlot"
		}
		return b.Name, "exact"
	}
	if b := lookupBaseLoose(from); b != nil {
		if !baseFitsSlot(b, hint.Slot) {
			return b.Name, "wrongSlot"
		}
		return b.Name, "mapped"
	}
	if isExactGenericType(from) {
		if hint.RejectGeneric {
			return "", "unknown"
		}
		picked := pickWearableBase(hint)
		if picked == nil {
			return "", "unknown"
		}
		return picked.Name, "auto"
	}
	if stripped := stripExpertPrefix(from); stripped != from {
		picked := pickWearableBase(hint)
		if picked == nil {
			return "", "unknown"
		}
		return picked.Name, "auto"
	}
	return "", "unknown"
}

func isExactGenericType(s string) bool {
	raw := tradify(strings.TrimSpace(s))
	if raw == "" {
		return false
	}
	low := strings.ToLower(raw)
	for _, a := range genericTypeAliases {
		for _, n := range a.needles {
			if low == strings.ToLower(n) || raw == n {
				return true
			}
		}
	}
	return false
}

func pickWearableBase(hint baseHint) *ItemBase {
	ensureBaseCatalog()
	wantType := wantedItemType(hint)
	if wantType == "" {
		return nil
	}
	wantTags := wantedArmourTags(hint)
	maxLv := hint.Level
	if maxLv <= 0 {
		maxLv = 99
	}
	baseMu.Lock()
	defer baseMu.Unlock()
	var best *ItemBase
	bestScore := -1 << 20
	for _, b := range baseCatalog {
		if b == nil || !strings.EqualFold(b.Type, wantType) {
			continue
		}
		if b.Level > maxLv {
			continue
		}
		sc := scoreItemBase(b, hint, wantTags)
		if sc > bestScore {
			bestScore = sc
			best = b
		}
	}
	return best
}

func suggestWearableBases(hint baseHint, limit int) []map[string]any {
	ensureBaseCatalog()
	wantType := wantedItemType(hint)
	if wantType == "" {
		return nil
	}
	if limit <= 0 {
		limit = 8
	}
	maxLv := hint.Level
	wantTags := wantedArmourTags(hint)
	baseMu.Lock()
	var wear []*ItemBase
	for _, b := range baseCatalog {
		if b == nil || !strings.EqualFold(b.Type, wantType) {
			continue
		}
		if hasBaseTag(b, "runeforged") || hasBaseTag(b, "cannon") {
			continue
		}
		if maxLv > 0 && b.Level > maxLv {
			continue
		}
		wear = append(wear, b)
	}
	baseMu.Unlock()
	if hint.Level >= 80 {
		endgame := wear[:0]
		for _, b := range wear {
			if b.Level > 16 {
				endgame = append(endgame, b)
			}
		}
		if len(endgame) > 0 {
			wear = endgame
		}
	}
	sort.Slice(wear, func(i, j int) bool {
		si, sj := scoreItemBase(wear[i], hint, wantTags), scoreItemBase(wear[j], hint, wantTags)
		if si != sj {
			return si > sj
		}
		if wear[i].Level != wear[j].Level {
			return wear[i].Level > wear[j].Level
		}
		return wear[i].Name < wear[j].Name
	})
	if len(wear) > limit {
		wear = wear[:limit]
	}
	out := make([]map[string]any, 0, len(wear))
	for _, b := range wear {
		row := map[string]any{
			"name":  b.Name,
			"level": b.Level,
			"type":  b.Type,
		}
		if zh := strings.TrimSpace(b.ZhTw); zh != "" {
			row["zhTw"] = zh
		}
		if b.Str > 0 {
			row["reqStr"] = b.Str
		}
		if b.Dex > 0 {
			row["reqDex"] = b.Dex
		}
		if b.Int > 0 {
			row["reqInt"] = b.Int
		}
		out = append(out, row)
	}
	return out
}

// maxCatalogBaseLevelForSlot is the highest wearable catalog base req for this
// slot at or below charLevel. PoE2 jewellery tops out far below armour/weapons
// (Gold Ring req 40 is already at/near the ring table ceiling).
func maxCatalogBaseLevelForSlot(slot string, charLevel int) int {
	ensureBaseCatalog()
	wantType := wantedItemType(baseHint{Slot: slot, Level: charLevel})
	if wantType == "" {
		return 0
	}
	maxLv := 0
	baseMu.Lock()
	for _, b := range baseCatalog {
		if b == nil || !strings.EqualFold(b.Type, wantType) {
			continue
		}
		if hasBaseTag(b, "runeforged") || hasBaseTag(b, "cannon") {
			continue
		}
		if charLevel > 0 && b.Level > charLevel {
			continue
		}
		if b.Level > maxLv {
			maxLv = b.Level
		}
	}
	baseMu.Unlock()
	return maxLv
}

func suggestedBasesBySlotForLevel(snap Snapshot, limit int) map[string][]string {
	if limit <= 0 {
		limit = 3
	}
	var mainSkill *GemInfo
	if len(snap.Skills) > 0 && len(snap.Skills[0].Gems) > 0 {
		g := snap.Skills[0].Gems[0]
		if g.SkillID != "" {
			mainSkill = LookupGem(g.SkillID)
		}
		if mainSkill == nil && g.NameSpec != "" {
			mainSkill = LookupGem(g.NameSpec)
		}
	}
	slots := []string{"Weapon 1", "Helmet", "Body Armour", "Gloves", "Boots", "Belt", "Amulet", "Ring 1"}
	out := make(map[string][]string, len(slots))
	for _, slot := range slots {
		rows := suggestWearableBases(baseHint{
			Slot:  slot,
			Class: snap.ClassName,
			Skill: mainSkill,
			Level: snap.Level,
		}, limit)
		names := make([]string, 0, len(rows))
		for _, r := range rows {
			if n := asString(r["name"]); n != "" {
				names = append(names, n)
			}
		}
		if len(names) > 0 {
			out[slot] = names
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func suggestedBaseNames(rows []map[string]any) string {
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		if n := asString(row["name"]); n != "" {
			names = append(names, n)
		}
	}
	return strings.Join(names, "、")
}

func suggestedBasesWithLevels(rows []map[string]any) string {
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		n := asString(row["name"])
		if n == "" {
			continue
		}
		label := n
		if zh := asString(row["zhTw"]); zh != "" {
			label += " / " + zh
		}
		var meta []string
		if lv := asInt(row["level"]); lv > 0 {
			meta = append(meta, fmt.Sprintf("需求等級 %d", lv))
		}
		var reqs []string
		if v := asInt(row["reqStr"]); v > 0 {
			reqs = append(reqs, fmt.Sprintf("力%d", v))
		}
		if v := asInt(row["reqDex"]); v > 0 {
			reqs = append(reqs, fmt.Sprintf("敏%d", v))
		}
		if v := asInt(row["reqInt"]); v > 0 {
			reqs = append(reqs, fmt.Sprintf("智%d", v))
		}
		if len(reqs) > 0 {
			meta = append(meta, strings.Join(reqs, "/"))
		}
		if len(meta) > 0 {
			parts = append(parts, fmt.Sprintf("%s（%s）", label, strings.Join(meta, "，")))
		} else {
			parts = append(parts, label)
		}
	}
	return strings.Join(parts, "、")
}

func itemCatalogBase(it Item) string {
	base := itemDeclaredBase(it.Lines)
	if b := LookupItemBase(base); b != nil {
		return b.Name
	}
	if b := LookupItemBase(itemRareName(it.Lines)); b != nil {
		return b.Name
	}
	if base != "" {
		return base
	}
	return itemRareName(it.Lines)
}

func baseFitsSlot(b *ItemBase, slot string) bool {
	if b == nil {
		return false
	}
	slot = normalizeEquipmentSlot(slot)
	if slot == "" {
		return true
	}
	t := strings.TrimSpace(b.Type)
	switch slot {
	case "Helmet":
		return strings.EqualFold(t, "Helmet")
	case "Body Armour":
		return strings.EqualFold(t, "Body Armour")
	case "Gloves":
		return strings.EqualFold(t, "Gloves")
	case "Boots":
		return strings.EqualFold(t, "Boots")
	case "Belt":
		return strings.EqualFold(t, "Belt")
	case "Amulet":
		return strings.EqualFold(t, "Amulet")
	case "Ring 1", "Ring 2":
		return strings.EqualFold(t, "Ring")
	case "Flask 1", "Flask 2":
		return strings.EqualFold(t, "Life Flask") || strings.EqualFold(t, "Mana Flask")
	case "Charm 1":
		return strings.EqualFold(t, "Charm")
	case "Weapon 1":
		return isMainHandType(t)
	case "Weapon 2":
		return isOffHandType(t)
	default:
		return true
	}
}

func isMainHandType(t string) bool {
	switch t {
	case "Crossbow", "Bow", "Wand", "Staff", "Quarterstaff", "Spear", "Dagger", "Claw", "Flail", "Sceptre", "Talisman",
		"One Hand Axe", "One Hand Mace", "One Hand Sword",
		"Two Hand Axe", "Two Hand Mace", "Two Hand Sword",
		"Trap", "Transcendent Limb":
		return true
	default:
		return false
	}
}

func isOffHandType(t string) bool {
	switch t {
	case "Shield", "Focus", "Quiver",
		"Dagger", "Claw", "Wand", "Sceptre", "Flail",
		"One Hand Axe", "One Hand Mace", "One Hand Sword":
		return true
	default:
		return false
	}
}

func wantedItemType(hint baseHint) string {
	if t := genericItemType(hint.From); t != "" {
		return t
	}
	if t := genericItemType(hint.Name + " " + hint.Text); t != "" && slotDefaultType[hint.Slot] == "" {
		return t
	}
	if t := genericItemType(hint.Name + " " + hint.Text); t != "" && (hint.Slot == "Weapon 1" || hint.Slot == "Weapon 2") {
		return t
	}
	if hint.Slot == "Weapon 1" {
		if t := skillWeaponType(hint.Skill); t != "" {
			return t
		}
		if t := classWeaponType[hint.Class]; t != "" {
			return t
		}
	}
	if t := slotDefaultType[hint.Slot]; t != "" {
		if hint.Slot == "Weapon 2" && skillWeaponType(hint.Skill) == "Crossbow" {
			return ""
		}
		return t
	}
	if t := genericItemType(hint.Name + " " + hint.Text); t != "" {
		return t
	}
	return ""
}

func skillWeaponType(skill *GemInfo) string {
	if skill == nil {
		return ""
	}
	blob := strings.ToLower(strings.Join(gemTypeList(skill), " "))
	switch {
	case strings.Contains(blob, "crossbow") || strings.Contains(blob, "grenade"):
		return "Crossbow"
	case strings.Contains(blob, "bow"):
		return "Bow"
	case strings.Contains(blob, "wand"):
		return "Wand"
	case strings.Contains(blob, "quarterstaff") || strings.Contains(blob, "warstaff"):
		return "Quarterstaff"
	case strings.Contains(blob, "spear"):
		return "Spear"
	case strings.Contains(blob, "staff"):
		return "Staff"
	}
	return ""
}

func genericItemType(s string) string {
	raw := tradify(strings.TrimSpace(s))
	if raw == "" {
		return ""
	}
	low := strings.ToLower(raw)
	for _, a := range genericTypeAliases {
		for _, n := range a.needles {
			if low == strings.ToLower(n) || raw == n {
				return a.typ
			}
		}
	}
	for _, a := range genericTypeAliases {
		for _, n := range a.needles {
			if n == "弓" || n == "袍" || n == "盾" || n == "爪" || n == "矛" || n == "靴" {
				continue
			}
			if strings.Contains(low, strings.ToLower(n)) || strings.Contains(raw, n) {
				return a.typ
			}
		}
	}
	return ""
}

func wantedArmourTags(hint baseHint) []string {
	var tags []string
	blob := tradify(strings.ToLower(hint.Text + " " + hint.Name))
	if strings.Contains(blob, "energy shield") || strings.Contains(blob, "能量護盾") || strings.Contains(blob, "能量护盾") {
		tags = append(tags, "int_armour")
	}
	if strings.Contains(blob, "evasion") || strings.Contains(blob, "閃避") || strings.Contains(blob, "闪避") {
		tags = append(tags, "dex_armour")
	}
	if strings.Contains(blob, "armour") || strings.Contains(blob, "armor") || strings.Contains(blob, "護甲") || strings.Contains(blob, "护甲") {
		tags = append(tags, "str_armour")
	}
	if len(tags) == 0 {
		if t := classArmourTag[hint.Class]; t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}

func scoreItemBase(b *ItemBase, hint baseHint, wantTags []string) int {
	if b == nil {
		return -1 << 20
	}
	sc := b.Level * 20
	if hasBaseTag(b, "runeforged") && !strings.Contains(strings.ToLower(hint.From+" "+hint.Name), "rune") {
		sc -= 120
	}
	if hasBaseTag(b, "cannon") {
		sc -= 80
	}
	for _, t := range wantTags {
		if hasBaseTag(b, t) {
			sc += 250
		}
	}
	sc += b.Armour + b.Evasion + b.EnergyShield
	if b.WeaponMin > 0 || b.WeaponMax > 0 {
		aps := b.AttackSpeed
		if aps <= 0 {
			aps = 1
		}
		sc += int((b.WeaponMin + b.WeaponMax) / 2 * aps)
	}
	from := strings.ToLower(hint.From + " " + hint.Name)
	for _, tok := range latinTokens(b.Name) {
		if len(tok) >= 4 && strings.Contains(from, tok) {
			sc += 40
		}
	}
	return sc
}

func hasBaseTag(b *ItemBase, tag string) bool {
	if b == nil {
		return false
	}
	tag = strings.ToLower(tag)
	if strings.EqualFold(b.Type, tag) {
		return true
	}
	for _, t := range b.Tags {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}

func latinTokens(s string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		tok := strings.ToLower(strings.TrimSpace(b.String()))
		b.Reset()
		if tok != "" {
			out = append(out, tok)
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) && r < 128 {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func itemHeaderParts(lines []string) (rarity string, headers []string, rest []string) {
	seenRarity := false
	inRest := false
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if !seenRarity && isRarityLine(trim) {
			rarity = rarityFromLine(trim)
			seenRarity = true
			continue
		}
		if trim == "--------" || inRest {
			inRest = true
			rest = append(rest, line)
			continue
		}
		if seenRarity && trim != "" && isItemModLine(trim) {
			inRest = true
			rest = append(rest, line)
			continue
		}
		if trim == "" {
			if seenRarity && len(headers) > 0 {
				inRest = true
				rest = append(rest, line)
			}
			continue
		}
		headers = append(headers, trim)
	}
	return rarity, headers, rest
}

func isItemModLine(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") {
		return true
	}
	if strings.Contains(s, "%") {
		return true
	}
	low := strings.ToLower(s)
	for _, p := range []string{"requires ", "sockets:", "quality:", "item level:", "rune:", "grants skill"} {
		if strings.HasPrefix(low, p) {
			return true
		}
	}
	if strings.Contains(s, "增加") || strings.Contains(s, "附加") || strings.HasPrefix(s, "獲得") || strings.HasPrefix(s, "获得") {
		return true
	}
	for _, p := range []string{"adds ", "added ", "increased ", "increases ", "increase ", "reduced ", "reduces ", "decrease ", "decreases ", "to maximum"} {
		if strings.Contains(low, p) {
			return true
		}
	}
	return false
}

func itemDeclaredBase(lines []string) string {
	_, headers, _ := itemHeaderParts(lines)
	switch len(headers) {
	case 0:
		return ""
	case 1:
		if LookupItemBase(headers[0]) != nil || lookupBaseLoose(headers[0]) != nil {
			return headers[0]
		}
		if genericItemType(headers[0]) != "" && LookupItemBase(headers[0]) == nil {
			return headers[0]
		}
		return ""
	default:
		return headers[1]
	}
}

func itemRareName(lines []string) string {
	_, headers, _ := itemHeaderParts(lines)
	if len(headers) == 0 {
		return ""
	}
	return headers[0]
}

func replaceItemBase(lines []string, canonical string) []string {
	canonical = strings.TrimSpace(canonical)
	if canonical == "" {
		return lines
	}
	rarity, headers, rest := itemHeaderParts(lines)
	if rarity == "" {
		rarity = "RARE"
	}
	upperRarity := strings.ToUpper(rarity)
	if upperRarity == "NORMAL" || upperRarity == "MAGIC" {
		headers = []string{canonical}
	} else {
		switch len(headers) {
		case 0:
			headers = []string{canonical, canonical}
		case 1:
			headers = []string{headers[0], canonical}
		default:
			headers[1] = canonical
		}
	}
	out := []string{"Rarity: " + upperRarity}
	out = append(out, headers...)
	out = append(out, rest...)
	return out
}

func unknownItemBases(snap Snapshot) []map[string]any {
	var out []map[string]any
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		slot := normalizeEquipmentSlot(it.Slot)
		if slot == "" || strings.HasPrefix(strings.ToLower(slot), "jewel") {
			continue
		}
		base := itemDeclaredBase(it.Lines)
		if base == "" {
			base = itemRareName(it.Lines)
		}
		if LookupItemBase(base) != nil {
			continue
		}
		out = append(out, map[string]any{
			"slot":     slot,
			"base":     base,
			"detailTw": "底材「" + base + "」不在 WebPoB 物品資料庫，武器傷害／護甲會是 0。請改用真實 PoE2 底材（工具會在 resolvedBases 寫入實際使用的英文底材）。",
		})
	}
	return out
}

type metadataIndexFile struct {
	Bases map[string]string `json:"bases"`
}

func mergeFlaskBasesFromMetadata(meta []byte, i18n map[string]string) error {
	if len(meta) == 0 {
		return nil
	}
	var file metadataIndexFile
	if err := json.Unmarshal(meta, &file); err != nil {
		return err
	}
	if len(file.Bases) == 0 {
		return nil
	}
	baseMu.Lock()
	defer baseMu.Unlock()
	if baseByKey == nil {
		baseByKey = map[string]*ItemBase{}
	}
	put := func(key string, b *ItemBase) {
		key = strings.ToLower(strings.TrimSpace(key))
		if key == "" || b == nil {
			return
		}
		if _, ok := baseByKey[key]; !ok {
			baseByKey[key] = b
		}
		tw := tradify(key)
		if tw != key {
			if _, ok := baseByKey[tw]; !ok {
				baseByKey[tw] = b
			}
		}
	}
	for id, name := range file.Bases {
		id = strings.TrimSpace(id)
		name = strings.TrimSpace(name)
		if name == "" || !strings.Contains(strings.ToLower(id), "flasks/") {
			continue
		}
		if strings.Contains(strings.ToLower(id), "unique") {
			continue
		}
		typ, tags := flaskTypeAndTags(name, id)
		if typ == "" {
			continue
		}
		if existing := baseByKey[strings.ToLower(name)]; existing != nil {
			continue
		}
		b := &ItemBase{
			Name:  name,
			Type:  typ,
			Tags:  tags,
			Level: flaskReqLevel(name),
		}
		if tw := strings.TrimSpace(i18n[name]); tw != "" {
			b.ZhTw = tw
		}
		baseCatalog = append(baseCatalog, b)
		put(b.Name, b)
		put(b.ZhTw, b)
	}
	return nil
}

func flaskTypeAndTags(name, id string) (typ string, tags []string) {
	blob := strings.ToLower(name + " " + id)
	switch {
	case strings.Contains(blob, "charm"):
		return "Charm", []string{"flask", "utility_flask"}
	case strings.Contains(blob, "mana flask") || strings.Contains(blob, "flaskmana"):
		return "Mana Flask", []string{"flask", "mana_flask"}
	case strings.Contains(blob, "life flask") || strings.Contains(blob, "flasklife"):
		return "Life Flask", []string{"flask", "life_flask"}
	default:
		return "", nil
	}
}

func flaskReqLevel(name string) int {
	low := strings.ToLower(name)
	switch {
	case strings.Contains(low, "lesser"):
		return 1
	case strings.Contains(low, "medium"):
		return 4
	case strings.Contains(low, "greater"):
		return 10
	case strings.Contains(low, "grand"):
		return 16
	case strings.Contains(low, "giant"):
		return 26
	case strings.Contains(low, "colossal"):
		return 40
	case strings.Contains(low, "gargantuan"):
		return 50
	case strings.Contains(low, "transcendent"):
		return 60
	case strings.Contains(low, "ultimate"):
		return 70
	default:
		return 1
	}
}

func flaskSlotForType(typ string) string {
	switch strings.TrimSpace(typ) {
	case "Mana Flask":
		return "Flask 2"
	case "Charm":
		return "Charm 1"
	default:
		return "Flask 1"
	}
}
