package webpob

import (
	"encoding/json"
	"reflect"
	"strings"
)

// incrementalEditTools are the write tools whose model-facing result repeats
// the whole build snapshot on every call. The full snapshot stays available on
// webpob_read_build / webpob_apply / webpob_calc.
var incrementalEditTools = map[string]bool{
	ToolEditEquipment: true,
	ToolEditPassives:  true,
	ToolEditAttribute: true,
	ToolEditGem:       true,
	ToolEditSupport:   true,
	ToolEditActive:    true,
	ToolSocketJewel:   true,
}

// repeatedSnapshotBlocks are full-build dumps that do not describe the edit
// itself and are re-sent unchanged on nearly every incremental write.
var repeatedSnapshotBlocks = []string{
	"gearTiers",
	"equippedSupportEffects",
	"equippedUniqueEffects",
	"equippedSpiritSkillEffects",
	"mainSkillBaseFacts",
	"bossBenchmark",
	"bossBenchmarks",
	"gems",
	"skillGroups",
	"skills",
	"supports",
	"appliedWindow",
	"measuredStageFacts",
	"campaignGear",
	"nearestJewelSockets",
	"allocatedAscendancyNotables",
	"stageDPS",
	"items",
	"savedItems",
}

// modelFacingToolOut is the JSON object the Agent actually reads for one tool
// result. Incremental edits drop repeated snapshot blocks and compact verbose
// repeated facts; read/apply/calc keep every verified fact, only dropping
// duplicate label fields.
func modelFacingToolOut(name string, out map[string]any) map[string]any {
	slim := slimToolOut(out)
	if out == nil {
		return slim
	}
	slim = cloneJSONMap(slim)
	if incrementalEditTools[name] && asBool(slim["ok"]) && !asBool(slim["noop"]) {
		slimIncrementalEdit(slim)
		return slim
	}
	switch name {
	case ToolReadBuild, ToolApply, ToolCalc, ToolRefreshBuild:
		compactGearTierLabels(slim)
		if sp, ok := slim["stageProblems"]; ok {
			if cp, ok2 := slim["complianceProblems"]; ok2 && reflect.DeepEqual(sp, cp) {
				delete(slim, "stageProblems")
			}
		}
	}
	return slim
}

func cloneJSONMap(in map[string]any) map[string]any {
	raw, err := json.Marshal(in)
	if err != nil {
		cp := make(map[string]any, len(in))
		for k, v := range in {
			cp[k] = v
		}
		return cp
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		out = make(map[string]any, len(in))
		for k, v := range in {
			out[k] = v
		}
	}
	return out
}

