package arbitrage

import (
	"testing"
)

func TestBuildHourlyCandlesAndAvailableQuotes(t *testing.T) {
	item := "Metadata/Items/Currency/CurrencyEssenceHysteria"
	baseEpoch := int64(1798300800)
	hours := []HourSnapshot{
		{
			Epoch: baseEpoch,
			Pairs: map[pairKey]MarketObs{
				makePairKey(item, BaseExalted): {A: BaseExalted, B: item, VolA: 15000, VolB: 100, HighStockB: 300, LowRatA: 140, LowRatB: 1, HighRatA: 160, HighRatB: 1},
				makePairKey(item, BaseChaos):   {A: item, B: BaseChaos, VolA: 200, VolB: 3000, HighStockA: 400, LowRatA: 1, LowRatB: 14, HighRatA: 1, HighRatB: 16},
			},
		},
		{
			Epoch: baseEpoch + 3600,
			Pairs: map[pairKey]MarketObs{
				makePairKey(item, BaseExalted): {A: BaseExalted, B: item, VolA: 16500, VolB: 100, HighStockB: 320, LowRatA: 155, LowRatB: 1, HighRatA: 175, HighRatB: 1},
				makePairKey(item, BaseChaos):   {A: item, B: BaseChaos, VolA: 200, VolB: 3120, HighStockA: 420, LowRatA: 1, LowRatB: 15, HighRatA: 1, HighRatB: 17},
			},
		},
	}

	candles, avail := BuildHourlyCandles(hours, item, "exalted")
	if len(avail) != 2 || avail[0] != "exalted" || avail[1] != "chaos" {
		t.Fatalf("available_quotes = %v, want [exalted chaos]", avail)
	}
	if len(candles) != 2 {
		t.Fatalf("len(candles) = %d, want 2", len(candles))
	}
	if candles[0].Close != 150 || candles[1].Open != 150 || candles[1].Close != 165 {
		t.Fatalf("unexpected OHLC: %+v", candles)
	}
	if candles[1].High < candles[1].Close || candles[1].Low > candles[1].Open {
		t.Fatalf("wick invariant violated: %+v", candles[1])
	}
}

func TestBuildDailyCandlesFromNinja(t *testing.T) {
	var p ninjaDetailsPayload
	p.Pairs = append(p.Pairs, struct {
		ID                 string  `json:"id"`
		Rate               float64 `json:"rate"`
		VolumePrimaryValue float64 `json:"volumePrimaryValue"`
		History            []struct {
			Timestamp          string  `json:"timestamp"`
			Rate               float64 `json:"rate"`
			VolumePrimaryValue float64 `json:"volumePrimaryValue"`
		} `json:"history"`
	}{
		ID: "divine",
		History: []struct {
			Timestamp          string  `json:"timestamp"`
			Rate               float64 `json:"rate"`
			VolumePrimaryValue float64 `json:"volumePrimaryValue"`
		}{
			{Timestamp: "2026-12-27T00:00:00Z", Rate: 10.5, VolumePrimaryValue: 2500},
			{Timestamp: "2026-12-26T00:00:00Z", Rate: 9.5, VolumePrimaryValue: 2100},
		},
	})

	candles, avail := BuildDailyCandlesFromNinja(p, "divine")
	if len(avail) != 1 || avail[0] != "divine" {
		t.Fatalf("avail = %v, want [divine]", avail)
	}
	if len(candles) != 2 {
		t.Fatalf("len(candles) = %d, want 2", len(candles))
	}
	// Sorted ascending: 12-26 first, 12-27 second.
	if candles[0].TimeLabel != "12-26" || candles[1].TimeLabel != "12-27" {
		t.Fatalf("unexpected order: %+v", candles)
	}
	if candles[1].Open != 9.5 || candles[1].Close != 10.5 {
		t.Fatalf("unexpected daily OHLC: %+v", candles[1])
	}
}
