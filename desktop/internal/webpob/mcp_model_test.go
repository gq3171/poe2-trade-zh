package webpob

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"poe2-price-checker/internal/ai"
)

func TestAgentPreFinishSelfCheckPrompt(t *testing.T) {
	for _, want := range []string{
		"最新一次 webpob_apply",
		"compliant=false 就還不能結束",
		"unmeasuredRouteStages 必須是空的",
		"1–99 路線尚未寫入",
		"appliedNoncompliantLevels",
		"不要對玩家說這套已經完成",
		"Lv.1–99 已就緒",
		"webpob_edit_level 回到 Lv.99",
		"沒有固定 DPS 數字",
		"unspentPassives",
		"spiritRemaining",
		"這是你自己的檢查",
		"主技能輔助要掛滿",
		"100/100",
		"空插槽",
		"webpob_read_description",
		"爆裂射擊",
		"buildNotes",
		"禁止對玩家說做完",
		"Lv.1 尚未寫入升級路線或尚未量測",
		"12、30、60、90",
		"有效生命都是事實警告",
		"ascendancyFrontier",
		"compliant=true 只代表目前沒有非法狀態",
		"不是做完",
		"timedFuseNoDetonator",
		"稀有欄未滿 6 詞綴",
		"嚴重超額元素抗",
		"大量沒用精魂",
		"1 詞綴骨架",
		"對話歷史會自動壓縮",
		"空間不夠",
		"平行呼叫多次 webpob_edit_equipment",
		"buildNotes 是空的",
		"禁止對玩家說「做完了」",
		"某一系 -50%",
		"level < 90",
		"skippedDueToBudget",
		"skippedDueToAscendancyBudget",
		"結晶美德",
		"prunedDisconnected",
		"disconnectedPassives",
		"passivesRemaining",
		"那不是天賦預算已滿",
		"ascendancyUnallocated",
		"11/33",
		"含中低階詞綴",
		"全 T1 詞綴",
		"lowTierRares",
		"WebPoB 真的算不到",
		"改寫「合規」",
		"三系都已 75%",
		"不要再每格疊 Fire／Cold／Lightning Resistance",
		"webpob_set_route 前",
		"投射物加速",
		"webpob_read_build／webpob_read_description",
		"不要發明不在目錄裡的名字",
		"allocatedAscendancyNotables",
		"equippedSpiritSkillEffects",
		"DescZhTw",
		"击杀",
		"鬼魂之舞",
		"阻止自我引爆",
		"heraldOfBloodNoBleed",
		"heraldOfPlagueNoPoison",
		"失血",
		"瘟疫之捷",
		"天賦按預算點滿",
		"精魂全部用滿",
		"openJewelAffixes",
		"4/4 T1",
		"fewMainSupports",
		"compatibleSupportsTotal",
		"kind=support skill=",
		"效果摘要",
		"一般多詞綴",
		"+10% to Fire Resistance",
		"skillGroups",
		"女巫殺手",
		"Concentration",
		"strongerStageDiff",
		"staleBuildNotes",
		"spiritCandidates",
		"emptyJewelAffixes",
		"紅玉",
		"風魔舞者是更多閃避",
		"from Equipped Shield",
		"socketedJewelCount",
		"equippedActiveSkillsTw",
	} {
		if !strings.Contains(modelSystemPrompt, want) {
			t.Errorf("pre-finish self-check missing %q", want)
		}
	}
	if strings.Contains(modelSystemPrompt, "講的時候不要混") {
		t.Fatal("modelSystemPrompt must not leak 講的時候不要混")
	}
	if strings.Contains(modelSystemPrompt, "那是 狂熱審訊") || strings.Contains(modelSystemPrompt, "不要發明 狂熱裁決") {
		t.Fatal("prompt must not contradict the catalog by claiming 狂熱裁決 is 狂熱審訊")
	}
	if !strings.Contains(modelSystemPrompt, "禁止使用：藏身处战神、藏身處戰神、Hideout Warrior") {
		t.Error("prompt must keep the 藏身處戰神 / Hideout Warrior ban")
	}
}

