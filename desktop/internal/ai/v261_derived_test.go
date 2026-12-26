package ai

import (
	"strings"
	"testing"
	"time"
)

func TestV261CrossCurrencyNormalizationAndPercentiles(t *testing.T) {
	now := time.Now().UTC()
	fresh := now.Add(-3 * time.Hour).Format(time.RFC3339)
	stale := now.Add(-9 * 24 * time.Hour).Format(time.RFC3339)
	mid := now.Add(-48 * time.Hour).Format(time.RFC3339)

	rates := CurrencyRates{DivineToExalted: 200, ChaosToExalted: 4}
	// Mixed currencies: 20 chaos (80 ex), 100 ex, 120 ex, 0.75 div (150 ex), 1 div (200 ex)
	// Sorted Exalted values: [80, 100, 120, 150, 200]
	rows := []fetchedListing{
		{Amount: 20, Currency: "chaos", Indexed: fresh},
		{Amount: 100, Currency: "exalted", Indexed: fresh},
		{Amount: 120, Currency: "exalted", Indexed: mid},
		{Amount: 0.75, Currency: "divine", Indexed: stale},
		{Amount: 1, Currency: "divine", Indexed: stale},
	}

	d := summarizeFetchedWithRates(rows, rates)
	if !d.Normalized || d.Count != 5 {
		t.Fatalf("expected all 5 mixed-currency listings included, got count=%d normalized=%v", d.Count, d.Normalized)
	}
	if d.Currency != "崇高石" {
		t.Fatalf("expected 崇高石 when median < 1 div, got %s", d.Currency)
	}
	if d.Lowest != 80 || d.P10 != 88 || d.P25 != 100 || d.Median != 120 || d.P75 != 150 {
		t.Fatalf("unexpected percentiles: %+v", d)
	}
	if d.StaleCount7d != 2 || d.FreshCount24h != 2 {
		t.Fatalf("unexpected stale/fresh counts: stale=%d fresh=%d", d.StaleCount7d, d.FreshCount24h)
	}

	// When median >= 1 Divine, display unit switches cleanly to 神聖石
	highRows := []fetchedListing{
		{Amount: 180, Currency: "exalted", Indexed: fresh},
		{Amount: 1, Currency: "divine", Indexed: fresh},
		{Amount: 1.5, Currency: "divine", Indexed: mid},
		{Amount: 400, Currency: "exalted", Indexed: stale},
	}
	dHigh := summarizeFetchedWithRates(highRows, rates)
	if dHigh.Currency != "神聖石" || dHigh.Count != 4 || dHigh.Lowest != 0.9 {
		t.Fatalf("expected 神聖石 display with 4 comps and floor 0.9, got %+v", dHigh)
	}
}

func TestV261DerivedMetricsInPromptsAndFeedback(t *testing.T) {
	q := 25
	pdps0 := 320.0
	es0 := 400.0
	rollPct := 88
	modRoll := 92
	delPct := 40

	req := EvaluateRequest{
		League: "Conquerors of Wraeclast",
		Item: ItemPayload{
			Name:                "均衡之符",
			BaseType:            "Stellar Amulet",
			Rarity:              "Unique",
			ItemClass:           "項鍊",
			Quality:             &q,
			CanFracture:         true,
			FracturableModCount: 4,
			UniqueRollPct:       &rollPct,
			WaystoneDeliriumPct: &delPct,
			WaystoneBrickMods:   []string{"-12% 玩家最大抗性", "怪物穿透 15% 元素抗性"},
			Metrics: ItemMetrics{
				OverQuality: true,
				PdpsAt0:     &pdps0,
				ESAt0:       &es0,
			},
			Mods: []ModPayload{
				{Index: 0, StatID: "explicit.stat_1", Text: "+100 全部能力值", RollPerfection: &modRoll, OverMaxRoll: true},
			},
		},
	}

	ctxPrompt := itemContextPrompt(req, "")
	for _, want := range []string{
		"超品質裝備（品質 >20%",
		"0% 品質基線物DPS約 320",
		"破裂潛力: 具備（4 條可破裂顯性詞綴",
		"傳奇 Roll 完美度: 88%",
		"換界石譫妄塗層: 40% 譫妄",
		"換界石高危毒詞（2 條",
		"roll=92%(超上限)",
	} {
		if !strings.Contains(ctxPrompt, want) {
			t.Errorf("itemContextPrompt missing %q", want)
		}
	}

	fb := formatStepFeedback(SearchStep{
		Round:         1,
		Strategy:      "跨通貨測試",
		Total:         8,
		Lowest:        80,
		P10:           88,
		P25:           100,
		Median:        120,
		P75:           150,
		TrimmedMean:   118,
		Currency:      "崇高石",
		StaleCount7d:  3,
		FreshCount24h: 2,
	})
	for _, want := range []string{"P10 88", "P25 100", "中位(P50) 120", "P75 150", "24h內 2 筆", "≥7天過期單 3 筆"} {
		if !strings.Contains(fb, want) {
			t.Errorf("formatStepFeedback missing %q in %q", want, fb)
		}
	}
}
