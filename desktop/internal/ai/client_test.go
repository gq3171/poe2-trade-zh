package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"poe2-price-checker/internal/config"
)

func TestEvaluateCleanJSON(t *testing.T) {
	var gotAuth string
	var gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, _ = body["model"].(string)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "deepseek-chat",
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": "{\"quickSell\":\"15 崇高石\",\"recommended\":\"22 崇高石\",\"highBall\":\"30 崇高石\",\"confidence\":\"高\",\"priceFixerWarning\":\"最低 2 筆疑為壓價單\",\"summary\":\"雙抗加生命，建議 22 崇高石。\"}",
					},
				},
			},
		})
	}))
	defer srv.Close()

	c := NewClient()
	adv, err := c.Evaluate(context.Background(), Settings{
		Provider: "deepseek",
		BaseURL:  srv.URL + "/v1/",
		APIKey:   "sk-secret-xyz",
		Model:    "deepseek-chat",
	}, EvaluateRequest{
		League: "Conquerors of Wraeclast",
		Item: ItemPayload{
			Name:     "榮耀 防身甲",
			BaseType: "符鍛快速打擊背心",
			Rarity:   "Rare",
		},
		Stats: StatsPayload{Total: 12},
	})
	if err != nil {
		t.Fatalf("Evaluate failed: %v", err)
	}
	if gotAuth != "Bearer sk-secret-xyz" || gotModel != "deepseek-chat" {
		t.Fatalf("unexpected auth/model: %q / %q", gotAuth, gotModel)
	}
	if adv.Recommended != "22 崇高石" || adv.QuickSell != "15 崇高石" || adv.HighBall != "30 崇高石" || adv.Confidence != "高" {
		t.Fatalf("unexpected advice: %+v", adv)
	}
	if !strings.Contains(adv.PriceFixerWarning, "壓價") {
		t.Fatalf("missing price fixer warning: %+v", adv)
	}
}

func TestParseFencedAndThinkJSON(t *testing.T) {
	raw := "<think>analyze price</think>\n" + "```json\n" +
		"{\"quickSell\":\"2 神聖石\",\"recommended\":\"3 神聖石\",\"highBall\":\"4 神聖石\",\"confidence\":\"高\",\"priceFixerWarning\":\"\",\"summary\":\"+5 技能等級屬斷層詞綴，建議 3 神聖石。\"}" +
		"\n```"
	adv := parseAdvice(raw)
	if adv.Recommended != "3 神聖石" || adv.QuickSell != "2 神聖石" || !strings.Contains(adv.Summary, "+5 技能等級") {
		t.Fatalf("failed to parse fenced JSON: %+v", adv)
	}
}

func TestParsePlainTextFallback(t *testing.T) {
	adv := parseAdvice("這件裝備大約值 18 崇高石左右。")
	if adv.Recommended != "見分析說明" || !strings.Contains(adv.Summary, "18 崇高石") {
		t.Fatalf("unexpected fallback: %+v", adv)
	}
}

func TestErrorHandlingAndNoKeyLeak(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("{\"error\":{\"message\":\"invalid api key sk-super-secret\"}}"))
	}))
	defer srv.Close()

	c := NewClient()
	res := c.TestConnection(context.Background(), Settings{
		Provider: "openai",
		BaseURL:  srv.URL + "/v1",
		APIKey:   "sk-super-secret",
		Model:    "gpt-4o-mini",
	})
	if res.OK {
		t.Fatal("expected failure on 401")
	}
	if !strings.Contains(res.Error, "401") {
		t.Fatalf("expected 401 error, got %q", res.Error)
	}
	if strings.Contains(res.Error, "sk-super-secret") {
		t.Fatalf("API key leaked in error message: %q", res.Error)
	}
}

func TestOllamaAllowsEmptyKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Fatalf("expected empty Authorization for ollama, got %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"model\":\"qwen2.5:7b\",\"choices\":[{\"message\":{\"content\":\"OK\"}}]}"))
	}))
	defer srv.Close()

	c := NewClient()
	res := c.TestConnection(context.Background(), Settings{
		Provider: "ollama",
		BaseURL:  srv.URL + "/v1",
		APIKey:   "",
		Model:    "qwen2.5:7b",
	})
	if !res.OK || res.Model != "qwen2.5:7b" {
		t.Fatalf("ollama test failed: %+v", res)
	}
}

type mockMarket struct {
	mu          sync.Mutex
	searchCalls int
	divineCalls int
	itemTotal   int
}

func (m *mockMarket) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if strings.Contains(string(body), "Divine Orb") {
		m.divineCalls++
		return 200, []byte(`{"id":"div1","total":2,"result":["d1","d2"]}`), nil
	}
	if method == "GET" && strings.Contains(path, "/fetch/") {
		if strings.Contains(path, "query=div1") {
			return 200, []byte(`{"result":[{"listing":{"price":{"amount":180,"currency":"exalted"}}},{"listing":{"price":{"amount":190,"currency":"exalted"}}}]}`), nil
		}
		if m.itemTotal == 0 {
			return 200, []byte(`{"result":[]}`), nil
		}
		return 200, []byte(`{"result":[{"listing":{"indexed":"2026-12-26T00:00:00Z","price":{"amount":10,"currency":"exalted"},"account":{"name":"a","lastCharacterName":"SellerA"}},"item":{"explicitMods":["+120% 物理傷害"]}},{"listing":{"price":{"amount":12,"currency":"exalted"},"account":{"name":"b"}},"item":{"explicitMods":["+110% 物理傷害"]}},{"listing":{"price":{"amount":14,"currency":"exalted"},"account":{"name":"c"}}}]}`), nil
	}
	if method == "POST" && strings.Contains(path, "/search/") {
		m.searchCalls++
		if m.itemTotal == 0 {
			return 200, []byte(`{"id":"q0","total":0,"result":[]}`), nil
		}
		return 200, []byte(`{"id":"q14","total":14,"result":["a","b","c"]}`), nil
	}
	return 404, []byte(`{}`), nil
}

func llmServer(t *testing.T, replies []string) *httptest.Server {
	t.Helper()
	var n int
	var mu sync.Mutex
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		i := n
		n++
		mu.Unlock()
		if i >= len(replies) {
			i = len(replies) - 1
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "mock-model",
			"choices": []map[string]any{
				{"message": map[string]any{"content": replies[i]}},
			},
		})
	}))
}

func sampleReq() EvaluateRequest {
	v := 5.0
	return EvaluateRequest{
		League: "AgentTestLeague",
		Item: ItemPayload{
			Name: "測試錘", BaseType: "雙手錘", EnBaseType: "Test Mace",
			ItemClass: "雙手錘", TradeCategory: "weapon.twomace", Rarity: "Rare",
			RawText: "物品種類: 雙手錘",
			Mods: []ModPayload{
				{Index: 0, StatID: "explicit.stat_phys", Text: "增加 120% 物理傷害", Checked: true, Value: &v},
				{Index: 1, StatID: "explicit.stat_int", Text: "+8 智慧", Checked: true},
			},
		},
	}
}

func TestAgentSearchesThenGroundsVerdict(t *testing.T) {
	RoundDelay = 0
	srv := llmServer(t, []string{
		`{"action":"search_market","strategy":"移除雜詞智慧，鎖定物理傷害","mods":[{"index":0,"min":100}],"useCategory":true,"status":"securable"}`,
		`{"action":"final_verdict","quickSell":"9 崇高石","recommended":"12 崇高石","highBall":"15 崇高石","confidence":"高","summary":"根據第 1 輪檢索共 14 筆，中位數 12 崇高石。"}`,
	})
	defer srv.Close()
	market := &mockMarket{itemTotal: 14}
	c := NewClient()
	adv, err := c.EvaluateAgent(context.Background(), Settings{Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}, sampleReq(), market)
	if err != nil {
		t.Fatal(err)
	}
	if adv.NoComps || len(adv.Steps) != 1 || adv.Steps[0].Total != 14 {
		t.Fatalf("expected grounded search step, got %+v", adv)
	}
	if adv.Recommended != "12 崇高石" {
		t.Fatalf("recommended = %q", adv.Recommended)
	}
	if !strings.Contains(adv.Steps[0].TradeURL, "/q14") {
		t.Fatalf("missing trade url: %s", adv.Steps[0].TradeURL)
	}
}

