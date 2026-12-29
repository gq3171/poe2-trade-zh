package webpob

import (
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
			map[string]any{"slot": "Helmet", "rarity": "Rare", "name": "精兵之冠", "base": "精兵頭盔", "lines": []any{"+80 最大生命"}},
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
	if itemDeclaredBase(helm.Lines) == "精兵頭盔" {
		t.Fatalf("invented 精兵頭盔 must not remain: %q", helm.Lines)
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
		"base": "精兵頭盔",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(edit["ok"]) {
		t.Fatalf("edit_equipment: %v", edit)
	}
	if len(asWarningMaps(edit["resolvedBases"])) == 0 {
		t.Fatalf("edit_equipment must also report resolvedBases: %#v", edit)
	}
	helmBase := ""
	for _, it := range sess.live().Items {
		if normalizeEquipmentSlot(it.Slot) == "Helmet" {
			helmBase = itemDeclaredBase(it.Lines)
		}
	}
	if LookupItemBase(helmBase) == nil {
		t.Fatalf("edit_equipment 精兵頭盔 must still resolve, got %q", helmBase)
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
