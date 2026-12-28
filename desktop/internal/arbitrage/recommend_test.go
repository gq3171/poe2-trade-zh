package arbitrage

import (
	"math"
	"strings"
	"testing"
)

func sampleHysteriaRoute() ArbitrageRoute {
	return ArbitrageRoute{
		ID:             "hysteria|exalted->chaos",
		ItemNameEN:     "Essence of Hysteria",
		ItemNameTW:     "浮誇精髓",
		BuyCurrency:    "exalted",
		BuyCurrencyTW:  "崇高石",
		SellCurrency:   "chaos",
		SellCurrencyTW: "混沌石",
		RouteKey:       "exalted->chaos",
		RouteLabelTW:   "崇高 → 混沌",
		BuyLeg: LegSummary{
			Currency: "exalted", CurrencyTW: "崇高石", VWAP: 162.9, RatioLow: 155, RatioHigh: 170,
			SpreadPct: 9.7, VolumeItem1h: 90, VolumeItem6h: 540, HighestStock: 300, HoursTraded: 6,
			AlvaRatio: BestAlvaRatio(162.9, 100, 0.4),
		},
		SellLeg: LegSummary{
			Currency: "chaos", CurrencyTW: "混沌石", VWAP: 15.6, RatioLow: 15, RatioHigh: 16,
			SpreadPct: 6.7, VolumeItem1h: 600, VolumeItem6h: 3600, HighestStock: 800, HoursTraded: 6,
			AlvaRatio: BestAlvaRatio(15.60, 100, 0.4),
		},
		GrossROI1hPct: 52.6, GrossROI6hPct: 50.3, GrossROI24hPct: 39.1, AdverseROI6hPct: 18.4,
		SuggestedQty: 7, SampleBuyExalted: 1140, SampleSellProceeds: 109.2, NetProfitExalted: 596,
		GoldCostSellLeg: 17440, ProfitPer1kGoldStop: 34.2, ProfitPer1kGoldLoop: 2.6,
		LiquidityGrade: "高", StabilityGrade: "穩定", Score: 900,
		HourlySamples: 6, EdgeSharpe: 2.4, RoiZScore: 0.3, ParticipationPct: 8, VolumeFadePct: 4,
	}
}

func TestDisclaimerDoesNotOverrideDecision(t *testing.T) {
	if strings.Contains(DisclaimerTW, "建議先小量試單") || strings.Contains(DisclaimerTW, "先小量試單") {
		t.Fatalf("disclaimer must not tell the user to small-order against the decision card: %q", DisclaimerTW)
	}
	if !strings.Contains(DisclaimerTW, "VWAP") || !strings.Contains(DisclaimerTW, "艾瓦") {
		t.Fatalf("disclaimer should keep the VWAP/Alva caveat: %q", DisclaimerTW)
	}
}

func TestAdviseRouteExecuteHappyPath(t *testing.T) {
	adv := AdviseRoute(sampleHysteriaRoute())
	if adv.Action != ActionExecute {
		t.Fatalf("action = %s, want execute", adv.Action)
	}
	if adv.SuggestedQty != 5 {
		t.Fatalf("qty = %d, want min sellable 5 (one sell lot of 5 : 78), not 7", adv.SuggestedQty)
	}
	if adv.Confidence != "高" {
		t.Fatalf("confidence = %s, want 高", adv.Confidence)
	}
	joined := strings.Join(append(append([]string{adv.SummaryTW}, adv.Reasons...), adv.Steps...), "\n")
	if !strings.Contains(joined, "浮誇精髓") || !strings.Contains(joined, "崇高石") || !strings.Contains(joined, "混沌石") {
		t.Fatalf("decision missing Traditional Chinese names:\n%s", joined)
	}
	buyR := BestAlvaRatio(162.9, 100, 0.4).Display
	sellR := BestAlvaRatio(15.60, 100, 0.4).Display
	if !strings.Contains(joined, buyR) || !strings.Contains(joined, sellR) {
		t.Fatalf("steps missing Alva ratios %s / %s:\n%s", buyR, sellR, joined)
	}
	for _, bad := range []string{"請自行", "自行判斷", "請比較"} {
		if strings.Contains(joined, bad) {
			t.Fatalf("decision asked the user to judge (%q):\n%s", bad, joined)
		}
	}
}

