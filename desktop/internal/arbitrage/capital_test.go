package arbitrage

import (
	"math"
	"strings"
	"testing"
)

func augmentationRoute(qty int, profit float64) ArbitrageRoute {
	buy := AlvaRatio{ItemQty: 17, CurrencyQty: 3, Display: "17 : 3"}
	sell := AlvaRatio{ItemQty: 1125, CurrencyQty: 1, Display: "1125 : 1"}
	r := ArbitrageRoute{
		ID:             "aug|exalted->divine",
		ItemNameEN:     "Orb of Augmentation",
		ItemNameTW:     "增幅石",
		BuyCurrency:    "exalted",
		BuyCurrencyTW:  "崇高石",
		SellCurrency:   "divine",
		SellCurrencyTW: "神聖石",
		RouteKey:       "exalted->divine",
		RouteLabelTW:   "崇高 → 神聖",
		BuyLeg: LegSummary{
			Currency: "exalted", CurrencyTW: "崇高石", VWAP: 3.0 / 17.0,
			SpreadPct: 4, VolumeItem1h: 28000, VolumeItem6h: 90000, HighestStock: 50000, HoursTraded: 6,
			AlvaRatio: buy,
		},
		SellLeg: LegSummary{
			Currency: "divine", CurrencyTW: "神聖石", VWAP: 1.0 / 1125.0,
			SpreadPct: 3, VolumeItem1h: 9000, VolumeItem6h: 40000, HighestStock: 20000, HoursTraded: 6,
			AlvaRatio: sell,
		},
		GrossROI1hPct: 12, GrossROI6hPct: 11, GrossROI24hPct: 9, AdverseROI6hPct: 4,
		SuggestedQty: qty, SampleBuyExalted: 1200.7, NetProfitExalted: profit,
		GoldCostSellLeg: 8000, ProfitPer1kGoldStop: 20, ProfitPer1kGoldLoop: 4,
		LiquidityGrade: "高", StabilityGrade: "穩定", Score: 400,
		HourlySamples: 6, EdgeSharpe: 2, RoiZScore: 0.2, ParticipationPct: 24, VolumeFadePct: 2,
	}
	return r
}

func TestAugmentation6804IsNotExecutable(t *testing.T) {
	if 6804%17 == 0 {
		t.Fatal("6804 should not be a multiple of buy lot 17")
	}
	if 6804%1125 == 0 {
		t.Fatal("6804 should not be a multiple of sell lot 1125")
	}
	raw := 6804.0 * 3.0 / 17.0
	if math.Abs(raw-1200.7058823529412) > 1e-9 {
		t.Fatalf("raw capital = %v, want 6804*3/17", raw)
	}
	if math.Abs(raw-1200) < 1e-9 {
		t.Fatal("raw 6804 capital should not be a whole 1200 崇高石")
	}
}

func TestAlignExecutableQtyBuyLotWhenLCMDoesNotFit(t *testing.T) {
	buy := AlvaRatio{ItemQty: 17, CurrencyQty: 3, Display: "17 : 3"}
	sell := AlvaRatio{ItemQty: 1125, CurrencyQty: 1, Display: "1125 : 1"}
	if lcmInt(17, 1125) != 19125 {
		t.Fatalf("lcm(17,1125) = %d, want 19125", lcmInt(17, 1125))
	}
	got := AlignExecutableQty(6804, buy, sell)
	if got != 6800 {
		t.Fatalf("aligned = %d, want 6800 (largest multiple of 17 that fits)", got)
	}
	if got%17 != 0 {
		t.Fatalf("aligned qty %d is not a multiple of 17", got)
	}
	if RequiredCapitalBuy(got, buy) != 1200 {
		t.Fatalf("required capital = %v, want 1200", RequiredCapitalBuy(got, buy))
	}
}

