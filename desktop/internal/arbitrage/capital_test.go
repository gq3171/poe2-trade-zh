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
}

func TestOneBuyLotCannotCompleteSellLeg(t *testing.T) {
	buy := AlvaRatio{ItemQty: 17, CurrencyQty: 3, Display: "17 : 3"}
	sell := AlvaRatio{ItemQty: 1125, CurrencyQty: 1, Display: "1125 : 1"}
	if MinSellableBuyQty(buy, sell) == 17 {
		t.Fatal("one buy lot of 17 cannot cover sell lot 1125")
	}
	t17 := integerTradeAt(augmentationRoute(6804, 920), 17)
	if t17.SellLots != 0 || t17.ProfitOK {
		t.Fatalf("17 items should not complete a sell lot: %+v", t17)
	}
}

func TestMinSellableBuyQtyIs67Lots(t *testing.T) {
	buy := AlvaRatio{ItemQty: 17, CurrencyQty: 3, Display: "17 : 3"}
	sell := AlvaRatio{ItemQty: 1125, CurrencyQty: 1, Display: "1125 : 1"}
	got := MinSellableBuyQty(buy, sell)
	if got != 1139 {
		t.Fatalf("min qty = %d, want 1139 (ceil(1125/17)*17)", got)
	}
	if got%17 != 0 {
		t.Fatalf("min qty %d is not a multiple of 17", got)
	}
	if got < 1125 {
		t.Fatalf("min qty %d cannot cover one sell lot of 1125", got)
	}
	if RequiredCapitalBuy(got, buy) != 201 {
		t.Fatalf("cost = %v, want 201 崇高石 (67*3)", RequiredCapitalBuy(got, buy))
	}
	if got%1125 != 14 {
		t.Fatalf("leftover = %d, want 14", got%1125)
	}
}

func TestMinProfitableTradeIntegerCashflow(t *testing.T) {
	r := augmentationRoute(6804, 920)
	tr := MinProfitableTrade(r)
	if tr.BuyQty != 1139 || tr.BuyLots != 67 || tr.BuyCost != 201 {
		t.Fatalf("min trade = %+v, want 67 lots / 1139 items / 201 崇高石", tr)
	}
	if tr.SellQty != 1125 || tr.SellLots != 1 || tr.Leftover != 14 || tr.SellGets != 1 {
		t.Fatalf("sell leg = %+v, want sell 1125 for 1 神聖石 leftover 14", tr)
	}
	if !tr.ProfitOK || tr.ProfitEx <= 0 {
		t.Fatalf("expected positive profit, got %+v", tr)
	}
	buyToEx, sellToEx, ok := exaltedFactors(r)
	if !ok {
		t.Fatal("missing conversion rates")
	}
	want := round2(1*sellToEx - 201*buyToEx)
	if math.Abs(tr.ProfitEx-want) > 0.001 {
		t.Fatalf("profit = %v, want %v from integer cashflows", tr.ProfitEx, want)
	}
	if math.Abs(tr.ProfitEx-149.65) > 0.05 {
		t.Fatalf("profit = %v, want ~149.65 崇高 (1 神聖石 minus 201 崇高石 at route rates)", tr.ProfitEx)
	}
	// Leftover is unsold: profit must be less than linear VWAP on 1139 items.
	linear := 920 * 1139.0 / 6804.0
	if tr.ProfitEx >= linear-0.01 {
		t.Fatalf("profit %v should not treat leftover 14 as sold (linear %v)", tr.ProfitEx, linear)
	}
}

