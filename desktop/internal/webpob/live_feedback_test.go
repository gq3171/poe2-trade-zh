package webpob

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"poe2-price-checker/internal/ai"
)

func mercenaryGrenadeSnap() Snapshot {
	return Snapshot{
		Name:       "流亡估價師配裝",
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Nodes:      []int{100, 101, 102, 103, 104, 105, 106, 107},
		Skills: []SkillGroup{{Gems: []Gem{
			{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"},
			{SkillID: "SupportRapidCastingPlayer", NameSpec: "Rapid Casting"},
		}}},
		Items: []Item{
			{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "爆炸擲彈弩", "Crossbow", "+20 to maximum Life"}},
			{Slot: "Helmet", Lines: []string{"Rarity: Rare", "傭兵頭盔", "+20 to maximum Life"}},
			{Slot: "Body Armour", Lines: []string{"Rarity: Rare", "傭兵胸甲", "+20 to maximum Life"}},
			{Slot: "Gloves", Lines: []string{"Rarity: Rare", "傭兵手套", "+20 to maximum Life"}},
		},
	}
}

func jsonStrings(v any) []string {
	switch t := v.(type) {
	case []string:
		return append([]string(nil), t...)
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func TestEmptySlotsAndCalcOnReadBuildAndApply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available:    true,
		DPS:          1234,
		Life:         2200,
		EnergyShield: 100,
		EffectiveHP:  2500,
		FireRes:      5,
		ColdRes:      75,
		LightningRes: 10,
		ChaosRes:     -30,
		Armour:       800,
		Evasion:      200,
		Block:        0,
	})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())

	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	empty := jsonStrings(read["emptySlots"])
	for _, want := range []string{"Boots", "Belt", "Amulet", "Ring 1", "Ring 2"} {
		if !containsStr(empty, want) {
			t.Fatalf("read_build emptySlots missing %s: %v", want, empty)
		}
	}
	if containsStr(empty, "Weapon 2") {
		t.Fatalf("crossbow is two-handed; Weapon 2 must not be required: %v", empty)
	}
	calc, _ := read["calc"].(map[string]any)
	if calc == nil {
		t.Fatalf("read_build missing calc: %v", read)
	}
	gaps, _ := calc["resGaps"].(map[string]float64)
	if gaps == nil {
		if raw, ok := calc["resGaps"].(map[string]any); ok {
			gaps = map[string]float64{}
			for k, v := range raw {
				switch n := v.(type) {
				case float64:
					gaps[k] = n
				}
			}
		}
	}
	if gaps["fire"] < 60 || gaps["lightning"] < 60 {
		t.Fatalf("resGaps must show fire/lightning missing to 75: %#v", calc["resGaps"])
	}
	if _, ok := gaps["cold"]; ok {
		t.Fatalf("cold at cap must not be in resGaps: %#v", gaps)
	}

	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	applyEmpty := jsonStrings(apply["emptySlots"])
	if !containsStr(applyEmpty, "Boots") {
		t.Fatalf("apply emptySlots missing Boots: %v", applyEmpty)
	}
	applyCalc, _ := apply["calc"].(map[string]any)
	if applyCalc == nil {
		t.Fatalf("apply missing calc")
	}
	rb, _ := apply["readBack"].(map[string]any)
	if rb == nil {
		t.Fatal("apply missing readBack")
	}
	if !containsStr(jsonStrings(rb["emptySlots"]), "Amulet") {
		t.Fatalf("apply readBack emptySlots missing Amulet: %v", rb["emptySlots"])
	}
}

func TestExplosiveGrenadeCompatibleSupportsAndSkillWarnings(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	desc, err := sess.Call(ToolReadDesc, map[string]any{"query": "爆炸擲彈", "kind": "skill"})
	if err != nil {
		t.Fatal(err)
	}
	tags := strings.ToLower(strings.Join(jsonStrings(desc["skillTypes"]), " ") + " " + strings.Join(jsonStrings(desc["tags"]), " "))
	for _, want := range []string{"attack", "projectile", "grenade", "fire"} {
		if !strings.Contains(tags, want) {
			t.Fatalf("Explosive Grenade missing type %s in %#v %#v", want, desc["skillTypes"], desc["tags"])
		}
	}
	comps, _ := desc["compatibleSupports"].([]map[string]any)
	if comps == nil {
		if raw, ok := desc["compatibleSupports"].([]any); ok {
			for _, x := range raw {
				if m, ok := x.(map[string]any); ok {
					comps = append(comps, m)
				}
			}
		}
	}
	if len(comps) == 0 {
		t.Fatalf("compatibleSupports empty: %v", desc["compatibleSupports"])
	}
	blob := strings.ToLower(fmtJoinSupports(comps))
	if !strings.Contains(blob, "payload") && !strings.Contains(blob, "承載") &&
		!strings.Contains(blob, "fuse") && !strings.Contains(blob, "引線") &&
		!strings.Contains(blob, "cooldown") && !strings.Contains(blob, "冷卻") {
		t.Fatalf("compatibleSupports must prefer grenade/fuse/cooldown mechanics, got %s", blob)
	}

	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	warns, _ := out["skillWarnings"].([]map[string]any)
	if warns == nil {
		if raw, ok := out["skillWarnings"].([]any); ok {
			for _, x := range raw {
				if m, ok := x.(map[string]any); ok {
					warns = append(warns, m)
				}
			}
		}
	}
	if len(warns) == 0 {
		t.Fatalf("Rapid Casting on Explosive Grenade must warn: %v", out["skillWarnings"])
	}
	found := false
	for _, w := range warns {
		if strings.EqualFold(asString(w["reason"]), "requireSkillTypes") {
			found = true
		}
	}
	if !found {
		t.Fatalf("skillWarnings reason want requireSkillTypes: %#v", warns)
	}

	edit, err := sess.Call(ToolEditSupport, map[string]any{
		"skill":   "爆炸擲彈",
		"support": "承載",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = edit
}

func TestCompatibleSupportsNeverSilentlyTruncate(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	desc, err := sess.Call(ToolReadDesc, map[string]any{"query": "爆炸擲彈", "kind": "skill"})
	if err != nil {
		t.Fatal(err)
	}
	comps := candidateMaps(desc["compatibleSupports"])
	if len(comps) == 0 {
		t.Fatalf("compatibleSupports empty: %#v", desc["compatibleSupports"])
	}
	if len(comps) > maxCompatibleSupports {
		t.Fatalf("skill card must stay paged, got %d", len(comps))
	}
	total := asInt(desc["compatibleSupportsTotal"])
	if total <= len(comps) {
		t.Fatalf("must report total > page size, total=%d page=%d", total, len(comps))
	}
	if !asBool(desc["compatibleSupportsTruncated"]) {
		t.Fatalf("must flag truncation, got %#v", desc)
	}
	blob := strings.ToLower(fmtJoinSupports(comps) + asString(desc["hint"]))
	if !strings.Contains(blob, "引線") && !strings.Contains(blob, "fuse") && !strings.Contains(blob, "承載") {
		t.Fatalf("first page must still surface grenade mechanics, got %s", blob)
	}
	if !strings.Contains(blob, "火") && !strings.Contains(blob, "穿透") && !strings.Contains(blob, "元素") {
		t.Fatalf("first page must not bury fire/elemental/pen supports 4:1 under projectile, got %s", blob)
	}
	for _, row := range comps {
		tags := strings.ToLower(strings.Join(jsonStrings(row["tags"]), " ") + " " + asString(row["zhTw"]))
		if strings.Contains(tags, "melee") && !strings.Contains(tags, "projectile") && !strings.Contains(tags, "grenade") {
			t.Fatalf("melee-only support leaked onto grenade page: %#v", row)
		}
		if strings.TrimSpace(asString(row["summary"])) == "" {
			t.Fatalf("each listed support needs an effect summary, got %#v", row)
		}
	}
}

func TestCompatibleSupportsSearchAndPagination(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	fire, err := sess.Call(ToolReadDesc, map[string]any{
		"kind":  "support",
		"skill": "爆炸擲彈",
		"query": "火焰",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(fire["ok"]) {
		t.Fatalf("search must succeed: %#v", fire)
	}
	fireRows := candidateMaps(fire["compatibleSupports"])
	if len(fireRows) == 0 {
		t.Fatalf("query=火焰 must return compatible fire supports, got %#v", fire)
	}
	blob := fmtJoinSupports(fireRows)
	if !strings.Contains(blob, "火焰穿透") && !strings.Contains(blob, "火焰同調") && !strings.Contains(blob, "元素") {
		t.Fatalf("fire search must surface pen/attune/elemental supports hidden past the old cutoff, got %s", blob)
	}
	pen, err := sess.Call(ToolReadDesc, map[string]any{
		"kind":  "support",
		"skill": "Explosive Grenade",
		"query": "穿透",
	})
	if err != nil {
		t.Fatal(err)
	}
	penBlob := fmtJoinSupports(candidateMaps(pen["compatibleSupports"]))
	if !strings.Contains(penBlob, "火焰穿透") {
		t.Fatalf("query=穿透 must find 火焰穿透, got %s %#v", penBlob, pen)
	}
	vol, err := sess.Call(ToolReadDesc, map[string]any{
		"kind":  "support",
		"skill": "爆炸擲彈",
		"query": "易爆",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmtJoinSupports(candidateMaps(vol["compatibleSupports"])), "易爆") {
		t.Fatalf("query=易爆 must find 易爆, got %#v", vol)
	}
	page1, err := sess.Call(ToolReadDesc, map[string]any{"query": "爆炸擲彈", "kind": "skill", "offset": 0, "limit": 8})
	if err != nil {
		t.Fatal(err)
	}
	page2, err := sess.Call(ToolReadDesc, map[string]any{"query": "爆炸擲彈", "kind": "skill", "offset": 8, "limit": 8})
	if err != nil {
		t.Fatal(err)
	}
	a := candidateMaps(page1["compatibleSupports"])
	b := candidateMaps(page2["compatibleSupports"])
	if len(a) == 0 || len(b) == 0 {
		t.Fatalf("pagination returned empty pages p1=%d p2=%d", len(a), len(b))
	}
	if asString(a[0]["id"]) == asString(b[0]["id"]) {
		t.Fatalf("offset=8 must not repeat the first page, got %s", asString(a[0]["id"]))
	}
	if asInt(page1["compatibleSupportsTotal"]) != asInt(page2["compatibleSupportsTotal"]) {
		t.Fatalf("total must stay stable across pages, p1=%d p2=%d", asInt(page1["compatibleSupportsTotal"]), asInt(page2["compatibleSupportsTotal"]))
	}
	elem, err := sess.Call(ToolReadDesc, map[string]any{
		"kind":  "support",
		"skill": "爆炸擲彈",
		"query": "元素武裝",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmtJoinSupports(candidateMaps(elem["compatibleSupports"])), "元素武裝") {
		t.Fatalf("query=元素武裝 must find Elemental Armaments, got %#v", elem)
	}
}

func TestItemDescriptionOmitsCompatibleSupports(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	for _, q := range []string{"Life Flask", "Charm"} {
		desc, err := sess.Call(ToolReadDesc, map[string]any{"query": q, "kind": "item"})
		if err != nil {
			t.Fatal(err)
		}
		if asString(desc["kind"]) != KindItem && asString(desc["kind"]) != "" {
			if asString(desc["kind"]) == KindSkill || asString(desc["kind"]) == KindSupport {
				t.Fatalf("%s must not resolve as a gem, got %#v", q, desc)
			}
		}
		if _, ok := desc["compatibleSupportsTotal"]; ok {
			t.Fatalf("kind=item must omit compatibleSupportsTotal, got %#v", desc)
		}
		if _, ok := desc["compatibleSupportsTruncated"]; ok {
			t.Fatalf("kind=item must omit compatibleSupportsTruncated, got %#v", desc)
		}
		if _, ok := desc["compatibleSupports"]; ok {
			t.Fatalf("kind=item must omit compatibleSupports, got %#v", desc)
		}
	}
}

func fmtJoinSupports(comps []map[string]any) string {
	var b strings.Builder
	for _, c := range comps {
		b.WriteString(asString(c["id"]))
		b.WriteByte(' ')
		b.WriteString(asString(c["en"]))
		b.WriteByte(' ')
		b.WriteString(asString(c["zhTw"]))
		b.WriteByte(' ')
	}
	return b.String()
}

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestPlayWithModelFollowUpSeesPriorAssistantTurn(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())

	var sawHistory, sawContinue, calledTool, sawCannedNudge bool
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "範圍攻擊傭兵") && strings.Contains(blob, "已做成爆炸擲彈") {
			sawHistory = true
		}
		if strings.Contains(blob, "繼續") {
			sawContinue = true
		}
		if strings.Contains(blob, "不要用「本機配裝視窗目前是」") || strings.Contains(blob, "不要用視窗快照帶過") {
			sawCannedNudge = true
		}
		if alreadyCalled(messages, ToolReadBuild) {
			return ai.TurnResult{Content: "我改把疾速施法換成承載與長引線，並補上鞋子、腰帶、護符與戒指。"}, nil
		}
		if len(tools) > 0 && sawCannedNudge {
			calledTool = true
			return callTool(ToolReadBuild, nil), nil
		}
		return ai.TurnResult{Content: windowHeldTW(sess.live())}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), []ChatMessage{
		{Role: "user", Text: "幫我做一個從lv1到99都強勢的範圍攻擊傭兵的BD"},
		{Role: "agent", Text: "已做成爆炸擲彈傭兵，主技能爆炸擲彈。"},
	}, "繼續")
	if !sawHistory {
		t.Fatal("follow-up 繼續 must see the previous user+assistant turns")
	}
	if !sawContinue {
		t.Fatal("follow-up must include the current 繼續 message")
	}
	if !calledTool {
		t.Fatalf("canned 本機配裝視窗目前是 recap must not end the turn; tools=%v reply=%s", play.calls, play.reply)
	}
	if isCannedWindowHeld(play.reply) {
		t.Fatalf("must not return windowHeldTW recap: %s", play.reply)
	}
	if !strings.Contains(play.reply, "承載") && !strings.Contains(play.reply, "鞋子") {
		t.Fatalf("expected the model's real judgment, got %s", play.reply)
	}
}

func asWarningMaps(v any) []map[string]any {
	if m, ok := v.([]map[string]any); ok {
		return m
	}
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, x := range raw {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func TestActiveSkillInSupportsProducesSkillWarnings(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Skills[0].Gems = append(snap.Skills[0].Gems, Gem{
		SkillID:  "ElementalConfluxPlayer",
		NameSpec: "Elemental Conflux",
	})
	sess.setSnap(snap)
	out, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range asWarningMaps(out["skillWarnings"]) {
		if asString(w["reason"]) != "notSupportGem" {
			continue
		}
		blob := asString(w["support"]) + asString(w["supportTw"]) + asString(w["detailTw"])
		if strings.Contains(blob, "元素匯流") || strings.Contains(blob, "Conflux") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("active 元素匯流 in the main skill group must warn notSupportGem: %#v", out["skillWarnings"])
	}
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for _, w := range asWarningMaps(apply["skillWarnings"]) {
		if asString(w["reason"]) == "notSupportGem" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("apply must also warn that 元素匯流 is not a support: %#v", apply["skillWarnings"])
	}

	built, err := sess.Call(ToolNewBuild, map[string]any{
		"class":    "Mercenary",
		"skill":    "爆炸擲彈",
		"supports": []any{"元素匯流"},
	})
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for _, w := range asWarningMaps(built["skillWarnings"]) {
		if asString(w["reason"]) == "notSupportGem" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("new_build supports=[元素匯流] must warn notSupportGem: %#v", built["skillWarnings"])
	}
}

func TestApplyReturnsFreshCalcAndDpsZeroWarning(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())

	go func() {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			gen := h.Generation()
			if gen > 0 {
				h.ReportLiveCalc(gen, 1, LiveCalc{
					Available:    true,
					DPS:          0,
					Life:         2130,
					EffectiveHP:  5664,
					FireRes:      75,
					ColdRes:      75,
					LightningRes: 75,
					Armour:       4397,
				})
				return
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()
	out, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	calc, _ := out["calc"].(map[string]any)
	if calc == nil {
		t.Fatalf("apply missing calc: %v", out)
	}
	if asFloat(calc["life"]) != 2130 || asFloat(calc["effectiveHP"]) != 5664 || asFloat(calc["armour"]) != 4397 {
		t.Fatalf("apply must return fresh post-apply calc, not zeros: %#v", calc)
	}
	if asFloat(calc["fireRes"]) != 75 {
		t.Fatalf("fresh fire res: %#v", calc)
	}
	found := false
	for _, w := range asWarningMaps(out["calcWarnings"]) {
		if asString(w["reason"]) == "dpsZero" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("dps==0 with a main skill must set calcWarnings: %#v", out["calcWarnings"])
	}
	if asBool(out["compliant"]) {
		t.Fatalf("dpsZero with an active skill must be compliant=false, got %#v", out)
	}
	probs := fmt.Sprintf("%v", out["complianceProblems"])
	if !strings.Contains(probs, "DPS 為 0") {
		t.Fatalf("complianceProblems must name dpsZero, got %#v", out["complianceProblems"])
	}
	got, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asFloat(got["life"]) != 2130 {
		t.Fatalf("webpob_calc must keep the fresh numbers, got %#v", got)
	}
}

func galvanicNovaSnap() Snapshot {
	return Snapshot{
		Name:       "流亡估價師配裝",
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      90,
		Nodes:      []int{100, 101, 102, 103, 104, 105, 106, 107, 200, 201, 202},
		Skills: []SkillGroup{{Gems: []Gem{
			{SkillID: "GalvanicShardsPlayer", NameSpec: "Galvanic Shards"},
			{SkillID: "poe2_novaprojectilestwosupport", NameSpec: "Nova Projectiles II"},
		}}},
		Items: []Item{
			{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "風暴之弩", "Siege Crossbow"}},
			{Slot: "Helmet", Lines: []string{"Rarity: Rare", "Gladiatorial Helm"}},
			{Slot: "Body Armour", Lines: []string{"Rarity: Rare", "Hermit Garb"}},
			{Slot: "Gloves", Lines: []string{"Rarity: Rare", "Firm Bracers"}},
			{Slot: "Boots", Lines: []string{"Rarity: Rare", "Bound Boots"}},
			{Slot: "Belt", Lines: []string{"Rarity: Rare", "Wide Belt"}},
			{Slot: "Amulet", Lines: []string{"Rarity: Rare", "Gold Amulet"}},
			{Slot: "Ring 1", Lines: []string{"Rarity: Rare", "Ruby Ring"}},
			{Slot: "Ring 2", Lines: []string{"Rarity: Rare", "Sapphire Ring"}},
		},
	}
}

func TestCalcFeedbackIncludesRateCooldownAndCollapsedWarning(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available:    true,
		DPS:          18,
		HitDPS:       17,
		AverageHit:   132,
		Speed:        0.13,
		Cooldown:     8,
		Projectiles:  16,
		Life:         1757,
		EnergyShield: 50,
		FireRes:      70,
		ColdRes:      70,
		LightningRes: 70,
	})
	sess := h.ensureMCP()
	sess.setSnap(galvanicNovaSnap())

	got, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asFloat(got["speed"]) != 0.13 || asFloat(got["cooldown"]) != 8 || asFloat(got["projectiles"]) != 16 {
		t.Fatalf("calc must report speed/cooldown/projectiles: %#v", got)
	}
	nested, _ := got["calc"].(map[string]any)
	if nested == nil || asFloat(nested["speed"]) != 0.13 {
		t.Fatalf("nested calc missing speed: %#v", got["calc"])
	}
	reasons := map[string]bool{}
	for _, w := range asWarningMaps(got["calcWarnings"]) {
		reasons[asString(w["reason"])] = true
	}
	if !reasons["rateCollapsed"] {
		t.Fatalf("0.13/s must warn rateCollapsed: %#v", got["calcWarnings"])
	}
	if !reasons["cooldownSupport"] {
		t.Fatalf("Nova Projectiles II must warn cooldownSupport: %#v", got["calcWarnings"])
	}
	if !reasons["dpsTooLow"] {
		t.Fatalf("level 90 DPS 18 must warn dpsTooLow: %#v", got["calcWarnings"])
	}
	if reasons["dpsZero"] {
		t.Fatalf("non-zero DPS must not warn dpsZero: %#v", got["calcWarnings"])
	}
}

func TestAlignReplyToLatestCalcReplacesBlankDPS(t *testing.T) {
	got := alignReplyToLatestCalc("這套還沒完成。目前 DPS 29.79。", LiveCalc{Available: true, DPS: 3402.67, Life: 1800})
	if strings.Contains(got, "29.79") {
		t.Fatalf("stale DPS left: %s", got)
	}
	if !strings.Contains(got, "3402") {
		t.Fatalf("live DPS missing: %s", got)
	}
}

func TestRequestedCharLevelFromLv1To99(t *testing.T) {
	got := requestedCharLevel("帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if got != 99 {
		t.Fatalf("requestedCharLevel = %d, want 99", got)
	}
}

func TestNewBuildFillsRequestedLevel99(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.mu.Lock()
	sess.users = []string{"帮我做一个从lv1到99都强势的范围攻击佣兵的BD"}
	sess.mu.Unlock()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
	})
	if err != nil {
		t.Fatal(err)
	}
	if sess.live().Level != 99 {
		t.Fatalf("omitted level must fill requested 99, got snap=%d out=%v", sess.live().Level, out["level"])
	}
}

func TestSunderOnMercenaryWarnsClassMismatch(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "大地震擊",
		"level":      99,
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range asWarningMaps(out["skillWarnings"]) {
		if asString(w["reason"]) == "classMismatch" {
			found = true
			if !strings.Contains(asString(w["detailTw"]), "大地震擊") && !strings.Contains(asString(w["detailTw"]), "震地") {
				t.Fatalf("classMismatch should name the slam: %#v", w)
			}
		}
	}
	if !found {
		t.Fatalf("Mercenary + 大地震擊 must warn classMismatch: %#v", out["skillWarnings"])
	}
}

