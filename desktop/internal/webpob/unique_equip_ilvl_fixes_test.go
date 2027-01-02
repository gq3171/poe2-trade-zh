package webpob

import (
	"strings"
	"testing"
)

func TestCanonicalUniqueMissingFromBasesCatalogEquipsCleanly(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("LoadGemCatalogFromDisk: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("LoadBaseCatalogFromDisk: %v", err)
	}
	if LookupItemBase("Loaded Belt") != nil {
		t.Skip("Loaded Belt is now in poe2-bases.json")
	}

	s := &MCPSession{}
	s.setSnap(Snapshot{
		ClassName: "Mercenary",
		Level:     99,
	})

	// Equipping Belmund's Bandolier (base: Loaded Belt) in Belt must succeed without unknownBase.
	res := s.toolEditEquipment(map[string]any{
		"slot":   "Belt",
		"rarity": "UNIQUE",
		"name":   "Belmund's Bandolier",
		"base":   "Loaded Belt",
	})
	if !asBool(res["ok"]) {
		t.Fatalf("expected Belmund's Bandolier to equip cleanly in Belt, got: %#v", res)
	}

	// Wrong slot must still be rejected as wrongSlot.
	wrong := s.toolEditEquipment(map[string]any{
		"slot":   "Helmet",
		"rarity": "UNIQUE",
		"name":   "Belmund's Bandolier",
		"base":   "Loaded Belt",
	})
	if asBool(wrong["ok"]) || asString(wrong["reason"]) != "wrongSlot" {
		t.Fatalf("expected wrongSlot for Belmund's Bandolier in Helmet, got: %#v", wrong)
	}
}

func TestEquippedUniqueEffectsAndMainSkillBaseFacts(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("LoadGemCatalogFromDisk: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("LoadBaseCatalogFromDisk: %v", err)
	}

	s := &MCPSession{}
	s.setSnap(Snapshot{
		ClassName:       "Mercenary",
		Level:           99,
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{
				Slot: "Weapon 1",
				Gems: []Gem{
					{SkillID: "poe2_explosivegrenade", NameSpec: "Explosive Grenade", Level: 20, Quality: 20},
				},
			},
		},
	})
	eq := s.toolEditEquipment(map[string]any{
		"slot":   "Belt",
		"rarity": "UNIQUE",
		"name":   "Belmund's Bandolier",
		"base":   "Loaded Belt",
	})
	if !asBool(eq["ok"]) {
		t.Fatalf("equip unique failed: %#v", eq)
	}

	out := map[string]any{}
	snap := s.live()
	attachEquippedUniqueEffects(out, snap)
	attachMainSkillBaseFacts(out, snap)

	uRows, ok := out["equippedUniqueEffects"].([]map[string]any)
	if !ok || len(uRows) != 1 {
		t.Fatalf("expected 1 equippedUniqueEffects row, got: %#v", out["equippedUniqueEffects"])
	}
	if asString(uRows[0]["base"]) != "Loaded Belt" {
		t.Fatalf("unexpected unique base: %#v", uRows[0])
	}
	mods, _ := uRows[0]["mods"].([]string)
	if len(mods) == 0 {
		t.Fatalf("expected official mods on equippedUniqueEffects, got: %#v", uRows[0])
	}

	msFacts, ok := out["mainSkillBaseFacts"].(map[string]any)
	if !ok {
		t.Fatalf("expected mainSkillBaseFacts map, got: %#v", out["mainSkillBaseFacts"])
	}
	if cd, _ := msFacts["baseCooldownSec"].(float64); cd != 5 {
		t.Fatalf("expected Explosive Grenade baseCooldownSec=5, got %v (full: %#v)", cd, msFacts)
	}
	convs, _ := msFacts["damageConversions"].([]string)
	if len(convs) == 0 || !strings.Contains(strings.ToLower(convs[0]), "fire") {
		t.Fatalf("expected Fire damage conversion on Explosive Grenade, got: %#v", msFacts)
	}
}

func TestItemLevelDowngradeIsNotNoOp(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("LoadGemCatalogFromDisk: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("LoadBaseCatalogFromDisk: %v", err)
	}

	s := &MCPSession{}
	s.setSnap(Snapshot{
		ClassName: "Mercenary",
		Level:     99,
	})
	// Equip a unique at Lv.99 (gets Item Level: 99).
	res99 := s.toolEditEquipment(map[string]any{
		"slot":   "Belt",
		"rarity": "UNIQUE",
		"name":   "Belmund's Bandolier",
		"base":   "Loaded Belt",
	})
	if !asBool(res99["ok"]) {
		t.Fatalf("Lv.99 equip failed: %#v", res99)
	}
	if got := itemDeclaredItemLevel(slotItem(s.live(), "Belt")); got != 99 {
		t.Fatalf("expected ilvl 99 at Lv.99, got %d", got)
	}

	// Downgrade character to Lv.90 and re-write the same unique to clamp ilvl -> 90.
	snap90 := s.live()
	snap90.Level = 90
	s.setSnap(snap90)

	res90 := s.toolEditEquipment(map[string]any{
		"slot":   "Belt",
		"rarity": "UNIQUE",
		"name":   "Belmund's Bandolier",
		"base":   "Loaded Belt",
	})
	if !asBool(res90["ok"]) {
		t.Fatalf("expected Lv.90 ilvl downgrade to succeed (not noop), got: %#v", res90)
	}
	if got := itemDeclaredItemLevel(slotItem(s.live(), "Belt")); got != 90 {
		t.Fatalf("expected ilvl 90 after downgrade, got %d", got)
	}

	// Repeating the exact same Lv.90 write IS a true no-op.
	resRepeat := s.toolEditEquipment(map[string]any{
		"slot":   "Belt",
		"rarity": "UNIQUE",
		"name":   "Belmund's Bandolier",
		"base":   "Loaded Belt",
	})
	if asBool(resRepeat["ok"]) || !asBool(resRepeat["noop"]) {
		t.Fatalf("expected identical Lv.90 repeat to be noop, got: %#v", resRepeat)
	}
}

