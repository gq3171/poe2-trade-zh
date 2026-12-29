package gamedict

import (
	"strings"
	"testing"
)

func TestCanonicalBaseIsVaalWrapsNotGauntlets(t *testing.T) {
	if CanonicalBaseEN("瓦爾裹手") != "Vaal Wraps" {
		t.Fatalf("瓦爾裹手 → %q", CanonicalBaseEN("瓦爾裹手"))
	}
	if CanonicalBaseEN("Vaal Wraps") != "Vaal Wraps" {
		t.Fatalf("Vaal Wraps → %q", CanonicalBaseEN("Vaal Wraps"))
	}
	if CanonicalBaseEN("Vaal Gauntlets") != "" {
		t.Fatalf("Vaal Gauntlets is not an official base, got %q", CanonicalBaseEN("Vaal Gauntlets"))
	}
	if EnglishTradeType("瓦爾裹手") != "Vaal Wraps" {
		t.Fatalf("Trade2 type for 瓦爾裹手 = %q", EnglishTradeType("瓦爾裹手"))
	}
	if BaseTW("Vaal Wraps") != "瓦爾裹手" || BaseTW("vaal wraps") != "瓦爾裹手" {
		t.Fatalf("display TW = %q / %q", BaseTW("Vaal Wraps"), BaseTW("vaal wraps"))
	}
	if IdentityBase("瓦爾裹手") != IdentityBase("Vaal Wraps") {
		t.Fatal("Chinese and English names must share one identity")
	}
}

func TestModLineTWOfficialNames(t *testing.T) {
	cases := []struct {
		en, want string
	}{
		{"+150 to maximum Life", "+150最大生命"},
		{"+37% to Fire Resistance", "+37%火焰抗性"},
		{"+2 to Level of all Melee Skills", "全部近戰技能的等級+2"},
		{"36% increased Evasion and Energy Shield", "增加36%閃避和能量護盾"},
		{"Gain 33 Mana per enemy killed", "每個被擊殺的敵人，獲得33魔力"},
		{"-10% to Fire Resistance", "-10%火焰抗性"},
		{"5% increased Attack Speed per 20 Dexterity", "每20點敏捷，增加5%攻擊速度"},
		{"5% increased Attack Speed per 25 Dexterity", "每25點敏捷，增加5%攻擊速度"},
		{"Gain 8% of damage as Fire damage per 2% Chance to Block", "每擁有2%格擋率，獲得等同於8%傷害的火焰傷害"},
		{"3% of Armour also applies to Lightning Damage", "3%的護甲值也會套用至閃電傷害"},
		{"Every 3 seconds, Consume a nearby Corpse to Recover 10% of maximum Life", "每3秒，消耗附近屍體恢復10%生命"},
		{"12% increased Evasion Rating", "增加12%閃避值"},
		{"12% increased Evasion Rating (Local)", "增加12%閃避值 (部分)"},
		{"Allocates Stormcharged", "配置雷霆充能"},
		{"20% reduced Attribute Requirements", "減少20%能力值需求"},
		{"48% reduced Poison Duration on you", "減少48%你身上的中毒持續時間"},
		{"10% reduced Dexterity", "減少10%敏捷"},
		{"15% increased Physical Damage (Local)", "增加15%物理傷害"},
		{"10% reduced Attribute Requirements (Local)", "減少10%能力值需求"},
		{"Spells have +0.1 seconds to Total Cast Time", "+0.1秒法術總施法時間"},
		{"12% increased all Attributes", "增加12%能力值"},
	}
	for _, c := range cases {
		got := ModLineTW(c.en)
		if got != c.want {
			t.Errorf("%q → %q, want %q", c.en, got, c.want)
		}
	}
	charm := ModLineTW("Has 2 Charm Slots")
	if !strings.Contains(charm, "護符欄位") || !strings.Contains(charm, "2") || !HasCJK(charm) {
		t.Errorf("Has 2 Charm Slots → %q, want Traditional Chinese with 2", charm)
	}
}

func TestAffixKeysMatchEnglishAndTW(t *testing.T) {
	pairs := [][2]string{
		{"+150 to maximum Life", "+156 最大生命"},
		{"+37% to Fire Resistance", "+37% 火焰抗性"},
		{"+2 to Level of all Melee Skills", "全部近戰技能的等級 +2"},
		{"#% increased Evasion and Energy Shield", "增加 36% 閃避和能量護盾"},
	}
	for _, p := range pairs {
		if !AffixKeysMatch(p[0], p[1]) {
			t.Errorf("expected match %q ↔ %q (keys %q / %q)", p[0], p[1], MatchKey(ModLineTW(p[0])), MatchKey(ModLineTW(p[1])))
		}
	}
}

