package arbitrage

import (
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const unknownItemNameTW = "未知物品"

// leagueCurrencyAlias maps a GGG BaseItemTypeId that poe2scout SnapshotPairs
// often omits onto the official trade2 api id / English name. Traditional
// Chinese is taken from the bundled dictionary; NameTW is the poe2db.tw
// verified fallback when that dictionary is unavailable.
type leagueCurrencyAlias struct {
	APIID  string
	NameEN string
	NameTW string
}

// Verified against poe2db Traditional Chinese pages (Type + BaseType 欄).
// Do not add entries here without an official zh-TW name.
var leagueCurrencyByBase = map[string]leagueCurrencyAlias{
	"Metadata/Items/Currency/ConquerorsReforgeMaraketh":         {APIID: "bloodvial-of-rithva", NameEN: "Bloodvial of Rithva", NameTW: "瑞瑟瓦的血瓶"},
	"Metadata/Items/Currency/ConquerorsReforgeKarui":            {APIID: "bloodvial-of-komaki", NameEN: "Bloodvial of Komaki", NameTW: "科馬凱的血瓶"},
	"Metadata/Items/Currency/ConquerorsReforgeEzomyte":          {APIID: "bloodvial-of-eldra", NameEN: "Bloodvial of Eldra", NameTW: "艾爾德拉的血瓶"},
	"Metadata/Items/Currency/ConquerorsReforgeVampireJewellery": {APIID: "bloodvial-of-sevira", NameEN: "Bloodvial of Sevira", NameTW: "瑟薇拉的血瓶"},
	"Metadata/Items/Currency/ConquerorsReforgeVampireJewel":     {APIID: "bloodstone-of-sevira", NameEN: "Bloodstone of Sevira", NameTW: "瑟薇拉的血石"},
	"Metadata/Items/Currency/ConquerorsReforgeWeaponLow":        {APIID: "crimson-iron", NameEN: "Crimson Iron", NameTW: "腥紅鐵錠"},
	"Metadata/Items/Currency/ConquerorsReforgeWeapon":           {APIID: "sanguine-iron", NameEN: "Sanguine Iron", NameTW: "緋紅鐵錠"},
	"Metadata/Items/Currency/ConquerorsReforgeWeaponHigh":       {APIID: "sovereign-iron", NameEN: "Sovereign Iron", NameTW: "君王鐵錠"},
	"Metadata/Items/Currency/ConquerorsReforgeWeaponModTier":    {APIID: "sanguar-resin", NameEN: "Sanguar Resin", NameTW: "腥紅樹脂"},
	"Metadata/Items/Currency/ConquerorsReforgeArmourLow":        {APIID: "scarlet-hide", NameEN: "Scarlet Hide", NameTW: "鮮紅皮革"},
	"Metadata/Items/Currency/ConquerorsReforgeArmour":           {APIID: "incurable-hide", NameEN: "Incurable Hide", NameTW: "無救皮革"},
	"Metadata/Items/Currency/ConquerorsReforgeArmourHigh":       {APIID: "undying-hide", NameEN: "Undying Hide", NameTW: "不死皮革"},
	"Metadata/Items/Currency/ConquerorsReforgeArmourModTier":    {APIID: "sanguar-thread", NameEN: "Sanguar Thread", NameTW: "腥紅絲綢"},
	"Metadata/Items/Currency/ConquerorsReforgeJewelleryLow":     {APIID: "vermilion-gold", NameEN: "Vermilion Gold", NameTW: "朱紅金錠"},
	"Metadata/Items/Currency/ConquerorsReforgeJewellery":        {APIID: "auric-gold", NameEN: "Auric Gold", NameTW: "燦燿金錠"},
	"Metadata/Items/Currency/ConquerorsReforgeJewelleryHigh":    {APIID: "eternal-gold", NameEN: "Eternal Gold", NameTW: "永恆金錠"},
	"Metadata/Items/Currency/ConquerorsReforgeJewelleryModTier": {APIID: "sanguar-oil", NameEN: "Sanguar Oil", NameTW: "腥紅潤油"},
	"Metadata/Items/Currency/ConquerorsReforgeJewel":            {APIID: "raw-bloodstone", NameEN: "Raw Bloodstone", NameTW: "粗劣血石"},
}

func leagueCurrencyAliasFor(baseID string) (leagueCurrencyAlias, bool) {
	trimmed := strings.TrimSpace(baseID)
	if trimmed == "" {
		return leagueCurrencyAlias{}, false
	}
	if a, ok := leagueCurrencyByBase[trimmed]; ok {
		return a, true
	}
	suf := path.Base(trimmed)
	if suf == "" {
		return leagueCurrencyAlias{}, false
	}
	if a, ok := leagueCurrencyByBase["Metadata/Items/Currency/"+suf]; ok {
		return a, true
	}
	return leagueCurrencyAlias{}, false
}

func applyLeagueCurrencyAlias(m *ItemMeta) {
	if m == nil {
		return
	}
	a, ok := leagueCurrencyAliasFor(m.BaseItemTypeID)
	if !ok {
		return
	}
	if m.APIID == "" || strings.Contains(m.APIID, "Metadata/") || m.APIID == path.Base(m.BaseItemTypeID) {
		m.APIID = a.APIID
	}
	if m.NameEN == "" || looksLikeInternalItemID(m.NameEN) {
		m.NameEN = a.NameEN
	}
	if m.CategoryID == "" || m.CategoryID == "other" {
		m.CategoryID = "currency"
		m.CategoryTW = "通貨"
	}
}

// looksLikeInternalItemID reports metadata paths, CamelCase type suffixes
// (ConquerorsReforgeMaraketh), and kebab-case trade api ids. Those must never
// be shown as if they were the item's Traditional Chinese name.
func looksLikeInternalItemID(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if strings.Contains(s, "Metadata/") {
		return true
	}
	if strings.ContainsAny(s, " \t") {
		return false
	}
	if utf8.RuneCountInString(s) == 0 {
		return false
	}
	for _, r := range s {
		if r > unicode.MaxASCII || unicode.Is(unicode.Han, r) {
			return false
		}
	}
	if strings.Contains(s, "-") && s == strings.ToLower(s) {
		return true
	}
	hasInternalCap := false
	prevLower := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			prevLower = true
		case r >= 'A' && r <= 'Z':
			if prevLower {
				hasInternalCap = true
			}
			prevLower = false
		case r >= '0' && r <= '9':
			prevLower = false
		default:
			return false
		}
	}
	return hasInternalCap
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func officialNameTW(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || s == unknownItemNameTW {
		return false
	}
	if looksLikeInternalItemID(s) {
		return false
	}
	return hasHan(s)
}