func TestAgentGuardrailForcesSearch(t *testing.T) {
	RoundDelay = 0
	srv := llmServer(t, []string{
		`{"action":"final_verdict","quickSell":"8 崇高石","recommended":"15 崇高石","highBall":"25 崇高石","confidence":"高","summary":"憑感覺報價"}`,
		`{"action":"search_market","strategy":"放寬非核心詞綴後重查","mods":[{"index":0}],"status":"online"}`,
		`{"action":"final_verdict","quickSell":"9 崇高石","recommended":"12 崇高石","highBall":"16 崇高石","confidence":"中","summary":"根據第 1 輪檢索共 14 筆。"}`,
	})
	defer srv.Close()
	market := &mockMarket{itemTotal: 14}
	adv, err := NewClient().EvaluateAgent(context.Background(), Settings{Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}, sampleReq(), market)
	if err != nil {
		t.Fatal(err)
	}
	if len(adv.Steps) == 0 || adv.NoComps {
		t.Fatalf("guardrail should force a search, got %+v", adv)
	}
	if adv.Recommended != "12 崇高石" {
		t.Fatalf("unexpected verdict %+v", adv)
	}
}

func TestAgentNoCompsHardOverride(t *testing.T) {
	RoundDelay = 0
	srv := llmServer(t, []string{
		`{"action":"search_market","strategy":"先查核心詞綴","mods":[{"index":0}],"status":"securable"}`,
		`{"action":"final_verdict","quickSell":"8 崇高石","recommended":"15 崇高石","highBall":"25 崇高石","confidence":"高","summary":"估計約 15 崇高石"}`,
	})
	defer srv.Close()
	market := &mockMarket{itemTotal: 0}
	adv, err := NewClient().EvaluateAgent(context.Background(), Settings{Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}, sampleReq(), market)
	if err != nil {
		t.Fatal(err)
	}
	if !adv.NoComps {
		t.Fatalf("expected NoComps when the market returned nothing, got %+v", adv)
	}
	if adv.QuickSell != "8 崇高石" || adv.Recommended != "15 崇高石" || adv.HighBall != "25 崇高石" {
		t.Fatalf("must keep the model's own quotes when there are no comparables, got %+v", adv)
	}
}

func TestCurrencyRateCache(t *testing.T) {
	market := &mockMarket{itemTotal: 0}
	c := NewClient()
	league := "CurrencyCacheLeague"
	first := c.FetchCurrencyRates(context.Background(), market, league)
	second := c.FetchCurrencyRates(context.Background(), market, league)
	if !strings.Contains(first, "1 神聖石 ≈ 185 崇高石") {
		t.Fatalf("rate = %q", first)
	}
	if first != second {
		t.Fatalf("cache mismatch %q vs %q", first, second)
	}
	// v2.8.2: rates come from poe.ninja / poe2scout, never from GGG Trade2 searches.
	if market.divineCalls != 0 {
		t.Fatalf("expected 0 Trade2 divine searches for currency rates, got %d", market.divineCalls)
	}
}

func TestParseTolerantSnakeCase(t *testing.T) {
	raw := "<think>plan" + "\n" + `{"strategy":"放寬","mods":[{"index":"0","min":"80"}],"include_base_type":"false","use_category":"true","corrupted":false,"min_total_dps":""}`
	act, ok := parseAgentAction(raw)
	if !ok || act.Action != "search_market" {
		t.Fatalf("expected search_market, got ok=%v act=%+v", ok, act)
	}
	if !act.UseCategory || act.IncludeBaseType || act.Corrupted != "false" {
		t.Fatalf("flags: %+v", act)
	}
	if len(act.Mods) != 1 || act.Mods[0].Index != 0 || act.Mods[0].Min == nil || *act.Mods[0].Min != 80 {
		t.Fatalf("mods: %+v", act.Mods)
	}
}

