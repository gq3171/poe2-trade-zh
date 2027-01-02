package webpob

import (
	"strings"
	"testing"
)

func TestSupportDamageConflictWarningsDetectsBrutalityElementalConflict(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gem catalog: %v", err)
	}
	snap := Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{
				Gems: []Gem{
					{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20, Quality: 20},
					{NameSpec: "Brutality III", SkillID: "poe2_brutalitysupportthree", Level: 20},
					{NameSpec: "Cold Penetration", SkillID: "SupportColdPenetrationPlayer", Level: 20},
					{NameSpec: "Pierce II", SkillID: "poe2_piercesupporttwo", Level: 20},
				},
			},
			{
				Gems: []Gem{
					{NameSpec: "Herald of Ice", SkillID: "HeraldOfIcePlayer", Level: 20, Quality: 20},
				},
			},
		},
		Items: []Item{
			{
				Slot: "Weapon 1",
				Lines: []string{
					"Rarity: RARE",
					"鍛造圍城十字弓",
					"Siege Crossbow",
					"Adds 48 to 82 Physical Damage",
					"174.5% increased Physical Damage",
					"Hits with this Weapon Penetrate 20% Cold Resistance",
				},
			},
			{
				Slot: "Gloves",
				Lines: []string{
					"Rarity: RARE",
					"鍛造黑鋼護手",
					"Blacksteel Gauntlets",
					"Adds 22.5 to 34.5 Cold Damage to Attacks",
				},
			},
		},
	}

	warns := supportDamageConflictWarnings(snap)
	if !calcWarningHas(warns, "damageTypeConflict") {
		t.Fatalf("expected damageTypeConflict warning for Brutality III + Cold Penetration/Ele gear/Herald of Ice, got %#v", warns)
	}
	if !calcWarningHas(warns, "redundantSupport") {
		t.Fatalf("expected redundantSupport warning for Pierce II on inherent-pierce Fragmentation Rounds, got %#v", warns)
	}
	var conflictDetail string
	for _, w := range warns {
		if asString(w["reason"]) == "damageTypeConflict" {
			conflictDetail = asString(w["detailTw"])
		}
	}
	for _, want := range []string{"野性殘暴 III", "冰冷穿透", "冰霜之捷", "攻城十字弓"} {
		if !strings.Contains(conflictDetail, want) {
			t.Errorf("damageTypeConflict detail missing %q: %s", want, conflictDetail)
		}
	}
}

func TestSupportDamageConflictWarningsCleanPhysicalSetupNoFalsePositive(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gem catalog: %v", err)
	}
	snap := Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{
				Gems: []Gem{
					{NameSpec: "High Velocity Rounds", SkillID: "poe2_highvelocityrounds", Level: 20, Quality: 20},
					{NameSpec: "Brutality III", SkillID: "poe2_brutalitysupportthree", Level: 20},
				},
			},
		},
		Items: []Item{
			{
				Slot: "Weapon 1",
				Lines: []string{
					"Rarity: RARE",
					"鍛造圍城十字弓",
					"Siege Crossbow",
					"Adds 48 to 82 Physical Damage",
					"174.5% increased Physical Damage",
					"+5 to Level of all Projectile Skills",
				},
			},
		},
	}
	warns := supportDamageConflictWarnings(snap)
	if calcWarningHas(warns, "damageTypeConflict") {
		t.Fatalf("pure physical setup must not trigger damageTypeConflict: %#v", warns)
	}
}