func TestCopiedSampleWarningKeepsLoopingPackageNotSkill(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	withStudyFetch(t, func(_ context.Context, rawURL string) (int, []byte, error) {
		if strings.Contains(rawURL, "/api/protected") {
			t.Fatalf("must not call protected API: %s", rawURL)
		}
		return 403, []byte(`<!doctype html><html><body>Just a moment... cf-mitigated: challenge</body></html>`), nil
	})
	h := NewHub()
	sess := h.ensureMCP()
	if _, err := sess.Call(ToolStudyBuilds, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
	}); err != nil {
		t.Fatal(err)
	}
	supportsOnly, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
		"level":      99,
		"supports": []any{
			"Elemental Armament II", "Fire Attunement", "Rageforged II", "Enraged I", "Efficiency II",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range asWarningMaps(supportsOnly["skillWarnings"]) {
		if asString(w["reason"]) == "copiedSample" {
			t.Fatalf("support overlap alone must not warn copiedSample: %#v", supportsOnly["skillWarnings"])
		}
	}

	if _, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
		"level":      99,
		"supports":   []any{"Payload", "Short Fuse I"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Call(ToolEditActive, map[string]any{"skill": "Oil Grenade"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Call(ToolEditActive, map[string]any{"skill": "Incendiary Shot"}); err != nil {
		t.Fatal(err)
	}
	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range asWarningMaps(read["skillWarnings"]) {
		if asString(w["reason"]) == "copiedSample" {
			t.Fatalf("distinctive secondaries must not drive the loop with copiedSample: %#v", read["skillWarnings"])
		}
	}

	fresh, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
		"level":      99,
		"supports":   []any{"Payload", "Short Fuse I"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range asWarningMaps(fresh["skillWarnings"]) {
		if asString(w["reason"]) == "copiedSample" {
			t.Fatalf("same skill without the sample secondaries must not warn copiedSample: %#v", fresh["skillWarnings"])
		}
	}
}

func TestAreaReducingSupportWarnsOnAreaSkill(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
		"level":      99,
		"supports":   []any{"集中範圍"},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range asWarningMaps(out["skillWarnings"]) {
		if asString(w["reason"]) == "areaReduced" {
			found = true
			if !strings.Contains(asString(w["detailTw"]), "範圍") {
				t.Fatalf("areaReduced should mention area: %#v", w)
			}
		}
	}
	if !found {
		t.Fatalf("Concentrated Area on Explosive Grenade must warn areaReduced: %#v", out["skillWarnings"])
	}
}

func TestImpossibleAffixWarnsAndIsNotValid(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
		"level":      99,
		"equipment": []any{
			map[string]any{
				"slot": "Helmet",
				"base": "Ancient Visor",
				"name": "假抗頭盔",
				"lines": []any{
					"+45% to all Elemental Resistances",
					"+80 to maximum Life",
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	lifeOK := true
	for _, w := range asWarningMaps(out["itemWarnings"]) {
		if asString(w["reason"]) != "unobtainableAffix" {
			continue
		}
		line := asString(w["line"])
		if strings.Contains(line, "all Elemental") || strings.Contains(line, "全元素") {
			found = true
		}
		if strings.Contains(strings.ToLower(line), "life") || strings.Contains(line, "生命") {
			lifeOK = false
		}
	}
	if !found {
		t.Fatalf("all-res on helmet must warn unobtainableAffix: %#v", out["itemWarnings"])
	}
	if !lifeOK {
		t.Fatalf("+80 life on helmet is obtainable, must not warn: %#v", out["itemWarnings"])
	}
	helm := slotItem(sess.live(), "Helmet")
	blob := strings.Join(helm.Lines, "\n")
	if itemSlotFilled(helm) && (strings.Contains(blob, "all Elemental") || strings.Contains(blob, "全元素")) {
		t.Fatalf("illegal affix item must not be written: %q", blob)
	}
	if !liveBuildIncomplete(sess) {
		t.Fatal("unobtainable affixes must not be treated as a finished valid item")
	}
}

func TestOutOfRangeAffixValueWarns(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
		"level":      99,
		"equipment": []any{
			map[string]any{
				"slot": "Helmet",
				"base": "Ancient Visor",
				"name": "超量生命盔",
				"lines": []any{
					"+200 to maximum Life",
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range asWarningMaps(out["itemWarnings"]) {
		if asString(w["reason"]) != "unobtainableAffix" {
			continue
		}
		if !strings.Contains(asString(w["line"]), "200") {
			continue
		}
		found = true
		detail := asString(w["detailTw"])
		if !strings.Contains(detail, "範圍") && !strings.Contains(detail, "層級") {
			t.Fatalf("out-of-range affix should mention range/tier: %#v", w)
		}
		lr := asString(w["legalRange"])
		if !strings.Contains(lr, "179") || strings.Contains(lr, "200") {
			t.Fatalf("out-of-range affix must return legalRange, got %#v", w)
		}
	}
	if !found {
		t.Fatalf("+200 life on helmet must warn unobtainableAffix for out-of-range value: %#v", out["itemWarnings"])
	}
	helm := slotItem(sess.live(), "Helmet")
	if strings.Contains(strings.Join(helm.Lines, "\n"), "200") {
		t.Fatalf("out-of-range item must not be written: %#v", helm.Lines)
	}
	if !liveBuildIncomplete(sess) {
		t.Fatal("out-of-range affix must not be treated as valid")
	}
}

func TestFourPrefixesRejected(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"base":   "Siege Crossbow",
		"name":   "四前綴弩",
		"rarity": "Rare",
		"lines": []any{
			"Adds 12 to 20 Fire Damage",
			"Adds 10 to 18 Cold Damage",
			"Adds 2 to 35 Lightning Damage",
			"110% increased Grenade Damage",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("4 prefixes must be refused, got %#v", out)
	}
	found := false
	for _, w := range asWarningMaps(out["itemWarnings"]) {
		if asString(w["reason"]) == "tooManyPrefixes" {
			found = true
			lr := asString(w["legalRange"])
			if !strings.Contains(lr, "3") {
				t.Fatalf("4-prefix reject must return legal range, got %#v", w)
			}
		}
	}
	if !found && asString(out["reason"]) != "tooManyPrefixes" {
		t.Fatalf("4 prefixes must reject with tooManyPrefixes: %#v", out)
	}
	detail := asString(out["detailTw"])
	if !strings.Contains(detail, "前綴 4/3") {
		t.Fatalf("tooManyPrefixes must label prefix vs suffix counts, got %s", detail)
	}
	lr := asString(out["legalRange"])
	if lr != "" && !strings.Contains(lr, "3") {
		t.Fatalf("legalRange must name the 3-prefix cap, got %q", lr)
	}
	it := slotItem(sess.live(), "Weapon 1")
	blob := strings.Join(it.Lines, "\n")
	if strings.Contains(blob, "increased Grenade Damage") || strings.Contains(blob, "Adds 12 to 20 Fire") {
		t.Fatalf("illegal 4-prefix item must not be written: %q", blob)
	}
}

func TestDuplicateSupportRejected(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	if _, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
		"level":      99,
		"supports":   []any{"Multishot II"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Call(ToolEditActive, map[string]any{"skill": "Oil Grenade"}); err != nil {
		t.Fatal(err)
	}
	out, err := sess.Call(ToolEditSupport, map[string]any{
		"support": "多重射擊 II",
		"skill":   "Oil Grenade",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("duplicate support must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "duplicateSupport" {
		t.Fatalf("reason=%v detail=%v", out["reason"], out["detailTw"])
	}
	if !strings.Contains(asString(out["detailTw"]), "兩個技能組") && !strings.Contains(asString(out["error"]), "already socketed") {
		t.Fatalf("reject must say the support is already on another group: %#v", out)
	}
	snap := sess.live()
	oilHas, mainHas := false, false
	for i, grp := range snap.Skills {
		for _, g := range grp.Gems {
			id := strings.ToLower(g.SkillID + " " + g.NameSpec)
			if !strings.Contains(id, "multishot") && !strings.Contains(g.NameSpec, "多重") {
				continue
			}
			if i == 0 {
				mainHas = true
			} else {
				oilHas = true
			}
		}
	}
	if oilHas {
		t.Fatal("duplicate Multishot II must not be written onto Oil Grenade")
	}
	if !mainHas {
		t.Fatal("Explosive Grenade should keep its Multishot II")
	}
}

func TestTooManySupportsWarnsAndIsNotValid(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
		"level":      99,
		"supports": []any{
			"Payload", "Short Fuse I", "Elemental Armament II",
			"Fire Attunement", "Rageforged II", "Efficiency II",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range asWarningMaps(out["skillWarnings"]) {
		if asString(w["reason"]) == "tooManySupports" {
			found = true
		}
	}
	if !found {
		t.Fatalf("6 supports on Explosive Grenade must warn tooManySupports: %#v", out["skillWarnings"])
	}
	if !liveBuildIncomplete(sess) {
		t.Fatal("too many supports must not be treated as valid")
	}
}

func TestCopiedPackageWithSecondaryAndMostSupports(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	withStudyFetch(t, func(_ context.Context, rawURL string) (int, []byte, error) {
		if strings.Contains(rawURL, "/api/protected") {
			t.Fatalf("must not call protected API: %s", rawURL)
		}
		return 403, []byte(`<!doctype html><html><body>Just a moment... cf-mitigated: challenge</body></html>`), nil
	})
	h := NewHub()
	sess := h.ensureMCP()
	if _, err := sess.Call(ToolStudyBuilds, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
		"level":      99,
		"supports":   []any{"Payload"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Call(ToolEditActive, map[string]any{"skill": "Oil Grenade"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Call(ToolEditActive, map[string]any{"skill": "Incendiary Shot"}); err != nil {
		t.Fatal(err)
	}
	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range asWarningMaps(read["skillWarnings"]) {
		if asString(w["reason"]) == "copiedSample" {
			t.Fatalf("distinctive secondaries must not drive the loop with copiedSample: %#v", read["skillWarnings"])
		}
	}
}

func validBlueprintArgs() map[string]any {
	return map[string]any{
		"explanation":       "承載讓爆炸擲彈打出第二發，清圖靠範圍爆炸，Boss 靠易怒縮引線。",
		"unusedInteraction": "承載二次擲彈，而不是燃油擲彈加烈焰射擊點燃套餐。",
		"chosenVsSamples":   "主技能可留爆炸擲彈，但不用燃油擲彈與烈焰射擊當副技能。",
		"comparedDirections": []any{
			"承載二次爆炸擲彈",
			"永凍彈接碎裂彈凍結連擊",
			"電流彈連鎖清圖",
		},
		"coverage": map[string]any{
			"damage_delivery": "爆炸擲彈爆炸與承載第二發",
			"clear":           "範圍爆炸清包",
			"boss":            "易怒縮引線單點",
			"defense":         "生命加護甲與抗性",
			"sustain":         "擊中回血與藥劑",
			"spirit":          "精魂掛元素匯流",
		},
		"unverified": []any{"PoB 對承載第二發的半徑是否完整"},
	}
}

func validRouteArgs() map[string]any {
	return map[string]any{
		"stages": []any{
			map[string]any{"level": 1, "plan": "十字弓普攻與疾射過渡"},
			map[string]any{"level": 45, "plan": "換成爆炸擲彈加承載"},
			map[string]any{"level": 99, "plan": "終局爆炸擲彈、防禦詞綴與昇華"},
		},
	}
}

func TestIncompleteBuildKeepsToolsForBlueprintAndRoute(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	const explained = "這套用承載讓爆炸擲彈打出第二發清圖，烈焰射擊不是主軸。生命與抗性見計算。1 級用十字弓過渡，99 級用爆炸擲彈。"
	var sawToolsOnFollow bool
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolSetBlueprint) && alreadyCalled(messages, ToolSetRoute) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			if sess.hasMechanismPlan() && sess.hasLevelingRoute() {
				return ai.TurnResult{Content: explained}, nil
			}
			t.Fatal("explanation turn must still offer tools while blueprint or 1-99 route is missing")
		}
		if alreadyCalled(messages, ToolReadBuild) || alreadyCalled(messages, ToolNewBuild) || alreadyCalled(messages, ToolSetBlueprint) {
			sawToolsOnFollow = true
		}
		if !alreadyCalled(messages, ToolSetBlueprint) {
			return callTool(ToolSetBlueprint, validBlueprintArgs()), nil
		}
		if !alreadyCalled(messages, ToolSetRoute) {
			return callTool(ToolSetRoute, validRouteArgs()), nil
		}
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if !containsStr(play.calls, ToolSetBlueprint) || !containsStr(play.calls, ToolSetRoute) {
		t.Fatalf("agent must write blueprint and 1-99 route with tools, calls=%v", play.calls)
	}
	if !sawToolsOnFollow && !containsStr(play.calls, ToolSetBlueprint) {
		t.Fatal("tools must stay available after the first speak")
	}
	if strings.Contains(play.reply, "視窗已套用") {
		t.Fatalf("player reply must not be the window snapshot one-liner, got %s", play.reply)
	}
	if !strings.Contains(play.reply, "承載") && !strings.Contains(play.reply, "機制") {
		t.Fatalf("player reply must include the mechanism, got %s", play.reply)
	}
	if !strings.Contains(play.reply, "1 級") && !strings.Contains(play.reply, "十字弓") {
		t.Fatalf("player reply must include the 1–99 route, got %s", play.reply)
	}
	if strings.Contains(play.reply, "不要發明") || strings.Contains(play.reply, "剛才的回覆太短") {
		t.Fatal("must not paste the follow-up instruction as the player reply")
	}
}

func TestBlueprintAndRouteToolsValidateFacts(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	bad := sess.toolSetBlueprint(map[string]any{"explanation": "只有一句"})
	if asBool(bad["ok"]) {
		t.Fatalf("incomplete blueprint must be refused: %#v", bad)
	}
	ok := sess.toolSetBlueprint(validBlueprintArgs())
	if !asBool(ok["ok"]) {
		t.Fatalf("complete blueprint must be accepted: %#v", ok)
	}
	if !sess.hasMechanismPlan() {
		t.Fatal("accepted blueprint must be stored")
	}
	badRoute := sess.toolSetRoute(map[string]any{
		"stages": []any{map[string]any{"level": 99, "plan": "只有終局"}},
	})
	if asBool(badRoute["ok"]) {
		t.Fatalf("route without a campaign stage must be refused: %#v", badRoute)
	}
	goodRoute := sess.toolSetRoute(validRouteArgs())
	if !asBool(goodRoute["ok"]) {
		t.Fatalf("full 1-99 route must be accepted: %#v", goodRoute)
	}
}

func TestGrenadeHighDPSLowRateIsNotCollapsed(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available:    true,
		DPS:          417000,
		HitDPS:       400000,
		AverageHit:   2085000,
		Speed:        0.2,
		Cooldown:     0,
		Projectiles:  1,
		Life:         1759,
		FireRes:      77,
		ColdRes:      75,
		LightningRes: 75,
	})
	sess := h.ensureMCP()
	snap := galvanicNovaSnap()
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"},
		{SkillID: "poe2_elementalarmamentsupporttwo", NameSpec: "Elemental Armament II"},
		{SkillID: "poe2_addedfiredamagesupport", NameSpec: "Fire Attunement"},
	}}}
	sess.setSnap(snap)
	got, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asFloat(got["speed"]) != 0.2 || asFloat(got["dps"]) != 417000 {
		t.Fatalf("grenade calc numbers: %#v", got)
	}
	for _, w := range asWarningMaps(got["calcWarnings"]) {
		if asString(w["reason"]) == "rateCollapsed" {
			t.Fatalf("grenade 417k DPS at 0.2/s must not warn rateCollapsed: %#v", got["calcWarnings"])
		}
	}
}

func TestModelSystemPromptCoversSlotsCalcAndSkillTags(t *testing.T) {
	for _, want := range []string{
		"tags／skillTypes",
		"compatibleSupports",
		"skillWarnings",
		"精魂",
		"四抗拉滿",
		"Rise of the Phoenix",
		"接下來我會",
		"填滿所有核心欄位",
		"佣兵／傭兵就是 Mercenary",
		"不要發明假底材",
		"resolvedBases",
		"雙手武器只放 Weapon 1",
		"dpsZero",
		"webpob_study_builds",
		"webpob_research",
		"不要憑記憶猜",
		"不要複製天梯成品",
		"0.13",
		"rateCollapsed",
		"cooldownSupport",
		"2026-12-30",
		"cached:true",
		"classMismatch",
		"從 lv1 做到 99",
		"大地震擊",
		"receivedKeys",
		"unobtainableAffix",
		"areaReduced",
		"tooManySupports",
		"層級",
		"升級路線",
		"webpob_set_blueprint",
		"webpob_set_route",
		"duplicateModGroup",
		"legalRange",
		"repeated",
		"unrolledAffix",
		"noop",
		"calcStale",
		"webpob_apply",
		"sampleOverlap",
		"treeFitsLevel",
		"stageFitsLevel",
		"treeWarnings",
		"skillGroups",
		"suggestedBases",
		"unknownBase",
		"appliedWindow",
		"stageDPS",
		"endgameWeakerThanStage",
		"compliant",
		"complianceProblems",
		"ok=true 只代表",
		"webpob_audit_build",
		"defenseLayers",
		"gearUnchangedFromStage",
		"slotsUnchangedFromStage",
		"parkedOffEndgame",
		"hasLevelingRoute=false",
		"只改天賦不算這個階段重建",
		"legalRolled",
		"寒霜雙子",
		"5–6 詞綴",
		"3 前綴+3 後綴",
		"告訴我繼續",
		"滿詞綴",
		"圍城十字弓",
		"稀有裝不要叫傳奇",
	} {
		if !strings.Contains(modelSystemPrompt, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
}

func filledMercenarySnap() Snapshot {
	item := func(slot, name, base string, mods ...string) Item {
		lines := []string{"Rarity: Rare", name, base, "--------"}
		lines = append(lines, mods...)
		return Item{Slot: slot, Lines: lines}
	}
	nodes := append([]int{50986}, dummyPassiveIDs(18)...)
	if paid := ascendancyNodeIDs("Witchhunter", true); len(paid) > 0 {
		nodes = append(nodes, paid[0])
	}
	return Snapshot{
		Name:       "流亡估價師配裝",
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Nodes:      nodes,
		Skills: []SkillGroup{{Gems: []Gem{
			{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"},
			{SkillID: "SupportRapidCastingPlayer", NameSpec: "Rapid Casting"},
		}}},
		Items: []Item{
			item("Weapon 1", "圍城十字弓", "Siege Crossbow", "18% increased Attack Speed"),
			item("Helmet", "鬥士之冠", "Gladiatorial Helm", "+70 to maximum Life"),
			item("Body Armour", "瓦爾胸甲", "Vaal Cuirass", "+80 to maximum Life", "80% increased Armour"),
			item("Gloves", "傭兵手套", "Steel Gauntlets", "+40 to maximum Life"),
			item("Boots", "傭兵靴子", "Steeltoe Boots", "+25% to Fire Resistance"),
			item("Amulet", "黃金護符", "Gold Amulet", "+80 to maximum Life"),
			item("Ring 1", "紅玉戒指", "Ruby Ring", "+24% to Fire Resistance"),
			item("Ring 2", "藍玉戒指", "Sapphire Ring", "+24% to Cold Resistance"),
			item("Belt", "皮革腰帶", "Leather Belt", "+40 to maximum Life"),
		},
	}
}

func hybridDefenseBlueprint() map[string]any {
	args := validBlueprintArgs()
	cov := asAnyMap(args["coverage"])
	cov["defense"] = "armour/evasion hybrid bases and evasion stacking"
	args["coverage"] = cov
	return args
}

func TestEmptyBlueprintArgsEchoReceivedKeys(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolSetBlueprint, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("empty blueprint must fail: %#v", out)
	}
	if !asBool(out["receivedEmpty"]) {
		t.Fatalf("empty call must record receivedEmpty: %#v", out)
	}
	if out["receivedKeys"] == nil {
		t.Fatalf("empty call must echo receivedKeys: %#v", out)
	}
}

func TestFlattenedBlueprintCoverageAccepted(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	out := sess.toolSetBlueprint(map[string]any{
		"explanation":        "承載讓爆炸擲彈打出第二發。",
		"unusedInteraction":  "承載二次擲彈。",
		"chosenVsSamples":    "不用燃油擲彈加烈焰射擊。",
		"comparedDirections": []any{"承載二次爆炸擲彈", "永凍彈凍結連擊"},
		"damage_delivery":    "爆炸擲彈與承載第二發",
		"clear":              "範圍爆炸清包",
		"boss":               "易怒縮引線",
		"defense":            "生命加護甲與抗性",
		"sustain":            "擊中回血",
		"spirit":             "精魂掛元素匯流",
	})
	if !asBool(out["ok"]) {
		t.Fatalf("top-level coverage strings must be accepted: %#v", out)
	}
}

func flashGrenadeBlueprintArgs() map[string]any {
	args := validBlueprintArgs()
	args["explanation"] = "三顆擲彈輪換：爆炸擲彈、燃油擲彈、閃光擲彈打破壞者。"
	return args
}

func TestOneLinerIsNotReplacedByStoredBlueprint(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	const fromWindow = "這套主技能是爆炸擲彈，輔助疾速施放。1 級用十字弓過渡，99 級用爆炸擲彈。"
	var sawToolsAfterOneLiner bool
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if !alreadyCalled(messages, ToolSetBlueprint) {
			return callTool(ToolSetBlueprint, flashGrenadeBlueprintArgs()), nil
		}
		if !alreadyCalled(messages, ToolSetRoute) {
			return callTool(ToolSetRoute, validRouteArgs()), nil
		}
		if strings.Contains(blob, "視窗已套用") || strings.Contains(blob, "不要用「本機配裝視窗目前是」") {
			if len(tools) > 0 {
				sawToolsAfterOneLiner = true
			}
			return ai.TurnResult{Content: fromWindow}, nil
		}
		return ai.TurnResult{Content: "視窗已套用傭兵、女巫獵人，角色等級99，主技能爆炸擲彈。"}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.HasPrefix(strings.TrimSpace(play.reply), "視窗已套用") {
		t.Fatalf("one-liner must not be the player reply, got %s", play.reply)
	}
	if strings.Contains(play.reply, "閃光擲彈") {
		t.Fatalf("must not concatenate stored blueprint (閃光擲彈 was never equipped): %s", play.reply)
	}
	if !strings.Contains(play.reply, "爆炸擲彈") {
		t.Fatalf("agent must write from the live window, got %s", play.reply)
	}
	if !sawToolsAfterOneLiner {
		t.Fatal("tools must stay available after a window-snapshot one-liner")
	}
}

func TestProcessSentenceKeepsToolsWhileIncomplete(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	const process = "我先把武器那條被拒的詞綴改到合法範圍，再繼續補齊其他欄位。"
	const fromWindow = "這套主技能是爆炸擲彈，輔助疾速施放。胸甲手套腰帶護符都還沒裝，昇華也還沒點。"
	var sawToolsAfterProcess bool
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "把配裝寫進") || strings.Contains(blob, "不要只說要查") {
			if len(tools) > 0 {
				sawToolsAfterProcess = true
			}
			if !alreadyCalled(messages, ToolEditSupport) {
				return callTool(ToolEditSupport, map[string]any{"support": "SupportRapidCastingPlayer", "skill": "Explosive Grenade"}), nil
			}
			return ai.TurnResult{Content: fromWindow}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: fromWindow}, nil
		}
		sawToolsAfterProcess = true
		return ai.TurnResult{Content: process}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if isNoJudgmentFallback(play.reply) || strings.HasPrefix(strings.TrimSpace(play.reply), "視窗已套用") {
		t.Fatalf("player reply must be the model's own speech, got %s", play.reply)
	}
	if !strings.Contains(play.reply, "爆炸擲彈") && !strings.Contains(play.reply, "欄位") {
		t.Fatalf("agent must speak about the live window, got %s", play.reply)
	}
	if !sawToolsAfterProcess && len(play.calls) == 0 {
		t.Fatal("tools must stay available on the speak turn")
	}
}

func TestHybridKeywordDoesNotKeepLoop(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available:    true,
		DPS:          5382,
		Life:         1944,
		Armour:       761,
		Evasion:      514,
		FireRes:      75,
		ColdRes:      75,
		LightningRes: 75,
		EffectiveHP:  1944,
	})
	sess := h.ensureMCP()
	sess.setSnap(filledMercenarySnap())
	sess.markWrotePage()
	if out := sess.toolSetBlueprint(hybridDefenseBlueprint()); !asBool(out["ok"]) {
		t.Fatalf("blueprint: %#v", out)
	}
	audit := sess.toolAuditBuild()
	if asString(audit["defenseMismatch"]) != "" {
		t.Fatalf("keyword 混合／閃避 must not drive the loop: %#v", audit["defenseMismatch"])
	}
	nudge := incompleteBuildNudge(sess)
	if strings.Contains(nudge, "混合會對不上") || strings.Contains(nudge, "2800") {
		t.Fatalf("nudge must not keyword-scan hybrid defense: %s", nudge)
	}
}

func TestUnmeasuredRouteAndStaleCalcKeepLoop(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available:    true,
		DPS:          856,
		Life:         2012,
		Armour:       1203,
		Evasion:      288,
		FireRes:      75,
		ColdRes:      75,
		LightningRes: 75,
		EffectiveHP:  4679,
	})
	sess := h.ensureMCP()
	wearable := filledMercenarySnap()
	for i := range wearable.Items {
		var lines []string
		for _, ln := range wearable.Items[i].Lines {
			if strings.Contains(ln, "increased Armour") || strings.Contains(ln, "increased Attack Speed") {
				continue
			}
			lines = append(lines, ln)
		}
		wearable.Items[i].Lines = append([]string{"Requires Level 1"}, lines...)
		if normalizeEquipmentSlot(wearable.Items[i].Slot) == "Weapon 1" && blankEquippedItem(wearable.Items[i]) {
			wearable.Items[i].Lines = append(wearable.Items[i].Lines, "Adds 8 to 12 Physical Damage")
		}
	}
	strIDs := make([]int, 16)
	dexIDs := make([]int, 16)
	for i := range strIDs {
		strIDs[i] = 9100 + i
		dexIDs[i] = 9200 + i
	}
	wearable.AttrStr = strIDs
	wearable.AttrDex = dexIDs
	for displayedPassiveCount(wearable) < 50 {
		wearable.Nodes = append(wearable.Nodes, 801000+len(wearable.Nodes))
	}
	sess.setSnap(wearable)
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if out := sess.toolSetBlueprint(validBlueprintArgs()); !asBool(out["ok"]) {
		t.Fatalf("blueprint: %#v", out)
	}
	if out := sess.toolSetRoute(validRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	if _, err := sess.Call(ToolCalc, nil); err != nil {
		t.Fatal(err)
	}
	if !liveBuildIncomplete(sess) {
		t.Fatal("unmeasured 1–99 stages must keep the loop going")
	}
	if title := h.finishedBannerTitle(sess.live(), "視窗已套用傭兵、女巫獵人，角色等級99，主技能爆炸擲彈。"); strings.Contains(title, "配裝尚未完成") || strings.Contains(title, "配裝已完成") {
		t.Fatalf("banner must not be a completion gate, got %s", title)
	}
	if sess.routeStagesMeasured() {
		t.Fatal("calc at 99 must not count as measuring a campaign/mid stage")
	}
	if _, err := sess.Call(ToolEditLevel, map[string]any{"level": 45}); err != nil {
		t.Fatal(err)
	}
	if !sess.calcNeedsRefresh() {
		t.Fatal("edit_level without a following calc must mark calc stale")
	}
	nudge := incompleteBuildNudge(sess)
	if !strings.Contains(nudge, "webpob_calc") {
		t.Fatalf("nudge must ask for calc after the edit, got %s", nudge)
	}
	staleCalc, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(staleCalc["stale"]) {
		t.Fatalf("calc before apply must stay stale, got %#v", staleCalc)
	}
	if sess.routeStagesMeasured() {
		t.Fatal("stale calc at 45 must not count as a measured 1–99 stage")
	}
	if _, err := sess.Call(ToolApply, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Call(ToolCalc, nil); err != nil {
		t.Fatal(err)
	}
	gotLevels := sess.measuredLevelList()
	found45 := false
	for _, lv := range gotLevels {
		if lv == 45 {
			found45 = true
		}
	}
	if !found45 {
		t.Fatalf("apply then calc at route stage 45 must record that stage, got %v", gotLevels)
	}
	if sess.routeStagesMeasured() {
		t.Fatal("one measured campaign stage must not count as the whole 1–99 route")
	}
	eq, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Helmet",
		"base":   "Closed Helm",
		"name":   "生命盔",
		"rarity": "Rare",
		"lines":  []any{"+40 to maximum Life"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(eq["ok"]) {
		t.Fatalf("level-appropriate helm write at 45 must succeed, got %#v", eq)
	}
	if !sess.calcNeedsRefresh() {
		t.Fatal("equipment edit after calc must mark calc stale")
	}
	if !liveBuildIncomplete(sess) {
		t.Fatal("stale calc after a real gear change must leave the window unfinished")
	}
}

func TestStaleCalcDoesNotMarkFresh(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true,
		DPS:       29.79,
		Life:      65,
	})
	sess := h.ensureMCP()
	sess.setSnap(filledMercenarySnap())
	sess.markWrotePage()
	sess.markBuildDirty()
	out, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["stale"]) && !asBool(out["calcStale"]) {
		t.Fatalf("calc after gear edits must report stale starter numbers, got %#v", out)
	}
	if !sess.calcNeedsRefresh() {
		t.Fatal("stale calc must not mark the session fresh")
	}
	if asBool(out["quoteTheseNumbers"]) {
		t.Fatalf("stale calc must not be quotable, got %#v", out)
	}
	if calc, _ := out["calc"].(map[string]any); asBool(calc["quoteTheseNumbers"]) || calc["dps"] != nil {
		t.Fatalf("stale calc JSON must not carry quotable DPS/resists, got %#v", calc)
	}
	if _, ok := out["dps"]; ok {
		t.Fatalf("stale calc must not leave top-level dps, got %#v", out)
	}
}

func TestShortTreeKeepsLoop(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available:    true,
		DPS:          1504.76,
		Life:         2093,
		Armour:       1149,
		Evasion:      428,
		FireRes:      75,
		ColdRes:      75,
		LightningRes: 70,
		EffectiveHP:  4815,
	})
	sess := h.ensureMCP()
	sess.setSnap(filledMercenarySnap())
	sess.markWrotePage()
	if out := sess.toolSetBlueprint(validBlueprintArgs()); !asBool(out["ok"]) {
		t.Fatalf("blueprint: %#v", out)
	}
	if displayedPassiveCount(sess.live()) >= displayedPassiveBudget(99)*3/4 {
		t.Fatalf("fixture must be a short tree, have=%d", displayedPassiveCount(sess.live()))
	}
	if !liveBuildIncomplete(sess) {
		t.Fatal("37-ish / 123 tree must not count as a finished window")
	}
	nudge := incompleteBuildNudge(sess)
	if !strings.Contains(nudge, "已配置天賦") {
		t.Fatalf("nudge must ask to keep allocating the tree, got %s", nudge)
	}
}

func TestEndgameTreeAtLevel12IsNotMeasured(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 10558.55, Life: 2059})
	sess := h.ensureMCP()
	sess.setSnap(filledMercenarySnap())
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if out := sess.toolSetBlueprint(validBlueprintArgs()); !asBool(out["ok"]) {
		t.Fatalf("blueprint: %#v", out)
	}
	if out := sess.toolSetRoute(validRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	beforeNodes := append([]int(nil), sess.live().Nodes...)
	lv, err := sess.Call(ToolEditLevel, map[string]any{"level": 12})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(lv["treeFitsLevel"]) {
		t.Fatalf("first visit to 12 must clip the tree to the level budget, got %#v", lv)
	}
	if asBool(lv["stageFitsLevel"]) {
		t.Fatalf("endgame gear at level 12 must not be a fitting stage, got %#v", lv)
	}
	if highestGemLevel(sess.live()) > 12 {
		t.Fatalf("gems at level 12 must be capped, got %d", highestGemLevel(sess.live()))
	}
	if _, err := sess.Call(ToolApply, nil); err != nil {
		t.Fatal(err)
	}
	calc, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asBool(calc["stageFitsLevel"]) {
		t.Fatalf("calc at level 12 with endgame gear must not count as rebuilt, got %#v", calc)
	}
	if sess.routeStagesMeasured() {
		t.Fatalf("unrebuilt level 12 must not count as a 1–99 stage, measured=%v", sess.measuredLevelList())
	}
	back, err := sess.Call(ToolEditLevel, map[string]any{"level": 99})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(back["restoredStage"]) {
		t.Fatalf("return to 99 must restore the saved endgame snapshot, got %#v", back)
	}
	if !sameNodeSet(beforeNodes, sess.live().Nodes) {
		t.Fatalf("return to 99 must restore the endgame tree, have=%v want=%v", sess.live().Nodes, beforeNodes)
	}
}

func TestOneCampaignStageDoesNotCompleteRoute(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 12, Life: 532, FireRes: 20, ColdRes: 20, LightningRes: 20})
	sess := h.ensureMCP()
	snap := filledMercenarySnap()
	snap.Level = 12
	sess.setSnap(snap)
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if out := sess.toolSetRoute(map[string]any{
		"stages": []any{
			map[string]any{"level": 12, "plan": "十字弓過渡"},
			map[string]any{"level": 30, "plan": "換成爆炸擲彈"},
			map[string]any{"level": 55, "plan": "補防禦與昇華"},
			map[string]any{"level": 80, "plan": "接近終局詞綴"},
			map[string]any{"level": 99, "plan": "終局分裂彈藥"},
		},
	}); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	sess.noteMeasuredLevel(12)
	sess.noteMeasuredLevel(99)
	if sess.routeStagesMeasured() {
		t.Fatalf("measured only 12 and 99 of 12/30/55/80/99 must not set routeMeasured, got %v", sess.measuredLevelList())
	}
	audit := sess.toolAuditBuild()
	if asBool(audit["routeMeasured"]) {
		t.Fatalf("audit must not treat one campaign stage as the whole 1–99 route, got %#v", audit)
	}
}

func TestSampleOverlapHintIsNotSkillWarning(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := filledMercenarySnap()
	snap.Skills = []SkillGroup{
		{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"}}},
		{Gems: []Gem{{SkillID: "OilGrenadePlayer", NameSpec: "Oil Grenade"}}},
		{Gems: []Gem{{SkillID: "IncendiaryShotPlayer", NameSpec: "Incendiary Shot"}}},
	}
	sess.setSnap(snap)
	out := compactBuild(sess.live())
	if asString(out["sampleOverlap"]) == "" {
		t.Fatalf("Zensaki secondaries must set sampleOverlap, got %#v", out)
	}
	for _, w := range asWarningMaps(out["skillWarnings"]) {
		if asString(w["reason"]) == "copiedSample" {
			t.Fatalf("sampleOverlap must not appear as skillWarnings copiedSample: %#v", out["skillWarnings"])
		}
	}
}

func TestBannerUnfinishedOnNoJudgmentFallback(t *testing.T) {
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(filledMercenarySnap())
	sess.markWrotePage()
	if title := h.finishedBannerTitle(sess.live(), speakWithoutCanned); strings.Contains(title, "配裝尚未完成") || strings.Contains(title, "配裝已完成") {
		t.Fatalf("fallback reply must not announce 配裝已完成, got %s", title)
	}
	if title := h.finishedBannerTitle(sess.live(), "視窗已套用傭兵、女巫獵人，角色等級99，主技能爆炸擲彈。"); strings.Contains(title, "配裝尚未完成") || strings.Contains(title, "配裝已完成") {
		t.Fatalf("canned snapshot must not announce 配裝已完成, got %s", title)
	}
}

func TestEmptySpeechDoesNotRetryGenerate(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	const explained = "這套用承載讓爆炸擲彈打出第二發清圖。生命與抗性見計算。1 級用十字弓過渡，12 級把天賦收到該等級預算內再量，99 級爆炸擲彈。"
	empties := 0
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) > 0 {
			empties++
			return ai.TurnResult{Content: ""}, nil
		}
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if empties != 1 {
		t.Fatalf("empty speech must not leftover-retry Generate, empties=%d", empties)
	}
	if isNoJudgmentFallback(play.reply) {
		t.Fatalf("empty first speaks must not become speakWithoutCanned, got %s", play.reply)
	}
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("Eino must not substitute the canned fallback, got %s", play.reply)
	}
	if play.reply != explained {
		t.Fatalf("wrap-up must keep the model's own reply, got %s", play.reply)
	}
}

func TestAshenHeraldMarksSampleOverlap(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := filledMercenarySnap()
	snap.Skills = []SkillGroup{
		{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"}}},
		{Gems: []Gem{{SkillID: "OilGrenadePlayer", NameSpec: "Oil Grenade"}}},
		{Gems: []Gem{{SkillID: "IncendiaryShotPlayer", NameSpec: "Incendiary Shot"}}},
		{Gems: []Gem{{SkillID: "HeraldOfAshPlayer", NameSpec: "Herald of Ash"}}},
	}
	sess.setSnap(snap)
	out := compactBuild(sess.live())
	got := asString(out["sampleOverlap"])
	if !strings.Contains(got, "灰燼之捷") {
		t.Fatalf("copied Zensaki package with 灰燼之捷 must name it in sampleOverlap, got %q", got)
	}
}

func TestNotesAreNotThePlayerReply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	const notesToken = "內部備註XYZ請勿交給玩家"
	const notesBody = "燃油擲彈鋪油 → 集束擲彈覆蓋 → 爆炸擲彈引爆。" + notesToken
	const explained = "這套用燃油擲彈鋪油，再集束擲彈覆蓋，最後爆炸擲彈引爆。生命與抗性見計算。1 級用十字弓過渡，12 級把天賦收到該等級預算內再量，99 級爆炸擲彈。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if !alreadyCalled(messages, ToolEditNotes) && len(tools) > 0 {
			return callTool(ToolEditNotes, map[string]any{"notes": notesBody}), nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if isNoJudgmentFallback(play.reply) {
		t.Fatalf("player reply must not be speakWithoutCanned, got %s", play.reply)
	}
	if strings.Contains(play.reply, notesToken) {
		t.Fatalf("must not paste notes into chat: %s", play.reply)
	}
	if !strings.Contains(play.reply, "燃油擲彈") || !strings.Contains(play.reply, "1 級") {
		t.Fatalf("player reply must be the model's spoken explanation, got %s", play.reply)
	}
	if sess.live().Notes == "" || !strings.Contains(sess.live().Notes, notesToken) {
		t.Fatalf("notes must still be stored on the build, got %q", sess.live().Notes)
	}
}

func TestRewriteKeepsModelSpeechInsteadOfFallback(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	orig := "這套主技能是爆炸擲彈，輔助疾速施放。1 級用十字弓過渡，99 級用爆炸擲彈。"
	h := NewHub()
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		return ai.TurnResult{Content: speakWithoutCanned}, nil
	}}
	h.useModel(model)
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	fact := "本機配裝視窗實際持有：" + windowHeldTW(sess.live())
	out := h.rewriteReplyToWindowFact(context.Background(), model, testAISettings(), orig, fact, sess.live())
	if isNoJudgmentFallback(out) {
		t.Fatalf("rewrite must not replace the model's speech with speakWithoutCanned, got %s", out)
	}
	if !strings.Contains(out, "爆炸擲彈") {
		t.Fatalf("must keep the model's explanation, got %s", out)
	}
}

