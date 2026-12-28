package arbitrage

import (
	"strings"
	"testing"
)

func TestReminderCornerBubbleNamesRecordAndNextAction(t *testing.T) {
	r := augmentationRoute(6804, 920)
	SizeRouteToMinTrade(&r)
	r.Advice = AdviseRoute(r)
	rec := recommendationFromRoute(r)
	run := RunFromDecision(rec, []ArbitrageRoute{r}, DefaultLeague, "瓦爾克拉斯征服者", 1798437600)
	run.ID = "run_aug_bubble"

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
		t.Fatalf("action = %s, want sell", rem.Action)
	}
	b := ReminderCornerBubble(rem)
	if !b.Urgent {
		t.Fatal("price-move sell reminder must stay until dismissed")
	}
	blob := b.Title + "\n" + b.Changed + "\n" + b.NextAction + "\n" + b.Hint
	if !strings.Contains(blob, "增幅石") {
		t.Fatalf("bubble must name the recorded item:\n%s", blob)
	}
	if !strings.Contains(blob, "不要再買入") {
		t.Fatalf("missing do-not-buy:\n%s", blob)
	}
	if !strings.Contains(blob, "已掛未成交的買入單請取消") {
		t.Fatalf("missing cancel unfilled:\n%s", blob)
	}
	if !strings.Contains(blob, "若已買到") || !strings.Contains(blob, "神聖石") {
		t.Fatalf("missing sell-if-bought:\n%s", blob)
	}
	if !strings.Contains(blob, "點擊開啟執行紀錄") {
		t.Fatalf("missing click hint:\n%s", blob)
	}
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior", "已掛的單先維持"} {
		if strings.Contains(blob, bad) {
			t.Fatalf("forbidden copy %q:\n%s", bad, blob)
		}
	}
}

func TestReminderCornerBubbleSilentContinueIsNotUrgent(t *testing.T) {
	run := recordedHysteriaRun()
	r := sampleHysteriaRoute()
	rem := WatchRecordedRun(run, snapWith(r))
	if ReminderShouldNotify(run, rem) {
		t.Fatal("first unchanged continue must not pop a bubble")
	}
	b := ReminderCornerBubble(rem)
	if b.Urgent {
		t.Fatal("unchanged continue is not an urgent bubble")
	}
}

func TestBottomRightRectAnchorsToWorkArea(t *testing.T) {
	x, y := BottomRightRect(0, 0, 1920, 1080, 380, 240, 16)
	if x != 1920-380-16 || y != 1080-240-16 {
		t.Fatalf("got (%d,%d)", x, y)
	}
	x, y = BottomRightRect(100, 50, 400, 200, 380, 240, 16)
	if x < 116 || y < 66 {
		t.Fatalf("must not leave the work area: (%d,%d)", x, y)
	}
}
