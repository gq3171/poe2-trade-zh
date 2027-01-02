package webpob

import (
	"fmt"
	"strings"
	"testing"
)

func TestGenericCrossbowAndHelmetResolveToRealBases(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "ExplosiveGrenadePlayer",
		"level":      99,
		"equipment": []any{
			map[string]any{"slot": "Weapon 1", "rarity": "Rare", "name": "爆炸擲彈弩", "base": "十字弓"},
			map[string]any{"slot": "Helmet", "rarity": "Rare", "name": "精兵之冠", "base": "頭盔", "lines": []any{"+80 最大生命"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("new_build: %v", out)
	}
	resolved := asWarningMaps(out["resolvedBases"])
	if len(resolved) < 2 {
		t.Fatalf("resolvedBases must report both auto-mapped slots: %#v", out["resolvedBases"])
	}
	warns := asWarningMaps(out["itemWarnings"])
	if len(warns) == 0 {
		t.Fatalf("itemWarnings must explain the generic bases: %#v", out["itemWarnings"])
	}

	live := sess.live()
	var weapon, helm Item
	for _, it := range live.Items {
		switch normalizeEquipmentSlot(it.Slot) {
		case "Weapon 1":
			weapon = it
		case "Helmet":
			helm = it
		}
	}
	wBase := LookupItemBase(itemDeclaredBase(weapon.Lines))
	if wBase == nil || wBase.Type != "Crossbow" || wBase.WeaponMin <= 0 || wBase.AttackSpeed <= 0 {
		t.Fatalf("十字弓 must resolve to a real Crossbow with weapon damage, got %q (%+v) lines=%q",
			itemDeclaredBase(weapon.Lines), wBase, strings.Join(weapon.Lines, "\n"))
	}
	hBase := LookupItemBase(itemDeclaredBase(helm.Lines))
	if hBase == nil || hBase.Type != "Helmet" || (hBase.Armour+hBase.Evasion+hBase.EnergyShield) <= 0 {
		t.Fatalf("精兵頭盔 must resolve to a real Helmet with armour/evasion/ES, got %q (%+v) lines=%q",
			itemDeclaredBase(helm.Lines), hBase, strings.Join(helm.Lines, "\n"))
	}
	if strings.Contains(strings.Join(weapon.Lines, "\n"), "\n十字弓\n") || itemDeclaredBase(weapon.Lines) == "十字弓" {
		t.Fatalf("generic 十字弓 must not remain in item text: %q", weapon.Lines)
	}
	if itemDeclaredBase(helm.Lines) == "頭盔" {
		t.Fatalf("generic 頭盔 must not remain: %q", helm.Lines)
	}

	xml := RenderXML(live)
	if lost := xmlReadBackLost(live, xml); len(lost) > 0 {
		t.Fatalf("BuildXML/RenderXML round-trip dropped %v\n%s", lost, xml)
	}
	parsed := ParseSnapshot(xml)
	if itemsDiffer(live.Items, parsed.Items) {
		t.Fatalf("ParseSnapshot items must match written snapshot\nlive=%+v\nparsed=%+v", live.Items, parsed.Items)
	}

	edit, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot": "Helmet",
		"name": "精兵之冠",
		"base": "頭盔",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(edit["ok"]) || asString(edit["reason"]) != "unknownBase" {
		t.Fatalf("edit_equipment generic 頭盔 must be refused unknownBase, got %#v", edit)
	}
	if len(asWarningMaps(edit["suggestedBases"])) < 3 {
		t.Fatalf("edit_equipment generic 頭盔 must suggest concrete Helmet bases, got %#v", edit["suggestedBases"])
	}
}

func TestUnknownInventedBaseIsNotReplacedWithEndgame(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{ClassName: "Mercenary", Ascendancy: "Witchhunter", Level: 12, Skills: []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer"}}}}})

	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot": "Weapon 1",
		"name": "漂流木十字弓",
		"base": "Driftwood Crossbow",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("Driftwood Crossbow must not be written: %#v", out)
	}
	if asString(out["reason"]) != "unknownBase" {
		t.Fatalf("reason=%v want unknownBase, out=%#v", out["reason"], out)
	}
	blob := asString(out["detailTw"]) + fmt.Sprint(out["suggestedBases"])
	for _, want := range []string{"Makeshift Crossbow", "Tense Crossbow", "Sturdy Crossbow"} {
		if !strings.Contains(blob, want) {
			t.Fatalf("must name wearable crossbows, missing %s in %s %#v", want, blob, out["suggestedBases"])
		}
	}
	if strings.Contains(blob, "Siege Crossbow") && strings.Contains(asString(out["to"]), "Siege") {
		t.Fatalf("must not auto-replace with Siege Crossbow: %#v", out)
	}
	if w := slotItem(sess.live(), "Weapon 1"); itemSlotFilled(w) {
		if b := LookupItemBase(itemDeclaredBase(w.Lines)); b != nil && b.Name == "Siege Crossbow" {
			t.Fatalf("window must not hold Siege Crossbow after refused Driftwood: %q", w.Lines)
		}
	}

	helm, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot": "Helmet",
		"name": "生鏽頭巾",
		"base": "Rusted Coif",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(helm["ok"]) || asString(helm["reason"]) != "unknownBase" {
		t.Fatalf("Rusted Coif must be refused unknownBase, got %#v", helm)
	}
	if strings.Contains(fmt.Sprint(helm["suggestedBases"])+asString(helm["to"]), "Gladiatorial Helm") && asString(helm["to"]) == "Gladiatorial Helm" {
		t.Fatalf("must not auto-replace Rusted Coif with Gladiatorial Helm: %#v", helm)
	}
}

func TestUnknownGloveBaseAt99SuggestsEndgameNotCampaign(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer"}}}},
		Items: []Item{
			{Slot: "Gloves", Lines: []string{"Rarity: Rare", "厚實手套", "Stocky Mitts"}},
		},
	})
	args := map[string]any{
		"slot": "Gloves",
		"name": "瓦爾護手",
		"base": "Vaal Gauntlets",
	}
	out, err := sess.Call(ToolEditEquipment, args)
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("Vaal Gauntlets must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "unknownBase" {
		t.Fatalf("reason=%v want unknownBase, out=%#v", out["reason"], out)
	}
	blob := asString(out["detailTw"]) + asString(out["hint"]) + fmt.Sprint(out["suggestedBases"])
	endgame := false
	for _, want := range []string{"Blacksteel Gauntlets", "Vaal Wraps", "Vaal Mitts", "Vaal Gloves", "Massive Mitts", "Sirenscale Gloves"} {
		if strings.Contains(blob, want) {
			endgame = true
			break
		}
	}
	if !endgame {
		t.Fatalf("lv99 unknown gloves must suggest endgame bases, got %s %#v", blob, out["suggestedBases"])
	}
	for _, campaign := range []string{"Stocky Mitts", "Torn Gloves", "Golden Bracers", "Fists of Stone", "Gauze Wraps", "Suede Bracers", "Rope Cuffs", "Ringmail Gauntlets"} {
		if strings.Contains(fmt.Sprint(out["suggestedBases"]), campaign) {
			t.Fatalf("lv99 suggestedBases must not list campaign gloves %s: %#v", campaign, out["suggestedBases"])
		}
	}
	cur := asString(out["currentItem"])
	if !strings.Contains(cur, "Stocky Mitts") {
		t.Fatalf("refused write must show the equipped slot item, got %#v", out)
	}
	if strings.Contains(asString(out["hint"]), "abortStuck") || asString(out["reason"]) == "blockedWrites" {
		t.Fatalf("must not abort/block unknownBase, got %#v", out)
	}

	var last map[string]any
	for i := 0; i < 8; i++ {
		again, err := sess.Call(ToolEditEquipment, args)
		if err != nil {
			t.Fatalf("repeated unknownBase must still Call, i=%d err=%v", i, err)
		}
		if asString(again["reason"]) == "abortStuck" || asString(again["reason"]) == "blockedWrites" {
			t.Fatalf("must not abort/block repeated unknownBase, i=%d got %#v", i, again)
		}
		last = again
	}
	if !asBool(last["repeated"]) {
		t.Fatalf("repeated unknownBase must set repeated, got %#v", last)
	}
	if !strings.Contains(fmt.Sprint(last["suggestedBases"]), "Blacksteel Gauntlets") && !strings.Contains(fmt.Sprint(last["suggestedBases"]), "Vaal Wraps") && !strings.Contains(fmt.Sprint(last["suggestedBases"]), "Massive Mitts") {
		t.Fatalf("repeated unknownBase must still return endgame suggestedBases, got %#v", last["suggestedBases"])
	}
	if !strings.Contains(asString(last["currentItem"]), "Stocky Mitts") {
		t.Fatalf("repeated unknownBase must still name the current slot, got %#v", last)
	}
	text := sess.runMCPTool(ToolEditEquipment, args, "")
	if !strings.Contains(text, "Stocky Mitts") && !strings.Contains(text, "厚實") {
		t.Fatalf("tool text must name the equipped gloves, got %s", text)
	}
	if strings.Contains(text, "abortStuck") || strings.Contains(text, "blockedWrites") {
		t.Fatalf("tool text must not abort, got %s", text)
	}
}