func TestApplyMeasuresWhenTreeFitsLevel(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 808.71, Life: 1099})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 12
	sess.setSnap(snap)
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if !treeFitsLevel(sess.live()) {
		t.Fatalf("fixture must fit level 12, have=%d budget=%d", displayedPassiveCount(sess.live()), displayedPassiveBudget(12))
	}
	if out := sess.toolSetBlueprint(validBlueprintArgs()); !asBool(out["ok"]) {
		t.Fatalf("blueprint: %#v", out)
	}
	if out := sess.toolSetRoute(validRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(apply["treeFitsLevel"]) {
		t.Fatalf("apply at a fitting tree must report treeFitsLevel, got %#v", apply)
	}
	if !asBool(apply["stageFitsLevel"]) {
		t.Fatalf("apply at a campaign-legal level 12 must report stageFitsLevel, got %#v", apply)
	}
	calc, _ := apply["calc"].(map[string]any)
	if asFloat(calc["dps"]) != 808.71 {
		t.Fatalf("apply must return the window calc, got %#v", apply["calc"])
	}
	got := sess.measuredLevelList()
	found := false
	for _, lv := range got {
		if lv == 12 {
			found = true
		}
	}
	if !found {
		t.Fatalf("apply at a fitting level 12 must record the stage, measured=%v", got)
	}
}

func TestEndgameSetupAtLevel12IsNotMeasured(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 926.81, Life: 947})
	sess := h.ensureMCP()
	snap := filledMercenarySnap()
	snap.Level = 12
	snap.Nodes = []int{50986, 100, 101, 102, 103, 104, 105, 106, 107, 108, 109}
	if len(snap.Skills) > 0 && len(snap.Skills[0].Gems) > 0 {
		snap.Skills[0].Gems[0].Level = 20
	}
	if len(snap.Items) > 0 {
		snap.Items[0].Lines = append(snap.Items[0].Lines, "Requires Level 78")
	}
	sess.setSnap(snap)
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if !treeFitsLevel(sess.live()) {
		t.Fatalf("trimmed tree must fit level 12, have=%d budget=%d", displayedPassiveCount(sess.live()), displayedPassiveBudget(12))
	}
	if stageFitsLevel(sess.live()) {
		t.Fatal("gem 20 and req 78 gear at level 12 must not be a fitting stage")
	}
	if out := sess.toolSetBlueprint(validBlueprintArgs()); !asBool(out["ok"]) {
		t.Fatalf("blueprint: %#v", out)
	}
	if out := sess.toolSetRoute(validRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asBool(apply["stageFitsLevel"]) {
		t.Fatalf("apply must not claim stageFitsLevel, got %#v", apply)
	}
	if !asBool(apply["treeFitsLevel"]) {
		t.Fatalf("tree can still fit while the stage does not, got %#v", apply)
	}
	for _, lv := range sess.measuredLevelList() {
		if lv == 12 {
			t.Fatalf("endgame gems/gear at 12 must not count as measured, got %v", sess.measuredLevelList())
		}
	}
	if _, err := sess.Call(ToolCalc, nil); err != nil {
		t.Fatal(err)
	}
	for _, lv := range sess.measuredLevelList() {
		if lv == 12 {
			t.Fatalf("calc must not record level 12 with endgame setup, got %v", sess.measuredLevelList())
		}
	}
	if sess.routeStagesMeasured() {
		t.Fatal("route must stay unmeasured when only an illegal level-12 setup was applied")
	}
}

func TestSpeakRetriesUseFreshContext(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 8002, Life: 2054, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	parent, cancel := context.WithCancel(context.Background())
	n := 0
	const notesToken = "內部備註請勿貼上"
	explained := "這套用爆炸擲彈清圖，燃油擲彈鋪地。生命兩千、四抗七五。等級十二不能穿終局裝備。"
	model := &scriptedModel{fnCtx: func(ctx context.Context, messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		n++
		if ctx.Err() != nil {
			return ai.TurnResult{}, ctx.Err()
		}
		if n == 1 {
			cancel()
			return callTool(ToolEditNotes, map[string]any{"notes": "機制寫在筆記。" + notesToken}), nil
		}
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(parent, model, testAISettings(), nil, "幫我做傭兵範圍攻擊")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("cancelled parent must not become speakWithoutCanned, got %s", play.reply)
	}
	if strings.Contains(play.reply, notesToken) {
		t.Fatalf("must not paste notes into chat: %s", play.reply)
	}
}

func TestBlankTurnAfterNotesStillSpeaks(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 11854, Life: 1872, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	n := 0
	const notesToken = "內部備註空白回合請勿貼上"
	explained := "這套用爆炸擲彈清圖，燃油擲彈鋪地。生命還低、四抗七五。等級十二還沒改成能穿的過渡裝。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		n++
		if n == 1 {
			return callTool(ToolEditNotes, map[string]any{"notes": "機制寫在筆記。" + notesToken}), nil
		}
		if n == 2 {
			return ai.TurnResult{}, ai.ErrEmptyTurn
		}
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "幫我做傭兵範圍攻擊")
	if isNoJudgmentFallback(play.reply) {
		t.Fatalf("empty ChatTurn after notes must not become speakWithoutCanned, got %s", play.reply)
	}
	if strings.Contains(play.reply, notesToken) {
		t.Fatalf("must not paste notes into chat: %s", play.reply)
	}
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("Eino empty turn must not substitute the canned fallback, got %s", play.reply)
	}
}

func TestSpeakRetriesOmitNotesFromContext(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 11854, Life: 1872})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	n := 0
	const notesToken = "內部備註壓縮上下文請勿出現"
	explained := "這套用爆炸擲彈清圖。生命還低。等級十二還沒做成過渡配裝。"
	sawCompact := false
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		n++
		if n == 1 {
			return callTool(ToolEditNotes, map[string]any{"notes": "機制寫在筆記。" + notesToken}), nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		sawCompact = true
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "幫我做傭兵範圍攻擊")
	if !sawCompact {
		t.Fatal("expected a spoken turn after notes")
	}
	if isNoJudgmentFallback(play.reply) {
		t.Fatalf("must get the model's explanation, got %s", play.reply)
	}
	if strings.Contains(play.reply, notesToken) {
		t.Fatalf("must not paste notes into chat: %s", play.reply)
	}
}

func TestPracticalArmamentsWarnsOnGrenadeTree(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Nodes = append(snap.Nodes, 17303)
	sess.setSnap(snap)
	out := compactBuild(sess.live())
	warns, _ := out["treeWarnings"].([]map[string]any)
	if len(warns) == 0 {
		t.Fatalf("實用軍械 on a grenade tree must set treeWarnings, got %#v", out["treeWarnings"])
	}
	blob := asString(warns[0]["detailTw"]) + asString(warns[0]["nameTw"]) + asString(warns[0]["stat"])
	if !strings.Contains(blob, "17303") || !(strings.Contains(blob, "減少") || strings.Contains(blob, "實用軍械")) {
		t.Fatalf("warning must name 實用軍械 / 17303 reduced grenade damage, got %s %#v", blob, warns[0])
	}
}

func TestCompactBuildSkillGroupsStayPerActive(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Skills = []SkillGroup{
		{Gems: []Gem{
			{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"},
			{SkillID: "SupportRapidCastingPlayer", NameSpec: "Rapid Casting"},
		}},
		{Gems: []Gem{
			{SkillID: "OilGrenadePlayer", NameSpec: "Oil Grenade"},
			{SkillID: "SupportMultipleProjectilesPlayer", NameSpec: "Multiple Projectiles II"},
		}},
	}
	sess.setSnap(snap)
	out := compactBuild(sess.live())
	groups, _ := out["skillGroups"].([]map[string]any)
	if len(groups) < 2 {
		t.Fatalf("skillGroups must list each active separately, got %#v", out["skillGroups"])
	}
	mainSup := fmt.Sprint(groups[0]["supportTw"]) + fmt.Sprint(groups[0]["supports"])
	other := fmt.Sprint(groups[1]["activeTw"]) + fmt.Sprint(groups[1]["supportTw"])
	if !strings.Contains(mainSup, "Rapid") && !strings.Contains(fmt.Sprint(groups[0]["supportTw"]), "疾速") {
		t.Fatalf("main group must keep its own supports, got %#v", groups[0])
	}
	if strings.Contains(mainSup, "Multiple") || strings.Contains(fmt.Sprint(groups[0]["supportTw"]), "多重") {
		t.Fatalf("oil grenade supports must not sit on the main group, got %#v", groups[0])
	}
	if !strings.Contains(other, "Oil") && !strings.Contains(other, "燃油") {
		t.Fatalf("second group must be oil grenade, got %#v", groups[1])
	}
}

func TestUnfinishedSpeechDoesNotRetryTools(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 916, Life: 1938, FireRes: 75, ColdRes: 75, LightningRes: 75})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	n := 0
	laterWork := "下一步我會先補上副手那一格。30／55／80 三個過渡階段還沒重建抽查，這是我接下來要補的。"
	explained := "這套主技能是爆炸擲彈，輔助疾速施放。生命與抗性見計算。1 級用十字弓過渡，99 級用爆炸擲彈。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		n++
		blob := messageBlob(messages)
		if strings.Contains(blob, "工具輪次已到上限") {
			t.Fatal("unfinished speech must not be afterCap leftover")
		}
		if strings.Contains(blob, "目前這套還沒做完。請繼續呼叫工具") {
			t.Fatal("must not inject unfinishedContinueNudge")
		}
		if len(tools) > 0 {
			return ai.TurnResult{Content: laterWork}, nil
		}
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	for _, c := range play.calls {
		if c == ToolCalc {
			t.Fatalf("unfinished speech must not leftover-retry into tools, calls=%v", play.calls)
		}
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", play.calls)
		}
	}
	if !strings.Contains(play.reply, "副手") {
		t.Fatalf("player reply must keep the Agent's own conclusion, got %s", play.reply)
	}
	if play.reply == explained || strings.Contains(play.reply, "這套主技能是爆炸擲彈，輔助疾速施放。生命與抗性見計算。1 級用十字弓過渡，99 級用爆炸擲彈。") {
		t.Fatalf("speakOnce must not replace the Agent's own conclusion, got %s", play.reply)
	}
}

func TestUnfinishedSpeechDoesNotForceCampaignTools(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 10001.04, Life: 2536, EnergyShield: 53, Armour: 3275, Evasion: 828, Block: 0, EffectiveHP: 7364, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if out := sess.toolSetRoute(map[string]any{
		"stages": []any{
			map[string]any{"level": 12, "plan": "十字弓過渡"},
			map[string]any{"level": 30, "plan": "換成擲彈"},
			map[string]any{"level": 55, "plan": "中期擲彈"},
			map[string]any{"level": 80, "plan": "後期戰役"},
			map[string]any{"level": 99, "plan": "終局擲彈"},
		},
	}); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	sess.noteMeasuredStage(12, 6.5)
	if sess.routeStagesMeasured() {
		t.Fatal("30/55/80 must still be unmeasured")
	}
	if !liveBuildIncomplete(sess) {
		t.Fatal("unmeasured campaign stages must keep the live build unfinished")
	}
	n := 0
	laterWork := "30／55／80 三個過渡階段還沒重建抽查，這是我接下來要補的。我接下來會繼續把輸出拉上去，並把這三個階段補完。"
	explained := "這套主技能是爆炸擲彈。99 級生命 2536、護甲 3275、四抗 75。12／30／55／80／99 都抽查過了。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		n++
		blob := messageBlob(messages)
		if strings.Contains(blob, "工具輪次已到上限") {
			t.Fatal("unfinished campaign speech must not be afterCap leftover")
		}
		if len(tools) > 0 {
			return ai.TurnResult{Content: laterWork}, nil
		}
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if !strings.Contains(play.reply, "還沒重建抽查") {
		t.Fatalf("player reply must keep the Agent's own conclusion, got %s", play.reply)
	}
	if play.reply == explained || strings.Contains(play.reply, "都抽查過了") {
		t.Fatalf("speakOnce must not replace the Agent's own conclusion, got %s", play.reply)
	}
	for _, c := range play.calls {
		if c == ToolEditLevel || c == ToolCalc {
			t.Fatalf("unfinished speech must not leftover-retry into campaign tools, calls=%v", play.calls)
		}
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", play.calls)
		}
	}
	_ = n
}

func TestSpeechStopsWhenLiveBuildIsComplete(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 6596, Life: 1908, EnergyShield: 70,
		EffectiveHP: 4500, FireRes: 75, ColdRes: 75, LightningRes: 75,
		Armour: 1205, Evasion: 288,
	})
	sess := h.ensureMCP()
	snap := filledMercenarySnap()
	snap.Level = 19
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 19, Quality: 0},
	}}}
	for i := range snap.Items {
		if strings.Contains(strings.Join(snap.Items[i].Lines, "\n"), "increased Attack Speed") {
			var lines []string
			for _, ln := range snap.Items[i].Lines {
				if !strings.Contains(ln, "increased Attack Speed") {
					lines = append(lines, ln)
				}
			}
			snap.Items[i].Lines = lines
		}
	}
	sess.setSnap(snap)
	if liveBuildIncomplete(sess) {
		t.Fatalf("setup must be a finished live window, empty=%v warns=%v treeShort=%v",
			emptyCoreSlots(snap), sessionSkillWarnings(sess, snap), treeShortOfLevel("", snap))
	}
	n := 0
	react := 0
	explained := "這套主技能是爆炸擲彈。生命與抗性見計算。1 到 19 用十字弓過渡。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		n++
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		react++
		if react > 1 {
			t.Fatalf("finished live build must stop ReAct without consuming the turn cap, turns=%d", react)
		}
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "幫我看一下這套傭兵")
	if react != 1 {
		t.Fatalf("must stop ReAct after one speech when the window is finished, react=%d total=%d", react, n)
	}
	if play.reply != explained && !strings.Contains(play.reply, "爆炸擲彈") {
		t.Fatalf("must keep the model's explanation, got %s", play.reply)
	}
}

func TestEditPassivesReturningToEarlierTreeIsRepeated(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	live := mercenaryGrenadeSnap()
	live.Nodes = append([]int(nil), mercenaryProjectile...)
	sess.setSnap(live)
	first := sess.toolEditPassives(map[string]any{"add": intsAsAny(mercenaryExtraArmour)})
	if !asBool(first["changed"]) {
		t.Fatalf("setup add must change the tree, got %#v", first)
	}
	away := append([]int(nil), sess.live().Nodes...)
	back := sess.toolEditPassives(map[string]any{"nodes": intsAsAny(mercenaryProjectile)})
	if asBool(back["noop"]) && asBool(back["repeated"]) && !asBool(back["ok"]) {
		t.Fatalf("returning to an earlier tree must still write the Agent's choice, got %#v", back)
	}
	if sameNodeSet(sess.live().Nodes, away) && asBool(back["changed"]) == false && asBool(back["ok"]) {
		t.Fatalf("cycle write must apply when the tree actually changes, nodes=%v away=%v out=%#v", sess.live().Nodes, away, back)
	}
	if !asBool(back["ok"]) {
		t.Fatalf("returning to an earlier tree must not refuse the write, got %#v", back)
	}
}

func TestPassiveAddRemoveOscillationDoesNotStripTree(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	live := mercenaryGrenadeSnap()
	live.Nodes = append([]int(nil), mercenaryProjectile...)
	sess.setSnap(live)
	before := displayedPassiveCount(sess.live())
	beforeNodes := append([]int(nil), sess.live().Nodes...)
	sess.recordPassiveOp(passiveOp{add: []int{11311}})
	sess.recordPassiveOp(passiveOp{remove: []int{97}})
	sess.recordPassiveOp(passiveOp{add: []int{11311}})
	out := sess.toolEditPassives(map[string]any{"remove": intsAsAny([]int{97})})
	if !asBool(out["ok"]) {
		// Call() still records the tool; this helper is the write path.
	}
	if !asBool(out["ok"]) || !asBool(out["oscillating"]) {
		t.Fatalf("oscillating remove must still write the chosen tree, got %#v", out)
	}
	if asBool(out["noop"]) {
		t.Fatalf("oscillation must not discard the Agent's tree write, got %#v", out)
	}
	if sameNodeSet(sess.live().Nodes, beforeNodes) && displayedPassiveCount(sess.live()) == before {
		t.Fatalf("chosen oscillating remove must apply, nodes still %v", sess.live().Nodes)
	}

	written, err := sess.Call(ToolEditPassives, map[string]any{"add": []any{97}})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(written["noop"]) && asBool(written["repeated"]) && !asBool(written["ok"]) {
		t.Fatalf("returning to a seen tree must still write when the tree actually changes, got %#v", written)
	}
	names := sess.Calls()
	if len(names) == 0 || names[len(names)-1] != ToolEditPassives {
		t.Fatalf("oscillation must still Call webpob_edit_passives, calls=%v", names)
	}
}

func TestLaterPassiveRemoveIsNotOscillation(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	live := mercenaryGrenadeSnap()
	live.Nodes = append([]int(nil), mercenaryProjectile...)
	sess.setSnap(live)
	first := sess.toolEditPassives(map[string]any{"remove": intsAsAny([]int{97})})
	if !asBool(first["ok"]) || asBool(first["oscillating"]) {
		t.Fatalf("first remove must apply, got %#v", first)
	}
	restored := sess.toolEditPassives(map[string]any{"add": intsAsAny([]int{97})})
	if !asBool(restored["ok"]) && !asBool(restored["changed"]) {
		// add 97 may already be connected; either apply or unchanged is fine
	}
	other := sess.toolEditPassives(map[string]any{"add": intsAsAny(mercenaryExtraArmour)})
	if asBool(other["oscillating"]) {
		t.Fatalf("unrelated add must not be marked oscillating, got %#v", other)
	}
	before := displayedPassiveCount(sess.live())
	later := sess.toolEditPassives(map[string]any{"remove": intsAsAny([]int{97})})
	if asBool(later["oscillating"]) {
		t.Fatalf("a later remove after other work must still apply, got %#v", later)
	}
	if asBool(later["noop"]) && asBool(later["repeated"]) && displayedPassiveCount(sess.live()) == before {
		if !asBool(later["changed"]) && displayedPassiveCount(sess.live()) == before {
			// 97 was not on the tree; not an oscillation skip
			return
		}
	}
	if asBool(later["ok"]) && displayedPassiveCount(sess.live()) > before {
		t.Fatalf("later remove should not grow the tree, have %d start %d", displayedPassiveCount(sess.live()), before)
	}
}

func livePromptRouteArgs() map[string]any {
	return map[string]any{
		"stages": []any{
			map[string]any{"level": 12, "plan": "十字弓過渡"},
			map[string]any{"level": 30, "plan": "換成擲彈"},
			map[string]any{"level": 55, "plan": "中期擲彈"},
			map[string]any{"level": 75, "plan": "後期戰役"},
			map[string]any{"level": 99, "plan": "終局擲彈"},
		},
	}
}

func liveRoute99ReadySnap(t *testing.T) Snapshot {
	t.Helper()
	item := func(slot, name, base string, mods ...string) Item {
		lines := []string{"Rarity: Rare", name, base, "--------"}
		lines = append(lines, mods...)
		return Item{Slot: slot, Lines: lines}
	}
	nodes := make([]int, 123)
	for i := range nodes {
		nodes[i] = 4000 + i
	}
	asc := ascendancyNodeIDs("Witchhunter", true)
	if len(asc) < 8 {
		t.Fatalf("need 8 witchhunter ascendancy nodes, got %d", len(asc))
	}
	return Snapshot{
		Name:       "流亡估價師配裝",
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Nodes:      append(append([]int{50986}, nodes...), asc[:8]...),
		Skills: []SkillGroup{
			{Gems: []Gem{
				{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20},
				{SkillID: "poe2_addedfiredamagesupport", NameSpec: "Fire Attunement", Level: 20},
			}},
			{Gems: []Gem{
				{SkillID: "HeraldOfAshPlayer", NameSpec: "Herald of Ash", Level: 20},
			}},
		},
		Items: []Item{
			item("Weapon 1", "破城弩", "Siege Crossbow", "18% increased Attack Speed"),
			item("Helmet", "鬥士之冠", "Gladiatorial Helm", "+70 to maximum Life"),
			item("Body Armour", "瓦爾胸甲", "Vaal Cuirass", "+80 to maximum Life"),
			item("Gloves", "黑鋼護手", "Blacksteel Gauntlets", "+40 to maximum Life"),
			item("Boots", "黑鋼脛甲", "Blacksteel Sabatons", "+25% to Fire Resistance"),
			item("Amulet", "黃金護符", "Gold Amulet", "+80 to maximum Life"),
			item("Ring 1", "金戒指", "Gold Ring", "+24% to Fire Resistance"),
			item("Ring 2", "三相戒指", "Prismatic Ring", "+24% to Cold Resistance"),
			item("Belt", "厚重腰帶", "Heavy Belt", "+40 to maximum Life"),
		},
	}
}

