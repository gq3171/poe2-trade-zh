package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"poe2-price-checker/internal/bases"
	"poe2-price-checker/internal/trade"
)

func TestBasesRadarEndpointZeroTrade2(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	resp, err := http.Get(srv.URL() + "/api/bases/radar?league=Conquerors+of+Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var out bases.RadarResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || out.Trade2Calls != 0 {
		t.Fatalf("%+v", out)
	}
	if out.Recommendation.Action == "" || out.Recommendation.TitleTW == "" {
		t.Fatal("radar must return a decision")
	}
	if out.Recommendation.ListPrice != "" {
		t.Fatalf("empty cache must not invent a price: %s", out.Recommendation.ListPrice)
	}
}

func TestBasesDecideEndpointRulesOnly(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	body := map[string]any{
		"league": "Conquerors of Wraeclast",
		"item": map[string]any{
			"baseType": "粗製弓", "rarity": "Normal",
			"itemClass": "弓", "tradeCategory": "weapon.bow", "ilvl": 12,
		},
	}
	raw, _ := json.Marshal(body)
	resp, err := http.Post(srv.URL()+"/api/bases/decide", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out bases.DecideResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || out.Decision.Action != bases.ActionVendor {
		t.Fatalf("%+v", out.Decision)
	}
	if out.Trade2Calls != 0 {
		t.Fatalf("empty listings + no en search should not be required, calls=%d", out.Trade2Calls)
	}
}

func TestBasesJSShowsOneDecision(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "bases.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	for _, need := range []string{
		"renderDecisionCard",
		"id: 'bases-decision'",
		"/api/bases/radar",
		"/api/bases/decide",
		"底材規則決策",
		"__POE2_BASES_LOAD_ITEM__",
		"看不到地上掉落",
		"不是這張圖的掉落偵測",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("bases.js missing %q", need)
		}
	}
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior", "請自行", "自行判斷"} {
		if strings.Contains(src, bad) {
			t.Errorf("forbidden %q in bases.js", bad)
		}
	}
}

func TestBasesHTMLTabPresent(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, need := range []string{
		"mode-tab-bases",
		"底材決策",
		"id=\"bases-body\"",
		"/bases.js",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("index.html missing %q", need)
		}
	}
}

func TestArbitrageJSSwitchesToBases(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "arbitrage.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	for _, need := range []string{
		"mode-tab-bases",
		"switchMode('bases')",
		"__POE2_CURRENT_MODE__",
		"__POE2_RENDER_BASES__",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("arbitrage.js missing %q", need)
		}
	}
}

func TestAppJSClipboardStaysOnBasesTab(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	if !strings.Contains(src, "mode === 'bases'") || !strings.Contains(src, "__POE2_BASES_LOAD_ITEM__") {
		t.Fatal("hotkey clipboard must stay on 底材決策 when that tab is active")
	}
}
