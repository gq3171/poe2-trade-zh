package webpob

import (
	"strings"
	"testing"
)

func TestSpiritOverReservedOnEditActive(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 267, Life: 3539, Spirit: 100, UnreservedSpirit: -50,
	})
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditActive, map[string]any{"skill": "Herald of Ice"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_active should still write, got %#v", out)
	}
	if !asBool(out["spiritOverReserved"]) {
		t.Fatalf("must surface spiritOverReserved immediately, got %#v", out)
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "精魂") || !strings.Contains(hint, "150") && !strings.Contains(hint, "超額") {
		t.Fatalf("hint must tell the Agent to fix Spirit, got %q", hint)
	}
}

func TestCalcFlagsMainGemTooLowAndPermafrostAmmo(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "PermafrostBoltsPlayer", NameSpec: "Permafrost Bolts", Level: 1, Quality: 0},
	}}}
	warns := calcWarnings(snap, LiveCalc{
		Available: true, DPS: 557, AverageHit: 324, Speed: 0.83, Life: 3539,
		Spirit: 100, UnreservedSpirit: -50,
	})
	got := map[string]bool{}
	blob := ""
	for _, w := range warns {
		got[asString(w["reason"])] = true
		blob += asString(w["reason"]) + asString(w["detailTw"])
	}
	if !got["mainGemTooLow"] {
		t.Fatalf("Lv.99 main gem 1 must flag mainGemTooLow, got %#v", warns)
	}
	if !got["ammunitionAsMain"] {
		t.Fatalf("永凍弩箭 as main must flag ammunitionAsMain, got %#v", warns)
	}
	if !got["spiritOverReserved"] {
		t.Fatalf("Spirit 150/100 must flag spiritOverReserved, got %#v", warns)
	}
	if !strings.Contains(blob, "分裂彈藥") || !strings.Contains(blob, "Lv.20") {
		t.Fatalf("ammo warning must suggest real main DPS skills and gem 20, got %s", blob)
	}
}

func TestEditActiveUsesWearableGemLevelAt99(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditActive, map[string]any{"skill": "Herald of Ice"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_active must write, got %#v", out)
	}
	live := sess.live()
	found := false
	for _, grp := range live.Skills {
		for _, g := range grp.Gems {
			if !strings.Contains(strings.ToLower(g.SkillID+" "+g.NameSpec), "herald") {
				continue
			}
			found = true
			if g.Level < 19 {
				t.Fatalf("new active at lv99 must be wearable max (~20), got level %d", g.Level)
			}
		}
	}
	if !found {
		t.Fatal("Herald of Ice must be added")
	}
}

func TestEditLevelWarnsWhenLeavingUncalculatedStage(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 30
	sess.setSnap(snap)
	sess.markBuildDirty()
	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 60})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_level must still switch, got %#v", out)
	}
	if asInt(out["unmeasuredLeaving"]) != 30 && asInt(out["leftStage"]) != 30 {
		t.Fatalf("leaving dirty lv30 must note the unmeasured stage, got %#v", out)
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "30") || !strings.Contains(hint, "webpob_calc") {
		t.Fatalf("must warn that lv30 was not calculated, got %q", hint)
	}
}

func TestWrapUpRefreshesStaleNotes(t *testing.T) {
	h := NewHub()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 267, Life: 3539, Armour: 5392, Evasion: 3970, EffectiveHP: 13898,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
		Spirit: 100, UnreservedSpirit: -50,
	})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Notes = "DPS 557.66 Spirit 90/100"
	sess.setSnap(snap)
	sess.markCalcFresh()
	sess.prepareEndgameWrapUp()
	notes := sess.live().Notes
	if strings.Contains(notes, "557") {
		t.Fatalf("wrap-up notes must not keep stale DPS 557, got %q", notes)
	}
	if !strings.Contains(notes, "267") {
		t.Fatalf("wrap-up notes must quote live DPS 267, got %q", notes)
	}
	if !strings.Contains(notes, "150") && !strings.Contains(notes, "精魂") {
		t.Fatalf("wrap-up notes must quote live Spirit, got %q", notes)
	}
}

func TestWrapUpPromptForbidsContinueSimplifiedEnglish(t *testing.T) {
	if wrapUpSpeakGuard == "" {
		t.Fatal("wrapUpSpeakGuard must be set")
	}
	if !strings.Contains(wrapUpSpeakGuard, "要我繼續") {
		t.Fatalf("wrap-up must forbid 要我繼續, got %q", wrapUpSpeakGuard)
	}
	if !strings.Contains(wrapUpSpeakGuard, "宝石") || !strings.Contains(wrapUpSpeakGuard, "珠宝") {
		t.Fatalf("wrap-up must forbid Simplified 宝石/珠宝, got %q", wrapUpSpeakGuard)
	}
	if !strings.Contains(wrapUpSpeakGuard, "hammer") {
		t.Fatalf("wrap-up must forbid stray English hammer, got %q", wrapUpSpeakGuard)
	}
	if !strings.Contains(wrapUpSpeakGuard, "烏鋼鎧靴") || !strings.Contains(wrapUpSpeakGuard, "重革腰帶") {
		t.Fatalf("wrap-up must inject window TW base names, got %q", wrapUpSpeakGuard)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	note := sess.closingWindowSpeakNote()
	if !strings.Contains(note, "要我繼續") || !strings.Contains(note, "烏鋼鎧靴") {
		t.Fatalf("closing note must include wrap-up style rules, got %s", note)
	}
}
