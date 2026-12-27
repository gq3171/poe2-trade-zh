package server

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"poe2-price-checker/internal/arbitrage"
	"poe2-price-checker/internal/trade"
)

func TestV300VisualVerify(t *testing.T) {
	if os.Getenv("RUN_V300_VISUAL") != "1" {
		t.Skip("set RUN_V300_VISUAL=1 to run headless Chrome visual verification")
	}
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())

	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	c7Hys := 38.4
	c7Uht := 62.1
	srv.Arbitrage.FetchOverride = func(ctx context.Context, league string) (*arbitrage.SnapshotResponse, error) {
		return &arbitrage.SnapshotResponse{
			OK:            true,
			League:        arbitrage.DefaultLeague,
			LeagueTW:      "瓦爾克拉斯征服者",
			Source:        "GGG 官方交易所歷史 + poe2scout",
			UpdatedAt:     time.Now().Format(time.RFC3339),
			SnapshotEpoch: 1798336800,
			HoursLoaded:   8,
			Disclaimer:    arbitrage.DisclaimerTW,
			Rates: arbitrage.CurrencyRates{
				DivineToExalted: 370.5,
				ChaosToExalted:  15.93,
				DivineToChaos:   23.26,
			},
			Routes: []arbitrage.ArbitrageRoute{
				{
					ID: "hysteria|exalted->chaos", ItemBaseID: "hysteria", ItemAPIID: "essence-of-hysteria",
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
				{
					ID: "sinistral|exalted->chaos", ItemBaseID: "sinistral", ItemAPIID: "omen-of-sinistral-necromancy",
					ItemNameEN: "Omen of Sinistral Necromancy", ItemNameTW: "左旋死靈術之兆", CategoryID: "Ritual", CategoryTW: "預兆",
					BuyCurrency: "exalted", BuyCurrencyTW: "崇高石", SellCurrency: "chaos", SellCurrencyTW: "混沌石",
					RouteKey: "exalted->chaos", RouteLabelTW: "崇高 → 混沌",
					BuyLeg: arbitrage.LegSummary{
						Currency: "exalted", CurrencyTW: "崇高石", VWAP: 110.1, RatioLow: 105, RatioHigh: 118,
						VolumeItem1h: 2004, VolumeItem6h: 11800, HighestStock: 3500, HoursTraded: 6,
						AlvaRatio: arbitrage.BestAlvaRatio(110.1, 100, 0.4),
					},
					SellLeg: arbitrage.LegSummary{
						Currency: "chaos", CurrencyTW: "混沌石", VWAP: 9.377, RatioLow: 9.0, RatioHigh: 9.8,
						VolumeItem1h: 7981, VolumeItem6h: 45000, HighestStock: 6200, HoursTraded: 6,
						AlvaRatio: arbitrage.BestAlvaRatio(9.377, 100, 0.4),
					},
					ReturnRatio:         arbitrage.BestAlvaRatio(15.93, 50, 0.4),
					GrossROI1hPct:       35.7, GrossROI6hPct: 33.2, GrossROI24hPct: 28.1,
					SuggestedQty:        10, SampleBuyExalted: 1101, SampleSellProceeds: 93.8, SampleReturnExalted: 1482, NetProfitExalted: 381,
					GoldCostSellLeg:     14880, GoldCostReturnLeg: 177806, GoldCostFullLoop: 192686,
					ProfitPer1kGoldStop: 25.6, ProfitPer1kGoldLoop: 2.0,
					LiquidityGrade:      "高", StabilityGrade: "穩定",
				},
				{
					ID: "fracture|exalted->divine", ItemBaseID: "fracture", ItemAPIID: "fracturing-orb",
					ItemNameEN: "Fracturing Orb", ItemNameTW: "破裂石", CategoryID: "Currency", CategoryTW: "通貨",
					BuyCurrency: "exalted", BuyCurrencyTW: "崇高石", SellCurrency: "divine", SellCurrencyTW: "神聖石",
					RouteKey: "exalted->divine", RouteLabelTW: "崇高 → 神聖",
					BuyLeg: arbitrage.LegSummary{
						Currency: "exalted", CurrencyTW: "崇高石", VWAP: 791.0, RatioLow: 760, RatioHigh: 815,
						VolumeItem1h: 116, VolumeItem6h: 720, HighestStock: 640, HoursTraded: 6,
						AlvaRatio: arbitrage.BestAlvaRatio(791.0, 100, 0.4),
					},
					SellLeg: arbitrage.LegSummary{
						Currency: "divine", CurrencyTW: "神聖石", VWAP: 2.655, RatioLow: 2.55, RatioHigh: 2.75,
						VolumeItem1h: 4099, VolumeItem6h: 22100, HighestStock: 1850, HoursTraded: 6,
						AlvaRatio: arbitrage.BestAlvaRatio(2.655, 100, 0.4),
					},
					ReturnRatio:         arbitrage.BestAlvaRatio(370.5, 50, 0.4),
					GrossROI1hPct:       24.3, GrossROI6hPct: 24.5, GrossROI24hPct: 22.9,
					SuggestedQty:        2, SampleBuyExalted: 1582, SampleSellProceeds: 5.31, SampleReturnExalted: 1967, NetProfitExalted: 385,
					GoldCostSellLeg:     4000, GoldCostReturnLeg: 236040, GoldCostFullLoop: 240040,
					ProfitPer1kGoldStop: 96.3, ProfitPer1kGoldLoop: 1.6,
					LiquidityGrade:      "高", StabilityGrade: "穩定",
				},
			},
			Radar: []arbitrage.RadarItem{
				{
					ItemBaseID: "uhtred", ItemAPIID: "uhtreds-exodus", ItemNameEN: "Uhtred's Exodus", ItemNameTW: "烏特雷的出走",
					CategoryID: "Fragments", CategoryTW: "碎片", RefCurrency: "divine", RefCurrencyTW: "神聖石",
					PricePrev: 47.78, PriceNow: 69.23, Change24hPct: 44.9, Change7dPct: &c7Uht,
					Volume24hDivine: 2423, VolumeSurgePct: 86.2,
				},
				{
					ItemBaseID: "primate", ItemAPIID: "primate-idol", ItemNameEN: "Primate Idol", ItemNameTW: "靈長魔偶",
					CategoryID: "Idols", CategoryTW: "魔偶", RefCurrency: "chaos", RefCurrencyTW: "混沌石",
					PricePrev: 8.36, PriceNow: 11.53, Change24hPct: 37.9, Change7dPct: &c7Hys,
					Volume24hDivine: 219, VolumeSurgePct: 54.0,
				},
			},
		}, nil
	}

	rootDir := filepath.Join("..", "..")
	outArb := filepath.Join(rootDir, "overlay_v300_arbitrage.png")
	outCalc := filepath.Join(rootDir, "overlay_v300_calc.png")

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join(rootDir, "tests", "verify_v300_ui.mjs"), srv.URL(), outArb, outCalc)
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("verify_v300_ui.mjs failed: %v", err)
	}
}
