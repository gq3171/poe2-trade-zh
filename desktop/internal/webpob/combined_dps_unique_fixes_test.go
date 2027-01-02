package webpob

import (
	"strings"
	"testing"
)

func TestAlternateSkillPartSurfacesSecondaryParts(t *testing.T) {
	cluster := LookupGem("Cluster Grenade")
	if cluster == nil {
		t.Fatal("Cluster Grenade missing from gem catalog")
	}
	if len(cluster.Parts) < 2 {
		t.Fatalf("expected Cluster Grenade to have >=2 parts, got %d", len(cluster.Parts))
	}

	snap := Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		Ascendancy:     "Gemling Legionnaire",
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{
				Label: "Main",
				Gems: []Gem{
					{NameSpec: cluster.En, SkillID: cluster.ID, Level: 20, Quality: 20, SkillPart: 1},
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
		Available:    true,
		DPS:          3809,
		AverageHit:   11000,
		Speed:        0.35,
		Life:         3255,
		EffectiveHP:  20697,
		FireRes:      75,
		ColdRes:      75,
		LightningRes: 75,
		ChaosRes:     75,
	}

	warns := endgameSynergyHeadroomWarnings(snap, calc)
	if !calcWarningHas(warns, "alternateSkillPartAvailable") {
		t.Fatalf("expected alternateSkillPartAvailable on Cluster Grenade Part 1, got %#v", warns)
	}
	var detail string
	for _, w := range warns {
		if asString(w["reason"]) == "alternateSkillPartAvailable" {
			detail = asString(w["detailTw"])
		}
	}
	if !strings.Contains(detail, "Mini Grenades") {
		t.Errorf("expected alternateSkillPartAvailable to mention Mini Grenades, got: %s", detail)
	}

	snap.Skills[0].Gems[0].SkillPart = 2
	warns2 := endgameSynergyHeadroomWarnings(snap, calc)
	if calcWarningHas(warns2, "alternateSkillPartAvailable") {
		t.Errorf("expected SkillPart=2 to clear alternateSkillPartAvailable, got %#v", warns2)
	}
}

func TestBrowseCatalogUniquesMultiWordAndFilters(t *testing.T) {
	sess := &MCPSession{}

	// 1. Multi-word exploratory query that previously returned "not found"
	res1 := sess.toolReadDescription(map[string]any{
		"kind":  "item",
		"query": "crossbow unique physical damage",
	})
	if !asBool(res1["ok"]) {
		t.Fatalf("expected ok=true for multi-word crossbow unique query, got %#v", res1)
	}
	matches1, _ := res1["matches"].([]map[string]any)
	if len(matches1) == 0 {
		t.Fatalf("expected crossbow unique matches, got 0: %#v", res1)
	}

	// 2. kind=unique with slot filter and empty query
	res2 := sess.toolReadDescription(map[string]any{
		"kind": "unique",
		"slot": "Crossbow",
	})
	if !asBool(res2["ok"]) {
		t.Fatalf("expected ok=true for kind=unique slot=Crossbow, got %#v", res2)
	}
	matches2, _ := res2["matches"].([]map[string]any)
	if len(matches2) == 0 {
		t.Fatalf("expected crossbow uniques for slot=Crossbow, got %#v", res2)
	}
	for _, m := range matches2 {
		if !strings.Contains(strings.ToLower(asString(m["base"])+" "+asString(m["slot"])), "crossbow") {
			t.Errorf("slot=Crossbow returned non-crossbow unique: %#v", m)
		}
	}

	// 3. kind=unique with grantedSkill=true
	res3 := sess.toolReadDescription(map[string]any{
		"kind":         "unique",
		"grantedSkill": true,
		"limit":        8,
	})
	matches3, _ := res3["matches"].([]map[string]any)
	if len(matches3) == 0 {
		t.Fatalf("expected uniques with grantedSkill=true, got %#v", res3)
	}
	for _, m := range matches3 {
		if strings.TrimSpace(asString(m["grantedSkill"])) == "" {
			t.Errorf("grantedSkill=true returned item without grantedSkill: %#v", m)
		}
	}

	// 4. Bilingual query (Traditional Chinese tokens)
	res4 := sess.toolReadDescription(map[string]any{
		"kind":  "unique",
		"query": "十字弓 火焰",
	})
	matches4, _ := res4["matches"].([]map[string]any)
	if len(matches4) == 0 {
		t.Fatalf("expected bilingual 十字弓 火焰 unique matches, got %#v", res4)
	}

	// 5. uniquesUnexplored points to kind=unique and contains no hardcoded unique names
	snap := Snapshot{
		Level:     99,
		ClassName: "Mercenary",
		Skills: []SkillGroup{{
			Gems: []Gem{{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20}},
		}},
		Items: []Item{{
			Slot:  "Weapon 1",
			Lines: []string{"Rarity: RARE", "鍛造十字弓", "Siege Crossbow"},
		}},
	}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 20000, Life: 3000})
	var unexpDetail string
	for _, w := range warns {
		if asString(w["reason"]) == "uniquesUnexplored" {
			unexpDetail = asString(w["detailTw"])
		}
	}
	if !strings.Contains(unexpDetail, `kind: "unique"`) {
		t.Errorf("expected uniquesUnexplored to point to kind=unique, got: %s", unexpDetail)
	}
}

