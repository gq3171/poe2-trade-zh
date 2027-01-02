package webpob

import (
	"strings"
	"testing"
)

func fragSnap(part int) Snapshot {
	return Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{Gems: []Gem{
				{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20, Quality: 20, SkillPart: part},
			}},
		},
	}
}

func TestMainSkillBaseFactsUsesActivePartMultiplier(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	p2 := mainSkillBaseFacts(fragSnap(2))
	if p2 == nil {
		t.Fatal("no facts")
	}
	if got := p2["attackDamageMultiplierPct"]; got != 1429.0 {
		t.Fatalf("part 2 multiplier = %#v, want 1429; facts=%#v", got, p2)
	}
	if p2["selectedPart"] != 2 {
		t.Fatalf("selectedPart = %#v", p2["selectedPart"])
	}
	conv, _ := p2["damageConversions"].([]string)
	if len(conv) == 0 || !strings.Contains(strings.ToLower(strings.Join(conv, " ")), "converted to cold") {
		t.Fatalf("part 2 should report its cold conversion, got %#v", p2)
	}

	p1 := mainSkillBaseFacts(fragSnap(1))
	if got := p1["attackDamageMultiplierPct"]; got != 72.0 {
		t.Fatalf("part 1 multiplier = %#v, want 72; facts=%#v", got, p1)
	}
	if conv, _ := p1["damageConversions"].([]string); len(conv) != 0 {
		t.Fatalf("part 1 must not report part 2 conversion, got %#v", conv)
	}
}

func TestSupportSummaryKeepsEffectAfterBareOpener(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Elemental Armament III", "Bidding II", "Barbs III"} {
		g := LookupGem(name)
		if g == nil {
			t.Logf("skip missing %s", name)
			continue
		}
		sum := supportEffectSummary(g)
		ss := sentences(strings.TrimSpace(g.DescZhTw), true)
		if len(ss) < 2 || !bareSupportOpener(ss[0]) {
			t.Logf("%s opener not bare: %q", name, g.DescZhTw)
			continue
		}
		if strings.TrimSpace(sum) == strings.TrimSpace(ss[0]) {
			t.Errorf("%s summary is only the bare opener: %q", name, sum)
		}
		if !strings.Contains(sum, strings.TrimSpace(ss[1])) {
			t.Errorf("%s summary dropped effect sentence %q: %q", name, ss[1], sum)
		}
	}
	ea := LookupGem("Elemental Armament III")
	if ea == nil {
		t.Fatal("missing Elemental Armament III")
	}
	sum := supportEffectSummary(ea)
	if !strings.Contains(sum, "元素異常狀態") {
		t.Fatalf("Elemental Armament III summary lost ailment scaling: %q", sum)
	}
	// Non-bare first sentences keep their existing behaviour.
	if cp := LookupGem("Cold Penetration"); cp != nil {
		if s := supportEffectSummary(cp); !strings.Contains(s, "穿透") {
			t.Errorf("Cold Penetration summary changed unexpectedly: %q", s)
		}
	}
}

func conditionWarns(snap Snapshot, skillTw string) []string {
	var out []string
	for _, w := range skillGearSynergyWarnings(snap) {
		if asString(w["reason"]) != "missingSkillCondition" {
			continue
		}
		if skillTw == "" || asString(w["skillTw"]) == skillTw {
			out = append(out, asString(w["need"]))
		}
	}
	return out
}

func TestMissingSkillConditionIgnoresSelfCreatedGround(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	snap := Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{Gems: []Gem{
				{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20, SkillPart: 2},
				{NameSpec: "Frost Nexus", SkillID: "SupportChillingIcePlayer", Level: 20},
			}},
			{Gems: []Gem{
				{NameSpec: "Permafrost Bolts", SkillID: "PermafrostBoltsAmmoPlayer", Level: 20},
			}},
		},
	}
	for _, need := range conditionWarns(snap, "冰霜匯聚") {
		if strings.Contains(need, "ground") || strings.Contains(need, "create") {
			t.Errorf("false missingSkillCondition for self-created ground: %q", need)
		}
	}
	// A support that breaks armour itself is its own source of broken armour.
	snap2 := snap
	snap2.Skills = []SkillGroup{{Gems: []Gem{
		{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20},
		{NameSpec: "Armour Break III", Level: 20},
	}}}
	if ab := LookupGem("Armour Break III"); ab != nil {
		snap2.Skills[0].Gems[1].SkillID = ab.ID
		for _, need := range conditionWarns(snap2, displayNameTW(ab)) {
			if need == "broken_armour" {
				t.Errorf("support that breaks armour itself flagged as missing broken armour")
			}
		}
	}
}

func TestMissingSkillConditionStillFlagsExternalNeed(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	ew := LookupGem("Exploit Weakness")
	if ew == nil {
		t.Skip("Exploit Weakness missing")
	}
	snap := Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{{Gems: []Gem{
			{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20},
			{NameSpec: ew.En, SkillID: ew.ID, Level: 20},
		}}},
	}
	found := false
	for _, need := range conditionWarns(snap, displayNameTW(ew)) {
		if need == "broken_armour" {
			found = true
		}
	}
	if !found {
		t.Errorf("support that cannot break armour itself should still report missing broken armour; warns=%#v", skillGearSynergyWarnings(snap))
	}
}

func TestStageCompletenessFactsSurfaceUnspentAndEmptySlots(t *testing.T) {
	snap := Snapshot{
		Level:     90,
		ClassName: "Mercenary",
		Items: []Item{
			{Slot: "Weapon 1", Lines: []string{"Rarity: RARE", "Test", "Siege Crossbow"}},
		},
	}
	out := map[string]any{}
	attachStageCompletenessFacts(out, snap, LiveCalc{Available: true, Spirit: 100, UnreservedSpirit: 100})
	f, _ := out["stageCompleteness"].(map[string]any)
	if f == nil {
		t.Fatalf("expected stageCompleteness, got %#v", out)
	}
	empty, _ := f["emptyCoreSlots"].([]string)
	hasAmulet := false
	for _, s := range empty {
		if s == "Amulet" {
			hasAmulet = true
		}
	}
	if !hasAmulet {
		t.Errorf("empty Amulet not surfaced: %#v", f)
	}
	if n, _ := f["unspentPassives"].(int); n < 5 {
		t.Errorf("unspent passives not surfaced: %#v", f)
	}
	if f["spiritRemaining"] != 100.0 {
		t.Errorf("spirit remaining not surfaced: %#v", f)
	}
	if _, ok := out["compliant"]; ok {
		t.Errorf("stage completeness must not touch compliant")
	}

	low := Snapshot{Level: 12, ClassName: "Mercenary"}
	out2 := map[string]any{}
	attachStageCompletenessFacts(out2, low, LiveCalc{})
	if f2, _ := out2["stageCompleteness"].(map[string]any); f2 != nil {
		if _, ok := f2["emptyCoreSlots"]; ok {
			t.Errorf("empty slots should not be surfaced below Lv.30: %#v", f2)
		}
	}
}
