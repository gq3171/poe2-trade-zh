package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"poe2-price-checker/internal/meta"
)

type v280MockSearcher struct {
	searchCalls atomic.Int32
	metaCalls   atomic.Int32
	return429   bool
}

func (m *v280MockSearcher) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	if strings.Contains(path, "/api/trade2/search/") {
		m.searchCalls.Add(1)
		if m.return429 {
			return http.StatusTooManyRequests, []byte(`{"error":{"message":"Rate limit exceeded"}}`), nil
		}
		return http.StatusOK, []byte(`{"id":"q1","total":15,"result":["id1","id2"]}`), nil
	}
	if strings.Contains(path, "/api/trade2/fetch/") {
		return http.StatusOK, []byte(`{"result":[
			{"listing":{"indexed":"2026-12-26T08:00:00Z","price":{"amount":5,"currency":"divine"},"account":{"name":"a1"}},"item":{"name":"Rathpith Globe","typeLine":"Sacred Focus"}},
			{"listing":{"indexed":"2026-12-26T07:00:00Z","price":{"amount":6,"currency":"divine"},"account":{"name":"a2"}},"item":{"name":"Rathpith Globe","typeLine":"Sacred Focus"}}
		]}`), nil
	}
	return http.StatusOK, []byte(`{}`), nil
}

func (m *v280MockSearcher) ResearchMetaSpike(ctx context.Context, req meta.Request) (*meta.Result, error) {
	m.metaCalls.Add(1)
	return &meta.Result{
		Item:      req.ItemNameEN,
		IsSpiking: true,
		Price: &meta.PriceTrend{
			Source:      "poe2scout",
			Unit:        "exalted",
			Before:      25,
			After:       392,
			Change7dPct: 1468,
			JumpRatio:   8.5,
			SpikeStart:  "2026-12-25",
			IsSpiking:   true,
		},
		Evidence: []meta.Evidence{
			{Source: "bilibili", Title: "流放之路2 1.0 献祭之心 血法召唤T0攻略", URL: "https://www.bilibili.com/video/BV1xx411c7mD", Date: "2026-12-25"},
		},
	}, nil
}

