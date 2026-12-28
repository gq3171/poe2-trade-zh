package arbitrage

import (
	"encoding/json"
	"io/fs"
	"path"
	"strings"
	"sync"

	"poe2-price-checker/web"
)

// DictResolver translates PoE2 currency, omen, rune, essence, category, and league IDs
// into official Traditional Chinese using the bundled web/assets/dict_bundle.js dictionary.
type DictResolver struct {
	staticIDs    map[string]string
	itemsBase    map[string]string
	staticLabels map[string]string
	staticSep    map[string]string
	leagues      map[string]string
}

type rawDictBundle struct {
	Leagues map[string]string `json:"leagues"`
	Static  struct {
		IDs    map[string]string `json:"ids"`
		Labels map[string]string `json:"labels"`
		Sep    map[string]string `json:"sep"`
	} `json:"static"`
	Items struct {
		Base map[string]string `json:"base"`
	} `json:"items"`
}

var (
	defaultDictOnce sync.Once
	defaultDictInst *DictResolver
)

// DefaultDict returns the singleton DictResolver loaded from embedded web assets.
func DefaultDict() *DictResolver {
	defaultDictOnce.Do(func() {
		defaultDictInst = LoadDictFromFS(web.Assets())
	})
	return defaultDictInst
}

// LoadDictFromFS parses dict_bundle.js from the given filesystem.
func LoadDictFromFS(fsys fs.FS) *DictResolver {
	r := &DictResolver{
		staticIDs:    map[string]string{},
		itemsBase:    map[string]string{},
		staticLabels: map[string]string{},
		staticSep:    map[string]string{},
		leagues:      map[string]string{},
	}
	if fsys == nil {
		return r
	}
	raw, err := fs.ReadFile(fsys, "dict_bundle.js")
	if err != nil {
		return r
	}
	s := string(raw)
	idx := strings.Index(s, "=")
	if idx < 0 {
		return r
	}
	payload := strings.TrimSpace(s[idx+1:])
	payload = strings.TrimSuffix(payload, ";")
	var parsed rawDictBundle
	if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
		return r
	}
	if parsed.Static.IDs != nil {
		r.staticIDs = parsed.Static.IDs
	}
	if parsed.Items.Base != nil {
		r.itemsBase = parsed.Items.Base
	}
	if parsed.Static.Labels != nil {
		r.staticLabels = parsed.Static.Labels
	}
	if parsed.Static.Sep != nil {
		r.staticSep = parsed.Static.Sep
	}
	if parsed.Leagues != nil {
		r.leagues = parsed.Leagues
	}
	return r
}

// Reference currency Traditional Chinese names.
var refCurrencyTW = map[string]string{
	"exalted":   "崇高石",
	"chaos":     "混沌石",
	"divine":    "神聖石",
	BaseExalted: "崇高石",
	BaseChaos:   "混沌石",
	BaseDivine:  "神聖石",
}

// Static fallback map for notable GGG-only BaseItemTypeId values or common categories.
var gggBaseFallbackTW = map[string]string{
	BaseExalted: "崇高石",
	BaseChaos:   "混沌石",
	BaseDivine:  "神聖石",
	"Metadata/Items/Currency/CurrencyDuplicate":          "卡蘭德的魔鏡",
	"Metadata/Items/Currency/CurrencyRerollImplicit":     "瓦爾寶珠",
	"Metadata/Items/Currency/CurrencyRemoveMod":          "剝離石",
	"Metadata/Items/Currency/CurrencyUpgradeToRare":      "點金石",
	"Metadata/Items/Currency/CurrencyUpgradeMagicToRare": "富豪石",
	"Metadata/Items/Currency/CurrencyAddModToMagic":      "增幅石",
	"Metadata/Items/Currency/CurrencyUpgradeToMagic":     "蛻變石",
	"Metadata/Items/Currency/CurrencyFracturingOrb":      "破裂石",
	"Metadata/Items/Currency/CurrencyVaal":               "瓦爾寶珠",
	"Metadata/Items/Currency/CurrencyArmourQuality":      "護甲片",
	"Metadata/Items/Currency/CurrencyWeaponQuality":      "磨刀石",
	"Metadata/Items/Currency/CurrencyFlaskQuality":       "玻璃彈珠",
	"Metadata/Items/Currency/CurrencyGemQuality":         "寶石匠的稜鏡",
	"Metadata/Items/Currency/CurrencyJewellerLesser":     "低階工匠石",
	"Metadata/Items/Currency/CurrencyJewellerGreater":    "高階工匠石",
	"Metadata/Items/Currency/CurrencyJewellerPerfect":    "完美工匠石",
	"Metadata/Items/Currency/CurrencyHinekorasLock":      "辛格拉的髮辮",
}