func slimIncrementalEdit(out map[string]any) {
	for _, k := range repeatedSnapshotBlocks {
		delete(out, k)
	}
	if sp, ok := out["stageProblems"]; ok {
		if cp, ok2 := out["complianceProblems"]; ok2 && reflect.DeepEqual(sp, cp) {
			delete(out, "stageProblems")
		}
	}
	if w, ok := out["writtenGearTier"]; ok {
		out["writtenGearTier"] = compactGearTierRow(w)
	}
	if ws, ok := out["calcWarnings"].([]any); ok {
		for i, x := range ws {
			ws[i] = compactEditWarning(x)
		}
	}
	if w, ok := out["writtenGearTier"].(map[string]any); ok {
		// lowTierLines and hint restate the per-affix tier／bestLegalTier facts.
		delete(w, "lowTierLines")
		delete(w, "hint")
		if aff, ok := w["affixes"].([]any); ok {
			for _, a := range aff {
				if m, ok := a.(map[string]any); ok {
					delete(m, "group")
					delete(m, "kind")
					delete(m, "familyTiers")
				}
			}
		}
	}
	if sf, ok := out["attributeShortfall"].(map[string]any); ok {
		// summaryTw restates the numeric fields of the same object; the
		// candidate base/affix lists are catalog lookups still returned by
		// webpob_read_build / webpob_apply / webpob_calc.
		delete(sf, "summaryTw")
		delete(sf, "lowerRequirementWeaponBases")
		delete(sf, "legalAttributeAffixes")
	}
	for _, key := range []string{"cannotWearItems", "cannotUseSkills"} {
		if rows, ok := out[key].([]any); ok {
			for _, x := range rows {
				if m, ok := x.(map[string]any); ok {
					// hint restates slot/skill, have, need and unlockLevel.
					delete(m, "hint")
				}
			}
		}
	}
	for _, key := range []string{"frontier", "connectableCandidates", "ascendancyFrontier"} {
		if rows, ok := out[key].([]any); ok {
			for _, x := range rows {
				if m, ok := x.(map[string]any); ok {
					// zhTw is the official name; en repeats it.
					if asString(m["zhTw"]) != "" {
						delete(m, "en")
					}
				}
			}
		}
	}
	if cc, ok := out["connectableCandidates"]; ok {
		if fr, ok2 := out["frontier"]; ok2 && reflect.DeepEqual(cc, fr) {
			delete(out, "connectableCandidates")
		}
	}
	if sf, ok := out["attributeShortfall"].(map[string]any); ok {
		for _, key := range []string{"failingItems", "failingSupports"} {
			if rows, ok := sf[key].([]any); ok {
				for _, x := range rows {
					if m, ok := x.(map[string]any); ok {
						delete(m, "name")
					}
				}
			}
		}
	}
	// On incremental edits the hint is a concatenation of prose that restates
	// calcWarnings／complianceProblems／stage facts already present as fields.
	// Keep it only when no structured warning list carries those facts.
	if _, hasW := out["calcWarnings"]; hasW {
		delete(out, "hint")
	} else if _, hasC := out["complianceProblems"]; hasC {
		delete(out, "hint")
	} else if h, ok := out["hint"].(string); ok {
		if c := dedupeHintSentences(h); c != "" {
			out["hint"] = c
		} else {
			delete(out, "hint")
		}
	}
	out["fullSnapshotOn"] = "webpob_read_build / webpob_apply / webpob_calc"
}

// compactEditWarning keeps the warning's identity (reason, skill, slot).
// The prose detail repeats facts already carried by complianceProblems,
// stageCompleteness and the structured fields, and its full text stays on
// webpob_read_build / webpob_apply / webpob_calc.
func compactEditWarning(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	for k := range m {
		switch k {
		case "reason", "skill", "skillTw", "slot":
		default:
			delete(m, k)
		}
	}
	return m
}

func dropNestedPaths(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			switch k {
			case "nearestJewelSockets", "path", "add", "spiritCandidates":
				delete(t, k)
			default:
				t[k] = dropNestedPaths(x)
			}
		}
		return t
	case []any:
		for i, x := range t {
			t[i] = dropNestedPaths(x)
		}
		return t
	}
	return v
}

// dedupeHintSentences removes sentences repeated verbatim inside one hint.
func dedupeHintSentences(h string) string {
	parts := strings.Split(h, "。")
	seen := map[string]bool{}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		s := strings.TrimSpace(p)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	if len(out) == 0 {
		return ""
	}
	res := strings.Join(out, "。")
	if strings.HasSuffix(strings.TrimSpace(h), "。") {
		res += "。"
	}
	return res
}

func compactGearTierLabels(out map[string]any) {
	if rows, ok := out["gearTiers"].([]any); ok {
		for i, r := range rows {
			rows[i] = compactGearTierRow(r)
		}
	}
	if w, ok := out["writtenGearTier"]; ok {
		out["writtenGearTier"] = compactGearTierRow(w)
	}
}

// compactGearTierRow keeps every tier fact but drops fields that only repeat
// another field ("T1" labels next to tier numbers) or repeat per affix.
func compactGearTierRow(v any) any {
	row, ok := v.(map[string]any)
	if !ok {
		return v
	}
	delete(row, "characterLevel")
	if aff, ok := row["affixes"].([]any); ok {
		for _, a := range aff {
			m, ok := a.(map[string]any)
			if !ok {
				continue
			}
			if lbl, ok := m["tierLabel"].(string); ok && lbl == "T"+numString(m["tier"]) {
				delete(m, "tierLabel")
			}
			if lbl, ok := m["bestLegalTierLabel"].(string); ok && lbl == "T"+numString(m["bestLegalTier"]) {
				delete(m, "bestLegalTierLabel")
			}
		}
	}
	return row
}

func numString(v any) string {
	switch n := v.(type) {
	case float64:
		b, _ := json.Marshal(n)
		return string(b)
	case int:
		b, _ := json.Marshal(n)
		return string(b)
	}
	return ""
}
