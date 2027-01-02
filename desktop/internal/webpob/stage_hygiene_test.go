package webpob

import (
	"fmt"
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
	snap.Skills = []SkillGroup{
		{Gems: []Gem{
			{SkillID: "PermafrostBoltsPlayer", NameSpec: "Permafrost Bolts", Level: 1, Quality: 0},
		}},
		{Gems: []Gem{
			{SkillID: "HeraldOfIcePlayer", NameSpec: "Herald of Ice", Level: 20, Quality: 20},
		}},
	}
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
	if !strings.Contains(blob, "webpob_calc") || !strings.Contains(blob, "Lv.20") {
		t.Fatalf("ammo warning must point at comparing other skills with calc and gem 20, got %s", blob)
	}
	if strings.Contains(blob, "爆炸箭矢") || strings.Contains(blob, "分裂彈藥") {
		t.Fatalf("ammo warning must not name specific replacement skills, got %s", blob)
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
	sess.setSnap(snap)
	sess.markCalcFresh()
	sess.prepareEndgameWrapUp()
	if sess.live().Level != 99 {
		t.Fatalf("endgame wrap-up must stay on the live 99 window, got level %d", sess.live().Level)
	}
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
	overflowing, _ := hit["overflowingSupports"].([]string)
	if len(overflowing) < 3 {
		t.Fatalf("must name overflowing Int supports, got %#v", hit)
	}
	if !strings.Contains(detail, overflowing[0]) {
		t.Fatalf("detail must name overflowing support %q, got %q", overflowing[0], detail)
	}
	if asInt(hit["need"]) < 1 {
		t.Fatalf("need must be the extra Int supports, got %#v", hit)
	}
	if ids, _ := hit["nodeIds"].([]int); len(ids) > 0 && !strings.Contains(detail, "剛好") {
		t.Fatalf("must say the exact number of Attribute Choice nodes to convert, got %q %#v", detail, hit)
	}
	h := NewHub()
	h.ReportLiveCalc(0, 1, calc)
	sess := h.ensureMCP()
	editSnap := snap
	editSnap.Skills = []SkillGroup{{Gems: append([]Gem{main}, intSupports[:5]...)}}
	sess.setSnap(editSnap)
	sess.markCalcFresh()
	out, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	blob := asString(out["hint"])
	for _, w := range warningMaps(out["calcWarnings"]) {
		blob += asString(w["detailTw"])
	}
	if !strings.Contains(blob, "webpob_edit_attribute") && !strings.Contains(blob, "輔助上限超出") {
		t.Fatalf("read_build must surface the 1-call Int fix, got %#v", out)
	}
}

func TestTwoPhasePromptPacesLevels(t *testing.T) {
	if strings.Contains(modelSystemPrompt, "65 輪") || strings.Contains(modelSystemPrompt, "大約 12 輪") {
		t.Fatalf("prompt must not assign a fixed round quota, got 65/12 pacing")
	}
	if strings.Contains(modelSystemPrompt, "沒有工具呼叫就不能結束這一輪") {
		t.Fatalf("prompt must let the Agent stop without a tool call")
	}
	if !strings.Contains(modelSystemPrompt, "Lv.90+／Lv.99 終局要把火／冰／電抗實際配出來") {
		t.Fatalf("phase 1 must actually configure endgame Fire/Cold/Lightning resists")
	}
	if !strings.Contains(modelSystemPrompt, "戰役階段（level < 90）抗性會依章節懲罰下降") {
		t.Fatalf("75%% optional note must be scoped to campaign levels, not Lv.99")
	}
	if !strings.Contains(modelSystemPrompt, "不必追求固定 75%") {
		t.Fatalf("campaign may still skip a fixed 75%% resist target")
	}
	if strings.Contains(modelSystemPrompt, "混沌抗 75%") {
		t.Fatalf("phase 1 must not require Chaos res 75%% as a completion gate")
	}
	if strings.Contains(modelSystemPrompt, "抗性蓋滿") {
		t.Fatalf("prompt must not tell the Agent to cap resists at 75%%")
	}
	if !strings.Contains(modelSystemPrompt, "單顆彈丸") {
		t.Fatalf("phase 1 must warn against settling on unfinished single-pellet output")
	}
	if !strings.Contains(modelSystemPrompt, "沒有固定輪次配額") {
		t.Fatalf("phase 2 must say campaign stages have no fixed round quota")
	}
	if !strings.Contains(modelSystemPrompt, "必須 apply") {
		t.Fatalf("phase 2 must require apply on campaign stages")
	}
}

func TestSpiritOverReservedIgnoresDisabledHeraldWhenUnreservedNonNegative(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	snap := mercenaryGrenadeSnap()
	snap.Skills = append(snap.Skills, SkillGroup{
		Disabled: true,
		Gems: []Gem{{
			SkillID:  "HeraldOfThunderPlayer",
			NameSpec: "Herald of Thunder",
			Level:    20,
			Quality:  20,
		}},
	})
	calc := LiveCalc{
		Available: true, DPS: 1608.8, Life: 2600, Spirit: 100, UnreservedSpirit: 25,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
	}
	if spiritOverReserved(snap, calc) {
		t.Fatal("live 75/100 remaining 25 must not flag spiritOverReserved")
	}
	warns := calcWarnings(snap, calc)
	for _, w := range warns {
		if asString(w["reason"]) == "spiritOverReserved" {
			t.Fatalf("calcWarnings must not flag spiritOverReserved when unreserved is not negative, got %#v", warns)
		}
	}
}

func TestEditActiveRepeatedToggleStillWrites(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	argsAdd := map[string]any{"skill": "閃電之捷"}
	argsRemove := map[string]any{"skill": "閃電之捷", "remove": true}
	mustOK := func(step string, args map[string]any) {
		t.Helper()
		out, err := sess.Call(ToolEditActive, args)
		if err != nil {
			t.Fatal(err)
		}
		if !asBool(out["ok"]) {
			t.Fatalf("%s must succeed, got %#v", step, out)
		}
	}
	mustOK("add 1", argsAdd)
	mustOK("remove 1", argsRemove)
	mustOK("add 2", argsAdd)
	mustOK("remove 2", argsRemove)
	out, err := sess.Call(ToolEditActive, argsAdd)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("third add after two add/remove cycles must still write, got %#v", out)
	}
	if asString(out["reason"]) == "repeatedActiveToggle" {
		t.Fatalf("must not refuse with repeatedActiveToggle, got %#v", out)
	}
	if !hasSkill(sess.live(), gemIDFromQuery("閃電之捷")) {
		t.Fatal("third add must write 閃電之捷 back onto the build")
	}
}

