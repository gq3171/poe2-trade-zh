package experience

import (
	"strings"
	"testing"

	"poe2-price-checker/internal/ai"
)

func bootListing(account string, amount float64, currency string, ilvl int, mods []string) ai.ListingPayload {
	return ai.ListingPayload{
		Amount:   amount,
		Currency: currency,
		Account:  account,
		Mods:     mods,
		Params:   &ai.ListingParams{Ilvl: ilvl, Sockets: 2},
	}
}

func TestIngestAndLearnCapturesReusableParamRegularities(t *testing.T) {
	st := NewStore(t.TempDir())
	rates := ai.CurrencyRates{DivineToExalted: 100, DivineToChaos: 50, ChaosToExalted: 2}
	listings := []ai.ListingPayload{
		bootListing("a", 6, "divine", 82, []string{"增加 35% 移動速度", "+120 最大生命"}),
		bootListing("b", 7, "divine", 83, []string{"增加 35% 移動速度", "+110 最大生命"}),
		bootListing("c", 5, "divine", 82, []string{"增加 34% 移動速度", "+105 最大生命"}),
		bootListing("d", 8, "divine", 82, []string{"增加 35% 移動速度", "+98 最大生命"}),
		bootListing("a", 12, "exalted", 74, []string{"+40 最大生命"}),
		bootListing("b", 15, "exalted", 75, []string{"+45 最大生命"}),
		bootListing("c", 18, "exalted", 76, []string{"+50 最大生命"}),
		bootListing("d", 20, "exalted", 75, []string{"+55 最大生命"}),
	}
	exp, learned, err := st.IngestAndLearn("Conquerors of Wraeclast", "armour.boots", "靴子", "精細脛甲", "Rare", "", listings, rates)
	if err != nil {
		t.Fatal(err)
	}
	if !learned {
		t.Fatalf("expected category-level learning, lessons=%+v pool=%d", exp.MarketLessons, len(exp.ListingPool))
	}
	var cmp Lesson
	for _, l := range exp.MarketLessons {
		if l.Source == SourceMarketCompare {
			cmp = l
			break
		}
	}
	if cmp.ID == "" {
		t.Fatal("missing market_compare lesson")
	}
	if !strings.Contains(cmp.Text, "市集規律") || !strings.Contains(cmp.Text, "靴子") {
		t.Fatalf("lesson should be a reusable regularity, got %q", cmp.Text)
	}
	if strings.Contains(cmp.Text, "精細脛甲") {
		t.Fatalf("category regularity must not be a one-off base note: %q", cmp.Text)
	}
	if len(cmp.Params) == 0 && len(cmp.Patterns) == 0 {
		t.Fatal("expected parameter or affix regularities")
	}
	foundIlvl := false
	for _, p := range cmp.Params {
		if p.Key == "ilvl" || p.Key == "move_speed" || p.Key == "life" {
			foundIlvl = true
		}
	}
	if !foundIlvl && !strings.Contains(cmp.Text, "移動速度") && !strings.Contains(cmp.Text, "物品等級") {
		t.Fatalf("expected valuation-parameter regularity, params=%+v text=%q", cmp.Params, cmp.Text)
	}

	ctx := st.BuildPromptContext("Conquerors of Wraeclast", "靴子", "重裝脛甲")
	if !strings.Contains(ctx, "市集對照") {
		t.Fatalf("later evaluation context missing 市集對照: %q", ctx)
	}
	hints := st.LearnedHints("Conquerors of Wraeclast", "靴子", "重裝脛甲", "armour.boots")
	if len(hints) == 0 {
		t.Fatal("hints should reuse the boots regularity for a different base")
	}
}

func TestIngestAndLearnDoesNotLearnFromThreeListings(t *testing.T) {
	st := NewStore(t.TempDir())
	rates := ai.CurrencyRates{DivineToExalted: 100, ChaosToExalted: 2, DivineToChaos: 50}
	listings := []ai.ListingPayload{
		bootListing("a", 6, "divine", 82, []string{"增加 35% 移動速度"}),
		bootListing("b", 12, "exalted", 74, []string{"+40 最大生命"}),
		bootListing("c", 15, "exalted", 75, []string{"+45 最大生命"}),
	}
	_, learned, err := st.IngestAndLearn("Conquerors of Wraeclast", "armour.boots", "靴子", "", "Rare", "", listings, rates)
	if err != nil {
		t.Fatal(err)
	}
	if learned {
		t.Fatal("a one-off handful of listings must not become a market regularity")
	}
}

func TestLearnStalePoolsMakesZeroTrade2Calls(t *testing.T) {
	if Trade2LearnMaxRequests != 0 {
		t.Fatalf("Trade2LearnMaxRequests = %d, want 0 dedicated Trade2 calls", Trade2LearnMaxRequests)
	}
	st := NewStore(t.TempDir())
	_, n, err := st.LearnStalePools("Conquerors of Wraeclast", ai.CurrencyRates{})
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("empty pool learned %d keys", n)
	}
}
