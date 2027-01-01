package webpob

import (
	"strings"
	"testing"
)

func TestParseAilmentContributionFireToShockExcludesLightning(t *testing.T) {
	blob := strings.Join([]string{
		"Fire Damage from Hits Contributes to Shock Chance instead of Flammability and Ignite Magnitudes",
		"Lightning Damage from Hits Contributes to Freeze Buildup instead of Shock Chance",
	}, "\n")
	c := parseAilmentContribution(blob)
	rule := c[tokShock]
	if !rule.include[dmgFire] {
		t.Fatalf("fire should contribute to shock, got %#v", rule)
	}
	if !rule.exclude[dmgLightning] || rule.include[dmgLightning] {
		t.Fatalf("lightning should be excluded from shock, got include=%v exclude=%v", rule.include, rule.exclude)
	}
}

func TestHeraldOfThunderFactsNeedShockAndCannotShock(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	g := LookupGem("HeraldOfThunderPlayer")
	if g == nil {
		g = LookupGem("閃電之捷")
	}
	if g == nil {
		t.Fatal("missing Herald of Thunder")
	}
	f := factsOf(g)
	if _, ok := f.Require[tokShock]; !ok {
		t.Fatalf("閃電之捷 text must require shock, types=%v require=%v desc=%q stats=%v", f.Types, f.Require, g.Desc, g.StatLines)
	}
	if !f.Cannot[tokShock] {
		t.Fatalf("bolts cannot shock must be harvested from gem flags, stats=%v", g.StatLines)
	}
}

func heraldThunderSnap(weaponLines []string, extraSkills []SkillGroup, nodes []int) Snapshot {
	skills := []SkillGroup{
		{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20}}},
		{Gems: []Gem{{SkillID: "HeraldOfThunderPlayer", NameSpec: "Herald of Thunder", Level: 20}}},
	}
	skills = append(skills, extraSkills...)
	if weaponLines == nil {
		weaponLines = assembleItemLines("RARE", "鍛造十字弓", "Siege Crossbow", []string{
			"Adds 40 to 68 Physical Damage",
			"174% increased Physical Damage",
		})
	}
	return Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Nodes:      nodes,
		Skills:     skills,
		Items: []Item{
			{Slot: "Weapon 1", Lines: weaponLines},
		},
	}
}

func TestHeraldOfThunderWithoutShockSourceIsDiagnostic(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := heraldThunderSnap(nil, nil, nil)
	warns := skillGearSynergyWarnings(snap)
	if !calcWarningHas(warns, "heraldOfThunderNoShock") {
		t.Fatalf("fire grenade + 閃電之捷 with no shock source must diagnose heraldOfThunderNoShock, got %#v", warns)
	}
	blob := formatWarns(warns)
	if !strings.Contains(blob, "感電") {
		t.Fatalf("must name Shock as the condition, got %s", blob)
	}
	if strings.Contains(blob, "必須寫入閃電傷害") || strings.Contains(blob, "must have lightning") {
		t.Fatalf("must not hard-require lightning on gear, got %s", blob)
	}
	calc := LiveCalc{Available: true, DPS: 8000, Life: 3200, Speed: 1.2, HitChance: 95, Spirit: 100, UnreservedSpirit: 0}
	full := calcWarnings(snap, calc)
	if !calcWarningHas(full, "heraldOfThunderNoShock") {
		t.Fatalf("calcWarnings must surface heraldOfThunderNoShock, got %#v", full)
	}
}

func TestLightningHitSatisfiesShockWithoutHardcodingHerald(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	weapon := assembleItemLines("RARE", "鍛造十字弓", "Siege Crossbow", []string{
		"Adds 40 to 68 Physical Damage",
		"Adds 8 to 240 Lightning Damage",
	})
	snap := heraldThunderSnap(weapon, nil, nil)
	if calcWarningHas(skillGearSynergyWarnings(snap), "heraldOfThunderNoShock") || calcWarningHas(skillGearSynergyWarnings(snap), "missingSkillCondition") {
		t.Fatalf("added lightning hits are the default shock source, got %#v", skillGearSynergyWarnings(snap))
	}
}

