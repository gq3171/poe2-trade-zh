package arbitrage

import (
	"strings"
	"testing"
	"time"
)

func recordedHysteriaRun() ExecutionRun {
	r := sampleHysteriaRoute()
	r.Advice = AdviseRoute(r)
	rec := recommendationFromRoute(r)
	run := RunFromDecision(rec, []ArbitrageRoute{r}, DefaultLeague, "瓦爾克拉斯征服者", 1798336800)
	run.ID = "run_test_hysteria"
	return run
}

func snapWith(routes ...ArbitrageRoute) *SnapshotResponse {
	for i := range routes {
		if routes[i].Advice.Action == "" {
			routes[i].Advice = AdviseRoute(routes[i])
		}
	}
	return &SnapshotResponse{OK: true, League: DefaultLeague, Routes: routes, Recommendation: BuildRecommendation(routes)}
}

func TestWatchRecordedRunContinueSameMarket(t *testing.T) {
	run := recordedHysteriaRun()
	r := sampleHysteriaRoute()
	rem := WatchRecordedRun(run, snapWith(r))
	if rem.Action != WatchContinue {
		t.Fatalf("action = %s, want continue", rem.Action)
	}
	if !strings.Contains(rem.TitleTW, "浮誇精髓") || !strings.Contains(rem.TitleTW, "繼續") {
		t.Fatalf("title = %q", rem.TitleTW)
	}
	if !ReminderShouldNotify(run, rem) {
		// first continue with identical ratios must be silent
	} else {
		t.Fatal("first identical continue should not notify")
	}
	if !strings.Contains(strings.Join(rem.Steps, "\n"), "浮誇精髓") {
		t.Fatalf("steps missing item: %+v", rem.Steps)
	}
}

func TestWatchRecordedRunRatioChangeNotifiesContinue(t *testing.T) {
	run := recordedHysteriaRun()
	run.LastWatchAction = WatchContinue
	run.LastWatchKey = reminderKey(WatchContinue, run.BuyRatio, run.SellRatio, run.SuggestedQty)
	r := sampleHysteriaRoute()
	r.BuyLeg.AlvaRatio = BestAlvaRatio(150, 100, 0.4)
	rem := WatchRecordedRun(run, snapWith(r))
	if rem.Action != WatchContinue {
		t.Fatalf("action = %s", rem.Action)
	}
	if !strings.Contains(rem.ChangedTW, "買入比") {
		t.Fatalf("changed = %q", rem.ChangedTW)
	}
	if !ReminderShouldNotify(run, rem) {
		t.Fatal("ratio change on a recorded run must notify")
	}
}

func TestWatchRecordedRunSkipBecomesSell(t *testing.T) {
	run := recordedHysteriaRun()
	r := sampleHysteriaRoute()
	r.GrossROI1hPct = 1
	r.GrossROI6hPct = 1
	r.Advice = RouteAdvice{}
	rem := WatchRecordedRun(run, snapWith(r))
	if rem.Action != WatchSell {
		t.Fatalf("action = %s, want sell; reminder=%+v", rem.Action, rem)
	}
	joined := rem.TitleTW + rem.SummaryTW + strings.Join(rem.Steps, "\n")
	if !strings.Contains(joined, "浮誇精髓") {
		t.Fatalf("missing recorded item:\n%s", joined)
	}
	if !strings.Contains(joined, "不要再買入") {
		t.Fatalf("missing stop-buying instruction:\n%s", joined)
	}
	if !strings.Contains(joined, "混沌石") {
		t.Fatalf("missing sell currency:\n%s", joined)
	}
	if !ReminderShouldNotify(run, rem) {
		t.Fatal("skip of a recorded execute plan must notify")
	}
}

func TestWatchRecordedRunMissingRouteSellsThenStops(t *testing.T) {
	run := recordedHysteriaRun()
	rem := WatchRecordedRun(run, snapWith())
	if rem.Action != WatchSell {
		t.Fatalf("action = %s, want sell when recorded sell ratio exists", rem.Action)
	}
	if !strings.Contains(rem.ChangedTW, "消失") {
		t.Fatalf("changed = %q", rem.ChangedTW)
	}
	run.SellRatio = ""
	rem = WatchRecordedRun(run, snapWith())
	if rem.Action != WatchStop {
		t.Fatalf("action = %s, want stop without sell ratio", rem.Action)
	}
}

func TestWatchRecordedRunCacheStaleSameHourStillContinues(t *testing.T) {
	run := recordedHysteriaRun()
	r := sampleHysteriaRoute()
	snap := snapWith(r)
	snap.Stale = true
	rem := WatchRecordedRun(run, snap)
	if rem.Action != WatchContinue {
		t.Fatalf("action = %s, cache fallback of a still-profitable hour should continue", rem.Action)
	}
}

