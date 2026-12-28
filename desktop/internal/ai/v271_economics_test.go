package ai

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"poe2-price-checker/internal/version"
)

func TestLiquidityClassification(t *testing.T) {
	cases := []struct {
		name                     string
		count, sample, fresh, st int
		want                     string
	}{
		{"high", 14, 10, 5, 1, LiquidityHigh},
		{"high-by-ratio", 12, 10, 4, 3, LiquidityHigh},
		{"medium", 8, 8, 2, 2, LiquidityMedium},
		{"low-few", 4, 4, 2, 0, LiquidityLow},
		{"low-stale", 9, 9, 1, 5, LiquidityLow},
		{"illiquid-stale", 9, 9, 0, 6, LiquidityIlliquid},
		{"illiquid-one", 1, 1, 1, 0, LiquidityIlliquid},
		{"illiquid-zero", 0, 0, 0, 0, LiquidityIlliquid},
	}
	for _, c := range cases {
		got, fr, sr := ClassifyLiquidity(c.count, c.sample, c.fresh, c.st)
		if got != c.want {
			t.Errorf("%s: got %s want %s (fresh %.2f stale %.2f)", c.name, got, c.want, fr, sr)
		}
	}
	_, fr, sr := ClassifyLiquidity(10, 10, 4, 2)
	if fr != 0.4 || sr != 0.2 {
		t.Fatalf("unexpected ratios %.2f %.2f", fr, sr)
	}
	line := liquidityLine(LiquidityIlliquid, 0, 0.75)
	if !strings.Contains(line, "流動性評估：有價無市") || !strings.Contains(line, "≥7 天舊單佔比 75%") {
		t.Fatalf("unexpected liquidity line %q", line)
	}
}

func TestSummarizeFetchedLiquidity(t *testing.T) {
	now := time.Now()
	rows := []fetchedListing{}
	for i := 0; i < 10; i++ {
		rows = append(rows, fetchedListing{Amount: float64(10 + i), Currency: "exalted", Indexed: now.Add(-2 * time.Hour).Format(time.RFC3339)})
	}
	d := summarizeFetchedWithRates(rows, CurrencyRates{})
	if d.LiquidityLevel != LiquidityHigh || d.FreshRatio24h != 1 {
		t.Fatalf("expected high liquidity, got %+v", d)
	}
	stale := []fetchedListing{}
	for i := 0; i < 6; i++ {
		stale = append(stale, fetchedListing{Amount: float64(10 + i), Currency: "exalted", Indexed: now.Add(-10 * 24 * time.Hour).Format(time.RFC3339)})
	}
	d2 := summarizeFetchedWithRates(stale, CurrencyRates{})
	if d2.LiquidityLevel != LiquidityIlliquid || d2.StaleRatio7d != 1 {
		t.Fatalf("expected illiquid, got %+v", d2)
	}
}

