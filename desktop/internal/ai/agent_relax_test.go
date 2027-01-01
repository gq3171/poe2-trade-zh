package ai

import (
	"reflect"
	"strings"
	"testing"
)

// 混合通貨的初始掛單（無匯率）不能再混算：只取數量最多的同一通貨統計。
func TestBestCompAnchorMixedCurrenciesNotPooled(t *testing.T) {
	req := EvaluateRequest{
		Listings: []ListingPayload{
			{Amount: 1, Currency: "divine"},
			{Amount: 30, Currency: "exalted"},
			{Amount: 20, Currency: "exalted"},
			{Amount: 25, Currency: "exalted"},
		},
	}
	anchor, ok := bestCompAnchor(req, nil, CurrencyRates{})
	if !ok {
		t.Fatal("expected anchor from initial listings")
	}
	if anchor.currency != "崇高石" {
		t.Fatalf("currency = %q, want 崇高石 (largest single-currency group only)", anchor.currency)
	}
	if anchor.count != 3 {
		t.Fatalf("count = %d, want 3 (divine listing excluded)", anchor.count)
	}
	if anchor.lowest != 20 || anchor.median != 25 || anchor.trimmed != 25 {
		t.Fatalf("lowest/median/trimmed = %g/%g/%g, want 20/25/25", anchor.lowest, anchor.median, anchor.trimmed)
	}
}

// 有匯率時，混合通货的初始掛單應統一換算為崇高石再統計。
func TestBestCompAnchorUnifiedConversionWithRates(t *testing.T) {
	req := EvaluateRequest{
		Listings: []ListingPayload{
			{Amount: 1, Currency: "divine"},
			{Amount: 30, Currency: "exalted"},
		},
	}
	anchor, ok := bestCompAnchor(req, nil, CurrencyRates{DivineToExalted: 200})
	if !ok {
		t.Fatal("expected anchor")
	}
	if anchor.currency != "崇高石" {
		t.Fatalf("currency = %q, want 崇高石", anchor.currency)
	}
	if anchor.count != 2 {
		t.Fatalf("count = %d, want 2", anchor.count)
	}
	// 1 神聖石 = 200 崇高石 -> converted sample [200, 30]: lowest 30, median 115.
	if anchor.lowest != 30 || anchor.median != 115 {
		t.Fatalf("lowest/median = %g/%g, want 30/115", anchor.lowest, anchor.median)
	}
}

// 釣魚單與非正金額掛單必須被排除，且不計入 count。
func TestBestCompAnchorExcludesBaitAndNonPositive(t *testing.T) {
	req := EvaluateRequest{
		Listings: []ListingPayload{
			{Amount: 10, Currency: "exalted"},
			{Amount: 5, Currency: "exalted", IsBait: true},
			{Amount: 8, Currency: "exalted", IsBait: true},
			{Amount: 0, Currency: "exalted"},
			{Amount: -3, Currency: "exalted"},
			{Amount: 12, Currency: "exalted"},
		},
	}
	anchor, ok := bestCompAnchor(req, nil, CurrencyRates{})
	if !ok {
		t.Fatal("expected anchor")
	}
	if anchor.count != 2 {
		t.Fatalf("count = %d, want 2 (bait and zero/negative dropped)", anchor.count)
	}
	if anchor.lowest != 10 || anchor.median != 11 || anchor.trimmed != 11 {
		t.Fatalf("lowest/median/trimmed = %g/%g/%g, want 10/11/11", anchor.lowest, anchor.median, anchor.trimmed)
	}
	if anchor.source != "目前查價結果" {
		t.Fatalf("source = %q", anchor.source)
	}
}

// 已換算的檢索輪錨點，不能被未換算的混合通货初始掛單覆蓋（即使數量較多）。
func TestBestCompAnchorKeepsConvertedStepOverMixedListings(t *testing.T) {
	steps := []SearchStep{{
		Round:       1,
		Strategy:    "search_market",
		Total:       2,
		Lowest:      50,
		Median:      80,
		TrimmedMean: 78,
		Currency:    "崇高石",
	}}
	req := EvaluateRequest{
		Listings: []ListingPayload{
			{Amount: 10, Currency: "chaos"},
			{Amount: 20, Currency: "chaos"},
			{Amount: 30, Currency: "chaos"},
			{Amount: 1, Currency: "divine"},
		},
	}
	anchor, ok := bestCompAnchor(req, steps, CurrencyRates{})
	if !ok {
		t.Fatal("expected anchor")
	}
	if anchor.source != "第 1 輪檢索" {
		t.Fatalf("source = %q, want converted step anchor to be kept", anchor.source)
	}
	if anchor.median != 80 || anchor.currency != "崇高石" || anchor.count != 2 {
		t.Fatalf("anchor = %+v, want step anchor preserved", anchor)
	}
}

