package tablet

import (
	"strings"
	"unicode"

	"poe2-price-checker/internal/gamedict"
)

// English Trade2 `type` values for tablets. The bundled dictionary has no tablet
// bases, so Traditional/Simplified clipboard names would otherwise skip search.
var tabletBaseEN = map[string]string{
	"precursor tablet":            "Precursor Tablet",
	"先驅者碑牌":                       "Precursor Tablet",
	"先驱者碑牌":                       "Precursor Tablet",
	"ritual precursor tablet":     "Ritual Precursor Tablet",
	"儀式先驅者碑牌":                     "Ritual Precursor Tablet",
	"仪式先驱者碑牌":                     "Ritual Precursor Tablet",
	"儀式碑牌":                        "Ritual Precursor Tablet",
	"仪式碑牌":                        "Ritual Precursor Tablet",
	"breach precursor tablet":     "Breach Precursor Tablet",
	"裂痕先驅者碑牌":                     "Breach Precursor Tablet",
	"裂痕先驱者碑牌":                     "Breach Precursor Tablet",
	"裂隙先驅者碑牌":                     "Breach Precursor Tablet",
	"裂隙先驱者碑牌":                     "Breach Precursor Tablet",
	"expedition precursor tablet": "Expedition Precursor Tablet",
	"探險先驅者碑牌":                     "Expedition Precursor Tablet",
	"探险先驱者碑牌":                     "Expedition Precursor Tablet",
	"delirium precursor tablet":   "Delirium Precursor Tablet",
	"譫妄先驅者碑牌":                     "Delirium Precursor Tablet",
	"谵妄先驱者碑牌":                     "Delirium Precursor Tablet",
	"irradiated precursor tablet": "Irradiated Precursor Tablet",
	"輻照先驅者碑牌":                     "Irradiated Precursor Tablet",
	"辐照先驱者碑牌":                     "Irradiated Precursor Tablet",
	"overseer's precursor tablet": "Overseer's Precursor Tablet",
	"overseer precursor tablet":   "Overseer's Precursor Tablet",
	"總督先驅者碑牌":                     "Overseer's Precursor Tablet",
	"总督先驱者碑牌":                     "Overseer's Precursor Tablet",
	"abyss precursor tablet":      "Abyss Precursor Tablet",
	"abyssal precursor tablet":    "Abyss Precursor Tablet",
	"深淵先驅者碑牌":                     "Abyss Precursor Tablet",
	"深渊先驱者碑牌":                     "Abyss Precursor Tablet",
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
	if en, ok := tabletBaseEN[strings.ToLower(s)]; ok {
		return en
	}
	if en, ok := tabletBaseEN[s]; ok {
		return en
	}
	if en := gamedict.EnglishTradeType(s); en != "" && looksLikeTabletName(en) {
		return en
	}
	if IsASCIIBase(s) && looksLikeTabletName(s) {
		return s
	}
	switch {
	case containsAny(s, "儀式", "仪式"):
		return "Ritual Precursor Tablet"
	case containsAny(s, "裂痕", "裂隙"):
		return "Breach Precursor Tablet"
	case containsAny(s, "探險", "探险"):
		return "Expedition Precursor Tablet"
	case containsAny(s, "譫妄", "谵妄"):
		return "Delirium Precursor Tablet"
	case containsAny(s, "輻照", "辐照"):
		return "Irradiated Precursor Tablet"
	case containsAny(s, "總督", "总督"):
		return "Overseer's Precursor Tablet"
	case containsAny(s, "深淵", "深渊"):
		return "Abyss Precursor Tablet"
	case containsAny(s, "先驅者碑牌", "先驱者碑牌"):
		return "Precursor Tablet"
	}
	return ""
}

func looksLikeTabletName(s string) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, "tablet") || strings.Contains(s, "碑牌")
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
