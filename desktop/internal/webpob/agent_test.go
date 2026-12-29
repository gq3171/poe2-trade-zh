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
	sawSpark := false
	for i := 0; i < 12; i++ {
		next, title, _, tab, done := ChooseNext(cur, goal)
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
	next, title, _, _, done := ChooseNext(live, DefaultGoal())
	if done {
		t.Fatal("support and weapon still remaining")
	}
	if title == "主技能：電球" || strings.Contains(title, "電球") && !strings.Contains(title, "細思") {
		t.Fatalf("must not re-add Spark, got %q", title)
	}
	if !hasSkill(next, "SupportConsideredCastingPlayer") && title != "輔助：細思施法" {
		t.Fatalf("expected support step, got %q", title)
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
