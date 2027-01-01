package webpob

import (
	"math"
	"strings"
	"testing"
)

func TestBossBenchmarksDataIntegrity(t *testing.T) {
	if len(poe2BossTiers) != 13 {
		t.Fatalf("expected 13 PoE2 1.0 progression tiers (6 acts + 4 atlas + 3 pinnacle), got %d", len(poe2BossTiers))
	}
	if len(poe2BossHitPresets) != 14 {
		t.Fatalf("expected 14 verified WebPoB PoE2 hit presets, got %d", len(poe2BossHitPresets))
	}

	// Every preset referenced by a tier or pinnacle boss must exist.
	for _, tier := range poe2BossTiers {
		if tier.NameTw == "" || tier.Source == "" {
			t.Errorf("tier %s missing NameTw or Source", tier.ID)
		}
		for _, pid := range tier.PresetIDs {
			if _, ok := presetByID(pid); !ok {
				t.Errorf("tier %s references unknown preset %q", tier.ID, pid)
			}
		}
	}
	for _, b := range poe2PinnacleBosses {
		if b.NameTw == "" || b.Source == "" {
			t.Errorf("pinnacle boss %s missing NameTw or Source", b.NameEn)
		}
		for _, pid := range b.PresetIDs {
			if _, ok := presetByID(pid); !ok {
				t.Errorf("pinnacle boss %s references unknown preset %q", b.NameTw, pid)
			}
		}
	}

	// Official Traditional Chinese naming check (poe2db.tw/tw/) and forbidden phrase check.
	wantOfficial := map[string]bool{
		"灰燼仲裁者":     false,
		"神聖仲裁者":     false,
		"萬眾歸一．烈許":   false,
		"墮落起源．奧爾羅斯": false,
		"迷霧之王":      false,
		"時空之靈．澤洛克":  false,
		"天譴啟示．科賽斯":  false,
	}
	for _, b := range poe2PinnacleBosses {
		if _, ok := wantOfficial[b.NameTw]; ok {
			wantOfficial[b.NameTw] = true
		}
		for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior", "灰烬仲裁", "泽什特", "扎罗克"} {
			if strings.Contains(b.NameTw, bad) || strings.Contains(b.BaseLifeNote, bad) {
				t.Errorf("forbidden or non-official naming %q in boss %+v", bad, b)
			}
		}
	}
	for name, seen := range wantOfficial {
		if !seen {
			t.Errorf("missing official zh-TW pinnacle boss %q", name)
		}
	}
}

func TestBossTierForLevelMapping(t *testing.T) {
	cases := []struct {
		level  int
		wantID string
		wantRP int
	}{
		{1, "campaign_act1", 0},
		{12, "campaign_act1", 0},
		{30, "campaign_act2", -10},
		{40, "campaign_act3", -20},
		{50, "campaign_act4", -30},
		{60, "campaign_act5", -40},
		{63, "campaign_act6", -50},
		{65, "atlas_t1_t5", -60},
		{72, "atlas_t6_t10", -60},
		{76, "atlas_t11_t14", -60},
		{85, "atlas_t15_t16", -60},
		{90, "pinnacle_t0_t1", -60},
		{95, "pinnacle_t2_t3", -60},
		{99, "pinnacle_t4_uber", -60},
	}
	for _, tc := range cases {
		got := bossTierForLevel(tc.level)
		if got.ID != tc.wantID || got.ResistPenalty != tc.wantRP {
			t.Errorf("level %d: got (%s, %d), want (%s, %d)", tc.level, got.ID, got.ResistPenalty, tc.wantID, tc.wantRP)
		}
	}
}

