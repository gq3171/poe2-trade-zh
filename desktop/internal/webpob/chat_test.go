package webpob

import (
	"strings"
	"testing"
)

func TestGoalFromChatOrdinaryLanguage(t *testing.T) {
	g := GoalFromChat([]string{"帮我做个能打图的电球"})
	if g.ClassName != "Sorceress" || g.Ascendancy != "Stormweaver" || g.SkillID != "SparkPlayer" {
		t.Fatalf("打图电球=%s/%s/%s", g.ClassName, g.Ascendancy, g.SkillID)
	}
	if g.ClassTW != "女術者" || g.SkillTW != "電球" {
		t.Fatalf("game names must stay Traditional Chinese: %+v", g)
	}

	monk := GoalFromChat([]string{"我想玩近战冰法，你帮我把bd做好"})
	if monk.ClassName != "Monk" || monk.SkillID != "IceStrikePlayer" {
		t.Fatalf("近战冰法=%s/%s", monk.ClassName, monk.SkillID)
	}

	simp := GoalFromChat([]string{"僧侣"})
	if simp.ClassName != "Monk" || simp.ClassTW != "僧侶" {
		t.Fatalf("僧侣=%s/%s", simp.ClassName, simp.ClassTW)
	}

	emptyish := GoalFromChat([]string{"帮我把bd做好"})
	if emptyish.ClassName != "Sorceress" || emptyish.SkillID != "SparkPlayer" {
		t.Fatalf("bare bd request should still produce a build: %+v", emptyish)
	}
}

func TestGoalFromChatFollowUpRevises(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	first := GoalFromChat([]string{"帮我做个能打图的电球"})
	if first.SkillID != "SparkPlayer" {
		t.Fatal(first.SkillID)
	}
	revised := GoalFromChat([]string{"帮我做个能打图的电球", "改成僧侣"})
	if revised.ClassName != "Monk" || revised.SkillID != "IceStrikePlayer" {
		t.Fatalf("follow-up 僧侣=%s/%s", revised.ClassName, revised.SkillID)
	}
	if revised.ClassName == first.ClassName {
		t.Fatal("follow-up must change the build, not keep 女術者")
	}

	conduit := GoalFromChat([]string{"帮我做个电球", "换成导雷"})
	if conduit.ClassName != "Sorceress" || conduit.SkillID != "LightningConduitPlayer" {
		t.Fatalf("换成导雷=%s/%s", conduit.ClassName, conduit.SkillID)
	}
	if conduit.SkillTW != "導雷" {
		t.Fatalf("skill name TW=%q", conduit.SkillTW)
	}
}

func TestFinishBuildWritesFullLoadout(t *testing.T) {
	snap, titles := FinishBuild(BlankStart(), GoalFromChat([]string{"帮我做个能打图的电球"}))
	if snap.ClassName != "Sorceress" || snap.Ascendancy != "Stormweaver" {
		t.Fatalf("class %+v", snap)
	}
	if !hasSkill(snap, "SparkPlayer") || !hasSkill(snap, "SupportConsideredCastingPlayer") {
		t.Fatalf("skills %+v", snap.Skills)
	}
	if len(snap.Nodes) < 4 {
		t.Fatalf("tree too small: %v", snap.Nodes)
	}
	if len(snap.Items) == 0 {
		t.Fatal("must equip a weapon")
	}
	if len(titles) < 3 {
		t.Fatalf("titles=%v", titles)
	}
}