func TestInitialCompGuaranteedVerdict(t *testing.T) {
	RoundDelay = 0
	srv := llmServer(t, []string{"這不是 JSON，模型沒有給出結構化結果"})
	defer srv.Close()
	req := sampleReq()
	req.Listings = []ListingPayload{{Price: "4 神聖石", Amount: 4, Currency: "divine"}}
	adv, err := NewClient().EvaluateAgent(context.Background(), Settings{Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}, req, &mockMarket{itemTotal: 0})
	if err != nil {
		t.Fatal(err)
	}
	if adv.Recommended == "" || adv.Recommended == "—" || adv.QuickSell == "—" || adv.HighBall == "—" {
		t.Fatalf("expected grounded prices, got %+v", adv)
	}
	if !strings.Contains(adv.Recommended, "神聖石") {
		t.Fatalf("recommended = %q", adv.Recommended)
	}
	if adv.NoComps {
		t.Fatalf("should not be noComps: %+v", adv)
	}
}

type tierMarket struct {
	mockMarket
	statuses []string
}

func (m *tierMarket) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	if strings.Contains(string(body), "Divine Orb") {
		return m.mockMarket.TradeDo(ctx, method, path, body)
	}
	if method == "POST" && strings.Contains(path, "/search/") {
		status := "securable"
		if strings.Contains(string(body), "\"online\"") {
			status = "online"
		}
		m.statuses = append(m.statuses, status)
		if status == "online" {
			m.itemTotal = 6
		} else {
			m.itemTotal = 0
		}
	}
	return m.mockMarket.TradeDo(ctx, method, path, body)
}

func TestProgressiveRelaxationFindsOnlineComps(t *testing.T) {
	RoundDelay = 0
	srv := llmServer(t, []string{
		"not json",
		`{"action":"final_verdict","quickSell":"8 崇高石","recommended":"11 崇高石","highBall":"14 崇高石","confidence":"中","summary":"根據放寬後的真實掛單。"}`,
	})
	defer srv.Close()
	market := &tierMarket{}
	adv, err := NewClient().EvaluateAgent(context.Background(), Settings{Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}, sampleReq(), market)
	if err != nil {
		t.Fatal(err)
	}
	if adv.NoComps || len(adv.Steps) < 2 {
		t.Fatalf("expected relaxation to reach online comps, steps=%+v statuses=%v", adv.Steps, market.statuses)
	}
	foundOnline := false
	for _, st := range adv.Steps {
		if st.Total > 0 {
			foundOnline = true
		}
	}
	if !foundOnline {
		t.Fatalf("no comps found: %+v statuses=%v", adv.Steps, market.statuses)
	}
	if len(adv.SelectedMods) == 0 {
		t.Fatalf("selectedMods should be populated from best comp search: %+v", adv)
	}
}

func TestSelectModsHappyPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "deepseek-chat",
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": "<think>pick</think>\n" + `{"selected_mods":[{"index":"0","min":"1"},{"index":1,"min":"80"},{"index":2,"min":10}],"reason":"鎖定技能等級與物理傷害"}`,
				},
			}},
		})
	}))
	defer srv.Close()
	skill := 5.0
	phys := 120.0
	runeVal := 15.0
	req := SelectModsRequest{Item: ItemPayload{Mods: []ModPayload{
		{Index: 0, StatID: "explicit.stat_skill", Text: "+5 全部法術技能等級", Exact: true, Value: &skill},
		{Index: 1, StatID: "explicit.stat_phys", Text: "增加 120% 物理傷害", Value: &phys},
		{Index: 2, StatID: "rune.stat_cold", Text: "+15% 冰冷抗性", Group: "符文", Value: &runeVal},
	}}}
	res, err := NewClient().SelectMods(context.Background(), Settings{Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "deepseek-chat"}, req)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || len(res.SelectedMods) != 2 {
		t.Fatalf("unexpected result %+v", res)
	}
	if res.SelectedMods[0].Index != 0 || res.SelectedMods[0].Min == nil || *res.SelectedMods[0].Min != 5 {
		t.Fatalf("skill min not exact: %+v", res.SelectedMods[0])
	}
	for _, m := range res.SelectedMods {
		if m.Index == 2 {
			t.Fatal("rune mod should be excluded")
		}
	}
}

