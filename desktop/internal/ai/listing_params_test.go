package ai

import (
	"strings"
	"testing"
)

func TestEnrichParamsFromOfficialTWMods(t *testing.T) {
	l := ListingPayload{
		Amount:   5,
		Currency: "divine",
		Mods: []string{
			"增加 35% 移動速度",
			"+112 最大生命",
			"+42% 火焰抗性",
			"+38% 冰冷抗性",
			"+4 攻擊技能等級",
			"+40 精魂",
			"物品稀有度增加 24%",
			"+25 力量",
		},
		Params: &ListingParams{Ilvl: 82, Sockets: 2, DPS: 0},
	}
	p := EffectiveListingParams(l)
	if p.MoveSpeed != 35 {
		t.Fatalf("move speed = %d", p.MoveSpeed)
	}
	if p.Life < 110 {
		t.Fatalf("life = %g", p.Life)
	}
	if p.EleRes < 80 {
		t.Fatalf("ele res = %g", p.EleRes)
	}
	if p.SkillLevel != 4 {
		t.Fatalf("skill = %d", p.SkillLevel)
	}
	if p.Spirit < 40 {
		t.Fatalf("spirit = %g", p.Spirit)
	}
	if p.ItemRarity != 24 {
		t.Fatalf("iir = %d", p.ItemRarity)
	}
	if p.Attributes < 25 {
		t.Fatalf("attributes = %g", p.Attributes)
	}
}

func TestCompareListingParamsUsesValuationFields(t *testing.T) {
	high := []ListingPayload{
		{Amount: 6, Currency: "divine", Mods: []string{"增加 35% 移動速度", "+120 最大生命"}, Params: &ListingParams{Ilvl: 81, Sockets: 2, PDPS: 400, PdpsBare: 320}},
		{Amount: 7, Currency: "divine", Mods: []string{"增加 35% 移動速度", "+110 最大生命"}, Params: &ListingParams{Ilvl: 81, Sockets: 2, PDPS: 410, PdpsBare: 330}},
		{Amount: 8, Currency: "divine", Mods: []string{"增加 34% 移動速度", "+100 最大生命"}, Params: &ListingParams{Ilvl: 81, Sockets: 3, PDPS: 390, PdpsBare: 310}},
		{Amount: 5, Currency: "divine", Mods: []string{"增加 35% 移動速度", "+115 最大生命"}, Params: &ListingParams{Ilvl: 81, Sockets: 2, PDPS: 405, PdpsBare: 325}},
	}
	low := []ListingPayload{
		{Amount: 12, Currency: "exalted", Mods: []string{"+40 最大生命"}, Params: &ListingParams{Ilvl: 81, Sockets: 1, PDPS: 180, PdpsBare: 180}},
		{Amount: 15, Currency: "exalted", Mods: []string{"+45 最大生命"}, Params: &ListingParams{Ilvl: 81, Sockets: 1, PDPS: 190, PdpsBare: 190}},
		{Amount: 18, Currency: "exalted", Mods: []string{"增加 15% 移動速度", "+50 最大生命"}, Params: &ListingParams{Ilvl: 81, Sockets: 1, PDPS: 200, PdpsBare: 200}},
		{Amount: 20, Currency: "exalted", Mods: []string{"+55 最大生命"}, Params: &ListingParams{Ilvl: 81, Sockets: 0, PDPS: 170, PdpsBare: 170}},
	}
	diffs := CompareListingParams(high, low)
	if len(diffs) == 0 {
		t.Fatal("expected parameter regularities")
	}
	found := map[string]bool{}
	for _, d := range diffs {
		found[d.Key] = true
		if d.HighAvg <= d.LowAvg {
			t.Fatalf("%s high %g <= low %g", d.Key, d.HighAvg, d.LowAvg)
		}
	}
	for _, key := range []string{"move_speed", "life", "pdps"} {
		if !found[key] {
			t.Errorf("missing regularity %s in %+v", key, diffs)
		}
	}
	if found["ilvl"] {
		t.Fatalf("item level is a grouping condition, not an explained attribute: %+v", diffs)
	}
}