func TestRequiredCapitalShownWhenHoldingsUnknown(t *testing.T) {
	r := augmentationRoute(6804, 920)
	SizeRouteForCapital(&r, PlayerCapital{})
	if r.SuggestedQty != 6800 {
		t.Fatalf("qty = %d, want 6800 aligned, not unaffordable 6804", r.SuggestedQty)
	}
	if r.CapitalKnown || r.CapitalSized || r.CapitalBlocked {
		t.Fatalf("unknown capital flags = known=%v sized=%v blocked=%v", r.CapitalKnown, r.CapitalSized, r.CapitalBlocked)
	}
	if r.RequiredCapital != 1200 || !strings.Contains(r.RequiredCapitalTW, "1200") || !strings.Contains(r.RequiredCapitalTW, "崇高石") {
		t.Fatalf("required capital = %v %q", r.RequiredCapital, r.RequiredCapitalTW)
	}
	adv := AdviseRoute(r)
	if adv.Action != ActionExecute {
		t.Fatalf("action = %s, want execute (one decision even when capital unknown)", adv.Action)
	}
	blob := adv.SummaryTW + strings.Join(adv.Reasons, "\n") + strings.Join(adv.Steps, "\n")
	if !strings.Contains(blob, "6800 件") {
		t.Fatalf("decision missing aligned qty:\n%s", blob)
	}
	if strings.Contains(blob, "6804") {
		t.Fatalf("decision still uses unaffordable 6804:\n%s", blob)
	}
	if !strings.Contains(blob, "本方案需") || !strings.Contains(blob, "1200 崇高石") {
		t.Fatalf("required capital not shown:\n%s", blob)
	}
	if !strings.Contains(blob, "尚未填可用資金") || !strings.Contains(blob, "數量未依持有量下調") {
		t.Fatalf("unknown-capital decision must not pretend holdings:\n%s", blob)
	}
	if !strings.Contains(blob, "17 : 3") || !strings.Contains(blob, "1125 : 1") {
		t.Fatalf("missing Alva ratios:\n%s", blob)
	}
}

func TestQuantityReducedWhenCapitalIsSmaller(t *testing.T) {
	r := augmentationRoute(6804, 920)
	cap := 500.0
	SizeRouteForCapital(&r, PlayerCapital{Exalted: &cap})
	if r.SuggestedQty != 2822 {
		t.Fatalf("qty = %d, want 2822 (floor(500/3)*17)", r.SuggestedQty)
	}
	if r.SuggestedQty%17 != 0 {
		t.Fatalf("sized qty %d not aligned to 17", r.SuggestedQty)
	}
	if r.RequiredCapital != 498 {
		t.Fatalf("required = %v, want 498 崇高石", r.RequiredCapital)
	}
	if !r.CapitalKnown || !r.CapitalSized || r.CapitalBlocked {
		t.Fatalf("flags known=%v sized=%v blocked=%v", r.CapitalKnown, r.CapitalSized, r.CapitalBlocked)
	}
	wantProfit := round2(920 * 2822.0 / 6804.0)
	if math.Abs(r.NetProfitExalted-wantProfit) > 0.05 {
		t.Fatalf("profit = %v, want ~%v", r.NetProfitExalted, wantProfit)
	}
	adv := AdviseRoute(r)
	if adv.Action != ActionExecute || adv.SuggestedQty != 2822 {
		t.Fatalf("advice action=%s qty=%d", adv.Action, adv.SuggestedQty)
	}
	blob := adv.SummaryTW + strings.Join(adv.Steps, "\n") + strings.Join(adv.Reasons, "\n")
	if !strings.Contains(blob, "2822 件") || !strings.Contains(blob, "498 崇高石") {
		t.Fatalf("sized decision missing qty/capital:\n%s", blob)
	}
	if strings.Contains(blob, "6804") {
		t.Fatalf("still mentions unaffordable qty:\n%s", blob)
	}
	if !strings.Contains(blob, "已依") {
		t.Fatalf("should say quantity was reduced to holdings:\n%s", blob)
	}
}