// TestStaticPromptsDoNotAnchorMercenaryGrenadePackage checks that the static
// system prompt, nudges and tool descriptions no longer name the
// 爆炸擲彈 / 計妥引線 package (or other specific Mercenary grenade and
// crossbow examples) as the thing to pick. Dynamic runtime checks that fire
// only when the live snapshot really has such a skill stay untouched.
func TestStaticPromptsDoNotAnchorMercenaryGrenadePackage(t *testing.T) {
	anchors := []string{
		"爆炸擲彈", "Explosive Grenade", "ExplosiveGrenade",
		"計妥引線", "Timed Fuse", "TimedFuse",
		"火藥疾行", "Black Powder Blitz",
		"爆炸箭矢", "Explosive Shot",
		"燃油擲彈", "Oil Grenade",
		"臨終悲歌", "先祖鋼弩", "雙重視界", "迷霧低語者",
		"同一主技能可以留",
	}
	texts := map[string]string{
		"modelSystemPrompt":   modelSystemPrompt,
		"lastRoundSpeakNudge": lastRoundSpeakNudge,
		"allocateTreeNudge":   allocateTreeNudge,
		"autonomousActNudge":  autonomousActNudge,
	}
	for _, tool := range MCPTools() {
		name, _ := tool["name"].(string)
		b, err := json.Marshal(tool)
		if err != nil {
			t.Fatal(err)
		}
		texts["tool "+name] = string(b)
	}
	for where, text := range texts {
		for _, a := range anchors {
			if strings.Contains(text, a) {
				t.Errorf("%s still anchors on %q", where, a)
			}
		}
	}
	for _, want := range []string{"webpob_read_description", "webpob_calc", "阻止自我引爆"} {
		if !strings.Contains(modelSystemPrompt, want) {
			t.Errorf("general build-agnostic rule %q must stay in the system prompt", want)
		}
	}
}

func TestRequestedLevelHintSilentDuringPhase2Route(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	msg := "帮我做一个从lv1到99都强势的范围攻击佣兵的BD"
	if requestedCharLevel(msg) != 99 {
		t.Fatalf("speech must parse as 99, got %d", requestedCharLevel(msg))
	}
	if out := sess.toolSetRoute(map[string]any{
		"stages": []any{
			map[string]any{"level": 1, "plan": "開局"},
			map[string]any{"level": 12, "plan": "12"},
			map[string]any{"level": 30, "plan": "30"},
			map[string]any{"level": 60, "plan": "60"},
			map[string]any{"level": 90, "plan": "90"},
			map[string]any{"level": 99, "plan": "終局"},
		},
	}); !asBool(out["ok"]) {
		t.Fatalf("route write: %#v", out)
	}
	if !sess.hasLevelingRoute() {
		t.Fatal("1–99 route must count as written")
	}
	sess.setSnap(Snapshot{Level: 90, ClassName: "Mercenary"})
	sess.measuredLevels = []int{1, 12, 30, 60, 99}
	got := requestedLevelHint(sess, msg, sess.live())
	if got != "" {
		t.Fatalf("must not append 請呼叫 webpob_edit_level 99 while Lv.90 is an unmeasured route stage, got %q", got)
	}
	sess.setSnap(Snapshot{Level: 1, ClassName: "Mercenary"})
	got = requestedLevelHint(sess, msg, sess.live())
	if got != "" {
		t.Fatalf("must not nag Lv.1 during Phase 2, got %q", got)
	}
	sess.setSnap(Snapshot{Level: 90, ClassName: "Mercenary"})
	sess.measuredLevels = []int{1, 12, 30, 60, 90, 99}
	got = requestedLevelHint(sess, msg, sess.live())
	if !strings.Contains(got, "玩家要求角色等級 99") || !strings.Contains(got, "目前本機是 90") {
		t.Fatalf("after every route stage is measured, remind return to 99, got %q", got)
	}

	phase1 := NewHub().ensureMCP()
	phase1.setSnap(Snapshot{Level: 90, ClassName: "Mercenary"})
	got = requestedLevelHint(phase1, msg, phase1.live())
	if !strings.Contains(got, "玩家要求角色等級 99") || !strings.Contains(got, "目前本機是 90") {
		t.Fatalf("Phase 1 (no route) must still hint edit_level 99, got %q", got)
	}
}

