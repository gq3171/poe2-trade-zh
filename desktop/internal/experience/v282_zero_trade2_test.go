package experience

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/meta"
)

type stubIntel struct {
	items []meta.UniqueQuote
	err   error
}

func (s stubIntel) MarketUniqueSnapshot(ctx context.Context, league string) ([]meta.UniqueQuote, error) {
	return s.items, s.err
}

type stubEconomy struct{ empty bool }

func (s stubEconomy) LeagueCurrencyRates(ctx context.Context, league string) meta.CurrencyQuote {
	if s.empty {
		return meta.CurrencyQuote{}
	}
	return meta.CurrencyQuote{DivineToExalted: 350, DivineToChaos: 25, ChaosToExalted: 14}
}

func (s stubEconomy) EmotionPricesExalted(ctx context.Context, league string) map[string]float64 {
	return nil
}

func TestMain(m *testing.M) {
	ai.SetEconomySource(stubEconomy{})
	SetMarketIntelSource(stubIntel{items: []meta.UniqueQuote{
		{Category: "武器", Name: "Runeseeker's Call", BaseType: "Runic Fork", DivineValue: 300, Change7dPct: 1.4},
		{Category: "飾品", Name: "Surging Ring", BaseType: "Ruby Ring", DivineValue: 12, Change7dPct: 180},
	}})
	os.Exit(m.Run())
}

type countingSearcher struct{ calls atomic.Int32 }

func (c *countingSearcher) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	c.calls.Add(1)
	return 200, []byte(`{"id":"q","total":0,"result":[]}`), nil
}

func TestRefreshMarketMakesZeroTrade2Calls(t *testing.T) {
	st := NewStore(t.TempDir())
	cs := &countingSearcher{}
	exp, err := RefreshMarket(context.Background(), st, ai.NewClient(), ai.Settings{}, false, cs, "ZeroTrade2League")
	if err != nil {
		t.Fatal(err)
	}
	if n := cs.calls.Load(); n != 0 {
		t.Fatalf("RefreshMarket made %d GGG Trade2 calls, want 0", n)
	}
	if exp.LastMarketRefresh.IsZero() {
		t.Fatal("expected refresh from poe.ninja snapshot to be marked successful")
	}
	found := false
	for _, l := range exp.MarketLessons {
		if l.Source == SourceMarketSnapshot {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected market snapshot lessons, got %+v", exp.MarketLessons)
	}
}

func TestRefreshMarketExternalUnavailableKeepsLessons(t *testing.T) {
	SetMarketIntelSource(stubIntel{err: errors.New("offline")})
	ai.SetEconomySource(stubEconomy{empty: true})
	defer func() {
		ai.SetEconomySource(stubEconomy{})
		SetMarketIntelSource(stubIntel{items: []meta.UniqueQuote{{Category: "武器", Name: "X", DivineValue: 3}}})
	}()
	st := NewStore(t.TempDir())
	cs := &countingSearcher{}
	exp, err := RefreshMarket(context.Background(), st, ai.NewClient(), ai.Settings{}, false, cs, "OfflineLeague")
	if err != nil {
		t.Fatal(err)
	}
	if cs.calls.Load() != 0 {
		t.Fatalf("RefreshMarket fell back to Trade2: %d calls", cs.calls.Load())
	}
	if !exp.LastMarketRefresh.IsZero() {
		t.Fatal("unavailable external sources must not mark refresh successful")
	}
}
