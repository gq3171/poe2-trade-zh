package ai

import (
	"context"
	"os"
	"strings"
	"testing"

	"poe2-price-checker/internal/meta"
)

// stubEconomy serves deterministic offline economy data so unit tests never hit the network.
type stubEconomy struct{}

func (stubEconomy) LeagueCurrencyRates(ctx context.Context, league string) meta.CurrencyQuote {
	switch league {
	case "CurrencyCacheLeague":
		return meta.CurrencyQuote{DivineToExalted: 185, DivineToChaos: 37, ChaosToExalted: 5}
	case "MultiCurrencyTestLeague", "AnointCostLeague":
		return meta.CurrencyQuote{DivineToExalted: 300, DivineToChaos: 60, ChaosToExalted: 5}
	}
	return meta.CurrencyQuote{DivineToExalted: 350, DivineToChaos: 25, ChaosToExalted: 14}
}

func (stubEconomy) EmotionPricesExalted(ctx context.Context, league string) map[string]float64 {
	return map[string]float64{strings.ToLower("Diluted Liquid Ire"): 2}
}

func TestMain(m *testing.M) {
	SetEconomySource(stubEconomy{})
	os.Exit(m.Run())
}