func TestChatTurnTimeoutIsLongerThanRequestTimeout(t *testing.T) {
	if RequestTimeout != 35*time.Second {
		t.Fatalf("RequestTimeout=%s want 35s for non-ReAct calls", RequestTimeout)
	}
	if ChatTurnTimeout < 2*time.Minute {
		t.Fatalf("ChatTurnTimeout=%s is too short for a 96k-token ReAct Generate", ChatTurnTimeout)
	}
	if ChatTurnTimeout <= RequestTimeout {
		t.Fatalf("ChatTurnTimeout=%s must exceed RequestTimeout=%s", ChatTurnTimeout, RequestTimeout)
	}
}

func TestSelectModsTimeoutGraceful(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	res, err := NewClient().SelectMods(ctx, Settings{Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}, SelectModsRequest{})
	if err != nil {
		t.Fatalf("caller should get graceful result, err=%v", err)
	}
	if res == nil || res.OK {
		t.Fatalf("expected ok=false, got %+v", res)
	}
}

func TestEnsurePriceUnitAndFixerWarning(t *testing.T) {
	if got := ensurePriceUnit("8", "崇高石"); got != "8 崇高石" {
		t.Fatalf("bare 8 = %q", got)
	}
	if got := ensurePriceUnit("3", "崇高石"); got != "3 崇高石" {
		t.Fatalf("bare 3 = %q", got)
	}
	if got := ensurePriceUnit("15", "崇高石"); got != "15 崇高石" {
		t.Fatalf("bare 15 = %q", got)
	}
	if got := ensurePriceUnit("8-10", "崇高石"); got != "8-10 崇高石" {
		t.Fatalf("range = %q", got)
	}
	if got := ensurePriceUnit("8 崇高石", "崇高石"); got != "8 崇高石" {
		t.Fatalf("already united = %q", got)
	}
	if got := normalizePriceFixerWarning("true"); got != "底部掛單疑有壓價釣魚，建議參考中位數附近掛價" {
		t.Fatalf("true warning = %q", got)
	}
	if got := normalizePriceFixerWarning("false"); got != "" {
		t.Fatalf("false warning = %q", got)
	}

	adv := &Advice{QuickSell: "3", Recommended: "8", HighBall: "15", PriceFixerWarning: "true"}
	steps := []SearchStep{{Round: 4, Total: 9, Currency: "exalted"}}
	normalizeVerdictPrices(adv, EvaluateRequest{}, steps)
	if adv.QuickSell != "3 崇高石" || adv.Recommended != "8 崇高石" || adv.HighBall != "15 崇高石" {
		t.Fatalf("normalized prices = %+v", adv)
	}
	if adv.PriceFixerWarning != "底部掛單疑有壓價釣魚，建議參考中位數附近掛價" {
		t.Fatalf("warning = %q", adv.PriceFixerWarning)
	}
	adv2 := &Advice{QuickSell: "3", Recommended: "8", HighBall: "15", PriceFixerWarning: "false"}
	normalizeVerdictPrices(adv2, EvaluateRequest{}, steps)
	if adv2.PriceFixerWarning != "" {
		t.Fatalf("false warning kept: %q", adv2.PriceFixerWarning)
	}
}