func testAISettings() ai.Settings {
	return ai.Settings{
		Provider: "custom",
		BaseURL:  "http://127.0.0.1:9/v1",
		APIKey:   "k",
		Model:    "m",
	}
}

func (h *Hub) useModel(m ai.ChatModel) {
	h.AI = m
	h.AISettings = func() ai.Settings { return testAISettings() }
	if h.windowApply == nil {
		h.UseHonestWindow()
	}
}

type scriptedModel struct {
	fn    func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error)
	fnCtx func(ctx context.Context, messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error)
}

func (m *scriptedModel) ChatTurn(ctx context.Context, _ ai.Settings, messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
	if m != nil && m.fnCtx != nil {
		return m.fnCtx(ctx, messages, tools)
	}
	return m.fn(messages, tools)
}

func (h *Hub) useExploreModel() {
	h.useModel(&scriptedModel{fn: exploreBySpeech})
}

func lastPlayerText(msgs []ai.TurnMessage) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != "user" {
			continue
		}
		c := msgs[i].Content
		if strings.Contains(c, "工具轮次") || strings.Contains(c, "工具輪次") ||
			strings.Contains(c, "還沒有把配裝寫進") || strings.Contains(c, "还没有把配装写进") ||
			strings.Contains(c, "不要只說要查或要做") || strings.Contains(c, "直接呼叫工具執行") ||
			strings.Contains(c, "玩家要求角色等級") || strings.Contains(c, "不要再呼叫工具") ||
			strings.Contains(c, "天賦還只有職業起點") || strings.Contains(c, "本機視窗套用後只保留") ||
			strings.Contains(c, "還沒點到符合等級") || strings.Contains(c, "已配置天賦") ||
			strings.Contains(c, "剛才的輔助沒有寫進") ||
			strings.Contains(c, "剛才的回覆太短") ||
			strings.Contains(c, "沒把機制講清楚") ||
			strings.Contains(c, "目前這套還沒做完") || strings.Contains(c, "不要用視窗快照帶過") ||
			strings.Contains(c, "本機配裝尚未完成") ||
			strings.Contains(c, "空欄位") || strings.Contains(c, "接續先前來回") ||
			strings.Contains(c, "也不要輸出 DSML") || strings.Contains(c, "不要輸出 DSML") ||
			strings.Contains(c, "用官方繁中對玩家說明") || strings.Contains(c, "目前視窗：") ||
			strings.TrimSpace(c) == "（接續）" {
			continue
		}
		return msgs[i].Content
	}
	return ""
}

func messageBlob(msgs []ai.TurnMessage) string {
	var b strings.Builder
	for _, m := range msgs {
		b.WriteString(m.Role)
		b.WriteString(":")
		b.WriteString(m.Content)
		b.WriteString("\n")
	}
	return b.String()
}

func hasLiveBuild(msgs []ai.TurnMessage) bool {
	s := messageBlob(msgs)
	return strings.Contains(s, `"class":"Sorceress"`) ||
		strings.Contains(s, `"class":"Monk"`) ||
		strings.Contains(s, `"class":"Witch"`) ||
		strings.Contains(s, `"class":"Mercenary"`)
}

func alreadyCalled(msgs []ai.TurnMessage, name string) bool {
	for _, m := range msgs {
		for _, c := range m.ToolCalls {
			if c.Name == name {
				return true
			}
		}
	}
	return false
}

func intsAsAny(ids []int) []any {
	out := make([]any, len(ids))
	for i, n := range ids {
		out[i] = n
	}
	return out
}

