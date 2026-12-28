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

// BuildSearchQuery builds an ascending Trade2 item-listing query for the same base.
// It does not search the currency exchange.
func BuildSearchQuery(it Item) ([]byte, error) {
	return buildSearchQuery(it, "asc")
}

func buildSearchQuery(it Item, sortDir string) ([]byte, error) {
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
	// Trade2 has no combined normal+magic option. nonunique lets rares occupy
	// the page. Query the copied crafting rarity; magic affixes are a different market.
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
	dir := "asc"
	if strings.EqualFold(sortDir, "desc") {
		dir = "desc"
	}
	return json.Marshal(map[string]any{"query": q, "sort": map[string]any{"price": dir}})
}

func rarityKey(r string) string {
	switch strings.ToLower(strings.TrimSpace(r)) {
	case "magic":
		return "magic"
	default:
		return "normal"
	}
}

func listingRarityKey(r string) string {
	switch strings.ToLower(strings.TrimSpace(r)) {
	case "magic":
		return "magic"
	case "normal":
		return "normal"
	default:
		return ""
	}
}

func rarityTW(r string) string {
	if rarityKey(r) == "magic" {
		return "魔法"
	}
	return "普通"
}

func craftingRarityOption(it Item) string {
	return rarityKey(it.Rarity)
}

func canSearch(it Item) bool {
	return isASCIIBaseType(it.EnBaseType)
}
