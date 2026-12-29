package webpob

import (
	"context"
	"strings"
	"testing"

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
			{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "爆炸擲彈弩", "Crossbow"}},
			{Slot: "Helmet", Lines: []string{"Rarity: Rare", "傭兵頭盔"}},
			{Slot: "Body Armour", Lines: []string{"Rarity: Rare", "傭兵胸甲"}},
			{Slot: "Gloves", Lines: []string{"Rarity: Rare", "傭兵手套"}},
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
	} {
		if !strings.Contains(modelSystemPrompt, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
}
