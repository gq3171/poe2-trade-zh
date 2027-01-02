package webpob

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"poe2-price-checker/internal/ai"
)

func TestMaxIterationsDoesNotShowNodeRunError(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	prev := einoMaxIterations
	einoMaxIterations = 2
	defer func() { einoMaxIterations = prev }()

	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{Content: "這套傭兵女巫獵人還在過渡裝，還沒換成終局底材。"}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, map[string]any{}), nil
		}
		return callTool(ToolCalc, nil), nil
	}})
	res := h.StartChat("帮我做一个从lv1到99都强势的范围攻击佣兵的BD", "")
	if strings.Contains(res.Reply, "NodeRunError") || strings.Contains(res.Reply, "max iterations") || strings.Contains(res.Reply, "模型呼叫失敗") {
		t.Fatalf("must not show Eino cap as player reply: %s", res.Reply)
	}
	if strings.Contains(res.Reply, speakWithoutCanned) {
		t.Fatalf("must not substitute canned fallback: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "過渡裝") {
		t.Fatalf("must let the model speak about the live window, got %s", res.Reply)
	}
}

func TestMaxIterationsKeepsLastSpoken(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	prev := einoMaxIterations
	einoMaxIterations = 2
	defer func() { einoMaxIterations = prev }()

	progress := "Lv.30 抽查完成（，四階段 12/30/60/99 都量過）。回終局還原。"
	summary := "這套終局主技能是爆炸擲彈，DPS 5736.17，有效生命 9964，生命 2823，藥劑用終極生命藥劑與終極魔力藥劑。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{Content: summary}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return ai.TurnResult{Content: progress, ToolCalls: []ai.CalledTool{{
				ID: "call_read", Name: ToolReadBuild, Arguments: map[string]any{},
			}}}, nil
		}
		return callTool(ToolCalc, nil), nil
	}})
	res := h.StartChat("帮我做一个从lv1到99都强势的范围攻击佣兵的BD", "")
	if strings.Contains(res.Reply, "NodeRunError") || strings.Contains(res.Reply, "模型呼叫失敗") {
		t.Fatalf("must not show Eino cap as player reply: %s", res.Reply)
	}
	if strings.Contains(res.Reply, "抽查完成") || strings.Contains(res.Reply, "回終局還原") {
		t.Fatalf("wrap-up must replace the progress line, got %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "有效生命 9964") || !strings.Contains(res.Reply, "終極生命藥劑") {
		t.Fatalf("wrap-up must be the full build summary, got %s", res.Reply)
	}
}

func TestMaxIterationsUnfinishedKeepsTools(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	prev := einoMaxIterations
	prevExtra := afterCapMaxIterations
	einoMaxIterations = 2
	afterCapMaxIterations = 4
	defer func() {
		einoMaxIterations = prev
		afterCapMaxIterations = prevExtra
	}()

	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolCalc) {
			return ai.TurnResult{Content: "生命 2018，護甲 912，閃避 386，格擋 0。"}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: "這套生命 2018，護甲 912，閃避 386，格擋 0。主技能爆炸擲彈。"}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, nil), nil
		}
		return callTool(ToolCalc, nil), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, "NodeRunError") || strings.Contains(play.reply, "模型呼叫失敗") {
		t.Fatalf("must not show Eino cap as player reply: %s", play.reply)
	}
	if strings.Contains(play.reply, "不該在未完成時停用工具") {
		t.Fatalf("unfinished cap turn must keep tools, got %s", play.reply)
	}
	if !strings.Contains(play.reply, "生命 2018") || !strings.Contains(play.reply, "護甲 912") {
		t.Fatalf("after cap the model must still calc and speak defense numbers, got %s", play.reply)
	}
	nCalc := 0
	for _, name := range sess.Calls() {
		if name == ToolCalc {
			nCalc++
		}
	}
	if nCalc < 2 {
		t.Fatalf("explanation after cap must still call webpob_calc, calls=%v", sess.Calls())
	}
}

func TestWrapUpEmptyTurnRetriesModelSpeech(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	prev := einoMaxIterations
	prevExtra := afterCapMaxIterations
	einoMaxIterations = 2
	afterCapMaxIterations = 2
	defer func() {
		einoMaxIterations = prev
		afterCapMaxIterations = prevExtra
	}()

	explained := "這套傭兵女巫獵人主技能是爆炸擲彈。視窗還在 99 級，冰抗與閃電抗還沒補滿，1–99 戰役階段也還沒抽查完。"
	emptyTurns := 0
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			emptyTurns++
			if emptyTurns == 1 {
				return ai.TurnResult{}, ai.ErrEmptyTurn
			}
			return ai.TurnResult{Content: explained}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, nil), nil
		}
		return callTool(ToolCalc, nil), nil
	}})
	res := h.StartChat("帮我做一个从lv1到99都强势的范围攻击佣兵的BD", "")
	if strings.Contains(res.Reply, speakWithoutCanned) {
		t.Fatalf("must not fill an empty wrap-up with canned host text, got %s", res.Reply)
	}
	if res.Reply != explained {
		t.Fatalf("wrap-up must retry until the model speaks, got %s", res.Reply)
	}
	if emptyTurns < 2 {
		t.Fatalf("empty wrap-up turn must be retried, emptyTurns=%d", emptyTurns)
	}
}

func TestWrapUpEmptyDoesNotInsertCanned(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	prev := einoMaxIterations
	prevExtra := afterCapMaxIterations
	einoMaxIterations = 2
	afterCapMaxIterations = 2
	defer func() {
		einoMaxIterations = prev
		afterCapMaxIterations = prevExtra
	}()

	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{}, ai.ErrEmptyTurn
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, nil), nil
		}
		return callTool(ToolCalc, nil), nil
	}})
	res := h.StartChat("帮我做一个从lv1到99都强势的范围攻击佣兵的BD", "")
	if strings.Contains(res.Reply, speakWithoutCanned) || strings.Contains(res.Reply, "模型沒有說出判斷") {
		t.Fatalf("must not substitute canned host text, got %s", res.Reply)
	}
	if strings.TrimSpace(res.Reply) != "" {
		t.Fatalf("empty wrap-up must stay empty without host fill, got %s", res.Reply)
	}
}

func TestPassiveOscillationLeavesBudgetForRoute(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if afterCapMaxIterations != 12 {
		t.Fatalf("afterCapMaxIterations must stay 12, got %d", afterCapMaxIterations)
	}
	if einoMaxIterations != maxMCPTotalTurns {
		t.Fatalf("must not raise MaxIterations, got %d want %d", einoMaxIterations, maxMCPTotalTurns)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	live := mercenaryGrenadeSnap()
	live.Nodes = append([]int(nil), mercenaryProjectile...)
	sess.setSnap(live)
	sess.markWrotePage()
	before := displayedPassiveCount(sess.live())
	explained := "冰抗和混沌抗還沒補，最後一點天賦也還沒點。1–99 路線我寫進視窗了，戰役階段還要抽查。"
	flip := 0
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolSetRoute) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, `"oscillating":true`) || strings.Contains(blob, `"repeated":true`) {
			return callTool(ToolSetRoute, livePromptRouteArgs()), nil
		}
		flip++
		if flip%2 == 1 {
			return callTool(ToolEditPassives, map[string]any{"add": intsAsAny([]int{11311})}), nil
		}
		return callTool(ToolEditPassives, map[string]any{"remove": intsAsAny([]int{97})}), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if play.reply != explained {
		t.Fatalf("must keep the model's own later-work reply, got %s", play.reply)
	}
	if displayedPassiveCount(sess.live()) < before {
		t.Fatalf("oscillation must not strip talents, have %d start %d", displayedPassiveCount(sess.live()), before)
	}
	sawRoute := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolSetRoute {
			sawRoute = true
		}
	}
	if !sawRoute {
		t.Fatalf("after oscillating passives the model must still be able to set_route, calls=%v", sess.Calls())
	}
	if !sess.hasLevelingRoute() {
		t.Fatal("set_route must have written the 1-99 route")
	}
}

func TestRepeatedPassiveNoopLeavesBudgetForRoute(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if einoMaxIterations != maxMCPTotalTurns {
		t.Fatalf("must not raise MaxIterations, got %d want %d", einoMaxIterations, maxMCPTotalTurns)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	live := mercenaryGrenadeSnap()
	live.Nodes = append([]int(nil), mercenaryProjectile...)
	sess.setSnap(live)
	sess.markWrotePage()
	explained := "這套主技能是爆炸擲彈。99 級生命與抗性見視窗。1–99 路線已寫入。"
	sameAdd := intsAsAny([]int{11366, 11392, 6544, 14265})
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolSetRoute) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, `"repeated":true`) || strings.Contains(blob, `"noop":true`) {
			return callTool(ToolSetRoute, livePromptRouteArgs()), nil
		}
		return callTool(ToolEditPassives, map[string]any{"add": sameAdd}), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if play.reply != explained && !strings.Contains(play.reply, "爆炸擲彈") {
		t.Fatalf("must keep the model's own reply, got %s", play.reply)
	}
	nPassives := 0
	sawRoute := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolEditPassives {
			nPassives++
		}
		if c == ToolSetRoute {
			sawRoute = true
		}
	}
	if nPassives > 2 {
		t.Fatalf("repeated passive noops must not consume the ReAct loop, edit_passives=%d calls=%v", nPassives, sess.Calls())
	}
	if !sawRoute {
		t.Fatalf("after a repeated passive noop the model must still set_route, calls=%v", sess.Calls())
	}
	if strings.Contains(play.reply, "<invoke") {
		t.Fatalf("must not leak invoke markup, got %s", play.reply)
	}
}

func TestDifferentPassiveNoopsLeaveBudgetForApply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	live := mercenaryGrenadeSnap()
	live.Nodes = append([]int(nil), mercenaryProjectile...)
	sess.setSnap(live)
	sess.markWrotePage()
	sess.noteAppliedWindow(live, LiveCalc{Available: true, DPS: 8000, Life: 2000})
	explained := "這套主技能是爆炸擲彈。終局已套用。"
	adds := [][]any{
		intsAsAny([]int{50986}),
		intsAsAny([]int{59915}),
		intsAsAny([]int{7741}),
		intsAsAny([]int{97}),
		intsAsAny([]int{2455}),
		intsAsAny([]int{50986, 97}),
	}
	nQuery := 0
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolApply) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, `"repeated":true`) || strings.Contains(blob, `"noop":true`) || strings.Contains(blob, "consecutiveFailedTool") {
			return callTool(ToolApply, map[string]any{}), nil
		}
		add := adds[nQuery%len(adds)]
		nQuery++
		return callTool(ToolEditPassives, map[string]any{"add": add}), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	nPassives := 0
	sawApply := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolEditPassives {
			nPassives++
		}
		if c == ToolApply {
			sawApply = true
		}
	}
	if nPassives > consecutiveFailedToolLimit+2 {
		t.Fatalf("different-id passive noops must not consume the ReAct loop, edit_passives=%d calls=%v", nPassives, sess.Calls())
	}
	if !sawApply {
		t.Fatalf("after repeated passive noops the model must still apply, calls=%v", sess.Calls())
	}
}

func TestUnappliedDraftHintDoesNotClaimWindow(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	hint := sess.inspectWorkHint()
	if strings.Contains(hint, "終局已在本機視窗") {
		t.Fatalf("unapplied draft must not claim the endgame is in the window, got %q", hint)
	}
	if !strings.Contains(hint, "還沒套用") && !strings.Contains(hint, "webpob_apply") {
		t.Fatalf("unapplied draft must tell the agent to apply, got %q", hint)
	}
	out := map[string]any{"ok": true}
	sess.attachInspectWork(out)
	if asBool(out["windowExists"]) {
		t.Fatalf("unapplied draft must not set windowExists, got %#v", out)
	}
}

func TestParkedSpeechRestoresEndgameWindow(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 2547.29, Life: 2476, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	sess := h.ensureMCP()
	end := filledMercenarySnap()
	end.Level = 99
	sess.setSnap(end)
	sess.saveStageSnap(99, end)
	sess.saveStageCalc(99, LiveCalc{Available: true, DPS: 2547.29, Life: 2476, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	camp := mercenaryGrenadeSnap()
	camp.Level = 12
	sess.setSnap(camp)
	sess.markWrotePage()
	if parked, _, endLv := sess.parkedOffEndgame(); !parked || endLv != 99 {
		t.Fatalf("setup must be parked at 12 with a 99 snap, parked=%v end=%d", parked, endLv)
	}
	laterWork := "攻城十字弓需求 79，lv30 穿不了，我換成這階段能用的弩，並補齊其他部位。"
	explained := "這套主技能是爆炸擲彈。99 級 DPS 2547.29，生命 2476，四抗 75。武器是焰心煉獄弩。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		return ai.TurnResult{Content: laterWork}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if play.reply != laterWork {
		t.Fatalf("parked campaign window must keep the Agent's own final reply, got %s", play.reply)
	}
	if sess.live().Level != 12 {
		t.Fatalf("hadFinalSpeech must not restore the parked window to 99, got level %d", sess.live().Level)
	}
	if strings.Contains(play.reply, "<invoke") || strings.Contains(play.reply, "webpob_set_route") {
		t.Fatalf("must strip invoke markup, got %s", play.reply)
	}
	if play.reply == explained || strings.Contains(play.reply, "99 級 DPS 2547.29") {
		t.Fatalf("speakOnce must not replace the Agent's parked-window conclusion, got %s", play.reply)
	}
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not replace the reply with host text, got %s", play.reply)
	}
}

