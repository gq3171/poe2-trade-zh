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
	if !strings.Contains(wrapUpSpeakGuard, "等于") {
		t.Fatalf("wrap-up must forbid Simplified 等于, got %q", wrapUpSpeakGuard)
	}
	if !strings.Contains(wrapUpSpeakGuard, "等於") {
		t.Fatalf("wrap-up must prefer Traditional 等於, got %q", wrapUpSpeakGuard)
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
	if !strings.Contains(note, "等於") || !strings.Contains(note, "等于") {
		t.Fatalf("closing note must prefer 等於 and forbid 等于, got %s", note)
	}
}

func TestWrapUpReadsFreshWindowCalcNotSeededSaved(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	saved := LiveCalc{Available: true, DPS: 420, Life: 2500, EffectiveHP: 8073, Armour: 1000}
	fresh := LiveCalc{Available: true, DPS: 526.61, Life: 2550, EffectiveHP: 8117, Armour: 1100, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 40}
	h.ReportLiveCalc(0, 1, saved)
	h.SetPushHandler(func() {
		steps, _, _, gen, _, _, _ := h.snapshot()
		seq := 1
		if len(steps) > 0 {
			seq = steps[0].Seq
		}
		h.ReportLiveCalc(gen, seq, fresh)
	})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Jewels = map[int]int{111: 1, 222: 2, 333: 3, 444: 4}
	snap.Items = append(snap.Items,
		Item{ID: 1, Slot: "Jewel Socket 111", Lines: []string{"Rarity: RARE", "赤紅珠寶", "Ruby"}},
		Item{ID: 2, Slot: "Jewel Socket 222", Lines: []string{"Rarity: RARE", "翠綠珠寶", "Emerald"}},
		Item{ID: 3, Slot: "Jewel Socket 333", Lines: []string{"Rarity: RARE", "藍寶石珠寶", "Sapphire"}},
		Item{ID: 4, Slot: "Jewel Socket 444", Lines: []string{"Rarity: RARE", "時間紅寶石", "Time-Lost Ruby"}},
		Item{ID: 5, Slot: "", Lines: []string{"Rarity: RARE", "倉庫珠寶", "Ruby"}},
	)
	sess.saveStageSnap(99, snap)
	sess.saveStageCalc(99, saved)
	lv12 := snap
	lv12.Level = 12
	sess.setSnap(lv12)
	sess.markCalcFresh()
	sess.prepareEndgameWrapUp()
	notes := sess.live().Notes
	head, _ := splitAutoWindowNotes(notes)
	if strings.Contains(head, "420") {
		t.Fatalf("wrap-up notes must not quote stale apply-cache DPS 420, got %q", notes)
	}
	if !strings.Contains(head, "527") && !strings.Contains(head, "526") {
		t.Fatalf("wrap-up notes must quote live window DPS 526.61, got %q", notes)
	}
	if !strings.Contains(head, "8117") {
		t.Fatalf("wrap-up notes must quote live eHP 8117, got %q", notes)
	}
	if !strings.Contains(head, "已鑲珠寶 4") {
		t.Fatalf("wrap-up notes must count equipped jewels only, got %q", notes)
	}
	speak := sess.closingWindowSpeakNote()
	if strings.Contains(speak, "倉庫珠寶") {
		t.Fatalf("wrap-up prompt must not list stash jewels, got %s", speak)
	}
	if !strings.Contains(speak, "DPS 527") || !strings.Contains(speak, "有效生命 8117") {
		t.Fatalf("wrap-up prompt must quote live window DPS/eHP, got %s", speak)
	}
}

func TestCrossbowQuiverRefusedOnEditEquipment(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Items = []Item{{
		Slot:  "Weapon 1",
		Lines: assembleItemLines("RARE", "圍城之弩", "Siege Crossbow", []string{"18% increased Attack Speed"}),
	}}
	sess.setSnap(snap)
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot": "Weapon 2",
		"base": "Visceral Quiver",
		"name": "內臟箭袋",
		"lines": []any{
			"Rarity: RARE",
			"內臟箭袋",
			"Visceral Quiver",
			"+20 to maximum Life",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("Crossbow + Quiver must be refused, got %#v", out)
	}
	reason := asString(out["reason"])
	if reason != "crossbowNoQuiver" && reason != "twoHandedOffhand" {
		t.Fatalf("reason=%q want crossbowNoQuiver, got %#v", reason, out)
	}
	blob := asString(out["detailTw"]) + asString(out["hint"]) + asString(out["error"])
	if !strings.Contains(blob, "十字弓") || !strings.Contains(blob, "箭袋") {
		t.Fatalf("refuse text must name Crossbow + Quiver, got %s", blob)
	}
	if itemSlotFilled(slotItem(sess.live(), "Weapon 2")) {
		t.Fatal("Weapon 2 must stay empty after refused quiver write")
	}
}

