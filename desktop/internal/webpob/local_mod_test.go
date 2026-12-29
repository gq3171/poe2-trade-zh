package webpob

import (
	"strings"
	"testing"
)

func finishedSorceressWithExtraGroups(t *testing.T) Snapshot {
	t.Helper()
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      90,
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Nodes:      append([]int(nil), esManaPath...),
		Skills: []SkillGroup{
			{Gems: []Gem{
				{NameSpec: "Spark", SkillID: "SparkPlayer", Level: 20, Quality: 20},
				{NameSpec: "Considered Casting", SkillID: "SupportConsideredCastingPlayer", Level: 20},
			}},
			{Gems: []Gem{{NameSpec: "Flame Wall", SkillID: "FlameWallPlayer", Level: 20}}},
			{Gems: []Gem{{NameSpec: "Archmage", SkillID: "ArchmagePlayer", Level: 20}}},
		},
		Items: []Item{siphoningWand()},
	}
	return live
}

func TestReplaceMainSkillKeepsOtherGroups(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	live := finishedSorceressWithExtraGroups(t)
	goal := GoalFromChat([]string{"帮我做个电球", "换成导雷"})
	cur := live
	st := &walkState{}
	saw := false
	for i := 0; i < 16; i++ {
		next, title, detail, _, done := ChooseNext(cur, goal, st)
		if done {
			break
		}
		if title == "主技能：導雷" {
			saw = true
			if hasSkill(next, "SparkPlayer") {
				t.Fatal("local skill change must replace 電球")
			}
			if !hasSkill(next, "LightningConduitPlayer") {
				t.Fatal("local skill change must set 導雷")
			}
			if !hasSkill(next, "FlameWallPlayer") {
				t.Fatal("unrelated companion group must stay")
			}
			if !hasSkill(next, "ArchmagePlayer") {
				t.Fatal("unrelated skill group must stay")
			}
			if len(next.Items) != len(live.Items) {
				t.Fatal("local skill change must keep equipment")
			}
			if next.ClassName != "Sorceress" || next.Ascendancy != "Stormweaver" {
				t.Fatalf("must keep class: %+v", next)
			}
			if !strings.Contains(detail, "局部修改") {
				t.Fatalf("skill step must be labeled local: %s", detail)
			}
			if strings.Contains(title, "新嘗試") || strings.Contains(detail, "這是新嘗試") {
				t.Fatalf("skill step must not be a new attempt: %s %s", title, detail)
			}
		}
		if title == "新嘗試：職業改為"+goal.ClassTW {
			t.Fatalf("same-class skill change must not start a new attempt: %s", title)
		}
		cur = next
	}
	if !saw {
		t.Fatal("Agent never chose the 導雷 skill step")
	}
}

func TestClassChangeIsNewAttemptNotLocalMod(t *testing.T) {
	live := finishedSorceressWithExtraGroups(t)
	next, title, detail, _, done := ChooseNext(live, monkGoal(), &walkState{})
	if done {
		t.Fatal("class change must be a step")
	}
	if !strings.HasPrefix(title, "新嘗試：職業改為") {
		t.Fatalf("class change title=%q", title)
	}
	if !strings.Contains(detail, "這是新嘗試") || !strings.Contains(detail, "不是局部修改") {
		t.Fatalf("class change must not be presented as a local modification: %s", detail)
	}
	if strings.HasPrefix(detail, "局部修改：") {
		t.Fatalf("class reset labeled local: %s", detail)
	}
	if next.ClassName != "Monk" || next.Ascendancy != "" {
		t.Fatalf("new attempt must reset class/ascendancy: %+v", next)
	}
	if hasSkill(next, "SparkPlayer") || hasSkill(next, "ArchmagePlayer") {
		t.Fatal("new attempt must not keep the previous skill groups")
	}
	if len(next.Items) != 0 {
		t.Fatal("new attempt must not keep previous gear")
	}
}