func TestPoE2ArmourAndChaosESMitigation(t *testing.T) {
	// PoE2 armour formula: Armour / (Armour + 10 * Hit).
	// With 32,000 Armour vs 3,200 Phys hit -> 32000 / (32000 + 32000) = 50% DR -> 1,600 taken.
	if dr := poe2ArmourMitigation(32000, 3200); math.Abs(dr-0.5) > 1e-6 {
		t.Fatalf("expected 0.5 DR, got %v", dr)
	}
	// Cap at 90%.
	if dr := poe2ArmourMitigation(1e9, 100); math.Abs(dr-0.90) > 1e-6 {
		t.Fatalf("expected 0.90 DR cap, got %v", dr)
	}

	// Arbiter Flame Corridor (8,200 Fire) at 75% Fire Res -> 2,050 Fire taken.
	arbiter, ok := presetByID("poe2_arbiter_flame_corridor")
	if !ok {
		t.Fatal("missing poe2_arbiter_flame_corridor preset")
	}
	chk := evaluatePresetHit(arbiter, LiveCalc{Available: true, Life: 2500, FireRes: 75})
	if chk.DamageTaken != 2050 || !chk.CanSurvive {
		t.Fatalf("expected 2050 taken & survivable with 2500 life, got %+v", chk)
	}
	chkDead := evaluatePresetHit(arbiter, LiveCalc{Available: true, Life: 1800, FireRes: 75})
	if chkDead.CanSurvive {
		t.Fatalf("expected one-shot risk with 1800 life vs 2050 taken, got %+v", chkDead)
	}

	// PoE2 Chaos deals 2x damage to Energy Shield:
	// 3,800 Chaos at 0% Chaos Res -> 3,800 Chaos taken.
	// With 2,000 Life + 2,000 ES: ES absorbs 1,000 Chaos (costing 2,000 ES), remaining 2,800 kills 2,000 Life.
	chaosPreset, ok := presetByID("poe2_pinnacle_chaos_blast")
	if !ok {
		t.Fatal("missing poe2_pinnacle_chaos_blast preset")
	}
	chkChaos := evaluatePresetHit(chaosPreset, LiveCalc{Available: true, Life: 2000, EnergyShield: 2000, ChaosRes: 0})
	if chkChaos.CanSurvive {
		t.Fatalf("expected 2x chaos vs ES to be lethal (2000 life + 2000 ES vs 3800 chaos), got %+v", chkChaos)
	}
	// At 75% Chaos Res -> 950 Chaos taken -> ES absorbs all 950 (costing 1,900 ES) -> survives!
	chkChaosRes := evaluatePresetHit(chaosPreset, LiveCalc{Available: true, Life: 2000, EnergyShield: 2000, ChaosRes: 75})
	if !chkChaosRes.CanSurvive || chkChaosRes.DamageTaken != 950 {
		t.Fatalf("expected 950 taken & survivable at 75%% chaos res, got %+v", chkChaosRes)
	}
}

func TestToolBossBenchmarksAndReadOnlyAttachment(t *testing.T) {
	sess := &MCPSession{}
	sess.setSnap(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
	})

	// 1. Query full ladder via webpob_boss_benchmarks.
	out, err := sess.Call(ToolBossBenchmarks, nil)
	if err != nil {
		t.Fatalf("Call(%s) error: %v", ToolBossBenchmarks, err)
	}
	if !asBool(out["ok"]) || asString(out["operation"]) != OpInspect {
		t.Fatalf("expected ok inspect response, got %+v", out)
	}
	if tiers, ok := out["tiers"].([]BossTier); !ok || len(tiers) != 13 {
		t.Fatalf("expected 13 tiers, got %T len=%d", out["tiers"], len(tiers))
	}
	if bosses, ok := out["pinnacleBosses"].([]PinnacleBossProfile); !ok || len(bosses) != 7 {
		t.Fatalf("expected 7 pinnacle bosses, got %T len=%d", out["pinnacleBosses"], len(bosses))
	}
	if presets, ok := out["hitPresets"].([]BossHitPreset); !ok || len(presets) != 14 {
		t.Fatalf("expected 14 hit presets, got %T len=%d", out["hitPresets"], len(presets))
	}

	// 2. Filter by tier and boss.
	filtered, err := sess.Call(ToolBossBenchmarks, map[string]any{"tier": "pinnacle", "boss": "灰燼仲裁者", "level": 90})
	if err != nil {
		t.Fatalf("filtered Call error: %v", err)
	}
	if tiers, ok := filtered["tiers"].([]BossTier); !ok || len(tiers) != 3 {
		t.Fatalf("expected 3 pinnacle tiers, got %d", len(tiers))
	}
	if bosses, ok := filtered["pinnacleBosses"].([]PinnacleBossProfile); !ok || len(bosses) != 1 || bosses[0].NameTw != "灰燼仲裁者" {
		t.Fatalf("expected only 灰燼仲裁者, got %+v", filtered["pinnacleBosses"])
	}
	if eval, ok := filtered["currentEvaluation"].(BossTierEvaluation); !ok || eval.TierID != "pinnacle_t0_t1" {
		t.Fatalf("expected level 90 eval tier pinnacle_t0_t1, got %+v", filtered["currentEvaluation"])
	}

	// 3. Verify read-only tools attach bossBenchmark without mutating build or hard-gating.
	if toolWritesBuild(ToolBossBenchmarks) || !toolInspectsOnly(ToolBossBenchmarks) {
		t.Fatalf("ToolBossBenchmarks must be read-only inspect")
	}
	readOut, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatalf("ToolReadBuild error: %v", err)
	}
	if _, ok := readOut["bossBenchmark"].(map[string]any); !ok {
		t.Fatalf("expected bossBenchmark on ToolReadBuild, got %+v", readOut["bossBenchmark"])
	}
	auditOut, err := sess.Call(ToolAuditBuild, nil)
	if err != nil {
		t.Fatalf("ToolAuditBuild error: %v", err)
	}
	if _, ok := auditOut["bossBenchmark"].(map[string]any); !ok {
		t.Fatalf("expected bossBenchmark on ToolAuditBuild, got %+v", auditOut["bossBenchmark"])
	}

	// 4. Verify weak calc still produces objective oneShotRisks + offenseRefTw with zero host gating.
	eval := evaluateBuildAgainstBossTier(Snapshot{Level: 99}, LiveCalc{
		Available: true, DPS: 4560, Life: 1600, EnergyShield: 0, Armour: 2000,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 0,
	})
	if len(eval.OneShotRisks) == 0 {
		t.Fatalf("expected oneShotRisks for 1600 life vs Lv.99 pinnacle hits, got %+v", eval)
	}
	if !strings.Contains(eval.OffenseRefTw, "4560") || !strings.Contains(eval.OffenseRefTw, "147,381") {
		t.Fatalf("expected offenseRefTw citing live DPS and verified base life, got %q", eval.OffenseRefTw)
	}
}

