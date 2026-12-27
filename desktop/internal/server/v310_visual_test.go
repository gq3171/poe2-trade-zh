package server

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"poe2-price-checker/internal/arbitrage"
	"poe2-price-checker/internal/trade"
)

func TestV310VisualVerify(t *testing.T) {
	if os.Getenv("RUN_V310_VISUAL") != "1" {
		t.Skip("set RUN_V310_VISUAL=1 to run headless Chrome visual verification")
	}
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())

	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	srv.Arbitrage.FetchOverride = func(ctx context.Context, league string) (*arbitrage.SnapshotResponse, error) {
		return &arbitrage.SnapshotResponse{
			OK:            true,
			League:        arbitrage.DefaultLeague,
			LeagueTW:      "瓦爾克拉斯征服者",
			Source:        "GGG 官方交易所歷史 + poe2scout",
			UpdatedAt:     time.Now().Format(time.RFC3339),
			SnapshotEpoch: 1798336800,
			HoursLoaded:   24,
			Disclaimer:    arbitrage.DisclaimerTW,
			Rates:         arbitrage.CurrencyRates{DivineToExalted: 370.5, ChaosToExalted: 15.93, DivineToChaos: 23.26},
			Routes: []arbitrage.ArbitrageRoute{
				{
					ID: "hysteria|exalted->chaos", ItemBaseID: "essence-of-hysteria", ItemAPIID: "essence-of-hysteria",
					ItemNameEN: "Essence of Hysteria", ItemNameTW: "浮誇精髓", CategoryID: "Essences", CategoryTW: "精髓",
					BuyCurrency: "exalted", BuyCurrencyTW: "崇高石", SellCurrency: "chaos", SellCurrencyTW: "混沌石",
					RouteKey: "exalted->chaos", RouteLabelTW: "崇高 → 混沌",
					BuyLeg: arbitrage.LegSummary{
						Currency: "exalted", CurrencyTW: "崇高石", VWAP: 162.9, RatioLow: 150, RatioHigh: 178,
						VolumeItem1h: 89, VolumeItem6h: 540, HighestStock: 420, HoursTraded: 6,
						AlvaRatio: arbitrage.BestAlvaRatio(162.9, 100, 0.4),
					},
					SellLeg: arbitrage.LegSummary{
						Currency: "chaos", CurrencyTW: "混沌石", VWAP: 15.60, RatioLow: 14.8, RatioHigh: 16.4,
						VolumeItem1h: 603, VolumeItem6h: 3420, HighestStock: 980, HoursTraded: 6,
						AlvaRatio: arbitrage.BestAlvaRatio(15.60, 100, 0.4),
					},
					ReturnRatio:         arbitrage.BestAlvaRatio(15.93, 50, 0.4),
					GrossROI1hPct:       52.6, GrossROI6hPct: 50.3, GrossROI24hPct: 39.1,
					SuggestedQty:        7, SampleBuyExalted: 1140, SampleSellProceeds: 109.2, SampleReturnExalted: 1737, NetProfitExalted: 596,
					GoldCostSellLeg:     17440, GoldCostReturnLeg: 208397, GoldCostFullLoop: 225837,
					ProfitPer1kGoldStop: 34.2, ProfitPer1kGoldLoop: 2.6,
					LiquidityGrade:      "高", StabilityGrade: "穩定",
				},
			},
		}, nil
	}

	// Realistic 24-hour candlestick series for 浮誇精髓 / 崇高石
	closes := []float64{
		142.0, 144.5, 143.2, 146.8, 149.0, 147.5, 151.2, 154.0,
		152.6, 150.4, 153.8, 157.5, 156.0, 159.4, 162.1, 160.2,
		158.0, 161.5, 165.0, 163.4, 166.8, 169.2, 167.5, 171.4,
	}
	vols := []float64{
		78, 92, 65, 118, 134, 88, 146, 162,
		105, 96, 128, 175, 112, 154, 189, 121,
		108, 142, 198, 136, 184, 215, 149, 228,
	}
	srv.Arbitrage.KlineOverride = func(ctx context.Context, league, item, quote, tf string) (*arbitrage.KlineResponse, error) {
		candles := make([]arbitrage.KlineCandle, 0, len(closes))
		start := time.Date(2026, 12, 26, 0, 0, 0, 0, time.Local)
		hi24, lo24, vol24 := 0.0, 999999.0, 0.0
		for i, cl := range closes {
			op := cl - 1.5
			if i > 0 {
				op = closes[i-1]
			}
			hi := math.Max(op, cl) + 2.8 + float64(i%3)*1.1
			lo := math.Min(op, cl) - 2.4 - float64((i+1)%3)*0.9
			if hi > hi24 {
				hi24 = hi
			}
			if lo < lo24 {
				lo24 = lo
			}
			vol24 += vols[i]
			ts := start.Add(time.Duration(i) * time.Hour)
			candles = append(candles, arbitrage.KlineCandle{
				TS:        ts.Unix(),
				TimeLabel: ts.Format("01-02 15:00"),
				Open:      math.Round(op*10) / 10,
				High:      math.Round(hi*10) / 10,
				Low:       math.Round(lo*10) / 10,
				Close:     cl,
				Volume:    vols[i],
				Stock:     380 + int64(i*7),
			})
		}
		return &arbitrage.KlineResponse{
			OK:              true,
			ItemID:          item,
			ItemNameZH:      "浮誇精髓",
			ItemNameEN:      "Essence of Hysteria",
			Quote:           quote,
			QuoteNameZH:     arbitrage.CurrencyNameTW(quote),
			Timeframe:       tf,
			AvailableQuotes: []string{"exalted", "chaos", "divine"},
			Candles:         candles,
			LastPrice:       closes[len(closes)-1],
			ChangePct:       math.Round((closes[len(closes)-1]-closes[0])/closes[0]*1000) / 10,
			High24h:         math.Round(hi24*10) / 10,
			Low24h:          math.Round(lo24*10) / 10,
			Volume24h:       vol24,
			Source:          "GGG 官方交易所小時級歷史",
			Disclaimer:      arbitrage.KlineDisclaimer1hTW,
		}, nil
	}

	rootDir := filepath.Join("..", "..")
	outKline := filepath.Join(rootDir, "overlay_v310_kline.png")

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join(rootDir, "tests", "verify_v310_ui.mjs"), srv.URL(), outKline)
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("verify_v310_ui.mjs failed: %v", err)
	}
}