func TestRepeatedRefusedEquipmentLeavesBudgetForRoute(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	if einoMaxIterations != maxMCPTotalTurns {
		t.Fatalf("must not raise MaxIterations, got %d want %d", einoMaxIterations, maxMCPTotalTurns)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	live := mercenaryGrenadeSnap()
	live.Level = 30
	sess.setSnap(live)
	sess.markWrotePage()
	explained := "這套主技能是爆炸擲彈。 Sturdy Crossbow 那條火焰詞綴不能寫，我改別的底材並把 1–99 路線寫進去。"
	args := map[string]any{
		"slot":   "Weapon 1",
		"base":   "Sturdy Crossbow",
		"name":   "堅固十字弓",
		"rarity": "Rare",
		"lines":  []any{"Adds 20 to 30 Fire Damage to Attacks"},
	}
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolSetRoute) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, `"repeated":true`) {
			return callTool(ToolSetRoute, livePromptRouteArgs()), nil
		}
		return callTool(ToolEditEquipment, args), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	nEquip := 0
	sawRoute := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolEditEquipment {
			nEquip++
		}
		if c == ToolSetRoute {
			sawRoute = true
		}
	}
	if nEquip > 2 {
		t.Fatalf("repeated refused equipment must not consume the ReAct loop, edit_equipment=%d calls=%v", nEquip, sess.Calls())
	}
	if !sawRoute {
		t.Fatalf("after a repeated unobtainableAffix the model must still set_route, calls=%v", sess.Calls())
	}
}

func goldRingModArgs(slot, mod string) map[string]any {
	return map[string]any{
		"slot":   slot,
		"base":   "Gold Ring",
		"name":   "金戒指",
		"rarity": "Rare",
		"lines":  []any{mod},
	}
}

func TestRepeatedEquipmentNoopLeavesBudgetForRoute(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	if einoMaxIterations != maxMCPTotalTurns {
		t.Fatalf("must not raise MaxIterations, got %d want %d", einoMaxIterations, maxMCPTotalTurns)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	explained := "這套主技能是爆炸擲彈。同一枚金戒指再寫一次沒有進度，我改寫 1–99 路線。"
	args := goldRingModArgs("Ring 1", "+24% to Fire Resistance")
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolSetRoute) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, `"repeated":true`) || strings.Contains(blob, `"noop":true`) {
			return callTool(ToolSetRoute, livePromptRouteArgs()), nil
		}
		return callTool(ToolEditEquipment, args), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	nEquip := 0
	sawRoute := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolEditEquipment {
			nEquip++
		}
		if c == ToolSetRoute {
			sawRoute = true
		}
	}
	if nEquip > 2 {
		t.Fatalf("repeated equipment no-ops must not consume the ReAct loop, edit_equipment=%d calls=%v", nEquip, sess.Calls())
	}
	if !sawRoute {
		t.Fatalf("after a repeated equipment no-op the model must still set_route, calls=%v", sess.Calls())
	}
}

func TestEquipmentOscillationLeavesBudgetForRoute(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	if einoMaxIterations != maxMCPTotalTurns {
		t.Fatalf("must not raise MaxIterations, got %d want %d", einoMaxIterations, maxMCPTotalTurns)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	explained := "這套主技能是爆炸擲彈。戒指不要再在混沌抗與非混沌抗之間來回，我改寫 1–99 路線並補防禦。"
	fire := goldRingModArgs("Ring 1", "+24% to Fire Resistance")
	cold := goldRingModArgs("Ring 1", "+24% to Cold Resistance")
	flip := 0
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolSetRoute) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		nEquip := 0
		for _, m := range messages {
			for _, c := range m.ToolCalls {
				if c.Name == ToolEditEquipment {
					nEquip++
				}
			}
		}
		if nEquip >= 4 {
			return callTool(ToolSetRoute, livePromptRouteArgs()), nil
		}
		flip++
		if flip%2 == 1 {
			return callTool(ToolEditEquipment, fire), nil
		}
		return callTool(ToolEditEquipment, cold), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	nEquip := 0
	sawRoute := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolEditEquipment {
			nEquip++
		}
		if c == ToolSetRoute {
			sawRoute = true
		}
	}
	if nEquip < 4 {
		t.Fatalf("ABAB ring writes must all execute (no Generate skip), edit_equipment=%d calls=%v", nEquip, sess.Calls())
	}
	if !sawRoute {
		t.Fatalf("after oscillating rings the model must still set_route, calls=%v", sess.Calls())
	}
}

func TestEquipmentSingleRollbackIsNotIntercepted(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	fire := goldRingModArgs("Ring 1", "+24% to Fire Resistance")
	cold := goldRingModArgs("Ring 1", "+24% to Cold Resistance")
	first, err := sess.Call(ToolEditEquipment, fire)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(first["ok"]) {
		t.Fatalf("first ring write must succeed, got %#v", first)
	}
	second, err := sess.Call(ToolEditEquipment, cold)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(second["ok"]) {
		t.Fatalf("A->B must succeed, got %#v", second)
	}
	if kind := sess.deadEquipmentKind(fire); kind != "" {
		t.Fatalf("A->B->A rollback must not intercept, got %s", kind)
	}
	third, err := sess.Call(ToolEditEquipment, fire)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(third["ok"]) {
		t.Fatalf("single rollback A->B->A must write, got %#v", third)
	}
	if kind := sess.deadEquipmentKind(cold); kind != "oscillating" {
		t.Fatalf("A->B->A->B must intercept, got %s", kind)
	}
}

func TestEditEquipmentRefusesBaseReqLevelAboveCharacter(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      30,
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer"}}}},
	})
	out, err := sess.Call(ToolEditEquipment, goldRingModArgs("Ring 1", "+24% to Fire Resistance"))
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("Gold Ring req 40 must not write at lv30, got %#v", out)
	}
	if asString(out["reason"]) != "itemReqLevelTooHigh" {
		t.Fatalf("reason=%q want itemReqLevelTooHigh, got %#v", asString(out["reason"]), out)
	}
}

func TestWrapUpMarkupOnlyRetriesPlainSpeech(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	explained := "這套傭兵女巫獵人主技能是爆炸擲彈。視窗還在 99 級，冰抗與閃電抗還沒補滿。"
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	noTools := 0
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			noTools++
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, closingNoToolsSpeak) || strings.Contains(blob, leftoverMarkupSpeechNote) {
			return ai.TurnResult{Content: explained}, nil
		}
		return ai.TurnResult{Content: "<invoke name=\"webpob_calc\"></invoke>"}, nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	if play.reply != explained {
		t.Fatalf("markup-only wrap-up must retry until the model speaks, got %q", play.reply)
	}
}

func TestRepeatedEditSupportNoopLeavesBudgetForRoute(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if einoMaxIterations != maxMCPTotalTurns {
		t.Fatalf("must not raise MaxIterations, got %d want %d", einoMaxIterations, maxMCPTotalTurns)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	explained := "疾速施放已經掛上，我改寫 1–99 路線並抽查戰役階段。"
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolSetRoute) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, `"noop":true`) || strings.Contains(blob, `"repeated":true`) || strings.Contains(blob, `"reason":"noOp"`) || strings.Contains(blob, `"reason":"duplicateSupport"`) {
			return callTool(ToolSetRoute, livePromptRouteArgs()), nil
		}
		return callTool(ToolEditSupport, map[string]any{"skill": "Explosive Grenade", "support": "Rapid Casting"}), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	nSupport := 0
	sawRoute := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolEditSupport {
			nSupport++
		}
		if c == ToolSetRoute {
			sawRoute = true
		}
	}
	if nSupport > 2 {
		t.Fatalf("repeated edit_support no-ops must not consume the ReAct loop, edit_support=%d calls=%v", nSupport, sess.Calls())
	}
	if !sawRoute {
		t.Fatalf("after a repeated edit_support no-op the model must still set_route, calls=%v", sess.Calls())
	}
}

func TestClosingSummaryQuotesLiveWindowNumbers(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	explained := "這套傭兵女巫獵人主技能是爆炸擲彈。目前生命 4321，火焰抗 11%，能量護盾 222。"
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 5555, Life: 4321, EnergyShield: 222, EffectiveHP: 6000,
		FireRes: 11, ColdRes: 22, LightningRes: 33, ChaosRes: 4,
		Armour: 1111, Evasion: 888, Block: 7, Str: 140, Dex: 90, Int: 40,
	})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	sess.noteAppliedWindow(mercenaryGrenadeSnap(), LiveCalc{
		Available: true, DPS: 100, Life: 1800, FireRes: 75, ColdRes: 75, LightningRes: 75,
	})
	var sawFinalWindow bool
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		wrap := ""
		if len(messages) > 0 {
			wrap = messages[len(messages)-1].Content
		}
		if strings.Contains(wrap, "目前視窗最終數字") && strings.Contains(wrap, "4321") && strings.Contains(wrap, "11") &&
			!strings.Contains(wrap, `"fireRes"`) && !strings.Contains(wrap, "resGaps") && !strings.Contains(wrap, "measuredLevels") {
			sawFinalWindow = true
		}
		if len(tools) == 0 {
			if !strings.Contains(wrap, "4321") {
				t.Fatalf("closing no-tools prompt must quote live life 4321, got %s", wrap)
			}
			if strings.Contains(wrap, `"life":1800`) && !strings.Contains(wrap, "4321") {
				t.Fatal("closing prompt must not prefer stale appliedWindow life 1800")
			}
			return ai.TurnResult{Content: explained}, nil
		}
		return ai.TurnResult{Content: "<invoke name=\"webpob_calc\"></invoke>"}, nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if play.reply != explained {
		t.Fatalf("wrap-up must keep the model's own summary, got %q", play.reply)
	}
	if !sawFinalWindow {
		t.Fatal("closing prompt must include Traditional Chinese live-window numbers")
	}
}

func TestPlayerReplyStripsHasLevelingRoute(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 13530.32, Life: 2666, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	leaked := "這套主技能是爆炸擲彈。hasLevelingRoute=false，1–99 路線我稍後再寫，防禦也還要補。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		return ai.TurnResult{Content: leaked}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, "hasLevelingRoute") {
		t.Fatalf("player reply must not leak hasLevelingRoute, got %s", play.reply)
	}
	if !strings.Contains(play.reply, "爆炸擲彈") {
		t.Fatalf("must keep the model's own sentence, got %s", play.reply)
	}
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not replace the reply with host text, got %s", play.reply)
	}
}

func TestCompactBuildUsesOfficialZhTw(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		Name:       "流亡估價師配裝",
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Items: []Item{
			{Slot: "Helmet", Lines: []string{"Rarity: Rare", "Gladiatorial Helm"}},
			{Slot: "Boots", Lines: []string{"Rarity: Rare", "Vaal Greaves"}},
		},
	}
	out := compactBuild(snap)
	blob := strings.Join(jsonStrings(out["items"]), "\n")
	if !strings.Contains(blob, "Helmet:Gladiatorial Helm（衛士之盔）") {
		t.Fatalf("helmet must show official zh-TW 衛士之盔, got %q", blob)
	}
	if !strings.Contains(blob, "Boots:Vaal Greaves（瓦爾脛甲）") {
		t.Fatalf("boots must show official zh-TW 瓦爾脛甲, got %q", blob)
	}
	if asString(out["ascendancyTw"]) != "女巫獵人" {
		t.Fatalf("ascendancyTw must be 女巫獵人, got %v", out["ascendancyTw"])
	}
	if asString(out["classTw"]) != "傭兵" {
		t.Fatalf("classTw must be 傭兵, got %v", out["classTw"])
	}
}

func TestCompactBuildItemsUseWindowRareNames(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		Name:       "流亡估價師配裝",
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Items: []Item{
			{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "寒霜雙子", "Gemini Crossbow"}},
			{Slot: "Helmet", Lines: []string{"Rarity: Rare", "霜衛頭盔", "Gladiatorial Helm"}},
			{Slot: "Body Armour", Lines: []string{"Rarity: Rare", "霜衛胸甲", "Vaal Cuirass"}},
		},
	}
	out := compactBuild(snap)
	blob := strings.Join(jsonStrings(out["items"]), "\n")
	for _, want := range []string{"寒霜雙子", "霜衛頭盔", "霜衛胸甲"} {
		if !strings.Contains(blob, want) {
			t.Fatalf("items must show window rare name %s, got %q", want, blob)
		}
	}
	if !strings.Contains(blob, "衛士之盔") {
		t.Fatalf("items must still include the official base zh-TW, got %q", blob)
	}
}

func TestIdenticalNoopIsNotProgressInToolText(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	args := siegeCrossbowFireArgs(100, 180)
	first, err := sess.Call(ToolEditEquipment, args)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(first["ok"]) {
		t.Fatalf("first legal write must succeed, got %#v", first)
	}
	text := sess.runMCPTool(ToolEditEquipment, args, "")
	if !strings.Contains(text, "progress=false") || !strings.Contains(text, "noop=true") {
		t.Fatalf("identical write must tell the model it is not progress, got %s", text)
	}
	if strings.Contains(text, `"ok":true`) {
		t.Fatalf("identical no-op must not look like a successful write, got %s", text)
	}
	if !strings.Contains(text, "目前這格是") {
		t.Fatalf("noop tool text must name the equipped slot item, got %s", text)
	}
	if !strings.Contains(text, "Siege Crossbow") && !strings.Contains(text, "攻城十字弓") {
		t.Fatalf("noop tool text must show the current weapon, got %s", text)
	}
	if strings.Contains(text, "abortStuck") || strings.Contains(text, "blockedWrites") {
		t.Fatalf("identical no-op must not abort or block the call, got %s", text)
	}
}

func TestEquipmentUnchangedResultShowsCurrentSlotItem(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	live := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Items: []Item{
			{Slot: "Gloves", Lines: []string{"Rarity: Rare", "烈焰護手", "Torn Gloves", "--------", "+20 to maximum Life"}},
		},
	}
	out := equipmentUnchangedResult(live, Item{Slot: "Gloves", Lines: []string{"Rarity: Rare", "Torn Gloves"}}, 56)
	if asBool(out["ok"]) {
		t.Fatalf("unchanged write must not look successful, got %#v", out)
	}
	if !asBool(out["noop"]) || !asBool(out["unchanged"]) {
		t.Fatalf("must mark noop/unchanged, got %#v", out)
	}
	if asString(out["reason"]) == "abortStuck" || asString(out["reason"]) == "blockedWrites" {
		t.Fatalf("must not abort or block, got %#v", out)
	}
	cur := asString(out["currentItem"])
	if !strings.Contains(cur, "Torn Gloves") || !strings.Contains(cur, "撕裂手套") {
		t.Fatalf("currentItem must name the equipped gloves, got %#v", out)
	}
	if asString(out["currentBase"]) != "Torn Gloves" {
		t.Fatalf("currentBase must be Torn Gloves, got %#v", out)
	}
	if asString(out["currentZhTw"]) != "撕裂手套" {
		t.Fatalf("currentZhTw must be 撕裂手套, got %#v", out)
	}
	if asString(out["currentName"]) != "烈焰護手" {
		t.Fatalf("currentName must keep the rare name from the window, got %#v", out)
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "沒有改") || !strings.Contains(hint, "沒有被擋住") {
		t.Fatalf("hint must say nothing changed and the call was not blocked, got %s", hint)
	}
	if asInt(out["repeatCount"]) != 56 {
		t.Fatalf("repeatCount must pass through, got %#v", out)
	}
	if asInt(out["liveLevel"]) != 99 {
		t.Fatalf("noop result must show the current character level, got %#v", out)
	}
}