func TestGenericCrossbowAtLevel12PicksWearableBase(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "ExplosiveGrenadePlayer",
		"level":      12,
		"equipment": []any{
			map[string]any{"slot": "Weapon 1", "rarity": "Rare", "name": "漂流木十字弓", "base": "十字弓"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("new_build: %#v", out)
	}
	w := slotItem(sess.live(), "Weapon 1")
	base := LookupItemBase(itemDeclaredBase(w.Lines))
	if base == nil || base.Type != "Crossbow" {
		t.Fatalf("十字弓 must resolve to a real Crossbow, got %q (%+v)", itemDeclaredBase(w.Lines), base)
	}
	if base.Level > 12 {
		t.Fatalf("level 12 must not receive req %d %s", base.Level, base.Name)
	}
	if base.Name == "Siege Crossbow" {
		t.Fatal("must not pick Siege Crossbow at level 12")
	}
	shown := ""
	for _, label := range jsonStrings(out["items"]) {
		if strings.HasPrefix(label, "Weapon 1:") {
			shown = label
		}
	}
	if !strings.Contains(shown, base.Name) {
		t.Fatalf("items must show the calculated base %s, got %q (items=%v)", base.Name, shown, out["items"])
	}
	if strings.Contains(shown, "漂流木") && !strings.Contains(shown, base.Name) {
		t.Fatalf("must not show only the rare name: %s", shown)
	}
}

func TestUnknownItemBasesReportedOnApplyAndCalc(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())

	apply, err := sess.Call(ToolApply, nil)
	if err != nil {
		t.Fatal(err)
	}
	unknown := asWarningMaps(apply["unknownItemBases"])
	if len(unknown) == 0 {
		t.Fatalf("apply must report unknownItemBases for generic Crossbow / invented helmet: %#v", apply)
	}
	blob := ""
	for _, u := range unknown {
		blob += asString(u["slot"]) + asString(u["base"])
	}
	if !strings.Contains(blob, "Weapon 1") && !strings.Contains(strings.ToLower(blob), "crossbow") {
		t.Fatalf("unknownItemBases should mention the generic weapon: %#v", unknown)
	}

	got, err := sess.Call(ToolCalc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(asWarningMaps(got["unknownItemBases"])) == 0 {
		t.Fatalf("webpob_calc must also report unknownItemBases: %#v", got)
	}
}

func TestLocalizedBaseMapsToCanonicalEnglish(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	got := LookupItemBase("攻城十字弓")
	if got == nil || got.Name != "Siege Crossbow" {
		t.Fatalf("zh-TW 攻城十字弓 must map to Siege Crossbow, got %+v", got)
	}
	if LookupItemBase("Siege Crossbow") == nil || LookupItemBase("Siege Crossbow").WeaponMin <= 0 {
		t.Fatal("Siege Crossbow must have weapon damage in embedded bases")
	}
	keep := LookupItemBase("Gold Amulet")
	if keep == nil || keep.Name != "Gold Amulet" {
		t.Fatalf("exact English base must stay: %+v", keep)
	}
}

func TestBootsBaseRefusedOnWrongSlots(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{ClassName: "Mercenary", Ascendancy: "Witchhunter", Level: 12, Skills: []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer"}}}}})
	for _, slot := range []string{"Helmet", "Body Armour", "Belt", "Ring 2", "Amulet"} {
		out, err := sess.Call(ToolEditEquipment, map[string]any{
			"slot": slot,
			"name": "粗製" + slot,
			"base": "Rough Greaves",
		})
		if err != nil {
			t.Fatal(err)
		}
		if asBool(out["ok"]) {
			t.Fatalf("Rough Greaves must not write to %s: %#v", slot, out)
		}
		if asString(out["reason"]) != "wrongSlot" {
			t.Fatalf("%s reason=%v want wrongSlot, out=%#v", slot, out["reason"], out)
		}
		if it := slotItem(sess.live(), slot); itemSlotFilled(it) {
			t.Fatalf("%s must stay empty after refused Rough Greaves, got %q", slot, it.Lines)
		}
	}
	ok, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot": "Boots",
		"name": "粗製脛甲",
		"base": "Rough Greaves",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(ok["ok"]) {
		t.Fatalf("Rough Greaves must still write to Boots: %#v", ok)
	}
}

func TestCampaignGearFlaggedAfterEditLevel99(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      12,
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer"}}}},
		Items: []Item{
			{Slot: "Boots", Lines: []string{"Rarity: RARE", "粗製脛甲", "Rough Greaves"}},
			{Slot: "Weapon 1", Lines: []string{"Rarity: RARE", "拼湊十字弓", "Makeshift Crossbow"}},
		},
	})
	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 99})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_level 99: %#v", out)
	}
	blob := fmt.Sprint(out["campaignGear"]) + asString(out["hint"])
	if !strings.Contains(blob, "Rough Greaves") || !strings.Contains(blob, "Makeshift Crossbow") {
		t.Fatalf("campaign leftover must be named, got %#v", out)
	}
	if !strings.Contains(asString(out["hint"]), "終局底材") {
		t.Fatalf("hint must tell the model to replace campaign gear before gems: %#v", out)
	}
}