func TestSameSkillAilmentBlockVsDependentConflict(t *testing.T) {
	immolate := LookupGem("Immolate")
	wildfire := LookupGem("Wildfire")
	elemFocus := LookupGem("Elemental Focus")
	ignite1 := LookupGem("Ignite I")
	electrocute := LookupGem("Electrocute")
	bleed4 := LookupGem("Bleed IV")
	freezefork := LookupGem("Freezefork")
	explosiveShot := LookupGem("Explosive Shot")

	for name, g := range map[string]*GemInfo{
		"Immolate":        immolate,
		"Wildfire":        wildfire,
		"Elemental Focus": elemFocus,
		"Ignite I":        ignite1,
		"Electrocute":     electrocute,
		"Bleed IV":        bleed4,
		"Freezefork":      freezefork,
		"Explosive Shot":  explosiveShot,
	} {
		if g == nil {
			t.Fatalf("missing gem %s in catalog", name)
		}
	}

	if !factsOf(immolate).Cannot[tokIgnite] {
		t.Errorf("expected Immolate to set Cannot[tokIgnite]")
	}
	ef := factsOf(elemFocus)
	if !ef.Cannot[tokIgnite] || !ef.Cannot[tokFreeze] || !ef.Cannot[tokShock] {
		t.Errorf("expected Elemental Focus to block Ignite/Freeze/Shock, got %#v", ef.Cannot)
	}
	if !factsOf(electrocute).Cannot[tokShock] {
		t.Errorf("expected Electrocute to set Cannot[tokShock]")
	}
	if !factsOf(bleed4).Cannot[tokBleed] {
		t.Errorf("expected Bleed IV to set Cannot[tokBleed]")
	}
	if !factsOf(freezefork).Cannot[tokFreeze] {
		t.Errorf("expected Freezefork to set Cannot[tokFreeze]")
	}

	// Exact case from 54607e9: Explosive Shot + Immolate + Wildfire
	snap := Snapshot{
		Level: 99,
		Skills: []SkillGroup{
			{
				Label: "Detonator",
				Gems: []Gem{
					{NameSpec: explosiveShot.En, SkillID: explosiveShot.ID, Level: 20},
					{NameSpec: immolate.En, SkillID: immolate.ID, Level: 1},
					{NameSpec: wildfire.En, SkillID: wildfire.ID, Level: 1},
				},
			},
		},
	}
	warns := supportDamageConflictWarnings(snap)
	if !calcWarningHas(warns, "ailmentSupportConflict") {
		t.Fatalf("expected ailmentSupportConflict for Immolate + Wildfire on Explosive Shot, got %#v", warns)
	}

	// Removing Immolate clears the conflict
	snap.Skills[0].Gems = []Gem{
		{NameSpec: explosiveShot.En, SkillID: explosiveShot.ID, Level: 20},
		{NameSpec: wildfire.En, SkillID: wildfire.ID, Level: 1},
	}
	if calcWarningHas(supportDamageConflictWarnings(snap), "ailmentSupportConflict") {
		t.Errorf("expected conflict to clear after removing Immolate")
	}

	// Elemental Focus + Ignite I also triggers ailmentSupportConflict
	snap2 := Snapshot{
		Level: 99,
		Skills: []SkillGroup{
			{
				Label: "Main",
				Gems: []Gem{
					{NameSpec: explosiveShot.En, SkillID: explosiveShot.ID, Level: 20},
					{NameSpec: elemFocus.En, SkillID: elemFocus.ID, Level: 1},
					{NameSpec: ignite1.En, SkillID: ignite1.ID, Level: 1},
				},
			},
		},
	}
	if !calcWarningHas(supportDamageConflictWarnings(snap2), "ailmentSupportConflict") {
		t.Fatalf("expected ailmentSupportConflict for Elemental Focus + Ignite I")
	}
}