var quotedInternalIDRe = regexp.MustCompile(`「[A-Za-z][A-Za-z0-9]+」`)

func rewriteInternalItemIDs(s string) string {
	if s == "" {
		return s
	}
	type repl struct{ from, to string }
	reps := make([]repl, 0, len(leagueCurrencyByBase)*2)
	for base, a := range leagueCurrencyByBase {
		if a.NameTW == "" {
			continue
		}
		reps = append(reps, repl{base, a.NameTW})
		if suf := path.Base(base); suf != "" && suf != base {
			reps = append(reps, repl{suf, a.NameTW})
		}
	}
	sort.Slice(reps, func(i, j int) bool { return len(reps[i].from) > len(reps[j].from) })
	for _, p := range reps {
		if strings.Contains(s, p.from) {
			s = strings.ReplaceAll(s, p.from, p.to)
		}
	}
	s = quotedInternalIDRe.ReplaceAllStringFunc(s, func(m string) string {
		inner := strings.TrimSuffix(strings.TrimPrefix(m, "「"), "」")
		if looksLikeInternalItemID(inner) {
			return "「" + unknownItemNameTW + "」"
		}
		return m
	})
	return s
}

func localizeRouteItem(r *ArbitrageRoute, resolver *DictResolver) {
	if r == nil {
		return
	}
	meta := ItemMeta{
		BaseItemTypeID: r.ItemBaseID,
		APIID:          r.ItemAPIID,
		NameEN:         r.ItemNameEN,
		NameTW:         r.ItemNameTW,
		CategoryID:     r.CategoryID,
		CategoryTW:     r.CategoryTW,
	}
	applyLeagueCurrencyAlias(&meta)
	r.ItemAPIID = meta.APIID
	r.ItemNameEN = meta.NameEN
	if meta.CategoryID != "" {
		r.CategoryID = meta.CategoryID
	}
	if meta.CategoryTW != "" && (r.CategoryTW == "" || r.CategoryTW == "其他") {
		r.CategoryTW = meta.CategoryTW
	}
	tw := resolver.ResolveItemNameTW(r.ItemBaseID, r.ItemAPIID, r.ItemNameEN)
	if !officialNameTW(r.ItemNameTW) {
		r.ItemNameTW = tw
	}
	r.ItemNameTW = rewriteInternalItemIDs(r.ItemNameTW)
}

func localizeRadarItem(it *RadarItem, resolver *DictResolver) {
	if it == nil {
		return
	}
	meta := ItemMeta{
		BaseItemTypeID: it.ItemBaseID,
		APIID:          it.ItemAPIID,
		NameEN:         it.ItemNameEN,
		NameTW:         it.ItemNameTW,
		CategoryID:     it.CategoryID,
		CategoryTW:     it.CategoryTW,
	}
	applyLeagueCurrencyAlias(&meta)
	it.ItemAPIID = meta.APIID
	it.ItemNameEN = meta.NameEN
	if meta.CategoryID != "" {
		it.CategoryID = meta.CategoryID
	}
	if meta.CategoryTW != "" && (it.CategoryTW == "" || it.CategoryTW == "其他") {
		it.CategoryTW = meta.CategoryTW
	}
	tw := resolver.ResolveItemNameTW(it.ItemBaseID, it.ItemAPIID, it.ItemNameEN)
	if !officialNameTW(it.ItemNameTW) {
		it.ItemNameTW = tw
	}
	it.ItemNameTW = rewriteInternalItemIDs(it.ItemNameTW)
}

// LocalizeSnapshotItemNames rewrites route/radar display names so the decision
// card and collapsed scan list never show a raw GGG metadata suffix.
func LocalizeSnapshotItemNames(resp *SnapshotResponse, resolver *DictResolver) {
	if resp == nil {
		return
	}
	if resolver == nil {
		resolver = DefaultDict()
	}
	for i := range resp.Routes {
		localizeRouteItem(&resp.Routes[i], resolver)
	}
	for i := range resp.Radar {
		localizeRadarItem(&resp.Radar[i], resolver)
	}
	if officialNameTW(resp.Recommendation.ItemNameTW) {
		resp.Recommendation.ItemNameTW = rewriteInternalItemIDs(resp.Recommendation.ItemNameTW)
	}
}

func routeDisplayNameTW(r ArbitrageRoute, resolver *DictResolver) string {
	if officialNameTW(r.ItemNameTW) {
		return r.ItemNameTW
	}
	if resolver == nil {
		resolver = DefaultDict()
	}
	tw := resolver.ResolveItemNameTW(r.ItemBaseID, r.ItemAPIID, r.ItemNameEN)
	if officialNameTW(tw) {
		return tw
	}
	return unknownItemNameTW
}