func TestVendorTrashVerdict(t *testing.T) {
	RoundDelay = 0
	srv := llmServer(t, []string{
		`{"action":"final_verdict","vendorTrash":true,"quickSell":"1","recommended":"1","highBall":"2","confidence":"中","summary":"缺乏高價核心詞綴且市集同類底價僅 1 崇高石，直接賣商店／分解更省時間"}`,
	})
	defer srv.Close()
	req := sampleReq()
	req.Listings = []ListingPayload{{Price: "1 崇高石", Amount: 1, Currency: "exalted"}}
	req.Stats = StatsPayload{Total: 8, Groups: []CurrencyGroupStats{{Currency: "exalted", Name: "崇高石", Count: 8, Lowest: 1, Median: 1}}}
	adv, err := NewClient().EvaluateAgent(context.Background(), Settings{Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}, req, &mockMarket{itemTotal: 8})
	if err != nil {
		t.Fatal(err)
	}
	if !adv.VendorTrash {
		t.Fatalf("expected vendorTrash, got %+v", adv)
	}
	if adv.QuickSell != "丟商店／分解" || adv.Recommended != "不建議掛市集" || adv.HighBall != "1 崇高石（清倉）" {
		t.Fatalf("vendor prices = %q / %q / %q", adv.QuickSell, adv.Recommended, adv.HighBall)
	}
}

func TestSelectModsVendorTrash(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "m",
			"choices": []map[string]any{{
				"message": map[string]any{"content": `{"selectedMods":[{"index":0,"min":1}],"reason":"沒有值錢詞綴","vendorTrash":true}`},
			}},
		})
	}))
	defer srv.Close()
	v := 8.0
	res, err := NewClient().SelectMods(context.Background(), Settings{Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}, SelectModsRequest{Item: ItemPayload{Mods: []ModPayload{
		{Index: 0, StatID: "explicit.stat_int", Text: "+8 智慧", Value: &v},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || !res.VendorTrash {
		t.Fatalf("expected vendorTrash select result, got %+v", res)
	}
}

func TestBuildEndpointAllowsPrivateAndTailscaleHTTP(t *testing.T) {
	allowed := []string{
		"http://localhost:8080/v1",
		"http://127.0.0.1:8080/v1",
		"http://100.80.0.8:8080/v1",
		"http://10.0.0.5:8080/v1",
		"http://192.168.1.10:8080/v1",
		"http://172.16.0.2:8080/v1",
		"http://home-ai.ts.net/v1",
		"http://box.local/v1",
		"http://nas.lan/v1",
		"http://ai.internal/v1",
		"http://[fd12:3456::1]:8080/v1",
		"http://[fe80::1]:8080/v1",
	}
	for _, u := range allowed {
		if _, err := buildEndpoint(u); err != nil {
			t.Fatalf("private/intranet http %s must be allowed, got %v", u, err)
		}
	}
	if _, err := buildEndpoint("http://api.openai.com/v1"); err == nil {
		t.Fatal("public internet http:// must be rejected")
	} else if !strings.Contains(err.Error(), "https://") {
		t.Fatalf("public http:// error must mention https://, got %v", err)
	}
}

func TestTailscaleHTTPDoesNotRequireAPIKey(t *testing.T) {
	err := validateSettings(Settings{
		Provider: "openai",
		BaseURL:  "http://100.80.0.8:8080/v1",
		Model:    "qwen4-35b-a3b-iq4r",
	})
	if err != nil {
		t.Fatalf("intranet Tailscale HTTP must not require an API key, got %v", err)
	}
	if !isLocalEndpoint("openai", "http://100.80.0.8:8080/v1") {
		t.Fatal("100.80.0.8 must count as a local/private endpoint")
	}
}

func TestFromConfigMapsReasoningEffort(t *testing.T) {
	s := FromConfig(config.Config{AIReasoningEffort: " HIGH "})
	if s.ReasoningEffort != "high" {
		t.Fatalf("FromConfig ReasoningEffort=%q want high", s.ReasoningEffort)
	}
	empty := FromConfig(config.Config{})
	if empty.ReasoningEffort != "" {
		t.Fatalf("empty config must omit ReasoningEffort, got %q", empty.ReasoningEffort)
	}
}