func TestCompareListingParamsSkipsGroupingFields(t *testing.T) {
	high := []ListingPayload{
		{Amount: 6, Currency: "divine", Params: &ListingParams{Ilvl: 82, BaseType: "瓦爾裹手", Life: 150}},
		{Amount: 7, Currency: "divine", Params: &ListingParams{Ilvl: 82, BaseType: "瓦爾裹手", Life: 140}},
		{Amount: 8, Currency: "divine", Params: &ListingParams{Ilvl: 81, BaseType: "瓦爾裹手", Life: 160}},
		{Amount: 5, Currency: "divine", Params: &ListingParams{Ilvl: 81, BaseType: "瓦爾裹手", Life: 155}},
	}
	low := []ListingPayload{
		{Amount: 12, Currency: "exalted", Params: &ListingParams{Ilvl: 70, BaseType: "火漆裹手", Life: 40}},
		{Amount: 15, Currency: "exalted", Params: &ListingParams{Ilvl: 71, BaseType: "火漆裹手", Life: 45}},
		{Amount: 18, Currency: "exalted", Params: &ListingParams{Ilvl: 72, BaseType: "火漆裹手", Life: 50}},
		{Amount: 20, Currency: "exalted", Params: &ListingParams{Ilvl: 69, BaseType: "火漆裹手", Life: 35}},
	}
	for _, d := range CompareListingParams(high, low) {
		if IsGroupingParam(d.Key) {
			t.Fatalf("grouping field %s must not be explained as an attribute", d.Key)
		}
	}
}

func TestItemParamValueAndPremiumMatch(t *testing.T) {
	ilvl := 82
	life := 120
	it := ItemPayload{
		ItemClass: "靴子",
		Ilvl:      &ilvl,
		Sockets:   2,
		Mods:      []ModPayload{{Text: "增加 35% 移動速度"}, {Text: "+120 最大生命"}},
		Pseudo:    &PseudoSummary{TotalLife: life, TotalEleRes: 90},
		Metrics:   ItemMetrics{},
	}
	ms, ok := ItemParamValue(it, "move_speed")
	if !ok || ms != 35 {
		t.Fatalf("move_speed = %g ok=%v", ms, ok)
	}
	d := ParamDiff{Key: "ilvl", LabelTW: "物品等級", Kind: "avg", HighAvg: 82, LowAvg: 75}
	if !ItemMatchesParamPremium(it, d) {
		t.Fatal("ilvl 82 should match premium vs 75–82")
	}
	cheap := ItemPayload{ItemClass: "靴子", Mods: []ModPayload{{Text: "+40 最大生命"}}}
	if ItemMatchesParamPremium(cheap, d) {
		t.Fatal("item without ilvl should not match premium ilvl")
	}
	if !ItemMatchesParamCheap(cheap, d) {
		t.Fatal("item missing ilvl should count as cheap side of ilvl regularity")
	}
}