func TestApplyWarnsWhenEndgameDPSAndResistsRegress(t *testing.T) {
	h := NewHub()
	h.UseHonestWindow()
	best := LiveCalc{
		Available: true, DPS: 1608.8, Life: 2600, EffectiveHP: 8000, Armour: 2000,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
	}
	worse := LiveCalc{
		Available: true, DPS: 971.45, Life: 2600, EffectiveHP: 8000, Armour: 2000,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 50,
	}
	h.ReportLiveCalc(0, 1, best)
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	sess.saveStageCalc(99, best)
	first, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(first["ok"]) {
		t.Fatalf("first apply must succeed, got %#v", first)
	}
	if asBool(first["endgameRegressed"]) {
		t.Fatalf("first measured Lv.99 must not be a regression, got %#v", first)
	}
	h.SetPushHandler(func() {
		steps, _, _, gen, _, _, _ := h.snapshot()
		seq := 1
		if len(steps) > 0 {
			seq = steps[0].Seq
		}
		h.ReportLiveCalc(gen, seq, worse)
	})
	h.ReportLiveCalc(0, 1, worse)
	second, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(second["ok"]) {
		t.Fatalf("regressed apply must still write, got %#v", second)
	}
	if !asBool(second["endgameRegressed"]) {
		t.Fatalf("swapping to a weaker unique must set endgameRegressed, got %#v", second)
	}
	blob := asString(second["detailTw"]) + asString(second["hint"])
	if !strings.Contains(blob, "1608") || !strings.Contains(blob, "971") {
		t.Fatalf("must quote DPS 1608.8 → 971.45, got %s", blob)
	}
	if !strings.Contains(blob, "75") || !strings.Contains(blob, "50") {
		t.Fatalf("must quote Chaos res 75%% → 50%%, got %s", blob)
	}
	if !strings.Contains(blob, "還原") || !strings.Contains(blob, "變弱") {
		t.Fatalf("must tell the Agent in Traditional Chinese to revert, got %s", blob)
	}
}

func TestWrapUpStripsStaleNotesParagraph(t *testing.T) {
	h := NewHub()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 971.45, Life: 2600, Armour: 2000, Evasion: 1000, EffectiveHP: 8000,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 50,
		Spirit: 100, UnreservedSpirit: 25,
	})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Notes = "Lv.99 傭兵 女巫獵人。DPS 1609。生命 2600。護甲 2000。閃避 1000。有效生命 8000。抗性 火 75%、冰 75%、電 75%、混沌 75%。天賦 8/123。昇華 0/8。已鑲珠寶 0 顆。主技能 爆炸擲彈。\nDPS 1608.8, chaos 75%, 鍛造十字弓, 机制\nDPS 6815 鍛造十字弓 投射物加速III 护符 珠宝 Projectile Acceleration"
	sess.setSnap(snap)
	sess.markCalcFresh()
	sess.prepareEndgameWrapUp()
	notes := sess.live().Notes
	if strings.Contains(notes, "1608") || strings.Contains(notes, "机制") || strings.Contains(notes, "鍛造十字弓") || strings.Contains(notes, "6815") || strings.Contains(notes, "护符") || strings.Contains(notes, "珠宝") || strings.Contains(notes, "Projectile") {
		t.Fatalf("wrap-up must strip every stale later paragraph including Simplified/English, got %q", notes)
	}
	if !strings.Contains(notes, "971") {
		t.Fatalf("wrap-up notes must quote live DPS 971, got %q", notes)
	}
}

func TestWrapUpStageSlotSummaryIncludesEmeraldRings(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 30
	snap.Items = append(snap.Items,
		Item{Slot: "Ring 1", Lines: []string{"Rarity: Rare", "綠寶石戒指", "Emerald Ring", "+20 to maximum Life"}},
		Item{Slot: "Ring 2", Lines: []string{"Rarity: Rare", "綠寶石戒指", "Emerald Ring", "+20 to maximum Life"}},
	)
	sess.saveStageSnap(30, snap)
	sess.saveStageCalc(30, LiveCalc{Available: true, DPS: 80, Life: 800, FireRes: 20, ColdRes: 20, LightningRes: 20})
	line := formatStageSpeakLine(30, snap, LiveCalc{Available: true, DPS: 80, Life: 800})
	if !strings.Contains(line, "Ring 1") && !strings.Contains(line, "綠寶石") && !strings.Contains(line, "Emerald") {
		t.Fatalf("Lv.30 wrap-up must list equipped emerald rings, got %s", line)
	}
	if i := strings.Index(line, "未裝備欄位"); i >= 0 {
		emptyPart := line[i:]
		if strings.Contains(emptyPart, "Ring") || strings.Contains(emptyPart, "戒指") {
			t.Fatalf("must not list rings as unequipped when both 綠寶石戒指 are on, got %s", line)
		}
	}
	slots := stageEquippedSlotSummary(snap)
	if !strings.Contains(slots, "綠寶石戒指") && !strings.Contains(slots, "Emerald") {
		t.Fatalf("stage slot summary must name 綠寶石戒指, got %q", slots)
	}
}

func TestEditLevelScalesSupportGemsToWearable(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Skills[0].Gems = []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20, Quality: 20},
		{SkillID: "SupportPayloadPlayer", NameSpec: "Payload", Level: 3, Quality: 20},
	}
	sess.setSnap(snap)
	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 30})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_level 30 must succeed, got %#v", out)
	}
	wear := maxWearableGemLevel(30)
	got := sess.live()
	if got.Level != 30 {
		t.Fatalf("level=%d", got.Level)
	}
	foundSupport := false
	foundMain := false
	for _, grp := range got.Skills {
		for _, g := range grp.Gems {
			if g.SkillID == "ExplosiveGrenadePlayer" || strings.EqualFold(g.NameSpec, "Explosive Grenade") {
				foundMain = true
				if g.Level != wear {
					t.Fatalf("gem %s above wearable max must cap to %d, got %d", g.SkillID, wear, g.Level)
				}
			}
			if g.SkillID == "SupportPayloadPlayer" || strings.EqualFold(g.NameSpec, "Payload") {
				foundSupport = true
				if g.Level != 3 {
					t.Fatalf("gem already at or below wearable max must not be raised, got %d want 3", g.Level)
				}
			}
		}
	}
	if !foundMain {
		t.Fatal("Explosive Grenade must still be on the group after edit_level")
	}
	if !foundSupport {
		t.Fatal("Payload support must still be on the group after edit_level")
	}
}

func TestEditLevelWarnsWhenEndgamePassivesBelow100(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Nodes = nil
	sess.setSnap(snap)
	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 12})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_level must not refuse, got %#v", out)
	}
	if asBool(out["endgamePassivesIncomplete"]) {
		t.Fatalf("must not host-gate leaving Lv.99 on a <100 passives threshold, got %#v", out)
	}
	hint := asString(out["hint"])
	if strings.Contains(hint, "不要因為終局還沒做完就 webpob_edit_level 回 99") {
		t.Fatalf("must not command the Agent back to 99, got %q", hint)
	}
}