func TestRepeatedIdenticalNoopDoesNotAbortCall(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	args := siegeCrossbowFireArgs(100, 180)
	first, err := sess.Call(ToolEditEquipment, args)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(first["ok"]) {
		t.Fatalf("first legal write must succeed, got %#v", first)
	}
	var last map[string]any
	for i := 0; i < 56; i++ {
		out, err := sess.Call(ToolEditEquipment, args)
		if err != nil {
			t.Fatalf("identical no-op must still Call, i=%d err=%v", i, err)
		}
		if asString(out["reason"]) == "abortStuck" || asString(out["reason"]) == "blockedWrites" {
			t.Fatalf("must not abort/block identical writes, i=%d got %#v", i, out)
		}
		if asBool(out["ok"]) {
			t.Fatalf("identical write must stay a no-op, i=%d got %#v", i, out)
		}
		last = out
	}
	if asInt(last["repeatCount"]) < 56 {
		t.Fatalf("repeatCount must keep rising, got %#v", last)
	}
	if !strings.Contains(asString(last["currentItem"]), "Siege Crossbow") {
		t.Fatalf("56th no-op must still show the equipped item, got %#v", last)
	}
}

func TestEditLevelAppliesEvenIfPreviousStageUnrebuilt(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	nodes := make([]int, 80)
	for i := range nodes {
		nodes[i] = 2000 + i
	}
	sess.setSnap(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      12,
		Nodes:      nodes,
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", Level: 20}}}},
		Items: []Item{
			{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "Siege Crossbow"}},
		},
	})
	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 99})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_level must apply the new level, got %#v", out)
	}
	if asString(out["reason"]) == "stageNotRebuilt" {
		t.Fatalf("must not refuse with stageNotRebuilt, got %#v", out)
	}
	if sess.live().Level != 99 {
		t.Fatalf("level must become 99, got %d", sess.live().Level)
	}
}

func TestEditLevelCampaignRemindsCalcAndFit(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 30})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_level 30 must apply, got %#v", out)
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "webpob_calc") {
		t.Fatalf("campaign edit_level must remind calc, got %q", hint)
	}
	if !strings.Contains(hint, "天賦") || !strings.Contains(hint, "昇華") {
		t.Fatalf("campaign edit_level must remind passives and ascendancy, got %q", hint)
	}
	if strings.Contains(hint, "abortStuck") || strings.Contains(hint, "stageNotRebuilt") {
		t.Fatalf("must not reintroduce host gates, got %#v", out)
	}
}

func TestInspectWorkHintAfterLiveWindow(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	sess.noteAppliedWindow(sess.live(), LiveCalc{Available: true, DPS: 12000, Life: 2500})
	sess.mu.Lock()
	sess.wantRoute = true
	sess.calls = []string{ToolCalc, ToolStudyBuilds}
	sess.mu.Unlock()
	hint := sess.inspectWorkHint()
	if !strings.Contains(hint, "1–99 路線尚未寫入") {
		t.Fatalf("after a live calc, inspect tools must state that the 1–99 route is unset, got %s", hint)
	}
	out := map[string]any{"ok": true, "hint": "樣本只是分析用參考"}
	sess.attachInspectWork(out)
	if !asBool(out["windowExists"]) {
		t.Fatalf("study after a live window must say the window exists, got %#v", out)
	}
	if !strings.Contains(asString(out["hint"]), "1–99 路線尚未寫入") {
		t.Fatalf("attached hint must keep the inspect work note, got %#v", out)
	}
	text := sess.runMCPTool(ToolReadDesc, map[string]any{"query": "Explosive Grenade"}, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if !strings.Contains(text, "不會寫入") && !strings.Contains(text, "1–99 路線尚未寫入") {
		t.Fatalf("read_description after a live window must not look like starting over, got %s", text)
	}
}

func TestWrittenRouteIsNotDeniedInToolFacts(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if out := sess.toolSetRoute(validRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	hint := sess.inspectWorkHint()
	if !strings.Contains(hint, "路線已寫入") {
		t.Fatalf("written route must be a fact, got %s", hint)
	}
	if strings.Contains(hint, "還沒 webpob_set_route") {
		t.Fatalf("must not tell the model the route is missing, got %s", hint)
	}
	note := sess.afterCapWorkNote()
	if !strings.Contains(note, "路線已寫入") || strings.Contains(note, "請 webpob_set_route") {
		t.Fatalf("after-cap note must not ask to rewrite a written route, got %s", note)
	}
	ctx := sess.buildContextJSON()
	if !strings.Contains(ctx, `"hasLevelingRoute":true`) {
		t.Fatalf("window context must include the written route, got %s", ctx)
	}
}

func TestGoldenBracersFlaggedOn99(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Items: []Item{
			{Slot: "Gloves", Lines: []string{"Rarity: Rare", "Golden Bracers"}},
		},
	}
	left := campaignGearLeft(snap)
	blob := fmt.Sprint(left)
	if !strings.Contains(blob, "Golden Bracers") {
		t.Fatalf("99 must flag Golden Bracers, got %#v", left)
	}
	if stageFitsLevel(snap) {
		t.Fatal("99 with campaign gloves must not count as a rebuilt endgame stage")
	}
	label := itemSlotLabel(snap.Items[0])
	if !strings.Contains(label, "Golden Bracers") || !strings.Contains(label, "黃金") {
		t.Fatalf("items label must use catalog zh-TW, got %s", label)
	}
	suggest := ""
	for _, row := range left {
		suggest += fmt.Sprint(row["suggestedBases"])
	}
	if strings.Contains(suggest, "Golden Bracers") || strings.Contains(suggest, "Stocky Mitts") || strings.Contains(suggest, "Torn Gloves") {
		t.Fatalf("99 leftover suggestions must not be campaign gloves, got %s", suggest)
	}
}

func TestLv30KeepsLv12GlovesIsNotRebuilt(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      30,
		Items: []Item{
			{Slot: "Gloves", Lines: []string{"Rarity: Rare", "Golden Bracers"}},
		},
	}
	if stageFitsLevel(snap) {
		t.Fatal("lv30 with lv12 gloves must not count as a rebuilt campaign stage")
	}
	left := campaignGearLeft(snap)
	if len(left) == 0 {
		t.Fatal("lv30 must list leftover campaign gloves")
	}
}

func TestLv55KeepsLv30GlovesIsNotRebuilt(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      55,
		Items: []Item{
			{Slot: "Gloves", Lines: []string{"Rarity: Rare", "Bolstered Mitts"}},
		},
	}
	if stageFitsLevel(snap) {
		t.Fatal("lv55 with lv30 gloves must not count as a rebuilt campaign stage")
	}
	left := campaignGearLeft(snap)
	if len(left) == 0 {
		t.Fatal("lv55 must list leftover lv30 gloves")
	}
}

func TestWriteAfterApplyMarksCalcNotQuotable(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 5783, AverageHit: 13495, Projectiles: 1})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(apply["quoteTheseNumbers"]) {
		t.Fatalf("fresh apply must set quoteTheseNumbers true, got %#v", apply)
	}
	text := sess.runMCPTool(ToolEditLevel, map[string]any{"level": 98}, "")
	if !strings.Contains(text, "calcStale") || !strings.Contains(text, "不要引用上一次 apply") {
		t.Fatalf("write after apply must tell the model not to quote the old calc, got %s", text)
	}
}

func TestFreshCalcQuoteTheseNumbersTrue(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available:    true,
		DPS:          7193.97,
		Life:         1985,
		EnergyShield: 6,
		Armour:       1063,
		Evasion:      233,
		Block:        0,
		EffectiveHP:  4149,
		FireRes:      75,
		ColdRes:      75,
		LightningRes: 75,
		ChaosRes:     0,
	})
	sess := h.ensureMCP()
	sess.setSnap(filledMercenarySnap())
	sess.markWrotePage()
	sess.markCalcFresh()
	out, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["calcStale"]) {
		t.Fatalf("fresh calc must not be stale, got %#v", out)
	}
	if !asBool(out["quoteTheseNumbers"]) {
		t.Fatalf("fresh calc must set quoteTheseNumbers true so the reply can describe the window, got %#v", out)
	}
	calc, _ := out["calc"].(map[string]any)
	if !asBool(calc["quoteTheseNumbers"]) {
		t.Fatalf("calc payload must set quoteTheseNumbers true, got %#v", calc)
	}
}

func TestRingmailGauntletsFlaggedOn99(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Items: []Item{
			{Slot: "Gloves", Lines: []string{"Rarity: Rare", "Ringmail Gauntlets"}},
		},
	}
	left := campaignGearLeft(snap)
	blob := fmt.Sprint(left)
	if !strings.Contains(blob, "Ringmail Gauntlets") {
		t.Fatalf("99 must flag campaign gloves, got %#v", left)
	}
	if !strings.Contains(blob, "suggestedBases") {
		t.Fatalf("campaign gloves must suggest endgame bases, got %#v", left)
	}
	suggest := ""
	for _, row := range left {
		suggest += fmt.Sprint(row["suggestedBases"])
	}
	if !strings.Contains(suggest, "Blacksteel Gauntlets") && !strings.Contains(suggest, "Vaal Wraps") && !strings.Contains(suggest, "Massive Mitts") && !strings.Contains(suggest, "Vaal Mitts") {
		t.Fatalf("99 leftover gloves must suggest endgame bases, got %s", suggest)
	}
	for _, campaign := range []string{"Stocky Mitts", "Torn Gloves", "Golden Bracers", "Fists of Stone", "Gauze Wraps", "Suede Bracers", "Rope Cuffs", "Ringmail Gauntlets"} {
		if strings.Contains(suggest, campaign) {
			t.Fatalf("99 leftover suggestions must not be campaign gloves %s: %s", campaign, suggest)
		}
	}
}

func TestReturnTo99RestoresEndgameTreeAndGear(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	nodes := make([]int, 40)
	for i := range nodes {
		nodes[i] = 3000 + i
	}
	endgame := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Nodes:      append([]int{50986}, nodes...),
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", Level: 20}}}},
		Items: []Item{
			{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "破城弩", "Siege Crossbow"}},
			{Slot: "Amulet", Lines: []string{"Rarity: Rare", "Gold Amulet"}},
			{Slot: "Belt", Lines: []string{"Rarity: Rare", "Heavy Belt"}},
		},
	}
	sess.setSnap(endgame)
	down, err := sess.Call(ToolEditLevel, map[string]any{"level": 12})
	if err != nil {
		t.Fatal(err)
	}
	if asString(down["reason"]) == "stageNotRebuilt" {
		t.Fatalf("must not refuse edit_level, got %#v", down)
	}
	if displayedPassiveCount(sess.live()) > displayedPassiveBudget(12) {
		t.Fatalf("level 12 must clip talents to budget, have=%d budget=%d", displayedPassiveCount(sess.live()), displayedPassiveBudget(12))
	}
	if highestGemLevel(sess.live()) > 12 {
		t.Fatalf("level 12 must cap gems, got %d", highestGemLevel(sess.live()))
	}
	campaign := sess.live()
	campaign.Items = []Item{
		{Slot: "Gloves", Lines: []string{"Rarity: Rare", "Stocky Mitts"}},
		{Slot: "Amulet", Lines: []string{"Rarity: Rare", "Amber Amulet"}},
		{Slot: "Belt", Lines: []string{"Rarity: Rare", "Rawhide Belt"}},
	}
	sess.setSnap(campaign)
	back, err := sess.Call(ToolEditLevel, map[string]any{"level": 99})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(back["restoredStage"]) {
		t.Fatalf("return to 99 must restore the saved stage, got %#v", back)
	}
	live := sess.live()
	if live.Level != 99 {
		t.Fatalf("level must be 99, got %d", live.Level)
	}
	if displayedPassiveCount(live) != displayedPassiveCount(endgame) {
		t.Fatalf("99 tree must come back, have=%d want=%d", displayedPassiveCount(live), displayedPassiveCount(endgame))
	}
	if highestGemLevel(live) != 20 {
		t.Fatalf("99 gems must come back, got %d", highestGemLevel(live))
	}
	if itemCatalogBase(slotItem(live, "Weapon 1")) != "Siege Crossbow" {
		t.Fatalf("99 weapon must come back, got %q", slotItem(live, "Weapon 1").Lines)
	}
	if itemCatalogBase(slotItem(live, "Amulet")) != "Gold Amulet" {
		t.Fatalf("99 must not keep campaign amulet, got %q", slotItem(live, "Amulet").Lines)
	}
	if itemCatalogBase(slotItem(live, "Belt")) != "Heavy Belt" {
		t.Fatalf("99 must not keep campaign belt, got %q", slotItem(live, "Belt").Lines)
	}
	if itemCatalogBase(slotItem(live, "Gloves")) == "Stocky Mitts" {
		t.Fatal("99 must not keep campaign gloves")
	}
}

