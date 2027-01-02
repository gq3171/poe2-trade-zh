package webpob

import (
	"strings"
	"testing"
)

func TestSupportSummaryShowsNumericEffects(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	or := LookupGem("Overreach")
	if or == nil {
		or = LookupGem("無遠弗屆")
	}
	if or == nil {
		t.Fatal("missing Overreach")
	}
	sum := supportEffectSummary(or)
	if !strings.Contains(sum, "大幅增加效果範圍") {
		t.Errorf("Overreach summary dropped the effect sentence after the long opener: %q", sum)
	}
	if !strings.Contains(sum, "40% increased Area of Effect") || !strings.Contains(sum, "80% less Accuracy Rating") {
		t.Errorf("Overreach summary missing numeric stat lines: %q", sum)
	}

	cp := LookupGem("Cold Penetration")
	if cp == nil {
		t.Fatal("missing Cold Penetration")
	}
	if s := supportEffectSummary(cp); !strings.Contains(s, "30% Cold Resistance") {
		t.Errorf("Cold Penetration summary missing 30%% penetration: %q", s)
	}

	snap := Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{Gems: []Gem{
				{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20},
				{NameSpec: "Overreach", SkillID: or.ID, Level: 20},
				{NameSpec: "Cold Penetration", SkillID: cp.ID, Level: 20},
			}},
		},
	}
	rows := equippedSupportEffects(snap)
	if len(rows) != 2 {
		t.Fatalf("want 2 supports, got %#v", rows)
	}
	for _, row := range rows {
		stats, _ := row["statLines"].([]string)
		if len(stats) == 0 {
			t.Errorf("equipped support %v has no statLines: %#v", row["zhTw"], row)
		}
	}
}

func TestMainSkillBaseFactsUsesEffectiveLevelMultiplier(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	mk := func(level int, weaponLine string) Snapshot {
		s := fragSnap(2)
		s.Skills[0].Gems[0].Level = level
		if weaponLine != "" {
			s.Items = []Item{{ID: 1, Slot: "Weapon 1", Lines: []string{"Rarity: RARE", "Siege Crossbow", weaponLine}}}
		}
		return s
	}
	cases := []struct {
		level  int
		weapon string
		want   float64
		eff    int
	}{
		{1, "", 350, 1},
		{20, "", 1429, 20},
		{20, "+5 to Level of all Projectile Skills", 2073, 25},
		{25, "", 2073, 25},
	}
	for _, c := range cases {
		f := mainSkillBaseFacts(mk(c.level, c.weapon))
		if got := f["attackDamageMultiplierPct"]; got != c.want {
			t.Errorf("level %d weapon %q: multiplier %#v, want %v; facts=%#v", c.level, c.weapon, got, c.want, f)
		}
		if got := f["effectiveLevel"]; got != c.eff {
			t.Errorf("level %d weapon %q: effectiveLevel %#v, want %d", c.level, c.weapon, got, c.eff)
		}
	}
	// A non-projectile scope must not raise a skill without that tag.
	f := mainSkillBaseFacts(mk(20, "+3 to Level of all Minion Skills"))
	if got := f["attackDamageMultiplierPct"]; got != 1429.0 {
		t.Errorf("minion +level must not apply to this skill, got %#v", got)
	}
	// Part 1 uses the skill's own per-level table.
	p1 := fragSnap(1)
	p1.Skills[0].Gems[0].Level = 1
	if got := mainSkillBaseFacts(p1)["attackDamageMultiplierPct"]; got != 20.0 {
		t.Errorf("part 1 Lv.1 multiplier %#v, want 20", got)
	}
}

func TestDefensiveAffixRejectionListsLegalDefenseExamples(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	s := &MCPSession{}
	s.setSnap(Snapshot{ClassName: "Mercenary", Level: 99})

	res := s.toolEditEquipment(map[string]any{
		"slot": "Helmet", "base": "Gladiatorial Helm", "rarity": "RARE",
		"lines": []any{"96% increased Armour and Evasion", "+169.5 to maximum Life", "7.5% increased maximum Life", "+43% to Fire Resistance", "+43% to Cold Resistance", "+43% to Lightning Resistance"},
	})
	if asBool(res["ok"]) || asString(res["reason"]) != "unobtainableAffix" {
		t.Fatalf("expected unobtainableAffix, got %#v", res)
	}
	facts, ok := res["defensiveAffixFacts"].(map[string]any)
	if !ok {
		t.Fatalf("missing defensiveAffixFacts: %#v", res)
	}
	prefs, _ := facts["legalDefensivePrefixes"].([]string)
	if len(prefs) == 0 {
		t.Fatalf("expected legal defensive prefixes, got %#v", facts)
	}
	joined := strings.ToLower(strings.Join(prefs, " "))
	if !strings.Contains(joined, "armour") && !strings.Contains(joined, "evasion") && !strings.Contains(joined, "life") {
		t.Errorf("defensive prefixes not defensive: %#v", prefs)
	}
	if !strings.Contains(asString(res["detailTw"]), "防禦詞綴事實") {
		t.Errorf("detailTw missing defensive facts: %q", asString(res["detailTw"]))
	}

	res2 := s.toolEditEquipment(map[string]any{
		"slot": "Helmet", "base": "Gladiatorial Helm", "rarity": "RARE",
		"lines": []any{"96% increased Armour and Evasion", "+169.5 to maximum Life", "15% of Damage taken Recouped as Life", "+43% to Fire Resistance", "+43% to Cold Resistance", "+43% to Lightning Resistance"},
	})
	if asBool(res2["ok"]) || asString(res2["reason"]) != "tooManySuffixes" {
		t.Fatalf("expected tooManySuffixes, got %#v", res2)
	}
	f2, ok := res2["defensiveAffixFacts"].(map[string]any)
	if !ok {
		t.Fatalf("missing defensiveAffixFacts on tooManySuffixes: %#v", res2)
	}
	if got := f2["openPrefixSlots"]; got != 1 {
		t.Errorf("openPrefixSlots = %#v, want 1; facts=%#v", got, f2)
	}
	if got := f2["openSuffixSlots"]; got != 0 {
		t.Errorf("openSuffixSlots = %#v, want 0", got)
	}
	if !strings.Contains(asString(f2["noteTw"]), "前綴還有空位") {
		t.Errorf("note should state the open prefix slot: %q", asString(f2["noteTw"]))
	}
}
