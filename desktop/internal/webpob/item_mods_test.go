package webpob

import (
	"strings"
	"testing"
)

func TestOrderedSpawnWeightsKeepZeroExclusions(t *testing.T) {
	ensureItemModCatalog()
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	var as6 *ItemMod
	for _, m := range matchItemMods("20% increased Attack Speed") {
		if m != nil && m.ID == "LocalIncreasedAttackSpeed6" {
			as6 = m
			break
		}
	}
	if as6 == nil {
		t.Fatal("missing LocalIncreasedAttackSpeed6")
	}
	if len(as6.WeightKeys) < 2 {
		t.Fatalf("wk must be loaded, got %#v w=%v", as6.WeightKeys, as6.Weights)
	}
	if as6.WeightKeys[0].Tag != "ranged" || as6.WeightKeys[0].Weight != 0 {
		t.Fatalf("first wk must be ranged=0, got %#v", as6.WeightKeys)
	}
	if as6.Group != "LocalIncreasedAttackSpeed" {
		t.Fatalf("mod group g must load, got %q", as6.Group)
	}
	if modSpawnsOn(as6, []string{"ranged", "weapon", "crossbow"}) {
		t.Fatal("ranged=0 must win over later weapon=1")
	}
	if !modSpawnsOn(as6, []string{"weapon"}) {
		t.Fatal("melee weapon without ranged should still spawn attack speed 20%+")
	}

	var ae8 *ItemMod
	for _, m := range matchItemMods("105% increased Armour and Evasion") {
		if m != nil && m.ID == "LocalIncreasedArmourAndEvasion8" {
			ae8 = m
			break
		}
	}
	if ae8 == nil {
		t.Fatal("missing LocalIncreasedArmourAndEvasion8")
	}
	tag, w, hit := firstSpawnHit(ae8, []string{"armour", "body_armour", "str_armour"})
	if !hit || tag != "str_armour" || w != 0 {
		t.Fatalf("str_armour=0 must win before body_armour=1, got tag=%s w=%d hit=%v keys=%v", tag, w, hit, ae8.WeightKeys)
	}
	if modSpawnsOn(ae8, []string{"armour", "body_armour", "str_armour"}) {
		t.Fatal("Vaal Cuirass tags must not spawn Armour and Evasion 101-110%")
	}
}

func TestRangedAttackSpeedAbove19Refused(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"base":   "Siege Crossbow",
		"name":   "超攻速弩",
		"rarity": "Rare",
		"lines":  []any{"20% increased Attack Speed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("20%% attack speed on Siege Crossbow must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "unobtainableAffix" {
		t.Fatalf("reason=%v detail=%v", out["reason"], out["detailTw"])
	}
	lr := asString(out["legalRange"])
	if !strings.Contains(lr, "19") || strings.Contains(lr, "20") {
		t.Fatalf("legalRange must cap ranged attack speed at 19%%, got %q", lr)
	}
	if asString(out["spawnTag"]) == "ranged" && asInt(out["spawnWeight"]) != 0 {
		t.Fatalf("spawn exclusion should be ranged=0 when present: %#v", out)
	}
	it := slotItem(sess.live(), "Weapon 1")
	if strings.Contains(strings.Join(it.Lines, "\n"), "20% increased Attack Speed") {
		t.Fatalf("illegal attack speed must not be written: %#v", it.Lines)
	}
}

func TestStrArmourArmourAndEvasion105Refused(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Body Armour",
		"base":   "Vaal Cuirass",
		"name":   "假混合胸",
		"rarity": "Rare",
		"lines":  []any{"105% increased Armour and Evasion", "+80 to maximum Life"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("105%% Armour and Evasion on Vaal Cuirass must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "unobtainableAffix" {
		t.Fatalf("reason=%v detail=%v", out["reason"], out["detailTw"])
	}
	if asString(out["spawnTag"]) != "str_armour" {
		t.Fatalf("spawnTag must be str_armour, got %#v", out)
	}
	if asInt(out["spawnWeight"]) != 0 {
		t.Fatalf("spawnWeight must be 0, got %#v", out)
	}
	it := slotItem(sess.live(), "Body Armour")
	blob := strings.Join(it.Lines, "\n")
	if strings.Contains(blob, "105%") && strings.Contains(blob, "Armour and Evasion") {
		t.Fatalf("illegal hybrid armour affix must not be written: %q", blob)
	}
}

func TestDuplicateAttackSpeedGroupRefused(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"base":   "Siege Crossbow",
		"name":   "雙攻速弩",
		"rarity": "Rare",
		"lines":  []any{"增加 19% 攻擊速度", "增加 15% 攻擊速度"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("two LocalIncreasedAttackSpeed lines must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "duplicateModGroup" {
		t.Fatalf("reason=%v detail=%v", out["reason"], out["detailTw"])
	}
	if !strings.Contains(asString(out["detailTw"]), "LocalIncreasedAttackSpeed") {
		t.Fatalf("detail must name the group: %v", out["detailTw"])
	}
	it := slotItem(sess.live(), "Weapon 1")
	blob := strings.Join(it.Lines, "\n")
	if strings.Contains(blob, "19%") && strings.Contains(blob, "15%") {
		t.Fatalf("same-group attack speed must not be written: %q", blob)
	}
}

func TestDuplicateLifeGroupRefused(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Body Armour",
		"base":   "Vaal Cuirass",
		"name":   "雙生命胸",
		"rarity": "Rare",
		"lines":  []any{"+120 最大生命", "+50 最大生命"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("two IncreasedLife lines must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "duplicateModGroup" {
		t.Fatalf("reason=%v detail=%v", out["reason"], out["detailTw"])
	}
	it := slotItem(sess.live(), "Body Armour")
	blob := strings.Join(it.Lines, "\n")
	if strings.Contains(blob, "+120") && strings.Contains(blob, "+50") {
		t.Fatalf("same-group life must not be written: %q", blob)
	}
}
