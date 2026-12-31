package webpob

import (
	"encoding/json"
	"strings"
	"testing"
)

func disabledAshSnap() Snapshot {
	snap := mercenaryGrenadeSnap()
	snap.Skills = append(snap.Skills,
		SkillGroup{
			Disabled: true,
			Gems: []Gem{{
				SkillID:  "HeraldOfAshPlayer",
				NameSpec: "Herald of Ash",
				Level:    20,
				Quality:  20,
			}},
		},
		SkillGroup{
			Gems: []Gem{{
				SkillID:  "HeraldOfIcePlayer",
				NameSpec: "Herald of Ice",
				Level:    20,
				Quality:  20,
			}},
		},
	)
	return snap
}

func TestSpiritOverReservedWhenUnreservedNegativeDespiteDisabledSkill(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	snap := disabledAshSnap()
	calc := LiveCalc{
		Available: true, DPS: 2000, Life: 3200, EffectiveHP: 9000,
		Spirit: 100, UnreservedSpirit: -20,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 40,
	}
	if !spiritOverReserved(snap, calc) {
		t.Fatal("live Spirit 120/100 remaining -20 must flag spiritOverReserved even with disabled 灰燼之捷")
	}
	detail := spiritOverReservedDetail(snap, calc)
	for _, want := range []string{"120", "100", "-20", "灰燼之捷", "停用"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("detail must include %q, got %q", want, detail)
		}
	}
	if !strings.Contains(detail, "冰霜之捷") && !strings.Contains(detail, "目前啟用") {
		t.Fatalf("detail must name enabled vs disabled spirit skills, got %q", detail)
	}

	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, calc)
	sess := h.ensureMCP()
	sess.setSnap(snap)
	sess.markCalcFresh()
	out, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("apply must still write, got %#v", out)
	}
	if asBool(out["compliant"]) {
		t.Fatalf("over-reserved spirit must be compliant=false, got %#v", out)
	}
	if !asBool(out["spiritOverReserved"]) && !calcWarningHas(asWarningMaps(out["calcWarnings"]), "spiritOverReserved") {
		t.Fatalf("apply must surface spiritOverReserved, got %#v", out)
	}
	probs := asStrings(out["complianceProblems"])
	blob := strings.Join(probs, "；") + asString(out["hint"])
	if !strings.Contains(blob, "精魂超額保留") || !strings.Contains(blob, "120") || !strings.Contains(blob, "100") {
		t.Fatalf("compliance problem must quote reserved/total, got %q out=%#v", blob, out)
	}
	if non := sess.appliedNoncompliantList(); len(non) == 0 || non[0] != snap.Level {
		t.Fatalf("noncompliant apply must be listed, got %v", non)
	}
}

func TestUnmeasuredRouteStagesIncludesLevel90(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	out := sess.toolSetRoute(map[string]any{
		"stages": []any{
			map[string]any{"level": 12, "plan": "十字弓過渡"},
			map[string]any{"level": 30, "plan": "換成擲彈"},
			map[string]any{"level": 90, "plan": "後期戰役"},
			map[string]any{"level": 99, "plan": "終局擲彈"},
		},
	})
	if !asBool(out["ok"]) {
		t.Fatalf("set_route must succeed, got %#v", out)
	}
	sess.noteMeasuredStage(99, 2000)
	sess.noteMeasuredStage(12, 10)
	sess.noteMeasuredStage(30, 40)
	got := sess.unmeasuredRouteStages()
	if len(got) != 1 || got[0] != 90 {
		t.Fatalf("Lv.90 on the route and missing from measuredLevels must be listed, got %v", got)
	}
	hint := sess.inspectWorkHint()
	if !strings.Contains(hint, "尚未列入") || !strings.Contains(hint, "90") {
		t.Fatalf("inspect hint must factually list unmeasured 90, got %q", hint)
	}
	if strings.Contains(hint, "請對 unmeasuredRouteStages") || strings.Contains(hint, "請立刻 webpob_edit_level") {
		t.Fatalf("unmeasured list must stay factual, got %q", hint)
	}
}