func TestEndgameSynergyHeadroomWarningsReportsSkillLevelOffenseAndBossRisks(t *testing.T) {
	snap := Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{
				Gems: []Gem{
					{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20, Quality: 20},
				},
			},
		},
		Items: []Item{
			{
				Slot: "Weapon 1",
				Lines: []string{
					"Rarity: RARE",
					"鍛造圍城十字弓",
					"Siege Crossbow",
					"Adds 48 to 82 Physical Damage",
					"174.5% increased Physical Damage",
				},
			},
		},
	}
	calc := LiveCalc{
		Available:           true,
		DPS:                 700.8,
		AverageHit:          565.7,
		Speed:               1.24,
		Projectiles:         12,
		Life:                2544,
		EnergyShield:        228,
		Armour:              11872,
		Evasion:             10923,
		FireRes:             75,
		ColdRes:             75,
		LightningRes:        75,
		ChaosRes:            74,
		ResOverCapKnown:     true,
		FireResOverCap:      98,
		ColdResOverCap:      161,
		LightningResOverCap: 105,
	}

	warns := endgameSynergyHeadroomWarnings(snap, calc)
	for _, reason := range []string{"skillLevelGearHeadroom", "endgameOffenseWeak", "bossOneShotRisk"} {
		if !calcWarningHas(warns, reason) {
			t.Errorf("expected %s warning for weak Lv.99 build, got %#v", reason, warns)
		}
	}
	var bossDetail string
	for _, w := range warns {
		if asString(w["reason"]) == "bossOneShotRisk" {
			bossDetail = asString(w["detailTw"])
		}
	}
	if !strings.Contains(bossDetail, "元素抗嚴重超額") {
		t.Errorf("bossOneShotRisk should link severe elemental resist overcap when >110%%: %s", bossDetail)
	}

	// Verify attachBossBenchmark also appends concise lethal-risk line to hint.
	out := map[string]any{"hint": "這次 apply 已帶目前視窗 calc。"}
	attachBossBenchmark(out, snap, calc)
	if !strings.Contains(asString(out["hint"]), "頭目單擊致命風險") {
		t.Errorf("attachBossBenchmark should surface one-shot risk count in hint, got: %s", asString(out["hint"]))
	}

	// Verify +skill level gear suppresses skillLevelGearHeadroom.
	snap.Items[0].Lines = append(snap.Items[0].Lines, "+5 to Level of all Projectile Skills")
	warns2 := endgameSynergyHeadroomWarnings(snap, calc)
	if calcWarningHas(warns2, "skillLevelGearHeadroom") {
		t.Errorf("expected +5 Projectile Skills to clear skillLevelGearHeadroom: %#v", warns2)
	}
}

func TestPromptTeachesCombinedSkillSynergyWithoutAnchoring(t *testing.T) {
	for _, want := range []string{
		"綜合技能傷害與搭配原則",
		"+技能等級",
		"互不衝突的真實增傷輔助",
		"2–3 個不同的候選主動技能",
		"不要直接貼一整段未翻譯的英文詞綴原文",
	} {
		if !strings.Contains(modelSystemPrompt, want) {
			t.Errorf("modelSystemPrompt missing %q", want)
		}
	}
}

func TestGemCatalogPreservesMultiPartSkillMetadata(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gem catalog: %v", err)
	}
	frag := LookupGem("Fragmentation Rounds")
	if frag == nil {
		t.Fatalf("expected Fragmentation Rounds in catalog")
	}
	if len(frag.Parts) < 2 {
		t.Fatalf("expected Fragmentation Rounds to have >=2 parts, got %d", len(frag.Parts))
	}
	if frag.Parts[0].Index != 1 || frag.Parts[0].Name != "Projectile" || frag.Parts[0].AttackMultiplier <= 0 {
		t.Errorf("unexpected part 1: %+v", frag.Parts[0])
	}
	if frag.Parts[1].Index != 2 || frag.Parts[1].Name != "Vs Frozen" || frag.Parts[1].AttackMultiplier < 1000 {
		t.Errorf("unexpected part 2: %+v", frag.Parts[1])
	}

	// Verify decorateSkillDescription exposes skillParts and skillPartsNote.
	descOut := map[string]any{}
	decorateSkillDescription(descOut, frag, 0, 6)
	parts, ok := descOut["skillParts"].([]map[string]any)
	if !ok || len(parts) < 2 {
		t.Fatalf("decorateSkillDescription missing skillParts: %#v", descOut["skillParts"])
	}
	if !strings.Contains(asString(descOut["skillPartsNote"]), "skillPart") {
		t.Errorf("expected skillPartsNote to mention skillPart, got: %v", descOut["skillPartsNote"])
	}

	// Cross-class check: Boneshatter (melee) also has multiple parts.
	bone := LookupGem("Boneshatter")
	if bone == nil || len(bone.Parts) < 2 {
		t.Errorf("expected Boneshatter to also preserve >=2 parts, got %+v", bone)
	}
}