func TestFlushStageBeingLeftKeepsUnappliedEdits(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	endgame := mercenaryGrenadeSnap()
	endgame.Level = 99
	sess.saveStageSnap(99, endgame)

	lv12 := mercenaryGrenadeSnap()
	lv12.Level = 12
	lv12.Items = []Item{
		{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "Makeshift Crossbow", "+10 to maximum Life"}},
		{Slot: "Helmet", Lines: []string{"Rarity: Rare", "衛士之盔", "Gladiatorial Helm", "+20 to maximum Life"}},
	}
	sess.setSnap(lv12)
	sess.noteAppliedWindow(lv12, LiveCalc{Available: true, DPS: 57.36, Life: 1152})
	sess.saveStageSnap(12, lv12)
	sess.saveStageCalc(12, LiveCalc{Available: true, DPS: 57.36, Life: 1152})
	sess.markWrotePage()
	sess.markCalcFresh()

	edited := cloneSnap(lv12)
	for i, it := range edited.Items {
		if it.Slot == "Helmet" {
			edited.Items[i].Lines = []string{"Rarity: Rare", "士兵巨盔", "Soldier Greathelm", "+20 to maximum Life"}
		}
	}
	sess.setSnap(edited)
	sess.markBuildDirty()

	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 99})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_level must still switch, got %#v", out)
	}
	if asBool(out["savedLastCalculated"]) {
		t.Fatalf("must not save the older applied snap over newer writes, got %#v", out)
	}
	if !asBool(out["savedLive"]) {
		t.Fatalf("leave must save the live stage edits, got %#v", out)
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "已把目前這套") && !strings.Contains(hint, "士兵") && !strings.Contains(hint, "Soldier") {
		t.Fatalf("leave result must say what was saved, got %q", hint)
	}
	saved, ok := sess.loadStageSnap(12)
	if !ok {
		t.Fatal("lv12 snap must exist")
	}
	helm := strings.Join(slotItem(saved, "Helmet").Lines, "\n")
	if !strings.Contains(helm, "Soldier Greathelm") {
		t.Fatalf("saved lv12 snap must keep Soldier Greathelm, got %q", helm)
	}
	if strings.Contains(helm, "Gladiatorial Helm") {
		t.Fatalf("must not restore older Gladiatorial Helm over newer writes, got %q", helm)
	}

	back, err := sess.Call(ToolEditLevel, map[string]any{"level": 12})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(back["ok"]) {
		t.Fatalf("return to lv12 must succeed, got %#v", back)
	}
	liveHelm := strings.Join(slotItem(sess.live(), "Helmet").Lines, "\n")
	if !strings.Contains(liveHelm, "Soldier Greathelm") {
		t.Fatalf("restored lv12 must keep the unapplied Soldier Greathelm, got %q", liveHelm)
	}
	if strings.Contains(liveHelm, "Gladiatorial Helm") {
		t.Fatalf("restored lv12 must not bring back Gladiatorial Helm, got %q", liveHelm)
	}
}

func TestFullPassivesShortAscendancyNamesMissingAscendancy(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	for _, lv := range []int{60, 99} {
		snap := mercenaryGrenadeSnap()
		snap.Level = lv
		budget := displayedPassiveBudget(lv)
		var nodes []int
		for i := 0; len(nodes) < budget+16; i++ {
			id := 11000 + i*3
			if nodeIsAscendancy(id) || nodeIsClassStart(id, snap.ClassName) {
				continue
			}
			nodes = append(nodes, id)
		}
		snap.Nodes = nodes
		for displayedPassiveCount(snap) > budget && len(snap.Nodes) > 0 {
			snap.Nodes = snap.Nodes[:len(snap.Nodes)-1]
		}
		if displayedPassiveCount(snap) != budget {
			t.Fatalf("lv%d fixture passives %d want %d", lv, displayedPassiveCount(snap), budget)
		}
		if displayedAscendancyCount(snap) != 0 {
			t.Fatalf("lv%d fixture ascendancy must be 0, got %d", lv, displayedAscendancyCount(snap))
		}
		probs := stageSetupProblems(snap)
		joined := strings.Join(probs, " ")
		if strings.Contains(joined, fmt.Sprintf("已配置天賦 %d/%d 遠少於這等級預算", budget, budget)) {
			t.Fatalf("full passives at lv%d must not be labeled short, got %v", lv, probs)
		}
		if !strings.Contains(joined, "昇華") {
			t.Fatalf("lv%d must name missing ascendancy points, got %v", lv, probs)
		}
		if !strings.Contains(joined, "還差") && !strings.Contains(joined, "ascendancyUnallocated") {
			t.Fatalf("lv%d 0 ascendancy must be a compliance problem, got %v", lv, probs)
		}
	}
}

func TestWrapUpItemLabelsUseWindowDisplayAndCrimsonAmuletTW(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	helm := Item{Slot: "Helmet", Lines: []string{"Rarity: Rare", "鍛造頭盔", "Gladiatorial Helm", "+20 to maximum Life"}}
	amulet := Item{Slot: "Amulet", Lines: []string{"Rarity: Rare", "Crimson Amulet"}}
	label := itemWindowLabel(helm)
	if !strings.Contains(label, "鍛造頭盔（衛士之盔）") {
		t.Fatalf("wrap-up must use window label 鍛造頭盔（衛士之盔）, got %q", label)
	}
	am := itemWindowLabel(amulet)
	if !strings.Contains(am, "赤紅項鍊") {
		t.Fatalf("Crimson Amulet must display 赤紅項鍊, got %q", am)
	}
	if strings.Contains(am, "赤红项链") {
		t.Fatalf("must not use Simplified 赤红项链, got %q", am)
	}
	if name := craftedRareNameTW("Gladiatorial Helm"); name != "鍛造頭盔" {
		t.Fatalf("window rare name must be 鍛造頭盔 not 稀有頭盔, got %q", name)
	}
}

func TestApplyWarnsWhenEndgameDPSDropsEvenIfResistsHold(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	best := LiveCalc{
		Available: true, DPS: 6815.29, Life: 2895, EffectiveHP: 15045, Armour: 4621,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
	}
	worse := LiveCalc{
		Available: true, DPS: 4666, Life: 2895, EffectiveHP: 15045, Armour: 4621,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
	}
	h.ReportLiveCalc(0, 1, best)
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Items[0] = Item{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "攻城十字弓", "Siege Crossbow", []string{"Adds 8 to 12 Physical Damage"})}
	sess.setSnap(snap)
	sess.saveStageCalc(99, best)
	first, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(first["ok"]) {
		t.Fatalf("first apply must succeed, got %#v", first)
	}
	if asBool(first["endgameDPSDropped"]) {
		t.Fatalf("first measured Lv.99 must not be a DPS drop, got %#v", first)
	}
	next := sess.live()
	next.Items[0] = Item{Slot: "Weapon 1", Lines: []string{"Rarity: UNIQUE", "臨終悲歌", "Desolate Crossbow"}}
	next.Skills[0].Gems = append(next.Skills[0].Gems, Gem{SkillID: "SupportPlannedFusePlayer", NameSpec: "Planned Fuse", Level: 20})
	sess.setSnap(next)
	h.SetPushHandler(func() {
		steps, _, _, gen, _, _, _ := h.snapshot()
		seq := 1
		if len(steps) > 0 {
			seq = steps[0].Seq
		}
		h.ReportLiveCalc(gen, seq, worse)
	})
	h.ReportLiveCalc(0, 1, worse)
	second, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(second["ok"]) {
		t.Fatalf("DPS-drop apply must still write, got %#v", second)
	}
	if !asBool(second["endgameDPSDropped"]) && !asBool(second["endgameRegressed"]) {
		t.Fatalf("DPS drop with holds resists must still warn, got %#v", second)
	}
	blob := asString(second["detailTw"]) + asString(second["hint"])
	if !strings.Contains(blob, "6815") || !strings.Contains(blob, "4666") {
		t.Fatalf("must quote DPS 6815.29 → 4666, got %s", blob)
	}
	if !strings.Contains(blob, "臨終悲歌") && !strings.Contains(blob, "攻城十字弓") && !strings.Contains(blob, "計妥引線") {
		t.Fatalf("must name the changed item or support, got %s", blob)
	}
	if !strings.Contains(blob, "還原") {
		t.Fatalf("must tell the Agent in Traditional Chinese to revert, got %s", blob)
	}
}

