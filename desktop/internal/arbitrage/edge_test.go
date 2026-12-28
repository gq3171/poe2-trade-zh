package arbitrage

import (
	"strings"
	"testing"
	"time"
)

func TestWorstCaseUnprofitableBlocksExecute(t *testing.T) {
	r := augmentationRoute(6804, 920)
	r.AdverseROI6hPct = -8
	r.BuyLeg.RatioLow = 3.0 / 17.0
	r.BuyLeg.RatioHigh = (3.0 / 17.0) * 1.8
	r.SellLeg.RatioLow = (1.0 / 1125.0) * 0.4
	r.SellLeg.RatioHigh = 1.0 / 1125.0
	if MinTradeSurvivesWorstCase(r) {
		t.Fatal("worst-case min trade should not survive a -8% adverse band")
	}
	adv := AdviseRoute(r)
	if adv.Action == ActionExecute || adv.Action == ActionProbe {
		t.Fatalf("action = %s, want wait/skip, not execute", adv.Action)
	}
	if adv.SuggestedQty != 0 {
		t.Fatalf("qty = %d, want 0", adv.SuggestedQty)
	}
	blob := adv.SummaryTW + strings.Join(adv.Reasons, "\n") + strings.Join(adv.Steps, "\n")
	if strings.Contains(blob, "立即執行") || strings.Contains(blob, "現在執行") {
		t.Fatalf("still telling the user to execute:\n%s", blob)
	}
	if !strings.Contains(blob, "不要買") && !strings.Contains(blob, "不要買入") {
		t.Fatalf("missing do-not-buy instruction:\n%s", blob)
	}
}

func TestRecordedAugmentationStillExecutableAtWorstCase(t *testing.T) {
	r := augmentationRoute(6804, 920)
	r.BuyLeg.VolumeItem1h = 36848
	r.SellLeg.VolumeItem1h = 29246
	r.BuyLeg.RatioLow = 3.0 / 17.0 * 0.98
	r.BuyLeg.RatioHigh = 3.0 / 17.0 * 1.02
	r.SellLeg.RatioLow = 1.0 / 1125.0 * 0.98
	r.SellLeg.RatioHigh = 1.0 / 1125.0 * 1.02
	r.AdverseROI6hPct = 4
	wc, ok := WorstCaseIntegerProfit(r)
	if !ok || wc <= 0 {
		t.Fatalf("recorded 增幅石 worst-case min-trade PnL = %.2f ok=%v, want profitable", wc, ok)
	}
	t.Logf("recorded 增幅石 epoch 1798437600 worst-case min-trade PnL = +%.2f exalted", wc)
	if !MinTradeSurvivesWorstCase(r) {
		t.Fatal("recorded +4% adverse band should still keep the min trade profitable")
	}
	SizeRouteToMinTrade(&r)
	adv := AdviseRoute(r)
	if adv.Action != ActionExecute {
		t.Fatalf("action = %s, want execute for recorded 增幅石 example", adv.Action)
	}
	if adv.SuggestedQty != 1139 {
		t.Fatalf("qty = %d, want 1139", adv.SuggestedQty)
	}
}

func TestConfirmedRunEdgeGoneCancelsBuysAndSells(t *testing.T) {
	r := augmentationRoute(6804, 920)
	SizeRouteToMinTrade(&r)
	r.Advice = AdviseRoute(r)
	rec := recommendationFromRoute(r)
	run := RunFromDecision(rec, []ArbitrageRoute{r}, DefaultLeague, "瓦爾克拉斯征服者", 1798437600)
	run.ID = "run_aug_edge"
	if run.SuggestedQty != 1139 {
		t.Fatalf("setup qty = %d", run.SuggestedQty)
	}

	gone := augmentationRoute(6804, 920)
	gone.GrossROI1hPct = 1
	gone.GrossROI6hPct = 1
	gone.AdverseROI6hPct = -12
	gone.NetProfitExalted = -40
	gone.BuyLeg.RatioHigh = 3.0 / 17.0 * 2
	gone.SellLeg.RatioLow = 1.0 / 1125.0 * 0.3
	gone.Advice = RouteAdvice{}
	rem := WatchRecordedRun(run, snapWith(gone))
	if rem.Action != WatchSell {
		t.Fatalf("action = %s, want sell; rem=%+v", rem.Action, rem)
	}
	joined := rem.TitleTW + rem.SummaryTW + rem.ChangedTW + strings.Join(rem.Steps, "\n")
	if strings.Contains(joined, "已掛的單先維持") || strings.Contains(joined, "繼續") {
		t.Fatalf("still continuing or keeping the buy:\n%s", joined)
	}
	if !strings.Contains(joined, "不要再買入") {
		t.Fatalf("missing do-not-buy:\n%s", joined)
	}
	if !strings.Contains(joined, "已掛未成交的買入單請取消") {
		t.Fatalf("missing cancel unfilled buys:\n%s", joined)
	}
	if !strings.Contains(joined, "若已買到") || !strings.Contains(joined, "神聖石") {
		t.Fatalf("missing sell-if-bought:\n%s", joined)
	}
	if rem.SuggestedQty != 0 {
		t.Fatalf("qty = %d, want 0", rem.SuggestedQty)
	}
}