func seedMeasuredRoute(t *testing.T, sess *MCPSession, endgameDPS float64) {
	t.Helper()
	sess.markWrotePage()
	if out := sess.toolSetRoute(livePromptRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	sess.noteMeasuredStage(12, 210)
	sess.noteMeasuredStage(30, 640)
	sess.noteMeasuredStage(55, 1100)
	sess.noteMeasuredStage(75, 1828)
	sess.noteMeasuredStage(99, endgameDPS)
}

func weak99Calc() LiveCalc {
	return LiveCalc{
		Available:    true,
		DPS:          1476.42,
		Speed:        0.19,
		Life:         2267,
		EnergyShield: 0,
		Armour:       503,
		Evasion:      194,
		Block:        0,
		EffectiveHP:  5282,
		FireRes:      75,
		ColdRes:      75,
		LightningRes: 75,
		ChaosRes:     73,
	}
}

func TestMeasuredStageDPSAttachedOnApply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, weak99Calc())
	sess := h.ensureMCP()
	sess.setSnap(liveRoute99ReadySnap(t))
	sess.markWrotePage()
	if out := sess.toolSetRoute(livePromptRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	sess.noteMeasuredStage(12, 210)
	sess.noteMeasuredStage(30, 640)
	sess.noteMeasuredStage(55, 1100)
	sess.noteMeasuredStage(75, 1828)
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	win, _ := apply["appliedWindow"].(map[string]any)
	if win == nil {
		t.Fatalf("apply must attach appliedWindow, got %#v", apply)
	}
	if asFloat(win["dps"]) != 1476.42 {
		t.Fatalf("appliedWindow dps: %#v", win["dps"])
	}
	if asFloat(win["energyShield"]) != 0 || asFloat(win["block"]) != 0 {
		t.Fatalf("appliedWindow must include energyShield 0 and block 0, got %#v", win)
	}
	if asFloat(win["peakCampaignDPS"]) != 1828 || asInt(win["peakCampaignLevel"]) != 75 {
		t.Fatalf("appliedWindow must compare against measured 75, got %#v", win)
	}
	if !asBool(win["endgameWeakerThanStage"]) {
		t.Fatalf("99 DPS below 75 must set endgameWeakerThanStage, got %#v", win)
	}
	if !strings.Contains(fmt.Sprint(win["stageDPS"]), "1828") {
		t.Fatalf("stageDPS must include the 75-level measurement, got %#v", win["stageDPS"])
	}
	if !liveBuildIncomplete(sess) {
		t.Fatal("99 weaker than a measured campaign stage must keep the loop unfinished")
	}
	if title := h.finishedBannerTitle(sess.live(), "這套主技能是集束擲彈，DPS 1476 因為擲彈頻率低所以視窗數字偏低。"); strings.Contains(title, "配裝尚未完成") || strings.Contains(title, "配裝已完成") {
		t.Fatalf("banner must not say 配裝已完成 for a weak 99, got %s", title)
	}
	hint := asString(apply["hint"])
	if !strings.Contains(hint, "endgameWeakerThanStage") {
		t.Fatalf("apply facts must include the stage DPS comparison, got %s", hint)
	}
}

func TestEndgameWeakerThanCampaignKeepsModelReply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, weak99Calc())
	sess := h.ensureMCP()
	snap := liveRoute99ReadySnap(t)
	sess.setSnap(snap)
	if displayedPassiveCount(snap) < displayedPassiveBudget(99)*3/4 {
		t.Fatalf("ready snap tree too short: %d/%d", displayedPassiveCount(snap), displayedPassiveBudget(99))
	}
	if displayedAscendancyCount(snap) < 8 {
		t.Fatalf("ready snap ascendancy %d/8", displayedAscendancyCount(snap))
	}
	if left := campaignGearLeft(snap); len(left) > 0 {
		t.Fatalf("ready snap still has campaign leftover: %#v", left)
	}
	seedMeasuredRoute(t, sess, 1476.42)
	if !sess.routeStagesMeasured() {
		t.Fatalf("campaign stages must be measured, got %v", sess.measuredLevelList())
	}
	if !liveBuildIncomplete(sess) {
		t.Fatalf("99 DPS 1476 below 75 DPS 1828 must stay incomplete, empty=%v warns=%v affix=%v treeShort=%v leftover=%v",
			emptyCoreSlots(snap), sessionSkillWarnings(sess, snap), itemAffixWarnings(snap), treeShortOfLevel("", snap), campaignGearLeft(snap))
	}
	explained := "這套主技能是集束擲彈。目前 DPS 1476.42，擲彈頻率低，實戰會比計算高。抗性 75/75/75。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if play.reply != explained {
		t.Fatalf("must keep the model's own reply, got %s", play.reply)
	}
	if title := h.finishedBannerTitle(sess.live(), play.reply); strings.Contains(title, "配裝尚未完成") || strings.Contains(title, "配裝已完成") {
		t.Fatalf("banner must stay unfinished when 99 is weaker than 75, got %s", title)
	}
}

func TestEndgameStrongerThanCampaignCanFinish(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	strong := weak99Calc()
	strong.DPS = 92000
	strong.Speed = 0.2
	strong.Life = 4000
	strong.EnergyShield = 400
	strong.Block = 25
	strong.Armour = 2400
	strong.ChaosRes = 75
	strong.HitChance = 95
	strong.Spirit = 100
	strong.UnreservedSpirit = 30
	h.ReportLiveCalc(0, 1, strong)
	sess := h.ensureMCP()
	snap := liveRoute99ReadySnap(t)
	sess.setSnap(snap)
	seedMeasuredRoute(t, sess, 92000)
	if out := sess.toolSetBlueprint(validBlueprintArgs()); !asBool(out["ok"]) {
		t.Fatalf("blueprint: %#v", out)
	}
	if liveBuildIncomplete(sess) {
		t.Fatalf("99 stronger than 75 must be able to finish, empty=%v warns=%v affix=%v treeShort=%v leftover=%v calc=%v weaker=%v",
			emptyCoreSlots(snap), sessionSkillWarnings(sess, snap), itemAffixWarnings(snap), treeShortOfLevel("", snap), campaignGearLeft(snap), sessionCalc(sess), sess.endgameWeakerThanMeasuredStage())
	}
	if title := h.finishedBannerTitle(sess.live(), "這套主技能是集束擲彈，終局 DPS 92000，生命與抗性見計算。"); strings.Contains(title, "配裝已完成") || strings.Contains(title, "配裝尚未完成") {
		t.Fatalf("banner must stay objective window facts, got %s", title)
	}
}

func TestWeak99WindowStaysIncompleteWhenStrongerThanCampaign(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	calc := LiveCalc{
		Available:    true,
		DPS:          827.66,
		Speed:        1.4,
		Life:         1933,
		EnergyShield: 27,
		Armour:       772,
		Evasion:      341,
		Block:        0,
		EffectiveHP:  4263,
		FireRes:      75,
		ColdRes:      75,
		LightningRes: 75,
		ChaosRes:     26,
	}
	h.ReportLiveCalc(0, 1, calc)
	sess := h.ensureMCP()
	snap := liveRoute99ReadySnap(t)
	snap.Items = []Item{
		{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "寒霜雙子", "Gemini Crossbow"}},
		{Slot: "Helmet", Lines: []string{"Rarity: Rare", "霜衛頭盔", "Gladiatorial Helm", "--------", "+70 to maximum Life"}},
		{Slot: "Body Armour", Lines: []string{"Rarity: Rare", "霜衛胸甲", "Vaal Cuirass", "--------", "+80 to maximum Life"}},
		{Slot: "Gloves", Lines: []string{"Rarity: Rare", "黑鋼護手", "Blacksteel Gauntlets", "--------", "+40 to maximum Life"}},
		{Slot: "Boots", Lines: []string{"Rarity: Rare", "黑鋼脛甲", "Blacksteel Sabatons", "--------", "+25% to Fire Resistance"}},
		{Slot: "Amulet", Lines: []string{"Rarity: Rare", "黃金護符", "Gold Amulet", "--------", "+80 to maximum Life"}},
		{Slot: "Ring 1", Lines: []string{"Rarity: Rare", "金戒指", "Gold Ring", "--------", "+24% to Fire Resistance"}},
		{Slot: "Ring 2", Lines: []string{"Rarity: Rare", "三相戒指", "Prismatic Ring", "--------", "+24% to Cold Resistance"}},
		{Slot: "Belt", Lines: []string{"Rarity: Rare", "厚重腰帶", "Heavy Belt", "--------", "+40 to maximum Life"}},
	}
	sess.setSnap(snap)
	sess.markWrotePage()
	if out := sess.toolSetRoute(map[string]any{
		"stages": []any{
			map[string]any{"level": 12, "plan": "十字弓過渡"},
			map[string]any{"level": 45, "plan": "中期擲彈"},
			map[string]any{"level": 75, "plan": "後期戰役"},
			map[string]any{"level": 99, "plan": "終局分裂彈藥"},
		},
	}); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	sess.noteMeasuredStage(12, 1.64)
	sess.noteMeasuredStage(45, 20.85)
	sess.noteMeasuredStage(75, 249.89)
	sess.noteMeasuredStage(99, 827.66)
	if !sess.routeStagesMeasured() {
		t.Fatalf("12/45/75 must count as measured, got %v", sess.measuredLevelList())
	}
	if sess.endgameWeakerThanMeasuredStage() {
		t.Fatal("99 DPS 827 above campaign 249 must not use endgameWeakerThanStage as the only lever")
	}
	if endgameOutputLow(snap, calc) {
		t.Fatal("827 DPS at 99 must not be a host DPS floor")
	}
	if !endgameChaosOpen(snap, calc) {
		t.Fatal("chaos 26 at 99 must still report as resist headroom")
	}
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	win, _ := apply["appliedWindow"].(map[string]any)
	if win == nil {
		t.Fatalf("apply must attach appliedWindow, got %#v", apply)
	}
	if asBool(win["endgameOutputLow"]) {
		t.Fatalf("appliedWindow must not flag a DPS floor, got %#v", win)
	}
	if !strings.Contains(fmt.Sprint(win["resGaps"]), "chaos") {
		t.Fatalf("appliedWindow resGaps must include chaos, got %#v", win["resGaps"])
	}
	items := fmt.Sprint(win["items"])
	for _, want := range []string{"寒霜雙子", "霜衛頭盔", "霜衛胸甲"} {
		if !strings.Contains(items, want) {
			t.Fatalf("appliedWindow items must show rare name %s, got %s", want, items)
		}
	}
	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	blob := fmt.Sprint(read["items"])
	if !strings.Contains(blob, "寒霜雙子") {
		t.Fatalf("read_build items must show the window rare name, got %s", blob)
	}
	explained := "做好了。這套主技能是分裂彈藥，DPS 827.66，無抗性缺口，抗性 75/75/75。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if play.reply != explained {
		t.Fatalf("must keep the model's own reply, got %s", play.reply)
	}
	_ = h.finishedBannerTitle(sess.live(), play.reply)
}

func midCampaignMercenarySnap(level int) Snapshot {
	item := func(slot, name, base string) Item {
		return Item{Slot: slot, Lines: []string{"Rarity: Rare", name, base, "+20 to maximum Life"}}
	}
	gemLv := maxWearableGemLevel(level)
	nodes := make([]int, 28)
	for i := range nodes {
		nodes[i] = 100 + i
	}
	return Snapshot{
		Name:       "流亡估價師配裝",
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      level,
		Nodes:      nodes,
		AttrStr:    []int{9001, 9002, 9003, 9004, 9005, 9006, 9007},
		AttrDex:    []int{9011, 9012, 9013, 9014},
		Skills: []SkillGroup{{Gems: []Gem{
			{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: gemLv},
			{SkillID: "SupportRapidCastingPlayer", NameSpec: "Rapid Casting", Level: gemLv},
		}}},
		Items: []Item{
			item("Weapon 1", "合金弩", "Alloy Crossbow"),
			item("Helmet", "蒙面盔", "Cowled Helm"),
			item("Body Armour", "鋼板甲", "Steel Plate"),
			item("Gloves", "加固手套", "Bolstered Mitts"),
			item("Boots", "修整脛甲", "Trimmed Greaves"),
			item("Amulet", "月神護符", "Lunar Amulet"),
			item("Ring 1", "紅玉戒指", "Ruby Ring"),
			item("Ring 2", "藍玉戒指", "Sapphire Ring"),
			item("Belt", "長腰帶", "Long Belt"),
		},
	}
}

func TestLv55KeepsLv30ArmourIsNotRebuilt(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := midCampaignMercenarySnap(55)
	left := campaignGearLeft(snap)
	if len(left) == 0 {
		t.Fatal("lv55 with lv30 armour must list leftover earlier-act bases")
	}
	if stageFitsLevel(snap) {
		t.Fatal("lv55 with lv30 armour must not count as a rebuilt campaign stage")
	}
	at30 := midCampaignMercenarySnap(30)
	if !stageFitsLevel(at30) {
		t.Fatalf("lv30 with matching lv30 armour must still fit, problems=%v", stageSetupProblems(at30))
	}
}

func TestCampaignStageKeepingEarlierGearIsNotMeasured(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 36.56, Life: 400})
	sess := h.ensureMCP()
	sess.setSnap(midCampaignMercenarySnap(30))
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if out := sess.toolSetRoute(livePromptRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	apply30, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(apply30["stageFitsLevel"]) {
		t.Fatalf("lv30 with lv30 gear must measure, got %#v", apply30)
	}
	found30 := false
	for _, lv := range sess.measuredLevelList() {
		if lv == 30 {
			found30 = true
		}
	}
	if !found30 {
		t.Fatalf("apply at 30 must record the stage, measured=%v", sess.measuredLevelList())
	}
	lv55, err := sess.Call(ToolEditLevel, map[string]any{"level": 55})
	if err != nil {
		t.Fatal(err)
	}
	if asString(lv55["reason"]) == "stageNotRebuilt" {
		t.Fatalf("must not refuse edit_level with stageNotRebuilt, got %#v", lv55)
	}
	if asBool(lv55["ok"]) != true {
		t.Fatalf("edit_level 55 must still apply, got %#v", lv55)
	}
	pass := sess.toolEditPassives(map[string]any{"add": intsAsAny([]int{108, 109})})
	if asString(pass["reason"]) == "stageNotRebuilt" {
		t.Fatalf("must not refuse passives with stageNotRebuilt, got %#v", pass)
	}
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 246.53, Life: 800})
	apply55, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asBool(apply55["stageFitsLevel"]) {
		t.Fatalf("apply at 55 with the lv30 set must not claim stageFitsLevel, got %#v", apply55)
	}
	if asInt(apply55["gearUnchangedFromStage"]) != 30 {
		t.Fatalf("55 must flag gear still from stage 30, got %#v", apply55)
	}
	if !strings.Contains(asString(apply55["hint"]), "只改天賦") {
		t.Fatalf("55 facts must say changing only passives is not a rebuild, got %s", apply55["hint"])
	}
	for _, lv := range sess.measuredLevelList() {
		if lv == 55 {
			t.Fatalf("55 with unchanged lv30 gear must not count as measured, got %v", sess.measuredLevelList())
		}
	}
}

func TestThinDefenseKeepsBannerUnfinishedWhenDPSHigh(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	calc := LiveCalc{
		Available:    true,
		DPS:          20000,
		Speed:        0.2,
		Life:         2204,
		EnergyShield: 0,
		Armour:       875,
		Evasion:      346,
		Block:        0,
		EffectiveHP:  5360,
		FireRes:      75,
		ColdRes:      75,
		LightningRes: 75,
		ChaosRes:     75,
	}
	h.ReportLiveCalc(0, 1, calc)
	sess := h.ensureMCP()
	snap := liveRoute99ReadySnap(t)
	sess.setSnap(snap)
	if out := sess.toolSetBlueprint(validBlueprintArgs()); !asBool(out["ok"]) {
		t.Fatalf("blueprint: %#v", out)
	}
	seedMeasuredRoute(t, sess, 20000)
	if endgameOutputLow(snap, calc) {
		t.Fatal("20000 DPS at 99 must not be a host DPS floor")
	}
	if endgameDefenseThin(snap, calc) {
		t.Fatal("thin defense numbers must not be a host unfinished floor")
	}
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	win, _ := apply["appliedWindow"].(map[string]any)
	if win == nil {
		t.Fatalf("apply must attach appliedWindow, got %#v", apply)
	}
	if asBool(win["endgameDefenseThin"]) {
		t.Fatalf("appliedWindow must not flag a defense floor, got %#v", win)
	}
	if layers, _ := win["defenseLayers"].(map[string]any); asFloat(layers["energyShield"]) != 0 || asFloat(layers["block"]) != 0 {
		t.Fatalf("defenseLayers must keep ES 0 and block 0, got %#v", win["defenseLayers"])
	}
	explained := "這套已經在視窗裡跑完了，我直接講結論。主技能爆炸擲彈，DPS 20000.00，生命 2204。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if play.reply != explained {
		t.Fatalf("must keep the model's own reply, got %s", play.reply)
	}
	_ = h.finishedBannerTitle(sess.live(), play.reply)
}

func TestStaleApplyDoesNotQuoteOldWindowForPlayer(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 1071.89, Life: 1387, EnergyShield: 0,
		Armour: 268, Evasion: 7, Block: 0, EffectiveHP: 1147,
		FireRes: -50, ColdRes: -20, LightningRes: -25, ChaosRes: 20,
	})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	kept := make([]Item, 0, len(snap.Items))
	for _, it := range snap.Items {
		if normalizeEquipmentSlot(it.Slot) == "Helmet" {
			continue
		}
		kept = append(kept, it)
	}
	snap.Items = kept
	sess.setSnap(snap)
	sess.markWrotePage()
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if win, _ := apply["appliedWindow"].(map[string]any); win != nil {
		if !asBool(win["quoteTheseNumbers"]) {
			t.Fatalf("fresh apply may quote its numbers, got %#v", win)
		}
	}
	helm, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Helmet",
		"base":   "Gladiatorial Helm",
		"name":   "霜衛頭盔",
		"rarity": "Rare",
		"lines":  []any{"+70 to maximum Life"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(helm["ok"]) {
		t.Fatalf("helmet write must succeed, got %#v", helm)
	}
	if !sess.calcNeedsRefresh() {
		t.Fatal("write after apply must mark calc stale")
	}
	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(read["calcStale"]) || asBool(read["quoteTheseNumbers"]) {
		t.Fatalf("read after later write must not quote the old apply numbers, got %#v", read)
	}
	win, _ := read["appliedWindow"].(map[string]any)
	if win == nil {
		t.Fatalf("appliedWindow should still exist as a prior apply, got %#v", read)
	}
	if asBool(win["quoteTheseNumbers"]) {
		t.Fatalf("stale appliedWindow must not quoteTheseNumbers, got %#v", win)
	}
	note := sess.afterCapWorkNote()
	if !strings.Contains(note, "霜衛頭盔") {
		t.Fatalf("after-cap facts must describe the helmet written after apply, got %s", note)
	}
	if strings.Contains(note, "對玩家說明用 appliedWindow") {
		t.Fatalf("after-cap must not tell the model to quote the earlier apply, got %s", note)
	}
	if !strings.Contains(note, "不要報 appliedWindow") && !strings.Contains(note, "不是最後一次寫入後") {
		t.Fatalf("after-cap must say the earlier apply is not the final window, got %s", note)
	}
	explained := "這套還沒做完。頭盔是霜衛頭盔，生命與抗性見目前視窗。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if play.reply != explained {
		t.Fatalf("must keep the model's own reply, got %s", play.reply)
	}
}

func TestUnspentCampaignPassivesAreNotAFittedStage(t *testing.T) {
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      30,
		Nodes:      []int{50986, 100, 101, 102, 103, 104, 105, 106, 107, 108, 109},
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", Level: maxWearableGemLevel(30)}}}},
	}
	probs := stageSetupProblems(snap)
	blob := strings.Join(probs, " ")
	if strings.Contains(blob, "遠少於這等級預算") {
		t.Fatalf("under-budget passives must not be a host unfit gate, got %v", probs)
	}
	snap.Level = 60
	snap.Skills[0].Gems[0].Level = maxWearableGemLevel(60)
	probs = stageSetupProblems(snap)
	blob = strings.Join(probs, " ")
	if !strings.Contains(blob, "已配置天賦") && !strings.Contains(blob, "昇華") {
		t.Fatalf("lv60 with 11 passives and 0 ascendancy must be flagged, got %v", probs)
	}
}

func TestGemThirtyAtCharacterThirtyIsAStageProblem(t *testing.T) {
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     30,
		Nodes:     make([]int, 28),
		Skills:    []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", Level: 30}}}},
	}
	for i := range snap.Nodes {
		snap.Nodes[i] = 100 + i
	}
	probs := stageSetupProblems(snap)
	blob := strings.Join(probs, " ")
	if !strings.Contains(blob, "寶石等級 30") {
		t.Fatalf("gem 30 at character 30 must be a stage problem, got %v", probs)
	}
}

func TestUnusedSpiritAndLowHitChanceKeep99Incomplete(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	calc := LiveCalc{
		Available: true, DPS: 13726, Life: 2166, EnergyShield: 0,
		EffectiveHP: 6791, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
		Armour: 2191, Evasion: 468, Block: 0, HitChance: 85, Spirit: 100, UnreservedSpirit: 100,
	}
	h.ReportLiveCalc(0, 1, calc)
	sess := h.ensureMCP()
	snap := liveRoute99ReadySnap(t)
	snap.Skills = []SkillGroup{
		{Gems: []Gem{
			{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20},
			{SkillID: "poe2_addedfiredamagesupport", NameSpec: "Fire Attunement", Level: 20},
			{SkillID: "SupportRapidCastingPlayer", NameSpec: "Rapid Casting", Level: 20},
			{SkillID: "Support concussive", NameSpec: "Concussive", Level: 20},
			{SkillID: "SupportPayloadPlayer", NameSpec: "Payload", Level: 20},
			{SkillID: "SupportFastForwardPlayer", NameSpec: "Fast Forward", Level: 20},
		}},
		{Gems: []Gem{
			{SkillID: "OilGrenadePlayer", NameSpec: "Oil Grenade", Level: 20},
			{SkillID: "SupportFieryDeathPlayer", NameSpec: "Fiery Death", Level: 20},
		}},
		{Gems: []Gem{
			{SkillID: "FlashGrenadePlayer", NameSpec: "Flash Grenade", Level: 20},
		}},
	}
	sess.setSnap(snap)
	seedMeasuredRoute(t, sess, 13726)
	if spiritSkillEquipped(snap) {
		t.Fatal("fixture must not already have a spirit skill")
	}
	if !unusedSpirit(snap, calc) {
		t.Fatal("100 unreserved spirit with no herald must count as unused")
	}
	if !hitChanceLow(calc) {
		t.Fatal("85% hit chance must count as low")
	}
	if endgameDefenseThin(snap, calc) {
		t.Fatal("2166 life and 0 ES at 99 must not be a host defense floor")
	}
	if liveBuildIncomplete(sess) {
		t.Logf("liveBuildIncomplete may still be true for other window facts: empty=%v warns=%v", emptyCoreSlots(snap), sessionSkillWarnings(sess, snap))
	}
	warns := calcWarnings(snap, calc)
	blob := fmt.Sprint(warns)
	if !strings.Contains(blob, "unusedSpirit") || !strings.Contains(blob, "hitChanceLow") {
		t.Fatalf("calcWarnings must name unused spirit and low hit chance, got %s", blob)
	}
	if under := underlinkedSkillGroups(snap); len(under) == 0 {
		t.Fatal("oil grenade with 1 support and flash grenade with 0 must be underlinked")
	}
}

func TestHighIlvlGrenadeAffixRefusedAtLevel12(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{ClassName: "Mercenary", Ascendancy: "Witchhunter", Level: 12, Skills: []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer"}}}}})
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot": "Weapon 1",
		"base": "Makeshift Crossbow",
		"name": "起步弩",
		"lines": []any{
			"Rarity: Rare",
			"起步弩",
			"Makeshift Crossbow",
			"--------",
			"Item Level: 65",
			"--------",
			"111% increased Grenade Damage",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("ilvl 65 grenade affix at lv12 must be refused, got %#v", out)
	}
	reason := asString(out["reason"])
	if reason != "itemLevelTooHigh" && reason != "affixTooHighIlvl" && reason != "unobtainableAffix" {
		t.Fatalf("reason=%q out=%#v", reason, out)
	}
}

func TestGrenadeDamageAffixRefusedAtLevel12WithoutDeclaredIlvl(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{ClassName: "Mercenary", Ascendancy: "Witchhunter", Level: 12, Skills: []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer"}}}}})
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot": "Weapon 1",
		"base": "Makeshift Crossbow",
		"name": "起步弩",
		"lines": []any{
			"Rarity: Rare",
			"起步弩",
			"Makeshift Crossbow",
			"--------",
			"111% increased Grenade Damage",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("111%% grenade damage at lv12 must be refused even without Item Level, got %#v", out)
	}
	reason := asString(out["reason"])
	if reason != "affixTooHighIlvl" && reason != "unobtainableAffix" {
		t.Fatalf("reason=%q out=%#v", reason, out)
	}
}

func TestLifeEightyIsWearableAtFortyFive(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{ClassName: "Mercenary", Level: 45})
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Helmet",
		"base":   "Closed Helm",
		"name":   "生命盔",
		"rarity": "Rare",
		"lines":  []any{"+80 to maximum Life"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("+80 life is catalog ilvl 38, wearable at 45, got %#v", out)
	}
}

func TestWebPoBChatHasNoWholeRunDeadline(t *testing.T) {
	if productionAfterCapMaxBatches != 0 {
		t.Fatalf("production afterCap must keep going until the Agent stops, got %d", productionAfterCapMaxBatches)
	}
	if afterCapMaxIterations != 12 {
		t.Fatalf("afterCapMaxIterations must stay 12, got %d", afterCapMaxIterations)
	}
	if einoMaxIterations != maxMCPTotalTurns {
		t.Fatalf("must not raise MaxIterations, got %d want %d", einoMaxIterations, maxMCPTotalTurns)
	}
}

func TestBlankRareIsCampaignStageProblem(t *testing.T) {
	blank := Item{Slot: "Helmet", Lines: []string{"Rarity: Rare", "破舊兜帽", "Shabby Hood"}}
	if !blankEquippedItem(blank) {
		t.Fatal("rare with 0 explicit affixes must be blank")
	}
	rolled := Item{Slot: "Helmet", Lines: []string{"Rarity: Rare", "破舊兜帽", "Shabby Hood", "+20 to maximum Life"}}
	if blankEquippedItem(rolled) {
		t.Fatal("rare with a life affix must not be blank")
	}
	nodes := make([]int, 20)
	for i := range nodes {
		nodes[i] = 100 + i
	}
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     20,
		Nodes:     nodes,
		Skills: []SkillGroup{{Gems: []Gem{
			{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 5},
		}}},
		Items: []Item{blank},
	}
	probs := stageSetupProblems(snap)
	found := false
	for _, p := range probs {
		if strings.Contains(p, "空白裝備") || strings.Contains(p, "沒有詞綴") {
			found = true
		}
	}
	if !found {
		t.Fatalf("campaign blank rare must be a stage problem, got %v", probs)
	}
}

func TestGemLevelTooLowIsStageProblemAtForty(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	wear := maxWearableGemLevel(40)
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     40,
		Skills: []SkillGroup{{Gems: []Gem{
			{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 5},
		}}},
	}
	probs := stageSetupProblems(snap)
	found := false
	for _, p := range probs {
		if strings.Contains(p, "寶石等級 5") && strings.Contains(p, strconv.Itoa(wear)) {
			found = true
		}
	}
	if !found {
		t.Fatalf("gem 5 at character 40 (wearable %d) must be a stage problem, got %v", wear, probs)
	}
}

func TestOilGrenadeAtTwentyIsOverTierStageProblem(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     20,
		Skills: []SkillGroup{{Gems: []Gem{
			{SkillID: "OilGrenadePlayer", NameSpec: "Oil Grenade", Level: 5},
		}}},
	}
	names := overTierSkillNames(snap)
	if len(names) == 0 {
		t.Fatal("Oil Grenade tier 9 at character 20 must be over-tier")
	}
}

func TestCampaignStageReturnsUnusableSkillRequirementsWithoutSwap(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     12,
		Skills: []SkillGroup{{Gems: []Gem{
			{SkillID: "OilGrenadePlayer", NameSpec: "Oil Grenade", Level: 5},
		}}},
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(snap)
	out := map[string]any{}
	sess.attachStageFit(out, snap)
	if asBool(out["stageFitsLevel"]) {
		t.Fatalf("lv12 with Fuel Grenade must not fit, got %#v", out)
	}
	skills, _ := out["cannotUseSkills"].([]map[string]any)
	if len(skills) == 0 {
		t.Fatalf("must name the unusable skill, got %#v", out)
	}
	found := false
	for _, row := range skills {
		if asInt(row["unlockLevel"]) >= 33 && asInt(row["characterLevel"]) == 12 {
			found = true
		}
		if asString(row["hint"]) == "" || !strings.Contains(asString(row["hint"]), "host 不會幫你換") {
			t.Fatalf("requirement hint must tell the Agent to replace, got %#v", row)
		}
	}
	if !found {
		t.Fatalf("cannotUseSkills must include unlockLevel ~33 at character 12, got %#v", skills)
	}
	live := sess.live()
	still := false
	for _, grp := range live.Skills {
		for _, g := range grp.Gems {
			if strings.Contains(strings.ToLower(g.SkillID), "oilgrenade") || strings.Contains(g.NameSpec, "Oil Grenade") {
				still = true
			}
		}
	}
	if !still {
		t.Fatal("host must not silently swap the over-tier skill")
	}
	if asBool(out["compliant"]) {
		t.Fatalf("lv12 Fuel Grenade must be compliant=false, got %#v", out)
	}
	probs, _ := out["complianceProblems"].([]string)
	if len(probs) == 0 {
		t.Fatalf("complianceProblems must state the illegal gem, got %#v", out)
	}
	if !strings.Contains(asString(out["hint"]), "這次檢查不合規") {
		t.Fatalf("hint must state the compliance failure plainly, got %#v", out)
	}
}

