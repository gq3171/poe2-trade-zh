package experience

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/trade"
)

type scriptedTrade struct {
	n     atomic.Int32
	on    func(n int, method, path string, body []byte) (int, []byte, error)
	calls atomic.Int32
}

func (s *scriptedTrade) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	s.calls.Add(1)
	n := int(s.n.Add(1))
	if s.on != nil {
		return s.on(n, method, path, body)
	}
	return 200, []byte(`{"id":"q","total":0,"result":[]}`), nil
}

func sampleFetchBody(base string, startAmount float64, currency string, n int) []byte {
	results := make([]map[string]any, 0, n)
	for i := 0; i < n; i++ {
		acc := fmt.Sprintf("seller-%d", i)
		mods := []any{"+150 to maximum Life", "+37% to Fire Resistance", "+2 to Level of all Melee Skills"}
		if startAmount < 30 {
			mods = []any{"+40 to maximum Life"}
		}
		results = append(results, map[string]any{
			"listing": map[string]any{
				"indexed": "2026-12-28T00:00:00Z",
				"price":   map[string]any{"amount": startAmount + float64(i), "currency": currency},
				"account": map[string]any{"name": acc, "lastCharacterName": acc},
			},
			"item": map[string]any{
				"baseType":     base,
				"typeLine":     base,
				"rarity":       "Rare",
				"ilvl":         81,
				"explicitMods": mods,
			},
		})
	}
	b, _ := json.Marshal(map[string]any{"result": results})
	return b
}

func TestIndependentSeedsUseOfficialEnglishBases(t *testing.T) {
	for _, s := range independentSeeds {
		low := strings.ToLower(s.BaseType)
		if strings.Contains(low, "vaal gauntlets") {
			t.Fatalf("seed uses unofficial English base %q; dictionary maps 瓦爾裹手 to Vaal Wraps", s.BaseType)
		}
		if strings.Contains(low, "slink greaves") {
			t.Fatalf("seed %q is not in the official base dictionary", s.BaseType)
		}
	}
}

func TestSampleMarketAndLearnIsIndependentAndBounded(t *testing.T) {
	if Trade2LearnMaxRequests != 4 {
		t.Fatalf("Trade2LearnMaxRequests = %d, want 4 dedicated calls per cycle", Trade2LearnMaxRequests)
	}
	if LearnScanInterval < 5*time.Minute {
		t.Fatalf("LearnScanInterval too aggressive: %s", LearnScanInterval)
	}
	st := NewStore(t.TempDir())
	search := &scriptedTrade{on: func(n int, method, path string, body []byte) (int, []byte, error) {
		if strings.Contains(path, "/search/") {
			ids := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}
			b, _ := json.Marshal(map[string]any{"id": "q", "total": 10, "result": ids})
			return 200, b, nil
		}
		if n <= 2 {
			return 200, sampleFetchBody("Vaal Wraps", 6, "divine", 10), nil
		}
		return 200, sampleFetchBody("Vaal Wraps", 12, "exalted", 10), nil
	}}
	res, err := SampleMarketAndLearn(context.Background(), st, search, "Conquerors of Wraeclast", ai.CurrencyRates{
		DivineToExalted: 100, DivineToChaos: 50, ChaosToExalted: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Requests > Trade2LearnMaxRequests {
		t.Fatalf("requests = %d, cap %d", res.Requests, Trade2LearnMaxRequests)
	}
	if res.Requests < 2 {
		t.Fatalf("independent learn must call Trade2, got %d", res.Requests)
	}
	if search.calls.Load() == 0 {
		t.Fatal("independent learn made no Trade2 calls")
	}
	exp, err := st.Load("Conquerors of Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	if exp.LastIndependentScan.IsZero() {
		t.Fatal("expected LastIndependentScan to be recorded")
	}
	if !st.IndependentScanDue("Conquerors of Wraeclast") {
		// just scanned
	} else {
		t.Fatal("scan due immediately after a completed cycle")
	}
}

func TestSampleMarketAndLearnStopsOn429(t *testing.T) {
	st := NewStore(t.TempDir())
	search := &scriptedTrade{on: func(n int, method, path string, body []byte) (int, []byte, error) {
		return 429, []byte(`{"error":{"message":"Try again"}}`), nil
	}}
	res, err := SampleMarketAndLearn(context.Background(), st, search, "Conquerors of Wraeclast", ai.CurrencyRates{})
	if !errors.Is(err, ai.ErrTrade2RateLimited) {
		t.Fatalf("err = %v, want ErrTrade2RateLimited", err)
	}
	if res.Requests != 1 {
		t.Fatalf("must stop on first 429, requests=%d", res.Requests)
	}
	if search.calls.Load() != 1 {
		t.Fatalf("continued after 429: %d calls", search.calls.Load())
	}
}

func TestSampleMarketAndLearnQueriesExactBaseAndIlvl(t *testing.T) {
	st := NewStore(t.TempDir())
	if err := st.Save(&LeagueExperience{
		League:     "Conquerors of Wraeclast",
		LearnQueue: []string{"base:瓦爾裹手|ilvl:81"},
	}); err != nil {
		t.Fatal(err)
	}
	var searchBody []byte
	search := &scriptedTrade{on: func(n int, method, path string, body []byte) (int, []byte, error) {
		if strings.Contains(path, "/search/") {
			searchBody = append([]byte(nil), body...)
			ids := []string{"a", "b", "c"}
			b, _ := json.Marshal(map[string]any{"id": "q", "total": 3, "result": ids})
			return 200, b, nil
		}
		return 200, sampleFetchBody("Vaal Wraps", 6, "divine", 3), nil
	}}
	res, err := SampleMarketAndLearn(context.Background(), st, search, "Conquerors of Wraeclast", ai.CurrencyRates{
		DivineToExalted: 100, DivineToChaos: 50, ChaosToExalted: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Target.BaseType != "Vaal Wraps" || res.Target.Ilvl != 81 {
		t.Fatalf("target = %+v, want Vaal Wraps ilvl 81", res.Target)
	}
	var payload map[string]any
	if err := json.Unmarshal(searchBody, &payload); err != nil {
		t.Fatal(err)
	}
	q := payload["query"].(map[string]any)
	if q["type"] != "Vaal Wraps" {
		t.Fatalf("Trade2 type = %#v, want ASCII Vaal Wraps", q["type"])
	}
	ilvl := q["filters"].(map[string]any)["type_filters"].(map[string]any)["filters"].(map[string]any)["ilvl"].(map[string]any)
	if ilvl["min"] != float64(81) || ilvl["max"] != float64(81) {
		t.Fatalf("Trade2 ilvl = %#v, want exact 81", ilvl)
	}
}

func TestSampleMarketAndLearnYieldsToForeground(t *testing.T) {
	st := NewStore(t.TempDir())
	search := &scriptedTrade{on: func(n int, method, path string, body []byte) (int, []byte, error) {
		return 0, nil, trade.ErrBackgroundYielded
	}}
	res, err := SampleMarketAndLearn(context.Background(), st, search, "Conquerors of Wraeclast", ai.CurrencyRates{})
	if !errors.Is(err, trade.ErrBackgroundYielded) {
		t.Fatalf("err = %v", err)
	}
	if !res.Yielded {
		t.Fatal("expected yielded flag")
	}
}