func TestWrapUpSeedsSpiritAndStageWearableSlots(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 5849, Life: 2895, Armour: 4621, Evasion: 3163, EffectiveHP: 15045,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
		Spirit: 100, UnreservedSpirit: 10, Str: 100, Dex: 100, Int: 12,
	})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Items = append(snap.Items,
		Item{Slot: "Helmet", Lines: assembleItemLines("RARE", "", "Gladiatorial Helm", []string{"+20 to maximum Life"})},
		Item{Slot: "Flask 1", Lines: []string{"Rarity: CURRENCY", "Ultimate Life Flask"}},
	)
	sess.setSnap(snap)
	lv12 := cloneSnap(snap)
	lv12.Level = 12
	lv12.Items = []Item{
		{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "", "Sturdy Crossbow", []string{"Adds 2 to 4 Physical Damage"})},
		{Slot: "Helmet", Lines: assembleItemLines("RARE", "", "Fur Cap", []string{"+10 to maximum Life"})},
		{Slot: "Flask 1", Lines: []string{"Rarity: CURRENCY", "Greater Life Flask"}},
	}
	sess.saveStageSnap(12, lv12)
	sess.saveStageCalc(12, LiveCalc{Available: true, DPS: 40, Life: 400, FireRes: -20, ColdRes: -50, LightningRes: -50, HitChance: 48})
	sess.markCalcFresh()
	note := sess.closingWindowSpeakNote()
	if !strings.Contains(note, "精魂已保留 90/100") && !strings.Contains(note, "還剩 10") {
		t.Fatalf("wrap-up must seed live Spirit reserved/max, got %s", note)
	}
	if strings.Contains(note, "精魂全部用掉") && !strings.Contains(note, "不要說精魂全部用掉") {
		t.Fatalf("wrap-up must not claim all Spirit is used when 10 is free, got %s", note)
	}
	if !strings.Contains(note, "可穿且已裝備欄位") || !strings.Contains(note, "Helmet") && !strings.Contains(note, "頭盔") && !strings.Contains(note, "Fur") {
		t.Fatalf("Lv.12 wrap-up must list actual wearable slots including helmet, got %s", note)
	}
}

func TestCampaignStageGapsSurfaceOnCalc(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	calc := LiveCalc{Available: true, DPS: 80, Life: 500, FireRes: -20, ColdRes: -50, LightningRes: -50, HitChance: 48}
	h.ReportLiveCalc(0, 1, calc)
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 12
	snap.Nodes = []int{1, 2, 3}
	sess.setSnap(snap)
	out, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	blob := asString(out["hint"]) + asString(out["detailTw"])
	for _, w := range warningMaps(out["calcWarnings"]) {
		blob += asString(w["detailTw"])
	}
	if raw, ok := out["stageGaps"].([]string); ok {
		blob += strings.Join(raw, " ")
	} else if raw, ok := out["stageGaps"].([]any); ok {
		blob += strings.Join(jsonStrings(raw), " ")
	}
	if strings.Contains(blob, "負抗") || strings.Contains(asString(out["hint"]), "補抗") {
		t.Fatalf("Lv.12 negative campaign resists must not be treated as a failure, got %#v", out)
	}
	for _, w := range warningMaps(out["calcWarnings"]) {
		if asString(w["reason"]) == "campaignNegativeRes" {
			t.Fatalf("Lv.12 must not emit campaignNegativeRes, got %#v", out)
		}
	}
	lv30 := cloneSnap(snap)
	lv30.Level = 30
	lv30.Items = append(lv30.Items,
		Item{Slot: "Amulet", Lines: []string{"Rarity: Rare", "Gold Amulet", "+10 to maximum Life"}},
		Item{Slot: "Belt", Lines: []string{"Rarity: Rare", "Linen Belt", "+10 to maximum Life"}},
		Item{Slot: "Ring 1", Lines: []string{"Rarity: Rare", "Emerald Ring", "+10 to maximum Life"}},
		Item{Slot: "Ring 2", Lines: []string{"Rarity: Rare", "Emerald Ring", "+10 to maximum Life"}},
	)
	sess.saveStageSnap(30, lv30)
	lv60 := cloneSnap(lv30)
	lv60.Level = 60
	sess.setSnap(lv60)
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 200, Life: 900, FireRes: 20, ColdRes: -50, LightningRes: -50, HitChance: 80})
	probs := sess.stageSetupProblemsHere(lv60)
	joined := strings.Join(probs, " ")
	if !strings.Contains(joined, "Amulet") && !strings.Contains(joined, "Belt") && !strings.Contains(joined, "護符") && !strings.Contains(joined, "腰帶") && !strings.Contains(joined, "Ring") {
		t.Fatalf("Lv.60 must flag jewellery still from Lv.30, got %v", probs)
	}
	if strings.Contains(joined, "-50") || strings.Contains(joined, "負抗") {
		t.Fatalf("Lv.60 must not treat campaign negative resists as a stage failure, got %v", probs)
	}
}

func TestLeftoverSpiritTenIsNotAllUsed(t *testing.T) {
	snap := mercenaryGrenadeSnap()
	snap.Skills = append(snap.Skills, SkillGroup{Gems: []Gem{{SkillID: "HeraldOfAshPlayer", NameSpec: "Herald of Ash", Level: 20}}})
	calc := LiveCalc{Available: true, DPS: 5000, Life: 3000, Spirit: 100, UnreservedSpirit: 10, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75}
	if unusedSpirit(snap, calc) {
		t.Fatal("10 leftover with a Herald must not count as unused")
	}
	if !leftoverSpirit(snap, calc) {
		t.Fatal("10 leftover Spirit at Lv.99 must count as leftover so wrap-up does not say 全部用掉")
	}
}

func campaignFillNodes(n int) []int {
	out := make([]int, n)
	for i := 0; i < n; i++ {
		out[i] = 11000 + i*3
	}
	return out
}

// dummyPassiveIDs returns n IDs outside the embedded tree so they count as
// spent passives without colliding with real ascendancy / class-start nodes.
func dummyPassiveIDs(n int) []int {
	out := make([]int, n)
	for i := 0; i < n; i++ {
		out[i] = 800000 + i
	}
	return out
}

func TestLv30LeftoverAmuletStillCountsAsMeasured(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	calc := LiveCalc{Available: true, DPS: 120, Life: 500, FireRes: -20, ColdRes: -50, LightningRes: -50}
	h.ReportLiveCalc(0, 1, calc)
	sess := h.ensureMCP()
	amber := Item{Slot: "Amulet", Lines: assembleItemLines("RARE", "琥珀護身符", "Amber Amulet", []string{"+10 to maximum Life"})}
	lv12 := mercenaryGrenadeSnap()
	lv12.Level = 12
	lv12.Nodes = campaignFillNodes(12)
	lv12.Items = []Item{
		{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "", "Sturdy Crossbow", []string{"Adds 2 to 4 Physical Damage"})},
		amber,
	}
	sess.saveStageSnap(12, lv12)
	lv30 := mercenaryGrenadeSnap()
	lv30.Level = 30
	paid := ascendancyNodeIDs("Witchhunter", true)
	if len(paid) < 2 {
		t.Fatalf("need Witchhunter paid nodes, got %d", len(paid))
	}
	lv30.Nodes = append(dummyPassiveIDs(33), paid[:2]...)
	lv30.Skills = []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"}}}}
	lv30.Items = append(lv30.Items, amber)
	sess.setSnap(lv30)
	sess.markCalcFresh()
	out, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	probs := sess.stageSetupProblemsHere(lv30)
	joined := strings.Join(probs, " ")
	if strings.Contains(joined, "仍是 12 級的") {
		t.Fatalf("lv30 Amber Amulet must not be leftover by a from<=20 host rule, got %v", probs)
	}
	if sess.stageBlocksMeasurement(lv30) {
		t.Fatalf("leftover jewellery must not by itself drop a rebuilt lv30 from measurement, problems=%v", probs)
	}
	measured := sess.measuredLevelList()
	found := false
	for _, lv := range measured {
		if lv == 30 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("calculated lv30 must be in measuredLevels despite leftover amulet, measured=%v hint=%s", measured, asString(out["hint"]))
	}
	hint := asString(out["hint"])
	if strings.Contains(hint, "這次不算 1–99 抽查") {
		t.Fatalf("leftover jewellery must not claim the stage was not checked, got %q", hint)
	}
}