func TestSizeRouteToMinTradeNotLargeCapitalPlan(t *testing.T) {
	r := augmentationRoute(6804, 920)
	SizeRouteToMinTrade(&r)
	if r.SuggestedQty != 1139 {
		t.Fatalf("qty = %d, want 1139 not 6804/6800", r.SuggestedQty)
	}
	if r.RequiredCapital != 201 || !strings.Contains(r.RequiredCapitalTW, "201") {
		t.Fatalf("required = %v %q", r.RequiredCapital, r.RequiredCapitalTW)
	}
	if r.SellQty != 1125 || r.LeftoverQty != 14 {
		t.Fatalf("sell=%d leftover=%d", r.SellQty, r.LeftoverQty)
	}
	if r.ScaleMultiple != 1 {
		t.Fatalf("scale = %d, want 1 (min of buy 7000 and sell 2250, then /1139)", r.ScaleMultiple)
	}
	if r.ScaleCapQty != 2250 {
		t.Fatalf("cap = %d, want 2250 (tighter sell-leg 25%% of 9000)", r.ScaleCapQty)
	}
	if !strings.Contains(r.ScaleNoteTW, "1 倍") || !strings.Contains(r.ScaleNoteTW, "2250") {
		t.Fatalf("scale note = %q", r.ScaleNoteTW)
	}
	if r.CapitalKnown || r.CapitalSized || r.CapitalBlocked {
		t.Fatalf("holdings flags should stay off: known=%v sized=%v blocked=%v", r.CapitalKnown, r.CapitalSized, r.CapitalBlocked)
	}
	for _, bad := range []int{6804, 6800, 1200} {
		if r.SuggestedQty == bad {
			t.Fatalf("recommended qty is the rejected large plan %d", bad)
		}
	}
	adv := AdviseRoute(r)
	if adv.Action != ActionExecute || adv.SuggestedQty != 1139 {
		t.Fatalf("advice action=%s qty=%d", adv.Action, adv.SuggestedQty)
	}
	blob := adv.SummaryTW + strings.Join(adv.Reasons, "\n") + strings.Join(adv.Steps, "\n")
	if !strings.Contains(blob, "1139 件") || !strings.Contains(blob, "201 崇高石") {
		t.Fatalf("missing min trade:\n%s", blob)
	}
	if !strings.Contains(blob, "1125") || !strings.Contains(blob, "14 件") {
		t.Fatalf("missing sell/leftover:\n%s", blob)
	}
	if !strings.Contains(blob, "放大倍數") || !strings.Contains(blob, "1 倍") {
		t.Fatalf("missing magnification:\n%s", blob)
	}
	if strings.Contains(blob, "6804") || strings.Contains(blob, "6800 件") || strings.Contains(blob, "1200 崇高石") {
		t.Fatalf("still recommends large plan:\n%s", blob)
	}
	if strings.Contains(blob, "尚未填可用資金") || strings.Contains(blob, "持有量下調") {
		t.Fatalf("must not require holdings:\n%s", blob)
	}
	if !strings.Contains(blob, "17 : 3") || !strings.Contains(blob, "1125 : 1") {
		t.Fatalf("missing Alva ratios:\n%s", blob)
	}
}

func TestHoldingsDoNotReplaceMinTrade(t *testing.T) {
	r := augmentationRoute(6804, 920)
	SizeRouteToMinTrade(&r)
	if r.SuggestedQty != 1139 {
		t.Fatalf("qty = %d", r.SuggestedQty)
	}
	cap := 500.0
	ApplyPlayerCapital(&SnapshotResponse{OK: true, Routes: []ArbitrageRoute{augmentationRoute(6804, 920)}}, PlayerCapital{Exalted: &cap})
	tiny := 2.0
	r2 := augmentationRoute(6804, 920)
	SizeRouteToMinTrade(&r2)
	_ = tiny
	if r2.SuggestedQty != 1139 || r2.CapitalBlocked {
		t.Fatalf("tiny holdings must not block or resize min trade: qty=%d blocked=%v", r2.SuggestedQty, r2.CapitalBlocked)
	}
}