func TestCapitalBlockedWhenCannotAffordOneLot(t *testing.T) {
	r := augmentationRoute(6804, 920)
	cap := 2.0
	SizeRouteForCapital(&r, PlayerCapital{Exalted: &cap})
	if !r.CapitalBlocked || r.SuggestedQty != 0 {
		t.Fatalf("blocked=%v qty=%d", r.CapitalBlocked, r.SuggestedQty)
	}
	adv := AdviseRoute(r)
	if adv.Action != ActionSkip {
		t.Fatalf("action = %s, want skip", adv.Action)
	}
	blob := adv.SummaryTW + strings.Join(adv.Steps, "\n") + strings.Join(adv.Reasons, "\n")
	if !strings.Contains(blob, "不足") || !strings.Contains(blob, "3 崇高石") {
		t.Fatalf("blocked decision should state min lot capital:\n%s", blob)
	}
	for _, bad := range []string{"請自行", "自行判斷", "請比較"} {
		if strings.Contains(blob, bad) {
			t.Fatalf("asked the user to judge (%q):\n%s", bad, blob)
		}
	}
}

func TestRecordedRunKeepsCapitalSizedQuantity(t *testing.T) {
	r := augmentationRoute(6804, 920)
	cap := 500.0
	SizeRouteForCapital(&r, PlayerCapital{Exalted: &cap})
	r.Advice = AdviseRoute(r)
	rec := recommendationFromRoute(r)
	if rec.SuggestedQty != 2822 {
		t.Fatalf("recommendation qty = %d, want 2822", rec.SuggestedQty)
	}
	run := RunFromDecision(rec, []ArbitrageRoute{r}, DefaultLeague, "瓦爾克拉斯征服者", 1)
	if run.SuggestedQty != 2822 {
		t.Fatalf("recorded qty = %d, want sized 2822 not 6804", run.SuggestedQty)
	}
	if run.RequiredCapital != 498 || !strings.Contains(run.RequiredCapitalTW, "498") {
		t.Fatalf("recorded capital = %v %q", run.RequiredCapital, run.RequiredCapitalTW)
	}
	if strings.Contains(run.SummaryTW, "6804") || strings.Contains(strings.Join(run.Steps, "\n"), "6804") {
		t.Fatalf("record kept unaffordable qty: %+v", run)
	}

	market := augmentationRoute(6804, 920)
	SizeRouteForCapital(&market, PlayerCapital{}) // unknown → 6800 market size
	market.Advice = AdviseRoute(market)
	if market.SuggestedQty != 6800 {
		t.Fatalf("setup market qty = %d", market.SuggestedQty)
	}
	rem := WatchRecordedRun(run, snapWith(market))
	if rem.Action != WatchContinue {
		t.Fatalf("action = %s, want continue; rem=%+v", rem.Action, rem)
	}
	if rem.SuggestedQty != 2822 {
		t.Fatalf("reminder qty = %d, want recorded 2822 not market 6800", rem.SuggestedQty)
	}
	joined := rem.SummaryTW + strings.Join(rem.Steps, "\n")
	if !strings.Contains(joined, "2822 件") {
		t.Fatalf("reminder missing sized qty:\n%s", joined)
	}
	if strings.Contains(joined, "6804") || strings.Contains(joined, "6800 件") {
		t.Fatalf("reminder used market qty:\n%s", joined)
	}
}

func TestApplyPlayerCapitalRebuildsOneDecision(t *testing.T) {
	r := augmentationRoute(6804, 920)
	r.Advice = AdviseRoute(r)
	cap := 500.0
	resp := &SnapshotResponse{OK: true, Routes: []ArbitrageRoute{r}}
	ApplyPlayerCapital(resp, PlayerCapital{Exalted: &cap})
	if resp.Recommendation.Action != ActionExecute {
		t.Fatalf("action = %s", resp.Recommendation.Action)
	}
	if resp.Recommendation.SuggestedQty != 2822 {
		t.Fatalf("qty = %d", resp.Recommendation.SuggestedQty)
	}
	if !strings.Contains(resp.Recommendation.SummaryTW, "498 崇高石") {
		t.Fatalf("summary = %s", resp.Recommendation.SummaryTW)
	}
	if resp.Routes[0].SuggestedQty != 2822 {
		t.Fatalf("route qty = %d", resp.Routes[0].SuggestedQty)
	}
}
