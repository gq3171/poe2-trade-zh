package webpob

import (
	"strings"
	"testing"
)

func fragmentationPart2Snap(extra []SkillGroup, mainSupports ...Gem) Snapshot {
	gems := []Gem{{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20, Quality: 20, SkillPart: 2}}
	gems = append(gems, mainSupports...)
	skills := []SkillGroup{{Gems: gems}}
	skills = append(skills, extra...)
	return Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills:         skills,
		Items: []Item{{
			Slot:  "Weapon 1",
			Lines: []string{"Rarity: RARE", "鍛造十字弓", "Siege Crossbow", "174.5% increased Physical Damage"},
		}},
	}
}

func TestMissingSkillPartEnablerFiresWithoutFreezeSource(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	snap := fragmentationPart2Snap([]SkillGroup{
		{Gems: []Gem{{NameSpec: "Herald of Ice", SkillID: "HeraldOfIcePlayer", Level: 20}}},
		{Gems: []Gem{{NameSpec: "Shard Scavenger", SkillID: "ShardScavengerPlayer", Level: 20}}},
	}, Gem{NameSpec: "Freezefork", SkillID: "poe2_freezeforksupport", Level: 20})
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 29058, Life: 3449, Speed: 0.82})
	if !calcWarningHas(warns, "missingSkillPartEnabler") {
		t.Fatalf("expected missingSkillPartEnabler for Vs Frozen without freeze source, got %#v", warns)
	}
	for _, w := range warns {
		if asString(w["reason"]) != "missingSkillPartEnabler" {
			continue
		}
		d := asString(w["detailTw"])
		if !strings.Contains(d, "冰凍之叉") || !strings.Contains(d, "Cannot inflict Freeze") {
			t.Errorf("warning should name the blocking support 冰凍之叉 and Cannot inflict Freeze: %s", d)
		}
		if !strings.Contains(d, "分裂彈藥") {
			t.Errorf("warning should name the main skill: %s", d)
		}
	}
	if got := stripInternalFlags("missingSkillPartEnabler"); strings.Contains(got, "missingSkillPartEnabler") {
		t.Errorf("internal flag name leaked: %q", got)
	}

	// Default part 1 does not require a frozen target.
	snap.Skills[0].Gems[0].SkillPart = 1
	if calcWarningHas(calcWarnings(snap, LiveCalc{Available: true, DPS: 900, Life: 3449}), "missingSkillPartEnabler") {
		t.Errorf("part 1 must not raise missingSkillPartEnabler")
	}
}

func TestMissingSkillPartEnablerClearsWithFreezeEnabler(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	snap := fragmentationPart2Snap([]SkillGroup{
		{Gems: []Gem{{NameSpec: "Herald of Ice", SkillID: "HeraldOfIcePlayer", Level: 20}}},
		{Gems: []Gem{{NameSpec: "Permafrost Bolts", SkillID: "PermafrostBoltsPlayer", Level: 20}}},
	}, Gem{NameSpec: "Freezefork", SkillID: "poe2_freezeforksupport", Level: 20})
	if LookupGem("Permafrost Bolts") == nil {
		t.Fatal("Permafrost Bolts missing from catalog")
	}
	warns := calcWarnings(snap, LiveCalc{Available: true, DPS: 29058, Life: 3449, Speed: 0.82})
	if calcWarningHas(warns, "missingSkillPartEnabler") {
		t.Fatalf("永凍弩箭 in another enabled group should clear missingSkillPartEnabler, got %#v", warns)
	}

	// A disabled enabler group does not count.
	snap.Skills[2].Disabled = true
	if !calcWarningHas(calcWarnings(snap, LiveCalc{Available: true, DPS: 29058, Life: 3449}), "missingSkillPartEnabler") {
		t.Errorf("disabled 永凍弩箭 group must not count as a freeze source")
	}
}

func TestUniquesUnexploredClearsAfterUniqueTestedAndReverted(t *testing.T) {
	rare := Snapshot{
		Level:     99,
		ClassName: "Mercenary",
		Skills:    []SkillGroup{{Gems: []Gem{{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20}}}},
		Items:     []Item{{Slot: "Weapon 1", Lines: []string{"Rarity: RARE", "鍛造十字弓", "Siege Crossbow", "174.5% increased Physical Damage"}}},
	}
	unique := cloneSnap(rare)
	unique.Items[0].Lines = []string{"Rarity: UNIQUE", "臨終悲歌", "Siege Crossbow"}
	calc := LiveCalc{Available: true, DPS: 9000, Life: 3000}

	sess := &MCPSession{snap: rare}
	out := sess.attachLiveFeedback(map[string]any{}, rare)
	if !calcWarningHas(warningMaps(out["calcWarnings"]), "uniquesUnexplored") {
		t.Fatalf("fresh rare-only session should still report uniquesUnexplored, got %#v", out["calcWarnings"])
	}
	sess.attachLiveFeedback(map[string]any{}, unique)
	out = sess.attachLiveFeedback(map[string]any{}, rare)
	if calcWarningHas(warningMaps(out["calcWarnings"]), "uniquesUnexplored") {
		t.Fatalf("after a unique was equipped and then swapped back to a rare, uniquesUnexplored must clear, got %#v", out["calcWarnings"])
	}
	_ = calc
}