func TestMissingRouteUsesCurrentSellRatio(t *testing.T) {
	r := sampleHysteriaRoute()
	r.Advice = AdviseRoute(r)
	rec := recommendationFromRoute(r)
	run := RunFromDecision(rec, []ArbitrageRoute{r}, DefaultLeague, "瓦爾克拉斯征服者", 1)
	run.ID = "run_hysteria_missing"
	other := sampleHysteriaRoute()
	other.ID = "hysteria|divine->chaos"
	other.BuyCurrency = "divine"
	other.BuyCurrencyTW = "神聖石"
	other.SellCurrency = "chaos"
	other.Advice = RouteAdvice{}
	other.SellLeg.AlvaRatio = BestAlvaRatio(14.2, 100, 0.4)
	rem := WatchRecordedRun(run, &SnapshotResponse{OK: true, Routes: []ArbitrageRoute{other}})
	if rem.Action != WatchSell {
		t.Fatalf("action = %s", rem.Action)
	}
	want := other.SellLeg.AlvaRatio.Display
	if !strings.Contains(strings.Join(rem.Steps, "\n"), want) {
		t.Fatalf("steps should use current sell ratio %s:\n%v", want, rem.Steps)
	}
}

func TestStaleHourlySnapshotIsNotDescribedAsLive(t *testing.T) {
	now := time.Date(2026, 12, 28, 7, 45, 0, 0, time.UTC)
	old := now.Add(-5 * time.Hour).Truncate(time.Hour).Unix()
	if !HourSnapshotStale(old, now) {
		t.Fatalf("epoch %d should be stale at %s", old, now)
	}
	latest := now.Truncate(time.Hour).Add(-time.Hour).Unix()
	if HourSnapshotStale(latest, now) {
		t.Fatalf("latest completed hour %d should not be stale", latest)
	}

	r := augmentationRoute(6804, 920)
	r.Advice = RouteAdvice{}
	resp := &SnapshotResponse{
		OK: true, League: DefaultLeague, SnapshotEpoch: 1_000_000_000, // 2001-09-09, always stale
		Routes: []ArbitrageRoute{r},
	}
	EnsureRecommendation(resp)
	if !resp.HourStale {
		t.Fatal("expected HourStale")
	}
	if !strings.Contains(resp.DataNoteTW, "不是目前") && !strings.Contains(resp.DataNoteTW, "不要當成即時") {
		t.Fatalf("stale note missing: %q", resp.DataNoteTW)
	}
	if resp.Recommendation.Action == ActionExecute || resp.Recommendation.Action == ActionProbe {
		t.Fatalf("stale snapshot action = %s, want watch/skip", resp.Recommendation.Action)
	}
	blob := resp.Recommendation.SummaryTW + resp.Recommendation.DataNoteTW + strings.Join(resp.Recommendation.Steps, "\n")
	if strings.Contains(blob, "立即執行") || strings.Contains(blob, "現在執行") {
		t.Fatalf("stale snapshot still executes:\n%s", blob)
	}
	if !strings.Contains(blob, "不是目前") && !strings.Contains(blob, "不要當成即時") && !strings.Contains(blob, StaleHourNoteTW) {
		t.Fatalf("stale decision missing historical warning:\n%s", blob)
	}
}

func TestFreshHourNoteSaysHistoricalVWAP(t *testing.T) {
	now := time.Date(2026, 12, 28, 7, 45, 0, 0, time.UTC)
	epoch := now.Truncate(time.Hour).Add(-time.Hour).Unix()
	resp := &SnapshotResponse{OK: true, SnapshotEpoch: epoch}
	AnnotateSnapshotHour(resp, now)
	if resp.HourStale {
		t.Fatal("latest completed hour should not be stale")
	}
	if !strings.Contains(resp.DataNoteTW, "歷史成交均價") || !strings.Contains(resp.DataNoteTW, "不是即時艾瓦掛單") {
		t.Fatalf("note = %q", resp.DataNoteTW)
	}
	if !strings.Contains(resp.HourLabelTW, "已結束小時") {
		t.Fatalf("hour label = %q", resp.HourLabelTW)
	}
}

func TestCacheStaleSameHourIsNotHourStale(t *testing.T) {
	now := time.Date(2026, 12, 28, 7, 45, 0, 0, time.UTC)
	epoch := now.Truncate(time.Hour).Add(-time.Hour).Unix()
	resp := &SnapshotResponse{OK: true, SnapshotEpoch: epoch, Stale: true}
	AnnotateSnapshotHour(resp, now)
	if resp.HourStale {
		t.Fatal("cache fallback of the latest completed hour must not be HourStale")
	}
	if !strings.Contains(resp.DataNoteTW, "歷史成交均價") || strings.Contains(resp.DataNoteTW, "不是目前已結束小時") {
		t.Fatalf("same-hour cache must still be historical VWAP, not a behind-hour warning: %q", resp.DataNoteTW)
	}
}
