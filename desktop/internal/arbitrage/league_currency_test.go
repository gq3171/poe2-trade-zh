package arbitrage

import (
	"strings"
	"testing"
)

func TestLooksLikeInternalItemID(t *testing.T) {
	yes := []string{
		"ConquerorsReforgeMaraketh",
		"Metadata/Items/Currency/ConquerorsReforgeMaraketh",
		"bloodvial-of-rithva",
		"ConquerorsReforgeVampireJewellery",
	}
	for _, s := range yes {
		if !looksLikeInternalItemID(s) {
			t.Errorf("looksLikeInternalItemID(%q) = false, want true", s)
		}
	}
	no := []string{
		"瑞瑟瓦的血瓶",
		"浮誇精髓",
		"Bloodvial of Rithva",
		"Essence of Hysteria",
		"Alva",
		"",
		"崇高石",
	}
	for _, s := range no {
		if looksLikeInternalItemID(s) {
			t.Errorf("looksLikeInternalItemID(%q) = true, want false", s)
		}
	}
}

func TestResolveItemNameTWLeagueCurrenciesFromMetadataOnly(t *testing.T) {
	d := DefaultDict()
	cases := []struct {
		base string
		want string
	}{
		{"Metadata/Items/Currency/ConquerorsReforgeMaraketh", "瑞瑟瓦的血瓶"},
		{"ConquerorsReforgeMaraketh", "瑞瑟瓦的血瓶"},
		{"Metadata/Items/Currency/ConquerorsReforgeKarui", "科馬凱的血瓶"},
		{"Metadata/Items/Currency/ConquerorsReforgeEzomyte", "艾爾德拉的血瓶"},
		{"Metadata/Items/Currency/ConquerorsReforgeVampireJewellery", "瑟薇拉的血瓶"},
		{"Metadata/Items/Currency/ConquerorsReforgeVampireJewel", "瑟薇拉的血石"},
		{"Metadata/Items/Currency/ConquerorsReforgeWeaponLow", "腥紅鐵錠"},
		{"Metadata/Items/Currency/ConquerorsReforgeWeapon", "緋紅鐵錠"},
		{"Metadata/Items/Currency/ConquerorsReforgeWeaponHigh", "君王鐵錠"},
		{"Metadata/Items/Currency/ConquerorsReforgeWeaponModTier", "腥紅樹脂"},
		{"Metadata/Items/Currency/ConquerorsReforgeArmourLow", "鮮紅皮革"},
		{"Metadata/Items/Currency/ConquerorsReforgeArmour", "無救皮革"},
		{"Metadata/Items/Currency/ConquerorsReforgeArmourHigh", "不死皮革"},
		{"Metadata/Items/Currency/ConquerorsReforgeArmourModTier", "腥紅絲綢"},
		{"Metadata/Items/Currency/ConquerorsReforgeJewelleryLow", "朱紅金錠"},
		{"Metadata/Items/Currency/ConquerorsReforgeJewellery", "燦燿金錠"},
		{"Metadata/Items/Currency/ConquerorsReforgeJewelleryHigh", "永恆金錠"},
		{"Metadata/Items/Currency/ConquerorsReforgeJewelleryModTier", "腥紅潤油"},
		{"Metadata/Items/Currency/ConquerorsReforgeJewel", "粗劣血石"},
	}
	for _, tc := range cases {
		got := d.ResolveItemNameTW(tc.base, "", "")
		if got != tc.want {
			t.Errorf("ResolveItemNameTW(%q) = %q, want %q", tc.base, got, tc.want)
		}
		if looksLikeInternalItemID(got) {
			t.Errorf("ResolveItemNameTW(%q) returned internal id %q", tc.base, got)
		}
	}
}

func TestResolveItemNameTWUnknownMetadataSuffixNotShown(t *testing.T) {
	d := DefaultDict()
	got := d.ResolveItemNameTW("Metadata/Items/Currency/ConquerorsReforgeNotARealItem", "", "")
	if strings.Contains(got, "ConquerorsReforge") || strings.Contains(got, "Metadata/") {
		t.Fatalf("unknown metadata id leaked as name: %q", got)
	}
	if got != unknownItemNameTW {
		t.Fatalf("unknown metadata id = %q, want %q", got, unknownItemNameTW)
	}
}

func TestResolveItemMetaMissingScoutUsesOfficialTW(t *testing.T) {
	base := "Metadata/Items/Currency/ConquerorsReforgeMaraketh"
	m := resolveItemMeta(base, map[string]ItemMeta{}, DefaultDict())
	if m.NameTW != "瑞瑟瓦的血瓶" {
		t.Fatalf("NameTW = %q, want 瑞瑟瓦的血瓶", m.NameTW)
	}
	if m.APIID != "bloodvial-of-rithva" {
		t.Fatalf("APIID = %q, want bloodvial-of-rithva", m.APIID)
	}
	if m.NameEN != "Bloodvial of Rithva" {
		t.Fatalf("NameEN = %q, want Bloodvial of Rithva", m.NameEN)
	}
}