func TestAdviseRouteSkipAbsurdSpread(t *testing.T) {
	r := sampleHysteriaRoute()
	r.NeedsManualCheck = true
	r.GrossROI6hPct = 120
	r.BuyLeg.SpreadPct = 90
	adv := AdviseRoute(r)
	if adv.Action != ActionSkip {
		t.Fatalf("action = %s, want skip", adv.Action)
	}
	if adv.SuggestedQty != 0 {
		t.Fatalf("qty = %d, want 0", adv.SuggestedQty)
	}
}

func TestAdviseRouteProbeOnVolumeFade(t *testing.T) {
	r := sampleHysteriaRoute()
	r.VolumeFadePct = -55
	adv := AdviseRoute(r)
	if adv.Action != ActionProbe {
		t.Fatalf("action = %s, want probe", adv.Action)
	}
	if adv.SuggestedQty != 5 {
		t.Fatalf("probe qty = %d, want min executable 5 (must not shrink below one sell lot)", adv.SuggestedQty)
	}
}

func TestAdviseRouteProbeOnOutlierZ(t *testing.T) {
	r := sampleHysteriaRoute()
	r.RoiZScore = 2.8
	r.HourlySamples = 6
	adv := AdviseRoute(r)
	if adv.Action != ActionProbe {
		t.Fatalf("action = %s, want probe for outlier 1h print", adv.Action)
	}
}

func TestBuildRecommendationPicksExecuteOverProbe(t *testing.T) {
	execR := sampleHysteriaRoute()
	execR.Advice = AdviseRoute(execR)
	probeR := sampleHysteriaRoute()
	probeR.ID = "omen|exalted->chaos"
	probeR.ItemNameTW = "左旋死靈術之兆"
	probeR.VolumeFadePct = -60
	probeR.Score = 2000
	probeR.Advice = AdviseRoute(probeR)
	if probeR.Advice.Action != ActionProbe {
		t.Fatalf("setup: probe route action = %s", probeR.Advice.Action)
	}
	rec := BuildRecommendation([]ArbitrageRoute{probeR, execR})
	if rec.Action != ActionExecute || rec.RouteID != execR.ID {
		t.Fatalf("want execute hysteria, got action=%s id=%s", rec.Action, rec.RouteID)
	}
	if rec.ScannedRoutes != 2 {
		t.Fatalf("scanned = %d", rec.ScannedRoutes)
	}
}

func TestBuildRecommendationEmpty(t *testing.T) {
	rec := BuildRecommendation(nil)
	if rec.Action != ActionSkip || !rec.OK {
		t.Fatalf("empty rec = %+v", rec)
	}
	if !strings.Contains(rec.SummaryTW, "不用自己挑") && !strings.Contains(rec.Steps[0], "不要") {
		t.Fatalf("empty rec should tell the user not to trade: %+v", rec)
	}
}

func TestKellyAndAmihudHelpers(t *testing.T) {
	if g := kellyFraction(0.05, 0.2); math.Abs(g-0.25) > 1e-9 {
		t.Fatalf("kelly cap = %v, want 0.25", g)
	}
	if g := kellyFraction(0.01, 0.3); g <= 0 || g >= 0.25 {
		t.Fatalf("fractional kelly = %v", g)
	}
	if kellyFraction(-0.01, 0.2) != 0 {
		t.Fatal("negative mean should yield 0 kelly")
	}
	pts := []hourlyTriangle{
		{BuyVWAP: 100, BuyVol: 50, SellVWAP: 10, SellVol: 80},
		{BuyVWAP: 110, BuyVol: 50, SellVWAP: 10, SellVol: 80},
	}
	am := amihudIlliquidity(pts, true)
	want := (0.10) / 50.0
	if math.Abs(am-want) > 1e-9 {
		t.Fatalf("amihud = %v, want %v", am, want)
	}
}

