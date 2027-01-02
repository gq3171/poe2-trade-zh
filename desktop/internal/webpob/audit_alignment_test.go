package webpob

import (
	"fmt"
	"strings"
	"testing"
)

func TestSummarizeToolResultKeepsZeroAscendancyAndTrailingHint(t *testing.T) {
	raw := `{"ok":true,"level":30,"allocatedPassives":0,"passiveBudget":75,"ascendancyUsed":0,"ascendancyBudget":2,"measuredLevels":[99],"compliant":true} 請立刻 webpob_set_route`
	got := summarizeToolResult("webpob_apply", raw)
	if strings.Contains(got, "請立刻") {
		t.Fatalf("trailing hint after JSON must not force 80-char truncation, got %q", got)
	}
	for _, want := range []string{
		"level=30",
		"allocatedPassives=0",
		"passiveBudget=75",
		"ascendancyUsed=0",
		"ascendancyBudget=2",
		"measuredLevels=",
		"compliant=true",
		"applied",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("compacted result missing %q, got %q", want, got)
		}
	}
	rejected := summarizeToolResult("webpob_edit_equipment", `{"ok":false,"reason":"unknownBase"} extra`)
	if !strings.Contains(rejected, "rejected") || !strings.Contains(rejected, "ok=false") {
		t.Fatalf("failed write must keep rejected status, got %q", rejected)
	}
}

func TestFormatStageSpeakLineIncludesAscendancyBudget(t *testing.T) {
	snap := Snapshot{Level: 30, ClassName: "Mercenary", Ascendancy: "Witchhunter"}
	line := formatStageSpeakLine(30, snap, LiveCalc{Available: true, DPS: 80, Life: 800})
	want := "昇華 0/2"
	if !strings.Contains(line, want) {
		t.Fatalf("Lv.30 speak line must use maxAscendancyForLevel, want %q, got %s", want, line)
	}
	if strings.Contains(line, "昇華 0/8") {
		t.Fatalf("must not hardcode /8 at Lv.30, got %s", line)
	}
}

func TestAscendancyBudgetFollowsLevelAndReportsUnspentEarly(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 30
	if got := maxAscendancyForLevel(snap.Level); got != 2 {
		t.Fatalf("Lv.30 budget want 2, got %d", got)
	}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 80, Life: 400})
	blob := fmt.Sprintf("%v", warns)
	if !calcWarningHas(warns, "unspentAscendancy") {
		t.Fatalf("Lv.30 must report unspentAscendancy, got %s", blob)
	}
	if !strings.Contains(blob, "0/2") {
		t.Fatalf("Lv.30 must use maxAscendancyForLevel, got %s", blob)
	}
	if strings.Contains(blob, "請 webpob_edit_passives") {
		t.Fatalf("must not add a host completion gate, got %s", blob)
	}
	out := compactBuild(snap)
	if asInt(out["ascendancyBudget"]) != 2 {
		t.Fatalf("compactBuild budget must follow level, got %#v", out["ascendancyBudget"])
	}
	lv12 := compactBuild(Snapshot{Level: 12})
	if asInt(lv12["ascendancyBudget"]) != 0 {
		t.Fatalf("Lv.12 budget must be 0, got %#v", lv12["ascendancyBudget"])
	}
}

func TestLiveFeedbackHintUsesActualWarningNotDPSZero(t *testing.T) {
	cwarns := []map[string]any{
		{"reason": "unusedSpirit", "detailTw": "精魂剩餘 40/100，計算上還沒花掉。持續精魂技能／之捷／Herald／防禦增益是免費的輸出與防禦層。"},
		{"reason": "timedFuseNoDetonator", "detailTw": "輔助「計妥引線」掛上但配裝沒有引爆技能。"},
		{"reason": "endgameApsLow", "detailTw": "主技能每秒攻擊／施放偏低。"},
	}
	hint := liveFeedbackHint(nil, nil, Snapshot{Level: 99}, LiveCalc{Available: true, DPS: 1800}, cwarns, nil)
	if strings.Contains(hint, "主技能 DPS 為 0") || strings.Contains(hint, "計算不可用") {
		t.Fatalf("must not claim DPS is 0 for leftover warnings, got %q", hint)
	}
	for _, want := range []string{"unusedSpirit", "精魂剩餘", "timedFuseNoDetonator", "endgameApsLow"} {
		if !strings.Contains(hint, want) {
			t.Fatalf("hint must use the actual warning %q, got %q", want, hint)
		}
	}
}

func TestUnmeasuredCurrentStageDistinguishesApplyVsExcluded(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 12
	sess.setSnap(snap)
	note := sess.unmeasuredCurrentStageNoteFor(snap)
	if !strings.Contains(note, "尚未套用到本機視窗") {
		t.Fatalf("never-applied stage must say so, got %q", note)
	}
	if strings.Contains(note, "先 apply 再 calc") || strings.Contains(note, "不要 webpob_edit_level") {
		t.Fatalf("must not command apply+calc or block edit_level, got %q", note)
	}

	sess.hasAppliedWindow = true
	sess.appliedSnap = cloneSnap(snap)
	applied := sess.unmeasuredCurrentStageNoteFor(snap)
	if !strings.Contains(applied, "已套用到本機視窗") {
		t.Fatalf("applied-but-unmeasured must say already applied, got %q", applied)
	}
	if !strings.Contains(applied, "沒有列入 measuredLevels") {
		t.Fatalf("applied-but-unmeasured must name the exclusion, got %q", applied)
	}
	if strings.Contains(applied, "尚未套用到本機視窗") {
		t.Fatalf("must not claim not applied when the window was applied, got %q", applied)
	}
}