func TestAppliedWindowFactsMatchLastApply(t *testing.T) {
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
		DPS:          2714.17,
		Life:         1907,
		EnergyShield: 0,
		Armour:       1494,
		Evasion:      428,
		Block:        0,
		EffectiveHP:  4399,
		FireRes:      75,
		ColdRes:      75,
		LightningRes: 75,
		ChaosRes:     32,
	})
	sess := h.ensureMCP()
	snap := filledMercenarySnap()
	for i, it := range snap.Items {
		if normalizeEquipmentSlot(it.Slot) == "Weapon 1" {
			snap.Items[i].Lines = []string{"Rarity: Rare", "破城弩", "Siege Crossbow", "--------", "18% increased Attack Speed"}
		}
	}
	sess.setSnap(snap)
	sess.markWrotePage()
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	win, _ := apply["appliedWindow"].(map[string]any)
	if win == nil {
		t.Fatalf("apply must attach appliedWindow, got %#v", apply)
	}
	if asInt(win["fireRes"]) != 75 || asInt(win["coldRes"]) != 75 || asInt(win["lightningRes"]) != 75 {
		t.Fatalf("appliedWindow must quote window resists 75/75/75, got %#v", win)
	}
	if !strings.Contains(fmt.Sprint(win["items"]), "破城弩") {
		t.Fatalf("appliedWindow items must include the window rare name 破城弩, got %#v", win["items"])
	}
	if _, err := sess.Call(ToolEditLevel, map[string]any{"level": 98}); err != nil {
		t.Fatal(err)
	}
	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(read["calcStale"]) || asBool(read["quoteTheseNumbers"]) {
		t.Fatalf("edits after apply must be stale and not quotable, got %#v", read)
	}
	again, _ := read["appliedWindow"].(map[string]any)
	if again == nil {
		t.Fatalf("appliedWindow should still exist as a prior apply, got %#v", read)
	}
	if asBool(again["quoteTheseNumbers"]) {
		t.Fatalf("appliedWindow at another level must not quoteTheseNumbers, got %#v", again)
	}
	if !asBool(again["appliedWindowNotCurrentLevel"]) {
		t.Fatalf("appliedWindow must say it is not the current level, got %#v", again)
	}
	if again["dps"] != nil || again["fireRes"] != nil || again["items"] != nil {
		t.Fatalf("must not feed the earlier level's numbers or items as the live window, got %#v", again)
	}
}

func TestAmberAmuletAndRawhideBeltFlaggedOn99(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Items: []Item{
			{Slot: "Amulet", Lines: []string{"Rarity: Rare", "Amber Amulet"}},
			{Slot: "Belt", Lines: []string{"Rarity: Rare", "Rawhide Belt"}},
		},
	}
	left := campaignGearLeft(snap)
	blob := fmt.Sprint(left)
	if !strings.Contains(blob, "Amber Amulet") || !strings.Contains(blob, "Rawhide Belt") {
		t.Fatalf("99 must flag campaign jewellery, got %#v", left)
	}
}

func TestLv60KeepsLv12JewelleryIsNotRebuilt(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      60,
		Items: []Item{
			{Slot: "Amulet", Lines: []string{"Rarity: Rare", "Amber Amulet"}},
			{Slot: "Belt", Lines: []string{"Rarity: Rare", "Rawhide Belt"}},
			{Slot: "Ring 1", Lines: []string{"Rarity: Rare", "Golden Hoop"}},
			{Slot: "Ring 2", Lines: []string{"Rarity: Rare", "Golden Hoop"}},
		},
	}
	left := campaignGearLeft(snap)
	blob := fmt.Sprint(left)
	if !strings.Contains(blob, "Amber Amulet") || !strings.Contains(blob, "Rawhide Belt") || !strings.Contains(blob, "Golden Hoop") {
		t.Fatalf("lv60 must flag lv12 jewellery, got %#v", left)
	}
	if stageFitsLevel(snap) {
		t.Fatal("lv60 with lv12 jewellery must not count as a rebuilt campaign stage")
	}
}

func TestLv30KeepsLv12JewelleryIsNotRebuilt(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 97.64, Life: 280})
	sess := h.ensureMCP()
	lv12 := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      12,
		Nodes:      []int{100, 101, 102, 103, 104, 105, 106, 107},
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", Level: 8}}}},
		Items: []Item{
			{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "起步弩", "Sturdy Crossbow"}},
			{Slot: "Helmet", Lines: []string{"Rarity: Rare", "Rusted Greathelm"}},
			{Slot: "Body Armour", Lines: []string{"Rarity: Rare", "Leather Vest"}},
			{Slot: "Gloves", Lines: []string{"Rarity: Rare", "Stocky Mitts"}},
			{Slot: "Boots", Lines: []string{"Rarity: Rare", "Rough Greaves"}},
			{Slot: "Amulet", Lines: []string{"Rarity: Rare", "起步護符", "Amber Amulet"}},
			{Slot: "Belt", Lines: []string{"Rarity: Rare", "起步腰帶", "Rawhide Belt"}},
			{Slot: "Ring 1", Lines: []string{"Rarity: Rare", "起步指環", "Iron Ring"}},
			{Slot: "Ring 2", Lines: []string{"Rarity: Rare", "起步指環", "Iron Ring"}},
		},
	}
	sess.setSnap(lv12)
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if out := sess.toolSetRoute(livePromptRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	if _, err := sess.Call(ToolApply, nil); err != nil {
		t.Fatal(err)
	}
	lv30, err := sess.Call(ToolEditLevel, map[string]any{"level": 30})
	if err != nil {
		t.Fatal(err)
	}
	if asString(lv30["reason"]) == "stageNotRebuilt" {
		t.Fatalf("must not refuse edit_level, got %#v", lv30)
	}
	next := sess.live()
	next.Items = []Item{
		{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "起步弩", "Sturdy Crossbow"}},
		{Slot: "Helmet", Lines: []string{"Rarity: Rare", "尖頂頭盔", "Spired Greathelm"}},
		{Slot: "Body Armour", Lines: []string{"Rarity: Rare", "堅鋼胸甲", "Steel Plate"}},
		{Slot: "Gloves", Lines: []string{"Rarity: Rare", "分段護腕", "Bolstered Mitts"}},
		{Slot: "Boots", Lines: []string{"Rarity: Rare", "鑲邊脛甲", "Trimmed Greaves"}},
		{Slot: "Amulet", Lines: []string{"Rarity: Rare", "起步護符", "Amber Amulet"}},
		{Slot: "Belt", Lines: []string{"Rarity: Rare", "起步腰帶", "Rawhide Belt"}},
		{Slot: "Ring 1", Lines: []string{"Rarity: Rare", "起步指環", "Iron Ring"}},
		{Slot: "Ring 2", Lines: []string{"Rarity: Rare", "起步指環", "Iron Ring"}},
	}
	sess.setSnap(next)
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 147.71, Life: 612})
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asBool(apply["stageFitsLevel"]) {
		t.Fatalf("lv30 with lv12 weapon and jewellery must not count as rebuilt, got %#v", apply)
	}
	slots := fmt.Sprint(apply["slotsUnchangedFromStage"])
	for _, want := range []string{"Weapon 1", "Amulet", "Belt", "Ring 1", "Ring 2"} {
		if !strings.Contains(slots, want) {
			t.Fatalf("slotsUnchangedFromStage must include %s, got %s", want, slots)
		}
	}
	for _, lv := range sess.measuredLevelList() {
		if lv == 30 {
			t.Fatalf("30 with lv12 jewellery must not count as measured, got %v", sess.measuredLevelList())
		}
	}
}

func TestParkedCampaignWindowDoesNotQuoteEndgameApply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 10716, Life: 2615, EnergyShield: 0,
		Armour: 3233, Evasion: 832, Block: 0, EffectiveHP: 5764,
		FireRes: 75, ColdRes: 48, LightningRes: 20, ChaosRes: 75,
	})
	sess := h.ensureMCP()
	endgame := filledMercenarySnap()
	endgame.Level = 99
	sess.setSnap(endgame)
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if out := sess.toolSetRoute(livePromptRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	win, _ := apply["appliedWindow"].(map[string]any)
	if asFloat(win["dps"]) != 10716 {
		t.Fatalf("99 apply may quote its own numbers, got %#v", win)
	}
	if _, err := sess.Call(ToolEditLevel, map[string]any{"level": 30}); err != nil {
		t.Fatal(err)
	}
	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(read["parkedOffEndgame"]) {
		t.Fatalf("lv30 with a saved 99 must be parkedOffEndgame, got %#v", read)
	}
	if asInt(read["returnToLevel"]) != 99 {
		t.Fatalf("must tell the model to return to 99, got %#v", read)
	}
	if asBool(read["quoteTheseNumbers"]) {
		t.Fatalf("must not quote the 99 apply while parked at 30, got %#v", read)
	}
	again, _ := read["appliedWindow"].(map[string]any)
	if !asBool(again["appliedWindowNotCurrentLevel"]) {
		t.Fatalf("appliedWindow must not be the live 30 window, got %#v", again)
	}
	if again["dps"] != nil {
		t.Fatalf("must not attach 99 DPS while live is 30, got %#v", again)
	}
	if fmt.Sprint(again["items"]) != "" && again["items"] != nil {
		t.Fatalf("must not list 99 items as the live window, got %#v", again)
	}
	note := sess.afterCapWorkNote()
	if !strings.Contains(note, "停在 lv30") || !strings.Contains(note, "99") {
		t.Fatalf("after-cap must say return to 99 from lv30, got %s", note)
	}
	if strings.Contains(note, "10716") {
		t.Fatalf("after-cap must not quote the earlier 99 DPS, got %s", note)
	}
	if liveBuildIncomplete(sess) != true {
		t.Fatal("parked campaign window must stay unfinished so tools remain available")
	}
	explained := "視窗停在 30 級，終局套還在 99 的存檔。我先把戰役階段做完再回到 99。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if play.reply != explained {
		t.Fatalf("must keep the model's own reply, got %s", play.reply)
	}
	for _, c := range play.calls {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" {
			t.Fatalf("must not reintroduce host gates, calls=%v", play.calls)
		}
	}
}

func TestParkedNoteDoesNotYankTo99WhenNoUnmeasuredRoute(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	resetItemModCatalogForTest()
	ensureItemModCatalog()
	prevFetch := researchLiveFetch
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		t.Fatalf("named-base affix query must not fetch %s", rawURL)
		return 0, nil, nil
	}
	defer func() { researchLiveFetch = prevFetch }()
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 2030.87, Life: 2658, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 26})
	sess := h.ensureMCP()
	end := filledMercenarySnap()
	end.Level = 99
	sess.setSnap(end)
	sess.saveStageSnap(99, end)
	sess.markWrotePage()
	camp := mercenaryGrenadeSnap()
	camp.Level = 12
	sess.setSnap(camp)
	if parked, liveLv, endLv := sess.parkedOffEndgame(); !parked || liveLv != 12 || endLv != 99 {
		t.Fatalf("setup must be parked at 12 with a 99 snap, parked=%v live=%d end=%d", parked, liveLv, endLv)
	}
	assertNoYank := func(label, blob string) {
		t.Helper()
		if strings.Contains(blob, "請立刻 webpob_edit_level") {
			t.Fatalf("%s must not yank back to 99, got %s", label, blob)
		}
		if !strings.Contains(blob, "停在 lv12") {
			t.Fatalf("%s must still say the window is parked at lv12, got %s", label, blob)
		}
	}
	assertNoYank("parkedOffEndgameNote", sess.parkedOffEndgameNote())
	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertNoYank("read_build", formatAny(read))
	research, err := sess.Call(ToolResearch, map[string]any{
		"query": "Siege Crossbow projectile damage area damage affixes PoE2",
	})
	if err != nil {
		t.Fatal(err)
	}
	assertNoYank("research", formatAny(research)+" "+sess.inspectWorkHint())
	lv, err := sess.Call(ToolEditLevel, map[string]any{"level": 12})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(lv["ok"]) {
		t.Fatalf("edit_level 12 must still run, got %#v", lv)
	}
	assertNoYank("edit_level", formatAny(lv)+" "+sess.parkedOffEndgameNote())
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if out := sess.toolSetRoute(livePromptRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	for _, lv := range []int{12, 30, 55, 75, 99} {
		sess.noteMeasuredStage(lv, 1)
	}
	if unmeasured := sess.unmeasuredRouteStages(); len(unmeasured) != 0 {
		t.Fatalf("fixture must have no unmeasured route stages, got %v", unmeasured)
	}
	assertNoYank("measured-route parked note", sess.parkedOffEndgameNote())
	assertNoYank("inspect after measured route", sess.inspectWorkHint())
	assertNoYank("after-cap after measured route", sess.afterCapWorkNote())
}

func TestCampaignNoopShowsCurrentSlotWithoutBlocking(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      30,
		Items: []Item{
			{Slot: "Helmet", Lines: []string{"Rarity: Rare", "尖頂頭盔", "Spired Greathelm", "--------", "+20 to maximum Life"}},
		},
	})
	sess.markWrotePage()
	sess.saveStageSnap(99, filledMercenarySnap())
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()
	if out := sess.toolSetRoute(livePromptRouteArgs()); !asBool(out["ok"]) {
		t.Fatalf("route: %#v", out)
	}
	args := map[string]any{
		"slot":   "Helmet",
		"base":   "Spired Greathelm",
		"name":   "尖頂頭盔",
		"rarity": "Rare",
		"lines":  []any{"+20 to maximum Life"},
	}
	first, err := sess.Call(ToolEditEquipment, args)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(first["ok"]) && asString(first["reason"]) != "noop" {
		// first write may succeed or already match; either is fine
		if asString(first["reason"]) == "abortStuck" {
			t.Fatalf("must not abort, got %#v", first)
		}
	}
	out, err := sess.Call(ToolEditEquipment, args)
	if err != nil {
		t.Fatal(err)
	}
	if asString(out["reason"]) == "abortStuck" || asString(out["reason"]) == "blockedWrites" {
		t.Fatalf("identical no-op must still Call, got %#v", out)
	}
	if asBool(out["ok"]) {
		t.Fatalf("identical write must be a no-op, got %#v", out)
	}
	if !strings.Contains(asString(out["currentItem"]), "Spired Greathelm") && !strings.Contains(asString(out["currentItem"]), "尖頂頭盔") {
		t.Fatalf("noop must show the current helmet, got %#v", out)
	}
	if asInt(out["liveLevel"]) != 30 {
		t.Fatalf("noop must show live level 30, got %#v", out)
	}
	if !asBool(out["parkedOffEndgame"]) {
		t.Fatalf("noop at 30 with a 99 snap must say parkedOffEndgame, got %#v", out)
	}
	text := sess.runMCPTool(ToolEditEquipment, args, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if !strings.Contains(text, "目前這格是") {
		t.Fatalf("noop tool text must name the current slot, got %s", text)
	}
	if !strings.Contains(text, "沒有被擋住") {
		t.Fatalf("noop tool text must not claim the call was blocked, got %s", text)
	}
	if strings.Contains(text, "abortStuck") || strings.Contains(text, "blockedWrites") {
		t.Fatalf("noop must not reintroduce host gates, got %s", text)
	}
}