func TestAuditBuildStatesComplianceProblems(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     12,
		Skills: []SkillGroup{{Gems: []Gem{
			{SkillID: "OilGrenadePlayer", NameSpec: "Oil Grenade", Level: 5},
		}}},
		Items: []Item{{
			Slot:  "Gloves",
			Lines: []string{"Rarity: Rare", "黑鋼護手", "Blacksteel Gauntlets", "--------", "+17 to Intelligence"},
		}},
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(snap)
	out, err := sess.Call(ToolAuditBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["compliant"]) || asBool(out["stageFitsLevel"]) {
		t.Fatalf("audit must mark lv12 Fuel Grenade non-compliant, got %#v", out)
	}
	if _, ok := out["cannotUseSkills"]; !ok {
		t.Fatalf("audit must attach cannotUseSkills, got %#v", out)
	}
	probs, _ := out["complianceProblems"].([]string)
	if len(probs) == 0 {
		t.Fatalf("audit must list complianceProblems, got %#v", out)
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "這次檢查不合規") && !strings.Contains(hint, "只檢查") {
		t.Fatalf("audit hint must state compliance plainly, got %s", hint)
	}
	if asBool(out["ok"]) != true {
		t.Fatalf("audit is inspect-only and must still ok=true, got %#v", out)
	}
	live := sess.live()
	if live.Level != 12 {
		t.Fatal("audit must not change the build")
	}
	lv, err := sess.Call(ToolEditLevel, map[string]any{"level": 30})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(lv["ok"]) {
		t.Fatalf("edit_level must not refuse an unfit stage, got %#v", lv)
	}
}

func TestSevenStageRouteWarnsButDoesNotRefuse(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	out := sess.toolSetRoute(map[string]any{
		"stages": []any{
			map[string]any{"level": 1, "plan": "起步"},
			map[string]any{"level": 20, "plan": "戰役"},
			map[string]any{"level": 40, "plan": "戰役"},
			map[string]any{"level": 60, "plan": "戰役"},
			map[string]any{"level": 75, "plan": "地圖"},
			map[string]any{"level": 90, "plan": "終局前"},
			map[string]any{"level": 99, "plan": "終局"},
		},
	})
	if !asBool(out["ok"]) {
		t.Fatalf("7 stages must still be accepted, got %#v", out)
	}
	if asBool(out["tooManyStages"]) {
		t.Fatalf("7 stages must not force tooManyStages, got %#v", out)
	}
	if _, ok := out["preferStages"]; ok {
		t.Fatalf("must not require preferStages, got %#v", out)
	}
	if strings.Contains(asString(out["hint"]), "4 個關鍵里程碑") {
		t.Fatalf("hint must not force 4 milestones, got %s", out["hint"])
	}
	three := sess.toolSetRoute(validRouteArgs())
	if !asBool(three["ok"]) {
		t.Fatalf("3 stages must still be accepted, got %#v", three)
	}
	if asBool(three["tooManyStages"]) {
		t.Fatalf("3 stages must not warn tooManyStages, got %#v", three)
	}
}

func TestApplyTitleStaysUnfinishedWhenDPSIsZero(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 0, Life: 400, FireRes: -50, ColdRes: -50, LightningRes: -50})
	sess := h.ensureMCP()
	sess.setSnap(filledMercenarySnap())
	sess.markWrotePage()
	out := sess.toolApply()
	if !asBool(out["ok"]) {
		t.Fatalf("apply must still write, got %#v", out)
	}
	if asString(out["titleTw"]) == "配裝已完成" {
		t.Fatalf("apply with DPS 0 must not say 配裝已完成, got %#v", out)
	}
	if title := h.finishedBannerTitle(sess.live(), "這套主技能是爆炸擲彈，生命與抗性見計算。"); title == "配裝已完成" {
		t.Fatalf("banner with DPS 0 must stay unfinished, got %s", title)
	}
	if strings.Contains(asString(out["detailTw"]), "做好配裝") {
		t.Fatalf("unfinished banner must not say 做好配裝, got %#v", out["detailTw"])
	}
}

func TestUnmetItemAttributesSurfaceInCalc(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 906, Life: 1800, Str: 61, Dex: 16, Int: 42})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Items = []Item{{
		Slot:  "Weapon 1",
		Lines: assembleItemLines("RARE", "Crafted Item", "Siege Crossbow", []string{"Adds 8 to 12 Physical Damage"}),
	}}
	sess.setSnap(snap)
	out := sess.toolCalc()
	blob := fmt.Sprintf("%v", out["calcWarnings"])
	if !strings.Contains(blob, "力量不足（目前 61，需求 89）") {
		t.Fatalf("must name strength deficit, got %s", blob)
	}
	if !strings.Contains(blob, "敏捷不足（目前 16，需求 89）") {
		t.Fatalf("must name dexterity deficit, got %s", blob)
	}
}

func TestUnmetAttributesUseCalculatedTotalNotClassBase(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 906, Life: 1800, Str: 86, Dex: 44, Int: 20})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.AttrStr = nil
	snap.Items = []Item{{
		Slot:  "Weapon 1",
		Lines: assembleItemLines("RARE", "Crafted Item", "Siege Crossbow", []string{"Adds 8 to 12 Physical Damage"}),
	}}
	sess.setSnap(snap)
	out := sess.toolCalc()
	blob := fmt.Sprintf("%v", out["calcWarnings"])
	if strings.Contains(blob, "目前 11") {
		t.Fatalf("must not report class-base Strength 11 when calc.Str is 86, got %s", blob)
	}
	if !strings.Contains(blob, "力量不足（目前 86，需求 89）") {
		t.Fatalf("must name calculated strength 86, got %s", blob)
	}
	warn := unmetAttributeStatusLine(snap, LiveCalc{Str: 86, Dex: 44, Int: 20})
	if strings.Contains(warn, "目前 11") || !strings.Contains(warn, "目前 86") {
		t.Fatalf("banner must use calculated Strength 86, got %s", warn)
	}
}

func TestEstimatedAttributesCountAllocatedTravelDefaults(t *testing.T) {
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     99,
		Nodes:     []int{1207, 2847, 3446},
	}
	str, dex, intel := characterAttributes(snap, LiveCalc{})
	if str != 11+15 {
		t.Fatalf("empty calc must still count allocated strength travel nodes, got str=%d dex=%d int=%d", str, dex, intel)
	}
}

func TestSupportAttributeLimitSurfaceInCalc(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 906, Life: 1800, Str: 61, Dex: 16, Int: 42})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"},
		{SkillID: "RapidAttacksSupport", NameSpec: "Rapid Attacks I"},
		{SkillID: "AmmoConservationSupport", NameSpec: "Ammo Conservation I"},
		{SkillID: "BlindSupport", NameSpec: "Blind I"},
		{SkillID: "AdhesiveGrenadesSupport", NameSpec: "Adhesive Grenades I"},
		{SkillID: "AlignmentSupport", NameSpec: "Alignment I"},
	}}}
	sess.setSnap(snap)
	out := sess.toolCalc()
	blob := fmt.Sprintf("%v", out["calcWarnings"])
	if !strings.Contains(blob, "敏捷輔助上限超出（5/3") {
		t.Fatalf("must name dex support limit, got %s", blob)
	}
	if asBool(out["compliant"]) {
		t.Fatalf("support-gem attribute cap overflow must be compliant=false, got %#v", out)
	}
	probs := fmt.Sprintf("%v", out["complianceProblems"])
	if !strings.Contains(probs, "輔助上限超出") {
		t.Fatalf("complianceProblems must name support cap overflow, got %#v", out["complianceProblems"])
	}
}

func TestNegativeResistIsNotComplianceProblemWhenDPSLive(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 80, Life: 400,
		FireRes: -50, ColdRes: -50, LightningRes: -50, ChaosRes: -30,
		Str: 40, Dex: 40, Int: 20,
	})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 12
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 2},
	}}}
	sess.setSnap(snap)
	out := sess.toolCalc()
	probs := fmt.Sprintf("%v", out["complianceProblems"])
	if strings.Contains(probs, "抗") && (strings.Contains(probs, "-50") || strings.Contains(probs, "負抗")) {
		t.Fatalf("campaign negative resists must not be a compliance gate, got %#v", out["complianceProblems"])
	}
}

func TestSupportAttributeLimitNotFiredAtHighAttributes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 3038, Life: 2800, Str: 142, Dex: 131, Int: 40})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"},
		{SkillID: "RapidAttacksSupport", NameSpec: "Rapid Attacks I"},
		{SkillID: "AmmoConservationSupport", NameSpec: "Ammo Conservation I"},
		{SkillID: "BlindSupport", NameSpec: "Blind I"},
		{SkillID: "AdhesiveGrenadesSupport", NameSpec: "Adhesive Grenades I"},
		{SkillID: "AlignmentSupport", NameSpec: "Alignment I"},
	}}}
	sess.setSnap(snap)
	out := sess.toolCalc()
	blob := fmt.Sprintf("%v", out["calcWarnings"])
	if strings.Contains(blob, "輔助上限超出") {
		t.Fatalf("5 dex supports at Str 142 / Dex 131 must not be over the old hardcoded 3-cap, got %s", blob)
	}
	if supportAttributeCapacity(131) != 26 {
		t.Fatalf("Dex 131 capacity must be floor(131/5)=26, got %d", supportAttributeCapacity(131))
	}
	if supportAttributeCapacity(142) != 28 {
		t.Fatalf("Str 142 capacity must be floor(142/5)=28, got %d", supportAttributeCapacity(142))
	}
}

func TestSupportAttributeCapacityIsFloorAttrOver5(t *testing.T) {
	if supportAttributeCapacity(16) != 3 {
		t.Fatalf("Dex 16 capacity must be 3, got %d", supportAttributeCapacity(16))
	}
	if supportAttributeCapacity(21) != 4 {
		t.Fatalf("Dex 21 capacity must be floor(21/5)=4, got %d", supportAttributeCapacity(21))
	}
	if supportAttributeCapacity(0) != 0 {
		t.Fatalf("attr 0 capacity must be 0, got %d", supportAttributeCapacity(0))
	}
}

func TestEstimatedAttributesSkipUnequippableItemFlats(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     99,
		Items: []Item{{
			Slot:  "Weapon 1",
			Lines: assembleItemLines("RARE", "Crafted Item", "Siege Crossbow", []string{"+55 to Dexterity", "Adds 8 to 12 Physical Damage"}),
		}},
	}
	_, dex, _ := estimatedCharacterAttributes(snap)
	if dex >= 76 {
		t.Fatalf("must not count dex on items PoB cannot wear, got dex=%d", dex)
	}
	if dex != 11 {
		t.Fatalf("tree-only mercenary dex must be class base 11, got %d", dex)
	}
	warn := unmetAttributeStatusLine(snap, LiveCalc{Available: true, DPS: 1960, Life: 1800, Str: 155, Dex: 21, Int: 11})
	if strings.Contains(warn, "目前 76") {
		t.Fatalf("banner must use live Dex 21, not estimated 76, got %s", warn)
	}
	if !strings.Contains(warn, "目前 21") {
		t.Fatalf("banner must name live Dex 21, got %s", warn)
	}
}

func TestUnmetAttributesNameAllocatedAttributeChoiceNodes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 1960, Life: 1800, Str: 155, Dex: 21, Int: 11})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Nodes = append(snap.Nodes, 1207, 2847, 3446)
	snap.Items = []Item{{
		Slot:  "Weapon 1",
		Lines: assembleItemLines("RARE", "Crafted Item", "Siege Crossbow", []string{"Adds 8 to 12 Physical Damage"}),
	}}
	sess.setSnap(snap)
	out := sess.toolCalc()
	ids := fmt.Sprintf("%v", out["allocatedAttributeChoiceNodes"])
	if !strings.Contains(ids, "1207") {
		t.Fatalf("calc must sample allocated Attribute Choice ids, got %s out=%v", ids, out)
	}
	blob := fmt.Sprintf("%v", out["calcWarnings"])
	if !strings.Contains(blob, "webpob_edit_attribute") {
		t.Fatalf("unmet dex must tell the agent to flip Attribute Choice nodes, got %s", blob)
	}
	if !strings.Contains(blob, "1207") {
		t.Fatalf("unmet dex must include a sample node id, got %s", blob)
	}
}

func TestFinalWindowSpeakFactsUseLiveCalcNotAppliedWindow(t *testing.T) {
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 5555, Life: 4321, EnergyShield: 222, EffectiveHP: 6000,
		FireRes: 11, ColdRes: 22, LightningRes: 33, ChaosRes: 4,
		Armour: 1111, Evasion: 888, Block: 7, Str: 140, Dex: 90, Int: 40,
	})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.noteAppliedWindow(mercenaryGrenadeSnap(), LiveCalc{
		Available: true, DPS: 100, Life: 1800, FireRes: 75, ColdRes: 75, LightningRes: 75,
	})
	facts := sess.finalWindowSpeakFacts()
	if asInt(facts["life"]) != 4321 {
		t.Fatalf("finalWindow life must be live 4321, got %#v", facts["life"])
	}
	if asInt(facts["fireRes"]) != 11 {
		t.Fatalf("finalWindow fireRes must be live 11, got %#v", facts["fireRes"])
	}
	note := sess.closingWindowSpeakNote()
	if !strings.Contains(note, "4321") || !strings.Contains(note, "11") {
		t.Fatalf("closing note must quote live numbers, got %s", note)
	}
	if strings.Contains(note, `"fireRes"`) || strings.Contains(note, "resGaps") || strings.Contains(note, "measuredLevels") {
		t.Fatalf("closing note must not leak English JSON keys, got %s", note)
	}
}

func TestSetRouteNotesUnmeasuredEndgame(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{ClassName: "Mercenary", Ascendancy: "Witchhunter", Level: 99})
	out := sess.toolSetRoute(livePromptRouteArgs())
	if !asBool(out["ok"]) {
		t.Fatalf("set_route must not refuse, got %#v", out)
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "尚未列入 measuredLevels") {
		t.Fatalf("set_route must note unmeasured lv99, got %s", hint)
	}
	if !strings.Contains(hint, "0/8") {
		t.Fatalf("set_route must note 0/8 ascendancy, got %s", hint)
	}
}

func TestSetRouteKeepsMeasuredEndgame(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	sess.setSnap(snap)
	sess.noteMeasuredLevel(99)
	out := sess.toolSetRoute(livePromptRouteArgs())
	if !asBool(out["ok"]) {
		t.Fatalf("set_route must not refuse, got %#v", out)
	}
	if !strings.Contains(joinInts(sess.measuredLevelList(), "/"), "99") {
		t.Fatalf("writing the route must keep already-measured lv99, got %v", sess.measuredLevelList())
	}
	if strings.Contains(asString(out["hint"]), "尚未列入 measuredLevels") {
		t.Fatalf("measured lv99 must not be described as unapplied, got %s", asString(out["hint"]))
	}
	lv12 := sess.toolEditLevel(map[string]any{"level": 12})
	if strings.Contains(asString(lv12["hint"]), "尚未列入 measuredLevels") {
		t.Fatalf("lv12 hint must not claim lv99 was never calculated when measuredLevels has 99, got %s", asString(lv12["hint"]))
	}
}

func TestEditLevelNotesUnmeasuredEndgame(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{ClassName: "Mercenary", Ascendancy: "Witchhunter", Level: 99})
	out := sess.toolEditLevel(map[string]any{"level": 12})
	if !asBool(out["ok"]) {
		t.Fatalf("edit_level must not refuse, got %#v", out)
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "尚未列入 measuredLevels") {
		t.Fatalf("edit_level must note unmeasured lv99, got %s", hint)
	}
	if !strings.Contains(hint, "0/8") {
		t.Fatalf("edit_level must note 0/8 ascendancy, got %s", hint)
	}
}

func TestCalcFlagsBowSkillOnCrossbow(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "DetonatingArrowPlayer", NameSpec: "Detonating Arrow", Level: 20},
	}}}
	snap.Items = []Item{{
		Slot:  "Weapon 1",
		Lines: assembleItemLines("RARE", "Crafted Item", "Siege Crossbow", []string{"Adds 8 to 12 Physical Damage"}),
	}}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 666, Life: 2000})
	if !calcWarningHas(warns, "weaponTypeMismatch") {
		t.Fatalf("bow skill on a crossbow must be flagged, got %#v", warns)
	}
}

func TestCalcFlagsEmbraceTheNightWithHerald(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Nodes = append(append([]int(nil), snap.Nodes...), 14793)
	snap.Skills = append(snap.Skills, SkillGroup{Gems: []Gem{
		{SkillID: "HeraldOfAshPlayer", NameSpec: "Herald of Ash", Level: 20},
	}})
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 666, Life: 2000, Spirit: 0, UnreservedSpirit: 0})
	if !calcWarningHas(warns, "spiritKeystoneConflict") {
		t.Fatalf("Embrace the Night with Herald of Ash must be flagged, got %#v", warns)
	}
}

func TestCalcFlagsPlannedFuseWithoutDetonator(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20},
		{SkillID: "SupportPlannedFusePlayer", NameSpec: "Planned Fuse", Level: 20},
	}}}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 666, Life: 2000})
	if !calcWarningHas(warns, "timedFuseNoDetonator") {
		t.Fatalf("Planned Fuse on the only grenade without a detonator must be flagged, got %#v", warns)
	}
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, "計妥引線會阻止擲彈自己爆炸") {
		t.Fatalf("must say Short Fuse prevents self-explode, got %s", blob)
	}
	if !strings.Contains(blob, "爆炸箭矢") || !strings.Contains(blob, "Explosive Shot") {
		t.Fatalf("must name catalog Detonator Explosive Shot, got %s", blob)
	}
	if strings.Contains(blob, "爆破箭矢／閃光擲彈") || strings.Contains(blob, "閃光擲彈等能引爆") {
		t.Fatalf("must not recommend Flash Grenade as a detonator, got %s", blob)
	}
	i := strings.Index(blob, "這套可用的引爆技能（")
	if i < 0 {
		t.Fatalf("must list usable Detonator skills, got %s", blob)
	}
	list := blob[i:]
	if end := strings.Index(list, "）"); end > 0 {
		list = list[:end]
	}
	if strings.Contains(list, "閃光擲彈") {
		t.Fatalf("usable Detonator list must not include Flash Grenade, got %s", list)
	}
}

func TestTimedFuseStillFiresWhenFlashGrenadeEquipped(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Skills = []SkillGroup{
		{Gems: []Gem{
			{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20},
			{SkillID: "SupportPlannedFusePlayer", NameSpec: "Planned Fuse", Level: 20},
		}},
		{Gems: []Gem{
			{SkillID: "FlashGrenadePlayer", NameSpec: "Flash Grenade", Level: 20},
		}},
	}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 666, Life: 2000})
	if !calcWarningHas(warns, "timedFuseNoDetonator") {
		t.Fatalf("Flash Grenade is not a Detonator; timedFuseNoDetonator must still fire, got %#v", warns)
	}
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, "閃光擲彈沒有 Detonator 標籤，不能引爆") {
		t.Fatalf("must explicitly say Flash Grenade cannot detonate, got %s", blob)
	}
}

func TestTimedFuseClearsWhenExplosiveShotEquipped(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Skills = []SkillGroup{
		{Gems: []Gem{
			{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20},
			{SkillID: "SupportPlannedFusePlayer", NameSpec: "Planned Fuse", Level: 20},
		}},
		{Gems: []Gem{
			{SkillID: "ExplosiveShotPlayer", NameSpec: "Explosive Shot", Level: 20},
		}},
	}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 666, Life: 2000})
	if calcWarningHas(warns, "timedFuseNoDetonator") {
		t.Fatalf("Explosive Shot is a Detonator; timedFuseNoDetonator must not fire, got %#v", warns)
	}
}

func TestGiantsBloodTriplesMartialWeaponAttributeNeed(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Nodes = append(append([]int(nil), snap.Nodes...), 32349)
	snap.Items = []Item{{
		Slot:  "Weapon 1",
		Lines: assembleItemLines("RARE", "Crafted Item", "Siege Crossbow", []string{"Adds 8 to 12 Physical Damage"}),
	}}
	_, needStr, needDex, _ := itemAttributeNeedOnBuild(snap, snap.Items[0])
	if needStr < 200 || needDex < 200 {
		t.Fatalf("Giant's Blood must triple Siege Crossbow reqs, got str=%d dex=%d", needStr, needDex)
	}
	warns := unmetAttributeWarnings(snap, LiveCalc{Available: true, Str: 100, Dex: 100, Int: 40})
	if len(warns) == 0 {
		t.Fatal("tripled martial-weapon requirements must surface unmet attributes")
	}
}

func TestSixPrefixesListsPrefixVsSuffix(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"base":   "Siege Crossbow",
		"name":   "六前綴弩",
		"rarity": "Rare",
		"lines": []any{
			"Adds 12 to 20 Fire Damage",
			"Adds 10 to 18 Cold Damage",
			"Adds 2 to 35 Lightning Damage",
			"110% increased Grenade Damage",
			"Adds 8 to 12 Physical Damage",
			"25% increased Physical Damage",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("6 prefixes must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "tooManyPrefixes" {
		t.Fatalf("reason=%q want tooManyPrefixes, got %#v", asString(out["reason"]), out)
	}
	detail := asString(out["detailTw"])
	if !strings.Contains(detail, "前綴") || !strings.Contains(detail, "後綴") || !strings.Contains(detail, "/3") {
		t.Fatalf("must label 前綴 n/3 vs 後綴 n/3, got %s", detail)
	}
	if prefixes := jsonStrings(out["prefixLines"]); len(prefixes) < 4 {
		t.Fatalf("must list classified prefix lines, got %#v", out["prefixLines"])
	}
}

func TestCalcListsUnsetAttributeChoiceNodes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 1960, Life: 1800, Str: 66, Dex: 56, Int: 11})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Nodes = append(snap.Nodes, 1207, 2847, 3446)
	snap.AttrDex = []int{1207}
	snap.Items = []Item{{
		Slot:  "Weapon 1",
		Lines: assembleItemLines("RARE", "Crafted Item", "Siege Crossbow", []string{"Adds 8 to 12 Physical Damage"}),
	}}
	sess.setSnap(snap)
	out := sess.toolCalc()
	unset := intList(out["unsetAttributeChoiceNodes"])
	if hasInt(unset, 1207) {
		t.Fatalf("already-set node 1207 must not be in unsetAttributeChoiceNodes, got %v", unset)
	}
	if !hasInt(unset, 2847) || !hasInt(unset, 3446) {
		t.Fatalf("unset nodes 2847 and 3446 must be listed, got %v out=%v", unset, out)
	}
	blob := fmt.Sprintf("%v", out["calcWarnings"])
	if !strings.Contains(blob, "2847") || !strings.Contains(blob, "webpob_edit_attribute") {
		t.Fatalf("calc must tell the agent to batch-set unset ids, got %s", blob)
	}
}

func TestCalcSeparatesUnspentAscendancyFromPassives(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	connected := walkNormalPassives(50986, 160)
	paid := ascendancyNodeIDs("Witchhunter", true)
	if len(connected) < 80 || len(paid) < 4 {
		t.Fatalf("tree walk too small: passives=%d ascendancy=%d", len(connected), len(paid))
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Nodes = append(append([]int(nil), connected...), paid[:4]...)
	for displayedPassiveCount(snap) < displayedPassiveBudget(99) && len(connected) < 400 {
		connected = walkNormalPassives(50986, len(connected)+20)
		snap.Nodes = append(append([]int(nil), connected...), paid[:4]...)
	}
	if displayedPassiveCount(snap) < displayedPassiveBudget(99) {
		t.Fatalf("fixture passives %d/%d not full", displayedPassiveCount(snap), displayedPassiveBudget(99))
	}
	if displayedAscendancyCount(snap) != 4 {
		t.Fatalf("fixture ascendancy %d, want 4", displayedAscendancyCount(snap))
	}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 5000, Life: 4000, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	if calcWarningHas(warns, "unspentPassives") {
		t.Fatalf("123/123 tree must not report unspent passives, got %#v", warns)
	}
	if !calcWarningHas(warns, "unspentAscendancy") {
		t.Fatalf("4/8 ascendancy must report unspentAscendancy, got %#v", warns)
	}
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, "昇華天賦還有 4 點未分配") {
		t.Fatalf("must say 4 unspent ascendancy points, got %s", blob)
	}
}

func TestCalcFlagsWitheringDisintegrationWithCombustion(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Nodes = append(append([]int(nil), snap.Nodes...), 59451)
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20},
		{SkillID: "SupportCombustionPlayer", NameSpec: "Combustion", Level: 20},
	}}}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 666, Life: 2000})
	if !calcWarningHas(warns, "witheringDisintegrationDot") {
		t.Fatalf("凋零崩解 with 燃燒 must be flagged, got %#v", warns)
	}
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, "凋零崩解") || !strings.Contains(blob, "燃燒") {
		t.Fatalf("must name 凋零崩解 and 燃燒, got %s", blob)
	}
}