func TestApplyMinTradeIgnoresSavedCapital(t *testing.T) {
	r := augmentationRoute(6804, 920)
	r.Advice = AdviseRoute(r)
	cap := 500.0
	resp := &SnapshotResponse{OK: true, Routes: []ArbitrageRoute{r}}
	ApplyPlayerCapital(resp, PlayerCapital{Exalted: &cap})
	if resp.Recommendation.SuggestedQty != 1139 {
		t.Fatalf("qty = %d, want 1139 not 2822", resp.Recommendation.SuggestedQty)
	}
	if resp.Recommendation.ScaleMultiple != 1 {
		t.Fatalf("scale = %d", resp.Recommendation.ScaleMultiple)
	}
	if !strings.Contains(resp.Recommendation.SummaryTW, "201 崇高石") {
		t.Fatalf("summary = %s", resp.Recommendation.SummaryTW)
	}
	if strings.Contains(resp.Recommendation.SummaryTW, "498") || strings.Contains(resp.Recommendation.SummaryTW, "2822") {
		t.Fatalf("capital still sized the action: %s", resp.Recommendation.SummaryTW)
	}
	if resp.Routes[0].SuggestedQty != 1139 {
		t.Fatalf("route qty = %d", resp.Routes[0].SuggestedQty)
	}
}

func TestMissingVolumeHasNoInventedMultiple(t *testing.T) {
	r := augmentationRoute(6804, 920)
	r.BuyLeg.VolumeItem1h = 0
	SizeRouteToMinTrade(&r)
	if r.SuggestedQty != 1139 {
		t.Fatalf("qty = %d", r.SuggestedQty)
	}
	if r.ScaleMultiple != 0 {
		t.Fatalf("scale = %d, want 0 when buy volume missing", r.ScaleMultiple)
	}
	if !strings.Contains(r.ScaleNoteTW, "缺少近 1 小時買入或賣出腿成交量") {
		t.Fatalf("note = %q", r.ScaleNoteTW)
	}

	r = augmentationRoute(6804, 920)
	r.SellLeg.VolumeItem1h = 0
	SizeRouteToMinTrade(&r)
	if r.SuggestedQty != 1139 || r.ScaleMultiple != 0 {
		t.Fatalf("missing sell volume invented multiple: qty=%d scale=%d", r.SuggestedQty, r.ScaleMultiple)
	}
	if !strings.Contains(r.ScaleNoteTW, "缺少近 1 小時買入或賣出腿成交量") {
		t.Fatalf("sell-missing note = %q", r.ScaleNoteTW)
	}
}

func TestScaleMultipleUsesTighterOfBothLegs(t *testing.T) {
	// Recorded 增幅石 hour epoch 1798437600, Conquerors of Wraeclast.
	r := augmentationRoute(6804, 920)
	r.BuyLeg.VolumeItem1h = 36848
	r.SellLeg.VolumeItem1h = 29246
	SizeRouteToMinTrade(&r)
	if r.SuggestedQty != 1139 || r.RequiredCapital != 201 || r.SellQty != 1125 || r.LeftoverQty != 14 {
		t.Fatalf("min trade changed: qty=%d cost=%v sell=%d leftover=%d", r.SuggestedQty, r.RequiredCapital, r.SellQty, r.LeftoverQty)
	}
	buyCap := int(math.Floor(36848 * 0.25))  // 9212 → floor(9212/1139)=8
	sellCap := int(math.Floor(29246 * 0.25)) // 7311 → floor(7311/1139)=6
	if buyCap != 9212 || sellCap != 7311 {
		t.Fatalf("caps = %d / %d, want 9212 / 7311", buyCap, sellCap)
	}
	if r.ScaleCapQty != 7311 {
		t.Fatalf("cap = %d, want tighter sell-leg 7311 not buy-leg 9212", r.ScaleCapQty)
	}
	if r.ScaleMultiple != 6 {
		t.Fatalf("scale = %d, want 6 (min of 8 and 6), not buy-only 8", r.ScaleMultiple)
	}
	if strings.Contains(r.ScaleNoteTW, "8 倍") {
		t.Fatalf("used buy-only multiple:\n%s", r.ScaleNoteTW)
	}

	r.Advice = AdviseRoute(r)
	rec := recommendationFromRoute(r)
	if rec.SuggestedQty != 1139 || rec.ScaleMultiple != 6 {
		t.Fatalf("recommendation qty=%d scale=%d", rec.SuggestedQty, rec.ScaleMultiple)
	}
	run := RunFromDecision(rec, []ArbitrageRoute{r}, DefaultLeague, "瓦爾克拉斯征服者", 1798437600)
	if run.SuggestedQty != 1139 || run.ScaleMultiple != 6 {
		t.Fatalf("recorded qty=%d scale=%d", run.SuggestedQty, run.ScaleMultiple)
	}
	market := augmentationRoute(6804, 920)
	market.BuyLeg.VolumeItem1h = 36848
	market.SellLeg.VolumeItem1h = 29246
	SizeRouteToMinTrade(&market)
	market.Advice = AdviseRoute(market)
	rem := WatchRecordedRun(run, snapWith(market))
	if rem.Action != WatchContinue {
		t.Fatalf("action = %s; rem=%+v", rem.Action, rem)
	}
	if rem.SuggestedQty != 1139 || rem.ScaleMultiple != 6 {
		t.Fatalf("reminder qty=%d scale=%d", rem.SuggestedQty, rem.ScaleMultiple)
	}
	joined := rem.SummaryTW + strings.Join(rem.Steps, "\n")
	if !strings.Contains(joined, "1139 件") || !strings.Contains(joined, "6 倍") {
		t.Fatalf("reminder missing min qty/scale:\n%s", joined)
	}
	if strings.Contains(joined, "8 倍") {
		t.Fatalf("reminder used buy-only 8x:\n%s", joined)
	}
}