func TestMissingRouteFactsLeadEquipmentAndAfterCap(t *testing.T) {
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
		Available: true, DPS: 5544.82, Life: 8000, EnergyShield: 2000,
		Armour: 30000, Evasion: 5000, Block: 0, EffectiveHP: 80000,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
	})
	sess := h.ensureMCP()
	sess.setSnap(filledMercenarySnap())
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	calls := make([]string, 0, 20)
	for i := 0; i < 16; i++ {
		calls = append(calls, ToolEditEquipment)
	}
	calls = append(calls, ToolCalc)
	sess.calls = calls
	sess.mu.Unlock()
	routeNote := sess.missingRouteWorkNote()
	if strings.Contains(routeNote, "hasLevelingRoute") {
		t.Fatalf("missing route note must not leak hasLevelingRoute, got %s", routeNote)
	}
	if !strings.Contains(routeNote, "1–99 路線尚未寫入") {
		t.Fatalf("missing route note must state the route is unset, got %s", routeNote)
	}
	if strings.Contains(routeNote, "請立刻 webpob_set_route") {
		t.Fatalf("missing route note must not command set_route, got %s", routeNote)
	}
	hint := sess.inspectWorkHint()
	if !strings.Contains(hint, "1–99 路線尚未寫入") {
		t.Fatalf("inspect facts must state the route is unset, got %s", hint)
	}
	if strings.Contains(hint, "或對玩家") {
		t.Fatalf("inspect facts must not offer explaining instead of set_route, got %s", hint)
	}
	note := sess.afterCapWorkNote()
	if strings.Contains(note, "hasLevelingRoute") {
		t.Fatalf("after-cap must not leak hasLevelingRoute, got %s", note)
	}
	if !strings.Contains(note, "1–99 路線尚未寫入") {
		t.Fatalf("after-cap must state the route is unset, got %s", note)
	}
	if strings.Contains(note, "請 webpob_set_route") {
		t.Fatalf("after-cap must not command set_route, got %s", note)
	}
	if !strings.Contains(note, "工具仍然可用") {
		t.Fatalf("after-cap must keep tools available, got %s", note)
	}
	text := sess.runMCPTool(ToolEditEquipment, siegeCrossbowFireArgs(100, 180), "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(text, "hasLevelingRoute=false") || strings.Contains(text, "hasLevelingRoute=true") {
		t.Fatalf("equipment notes must not leak hasLevelingRoute=false, got %s", text)
	}
	if !strings.Contains(text, "1–99 路線尚未寫入") {
		t.Fatalf("equipment result must state the route is unset, got %s", text)
	}
	if strings.Contains(text, "請立刻 webpob_set_route") {
		t.Fatalf("equipment result must not command set_route, got %s", text)
	}
	if strings.Contains(text, "abortStuck") || strings.Contains(text, "blockedWrites") {
		t.Fatalf("must not reintroduce host gates, got %s", text)
	}
	explained := "這套還沒做完。抗性還有缺口，1 到 99 路線還沒寫，稍後再抽查戰役階段。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		return ai.TurnResult{Content: explained}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if play.reply != explained {
		t.Fatalf("must keep the model's own reply, got %s", play.reply)
	}
}

func TestContinueDroppedTreeUsesEinoADK(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("mcp_model.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	start := strings.Index(src, "func (s *MCPSession) continueDroppedTree(")
	if start < 0 {
		t.Fatal("missing continueDroppedTree")
	}
	end := strings.Index(src[start+1:], "\nfunc ")
	if end < 0 {
		end = len(src) - start
	}
	fn := src[start : start+end]
	if !strings.Contains(fn, "playWithEinoADK") {
		t.Fatal("continueDroppedTree must use the Eino ADK agent loop")
	}
	if strings.Contains(fn, "model.ChatTurn") {
		t.Fatal("continueDroppedTree must not keep a separate ChatTurn loop")
	}
}

func TestCompactAgentMessagesSummarizesOldToolResults(t *testing.T) {
	msgs := []*schema.Message{schema.SystemMessage("sys")}
	for i := 0; i < 12; i++ {
		payload := fmt.Sprintf(`{"ok":true,"level":%d,"xml":"%s"}`, i+1, strings.Repeat("X", 400))
		msgs = append(msgs, &schema.Message{
			Role:             schema.Tool,
			ToolName:         "webpob_read_build",
			Content:          payload,
			ReasoningContent: "secret chain of thought",
		})
	}
	got := compactAgentMessages(msgs)
	if len(got) != len(msgs) {
		t.Fatalf("len=%d want %d", len(got), len(msgs))
	}
	summarized := 0
	full := 0
	for _, m := range got {
		if m.ReasoningContent != "" {
			t.Fatal("ReasoningContent must be stripped so CoT does not bloat later prompts")
		}
		if m.Role != schema.Tool {
			continue
		}
		if strings.Contains(m.Content, "較早一次結果已精簡") {
			summarized++
			if strings.Contains(m.Content, strings.Repeat("X", 400)) {
				t.Fatal("stale tool xml dump must not stay in the prompt")
			}
			continue
		}
		full++
	}
	if summarized != 12-recentToolResultsKeep {
		t.Fatalf("summarized=%d want %d", summarized, 12-recentToolResultsKeep)
	}
	if full != recentToolResultsKeep {
		t.Fatalf("full recent tool results=%d want %d", full, recentToolResultsKeep)
	}
	slim := slimToolOut(map[string]any{"ok": true, "xml": "<PathOfBuilding/>", "nodes": []int{1, 2}, "samples": []string{"huge"}})
	if _, ok := slim["xml"]; ok {
		t.Fatal("slimToolOut must drop xml")
	}
	if _, ok := slim["nodes"]; ok {
		t.Fatal("slimToolOut must drop nodes")
	}
	if _, ok := slim["samples"]; ok {
		t.Fatal("slimToolOut must drop samples")
	}
}

func TestCompactAgentMessagesPreservesRecentAssistantReasoning(t *testing.T) {
	const recentReasoning = "keep this chain of thought for thinking mode"
	msgs := []*schema.Message{schema.SystemMessage("sys")}
	for i := 0; i < 12; i++ {
		reason := fmt.Sprintf("old reasoning %d", i+1)
		if i >= 12-recentReasoningKeep {
			reason = recentReasoning
		}
		msgs = append(msgs, &schema.Message{
			Role:             schema.Assistant,
			Content:          fmt.Sprintf("<think>hidden %d</think>改裝備。", i+1),
			ReasoningContent: reason,
		})
		msgs = append(msgs, &schema.Message{
			Role:             schema.Tool,
			ToolName:         "webpob_read_build",
			Content:          fmt.Sprintf(`{"ok":true,"level":%d}`, i+1),
			ReasoningContent: "tool-side reasoning must never be sent",
		})
	}
	huge := strings.Repeat("長", maxReasoningChars+200)
	msgs = append(msgs, &schema.Message{
		Role:             schema.Assistant,
		Content:          "最後一步。",
		ReasoningContent: huge,
	})
	got := compactAgentMessages(msgs)
	asst := []*schema.Message{}
	for _, m := range got {
		if m.Role == schema.Tool && m.ReasoningContent != "" {
			t.Fatal("tool ReasoningContent must stay stripped")
		}
		if m.Role == schema.Assistant {
			asst = append(asst, m)
			if strings.Contains(m.Content, "<think>") {
				t.Fatalf("assistant Content must still strip <think>, got %q", m.Content)
			}
		}
	}
	if len(asst) != 13 {
		t.Fatalf("assistant count=%d want 13", len(asst))
	}
	keepFrom := len(asst) - recentReasoningKeep
	if keepFrom < 0 {
		keepFrom = 0
	}
	for i, m := range asst {
		if i < keepFrom {
			if m.ReasoningContent != "" {
				t.Fatalf("older assistant %d must clear ReasoningContent, got %q", i, m.ReasoningContent)
			}
			continue
		}
		if m.ReasoningContent == "" {
			t.Fatalf("recent assistant %d must keep ReasoningContent", i)
		}
		if i == len(asst)-1 {
			if len([]rune(m.ReasoningContent)) != maxReasoningChars {
				t.Fatalf("extreme reasoning must cap at %d runes, got %d", maxReasoningChars, len([]rune(m.ReasoningContent)))
			}
			continue
		}
		if m.ReasoningContent != recentReasoning {
			t.Fatalf("recent assistant %d reasoning=%q want %q", i, m.ReasoningContent, recentReasoning)
		}
	}
}

func TestCompactAgentMessagesCollapsesIdenticalFailingCalls(t *testing.T) {
	payload := `{"ok":false,"tool":"webpob_edit_equipment","slot":"Amulet","reason":"tooManySuffixes","prefixLines":[],"suffixLines":["+12% to Fire Resistance","+12% to Cold Resistance","+12% to Lightning Resistance","+12% to Chaos Resistance"],"legalSuffixes":["+15% to Fire Resistance"],"hint":"前綴／後綴數量超過稀有上限"}`
	args := `{"slot":"Amulet","base":"Gold Amulet","rarity":"Rare","lines":["+12% to Fire Resistance","+12% to Cold Resistance","+12% to Lightning Resistance","+12% to Chaos Resistance"]}`
	msgs := []*schema.Message{schema.SystemMessage("sys")}
	for i := 0; i < 8; i++ {
		id := fmt.Sprintf("call_%d", i)
		msgs = append(msgs, &schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				ID:       id,
				Function: schema.FunctionCall{Name: ToolEditEquipment, Arguments: args},
			}},
		})
		msgs = append(msgs, &schema.Message{
			Role:       schema.Tool,
			ToolName:   ToolEditEquipment,
			ToolCallID: id,
			Content:    payload,
		})
	}
	got := compactAgentMessages(msgs)
	toolN, asstN := 0, 0
	var lastTool *schema.Message
	for _, m := range got {
		switch m.Role {
		case schema.Tool:
			toolN++
			lastTool = m
		case schema.Assistant:
			if len(m.ToolCalls) > 0 {
				asstN++
			}
		}
	}
	if toolN != 1 {
		t.Fatalf("identical failing tool results=%d want 1 collapsed copy, msgs=%d", toolN, len(got))
	}
	if asstN != 1 {
		t.Fatalf("assistant tool-call messages=%d want 1 (latest only)", asstN)
	}
	if lastTool == nil {
		t.Fatal("missing collapsed tool result")
	}
	if !strings.Contains(lastTool.Content, `"repeatCount":8`) {
		t.Fatalf("latest copy must include repeatCount=8, got %s", lastTool.Content)
	}
	if !strings.Contains(lastTool.Content, "連續失敗 8 次") {
		t.Fatalf("must state the exact call failed 8 times, got %s", lastTool.Content)
	}
	if !strings.Contains(lastTool.Content, "已從上下文摺疊") {
		t.Fatalf("must note earlier duplicate attempts were collapsed, got %s", lastTool.Content)
	}

	other := append([]*schema.Message{}, msgs[:5]...)
	other = append(other, &schema.Message{
		Role:     schema.Tool,
		ToolName: ToolEditSupport,
		Content:  `{"ok":false,"reason":"unknownSupport","support":"Ballistae Support"}`,
	})
	other = append(other, msgs[5:]...)
	split := compactAgentMessages(other)
	failEq, failSup := 0, 0
	for _, m := range split {
		if m.Role != schema.Tool {
			continue
		}
		switch m.ToolName {
		case ToolEditEquipment:
			failEq++
		case ToolEditSupport:
			failSup++
		}
	}
	if failSup != 1 {
		t.Fatalf("different failing tool must stay, support copies=%d", failSup)
	}
	if failEq < 1 {
		t.Fatalf("equipment failures must still be present after a different call, eq=%d", failEq)
	}
}

func TestCompactAgentMessagesCollapsesShortFailingCycles(t *testing.T) {
	uniqueFail := `{"ok":false,"tool":"webpob_edit_equipment","slot":"Weapon 1","reason":"unknownUnique","hint":"Rarity: UNIQUE 必須是傳奇目錄裡的真實傳奇"}`
	rareFail := `{"ok":false,"tool":"webpob_edit_equipment","slot":"Weapon 1","reason":"uniqueNameOnRare","hint":"名稱是傳奇，不能當稀有物品名"}`
	uniqueArgs := `{"slot":"Weapon 1","rarity":"UNIQUE","name":"The Last Lament","base":"Siege Crossbow"}`
	rareArgs := `{"slot":"Weapon 1","rarity":"RARE","name":"The Last Lament","base":"Desolate Crossbow","lines":["15% increased Attack Speed"]}`
	msgs := []*schema.Message{schema.SystemMessage("sys")}
	for i := 0; i < 6; i++ {
		idU := fmt.Sprintf("u_%d", i)
		idR := fmt.Sprintf("r_%d", i)
		msgs = append(msgs, &schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				ID:       idU,
				Function: schema.FunctionCall{Name: ToolEditEquipment, Arguments: uniqueArgs},
			}},
		})
		msgs = append(msgs, &schema.Message{
			Role:       schema.Tool,
			ToolName:   ToolEditEquipment,
			ToolCallID: idU,
			Content:    uniqueFail,
		})
		msgs = append(msgs, &schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				ID:       idR,
				Function: schema.FunctionCall{Name: ToolEditEquipment, Arguments: rareArgs},
			}},
		})
		msgs = append(msgs, &schema.Message{
			Role:       schema.Tool,
			ToolName:   ToolEditEquipment,
			ToolCallID: idR,
			Content:    rareFail,
		})
	}
	got := compactAgentMessages(msgs)
	toolN := 0
	var lastTool *schema.Message
	for _, m := range got {
		if m.Role == schema.Tool && m.ToolName == ToolEditEquipment {
			toolN++
			lastTool = m
		}
	}
	if toolN > 3 {
		t.Fatalf("period-2 failing cycle must collapse, tool copies=%d msgs=%d", toolN, len(got))
	}
	if lastTool == nil {
		t.Fatal("missing collapsed cycle tool result")
	}
	if !strings.Contains(lastTool.Content, "交替失敗") && !strings.Contains(lastTool.Content, "failCyclePeriod") {
		t.Fatalf("must annotate the alternating cycle, got %s", lastTool.Content)
	}
	if !strings.Contains(lastTool.Content, "exampleArgs") && !strings.Contains(lastTool.Content, "改寫法") {
		t.Fatalf("cycle notice must tell the Agent to inspect schema/error, got %s", lastTool.Content)
	}
}

