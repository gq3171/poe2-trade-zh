package webpob

import (
	"fmt"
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
	legal := asStrings(out["legalRolled"])
	if len(legal) == 0 {
		t.Fatalf("unobtainableAffix must include 2–3 legalRolled lines, got %#v", out)
	}
	if len(legal) > 3 {
		t.Fatalf("unobtainableAffix legalRolled must stay compact (≤3), got %v", legal)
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

func siegeCrossbowFireArgs(min, max int) map[string]any {
	return map[string]any{
		"slot":   "Weapon 1",
		"base":   "Siege Crossbow",
		"name":   "烈焰攻城弩",
		"rarity": "Rare",
		"lines": []any{
			fmt.Sprintf("Adds %d to %d Fire Damage", min, max),
			"Adds 20 to 35 Physical Damage",
			"18% increased Attack Speed",
			"+25 to Dexterity",
			"+30 to Strength",
		},
	}
}

func TestAddedFireMustFitOneCrossbowTier(t *testing.T) {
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
	out, err := sess.Call(ToolEditEquipment, siegeCrossbowFireArgs(60, 110))
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("Adds 60 to 110 Fire Damage must be refused, got %#v", out)
	}
	lr := asString(out["legalRange"])
	if strings.Contains(lr, "(2-143)") || strings.Contains(lr, "(5-216)") {
		t.Fatalf("legalRange must not be a union that makes 60-110 look legal, got %q", lr)
	}
	for _, want := range []string{"(51-64) to (77-98)", "(67-89) to (102-137)", "(93-119) to (142-182)"} {
		if !strings.Contains(lr, want) {
			t.Fatalf("legalRange must name spawnable two-hand fire tiers, missing %s in %q", want, lr)
		}
	}
	if asString(out["spawnTag"]) == "two_hand_weapon" {
		t.Fatalf("out-of-range fire must not report two_hand_weapon=0 when two-hand fire tiers spawn: %#v", out)
	}
	if _, err := sess.Call(ToolEditEquipment, siegeCrossbowFireArgs(60, 110)); err != nil {
		t.Fatal(err)
	}
	again, err := sess.Call(ToolEditEquipment, siegeCrossbowFireArgs(60, 110))
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(again["repeated"]) {
		t.Fatalf("identical refused weapon must set repeated, got %#v", again)
	}
	ok, err := sess.Call(ToolEditEquipment, siegeCrossbowFireArgs(100, 180))
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(ok["ok"]) {
		t.Fatalf("Adds 100 to 180 Fire Damage should fit TwoHand9, got %#v", ok)
	}
}

func TestCatalogRangeAffixRefused(t *testing.T) {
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
		"name":   "層級範圍弩",
		"rarity": "Rare",
		"lines": []any{
			"Adds (93-119) to (142-182) Fire Damage",
			"Adds 20 to 35 Physical Damage",
			"18% increased Attack Speed",
			"+25 to Dexterity",
			"+30 to Strength",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("catalog-range fire line must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "unrolledAffix" {
		t.Fatalf("reason=%v detail=%v", out["reason"], out["detailTw"])
	}
	life, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Body Armour",
		"base":   "Vaal Cuirass",
		"name":   "層級生命甲",
		"rarity": "Rare",
		"lines":  []any{"+(60-79) to maximum Life", "80% increased Armour"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(life["ok"]) {
		t.Fatalf("+(60-79) life must be refused, got %#v", life)
	}
	if asString(life["reason"]) != "unrolledAffix" {
		t.Fatalf("life reason=%v detail=%v", life["reason"], life["detailTw"])
	}
}

func TestIdenticalEquippedItemIsNoop(t *testing.T) {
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
	args := siegeCrossbowFireArgs(100, 180)
	first, err := sess.Call(ToolEditEquipment, args)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(first["ok"]) {
		t.Fatalf("first legal write must succeed, got %#v", first)
	}
	if asBool(first["noop"]) || asBool(first["repeated"]) {
		t.Fatalf("first write must not be a no-op, got %#v", first)
	}
	sess.markWrotePage()
	if !sess.calcNeedsRefresh() {
		t.Fatal("first equipment write must dirty calc")
	}
	second, err := sess.Call(ToolEditEquipment, args)
	if err != nil {
		t.Fatal(err)
	}
	if asBool(second["ok"]) || !asBool(second["noop"]) || !asBool(second["repeated"]) {
		t.Fatalf("identical equipped item must be ok=false noop+repeated, got %#v", second)
	}
	if asBool(second["progress"]) || asString(second["reason"]) != "noop" {
		t.Fatalf("identical equipped item must not count as progress, got %#v", second)
	}
	if !sess.calcNeedsRefresh() {
		t.Fatal("no-op rewrite must not clear the stale calc flag")
	}
	third, err := sess.Call(ToolEditEquipment, args)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(third["noop"]) || asInt(third["repeatCount"]) < 3 {
		t.Fatalf("third identical write must stay a counted no-op, got %#v", third)
	}
}

func siegeCrossbowFireToAttacksArgs() map[string]any {
	return map[string]any{
		"slot":   "Weapon 1",
		"base":   "Siege Crossbow",
		"name":   "假火焰弩",
		"rarity": "Rare",
		"lines":  []any{"Adds 20 to 30 Fire Damage to Attacks"},
	}
}

func TestExcludedFireToAttacksOnSiegeCrossbowShowsRolledAlternatives(t *testing.T) {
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
	args := siegeCrossbowFireToAttacksArgs()
	out, err := sess.Call(ToolEditEquipment, args)
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("Fire Damage to Attacks on Siege Crossbow must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "unobtainableAffix" {
		t.Fatalf("reason=%v detail=%v", out["reason"], out["detailTw"])
	}
	if asString(out["illegalLine"]) != "Adds 20 to 30 Fire Damage to Attacks" {
		t.Fatalf("illegalLine must be the refused affix, got %#v", out)
	}
	if asString(out["slot"]) != "Weapon 1" {
		t.Fatalf("slot must be Weapon 1, got %#v", out)
	}
	rolled := fmt.Sprint(out["legalRolled"])
	if !strings.Contains(rolled, "Fire Damage") {
		t.Fatalf("legalRolled must include local Fire Damage, got %s", rolled)
	}
	if strings.Contains(strings.ToLower(rolled), "to attacks") {
		t.Fatalf("legalRolled must not keep the excluded to-Attacks family, got %s", rolled)
	}
	if strings.Contains(asString(out["hint"]), "abortStuck") || asString(out["reason"]) == "blockedWrites" {
		t.Fatalf("must not abort/block unobtainableAffix, got %#v", out)
	}
	var last map[string]any
	for i := 0; i < 8; i++ {
		again, err := sess.Call(ToolEditEquipment, args)
		if err != nil {
			t.Fatalf("repeated unobtainableAffix must still Call, i=%d err=%v", i, err)
		}
		if asString(again["reason"]) == "abortStuck" || asString(again["reason"]) == "blockedWrites" {
			t.Fatalf("must not abort/block repeated unobtainableAffix, i=%d got %#v", i, again)
		}
		last = again
	}
	if !asBool(last["repeated"]) {
		t.Fatalf("repeated unobtainableAffix must set repeated, got %#v", last)
	}
	if asString(last["illegalLine"]) == "" || fmt.Sprint(last["legalRolled"]) == "" {
		t.Fatalf("repeated refusal must still show illegalLine and legalRolled, got %#v", last)
	}
	text := sess.runMCPTool(ToolEditEquipment, args, "")
	if !strings.Contains(text, "Adds 20 to 30 Fire Damage to Attacks") {
		t.Fatalf("tool text must name the illegal line, got %s", text)
	}
	if !strings.Contains(text, "legalRolled") && !strings.Contains(text, "Fire Damage") {
		t.Fatalf("tool text must show legal rolled alternatives, got %s", text)
	}
	if strings.Contains(text, "abortStuck") || strings.Contains(text, "blockedWrites") {
		t.Fatalf("tool text must not abort, got %s", text)
	}
	it := slotItem(sess.live(), "Weapon 1")
	if strings.Contains(strings.Join(it.Lines, "\n"), "Fire Damage to Attacks") {
		t.Fatalf("excluded fire-to-attacks must not be written: %#v", it.Lines)
	}
}

func TestUnobtainableAffixReturnsHighTierDamageDefenseResistExamples(t *testing.T) {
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
		"name":   "假混合胸",
		"rarity": "Rare",
		"lines":  []any{"105% increased Armour and Evasion"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("hybrid affix must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "unobtainableAffix" {
		t.Fatalf("reason=%v", out["reason"])
	}
	rolled := strings.ToLower(fmt.Sprint(out["legalRolled"]))
	if rolled == "" || rolled == "<nil>" || rolled == "[]" {
		t.Fatalf("must return legalRolled examples, got %#v", out)
	}
	hasLife := strings.Contains(rolled, "life")
	hasRes := strings.Contains(rolled, "resistance")
	hasArmour := strings.Contains(rolled, "armour")
	if !hasLife && !hasRes && !hasArmour {
		t.Fatalf("legalRolled must include high-tier life/resist/armour examples, got %s", rolled)
	}
	if strings.Contains(rolled, "armour and evasion") {
		t.Fatalf("legalRolled must not keep the excluded hybrid family, got %s", rolled)
	}
	if !strings.Contains(asString(out["hint"])+asString(out["detailTw"]), "3 前綴") && !strings.Contains(asString(out["hint"])+asString(out["detailTw"]), "傷害") {
		t.Fatalf("hint must tell the model to fill damage/defense/resist mods, got %#v", out)
	}
}

func TestNumberlessAttackSpeedAffixRefused(t *testing.T) {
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
		"name":   "圍城之弩",
		"rarity": "Rare",
		"lines":  []any{"Increases Attack Speed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("numberless attack speed affix must not write, got %#v", out)
	}
	reason := asString(out["reason"])
	if reason != "invalidAffixFormat" && reason != "unobtainableAffix" {
		t.Fatalf("reason=%q want invalidAffixFormat or unobtainableAffix, got %#v", reason, out)
	}
	blob := asString(out["detailTw"]) + asString(out["hint"]) + asString(out["illegalLine"])
	if !strings.Contains(blob, "Increases Attack Speed") && !strings.Contains(blob, "數值") {
		t.Fatalf("must name the numberless line, got %#v", out)
	}
}

func TestSiegeCrossbowThreePrefixThreeSuffixWrites(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	siege := LookupItemBase("Siege Crossbow")
	if siege == nil {
		t.Fatal("Siege Crossbow")
	}
	tags := itemSpawnTags(siege)
	ok, matched := affixCanRollOnBase("61% increased Critical Strike Chance", tags)
	if !ok || !matched {
		t.Fatalf("PoE1 Critical Strike Chance must match PoE2 Critical Hit Chance on crossbows, ok=%v matched=%v", ok, matched)
	}
	ok, matched = affixCanRollOnBase("18% increased Attack Speed", tags)
	if !ok || !matched {
		t.Fatalf("18%% attack speed must spawn on crossbow, ok=%v matched=%v", ok, matched)
	}
	sfx := legalRolledSuffixesOnBaseAtLevel(siege, "", 4, 99)
	if len(sfx) == 0 {
		t.Fatal("crossbow suffix examples must not be empty")
	}
	joined := strings.Join(sfx, " ")
	if !strings.Contains(strings.ToLower(joined), "attack speed") &&
		!strings.Contains(strings.ToLower(joined), "critical") &&
		!strings.Contains(strings.ToLower(joined), "projectile") {
		t.Fatalf("suffix examples must include attack speed / crit / projectile, got %v", sfx)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"base":   "Siege Crossbow",
		"name":   "滿詞圍城弩",
		"rarity": "Rare",
		"lines": []any{
			"Adds 100 to 180 Fire Damage",
			"Adds 20 to 35 Physical Damage",
			"Adds 8 to 240 Lightning Damage",
			"18% increased Attack Speed",
			"61% increased Critical Strike Chance",
			"+24% to Critical Damage Bonus",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("3 prefix + 3 suffix siege crossbow must write, got %#v", out)
	}
	it := slotItem(sess.live(), "Weapon 1")
	nP, nS, _ := itemPrefixSuffixCounts(it)
	if nP != 3 || nS != 3 {
		t.Fatalf("want 3 prefixes and 3 suffixes, got %dP %dS lines=%v", nP, nS, it.Lines)
	}
}

func TestAmuletUnobtainableAffixReturnsLegalPrefixAndSuffixExamples(t *testing.T) {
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
		"slot":   "Amulet",
		"base":   "Gold Amulet",
		"name":   "假護符",
		"rarity": "Rare",
		"lines":  []any{"110% increased Grenade Damage", "+999 to maximum Life"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("illegal amulet affixes must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "unobtainableAffix" && asString(out["reason"]) != "tooManyPrefixes" {
		t.Fatalf("reason=%q want unobtainableAffix, got %#v", asString(out["reason"]), out)
	}
	prefs := jsonStrings(out["legalPrefixes"])
	sfx := jsonStrings(out["legalSuffixes"])
	if len(prefs) < 3 || len(prefs) > 4 {
		t.Fatalf("legalPrefixes want 3–4 rolled examples, got %d %#v", len(prefs), prefs)
	}
	if len(sfx) < 3 || len(sfx) > 8 {
		t.Fatalf("legalSuffixes want 3–8 rolled examples covering resists, got %d %#v", len(sfx), sfx)
	}
	hint := asString(out["hint"]) + asString(out["detailTw"])
	if !strings.Contains(hint, "前綴") || !strings.Contains(hint, "後綴") {
		t.Fatalf("hint must include prefix and suffix examples so jewellery is fixed in 1 retry, got %s", hint)
	}
	for _, line := range append(append([]string{}, prefs...), sfx...) {
		if strings.Contains(line, "Grenade Damage") || strings.Contains(line, "+999") {
			t.Fatalf("examples must not keep the refused line, got %q", line)
		}
	}
}

func TestHighItemLevelLowLifeTierIsDiagnosticNotRefuse(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	it := Item{Slot: "Amulet", Lines: assembleItemLines("RARE", "鍛造護符", "Gold Amulet", []string{
		"Item Level: 82",
		"+15 to maximum Life",
	})}
	row := itemGearTierReport(it, 99)
	if row == nil {
		t.Fatal("gear tier report missing")
	}
	if !asBool(row["lowAffixTier"]) {
		t.Fatalf("ilvl 82 +15 life must be low T vs best legal, got %#v", row)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Amulet",
		"base":   "Gold Amulet",
		"rarity": "Rare",
		"lines":  []any{"Item Level: 82", "+15 to maximum Life", "+12% to Fire Resistance"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("low T on high ilvl is diagnostic, not a refuse, got %#v", out)
	}
}

func TestEditEquipmentWritesItemLevelWhenOmitted(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Amulet",
		"base":   "Gold Amulet",
		"rarity": "Rare",
		"lines":  []any{"+15 to maximum Life", "+12% to Fire Resistance"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("legal jewellery without Item Level must write, got %#v", out)
	}
	it := slotItem(sess.live(), "Amulet")
	if itemDeclaredItemLevel(it) != 99 {
		t.Fatalf("written Item Level must be character level 99, lines=%v", it.Lines)
	}
	row := itemGearTierReport(it, 99)
	if row == nil || asInt(row["itemLevel"]) != 99 {
		t.Fatalf("gearTiers itemLevel must be 99, got %#v", row)
	}
}

func TestMidLowTierRaresListedInEndgameHeadroom(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	weapon := Item{Slot: "Weapon 1", Lines: assembleItemLines("RARE", "圍城十字弓", "Siege Crossbow", []string{
		"Item Level: 84",
		"120% increased Physical Damage",
	})}
	body := Item{Slot: "Body Armour", Lines: assembleItemLines("RARE", "鐵鍛胸甲", "Iron Cuirass", []string{
		"Item Level: 84",
		"40.5% increased Armour",
	})}
	ring := Item{Slot: "Ring 1", Lines: assembleItemLines("RARE", "紅玉戒指", "Ruby Ring", []string{
		"Item Level: 84",
		"+50 to maximum Life",
	})}
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Items:      []Item{weapon, body, ring},
	}
	var flagged []string
	for _, it := range snap.Items {
		row := itemGearTierReport(it, snap.Level)
		if row == nil {
			continue
		}
		ok := false
		for _, a := range gearTierAffixRows(row) {
			tier := asInt(a["tier"])
			best := asInt(a["bestLegalTier"])
			if tier >= 4 && best > 0 && tier > best {
				ok = true
				break
			}
		}
		if !ok {
			t.Fatalf("%s must parse as T4+ vs ilvl 84+ top tier, got %#v", normalizeEquipmentSlot(it.Slot), row)
		}
		flagged = append(flagged, normalizeEquipmentSlot(it.Slot))
	}
	got := midLowTierRareSlots(snap)
	for _, want := range flagged {
		found := false
		for _, s := range got {
			if s == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("midLowTierRareSlots missing %s, got %v", want, got)
		}
	}
	lines := endgameHeadroomLines(snap, LiveCalc{Available: true, DPS: 3263.73, FireRes: 200, ColdRes: 180, LightningRes: 164})
	blob := fmt.Sprintf("%v", lines)
	if !strings.Contains(blob, "含中低階詞綴") {
		t.Fatalf("Lv.90+ headroom must list mid-low tiers, got %v", lines)
	}
	if !strings.Contains(blob, "Weapon 1") || !strings.Contains(blob, "Body Armour") || !strings.Contains(blob, "Ring 1") {
		t.Fatalf("headroom must name Weapon 1 / Body Armour / Ring 1, got %v", lines)
	}
	if !strings.Contains(blob, "全 T1 詞綴") {
		t.Fatalf("headroom must tell the agent not to claim 全 T1 詞綴, got %v", lines)
	}
	if !strings.Contains(blob, "T1 可到") && !strings.Contains(blob, "→ T1") {
		t.Fatalf("lowTierRares must include concrete T1 upgrade lines, got %v", lines)
	}
	if !strings.Contains(blob, "increased Physical Damage") {
		t.Fatalf("weapon T1 upgrade must name a legal physical roll, got %v", lines)
	}
	if !strings.Contains(blob, "maximum Life") {
		t.Fatalf("ring T1 upgrade must name a legal life roll, got %v", lines)
	}
	if !strings.Contains(blob, "平行 webpob_edit_equipment") {
		t.Fatalf("lowTierRares must tell the agent to batch-upgrade, got %v", lines)
	}
	probs := stageSetupProblems(snap)
	for _, p := range probs {
		if strings.Contains(p, "中低階") || strings.Contains(p, "T4") || strings.Contains(p, "全 T1") {
			t.Fatalf("low-tier rares must stay facts, not compliant=false, got %v", probs)
		}
	}
}

func TestNearFullLeftoverPassivesAreNotSparseCompliance(t *testing.T) {
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      60,
		Nodes:      dummyPassiveIDs(73),
	}
	paid := ascendancyNodeIDs("Witchhunter", true)
	if len(paid) < 6 {
		t.Fatalf("need 6 paid Witchhunter nodes, got %d", len(paid))
	}
	snap.Nodes = append(snap.Nodes, paid[:6]...)
	if displayedPassiveCount(snap) != 73 {
		t.Fatalf("fixture passives %d want 73", displayedPassiveCount(snap))
	}
	for _, p := range stageSetupProblems(snap) {
		if strings.Contains(p, "還不到這階段預算的一半") || strings.Contains(p, "還沒點天賦") {
			t.Fatalf("73/75 must remain compliant on the tree, got %v", stageSetupProblems(snap))
		}
	}
}

func TestAffixAboveDeclaredItemLevelRefused(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Amulet",
		"base":   "Gold Amulet",
		"rarity": "Rare",
		"lines":  []any{"Item Level: 20", "+150 to maximum Life"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("T1 life needing ilvl 80 must not write on Item Level 20, got %#v", out)
	}
	if asString(out["reason"]) != "affixTooHighIlvl" {
		t.Fatalf("reason=%q out=%#v", asString(out["reason"]), out)
	}
	if asInt(out["legalIlvlCap"]) != 20 {
		t.Fatalf("legalIlvlCap must be the item's ilvl 20, got %#v", out)
	}
	if asInt(out["requiredItemLevel"]) < 21 {
		t.Fatalf("requiredItemLevel must exceed the cap, got %#v", out)
	}
	blob := asString(out["detailTw"]) + asString(out["hint"]) + fmt.Sprint(out["legalRolled"]) + asString(out["legalRange"])
	if !strings.Contains(blob, "20") {
		t.Fatalf("affixTooHighIlvl must name the legal ilvl cap, got %s %#v", blob, out)
	}
	if asInt(out["bestLegalTier"]) <= 0 && asString(out["legalRange"]) == "" && len(asStrings(out["legalRolled"])) == 0 {
		t.Fatalf("must include highest legal tier, range, or rolled example, got %#v", out)
	}
}

func TestTooManySuffixesNamesIllegalAndLegalWithoutChoosingItem(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Amulet",
		"base":   "Gold Amulet",
		"rarity": "Rare",
		"lines": []any{
			"+12% to Fire Resistance",
			"+12% to Cold Resistance",
			"+12% to Lightning Resistance",
			"+12% to Chaos Resistance",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("4 suffixes must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "tooManySuffixes" {
		t.Fatalf("reason=%q want tooManySuffixes, got %#v", asString(out["reason"]), out)
	}
	illegal := asStrings(out["illegalSuffixes"])
	if len(illegal) == 0 {
		illegal = asStrings(out["illegalLines"])
	}
	if len(illegal) == 0 {
		t.Fatalf("must name the extra illegal suffix, got %#v", out)
	}
	detail := asString(out["detailTw"]) + " " + asString(out["hint"])
	if !strings.Contains(detail, illegal[0]) {
		t.Fatalf("failure must quote the illegal suffix %q, got %s", illegal[0], detail)
	}
	if !strings.Contains(detail, "合法") && asInt(out["limit"]) != 3 && asInt(out["legalCount"]) != 3 {
		t.Fatalf("must say what would be legal (3 suffixes), got %#v", out)
	}
	if asString(out["chosenItem"]) != "" || asString(out["writeThis"]) != "" {
		t.Fatalf("host must not choose the item, got %#v", out)
	}
	legal := asStrings(out["legalSuffixes"])
	if len(legal) == 0 {
		t.Fatalf("must list legalSuffixes examples, got %#v", out)
	}
}

func TestLegalRolledRanksByStatFamilyNotMinion(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	ring := LookupItemBase("Gold Ring")
	if ring == nil {
		ring = LookupItemBase("Ruby Ring")
	}
	if ring == nil {
		t.Fatal("need a ring base for legalRolled ranking")
	}
	belt := LookupItemBase("Rawhide Belt")
	if belt == nil {
		belt = LookupItemBase("Wide Belt")
	}
	if belt == nil {
		t.Fatal("need a belt base for legalRolled ranking")
	}
	assertNoMinionLead := func(t *testing.T, base *ItemBase, refused string, wantSub ...string) {
		t.Helper()
		got := legalRolledAffixesOnBaseAtLevel(base, refused, 3, 99)
		if len(got) == 0 {
			t.Fatalf("%s refused %q: expected legalRolled examples", base.Name, refused)
		}
		blob := strings.ToLower(strings.Join(got, " | "))
		if strings.Contains(blob, "minion") {
			t.Fatalf("%s refused %q must not lead with Minion mods, got %v", base.Name, refused, got)
		}
		if len(wantSub) == 0 {
			return
		}
		found := false
		for _, w := range wantSub {
			if strings.Contains(blob, strings.ToLower(w)) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%s refused %q legalRolled=%v want one of %v", base.Name, refused, got, wantSub)
		}
	}
	assertNoMinionLead(t, ring, "+200 to maximum Life", "life")
	assertNoMinionLead(t, ring, "+45% to Lightning Resistance", "lightning", "resistance")
	assertNoMinionLead(t, ring, "+45% to Fire Resistance", "fire", "resistance")
	assertNoMinionLead(t, belt, "+200 to maximum Life", "life")
	assertNoMinionLead(t, belt, "+45% to Chaos Resistance", "chaos", "resistance")
	assertNoMinionLead(t, ring, "20% increased Attack Speed", "attack speed", "life", "resistance", "strength", "dexterity", "intelligence")
	generic := legalRolledAffixesOnBaseAtLevel(ring, "105% increased Armour and Evasion", 3, 99)
	if len(generic) == 0 {
		t.Fatal("fallback legalRolled must still return high-value combat/defense rolls")
	}
	if strings.Contains(strings.ToLower(strings.Join(generic, " ")), "minion") {
		t.Fatalf("non-minion fallback must not lead with Minion mods, got %v", generic)
	}

	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Ring 1",
		"base":   ring.Name,
		"name":   "假生命戒",
		"rarity": "Rare",
		"lines":  []any{"+200 to maximum Life"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) && asString(out["reason"]) == "" {
		// +200 life may be legal on some rings; try a clearly unobtainable minion-unrelated line.
		out, err = sess.Call(ToolEditEquipment, map[string]any{
			"slot":   "Ring 1",
			"base":   ring.Name,
			"name":   "假混合戒",
			"rarity": "Rare",
			"lines":  []any{"105% increased Armour and Evasion"},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if asString(out["reason"]) != "unobtainableAffix" && asString(out["reason"]) != "affixTooHighIlvl" {
		t.Fatalf("reason=%q want unobtainableAffix, got %#v", asString(out["reason"]), out)
	}
	rolled := strings.ToLower(fmt.Sprint(out["legalRolled"]))
	if rolled == "" || rolled == "<nil>" || rolled == "[]" {
		t.Fatalf("unobtainableAffix must include legalRolled, got %#v", out)
	}
	if strings.Contains(rolled, "minion") {
		t.Fatalf("ring legalRolled must not poison with Minion mods, got %s", rolled)
	}
}

func TestLegalSuffixExamplesCoverFireColdAndLightning(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	bases := []string{"Gold Amulet", "Ruby Ring", "Gold Ring", "Rawhide Belt", "Gladiatorial Helm", "Vaal Cuirass"}
	checked := 0
	for _, name := range bases {
		base := LookupItemBase(name)
		if base == nil {
			continue
		}
		pool := catalogSuffixResistExamples(base, 99)
		if pool["fire"] == "" || pool["cold"] == "" || pool["lightning"] == "" {
			t.Fatalf("%s legal suffix pool missing Fire/Cold/Lightning: %#v", name, pool)
		}
		row := map[string]any{}
		attachLegalAffixExamples(row, base, 99)
		sfx, _ := row["legalSuffixes"].([]string)
		blob := strings.Join(sfx, "\n")
		for _, want := range []string{"Fire Resistance", "Cold Resistance", "Lightning Resistance"} {
			if !strings.Contains(blob, want) {
				t.Errorf("%s legalSuffixes missing %s (pool has it): %#v", name, want, sfx)
			}
		}
		if pool["chaos"] != "" && !strings.Contains(blob, "Chaos Resistance") {
			t.Errorf("%s legal suffix pool has Chaos Resistance but examples omit it: %#v", name, sfx)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("need at least one armour/jewellery base with a legal suffix pool")
	}
}

func TestLegalSuffixExamplesSkipCappedElementalResists(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	calc := LiveCalc{Available: true, Life: 2500, FireRes: 75, ColdRes: 80, LightningRes: 75, ChaosRes: 0}
	bases := []string{"Gold Amulet", "Ruby Ring", "Gold Ring", "Rawhide Belt", "Gladiatorial Helm", "Vaal Cuirass", "Siege Crossbow"}
	checked := 0
	for _, name := range bases {
		base := LookupItemBase(name)
		if base == nil {
			continue
		}
		row := map[string]any{}
		attachLegalAffixExamplesCalc(row, base, 99, calc)
		sfx, _ := row["legalSuffixes"].([]string)
		if len(sfx) == 0 {
			t.Fatalf("%s legalSuffixes empty when elemental resists are already capped", name)
		}
		blob := strings.Join(sfx, "\n")
		for _, banned := range []string{"Fire Resistance", "Cold Resistance", "Lightning Resistance"} {
			if strings.Contains(blob, banned) {
				t.Errorf("%s legalSuffixes must not lead with capped %s: %#v", name, banned, sfx)
			}
		}
		pool := catalogSuffixResistExamples(base, 99)
		if pool["chaos"] != "" && !strings.Contains(blob, "Chaos Resistance") {
			t.Errorf("%s capped-ele examples must still list Chaos Resistance: %#v", name, sfx)
		}
		lead := strings.ToLower(blob)
		if !strings.Contains(lead, "chaos resistance") &&
			!strings.Contains(lead, "attack speed") &&
			!strings.Contains(lead, "critical") &&
			!strings.Contains(lead, "accuracy") &&
			!strings.Contains(lead, "damage") &&
			!strings.Contains(lead, "strength") &&
			!strings.Contains(lead, "dexterity") &&
			!strings.Contains(lead, "intelligence") &&
			!strings.Contains(lead, "all attributes") {
			t.Errorf("%s capped-ele examples must lead with chaos/attack speed/crit/attributes/accuracy/damage, got %#v", name, sfx)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("need at least one base to rank capped-ele suffix examples")
	}
}

func TestLegalSuffixExamplesStillLeadMissingElemental(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	calc := LiveCalc{Available: true, Life: 2500, FireRes: 75, ColdRes: 75, LightningRes: 20, ChaosRes: 10}
	base := LookupItemBase("Gold Amulet")
	if base == nil {
		t.Fatal("Gold Amulet missing from catalog")
	}
	row := map[string]any{}
	attachLegalAffixExamplesCalc(row, base, 99, calc)
	sfx, _ := row["legalSuffixes"].([]string)
	blob := strings.Join(sfx, "\n")
	if !strings.Contains(blob, "Lightning Resistance") {
		t.Fatalf("missing lightning must still lead with Lightning Resistance, got %#v", sfx)
	}
	if strings.Contains(blob, "Fire Resistance") || strings.Contains(blob, "Cold Resistance") {
		t.Fatalf("capped fire/cold must not be re-listed when only lightning is missing, got %#v", sfx)
	}
}