func TestMergeNarrationInvalidRouteFallsBack(t *testing.T) {
	r := sampleHysteriaRoute()
	r.Advice = AdviseRoute(r)
	rules := BuildRecommendation([]ArbitrageRoute{r})
	out := MergeNarration(rules, []ArbitrageRoute{r}, NarrationDraft{
		Action:    ActionExecute,
		RouteID:   "not-a-real-id",
		TitleTW:   "應該被丟掉",
		SummaryTW: "不該採用",
		Reasons:   []string{"a", "b"},
		Steps:     []string{"x", "y"},
	}, "mock-model")
	if out.Source != SourceRules || out.RouteID != r.ID {
		t.Fatalf("invalid route should keep rules: %+v", out)
	}
	if out.FallbackNote == "" {
		t.Fatal("expected fallback note")
	}
}

func TestMergeNarrationCannotBeMoreAggressive(t *testing.T) {
	r := sampleHysteriaRoute()
	r.VolumeFadePct = -70
	r.Advice = AdviseRoute(r)
	if r.Advice.Action != ActionProbe {
		t.Fatalf("setup action = %s", r.Advice.Action)
	}
	rules := BuildRecommendation([]ArbitrageRoute{r})
	out := MergeNarration(rules, []ArbitrageRoute{r}, NarrationDraft{
		Action:     ActionExecute,
		RouteID:    r.ID,
		TitleTW:    "現在重倉浮誇精髓",
		SummaryTW:  "直接滿倉",
		Reasons:    []string{"6h 毛利 +50%", "流動性足夠"},
		Steps:      []string{"用崇高石買入「浮誇精髓」，掛單比 " + r.BuyLeg.AlvaRatio.Display, "用混沌石賣出，掛單比 " + r.SellLeg.AlvaRatio.Display},
		Confidence: "高",
	}, "mock-model")
	if out.Action != ActionProbe {
		t.Fatalf("AI execute must clamp to probe, got %s", out.Action)
	}
	if out.Source != SourceAI {
		t.Fatalf("source = %s", out.Source)
	}
}

func TestMergeNarrationDropsUserJudgmentPhrases(t *testing.T) {
	r := sampleHysteriaRoute()
	r.Advice = AdviseRoute(r)
	rules := BuildRecommendation([]ArbitrageRoute{r})
	out := MergeNarration(rules, []ArbitrageRoute{r}, NarrationDraft{
		Action:    ActionExecute,
		RouteID:   r.ID,
		TitleTW:   "請自行判斷要不要做",
		SummaryTW: "你可以選擇這條或另一條",
		Reasons:   []string{"請比較各路線", "6h 毛利 +50.3%，方向穩定", "流動性高"},
		Steps:     []string{"用崇高石買入「浮誇精髓」，掛單比 " + r.BuyLeg.AlvaRatio.Display, "用混沌石賣出，掛單比 " + r.SellLeg.AlvaRatio.Display},
	}, "m")
	if strings.Contains(out.TitleTW, "自行判斷") {
		t.Fatalf("title kept judgment phrase: %s", out.TitleTW)
	}
	for _, reason := range out.Reasons {
		if strings.Contains(reason, "請比較") {
			t.Fatalf("reason kept judgment phrase: %s", reason)
		}
	}
}

