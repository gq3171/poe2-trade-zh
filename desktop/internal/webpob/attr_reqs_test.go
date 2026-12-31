package webpob

import (
	"testing"
)

func TestItemFlatAttributesCountDecimalMidpoints(t *testing.T) {
	str, dex, intel := itemFlatAttributesFloat([]string{"+10.5 to Strength"})
	if str != 10.5 || dex != 0 || intel != 0 {
		t.Fatalf("+10.5 to Strength got str=%v dex=%v int=%v", str, dex, intel)
	}
	str, dex, intel = itemFlatAttributesFloat([]string{"+10.5 to Dexterity"})
	if dex != 10.5 {
		t.Fatalf("+10.5 to Dexterity got dex=%v", dex)
	}
	str, dex, intel = itemFlatAttributesFloat([]string{"+6.5 to all Attributes"})
	if str != 6.5 || dex != 6.5 || intel != 6.5 {
		t.Fatalf("+6.5 to all Attributes got str=%v dex=%v int=%v", str, dex, intel)
	}
	strI, _, _ := itemFlatAttributes([]string{"+10.5 to Strength"})
	if strI != 10 {
		t.Fatalf("single-item floor of 10.5 must be 10, got %d", strI)
	}
}

func TestEstimatedAttributesAccumulateDecimalThenFloor(t *testing.T) {
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     12,
		Items: []Item{
			{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "起步弩", "NoSuchWeaponBaseXYZ", "+10.5 to Strength"}},
			{Slot: "Body Armour", Lines: []string{"Rarity: Rare", "起步甲", "NoSuchArmourBaseXYZ", "+10.5 to Strength"}},
		},
	}
	str, _, _ := estimatedCharacterAttributes(snap)
	if str != 32 {
		t.Fatalf("mercenary 11 + 10.5 + 10.5 must floor to 32 (PoB), got %d", str)
	}

	all := Snapshot{
		ClassName: "Mercenary",
		Level:     12,
		Items: []Item{
			{Slot: "Helmet", Lines: []string{"Rarity: Rare", "頭盔", "NoSuchHelmetBaseXYZ", "+6.5 to all Attributes"}},
		},
	}
	str, dex, intel := estimatedCharacterAttributes(all)
	if str != 17 || dex != 17 || intel != 13 {
		t.Fatalf("11/11/7 + 6.5 all attrs must floor to 17/17/13, got %d/%d/%d", str, dex, intel)
	}
}