func TestAlternateSkillPartDiagnosticAndEndgameSkillTracking(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gem catalog: %v", err)
	}
	snap := Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{
				Gems: []Gem{
					{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20, Quality: 20},
				},
			},
		},
		Items: []Item{
			{
				Slot: "Weapon 1",
				Lines: []string{
					"Rarity: RARE",
					"鍛造圍城十字弓",
					"Siege Crossbow",
					"+5 to Level of all Projectile Skills",
				},
			},
		},
	}
	calc := LiveCalc{
		Available:  true,
		DPS:        922,
		AverageHit: 1263,
		Speed:      0.73,
		Life:       3668,
		EffectiveHP: 22563,
		FireRes:    75,
		ColdRes:    75,
		LightningRes: 75,
		ChaosRes:   75,
	}

	warns := endgameSynergyHeadroomWarnings(snap, calc)
	if !calcWarningHas(warns, "alternateSkillPartAvailable") {
		t.Fatalf("expected alternateSkillPartAvailable on default Part 1, got %#v", warns)
	}
	if !calcWarningHas(warns, "endgameOffenseWeak") {
		t.Fatalf("expected endgameOffenseWeak at 922 DPS, got %#v", warns)
	}
	for _, w := range warns {
		if asString(w["reason"]) == "endgameOffenseWeak" {
			detail := asString(w["detailTw"])
			if !strings.Contains(detail, "webpob_edit_skill") {
				t.Errorf("endgameOffenseWeak should point to webpob_edit_skill, got: %s", detail)
			}
			if strings.Contains(detail, "webpob_edit_active") {
				t.Errorf("endgameOffenseWeak must NOT tell agent to use webpob_edit_active for main skill swap: %s", detail)
			}
		}
	}

	// Switching to SkillPart=2 clears alternateSkillPartAvailable.
	snap.Skills[0].Gems[0].SkillPart = 2
	warnsPart2 := endgameSynergyHeadroomWarnings(snap, calc)
	if calcWarningHas(warnsPart2, "alternateSkillPartAvailable") {
		t.Errorf("expected SkillPart=2 to clear alternateSkillPartAvailable, got %#v", warnsPart2)
	}

	// Session tracking of distinct endgame main active skills.
	sess := &MCPSession{snap: snap}
	sess.noteTestedEndgameSkill(snap, calc)
	tested1 := sess.testedEndgameSkillsPayload()
	if len(tested1) != 1 || asString(tested1[0]["skillTw"]) != "分裂彈藥" {
		t.Fatalf("unexpected tested1: %#v", tested1)
	}
	out1 := map[string]any{"calcWarnings": warns}
	annotateTestedEndgameSkills(out1, tested1)
	for _, w := range warningMaps(out1["calcWarnings"]) {
		if asString(w["reason"]) == "endgameOffenseWeak" && !strings.Contains(asString(w["detailTw"]), "僅實算過 1 顆主技能") {
			t.Errorf("expected 1-skill factual reminder on endgameOffenseWeak, got: %s", asString(w["detailTw"]))
		}
	}

	// Add a 2nd tested endgame skill with higher DPS -> sorted descending and annotated as 2 skills.
	snap2 := cloneSnap(snap)
	snap2.Skills[0].Gems[0] = Gem{NameSpec: "Galvanic Shards", SkillID: "GalvanicShardsAmmoPlayer", Level: 20, Quality: 20}
	calc2 := calc
	calc2.DPS = 18500
	sess.noteTestedEndgameSkill(snap2, calc2)
	tested2 := sess.testedEndgameSkillsPayload()
	if len(tested2) != 2 {
		t.Fatalf("expected 2 tested endgame skills, got %#v", tested2)
	}
	if asFloat(tested2[0]["bestDps"]) != 18500 {
		t.Errorf("expected highest-DPS skill first, got %#v", tested2)
	}

	// toolEditGem rejects out-of-range skillPart and accepts valid skillPart=2.
	sess.snap = cloneSnap(snap)
	sess.snap.Skills[0].Gems[0].SkillPart = 0
	bad := sess.toolEditGem(map[string]any{"skill": "分裂彈藥", "skillPart": 9})
	if asBool(bad["ok"]) || asString(bad["reason"]) != "invalidSkillPart" {
		t.Errorf("expected invalidSkillPart error for skillPart=9, got %#v", bad)
	}
	good := sess.toolEditGem(map[string]any{"skill": "分裂彈藥", "skillPart": 2})
	if !asBool(good["ok"]) || asInt(good["skillPart"]) != 2 {
		t.Errorf("expected skillPart=2 success, got %#v", good)
	}
}
