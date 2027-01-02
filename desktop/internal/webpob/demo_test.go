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
		if step.Source != "demo" {
			t.Errorf("step %d source=%q want demo", i, step.Source)
		}
		if i < 4 {
			if !strings.Contains(step.XML, `skillId="FlameWallPlayer"`) {
				t.Errorf("step %d must keep 烈焰之牆 so 電球 is visible later", i)
			}
			if strings.Contains(step.XML, `skillId="SparkPlayer"`) {
				t.Errorf("step %d must not already include Spark", i)
			}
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
	if note, _ := h.Status()["noteTw"].(string); !strings.Contains(note, "固定示範腳本") || !strings.Contains(note, "不是 Agent") {
		t.Fatalf("demo status must label the script, not the Agent: %v", h.Status()["noteTw"])
	}
	if src, _ := h.Status()["source"].(string); src != "demo" {
		t.Fatalf("demo source=%v", h.Status()["source"])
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

func TestHubIgnoresStaleGenerationAckAndAppend(t *testing.T) {
	h := NewHub()
	h.StartDemo(time.Hour)
	oldGen := h.Generation()
	h.Ack(1)
	h.StartDemo(5 * time.Millisecond)
	newGen := h.Generation()
	if newGen == oldGen {
		t.Fatal("second run must bump generation")
	}
	h.AckGen(7, oldGen)
	st := h.Status()
	if st["appliedSeq"] != 0 {
		t.Fatalf("stale ack must not apply: %v", st["appliedSeq"])
	}
	h.appendFor(oldGen, 0, Command{Seq: 99, TitleTW: "stale", Kind: "import_xml"})
	for _, s := range h.Pending(0) {
		if s.Seq == 99 {
			t.Fatal("stale append must not join the new run")
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		all := h.Pending(0)
		if len(all) == 7 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("replacement demo queued %d steps, want 7", len(all))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if running, _ := h.Status()["running"].(bool); !running {
		t.Fatal("run must stay marked running until the window acks the last step")
	}
	h.AckGen(7, newGen)
	if running, _ := h.Status()["running"].(bool); running {
		t.Fatal("ack of last step should clear running")
	}
	if h.Status()["appliedSeq"] != 7 {
		t.Fatalf("appliedSeq=%v", h.Status()["appliedSeq"])
	}
}

func TestReportCalcWithdrawsUnsupportedDamageBonus(t *testing.T) {
	h := NewHub()
	live := BlankStart()
	read := cmd(1, "讀取目前配裝", "從目前配裝開始。", "overview", live)
	read.Source = "agent"
	bonus := cmd(2, "互動：大法師 × 電球　傷害加成", "敘述判斷兩者互動，效果是傷害加成。", "calcs", live)
	bonus.Source = "agent"
	extra := cmd(3, "後續步驟", "不該在撤回後仍套用。", "skills", live)
	extra.Source = "agent"
	if push := h.beginRun("agent", AgentNoteTW, []Command{read, bonus, extra}); push != nil {
		push()
	}
	h.mu.Lock()
	h.agentGoal = DefaultGoal()
	h.mu.Unlock()

	h.ReportCalc(h.Generation(), 1, true, 40)
	if liveFlag, _ := h.Status()["calcLive"].(bool); !liveFlag {
		t.Fatal("available calc must be marked connected")
	}
	h.ReportCalc(h.Generation(), 2, true, 40)

	titles := titlesOf(h.Pending(0))
	var sawWithdraw, sawStaleExtra bool
	for _, title := range titles {
		if strings.Contains(title, "計算未支持此傷害加成") {
			sawWithdraw = true
		}
		if title == "後續步驟" {
			sawStaleExtra = true
		}
	}
	if !sawWithdraw {
		t.Fatalf("live calc that does not support the bonus must withdraw it: %#v", titles)
	}
	if sawStaleExtra {
		t.Fatalf("withdrawn bonus must drop the precomputed later step: %#v", titles)
	}
	oldPlan := 1
	h.appendFor(h.Generation(), oldPlan, Command{Seq: 99, TitleTW: "過期計畫", Kind: "import_xml"})
	for _, s := range h.Pending(0) {
		if s.Seq == 99 {
			t.Fatal("timed append from the withdrawn plan must not rejoin")
		}
	}
}

func TestReportCalcKeepsBonusWhenDPSRises(t *testing.T) {
	h := NewHub()
	live := BlankStart()
	read := cmd(1, "讀取目前配裝", "從目前配裝開始。", "overview", live)
	read.Source = "agent"
	bonus := cmd(2, "互動：大法師 × 電球　傷害加成", "敘述判斷。", "calcs", live)
	bonus.Source = "agent"
	extra := cmd(3, "後續步驟", "應保留。", "skills", live)
	extra.Source = "agent"
	h.beginRun("agent", AgentNoteTW, []Command{read, bonus, extra})
	h.ReportCalc(h.Generation(), 1, true, 40)
	h.ReportCalc(h.Generation(), 2, true, 55)
	titles := titlesOf(h.Pending(0))
	if len(titles) != 3 || titles[2] != "後續步驟" {
		t.Fatalf("rising DPS must keep the bonus and later steps: %#v", titles)
	}
	for _, title := range titles {
		if strings.Contains(title, "計算未支持") {
			t.Fatalf("must not withdraw a supported bonus: %#v", titles)
		}
	}
}

func TestReportCalcUnavailableDoesNotWithdraw(t *testing.T) {
	h := NewHub()
	live := BlankStart()
	read := cmd(1, "讀取目前配裝", "從目前配裝開始。", "overview", live)
	read.Source = "agent"
	bonus := cmd(2, "互動：大法師 × 電球　傷害加成", "敘述判斷。", "calcs", live)
	bonus.Source = "agent"
	h.beginRun("agent", AgentNoteTW, []Command{read, bonus})
	h.ReportCalc(h.Generation(), 1, true, 40)
	h.ReportCalc(h.Generation(), 2, false, 0)
	if liveFlag, _ := h.Status()["calcLive"].(bool); !liveFlag {
		t.Fatal("previous available calc should remain connected")
	}
	for _, s := range h.Pending(0) {
		if strings.Contains(s.TitleTW, "計算未支持") {
			t.Fatalf("missing calc must not withdraw: %s", s.TitleTW)
		}
	}
}