func TestUnfulfilledAilmentBuffAndDeadDefenseAffixAndCampaignQuality(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("LoadGemCatalogFromDisk: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("LoadBaseCatalogFromDisk: %v", err)
	}

	// 1. Fire build running Herald of Thunder (needs Shock) & Herald of Plague (needs Poison).
	snap := Snapshot{
		ClassName:       "Mercenary",
		Level:           99,
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{Gems: []Gem{{SkillID: "poe2_explosivegrenade", NameSpec: "Explosive Grenade", Level: 20}}},
			{Gems: []Gem{{SkillID: "poe2_heraldofthunder", NameSpec: "Herald of Thunder", Level: 20}}},
			{Gems: []Gem{{SkillID: "poe2_heraldofplague", NameSpec: "Herald of Plague", Level: 20}}},
		},
		Items: []Item{
			{
				Slot: "Ring 1",
				Lines: []string{
					"Rarity: RARE",
					"Test Ring",
					"Biostatic Ring",
					"Item Level: 99",
					"--------",
					"+218 to Evasion Rating",
					"+100 to maximum Life",
				},
			},
			{
				Slot: "Body Armour",
				Lines: []string{
					"Rarity: RARE",
					"Test Mail",
					"Thane Mail",
					"Item Level: 99",
					"--------",
					"96% increased Armour and Evasion",
					"+200 to maximum Life",
				},
			},
		},
	}

	buffWarns := unfulfilledAilmentBuffWarnings(snap)
	if len(buffWarns) != 2 {
		t.Fatalf("expected 2 unfulfilledAilmentBuff warnings (Thunder + Plague), got %d: %#v", len(buffWarns), buffWarns)
	}

	// Adding a Lightning active skill satisfies Herald of Thunder, leaving only Herald of Plague.
	snapWithLight := cloneSnap(snap)
	snapWithLight.Skills = append(snapWithLight.Skills, SkillGroup{
		Gems: []Gem{{SkillID: "poe2_spark", NameSpec: "Spark", Level: 20}},
	})
	buffWarns2 := unfulfilledAilmentBuffWarnings(snapWithLight)
	if len(buffWarns2) != 1 || asString(buffWarns2[0]["need"]) != string(tokPoison) {
		t.Fatalf("expected only Poison unfulfilled after adding Spark, got: %#v", buffWarns2)
	}

	// 2. Dead defense affix: Evasion=0 with +218 Evasion on Ring 1 should warn,
	//    while hybrid "Armour and Evasion" on Body Armour should NOT warn when Armour > 0.
	deadWarns := deadDefenseAffixWarnings(snap, LiveCalc{
		Available:    true,
		Armour:       15000,
		Evasion:      0,
		EnergyShield: 200,
	})
	if len(deadWarns) != 1 {
		t.Fatalf("expected 1 deadDefenseAffix warning, got %d: %#v", len(deadWarns), deadWarns)
	}
	detail := asString(deadWarns[0]["detailTw"])
	if !strings.Contains(detail, "Ring 1") || strings.Contains(detail, "Body Armour") {
		t.Fatalf("expected Ring 1 pure Evasion flagged and Body Armour hybrid ignored, got: %s", detail)
	}

	// 3. Campaign Lv.60 Q20 gem triggers lowLevelProgression quality warning.
	snap60 := Snapshot{
		ClassName: "Mercenary",
		Level:     60,
		Skills: []SkillGroup{
			{Gems: []Gem{{SkillID: "poe2_heraldofash", NameSpec: "Herald of Ash", Level: 14, Quality: 20}}},
		},
	}
	lv60Warns := lowLevelGemProgressionWarnings(snap60)
	if len(lv60Warns) == 0 || !strings.Contains(asString(lv60Warns[0]["detailTw"]), "Q20") {
		t.Fatalf("expected Lv.60 Q20 quality warning, got: %#v", lv60Warns)
	}

	// 4. Roman-numeral support with tier=0 in poe2-gems.json (Adhesive Grenades III) is caught at Lv.1.
	info := LookupGem("Adhesive Grenades III")
	if info == nil {
		t.Fatalf("expected Adhesive Grenades III in gem catalog")
	}
	if !skillGemUnlockTooHigh(info, 1) {
		t.Fatalf("expected Adhesive Grenades III to be flagged too high for Lv.1 (effectiveSupportTier=%d)", effectiveSupportTier(info))
	}
}