func TestLookupStatTraditionalQuantitySpacesAndRaise(t *testing.T) {
	id, _, _ := LookupStat("增加 30% 地圖內找到的物品數量")
	if id == "" {
		t.Fatal("spaced Traditional quantity mod must resolve")
	}
	id2, _, _ := LookupStat("提高 30% 地圖內找到的物品數量")
	if id2 == "" {
		t.Fatal("提高 quantity wording must resolve")
	}
	if id != id2 {
		t.Fatalf("ids %s vs %s", id, id2)
	}
}

func TestLookupStatSimplifiedTrailingRaiseQuantity(t *testing.T) {
	id, _, _ := LookupStat("地圖內的物品數量提高 30%")
	if id == "" {
		t.Fatal("地圖內的物品數量提高 30% must resolve")
	}
	id2, _, _ := LookupStat("地圖內找到的物品數量提高 30%")
	if id2 == "" {
		t.Fatal("地圖內找到的物品數量提高 30% must resolve")
	}
	if id != id2 {
		t.Fatalf("ids %s vs %s", id, id2)
	}
	want, _, _ := LookupStat("增加 30% 地圖內找到的物品數量")
	if id != want {
		t.Fatalf("trailing raise %s want %s", id, want)
	}
}

func TestLookupStatSimplifiedPackSizeWording(t *testing.T) {
	pack, _, _ := LookupStat("增加 15% 地圖內的怪物群大小")
	if pack == "" {
		t.Fatal("official pack size template must resolve")
	}
	for _, line := range []string{
		"地圖內怪物群規模提高 15%",
		"地圖內怪物群規模降低 15%",
		"增加15%地圖內怪物群大小",
		"地图内怪物群规模提高 15%",
		"地图内怪物群规模降低 15%",
	} {
		id, _, _ := LookupStat(line)
		if id != pack {
			t.Fatalf("%q → %q, want pack-size %q", line, id, pack)
		}
	}
	breach, _, _ := LookupStat("增加 12% 地圖內裂痕的怪物群大小")
	if breach == "" {
		t.Fatal("official breach pack size template must resolve")
	}
	for _, line := range []string{
		"地圖 裂隙 中的怪物群落規模提高 12%",
		"地圖 裂隙 中的怪物群落規模降低 12%",
		"地圖裂隙中的怪物群落規模提高 12%",
		"地图 裂隙 中的怪物群落规模降低 12%",
	} {
		id, _, _ := LookupStat(line)
		if id != breach {
			t.Fatalf("%q → %q, want breach pack-size %q", line, id, breach)
		}
	}
}

func TestLookupStatDecreaseDoesNotSilentlyBecomeIncrease(t *testing.T) {
	m := LookupStatMatch("減少 15% 地圖內裂痕的怪物群大小")
	if m.ID == "" {
		t.Fatal("decrease pack size must still resolve the bidirectional stat")
	}
	if !m.Flipped {
		t.Fatal("decrease matched as increase must be marked flipped")
	}
	inc := LookupStatMatch("增加 15% 地圖內裂痕的怪物群大小")
	if inc.Flipped {
		t.Fatal("increase must not be flipped")
	}
	if m.ID != inc.ID {
		t.Fatalf("same stat %s vs %s", m.ID, inc.ID)
	}
}

func TestModLineTWDoesNotPresentUnknownEnglishAsTW(t *testing.T) {
	got := ModLineTW("Regenerate 5.2 Life per second")
	if HasCJK(got) {
		t.Fatalf("no dictionary line for that regen; got %q", got)
	}
	if !strings.Contains(got, "Regenerate") {
		t.Fatalf("untranslated English should stay English, got %q", got)
	}
	if ListingModTW("Regenerate 5.2 Life per second") != "" {
		t.Fatal("untranslated English must not be stored as a listing mod")
	}
	per10 := ModLineTW("5% increased Attack Speed per 20 Dexterity")
	if strings.Contains(per10, "每10點") {
		t.Fatalf("must keep per-20, not collapse to per-10: %q", per10)
	}
	armour := ModLineTW("3% of Armour also applies to Lightning Damage")
	if strings.Contains(armour, "100%") {
		t.Fatalf("must not fill the +100%% armour-to-lightning template: %q", armour)
	}
}
