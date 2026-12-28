package ai

import (
	"strings"
	"testing"
)

func TestDecidePriceListAtPercentile(t *testing.T) {
	req := EvaluateRequest{
		Item: ItemPayload{Name: "測試鎧甲", BaseType: "龍鱗鎧甲", Rarity: "Rare", ItemClass: "身體護甲", TradeCategory: "armour.chest", Quality: intPtr(20), Sockets: 2},
		Stats: StatsPayload{
			Total: 10, P10: 8, P25: 10, P75: 16, FreshCount24h: 5, StaleCount7d: 1, Liquidity: LiquidityHigh,
			Groups: []CurrencyGroupStats{{Currency: "exalted", Name: "崇高石", Count: 10, Lowest: 7, Median: 12, TrimmedMean: 11}},
		},
		Listings: []ListingPayload{
			{Amount: 7, Currency: "exalted"},
			{Amount: 10, Currency: "exalted"},
			{Amount: 12, Currency: "exalted"},
			{Amount: 14, Currency: "exalted"},
			{Amount: 16, Currency: "exalted"},
		},
	}
	d := DecidePrice(req)
	if d.Action != actionList {
		t.Fatalf("action = %q, want list", d.Action)
	}
	if d.Source != sourceRules || d.SourceTW != "行情規則決策" {
		t.Fatalf("source = %s/%s", d.Source, d.SourceTW)
	}
	if d.ListAmount != 12 {
		t.Fatalf("high liquidity should use median, got %g (%s)", d.ListAmount, d.ListPrice)
	}
	if !strings.Contains(d.ListPrice, "崇高石") {
		t.Fatalf("list price missing currency: %q", d.ListPrice)
	}
	if !strings.Contains(d.TitleTW, "立刻掛") {
		t.Fatalf("title = %q", d.TitleTW)
	}
	if len(d.Steps) != 1 || !strings.Contains(d.Steps[0], d.ListPrice) {
		t.Fatalf("steps = %#v", d.Steps)
	}
}

func TestDecidePriceNoComps(t *testing.T) {
	d := DecidePrice(EvaluateRequest{
		Item:        ItemPayload{Name: "測試", Rarity: "Rare"},
		RelaxedNote: "已自動取消 2 條屬性類非核心詞綴；已將非精確詞綴最小值放寬到 80%",
	})
	if d.Action != actionNoQuote {
		t.Fatalf("action = %q, want no_quote", d.Action)
	}
	if !strings.Contains(d.SummaryTW, "不要報價") {
		t.Fatalf("summary = %q", d.SummaryTW)
	}
	if !strings.Contains(d.SummaryTW, "已自動取消") {
		t.Fatalf("summary should say what was relaxed: %q", d.SummaryTW)
	}
	if strings.Contains(d.SummaryTW, "可取消勾選") {
		t.Fatal("must not tell the user to uncheck affixes")
	}
}

func TestDecidePriceVendor(t *testing.T) {
	d := DecidePrice(EvaluateRequest{
		Item:            ItemPayload{Name: "垃圾鎧", Rarity: "Rare", ItemClass: "身體護甲", TradeCategory: "armour.chest"},
		VendorTrashHint: true,
		Stats: StatsPayload{
			Total:  6,
			Groups: []CurrencyGroupStats{{Name: "崇高石", Count: 6, Lowest: 1, Median: 1}},
		},
		Listings: []ListingPayload{{Amount: 1, Currency: "exalted"}, {Amount: 1, Currency: "exalted"}},
	})
	if d.Action != actionVendor {
		t.Fatalf("action = %q, want vendor", d.Action)
	}
	if !strings.Contains(d.TitleTW, "丟商店") {
		t.Fatalf("title = %q", d.TitleTW)
	}
}