func newBuildArgsForSpeech(text string) map[string]any {
	orig := tradify(text)
	if strings.Contains(orig, "僧侶") {
		w := steelpointStaff()
		return map[string]any{
			"class":      "Monk",
			"ascendancy": "Invoker",
			"skill":      "IceStrikePlayer",
			"supports":   []any{"SupportRapidAttacksPlayer"},
			"nodes":      intsAsAny(monkAttackPath),
			"equipment":  []any{map[string]any{"slot": w.Slot, "lines": w.Lines}},
		}
	}
	w := siphoningWand()
	return map[string]any{
		"class":      "Sorceress",
		"ascendancy": "Stormweaver",
		"skill":      "SparkPlayer",
		"supports":   []any{"SupportConsideredCastingPlayer"},
		"nodes":      intsAsAny(esManaPath),
		"equipment":  []any{map[string]any{"slot": w.Slot, "lines": w.Lines}},
	}
}

func callTool(name string, args map[string]any) ai.TurnResult {
	if args == nil {
		args = map[string]any{}
	}
	return ai.TurnResult{ToolCalls: []ai.CalledTool{{ID: "c_" + name, Name: name, Arguments: args}}}
}

func exploreBySpeech(messages []ai.TurnMessage, _ []ai.ToolDef) (ai.TurnResult, error) {
	text := lastPlayerText(messages)
	if pointedPartOf(text) == partTree {
		if !alreadyCalled(messages, ToolRefreshBuild) {
			return callTool(ToolRefreshBuild, nil), nil
		}
		if !alreadyCalled(messages, ToolReadDesc) {
			return callTool(ToolReadDesc, map[string]any{"query": "SparkPlayer", "kind": "skill"}), nil
		}
		if !alreadyCalled(messages, ToolEditPassives) {
			return callTool(ToolEditPassives, map[string]any{"add": intsAsAny(sorceressExtraSpell)}), nil
		}
		return ai.TurnResult{Content: "你說天賦加點不對。我認為只該改被動樹（指哪打哪）。我讀了技能敘述後只改了天賦，技能和裝備留下。"}, nil
	}
	if hasLiveBuild(messages) && !wantsNewBuild(text) {
		if skill := findSkillInGoal(tradify(text)); skill != nil {
			if !alreadyCalled(messages, ToolRefreshBuild) {
				return callTool(ToolRefreshBuild, nil), nil
			}
			if !alreadyCalled(messages, ToolReadDesc) {
				return callTool(ToolReadDesc, map[string]any{"query": playerSkillID(skill), "kind": "skill"}), nil
			}
			if !alreadyCalled(messages, ToolEditSkill) {
				return callTool(ToolEditSkill, map[string]any{"skill": playerSkillID(skill)}), nil
			}
			return ai.TurnResult{Content: "你要換主技能。我認為只該換" + displayNameTW(skill) + "，其餘留下。我讀了敘述後只改了技能。"}, nil
		}
	}
	if !alreadyCalled(messages, ToolRefreshBuild) {
		return callTool(ToolRefreshBuild, nil), nil
	}
	if !alreadyCalled(messages, ToolReadDesc) {
		return callTool(ToolReadDesc, map[string]any{"query": "SparkPlayer", "kind": "skill"}), nil
	}
	if !alreadyCalled(messages, ToolNewBuild) {
		return callTool(ToolNewBuild, newBuildArgsForSpeech(text)), nil
	}
	if !alreadyCalled(messages, ToolJudgePair) {
		return callTool(ToolJudgePair, map[string]any{"left": "SupportConsideredCastingPlayer", "right": "SparkPlayer"}), nil
	}
	if !alreadyCalled(messages, ToolCalc) {
		return callTool(ToolCalc, nil), nil
	}
	return ai.TurnResult{Content: "我認為該新開一套。原因是你要一套新的 BD，不是改現在這一套。我讀了敘述並核對互動後留下這一套。"}, nil
}

