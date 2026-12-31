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

func rejectedWriteBoilerplate(out map[string]any) []string {
	var hit []string
	for _, k := range []string{"appliedWindow", "writtenGearTier", "summary", "gearTiers", "emptySlots", "campaignGear", "calc", "skillGroups"} {
		if _, ok := out[k]; ok {
			hit = append(hit, k)
		}
	}
	blob := asString(out["hint"]) + " " + asString(out["error"])
	for _, s := range []string{"珠寶插槽", "還沒點珠寶孔", "還沒配藥劑", "還沒試過任何傳奇", "emptyJewelSockets", "flasksMissing", "uniquesUnexplored"} {
		if strings.Contains(blob, s) {
			hit = append(hit, s)
		}
	}
	return hit
}

func TestRejectedEquipmentTooManySuffixesIsCompact(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Amulet",
		"base":   "Gold Amulet",
		"rarity": "Rare",
		"lines": []any{
			"+12% to Fire Resistance",
			"+12% to Cold Resistance",
			"+12% to Lightning Resistance",
			"+12% to Chaos Resistance",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("4 suffixes must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "tooManySuffixes" {
		t.Fatalf("reason=%q want tooManySuffixes, got %#v", asString(out["reason"]), out)
	}
	if len(asStrings(out["prefixLines"]))+len(asStrings(out["suffixLines"])) == 0 {
		t.Fatalf("must keep prefixLines/suffixLines, got %#v", out)
	}
	if len(asStrings(out["legalSuffixes"]))+len(asStrings(out["legalPrefixes"])) == 0 {
		t.Fatalf("must keep legal prefix/suffix candidates, got %#v", out)
	}
	if hit := rejectedWriteBoilerplate(out); len(hit) > 0 {
		t.Fatalf("rejected write must not attach full-build boilerplate %v, got %#v", hit, out)
	}
	raw, _ := json.Marshal(out)
	if len(raw) > 2048 {
		t.Fatalf("rejected write payload %d bytes want ≤2048, got %s", len(raw), raw)
	}
}

func TestRejectedSupportUnknownIsCompact(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditSupport, map[string]any{
		"skill":   "Explosive Grenade",
		"support": "InventedSupportXYZ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("unknown support must fail, got %#v", out)
	}
	if asString(out["reason"]) != "unknownSupport" {
		t.Fatalf("reason=%q want unknownSupport, got %#v", asString(out["reason"]), out)
	}
	if len(asStrings(out["suggestedSupports"]))+len(asStrings(out["compatibleSupports"])) == 0 {
		t.Fatalf("must keep suggestedSupports, got %#v", out)
	}
	if hit := rejectedWriteBoilerplate(out); len(hit) > 0 {
		t.Fatalf("rejected write must not attach full-build boilerplate %v, got %#v", hit, out)
	}
	raw, _ := json.Marshal(out)
	if len(raw) > 2048 {
		t.Fatalf("rejected write payload %d bytes want ≤2048, got %s", len(raw), raw)
	}
}

func TestHintDoesNotDuplicateComplianceLines(t *testing.T) {
	line := "力量不足（目前 11，需求 80）：Helmet 需要 80 力量。請點力量旅行節點或改詞綴／底材。"
	got := dedupeHintText(line + " 這次檢查不合規：" + line + "；" + line)
	if n := strings.Count(got, "力量不足（目前 11，需求 80）：Helmet 需要 80 力量"); n != 1 {
		t.Fatalf("dedupeHintText kept %d copies, got %q", n, got)
	}

	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 2000, Life: 3200, EffectiveHP: 9000,
		Str: 11, Dex: 11, Int: 7,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 40,
	})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Items = []Item{
		{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "破城弩", "Siege Crossbow"}},
		{Slot: "Helmet", Lines: []string{"Rarity: Rare", "衛士之盔", "Gladiatorial Helm"}},
		{Slot: "Body Armour", Lines: []string{"Rarity: Rare", "瓦爾胸甲", "Vaal Cuirass"}},
		{Slot: "Gloves", Lines: []string{"Rarity: Rare", "瓦爾護手", "Vaal Gauntlets"}},
		{Slot: "Boots", Lines: []string{"Rarity: Rare", "瓦爾脛甲", "Vaal Greaves"}},
		{Slot: "Belt", Lines: []string{"Rarity: Rare", "重革腰帶", "Heavy Belt"}},
	}
	sess.setSnap(snap)
	sess.markCalcFresh()
	calc := sessionCalc(sess)
	probs := sess.stageSetupProblemsWithCalc(snap, calc)
	out := map[string]any{"ok": true, "hint": strings.Join(probs, "。") + "。"}
	sess.attachStageFitCalc(out, snap, calc)
	hint := dedupeHintText(asString(out["hint"]))
	for _, p := range probs {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if n := strings.Count(hint, p); n > 1 {
			t.Fatalf("compliance line %q appears %d times in hint %q", p, n, hint)
		}
	}

	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(read["ok"]) {
		t.Fatalf("read_build must succeed, got %#v", read)
	}
	liveHint := asString(read["hint"])
	for _, p := range asStrings(read["complianceProblems"]) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if n := strings.Count(liveHint, p); n > 1 {
			t.Fatalf("live hint duplicated %q (%d times): %q", p, n, liveHint)
		}
	}
	if liveHint != "" {
		if got := dedupeHintText(liveHint); strings.Count(got, "力量不足") < strings.Count(liveHint, "力量不足") {
			t.Fatalf("live hint still has duplicate 力量不足 clauses: %q", liveHint)
		}
	}
}

