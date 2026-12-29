package webpob

import (
	"strings"
	"testing"
	"time"
)

func TestChooseNextAddsSparkAfterFlameWall(t *testing.T) {
	live := BlankStart()
	if !hasSkill(live, "FlameWallPlayer") || hasSkill(live, "SparkPlayer") {
		t.Fatalf("blank start must be 烈焰之牆, not Spark: %+v", live.Skills)
	}
	goal := DefaultGoal()
	cur := live
	st := &walkState{}
	sawSpark := false
	for i := 0; i < 28; i++ {
		next, title, _, tab, done := ChooseNext(cur, goal, st)
		if done {
			break
		}
		if title == "主技能：電球" {
			sawSpark = true
			if tab != "skills" {
				t.Fatalf("Spark step tab=%s", tab)
			}
			if hasSkill(cur, "SparkPlayer") {
				t.Fatal("Spark step must start from a build that does not already have Spark")
			}
			if !hasSkill(next, "SparkPlayer") {
				t.Fatal("Spark step must add SparkPlayer")
			}
			if hasSkill(next, "FlameWallPlayer") {
				t.Fatal("Spark step should replace 烈焰之牆")
			}
		}
		cur = next
	}
	if !sawSpark {
		t.Fatal("Agent never chose the Spark step")
	}
	if !hasSkill(cur, "SparkPlayer") || !hasSkill(cur, "SupportConsideredCastingPlayer") || len(cur.Items) == 0 {
		t.Fatalf("judged build incomplete: %+v", cur)
	}
}

func TestChooseNextSkipsSparkWhenAlreadyPresent(t *testing.T) {
	live := BlankStart()
	live.ClassName = "Sorceress"
	live.Ascendancy = "Stormweaver"
	live.Nodes = append([]int(nil), esManaPath...)
	live.Skills = []SkillGroup{{Gems: []Gem{sparkGem()}}}
	next, title, _, _, done := ChooseNext(live, DefaultGoal(), &walkState{})
	if done {
		t.Fatal("support and weapon still remaining")
	}
	if title == "主技能：電球" {
		t.Fatalf("must not re-add Spark, got %q", title)
	}
	if !hasSkill(next, "SparkPlayer") {
		t.Fatal("must keep Spark")
	}
}

func TestAgentSequenceIsNotTheDemoScript(t *testing.T) {
	seq := AgentSequence(BlankStart(), DefaultGoal())
	if len(seq) < 5 {
		t.Fatalf("agent path too short: %d", len(seq))
	}
	if seq[0].TitleTW != "讀取目前配裝" {
		t.Fatalf("first agent step=%q", seq[0].TitleTW)
	}
	if !strings.Contains(seq[0].XML, `skillId="FlameWallPlayer"`) {
		t.Fatal("imported/blank start must show 烈焰之牆 so Spark is a later change")
	}
	sawSpark := false
	for _, s := range seq {
		if s.Source != "agent" {
			t.Errorf("seq %d source=%q", s.Seq, s.Source)
		}
		if strings.Contains(s.DetailTW, "固定示範") {
			t.Errorf("agent step %d uses demo copy: %s", s.Seq, s.DetailTW)
		}
		if s.TitleTW == "主技能：電球" {
			sawSpark = true
			if !strings.Contains(s.XML, `skillId="SparkPlayer"`) {
				t.Error("Spark step XML missing SparkPlayer")
			}
		}
		for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
			if strings.Contains(s.TitleTW+s.DetailTW+s.XML, bad) {
				t.Errorf("forbidden %q", bad)
			}
		}
	}
	if !sawSpark {
		t.Fatal("agent path missing Spark step")
	}
}

func TestParseGoalDistinctClasses(t *testing.T) {
	cases := []struct {
		in, class, ascend, skill string
	}{
		{"", "Sorceress", "Stormweaver", "SparkPlayer"},
		{"女術者 風暴編織者 電球", "Sorceress", "Stormweaver", "SparkPlayer"},
		{"僧侶", "Monk", "Invoker", "IceStrikePlayer"},
		{"傭兵", "Mercenary", "Witchhunter", "ExplosiveShotPlayer"},
		{"女巫", "Witch", "Infernalist", "EssenceDrainPlayer"},
		{"僧侶 電球", "Monk", "Invoker", "IceStrikePlayer"},
		{"女巫 電球", "Witch", "Infernalist", "EssenceDrainPlayer"},
	}
	for _, tc := range cases {
		g := ParseGoal(tc.in)
		if g.ClassName != tc.class || g.Ascendancy != tc.ascend || g.SkillID != tc.skill {
			t.Errorf("ParseGoal(%q)=%s/%s/%s want %s/%s/%s", tc.in, g.ClassName, g.Ascendancy, g.SkillID, tc.class, tc.ascend, tc.skill)
		}
	}
	witch := ParseGoal("女巫")
	if witch.ClassName == "Sorceress" || witch.Ascendancy == "Stormweaver" || witch.SkillID == "SparkPlayer" {
		t.Fatalf("女巫 must not reuse the 女術者 recipe: %+v", witch)
	}
}