func TestEconomicsVerdictParsingAndFallback(t *testing.T) {
	raw := `{"action":"final_verdict","quickSell":"1.5 神聖石","recommended":"2 神聖石","highBall":"3 神聖石","confidence":"中","priceFixerWarning":"","summary":"ok","quick_sell_price":"1.6 神聖石","patientPrice":"2.4–2.8 神聖石","liquidity":"流動性高","sellStrategy":"過渡裝偏向快出價。"}`
	act, ok := parseAgentAction(raw)
	if !ok || act.Action != "final_verdict" {
		t.Fatalf("parse failed: %v %+v", ok, act)
	}
	if act.QuickSellPrice != "1.6 神聖石" || act.PatientPrice != "2.4–2.8 神聖石" || act.SellStrategy == "" {
		t.Fatalf("economics fields not parsed: %+v", act)
	}
	if normalizeLiquidity(act.Liquidity) != LiquidityHigh {
		t.Fatalf("liquidity not normalized: %q", act.Liquidity)
	}

	steps := []SearchStep{{
		Round: 1, Total: 12, Lowest: 1.2, P10: 1.4, P25: 1.8, Median: 2.4, P75: 3.0, Currency: "神聖石",
		FreshCount24h: 5, StaleCount7d: 1,
		Listings: make([]ListingPayload, 10),
	}}
	fb := formatStepFeedback(steps[0])
	steps[0].LiquidityLevel, steps[0].FreshRatio24h, steps[0].StaleRatio7d = ClassifyLiquidity(12, 10, 5, 1)
	fb = formatStepFeedback(steps[0])
	if !strings.Contains(fb, "流動性評估：高") || !strings.Contains(fb, "24h 新單佔比 50%") {
		t.Fatalf("feedback missing liquidity: %q", fb)
	}

	adv := &Advice{QuickSell: "1.5 神聖石", Recommended: "2.4 神聖石", HighBall: "3 神聖石"}
	applyEconomics(adv, EvaluateRequest{}, steps)
	if adv.Liquidity != LiquidityHigh {
		t.Fatalf("fallback liquidity = %q", adv.Liquidity)
	}
	if adv.QuickSellPrice != "1.4–1.6 神聖石" {
		t.Fatalf("fallback quickSellPrice = %q", adv.QuickSellPrice)
	}
	if adv.PatientPrice != "2.4–2.7 神聖石" {
		t.Fatalf("fallback patientPrice = %q", adv.PatientPrice)
	}
	if adv.SellStrategy == "" {
		t.Fatal("fallback sellStrategy empty")
	}

	kept := &Advice{QuickSellPrice: "1.6 神聖石", PatientPrice: "2.5 神聖石", Liquidity: "low", SellStrategy: "自訂策略"}
	applyEconomics(kept, EvaluateRequest{}, steps)
	if kept.QuickSellPrice != "1.6 神聖石" || kept.PatientPrice != "2.5 神聖石" || kept.Liquidity != LiquidityLow || kept.SellStrategy != "自訂策略" {
		t.Fatalf("AI economics fields overwritten: %+v", kept)
	}

	trash := &Advice{VendorTrash: true, QuickSellPrice: "1 崇高石", PatientPrice: "2 崇高石", Liquidity: "low", SellStrategy: "x"}
	applyVendorTrash(trash)
	applyEconomics(trash, EvaluateRequest{}, steps)
	if trash.QuickSellPrice != "" || trash.PatientPrice != "" || trash.SellStrategy != "" || trash.Liquidity != "" {
		t.Fatalf("vendor trash should clear economics: %+v", trash)
	}

	noStep := &Advice{QuickSell: "8 崇高石", Recommended: "10 崇高石"}
	applyEconomics(noStep, EvaluateRequest{}, nil)
	if noStep.QuickSellPrice != "8 崇高石" || noStep.PatientPrice != "10 崇高石" {
		t.Fatalf("no-step fallback should reuse tier prices: %+v", noStep)
	}
}

func TestVersionConsistency(t *testing.T) {
	if version.AppVersion != "3.1.16" {
		t.Fatalf("AppVersion = %q, want 3.1.16", version.AppVersion)
	}
	stale := regexp.MustCompile(`v?2\.(5\.[0-9]+|6\.[0-9]+|7\.0)`)
	for _, name := range []string{"index.html", "app.js"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if m := stale.FindAllString(string(b), -1); len(m) > 0 {
			t.Errorf("%s contains stale version strings: %v", name, m)
		}
		if !strings.Contains(string(b), "3.1.16") {
			t.Errorf("%s missing v3.1.16 fallback", name)
		}
	}
	srv, err := os.ReadFile(filepath.Join("..", "server", "server.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(srv), "version.AppVersion") < 2 {
		t.Error("server status/config should return version.AppVersion")
	}
}

func TestAppIconSized(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "overlay.css"))
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	i := strings.Index(css, ".app-icon")
	if i < 0 {
		t.Fatal("overlay.css missing .app-icon rule")
	}
	end := strings.Index(css[i:], "}")
	if end < 0 {
		t.Fatal("unterminated .app-icon rule")
	}
	rule := css[i : i+end]
	if !regexp.MustCompile(`width:\s*\d+px`).MatchString(rule) || !regexp.MustCompile(`height:\s*\d+px`).MatchString(rule) {
		t.Fatalf(".app-icon must set explicit width and height, got: %s", rule)
	}
}
