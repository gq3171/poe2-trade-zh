package ai

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

var (
	reThinkClosed   = regexp.MustCompile("(?is)<think>.*?</think>")
	reThinkUnclosed = regexp.MustCompile("(?is)<think>.*")
)

func stripThink(content string) string {
	cleaned := reThinkClosed.ReplaceAllString(content, "")
	if i := strings.Index(strings.ToLower(cleaned), "<think>"); i >= 0 {
		rest := cleaned[i:]
		if j := strings.Index(rest, "{"); j >= 0 {
			cleaned = cleaned[:i] + rest[j:]
		} else {
			cleaned = cleaned[:i]
		}
	}
	return strings.TrimSpace(cleaned)
}

func extractJSONObject(content string) string {
	cleaned := stripThink(content)
	if m := reCodeFence.FindStringSubmatch(cleaned); len(m) >= 2 {
		if obj := outermostJSON(m[1]); obj != "" {
			return obj
		}
	}
	return outermostJSON(cleaned)
}

func outermostJSON(s string) string {
	start := strings.Index(s, "{")
	if start < 0 {
		return ""
	}
	depth := 0
	inStr := false
	esc := false
	for i := start; i < len(s); i++ {
		ch := s[i]
		if inStr {
			if esc {
				esc = false
				continue
			}
			if ch == '\\' {
				esc = true
				continue
			}
			if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return strings.TrimSpace(s[start : i+1])
			}
		}
	}
	end := strings.LastIndex(s, "}")
	if end > start {
		return strings.TrimSpace(s[start : end+1])
	}
	return ""
}

func mapGet(m map[string]any, keys ...string) (any, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			return v, true
		}
	}
	return nil, false
}

func asString(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case json.Number:
		return t.String()
	default:
		return ""
	}
}

func asBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "true" || s == "1" || s == "yes"
	case float64:
		return t != 0
	default:
		return false
	}
}

func asFloatPtr(v any) *float64 {
	switch t := v.(type) {
	case nil:
		return nil
	case float64:
		x := t
		return &x
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return nil
		}
		return &f
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil
		}
		return &f
	default:
		return nil
	}
}

func asFloat(v any) float64 {
	if p := asFloatPtr(v); p != nil {
		return *p
	}
	return 0
}

func asInt(v any) (int, bool) {
	p := asFloatPtr(v)
	if p == nil {
		return 0, false
	}
	return int(*p), true
}

func corruptedString(v any) string {
	if v == nil {
		return "any"
	}
	switch t := v.(type) {
	case bool:
		if t {
			return "true"
		}
		return "false"
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return "any"
		}
		return s
	default:
		return "any"
	}
}