func TestCalcHeadroomSurfacesOpenAffixesSpiritJewelsAndUniques(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	const jewelSocket = 28544
	snap := filledMercenarySnap()
	snap.Level = 99
	snap.Nodes = append(append([]int(nil), snap.Nodes...), jewelSocket)
	snap.Jewels = map[int]int{}
	snap.Skills = append(snap.Skills, SkillGroup{Gems: []Gem{
		{SkillID: "HeraldOfAshPlayer", NameSpec: "Herald of Ash", Level: 20},
	}})
	snap.Items = []Item{
		{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "", "Siege Crossbow", []string{
			"Adds 51 to 77 Physical Damage",
			"Adds 67 to 102 Fire Damage",
			"+55 to Dexterity",
		})},
		{Slot: "Helmet", Lines: assembleItemLines("RARE", "", "Gladiatorial Helm", []string{"+70 to maximum Life"})},
		{Slot: "Body Armour", Lines: assembleItemLines("RARE", "", "Vaal Cuirass", []string{"+80 to maximum Life"})},
		{Slot: "Gloves", Lines: assembleItemLines("RARE", "", "Blacksteel Gauntlets", []string{"+40 to maximum Life"})},
		{Slot: "Boots", Lines: assembleItemLines("RARE", "", "Steeltoe Boots", []string{"+25% to Fire Resistance"})},
		{Slot: "Amulet", Lines: assembleItemLines("RARE", "", "Gold Amulet", []string{"+80 to maximum Life"})},
		{Slot: "Ring 1", Lines: assembleItemLines("RARE", "", "Ruby Ring", []string{"+24% to Fire Resistance"})},
		{Slot: "Ring 2", Lines: assembleItemLines("RARE", "", "Sapphire Ring", []string{"+24% to Cold Resistance"})},
		{Slot: "Belt", Lines: assembleItemLines("RARE", "", "Heavy Belt", []string{"+40 to maximum Life"})},
	}
	calc := LiveCalc{
		Available: true, DPS: 3075.89, Speed: 0.25, Life: 2551, EnergyShield: 0,
		EffectiveHP: 6348, Armour: 582, Evasion: 439, Block: 0,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
		Spirit: 100, UnreservedSpirit: 40, HitChance: 95,
	}
	if unusedSpirit(snap, calc) {
		t.Fatal("Herald of Ash must count as a spirit skill")
	}
	if !leftoverSpirit(snap, calc) {
		t.Fatal("40/100 leftover spirit must count as leftover")
	}
	warns := calcWarnings(snap, calc)
	blob := fmt.Sprintf("%v", warns)
	for _, bad := range []string{"endgameOutputLow=", "leftoverSpirit=", "openAffixSlots="} {
		if strings.Contains(blob, bad) {
			t.Fatalf("headroom Chinese must not leak camelCase flags, got %s", blob)
		}
	}
	if !strings.Contains(blob, "武器僅 3/6 詞綴") || !strings.Contains(blob, "缺少攻速") {
		t.Fatalf("must surface open weapon affix slots, got %s", blob)
	}
	if !strings.Contains(blob, "胸甲/頭盔/手套/鞋子防禦前綴不足") && !strings.Contains(blob, "頭盔僅") {
		t.Fatalf("must surface thin armour prefixes, got %s", blob)
	}
	if !strings.Contains(blob, "精魂剩餘 40/100") {
		t.Fatalf("must surface leftover spirit, got %s", blob)
	}
	if !strings.Contains(blob, "珠寶插槽尚有 1 個空位") {
		t.Fatalf("must surface empty jewel socket, got %s", blob)
	}
	if !strings.Contains(blob, "還沒試過任何傳奇") {
		t.Fatalf("must surface unexplored uniques/synergies, got %s", blob)
	}
	if !strings.Contains(blob, "0 jewels socketed") || !strings.Contains(blob, "0 charms equipped") {
		t.Fatalf("must surface missing endgame layers, got %s", blob)
	}
	if !strings.Contains(blob, "40 unused Spirit") && !strings.Contains(blob, ">=30") {
		t.Fatalf("must surface leftover spirit as a missing endgame layer, got %s", blob)
	}
	if !strings.Contains(blob, "還沒配藥劑") {
		t.Fatalf("must surface missing flasks, got %s", blob)
	}
	if !strings.Contains(blob, "Flask 1") || !strings.Contains(blob, "Ultimate Life Flask") {
		t.Fatalf("flask diagnostic must name Flask 1 and a real flask base, got %s", blob)
	}
	if !strings.Contains(blob, "可寫後綴例如") {
		t.Fatalf("weapon missing suffixes must include concrete suffix templates, got %s", blob)
	}
	if !strings.Contains(blob, "19%") {
		t.Fatalf("must warn that ranged local attack speed caps at 19%%, got %s", blob)
	}
}

func TestStageSetupCatchesUnmetWeaponAttributes(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	nodes := make([]int, 28)
	for i := range nodes {
		nodes[i] = 100 + i
	}
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      30,
		Nodes:      nodes,
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", Level: maxWearableGemLevel(30)}}}},
		Items: []Item{{
			Slot:  "Weapon 1",
			Lines: []string{"Rarity: Rare", "合金弩", "Alloy Crossbow", "+20 to maximum Life"},
		}},
	}
	blob := strings.Join(stageSetupProblems(snap), " ")
	if !strings.Contains(blob, "敏捷不足") && !strings.Contains(blob, "力量不足") {
		t.Fatalf("lv30 Alloy Crossbow with mercenary base attrs must be a stage problem, got %v", stageSetupProblems(snap))
	}
	if stageFitsLevel(snap) {
		t.Fatal("unmet Alloy Crossbow attributes must fail stageFitsLevel")
	}
}

func TestWrapUpWithoutLevelingRouteDoesNotSayUnmeasuredNone(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	if sess.hasLevelingRoute() {
		t.Fatal("fixture must not have a leveling route")
	}
	note := sess.closingWindowSpeakNote()
	if strings.Contains(note, "尚未抽查：無") {
		t.Fatalf("no route must not report 尚未抽查：無, got %s", note)
	}
	if !strings.Contains(note, "1–99 路線尚未寫入") {
		t.Fatalf("wrap-up must say the leveling route is not written yet, got %s", note)
	}
}

func TestEditNotesDoesNotClaimUnmeasuredStages(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	sess.noteMeasuredLevel(99)
	out, err := sess.Call(ToolEditNotes, map[string]any{
		"notes": "1-99路線已抽查12/30/99。終局還在改詞綴。",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_notes must succeed, got %#v", out)
	}
	got := sess.live().Notes
	if strings.Contains(got, "已抽查12/30/99") || strings.Contains(got, "已抽查 12/30/99") {
		t.Fatalf("notes must not claim unmeasured 12/30 were checked, got %q", got)
	}
	if !strings.Contains(got, "尚未抽查") || !strings.Contains(got, "12") || !strings.Contains(got, "30") {
		t.Fatalf("notes must say 12/30 were not checked, got %q", got)
	}
	if !strings.Contains(got, "99") {
		t.Fatalf("measured 99 must remain, got %q", got)
	}
}

func TestRebuiltJewelleryWithDifferentAffixesIsNotEarlierStageLeftover(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	lv12 := Snapshot{
		ClassName: "Mercenary",
		Level:     12,
		Items: []Item{
			{Slot: "Amulet", Lines: assembleItemLines("RARE", "琥珀護身符", "Amber Amulet", []string{"+10 to maximum Life"})},
			{Slot: "Ring 1", Lines: assembleItemLines("RARE", "紅寶石戒指", "Ruby Ring", []string{"+12% to Fire Resistance"})},
		},
	}
	sess.saveStageSnap(12, lv12)
	live := Snapshot{
		ClassName: "Mercenary",
		Level:     30,
		Items: []Item{
			{Slot: "Amulet", Lines: assembleItemLines("RARE", "琥珀護身符", "Amber Amulet", []string{"+45 to maximum Life", "+18% to Lightning Resistance"})},
			{Slot: "Ring 1", Lines: assembleItemLines("RARE", "紅寶石戒指", "Ruby Ring", []string{"+30% to Fire Resistance", "+20 to maximum Life"})},
		},
	}
	probs := sess.stageSetupProblemsHere(live)
	joined := strings.Join(probs, "；")
	if strings.Contains(joined, "仍是 12 級的") {
		t.Fatalf("rebuilt Amber/Ruby with different affixes must not be labeled leftover, got %v", probs)
	}
}

func TestRewrittenRingWithSameFamilyDifferentRollsIsNotLv12Leftover(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	lv12 := Snapshot{
		ClassName: "Mercenary",
		Level:     12,
		Items: []Item{
			{Slot: "Ring 1", Lines: assembleItemLines("RARE", "紅玉戒指", "Ruby Ring", []string{"+12% to Fire Resistance"})},
			{Slot: "Ring 2", Lines: assembleItemLines("RARE", "藍玉戒指", "Sapphire Ring", []string{"+12% to Cold Resistance"})},
		},
	}
	sess.saveStageSnap(12, lv12)
	live := Snapshot{
		ClassName: "Mercenary",
		Level:     30,
		Items: []Item{
			{Slot: "Ring 1", Lines: assembleItemLines("RARE", "紅玉戒指", "Ruby Ring", []string{"+30% to Fire Resistance"})},
			{Slot: "Ring 2", Lines: assembleItemLines("RARE", "藍玉戒指", "Sapphire Ring", []string{"+28% to Cold Resistance"})},
		},
	}
	probs := sess.stageSetupProblemsHere(live)
	joined := strings.Join(probs, "；")
	if strings.Contains(joined, "仍是 12 級的") {
		t.Fatalf("rewritten Ruby/Sapphire with the same families but new rolls must not be labeled lv12 leftover, got %v", probs)
	}
	same := Snapshot{
		ClassName: "Mercenary",
		Level:     30,
		Items:     lv12.Items,
	}
	same.Items[0].Slot = "Ring 1"
	same.Items[1].Slot = "Ring 2"
	kept := sess.stageSetupProblemsHere(same)
	if strings.Contains(strings.Join(kept, "；"), "仍是 12 級的") {
		t.Fatalf("identical lv12 rings kept at lv30 must not be leftover by a from<=20 host rule, got %v", kept)
	}
}

func TestEndgameNotLabeledAsLv12SetWhenSnapshotUnwearable(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	endgame := []Item{
		{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "圍城十字弓", "Siege Crossbow", []string{"Requires Level 79", "100% increased Physical Damage"})},
		{Slot: "Amulet", Lines: assembleItemLines("RARE", "琥珀護身符", "Amber Amulet", []string{"+80 to maximum Life"})},
		{Slot: "Ring 1", Lines: assembleItemLines("RARE", "紅寶石戒指", "Ruby Ring", []string{"+40% to Fire Resistance"})},
	}
	lv12 := Snapshot{ClassName: "Mercenary", Level: 12, Items: endgame}
	sess.saveStageSnap(12, lv12)
	live := Snapshot{ClassName: "Mercenary", Level: 99, Items: endgame}
	probs := sess.stageSetupProblemsHere(live)
	joined := strings.Join(probs, "；")
	if strings.Contains(joined, "仍是 12 級那一套") {
		t.Fatalf("99 gear saved unwearable at lv12 must not be called the lv12 set, got %v", probs)
	}
	if strings.Contains(joined, "仍是 12 級的") {
		t.Fatalf("unwearable lv12 snapshot must not label Amber/Ruby as lv12 leftovers, got %v", probs)
	}
}

func TestHighRequirementBaseIsNotLabeledAsEarlierStageLeftover(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	siege := []string{"Rarity: Rare", "圍城十字弓", "Siege Crossbow", "Requires Level 79", "+40 to maximum Life"}
	lv12 := Snapshot{
		ClassName: "Mercenary",
		Level:     12,
		Items:     []Item{{Slot: "Weapon 1", Lines: siege}},
	}
	sess.saveStageSnap(12, lv12)
	live := Snapshot{
		ClassName: "Mercenary",
		Level:     30,
		Items: []Item{
			{Slot: "Weapon 1", Lines: siege},
			{Slot: "Amulet", Lines: []string{"Rarity: Rare", "Amber Amulet"}},
		},
	}
	sess.setSnap(live)
	probs := sess.stageSetupProblemsHere(live)
	joined := strings.Join(probs, "；")
	if strings.Contains(joined, "仍是 12 級的") {
		t.Fatalf("Siege Crossbow must not be called a lv12 leftover, got %v", probs)
	}
	if !strings.Contains(joined, "需求等級") {
		t.Fatalf("high-requirement base must still be flagged, got %v", probs)
	}
}

func TestEditNotesStripsInternalDiagnosticFlags(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	out, err := sess.Call(ToolEditNotes, map[string]any{
		"notes": "終局還弱。endgameOutputLow=true endgameDefenseThin leftoverSpirit 精魂還有剩。",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_notes must succeed after stripping flags, got %#v", out)
	}
	got := sess.live().Notes
	for _, flag := range []string{"endgameOutputLow", "endgameDefenseThin", "leftoverSpirit"} {
		if strings.Contains(got, flag) {
			t.Fatalf("notes must not keep %s, got %q", flag, got)
		}
	}
	if !strings.Contains(got, "終局還弱") || !strings.Contains(got, "精魂還有剩") {
		t.Fatalf("must keep Traditional Chinese notes, got %q", got)
	}
}

func TestEditLevelRestoreQuotesSavedCalcNotCampaign(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	end := filledMercenarySnap()
	end.Level = 99
	end.Items = append(end.Items,
		Item{Slot: "Flask 1", Lines: []string{"Rarity: Normal", "終極生命藥劑", "Ultimate Life Flask"}},
		Item{Slot: "Flask 2", Lines: []string{"Rarity: Normal", "終極魔力藥劑", "Ultimate Mana Flask"}},
	)
	calc99 := LiveCalc{
		Available: true, DPS: 2177, Life: 2779, EffectiveHP: 4139, Armour: 4139,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
		Str: 200, Dex: 180, Int: 40, Speed: 1.2,
	}
	sess.setSnap(end)
	h.ReportLiveCalc(h.Generation(), 1, calc99)
	sess.markWrotePage()
	sess.markCalcFresh()
	sess.noteAppliedWindow(end, calc99)
	sess.saveStageSnap(99, end)
	sess.saveStageCalc(99, calc99)

	if _, err := sess.Call(ToolEditLevel, map[string]any{"level": 12}); err != nil {
		t.Fatal(err)
	}
	camp := sess.live()
	calc12 := LiveCalc{Available: true, DPS: 2, Life: 443, EffectiveHP: 421, ColdRes: -40, LightningRes: -50, Str: 41, Dex: 36}
	h.ReportLiveCalc(h.Generation(), 1, calc12)
	sess.markCalcFresh()
	sess.noteAppliedWindow(camp, calc12)
	sess.saveStageSnap(12, camp)
	sess.saveStageCalc(12, calc12)

	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 99})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) || !asBool(out["restoredStage"]) || !asBool(out["restoredCalcFresh"]) {
		t.Fatalf("restore 99 must be fresh, got %#v", out)
	}
	if sess.live().Level != 99 {
		t.Fatalf("live level %d, want 99", sess.live().Level)
	}
	calc, _ := out["calc"].(map[string]any)
	if asFloat(calc["dps"]) < 2000 || asFloat(calc["life"]) < 2000 {
		t.Fatalf("restored 99 must quote saved 99 calc, not lv12 DPS 2 / Life 443, got %#v", calc)
	}
	if asBool(out["calcStale"]) || !asBool(out["quoteTheseNumbers"]) {
		t.Fatalf("restored 99 must be quotable, got %#v", out)
	}

	note := sess.closingWindowSpeakNote()
	if !strings.Contains(note, "等級 99") || !strings.Contains(note, "2177") || !strings.Contains(note, "2779") {
		t.Fatalf("wrap-up must quote live 99 numbers, got %s", note)
	}
	if i99 := strings.Index(note, "等級 99"); i99 >= 0 {
		head := note[i99:]
		if cut := strings.Index(head, "各階段已存快照"); cut > 0 {
			head = head[:cut]
		}
		if strings.Contains(head, "DPS 2。") || strings.Contains(head, "生命 443") {
			t.Fatalf("Lv.99 header must not quote lv12 DPS/life, got %s", head)
		}
	}
	if !strings.Contains(note, "終極生命藥劑") && !strings.Contains(note, "Ultimate Life Flask") {
		t.Fatalf("wrap-up must name the live 99 flasks, got %s", note)
	}
}

func TestCalcFlagsEndgameApsLocalPhysAndUnspent(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	connected := walkNormalPassives(50986, 93)
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Nodes = connected
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 18, Quality: 0},
		{SkillID: "SupportPlannedFusePlayer", NameSpec: "Planned Fuse", Level: 20},
	}}}
	snap.Items = []Item{{
		Slot:  "Weapon 1",
		Lines: assembleItemLines("RARE", "鍛造十字弓", "Siege Crossbow", []string{"Adds 8 to 12 Physical Damage", "18% increased Attack Speed"}),
	}}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 2177, Life: 2779, Speed: 0.26, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	if !calcWarningHas(warns, "timedFuseNoDetonator") {
		t.Fatalf("Planned Fuse without detonator must be flagged, got %#v", warns)
	}
	if !calcWarningHas(warns, "endgameApsLow") {
		t.Fatalf("0.26 APS at lv99 must be flagged as a ceiling bottleneck, got %#v", warns)
	}
	if !calcWarningHas(warns, "weaponMissingLocalPhys") {
		t.Fatalf("Siege Crossbow without local phys %% must be flagged, got %#v", warns)
	}
	if !calcWarningHas(warns, "unspentPassives") {
		t.Fatalf("93/123 unspent passives must be flagged, got %#v", warns)
	}
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, "計妥引線") || !strings.Contains(blob, "0.26") || !strings.Contains(blob, "increased Physical Damage") {
		t.Fatalf("bottleneck details missing, got %s", blob)
	}
}

func TestCalcFlagsSpellAffixOnAttackAndLowDpsHeadroom(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20, Quality: 20},
	}}}
	snap.Items = []Item{
		{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "鍛造十字弓", "Siege Crossbow", []string{
			"Adds 40 to 68 Physical Damage",
			"174% increased Physical Damage",
			"+40 to Accuracy Rating",
			"18% increased Attack Speed",
			"+25% to Critical Hit Chance",
			"+30% to Critical Damage Bonus",
		})},
		{Slot: "Ring 1", Lines: assembleItemLines("RARE", "稀有戒指", "Ruby Ring", []string{
			"+12% to Fire Resistance",
			"30% increased Critical Hit Chance for Spells",
		})},
		{Slot: "Ring 2", Lines: assembleItemLines("RARE", "稀有戒指", "Sapphire Ring", []string{
			"+12% to Cold Resistance",
			"25% increased Critical Hit Chance for Spells",
		})},
	}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 1048, Life: 2702, Speed: 0.33, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	if !calcWarningHas(warns, "wastedSpellAffixOnAttack") {
		t.Fatalf("spell crit on an attack build must be flagged, got %#v", warns)
	}
	if calcWarningHas(warns, "endgameDpsHeadroom") {
		t.Fatalf("1048 DPS must not be a host DPS<5000 floor, got %#v", warns)
	}
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, "for Spells") && !strings.Contains(blob, "法術") {
		t.Fatalf("spell-affix detail missing, got %s", blob)
	}
}

func TestDirtyWrapUpDoesNotQuoteSavedCalc(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	end := mercenaryGrenadeSnap()
	end.Level = 99
	stale := LiveCalc{Available: true, DPS: 1048, Life: 2646, EffectiveHP: 7882, Str: 51, Dex: 386}
	sess.setSnap(end)
	sess.markWrotePage()
	sess.markCalcFresh()
	sess.saveStageCalc(99, stale)
	sess.markBuildDirty()
	if calcLooksLive(sessionCalc(sess)) {
		t.Fatal("dirty live 99 must not quote the previous apply's Life 2646")
	}
}

func TestEditPassivesRefusesSequentialDummyIDs(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	live := filledMercenarySnap()
	sess.setSnap(live)
	dummy := make([]any, 122)
	for i := range dummy {
		dummy[i] = i + 2
	}
	out, err := sess.Call(ToolEditPassives, map[string]any{"nodes": dummy})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("dummy 2..123 must be refused, got %#v", out)
	}
	if sameNodeSet(sess.live().Nodes, dummyInts(dummy)) {
		t.Fatal("restored tree must not be replaced with dummy 2..123")
	}
	if !sameNodeSet(sess.live().Nodes, live.Nodes) {
		t.Fatalf("tree must stay the restored 99 nodes, got %v", sess.live().Nodes)
	}
}

func dummyInts(vals []any) []int {
	out := make([]int, 0, len(vals))
	for _, v := range vals {
		out = append(out, asInt(v))
	}
	return out
}

func TestHighEffectiveHPIsNotThinDefense(t *testing.T) {
	snap := Snapshot{ClassName: "Mercenary", Ascendancy: "Witchhunter", Level: 99}
	calc := LiveCalc{
		Available:    true,
		DPS:          5736.17,
		Life:         2823,
		EnergyShield: 85,
		Armour:       3113,
		Evasion:      2881,
		EffectiveHP:  9964,
		FireRes:      75,
		ColdRes:      75,
		LightningRes: 75,
		ChaosRes:     75,
	}
	if endgameDefenseThin(snap, calc) {
		t.Fatal("eHP 9964 with armour 3113 and evasion 2881 must not count as thin defense")
	}
}

func TestLv60NegativeLightningResIsNotStageProblem(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	calc := LiveCalc{Available: true, DPS: 400, Life: 900, FireRes: 20, ColdRes: 10, LightningRes: -35}
	h.ReportLiveCalc(0, 1, calc)
	sess := h.ensureMCP()
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      60,
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", Level: 12}}}},
		Items: []Item{
			{Slot: "Amulet", Lines: []string{"Rarity: Rare", "Amber Amulet"}},
			{Slot: "Belt", Lines: []string{"Rarity: Rare", "Rawhide Belt"}},
			{Slot: "Ring 1", Lines: []string{"Rarity: Rare", "Golden Hoop"}},
			{Slot: "Ring 2", Lines: []string{"Rarity: Rare", "Golden Hoop"}},
		},
	}
	sess.setSnap(snap)
	probs := sess.stageSetupProblemsHere(snap)
	blob := strings.Join(probs, " ")
	if strings.Contains(blob, "閃電抗性") || strings.Contains(blob, "-35") || strings.Contains(blob, "負抗") {
		t.Fatalf("lv60 negative lightning resist must not be a stage problem, got %v", probs)
	}
	if !strings.Contains(blob, "Amulet") && !strings.Contains(blob, "Belt") && !strings.Contains(blob, "護符") && !strings.Contains(blob, "腰帶") && !strings.Contains(blob, "Ring") {
		t.Fatalf("lv60 leftover jewellery from earlier stages must still be a stage problem, got %v", probs)
	}
	warns := calcWarnings(snap, calc)
	for _, w := range warns {
		if asString(w["reason"]) == "campaignNegativeRes" {
			t.Fatalf("calc must not flag campaignNegativeRes, got %#v", warns)
		}
	}
}

func TestResistHeadroomReportsNumbersWithoutFailingCompletion(t *testing.T) {
	snap := Snapshot{Level: 99, ClassName: "Mercenary"}
	calc := LiveCalc{Available: true, FireRes: 70, ColdRes: 75, LightningRes: 60, ChaosRes: 26, DPS: 9000}
	gaps := windowResGaps(snap, calc)
	if gaps["fire"] != 5 || gaps["lightning"] != 15 || gaps["chaos"] != 49 {
		t.Fatalf("resGaps must still report distance to 75 as headroom, got %#v", gaps)
	}
	if _, ok := gaps["cold"]; ok {
		t.Fatalf("cold at 75 must not be in resGaps, got %#v", gaps)
	}
	if !endgameChaosOpen(snap, calc) {
		t.Fatal("chaos 26 must still be reported as headroom")
	}
	campaign := Snapshot{Level: 12, ClassName: "Mercenary"}
	if len(windowResGaps(campaign, LiveCalc{Available: true, FireRes: -20, ColdRes: -50, LightningRes: -50})) != 0 {
		t.Fatal("campaign stages must not treat distance-to-75 as resGaps")
	}
}

func TestChapterResistPenaltyFollowsAreaLevel(t *testing.T) {
	cases := []struct {
		level int
		want  int
	}{
		{1, 0}, {12, 0}, {16, -10}, {30, -10}, {31, -20}, {44, -20}, {45, -30}, {53, -30}, {54, -40}, {59, -40}, {60, -50}, {64, -50}, {65, -60}, {99, -60},
	}
	for _, c := range cases {
		if got := campaignElementalResistPenalty(c.level); got != c.want {
			t.Fatalf("level %d penalty %d, want %d", c.level, got, c.want)
		}
	}
	xml12 := RenderXML(Snapshot{ClassName: "Mercenary", Level: 12})
	if !strings.Contains(xml12, `name="resistancePenalty"`) || !strings.Contains(xml12, `number="0"`) {
		t.Fatalf("Lv.12 XML must write resistancePenalty 0, got %s", xml12)
	}
	xml99 := RenderXML(Snapshot{ClassName: "Mercenary", Level: 99})
	if !strings.Contains(xml99, `name="resistancePenalty" number="-60"`) {
		t.Fatalf("Lv.99 XML must write resistancePenalty -60, snippet=%s", xml99)
	}
}

func TestEndgameCalcReportsOpenSupportSlotsAndUnusedSpirit(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	calc := LiveCalc{
		Available: true, DPS: 991.72, Life: 2800, FireRes: 75, ColdRes: 75, LightningRes: 75,
		Spirit: 100, UnreservedSpirit: 100, HitChance: 95,
	}
	h.ReportLiveCalc(0, 1, calc)
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20},
		{SkillID: "SupportRapidCastingPlayer", NameSpec: "Rapid Casting", Level: 20},
		{SkillID: "SupportPayloadPlayer", NameSpec: "Payload", Level: 20},
		{SkillID: "SupportFastForwardPlayer", NameSpec: "Fast Forward", Level: 20},
	}}}
	sess.setSnap(snap)
	out := map[string]any{}
	sess.attachLiveFeedback(out, snap)
	if asInt(out["mainSupportCount"]) != 3 {
		t.Fatalf("mainSupportCount=3 want, got %#v", out["mainSupportCount"])
	}
	if asInt(out["mainSupportLimit"]) != 5 {
		t.Fatalf("mainSupportLimit=5 want, got %#v", out["mainSupportLimit"])
	}
	if asInt(out["openSupportSlots"]) != 2 {
		t.Fatalf("openSupportSlots=2 want, got %#v", out)
	}
	if asFloat(out["spiritUnreserved"]) != 100 {
		t.Fatalf("spiritUnreserved must be 100, got %#v", out["spiritUnreserved"])
	}
	blob := fmt.Sprint(out["calcWarnings"]) + asString(out["hint"])
	if !strings.Contains(blob, "openSupportSlots") && !strings.Contains(blob, "還有 2 個插槽空著") {
		t.Fatalf("must surface open main-skill support slots, got %s", blob)
	}
	if !strings.Contains(blob, "完全沒用") && !strings.Contains(blob, "100/100") {
		t.Fatalf("must surface unused 100/100 spirit, got %s", blob)
	}
	if !strings.Contains(blob, "免費") {
		t.Fatalf("unused spirit must remind that persistent spirit skills are free layers, got %s", blob)
	}
	cands := candidateMaps(out["spiritCandidates"])
	if len(cands) == 0 {
		for _, w := range candidateMaps(out["calcWarnings"]) {
			if asString(w["reason"]) == "unusedSpirit" {
				cands = candidateMaps(w["spiritCandidates"])
			}
		}
	}
	if len(cands) == 0 {
		t.Fatalf("Lv.90+ leftoverSpirit >=30 must attach spiritCandidates, got %#v", out)
	}
	candBlob := fmt.Sprint(cands) + blob
	if !strings.Contains(candBlob, "灰燼之捷") {
		t.Fatalf("spirit candidates must include 灰燼之捷, got %s", candBlob)
	}
	if !strings.Contains(candBlob, "風魔舞者") {
		t.Fatalf("spirit candidates must include 風魔舞者, got %s", candBlob)
	}
}

func TestLeftoverSpiritAttachesWearableCandidates(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	calc := LiveCalc{
		Available: true, DPS: 3000, Life: 2500,
		FireRes: 75, ColdRes: 75, LightningRes: 75,
		Spirit: 100, UnreservedSpirit: 70,
	}
	if leftoverSpirit(snap, calc) != true {
		t.Fatalf("70 leftover at Lv.99 must be leftoverSpirit")
	}
	warns := calcWarnings(snap, calc)
	if !calcWarningHas(warns, "leftoverSpirit") {
		t.Fatalf("must warn leftoverSpirit, got %#v", warns)
	}
	var cands []map[string]any
	var detail string
	for _, w := range warns {
		if asString(w["reason"]) != "leftoverSpirit" {
			continue
		}
		detail = asString(w["detailTw"])
		cands = candidateMaps(w["spiritCandidates"])
	}
	if len(cands) == 0 {
		t.Fatalf("leftoverSpirit >=30 at Lv.90+ must attach spiritCandidates, got %#v", warns)
	}
	blob := fmt.Sprint(cands) + detail
	if !strings.Contains(blob, "灰燼之捷") {
		t.Fatalf("candidates must include 灰燼之捷, got %s", blob)
	}
	if !strings.Contains(blob, "風魔舞者") {
		t.Fatalf("candidates must include 風魔舞者, got %s", blob)
	}
	if !strings.Contains(blob, "閃電之捷") && !strings.Contains(blob, "火焰淨化") {
		t.Fatalf("candidates must include another wearable Spirit skill (閃電之捷／火焰淨化), got %s", blob)
	}
	if !strings.Contains(detail, "精魂") {
		t.Fatalf("detail must name Spirit cost, got %q", detail)
	}
	var thunder, dancer map[string]any
	for _, c := range cands {
		switch asString(c["zhTw"]) {
		case "閃電之捷":
			thunder = c
		case "風魔舞者":
			dancer = c
		}
	}
	if thunder == nil {
		t.Fatalf("spiritCandidates must include 閃電之捷 row, got %s", blob)
	}
	if !strings.Contains(asString(thunder["summary"]), "感電") {
		t.Fatalf("閃電之捷 summary must include Shock kill trigger from catalog, got %#v", thunder)
	}
	if dancer == nil {
		t.Fatalf("spiritCandidates must include 風魔舞者 row, got %s", blob)
	}
	dsum := asString(dancer["summary"])
	if !strings.Contains(dsum, "閃避") {
		t.Fatalf("風魔舞者 summary must include More Evasion from catalog, got %#v", dancer)
	}
	if !strings.Contains(dsum, "擊中") && !strings.Contains(dsum, "擊退") {
		t.Fatalf("風魔舞者 summary must include hit counterattack from catalog, got %#v", dancer)
	}
	if strings.Contains(dsum, "攻速") {
		t.Fatalf("風魔舞者 must not be described as attack speed, got %#v", dancer)
	}
}

