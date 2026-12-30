package webpob

import (
	"strings"
	"testing"
)

func TestRareRejectsLastLamentUniqueMods(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load described: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())

	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"base":   "Siege Crossbow",
		"name":   "鍛造十字弓",
		"rarity": "Rare",
		"lines": []any{
			"Grants Skill: Level 10 Compose Requiem",
			"Sacrifice 300 Life to not consume the last bolt when firing",
			"275% increased Physical Damage",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("unique-only mods on a rare must be refused, got %#v", out)
	}
	reason := asString(out["reason"])
	if reason != "uniqueOnlyMod" && reason != "uniqueNameOnRare" {
		t.Fatalf("reason=%q want uniqueOnlyMod, got %#v", reason, out)
	}
	hint := asString(out["hint"]) + asString(out["detailTw"])
	if !strings.Contains(hint, "UNIQUE") || !strings.Contains(hint, "臨終悲歌") && !strings.Contains(hint, "The Last Lament") {
		t.Fatalf("hint must tell the Agent to equip the unique properly, got %s", hint)
	}
	it := slotItem(sess.live(), "Weapon 1")
	blob := strings.Join(it.Lines, "\n")
	if strings.Contains(blob, "Compose Requiem") || strings.Contains(blob, "Sacrifice 300 Life") {
		t.Fatalf("unique-only mods must not be written onto the rare: %q", blob)
	}
}

func TestRareRejectsLastLamentUniqueName(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load described: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())

	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"base":   "Desolate Crossbow",
		"name":   "臨終悲歌",
		"rarity": "Rare",
		"lines":  []any{"15% increased Attack Speed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("unique name on a rare must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "uniqueNameOnRare" && asString(out["reason"]) != "uniqueOnlyMod" {
		t.Fatalf("reason=%q want uniqueNameOnRare, got %#v", asString(out["reason"]), out)
	}
}

func TestUniqueLastLamentStillWrites(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load described: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())

	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"base":   "Desolate Crossbow",
		"name":   "The Last Lament",
		"rarity": "UNIQUE",
		"lines": []any{
			"Grants Skill: Level 10 Compose Requiem",
			"Sacrifice 300 Life to not consume the last bolt when firing",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("real UNIQUE Last Lament must write, got %#v", out)
	}
	it := slotItem(sess.live(), "Weapon 1")
	blob := strings.Join(it.Lines, "\n")
	if !strings.Contains(strings.ToLower(blob), "unique") {
		t.Fatalf("written item must stay UNIQUE, got %q", blob)
	}
	if !strings.Contains(blob, "Compose Requiem") {
		t.Fatalf("unique implicits must be kept, got %q", blob)
	}
}