func TestEditLevelRestoreAttachesFreshBossBenchmark(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	end := filledMercenarySnap()
	end.Level = 99
	calc99 := LiveCalc{
		Available: true, DPS: 15484, Life: 2908, EnergyShield: 169, EffectiveHP: 10699, Armour: 5136, Evasion: 3608,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 51, HitChance: 96,
		Str: 335, Dex: 95, Int: 31, Speed: 0.35, Spirit: 100,
	}
	sess.setSnap(end)
	h.ReportLiveCalc(h.Generation(), 1, calc99)
	sess.markWrotePage()
	sess.markCalcFresh()
	sess.noteAppliedWindow(end, calc99)
	sess.saveStageSnap(99, end)
	sess.saveStageCalc(99, calc99)

	if _, err := sess.Call(ToolEditLevel, map[string]any{"level": 90}); err != nil {
		t.Fatal(err)
	}
	camp := sess.live()
	calc90 := LiveCalc{
		Available: true, DPS: 7477, Life: 2200, EffectiveHP: 6422, Armour: 1692,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 0,
		Str: 200, Dex: 120, Int: 40, Speed: 0.4,
	}
	h.ReportLiveCalc(h.Generation(), 1, calc90)
	sess.markCalcFresh()
	sess.noteAppliedWindow(camp, calc90)
	sess.saveStageSnap(90, camp)
	sess.saveStageCalc(90, calc90)

	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 99})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) || !asBool(out["restoredStage"]) || !asBool(out["restoredCalcFresh"]) {
		t.Fatalf("restore 99 must be fresh, got restored=%v fresh=%v ok=%v", out["restoredStage"], out["restoredCalcFresh"], out["ok"])
	}
	bb, ok := out["bossBenchmark"].(map[string]any)
	if !ok {
		t.Fatalf("restored Lv.99 must attach fresh bossBenchmark, keys missing; unspent=%v", out["unspentPassives"])
	}
	if asString(bb["tierId"]) != "pinnacle_t4_uber" {
		t.Fatalf("restored Lv.99 bossBenchmark tier = %v, want pinnacle_t4_uber (not the Lv.90 tier)", bb["tierId"])
	}
	if asInt(bb["forLevel"]) != 99 {
		t.Fatalf("bossBenchmark.forLevel = %v, want 99", bb["forLevel"])
	}
	if _, ok := out["spiritSummary"]; !ok {
		t.Fatalf("restored Lv.99 must keep spiritSummary")
	}
	if _, ok := out["unspentPassives"]; !ok {
		t.Fatalf("restored Lv.99 must keep unspentPassives")
	}
	calc, _ := out["calc"].(map[string]any)
	if asFloat(calc["dps"]) < 10000 {
		t.Fatalf("restored calc must be Lv.99, got %#v", calc)
	}
}

func TestEditLevelNewStageDoesNotAttachStaleBossBenchmark(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	end := filledMercenarySnap()
	end.Level = 99
	calc99 := LiveCalc{Available: true, DPS: 15484, Life: 2908, EffectiveHP: 10699, Armour: 5136, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 51}
	sess.setSnap(end)
	h.ReportLiveCalc(h.Generation(), 1, calc99)
	sess.markWrotePage()
	sess.markCalcFresh()
	sess.noteAppliedWindow(end, calc99)
	sess.saveStageSnap(99, end)
	sess.saveStageCalc(99, calc99)

	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 90})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["restoredStage"]) {
		t.Fatalf("first visit to Lv.90 should not restore a saved stage")
	}
	if _, ok := out["bossBenchmark"]; ok {
		t.Fatalf("switching to an unsaved stage must not attach the previous level's bossBenchmark")
	}
}