func TestNoncompliantApplyIsNotMeasured(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 5.89, Life: 380, EffectiveHP: 387,
		Str: 11, Dex: 11, Int: 7,
	})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 12
	snap.AttrStr = []int{100, 101, 102}
	snap.AttrDex = []int{103, 104}
	snap.Items = []Item{
		{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "堅固十字弓", "Sturdy Crossbow", []string{"Adds 2 to 4 Physical Damage"})},
		{Slot: "Body Armour", Lines: assembleItemLines("RARE", "鐵鍛胸甲", "Iron Cuirass", []string{"+10 to maximum Life"})},
	}
	sess.setSnap(snap)
	sess.markWrotePage()
	sess.markBuildDirty()
	estStr, estDex, _ := estimatedCharacterAttributes(snap)
	if estStr < 13 || estDex < 13 {
		t.Fatalf("estimates must look wearable so the live calc is what blocks, got str=%d dex=%d", estStr, estDex)
	}
	if sess.stageBlocksMeasurement(snap) {
		t.Fatal("stale/empty session calc must not already block via estimates")
	}
	out, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("apply must still write, got %#v", out)
	}
	if asBool(out["compliant"]) {
		t.Fatalf("lv12 unmet str/dex must be compliant=false, got %#v", out)
	}
	if asBool(out["stageFitsLevel"]) {
		t.Fatalf("unmet attributes must not count as a fitting stage, got %#v", out)
	}
	items, _ := out["cannotWearItems"].([]map[string]any)
	if len(items) == 0 {
		if raw, ok := out["cannotWearItems"].([]any); ok {
			items = make([]map[string]any, 0, len(raw))
			for _, row := range raw {
				if m, ok := row.(map[string]any); ok {
					items = append(items, m)
				}
			}
		}
	}
	if len(items) == 0 {
		t.Fatalf("apply must return cannotWearItems for Sturdy Crossbow / Iron Cuirass, got %#v", out)
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "這次不算 1–99 抽查") {
		t.Fatalf("noncompliant apply must not count as a 1–99 check, got %q", hint)
	}
	for _, lv := range sess.measuredLevelList() {
		if lv == 12 {
			t.Fatalf("noncompliant lv12 apply must not enter measuredLevels, got %v", sess.measuredLevelList())
		}
	}
	next, err := sess.Call(ToolEditLevel, map[string]any{"level": 30})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(next["ok"]) {
		t.Fatalf("host must not refuse edit_level after a noncompliant apply, got %#v", next)
	}
}

func TestLv60UnspentAndUnsetAttributeAreStageProblems(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 400, Life: 900, FireRes: 20, ColdRes: 10, LightningRes: -35})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 60
	snap.Nodes = append(campaignFillNodes(68), 1207)
	snap.Skills = []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 12}}}}
	sess.setSnap(snap)
	probs := sess.stageSetupProblemsHere(snap)
	joined := strings.Join(probs, " ")
	if strings.Contains(joined, "沒花") {
		t.Fatalf("unspent passives must not be a compliance blocker, got %v", probs)
	}
	if !strings.Contains(joined, "1207") {
		t.Fatalf("unset attribute node 1207 must be named, got %v", probs)
	}
	out, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	blob := asString(out["hint"])
	for _, w := range warningMaps(out["calcWarnings"]) {
		blob += asString(w["detailTw"])
	}
	if raw, ok := out["stageGaps"].([]string); ok {
		blob += strings.Join(raw, " ")
	} else if raw, ok := out["stageGaps"].([]any); ok {
		blob += strings.Join(jsonStrings(raw), " ")
	}
	if !strings.Contains(blob, "未花") && !strings.Contains(blob, "沒花") {
		t.Fatalf("calc must still report unspent passives as a fact, got %#v", out)
	}
	for _, p := range asStrings(out["complianceProblems"]) {
		if strings.Contains(p, "沒花") {
			t.Fatalf("complianceProblems must not fail the stage for unspent passives, got %v", out["complianceProblems"])
		}
	}
}

func TestZeroPassivesAtCampaignBudgetIsNoncompliant(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	for _, lv := range []int{12, 30} {
		snap := Snapshot{
			ClassName:  "Mercenary",
			Ascendancy: "Witchhunter",
			Level:      lv,
			Nodes:      classStart("Mercenary"),
			Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: maxWearableGemLevel(lv)}}}},
		}
		budget := displayedPassiveBudget(lv)
		if budget < 10 {
			t.Fatalf("lv%d budget=%d want >=10", lv, budget)
		}
		if displayedPassiveCount(snap) != 0 {
			t.Fatalf("lv%d class-start-only must be 0 passives, got %d", lv, displayedPassiveCount(snap))
		}
		probs := stageSetupProblems(snap)
		joined := strings.Join(probs, "；")
		want := fmt.Sprintf("已配置天賦 0/%d", budget)
		if !strings.Contains(joined, want) {
			t.Fatalf("lv%d 0/%d must be a compliance problem, got %v", lv, budget, probs)
		}
		h := NewHub()
		h.UseHonestWindow()
		h.ReportLiveCalc(0, 1, LiveCalc{
			Available: true, DPS: 40, Life: 200,
			FireRes: -20, ColdRes: -20, LightningRes: -20, ChaosRes: -30,
		})
		sess := h.ensureMCP()
		sess.setSnap(snap)
		sess.markCalcFresh()
		out, err := sess.Call(ToolCalc, nil)
		if err != nil {
			t.Fatal(err)
		}
		if asBool(out["compliant"]) {
			t.Fatalf("lv%d 0/%d must be compliant=false, got %#v", lv, budget, out)
		}
		blob := strings.Join(asStrings(out["complianceProblems"]), "；")
		if !strings.Contains(blob, want) {
			t.Fatalf("calc complianceProblems must name 0/%d, got %v", budget, out["complianceProblems"])
		}
		if strings.Contains(blob, "負抗") || (strings.Contains(blob, "抗") && strings.Contains(blob, "-20")) {
			t.Fatalf("campaign negative resists must stay out of compliance, got %v", out["complianceProblems"])
		}
	}
}