func TestExploreSameClassRevisionIsLocal(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	base := finishedSorceressWithExtraGroups(t)
	goal := GoalFromChat([]string{"帮我做个电球", "换成导雷"})
	snap, _, rep := ExploreBuild(base, goal, "换成导雷")
	if rep.KeptKind != ChangeLocal {
		t.Fatalf("same-class revision must be local, got %q new=%d local=%d", rep.KeptKind, rep.NewAttempts, rep.LocalMods)
	}
	if !hasSkill(snap, "LightningConduitPlayer") {
		t.Fatal("kept build must use 導雷")
	}
	if hasSkill(snap, "SparkPlayer") {
		t.Fatal("local skill change must not keep 電球 as the main skill")
	}
	if !hasSkill(snap, "FlameWallPlayer") {
		t.Fatal("local revision must keep unrelated 烈焰之牆 group")
	}
	if !hasSkill(snap, "ArchmagePlayer") {
		t.Fatal("local revision must keep unrelated 大法師 group")
	}
	if snap.ClassName != "Sorceress" {
		t.Fatalf("must keep 女術者, got %s", snap.ClassName)
	}
	if len(snap.Items) == 0 {
		t.Fatal("local revision must keep equipment")
	}
}

func TestExploreClassSwitchIsNewAttempt(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	base := finishedSorceressWithExtraGroups(t)
	goal := GoalFromChat([]string{"帮我做个电球", "改成僧侣"})
	snap, _, rep := ExploreBuild(base, goal, "改成僧侣")
	if rep.KeptKind != ChangeNewAttempt {
		t.Fatalf("class switch must be a new attempt, got %q", rep.KeptKind)
	}
	if snap.ClassName != "Monk" || !hasSkill(snap, "IceStrikePlayer") {
		t.Fatalf("new attempt should be 僧侶/霜星連擊: %+v", snap)
	}
	if hasSkill(snap, "SparkPlayer") {
		t.Fatal("new attempt must not keep 電球")
	}
}

func TestStartChatFollowUpSkillIsLocalMod(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	first := h.StartChat("帮我做个能打图的电球", "")
	if first.Class != "Sorceress" || first.Skill != "SparkPlayer" {
		t.Fatalf("first %+v", first)
	}
	res := h.StartChat("换成导雷", "")
	if !strings.Contains(res.Reply, "局部修改") {
		t.Fatalf("follow-up skill change must be a local modification: %s", res.Reply)
	}
	if strings.Contains(res.Reply, "新尝试") {
		t.Fatalf("must not present a local skill change as a new attempt: %s", res.Reply)
	}
	pending := h.Pending(0)
	if len(pending) != 1 {
		t.Fatalf("still one window snapshot, got %d", len(pending))
	}
	xml := pending[0].XML
	if !strings.Contains(xml, `skillId="LightningConduitPlayer"`) {
		t.Fatal("window XML missing 導雷")
	}
	if strings.Contains(xml, `skillId="SparkPlayer"`) {
		t.Fatal("local modification must replace 電球, not keep it")
	}
	if !strings.Contains(xml, `className="Sorceress"`) {
		t.Fatal("local modification must keep 女術者")
	}
	if strings.Contains(pending[0].DetailTW, "這是新嘗試") && !strings.Contains(pending[0].DetailTW, "局部修改") {
		t.Fatalf("window detail presented a global redo: %s", pending[0].DetailTW)
	}
}

func TestFullXMLTransportIsNotAGlobalRedo(t *testing.T) {
	live := finishedSorceressWithExtraGroups(t)
	next := replaceMainSkill(live, Gem{NameSpec: "Lightning Conduit", SkillID: "LightningConduitPlayer", Level: 20, Quality: 20})
	xml := RenderXML(next)
	if !strings.Contains(xml, "PathOfBuilding2") || !strings.Contains(xml, "LightningConduitPlayer") {
		t.Fatal("window still gets a full XML snapshot")
	}
	if !hasSkill(next, "FlameWallPlayer") || !hasSkill(next, "ArchmagePlayer") {
		t.Fatal("full XML transport must not mean unrelated groups were rebuilt away")
	}
	if classifyChange(live, next) != ChangeLocal {
		t.Fatal("content change is local even though XML is complete")
	}
}