func TestGenericBaseRefusedOnEditEquipmentAllRarities(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}

	// Lv.1: generic Crossbow with rarity NORMAL must be rejected with concrete level-legal Crossbow bases.
	h1 := NewHub()
	s1 := h1.ensureMCP()
	s1.setSnap(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      1,
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer"}}}},
	})
	out1, err := s1.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"rarity": "NORMAL",
		"base":   "Crossbow",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out1["ok"]) || asString(out1["reason"]) != "unknownBase" {
		t.Fatalf("Lv.1 NORMAL Crossbow must be refused unknownBase, got %#v", out1)
	}
	sugg1 := asWarningMaps(out1["suggestedBases"])
	if len(sugg1) == 0 || len(sugg1) > 5 {
		t.Fatalf("Lv.1 suggestedBases count=%d want 1..5, got %#v", len(sugg1), sugg1)
	}
	foundMakeshift := false
	for _, row := range sugg1 {
		if asInt(row["level"]) > 1 {
			t.Fatalf("Lv.1 suggested base exceeds level 1: %#v", row)
		}
		if asString(row["name"]) == "Makeshift Crossbow" {
			foundMakeshift = true
			if asString(row["zhTw"]) == "" {
				t.Fatalf("suggested base must include zhTw: %#v", row)
			}
		}
	}
	if !foundMakeshift {
		t.Fatalf("Lv.1 suggestedBases must include Makeshift Crossbow, got %#v", sugg1)
	}
	if w := slotItem(s1.live(), "Weapon 1"); itemSlotFilled(w) {
		t.Fatalf("Weapon 1 must remain empty after refused generic Crossbow, got %q", w.Lines)
	}

	// Generic armour/weapon classes across NORMAL, MAGIC, RARE must all be refused.
	for _, tc := range []struct {
		slot, base, rarity string
	}{
		{"Helmet", "Helmet", "NORMAL"},
		{"Body Armour", "Body Armour", "MAGIC"},
		{"Gloves", "Gloves", "RARE"},
		{"Boots", "Boots", "NORMAL"},
	} {
		res, err := s1.Call(ToolEditEquipment, map[string]any{
			"slot":   tc.slot,
			"rarity": tc.rarity,
			"base":   tc.base,
		})
		if err != nil {
			t.Fatal(err)
		}
		if asBool(res["ok"]) || asString(res["reason"]) != "unknownBase" {
			t.Fatalf("generic %s (%s) must be refused unknownBase, got %#v", tc.base, tc.rarity, res)
		}
	}

	// Valid real base with rarity NORMAL (English & zh-TW) must succeed and keep single-line NORMAL header.
	okEn, err := s1.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"rarity": "NORMAL",
		"base":   "Makeshift Crossbow",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(okEn["ok"]) {
		t.Fatalf("valid NORMAL Makeshift Crossbow must succeed, got %#v", okEn)
	}
	_, _ = s1.Call(ToolEditEquipment, map[string]any{"slot": "Weapon 1", "remove": true})
	okZh, err := s1.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"rarity": "NORMAL",
		"base":   "臨時十字弓",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(okZh["ok"]) {
		t.Fatalf("valid NORMAL zh-TW 臨時十字弓 must succeed, got %#v", okZh)
	}
	w1 := slotItem(s1.live(), "Weapon 1")
	_, headers, _ := itemHeaderParts(w1.Lines)
	if len(headers) != 1 || headers[0] != "Makeshift Crossbow" {
		t.Fatalf("NORMAL item must keep single canonical header [Makeshift Crossbow], got lines=%q", w1.Lines)
	}

	// Lv.60: generic Crossbow with rarity NORMAL must be rejected with 3..5 level-legal Crossbow bases including reqStr/reqDex.
	h60 := NewHub()
	s60 := h60.ensureMCP()
	s60.setSnap(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      60,
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer"}}}},
	})
	out60, err := s60.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"rarity": "NORMAL",
		"base":   "Crossbow",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out60["ok"]) || asString(out60["reason"]) != "unknownBase" {
		t.Fatalf("Lv.60 NORMAL Crossbow must be refused unknownBase, got %#v", out60)
	}
	sugg60 := asWarningMaps(out60["suggestedBases"])
	if len(sugg60) < 3 || len(sugg60) > 5 {
		t.Fatalf("Lv.60 suggestedBases count=%d want 3..5, got %#v", len(sugg60), sugg60)
	}
	hasAttrReq := false
	for _, row := range sugg60 {
		if asInt(row["level"]) > 60 {
			t.Fatalf("Lv.60 suggested base exceeds level 60: %#v", row)
		}
		if asString(row["zhTw"]) == "" {
			t.Fatalf("Lv.60 suggested base must include zhTw: %#v", row)
		}
		if asInt(row["reqStr"]) > 0 || asInt(row["reqDex"]) > 0 {
			hasAttrReq = true
		}
	}
	if !hasAttrReq {
		t.Fatalf("Lv.60 suggested Crossbow bases must include reqStr/reqDex, got %#v", sugg60)
	}
}

