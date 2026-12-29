package tablet

import (
	"strings"
	"unicode"

	"poe2-price-checker/internal/gamedict"
)

// Current official Trade2 types from the bundled dict (pathofexile.tw items).
// Older clipboard names (先驅者碑牌 / Ritual Precursor Tablet) map onto these
// current types. Names that are not in the dict are not sent as `type`.
var currentTabletEN = map[string]string{
	"abyss tablet":      "Abyss Tablet",
	"breach tablet":     "Breach Tablet",
	"delirium tablet":   "Delirium Tablet",
	"expedition tablet": "Expedition Tablet",
	"irradiated tablet": "Irradiated Tablet",
	"overseer tablet":   "Overseer Tablet",
	"ritual tablet":     "Ritual Tablet",
	"temple tablet":     "Temple Tablet",
}

// oldClipboardToCurrent is verified only as an alias onto a type that exists above.
var oldClipboardToCurrent = map[string]string{
	"ritual precursor tablet":     "Ritual Tablet",
	"儀式先驅者碑牌":                     "Ritual Tablet",
	"仪式先驱者碑牌":                     "Ritual Tablet",
	"儀式碑牌":                        "Ritual Tablet",
	"仪式碑牌":                        "Ritual Tablet",
	"breach precursor tablet":     "Breach Tablet",
	"裂痕先驅者碑牌":                     "Breach Tablet",
	"裂痕先驱者碑牌":                     "Breach Tablet",
	"裂隙先驅者碑牌":                     "Breach Tablet",
	"裂隙先驱者碑牌":                     "Breach Tablet",
	"expedition precursor tablet": "Expedition Tablet",
	"探險先驅者碑牌":                     "Expedition Tablet",
	"探险先驱者碑牌":                     "Expedition Tablet",
	"delirium precursor tablet":   "Delirium Tablet",
	"譫妄先驅者碑牌":                     "Delirium Tablet",
	"谵妄先驱者碑牌":                     "Delirium Tablet",
	"irradiated precursor tablet": "Irradiated Tablet",
	"輻照先驅者碑牌":                     "Irradiated Tablet",
	"辐照先驱者碑牌":                     "Irradiated Tablet",
	"overseer's precursor tablet": "Overseer Tablet",
	"overseer precursor tablet":   "Overseer Tablet",
	"總督先驅者碑牌":                     "Overseer Tablet",
	"总督先驱者碑牌":                     "Overseer Tablet",
	"abyss precursor tablet":      "Abyss Tablet",
	"abyssal precursor tablet":    "Abyss Tablet",
	"深淵先驅者碑牌":                     "Abyss Tablet",
	"深渊先驱者碑牌":                     "Abyss Tablet",
	// Official Simplified client names (poe2db.tw/cn BaseType), plus Traditional forms.
	"驱灵仪式石板": "Ritual Tablet",
	"驅靈儀式石板": "Ritual Tablet",
	"裂隙石板":   "Breach Tablet",
	"深渊石板":   "Abyss Tablet",
	"深淵石板":   "Abyss Tablet",
	"惊悸迷雾石板": "Delirium Tablet",
	"驚悸迷霧石板": "Delirium Tablet",
	"先祖秘藏石板": "Expedition Tablet",
	"能量辐照石板": "Irradiated Tablet",
	"能量輻照石板": "Irradiated Tablet",
	"霸主石板":   "Overseer Tablet",
	"神庙石板":   "Temple Tablet",
	"神廟石板":   "Temple Tablet",
}

func ResolveEnglishBase(it Item) string {
	for _, cand := range []string{it.EnBaseType, it.BaseType, it.Name, it.EnName} {
		if en := tabletTypeEN(cand); en != "" {
			return en
		}
	}
	return ""
}

func tabletTypeEN(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if en := gamedict.EnglishTradeType(s); en != "" && isCurrentTabletType(en) {
		return en
	}
	if en, ok := currentTabletEN[strings.ToLower(s)]; ok {
		return en
	}
	if en, ok := oldClipboardToCurrent[s]; ok {
		return en
	}
	if en, ok := oldClipboardToCurrent[strings.ToLower(s)]; ok {
		return en
	}
	if looksLikeTabletName(s) {
		switch {
		case containsAny(s, "祭祀", "儀式", "仪式", "驅靈", "驱灵"):
			return "Ritual Tablet"
		case containsAny(s, "裂痕", "裂隙"):
			return "Breach Tablet"
		case containsAny(s, "探險", "探险", "先祖", "秘藏"):
			return "Expedition Tablet"
		case containsAny(s, "譫妄", "谵妄", "驚悸", "惊悸", "迷霧", "迷雾"):
			return "Delirium Tablet"
		case containsAny(s, "輻照", "辐照"):
			return "Irradiated Tablet"
		case containsAny(s, "總督", "总督", "霸主"):
			return "Overseer Tablet"
		case containsAny(s, "深淵", "深渊"):
			return "Abyss Tablet"
		case containsAny(s, "神廟", "神庙"):
			return "Temple Tablet"
		}
	}
	if IsASCIIBase(s) && isCurrentTabletType(s) {
		return s
	}
	return ""
}

func isCurrentTabletType(s string) bool {
	_, ok := currentTabletEN[strings.ToLower(strings.TrimSpace(s))]
	return ok
}

func looksLikeTabletName(s string) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, "tablet") || strings.Contains(s, "碑牌") || strings.Contains(s, "石板")
}

func containsAny(s string, keys ...string) bool {
	for _, k := range keys {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

func IsASCIIBase(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	hasLetter := false
	for _, r := range s {
		if unicode.In(r, unicode.Han) {
			return false
		}
		if unicode.IsLetter(r) {
			hasLetter = true
		}
	}
	return hasLetter
}