func TestSetRouteReturnsClearedMeasuredLevels(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.noteMeasuredStage(12, 10)
	sess.noteMeasuredStage(30, 40)
	sess.noteMeasuredStage(99, 900)
	out := sess.toolSetRoute(validRouteArgs())
	if !asBool(out["ok"]) {
		t.Fatalf("set_route must succeed, got %#v", out)
	}
	cleared := asInts(out["clearedMeasuredLevels"])
	if len(cleared) != 2 || cleared[0] != 12 || cleared[1] != 30 {
		t.Fatalf("clearedMeasuredLevels want [12 30], got %#v", out["clearedMeasuredLevels"])
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "12") || !strings.Contains(hint, "30") {
		t.Fatalf("hint must name cleared levels, got %q", hint)
	}
	if strings.Contains(hint, "4 個關鍵里程碑") || strings.Contains(hint, "preferStages") {
		t.Fatalf("must not force 4 milestones, got %q", hint)
	}
	if _, ok := out["preferStages"]; ok {
		t.Fatalf("must not return preferStages, got %#v", out)
	}
	kept := sess.measuredLevelList()
	if len(kept) != 1 || kept[0] != 99 {
		t.Fatalf("must keep measured 99, got %v", kept)
	}
}

func TestSlimToolOutKeepsNotesBody(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolEditNotes, map[string]any{"notes": "終局 DPS 約 1800，生命 2600。"})
	if err != nil {
		t.Fatal(err)
	}
	if asString(out["notes"]) != "終局 DPS 約 1800，生命 2600。" {
		t.Fatalf("edit_notes must return rewritten notes, got %#v", out["notes"])
	}
	slim := slimToolOut(out)
	if asString(slim["notes"]) != "終局 DPS 約 1800，生命 2600。" {
		t.Fatalf("slimToolOut must keep notes, got %#v", slim["notes"])
	}
	read, err := sess.Call(ToolReadNotes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asString(slimToolOut(read)["notes"]) != "終局 DPS 約 1800，生命 2600。" {
		t.Fatalf("read_notes slim must keep notes, got %#v", read)
	}
}

func TestDroppedTwoHandedOffhandReportedThenCleared(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Items = []Item{
		{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "圍城十字弓", "Siege Crossbow"}},
		{Slot: "Weapon 2", Lines: []string{"Rarity: Normal", "Focusing Focus", "Focusing Focus"}},
	}
	cleaned, dropped := sanitizeTwoHandedOffhand(snap)
	if len(dropped) == 0 {
		t.Fatalf("sanitize must name dropped offhand, got cleaned=%#v", cleaned.Items)
	}
	sess.mu.Lock()
	sess.snap = snap
	sess.mu.Unlock()
	out, err := sess.Call(ToolEditNotes, map[string]any{"notes": "記錄雙手武器副手被拿掉。"})
	if err != nil {
		t.Fatal(err)
	}
	got := asStrings(out["droppedOffhand"])
	if len(got) == 0 {
		t.Fatalf("write that sanitizes offhand must report droppedOffhand, got %#v", out)
	}
	read, err := sess.Call(ToolReadNotes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := read["droppedOffhand"]; ok {
		t.Fatalf("later read-only call must not keep stale droppedOffhand, got %#v", read["droppedOffhand"])
	}
}

func TestEditActiveUnknownSkillReturnsCandidates(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	missing := sess.toolEditActive(nil)
	if asString(missing["reason"]) == "unknownSkill" {
		t.Fatalf("empty skill must not be unknownSkill, got %#v", missing)
	}
	if !strings.Contains(asString(missing["error"]), "requires skill") {
		t.Fatalf("empty skill must say skill is required, got %#v", missing)
	}
	unknown := sess.toolEditActive(map[string]any{"skill": "爆咋擲彈xyz"})
	if asBool(unknown["ok"]) {
		t.Fatalf("unrecognized skill must fail, got %#v", unknown)
	}
	if asString(unknown["reason"]) != "unknownSkill" {
		t.Fatalf("unrecognized skill reason want unknownSkill, got %#v", unknown)
	}
	if strings.Contains(asString(unknown["error"]), "requires skill you chose") {
		t.Fatalf("must distinguish unknown name from missing skill param, got %#v", unknown)
	}
	if _, ok := unknown["candidates"]; !ok {
		t.Fatalf("unknown skill must include candidates field, got %#v", unknown)
	}
	known := suggestActiveSkillCandidates("spark", 8)
	if len(known) == 0 {
		t.Fatal("catalog candidates for spark must not be empty")
	}
}

func TestBannerStatesWindowFactsNotCompletionGate(t *testing.T) {
	snap := Snapshot{ClassName: "Mercenary", Ascendancy: "Witchhunter", Level: 99}
	title := windowFactBannerTitle(snap)
	if strings.Contains(title, "配裝尚未完成") || strings.Contains(title, "配裝已完成") {
		t.Fatalf("banner must not be a completion gate, got %q", title)
	}
	if !strings.Contains(title, "本機配裝視窗") || !strings.Contains(title, "99") {
		t.Fatalf("banner must state window facts, got %q", title)
	}
	if replyLooksUnfinished("這套還沒完成，尚未完成配裝。") {
		t.Fatal("reply keyword checks must not drive host completion gates")
	}
	if buildNotReadyToAnnounceDone(snap, "還沒完成") {
		t.Fatal("keyword reply must not mark the build unfinished")
	}
}