func TestAdviseRouteReplacesMetadataSuffixInDecisionCopy(t *testing.T) {
	r := sampleHysteriaRoute()
	r.ItemBaseID = "Metadata/Items/Currency/ConquerorsReforgeMaraketh"
	r.ItemAPIID = ""
	r.ItemNameEN = ""
	r.ItemNameTW = "ConquerorsReforgeMaraketh"
	r.BuyCurrencyTW = "崇高石"
	r.SellCurrencyTW = "神聖石"
	r.RouteLabelTW = "崇高 → 神聖"
	adv := AdviseRoute(r)
	joined := strings.Join(append(append([]string{adv.SummaryTW}, adv.Steps...), adv.Reasons...), "\n")
	if strings.Contains(joined, "ConquerorsReforge") {
		t.Fatalf("decision still shows metadata suffix:\n%s", joined)
	}
	if !strings.Contains(joined, "瑞瑟瓦的血瓶") {
		t.Fatalf("decision missing 瑞瑟瓦的血瓶:\n%s", joined)
	}
	rec := recommendationFromRoute(r)
	if strings.Contains(rec.TitleTW, "ConquerorsReforge") || !strings.Contains(rec.TitleTW, "瑞瑟瓦的血瓶") {
		t.Fatalf("title = %q", rec.TitleTW)
	}
}

func TestEnsureRecommendationLocalizesCollapsedRouteNames(t *testing.T) {
	r := sampleHysteriaRoute()
	r.ItemBaseID = "Metadata/Items/Currency/ConquerorsReforgeMaraketh"
	r.ItemNameTW = "ConquerorsReforgeMaraketh"
	r.ItemNameEN = ""
	resp := &SnapshotResponse{OK: true, Routes: []ArbitrageRoute{r}}
	EnsureRecommendation(resp)
	if resp.Routes[0].ItemNameTW != "瑞瑟瓦的血瓶" {
		t.Fatalf("route ItemNameTW = %q", resp.Routes[0].ItemNameTW)
	}
	if strings.Contains(resp.Recommendation.TitleTW, "ConquerorsReforge") {
		t.Fatalf("recommendation title still has id: %q", resp.Recommendation.TitleTW)
	}
	if !strings.Contains(resp.Recommendation.TitleTW, "瑞瑟瓦的血瓶") {
		t.Fatalf("recommendation title = %q", resp.Recommendation.TitleTW)
	}
}

func TestMergeNarrationRewritesMetadataSuffix(t *testing.T) {
	r := sampleHysteriaRoute()
	r.ItemBaseID = "Metadata/Items/Currency/ConquerorsReforgeMaraketh"
	r.ItemNameTW = "瑞瑟瓦的血瓶"
	r.Advice = AdviseRoute(r)
	rules := BuildRecommendation([]ArbitrageRoute{r})
	out := MergeNarration(rules, []ArbitrageRoute{r}, NarrationDraft{
		Action:    ActionExecute,
		RouteID:   r.ID,
		TitleTW:   "現在用崇高石買「ConquerorsReforgeMaraketh」，再換成神聖石",
		SummaryTW: "現在執行：用崇高石買 7 件「ConquerorsReforgeMaraketh」",
		Reasons:   []string{"6h 毛利 +50.3%", "流動性高"},
		Steps:     []string{"在艾瓦以 1 : 16 的整數比，用崇高石買入 75 件「ConquerorsReforgeMaraketh」。", "買到後立刻用神聖石賣出，掛單比 " + r.SellLeg.AlvaRatio.Display},
	}, "mock")
	joined := strings.Join(append(append([]string{out.TitleTW, out.SummaryTW}, out.Steps...), out.Reasons...), "\n")
	if strings.Contains(joined, "ConquerorsReforge") {
		t.Fatalf("AI overlay kept metadata suffix:\n%s", joined)
	}
	if !strings.Contains(out.TitleTW, "瑞瑟瓦的血瓶") {
		t.Fatalf("title = %q", out.TitleTW)
	}
}

func TestRewriteUnknownQuotedInternalID(t *testing.T) {
	got := rewriteInternalItemIDs("現在用崇高石買「ConquerorsReforgeNotReal」，再換成神聖石")
	if strings.Contains(got, "ConquerorsReforgeNotReal") {
		t.Fatalf("unverified id still shown: %q", got)
	}
	if !strings.Contains(got, "未知物品") {
		t.Fatalf("unverified id should become 未知物品: %q", got)
	}
}

func TestDictStillResolvesBloodvialEnglishKeys(t *testing.T) {
	d := DefaultDict()
	if got := d.ResolveItemNameTW("", "bloodvial-of-rithva", ""); got != "瑞瑟瓦的血瓶" {
		t.Fatalf("api id = %q", got)
	}
	if got := d.ResolveItemNameTW("", "", "Bloodvial of Rithva"); got != "瑞瑟瓦的血瓶" {
		t.Fatalf("english name = %q", got)
	}
}