func TestSummarizeToolResultKeepsCompliantFalse(t *testing.T) {
	raw := `{"ok":true,"compliant":false,"stageFitsLevel":false,"level":12,"complianceProblems":["寶石解鎖過高","頭盔穿不下"]}`
	got := summarizeToolResult("webpob_edit_level", raw)
	if !strings.Contains(got, "compliant=false") {
		t.Fatalf("compacted older result must keep compliant=false, got %q", got)
	}
	if !strings.Contains(got, "stageFitsLevel=false") {
		t.Fatalf("compacted older result must keep stageFitsLevel, got %q", got)
	}
	if !strings.Contains(got, "寶石解鎖過高") {
		t.Fatalf("compacted older result must keep complianceProblems, got %q", got)
	}
	prefixed := "compliant=false。ok=true 只代表這次寫入沒被擋住，不是合規，也不是這一階段做完。 寶石解鎖過高。\n" + raw
	got2 := summarizeToolResult("webpob_apply", prefixed)
	if !strings.Contains(got2, "compliant=false") {
		t.Fatalf("prefixed tool result must still keep compliant=false after compact, got %q", got2)
	}
	if !strings.Contains(got2, "頭盔穿不下") {
		t.Fatalf("prefixed tool result must keep complianceProblems after compact, got %q", got2)
	}
	unmeasured := `{"ok":true,"compliant":true,"stageFitsLevel":true,"level":12,"unmeasuredCurrentStage":true}`
	got3 := summarizeToolResult("webpob_edit_equipment", unmeasured)
	if !strings.Contains(got3, "unmeasuredCurrentStage=true") {
		t.Fatalf("compacted older result must keep unmeasuredCurrentStage, got %q", got3)
	}
	leave := `{"ok":true,"level":30,"unmeasuredLeaving":12}`
	got4 := summarizeToolResult("webpob_edit_level", leave)
	if !strings.Contains(got4, "unmeasuredLeaving=12") {
		t.Fatalf("compacted older result must keep unmeasuredLeaving, got %q", got4)
	}
}

func TestCompliantUnappliedCampaignStageTellsAgentToApply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 12
	sess.setSnap(snap)
	sess.markWrotePage()
	sess.markBuildDirty()
	text := sess.runMCPTool(ToolReadBuild, nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if !strings.Contains(text, "尚未套用到本機視窗") && !strings.Contains(text, "不在 measuredLevels") {
		t.Fatalf("compliant unapplied lv12 must report that this level is not in measuredLevels, got %s", text)
	}
	if strings.Contains(text, "請立刻 webpob_edit_level") {
		t.Fatalf("must not yank the Agent to another level, got %s", text)
	}
	leave := sess.runMCPTool(ToolEditLevel, map[string]any{"level": 30}, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if !strings.Contains(leave, "離開 Lv.12 時這個等級不在 measuredLevels") {
		t.Fatalf("leaving unapplied lv12 must say it was not measured, got %s", leave)
	}
	if !strings.Contains(leave, "這次等級切換沒有被擋住") {
		t.Fatalf("edit_level must not be refused, got %s", leave)
	}
	if sess.live().Level != 30 {
		t.Fatalf("edit_level must still switch to 30, got %d", sess.live().Level)
	}
	for _, lv := range sess.measuredLevelList() {
		if lv == 12 {
			t.Fatalf("unapplied lv12 must not enter measuredLevels, got %v", sess.measuredLevelList())
		}
	}
}

type captureChatModel struct {
	got []*schema.Message
}

func (m *captureChatModel) Generate(_ context.Context, input []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.got = input
	return &schema.Message{Role: schema.Assistant, Content: "ok"}, nil
}

func (m *captureChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func (m *captureChatModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func TestCompactPromptRetriesTransientEOF(t *testing.T) {
	prev := transientModelBackoff
	transientModelBackoff = []time.Duration{0, 0, 0}
	t.Cleanup(func() { transientModelBackoff = prev })

	inner := &eofThenOKModel{failN: 2}
	cm := wrapCompactPrompt(inner)
	got, err := cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("bd")})
	if err != nil {
		t.Fatalf("transient EOF must retry, err=%v n=%d", err, inner.n)
	}
	if inner.n != 3 {
		t.Fatalf("2 EOFs then success must take 3 Generate calls, got %d", inner.n)
	}
	if got == nil || got.Content != "ok" {
		t.Fatalf("must return the recovered completion, got %#v", got)
	}

	fail := &eofThenOKModel{failN: 99, fail: io.EOF}
	always := wrapCompactPrompt(fail)
	if _, err := always.Generate(context.Background(), []*schema.Message{schema.UserMessage("bd")}); err == nil {
		t.Fatal("exhausted EOF retries must surface the error")
	}
	if fail.n != 1+transientModelRetryMax {
		t.Fatalf("retries=%d want %d", fail.n, 1+transientModelRetryMax)
	}

	perm := &eofThenOKModel{failN: 99, fail: errors.New("HTTP 400 bad request")}
	if _, err := wrapCompactPrompt(perm).Generate(context.Background(), []*schema.Message{schema.UserMessage("bd")}); err == nil {
		t.Fatal("4xx must not retry")
	}
	if perm.n != 1 {
		t.Fatalf("non-transient 4xx retries=%d want 1", perm.n)
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	cancelModel := &eofThenOKModel{failN: 99, fail: io.EOF}
	if _, err := wrapCompactPrompt(cancelModel).Generate(canceled, []*schema.Message{schema.UserMessage("bd")}); err == nil {
		t.Fatal("canceled context must not retry")
	}
	if cancelModel.n != 0 {
		t.Fatalf("canceled ctx must not call Generate, n=%d", cancelModel.n)
	}
}

type eofThenOKModel struct {
	n     int
	failN int
	fail  error
}

func (m *eofThenOKModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.n++
	if m.n <= m.failN {
		if m.fail != nil {
			return nil, m.fail
		}
		return nil, io.EOF
	}
	return &schema.Message{Role: schema.Assistant, Content: "ok"}, nil
}

func (m *eofThenOKModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func (m *eofThenOKModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func TestCompactPromptRunsOnEveryGenerate(t *testing.T) {
	inner := &captureChatModel{}
	cm := wrapCompactPrompt(inner)
	var in []*schema.Message
	in = append(in, schema.SystemMessage("sys"))
	in = append(in, &schema.Message{
		Role:             schema.Assistant,
		Content:          "<think>secret chain of thought</think>先看武器。",
		ReasoningContent: "full prior reasoning dump",
	})
	for i := 0; i < 20; i++ {
		in = append(in, &schema.Message{
			Role:             schema.Tool,
			ToolName:         "webpob_read_build",
			Content:          fmt.Sprintf(`{"ok":true,"level":%d,"xml":"%s"}`, i+1, strings.Repeat("X", 200)),
			ReasoningContent: "tool-side reasoning",
		})
		in = append(in, &schema.Message{
			Role:             schema.Assistant,
			Content:          fmt.Sprintf("<think>round %d</think>繼續。", i+1),
			ReasoningContent: strings.Repeat("why ", 40),
		})
	}
	if _, err := cm.Generate(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if inner.got == nil {
		t.Fatal("Generate must call the underlying model")
	}
	summarized := 0
	full := 0
	recentAsst := 0
	for _, m := range inner.got {
		if m.Role == schema.Tool && m.ReasoningContent != "" {
			t.Fatal("tool ReasoningContent must stay stripped on the outgoing Generate request")
		}
		if m.Role == schema.Assistant && (strings.Contains(m.Content, "<think>") || strings.Contains(m.Content, "secret chain")) {
			t.Fatalf("prior assistant <think> Content must be stripped, got %q", m.Content)
		}
		if m.Role == schema.Assistant && m.ReasoningContent != "" {
			recentAsst++
		}
		if m.Role != schema.Tool {
			continue
		}
		if strings.Contains(m.Content, "較早一次結果已精簡") {
			summarized++
			if strings.Contains(m.Content, strings.Repeat("X", 200)) {
				t.Fatal("stale tool dumps must not be sent to the model")
			}
			continue
		}
		full++
	}
	if summarized != 20-recentToolResultsKeep {
		t.Fatalf("summarized=%d want %d", summarized, 20-recentToolResultsKeep)
	}
	if full != recentToolResultsKeep {
		t.Fatalf("full recent tool results=%d want %d", full, recentToolResultsKeep)
	}
	if recentAsst != recentReasoningKeep {
		t.Fatalf("recent assistant ReasoningContent kept=%d want %d", recentAsst, recentReasoningKeep)
	}
}

func TestPlayWithModelSingleRequestTimeoutDoesNotEndChat(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	n := 0
	model := &scriptedModel{fnCtx: func(ctx context.Context, messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		n++
		if ctx.Err() != nil {
			return ai.TurnResult{}, ctx.Err()
		}
		if n == 1 && len(tools) > 0 {
			return ai.TurnResult{}, fmt.Errorf("Client.Timeout exceeded while awaiting headers")
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: "這套傭兵範圍攻擊還在做，主技能是爆炸擲彈。"}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, map[string]any{}), nil
		}
		if !alreadyCalled(messages, ToolCalc) {
			return callTool(ToolCalc, nil), nil
		}
		return ai.TurnResult{Content: "這套傭兵範圍攻擊還在做，主技能是爆炸擲彈。"}, nil
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	play := sess.PlayWithModel(ctx, model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, "本次配裝執行逾時") {
		t.Fatal("a single slow model call must not end the whole build with the timeout sentence")
	}
	if !strings.Contains(play.reply, "爆炸擲彈") {
		t.Fatalf("run must continue after a request timeout, reply=%q n=%d err=%v", play.reply, n, play.err)
	}
	if n < 2 {
		t.Fatalf("timed-out Generate must be retried while the chat deadline remains, n=%d", n)
	}
}

func TestPlayWithModelTimeoutIsErrorNotStaleReply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	stale := "DPS 還是 0。懷疑天賦樹有節點把計算弄壞，先重置天賦測試："
	model := &scriptedModel{fnCtx: func(ctx context.Context, messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		<-ctx.Done()
		return ai.TurnResult{Content: stale}, ctx.Err()
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	play := sess.PlayWithModel(ctx, model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if play.err == nil || !isTimeoutErr(play.err) {
		t.Fatalf("cancelled ctx must be a real error, reply=%q err=%v", play.reply, play.err)
	}
	if strings.Contains(play.reply, "本次配裝執行逾時") {
		t.Fatalf("must not replace the run with the timeout sentence, got %q", play.reply)
	}
	if strings.Contains(play.reply, "DPS 還是 0") || strings.Contains(play.reply, "重置天賦") {
		t.Fatal("must not return stale intermediate assistant text on a cancelled ctx")
	}
}

func TestStartChatDoesNotSetWholeRunDeadline(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fnCtx: func(ctx context.Context, messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if d, ok := ctx.Deadline(); ok {
			if remain := time.Until(d); remain > 5*time.Minute {
				t.Errorf("StartChat must not set a whole-run deadline, remaining=%s", remain)
			}
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: "這套傭兵爆炸擲彈還在做。"}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, nil), nil
		}
		return ai.TurnResult{Content: "這套傭兵爆炸擲彈還在做。"}, nil
	}})
	res := h.StartChat("帮我做一个从lv1到99都强势的范围攻击佣兵的BD", "")
	if strings.Contains(res.Reply, "本次配裝執行逾時") {
		t.Fatalf("StartChat must not substitute the timeout sentence, got %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "爆炸擲彈") {
		t.Fatalf("Agent must give its own reply, got %s", res.Reply)
	}
}

func TestAfterCapKeepsGoingUntilAgentFinishes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	prev := einoMaxIterations
	prevExtra := afterCapMaxIterations
	prevBatches := afterCapMaxBatches
	einoMaxIterations = 2
	afterCapMaxIterations = 2
	afterCapMaxBatches = 0
	defer func() {
		einoMaxIterations = prev
		afterCapMaxIterations = prevExtra
		afterCapMaxBatches = prevBatches
	}()
	n := 0
	spokeWithTools := false
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	play := sess.PlayWithModel(context.Background(), &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{Content: "這是工具關閉後的說明，不該在 Agent 自己停之前出現。"}, nil
		}
		n++
		if n >= 5 {
			spokeWithTools = true
			return ai.TurnResult{Content: "這套傭兵爆炸擲彈我自己看過了，先停在這裡。"}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, nil), nil
		}
		return callTool(ToolCalc, nil), nil
	}}, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if !spokeWithTools {
		t.Fatalf("128+12 must not wrap up before the Agent stops calling tools, n=%d reply=%s", n, play.reply)
	}
	if strings.Contains(play.reply, "工具關閉後") {
		t.Fatalf("must not replace the Agent's own conclusion with wrap-up, got %s", play.reply)
	}
	if !strings.Contains(play.reply, "我自己看過了") {
		t.Fatalf("must keep the Agent's own conclusion, got %s", play.reply)
	}
	if n < 5 {
		t.Fatalf("must grant another afterCap batch until the Agent finishes, n=%d", n)
	}
}