func TestSparseCampaignTreeAndZeroAscendancyAreNoncompliant(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	type caseSpec struct {
		level      int
		passives   int
		wantHalf   bool
		wantAsc    bool
		wantRemain bool
	}
	for _, tc := range []caseSpec{
		{level: 30, passives: 11, wantHalf: true, wantAsc: true},
		{level: 90, passives: 52, wantHalf: true, wantAsc: true},
		{level: 30, passives: 28, wantHalf: false, wantAsc: true},
		{level: 60, passives: 73, wantHalf: false, wantRemain: true},
		{level: 90, passives: 110, wantHalf: false, wantRemain: true},
		{level: 99, passives: 122, wantHalf: false, wantRemain: true},
	} {
		snap := Snapshot{
			ClassName:  "Mercenary",
			Ascendancy: "Witchhunter",
			Level:      tc.level,
			Nodes:      dummyPassiveIDs(tc.passives),
			Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: maxWearableGemLevel(tc.level)}}}},
		}
		if tc.wantRemain {
			paid := ascendancyNodeIDs("Witchhunter", true)
			wantAsc := maxAscendancyForLevel(tc.level)
			if len(paid) < wantAsc {
				t.Fatalf("lv%d need %d paid Witchhunter nodes, got %d", tc.level, wantAsc, len(paid))
			}
			snap.Nodes = append(append([]int(nil), snap.Nodes...), paid[:wantAsc]...)
		}
		budget := displayedPassiveBudget(tc.level)
		used := displayedPassiveCount(snap)
		if used != tc.passives {
			t.Fatalf("lv%d fixture passives %d want %d (budget %d)", tc.level, used, tc.passives, budget)
		}
		probs := stageSetupProblems(snap)
		joined := strings.Join(probs, "；")
		half := fmt.Sprintf("已配置天賦 %d/%d，還不到這階段預算的一半", used, budget)
		if tc.wantHalf {
			if !strings.Contains(joined, half) {
				t.Fatalf("lv%d %d/%d must be sparse-tree compliance, got %v", tc.level, used, budget, probs)
			}
			if stageFitsLevel(snap) {
				t.Fatalf("lv%d %d/%d must be stageFitsLevel=false, problems=%v", tc.level, used, budget, probs)
			}
		} else if strings.Contains(joined, "還不到這階段預算的一半") || strings.Contains(joined, "這一階段還沒點天賦") {
			t.Fatalf("lv%d %d/%d leftover must not be sparse-tree compliance, got %v", tc.level, used, budget, probs)
		}
		if tc.wantAsc {
			if !strings.Contains(joined, "ascendancyUnallocated") {
				t.Fatalf("lv%d 0 ascendancy must set ascendancyUnallocated, got %v", tc.level, probs)
			}
			if stageFitsLevel(snap) {
				t.Fatalf("lv%d 0/%d ascendancy must be noncompliant, problems=%v", tc.level, maxAscendancyForLevel(tc.level), probs)
			}
		}
		if tc.wantRemain {
			for _, p := range probs {
				if strings.Contains(p, "還不到這階段預算的一半") || strings.Contains(p, "還沒點天賦") || strings.Contains(p, "還沒點昇華") {
					t.Fatalf("lv%d near-full %d/%d must stay clear of empty-tree gates, got %v", tc.level, used, budget, probs)
				}
			}
		}
		h := NewHub()
		h.UseHonestWindow()
		h.ReportLiveCalc(0, 1, LiveCalc{
			Available: true, DPS: 80, Life: 400,
			FireRes: -20, ColdRes: -20, LightningRes: -20, ChaosRes: -30,
		})
		sess := h.ensureMCP()
		sess.setSnap(snap)
		sess.markCalcFresh()
		out, err := sess.Call(ToolCalc, nil)
		if err != nil {
			t.Fatal(err)
		}
		blob := strings.Join(asStrings(out["complianceProblems"]), "；")
		if strings.Contains(blob, "負抗") || (strings.Contains(blob, "抗") && strings.Contains(blob, "-20")) {
			t.Fatalf("campaign negative resists must stay out of compliance, got %v", out["complianceProblems"])
		}
		if tc.wantHalf || tc.wantAsc {
			if asBool(out["compliant"]) {
				t.Fatalf("lv%d sparse/empty-asc must be compliant=false, got %#v", tc.level, out)
			}
			if tc.wantAsc && !asBool(out["ascendancyUnallocated"]) {
				t.Fatalf("lv%d calc must set ascendancyUnallocated, got %#v", tc.level, out)
			}
		}
		if tc.wantRemain {
			if strings.Contains(blob, "還不到這階段預算的一半") {
				t.Fatalf("lv%d near-full leftover must not be sparse compliance, got %v", tc.level, out["complianceProblems"])
			}
		}
		warnBlob := fmt.Sprintf("%v", out["calcWarnings"])
		if strings.Contains(warnBlob, "不是完成門檻") {
			t.Fatalf("unspent/sparse facts must not say 不是完成門檻, got %s", warnBlob)
		}
	}
}

func TestApplyWarnsWhenEndgameDefenseDropsEvenIfDPSRises(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	best := LiveCalc{
		Available: true, DPS: 5849, Life: 2895, EffectiveHP: 11259, Armour: 4621,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
	}
	worseDef := LiveCalc{
		Available: true, DPS: 7491.2, Life: 2465, EffectiveHP: 9973, Armour: 4000,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 51,
	}
	h.ReportLiveCalc(0, 1, best)
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	sess.setSnap(snap)
	sess.saveStageCalc(99, best)
	first, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(first["ok"]) {
		t.Fatalf("first apply must succeed, got %#v", first)
	}
	if asBool(first["endgameDefenseDropped"]) {
		t.Fatalf("first measured Lv.99 must not be a defense drop, got %#v", first)
	}
	next := sess.live()
	next.Items = append([]Item{}, next.Items...)
	if len(next.Items) > 0 {
		next.Items[0] = Item{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "攻城十字弓", "Siege Crossbow", []string{"Adds 8 to 12 Physical Damage", "+20% to Chaos Resistance"})}
	}
	sess.setSnap(next)
	h.SetPushHandler(func() {
		steps, _, _, gen, _, _, _ := h.snapshot()
		seq := 1
		if len(steps) > 0 {
			seq = steps[0].Seq
		}
		h.ReportLiveCalc(gen, seq, worseDef)
	})
	h.ReportLiveCalc(0, 1, worseDef)
	second, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(second["ok"]) {
		t.Fatalf("defense-drop apply must still write, got %#v", second)
	}
	if !asBool(second["endgameDefenseDropped"]) {
		t.Fatalf("clear eHP/life drop must warn even when DPS rose, got %#v", second)
	}
	blob := asString(second["detailTw"]) + asString(second["hint"])
	if !strings.Contains(blob, "11259") || !strings.Contains(blob, "9973") {
		t.Fatalf("must quote eHP 11259 → 9973, got %s", blob)
	}
	if strings.Contains(blob, "混沌 51") && strings.Contains(blob, "沒做完") && !strings.Contains(blob, "也不算沒做完") {
		t.Fatalf("chaos 51 must not be treated as a 75%% completion failure, got %s", blob)
	}
}

func reportCalcOnPush(h *Hub, calc LiveCalc) {
	h.SetPushHandler(func() {
		steps, _, _, gen, _, _, _ := h.snapshot()
		seq := 1
		if len(steps) > 0 {
			seq = steps[0].Seq
		}
		h.ReportLiveCalc(gen, seq, calc)
	})
	h.ReportLiveCalc(0, 1, calc)
}

