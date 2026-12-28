package bases

import (
	"encoding/json"
	"strings"
	"unicode"
)

func isASCIIBaseType(value string) bool {
	s := strings.TrimSpace(value)
	if s == "" || len(s) > 80 {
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

// BuildSearchQuery builds a Trade2 item-listing query for the same base type.
// It does not search the currency exchange.
func BuildSearchQuery(it Item) ([]byte, error) {
	q := map[string]any{
		"status": map[string]any{"option": "securable"},
		"stats":  []any{map[string]any{"type": "and", "filters": []any{}}},
	}
	base := strings.TrimSpace(it.EnBaseType)
	if !isASCIIBaseType(base) {
		base = ""
	}
	if base != "" {
		q["type"] = base
	}

	typeFilters := map[string]any{}
	if ilvl := itemIlvl(it); ilvl > 0 {
		typeFilters["ilvl"] = map[string]any{"min": ilvl, "max": ilvl}
	}
	// Trade2 has no combined normal+magic option (only normal, magic, rare,
	// unique, uniquefoil, nonunique). nonunique lets rares occupy the page.
	// Query the copied crafting rarity so the sample is comparable bases.
	typeFilters["rarity"] = map[string]any{"option": craftingRarityOption(it)}

	filters := map[string]any{
		"type_filters":  map[string]any{"filters": typeFilters},
		"trade_filters": map[string]any{"filters": map[string]any{"collapse": map[string]any{"option": "true"}}},
	}
	filters["equipment_filters"] = map[string]any{
		"filters": map[string]any{
			"rune_sockets": map[string]any{"min": it.Sockets, "max": it.Sockets},
		},
	}
	q["filters"] = filters
	return json.Marshal(map[string]any{"query": q, "sort": map[string]any{"price": "asc"}})
}

func craftingRarityOption(it Item) string {
	if strings.EqualFold(strings.TrimSpace(it.Rarity), "Magic") {
		return "magic"
	}
	return "normal"
}

func canSearch(it Item) bool {
	return isASCIIBaseType(it.EnBaseType)
}