func TestComputeArbitrageFillsAdvice(t *testing.T) {
	itemHysteria := "Metadata/Items/Currency/CurrencyEssenceHysteria"
	metaMap := map[string]ItemMeta{
		itemHysteria: {BaseItemTypeID: itemHysteria, APIID: "essence-of-hysteria", NameEN: "Essence of Hysteria", NameTW: "浮誇精髓", CategoryID: "Essences", CategoryTW: "精髓"},
	}
	var hours []HourSnapshot
	baseEpoch := int64(1798300800)
	for i := 0; i < 2; i++ {
		ep := baseEpoch - int64(24-i)*3600
		hours = append(hours, HourSnapshot{
			Epoch: ep,
			Pairs: map[pairKey]MarketObs{
				makePairKey(BaseDivine, BaseExalted): {A: BaseExalted, B: BaseDivine, VolA: 370500, VolB: 1000, LowRatA: 368, LowRatB: 1, HighRatA: 373, HighRatB: 1},
				makePairKey(BaseChaos, BaseExalted):  {A: BaseExalted, B: BaseChaos, VolA: 159300, VolB: 10000, LowRatA: 158, LowRatB: 10, HighRatA: 161, HighRatB: 10},
			},
		})
	}
	for i := 0; i < 6; i++ {
		ep := baseEpoch - int64(5-i)*3600
		hours = append(hours, HourSnapshot{
			Epoch: ep,
			Pairs: map[pairKey]MarketObs{
				makePairKey(BaseDivine, BaseExalted):   {A: BaseExalted, B: BaseDivine, VolA: 370500, VolB: 1000, LowRatA: 368, LowRatB: 1, HighRatA: 373, HighRatB: 1},
				makePairKey(BaseChaos, BaseExalted):    {A: BaseExalted, B: BaseChaos, VolA: 159300, VolB: 10000, LowRatA: 158, LowRatB: 10, HighRatA: 161, HighRatB: 10},
				makePairKey(itemHysteria, BaseExalted): {A: BaseExalted, B: itemHysteria, VolA: 14661, VolB: 90, HighStockA: 50000, HighStockB: 300, LowRatA: 155, LowRatB: 1, HighRatA: 170, HighRatB: 1},
				makePairKey(itemHysteria, BaseChaos):   {A: itemHysteria, B: BaseChaos, VolA: 600, VolB: 9360, HighStockA: 500, HighStockB: 8000, LowRatA: 5, LowRatB: 75, HighRatA: 5, HighRatB: 80},
			},
		})
	}
	routes, _ := ComputeArbitrage(hours, metaMap, DefaultDict())
	if len(routes) == 0 {
		t.Fatal("expected routes")
	}
	rec := BuildRecommendation(routes)
	if rec.Action == "" || rec.TitleTW == "" || len(rec.Steps) == 0 {
		t.Fatalf("recommendation incomplete: %+v", rec)
	}
	found := false
	for _, r := range routes {
		if r.ItemNameTW == "浮誇精髓" && r.RouteKey == "exalted->chaos" {
			found = true
			if r.Advice.Action == "" {
				t.Fatal("expected per-route advice")
			}
			if r.HourlySamples != 6 {
				t.Fatalf("hourlySamples = %d, want 6", r.HourlySamples)
			}
		}
	}
	if !found {
		t.Fatal("hysteria route missing")
	}
}

func TestEnsureRecommendationOnFixture(t *testing.T) {
	resp := &SnapshotResponse{
		OK: true,
		Routes: []ArbitrageRoute{
			sampleHysteriaRoute(),
		},
	}
	EnsureRecommendation(resp)
	if resp.Recommendation.Action != ActionExecute {
		t.Fatalf("action = %s", resp.Recommendation.Action)
	}
	if resp.Routes[0].Advice.Action != ActionExecute {
		t.Fatalf("route advice = %s", resp.Routes[0].Advice.Action)
	}
}

func TestBuildNarrationPromptGroundsNumbers(t *testing.T) {
	r := sampleHysteriaRoute()
	r.Advice = AdviseRoute(r)
	rec := BuildRecommendation([]ArbitrageRoute{r})
	sys, user := BuildNarrationPrompt(rec, []ArbitrageRoute{r})
	if !strings.Contains(sys, "不要請他比較") {
		t.Fatal("system prompt should forbid asking the user to compare")
	}
	if !strings.Contains(user, r.ID) || !strings.Contains(user, "50.3") {
		t.Fatalf("user prompt missing grounded numbers:\n%s", user)
	}
}