func TestLv60OneUnspentPassiveIsNotComplianceFail(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 60
	budget := displayedPassiveBudget(60)
	if budget != 75 {
		t.Fatalf("lv60 budget=%d want 75", budget)
	}
	snap.Nodes = campaignFillNodes(74)
	if displayedPassiveCount(snap) != 74 {
		t.Fatalf("passives=%d want 74/75", displayedPassiveCount(snap))
	}
	if unspentPassiveCount(snap) != 1 {
		t.Fatalf("unspent=%d want 1", unspentPassiveCount(snap))
	}
	for _, p := range stageSetupProblems(snap) {
		if strings.Contains(p, "沒花") {
			t.Fatalf("lv60 74/75 must not fail compliance for 1 unspent passive, got %v", stageSetupProblems(snap))
		}
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 800, Life: 1800,
		FireRes: 20, ColdRes: 10, LightningRes: -35,
		Str: 80, Dex: 80, Int: 40,
	})
	sess := h.ensureMCP()
	sess.setSnap(snap)
	sess.markCalcFresh()
	out, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range asStrings(out["complianceProblems"]) {
		if strings.Contains(p, "沒花") {
			t.Fatalf("complianceProblems must not list 1 unspent passive, got %v", out["complianceProblems"])
		}
	}
	blob := asString(out["hint"])
	for _, w := range warningMaps(out["calcWarnings"]) {
		blob += asString(w["detailTw"])
	}
	if !strings.Contains(blob, "未花") && !strings.Contains(blob, "74/75") && !calcWarningHas(warningMaps(out["calcWarnings"]), "stageUnspentPassives") {
		t.Fatalf("1 unspent passive must still be reported as a fact, got %#v", out)
	}
}