func TestWatchRecordedRunWaitWhenWatch(t *testing.T) {
	run := recordedHysteriaRun()
	r := sampleHysteriaRoute()
	r.GrossROI24hPct = -5
	r.GrossROI6hPct = 6
	r.Advice = RouteAdvice{}
	rem := WatchRecordedRun(run, snapWith(r))
	if rem.Action != WatchSell {
		t.Fatalf("action = %s, want sell (do not keep posted buys); reasons=%v", rem.Action, rem.Reasons)
	}
	joined := rem.SummaryTW + strings.Join(rem.Steps, "\n")
	if strings.Contains(joined, "已掛的單先維持") {
		t.Fatalf("must not tell the user to keep the posted buy:\n%s", joined)
	}
	if !strings.Contains(joined, "已掛未成交的買入單請取消") {
		t.Fatalf("missing cancel-unfilled instruction:\n%s", joined)
	}
}

func TestWatchRecordedRunUsesOfficialTWNotInternalID(t *testing.T) {
	r := sampleHysteriaRoute()
	r.ItemBaseID = "Metadata/Items/Currency/ConquerorsReforgeMaraketh"
	r.ItemAPIID = "ConquerorsReforgeMaraketh"
	r.ItemNameEN = "ConquerorsReforgeMaraketh"
	r.ItemNameTW = "ConquerorsReforgeMaraketh"
	r.Advice = AdviseRoute(r)
	rec := recommendationFromRoute(r)
	run := RunFromDecision(rec, []ArbitrageRoute{r}, DefaultLeague, "瓦爾克拉斯征服者", 1)
	if run.ItemNameTW != "瑞瑟瓦的血瓶" {
		t.Fatalf("run name = %q, want 瑞瑟瓦的血瓶", run.ItemNameTW)
	}
	rem := WatchRecordedRun(run, snapWith(r))
	blob := rem.TitleTW + rem.SummaryTW + rem.ChangedTW + rem.BalloonTitle + rem.BalloonBody + strings.Join(rem.Steps, "")
	if strings.Contains(blob, "ConquerorsReforgeMaraketh") {
		t.Fatalf("reminder leaked internal id:\n%s", blob)
	}
	if !strings.Contains(blob, "瑞瑟瓦的血瓶") {
		t.Fatalf("reminder missing official name:\n%s", blob)
	}
}

func TestWatchRecordedRunDoesNotAskUserToCompare(t *testing.T) {
	run := recordedHysteriaRun()
	r := sampleHysteriaRoute()
	r.GrossROI1hPct = 1
	r.GrossROI6hPct = 1
	r.Advice = RouteAdvice{}
	rem := WatchRecordedRun(run, snapWith(r))
	blob := rem.TitleTW + rem.SummaryTW + rem.ChangedTW + strings.Join(rem.Reasons, "") + strings.Join(rem.Steps, "")
	for _, bad := range []string{"請自行", "自行判斷", "請比較", "你可以選擇", "請評估"} {
		if strings.Contains(blob, bad) {
			t.Fatalf("asked the user to judge (%q):\n%s", bad, blob)
		}
	}
	if !strings.Contains(rem.TitleTW, "紀錄") {
		t.Fatalf("reminder must name the saved record: %q", rem.TitleTW)
	}
}

func TestRunStorePersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	store := NewRunStore(dir)
	run := recordedHysteriaRun()
	run.ID = ""
	saved, _, err := store.Confirm(run)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || saved.Status != RunStatusOpen {
		t.Fatalf("saved = %+v", saved)
	}
	again := NewRunStore(dir)
	list := again.List(DefaultLeague)
	if len(list.Runs) != 1 || list.Runs[0].ID != saved.ID {
		t.Fatalf("restart lost run: %+v", list)
	}
	if list.Runs[0].ItemNameTW != "浮誇精髓" || len(list.Runs[0].Steps) == 0 {
		t.Fatalf("run incomplete after restart: %+v", list.Runs[0])
	}
	dup, _, err := again.Confirm(run)
	if err != nil {
		t.Fatal(err)
	}
	if dup.ID != saved.ID {
		t.Fatalf("duplicate confirm created %s want %s", dup.ID, saved.ID)
	}
	if _, _, err := again.SetStatus(saved.ID, RunStatusDone, DefaultLeague); err != nil {
		t.Fatal(err)
	}
	if len(again.OpenRuns(DefaultLeague)) != 0 {
		t.Fatal("done run still open")
	}
}

func TestWatchIntervalBoundsVsCache(t *testing.T) {
	if MinWatchInterval >= DefaultCacheTTL {
		t.Fatalf("MinWatchInterval %s should be shorter than cache TTL %s", MinWatchInterval, DefaultCacheTTL)
	}
	if DefaultWatchInterval >= DefaultCacheTTL {
		t.Fatalf("DefaultWatchInterval %s should be shorter than cache TTL %s", DefaultWatchInterval, DefaultCacheTTL)
	}
	if MinWatchInterval != 5*time.Minute {
		t.Fatalf("MinWatchInterval = %s, want 5 minutes", MinWatchInterval)
	}
	if DefaultWatchInterval != 10*time.Minute {
		t.Fatalf("DefaultWatchInterval = %s, want 10 minutes", DefaultWatchInterval)
	}
}