func TestSupportIntLimitHintIsOneCallAttributeFix(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	var intSupports []Gem
	for _, g := range allGems() {
		if g == nil || !strings.EqualFold(g.Cat, "support") {
			continue
		}
		c := strings.ToLower(strings.TrimSpace(g.Color))
		if c != "blue" && c != "int" && c != "intelligence" {
			continue
		}
		id := playerSkillID(g)
		if id == "" {
			id = g.ID
		}
		intSupports = append(intSupports, Gem{SkillID: id, NameSpec: g.En, Level: 20})
		if len(intSupports) >= 6 {
			break
		}
	}
	if len(intSupports) < 6 {
		t.Fatalf("need 6 int supports from catalog, got %d", len(intSupports))
	}
	snap := mercenaryGrenadeSnap()
	snap.Nodes = append(append([]int(nil), snap.Nodes...), 1207, 2847, 3446)
	main := Gem{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20}
	full := append([]Gem{main}, intSupports...)
	snap.Skills = []SkillGroup{{Gems: full}}
	calc := LiveCalc{Available: true, DPS: 500, Life: 2000, Str: 50, Dex: 50, Int: 7}
	warns := supportAttributeLimitWarnings(snap, calc)
	var hit map[string]any
	for _, w := range warns {
		if asString(w["reason"]) == "supportIntLimit" {
			hit = w
			break
		}
	}
	if hit == nil {
		t.Fatalf("must flag supportIntLimit at Int 7 with 6 blue supports, got %#v", warns)
	}
	detail := asString(hit["detailTw"])
	if !strings.Contains(detail, "6/1") && !strings.Contains(detail, "6／1") {
		t.Fatalf("must show 6/1 overflow, got %q", detail)
	}
	if !strings.Contains(detail, "webpob_edit_attribute") && !strings.Contains(detail, "換成其他屬性輔助") {
		t.Fatalf("must give 1-call edit_attribute Int fix or swap to Str/Dex, got %q", detail)
	}
	if ids, _ := hit["nodeIds"].([]int); len(ids) > 0 && !strings.Contains(detail, "attr=int") {
		t.Fatalf("when Attribute Choice nodes exist, must pass attr=int, got %q", detail)
	}
	if !strings.Contains(detail, "不要一顆一顆") {
		t.Fatalf("must tell the Agent not to strip supports one by one, got %q", detail)
	}
	h := NewHub()
	h.ReportLiveCalc(0, 1, calc)
	sess := h.ensureMCP()
	editSnap := snap
	editSnap.Skills = []SkillGroup{{Gems: append([]Gem{main}, intSupports[:5]...)}}
	sess.setSnap(editSnap)
	sess.markCalcFresh()
	out, err := sess.Call(ToolEditSupport, map[string]any{
		"skill":   "Explosive Grenade",
		"support": intSupports[5].SkillID,
	})
	if err != nil {
		t.Fatal(err)
	}
	blob := asString(out["hint"])
	for _, w := range warningMaps(out["calcWarnings"]) {
		blob += asString(w["detailTw"])
	}
	if !strings.Contains(blob, "webpob_edit_attribute") && !strings.Contains(blob, "輔助上限超出") {
		t.Fatalf("edit_support must surface the 1-call Int fix, got %#v", out)
	}
}

func TestTwoPhasePromptPacesLevels(t *testing.T) {
	if !strings.Contains(modelSystemPrompt, "65 輪") {
		t.Fatalf("phase 1 must pace ~65 rounds, got snippet missing")
	}
	if !strings.Contains(modelSystemPrompt, "混沌抗 75%") {
		t.Fatalf("phase 1 must require Chaos res 75%%")
	}
	if !strings.Contains(modelSystemPrompt, "單顆彈丸") {
		t.Fatalf("phase 1 must warn against settling on ~500 single-pellet DPS")
	}
	if !strings.Contains(modelSystemPrompt, "Lv.30 大約 12 輪") || !strings.Contains(modelSystemPrompt, "Lv.60 大約 12 輪") {
		t.Fatalf("phase 2 must spend ~12 rounds each on 30 and 60")
	}
	if !strings.Contains(modelSystemPrompt, "必須 apply") {
		t.Fatalf("phase 2 must require apply on campaign stages")
	}
}