func TestDecidePriceImproveDoesNotClaimCraftedSale(t *testing.T) {
	d := DecidePrice(EvaluateRequest{
		Item: ItemPayload{
			Name: "未打品重錘", BaseType: "玄鐵重錘", Rarity: "Rare",
			ItemClass: "雙手錘", TradeCategory: "weapon.twomace",
			Quality: intPtr(0), Sockets: 0,
			Metrics: ItemMetrics{Pdps: floatPtr(400), TotalDps: floatPtr(400)},
		},
		Stats: StatsPayload{
			Total: 8, P10: 10, P25: 12, P75: 18, FreshCount24h: 4, Liquidity: LiquidityMedium,
			Groups: []CurrencyGroupStats{{Name: "崇高石", Count: 8, Lowest: 9, Median: 14}},
		},
		Listings: []ListingPayload{{Amount: 9}, {Amount: 12}, {Amount: 14}, {Amount: 16}},
	})
	if d.Action != actionImprove {
		t.Fatalf("action = %q, want improve", d.Action)
	}
	if !d.Estimate {
		t.Fatal("improve path must label the list price as current-sample, not crafted sale")
	}
	if d.ListAmount <= 0 || d.ListAmount > 16 {
		t.Fatalf("list amount must stay inside samples, got %g", d.ListAmount)
	}
	joined := d.TitleTW + d.SummaryTW + strings.Join(d.Steps, "")
	if !strings.Contains(joined, "估計") && !strings.Contains(joined, "不是加工後") && !strings.Contains(joined, "現況可比") {
		t.Fatalf("must not present crafted sale as fact: %s", joined)
	}
}

func TestDecidePriceCraftBase(t *testing.T) {
	openP, openS := 2, 2
	d := DecidePrice(EvaluateRequest{
		Item: ItemPayload{
			Name: "空詞綴鎧", Rarity: "Rare", ItemClass: "身體護甲", TradeCategory: "armour.chest",
			Quality: intPtr(20), HasAffixInfo: true, PrefixCount: 1, SuffixCount: 1,
			OpenPrefixes: &openP, OpenSuffixes: &openS, CanFracture: true, FracturableModCount: 2,
		},
		Stats: StatsPayload{
			Total: 5, P10: 2, P25: 3, FreshCount24h: 2, Liquidity: LiquidityMedium,
			Groups: []CurrencyGroupStats{{Name: "崇高石", Count: 5, Lowest: 2, Median: 4}},
		},
		Listings: []ListingPayload{{Amount: 2}, {Amount: 3}, {Amount: 4}, {Amount: 5}},
	})
	if d.Action != actionCraftBase {
		t.Fatalf("action = %q, want craft_base", d.Action)
	}
	if !strings.Contains(d.TitleTW, "胚子") {
		t.Fatalf("title = %q", d.TitleTW)
	}
}

func TestDecidePriceWaitWhenIlliquidStale(t *testing.T) {
	d := DecidePrice(EvaluateRequest{
		Item: ItemPayload{Name: "舊貨", Rarity: "Unique", ItemClass: "身體護甲"},
		Stats: StatsPayload{
			Total: 3, FreshCount24h: 0, StaleCount7d: 3, Liquidity: LiquidityIlliquid,
			Groups: []CurrencyGroupStats{{Name: "崇高石", Count: 3, Lowest: 40, Median: 55}},
		},
		Listings: []ListingPayload{{Amount: 40}, {Amount: 55}, {Amount: 60}},
	})
	if d.Action != actionWait {
		t.Fatalf("action = %q, want wait", d.Action)
	}
}

func TestMergeCannotInventOutsideRange(t *testing.T) {
	req := EvaluateRequest{
		Item: ItemPayload{Name: "測試", Rarity: "Rare"},
		Stats: StatsPayload{
			Total: 6, P10: 8, P25: 10, P75: 14, FreshCount24h: 3, Liquidity: LiquidityMedium,
			Groups: []CurrencyGroupStats{{Name: "崇高石", Count: 6, Lowest: 8, Median: 11}},
		},
		Listings: []ListingPayload{{Amount: 8}, {Amount: 10}, {Amount: 11}, {Amount: 14}},
	}
	rules := DecidePrice(req)
	adv := &Advice{Recommended: "40 崇高石", QuickSell: "35 崇高石", HighBall: "50 崇高石", Summary: "可以掛 40"}
	got := MergePriceAdvice(rules, adv, req)
	if got.ListAmount > 14 {
		t.Fatalf("invented price %g outside samples (max 14); rules was %g", got.ListAmount, rules.ListAmount)
	}
	if got.ListAmount > rules.ListAmount {
		t.Fatalf("AI became more aggressive than rules: %g > %g", got.ListAmount, rules.ListAmount)
	}
}