func lv99FiveLinkSnap() Snapshot {
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"},
		{SkillID: "SupportMultipleProjectilesPlayer", NameSpec: "多重射擊 II"},
		{SkillID: "SupportProjectileAccelerationPlayer", NameSpec: "投射物加速 III"},
		{SkillID: "SupportVoltagePlayer", NameSpec: "電壓"},
	}}}
	return snap
}

func TestEndgameChangeSummarySkipsCrossLevelSupportDiff(t *testing.T) {
	lv90 := lv99FiveLinkSnap()
	lv90.Level = 90
	lv90.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"},
		{SkillID: "SupportRapidCastingPlayer", NameSpec: "Rapid Casting"},
	}}}
	lv99 := lv99FiveLinkSnap()
	got := endgameChangeSummary(lv90, lv99)
	if got != "" {
		t.Fatalf("cross-level support restore must not be a 改動, got %q", got)
	}
	same := cloneSnap(lv99)
	same.Skills[0].Gems = append(same.Skills[0].Gems, Gem{SkillID: "SupportRapidCastingPlayer", NameSpec: "急速施放"})
	got = endgameChangeSummary(lv99, same)
	if !strings.Contains(got, "加上輔助") {
		t.Fatalf("same-level added support must still be attributed, got %q", got)
	}
}

func TestApplyDoesNotBlameRestoredLv99SupportsAgainstLv90(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	dps99 := LiveCalc{
		Available: true, DPS: 2674.22, Life: 3440, EffectiveHP: 10366, Armour: 6914,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 51,
	}
	dps90 := LiveCalc{
		Available: true, DPS: 2697.70, Life: 2800, EffectiveHP: 9000, Armour: 5000,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 40,
	}
	h.ReportLiveCalc(0, 1, dps99)
	sess := h.ensureMCP()
	snap99 := lv99FiveLinkSnap()
	sess.setSnap(snap99)
	first, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(first["ok"]) {
		t.Fatalf("first Lv.99 apply must succeed, got %#v", first)
	}

	snap90 := cloneSnap(snap99)
	snap90.Level = 90
	snap90.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"},
		{SkillID: "SupportRapidCastingPlayer", NameSpec: "Rapid Casting"},
	}}}
	sess.setSnap(snap90)
	reportCalcOnPush(h, dps90)
	second, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(second["ok"]) {
		t.Fatalf("Lv.90 apply must succeed, got %#v", second)
	}

	sess.setSnap(snap99)
	reportCalcOnPush(h, dps99)
	third, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(third["ok"]) {
		t.Fatalf("restored Lv.99 apply must still write, got %#v", third)
	}
	blob := asString(third["detailTw"]) + asString(third["hint"])
	if strings.Contains(blob, "加上輔助") {
		t.Fatalf("must not blame restored Lv.99 supports vs Lv.90, got %s", blob)
	}
	if asBool(third["endgameDPSDropped"]) || asBool(third["endgameRegressed"]) {
		t.Fatalf("must not treat Lv.99 restore as a DPS drop vs Lv.90, got %#v", third)
	}

	calcOut, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	calcBlob := asString(calcOut["detailTw"]) + asString(calcOut["hint"])
	if strings.Contains(calcBlob, "加上輔助") {
		t.Fatalf("webpob_calc must not blame restored Lv.99 supports vs Lv.90, got %s", calcBlob)
	}
}

func TestApplyStillAttributesSameLevelSupportAdd(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	best := LiveCalc{
		Available: true, DPS: 3213, Life: 3440, EffectiveHP: 10366, Armour: 6914,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 51,
	}
	worse := LiveCalc{
		Available: true, DPS: 2674.22, Life: 3440, EffectiveHP: 10366, Armour: 6914,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 51,
	}
	h.ReportLiveCalc(0, 1, best)
	sess := h.ensureMCP()
	base := mercenaryGrenadeSnap()
	base.Level = 99
	sess.setSnap(base)
	first, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(first["ok"]) {
		t.Fatalf("first apply must succeed, got %#v", first)
	}

	next := sess.live()
	next.Skills = []SkillGroup{{Gems: []Gem{
		{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"},
		{SkillID: "SupportRapidCastingPlayer", NameSpec: "Rapid Casting"},
		{SkillID: "SupportMultipleProjectilesPlayer", NameSpec: "多重射擊 II"},
		{SkillID: "SupportProjectileAccelerationPlayer", NameSpec: "投射物加速 III"},
		{SkillID: "SupportVoltagePlayer", NameSpec: "電壓"},
	}}}
	sess.setSnap(next)
	reportCalcOnPush(h, worse)
	second, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(second["ok"]) {
		t.Fatalf("same-level DPS-drop apply must still write, got %#v", second)
	}
	if !asBool(second["endgameDPSDropped"]) {
		t.Fatalf("same-level support swap that drops DPS must warn, got %#v", second)
	}
	blob := asString(second["detailTw"]) + asString(second["hint"])
	if !strings.Contains(blob, "加上輔助") {
		t.Fatalf("same-level added supports must be named, got %s", blob)
	}
}

func TestLeaving99SavesLastCalculatedSnapshotNotDirtyAmulet(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	calc := LiveCalc{
		Available: true, DPS: 9712, Life: 2800, EffectiveHP: 9712,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 26,
	}
	h.ReportLiveCalc(0, 1, calc)
	h.SetPushHandler(func() {
		steps, _, _, gen, _, _, _ := h.snapshot()
		seq := 1
		if len(steps) > 0 {
			seq = steps[0].Seq
		}
		h.ReportLiveCalc(gen, seq, calc)
	})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Items = append(snap.Items, Item{Slot: "Amulet", Lines: assembleItemLines("RARE", "終局護符", "Gold Amulet", []string{"+40 to maximum Life"})})
	sess.setSnap(snap)
	if _, err := sess.Call(ToolApply, nil); err != nil {
		t.Fatal(err)
	}
	dirty := sess.live()
	dirty.Items[len(dirty.Items)-1] = Item{Slot: "Amulet", Lines: assembleItemLines("RARE", "未計算護符", "Jade Amulet", []string{"+10 to maximum Life"})}
	sess.setSnap(dirty)
	sess.markBuildDirty()
	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 12})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_level must still switch, got %#v", out)
	}
	saved, ok := sess.loadStageSnap(99)
	if !ok {
		t.Fatal("lv99 snapshot must be saved when leaving")
	}
	am := slotItem(saved, "Amulet")
	blob := strings.Join(am.Lines, "\n")
	if !strings.Contains(blob, "Jade Amulet") && !strings.Contains(blob, "未計算護符") {
		t.Fatalf("leaving 99 must keep the Agent's unapplied amulet write, got %s", blob)
	}
	if asBool(out["savedLastCalculated"]) {
		t.Fatalf("must not silently restore an older calculated snap over newer writes, got %#v", out)
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "已把目前這套") && !strings.Contains(hint, "未計算護符") && !strings.Contains(hint, "Jade") {
		t.Fatalf("leave result must say what was saved, got %q", hint)
	}
}