func TestAllDamageContributesToShockException(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureTreeIndex()
	snap := heraldThunderSnap(nil, nil, []int{39640}) // Shaper of Storms
	if calcWarningHas(skillGearSynergyWarnings(snap), "heraldOfThunderNoShock") || calcWarningHas(skillGearSynergyWarnings(snap), "missingSkillCondition") {
		t.Fatalf("all-damage-to-shock notable must count as a shock source for a fire attack, got %#v", skillGearSynergyWarnings(snap))
	}
}

func TestFireContributesToShockInsteadOfLightning(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	helm := assembleItemLines("UNIQUE", "The Three Dragons", "Solid Mask", []string{
		"Fire Damage from Hits Contributes to Shock Chance instead of Flammability and Ignite Magnitudes",
		"Lightning Damage from Hits Contributes to Freeze Buildup instead of Shock Chance",
	})
	fireSnap := heraldThunderSnap(nil, nil, nil)
	fireSnap.Items = append(fireSnap.Items, Item{Slot: "Helmet", Lines: helm})
	if calcWarningHas(skillGearSynergyWarnings(fireSnap), "heraldOfThunderNoShock") || calcWarningHas(skillGearSynergyWarnings(fireSnap), "missingSkillCondition") {
		t.Fatalf("fire-to-shock exception plus fire grenade must provide shock, got %#v", skillGearSynergyWarnings(fireSnap))
	}

	lightningOnly := Snapshot{
		ClassName: "Mercenary",
		Level:     99,
		Skills: []SkillGroup{
			{Gems: []Gem{{SkillID: "ArmourPiercingBoltsAmmoPlayer", NameSpec: "Armour Piercing Rounds", Level: 20}}},
			{Gems: []Gem{{SkillID: "HeraldOfThunderPlayer", NameSpec: "Herald of Thunder", Level: 20}}},
		},
		Items: []Item{
			{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "鍛造十字弓", "Siege Crossbow", []string{
				"Adds 8 to 240 Lightning Damage",
			})},
			{Slot: "Helmet", Lines: helm},
		},
	}
	warns := skillGearSynergyWarnings(lightningOnly)
	if !calcWarningHas(warns, "heraldOfThunderNoShock") {
		t.Fatalf("lightning redirected away from shock must still be missing shock, got %#v", warns)
	}
}

func TestSparkProvidesShockButHeraldStillNeedsNonHeraldAttack(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     99,
		Skills: []SkillGroup{
			{Gems: []Gem{{SkillID: "SparkPlayer", NameSpec: "Spark", Level: 20}}},
			{Gems: []Gem{{SkillID: "HeraldOfThunderPlayer", NameSpec: "Herald of Thunder", Level: 20}}},
		},
	}
	warns := skillGearSynergyWarnings(snap)
	blob := formatWarns(warns)
	if !strings.Contains(blob, "非捷攻擊") && !strings.Contains(blob, "攻擊") {
		t.Fatalf("Spark shocks but cannot be the non-Herald attack kill, got %s", blob)
	}
}

func TestHeraldOfBloodFactsNeedBleed(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	g := LookupGem("HeraldOfBloodPlayer")
	if g == nil {
		g = LookupGem("鮮血之捷")
	}
	if g == nil {
		t.Fatal("missing Herald of Blood")
	}
	f := factsOf(g)
	if _, ok := f.Require[tokBleed]; !ok {
		t.Fatalf("鮮血之捷 text must require blood loss, types=%v require=%v desc=%q", f.Types, f.Require, g.Desc)
	}
}