func TestChatDoesNotKeywordRouteWhenAIAvailable(t *testing.T) {
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{Content: "我认为先读叙述再决定。"}, nil
		}
		if !alreadyCalled(messages, ToolReadDesc) {
			return callTool(ToolReadDesc, map[string]any{"query": "SparkPlayer", "kind": "skill"}), nil
		}
		return ai.TurnResult{Content: "我认为先读叙述再决定。原因是还没看官方描述。"}, nil
	}})
	res := h.StartChat("帮我做个能打图的电球", "")
	if !res.Model || res.NeedsAI {
		t.Fatalf("must use the model when AI is configured: %+v", res)
	}
	joined := strings.Join(res.Tools, ",")
	if strings.Contains(joined, ToolNewBuild) {
		t.Fatalf("keyword Play would call new_build; the model did not: tools=%v", res.Tools)
	}
	if !strings.Contains(joined, ToolReadDesc) {
		t.Fatalf("model tool loop must actually call tools, got %v", res.Tools)
	}
	if !strings.Contains(res.Reply, "我认为先读叙述") {
		t.Fatalf("reply must be the model's words: %s", res.Reply)
	}
	if strings.Contains(res.Reply, NeedAISupportReply) {
		t.Fatal("configured AI must not use the no-key message")
	}
}

func TestModelToolLoopCreatesNewBuild(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: exploreBySpeech})
	res := h.StartChat("我想做一套炸裂的bd", "")
	if !res.Model {
		t.Fatal("must be a model reply")
	}
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolNewBuild) {
		t.Fatalf("model must call new_build, tools=%v", res.Tools)
	}
	if strings.Contains(res.Reply, "局部修改") {
		t.Fatalf("new BD reply: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "我認為") || !strings.Contains(res.Reply, "原因") {
		t.Fatalf("model must speak a judgment: %s", res.Reply)
	}
	xml := h.Pending(0)[0].XML
	if !strings.Contains(xml, `className="`) || !strings.Contains(xml, `skillId="`) {
		t.Fatal("new BD must write a complete build")
	}
	if len(h.lastSnap.Items) == 0 || len(h.lastSnap.Nodes) < 2 {
		t.Fatal("new BD needs tree and gear")
	}
}

func TestModelToolLoopEditsPassivesOnly(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: exploreBySpeech})
	first := h.StartChat("帮我做个能打图的电球", "")
	if first.Skill != "SparkPlayer" && !hasSkill(h.lastSnap, "SparkPlayer") {
		t.Fatalf("first %+v snap %+v", first, h.lastSnap)
	}
	before := cloneSnap(h.lastSnap)
	res := h.StartChat("天赋加点有点不对", "")
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolEditPassives) {
		t.Fatalf("model must call edit_passives, tools=%v", res.Tools)
	}
	if strings.Contains(joined, ToolNewBuild) {
		t.Fatalf("tree complaint must not create a new BD, tools=%v", res.Tools)
	}
	if skillSignature(h.lastSnap) != skillSignature(before) {
		t.Fatal("edit_passives must not rebuild skills")
	}
	if itemSignature(h.lastSnap) != itemSignature(before) {
		t.Fatal("edit_passives must not rebuild equipment")
	}
	if sameNodeSet(before.Nodes, h.lastSnap.Nodes) {
		t.Fatal("edit_passives must change the tree")
	}
	if !strings.Contains(res.Reply, "我認為") || !strings.Contains(res.Reply, "天賦") {
		t.Fatalf("model judgment: %s", res.Reply)
	}
}

func TestChatWithoutAITellsUserItNeedsSupport(t *testing.T) {
	h := NewHub()
	before := cloneSnap(h.lastSnap)
	res := h.StartChat("帮我做个能打图的电球", "")
	if res.Model || !res.NeedsAI {
		t.Fatalf("no key must ask for AI support: %+v", res)
	}
	if res.Reply != NeedAISupportReply {
		t.Fatalf("reply=%q", res.Reply)
	}
	if res.Done {
		t.Fatal("must not finish a build without AI")
	}
	if len(res.Tools) != 0 {
		t.Fatalf("must not call MCP tools without AI: %v", res.Tools)
	}
	if len(h.Pending(0)) != 0 {
		t.Fatal("must not write a recipe build to the window")
	}
	if h.lastSnap.ClassName != before.ClassName {
		t.Fatal("must not substitute a keyword build")
	}
	for _, bad := range []string{"我認為", "我认为", "已经做好", "女術者", "多轮摸索", "本机规则"} {
		if strings.Contains(res.Reply, bad) {
			t.Fatalf("must not substitute judgment or a recipe: %q in %s", bad, res.Reply)
		}
	}
}

