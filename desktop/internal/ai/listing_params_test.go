package ai

import (
	"encoding/json"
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

func TestEnrichParamsFromEnglishTrade2Mods(t *testing.T) {
	l := ListingPayload{
		Amount:   6,
		Currency: "divine",
		Mods: []string{
			"+150 to maximum Life",
			"+37% to Fire Resistance",
			"+2 to Level of all Melee Skills",
			"36% increased Evasion and Energy Shield",
			"Gain 33 Mana per enemy killed",
		},
		Params: &ListingParams{Ilvl: 81, Rarity: "Rare", BaseType: "Vaal Wraps"},
	}
	p := EffectiveListingParams(l)
	if p.Life != 150 {
		t.Fatalf("Life = %g, want 150 from English Trade2 text", p.Life)
	}
	if p.EleRes != 37 {
		t.Fatalf("EleRes = %g, want 37", p.EleRes)
	}
	if p.SkillLevel != 2 {
		t.Fatalf("SkillLevel = %d, want 2", p.SkillLevel)
	}
}

func TestItemHasAffixPatternMatchesEnglishLessonAgainstTWClipboard(t *testing.T) {
	item := ItemPayload{
		BaseType: "瓦爾裹手",
		Mods: []ModPayload{
			{Text: "+156 最大生命"},
			{Text: "+37% 火焰抗性"},
			{Text: "全部近戰技能的等級 +2"},
			{Text: "增加 36% 閃避和能量護盾"},
		},
	}
	for _, pat := range []string{
		"+# to maximum Life",
		"#% to Fire Resistance",
		"# to Level of all Melee Skills",
		"#% increased Evasion and Energy Shield",
		"增加 #% 閃避和能量護盾",
	} {
		if !ItemHasAffixPattern(item, pat) {
			t.Errorf("item has affix but pattern %q missed", pat)
		}
	}
}

func TestDecidePriceDoesNotTreatPresentEnglishAffixAsMissing(t *testing.T) {
	ilvl := 81
	req := EvaluateRequest{
		Item: ItemPayload{
			Name: "惡行", BaseType: "瓦爾裹手", EnBaseType: "Vaal Wraps",
			Rarity: "Rare", ItemClass: "手套", TradeCategory: "armour.gloves",
			Ilvl: &ilvl,
			Mods: []ModPayload{
				{Text: "+156 最大生命"},
				{Text: "增加 36% 閃避和能量護盾"},
				{Text: "+37% 火焰抗性"},
				{Text: "全部近戰技能的等級 +2"},
			},
		},
		Stats: StatsPayload{
			Total: 8, P10: 8, P25: 12, P75: 18, FreshCount24h: 3, Liquidity: LiquidityHigh,
			Groups: []CurrencyGroupStats{{Currency: "exalted", Name: "崇高石", Count: 8, Lowest: 7, Median: 14}},
		},
		Listings: []ListingPayload{
			{Amount: 7, Currency: "exalted"},
			{Amount: 10, Currency: "exalted"},
			{Amount: 14, Currency: "exalted"},
		},
		LearnedMarket: []LearnedMarketHint{{
			Text:     "市集規律：同基底同物品等級高價檔閃避能量護盾較高",
			Category: "瓦爾裹手 · 物品等級 81",
			Patterns: []string{"#% increased Evasion and Energy Shield", "+# to maximum Life"},
			Params: []ParamDiff{
				{Key: "life", LabelTW: "生命", Kind: "avg", HighAvg: 150, LowAvg: 40},
			},
		}},
	}
	d := DecidePrice(req)
	joined := strings.Join(d.Reasons, " ")
	if strings.Contains(joined, "這件沒有") {
		t.Fatalf("item has the learned affixes; must not hang cheap: %v", d.Reasons)
	}
	if !strings.Contains(joined, "這件具備") {
		t.Fatalf("expected premium-side reason, got %v", d.Reasons)
	}
	if strings.Contains(joined, "increased Evasion") || strings.Contains(joined, "maximum Life") {
		t.Fatalf("decision reasons must be Traditional Chinese, got %v", d.Reasons)
	}
}

func realTrade2QuinnFetchBody(account string, amount float64, currency string, high bool) []byte {
	life, fire, skill := "+40 to maximum Life", "+12% to Fire Resistance", ""
	lifeTier, fireTier := "P7", "S6"
	if high {
		life, fire, skill = "+150 to maximum Life", "+37% to Fire Resistance", "+2 to Level of all Melee Skills"
		lifeTier, fireTier = "P3", "S2"
	}
	explicit := []any{
		map[string]any{
			"description": life,
			"hash":        "explicit.stat_3299347043",
			"mods":        []any{map[string]any{"name": "Hale", "tier": lifeTier, "magnitudes": []any{map[string]any{"hash": "explicit.stat_3299347043", "min": "150", "max": "150"}}}},
		},
		map[string]any{
			"description": fire,
			"hash":        "explicit.stat_3372524247",
			"mods":        []any{map[string]any{"name": "of the Magma", "tier": fireTier, "magnitudes": []any{map[string]any{"hash": "explicit.stat_3372524247", "min": "37", "max": "37"}}}},
		},
	}
	if skill != "" {
		explicit = append(explicit, map[string]any{
			"description": skill,
			"hash":        "explicit.stat_9187492",
			"mods":        []any{map[string]any{"name": "of the Maelstrom", "tier": "S1", "magnitudes": []any{map[string]any{"hash": "explicit.stat_9187492", "min": "2", "max": "2"}}}},
		})
		explicit = append(explicit, map[string]any{
			"description": "36% increased Evasion and Energy Shield",
			"hash":        "explicit.stat_1999113824",
			"mods":        []any{map[string]any{"tier": "P2"}},
		})
	}
	body, _ := json.Marshal(map[string]any{
		"result": []any{map[string]any{
			"listing": map[string]any{
				"indexed": "2026-12-28T00:00:00Z",
				"price":   map[string]any{"amount": amount, "currency": currency},
				"account": map[string]any{"name": account, "lastCharacterName": account},
			},
			"item": map[string]any{
				"baseType":     "Vaal Wraps",
				"typeLine":     "Vaal Wraps",
				"rarity":       "Rare",
				"ilvl":         81,
				"explicitMods": explicit,
				"extended":     map[string]any{"ev": 147, "es": 44, "hashes": map[string]any{"explicit": []any{[]any{"stat_3299347043", []any{0}}}}},
			},
		}},
	})
	return body
}

func TestParseFetchListingsEnglishTrade2QuinnGloves(t *testing.T) {
	body := realTrade2QuinnFetchBody("SellerA", 6, "divine", true)
	rows := parseFetchListings(body)
	if len(rows) != 1 {
		t.Fatalf("rows = %d", len(rows))
	}
	p := rows[0].Params
	if p.BaseType != "Vaal Wraps" {
		t.Fatalf("canonical base = %q, want Vaal Wraps", p.BaseType)
	}
	if p.Life != 150 {
		t.Fatalf("Life = %g", p.Life)
	}
	if p.EleRes != 37 {
		t.Fatalf("EleRes = %g", p.EleRes)
	}
	if p.SkillLevel != 2 {
		t.Fatalf("SkillLevel = %d", p.SkillLevel)
	}
	if p.PrefixCount != 2 || p.SuffixCount != 2 {
		t.Fatalf("prefix/suffix from explicitMods[].mods[].tier = %d/%d, want 2/2 (P3+P2 / S2+S1)", p.PrefixCount, p.SuffixCount)
	}
	for _, m := range rows[0].Mods {
		if strings.Contains(m, "maximum Life") || strings.Contains(m, "Fire Resistance") || strings.Contains(m, "Melee Skills") || strings.Contains(m, "Evasion and Energy Shield") {
			t.Fatalf("stored listing mods must be Traditional Chinese, got %q", m)
		}
	}
}

func TestParseFetchListingsDoesNotInventAffixTiers(t *testing.T) {
	body := []byte(`{"result":[{
		"listing":{"price":{"amount":1,"currency":"exalted"},"account":{"name":"b"}},
		"item":{"baseType":"Vaal Wraps","rarity":"Rare","ilvl":81,"explicitMods":["+40 to maximum Life"],"extended":{"hashes":{"explicit":[["stat_3299347043",[0]]]}}}
	}]}`)
	rows := parseFetchListings(body)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	p := rows[0].Params
	if p.PrefixCount != 0 || p.SuffixCount != 0 {
		t.Fatalf("must not invent prefix/suffix without extended.mods tiers: %+v", p)
	}
}

func TestReuseDoesNotDoubleCountLifeAndEleRes(t *testing.T) {
	rows := parseFetchListings(realTrade2QuinnFetchBody("a", 6, "divine", true))
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	first := rows[0].Params.Life
	if first != 150 {
		t.Fatalf("parsed Life = %g, want 150", first)
	}
	payloads := toPayloads(rows)
	again := EffectiveListingParams(payloads[0])
	third := EffectiveListingParams(ListingPayload{Amount: 6, Currency: "divine", Mods: payloads[0].Mods, Params: &again})
	if again.Life != 150 || third.Life != 150 {
		t.Fatalf("reuse accumulated Life %g then %g, want 150", again.Life, third.Life)
	}
	if again.EleRes != 37 || third.EleRes != 37 {
		t.Fatalf("reuse accumulated EleRes %g then %g, want 37", again.EleRes, third.EleRes)
	}
}

func TestItemParamValueMeleeSkillFromClipboard(t *testing.T) {
	it := ItemPayload{
		BaseType: "瓦爾裹手", Rarity: "Rare",
		Mods: []ModPayload{
			{Text: "+156 最大生命"},
			{Text: "+37% 火焰抗性"},
			{Text: "全部近戰技能的等級+2"},
		},
	}
	v, ok := ItemParamValue(it, "skill_level")
	if !ok || v != 2 {
		t.Fatalf("skill_level = %g ok=%v, want 2 from 全部近戰技能的等級+2", v, ok)
	}
	g, _ := ItemParamValue(it, "granted_skill")
	if g != 0 {
		t.Fatalf("melee skill level is not a granted skill, got %g", g)
	}
}

func TestGrantedSkillOnlyFromGrantsSkillLine(t *testing.T) {
	high := []ListingPayload{
		{Amount: 6, Currency: "divine", Mods: []string{"+2 to Level of all Melee Skills", "+150 to maximum Life"}, Params: &ListingParams{Ilvl: 81, Rarity: "Rare"}},
		{Amount: 7, Currency: "divine", Mods: []string{"+2 to Level of all Melee Skills", "+140 to maximum Life"}, Params: &ListingParams{Ilvl: 81, Rarity: "Rare"}},
		{Amount: 8, Currency: "divine", Mods: []string{"+2 to Level of all Melee Skills", "+160 to maximum Life"}, Params: &ListingParams{Ilvl: 81, Rarity: "Rare"}},
		{Amount: 5, Currency: "divine", Mods: []string{"+2 to Level of all Melee Skills", "+155 to maximum Life"}, Params: &ListingParams{Ilvl: 81, Rarity: "Rare"}},
	}
	low := []ListingPayload{
		{Amount: 12, Currency: "exalted", Mods: []string{"+40 to maximum Life"}, Params: &ListingParams{Ilvl: 81, Rarity: "Rare"}},
		{Amount: 15, Currency: "exalted", Mods: []string{"+45 to maximum Life"}, Params: &ListingParams{Ilvl: 81, Rarity: "Rare"}},
		{Amount: 18, Currency: "exalted", Mods: []string{"+50 to maximum Life"}, Params: &ListingParams{Ilvl: 81, Rarity: "Rare"}},
		{Amount: 20, Currency: "exalted", Mods: []string{"+35 to maximum Life"}, Params: &ListingParams{Ilvl: 81, Rarity: "Rare"}},
	}
	for _, d := range CompareListingParams(high, low) {
		if d.Key == "granted_skill" {
			t.Fatalf("melee skill level must not be reported as 賦予技能: %+v", d)
		}
	}
}

func TestSignedNegativesStaySignedInListingAndClipboard(t *testing.T) {
	l := ListingPayload{
		Mods: []string{
			"-30% to Fire Resistance",
			"-10% to Cold Resistance",
			"-14 to Strength",
			"+20 to Dexterity",
		},
		Params: &ListingParams{Ilvl: 81, Rarity: "Rare"},
	}
	p := EffectiveListingParams(l)
	if p.EleRes != -40 {
		t.Fatalf("listing EleRes = %g, want -40 (signed -30 and -10)", p.EleRes)
	}
	if p.Attributes != 6 {
		t.Fatalf("listing Attributes = %g, want 6 (-14 str + 20 dex), not 34", p.Attributes)
	}

	it := ItemPayload{
		Mods: []ModPayload{
			{Text: "-30% 火焰抗性"},
			{Text: "+10% 冰冷抗性"},
			{Text: "-14 力量"},
			{Text: "+20 敏捷"},
		},
	}
	ele, ok := ItemParamValue(it, "ele_res")
	if !ok || ele != -20 {
		t.Fatalf("clipboard EleRes = %g ok=%v, want -20 (not 40)", ele, ok)
	}
	attr, ok := ItemParamValue(it, "attributes")
	if !ok || attr != 6 {
		t.Fatalf("clipboard Attributes = %g ok=%v, want 6", attr, ok)
	}
}

func TestPercentAttributesNotAddedToFlatTotal(t *testing.T) {
	p := EffectiveListingParams(ListingPayload{
		Mods: []string{
			"增加14%力量",
			"+20 敏捷",
			"-14 力量",
			"12% increased all Attributes",
		},
		Params: &ListingParams{Ilvl: 80},
	})
	if p.Attributes != 6 {
		t.Fatalf("Attributes = %g, want 6 from flat ± only (percent 力量 / all Attributes excluded)", p.Attributes)
	}
	it := ItemPayload{Mods: []ModPayload{
		{Text: "增加14%力量"},
		{Text: "+20 敏捷"},
		{Text: "-14 力量"},
	}}
	v, ok := ItemParamValue(it, "attributes")
	if !ok || v != 6 {
		t.Fatalf("clipboard attributes = %g ok=%v, want 6", v, ok)
	}
}

func TestHybridExplicitModCountsAsOneAffix(t *testing.T) {
	body, _ := json.Marshal(map[string]any{
		"result": []any{map[string]any{
			"listing": map[string]any{
				"price":   map[string]any{"amount": 2, "currency": "exalted"},
				"account": map[string]any{"name": "c"},
			},
			"item": map[string]any{
				"baseType": "Cultist Crown",
				"rarity":   "Rare",
				"ilvl":     81,
				"explicitMods": []any{
					map[string]any{
						"description": "+32 to maximum Life",
						"hash":        "explicit.stat_3299347043",
						"mods": []any{
							map[string]any{"name": "Hale", "tier": "P9"},
							map[string]any{"name": "of the Hydra", "tier": "P6"},
						},
					},
					map[string]any{
						"description": "+37% to Fire Resistance",
						"mods":        []any{map[string]any{"tier": "S2"}},
					},
					map[string]any{
						"description": "36% increased Energy Shield",
						"mods":        []any{map[string]any{"tier": "P4"}},
					},
				},
				"extended": map[string]any{"hashes": map[string]any{"explicit": []any{}}},
			},
		}},
	})
	rows := parseFetchListings(body)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	p := rows[0].Params
	if p.PrefixCount != 2 || p.SuffixCount != 1 {
		t.Fatalf("hybrid +32 life P9+P6 must count as 1 prefix: prefix=%d suffix=%d want 2/1", p.PrefixCount, p.SuffixCount)
	}
	if p.OpenPrefixes != 1 || p.OpenSuffixes != 2 {
		t.Fatalf("open affixes = %d/%d, want 1 prefix and 2 suffixes remaining of 3/3", p.OpenPrefixes, p.OpenSuffixes)
	}
}

func TestLegacyListingWithoutParsedModsDoesNotDoubleCount(t *testing.T) {
	legacy := ListingPayload{
		Mods: []string{"+150 to maximum Life", "+37% to Fire Resistance"},
		Params: &ListingParams{
			BaseType: "Vaal Wraps", Rarity: "Rare", Ilvl: 81,
			Life: 150, EleRes: 37,
		},
	}
	p := EffectiveListingParams(legacy)
	if p.Life != 150 || p.EleRes != 37 {
		t.Fatalf("legacy reuse Life/EleRes = %g/%g, want 150/37 not 300/74", p.Life, p.EleRes)
	}
	if !p.ParsedMods {
		t.Fatal("legacy listing must be marked parsed after recompute")
	}
	again := EffectiveListingParams(ListingPayload{Mods: legacy.Mods, Params: &p})
	if again.Life != 150 || again.EleRes != 37 {
		t.Fatalf("second reuse = %g/%g", again.Life, again.EleRes)
	}
}
