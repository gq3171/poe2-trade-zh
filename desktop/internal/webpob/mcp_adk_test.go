package webpob

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

	spoken := "先把等級改回 99，再換成終局底材。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{Content: "不該覆寫剛才那句。"}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return ai.TurnResult{Content: spoken, ToolCalls: []ai.CalledTool{{
				ID: "call_read", Name: ToolReadBuild, Arguments: map[string]any{},
			}}}, nil
		}
		return callTool(ToolCalc, nil), nil
	}})
	res := h.StartChat("帮我做一个从lv1到99都强势的范围攻击佣兵的BD", "")
	if strings.Contains(res.Reply, "NodeRunError") || strings.Contains(res.Reply, "模型呼叫失敗") {
		t.Fatalf("must not show Eino cap as player reply: %s", res.Reply)
	}
	if res.Reply != spoken {
		t.Fatalf("must keep the model's own last speech, got %s", res.Reply)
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
			return ai.TurnResult{Content: "不該在未完成時停用工具。"}, nil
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
}

func TestIdenticalNoopStopsConsumingBudget(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	prev := einoMaxIterations
	prevExtra := afterCapMaxIterations
	einoMaxIterations = 20
	afterCapMaxIterations = 0
	defer func() {
		einoMaxIterations = prev
		afterCapMaxIterations = prevExtra
	}()

	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	args := siegeCrossbowFireArgs(100, 180)
	if first, err := sess.Call(ToolEditEquipment, args); err != nil || !asBool(first["ok"]) {
		t.Fatalf("setup write: %#v %v", first, err)
	}
	writes := 0
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{Content: "生命 1856，護甲 945。"}, nil
		}
		writes++
		if writes > 8 {
			t.Fatalf("identical no-ops must stop consuming the budget, writes=%d", writes)
		}
		return callTool(ToolEditEquipment, args), nil
	}})
	play := sess.PlayWithModel(context.Background(), h.AI, testAISettings(), nil, "帮我做一个从lv1到99都强势的范围攻击佣兵的BD")
	if writes > 4 {
		t.Fatalf("repeated identical writes must abort the noop loop, writes=%d reply=%s", writes, play.reply)
	}
	nEquip := 0
	for _, name := range sess.Calls() {
		if name == ToolEditEquipment {
			nEquip++
		}
	}
	if nEquip > 5 {
		t.Fatalf("equipment no-ops must not keep consuming calls, calls=%v", sess.Calls())
	}
}

func TestEditLevelRefusesLeaveUnrebuiltStage(t *testing.T) {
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
	if asBool(out["ok"]) || asString(out["reason"]) != "stageNotRebuilt" {
		t.Fatalf("leaving unrebuilt lv12 must be refused, got %#v", out)
	}
	if sess.live().Level != 12 {
		t.Fatalf("level must stay 12 until rebuilt, got %d", sess.live().Level)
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