func TestAgentResearchMetaSpikeToolAndVerdict(t *testing.T) {
	var turn atomic.Int32
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := turn.Add(1)
		var content string
		if n == 1 {
			content = `{"action":"research_meta_spike","item_name_en":"Rathpith Globe","item_name_cn":"献祭之心","item_name_tw":"獻祭之心","reason":"24h新單價飆漲至5神聖石"}`
		} else {
			content = `{"action":"final_verdict","quickSell":"4.5 神聖石","recommended":"5 神聖石","highBall":"6 神聖石","quickSellPrice":"4.5 神聖石","patientPrice":"5.5 神聖石","liquidity":"high","sellStrategy":"主播剛帶火，建議趁熱快出","confidence":"高","summary":"受新血法召喚流派帶動，7日暴漲。","metaSpike":{"isSpiking":true,"change7dPct":1468,"cause":"B站與海外血法生命堆疊流派剛發影片帶火","timingAdvice":"趁熱快出","sources":[{"title":"流放之路2 1.0 献祭之心 血法召唤T0攻略","url":"https://www.bilibili.com/video/BV1xx411c7mD","source":"bilibili"}]}}`
		}
		resp := map[string]any{
			"model": "mock-llm",
			"choices": []map[string]any{
				{"message": map[string]any{"content": content}},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer llm.Close()

	oldDelay := RoundDelay
	RoundDelay = 0
	defer func() { RoundDelay = oldDelay }()

	searcher := &v280MockSearcher{}
	cli := NewClient()
	adv, err := cli.EvaluateAgent(context.Background(), Settings{
		Provider: "openai",
		BaseURL:  llm.URL,
		APIKey:   "test-key",
		Model:    "mock-llm",
	}, EvaluateRequest{
		League: "Conquerors of Wraeclast",
		Item: ItemPayload{
			Name:       "獻祭之心",
			EnName:     "Rathpith Globe",
			BaseType:   "神聖法器",
			EnBaseType: "Sacred Focus",
			Rarity:     "Unique",
		},
		Stats: StatsPayload{Total: 20, FreshCount24h: 14, StaleCount7d: 1},
		Listings: []ListingPayload{
			{Price: "4.8 神聖石", Amount: 4.8, Currency: "divine", Age: "2 小時前"},
			{Price: "5 神聖石", Amount: 5, Currency: "divine", Age: "3 小時前"},
			{Price: "5.2 神聖石", Amount: 5.2, Currency: "divine", Age: "5 小時前"},
		},
	}, searcher)
	if err != nil {
		t.Fatalf("EvaluateAgent error: %v", err)
	}
	if searcher.metaCalls.Load() != 1 {
		t.Fatalf("expected 1 research_meta_spike call, got %d", searcher.metaCalls.Load())
	}
	if adv.MetaSpike == nil || !adv.MetaSpike.IsSpiking {
		t.Fatalf("expected adv.MetaSpike.IsSpiking=true, got %+v", adv.MetaSpike)
	}
	if adv.MetaSpike.TimingAdvice != "趁熱快出" {
		t.Errorf("expected timingAdvice 趁熱快出, got %q", adv.MetaSpike.TimingAdvice)
	}
	if len(adv.MetaSpike.Sources) != 1 {
		t.Errorf("expected 1 source, got %d", len(adv.MetaSpike.Sources))
	}
}

func TestAgentDeduplicatesSearchAndStopsOn429(t *testing.T) {
	// Part A: duplicate search_market suppression
	var turn atomic.Int32
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := turn.Add(1)
		var content string
		switch n {
		case 1, 2:
			content = `{"action":"search_market","strategy":"exact_base","includeBaseType":true,"status":"securable","corrupted":"any","mods":[]}`
		default:
			content = `{"action":"final_verdict","quickSell":"5 神聖石","recommended":"5.5 神聖石","highBall":"6 神聖石","confidence":"高","summary":"OK"}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":   "mock-llm",
			"choices": []map[string]any{{"message": map[string]any{"content": content}}},
		})
	}))
	defer llm.Close()

	oldDelay := RoundDelay
	RoundDelay = 0
	defer func() { RoundDelay = oldDelay }()

	searcher := &v280MockSearcher{}
	cli := NewClient()
	_, err := cli.EvaluateAgent(context.Background(), Settings{
		Provider: "openai", BaseURL: llm.URL, APIKey: "k", Model: "m",
	}, EvaluateRequest{
		League: "Conquerors of Wraeclast",
		Item:   ItemPayload{Name: "惡行", EnName: "Malice", BaseType: "夜幕", EnBaseType: "Nightfall", Rarity: "Unique"},
		Stats:  StatsPayload{Total: 15},
		Listings: []ListingPayload{
			{Price: "5 神聖石", Amount: 5, Currency: "divine", Age: "1 小時前"},
			{Price: "5.5 神聖石", Amount: 5.5, Currency: "divine", Age: "2 小時前"},
			{Price: "6 神聖石", Amount: 6, Currency: "divine", Age: "3 小時前"},
		},
	}, searcher)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	// Note: FetchCurrencyRates may do 2 search calls; the duplicate agent search_market should only run ONCE, not twice.
	// Better: count SearchStep entries!
	if searcher.searchCalls.Load() > 3 {
		t.Fatalf("expected duplicate search_market to be suppressed, got %d Trade2 search calls", searcher.searchCalls.Load())
	}

	// Part B: stop further Trade2 searches immediately after HTTP 429
	var turn429 atomic.Int32
	llm429 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := turn429.Add(1)
		var content string
		switch n {
		case 1:
			content = `{"action":"search_market","strategy":"s1","includeBaseType":true,"status":"securable","corrupted":"any","mods":[]}`
		case 2:
			content = `{"action":"search_market","strategy":"s2","includeBaseType":false,"status":"online","corrupted":"any","mods":[]}`
		default:
			content = `{"action":"final_verdict","quickSell":"5 神聖石","recommended":"5.5 神聖石","highBall":"6 神聖石","confidence":"中","summary":"以初始掛單估價"}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":   "mock-llm",
			"choices": []map[string]any{{"message": map[string]any{"content": content}}},
		})
	}))
	defer llm429.Close()

	s429 := &v280MockSearcher{return429: true}
	adv429, err := cli.EvaluateAgent(context.Background(), Settings{
		Provider: "openai", BaseURL: llm429.URL, APIKey: "k", Model: "m",
	}, EvaluateRequest{
		League: "Conquerors of Wraeclast",
		Item:   ItemPayload{Name: "惡行", EnName: "Malice", BaseType: "夜幕", EnBaseType: "Nightfall", Rarity: "Unique"},
		Stats:  StatsPayload{Total: 100},
		Listings: []ListingPayload{
			{Price: "5 神聖石", Amount: 5, Currency: "divine", Age: "1 小時前"},
			{Price: "5.5 神聖石", Amount: 5.5, Currency: "divine", Age: "2 小時前"},
			{Price: "6 神聖石", Amount: 6, Currency: "divine", Age: "3 小時前"},
		},
	}, s429)
	if err != nil {
		t.Fatalf("unexpected err on 429 test: %v", err)
	}
	if len(adv429.Steps) != 1 {
		t.Fatalf("expected agent to stop after first 429 (1 step), got %d steps", len(adv429.Steps))
	}
}