func TestChatStaysConnectedOnFollowUp(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	var sawHistory, sawLive bool
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "帮我做个能打图的电球") && strings.Contains(blob, "我認為該新開一套") {
			sawHistory = true
		}
		if strings.Contains(blob, "目前本機視窗") && strings.Contains(blob, "Sorceress") {
			sawLive = true
		}
		return exploreBySpeech(messages, tools)
	}})
	first := h.StartChat("帮我做个能打图的电球", "")
	if !first.Model {
		t.Fatal(first.Reply)
	}
	_ = h.StartChat("天赋加点有点不对", "")
	if !sawHistory {
		t.Fatal("follow-up must include the ongoing chat")
	}
	if !sawLive {
		t.Fatal("follow-up must include the current window build")
	}
}

func TestChatResearcherReadsDescriptions(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useExploreModel()
	res := h.StartChat("我想做一套炸裂的bd", "")
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolReadDesc) {
		t.Fatalf("researcher must read descriptions, tools=%v", res.Tools)
	}
	if !strings.Contains(joined, ToolJudgePair) && !strings.Contains(joined, ToolCalc) {
		t.Fatalf("researcher must check interaction or calc, tools=%v", res.Tools)
	}
}

func TestModelChoosesBuildNotKeywordRecipe(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	speech := "帮我做个能打图的电球"
	recipe := GoalFromChat([]string{speech})
	if recipe.ClassName != "Sorceress" || recipe.SkillID != "SparkPlayer" {
		t.Fatalf("keyword recipe for this speech must be 女術者／電球, got %s/%s", recipe.ClassName, recipe.SkillID)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if !alreadyCalled(messages, ToolNewBuild) {
			w := steelpointStaff()
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Monk",
				"ascendancy": "Invoker",
				"skill":      "IceStrikePlayer",
				"supports":   []any{"SupportRapidAttacksPlayer"},
				"nodes":      intsAsAny(monkAttackPath),
				"equipment":  []any{map[string]any{"slot": w.Slot, "lines": w.Lines}},
			}), nil
		}
		return ai.TurnResult{Content: "我認為該做僧侶霜星連擊。原因是這套更貼你要的爆發，不是關鍵字食譜裡的女術者電球。"}, nil
	}})
	res := h.StartChat(speech, "")
	if !res.Model || res.NeedsAI {
		t.Fatalf("must use the model: %+v", res)
	}
	if res.Class != "Monk" || res.Skill != "IceStrikePlayer" {
		t.Fatalf("window must follow the model, not GoalFromChat: class=%s skill=%s", res.Class, res.Skill)
	}
	if res.Class == recipe.ClassName || res.Skill == recipe.SkillID {
		t.Fatal("model-chosen BD must differ from the keyword recipe")
	}
	xml := h.Pending(0)[0].XML
	if !strings.Contains(xml, `className="Monk"`) || !strings.Contains(xml, `skillId="IceStrikePlayer"`) {
		t.Fatalf("xml must be the model's Monk/Ice Strike, got %s", xml)
	}
	if strings.Contains(xml, `className="Sorceress"`) || strings.Contains(xml, `skillId="SparkPlayer"`) {
		t.Fatal("must not write the GoalFromChat 女術者／電球 recipe")
	}
	if !strings.Contains(res.Reply, "我認為該做僧侶霜星連擊") {
		t.Fatalf("reply must be the model's words: %s", res.Reply)
	}
}

