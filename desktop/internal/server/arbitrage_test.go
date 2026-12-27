package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"poe2-price-checker/internal/arbitrage"
	"poe2-price-checker/internal/trade"
)

func TestArbitrageEndpoints(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	srv.Arbitrage.FetchOverride = func(ctx context.Context, league string) (*arbitrage.SnapshotResponse, error) {
		return &arbitrage.SnapshotResponse{
			OK:         true,
			League:     league,
			LeagueTW:   "瓦爾克拉斯征服者",
			Source:     "test-fixture",
			UpdatedAt:  "2026-12-26T20:00:00-08:00",
			Disclaimer: arbitrage.DisclaimerTW,
			Rates:      arbitrage.CurrencyRates{DivineToExalted: 370.5, ChaosToExalted: 15.93, DivineToChaos: 23.26},
			Routes: []arbitrage.ArbitrageRoute{
				{
					ID:                  "test|exalted->chaos",
					ItemNameEN:          "Essence of Hysteria",
					ItemNameTW:          "浮誇精髓",
					CategoryTW:          "精髓",
					BuyCurrency:         "exalted",
					BuyCurrencyTW:       "崇高石",
					SellCurrency:        "chaos",
					SellCurrencyTW:      "混沌石",
					RouteKey:            "exalted->chaos",
					RouteLabelTW:        "崇高 → 混沌",
					GrossROI1hPct:       52.6,
					GrossROI6hPct:       50.3,
					GrossROI24hPct:      39.1,
					SuggestedQty:        7,
					NetProfitExalted:    596,
					GoldCostSellLeg:     17440,
					GoldCostFullLoop:    225837,
					ProfitPer1kGoldStop: 34.17,
					LiquidityGrade:      "高",
					StabilityGrade:      "穩定",
				},
			},
		}, nil
	}

	// 1. GET /api/arbitrage/snapshot
	resp, err := http.Get(srv.URL() + "/api/arbitrage/snapshot?league=Conquerors+of+Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	var snap arbitrage.SnapshotResponse
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !snap.OK || len(snap.Routes) != 1 || snap.Routes[0].ItemNameTW != "浮誇精髓" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	// 2. POST /api/arbitrage/calc
	calcBody := []byte(`{"itemNameTw":"浮誇精髓","buyCurrency":"exalted","sellCurrency":"chaos","buyRate":162.9,"sellRate":15.6,"budget":1200,"divineToExalted":370.5,"chaosToExalted":15.93}`)
	cResp, err := http.Post(srv.URL()+"/api/arbitrage/calc", "application/json", bytes.NewReader(calcBody))
	if err != nil {
		t.Fatal(err)
	}
	var calcOut arbitrage.CalcResponse
	if err := json.NewDecoder(cResp.Body).Decode(&calcOut); err != nil {
		t.Fatal(err)
	}
	cResp.Body.Close()
	if !calcOut.OK || calcOut.Quantity != 7 || len(calcOut.BuyRatios) == 0 {
		t.Fatalf("unexpected calcOut: %+v", calcOut)
	}

	// 3. POST + GET + DELETE /api/arbitrage/ledger
	addBody := []byte(`{"league":"Conquerors of Wraeclast","itemNameTw":"浮誇精髓","buyCurrency":"exalted","buyAmount":1140,"sellCurrency":"chaos","sellAmount":109,"quantity":7,"goldSpent":17440,"profitExalted":596,"profitDivine":1.61}`)
	lResp, err := http.Post(srv.URL()+"/api/arbitrage/ledger", "application/json", bytes.NewReader(addBody))
	if err != nil {
		t.Fatal(err)
	}
	var ledgerOut arbitrage.LedgerResponse
	if err := json.NewDecoder(lResp.Body).Decode(&ledgerOut); err != nil {
		t.Fatal(err)
	}
	lResp.Body.Close()
	if !ledgerOut.OK || len(ledgerOut.Entries) != 1 || ledgerOut.Summary.TotalProfitExalted != 596 {
		t.Fatalf("unexpected ledger add: %+v", ledgerOut)
	}

	delReq, _ := http.NewRequest(http.MethodDelete, srv.URL()+"/api/arbitrage/ledger?id="+ledgerOut.Entries[0].ID+"&league=Conquerors+of+Wraeclast", nil)
	delReq.Header.Set("Content-Type", "application/json")
	dResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	var delOut arbitrage.LedgerResponse
	_ = json.NewDecoder(dResp.Body).Decode(&delOut)
	dResp.Body.Close()
	if len(delOut.Entries) != 0 {
		t.Fatalf("expected 0 entries after delete, got %d", len(delOut.Entries))
	}
}

func TestArbitrageKlineEndpoint(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	srv.Arbitrage.KlineOverride = func(ctx context.Context, league, item, quote, tf string) (*arbitrage.KlineResponse, error) {
		return &arbitrage.KlineResponse{
			OK:              true,
			ItemID:          item,
			ItemNameZH:      "浮誇精髓",
			Quote:           quote,
			QuoteNameZH:     arbitrage.CurrencyNameTW(quote),
			Timeframe:       tf,
			AvailableQuotes: []string{"exalted", "chaos", "divine"},
			Candles: []arbitrage.KlineCandle{
				{TS: 1798300800, TimeLabel: "12-26 10:00", Open: 150, High: 162, Low: 145, Close: 158, Volume: 120, Stock: 400},
				{TS: 1798304400, TimeLabel: "12-26 11:00", Open: 158, High: 171, Low: 154, Close: 166, Volume: 185, Stock: 430},
			},
			LastPrice:  166,
			ChangePct:  10.67,
			High24h:    171,
			Low24h:     145,
			Volume24h:  305,
			Source:     "GGG 官方交易所小時級歷史",
			Disclaimer: arbitrage.KlineDisclaimer1hTW,
		}, nil
	}

	resp, err := http.Get(srv.URL() + "/api/arbitrage/kline?item=essence-of-hysteria&quote=exalted&tf=1h")
	if err != nil {
		t.Fatal(err)
	}
	var out arbitrage.KlineResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !out.OK || len(out.Candles) != 2 || out.LastPrice != 166 || len(out.AvailableQuotes) != 3 {
		t.Fatalf("unexpected kline response: %+v", out)
	}
}
