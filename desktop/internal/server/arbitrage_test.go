package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/arbitrage"
	"poe2-price-checker/internal/config"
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
	if snap.Recommendation.Action == "" || len(snap.Recommendation.Steps) == 0 {
		t.Fatalf("snapshot missing deterministic recommendation: %+v", snap.Recommendation)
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

func hysteriaRouteFixture() arbitrage.ArbitrageRoute {
	return arbitrage.ArbitrageRoute{
		ID:             "hysteria|exalted->chaos",
		ItemNameEN:     "Essence of Hysteria",
		ItemNameTW:     "浮誇精髓",
		BuyCurrency:    "exalted",
		BuyCurrencyTW:  "崇高石",
		SellCurrency:   "chaos",
		SellCurrencyTW: "混沌石",
		RouteKey:       "exalted->chaos",
		RouteLabelTW:   "崇高 → 混沌",
		BuyLeg: arbitrage.LegSummary{
			Currency: "exalted", CurrencyTW: "崇高石", VWAP: 162.9,
			AlvaRatio:    arbitrage.BestAlvaRatio(162.9, 100, 0.4),
			VolumeItem1h: 90, SpreadPct: 9.7,
		},
		SellLeg: arbitrage.LegSummary{
			Currency: "chaos", CurrencyTW: "混沌石", VWAP: 15.6,
			AlvaRatio:    arbitrage.BestAlvaRatio(15.60, 100, 0.4),
			VolumeItem1h: 600, SpreadPct: 6.7,
		},
		GrossROI1hPct: 52.6, GrossROI6hPct: 50.3, GrossROI24hPct: 39.1, AdverseROI6hPct: 18.4,
		SuggestedQty: 7, SampleBuyExalted: 1140, SampleSellProceeds: 109.2, NetProfitExalted: 596, ProfitPer1kGoldStop: 34.2,
		LiquidityGrade: "高", StabilityGrade: "穩定", Score: 900,
		HourlySamples: 6, EdgeSharpe: 2.1, RoiZScore: 0.2, VolumeFadePct: 3,
	}
}

func TestArbitrageRecommendFallsBackWithoutAI(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	route := hysteriaRouteFixture()
	body, _ := json.Marshal(map[string]any{"league": arbitrage.DefaultLeague, "routes": []arbitrage.ArbitrageRoute{route}})
	resp, err := http.Post(srv.URL()+"/api/arbitrage/recommend", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		OK             bool                     `json:"ok"`
		AIAttempted    bool                     `json:"aiAttempted"`
		Recommendation arbitrage.Recommendation `json:"recommendation"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || out.AIAttempted {
		t.Fatalf("expected rules-only recommend, got %+v", out)
	}
	if out.Recommendation.Action != arbitrage.ActionExecute {
		t.Fatalf("action = %s", out.Recommendation.Action)
	}
	if len(out.Recommendation.Steps) == 0 || !strings.Contains(strings.Join(out.Recommendation.Steps, "\n"), "浮誇精髓") {
		t.Fatalf("missing execute steps: %+v", out.Recommendation)
	}
}

func TestArbitrageRecommendUsesAIWhenConfigured(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "mock-arb",
			"choices": []map[string]any{
				{"message": map[string]any{"content": `{"action":"execute","routeId":"hysteria|exalted->chaos","titleTw":"現在用崇高石買浮誇精髓再換成混沌石","summaryTw":"按步驟在艾瓦執行即可。","reasons":["6h 毛利 +50.3%","最差區間仍為正"],"steps":["用崇高石買入「浮誇精髓」，掛單比 1 : 163，數量 7 件。","買到後立刻用混沌石賣出，掛單比 5 : 78。"],"confidence":"高"}`}},
			},
		})
	}))
	defer llm.Close()

	cfg := config.Default()
	cfg.AIProvider = "custom"
	cfg.AIBaseURL = llm.URL + "/v1"
	cfg.AIAPIKey = "k"
	cfg.AIModel = "mock-arb"
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}

	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	srv.AIClient = ai.NewClient()

	route := hysteriaRouteFixture()
	body, _ := json.Marshal(map[string]any{"league": arbitrage.DefaultLeague, "routes": []arbitrage.ArbitrageRoute{route}})
	resp, err := http.Post(srv.URL()+"/api/arbitrage/recommend", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out struct {
		OK             bool                     `json:"ok"`
		AIAttempted    bool                     `json:"aiAttempted"`
		AIError        string                   `json:"aiError"`
		Recommendation arbitrage.Recommendation `json:"recommendation"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	if !out.OK || !out.AIAttempted || out.AIError != "" {
		t.Fatalf("AI recommend failed: %+v body=%s", out, raw)
	}
	if out.Recommendation.Source != arbitrage.SourceAI {
		t.Fatalf("source = %s", out.Recommendation.Source)
	}
	if !strings.Contains(out.Recommendation.TitleTW, "浮誇精髓") {
		t.Fatalf("title = %s", out.Recommendation.TitleTW)
	}
}

func TestArbitrageRecommendInvalidAIRouteFallsBack(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "mock-arb",
			"choices": []map[string]any{
				{"message": map[string]any{"content": `{"action":"execute","routeId":"ghost-route","titleTw":"不存在的路線","summaryTw":"x","reasons":["a","b"],"steps":["1","2"],"confidence":"高"}`}},
			},
		})
	}))
	defer llm.Close()
	cfg := config.Default()
	cfg.AIProvider = "custom"
	cfg.AIBaseURL = llm.URL + "/v1"
	cfg.AIAPIKey = "k"
	cfg.AIModel = "mock-arb"
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	route := hysteriaRouteFixture()
	body, _ := json.Marshal(map[string]any{"routes": []arbitrage.ArbitrageRoute{route}})
	resp, err := http.Post(srv.URL()+"/api/arbitrage/recommend", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		OK             bool                     `json:"ok"`
		Recommendation arbitrage.Recommendation `json:"recommendation"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Recommendation.RouteID != route.ID {
		t.Fatalf("should fall back to hysteria, got %+v", out.Recommendation)
	}
	if out.Recommendation.FallbackNote == "" {
		t.Fatal("expected fallback note for invalid AI route")
	}
}

func TestArbitrageJSShowsDecisionNotComparison(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "arbitrage.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	for _, need := range []string{
		"renderDecisionCard",
		"id: 'arb-decision'",
		"/api/arbitrage/recommend",
		"/api/arbitrage/runs",
		"ARB_WATCH_MIN_MINUTES = 5",
		"ARB_WATCH_DEFAULT_MINUTES = 10",
		"applyArbWatchMinutes",
		"__POE2_SET_ARB_WATCH_MINUTES__",
		"確認按此執行",
		"執行紀錄",
		"__poe2ArbRunReminder",
		"ensureAutoRefresh",
		"針對已記錄的套利",
		"reminderIsMaterial",
		"collectMaterialReminders",
		"你只負責在艾瓦按建議下單",
		"系統已比較",
		"無需自行挑選",
		"執行步驟",
		"displayItemNameTw",
		"looksLikeInternalItemId",
		"arb-capital",
		"可用資金",
		"saveCapitalFromInputs",
		"arbCapitalExalted",
		"arb-data-note",
		"dataNoteTw",
		"hourLabelTw",
		"snapshotHourTw",
		"arb-corner-bubble",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("arbitrage.js missing %q", need)
		}
	}
	if strings.Contains(src, "可嘗試切換路線或勾選") {
		t.Error("old empty-state still asks the user to pick a route")
	}
	if strings.Contains(src, "建議先小量試單") {
		t.Error("JS must not show a blanket small-order instruction that contradicts 立即執行")
	}
	if !strings.Contains(src, "h('span', { className: 'arb-item-name' }, displayItemNameTw(r))") &&
		!strings.Contains(src, "displayItemNameTw(r)") {
		t.Error("collapsed route list must display Traditional Chinese names, not raw itemNameEn fallback")
	}
	if strings.Contains(src, "r.action !== 'continue'") || strings.Contains(src, `r.action !== "continue"`) {
		t.Error("applyRunReminders must not drop continue reminders that update a recorded plan")
	}
	if strings.Contains(src, "lastReminder.action !== 'continue'") {
		t.Error("execution record must still show a continue reminder when ratios or quantity changed")
	}
	if strings.Contains(src, "ARB_AUTO_REFRESH_MS = 5 * 60 * 1000") {
		t.Error("overlay must not hardcode a 5-minute refresh; use the configurable watch interval")
	}
	if strings.Contains(src, "行情每 5 分鐘自動更新") {
		t.Error("header copy must use the configured watch interval, not a hardcoded 5 minutes")
	}
}

func TestDesktopCornerBubbleIsScreenWindowNotOverlayToast(t *testing.T) {
	bubble, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "bubble_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(bubble)
	for _, need := range []string{
		"PoE2ArbCornerBubbleClass",
		"showArbCornerBubble",
		"wsExTopmost",
		"wsExNoActivate",
		"swpNoActivate",
		"BottomRightRect",
		"__poe2DesktopOpenArbRuns",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("bubble_windows.go missing %q", need)
		}
	}
	appWin, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	win := string(appWin)
	if !strings.Contains(win, "showArbCornerBubble") {
		t.Error("flushArbitrageNotify must show the screen-corner bubble, not only a tray balloon")
	}
	if !strings.Contains(win, "raiseArbCornerBubble") {
		t.Error("PoE2 foreground poll must keep the corner bubble above the game")
	}
	appJS, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(appJS), "window.__poe2DesktopOpenArbRuns =") {
		t.Error("clicking the bubble must open the recorded-run tab")
	}
}

func TestSettingsDrawerHasArbWatchInterval(t *testing.T) {
	html, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(html)
	for _, need := range []string{
		"套利自動刷新間隔",
		`id="setting-arb-watch"`,
		`min="5"`,
		"最短 5 分鐘，預設 10 分鐘",
		"背景盯盤與浮窗刷新",
	} {
		if !strings.Contains(page, need) {
			t.Errorf("index.html missing %q", need)
		}
	}
	app, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	js := string(app)
	for _, need := range []string{
		"arbWatchMinutes",
		"clampArbWatchMinutes",
		"__POE2_SET_ARB_WATCH_MINUTES__",
		"pushArbWatchMinutes",
		"__POE2_ARB_WATCH_MINUTES__",
	} {
		if !strings.Contains(js, need) {
			t.Errorf("app.js missing %q", need)
		}
	}
}

func TestArbWatchMinutesConfigurableAndApplied(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	cfgResp, err := http.Get(srv.URL() + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	var cfgGot map[string]any
	if err := json.NewDecoder(cfgResp.Body).Decode(&cfgGot); err != nil {
		t.Fatal(err)
	}
	cfgResp.Body.Close()
	if cfgGot["arbWatchMinutes"] != float64(10) {
		t.Fatalf("default arbWatchMinutes = %v, want 10", cfgGot["arbWatchMinutes"])
	}
	if cfgGot["arbWatchMinMinutes"] != float64(5) {
		t.Fatalf("arbWatchMinMinutes = %v, want 5", cfgGot["arbWatchMinMinutes"])
	}
	if cfgGot["arbWatchDefaultMinutes"] != float64(10) {
		t.Fatalf("arbWatchDefaultMinutes = %v, want 10", cfgGot["arbWatchDefaultMinutes"])
	}
	if srv.arbWatchInterval() != 10*time.Minute {
		t.Fatalf("server watch interval = %s, want 10m", srv.arbWatchInterval())
	}

	post := func(mins int) map[string]any {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"arbWatchMinutes": mins})
		req, _ := http.NewRequest(http.MethodPost, srv.URL()+"/api/config", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", srv.URL())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || out["ok"] != true {
			t.Fatalf("POST arbWatchMinutes=%d: status=%d body=%v", mins, resp.StatusCode, out)
		}
		return out
	}

	if got := post(3)["arbWatchMinutes"]; got != float64(5) {
		t.Fatalf("saved 3 minutes, got %v, want clamped 5", got)
	}
	if srv.arbWatchInterval() != 5*time.Minute {
		t.Fatalf("server watch interval after clamp = %s, want 5m", srv.arbWatchInterval())
	}
	if got := post(15)["arbWatchMinutes"]; got != float64(15) {
		t.Fatalf("saved 15 minutes, got %v", got)
	}
	if srv.arbWatchInterval() != 15*time.Minute {
		t.Fatalf("server watch interval = %s, want 15m", srv.arbWatchInterval())
	}

	srv.Arbitrage.FetchOverride = func(ctx context.Context, league string) (*arbitrage.SnapshotResponse, error) {
		return &arbitrage.SnapshotResponse{OK: true, League: league}, nil
	}
	snapResp, err := http.Get(srv.URL() + "/api/arbitrage/snapshot?league=Conquerors+of+Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	var snap arbitrage.SnapshotResponse
	if err := json.NewDecoder(snapResp.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	snapResp.Body.Close()
	if snap.WatchIntervalMinutes != 15 {
		t.Fatalf("snapshot watchIntervalMinutes = %d, want 15", snap.WatchIntervalMinutes)
	}

	watchSrc, err := os.ReadFile(filepath.Join("arb_watch.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(watchSrc), "time.NewTicker(arbitrage.AutoRefreshInterval)") {
		t.Error("server watch loop still uses a hardcoded AutoRefreshInterval ticker")
	}
	if !strings.Contains(string(watchSrc), "s.arbWatchInterval()") {
		t.Error("server watch loop must read arbWatchInterval from config")
	}
}

func TestArbitrageConfirmRunPersistsAndWatchReminds(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	good := hysteriaRouteFixture()
	var notified []string
	srv.SetNotifyHandler(func(title, body string, extra json.RawMessage) {
		notified = append(notified, title+"|"+body)
	})
	srv.Arbitrage.FetchOverride = func(ctx context.Context, league string) (*arbitrage.SnapshotResponse, error) {
		r := good
		r.Advice = arbitrage.RouteAdvice{}
		return &arbitrage.SnapshotResponse{
			OK: true, League: league, LeagueTW: "瓦爾克拉斯征服者",
			Routes: []arbitrage.ArbitrageRoute{r},
		}, nil
	}

	snapResp, err := http.Get(srv.URL() + "/api/arbitrage/snapshot?league=Conquerors+of+Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	var snap arbitrage.SnapshotResponse
	if err := json.NewDecoder(snapResp.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	snapResp.Body.Close()
	if snap.Recommendation.Action != arbitrage.ActionExecute {
		t.Fatalf("want execute, got %+v", snap.Recommendation)
	}

	body, _ := json.Marshal(map[string]any{
		"league":         arbitrage.DefaultLeague,
		"recommendation": snap.Recommendation,
		"routes":         snap.Routes,
	})
	cResp, err := http.Post(srv.URL()+"/api/arbitrage/runs", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var confirmed struct {
		OK  bool                   `json:"ok"`
		Run arbitrage.ExecutionRun `json:"run"`
	}
	if err := json.NewDecoder(cResp.Body).Decode(&confirmed); err != nil {
		t.Fatal(err)
	}
	cResp.Body.Close()
	if !confirmed.OK || confirmed.Run.ID == "" || confirmed.Run.ItemNameTW != "浮誇精髓" {
		t.Fatalf("confirm failed: %+v", confirmed)
	}
	if len(confirmed.Run.Steps) == 0 {
		t.Fatal("confirmed run missing steps")
	}

	listResp, err := http.Get(srv.URL() + "/api/arbitrage/runs?league=Conquerors+of+Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	var listed arbitrage.RunListResponse
	if err := json.NewDecoder(listResp.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	listResp.Body.Close()
	if len(listed.Runs) != 1 || listed.Runs[0].ID != confirmed.Run.ID {
		t.Fatalf("run not durable: %+v", listed)
	}

	dead := hysteriaRouteFixture()
	dead.GrossROI1hPct = 1
	dead.GrossROI6hPct = 1
	dead.Advice = arbitrage.RouteAdvice{}
	srv.Arbitrage.FetchOverride = func(ctx context.Context, league string) (*arbitrage.SnapshotResponse, error) {
		return &arbitrage.SnapshotResponse{
			OK: true, League: league, LeagueTW: "瓦爾克拉斯征服者",
			Routes: []arbitrage.ArbitrageRoute{dead},
		}, nil
	}
	refresh, err := http.Get(srv.URL() + "/api/arbitrage/snapshot?league=Conquerors+of+Wraeclast&refresh=1")
	if err != nil {
		t.Fatal(err)
	}
	var after arbitrage.SnapshotResponse
	if err := json.NewDecoder(refresh.Body).Decode(&after); err != nil {
		t.Fatal(err)
	}
	refresh.Body.Close()
	if len(after.RunReminders) == 0 {
		t.Fatalf("expected recorded-plan reminder, snapshot=%+v", after)
	}
	rem := after.RunReminders[0]
	if rem.RunID != confirmed.Run.ID {
		t.Fatalf("reminder is not about the saved run: %+v", rem)
	}
	if rem.Action != arbitrage.WatchSell && rem.Action != arbitrage.WatchStop {
		t.Fatalf("action = %s, want sell or stop", rem.Action)
	}
	blob := rem.TitleTW + rem.ChangedTW + rem.SummaryTW + strings.Join(rem.Steps, "")
	if !strings.Contains(blob, "浮誇精髓") || !strings.Contains(blob, "紀錄") {
		t.Fatalf("reminder must name the saved record:\n%s", blob)
	}
	if !strings.Contains(blob, "不要再買入") {
		t.Fatalf("missing concrete next action:\n%s", blob)
	}
	if len(notified) == 0 {
		t.Fatal("desktop notify handler was not called for the recorded-plan change")
	}
}

func TestArbitrageContinueRatioChangeRemindsRecordedRun(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	good := hysteriaRouteFixture()
	var notified []string
	srv.SetNotifyHandler(func(title, body string, extra json.RawMessage) {
		notified = append(notified, title+"|"+body)
	})
	srv.Arbitrage.FetchOverride = func(ctx context.Context, league string) (*arbitrage.SnapshotResponse, error) {
		r := good
		r.Advice = arbitrage.RouteAdvice{}
		return &arbitrage.SnapshotResponse{
			OK: true, League: league, LeagueTW: "瓦爾克拉斯征服者",
			Routes: []arbitrage.ArbitrageRoute{r},
		}, nil
	}
	snapResp, err := http.Get(srv.URL() + "/api/arbitrage/snapshot?league=Conquerors+of+Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	var snap arbitrage.SnapshotResponse
	if err := json.NewDecoder(snapResp.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	snapResp.Body.Close()
	body, _ := json.Marshal(map[string]any{
		"league":         arbitrage.DefaultLeague,
		"recommendation": snap.Recommendation,
		"routes":         snap.Routes,
	})
	cResp, err := http.Post(srv.URL()+"/api/arbitrage/runs", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var confirmed struct {
		OK  bool                   `json:"ok"`
		Run arbitrage.ExecutionRun `json:"run"`
	}
	if err := json.NewDecoder(cResp.Body).Decode(&confirmed); err != nil {
		t.Fatal(err)
	}
	cResp.Body.Close()
	if !confirmed.OK {
		t.Fatalf("confirm failed: %+v", confirmed)
	}

	// Seed lastWatch as the silent first continue.
	seedResp, err := http.Get(srv.URL() + "/api/arbitrage/runs?league=Conquerors+of+Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	var seeded arbitrage.RunListResponse
	if err := json.NewDecoder(seedResp.Body).Decode(&seeded); err != nil {
		t.Fatal(err)
	}
	seedResp.Body.Close()
	if len(seeded.Reminders) != 0 {
		t.Fatalf("first unchanged continue must stay silent, got %+v", seeded.Reminders)
	}

	updated := hysteriaRouteFixture()
	updated.BuyLeg.VWAP = 150
	updated.BuyLeg.AlvaRatio = arbitrage.BestAlvaRatio(150, 100, 0.4)
	updated.Advice = arbitrage.RouteAdvice{}
	srv.Arbitrage.FetchOverride = func(ctx context.Context, league string) (*arbitrage.SnapshotResponse, error) {
		return &arbitrage.SnapshotResponse{
			OK: true, League: league, LeagueTW: "瓦爾克拉斯征服者",
			Routes: []arbitrage.ArbitrageRoute{updated},
		}, nil
	}
	refresh, err := http.Get(srv.URL() + "/api/arbitrage/snapshot?league=Conquerors+of+Wraeclast&refresh=1")
	if err != nil {
		t.Fatal(err)
	}
	var after arbitrage.SnapshotResponse
	if err := json.NewDecoder(refresh.Body).Decode(&after); err != nil {
		t.Fatal(err)
	}
	refresh.Body.Close()
	if len(after.RunReminders) == 0 {
		t.Fatalf("continue-with-new-ratio must stay in runReminders: %+v", after)
	}
	rem := after.RunReminders[0]
	if rem.Action != arbitrage.WatchContinue {
		t.Fatalf("action = %s, want continue", rem.Action)
	}
	if rem.RunID != confirmed.Run.ID {
		t.Fatalf("reminder is not about the saved run: %+v", rem)
	}
	blob := rem.TitleTW + rem.ChangedTW + rem.SummaryTW + strings.Join(rem.Steps, "")
	if !strings.Contains(blob, "浮誇精髓") || !strings.Contains(blob, "紀錄") {
		t.Fatalf("must name the recorded plan:\n%s", blob)
	}
	if !strings.Contains(rem.ChangedTW, "買入比") {
		t.Fatalf("must say the ratio changed:\n%s", rem.ChangedTW)
	}
	if rem.BuyRatio == confirmed.Run.BuyRatio {
		t.Fatalf("buy ratio did not update: %s", rem.BuyRatio)
	}
	if len(notified) == 0 {
		t.Fatal("desktop notify must fire for a recorded continue with new ratios")
	}

	// Quiet poll must still include that continue reminder so the overlay can show it.
	quiet, err := http.Get(srv.URL() + "/api/arbitrage/snapshot?league=Conquerors+of+Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	var held arbitrage.SnapshotResponse
	if err := json.NewDecoder(quiet.Body).Decode(&held); err != nil {
		t.Fatal(err)
	}
	quiet.Body.Close()
	if len(held.RunReminders) == 0 || held.RunReminders[0].Action != arbitrage.WatchContinue {
		t.Fatalf("quiet poll dropped the recorded continue update: %+v", held.RunReminders)
	}

	runsResp, err := http.Get(srv.URL() + "/api/arbitrage/runs?league=Conquerors+of+Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	var listed arbitrage.RunListResponse
	if err := json.NewDecoder(runsResp.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	runsResp.Body.Close()
	if len(listed.Reminders) == 0 || listed.Reminders[0].Action != arbitrage.WatchContinue {
		t.Fatalf("execution-record API dropped continue update: %+v", listed.Reminders)
	}
	if len(listed.Runs) == 0 || listed.Runs[0].LastReminder == nil {
		t.Fatal("saved run missing lastReminder after continue update")
	}
	if listed.Runs[0].LastReminder.Action != arbitrage.WatchContinue {
		t.Fatalf("lastReminder action = %s", listed.Runs[0].LastReminder.Action)
	}
	if listed.Runs[0].LastReminder.BuyRatio == confirmed.Run.BuyRatio {
		t.Fatalf("lastReminder buy ratio stuck at confirmed %s", confirmed.Run.BuyRatio)
	}
}

func augSnapshotRoute() arbitrage.ArbitrageRoute {
	return arbitrage.ArbitrageRoute{
		ID:             "aug|exalted->divine",
		ItemNameEN:     "Orb of Augmentation",
		ItemNameTW:     "增幅石",
		BuyCurrency:    "exalted",
		BuyCurrencyTW:  "崇高石",
		SellCurrency:   "divine",
		SellCurrencyTW: "神聖石",
		RouteKey:       "exalted->divine",
		RouteLabelTW:   "崇高 → 神聖",
		BuyLeg: arbitrage.LegSummary{
			Currency: "exalted", CurrencyTW: "崇高石", VWAP: 3.0 / 17.0,
			SpreadPct: 4, VolumeItem1h: 36848, AlvaRatio: arbitrage.AlvaRatio{ItemQty: 17, CurrencyQty: 3, Display: "17 : 3"},
		},
		SellLeg: arbitrage.LegSummary{
			Currency: "divine", CurrencyTW: "神聖石", VWAP: 1.0 / 1125.0,
			SpreadPct: 3, VolumeItem1h: 29246, AlvaRatio: arbitrage.AlvaRatio{ItemQty: 1125, CurrencyQty: 1, Display: "1125 : 1"},
		},
		GrossROI1hPct: 12, GrossROI6hPct: 11, GrossROI24hPct: 9, AdverseROI6hPct: 4,
		SuggestedQty: 6804, SampleBuyExalted: 1200.7, NetProfitExalted: 920,
		GoldCostSellLeg: 8000, ProfitPer1kGoldStop: 20, ProfitPer1kGoldLoop: 4,
		LiquidityGrade: "高", StabilityGrade: "穩定", Score: 400,
		HourlySamples: 6, EdgeSharpe: 2, RoiZScore: 0.2, ParticipationPct: 24, VolumeFadePct: 2,
	}
}

func TestSnapshotRecommendsMinTradeNotCapital(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	srv.Arbitrage.FetchOverride = func(ctx context.Context, league string) (*arbitrage.SnapshotResponse, error) {
		return &arbitrage.SnapshotResponse{
			OK: true, League: league, LeagueTW: "瓦爾克拉斯征服者",
			Disclaimer: arbitrage.DisclaimerTW,
			Routes:     []arbitrage.ArbitrageRoute{augSnapshotRoute()},
		}, nil
	}

	resp, err := http.Get(srv.URL() + "/api/arbitrage/snapshot?league=Conquerors+of+Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	var unknown arbitrage.SnapshotResponse
	if err := json.NewDecoder(resp.Body).Decode(&unknown); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if unknown.Recommendation.SuggestedQty != 1139 {
		t.Fatalf("min-trade qty = %d, want 1139", unknown.Recommendation.SuggestedQty)
	}
	if unknown.Recommendation.ScaleMultiple != 6 {
		t.Fatalf("scale = %d, want 6", unknown.Recommendation.ScaleMultiple)
	}
	if !strings.Contains(unknown.Recommendation.SummaryTW, "201 崇高石") {
		t.Fatalf("must state min-trade capital: %s", unknown.Recommendation.SummaryTW)
	}
	if strings.Contains(unknown.Recommendation.SummaryTW, "6804") || strings.Contains(unknown.Recommendation.SummaryTW, "6800") {
		t.Fatalf("large plan still recommended: %s", unknown.Recommendation.SummaryTW)
	}

	body, _ := json.Marshal(map[string]any{"arbCapitalExalted": 500})
	req, _ := http.NewRequest(http.MethodPost, srv.URL()+"/api/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", srv.URL())
	cfgResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	cfgResp.Body.Close()

	resp, err = http.Get(srv.URL() + "/api/arbitrage/snapshot?league=Conquerors+of+Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	var sized arbitrage.SnapshotResponse
	if err := json.NewDecoder(resp.Body).Decode(&sized); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if sized.Recommendation.SuggestedQty != 1139 {
		t.Fatalf("holdings must not replace min trade: qty=%d", sized.Recommendation.SuggestedQty)
	}
	if sized.Recommendation.ScaleMultiple != 6 {
		t.Fatalf("scale = %d", sized.Recommendation.ScaleMultiple)
	}
	if !strings.Contains(sized.Recommendation.SummaryTW, "201 崇高石") {
		t.Fatalf("summary = %s", sized.Recommendation.SummaryTW)
	}

	confirmBody, _ := json.Marshal(map[string]any{
		"league":         arbitrage.DefaultLeague,
		"recommendation": sized.Recommendation,
		"routes":         sized.Routes,
	})
	cResp, err := http.Post(srv.URL()+"/api/arbitrage/runs", "application/json", bytes.NewReader(confirmBody))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(cResp.Body)
	cResp.Body.Close()
	if cResp.StatusCode != http.StatusOK {
		t.Fatalf("confirm HTTP %d: %s", cResp.StatusCode, raw)
	}
	var confirmed struct {
		OK  bool                   `json:"ok"`
		Run arbitrage.ExecutionRun `json:"run"`
	}
	if err := json.Unmarshal(raw, &confirmed); err != nil {
		t.Fatalf("confirm decode: %v body=%s", err, raw)
	}
	if !confirmed.OK || confirmed.Run.SuggestedQty != 1139 {
		t.Fatalf("recorded run qty = %+v", confirmed.Run)
	}
	if confirmed.Run.ScaleMultiple != 6 {
		t.Fatalf("recorded scale = %d", confirmed.Run.ScaleMultiple)
	}
}
