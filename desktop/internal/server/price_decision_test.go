package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/trade"
	"poe2-price-checker/internal/version"
)

func TestPriceDecideEndpointDoesNotNeedAI(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("POE2_CONFIG_DIR", tmp)

	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	body := map[string]any{
		"league": "Conquerors of Wraeclast",
		"item":   map[string]any{"name": "測試鎧", "rarity": "Rare", "itemClass": "身體護甲", "tradeCategory": "armour.chest", "quality": 20, "sockets": 2},
		"stats": map[string]any{
			"total":         8,
			"p10":           8,
			"p25":           10,
			"p75":           16,
			"freshCount24h": 4,
			"liquidity":     "high",
			"groups": []map[string]any{
				{"currency": "exalted", "name": "崇高石", "count": 8, "lowest": 7, "median": 12},
			},
		},
		"listings": []map[string]any{
			{"amount": 7, "currency": "exalted"},
			{"amount": 10, "currency": "exalted"},
			{"amount": 12, "currency": "exalted"},
			{"amount": 16, "currency": "exalted"},
		},
	}
	raw, _ := json.Marshal(body)
	resp, err := http.Post(srv.URL()+"/api/price/decide", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var out struct {
		OK       bool             `json:"ok"`
		Decision ai.PriceDecision `json:"decision"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || out.Decision.Action == "" {
		t.Fatalf("expected a rules decision, got %+v", out)
	}
	if out.Decision.Source != "rules" || out.Decision.SourceTW != "行情規則決策" {
		t.Fatalf("source = %s/%s", out.Decision.Source, out.Decision.SourceTW)
	}
	if out.Decision.Action == "no_quote" {
		t.Fatalf("should quote from samples: %+v", out.Decision)
	}
	if !strings.Contains(out.Decision.ListPrice, "崇高石") {
		t.Fatalf("list price = %q", out.Decision.ListPrice)
	}
}

func TestPriceCheckJSShowsOneDecision(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	for _, need := range []string{
		"renderPriceDecision",
		"id: 'price-decision'",
		"/api/price/decide",
		"行情規則決策",
		"展開行情依據與掛單明細",
		"autoRelaxNonCore",
		"requestPriceDecision",
		"triggerAIEvaluate({ auto: true })",
		"__POE2_BASES_LOAD_ITEM__",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("app.js missing %q", need)
		}
	}
	if strings.Contains(src, "可取消勾選部分詞綴或放寬比例後重試") {
		t.Error("empty state must not tell the user to uncheck affixes")
	}
	if strings.Contains(src, "查價完成後可點 ") && strings.Contains(src, "AI Agent 自主查價") {
		t.Error("welcome must not require clicking the AI button to get a decision")
	}
	if version.AppVersion != "3.4.10" {
		t.Fatalf("AppVersion = %q, want 3.4.10", version.AppVersion)
	}
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
		if strings.Contains(src, bad) {
			t.Errorf("forbidden name %q in app.js", bad)
		}
	}
}

func TestParserCraftingTipsAreFactsNotChoices(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "parser.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	if strings.Contains(src, "可考慮崇高石補詞或留作做裝胚子") {
		t.Error("parser.js still presents crafting as a user choice")
	}
}