func TestHeraldOfBloodWithoutBleedSourceIsDiagnostic(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Skills: []SkillGroup{
			{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20}}},
			{Gems: []Gem{{SkillID: "HeraldOfBloodPlayer", NameSpec: "Herald of Blood", Level: 20}}},
		},
		Items: []Item{
			{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "鍛造十字弓", "Siege Crossbow", []string{
				"Adds 40 to 68 Physical Damage",
				"174% increased Physical Damage",
			})},
		},
	}
	warns := skillGearSynergyWarnings(snap)
	if !calcWarningHas(warns, "heraldOfBloodNoBleed") {
		t.Fatalf("fire grenade + 鮮血之捷 with no bleed source must diagnose heraldOfBloodNoBleed, got %#v", warns)
	}
	blob := formatWarns(warns)
	if !strings.Contains(blob, "失血") {
		t.Fatalf("must name Blood Loss / 失血 as the condition, got %s", blob)
	}
	full := calcWarnings(snap, LiveCalc{Available: true, DPS: 8000, Life: 3200, Speed: 1.2, HitChance: 95, Spirit: 100, UnreservedSpirit: 0})
	if !calcWarningHas(full, "heraldOfBloodNoBleed") {
		t.Fatalf("calcWarnings must surface heraldOfBloodNoBleed, got %#v", full)
	}
	for _, p := range stageSetupProblems(snap) {
		if strings.Contains(p, "heraldOfBloodNoBleed") {
			t.Fatalf("bleed-source diagnostic must not be a compliance gate, got %v", stageSetupProblems(snap))
		}
	}
}

func TestHeraldOfPlagueFactsNeedPoison(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	g := LookupGem("HeraldOfPlaguePlayer")
	if g == nil {
		g = LookupGem("瘟疫之捷")
	}
	if g == nil {
		t.Fatal("missing Herald of Plague")
	}
	f := factsOf(g)
	if _, ok := f.Require[tokPoison]; !ok {
		t.Fatalf("瘟疫之捷 text must require poison, types=%v require=%v desc=%q", f.Types, f.Require, g.DescZhTw)
	}
}

func TestHeraldOfChayulaDoesNotRequirePoison(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	g := LookupGem("HeraldOfChayulaPlayer")
	if g == nil {
		g = LookupGem("夏烏拉之捷")
	}
	if g == nil {
		t.Fatal("missing Herald of Chayula")
	}
	f := factsOf(g)
	if _, ok := f.Require[tokPoison]; ok {
		t.Fatalf("夏烏拉之捷 catalog is Decay, not Poison; must not invent a poison require, require=%v desc=%q", f.Require, g.DescZhTw)
	}
}

func fireOnlyGrenadeSnap(heraldID, heraldName string, extraItems []Item) Snapshot {
	items := []Item{{
		Slot: "Weapon 1",
		Lines: assembleItemLines("RARE", "鍛造十字弓", "Siege Crossbow", []string{
			"Adds 40 to 68 Fire Damage",
			"174% increased Fire Damage",
		}),
	}}
	items = append(items, extraItems...)
	return Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Skills: []SkillGroup{
			{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20}}},
			{Gems: []Gem{{SkillID: heraldID, NameSpec: heraldName, Level: 20}}},
		},
		Items: items,
	}
}