func TestDecidePriceUsesLearnedParams(t *testing.T) {
	ilvl := 82
	req := EvaluateRequest{
		Item: ItemPayload{
			Name: "測試靴", BaseType: "精細脛甲", Rarity: "Rare", ItemClass: "靴子",
			TradeCategory: "armour.boots", Quality: intPtr(20), Sockets: 2, Ilvl: &ilvl,
			Mods: []ModPayload{{Text: "增加 35% 移動速度"}, {Text: "+110 最大生命"}},
		},
		Stats: StatsPayload{
			Total: 8, P10: 8, P25: 12, P75: 18, FreshCount24h: 3, StaleCount7d: 1, Liquidity: LiquidityLow,
			Groups: []CurrencyGroupStats{{Currency: "exalted", Name: "崇高石", Count: 8, Lowest: 7, Median: 14}},
		},
		Listings: []ListingPayload{
			{Amount: 7, Currency: "exalted"},
			{Amount: 10, Currency: "exalted"},
			{Amount: 14, Currency: "exalted"},
		},
		LearnedMarket: []LearnedMarketHint{{
			Text:     "市集規律：同基底同物品等級高價檔移動速度與生命較高",
			Category: "精細脛甲 · 物品等級 82",
			Patterns: []string{"增加 #% 移動速度"},
			Params: []ParamDiff{
				{Key: "move_speed", LabelTW: "移動速度", Kind: "avg", HighAvg: 35, LowAvg: 15},
				{Key: "life", LabelTW: "生命", Kind: "avg", HighAvg: 110, LowAvg: 40},
			},
		}},
	}
	d := DecidePrice(req)
	if d.Action != actionList {
		t.Fatalf("action = %q", d.Action)
	}
	if d.ListAmount != 12 {
		t.Fatalf("premium item should list at P25, got %g", d.ListAmount)
	}
	joined := strings.Join(d.Reasons, " ")
	if !strings.Contains(joined, "市集規律") || !strings.Contains(joined, "移動速度") {
		t.Fatalf("expected parameter-based reason, got %v", d.Reasons)
	}

	req.Item.Mods = []ModPayload{{Text: "+40 最大生命"}}
	req.Item.Ilvl = nil
	req.Stats.Liquidity = LiquidityHigh
	d2 := DecidePrice(req)
	if d2.ListAmount > 12 {
		t.Fatalf("item lacking premium params should not list above P25, got %g", d2.ListAmount)
	}
	if !strings.Contains(strings.Join(d2.Reasons, " "), "沒有") {
		t.Fatalf("expected cheap-side explanation, got %v", d2.Reasons)
	}
}

func TestHasLearnableParamsRejectsPriceOnly(t *testing.T) {
	if HasLearnableParams(ListingPayload{Amount: 10, Currency: "exalted"}) {
		t.Fatal("price-only listing must not be treated as learnable")
	}
	if !HasLearnableParams(ListingPayload{Amount: 10, Currency: "exalted", Params: &ListingParams{Ilvl: 82}}) {
		t.Fatal("ilvl listing should be learnable")
	}
}

