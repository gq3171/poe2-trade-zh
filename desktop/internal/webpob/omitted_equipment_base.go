package webpob

import "strings"

func hasNonEmptyEquipmentArg(v any) bool {
	if v == nil {
		return false
	}
	if strings.TrimSpace(asString(v)) != "" {
		return true
	}
	switch t := v.(type) {
	case map[string]any:
		return len(t) > 0
	case []any:
		return len(t) > 0
	}
	return len(itemsFromModel(v)) > 0
}

// equipmentArgsWithCurrentBase lets an affix-only edit keep the concrete base
// already equipped in that slot. Explicit generic or unknown bases, legacy
// nested item forms, and full lines-based items still follow normal resolution.
func equipmentArgsWithCurrentBase(live Snapshot, args map[string]any) (map[string]any, bool) {
	for _, key := range []string{"base", "baseType", "name", "title"} {
		if args[key] != nil && strings.TrimSpace(asString(args[key])) != "" {
			return args, false
		}
	}
	for _, key := range []string{"item", "equipment"} {
		if hasNonEmptyEquipmentArg(args[key]) {
			return args, false
		}
	}
	if typ := strings.TrimSpace(asString(args["type"])); typ != "" && !isRarityWord(typ) {
		return args, false
	}
	lines := asStrings(args["lines"])
	if len(lines) == 0 {
		return args, false
	}
	slot := normalizeEquipmentSlot(asString(args["slot"]))
	if slot == "" {
		return args, false
	}

	rarity := strings.TrimSpace(asString(args["rarity"]))
	if rarity == "" {
		if typ := strings.TrimSpace(asString(args["type"])); isRarityWord(typ) {
			rarity = typ
		}
	}
	extraRarity, extraName, extraBase, peeled, prefixed := peelPrefixedItemFields(lines)
	if prefixed {
		if extraName != "" || extraBase != "" {
			return args, false
		}
		if rarity == "" {
			rarity = extraRarity
		}
		lines = peeled
	}
	if len(lines) > 0 && isRarityLine(lines[0]) {
		if rarity == "" {
			rarity = rarityFromLine(lines[0])
		}
		lines = lines[1:]
	}
	if rarity != "" && itemRarityIsUnique([]string{"Rarity: " + rarity}) {
		return args, false
	}
	count := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || line == "--------" {
			continue
		}
		if !isItemModLine(line) {
			return args, false
		}
		count++
	}
	if count == 0 {
		return args, false
	}

	current := slotItem(live, slot)
	if !itemSlotFilled(current) || itemRarityIsUnique(current.Lines) {
		return args, true
	}
	base := LookupItemBase(itemCatalogBase(current))
	if base == nil || isExactGenericType(base.Name) {
		return args, true
	}
	if rarity == "" {
		rarity, _, _ = itemHeaderParts(current.Lines)
	}
	if rarity == "" {
		rarity = "RARE"
	}
	if itemRarityIsUnique([]string{"Rarity: " + rarity}) {
		return args, false
	}
	name := ""
	if rarityIsRare(rarity) {
		if itemRarityKind(current.Lines) == "rare" {
			_, headers, _ := itemHeaderParts(current.Lines)
			if len(headers) > 0 {
				name = headers[0]
			}
		}
		if name == "" {
			name = craftedRareNameTW(base.Name)
		}
	}
	copyArgs := make(map[string]any, len(args)+3)
	for k, v := range args {
		copyArgs[k] = v
	}
	copyArgs["base"] = base.Name
	copyArgs["rarity"] = rarity
	if name != "" {
		copyArgs["name"] = name
	}
	copyArgs["lines"] = append([]string(nil), lines...)
	return copyArgs, true
}
