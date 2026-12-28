package experience

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"poe2-price-checker/internal/ai"
)

func TestStorePersistenceAndLeagueIsolation(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)

	if !st.NeedsMarketRefresh("Conquerors of Wraeclast", 48*time.Hour) {
		t.Fatal("expected empty store to need market refresh")
	}

	exp, lesson, err := st.AddManualLesson("Conquerors of Wraeclast", "本週雷霆大跳熱門，高暴擊戰杖溢價高", "自訂規則")
	if err != nil {
		t.Fatalf("AddManualLesson err: %v", err)
	}
	if lesson.ID == "" || len(exp.MarketLessons) != 1 {
		t.Fatalf("unexpected lesson state: %+v", exp)
	}

	// Reload from disk in a fresh Store instance
	st2 := NewStore(dir)
	loaded, err := st2.Load("Conquerors of Wraeclast")
	if err != nil || len(loaded.MarketLessons) != 1 || loaded.MarketLessons[0].Text != lesson.Text {
		t.Fatalf("reload failed: %v %+v", err, loaded)
	}

	// Another league must stay isolated
	other, err := st2.Load("Standard")
	if err != nil || len(other.MarketLessons) != 0 {
		t.Fatalf("expected Standard league to be empty, got %+v", other)
	}

	// Delete lesson
	afterDel, removed, err := st2.DeleteLesson("Conquerors of Wraeclast", lesson.ID)
	if err != nil || !removed || len(afterDel.MarketLessons) != 0 {
		t.Fatalf("DeleteLesson failed: err=%v removed=%v len=%d", err, removed, len(afterDel.MarketLessons))
	}

	// Clear league
	if err := st2.Clear("Conquerors of Wraeclast"); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
}

func TestCurrencyTrendAndFeedbackRetrieval(t *testing.T) {
	st := NewStore(t.TempDir())
	league := "Conquerors of Wraeclast"

	t1 := time.Now().Add(-48 * time.Hour)
	t2 := time.Now()
	_, _ = st.AppendCurrencyPoint(league, CurrencyPoint{At: t1, DivineToExalted: 100, DivineToChaos: 50, ChaosToExalted: 2})
	_, _ = st.AppendCurrencyPoint(league, CurrencyPoint{At: t2, DivineToExalted: 120, DivineToChaos: 55, ChaosToExalted: 2.18})

	_, _ = st.AddFeedback(league, FeedbackEntry{
		ItemClass:   "靴子",
		BaseType:    "精細脛甲",
		Ilvl:        82,
		AIMin:       "2 神聖石",
		AIMax:       "3 神聖石",
		Verdict:     "too_low",
		ActualPrice: "4.5 神聖石",
		KeyMods:     []string{"增加 35% 移動速度", "+110 最大生命"},
	})
	_, _ = st.AddFeedback(league, FeedbackEntry{
		ItemClass:   "靴子",
		BaseType:    "重裝脛甲",
		Ilvl:        80,
		AIMin:       "30 崇高石",
		AIMax:       "50 崇高石",
		Verdict:     "accurate",
		ActualPrice: "40 崇高石",
	})
	_, _, _ = st.AddManualLesson(league, "鞋子 35% 移速必看物等 82", "靴子")

	exp, _ := st.Load(league)
	trend := CurrencyTrendText(exp)
	if !strings.Contains(trend, "100") || !strings.Contains(trend, "120") || !strings.Contains(trend, "+20.0%") {
		t.Fatalf("unexpected currency trend: %q", trend)
	}

	ctxText := st.BuildPromptContext(league, ai.ItemPayload{ItemClass: "靴子", BaseType: "精細脛甲"})
	if !strings.Contains(ctxText, "一律以即時掛單為準") {
		t.Fatalf("missing live-verification disclaimer: %q", ctxText)
	}
	if !strings.Contains(ctxText, "鞋子 35% 移速必看物等 82") {
		t.Fatalf("missing manual lesson in prompt context: %q", ctxText)
	}
	if !strings.Contains(ctxText, "4.5 神聖石") {
		t.Fatalf("missing matching feedback case in prompt context: %q", ctxText)
	}
	if len([]rune(ctxText)) > MaxPromptRunes {
		t.Fatalf("prompt context exceeded budget: %d > %d", len([]rune(ctxText)), MaxPromptRunes)
	}
}

