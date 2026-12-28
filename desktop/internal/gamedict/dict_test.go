package gamedict

import "testing"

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
		{"+150 to maximum Life", "150最大生命"},
		{"+37% to Fire Resistance", "37%火焰抗性"},
		{"+2 to Level of all Melee Skills", "全部近戰技能的等級2"},
		{"36% increased Evasion and Energy Shield", "增加36%閃避和能量護盾"},
		{"Gain 33 Mana per enemy killed", "每個被擊殺的敵人，獲得33魔力"},
	}
	for _, c := range cases {
		got := ModLineTW(c.en)
		if got != c.want {
			t.Errorf("%q → %q, want %q", c.en, got, c.want)
		}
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