func TestModelEditPassivesRemovesAndAddsNodes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	const wrong = 99901
	added := sorceressExtraSpell[0]
	seed := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      90,
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Nodes:      append(append([]int(nil), esManaPath...), wrong),
		Skills: []SkillGroup{{
			Gems: []Gem{
				{NameSpec: "Spark", SkillID: "SparkPlayer", Level: 20, Quality: 20},
				{NameSpec: "Considered Casting", SkillID: "SupportConsideredCastingPlayer", Level: 20},
			},
		}},
		Items: []Item{siphoningWand()},
	}
	h := NewHub()
	h.lastSnap = cloneSnap(seed)
	h.chat = []ChatMessage{
		{Role: "user", Text: "帮我做个能打图的电球"},
		{Role: "agent", Text: "我留下女術者電球。"},
	}
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if !alreadyCalled(messages, ToolEditPassives) {
			return callTool(ToolEditPassives, map[string]any{
				"remove": []any{wrong},
				"add":    []any{added},
			}), nil
		}
		return ai.TurnResult{Content: "你說天賦加點不對。我認為那個錯點該拿掉，改點正確的天賦。只改被動樹。"}, nil
	}})
	before := cloneSnap(seed)
	res := h.StartChat("天赋加点有点不对", "")
	if !res.Model || res.NeedsAI {
		t.Fatalf("must use the model: %+v", res)
	}
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolEditPassives) {
		t.Fatalf("model must call edit_passives, tools=%v", res.Tools)
	}
	if strings.Contains(joined, ToolNewBuild) || strings.Contains(joined, ToolEditSkill) ||
		strings.Contains(joined, ToolEditSupport) || strings.Contains(joined, ToolEditEquipment) ||
		strings.Contains(joined, ToolEditClass) {
		t.Fatalf("passive complaint must only change the tree, tools=%v", res.Tools)
	}
	after := h.lastSnap
	if hasNode(after, wrong) {
		t.Fatalf("wrong node %d must be removed, nodes=%v", wrong, after.Nodes)
	}
	if !hasNode(after, added) {
		t.Fatalf("chosen node %d must be allocated, nodes=%v", added, after.Nodes)
	}
	if !hasNode(after, esManaPath[0]) {
		t.Fatal("other allocated nodes must stay")
	}
	if !sameExceptTree(before, after) {
		t.Fatal("skills, supports, equipment, and class must stay unchanged")
	}
	if skillSignature(before) != skillSignature(after) {
		t.Fatal("skills must stay")
	}
	if itemSignature(before) != itemSignature(after) {
		t.Fatal("equipment must stay")
	}
	if after.ClassName != before.ClassName || after.Ascendancy != before.Ascendancy {
		t.Fatal("class must stay")
	}
	if !strings.Contains(res.Reply, "我認為那個錯點該拿掉") {
		t.Fatalf("reply must be the model's words: %s", res.Reply)
	}
}

func TestEditPassivesSetReplacesWrongNode(t *testing.T) {
	const wrong, keep, added = 99901, 44871, 4739
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{
		Name:       "流亡估價師配裝",
		Level:      90,
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Nodes:      []int{54447, keep, wrong},
		Skills:     []SkillGroup{{Gems: []Gem{{NameSpec: "Spark", SkillID: "SparkPlayer", Level: 20}}}},
		Items:      []Item{siphoningWand()},
	})
	before := sess.live()
	out, err := sess.Call(ToolEditPassives, map[string]any{"nodes": []any{keep, added}})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("set allocation must succeed: %v", out)
	}
	after := sess.live()
	if hasNode(after, wrong) {
		t.Fatal("set allocation must drop nodes the model did not choose")
	}
	if !hasNode(after, added) || !hasNode(after, keep) || !hasNode(after, 54447) {
		t.Fatalf("set allocation missing chosen nodes: %v", after.Nodes)
	}
	if !sameExceptTree(before, after) {
		t.Fatal("set allocation must change only the tree")
	}
}