func TestLv99LegalJewelleryIsNotCampaignLeftover(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	lv60 := mercenaryGrenadeSnap()
	lv60.Level = 60
	lv60.Items = []Item{
		{Slot: "Amulet", Lines: assembleItemLines("RARE", "濃郁赤紅護身符", "Crimson Amulet", []string{"Requires Level 52", "+40 to maximum Life"})},
		{Slot: "Belt", Lines: assembleItemLines("RARE", "重革腰帶", "Heavy Belt", []string{"Requires Level 50", "+40 to maximum Life"})},
	}
	sess.saveStageSnap(60, lv60)
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	snap.Items = append(snap.Items,
		Item{Slot: "Amulet", Lines: assembleItemLines("RARE", "濃郁赤紅護身符", "Crimson Amulet", []string{"Requires Level 52", "+40 to maximum Life"})},
		Item{Slot: "Belt", Lines: assembleItemLines("RARE", "重革腰帶", "Heavy Belt", []string{"Requires Level 50", "+40 to maximum Life"})},
	)
	sess.setSnap(snap)
	if leftover, b := campaignLeftoverItem(snap, slotItem(snap, "Amulet")); leftover {
		t.Fatalf("Crimson Amulet req 52 at lv99 must not be a campaign leftover, base=%v", b)
	}
	if leftover, b := campaignLeftoverItem(snap, slotItem(snap, "Belt")); leftover {
		t.Fatalf("Heavy Belt req 50 at lv99 must not be a campaign leftover, base=%v", b)
	}
	if left := campaignGearLeft(snap); len(left) > 0 {
		t.Fatalf("legal-at-99 jewellery must not be campaignGearLeft, got %#v", left)
	}
	probs := sess.stageSetupProblemsHere(snap)
	joined := strings.Join(probs, " ")
	if strings.Contains(joined, "60 級") || strings.Contains(joined, "戰役底材") || strings.Contains(joined, "較低等級底材") {
		t.Fatalf("lv99 legal jewellery must not be marked as still lv60 bases, got %v", probs)
	}
}

func TestWrapUpAppliesDirtyEndgameBeforeQuoting(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	calc := LiveCalc{Available: true, DPS: 7491, Life: 2465, EffectiveHP: 9973, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 51}
	h.ReportLiveCalc(0, 1, calc)
	h.SetPushHandler(func() {
		steps, _, _, gen, _, _, _ := h.snapshot()
		seq := 1
		if len(steps) > 0 {
			seq = steps[0].Seq
		}
		h.ReportLiveCalc(gen, seq, calc)
	})
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	sess.setSnap(snap)
	if _, err := sess.Call(ToolApply, nil); err != nil {
		t.Fatal(err)
	}
	next := sess.live()
	next.Items = append(next.Items, Item{Slot: "Ring 2", Lines: assembleItemLines("RARE", "終局戒指", "Ruby Ring", []string{"+25% to Chaos Resistance"})})
	sess.setSnap(next)
	sess.markWrotePage()
	sess.markBuildDirty()
	if !sess.calcNeedsRefresh() {
		t.Fatal("ring rewrite must mark calc stale")
	}
	sess.prepareEndgameWrapUp()
	if sess.calcNeedsRefresh() {
		t.Fatal("wrap-up must apply the dirty ring rewrite before quoting")
	}
	applied := slotItem(sess.live(), "Ring 2")
	if !strings.Contains(strings.Join(applied.Lines, "\n"), "Ruby Ring") {
		t.Fatalf("wrap-up apply must keep the last ring edit, got %v", applied.Lines)
	}
}

func TestTradifyConvertsSimplifiedJewel(t *testing.T) {
	if got := tradify("珠宝"); got != "珠寶" {
		t.Fatalf("珠宝 must convert to 珠寶, got %q", got)
	}
	if strings.Contains(tradify("這套珠寶孔已鑲好"), "珠宝") {
		t.Fatal("player-facing tradify must not leave Simplified 珠宝")
	}
}

func TestEditLevelClampsAbove100WithNotice(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 110})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("level 110 must still write, got %#v", out)
	}
	if sess.live().Level != 100 {
		t.Fatalf("PoE2 max is 100, got %d", sess.live().Level)
	}
	if asInt(out["requestedLevel"]) != 110 || asInt(out["clampedLevel"]) != 100 {
		t.Fatalf("must tell the Agent the clamp, got %#v", out)
	}
	if !strings.Contains(asString(out["hint"]), "100") {
		t.Fatalf("must not silently clamp, got %#v", out)
	}
}

func TestUnusedSpiritNeedsLiveCalc(t *testing.T) {
	snap := mercenaryGrenadeSnap()
	snap.Level = 99
	if unusedSpirit(snap, LiveCalc{}) {
		t.Fatal("unusedSpirit must not fire when calc is unavailable")
	}
	calc := LiveCalc{Available: true, Spirit: 100, UnreservedSpirit: 100}
	if !unusedSpirit(snap, calc) {
		t.Fatal("100/100 unreserved with no spirit skill must count as unused")
	}
}

func TestLv60GoldRingIsNotUnderleveledJewellery(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	gold := LookupItemBase("Gold Ring")
	if gold == nil {
		t.Fatal("need Gold Ring in catalog")
	}
	maxRing := maxCatalogBaseLevelForSlot("Ring 1", 60)
	if maxRing <= 0 {
		t.Fatal("ring catalog at lv60 must have a max req")
	}
	goldLines := func(mod string) []string {
		return assembleItemLines("RARE", "金戒指", "Gold Ring", []string{"Requires Level 40", mod})
	}
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Gemling Legionnaire",
		Level:      60,
		Items: []Item{
			{Slot: "Ring 1", Lines: goldLines("+24% to Fire Resistance")},
			{Slot: "Ring 2", Lines: goldLines("+24% to Lightning Resistance")},
		},
	}
	if leftover, b := campaignLeftoverItem(snap, slotItem(snap, "Ring 1")); leftover {
		t.Fatalf("Gold Ring req %d at lv60 must not be leftover (slot max %d), base=%v", gold.Level, maxRing, b)
	}
	if leftover, b := campaignLeftoverItem(snap, slotItem(snap, "Ring 2")); leftover {
		t.Fatalf("Gold Ring req %d on Ring 2 at lv60 must not be leftover, base=%v", gold.Level, b)
	}
	for _, lv := range []int{90, 99} {
		end := snap
		end.Level = lv
		if leftover, b := campaignLeftoverItem(end, slotItem(end, "Ring 1")); leftover {
			t.Fatalf("Gold Ring at lv%d must not be leftover, base=%v", lv, b)
		}
	}
	probs := stageSetupProblems(snap)
	joined := strings.Join(probs, " ")
	if strings.Contains(joined, "Gold Ring") || strings.Contains(joined, "金戒指") {
		t.Fatalf("Gold Ring must not appear in stage problems, got %v", probs)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out := map[string]any{}
	sess.attachStageFitCalc(out, snap, LiveCalc{Available: true, DPS: 400, Life: 1200, FireRes: 20, ColdRes: 10, LightningRes: -17})
	for _, p := range asStrings(out["complianceProblems"]) {
		if strings.Contains(p, "Gold Ring") || strings.Contains(p, "金戒指") || strings.Contains(p, "較低等級底材") {
			t.Fatalf("Gold Ring at lv60 must not set compliant=false via leftover jewellery, got %#v", out)
		}
	}
	amber := snap
	amber.Items = append(amber.Items, Item{Slot: "Amulet", Lines: assembleItemLines("RARE", "琥珀護身符", "Amber Amulet", []string{"+10 to maximum Life"})})
	if leftover, b := campaignLeftoverItem(amber, slotItem(amber, "Amulet")); !leftover {
		t.Fatalf("Amber Amulet at lv60 must still be leftover, base=%v", b)
	}
}