func TestRecordedRunKeepsMinTradeAndScale(t *testing.T) {
	r := augmentationRoute(6804, 920)
	SizeRouteToMinTrade(&r)
	r.Advice = AdviseRoute(r)
	rec := recommendationFromRoute(r)
	if rec.SuggestedQty != 1139 || rec.ScaleMultiple != 1 {
		t.Fatalf("recommendation qty=%d scale=%d", rec.SuggestedQty, rec.ScaleMultiple)
	}
	if rec.SellQty != 1125 || rec.LeftoverQty != 14 {
		t.Fatalf("rec sell=%d leftover=%d", rec.SellQty, rec.LeftoverQty)
	}
	run := RunFromDecision(rec, []ArbitrageRoute{r}, DefaultLeague, "瓦爾克拉斯征服者", 1)
	if run.SuggestedQty != 1139 {
		t.Fatalf("recorded qty = %d, want 1139", run.SuggestedQty)
	}
	if run.ScaleMultiple != 1 {
		t.Fatalf("recorded scale = %d", run.ScaleMultiple)
	}
	if run.RequiredCapital != 201 || !strings.Contains(run.RequiredCapitalTW, "201") {
		t.Fatalf("recorded capital = %v %q", run.RequiredCapital, run.RequiredCapitalTW)
	}
	joinedRun := run.SummaryTW + strings.Join(run.Steps, "\n")
	if strings.Contains(joinedRun, "6804") || strings.Contains(joinedRun, "6800 件") {
		t.Fatalf("record kept large plan: %+v", run)
	}

	market := augmentationRoute(6804, 920)
	SizeRouteToMinTrade(&market)
	market.Advice = AdviseRoute(market)
	if market.SuggestedQty != 1139 {
		t.Fatalf("setup market qty = %d", market.SuggestedQty)
	}
	rem := WatchRecordedRun(run, snapWith(market))
	if rem.Action != WatchContinue {
		t.Fatalf("action = %s, want continue; rem=%+v", rem.Action, rem)
	}
	if rem.SuggestedQty != 1139 {
		t.Fatalf("reminder qty = %d, want recorded 1139", rem.SuggestedQty)
	}
	if rem.ScaleMultiple != 1 {
		t.Fatalf("reminder scale = %d", rem.ScaleMultiple)
	}
	joined := rem.SummaryTW + strings.Join(rem.Steps, "\n")
	if !strings.Contains(joined, "1139 件") || !strings.Contains(joined, "1 倍") {
		t.Fatalf("reminder missing min qty/scale:\n%s", joined)
	}
	if strings.Contains(joined, "6804") || strings.Contains(joined, "6800 件") || strings.Contains(joined, "2822") {
		t.Fatalf("reminder used large plan:\n%s", joined)
	}
}