func TestEditPassivesWithoutChangeErrors(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{
		ClassName: "Sorceress",
		Nodes:     append([]int(nil), esManaPath...),
		Skills:    []SkillGroup{{Gems: []Gem{{SkillID: "SparkPlayer"}}}},
	})
	before := sess.live()
	out, err := sess.Call(ToolEditPassives, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("omitted change must error, not apply a recipe: %v", out)
	}
	if !sameNodeSet(before.Nodes, sess.live().Nodes) {
		t.Fatal("omitted change must not rewrite the tree")
	}
}

func TestNewBuildWithoutChosenFieldsDoesNotUseRecipe(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(BlankStart())
	out, err := sess.Call(ToolNewBuild, map[string]any{"request": "帮我做个能打图的电球"})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("omitted class/skill must error, not assemble a recipe: %v", out)
	}
	live := sess.live()
	if live.ClassName == "Sorceress" || hasSkill(live, "SparkPlayer") {
		t.Fatal("must not silently apply DefaultGoal / GoalFromChat")
	}
	if !isPlaceholderStart(live) && live.ClassName != "Witch" {
		t.Fatalf("live after omitted fields: %+v", live)
	}
}

func TestPlayWithModelContinuesAfterCheckFirstAnnouncement(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	const speech = "我现在没有思路，想让你帮我设计一套从1级开始到99级都强势的大范围构建"
	var sawNudge bool
	var turns int
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		turns++
		blob := messageBlob(messages)
		if strings.Contains(blob, "不要只說要查或要做") {
			sawNudge = true
		}
		if len(tools) == 0 {
			return ai.TurnResult{Content: "目前工作階段只有 1 級女巫和火牆。我來設計一套從 1 級到 99 級都強、範圍大的流派。先確認幾個關鍵技能的官方敘述。"}, nil
		}
		if !sawNudge && !alreadyCalled(messages, ToolReadDesc) && !alreadyCalled(messages, ToolNewBuild) {
			return ai.TurnResult{Content: "目前工作階段只有 1 級女巫和火牆。我來設計一套從 1 級到 99 級都強、範圍大的流派。先確認幾個關鍵技能的官方敘述。"}, nil
		}
		return exploreBySpeech(messages, tools)
	}})
	res := h.StartChat(speech, "")
	if sawNudge {
		t.Fatal("Eino ReAct must not inject an autonomous-loop reminder after text-only speech")
	}
	if turns > 2 {
		t.Fatalf("text-only speech ends the ReAct loop, turns=%d", turns)
	}
	if strings.TrimSpace(res.Reply) != "目前工作階段只有 1 級女巫和火牆。我來設計一套從 1 級到 99 級都強、範圍大的流派。先確認幾個關鍵技能的官方敘述。" {
		t.Fatalf("player reply is the model's own announcement, got %s", res.Reply)
	}
}

func TestSessionStatusExposesLiveChatProgress(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		once.Do(func() { close(started) })
		<-release
		return exploreBySpeech(messages, tools)
	}})
	done := make(chan ChatResult, 1)
	go func() { done <- h.StartChat("帮我做个能打图的电球", "") }()
	select {
	case <-started:
	case <-time.After(8 * time.Second):
		t.Fatal("chat did not start")
	}
	st := h.Status()
	if st["chatRunning"] != true {
		t.Fatalf("chatRunning=%v", st["chatRunning"])
	}
	if st["running"] != true {
		t.Fatalf("running should be true while chat is live: %+v", st)
	}
	status, _ := st["chatStatusTw"].(string)
	if strings.TrimSpace(status) == "" {
		t.Fatal("chatStatusTw must be set while running")
	}
	blob := fmt.Sprint(st)
	for _, bad := range []string{"webpob_new_build", "webpob_edit_passives", "webpob_read_description", "webpob_refresh_build"} {
		if strings.Contains(blob, bad) {
			t.Fatalf("live status leaked MCP tool name %s: %s", bad, blob)
		}
	}
	close(release)
	res := <-done
	if !res.Model {
		t.Fatalf("expected model reply, got %+v", res)
	}
	after := h.Status()
	if after["chatRunning"] == true {
		t.Fatal("chatRunning must clear when chat finishes")
	}
}