func parseAgentAction(content string) (agentAction, bool) {
	raw := extractJSONObject(content)
	if raw == "" {
		return agentAction{}, false
	}
	var obj map[string]any
	if json.Unmarshal([]byte(raw), &obj) != nil {
		return agentAction{}, false
	}
	var act agentAction
	act.Action = strings.ToLower(asString(first(obj, "action", "type")))
	act.Strategy = asString(first(obj, "strategy"))
	act.IncludeBaseType = asBool(first(obj, "includeBaseType", "include_base_type"))
	act.UseCategory = asBool(first(obj, "useCategory", "use_category"))
	act.Status = asString(first(obj, "status"))
	if v, ok := mapGet(obj, "corrupted"); ok {
		act.Corrupted = corruptedString(v)
	} else {
		act.Corrupted = "any"
	}
	act.MinTotalDps = asFloat(first(obj, "minTotalDps", "min_total_dps"))
	act.MinPdps = asFloat(first(obj, "minPdps", "min_pdps"))
	act.MinEdps = asFloat(first(obj, "minEdps", "min_edps"))
	act.MinArmour = asFloat(first(obj, "minArmour", "min_armour"))
	act.MinEvasion = asFloat(first(obj, "minEvasion", "min_evasion"))
	act.MinEs = asFloat(first(obj, "minEs", "min_es"))
	act.MinIlvl = asFloat(first(obj, "minIlvl", "min_ilvl"))
	act.MinSockets = int(asFloat(first(obj, "minSockets", "min_sockets")))
	act.MinDps = asFloat(first(obj, "minDps", "min_dps"))
	act.MaxDps = asFloat(first(obj, "maxDps", "max_dps"))
	act.MaxPdps = asFloat(first(obj, "maxPdps", "max_pdps"))
	act.MaxEdps = asFloat(first(obj, "maxEdps", "max_edps"))
	act.MaxArmour = asFloat(first(obj, "maxArmour", "max_armour"))
	act.MaxEvasion = asFloat(first(obj, "maxEvasion", "max_evasion"))
	act.MaxEs = asFloat(first(obj, "maxEs", "max_es"))
	act.MinSpirit = asFloat(first(obj, "minSpirit", "min_spirit"))
	act.MaxSpirit = asFloat(first(obj, "maxSpirit", "max_spirit"))
	act.UseType = asBool(first(obj, "useType", "use_type"))
	act.MinQuality = asFloat(first(obj, "minQuality", "min_quality"))
	act.MinAugmentSockets = int(asFloat(first(obj, "minAugmentSockets", "min_augment_sockets")))
	if v, ok := mapGet(obj, "fractured", "fractured_item", "fracturedItem"); ok {
		act.Fractured = corruptedString(v)
	}
	if v, ok := mapGet(obj, "sanctified"); ok {
		act.Sanctified = corruptedString(v)
	}
	if v, ok := mapGet(obj, "twiceCorrupted", "twice_corrupted"); ok {
		act.TwiceCorrupted = corruptedString(v)
	}
	if v, ok := mapGet(obj, "desecrated"); ok {
		act.Desecrated = corruptedString(v)
	}
	if v, ok := mapGet(obj, "mirrored"); ok {
		act.Mirrored = corruptedString(v)
	}
	if v, ok := mapGet(obj, "identified"); ok {
		act.Identified = corruptedString(v)
	}
	if v, ok := mapGet(obj, "mutated"); ok {
		act.Mutated = corruptedString(v)
	}
	act.MinGemLevel = int(asFloat(first(obj, "minGemLevel", "min_gem_level", "gemLevel", "gem_level")))
	act.MinGemSockets = int(asFloat(first(obj, "minGemSockets", "min_gem_sockets", "gemSockets", "gem_sockets")))
	act.MinWaystoneTier = int(asFloat(first(obj, "minWaystoneTier", "min_waystone_tier", "mapTier", "map_tier")))
	act.MinMapPackSize = int(asFloat(first(obj, "minMapPackSize", "min_map_packsize", "minMapPacksize")))
	act.MinMapIIR = int(asFloat(first(obj, "minMapIIR", "min_map_iir")))
	act.MinMapRareMonsters = int(asFloat(first(obj, "minMapRareMonsters", "min_map_rare_monsters")))
	act.MinMapRevives = int(asFloat(first(obj, "minMapRevives", "min_map_revives")))
	act.MinMapBonus = int(asFloat(first(obj, "minMapBonus", "min_map_bonus")))
	if v, ok := mapGet(obj, "collapse"); ok {
		b := asBool(v)
		act.Collapse = &b
	}
	act.Indexed = asString(first(obj, "indexed"))
	act.Category = asString(first(obj, "category"))
	act.BaseType = asString(first(obj, "baseType", "base_type"))
	act.Rarity = asString(first(obj, "rarity"))
	act.PriceCurrency = asString(first(obj, "priceCurrency", "price_currency"))
	if v, ok := mapGet(obj, "lowMaxPrice", "low_max_price"); ok {
		act.LowMaxPrice = asFloatPtr(v)
	}
	if v, ok := mapGet(obj, "highMinPrice", "high_min_price"); ok {
		act.HighMinPrice = asFloatPtr(v)
	}
	act.BuyerDriver = asString(first(obj, "buyerDriver", "buyer_driver"))
	act.QuickSellPrice = asString(first(obj, "quickSellPrice", "quick_sell_price"))
	act.PatientPrice = asString(first(obj, "patientPrice", "patient_price"))
	act.Liquidity = asString(first(obj, "liquidity", "liquidityLevel", "liquidity_level"))
	act.SellStrategy = asString(first(obj, "sellStrategy", "sell_strategy"))
	act.CraftingAdvice = asString(first(obj, "craftingAdvice", "crafting_advice"))
	act.ItemNameEN = asString(first(obj, "item_name_en", "itemNameEn", "itemNameEN"))
	act.ItemNameCN = asString(first(obj, "item_name_cn", "itemNameCn", "itemNameCN"))
	act.ItemNameTW = asString(first(obj, "item_name_tw", "itemNameTw", "itemNameTW"))
	act.Reason = asString(first(obj, "reason"))
	if rawSpike, ok := mapGet(obj, "metaSpike", "meta_spike"); ok {
		if sm, ok := rawSpike.(map[string]any); ok {
			ms := &MetaSpikeInfo{
				IsSpiking:    asBool(first(sm, "isSpiking", "is_spiking")),
				Change7dPct:  asFloat(first(sm, "change7dPct", "change_7d_pct", "change_pct")),
				Cause:        asString(first(sm, "cause")),
				TimingAdvice: asString(first(sm, "timingAdvice", "timing_advice")),
			}
			if rawSrcs, ok := mapGet(sm, "sources"); ok {
				if arr, ok := rawSrcs.([]any); ok {
					for _, it := range arr {
						if len(ms.Sources) >= 3 {
							break
						}
						if m, ok := it.(map[string]any); ok {
							title := asString(first(m, "title"))
							u := asString(first(m, "url"))
							src := asString(first(m, "source"))
							if title != "" && u != "" {
								ms.Sources = append(ms.Sources, MetaSpikeSource{Title: title, URL: u, Source: src})
							}
						}
					}
				}
			}
			if ms.IsSpiking || ms.Cause != "" || ms.TimingAdvice != "" || len(ms.Sources) > 0 {
				act.MetaSpike = ms
			}
		}
	}
	if rawPseudo, ok := mapGet(obj, "pseudoStats", "pseudo_stats"); ok {
		if arr, ok := rawPseudo.([]any); ok {
			for _, item := range arr {
				mm, ok := item.(map[string]any)
				if !ok {
					continue
				}
				id := asString(first(mm, "id", "statId", "stat_id"))
				if id == "" {
					continue
				}
				pick := pseudoStatPick{ID: id}
				if v, ok := mapGet(mm, "min"); ok {
					pick.Min = asFloatPtr(v)
				}
				if v, ok := mapGet(mm, "max"); ok {
					pick.Max = asFloatPtr(v)
				}
				act.PseudoStats = append(act.PseudoStats, pick)
			}
		}
	}
	act.QuickSell = asString(first(obj, "quickSell", "quick_sell"))
	act.Recommended = asString(first(obj, "recommended"))
	act.HighBall = asString(first(obj, "highBall", "high_ball"))
	act.Confidence = asString(first(obj, "confidence"))
	act.PriceFixerWarning = asString(first(obj, "priceFixerWarning", "price_fixer_warning"))
	act.Summary = asString(first(obj, "summary"))
	if v, ok := mapGet(obj, "vendorTrash", "vendor_trash"); ok {
		act.VendorTrash = asBool(v)
	}

	if rawKeys, ok := mapGet(obj, "keyMods", "key_mods", "selectedMods", "selected_mods"); ok {
		if arr, ok := rawKeys.([]any); ok {
			for _, item := range arr {
				mm, ok := item.(map[string]any)
				if !ok {
					if idx, ok := asInt(item); ok {
						act.KeyMods = append(act.KeyMods, SelectedMod{Index: idx})
					}
					continue
				}
				idx, ok := asInt(first(mm, "index", "idx"))
				if !ok {
					continue
				}
				sel := SelectedMod{Index: idx, Reason: asString(first(mm, "reason"))}
				if v, ok := mapGet(mm, "min"); ok {
					sel.Min = asFloatPtr(v)
				}
				act.KeyMods = append(act.KeyMods, sel)
			}
		}
	}

	modsPresent := false
	if rawMods, ok := mapGet(obj, "mods"); ok {
		if arr, ok := rawMods.([]any); ok {
			modsPresent = true
			for _, item := range arr {
				mm, ok := item.(map[string]any)
				if !ok {
					if idx, ok := asInt(item); ok {
						act.Mods = append(act.Mods, searchModPick{Index: idx})
					}
					continue
				}
				idx, ok := asInt(first(mm, "index", "idx"))
				if !ok {
					continue
				}
				pick := searchModPick{Index: idx}
				if v, ok := mapGet(mm, "min"); ok {
					pick.Min = asFloatPtr(v)
				}
				if v, ok := mapGet(mm, "max"); ok {
					pick.Max = asFloatPtr(v)
				}
				act.Mods = append(act.Mods, pick)
			}
		}
	}

	switch act.Action {
	case "search_market", "search", "query", "market_search":
		act.Action = "search_market"
	case "compare_tiers", "compare", "tier_compare", "contrast":
		act.Action = "compare_tiers"
	case "research_meta_spike", "meta_spike", "research_spike":
		act.Action = "research_meta_spike"
	case "final_verdict", "verdict", "final", "price":
		act.Action = "final_verdict"
	case "":
		hasVerdict := act.Recommended != "" || act.QuickSell != "" || act.Summary != ""
		hasSearch := modsPresent || act.Strategy != "" || act.MinTotalDps > 0 || act.MinArmour > 0 || act.MinEs > 0 || act.MinEvasion > 0
		if hasVerdict && !modsPresent {
			act.Action = "final_verdict"
		} else if hasSearch && act.Recommended == "" {
			act.Action = "search_market"
		} else if hasVerdict {
			act.Action = "final_verdict"
		}
	}
	if act.Action != "search_market" && act.Action != "compare_tiers" && act.Action != "research_meta_spike" && act.Action != "final_verdict" {
		return act, false
	}
	return act, true
}

func first(m map[string]any, keys ...string) any {
	v, _ := mapGet(m, keys...)
	return v
}