func TestMergeCannotQuoteWhenNoComps(t *testing.T) {
	req := EvaluateRequest{Item: ItemPayload{Name: "無樣本", Rarity: "Rare"}}
	rules := DecidePrice(req)
	adv := &Advice{Recommended: "12 崇高石", QuickSell: "10 崇高石", HighBall: "18 崇高石", Summary: "建議掛 12"}
	got := MergePriceAdvice(rules, adv, req)
	if got.Action != actionNoQuote {
		t.Fatalf("action = %q, want no_quote", got.Action)
	}
	if got.ListPrice != "" && got.Action == actionNoQuote {
		// list price may be empty; action must stay no_quote
	}
	if strings.Contains(got.TitleTW, "立刻掛 12") {
		t.Fatalf("must not invent a quote: %s", got.TitleTW)
	}
}

func TestMergeCannotUpgradeVendor(t *testing.T) {
	req := EvaluateRequest{
		Item:            ItemPayload{Name: "垃圾", Rarity: "Rare", ItemClass: "身體護甲", TradeCategory: "armour.chest"},
		VendorTrashHint: true,
		Stats:           StatsPayload{Total: 4, Groups: []CurrencyGroupStats{{Name: "崇高石", Count: 4, Lowest: 1, Median: 1}}},
		Listings:        []ListingPayload{{Amount: 1}, {Amount: 1}},
	}
	rules := DecidePrice(req)
	adv := &Advice{Recommended: "5 崇高石", QuickSell: "4 崇高石", VendorTrash: false, Summary: "可以掛"}
	got := MergePriceAdvice(rules, adv, req)
	if got.Action != actionVendor {
		t.Fatalf("action = %q, want vendor", got.Action)
	}
}

func TestMergeMarksCraftedPriceAsEstimate(t *testing.T) {
	req := EvaluateRequest{
		Item: ItemPayload{
			Name: "重錘", Rarity: "Rare", ItemClass: "雙手錘", TradeCategory: "weapon.twomace",
			Quality: intPtr(0), Metrics: ItemMetrics{Pdps: floatPtr(400), TotalDps: floatPtr(400)},
		},
		Stats: StatsPayload{
			Total: 6, P10: 10, P25: 12, FreshCount24h: 3, Liquidity: LiquidityMedium,
			Groups: []CurrencyGroupStats{{Name: "崇高石", Count: 6, Lowest: 9, Median: 14}},
		},
		Listings: []ListingPayload{{Amount: 9}, {Amount: 12}, {Amount: 14}},
	}
	rules := DecidePrice(req)
	adv := &Advice{Recommended: "12 崇高石", CraftingAdvice: "打滿品質後可賣 25 崇高石"}
	got := MergePriceAdvice(rules, adv, req)
	if !got.Estimate && !strings.Contains(got.CraftNote, "估計") {
		t.Fatalf("crafted sale must be labeled estimate: %+v", got)
	}
	if strings.Contains(got.TitleTW, "25") {
		t.Fatalf("must not use unverified crafted price in title: %s", got.TitleTW)
	}
}

func TestDecidePriceUsesOfficialCurrencyName(t *testing.T) {
	d := DecidePrice(EvaluateRequest{
		Item: ItemPayload{Name: "測試", Rarity: "Unique"},
		Stats: StatsPayload{
			Total: 4, P25: 2, FreshCount24h: 2, Liquidity: LiquidityMedium,
			Groups: []CurrencyGroupStats{{Currency: "divine", Name: "神聖石", Count: 4, Lowest: 1, Median: 2}},
		},
		Listings: []ListingPayload{{Amount: 1, Currency: "divine"}, {Amount: 2, Currency: "divine"}},
	})
	if !strings.Contains(d.ListPrice, "神聖石") {
		t.Fatalf("want 神聖石, got %q", d.ListPrice)
	}
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
		if strings.Contains(d.TitleTW+d.SummaryTW, bad) {
			t.Fatalf("forbidden name %q in decision", bad)
		}
	}
}