func TestHeraldOfPlagueWithoutPoisonSourceIsDiagnostic(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := fireOnlyGrenadeSnap("HeraldOfPlaguePlayer", "Herald of Plague", nil)
	warns := skillGearSynergyWarnings(snap)
	if !calcWarningHas(warns, "heraldOfPlagueNoPoison") {
		t.Fatalf("fire grenade + 瘟疫之捷 with no poison source must diagnose heraldOfPlagueNoPoison, got %#v", warns)
	}
	blob := formatWarns(warns)
	if !strings.Contains(blob, "中毒") {
		t.Fatalf("must name Poison / 中毒 as the condition, got %s", blob)
	}
	if strings.Contains(blob, "必須寫入混沌傷害") || strings.Contains(blob, "must have chaos") {
		t.Fatalf("must not hard-require chaos on gear, got %s", blob)
	}
	full := calcWarnings(snap, LiveCalc{Available: true, DPS: 8000, Life: 3200, Speed: 1.2, HitChance: 95, Spirit: 100, UnreservedSpirit: 0})
	if !calcWarningHas(full, "heraldOfPlagueNoPoison") {
		t.Fatalf("calcWarnings must surface heraldOfPlagueNoPoison, got %#v", full)
	}
	for _, p := range stageSetupProblems(snap) {
		if strings.Contains(p, "heraldOfPlagueNoPoison") {
			t.Fatalf("poison-source diagnostic must not be a compliance gate, got %v", stageSetupProblems(snap))
		}
	}
}

func TestPhysicalHitSatisfiesHeraldOfPlague(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     99,
		Skills: []SkillGroup{
			{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20}}},
			{Gems: []Gem{{SkillID: "HeraldOfPlaguePlayer", NameSpec: "Herald of Plague", Level: 20}}},
		},
		Items: []Item{
			{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "鍛造十字弓", "Siege Crossbow", []string{
				"Adds 40 to 68 Physical Damage",
				"174% increased Physical Damage",
			})},
		},
	}
	if calcWarningHas(skillGearSynergyWarnings(snap), "heraldOfPlagueNoPoison") || calcWarningHas(skillGearSynergyWarnings(snap), "missingSkillCondition") {
		t.Fatalf("physical hits are the default poison source, got %#v", skillGearSynergyWarnings(snap))
	}
}

func TestPoisonChanceSatisfiesHeraldOfPlague(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := fireOnlyGrenadeSnap("HeraldOfPlaguePlayer", "Herald of Plague", []Item{
		{Slot: "Gloves", Lines: assembleItemLines("RARE", "手套", "Blacksteel Gauntlets", []string{
			"25% chance to Poison on Hit",
		})},
	})
	if calcWarningHas(skillGearSynergyWarnings(snap), "heraldOfPlagueNoPoison") {
		t.Fatalf("chance to poison on gear must count as a Poison source, got %#v", skillGearSynergyWarnings(snap))
	}
}

func TestHeraldOfChayulaWithoutPoisonIsNotPlagueWarning(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := fireOnlyGrenadeSnap("HeraldOfChayulaPlayer", "Herald of Chayula", nil)
	if calcWarningHas(skillGearSynergyWarnings(snap), "heraldOfPlagueNoPoison") {
		t.Fatalf("夏烏拉之捷 does not require Poison; must not warn heraldOfPlagueNoPoison, got %#v", skillGearSynergyWarnings(snap))
	}
}

func TestBleedChanceSatisfiesHeraldOfBlood(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     99,
		Skills: []SkillGroup{
			{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20}}},
			{Gems: []Gem{{SkillID: "HeraldOfBloodPlayer", NameSpec: "Herald of Blood", Level: 20}}},
		},
		Items: []Item{
			{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "鍛造十字弓", "Siege Crossbow", []string{
				"Adds 40 to 68 Physical Damage",
			})},
			{Slot: "Gloves", Lines: assembleItemLines("RARE", "手套", "Blacksteel Gauntlets", []string{
				"25% chance to inflict Bleeding on Hit",
			})},
		},
	}
	if calcWarningHas(skillGearSynergyWarnings(snap), "heraldOfBloodNoBleed") {
		t.Fatalf("chance to bleed on gear must count as a Blood Loss source, got %#v", skillGearSynergyWarnings(snap))
	}
}

func formatWarns(warns []map[string]any) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.Join(func() []string {
		var s []string
		for _, w := range warns {
			s = append(s, asString(w["reason"])+":"+asString(w["detailTw"]))
		}
		return s
	}(), " | "), "  ", " "))
}