func TestRepeatedFailedSupportLeavesBudgetForRoute(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if einoMaxIterations != maxMCPTotalTurns {
		t.Fatalf("must not raise MaxIterations, got %d want %d", einoMaxIterations, maxMCPTotalTurns)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 906, Life: 1800, Str: 61, Dex: 16, Int: 42, FireRes: 20, ColdRes: 20, LightningRes: 20})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	explained := "輔助名稱不對，我改寫 1–99 路線並補屬性。"
	flip := 0
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolSetRoute) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, `"ok":false`) || strings.Contains(blob, `"repeated":true`) || strings.Contains(blob, "compatibleSupports") {
			return callTool(ToolSetRoute, livePromptRouteArgs()), nil
		}
		flip++
		if flip%2 == 1 {
			return callTool(ToolEditSupport, map[string]any{"skill": "Explosive Grenade", "support": "分裂彈藥"}), nil
		}
		return callTool(ToolEditSupport, map[string]any{"skill": "Explosive Grenade", "support": "InventedSupportXYZ"}), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	nSupport := 0
	sawRoute := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolEditSupport {
			nSupport++
		}
		if c == ToolSetRoute {
			sawRoute = true
		}
	}
	if nSupport > 4 {
		t.Fatalf("repeated failed edit_support must not consume the ReAct loop, edit_support=%d calls=%v", nSupport, sess.Calls())
	}
	if !sawRoute {
		t.Fatalf("after repeated failed supports the model must still set_route, calls=%v", sess.Calls())
	}
}

func TestConsecutiveFailedReadDescLeavesBudgetForBuild(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if einoMaxIterations != maxMCPTotalTurns {
		t.Fatalf("must not raise MaxIterations, got %d want %d", einoMaxIterations, maxMCPTotalTurns)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	explained := "Stun 沒有 IV 以上，我改用已知名稱開新配裝。"
	stuns := []string{"Stun IV", "Stun V", "Stun VI", "Stun VII", "Stun VIII", "Stun IX", "Stun X", "Stun XI", "Stun XII", "Stun XIII"}
	nQuery := 0
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolNewBuild) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, `"ok":false`) || strings.Contains(blob, `"repeated":true`) {
			return callTool(ToolNewBuild, map[string]any{
				"class": "Mercenary",
				"skill": "Explosive Grenade",
				"level": 99,
			}), nil
		}
		q := stuns[0]
		if nQuery < len(stuns) {
			q = stuns[nQuery]
		}
		nQuery++
		return callTool(ToolReadDesc, map[string]any{"query": q}), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	nRead := 0
	sawBuild := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolReadDesc {
			nRead++
		}
		if c == ToolNewBuild {
			sawBuild = true
		}
	}
	if nRead < 1 {
		t.Fatalf("failed read_description must still execute the real tool, read_description=%d calls=%v", nRead, sess.Calls())
	}
	if !sawBuild {
		t.Fatalf("after a real failed read_description the model must still new_build, calls=%v", sess.Calls())
	}
}

func TestConsecutiveFailedEditSupportLeavesBudgetForApply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if einoMaxIterations != maxMCPTotalTurns {
		t.Fatalf("must not raise MaxIterations, got %d want %d", einoMaxIterations, maxMCPTotalTurns)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	explained := "輔助名稱不對，我改用 compatibleSupports 再 apply。"
	guesses := []string{"Ballista IV", "Ballista V", "Ballista VI", "Ballista VII", "Ballista VIII", "Ballista IX", "Ballista X", "Ballista XI", "Ballista XII", "Ballista XIII"}
	nQuery := 0
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolApply) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, `"ok":false`) || strings.Contains(blob, `"repeated":true`) {
			return callTool(ToolApply, map[string]any{}), nil
		}
		q := guesses[0]
		if nQuery < len(guesses) {
			q = guesses[nQuery]
		}
		nQuery++
		return callTool(ToolEditSupport, map[string]any{"skill": "Explosive Grenade", "support": q}), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	nSupport := 0
	sawApply := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolEditSupport {
			nSupport++
		}
		if c == ToolApply {
			sawApply = true
		}
	}
	if nSupport < 1 {
		t.Fatalf("failed edit_support must still execute the real tool, edit_support=%d calls=%v", nSupport, sess.Calls())
	}
	if !sawApply {
		t.Fatalf("after a real failed edit_support the model must still apply, calls=%v", sess.Calls())
	}
}

func TestFailedSupportStreakSurvivesEquipmentEdits(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	explained := "輔助不相容，改 apply。"
	guesses := []string{"Ballista Totem Support", "Ballista IV", "Ballista V", "Ballista VI", "Ballista VII"}
	nQuery := 0
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolApply) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, `"ok":false`) || strings.Contains(blob, `"repeated":true`) {
			return callTool(ToolApply, map[string]any{}), nil
		}
		if strings.Contains(blob, ToolEditSupport) && nQuery%2 == 1 {
			nQuery++
			return callTool(ToolEditEquipment, map[string]any{
				"slot":  "Helmet",
				"base":  "Leather Cap",
				"lines": []any{"+25 to maximum Life"},
			}), nil
		}
		q := guesses[0]
		if nQuery/2 < len(guesses) {
			q = guesses[nQuery/2]
		}
		nQuery++
		return callTool(ToolEditSupport, map[string]any{"skill": "Explosive Grenade", "support": q}), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	nSupport := 0
	sawApply := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolEditSupport {
			nSupport++
		}
		if c == ToolApply {
			sawApply = true
		}
	}
	if nSupport < 1 {
		t.Fatalf("failed edit_support must still execute the real tool, edit_support=%d calls=%v", nSupport, sess.Calls())
	}
	if !sawApply {
		t.Fatalf("after a real failed edit_support the model must still apply, calls=%v", sess.Calls())
	}
}

func TestFailedSupportStreakDoesNotBlockValidWrite(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	for _, q := range []string{"Ballista Totem Support", "Ballista IV", "Ballista V"} {
		out, err := sess.Call(ToolEditSupport, map[string]any{"skill": "Explosive Grenade", "support": q})
		if err != nil {
			t.Fatal(err)
		}
		if asBool(out["ok"]) {
			t.Fatalf("guess %s must fail, got %#v", q, out)
		}
	}
	out, err := sess.Call(ToolEditSupport, map[string]any{"skill": "Explosive Grenade", "support": "Payload"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("valid support after failed guesses must still write, got %#v", out)
	}
	if asBool(out["repeated"]) || asString(out["reason"]) == "consecutiveFailedTool" {
		t.Fatalf("support streak must not be a host gate that blocks a useful write, got %#v", out)
	}
}

func TestConsecutiveFailedEditAttributeLeavesBudgetForCalc(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if einoMaxIterations != maxMCPTotalTurns {
		t.Fatalf("must not raise MaxIterations, got %d want %d", einoMaxIterations, maxMCPTotalTurns)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Nodes = append(append([]int(nil), snap.Nodes...), 1207)
	sess.setSnap(snap)
	sess.markWrotePage()
	explained := "屬性節點猜錯了，我改用 allocatedAttributeChoiceNodes 再 calc。"
	guesses := []int{90001, 90002, 90003, 90004, 90005, 90006, 90007, 90008, 90009, 90010}
	nQuery := 0
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolCalc) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, `"ok":false`) || strings.Contains(blob, `"repeated":true`) {
			return callTool(ToolCalc, map[string]any{}), nil
		}
		id := guesses[0]
		if nQuery < len(guesses) {
			id = guesses[nQuery]
		}
		nQuery++
		return callTool(ToolEditAttribute, map[string]any{"nodeId": id, "attr": "dex"}), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	nAttr := 0
	sawCalc := false
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolEditAttribute {
			nAttr++
		}
		if c == ToolCalc {
			sawCalc = true
		}
	}
	if nAttr < 1 {
		t.Fatalf("failed edit_attribute must still execute the real tool, edit_attribute=%d calls=%v", nAttr, sess.Calls())
	}
	if !sawCalc {
		t.Fatalf("after 3 consecutive failed edit_attribute the model must still calc, calls=%v", sess.Calls())
	}
}

func TestCorrectiveEquipmentWriteNotBlockedByLookupConsecutiveRetry(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	live := mercenaryGrenadeSnap()
	live.Level = 12
	sess.setSnap(live)
	sess.markWrotePage()
	explained := "Lv.12 改用拼湊十字弓了。"
	unknowns := []string{"Driftwood Crossbow", "Rusted Coif", "Vaal Gauntlets"}
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if alreadyCalled(messages, ToolSetRoute) {
			return ai.TurnResult{Content: explained}, nil
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: explained}, nil
		}
		nEquip := 0
		for _, m := range messages {
			for _, c := range m.ToolCalls {
				if c.Name == ToolEditEquipment {
					nEquip++
				}
			}
		}
		if nEquip >= 4 {
			return callTool(ToolSetRoute, livePromptRouteArgs()), nil
		}
		if nEquip >= 3 {
			return callTool(ToolEditEquipment, map[string]any{
				"slot":   "Weapon 1",
				"base":   "Makeshift Crossbow",
				"rarity": "Rare",
			}), nil
		}
		base := unknowns[0]
		if nEquip < len(unknowns) {
			base = unknowns[nEquip]
		}
		return callTool(ToolEditEquipment, map[string]any{
			"slot":   "Weapon 1",
			"base":   base,
			"rarity": "Rare",
		}), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if strings.Contains(play.reply, speakWithoutCanned) {
		t.Fatalf("must not fill canned host text, got %s", play.reply)
	}
	nEquip := 0
	for _, c := range sess.Calls() {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", sess.Calls())
		}
		if c == ToolEditEquipment {
			nEquip++
		}
	}
	if nEquip < 4 {
		t.Fatalf("corrective edit_equipment with a new valid Lv.12 base must still Execute, edit_equipment=%d calls=%v", nEquip, sess.Calls())
	}
	got := sess.live()
	blob := strings.Join(slotItem(got, "Weapon 1").Lines, "\n")
	if !strings.Contains(blob, "Makeshift Crossbow") {
		t.Fatalf("valid Makeshift Crossbow must be written after unknown-base failures, items=%v", got.Items)
	}
}

func TestUnfinishedSpeechDoesNotRetryGenerate(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	if !liveBuildIncomplete(sess) {
		t.Fatal("fixture must stay unfinished so a leftover retry would have fired before")
	}
	rec := &recordAllChatModel{}
	cm := wrapUnfinishedSpeech(wrapCompactPrompt(rec), sess)
	if _, err := cm.Generate(context.Background(), []*schema.Message{
		schema.SystemMessage("sys"),
		schema.UserMessage("帮我做一个从lv1到99都强势的范围攻击佣兵的BD"),
	}); err != nil {
		t.Fatal(err)
	}
	if len(rec.inputs) != 1 {
		t.Fatalf("unfinished speech must not retry Generate, got %d", len(rec.inputs))
	}
}

