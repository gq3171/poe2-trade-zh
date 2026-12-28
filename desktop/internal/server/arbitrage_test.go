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
		SuggestedQty: 7, NetProfitExalted: 596, ProfitPer1kGoldStop: 34.2,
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
		"ARB_AUTO_REFRESH_MS = 5 * 60 * 1000",
		"確認按此執行",
		"執行紀錄",
		"__poe2ArbRunReminder",
		"ensureAutoRefresh",
		"針對已記錄的套利",
		"你只負責在艾瓦按建議下單",
		"系統已比較",
		"無需自行挑選",
		"執行步驟",
		"displayItemNameTw",
		"looksLikeInternalItemId",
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