func TestValuationParamSpecsCoverPricingFields(t *testing.T) {
	want := []string{
		"base_type", "item_class", "rarity",
		"ilvl", "req_level", "quality", "catalyst",
		"sockets", "extra_vaal_sockets", "rune_count",
		"gem_level", "gem_sockets", "skill_level", "granted_skill",
		"prefix_count", "suffix_count", "open_affixes", "open_prefixes", "open_suffixes",
		"implicit_count", "explicit_count",
		"dps", "pdps", "edps", "chaos_dps", "dps_bare", "pdps_bare", "edps_bare",
		"aps", "crit", "block",
		"armour", "evasion", "es", "armour_bare", "evasion_bare", "es_bare",
		"spirit", "life", "ele_res", "chaos_res", "attributes",
		"move_speed", "item_rarity",
		"corrupted", "twice_corrupted", "sanctified", "fractured", "desecrated",
		"mirrored", "mutated", "unidentified", "anointed",
		"waystone_tier", "map_pack_size", "map_iir", "map_rare_monsters", "map_revives", "map_bonus",
		"waystone_delirium", "brick_mods", "tablet_uses", "charm_slots", "unique_roll",
	}
	got := map[string]bool{}
	for _, k := range ValuationParamKeys() {
		got[k] = true
	}
	var missing []string
	for _, k := range want {
		if !got[k] {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("learning specs missing valuation fields: %v", missing)
	}
}

func TestCompareListingParamsLearnsFewerOpenAffixesOnExpensive(t *testing.T) {
	high := []ListingPayload{
		{Amount: 6, Currency: "divine", Params: &ListingParams{PrefixCount: 3, SuffixCount: 3, OpenPrefixes: 0, OpenSuffixes: 0, OpenAffixes: 0}},
		{Amount: 7, Currency: "divine", Params: &ListingParams{PrefixCount: 3, SuffixCount: 3, OpenPrefixes: 0, OpenSuffixes: 0, OpenAffixes: 0}},
		{Amount: 8, Currency: "divine", Params: &ListingParams{PrefixCount: 3, SuffixCount: 2, OpenPrefixes: 0, OpenSuffixes: 1, OpenAffixes: 1}},
		{Amount: 5, Currency: "divine", Params: &ListingParams{PrefixCount: 3, SuffixCount: 3, OpenPrefixes: 0, OpenSuffixes: 0, OpenAffixes: 0}},
	}
	low := []ListingPayload{
		{Amount: 12, Currency: "exalted", Params: &ListingParams{PrefixCount: 1, SuffixCount: 1, OpenPrefixes: 2, OpenSuffixes: 2, OpenAffixes: 4}},
		{Amount: 15, Currency: "exalted", Params: &ListingParams{PrefixCount: 1, SuffixCount: 2, OpenPrefixes: 2, OpenSuffixes: 1, OpenAffixes: 3}},
		{Amount: 18, Currency: "exalted", Params: &ListingParams{PrefixCount: 2, SuffixCount: 1, OpenPrefixes: 1, OpenSuffixes: 2, OpenAffixes: 3}},
		{Amount: 20, Currency: "exalted", Params: &ListingParams{PrefixCount: 1, SuffixCount: 1, OpenPrefixes: 2, OpenSuffixes: 2, OpenAffixes: 4}},
	}
	diffs := CompareListingParams(high, low)
	foundOpen := false
	foundPrefix := false
	for _, d := range diffs {
		if d.Key == "open_affixes" && d.HighAvg < d.LowAvg {
			foundOpen = true
		}
		if d.Key == "prefix_count" && d.HighAvg > d.LowAvg {
			foundPrefix = true
		}
	}
	if !foundOpen && !foundPrefix {
		t.Fatalf("expected open-craft-space or prefix-count regularity, got %+v", diffs)
	}
	open := 2
	full := ItemPayload{HasAffixInfo: true, PrefixCount: 3, SuffixCount: 3, OpenPrefixes: intPtr(0), OpenSuffixes: intPtr(0)}
	empty := ItemPayload{HasAffixInfo: true, PrefixCount: 1, SuffixCount: 1, OpenPrefixes: &open, OpenSuffixes: &open}
	d := ParamDiff{Key: "open_affixes", LabelTW: "空詞綴", Kind: "avg", HighAvg: 0.25, LowAvg: 3.5}
	if !ItemMatchesParamPremium(full, d) {
		t.Fatal("fully crafted item should match expensive side of open-affix regularity")
	}
	if !ItemMatchesParamCheap(empty, d) {
		t.Fatal("item with open craft space should match cheap side")
	}
}

func TestListingParamsFromWaystoneProperties(t *testing.T) {
	row := fetchedListing{}
	p := listingParamsFromFetch("Waystone (Tier 15)", "Waystone (Tier 15)", "Rare", 81, false, false, false, false, false, 0, row, []struct {
		Name   string  `json:"name"`
		Values [][]any `json:"values"`
	}{
		{Name: "Waystone Tier", Values: [][]any{{"15"}}},
		{Name: "Monster Pack Size", Values: [][]any{{"+28%"}}},
		{Name: "Item Rarity", Values: [][]any{{"+45%"}}},
		{Name: "Rare Monsters", Values: [][]any{{"+18%"}}},
		{Name: "Revives Available", Values: [][]any{{"1"}}},
		{Name: "Waystone Drop Chance", Values: [][]any{{"+20%"}}},
	}, nil, nil, []string{"怪物穿透 12% 元素抗性", "增加 25% 最大生命"}, listingFetchMeta{ExplicitCount: 2})
	if p.WaystoneTier != 15 || p.MapPackSize != 28 || p.MapIIR != 45 || p.MapRareMonsters != 18 || p.MapRevives != 1 || p.MapBonus != 20 {
		t.Fatalf("waystone properties not parsed: %+v", p)
	}
	if p.BrickMods < 1 {
		t.Fatalf("expected brick mod from 怪物穿透, got %d", p.BrickMods)
	}
	if p.ExplicitCount != 2 {
		t.Fatalf("explicit count = %d", p.ExplicitCount)
	}
}