func TestDisabledSkillsMarkedInApplyAuditReadAndSpeak(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 1800, Life: 3000, EffectiveHP: 8000,
		Spirit: 100, UnreservedSpirit: 40,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 40,
	})
	sess := h.ensureMCP()
	snap := disabledAshSnap()
	sess.setSnap(snap)
	sess.markCalcFresh()

	groups := skillGroupsJSON(snap)
	foundDisabled := false
	for _, g := range groups {
		tw := asString(g["activeTw"])
		if strings.Contains(tw, "灰燼之捷") {
			foundDisabled = true
			if asBool(g["enabled"]) {
				t.Fatalf("disabled 灰燼之捷 must not be enabled=true, got %#v", g)
			}
			if !strings.Contains(tw, "停用") {
				t.Fatalf("activeTw must mark 停用, got %#v", g)
			}
		}
	}
	if !foundDisabled {
		t.Fatalf("skillGroupsJSON must include disabled 灰燼之捷, got %#v", groups)
	}

	line := formatStageSpeakLine(99, snap, LiveCalc{Available: true, DPS: 1800, Life: 3000})
	if !strings.Contains(line, "灰燼之捷") || !strings.Contains(line, "停用") {
		t.Fatalf("formatStageSpeakLine must mark disabled skill 停用, got %s", line)
	}

	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !skillGroupsJSONHasDisabledAsh(apply["skillGroups"]) {
		t.Fatalf("apply must expose disabled 灰燼之捷, got %#v", apply["skillGroups"])
	}

	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !skillGroupsJSONHasDisabledAsh(read["skillGroups"]) {
		t.Fatalf("read_build must expose disabled 灰燼之捷, got %#v", read["skillGroups"])
	}

	audit, err := sess.Call(ToolAuditBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !skillGroupsJSONHasDisabledAsh(audit["skillGroups"]) {
		t.Fatalf("audit must expose disabled 灰燼之捷, got %#v", audit["skillGroups"])
	}

	speak := sess.closingWindowSpeakNote()
	if !strings.Contains(speak, "灰燼之捷") || !strings.Contains(speak, "停用") {
		t.Fatalf("wrap-up must list 灰燼之捷 as 停用, got %s", speak)
	}
	idx := strings.Index(speak, "灰燼之捷")
	if idx >= 0 {
		window := speak[idx:]
		if i := strings.Index(window, "。"); i > 0 {
			window = window[:i]
		}
		if !strings.Contains(window, "停用") {
			t.Fatalf("灰燼之捷 must not be reported as active, got %s", speak)
		}
	}

	sess.noteAppliedCompliance(60, false)
	sess.noteMeasuredStage(99, 1800)
	sess.noteMeasuredStage(12, 10)
	facts := sess.finalWindowSpeakFacts()
	if !containsInt(asInts(facts["measuredLevels"]), 99) {
		t.Fatalf("measuredLevels must keep passed stages, got %#v", facts["measuredLevels"])
	}
	if !containsInt(asInts(facts["appliedNoncompliantLevels"]), 60) {
		t.Fatalf("appliedNoncompliantLevels must list compliant=false applies, got %#v", facts["appliedNoncompliantLevels"])
	}
	wrap := sess.closingWindowSpeakNote()
	if !strings.Contains(wrap, "已套用但不合規") || !strings.Contains(wrap, "60") {
		t.Fatalf("wrap-up must separate noncompliant applies from measuredLevels, got %s", wrap)
	}
}

func skillGroupsJSONHasDisabledAsh(v any) bool {
	var rows []map[string]any
	switch t := v.(type) {
	case []map[string]any:
		rows = t
	case []any:
		for _, row := range t {
			if m, ok := row.(map[string]any); ok {
				rows = append(rows, m)
			}
		}
	}
	for _, g := range rows {
		tw := asString(g["activeTw"]) + asString(g["active"])
		if strings.Contains(tw, "灰燼之捷") || strings.Contains(tw, "HeraldOfAsh") || strings.Contains(tw, "Herald of Ash") {
			return strings.Contains(asString(g["activeTw"]), "停用") && !asBool(g["enabled"])
		}
	}
	return false
}

func containsInt(vals []int, want int) bool {
	for _, v := range vals {
		if v == want {
			return true
		}
	}
	return false
}

func TestIdenticalFailingSupportCallNotice(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	args := map[string]any{"skill": "Explosive Grenade", "support": "Ballistae Support"}
	first := sess.runMCPTool(ToolEditSupport, args, "")
	if asBoolJSON(first) {
		t.Fatalf("Ballistae Support must fail, got %s", first)
	}
	if strings.Contains(first, "已連續失敗") {
		t.Fatalf("first failure must not claim a repeat, got %s", first)
	}
	if !strings.Contains(first, "suggestedSupports") && !strings.Contains(first, "compatibleSupports") {
		t.Fatalf("first failure should still return candidates, got %s", first)
	}

	second := sess.runMCPTool(ToolEditSupport, args, "")
	if !strings.Contains(second, "已連續失敗 2 次") {
		t.Fatalf("second identical failure must prepend a factual notice, got %s", second)
	}
	if !strings.Contains(second, "Ballistae") && !strings.Contains(second, ToolEditSupport) {
		t.Fatalf("notice must name the repeated tool, got %s", second)
	}
	if !strings.Contains(second, "suggestedSupports") && !strings.Contains(second, "可用候選") {
		t.Fatalf("notice must highlight returned candidates, got %s", second)
	}

	third := sess.runMCPTool(ToolEditSupport, args, "")
	if !strings.Contains(third, "已連續失敗 3 次") {
		t.Fatalf("third identical failure must keep counting, got %s", third)
	}
	if strings.Contains(third, "consecutiveFailedTool") && !strings.Contains(third, `"ok":false`) {
		t.Fatalf("must not replace the real tool error with a host gate, got %s", third)
	}

	okOut := sess.runMCPTool(ToolEditSupport, map[string]any{"skill": "Explosive Grenade", "support": "Payload"}, "")
	if strings.Contains(okOut, "已連續失敗") {
		t.Fatalf("a different successful call must clear the streak, got %s", okOut)
	}
}

func asBoolJSON(text string) bool {
	i := strings.Index(text, "{")
	if i < 0 {
		return false
	}
	obj := map[string]any{}
	dec := json.NewDecoder(strings.NewReader(text[i:]))
	if err := dec.Decode(&obj); err != nil {
		return false
	}
	return asBool(obj["ok"])
}