type mockMarket struct{}

func (m *mockMarket) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	if method == "POST" && strings.Contains(path, "/api/trade2/search/") {
		return 200, []byte(`{"id":"q1","total":2,"result":["a1","a2"]}`), nil
	}
	if method == "GET" && strings.Contains(path, "/api/trade2/fetch/") {
		return 200, []byte(`{"result":[
			{"listing":{"price":{"amount":110,"currency":"exalted"}},"item":{"baseType":"Gothic Quarterstaff","ilvl":82,"explicitMods":["+4 攻擊技能等級","增加 60% 暴擊率"]}},
			{"listing":{"price":{"amount":115,"currency":"exalted"}},"item":{"baseType":"Slink Greaves","ilvl":82,"explicitMods":["增加 35% 移動速度","+112 最大生命"]}}
		]}`), nil
	}
	return 200, []byte(`{}`), nil
}

func TestRefreshMarketAndDistillFeedbackWithMockLLM(t *testing.T) {
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		msgs := req["messages"].([]any)
		sys := msgs[0].(map[string]any)["content"].(string)
		reply := ""
		if strings.Contains(sys, "市場分析師") {
			reply = `[{"category":"武器","text":"[12/26] 高物等戰杖搭配+4技能與暴擊率持續溢價。"},{"category":"靴子","text":"[12/26] 35%移速配高生命為高價靴子標配。"}]`
		} else {
			reply = `[{"category":"賣貨校準","text":"高物等35%移速靴實際成交普遍高於估價20%，可調高建議掛價。"}]`
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "mock-llm",
			"choices": []map[string]any{
				{"message": map[string]any{"content": reply}},
			},
		})
	}))
	defer llmSrv.Close()

	st := NewStore(t.TempDir())
	league := "Conquerors of Wraeclast"
	_, _, _ = st.AddManualLesson(league, "手動規則必須保留", "自訂")

	cli := ai.NewClient()
	settings := ai.Settings{Provider: "custom", BaseURL: llmSrv.URL, APIKey: "k", Model: "mock-llm"}

	exp, err := RefreshMarket(context.Background(), st, cli, settings, true, &mockMarket{}, league)
	if err != nil {
		t.Fatalf("RefreshMarket failed: %v", err)
	}
	if exp.LastMarketRefresh.IsZero() {
		t.Fatal("expected LastMarketRefresh to be set")
	}
	if st.NeedsMarketRefresh(league, 48*time.Hour) {
		t.Fatal("expected NeedsMarketRefresh to be false immediately after refresh")
	}

	hasManual, hasMarket := false, false
	for _, l := range exp.MarketLessons {
		if l.Source == SourceManual && l.Text == "手動規則必須保留" {
			hasManual = true
		}
		if l.Source == SourceMarketSnapshot && strings.Contains(l.Text, "戰杖") {
			hasMarket = true
		}
	}
	if !hasManual || !hasMarket {
		t.Fatalf("expected both manual and market lessons, got %+v", exp.MarketLessons)
	}

	// Add feedback & distill
	_, _ = st.AddFeedback(league, FeedbackEntry{ItemClass: "靴子", BaseType: "精細脛甲", Verdict: "too_low", ActualPrice: "5 神聖石"})
	exp2, err := DistillFeedback(context.Background(), st, cli, settings, true, league)
	if err != nil {
		t.Fatalf("DistillFeedback failed: %v", err)
	}
	if exp2.PendingFeedbackCount != 0 || exp2.LastDistilledAt.IsZero() {
		t.Fatalf("expected pending count reset and LastDistilledAt set, got %+v", exp2)
	}
	hasFB := false
	for _, l := range exp2.MarketLessons {
		if l.Source == SourceUserFeedback && strings.Contains(l.Text, "35%移速靴") {
			hasFB = true
		}
	}
	if !hasFB {
		t.Fatalf("expected distilled user_feedback lesson, got %+v", exp2.MarketLessons)
	}
}