func TestAppliedNoncompliantVisibleAfterReturnTo99(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	calc99 := LiveCalc{
		Available: true, DPS: 15000, Life: 3800, EffectiveHP: 13100,
		Armour: 6000, Evasion: 3600, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 20,
		Spirit: 100, UnreservedSpirit: 70,
	}
	h.ReportLiveCalc(0, 1, calc99)
	sess := h.ensureMCP()

	lv60 := mercenaryGrenadeSnap()
	lv60.Level = 60
	lv60.Items = append(lv60.Items, Item{
		Slot:  "Amulet",
		Lines: assembleItemLines("RARE", "琥珀護身符", "Amber Amulet", []string{"+10 to maximum Life"}),
	})
	sess.saveStageSnap(60, lv60)
	sess.saveStageCalc(60, LiveCalc{
		Available: true, DPS: 800, Life: 1800, EffectiveHP: 2500,
		FireRes: 40, ColdRes: 30, LightningRes: -17, ChaosRes: 0,
	})
	lv99 := mercenaryGrenadeSnap()
	lv99.Level = 99
	sess.setSnap(lv99)
	sess.markWrotePage()
	sess.toolSetRoute(map[string]any{
		"stages": []any{
			map[string]any{"level": 1, "plan": "爆炸擲彈開局"},
			map[string]any{"level": 12, "plan": "戰役"},
			map[string]any{"level": 30, "plan": "中期"},
			map[string]any{"level": 60, "plan": "後期"},
			map[string]any{"level": 99, "plan": "終局"},
		},
	})
	sess.noteAppliedCompliance(60, false)
	sess.noteMeasuredStage(60, 800)
	sess.noteMeasuredStage(99, 15000)
	sess.noteMeasuredStage(1, 12)
	sess.noteMeasuredStage(12, 40)
	sess.markCalcFresh()

	inspect := sess.inspectWorkHint()
	if !strings.Contains(inspect, "已量測等級") {
		t.Fatalf("inspect must still list measured levels, got %q", inspect)
	}
	if !strings.Contains(inspect, "60") || !strings.Contains(inspect, "compliant=false") {
		t.Fatalf("inspect must keep Lv.60 compliant=false visible after returning to 99, got %q", inspect)
	}

	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	hint := asString(apply["hint"])
	if !strings.Contains(hint, "60") || !strings.Contains(hint, "compliant=false") {
		t.Fatalf("webpob_apply at 99 must surface leftover noncompliant 60, got %q", hint)
	}
	if !containsInt(asInts(apply["appliedNoncompliantLevels"]), 60) {
		t.Fatalf("apply JSON must list appliedNoncompliantLevels 60, got %#v", apply["appliedNoncompliantLevels"])
	}

	edit, err := sess.Call(ToolEditLevel, map[string]any{"level": 99})
	if err != nil {
		t.Fatal(err)
	}
	editHint := asString(edit["hint"])
	if !strings.Contains(editHint, "60") || !strings.Contains(editHint, "compliant=false") {
		t.Fatalf("webpob_edit_level back to 99 must surface leftover noncompliant 60, got %q", editHint)
	}

	wrap := sess.closingWindowSpeakNote()
	if !strings.Contains(wrap, "已套用但不合規") || !strings.Contains(wrap, "60") || !strings.Contains(wrap, "compliant=false") {
		t.Fatalf("wrap-up must keep Lv.60 compliant=false visible, got %s", wrap)
	}
	after := sess.afterCapWorkNote()
	if !strings.Contains(after, "60") || !strings.Contains(after, "compliant=false") {
		t.Fatalf("after-cap must keep Lv.60 compliant=false visible, got %q", after)
	}
}

