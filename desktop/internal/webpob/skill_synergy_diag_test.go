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
