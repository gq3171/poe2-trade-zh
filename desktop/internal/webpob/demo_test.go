package webpob

import (
	"strings"
	"testing"
	"time"
)

func TestDemoSequenceCoversBuildParts(t *testing.T) {
	seq := DemoSequence()
	if len(seq) != 7 {
		t.Fatalf("got %d steps, want 7", len(seq))
	}
	wantTitles := []string{
		"載入《流亡黯道 2》空白配裝（女巫）",
		"職業改為女術者",
		"昇華：風暴編織者",
		"配置天賦：能量護盾與魔力",
		"主技能：電球",
		"輔助：細思施法",
		"裝備主手：虹吸法杖",
	}
	wantNeedles := []string{
		`className="Witch"`,
		`className="Sorceress"`,
		`ascendClassName="Stormweaver"`,
		"59636",
		`skillId="SparkPlayer"`,
		`skillId="SupportConsideredCastingPlayer"`,
		`name="Weapon 1"`,
	}
	tabs := []string{"overview", "overview", "tree", "tree", "skills", "skills", "items"}
	for i, step := range seq {
		if step.Seq != i+1 {
			t.Errorf("step %d seq=%d", i, step.Seq)
		}
		if step.Kind != "import_xml" {
			t.Errorf("step %d kind=%s", i, step.Kind)
		}
		if step.TitleTW != wantTitles[i] {
			t.Errorf("step %d title=%q want %q", i, step.TitleTW, wantTitles[i])
		}
		if step.Tab != tabs[i] {
			t.Errorf("step %d tab=%q want %q", i, step.Tab, tabs[i])
		}
		if !strings.Contains(step.XML, "<PathOfBuilding2") || !strings.Contains(step.XML, `treeVersion="1_0"`) {
			t.Errorf("step %d is not PoE2 XML", i)
		}
		if !strings.Contains(step.XML, wantNeedles[i]) {
			t.Errorf("step %d XML missing %q", i, wantNeedles[i])
		}
		for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
			if strings.Contains(step.TitleTW+step.DetailTW+step.XML, bad) {
				t.Errorf("step %d contains forbidden %q", i, bad)
			}
		}
	}
	last := seq[len(seq)-1]
	for _, prev := range wantNeedles {
		if !strings.Contains(last.XML, prev) && prev != `className="Witch"` {
			// final snapshot should keep class, ascendancy, tree, skills, support, weapon
			if prev == `className="Sorceress"` || prev == `ascendClassName="Stormweaver"` ||
				prev == "59636" || prev == `skillId="SparkPlayer"` ||
				prev == `skillId="SupportConsideredCastingPlayer"` || prev == `name="Weapon 1"` {
				if !strings.Contains(last.XML, prev) {
					t.Errorf("final XML missing cumulative %q", prev)
				}
			}
		}
	}
}

func TestHubPendingAckAndBootstrap(t *testing.T) {
	h := NewHub()
	if got := h.Pending(0); len(got) != 0 {
		t.Fatalf("empty hub pending=%d", len(got))
	}
	h.EnsureBootstrap()
	pending := h.Pending(0)
	if len(pending) != 1 || pending[0].Seq != 1 {
		t.Fatalf("bootstrap pending=%v", pending)
	}
	h.Ack(1)
	st := h.Status()
	if st["appliedSeq"] != 1 {
		t.Fatalf("appliedSeq=%v", st["appliedSeq"])
	}
	h.StartDemo(5 * time.Millisecond)
	deadline := time.Now().Add(2 * time.Second)
	for {
		all := h.Pending(0)
		if len(all) == 7 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("demo queued %d steps, want 7", len(all))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if note, _ := h.Status()["noteTw"].(string); !strings.Contains(note, "不是公開網站") {
		t.Fatalf("status note missing local disclaimer: %v", h.Status()["noteTw"])
	}
}

func TestHubPendingResetsWhenNewRunReplacesAppliedQueue(t *testing.T) {
	h := NewHub()
	h.EnsureBootstrap()
	h.Ack(1)
	if got := h.Pending(1); len(got) != 0 {
		t.Fatalf("applied bootstrap should be empty, got %d", len(got))
	}
	h.StartDemo(time.Hour)
	got := h.Pending(1)
	if len(got) != 1 || got[0].Seq != 1 {
		t.Fatalf("new demo must replay from step 1, got %+v", got)
	}
}