func TestLowLevelSupportTierAndProgressionRealism(t *testing.T) {
	firePen2 := LookupGem("Fire Penetration II")   // Tier 5 -> Lv.58
	cdRec2 := LookupGem("Cooldown Recovery II")    // Tier 4 -> Lv.46
	immolate := LookupGem("Immolate")              // Tier 3 -> Lv.31
	elemArm2 := LookupGem("Elemental Armament II") // Tier 2 -> Lv.16
	ambush := LookupGem("Ambush")                  // Tier 1 -> Lv.1

	for name, g := range map[string]*GemInfo{
		"Fire Penetration II":   firePen2,
		"Cooldown Recovery II":  cdRec2,
		"Immolate":              immolate,
		"Elemental Armament II": elemArm2,
		"Ambush":                ambush,
	} {
		if g == nil {
			t.Fatalf("missing support %s", name)
		}
	}

	if skillGemUnlockTooHigh(ambush, 1) {
		t.Errorf("Tier 1 support Ambush should be usable at Lv.1")
	}
	if !skillGemUnlockTooHigh(elemArm2, 1) || !skillGemUnlockTooHigh(elemArm2, 12) || skillGemUnlockTooHigh(elemArm2, 16) {
		t.Errorf("Tier 2 support Elemental Armament II unlock mismatch (tier=%d, req=%d)", elemArm2.Tier, gemRequiredLevelForCharacter(elemArm2))
	}
	if !skillGemUnlockTooHigh(immolate, 30) || skillGemUnlockTooHigh(immolate, 31) {
		t.Errorf("Tier 3 support Immolate unlock mismatch (tier=%d, req=%d)", immolate.Tier, gemRequiredLevelForCharacter(immolate))
	}
	if !skillGemUnlockTooHigh(cdRec2, 30) || skillGemUnlockTooHigh(cdRec2, 46) {
		t.Errorf("Tier 4 support Cooldown Recovery II unlock mismatch (tier=%d, req=%d)", cdRec2.Tier, gemRequiredLevelForCharacter(cdRec2))
	}
	if !skillGemUnlockTooHigh(firePen2, 45) || skillGemUnlockTooHigh(firePen2, 58) {
		t.Errorf("Tier 5 support Fire Penetration II unlock mismatch (tier=%d, req=%d)", firePen2.Tier, gemRequiredLevelForCharacter(firePen2))
	}

	// Low-level progression warning for Lv.1 with 4 supports and Q20
	snapLv1Bad := Snapshot{
		Level: 1,
		Skills: []SkillGroup{
			{
				Label: "Main",
				Gems: []Gem{
					{NameSpec: "Explosive Shot", Level: 1, Quality: 20},
					{NameSpec: ambush.En, SkillID: ambush.ID, Level: 1, Quality: 20},
					{NameSpec: "Ignite I", Level: 1, Quality: 0},
					{NameSpec: "Blindside", Level: 1, Quality: 0},
				},
			},
		},
	}
	warnsBad := lowLevelGemProgressionWarnings(snapLv1Bad)
	if !calcWarningHas(warnsBad, "lowLevelProgression") {
		t.Fatalf("expected lowLevelProgression warning at Lv.1 with 3 supports and Q20, got %#v", warnsBad)
	}

	// Realistic Lv.1 with 2 supports and Q0 -> no warning
	snapLv1Good := Snapshot{
		Level: 1,
		Skills: []SkillGroup{
			{
				Label: "Main",
				Gems: []Gem{
					{NameSpec: "Explosive Shot", Level: 1, Quality: 0},
					{NameSpec: ambush.En, SkillID: ambush.ID, Level: 1, Quality: 0},
					{NameSpec: "Ignite I", Level: 1, Quality: 0},
				},
			},
		},
	}
	if warnsGood := lowLevelGemProgressionWarnings(snapLv1Good); len(warnsGood) != 0 {
		t.Errorf("expected no lowLevelProgression warning for realistic Lv.1 setup, got %#v", warnsGood)
	}

	// equippedSupportEffects reports exact gem quality
	rows := equippedSupportEffects(snapLv1Bad)
	if len(rows) < 2 {
		t.Fatalf("expected >=2 support rows, got %#v", rows)
	}
	if asInt(rows[0]["quality"]) != 20 || asInt(rows[1]["quality"]) != 0 {
		t.Errorf("expected quality 20 and 0 in equippedSupportEffects, got %#v", rows)
	}
}