// 混合通货但成功換算且數量不少於檢索輪時，初始掛單才可以覆蓋。
func TestBestCompAnchorConvertedInitialReplacesStep(t *testing.T) {
	steps := []SearchStep{{
		Round:       1,
		Strategy:    "search_market",
		Total:       2,
		Lowest:      50,
		Median:      80,
		TrimmedMean: 78,
		Currency:    "崇高石",
	}}
	req := EvaluateRequest{
		Listings: []ListingPayload{
			{Amount: 1, Currency: "divine"}, // = 200 崇高石
			{Amount: 300, Currency: "exalted"},
			{Amount: 320, Currency: "exalted"},
		},
	}
	anchor, ok := bestCompAnchor(req, steps, CurrencyRates{DivineToExalted: 200})
	if !ok {
		t.Fatal("expected anchor")
	}
	if anchor.source != "目前查價結果" {
		t.Fatalf("source = %q, want converted initial listings to replace step", anchor.source)
	}
	if anchor.currency != "崇高石" || anchor.count != 3 {
		t.Fatalf("anchor = %+v, want converted initial listings", anchor)
	}
	// converted sample [200, 300, 320] -> lowest 200, median 300.
	if anchor.lowest != 200 || anchor.median != 300 {
		t.Fatalf("lowest/median = %g/%g, want 200/300", anchor.lowest, anchor.median)
	}
}

// 單一通貨、無釣魚單場景：deterministicVerdict 輸出與既有行為一致，
// 且有沒有匯率都不影響結果。
func TestDeterministicVerdictSingleCurrencyUnchanged(t *testing.T) {
	req := EvaluateRequest{
		Listings: []ListingPayload{
			{Amount: 100, Currency: "exalted"},
			{Amount: 150, Currency: "exalted"},
			{Amount: 200, Currency: "exalted"},
		},
	}
	adv := deterministicVerdict(req, nil, CurrencyRates{})
	if adv == nil {
		t.Fatal("expected verdict")
	}
	if adv.QuickSell != "100 崇高石" {
		t.Fatalf("quickSell = %q, want %q", adv.QuickSell, "100 崇高石")
	}
	if adv.Recommended != "150 崇高石" {
		t.Fatalf("recommended = %q, want %q", adv.Recommended, "150 崇高石")
	}
	if adv.HighBall != "168.8 崇高石" {
		t.Fatalf("highBall = %q, want %q", adv.HighBall, "168.8 崇高石")
	}
	if adv.Confidence != "中" {
		t.Fatalf("confidence = %q, want 中", adv.Confidence)
	}
	if !strings.Contains(adv.Summary, "目前查價結果") || !strings.Contains(adv.Summary, "3 筆參考掛單") {
		t.Fatalf("summary = %q", adv.Summary)
	}
	// 匯率存在時，單一通貨結果必须完全相同（不做多餘換算）。
	adv2 := deterministicVerdict(req, nil, CurrencyRates{DivineToExalted: 200, ChaosToExalted: 0.2})
	if adv2 == nil {
		t.Fatal("expected verdict with rates")
	}
	if !reflect.DeepEqual(adv2, adv) {
		t.Fatalf("rates changed single-currency verdict:\n %+v\n %+v", adv2, adv)
	}
}

// 全部是釣魚單／無效金額時，沒有錨點也没有備援報價。
func TestDeterministicVerdictAllBaitNoVerdict(t *testing.T) {
	req := EvaluateRequest{
		Listings: []ListingPayload{
			{Amount: 5, Currency: "exalted", IsBait: true},
			{Amount: 0, Currency: "exalted"},
		},
	}
	if adv := deterministicVerdict(req, nil, CurrencyRates{DivineToExalted: 200}); adv != nil {
		t.Fatalf("expected nil verdict, got %+v", adv)
	}
}