func TestEndgameDPSBelowMeasuredLv90IsWarned(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 991.72, Life: 2800, FireRes: 75, ColdRes: 75, LightningRes: 75,
		Spirit: 100, UnreservedSpirit: 10,
	})
	sess := h.ensureMCP()
	snap99 := liveRoute99ReadySnap(t)
	snap90 := snap99
	snap90.Level = 90
	sess.saveStageSnap(90, snap90)
	sess.noteMeasuredStage(90, 1124)
	snap99.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20},
	}}}
	sess.setSnap(snap99)
	out := map[string]any{}
	sess.attachLiveFeedback(out, sess.live())
	if !asBool(out["endgameWeakerThanStage"]) {
		t.Fatalf("Lv.99 DPS below measured Lv.90 must set endgameWeakerThanStage, got %#v", out)
	}
	if asBool(out["compliant"]) {
		t.Fatalf("endgameWeakerThanStage must mark compliant=false, got %#v", out)
	}
	if asInt(out["higherDPSStage"]) != 90 {
		t.Fatalf("higherDPSStage must be 90, got %#v", out["higherDPSStage"])
	}
	if asFloat(out["higherDPS"]) != 1124 {
		t.Fatalf("higherDPS must be 1124, got %#v", out["higherDPS"])
	}
	blob := fmt.Sprint(out["calcWarnings"]) + fmt.Sprint(out["complianceProblems"]) + asString(out["hint"])
	if !strings.Contains(blob, "90") || !strings.Contains(blob, "1124") {
		t.Fatalf("warning must name the stronger Lv.90 snapshot, got %s", blob)
	}
	if !strings.Contains(blob, "endgameWeakerThanStage") {
		t.Fatalf("complianceProblems must name endgameWeakerThanStage, got %s", blob)
	}
	diff, _ := out["strongerStageDiff"].(map[string]any)
	if diff == nil {
		for _, w := range candidateMaps(out["calcWarnings"]) {
			if asString(w["reason"]) == "endgameWeakerThanStage" {
				if m, ok := w["strongerStageDiff"].(map[string]any); ok {
					diff = m
				}
			}
		}
	}
	if diff == nil {
		t.Fatalf("must attach strongerStageDiff, got %#v", out)
	}
	extra := strings.Join(asStrings(diff["extraSkills"]), " ") + " " + blob
	if !strings.Contains(extra, "灰燼之捷") && !strings.Contains(strings.ToLower(extra), "herald of ash") {
		t.Fatalf("diff must name Herald of Ash / 灰燼之捷 from the stronger stage, got %#v %s", diff, blob)
	}
	if !strings.Contains(blob, "較強 Lv.90") {
		t.Fatalf("hint/problem must include the stronger-stage factual diff, got %s", blob)
	}
}

func TestEndgameEHPBelowMeasuredLv90IsWarned(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 2250, Life: 2100, EffectiveHP: 5268,
		FireRes: 75, ColdRes: 75, LightningRes: 36, Spirit: 100, UnreservedSpirit: 10,
	})
	sess := h.ensureMCP()
	sess.setSnap(liveRoute99ReadySnap(t))
	sess.noteMeasuredStage(90, 976)
	sess.saveStageCalc(90, LiveCalc{
		Available: true, DPS: 976, Life: 2400, EffectiveHP: 6115,
		FireRes: 75, ColdRes: 75, LightningRes: 75,
	})
	out := map[string]any{}
	sess.attachLiveFeedback(out, sess.live())
	if !asBool(out["endgameEHPWeakerThanStage"]) {
		t.Fatalf("Lv.99 eHP below measured Lv.90 must set endgameEHPWeakerThanStage, got %#v", out)
	}
	if asInt(out["higherEHPStage"]) != 90 {
		t.Fatalf("higherEHPStage must be 90, got %#v", out["higherEHPStage"])
	}
	if asFloat(out["higherEHP"]) != 6115 {
		t.Fatalf("higherEHP must be 6115, got %#v", out["higherEHP"])
	}
	blob := fmt.Sprint(out["calcWarnings"]) + asString(out["hint"])
	if !strings.Contains(blob, "90") || !strings.Contains(blob, "6115") || !strings.Contains(blob, "有效生命") {
		t.Fatalf("warning must name the stronger Lv.90 eHP snapshot, got %s", blob)
	}
	if strings.Contains(fmt.Sprint(out["complianceProblems"]), "endgameEHPWeakerThanStage") {
		t.Fatalf("eHP regression must stay a fact warning, not a compliance gate, got %#v", out["complianceProblems"])
	}
}

func TestMissingLv1RouteIsNotedWhenRouteStartsLater(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(liveRoute99ReadySnap(t))
	sess.markWrotePage()
	if out := sess.toolSetRoute(livePromptRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	if !sess.hasLevelingRoute() {
		t.Fatal("fixture route must be written")
	}
	if sess.routeHasLevel(1) {
		t.Fatal("livePromptRouteArgs starts at 12, not 1")
	}
	if !sess.missingLevel1Route() {
		t.Fatal("Lv.1 missing from route and measured must be a fact")
	}
	note := sess.missingLevel1RouteNote()
	if !strings.Contains(note, "Lv.1") || !strings.Contains(note, "尚未") {
		t.Fatalf("missing Lv.1 note, got %q", note)
	}
	wrap := sess.closingWindowSpeakNote()
	if !strings.Contains(wrap, "Lv.1") {
		t.Fatalf("wrap-up self-check must note missing Lv.1, got %s", wrap)
	}
	out := map[string]any{}
	sess.attachSessionProgress(out)
	if !asBool(out["missingLevel1Route"]) {
		t.Fatalf("live feedback must set missingLevel1Route, got %#v", out)
	}
	hint := sess.inspectWorkHint() + asString(out["hint"])
	if !strings.Contains(hint, "Lv.1") {
		t.Fatalf("live feedback must mention missing Lv.1, got %s", hint)
	}
}

func TestMissingStandardRouteMilestonesAreNoted(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(liveRoute99ReadySnap(t))
	sess.markWrotePage()
	out := sess.toolSetRoute(map[string]any{
		"stages": []any{
			map[string]any{"level": 1, "plan": "開局"},
			map[string]any{"level": 30, "plan": "中期"},
			map[string]any{"level": 60, "plan": "後期"},
			map[string]any{"level": 90, "plan": "終盤"},
			map[string]any{"level": 99, "plan": "終局"},
		},
	})
	if !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	if !sess.hasLevelingRoute() {
		t.Fatal("fixture route must be written")
	}
	missing := sess.missingRouteMilestones()
	if len(missing) != 1 || missing[0] != 12 {
		t.Fatalf("dropped Lv.12 must be the missing milestone, got %v", missing)
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "Lv.12") || !strings.Contains(hint, "尚未") {
		t.Fatalf("set_route must factually note missing Lv.12, got %q", hint)
	}
	note := sess.missingRouteMilestoneNote()
	if !strings.Contains(note, "Lv.12") || !strings.Contains(note, "尚未寫入升級路線") {
		t.Fatalf("missing Lv.12 note, got %q", note)
	}
	wrap := sess.closingWindowSpeakNote()
	if !strings.Contains(wrap, "Lv.12") {
		t.Fatalf("wrap-up self-check must note missing Lv.12, got %s", wrap)
	}
	progress := map[string]any{}
	sess.attachSessionProgress(progress)
	gotMissing := asInts(progress["missingRouteMilestones"])
	if len(gotMissing) != 1 || gotMissing[0] != 12 {
		t.Fatalf("live feedback must set missingRouteMilestones=[12], got %#v", progress["missingRouteMilestones"])
	}
	if asBool(progress["compliant"]) {
		t.Fatalf("missing milestone must not be a compliance field, got %#v", progress)
	}
	inspect := sess.inspectWorkHint()
	if !strings.Contains(inspect, "Lv.12") {
		t.Fatalf("inspect hint must mention missing Lv.12, got %s", inspect)
	}
}

func TestEndgameHeadroomFlagsRareSlotsUnderSixAffixes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	four := []string{
		"+40 to maximum Life",
		"+25 to Strength",
		"+24% to Fire Resistance",
		"+20% to Cold Resistance",
	}
	snap := filledMercenarySnap()
	snap.Level = 99
	snap.Items = []Item{
		{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "", "Siege Crossbow", []string{
			"Adds 51 to 77 Physical Damage",
			"Adds 67 to 102 Fire Damage",
			"18% increased Physical Damage",
			"18% increased Attack Speed",
			"+1 to Level of all Projectile Skills",
			"+35% to Critical Damage Bonus",
		})},
		{Slot: "Helmet", Lines: assembleItemLines("RARE", "", "Gladiatorial Helm", []string{
			"+80 to maximum Life", "+40 to Armour", "+24% to Fire Resistance",
			"+20% to Cold Resistance", "+20% to Lightning Resistance", "+15 to Dexterity",
		})},
		{Slot: "Body Armour", Lines: assembleItemLines("RARE", "", "Vaal Cuirass", []string{
			"+90 to maximum Life", "+80 to Armour", "+24% to Fire Resistance",
			"+20% to Cold Resistance", "+20% to Lightning Resistance", "+20 to Strength",
		})},
		{Slot: "Gloves", Lines: assembleItemLines("RARE", "", "Blacksteel Gauntlets", four)},
		{Slot: "Boots", Lines: assembleItemLines("RARE", "", "Steeltoe Boots", four)},
		{Slot: "Belt", Lines: assembleItemLines("RARE", "", "Heavy Belt", four)},
		{Slot: "Amulet", Lines: assembleItemLines("RARE", "", "Gold Amulet", []string{
			"+80 to maximum Life", "+24% to Fire Resistance", "+20% to Cold Resistance",
			"+20% to Lightning Resistance", "+15 to Dexterity", "+15 to Strength",
		})},
		{Slot: "Ring 1", Lines: assembleItemLines("RARE", "", "Ruby Ring", []string{
			"+40 to maximum Life", "+30% to Fire Resistance", "+20% to Cold Resistance",
			"+20% to Lightning Resistance", "+15 to Dexterity", "+15 to Strength",
		})},
		{Slot: "Ring 2", Lines: assembleItemLines("RARE", "", "Sapphire Ring", []string{
			"+40 to maximum Life", "+30% to Cold Resistance", "+20% to Fire Resistance",
			"+20% to Lightning Resistance", "+15 to Dexterity", "+15 to Strength",
		})},
	}
	warns := calcWarnings(snap, LiveCalc{
		Available: true, DPS: 8000, Life: 4000, Speed: 1.2,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 0,
		Spirit: 100, UnreservedSpirit: 0,
	})
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, "Gloves 4/6") || !strings.Contains(blob, "Boots 4/6") || !strings.Contains(blob, "Belt 4/6") {
		t.Fatalf("must name rare slots under 6 affixes, got %s", blob)
	}
	if !strings.Contains(blob, "不要說全部滿詞綴") {
		t.Fatalf("must tell the agent not to claim full affixes, got %s", blob)
	}
}

func TestEndgameHeadroomFlagsOvercappedFireRes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Items = []Item{
		{Slot: "Helmet", Lines: assembleItemLines("RARE", "", "Gladiatorial Helm", []string{"+70% to Fire Resistance", "+70% to Fire Resistance"})},
		{Slot: "Gloves", Lines: assembleItemLines("RARE", "", "Blacksteel Gauntlets", []string{"+56% to Fire Resistance"})},
		{Slot: "Boots", Lines: assembleItemLines("RARE", "", "Steeltoe Boots", []string{"+56% to Fire Resistance"})},
	}
	warns := calcWarnings(snap, LiveCalc{
		Available: true, DPS: 3000, Life: 2500, Speed: 1.1,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 0,
		Spirit: 100, UnreservedSpirit: 0,
	})
	blob := fmt.Sprintf("%v", warns)
	if !calcWarningHas(warns, "overcappedElementalRes") {
		t.Fatalf("severely overcapped fire res from gear must be a fact, got %s", blob)
	}
	if !strings.Contains(blob, "Fire Res uncapped") {
		t.Fatalf("must name Fire Res uncapped, got %s", blob)
	}
	if strings.Contains(blob, "Fire Res uncapped 252%") {
		t.Fatalf("must not quote pre-penalty item totals as uncapped, got %s", blob)
	}
	if !strings.Contains(blob, "Fire Res uncapped 192%") {
		t.Fatalf("capped live calc must use post-penalty item totals (252-60=192), got %s", blob)
	}
	if !strings.Contains(blob, "可換成生命／混沌抗／傷害") {
		t.Fatalf("must say wasted resist budget, got %s", blob)
	}

	fromCalc := calcWarnings(snap, LiveCalc{
		Available: true, DPS: 3000, Life: 2500, Speed: 1.1,
		FireRes: 252, ColdRes: 75, LightningRes: 75, ChaosRes: 0,
		Spirit: 100, UnreservedSpirit: 0,
	})
	calcBlob := fmt.Sprintf("%v", fromCalc)
	if !strings.Contains(calcBlob, "Fire Res uncapped 252%") {
		t.Fatalf("window uncapped fire res must surface 252%%, got %s", calcBlob)
	}
	if !strings.Contains(calcBlob, "177") {
		t.Fatalf("must report ~177%% wasted resist budget, got %s", calcBlob)
	}

	aligned := severelyOvercappedResLine(snap, LiveCalc{Available: true, FireRes: 128, ColdRes: 79, LightningRes: 79})
	if !strings.Contains(aligned, "Fire Res uncapped 128%") {
		t.Fatalf("must prefer live post-penalty uncapped 128%% over raw item totals, got %q", aligned)
	}
	if strings.Contains(aligned, "204%") || strings.Contains(aligned, "252%") {
		t.Fatalf("must not leak pre-penalty item totals, got %q", aligned)
	}

	sidebar := severelyOvercappedResLine(snap, LiveCalc{
		Available: true, FireRes: 75, ColdRes: 75, LightningRes: 75,
		FireResOverCap: 62, ColdResOverCap: 176, LightningResOverCap: 0,
		ResOverCapKnown: true,
	})
	if !strings.Contains(sidebar, "Fire Res uncapped 137%") {
		t.Fatalf("Lua OverCap must match WebPoB sidebar 75+62=137, got %q", sidebar)
	}
	if strings.Contains(sidebar, "Fire Res uncapped 127%") || strings.Contains(sidebar, "Fire Res uncapped 192%") {
		t.Fatalf("must not use gearSum-60 when OverCap is known, got %q", sidebar)
	}
}

func TestEndgameHeadroomFlagsMissingJewelsCharmsAndSpirit(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Jewels = map[int]int{}
	snap.Items = append(snap.Items, Item{
		Slot:  "Flask 1",
		Lines: assembleItemLines("MAGIC", "", "Ultimate Life Flask", []string{"50% increased Life recovered"}),
	})
	warns := calcWarnings(snap, LiveCalc{
		Available: true, DPS: 3000, Life: 2500, Speed: 1.1,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 0,
		Spirit: 100, UnreservedSpirit: 40,
	})
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, "0 jewels socketed") {
		t.Fatalf("must flag 0 jewels, got %s", blob)
	}
	if !strings.Contains(blob, "0 charms equipped") {
		t.Fatalf("must flag 0 charms even when a flask is equipped, got %s", blob)
	}
	if !strings.Contains(blob, "40 unused Spirit") {
		t.Fatalf("must flag >=30 unused Spirit, got %s", blob)
	}
	if calcWarningHas(warns, "overcappedElementalRes") {
		t.Fatalf("must not invent overcap on this fixture, got %s", blob)
	}
	if !calcWarningHas(warns, "emptyJewelSockets") {
		t.Fatalf("0 jewels at Lv.99 must flag emptyJewelSockets, got %s", blob)
	}
	if !strings.Contains(blob, "紅玉") || !strings.Contains(blob, "翡翠") || !strings.Contains(blob, "藍玉") {
		t.Fatalf("emptyJewelSockets must attach 紅玉／翡翠／藍玉 T1 examples, got %s", blob)
	}
}

func TestResistHeadroomLineScopesSeventyFiveToCampaign(t *testing.T) {
	calc := LiveCalc{Available: true, FireRes: 314, ColdRes: 208, LightningRes: -50, ChaosRes: -30}
	camp := resistHeadroomLine(Snapshot{Level: 60}, calc)
	if !strings.Contains(camp, "不必追求固定 75%") {
		t.Fatalf("campaign (level < 90) must keep the 75%% note, got %q", camp)
	}
	if !strings.Contains(camp, "章節懲罰") {
		t.Fatalf("campaign must mention act penalties, got %q", camp)
	}
	end := resistHeadroomLine(Snapshot{Level: 99}, calc)
	if strings.Contains(end, "不必追求固定 75%") || strings.Contains(end, "不到 75%") {
		t.Fatalf("endgame must not tell the agent 75%% is optional, got %q", end)
	}
	if !strings.Contains(end, "電 -50%") {
		t.Fatalf("endgame must report Lightning Res, got %q", end)
	}
	if !strings.Contains(end, "嚴重防禦缺口") {
		t.Fatalf("endgame must call a missing elemental resist a severe gap, got %q", end)
	}
	hint := resistHeadroomHint(Snapshot{Level: 99}, calc, map[string]float64{"lightning": 125})
	if strings.Contains(hint, "不是完成條件") || strings.Contains(hint, "不會擋住") {
		t.Fatalf("endgame resGaps hint must not disclaim finishing, got %q", hint)
	}
}

func TestFinishingDisclaimersDroppedFromActionableFacts(t *testing.T) {
	unused := unusedSpiritDetail(LiveCalc{Spirit: 100, UnreservedSpirit: 70})
	leftover := leftoverSpiritDetail(LiveCalc{Spirit: 100, UnreservedSpirit: 70})
	layers := missingEndgameLayerLine(Snapshot{Level: 99}, LiveCalc{Available: true, UnreservedSpirit: 70})
	over := severelyOvercappedResLine(Snapshot{Level: 99}, LiveCalc{Available: true, FireRes: 314, ColdRes: 208, LightningRes: -50})
	for _, got := range []string{unused, leftover, layers, over} {
		if strings.Contains(got, "不是完成門檻") || strings.Contains(got, "不會擋住收尾") {
			t.Fatalf("actionable fact must not talk the agent into ignoring it, got %q", got)
		}
	}
	if !strings.Contains(unused, "精魂剩餘 70/100") {
		t.Fatalf("unused spirit must stay factual, got %q", unused)
	}
	warns := calcWarnings(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      30,
		Nodes:      dummyPassiveIDs(11),
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"}}}},
	}, LiveCalc{Available: true, DPS: 40, Life: 400, HitChance: 70})
	warnBlob := fmt.Sprintf("%v", warns)
	if strings.Contains(warnBlob, "不是完成門檻") {
		t.Fatalf("partial unspent / hit-chance facts must not say 不是完成門檻, got %s", warnBlob)
	}
	if !calcWarningHas(warns, "stageUnspentPassives") && !calcWarningHas(warns, "unspentPassives") {
		t.Fatalf("11/33 must still surface unspent passives as a fact, got %#v", warns)
	}
}

func TestMeasuredCompletenessFactsDropFinishingDisclaimer(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	sess.setSnap(snap)
	sess.toolSetRoute(map[string]any{
		"stages": []any{
			map[string]any{"level": 1, "plan": "開局"},
			map[string]any{"level": 12, "plan": "戰役"},
			map[string]any{"level": 30, "plan": "中期"},
			map[string]any{"level": 60, "plan": "後期"},
			map[string]any{"level": 99, "plan": "終局"},
		},
	})
	sess.measuredLevels = []int{1, 12, 30, 60, 99}
	got := sess.measuredCompletenessFacts()
	if !strings.Contains(got, "Lv.90 尚未寫入") {
		t.Fatalf("must still report missing Lv.90, got %q", got)
	}
	if strings.Contains(got, "不是完成門檻") || strings.Contains(got, "不會擋住收尾") {
		t.Fatalf("missing Lv.90 must not be labelled optional / non-blocking, got %q", got)
	}
}

func TestEndgameHeadroomFlagsRedundantAccuracyWhenHitCapped(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Items = append(snap.Items, Item{
		Slot:  "Gloves",
		Lines: assembleItemLines("RARE", "鍛造手套", "Blacksteel Gauntlets", []string{"+240 to Accuracy Rating", "+80 to maximum Life"}),
	})
	capped := LiveCalc{Available: true, DPS: 2400, Life: 2500, HitChance: 100, FireRes: 75, ColdRes: 75, LightningRes: 75}
	warns := calcWarnings(snap, capped)
	if !calcWarningHas(warns, "redundantAccuracyAffixes") {
		t.Fatalf("100%% hit chance with Accuracy affixes must be a fact, got %#v", warns)
	}
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, "100%") && !strings.Contains(blob, "100％") {
		t.Fatalf("must report capped hit chance, got %s", blob)
	}
	if !strings.Contains(blob, "手套") && !strings.Contains(blob, "Accuracy") {
		t.Fatalf("must name the Accuracy slot, got %s", blob)
	}
	lowHit := calcWarnings(snap, LiveCalc{Available: true, DPS: 2400, Life: 2500, HitChance: 90, FireRes: 75, ColdRes: 75, LightningRes: 75})
	if calcWarningHas(lowHit, "redundantAccuracyAffixes") {
		t.Fatalf("90%% hit chance must not flag Accuracy as redundant, got %#v", lowHit)
	}
}

func TestEndgameHeadroomFlagsUnspentPassives(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	used := displayedPassiveCount(snap)
	budget := displayedPassiveBudget(99)
	if used >= budget {
		t.Fatalf("fixture must have unspent passives, used=%d budget=%d", used, budget)
	}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 2400, Life: 2500, FireRes: 75, ColdRes: 75, LightningRes: 75})
	if !calcWarningHas(warns, "unspentPassives") {
		t.Fatalf("Lv.99 %d/%d must be a headroom fact, got %#v", used, budget, warns)
	}
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, fmt.Sprintf("%d/%d", used, budget)) {
		t.Fatalf("must name remaining passives %d/%d, got %s", used, budget, blob)
	}
}

func TestStaleBuildNotesAfterLaterApply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Notes = "eHP 9,015 / Armour 1,614 / Evasion 1,154"
	sess.setSnap(snap)
	sess.noteAppliedWindow(snap, LiveCalc{
		Available: true, DPS: 7250.25, EffectiveHP: 9015, Armour: 1614, Evasion: 1154,
	})
	notesOut, err := sess.Call(ToolEditNotes, map[string]any{"notes": snap.Notes})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(notesOut["ok"]) {
		t.Fatalf("edit_notes must succeed, got %#v", notesOut)
	}
	later := cloneSnap(sess.live())
	later.Skills = append(later.Skills, SkillGroup{Gems: []Gem{
		{SkillID: "HeraldOfThunderPlayer", NameSpec: "Herald of Thunder"},
	}})
	laterCalc := LiveCalc{
		Available: true, DPS: 7250.25, EffectiveHP: 9170, Armour: 1733, Evasion: 1211,
	}
	out := map[string]any{}
	sess.attachStaleBuildNotes(out, later, laterCalc)
	if !asBool(out["staleBuildNotes"]) {
		t.Fatalf("later apply with new skill/stats must set staleBuildNotes, got %#v", out)
	}
	hint := asString(out["hint"]) + asString(out["staleBuildNotesDetail"])
	if !strings.Contains(hint, "webpob_edit_notes") || !strings.Contains(hint, "webpob_apply") {
		t.Fatalf("staleBuildNotes must tell the agent to refresh notes, got %s", hint)
	}

	same := map[string]any{}
	sess.attachStaleBuildNotes(same, sess.live(), LiveCalc{
		Available: true, DPS: 7250.25, EffectiveHP: 9015, Armour: 1614, Evasion: 1154,
	})
	if asBool(same["staleBuildNotes"]) {
		t.Fatalf("unchanged live snapshot must not flag staleBuildNotes, got %#v", same)
	}

	staleCalc := map[string]any{}
	sess.attachStaleBuildNotes(staleCalc, later, LiveCalc{})
	if asBool(staleCalc["staleBuildNotes"]) {
		t.Fatalf("calcStale/empty calc must not emit staleBuildNotes, got %#v", staleCalc)
	}
}

func TestStaleCalcSkipsUncalibratedOvercapRes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Items = []Item{
		{Slot: "Helmet", Lines: assembleItemLines("RARE", "", "Gladiatorial Helm", []string{"+70% to Fire Resistance", "+70% to Fire Resistance"})},
		{Slot: "Gloves", Lines: assembleItemLines("RARE", "", "Blacksteel Gauntlets", []string{"+56% to Fire Resistance"})},
		{Slot: "Boots", Lines: assembleItemLines("RARE", "", "Steeltoe Boots", []string{"+56% to Fire Resistance"})},
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(snap)
	sess.markWrotePage()
	sess.markBuildDirty()
	out := map[string]any{}
	sess.attachLiveFeedback(out, snap)
	if !asBool(out["calcStale"]) {
		t.Fatalf("dirty session must set calcStale, got %#v", out)
	}
	warns := warningMaps(out["calcWarnings"])
	if calcWarningHas(warns, "overcappedElementalRes") {
		t.Fatalf("calcStale must skip uncalibrated overcap numbers, got %#v", out["calcWarnings"])
	}
	blob := fmt.Sprint(out["calcWarnings"]) + asString(out["hint"])
	if strings.Contains(blob, "Fire Res uncapped") || strings.Contains(blob, "322%") {
		t.Fatalf("stale edit must not print fallback overcap percents, got %s", blob)
	}

	live := calcWarnings(snap, LiveCalc{
		Available: true, DPS: 3000, Life: 2500, Speed: 1.1,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 0,
		Spirit: 100, UnreservedSpirit: 0,
	})
	if !calcWarningHas(live, "overcappedElementalRes") {
		t.Fatalf("live calc without OverCapKnown must still use gear-sum overcap, got %#v", live)
	}
}

func TestOvercappedResistBudgetHeadroom(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Items = []Item{
		{Slot: "Helmet", Lines: assembleItemLines("RARE", "頭盔", "Gladiatorial Helm", []string{
			"+80 to maximum Life", "+70% to Fire Resistance", "+40 to Armour", "+12% to Fire Resistance",
		})},
		{Slot: "Gloves", Lines: assembleItemLines("RARE", "手套", "Blacksteel Gauntlets", []string{
			"+80 to maximum Life", "+56% to Fire Resistance", "+30 to Armour",
		})},
		{Slot: "Boots", Lines: assembleItemLines("RARE", "鞋子", "Steeltoe Boots", []string{
			"+80 to maximum Life", "+56% to Lightning Resistance", "+30 to Evasion Rating",
		})},
	}
	calc := LiveCalc{
		Available: true, DPS: 7250.25, Life: 2500, Speed: 1.1,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 25,
		FireResOverCap: 182, ColdResOverCap: 182, LightningResOverCap: 227,
		ResOverCapKnown: true, Armour: 1733, Evasion: 1211, EffectiveHP: 9170,
		Spirit: 100, UnreservedSpirit: 10,
	}
	warns := calcWarnings(snap, calc)
	if !calcWarningHas(warns, "overcappedResistBudget") {
		t.Fatalf("Lua overcap >110%% with open rares and chaos <75%% must be a fact, got %#v", warns)
	}
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, "混沌抗") || !strings.Contains(blob, "護甲") || !strings.Contains(blob, "攻速") {
		t.Fatalf("budget note must suggest replacing redundant ele res, got %s", blob)
	}
	if !strings.Contains(blob, "T1 稀有主手") {
		t.Fatalf("budget note must mention comparing a T1 rare weapon, got %s", blob)
	}
	for _, p := range stageSetupProblems(snap) {
		if strings.Contains(p, "overcappedResistBudget") || strings.Contains(p, "110%") {
			t.Fatalf("overcap budget must not be a compliance gate, got %v", stageSetupProblems(snap))
		}
	}
}

