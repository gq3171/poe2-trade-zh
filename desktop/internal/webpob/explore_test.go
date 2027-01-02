package webpob

import (
	"strings"
	"testing"
)

func TestExploreBuildRunsMultipleRounds(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	goal := GoalFromChat([]string{"帮我做个能打图的电球"})
	snap, titles, rep := ExploreBuild(BlankStart(), goal, "帮我做个能打图的电球")
	if rep.Rounds < 2 {
		t.Fatalf("one pass is not enough, rounds=%d", rep.Rounds)
	}
	if rep.NewAttempts < 1 {
		t.Fatalf("first construction must be a new attempt, got local=%d new=%d", rep.LocalMods, rep.NewAttempts)
	}
	if snap.ClassName != "Sorceress" || !hasSkill(snap, "SparkPlayer") {
		t.Fatalf("kept %+v skills=%+v", snap.ClassName, snap.Skills)
	}
	if !hasSkill(snap, "SupportConsideredCastingPlayer") && !hasSkill(snap, "SupportHourglassPlayer") {
		t.Fatalf("kept build needs an interacting support: %+v", snap.Skills)
	}
	if len(snap.Items) == 0 {
		t.Fatal("kept build needs equipment")
	}
	if len(titles) < 2 {
		t.Fatalf("titles=%v", titles)
	}
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
		if strings.Contains(snap.Notes, bad) {
			t.Errorf("forbidden %q", bad)
		}
	}
}

func TestExploreBuildRejectsNonInteractingExtraInternally(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	goal := sorceressGoal()
	goal.ExtraSupport = rapidAttacksGem()
	snap, _, rep := ExploreBuild(BlankStart(), goal, "电球")
	if rep.Rounds < 2 {
		t.Fatalf("must try more than one build, rounds=%d", rep.Rounds)
	}
	if rep.Rejected < 1 {
		t.Fatalf("non-interacting extra must be rejected internally, rejected=%d rounds=%d", rep.Rejected, rep.Rounds)
	}
	if hasSkill(snap, "SupportRapidAttacksPlayer") {
		t.Fatal("kept build must not link 疾速攻擊 to 電球")
	}
	if snap.ClassName != "Sorceress" || !hasSkill(snap, "SparkPlayer") {
		t.Fatalf("request skill must stay 電球: %+v", snap)
	}
	xml := RenderXML(snap)
	if strings.Contains(xml, "SupportRapidAttacksPlayer") {
		t.Fatal("failed attempt must not be what is written to the window")
	}
}

func TestExploreBuildDoesNotSwitchPinnedSkill(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	goal := GoalFromChat([]string{"帮我做个电球"})
	snap, _, rep := ExploreBuild(BlankStart(), goal, "帮我做个电球")
	if rep.Rounds < 2 {
		t.Fatalf("rounds=%d", rep.Rounds)
	}
	if !hasSkill(snap, "SparkPlayer") {
		t.Fatal("pinned 電球 must remain")
	}
	if hasSkill(snap, "IceStrikePlayer") && snap.ClassName == "Monk" {
		t.Fatal("must not wander to 僧侶 when the request is 电球")
	}
}

func TestExploreBuildVagueRequestStillExplores(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	goal := GoalFromChat([]string{"帮我把bd做好"})
	snap, _, rep := ExploreBuild(BlankStart(), goal, "帮我把bd做好")
	if rep.Rounds < 2 {
		t.Fatalf("vague request still needs multiple rounds, rounds=%d", rep.Rounds)
	}
	if snap.ClassName == "" || primarySkillID(snap, goal) == "" {
		t.Fatalf("must still produce one build: %+v", snap)
	}
}

func TestStartChatHidesFailedAttempts(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useExploreModel()
	res := h.StartChat("帮我做个能打图的电球", "")
	if res.NeedsAI || !res.Model {
		t.Fatalf("with AI the researcher must answer: %s", res.Reply)
	}
	for _, bad := range []string{"请选择", "方案一", "方案二", "第1轮", "第2轮", "尝试1", "比较一下"} {
		if strings.Contains(res.Reply, bad) {
			t.Errorf("reply leaked internal attempts %q: %s", bad, res.Reply)
		}
	}
	if len(h.Pending(0)) != 1 {
		t.Fatalf("window still gets one finished build, got %d", len(h.Pending(0)))
	}
	st := h.Status()
	if _, ok := st["rejected"]; ok {
		t.Fatal("session must not list rejected attempts")
	}
	if msgs, _ := st["messages"].([]ChatMessage); len(msgs) != 2 {
		t.Fatalf("chat should be user+agent only, got %#v", st["messages"])
	}
}
