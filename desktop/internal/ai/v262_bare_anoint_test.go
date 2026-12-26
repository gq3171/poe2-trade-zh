package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestV262AnointRecipeLookup(t *testing.T) {
	if AnointRecipeCount() < 900 {
		t.Fatalf("expected verified recipe table, got %d", AnointRecipeCount())
	}
	tw := LookupAnoint("絕緣步伐")
	en := LookupAnoint("Insulated Treads")
	if !tw.OK || tw.Ambiguous || len(tw.Emotions) != 3 {
		t.Fatalf("tw lookup failed: %+v", tw)
	}
	if !en.OK || en.Ambiguous || strings.Join(en.EmotionIDs, ",") != strings.Join(tw.EmotionIDs, ",") {
		t.Fatalf("en lookup mismatch tw=%+v en=%+v", tw, en)
	}
	for _, id := range tw.EmotionIDs {
		if id != "diluted-liquid-ire" {
			t.Fatalf("絕緣步伐 should be 3x diluted-liquid-ire, got %v", tw.EmotionIDs)
		}
	}
	if !strings.Contains(tw.Emotions[0], "液態") {
		t.Fatalf("expected Traditional Chinese liquid emotion name, got %v", tw.Emotions)
	}
}

type anointMarket struct{}

func (m *anointMarket) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	if method == "POST" {
		s := string(body)
		switch {
		case strings.Contains(s, "Divine Orb") && strings.Contains(s, "exalted"):
			return 200, []byte(`{"id":"r1","result":["d1"]}`), nil
		case strings.Contains(s, "Divine Orb") && strings.Contains(s, "chaos"):
			return 200, []byte(`{"id":"r2","result":["d2"]}`), nil
		case strings.Contains(s, "Chaos Orb"):
			return 200, []byte(`{"id":"r3","result":["d3"]}`), nil
		case strings.Contains(s, "Diluted Liquid Ire"):
			return 200, []byte(`{"id":"e1","result":["i1"]}`), nil
		}
		return 200, []byte(`{"id":"x","result":[]}`), nil
	}
	switch {
	case strings.Contains(path, "d1"):
		return 200, []byte(`{"result":[{"listing":{"price":{"amount":200,"currency":"exalted"}}}]}`), nil
	case strings.Contains(path, "d2"):
		return 200, []byte(`{"result":[{"listing":{"price":{"amount":40,"currency":"chaos"}}}]}`), nil
	case strings.Contains(path, "d3"):
		return 200, []byte(`{"result":[{"listing":{"price":{"amount":5,"currency":"exalted"}}}]}`), nil
	case strings.Contains(path, "i1"):
		return 200, []byte(`{"result":[{"listing":{"price":{"amount":2,"currency":"exalted"}}}]}`), nil
	}
	return 404, nil, nil
}

func TestV262AnointCostConversion(t *testing.T) {
	info := NewClient().ResolveAnoint(context.Background(), &anointMarket{}, "AnointCostLeague", "絕緣步伐")
	if !info.OK || info.CostExalted == nil {
		t.Fatalf("expected cost, got %+v", info)
	}
	if *info.CostExalted != 6 {
		t.Fatalf("3 x 2 exalted = 6, got %v", *info.CostExalted)
	}
	if !strings.Contains(info.Summary, "塗油：絕緣步伐") || !strings.Contains(info.CostText, "崇高石") {
		t.Fatalf("summary %q cost %q", info.Summary, info.CostText)
	}
}

func TestV262BareAndAnointPrompts(t *testing.T) {
	pdps := 184.1
	es := 100.0
	req := EvaluateRequest{Item: ItemPayload{
		Name: "測試",
		AnointNotable: "絕緣步伐",
		Metrics: ItemMetrics{PdpsBare: &pdps, ESBare: &es},
	}}
	prompt := itemContextPrompt(req, "")
	sel := selectModsUserPrompt(SelectModsRequest{Item: req.Item})
	for _, want := range []string{"裸裝物理DPS（扣除已鑲嵌符文）：184.1", "裸裝能量護盾（扣除已鑲嵌符文）：100", "塗油：絕緣步伐", "稀釋的液態憤怒"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("agent prompt missing %q\n%s", want, prompt)
		}
		if !strings.Contains(sel, want) {
			t.Errorf("select prompt missing %q", want)
		}
	}
	_ = json.Marshal
}
