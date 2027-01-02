package webpob

import (
	"reflect"
	"testing"
)

func TestAffixOnlyEquipmentEditKeepsCurrentBase(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	h := NewHub()
	s := h.ensureMCP()
	s.setSnap(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Gemling Legionnaire",
		Level:      99,
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer"}}}},
		Items: []Item{{Slot: "Weapon 1", Lines: []string{
			"Rarity: RARE", "鍛造圍城十字弓", "Siege Crossbow",
			"149% increased Physical Damage",
		}}},
	})
	call := func(args map[string]any) map[string]any {
		t.Helper()
		out, err := s.Call(ToolEditEquipment, args)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	args := map[string]any{
		"slot": "Weapon 1", "rarity": "RARE",
		"lines": []string{"179% increased Physical Damage", "Adds 133 to 201 Fire Damage", "19% increased Attack Speed"},
	}
	out := call(args)
	if !asBool(out["ok"]) {
		t.Fatalf("affix-only edit should keep current base, got %#v", out)
	}
	w := slotItem(s.live(), "Weapon 1")
	if got := itemCatalogBase(w); got != "Siege Crossbow" {
		t.Fatalf("base=%q, lines=%q", got, w.Lines)
	}
	if _, changed := args["base"]; changed {
		t.Fatal("caller arguments were modified")
	}

	for _, tc := range []struct {
		name, reason string
		args         map[string]any
	}{
		{"generic", "unknownBase", map[string]any{"slot": "Weapon 1", "base": "Crossbow", "rarity": "RARE", "lines": []string{"+10 to Strength"}}},
		{"embedded generic", "unknownBase", map[string]any{"slot": "Weapon 1", "rarity": "RARE", "lines": []string{"base: Crossbow", "+10 to Strength"}}},
		{"empty slot embedded generic", "unknownBase", map[string]any{"slot": "Helmet", "rarity": "RARE", "lines": []string{"base: Helmet", "+10 to Strength"}}},
		{"unknown", "unknownBase", map[string]any{"slot": "Weapon 1", "base": "Nonexistent Crossbow", "rarity": "RARE", "lines": []string{"+10 to Strength"}}},
		{"illegal affix", "unobtainableAffix", map[string]any{"slot": "Weapon 1", "rarity": "RARE", "lines": []string{"+13% to Fire Resistance"}}},
		{"empty slot", "missingBase", map[string]any{"slot": "Helmet", "rarity": "RARE", "lines": []string{"+169.5 to maximum Life"}}},
	} {
		before := append([]string(nil), slotItem(s.live(), "Weapon 1").Lines...)
		res := call(tc.args)
		if asBool(res["ok"]) || asString(res["reason"]) != tc.reason {
			t.Errorf("%s: want refusal %s, got %#v", tc.name, tc.reason, res)
		}
		after := slotItem(s.live(), "Weapon 1").Lines
		if !reflect.DeepEqual(before, after) {
			t.Errorf("%s changed weapon: before=%q after=%q", tc.name, before, after)
		}
	}
	if itemSlotFilled(slotItem(s.live(), "Helmet")) {
		t.Error("empty helmet slot should remain empty")
	}

	// Full lines-based item on an empty slot must still work (not be rejected as missingBase).
	fullLines := call(map[string]any{
		"slot": "Helmet",
		"lines": []string{
			"Rarity: RARE",
			"鍛造頭盔",
			"Soldier Greathelm",
			"+169.5 to maximum Life",
			"+43% to Fire Resistance",
		},
	})
	if !asBool(fullLines["ok"]) {
		t.Fatalf("full lines-based item on empty slot should succeed, got %#v", fullLines)
	}
	if got := itemCatalogBase(slotItem(s.live(), "Helmet")); got != "Soldier Greathelm" {
		t.Fatalf("helmet base=%q", got)
	}

	// Legacy nested item map and equipment slice forms must continue working.
	nestedItem := call(map[string]any{
		"slot": "Weapon 1",
		"item": map[string]any{
			"slot":   "Weapon 1",
			"base":   "Siege Crossbow",
			"rarity": "RARE",
			"lines":  []any{"179% increased Physical Damage", "19% increased Attack Speed"},
		},
	})
	if !asBool(nestedItem["ok"]) {
		t.Fatalf("legacy nested item map should succeed, got %#v", nestedItem)
	}
	nestedEquip := call(map[string]any{
		"slot": "Weapon 1",
		"equipment": []any{
			map[string]any{
				"slot":   "Weapon 1",
				"base":   "Siege Crossbow",
				"rarity": "RARE",
				"lines":  []any{"179% increased Physical Damage", "Adds 133 to 201 Fire Damage"},
			},
		},
	})
	if !asBool(nestedEquip["ok"]) {
		t.Fatalf("legacy nested equipment slice should succeed, got %#v", nestedEquip)
	}

	// Affix-only edit on a slot holding a Unique item must refuse with missingBase and keep the Unique.
	snap := s.live()
	snap.Items = append(snap.Items, Item{Slot: "Belt", Lines: []string{"Rarity: UNIQUE", "Headhunter", "Heavy Belt"}})
	s.setSnap(snap)
	uniqRes := call(map[string]any{"slot": "Belt", "rarity": "RARE", "lines": []string{"+169.5 to maximum Life"}})
	if asBool(uniqRes["ok"]) || asString(uniqRes["reason"]) != "missingBase" {
		t.Fatalf("affix-only edit on unique slot should refuse with missingBase, got %#v", uniqRes)
	}
	if !itemRarityIsUnique(slotItem(s.live(), "Belt").Lines) {
		t.Fatal("unique belt should remain untouched")
	}

	snap = s.live()
	snap.Level = 12
	s.setSnap(snap)
	res := call(map[string]any{"slot": "Weapon 1", "rarity": "RARE", "lines": []string{"29% increased Physical Damage"}})
	if asBool(res["ok"]) {
		t.Errorf("reusing a base above character level must fail, got %#v", res)
	}
}