func TestStartChatAppliesOneFinishedBuild(t *testing.T) {
	h := NewHub()
	res := h.StartChat("帮我做个能打图的电球", "")
	if !res.OK || !res.Agent || res.Demo || !res.Done || !res.Chat {
		t.Fatalf("result %+v", res)
	}
	if res.Class != "Sorceress" || res.Skill != "SparkPlayer" {
		t.Fatalf("result class/skill %+v", res)
	}
	if !strings.Contains(res.Reply, "已经做好") || !strings.Contains(res.Reply, "女術者") || !strings.Contains(res.Reply, "電球") {
		t.Fatalf("reply=%q", res.Reply)
	}
	for _, bad := range []string{"请选择", "方案一", "比较一下", "一件一件", "藏身处战神", "藏身處戰神", "Hideout Warrior"} {
		if strings.Contains(res.Reply, bad) && bad != "一件一件" {
			t.Errorf("reply has %q: %s", bad, res.Reply)
		}
	}
	if !strings.Contains(res.Reply, "不用再一件一件配装备") {
		t.Fatal("reply must say the user does not configure gear slot by slot")
	}
	pending := h.Pending(0)
	if len(pending) != 1 {
		t.Fatalf("chat must apply one finished build, got %d steps", len(pending))
	}
	if pending[0].TitleTW != "配裝已完成" {
		t.Fatalf("title=%q", pending[0].TitleTW)
	}
	xml := pending[0].XML
	if !strings.Contains(xml, `className="Sorceress"`) || !strings.Contains(xml, `ascendClassName="Stormweaver"`) {
		t.Fatalf("xml class %s", xml)
	}
	if !strings.Contains(xml, `skillId="SparkPlayer"`) || !strings.Contains(xml, `skillId="SupportConsideredCastingPlayer"`) {
		t.Fatalf("xml skills %s", xml)
	}
	if !strings.Contains(xml, "Siphoning Wand") {
		t.Fatal("xml missing weapon")
	}
	if strings.Contains(xml, "webpob.pages.dev") {
		t.Fatal("must stay local")
	}

	res2 := h.StartChat("改成僧侣", "")
	if !strings.Contains(res2.Reply, "已经改好") || !strings.Contains(res2.Reply, "僧侶") {
		t.Fatalf("follow-up reply=%q", res2.Reply)
	}
	if !strings.Contains(res2.Reply, "新尝试") || !strings.Contains(res2.Reply, "不是局部修改") {
		t.Fatalf("class change must be labeled a new attempt, not a local modification: %s", res2.Reply)
	}
	last := h.Pending(0)
	if len(last) != 1 {
		t.Fatalf("follow-up still one build, got %d", len(last))
	}
	if !strings.Contains(last[0].XML, `className="Monk"`) || !strings.Contains(last[0].XML, `skillId="IceStrikePlayer"`) {
		t.Fatalf("revised xml %s", last[0].XML)
	}
	if strings.Contains(last[0].XML, `className="Sorceress"`) || strings.Contains(last[0].XML, "SparkPlayer") {
		t.Fatal("follow-up must replace the previous BD")
	}
	if len(res2.Messages) < 4 {
		t.Fatalf("transcript=%d", len(res2.Messages))
	}
}

func TestChatReplyIsAConversation(t *testing.T) {
	h := NewHub()
	res := h.StartChat("帮我做个能打图的电球", "")
	if !strings.Contains(res.Reply, "我认为") {
		t.Fatalf("agent must tell its judgment: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "原因") {
		t.Fatalf("agent must tell why: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "我用 MCP") && !strings.Contains(res.Reply, "我先刷新") && !strings.Contains(res.Reply, "我用 MCP 工具") {
		t.Fatalf("agent must say what it did: %s", res.Reply)
	}
	if len(res.Messages) != 2 || res.Messages[0].Role != "user" || res.Messages[1].Role != "agent" {
		t.Fatalf("must be a user/agent conversation, got %#v", res.Messages)
	}
	if res.Messages[1].Text != res.Reply {
		t.Fatal("agent chat line must be the spoken reply")
	}

	tree := h.StartChat("天赋加点有点不对", "")
	if !strings.Contains(tree.Reply, "我认为") || !strings.Contains(tree.Reply, "天赋") {
		t.Fatalf("follow-up must still be a judgment: %s", tree.Reply)
	}
	if !strings.Contains(tree.Reply, "只改") && !strings.Contains(tree.Reply, "只该改") {
		t.Fatalf("tree follow-up must say what it changed: %s", tree.Reply)
	}
	if len(tree.Messages) < 4 {
		t.Fatalf("conversation must continue, got %d", len(tree.Messages))
	}
}

func TestParseGoalSimplifiedChinese(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if g := ParseGoal("僧侣"); g.ClassName != "Monk" {
		t.Fatalf("僧侣=%s", g.ClassName)
	}
	if g := ParseGoal("电球"); g.SkillID != "SparkPlayer" {
		t.Fatalf("电球=%s", g.SkillID)
	}
	if g := ParseGoal("导雷"); g.SkillID != "LightningConduitPlayer" {
		t.Fatalf("导雷=%s", g.SkillID)
	}
}
