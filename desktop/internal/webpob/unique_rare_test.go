package webpob

import (
	"fmt"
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
	if !strings.Contains(blob, "臨終悲歌") {
		t.Fatalf("UNIQUE write must use official TW name 臨終悲歌, got %q", blob)
	}
	if !strings.Contains(blob, "Desolate Crossbow") {
		t.Fatalf("UNIQUE write must keep canonical Desolate Crossbow, got %q", blob)
	}
	if !strings.Contains(blob, "275% increased Physical Damage") {
		t.Fatalf("UNIQUE write must auto-fill official unique mods, got %q", blob)
	}
}

func TestUniqueLastLamentIgnoresFabricatedRareMods(t *testing.T) {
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
			"Adds 12 to 20 Fire Damage",
			"Adds 10 to 18 Cold Damage",
			"Adds 2 to 35 Lightning Damage",
			"+50 to Dexterity",
			"20% increased Critical Hit Chance",
			"12% increased Skill Speed",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("UNIQUE Last Lament must write official mods, got %#v", out)
	}
	it := slotItem(sess.live(), "Weapon 1")
	blob := strings.Join(it.Lines, "\n")
	if strings.Contains(blob, "Fire Damage") || strings.Contains(blob, "Cold Damage") || strings.Contains(blob, "Lightning Damage") || strings.Contains(blob, "+50 to Dexterity") {
		t.Fatalf("fabricated rare-style lines must not be kept on UNIQUE, got %q", blob)
	}
	if !strings.Contains(blob, "275% increased Physical Damage") || !strings.Contains(blob, "increased Attack Speed") || !strings.Contains(blob, "reduced Reload speed") {
		t.Fatalf("must auto-fill real Last Lament mods, got %q", blob)
	}
	if !strings.Contains(blob, "臨終悲歌") || !strings.Contains(blob, "Desolate Crossbow") {
		t.Fatalf("must keep official TW name and Desolate Crossbow, got %q", blob)
	}
}

func TestUniqueLastLamentEmptyLinesFillOfficialMods(t *testing.T) {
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
		"rarity": "UNIQUE",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("UNIQUE with empty lines must still write official mods, got %#v", out)
	}
	blob := strings.Join(slotItem(sess.live(), "Weapon 1").Lines, "\n")
	if !strings.Contains(blob, "275% increased Physical Damage") || !strings.Contains(blob, "Compose Requiem") {
		t.Fatalf("empty UNIQUE lines must be filled from catalog, got %q", blob)
	}
}

func TestUniqueLastLamentWrongBaseCanonicalized(t *testing.T) {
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
		t.Fatalf("UNIQUE Last Lament on the wrong base must still write after canonicalize, got %#v", out)
	}
	it := slotItem(sess.live(), "Weapon 1")
	blob := strings.Join(it.Lines, "\n")
	if strings.Contains(blob, "Siege Crossbow") || strings.Contains(blob, "攻城十字弓") {
		t.Fatalf("must not keep Siege Crossbow / 攻城十字弓, got %q", blob)
	}
	if strings.Contains(blob, "The Last Lament") {
		t.Fatalf("must not keep English unique name, got %q", blob)
	}
	if !strings.Contains(blob, "Desolate Crossbow") {
		t.Fatalf("must rewrite base to Desolate Crossbow, got %q", blob)
	}
	if !strings.Contains(blob, "臨終悲歌") {
		t.Fatalf("must rewrite name to 臨終悲歌, got %q", blob)
	}
	label := itemWindowLabel(it)
	if !strings.Contains(label, "臨終悲歌") {
		t.Fatalf("wrap-up label must use 臨終悲歌, got %q", label)
	}
	if strings.Contains(label, "The Last Lament") || strings.Contains(label, "攻城十字弓") {
		t.Fatalf("wrap-up label must not be 攻城十字弓（The Last Lament）, got %q", label)
	}
	if !strings.Contains(label, "蒼涼十字弓") {
		t.Fatalf("wrap-up label must include 蒼涼十字弓, got %q", label)
	}
}

