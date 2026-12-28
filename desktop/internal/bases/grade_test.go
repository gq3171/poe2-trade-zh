package bases

import "testing"

func intPtr(n int) *int { return &n }

func TestGradeRuneforgedHighIlvlIsKeep(t *testing.T) {
	g := GradeItem(Item{BaseType: "符鍛重革腰帶", EnBaseType: "Runeforged Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(82)})
	if !g.Keep || g.Tier != TierRuneforged {
		t.Fatalf("grade = %+v", g)
	}
}

func TestGradeRunemasteredIsKeep(t *testing.T) {
	g := GradeItem(Item{BaseType: "符煉雙弦弓", EnBaseType: "Runemastered Dualstring Bow", Rarity: "Normal", ItemClass: "弓", TradeCategory: "weapon.bow", Ilvl: intPtr(80)})
	if !g.Keep || g.Tier != TierRunemastered {
		t.Fatalf("grade = %+v", g)
	}
}

func TestGradeJewelleryIlvl81IsKeep(t *testing.T) {
	g := GradeItem(Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Magic", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(81)})
	if !g.Keep {
		t.Fatalf("high ilvl jewellery should be kept: %+v", g)
	}
}

func TestGradeLowIlvlStarterIsNotKeep(t *testing.T) {
	g := GradeItem(Item{BaseType: "粗製弓", EnBaseType: "Crude Bow", Rarity: "Normal", ItemClass: "弓", TradeCategory: "weapon.bow", Ilvl: intPtr(12)})
	if g.Keep {
		t.Fatalf("low ilvl starter should not be kept: %+v", g)
	}
}

func TestGradeUniqueIsNotBase(t *testing.T) {
	if isBaseCandidate(Item{BaseType: "重革腰帶", Rarity: "Unique", ItemClass: "腰帶"}) {
		t.Fatal("unique is not a crafting base")
	}
}

func TestGradeCurrencyIsNotBase(t *testing.T) {
	if isBaseCandidate(Item{BaseType: "崇高石", Rarity: "Currency", ItemClass: "通貨"}) {
		t.Fatal("currency is not a base")
	}
}

func TestGradeRareIsNotBase(t *testing.T) {
	it := Item{BaseType: "瓦爾裹手", EnBaseType: "Vaal Gauntlets", Rarity: "Rare", ItemClass: "手套", TradeCategory: "armour.gloves", Ilvl: intPtr(81)}
	if isBaseCandidate(it) {
		t.Fatal("rare finished items are not crafting bases")
	}
}