func TestMeasuredStageTruthTableOnApplyAndWrapUp(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	calc99 := LiveCalc{
		Available: true, DPS: 15323.48, Life: 3826, EffectiveHP: 13155,
		Armour: 6093, Evasion: 3608, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 20,
		Spirit: 100, UnreservedSpirit: 70,
	}
	h.ReportLiveCalc(0, 1, calc99)
	sess := h.ensureMCP()

	lv99 := mercenaryGrenadeSnap()
	lv99.Level = 99
	sess.setSnap(lv99)
	sess.markWrotePage()
	sess.toolSetRoute(map[string]any{
		"stages": []any{
			map[string]any{"level": 1, "plan": "爆炸擲彈開局"},
			map[string]any{"level": 12, "plan": "戰役"},
			map[string]any{"level": 30, "plan": "中期"},
			map[string]any{"level": 60, "plan": "後期"},
			map[string]any{"level": 99, "plan": "終局"},
		},
	})

	lv1 := mercenaryGrenadeSnap()
	lv1.Level = 1
	lv1.Nodes = nil
	lv1.Skills = []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"}}}}
	sess.saveStageSnap(1, lv1)
	sess.saveStageCalc(1, LiveCalc{Available: true, DPS: 12, Life: 80, EffectiveHP: 80, FireRes: 0, ColdRes: 0, LightningRes: 0, ChaosRes: 0})
	sess.noteMeasuredStage(1, 12)

	lv12 := mercenaryGrenadeSnap()
	lv12.Level = 12
	lv12.Nodes = nil
	lv12.Skills = []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"}}}}
	sess.saveStageSnap(12, lv12)
	sess.saveStageCalc(12, LiveCalc{Available: true, DPS: 40, Life: 200, EffectiveHP: 220, FireRes: -10, ColdRes: -20, LightningRes: -30, ChaosRes: 0})
	sess.noteMeasuredStage(12, 40)

	lv60 := mercenaryGrenadeSnap()
	lv60.Level = 60
	lv60.Skills = []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"}}}}
	sess.saveStageSnap(60, lv60)
	sess.saveStageCalc(60, LiveCalc{Available: true, DPS: 800, Life: 1800, EffectiveHP: 2500, FireRes: 75, ColdRes: 75, LightningRes: -17, ChaosRes: 0})
	sess.noteMeasuredStage(60, 800)
	sess.noteAppliedCompliance(60, false)

	sess.saveStageSnap(99, lv99)
	sess.saveStageCalc(99, calc99)
	sess.noteMeasuredStage(99, 15323)
	sess.markCalcFresh()

	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range asStrings(apply["complianceProblems"]) {
		if strings.Contains(p, "精魂") {
			t.Fatalf("leftover spirit must stay a fact, not compliant=false, got %#v", apply)
		}
	}
	hint := asString(apply["hint"])
	for _, want := range []string{
		"已量測階段核對",
		"Lv.1", "爆炸擲彈",
		"Lv.12", "天賦 0/",
		"Lv.60", "電-17%",
		"compliant=false",
		"Lv.90 尚未寫入",
		"精魂還剩", "70/100", "風魔舞者",
	} {
		if !strings.Contains(hint, want) {
			t.Fatalf("apply truth table missing %q, got %q", want, hint)
		}
	}
	if strings.Contains(hint, "燃油擲彈") {
		t.Fatalf("truth table must not invent 燃油擲彈 when Lv.1 only had 爆炸擲彈, got %q", hint)
	}
	facts, _ := apply["measuredStageFacts"].([]map[string]any)
	if len(facts) == 0 {
		t.Fatalf("apply must attach measuredStageFacts, got %#v", apply["measuredStageFacts"])
	}

	wrap := sess.closingWindowSpeakNote()
	for _, want := range []string{
		"已量測階段核對",
		"爆炸擲彈",
		"電-17%",
		"Lv.12 天賦 0/",
		"Lv.90 尚未寫入",
		"70/100",
		"風魔舞者",
	} {
		if !strings.Contains(wrap, want) {
			t.Fatalf("wrap-up truth table missing %q, got %s", want, wrap)
		}
	}
	if strings.Contains(wrap, "燃油擲彈") {
		t.Fatalf("wrap-up must not copy a stale 燃油擲彈 plan, got %s", wrap)
	}
	after := sess.afterCapWorkNote()
	if !strings.Contains(after, "已量測階段核對") || !strings.Contains(after, "70/100") {
		t.Fatalf("after-cap must include measured truth and leftover spirit, got %q", after)
	}
}