func TestSuggestedBasesBySlotOnNewBuildAndEditLevel(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	nb, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
		"level":      99,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(nb["ok"]) {
		t.Fatalf("new_build failed: %#v", nb)
	}
	bySlot99, ok := nb["suggestedBasesBySlot"].(map[string][]string)
	if !ok || len(bySlot99["Weapon 1"]) == 0 || len(bySlot99["Helmet"]) == 0 || len(bySlot99["Body Armour"]) == 0 {
		t.Fatalf("expected suggestedBasesBySlot on new_build, got %#v", nb["suggestedBasesBySlot"])
	}
	for _, slot := range []string{"Weapon 1", "Helmet", "Body Armour", "Gloves", "Boots", "Belt", "Amulet", "Ring 1"} {
		if len(bySlot99[slot]) == 0 {
			t.Fatalf("new_build suggestedBasesBySlot missing slot %s: %#v", slot, bySlot99)
		}
		b := LookupItemBase(bySlot99[slot][0])
		if b == nil || b.Level > 99 {
			t.Fatalf("new_build suggested invalid base %q for %s: %#v", bySlot99[slot][0], slot, b)
		}
	}

	for _, lv := range []int{1, 12, 30} {
		out, err := sess.Call(ToolEditLevel, map[string]any{"level": lv})
		if err != nil {
			t.Fatal(err)
		}
		if !asBool(out["ok"]) {
			t.Fatalf("edit_level %d failed: %#v", lv, out)
		}
		bySlot, ok := out["suggestedBasesBySlot"].(map[string][]string)
		if !ok || len(bySlot["Weapon 1"]) == 0 || len(bySlot["Helmet"]) == 0 {
			t.Fatalf("expected suggestedBasesBySlot on edit_level %d, got %#v", lv, out["suggestedBasesBySlot"])
		}
		for slot, names := range bySlot {
			for _, name := range names {
				b := LookupItemBase(name)
				if b == nil {
					t.Fatalf("lv%d %s suggested unknown base %q", lv, slot, name)
				}
				if b.Level > lv {
					t.Fatalf("lv%d %s suggested base %q requires level %d", lv, slot, name, b.Level)
				}
			}
		}
	}
}