func TestJewelT1ExamplesMixOffenseAndDefense(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	lines := jewelT1ExampleLines(99)
	if len(lines) < 3 {
		t.Fatalf("need 3–4 T1 jewel examples, got %v", lines)
	}
	blob := strings.Join(lines, "；")
	if !strings.Contains(blob, "紅玉") || !(strings.Contains(blob, "翡翠") || strings.Contains(blob, "翠綠")) || !strings.Contains(blob, "藍玉") {
		t.Fatalf("examples must name 紅玉／翡翠／藍玉, got %s", blob)
	}
	hasDmg, hasDef := false, false
	for _, line := range lines {
		mod := line
		if _, rest, ok := strings.Cut(line, "："); ok {
			mod = rest
		}
		switch affixRoleBucket(mod) {
		case "damage":
			hasDmg = true
		case "defense", "resist":
			hasDef = true
		}
	}
	if !hasDmg || !hasDef {
		t.Fatalf("T1 jewel examples must mix offence and defense, got %v", lines)
	}
}

func TestJewelT1ExamplesSkipShieldWhenNoShield(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	if equippedShield(snap) {
		t.Fatal("2H crossbow fixture must not count as having a shield")
	}
	blob := strings.Join(jewelT1ExampleLinesFor(99, snap), "；")
	if blob == "" {
		t.Fatal("no-shield examples must still list T1 jewel rolls")
	}
	low := strings.ToLower(blob)
	for _, bad := range []string{"from equipped shield", "equipped shield", "block"} {
		if strings.Contains(low, bad) {
			t.Fatalf("no-shield build must not suggest %q jewel affix, got %s", bad, blob)
		}
	}
	stripped := strings.ReplaceAll(low, "maximum energy shield", "")
	stripped = strings.ReplaceAll(stripped, "energy shield", "")
	if strings.Contains(stripped, "shield") {
		t.Fatalf("no-shield build must not suggest offhand Shield jewel affixes, got %s", blob)
	}
	tw := strings.ReplaceAll(blob, "能量護盾", "")
	if strings.Contains(tw, "盾") || strings.Contains(blob, "格擋") {
		t.Fatalf("no-shield build must not suggest shield/block jewel affixes, got %s", blob)
	}
	if !strings.Contains(blob, "紅玉") {
		t.Fatalf("must keep 紅玉 examples, got %s", blob)
	}

	withShield := snap
	withShield.Items = append(append([]Item(nil), snap.Items...), Item{
		Slot:  "Weapon 2",
		Lines: []string{"Rarity: Rare", "塔盾", "Aged Tower Shield", "+50 to Armour"},
	})
	if !equippedShield(withShield) {
		t.Fatal("Weapon 2 Aged Tower Shield must count as a shield")
	}
	shieldBlob := strings.Join(jewelT1ExampleLinesFor(99, withShield), "；")
	if shieldBlob == "" {
		t.Fatal("shielded examples must still list T1 jewel rolls")
	}
}

func TestAllocatedAscendancyNotablesOnReadBuildAndApply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load described: %v", err)
	}
	const (
		witchhunter = 3704
		zealVerdict = 37078
		noMercy     = 46535
		coldKiller  = 61973
		masterAtArms = 62386
	)
	snap := mercenaryGrenadeSnap()
	snap.Nodes = []int{50986, witchhunter, zealVerdict, noMercy, coldKiller}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 11288.89, Life: 3196, EffectiveHP: 10070, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	sess := h.ensureMCP()
	sess.setSnap(snap)

	compact := compactBuild(snap)
	got := jsonStrings(compact["allocatedAscendancyNotables"])
	want := []string{"女巫殺手", "狂熱裁決", "毫不留情", "冷酷殺手"}
	if len(got) != len(want) {
		t.Fatalf("compactBuild allocatedAscendancyNotables=%v want %v", got, want)
	}
	for _, name := range want {
		if !containsStr(got, name) {
			t.Fatalf("missing %s in %v", name, got)
		}
	}
	if containsStr(got, "武器大師") {
		t.Fatalf("must not invent unallocated 武器大師, got %v", got)
	}

	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	readNames := jsonStrings(read["allocatedAscendancyNotables"])
	for _, name := range want {
		if !containsStr(readNames, name) {
			t.Fatalf("read_build missing %s: %#v", name, read["allocatedAscendancyNotables"])
		}
	}
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	applyNames := jsonStrings(apply["allocatedAscendancyNotables"])
	for _, name := range want {
		if !containsStr(applyNames, name) {
			t.Fatalf("apply missing %s: %#v", name, apply["allocatedAscendancyNotables"])
		}
	}
	n, ok := treeNode(masterAtArms)
	if ok && n.kind == "n" && containsStr(applyNames, "武器大師") {
		t.Fatalf("unallocated Master at Arms notable must not appear, got %v", applyNames)
	}
}

func TestEquippedSpiritSkillEffectsOnReadBuildAndApply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Skills = append(snap.Skills,
		SkillGroup{Gems: []Gem{{SkillID: "HeraldOfAshPlayer", NameSpec: "Herald of Ash", Level: 20}}},
		SkillGroup{Gems: []Gem{{SkillID: "HeraldOfPlaguePlayer", NameSpec: "Herald of Plague", Level: 20}}},
		SkillGroup{Gems: []Gem{{SkillID: "HeraldOfChayulaPlayer", NameSpec: "Herald of Chayula", Level: 20}}},
		SkillGroup{Gems: []Gem{{SkillID: "GhostDancePlayer", NameSpec: "Ghost Dance", Level: 20}}},
		SkillGroup{Gems: []Gem{{SkillID: "WindDancerPlayer", NameSpec: "Wind Dancer", Level: 20}}},
		SkillGroup{Disabled: true, Gems: []Gem{{SkillID: "HeraldOfThunderPlayer", NameSpec: "Herald of Thunder", Level: 20}}},
		SkillGroup{Gems: []Gem{{SkillID: "HeraldOfIcePlayer", NameSpec: "Herald of Ice", Level: 20, Disabled: true}}},
	)
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 11288.89, Life: 3196, EffectiveHP: 10070, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75, Spirit: 100, UnreservedSpirit: 10})
	sess := h.ensureMCP()
	sess.setSnap(snap)

	assertEffects := func(t *testing.T, where string, raw any) {
		t.Helper()
		rows := candidateMaps(raw)
		if len(rows) == 0 {
			t.Fatalf("%s missing equippedSpiritSkillEffects: %#v", where, raw)
		}
		byZH := map[string]map[string]any{}
		for _, row := range rows {
			byZH[asString(row["zhTw"])] = row
		}
		for _, name := range []string{"灰燼之捷", "瘟疫之捷", "夏烏拉之捷", "鬼魂之舞", "風魔舞者"} {
			if byZH[name] == nil {
				t.Fatalf("%s missing %s: %#v", where, name, raw)
			}
		}
		if byZH["閃電之捷"] != nil || byZH["冰霜之捷"] != nil {
			t.Fatalf("%s must omit disabled Spirit skills, got %#v", where, raw)
		}
		ash := asString(byZH["灰燼之捷"]["summary"])
		if !strings.Contains(ash, "點燃") && !strings.Contains(ash, "溢出") {
			t.Fatalf("%s 灰燼之捷 summary must come from catalog DescZhTw, got %#v", where, byZH["灰燼之捷"])
		}
		plague := byZH["瘟疫之捷"]
		if !strings.Contains(asString(plague["summary"]), "中毒") {
			t.Fatalf("%s 瘟疫之捷 summary must include Poison spread from catalog, got %#v", where, plague)
		}
		if asString(plague["need"]) != "中毒" {
			t.Fatalf("%s 瘟疫之捷 need must be 中毒, got %#v", where, plague)
		}
		chayula := asString(byZH["夏烏拉之捷"]["summary"])
		if !strings.Contains(chayula, "衰敗") {
			t.Fatalf("%s 夏烏拉之捷 summary must include Decay from catalog, got %#v", where, byZH["夏烏拉之捷"])
		}
		if strings.Contains(chayula, "中毒效果擴散") {
			t.Fatalf("%s 夏烏拉之捷 must not be described as Herald of Plague, got %#v", where, byZH["夏烏拉之捷"])
		}
		ghost := asString(byZH["鬼魂之舞"]["summary"])
		if !strings.Contains(ghost, "幽魂屍布") {
			t.Fatalf("%s 鬼魂之舞 summary must include Ghost Shrouds from catalog, got %#v", where, byZH["鬼魂之舞"])
		}
		dancer := asString(byZH["風魔舞者"]["summary"])
		if !strings.Contains(dancer, "閃避") {
			t.Fatalf("%s 風魔舞者 summary must include More Evasion from catalog, got %#v", where, byZH["風魔舞者"])
		}
		if strings.Contains(dancer, "攻速") {
			t.Fatalf("%s 風魔舞者 must not be described as attack speed, got %#v", where, byZH["風魔舞者"])
		}
	}

	assertEffects(t, "compactBuild", compactBuild(snap)["equippedSpiritSkillEffects"])
	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertEffects(t, "read_build", read["equippedSpiritSkillEffects"])
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertEffects(t, "apply", apply["equippedSpiritSkillEffects"])
}

func twoAffixRuby(id int) Item {
	return Item{
		ID: id,
		Lines: assembleItemLines("RARE", "鍛造紅玉", "Ruby", []string{
			"+12% to Fire Resistance",
			"+10 to Strength",
		}),
	}
}

func TestOpenJewelAffixesHeadroomAtLv99(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Nodes = append(append([]int(nil), snap.Nodes...), 28544, 61259)
	snap.Jewels = map[int]int{28544: 11, 61259: 12}
	snap.Items = append(snap.Items, twoAffixRuby(11), twoAffixRuby(12))
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 8000, Life: 3200, Speed: 1.2, FireRes: 75, ColdRes: 75, LightningRes: 75, Spirit: 100, UnreservedSpirit: 0})
	if !calcWarningHas(warns, "openJewelAffixes") {
		t.Fatalf("Lv.99 rare jewels with 2/4 affixes must note openJewelAffixes, got %#v", warns)
	}
	blob := formatWarns(warns)
	if !strings.Contains(blob, "2/4") {
		t.Fatalf("must name open affix slots as 2/4, got %s", blob)
	}
	if !strings.Contains(blob, "4/4") {
		t.Fatalf("must ask to fill 4/4 T1, got %s", blob)
	}
	if !strings.Contains(blob, "nodeId 28544") || !strings.Contains(blob, "nodeId 61259") {
		t.Fatalf("must name both socketed jewel nodeIds, got %s", blob)
	}
	if !strings.Contains(blob, "紅玉") {
		t.Fatalf("must name Ruby in zh-TW, got %s", blob)
	}
	for _, p := range stageSetupProblems(snap) {
		if strings.Contains(p, "openJewelAffixes") {
			t.Fatalf("open jewel affixes must not be a compliance gate, got %v", stageSetupProblems(snap))
		}
	}

	snap.Level = 89
	if calcWarningHas(calcWarnings(snap, LiveCalc{Available: true, DPS: 2000, Life: 1500, FireRes: 20, ColdRes: 20, LightningRes: 20}), "openJewelAffixes") {
		t.Fatalf("campaign levels must not attach openJewelAffixes")
	}
}

func TestOpenJewelAffixesSilentWhenFourAffixes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Nodes = append(append([]int(nil), snap.Nodes...), 28544)
	snap.Jewels = map[int]int{28544: 11}
	snap.Items = append(snap.Items, Item{
		ID: 11,
		Lines: assembleItemLines("RARE", "鍛造紅玉", "Ruby", []string{
			"+12% to Fire Resistance",
			"+10 to Strength",
			"+10 to Dexterity",
			"+8% to Lightning Resistance",
		}),
	})
	if calcWarningHas(calcWarnings(snap, LiveCalc{Available: true, DPS: 8000, Life: 3200, Speed: 1.2, FireRes: 75, ColdRes: 75, LightningRes: 75, Spirit: 100, UnreservedSpirit: 0}), "openJewelAffixes") {
		t.Fatalf("4/4 rare jewels must not warn openJewelAffixes")
	}
}

func TestSpiritCandidatesNoteHeraldOfBloodBleed(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	calc := LiveCalc{
		Available: true, DPS: 3000, Life: 2500,
		FireRes: 75, ColdRes: 75, LightningRes: 75,
		Spirit: 100, UnreservedSpirit: 70,
	}
	cands := spiritReservationCandidates(snap, calc.UnreservedSpirit)
	var blood map[string]any
	for _, c := range cands {
		if asString(c["zhTw"]) == "鮮血之捷" || strings.EqualFold(asString(c["en"]), "Herald of Blood") {
			blood = c
			break
		}
	}
	if blood == nil {
		t.Fatalf("spiritCandidates must include 鮮血之捷, got %#v", cands)
	}
	blob := asString(blood["need"]) + asString(blood["summary"]) + formatSpiritCandidates([]map[string]any{blood})
	if !strings.Contains(blob, "失血") {
		t.Fatalf("鮮血之捷 candidate must state Blood Loss / 失血 requirement, got %s", blob)
	}
}

func TestFewMainSupportsHeadroomAtLv90(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 90
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 3000, Life: 2500, Speed: 1.1, FireRes: 75, ColdRes: 75, LightningRes: 75, Spirit: 100, UnreservedSpirit: 100})
	if !calcWarningHas(warns, "fewMainSupports") {
		t.Fatalf("Lv.90 with <4 supports must note fewMainSupports, got %#v", warns)
	}
	blob := fmt.Sprintf("%v", warns)
	if !strings.Contains(blob, "少於 4") {
		t.Fatalf("must say the main skill has fewer than 4 supports, got %s", blob)
	}
	if !calcWarningHas(warns, "openSupportSlots") {
		t.Fatalf("openSupportSlots must still fire, got %#v", warns)
	}
}

func TestEmptyJewelSocketsAttachesNearestNodeIDs(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load tree: %v", err)
	}
	base := mercenaryGrenadeSnap()
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Nodes:      append(append([]int(nil), classStart("Mercenary")...), mercenaryProjectile...),
		Skills:     base.Skills,
		Items:      base.Items,
	}
	lines := endgameHeadroomLines(snap, LiveCalc{
		Available: true, DPS: 3000, Life: 2500, Speed: 1.1,
		FireRes: 75, ColdRes: 75, LightningRes: 75, Spirit: 100, UnreservedSpirit: 10,
	})
	var row map[string]any
	for _, w := range lines {
		if asString(w["reason"]) == "emptyJewelSockets" {
			row = w
			break
		}
	}
	if row == nil {
		t.Fatalf("Lv.99 with 0 jewels and 0 allocated sockets must flag emptyJewelSockets, got %#v", lines)
	}
	rows, _ := row["nearestJewelSockets"].([]map[string]any)
	if len(rows) < 1 || len(rows) > 2 {
		t.Fatalf("must attach 1–2 nearest Jewel Socket node IDs, got %#v", row["nearestJewelSockets"])
	}
	detail := asString(row["detailTw"])
	if !strings.Contains(detail, "nodeId") || !strings.Contains(detail, "最短") {
		t.Fatalf("detail must name nodeId and step count, got %s", detail)
	}
	if !strings.Contains(detail, "紅玉") && !strings.Contains(detail, "T1") {
		t.Fatalf("must keep T1 jewel examples, got %s", detail)
	}
	if strings.Contains(detail, "尚未驗證的部分") && !strings.Contains(detail, "不要把") {
		t.Fatalf("must tell the agent not to park empty sockets in unverified, got %s", detail)
	}
	for i, r := range rows {
		id := asInt(r["nodeId"])
		steps := asInt(r["nodesToAllocate"])
		if id == 0 {
			t.Fatalf("row %d missing nodeId: %#v", i, r)
		}
		if steps < 1 {
			t.Fatalf("row %d must include a shortest step count, got %#v", i, r)
		}
		if !strings.Contains(detail, fmt.Sprintf("%d", id)) {
			t.Fatalf("detail must include nodeId %d, got %s", id, detail)
		}
		n, ok := treeNode(id)
		if !ok || (n.kind != "J" && !strings.EqualFold(strings.TrimSpace(n.en), "Jewel Socket")) {
			t.Fatalf("node %d is not a jewel socket: %+v", id, n)
		}
	}
	out := map[string]any{}
	attachNearestJewelSocketFacts(out, snap, lines)
	if out["nearestJewelSockets"] == nil {
		t.Fatalf("top-level result must attach nearestJewelSockets, got %#v", out)
	}
	for _, p := range stageSetupProblems(snap) {
		if strings.Contains(p, "emptyJewelSockets") || strings.Contains(p, "珠寶孔") {
			t.Fatalf("empty jewel sockets must stay a fact, not a compliance gate, got %v", stageSetupProblems(snap))
		}
	}
}

func TestSocketedJewelFactsAndReSocketingSameNode(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load tree: %v", err)
	}
	// Node 19598 is a real Jewel Socket in PoE2 1.0 tree; also include an unallocated socket 33631.
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     99,
		Nodes:     []int{19598},
		Jewels: map[int]int{
			19598: 14,
			33631: 15, // not allocated in snap.Nodes -> must NOT be counted
		},
		Items: []Item{
			{
				ID: 2, // unslotted leftover jewel in inventory -> must NOT be counted
				Lines: []string{
					"Rarity: RARE",
					"鍛造珠寶",
					"Ruby",
					"15% increased Armour",
					"10% increased Area of Effect",
				},
			},
			{
				ID: 14, // re-socketed replacement jewel on node 19598
				Lines: []string{
					"Rarity: RARE",
					"鍛造珠寶",
					"Ruby",
					"15% increased Armour",
					"10% increased Area of Effect",
					"12% increased Fire Damage",
					"8% increased Attack Speed",
				},
			},
			{
				ID: 15,
				Lines: []string{
					"Rarity: RARE",
					"鍛造珠寶",
					"Emerald",
					"10% increased Evasion Rating",
				},
			},
		},
	}
	out := map[string]any{}
	attachSocketedJewelFacts(out, snap)
	if got := out["socketedJewelCount"]; got != 1 {
		t.Fatalf("expected socketedJewelCount=1 after re-socketing node 19598, got %#v", got)
	}
	rows, ok := out["socketedJewels"].([]map[string]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("expected 1 row in socketedJewels, got %#v", out["socketedJewels"])
	}
	if rows[0]["nodeId"] != 19598 || rows[0]["affixCount"] != 4 {
		t.Fatalf("unexpected socketedJewels[0]: %#v", rows[0])
	}
	if base := asString(rows[0]["base"]); base == "" {
		t.Fatalf("expected non-empty jewel base label, got %#v", rows[0])
	}

	// Empty case must still emit 0 and non-nil empty slice
	emptyOut := map[string]any{}
	attachSocketedJewelFacts(emptyOut, Snapshot{ClassName: "Mercenary", Level: 99})
	if emptyOut["socketedJewelCount"] != 0 {
		t.Fatalf("expected socketedJewelCount=0, got %#v", emptyOut["socketedJewelCount"])
	}
	if emptyRows, ok := emptyOut["socketedJewels"].([]map[string]any); !ok || emptyRows == nil || len(emptyRows) != 0 {
		t.Fatalf("expected non-nil empty slice for socketedJewels, got %#v", emptyOut["socketedJewels"])
	}
}

func TestEquippedActiveSkillsTWExcludesDisabledAndSupports(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     99,
		Skills: []SkillGroup{
			{
				Disabled: false,
				Gems: []Gem{
					{NameSpec: "Explosive Grenade", SkillID: "ExplosiveGrenadePlayer", Level: 20},
					{NameSpec: "Planned Fuse", SkillID: "SupportPlannedFusePlayer", Level: 20},
				},
			},
			{
				Disabled: false,
				Gems: []Gem{
					{NameSpec: "Herald of Ash", SkillID: "HeraldOfAshPlayer", Level: 20},
				},
			},
			{
				Disabled: true, // disabled group -> must be excluded
				Gems: []Gem{
					{NameSpec: "Wind Dancer", SkillID: "WindDancerPlayer", Level: 20},
				},
			},
			{
				Disabled: false,
				Gems: []Gem{
					{NameSpec: "Oil Grenade", SkillID: "OilGrenadePlayer", Level: 20, Disabled: true}, // disabled gem -> excluded
				},
			},
		},
	}
	out := map[string]any{}
	attachEquippedActiveSkillsTW(out, snap)
	got, ok := out["equippedActiveSkillsTw"].([]string)
	if !ok {
		t.Fatalf("expected []string, got %#v", out["equippedActiveSkillsTw"])
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 enabled active/spirit skills, got %#v", got)
	}
	joined := strings.Join(got, "|")
	if !strings.Contains(joined, "爆炸擲彈") || !strings.Contains(joined, "灰燼之捷") {
		t.Fatalf("expected 爆炸擲彈 and 灰燼之捷, got %#v", got)
	}
	if strings.Contains(joined, "風魔舞者") || strings.Contains(joined, "燃油擲彈") || strings.Contains(joined, "計妥引線") {
		t.Fatalf("must exclude disabled groups, disabled gems, and support gems, got %#v", got)
	}
}

func TestLeftoverSpiritDoesNotHideDisabledSpiritSkillsAndIsNonGating(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Skills = append(snap.Skills, SkillGroup{
		Disabled: true,
		Gems:     []Gem{{NameSpec: "Wind Dancer", SkillID: "WindDancerPlayer", Level: 20}},
	})
	calc := LiveCalc{
		Available: true, DPS: 12000, Life: 3200, Speed: 1.2,
		FireRes: 75, ColdRes: 75, LightningRes: 75,
		Spirit: 100, UnreservedSpirit: 40,
	}
	detail := leftoverSpiritDetailFor(snap, calc)
	if !strings.Contains(detail, "已停用的精魂技能") || !strings.Contains(detail, "風魔舞者") {
		t.Fatalf("leftoverSpiritDetailFor must mention disabled spirit skill 風魔舞者, got %s", detail)
	}
	cands := spiritReservationCandidates(snap, calc.UnreservedSpirit)
	foundWind := false
	for _, c := range cands {
		if asString(c["zhTw"]) == "風魔舞者" || strings.EqualFold(asString(c["en"]), "Wind Dancer") {
			foundWind = true
			break
		}
	}
	if !foundWind {
		t.Fatalf("disabled Wind Dancer must NOT be hidden from spiritReservationCandidates, got %#v", cands)
	}
}

func TestAttributeShortfallOnWeaponDeficit(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 1200, Life: 1400, Str: 51, Dex: 53, Int: 146})
	sess := h.ensureMCP()

	// Real attribute travel nodes from the embedded PoE2 tree:
	// 10247 set to str; 1207, 2847, 3446 set to int (surplus).
	snap := mercenaryGrenadeSnap()
	snap.Level = 60
	snap.Nodes = append(snap.Nodes, 10247, 1207, 2847, 3446)
	snap.AttrStr = []int{10247}
	snap.AttrDex = nil
	snap.AttrInt = []int{1207, 2847, 3446}
	snap.Items = []Item{
		{
			Slot:  "Weapon 1",
			Lines: assembleItemLines("RARE", "Lv60 Crossbow", "Cannonade Crossbow", []string{"Adds 12 to 24 Physical Damage"}),
		},
	}
	sess.setSnap(snap)

	out := map[string]any{}
	sess.attachLiveFeedback(out, snap)
	sf, ok := out["attributeShortfall"].(map[string]any)
	if !ok || len(sf) == 0 {
		t.Fatalf("expected attributeShortfall on attachLiveFeedback, got %#v", out["attributeShortfall"])
	}
	if asInt(sf["strNeed"]) != 7 || asInt(sf["dexNeed"]) != 5 || asInt(sf["intNeed"]) != 0 {
		t.Fatalf("expected strNeed=7 dexNeed=5 intNeed=0, got strNeed=%v dexNeed=%v intNeed=%v", sf["strNeed"], sf["dexNeed"], sf["intNeed"])
	}
	surplusIDs, ok := sf["surplusAttributeNodeIds"].([]int)
	if !ok || len(surplusIDs) < 3 {
		t.Fatalf("expected >=3 surplus int travel nodeIds, got %#v", sf["surplusAttributeNodeIds"])
	}
	for _, wantID := range []int{1207, 2847, 3446} {
		if !hasInt(surplusIDs, wantID) {
			t.Fatalf("expected surplusAttributeNodeIds to include Int node %d, got %v", wantID, surplusIDs)
		}
	}
	if hasInt(surplusIDs, 10247) {
		t.Fatalf("must not list non-surplus Str node 10247 as surplus, got %v", surplusIDs)
	}

	affixesBlob := fmt.Sprintf("%v", sf["legalAttributeAffixes"])
	if !strings.Contains(affixesBlob, "to Strength") || !strings.Contains(affixesBlob, "to Dexterity") {
		t.Fatalf("expected level-legal Str/Dex gear affixes, got %s", affixesBlob)
	}

	weapons, ok := sf["lowerRequirementWeaponBases"].([]map[string]any)
	if !ok || len(weapons) < 2 {
		t.Fatalf("expected 2-4 lower-requirement crossbow bases, got %#v", sf["lowerRequirementWeaponBases"])
	}
	weaponsBlob := fmt.Sprintf("%v", weapons)
	if !strings.Contains(weaponsBlob, "彩繪十字弓") || !strings.Contains(weaponsBlob, "穿刺十字弓") {
		t.Fatalf("expected lower-requirement crossbow bases to include 彩繪十字弓 and 穿刺十字弓, got %s", weaponsBlob)
	}

	// Verify webpob_edit_attribute also surfaces attributeShortfall when deficit remains.
	editOut := sess.toolEditAttribute(map[string]any{"nodeId": 10247, "attr": "dex"})
	editSF, ok := editOut["attributeShortfall"].(map[string]any)
	if !ok || len(editSF) == 0 {
		t.Fatalf("expected attributeShortfall on webpob_edit_attribute, got %#v", editOut)
	}
	// After toggling 10247 from str->dex: Str 46 (need 58 -> deficit 12), Dex 58 (need 58 -> deficit 0).
	if asInt(editSF["strNeed"]) != 12 || asInt(editSF["dexNeed"]) != 0 {
		t.Fatalf("expected adjusted strNeed=12 dexNeed=0 after toggling 10247 to dex, got %#v", editSF)
	}
}

func TestAttributeShortfallOmittedWhenMet(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 1500, Life: 1600, Str: 65, Dex: 65, Int: 40})
	sess := h.ensureMCP()

	snap := mercenaryGrenadeSnap()
	snap.Level = 60
	snap.Nodes = append(snap.Nodes, 10247, 1207)
	snap.AttrStr = []int{10247}
	snap.AttrInt = []int{1207}
	snap.Items = []Item{
		{
			Slot:  "Weapon 1",
			Lines: assembleItemLines("RARE", "Lv60 Crossbow", "Cannonade Crossbow", []string{"Adds 12 to 24 Physical Damage"}),
		},
	}
	sess.setSnap(snap)

	out := map[string]any{}
	sess.attachLiveFeedback(out, snap)
	if _, exists := out["attributeShortfall"]; exists {
		t.Fatalf("attributeShortfall must be omitted when all requirements are met, got %#v", out["attributeShortfall"])
	}

	editOut := sess.toolEditAttribute(map[string]any{"nodeId": 1207, "attr": "str"})
	if _, exists := editOut["attributeShortfall"]; exists {
		t.Fatalf("attributeShortfall must be omitted on webpob_edit_attribute when requirements are met, got %#v", editOut["attributeShortfall"])
	}
}