var categoryFallbackTW = map[string]string{
	"currency":             "通貨",
	"fragments":            "碎片",
	"ritual":               "預兆／祭祀",
	"omens":                "預兆",
	"runes":                "符文",
	"soulcores":            "靈魂核心",
	"soul_cores":           "靈魂核心",
	"essences":             "精髓",
	"breach":               "催化劑／裂痕",
	"catalysts":            "催化劑",
	"delirium":             "液態的情感",
	"expedition":           "死境探險",
	"abyss":                "深淵遺骸",
	"abyssal_bones":        "深淵遺骸",
	"uncutgems":            "未切割的寶石",
	"uncut_gems":           "未切割的寶石",
	"lineagesupportgems":   "血脈輔助寶石",
	"lineage_support_gems": "血脈輔助寶石",
	"idols":                "魔偶",
	"verisium":             "維里西姆",
	"forgemarks":           "熔爐標記",
	"vaal":                 "瓦爾",
	"talismans":            "魔符",
	"ultimatum":            "靈魂核心",
}

// CurrencyNameTW returns the Traditional Chinese name for a reference currency key.
func CurrencyNameTW(code string) string {
	if tw, ok := refCurrencyTW[strings.ToLower(strings.TrimSpace(code))]; ok {
		return tw
	}
	if tw, ok := refCurrencyTW[code]; ok {
		return tw
	}
	return code
}

// ResolveItemNameTW resolves an item's official Traditional Chinese name using:
// 1. dict.static.ids[apiID]
// 2. dict.items.base[nameEN]
// 3. league-currency alias (GGG BaseItemTypeId → trade2 api id / English name)
// 4. static BaseItemTypeId fallback map
// 5. verified alias Traditional Chinese
// 6. English name only when it is not a raw metadata suffix
//
// A GGG metadata path suffix such as ConquerorsReforgeMaraketh is never
// returned as if it were the item name.
func (r *DictResolver) ResolveItemNameTW(baseID, apiID, nameEN string) string {
	if alias, ok := leagueCurrencyAliasFor(baseID); ok {
		if apiID == "" || apiID == path.Base(baseID) || strings.Contains(apiID, "Metadata/") {
			apiID = alias.APIID
		}
		if nameEN == "" || looksLikeInternalItemID(nameEN) {
			nameEN = alias.NameEN
		}
	}
	if r != nil {
		if apiID != "" {
			if tw, ok := r.staticIDs[apiID]; ok && tw != "" {
				return tw
			}
			if tw, ok := r.staticIDs[strings.ToLower(apiID)]; ok && tw != "" {
				return tw
			}
		}
		if nameEN != "" {
			if tw, ok := r.itemsBase[nameEN]; ok && tw != "" {
				return tw
			}
		}
	}
	if tw, ok := gggBaseFallbackTW[baseID]; ok && tw != "" {
		return tw
	}
	if alias, ok := leagueCurrencyAliasFor(baseID); ok && alias.NameTW != "" {
		return alias.NameTW
	}
	if nameEN != "" && !looksLikeInternalItemID(nameEN) {
		return nameEN
	}
	return unknownItemNameTW
}

// ResolveCategoryTW returns the Traditional Chinese label for a currency/exchange category.
func (r *DictResolver) ResolveCategoryTW(catID string) string {
	trimmed := strings.TrimSpace(catID)
	if trimmed == "" {
		return "其他"
	}
	if r != nil {
		if tw, ok := r.staticLabels[trimmed]; ok && tw != "" {
			return tw
		}
		if tw, ok := r.staticSep[trimmed]; ok && tw != "" {
			return tw
		}
	}
	low := strings.ToLower(trimmed)
	if tw, ok := categoryFallbackTW[low]; ok {
		return tw
	}
	// Case-insensitive search in staticLabels and staticSep.
	if r != nil {
		for k, v := range r.staticLabels {
			if strings.EqualFold(k, trimmed) && v != "" {
				return v
			}
		}
		for k, v := range r.staticSep {
			if strings.EqualFold(k, trimmed) && v != "" {
				return v
			}
		}
	}
	return trimmed
}

// ResolveLeagueTW returns the official Traditional Chinese league name.
func (r *DictResolver) ResolveLeagueTW(league string) string {
	trimmed := strings.TrimSpace(league)
	if trimmed == "" {
		trimmed = DefaultLeague
	}
	if r != nil {
		if tw, ok := r.leagues[trimmed]; ok && tw != "" {
			return tw
		}
	}
	switch trimmed {
	case "Conquerors of Wraeclast":
		return "瓦爾克拉斯征服者"
	case "Hardcore Conquerors of Wraeclast", "HC Conquerors of Wraeclast":
		return "瓦爾克拉斯征服者（專家）"
	case "Standard":
		return "標準"
	case "Hardcore":
		return "專家"
	default:
		return trimmed
	}
}