func TestPrefixedUniquePasteResolvesCatalogUnique(t *testing.T) {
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
		"slot": "Weapon 1",
		"item": "rarity: UNIQUE\nname: The Last Lament\nbase: Desolate Crossbow",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("prefixed UNIQUE paste must write Last Lament, got %#v", out)
	}
	blob := strings.Join(slotItem(sess.live(), "Weapon 1").Lines, "\n")
	if !strings.Contains(blob, "臨終悲歌") || !strings.Contains(blob, "Desolate Crossbow") || !strings.Contains(blob, "275% increased Physical Damage") {
		t.Fatalf("prefixed paste must canonicalize to official unique, got %q", blob)
	}
}

func TestUniqueNameWithoutRareAffixesPromotesToCatalogUnique(t *testing.T) {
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
		"slot": "Weapon 1",
		"name": "The Last Lament",
		"base": "Desolate Crossbow",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("unique name with no rare affixes must write the catalog unique, got %#v", out)
	}
	blob := strings.Join(slotItem(sess.live(), "Weapon 1").Lines, "\n")
	if !strings.Contains(strings.ToLower(blob), "unique") || !strings.Contains(blob, "臨終悲歌") || !strings.Contains(blob, "275% increased Physical Damage") {
		t.Fatalf("must auto-fill official unique mods, got %q", blob)
	}
}

func TestUnknownUniqueAndUniqueNameOnRareIncludeExampleArgs(t *testing.T) {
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

	unknown, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"rarity": "UNIQUE",
		"name":   "Not A Real Unique Item",
		"base":   "Siege Crossbow",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(unknown["ok"]) || asString(unknown["reason"]) != "unknownUnique" {
		t.Fatalf("unknown unique must be unknownUnique, got %#v", unknown)
	}
	ex := unknown["exampleArgs"]
	blob := fmt.Sprint(ex) + asString(unknown["hint"]) + asString(unknown["detailTw"])
	if !strings.Contains(blob, "UNIQUE") || !strings.Contains(blob, "The Last Lament") || !strings.Contains(blob, "Desolate Crossbow") {
		t.Fatalf("unknownUnique must include a runnable exampleArgs, got %#v", unknown)
	}

	named, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"base":   "Desolate Crossbow",
		"name":   "臨終悲歌",
		"rarity": "Rare",
		"lines":  []any{"15% increased Attack Speed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(named["ok"]) {
		t.Fatalf("unique name on rare with rare affixes must be refused, got %#v", named)
	}
	if asString(named["reason"]) != "uniqueNameOnRare" && asString(named["reason"]) != "uniqueOnlyMod" {
		t.Fatalf("reason=%q want uniqueNameOnRare, got %#v", asString(named["reason"]), named)
	}
	namedBlob := fmt.Sprint(named["exampleArgs"]) + asString(named["hint"]) + asString(named["detailTw"])
	if !strings.Contains(namedBlob, `"rarity":"UNIQUE"`) && !strings.Contains(namedBlob, `"rarity": "UNIQUE"`) {
		if !strings.Contains(namedBlob, "UNIQUE") || !strings.Contains(namedBlob, "The Last Lament") {
			t.Fatalf("uniqueNameOnRare must include runnable UNIQUE example, got %#v", named)
		}
	}
}

func TestCompactRejectedWriteDropsBarePunctuationHint(t *testing.T) {
	out := map[string]any{
		"ok":       false,
		"reason":   "unknownUnique",
		"detailTw": "Rarity: UNIQUE 必須是傳奇目錄裡的真實傳奇，並寫入該傳奇的官方詞綴。",
		"hint":     "Rarity: UNIQUE 必須是傳奇目錄裡的真實傳奇，並寫入該傳奇的官方詞綴。",
		"tool":     ToolEditEquipment,
	}
	compactRejectedWrite(out)
	if h := asString(out["hint"]); h == "。" || h == "." || strings.Trim(h, "。；;,. ") == "" && h != "" {
		t.Fatalf("compactRejectedWrite must not leave a dangling punctuation hint, got %#v", out)
	}
}