func TestWitchGoalXMLStaysWitch(t *testing.T) {
	seq := AgentSequence(BlankStart(), ParseGoal("女巫"))
	if len(seq) < 3 {
		t.Fatalf("witch path too short: %d", len(seq))
	}
	last := seq[len(seq)-1]
	if !strings.Contains(last.XML, `className="Witch"`) || !strings.Contains(last.XML, `ascendClassName="Infernalist"`) {
		t.Fatalf("女巫 final XML: %s", last.XML)
	}
	if strings.Contains(last.XML, "Stormweaver") || strings.Contains(last.XML, `className="Sorceress"`) {
		t.Fatal("applying 女巫 must not display 女術者")
	}
}

func TestImportedFinishedBuildContinues(t *testing.T) {
	finished := RenderXML(Snapshot{
		Name:       "已完成",
		Level:      90,
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Nodes:      append([]int(nil), esManaPath...),
		Skills: []SkillGroup{{
			Gems: []Gem{sparkGem(), consideredCastingGem()},
		}},
		Items: []Item{siphoningWand()},
	})
	seq := AgentSequence(ParseImported(finished), DefaultGoal())
	if len(seq) < 3 {
		t.Fatalf("imported finished build stopped after read: %d steps", len(seq))
	}
	if seq[0].TitleTW != "讀取目前配裝" {
		t.Fatalf("first=%q", seq[0].TitleTW)
	}
	if seq[1].TitleTW == "讀取目前配裝" || seq[1].TitleTW == "" {
		t.Fatal("Agent must choose a next change after reading the import")
	}
	joined := ""
	for _, s := range seq[1:] {
		joined += s.TitleTW
	}
	if !strings.Contains(joined, "再點天賦") && !strings.Contains(joined, "再接輔助") && !strings.Contains(joined, "戒指") {
		t.Fatalf("expected continue-from-import extras, got %q", joined)
	}
}

func TestFullyMatchedImportStillContinues(t *testing.T) {
	full := AgentSequence(BlankStart(), DefaultGoal())
	lastXML := full[len(full)-1].XML
	seq := AgentSequence(ParseImported(lastXML), DefaultGoal())
	if len(seq) < 3 {
		t.Fatalf("fully matched import stopped after read: %d %#v", len(seq), titlesOf(seq))
	}
	if seq[1].TitleTW == "" || seq[1].TitleTW == "讀取目前配裝" {
		t.Fatal("must show a next change after reading the finished import")
	}
}

func titlesOf(seq []Command) []string {
	out := make([]string, len(seq))
	for i, s := range seq {
		out[i] = s.TitleTW
	}
	return out
}

func TestHubStartAgentVsDemo(t *testing.T) {
	h := NewHub()
	h.StartDemo(time.Hour)
	if src, _ := h.Status()["source"].(string); src != "demo" {
		t.Fatalf("demo source=%v", h.Status()["source"])
	}
	note, _ := h.Status()["noteTw"].(string)
	if !strings.Contains(note, "不是 Agent") {
		t.Fatalf("demo note=%q", note)
	}
	demoGen := h.Generation()

	h.StartAgent(DefaultGoal(), "", time.Hour)
	if h.Generation() == demoGen {
		t.Fatal("agent run must bump generation so the window replays")
	}
	if src, _ := h.Status()["source"].(string); src != "agent" {
		t.Fatalf("agent source=%v", h.Status()["source"])
	}
	note, _ = h.Status()["noteTw"].(string)
	if strings.Contains(note, "固定示範腳本") {
		t.Fatalf("agent note still looks like the demo: %q", note)
	}
	got := h.PendingFor(7, demoGen)
	if len(got) == 0 || got[0].Seq != 1 {
		t.Fatalf("stale generation must replay from step 1, got %+v", got)
	}
}