func TestEmptyLengthTruncationRetriesToolCalls(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	inner := &emptyLengthThenToolModel{}
	cm := wrapUnfinishedSpeech(inner, sess)
	got, err := cm.Generate(context.Background(), []*schema.Message{
		schema.SystemMessage("sys"),
		schema.UserMessage("帮我做一个从lv1到99都强势的范围攻击佣兵的BD"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if inner.n != 2 {
		t.Fatalf("empty finish_reason=length must retry Generate once, got %d", inner.n)
	}
	if len(inner.inputs) < 2 {
		t.Fatal("retry must send a continuation Generate")
	}
	blob := ""
	for _, m := range inner.inputs[1] {
		if m != nil {
			blob += m.Content
		}
	}
	if !strings.Contains(blob, emptyLengthContinueNote) {
		t.Fatalf("retry must include empty-length continuation, got %q", blob)
	}
	if strings.Contains(emptyLengthContinueNote, "省略推理") == false {
		t.Fatal("empty-length continuation must tell the model not to skip reasoning")
	}
	if strings.Contains(emptyLengthContinueNote, "不要推理") || strings.Contains(emptyLengthContinueNote, "跳過推理") || strings.Contains(emptyLengthContinueNote, "跳过推理") {
		t.Fatalf("empty-length continuation must not suppress reasoning, got %q", emptyLengthContinueNote)
	}
	if got == nil || len(got.ToolCalls) != 1 || got.ToolCalls[0].Function.Name != ToolEditEquipment {
		t.Fatalf("retry must emit the planned tool calls, got %#v", got)
	}
}

func TestCompactAgentMessagesDropsRecoveredEmptyLengthNudge(t *testing.T) {
	truncated := &schema.Message{
		Role:             schema.Assistant,
		Content:          "",
		ReasoningContent: "long plan that used the whole budget",
		ResponseMeta:     &schema.ResponseMeta{FinishReason: "length"},
	}
	nudge := schema.UserMessage(emptyLengthContinueNote)
	recovered := &schema.Message{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{{
			ID:       "c_read",
			Function: schema.FunctionCall{Name: ToolReadBuild, Arguments: `{}`},
		}},
	}
	got := compactAgentMessages([]*schema.Message{
		schema.SystemMessage("sys"),
		schema.UserMessage("帮我做一个从lv1到99都强势的范围攻击佣兵的BD"),
		truncated,
		nudge,
		recovered,
		schema.UserMessage("continue the build"),
	})
	for _, m := range got {
		if m == nil {
			continue
		}
		if strings.TrimSpace(m.Content) == emptyLengthContinueNote {
			t.Fatalf("recovered history must not keep the empty-length continuation note, got %#v", got)
		}
		if isTruncatedEmptyLengthReply(m) {
			t.Fatalf("recovered history must not keep the truncated empty assistant, got %#v", m)
		}
	}
	retry := compactAgentMessages([]*schema.Message{
		schema.SystemMessage("sys"),
		schema.UserMessage("帮我做一个从lv1到99都强势的范围攻击佣兵的BD"),
		truncated,
		nudge,
	})
	found := false
	for _, m := range retry {
		if m != nil && strings.TrimSpace(m.Content) == emptyLengthContinueNote {
			found = true
		}
	}
	if !found {
		t.Fatalf("active retry must keep the trailing continuation note, got %#v", retry)
	}
	for _, m := range retry {
		if isTruncatedEmptyLengthReply(m) {
			t.Fatalf("active retry must drop the truncated empty assistant, got %#v", retry)
		}
		if m != nil && strings.Contains(m.ReasoningContent, "long plan that used the whole budget") {
			t.Fatalf("active retry must not keep truncated ReasoningContent, got %#v", m)
		}
	}
}

func TestEmptyLengthRetryOmitsTruncatedReasoningContent(t *testing.T) {
	dump := strings.Repeat("PLAN-STEP-TRUNCATED-COT-", 5500)
	inner := &truncatedReasoningThenToolModel{dump: dump}
	cm := wrapUnfinishedSpeech(wrapCompactPrompt(inner), nil)
	got, err := cm.Generate(context.Background(), []*schema.Message{
		schema.SystemMessage("sys"),
		schema.UserMessage("帮我做一个从lv1到99都强势的范围攻击佣兵的BD"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if inner.n != 2 {
		t.Fatalf("empty finish_reason=length must retry Generate once, got %d", inner.n)
	}
	if len(inner.inputs) < 2 {
		t.Fatal("retry must send a continuation Generate")
	}
	for i, msgs := range inner.inputs[1:] {
		for _, m := range msgs {
			if m == nil {
				continue
			}
			if strings.Contains(m.ReasoningContent, "PLAN-STEP-TRUNCATED-COT-") {
				t.Fatalf("retry %d input must not contain truncated ReasoningContent (%d chars)", i+1, len(m.ReasoningContent))
			}
			if strings.Contains(m.Content, "PLAN-STEP-TRUNCATED-COT-") {
				t.Fatalf("retry %d input must not contain truncated reasoning in Content", i+1)
			}
			if isTruncatedEmptyLengthReply(m) {
				t.Fatalf("retry %d input must omit the failed truncated assistant, got %#v", i+1, m)
			}
		}
	}
	blob := ""
	for _, m := range inner.inputs[1] {
		if m != nil {
			blob += m.Content
		}
	}
	if !strings.Contains(blob, emptyLengthContinueNote) {
		t.Fatalf("retry must still include the one-shot continuation note, got %q", blob)
	}
	if got == nil || len(got.ToolCalls) != 1 || got.ToolCalls[0].Function.Name != ToolEditEquipment {
		t.Fatalf("retry must emit the planned tool calls, got %#v", got)
	}
}

func TestEmptyLengthTruncationRetryIsBounded(t *testing.T) {
	inner := &alwaysEmptyLengthModel{}
	cm := wrapUnfinishedSpeech(inner, nil)
	got, err := cm.Generate(context.Background(), []*schema.Message{
		schema.UserMessage("帮我做一个从lv1到99都强势的范围攻击佣兵的BD"),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := 1 + emptyLengthRetryMax
	if inner.n != want {
		t.Fatalf("empty length retries=%d want %d", inner.n, want)
	}
	if got == nil || len(got.ToolCalls) != 0 {
		t.Fatalf("exhausted empty length must not invent tool calls, got %#v", got)
	}
	if spokenText(schemaAssistantText(got)) != "" {
		t.Fatalf("exhausted empty length must stay empty speech, got %q", schemaAssistantText(got))
	}
}

func TestEmptyLengthRetryAppliesSamplingOverrideAndDropsDirectNote(t *testing.T) {
	inner := &alwaysEmptyLengthModel{}
	cm := wrapUnfinishedSpeech(inner, nil)
	if _, err := cm.Generate(context.Background(), []*schema.Message{
		schema.UserMessage("帮我做一个从lv1到99都强势的范围攻击佣兵的BD"),
	}); err != nil {
		t.Fatal(err)
	}
	got := compactAgentMessages([]*schema.Message{
		schema.SystemMessage("sys"),
		schema.UserMessage("帮我做一个从lv1到99都强势的范围攻击佣兵的BD"),
		schema.UserMessage(emptyLengthDirectToolNote),
		{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				ID:       "c_read",
				Function: schema.FunctionCall{Name: ToolReadBuild, Arguments: "{}"},
			}},
		},
		schema.UserMessage("continue"),
	})
	for _, m := range got {
		if m != nil && strings.TrimSpace(m.Content) == emptyLengthDirectToolNote {
			t.Fatalf("recovered history must not keep emptyLengthDirectToolNote, got %#v", got)
		}
	}
}

func TestEmptyLengthRetryStepsDownReasoningEffortAfterFirstRetry(t *testing.T) {
	inner := &alwaysEmptyLengthModel{}
	cm := wrapUnfinishedSpeech(inner, nil)
	if _, err := cm.Generate(context.Background(), []*schema.Message{
		schema.UserMessage("帮我做一个从lv1到99都强势的范围攻击佣兵的BD"),
	}); err != nil {
		t.Fatal(err)
	}
	if len(inner.efforts) != 1+emptyLengthRetryMax {
		t.Fatalf("effort captures=%d want %d", len(inner.efforts), 1+emptyLengthRetryMax)
	}
	if inner.efforts[0] != "" || inner.efforts[1] != "" {
		t.Fatalf("initial Generate and retry #1 must keep configured effort, got %#v", inner.efforts)
	}
	if inner.efforts[2] != emptyLengthStepDownEffort {
		t.Fatalf("retry #2 must step down to %q, got %#v", emptyLengthStepDownEffort, inner.efforts)
	}
	if inner.efforts[3] != emptyLengthEscapeEffort {
		t.Fatalf("retry #3 must step down to %q to escape stuck thinking loops, got %#v", emptyLengthEscapeEffort, inner.efforts)
	}
}

type truncatedReasoningThenToolModel struct {
	n      int
	inputs [][]*schema.Message
	dump   string
}

func (m *truncatedReasoningThenToolModel) Generate(_ context.Context, input []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	cp := make([]*schema.Message, len(input))
	copy(cp, input)
	m.inputs = append(m.inputs, cp)
	m.n++
	if m.n == 1 {
		return &schema.Message{
			Role:             schema.Assistant,
			Content:          "",
			ReasoningContent: m.dump,
			ResponseMeta:     &schema.ResponseMeta{FinishReason: "length"},
		}, nil
	}
	return &schema.Message{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{{
			ID: "c_equip",
			Function: schema.FunctionCall{
				Name:      ToolEditEquipment,
				Arguments: `{"slot":"Body Armour","base":"Vile Robe"}`,
			},
		}},
	}, nil
}

func (m *truncatedReasoningThenToolModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func (m *truncatedReasoningThenToolModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

type emptyLengthThenToolModel struct {
	n      int
	inputs [][]*schema.Message
}

func (m *emptyLengthThenToolModel) Generate(_ context.Context, input []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	cp := make([]*schema.Message, len(input))
	copy(cp, input)
	m.inputs = append(m.inputs, cp)
	m.n++
	if m.n == 1 {
		return &schema.Message{
			Role:             schema.Assistant,
			Content:          "",
			ReasoningContent: "plan four equipment writes then speak",
			ResponseMeta:     &schema.ResponseMeta{FinishReason: "length"},
		}, nil
	}
	return &schema.Message{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{{
			ID: "c_equip",
			Function: schema.FunctionCall{
				Name:      ToolEditEquipment,
				Arguments: `{"slot":"Body Armour","base":"Vile Robe"}`,
			},
		}},
	}, nil
}

func (m *emptyLengthThenToolModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func (m *emptyLengthThenToolModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

type alwaysEmptyLengthModel struct {
	n       int
	efforts []string
}

func (m *alwaysEmptyLengthModel) Generate(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.n++
	m.efforts = append(m.efforts, ai.ReasoningEffortOverride(ctx))
	return &schema.Message{
		Role:             schema.Assistant,
		Content:          "",
		ReasoningContent: "still thinking",
		ResponseMeta:     &schema.ResponseMeta{FinishReason: "length"},
	}, nil
}

func (m *alwaysEmptyLengthModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func (m *alwaysEmptyLengthModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

type recordAllChatModel struct {
	inputs [][]*schema.Message
}

func (m *recordAllChatModel) Generate(_ context.Context, input []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	cp := make([]*schema.Message, len(input))
	copy(cp, input)
	m.inputs = append(m.inputs, cp)
	return &schema.Message{Role: schema.Assistant, Content: "這套還沒完成，生命還不夠。"}, nil
}

func (m *recordAllChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func (m *recordAllChatModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func assertNoConsecutiveAssistants(t *testing.T, gen int, msgs []*schema.Message) {
	t.Helper()
	var last schema.RoleType
	for i, m := range msgs {
		if m == nil {
			continue
		}
		if last == schema.Assistant && m.Role == schema.Assistant {
			t.Fatalf("generate %d message %d is a second consecutive assistant", gen, i)
		}
		last = m.Role
	}
	if n := len(msgs); n > 0 && msgs[n-1] != nil && msgs[n-1].Role == schema.Assistant && len(msgs[n-1].ToolCalls) == 0 {
		t.Fatalf("generate %d request ends with assistant", gen)
	}
}

type countingDeadWriteModel struct {
	n   int
	msg *schema.Message
}

func (m *countingDeadWriteModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.n++
	cp := *m.msg
	return &cp, nil
}

func (m *countingDeadWriteModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func (m *countingDeadWriteModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func sixPrefixWeaponArgs() map[string]any {
	return map[string]any{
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
	}
}

func TestGenerateDoesNotSkipDeadWriteToolCall(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	args := sixPrefixWeaponArgs()
	first, err := sess.Call(ToolEditEquipment, args)
	if err != nil {
		t.Fatal(err)
	}
	if asBool(first["ok"]) {
		t.Fatalf("6 prefixes must refuse first write, got %#v", first)
	}
	raw, _ := json.Marshal(args)
	dead := &schema.Message{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{{
			ID: "call_dead_eq",
			Function: schema.FunctionCall{
				Name:      ToolEditEquipment,
				Arguments: string(raw),
			},
		}},
	}
	inner := &countingDeadWriteModel{msg: dead}
	wrap := wrapUnfinishedSpeech(inner, sess)
	got, err := wrap.Generate(context.Background(), []*schema.Message{schema.UserMessage("x")})
	if err != nil {
		t.Fatal(err)
	}
	if inner.n != 1 {
		t.Fatalf("Generate must not skip or retry the Agent tool call, count=%d", inner.n)
	}
	if got == nil || len(got.ToolCalls) != 1 {
		t.Fatalf("the original tool call must execute, got %#v", got)
	}
	if got.ToolCalls[0].Function.Name != ToolEditEquipment {
		t.Fatalf("must return edit_equipment so ADK executes the real result, got %#v", got.ToolCalls)
	}
}

func TestEmptyLengthTruncationDoesNotEndAgentLoop(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.markWrotePage()
	sawContinue := false
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			t.Fatal("empty finish_reason=length must not exit the Agent loop into speakOnce")
		}
		blob := messageBlob(messages)
		if strings.Contains(blob, emptyLengthContinueNote) {
			if alreadyCalled(messages, ToolReadBuild) {
				t.Fatal("recovered turn must not keep the empty-length continuation note in persisted history")
			}
			sawContinue = true
		}
		if strings.Contains(blob, "目前這套還沒做完。請繼續呼叫工具") {
			t.Fatal("must not inject unfinishedContinueNudge")
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			if sawContinue {
				return callTool(ToolReadBuild, nil), nil
			}
			return ai.TurnResult{
				Content:          "",
				ReasoningContent: "I will call webpob_read_build then write four equipment slots.",
				FinishReason:     "length",
			}, nil
		}
		return ai.TurnResult{Content: "已讀目前視窗，主手是圍城十字弓。接下來會補防具與天賦。"}, nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if !sawContinue {
		t.Fatal("empty finish_reason=length must retry with a continuation note")
	}
	gotRead := false
	for _, c := range play.calls {
		if c == "abortStuck" || c == "blockedWrites" || c == "unfinishedContinueNudge" || c == "stageNotRebuilt" {
			t.Fatalf("must not reintroduce host gates, calls=%v", play.calls)
		}
		if c == ToolReadBuild {
			gotRead = true
		}
	}
	if !gotRead {
		t.Fatalf("truncated empty length must recover into tool calls, calls=%v reply=%s", play.calls, play.reply)
	}
	if !strings.Contains(play.reply, "圍城十字弓") {
		t.Fatalf("Agent must keep speaking after recovery, got %s", play.reply)
	}
}

func TestDegenerateLengthReplyIsNotDeliveredToPlayer(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	prev := einoMaxIterations
	einoMaxIterations = 4
	defer func() { einoMaxIterations = prev }()
	loop := strings.Repeat("找不到藥劑底材，無法寫入生命藥劑。", 900)
	summary := "這套傭兵目前生命 2995、護甲 2448、閃避 2236，四抗已蓋滿。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{Content: summary}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, nil), nil
		}
		return ai.TurnResult{Content: loop, FinishReason: "length"}, nil
	}})
	res := h.StartChat("帮我做一个从lv1到99都强势的范围攻击佣兵的BD", "")
	if strings.Contains(res.Reply, "找不到藥劑底材") {
		t.Fatalf("must not deliver the repetition loop to the player, len=%d", len([]rune(res.Reply)))
	}
	if strings.Contains(res.Reply, speakWithoutCanned) {
		t.Fatalf("must not substitute canned fallback: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "2995") && !strings.Contains(res.Reply, "傭兵") {
		t.Fatalf("must recover to a tools-off live summary, got %s", res.Reply)
	}
}

func TestWrapUpWithoutSpeechKeepsParkedCampaignWindow(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	prev := einoMaxIterations
	prevExtra := afterCapMaxIterations
	einoMaxIterations = 2
	afterCapMaxIterations = 2
	defer func() {
		einoMaxIterations = prev
		afterCapMaxIterations = prevExtra
	}()
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 2547.29, Life: 2476, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	sess := h.ensureMCP()
	end := filledMercenarySnap()
	end.Level = 99
	sess.setSnap(end)
	sess.saveStageSnap(99, end)
	sess.saveStageCalc(99, LiveCalc{Available: true, DPS: 2547.29, Life: 2476, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75})
	camp := mercenaryGrenadeSnap()
	camp.Level = 12
	sess.setSnap(camp)
	sess.markWrotePage()
	wrap := "視窗還在 12 級。這是 wrap-up 說明。"
	model := &scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{Content: wrap}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, nil), nil
		}
		return callTool(ToolCalc, nil), nil
	}}
	play := sess.PlayWithModel(context.Background(), model, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if sess.live().Level != 12 {
		t.Fatalf("wrap-up without Agent speech must not restore parked 99, got level %d", sess.live().Level)
	}
	_ = play
}
