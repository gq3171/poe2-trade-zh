package ai

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"poe2-price-checker/internal/meta"
)

type stubTradeSearcher struct {
	fn func(ctx context.Context, method, path string, body []byte) (int, []byte, error)
}

func (s stubTradeSearcher) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	return s.fn(ctx, method, path, body)
}

func TestCompareTiersStopsImmediatelyOn429(t *testing.T) {
	var calls atomic.Int32
	searcher := stubTradeSearcher{
		fn: func(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
			calls.Add(1)
			return 429, []byte(`{"error":{"code":3,"message":"Rate limit exceeded"}}`), nil
		},
	}
	c := NewClient()
	req := EvaluateRequest{
		League: "Conquerors of Wraeclast",
		Item:   ItemPayload{Name: "Test", BaseType: "Tribal Mask", TradeCategory: "armour.helmet"},
	}
	step, _ := c.runCompareTiers(context.Background(), searcher, req.League, req, agentAction{Action: "compare_tiers", Category: "armour.helmet"}, 1)
	if calls.Load() != 1 {
		t.Fatalf("expected compare_tiers to stop after 1st HTTP 429, got %d TradeDo calls", calls.Load())
	}
	if !strings.Contains(step.Error, "429") {
		t.Fatalf("expected step.Error to contain 429, got %q", step.Error)
	}
}

func TestCompareTiersPropagates429WhenOnlyLowTierRateLimited(t *testing.T) {
	var calls atomic.Int32
	searcher := stubTradeSearcher{
		fn: func(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
			n := calls.Add(1)
			if strings.Contains(path, "/api/trade2/search/") {
				if n == 1 {
					return 200, []byte(`{"id":"q1","total":2,"result":["id1","id2"]}`), nil
				}
				return 429, []byte(`{}`), nil
			}
			// fetch for Tier A succeeds with 2 items
			return 200, []byte(`{"result":[{"id":"id1","listing":{"price":{"amount":2,"currency":"divine"}},"item":{"ilvl":82}},{"id":"id2","listing":{"price":{"amount":3,"currency":"divine"}},"item":{"ilvl":82}}]}`), nil
		},
	}
	c := NewClient()
	req := EvaluateRequest{
		League: "Conquerors of Wraeclast",
		Item:   ItemPayload{Name: "Test", BaseType: "Tribal Mask", TradeCategory: "armour.helmet"},
	}
	step, _ := c.runCompareTiers(context.Background(), searcher, req.League, req, agentAction{Action: "compare_tiers", Category: "armour.helmet"}, 1)
	if !strings.Contains(step.Error, "429") {
		t.Fatalf("expected 429 propagated to step.Error even when Tier A succeeded, got %q", step.Error)
	}
}

func TestRunMarketSearchPropagatesFetch429(t *testing.T) {
	searcher := stubTradeSearcher{
		fn: func(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
			if strings.Contains(path, "/api/trade2/search/") {
				return 200, []byte(`{"id":"q1","total":5,"result":["id1"]}`), nil
			}
			return 429, []byte(`{}`), nil
		},
	}
	c := NewClient()
	req := EvaluateRequest{
		League: "Conquerors of Wraeclast",
		Item:   ItemPayload{Name: "Test", BaseType: "Tribal Mask", TradeCategory: "armour.helmet"},
	}
	step := c.runMarketSearch(context.Background(), searcher, req.League, req, agentAction{Action: "search_market", UseCategory: true}, 1)
	if !strings.Contains(step.Error, "429") {
		t.Fatalf("expected fetch HTTP 429 propagated to step.Error, got %q", step.Error)
	}
}

func TestSanitizeMetaSpikeRejectsUntrustedAndNonHTTPSURLs(t *testing.T) {
	raw := &meta.Result{
		IsSpiking: true,
		Evidence: []meta.Evidence{
			{Source: "bilibili", Title: "B站實測", URL: "http://www.bilibili.com/video/BV1xx411c7mD"},
			{Source: "youtube", Title: "YT Guide", URL: "https://www.youtube.com/watch?v=abc123"},
		},
	}
	ms := &MetaSpikeInfo{
		IsSpiking: true,
		Cause:     "主播帶貨",
		Sources: []MetaSpikeSource{
			{Title: "XSS", URL: "javascript:alert(1)", Source: "evil"},
			{Title: "Hallucinated", URL: "https://attacker.example/phish", Source: "evil"},
			{Title: "Valid Bili", URL: "http://www.bilibili.com/video/BV1xx411c7mD", Source: "bilibili"},
		},
	}
	out := sanitizeMetaSpike(ms, raw)
	if out == nil || len(out.Sources) != 1 {
		t.Fatalf("expected exactly 1 verified source, got %+v", out)
	}
	if out.Sources[0].URL != "https://www.bilibili.com/video/BV1xx411c7mD" {
		t.Fatalf("expected upgraded https bilibili URL, got %q", out.Sources[0].URL)
	}

	// When raw is nil, model-fabricated URLs must all be stripped.
	outNoRaw := sanitizeMetaSpike(&MetaSpikeInfo{
		IsSpiking: true,
		Cause:     "猜測",
		Sources:   []MetaSpikeSource{{Title: "Fake", URL: "https://evil.example/x", Source: "web"}},
	}, nil)
	if outNoRaw == nil || len(outNoRaw.Sources) != 0 {
		t.Fatalf("expected 0 sources when raw tool output is nil, got %+v", outNoRaw)
	}
}

func TestSystemPromptSlimAndConsistent(t *testing.T) {
	p := agentSystemPrompt()
	if len(p) > 8192 {
		t.Fatalf("expected slimmed system prompt <= 8KB, got %d bytes", len(p))
	}
	if strings.Contains(p, "1 崇高石（清倉）") {
		t.Fatalf("system prompt still contains parenthesized price contradiction")
	}
	if !strings.Contains(p, "基底與物品等級是分組條件，不是價格原因") {
		t.Fatal("市集對照 prompt must not treat base/item level as the explained price reason")
	}
}
