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

func TestBasesDecideRecordsWhisperQuote(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	body := map[string]any{
		"league": "Conquerors of Wraeclast",
		"item": map[string]any{
			"baseType": "重革腰帶", "enBaseType": "Heavy Belt", "rarity": "Normal",
			"itemClass": "腰帶", "tradeCategory": "accessory.belt", "ilvl": 82,
		},
		"listings": []map[string]any{
			{"amount": 8, "currency": "exalted", "rarity": "Normal", "ilvl": 82},
			{"amount": 10, "currency": "exalted", "rarity": "Normal", "ilvl": 82},
			{"amount": 12, "currency": "exalted", "rarity": "Normal", "ilvl": 82},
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
	if out.Decision.ListAmount <= 0 || out.Decision.ListPrice == "" {
		t.Fatalf("expected a listed price: %+v", out.Decision)
	}
	q := srv.whisperSvc().Quote()
	if q.ListAmount <= 0 || q.ListPrice == "" {
		t.Fatalf("base decision must record quote for whispers: %+v", q)
	}
	if q.ItemNameEN != "Heavy Belt" && q.BaseTypeEN != "Heavy Belt" {
		t.Fatalf("must store English base, got %+v", q)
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
		"RARITY_TW",
		"sendCopiedItemToAppraisal",
		"__poe2DesktopLoadItem",
		"物品等級",
		"分開估",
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

	chip := src
	if i := strings.Index(src, "function itemChipLabel"); i >= 0 {
		chip = src[i:]
		if j := strings.Index(chip, "function sendCopiedItemToAppraisal"); j > 0 {
			chip = chip[:j]
		}
	}
	if strings.Contains(chip, "|| it.rarity") || strings.Contains(chip, "iLv") {
		t.Fatal("item chip must use RARITY_TW and 物品等級, not raw English rarity or iLv")
	}
	if !strings.Contains(chip, "這件底材") || !strings.Contains(chip, "hasHan") {
		t.Fatal("missing TW name must not display English as the item name")
	}

	fn := src
	if i := strings.Index(src, "function sendCopiedItemToAppraisal"); i >= 0 {
		fn = src[i:]
		if j := strings.Index(fn[1:], "\n  function "); j > 0 {
			fn = fn[:j+1]
		}
	}
	switchAt := strings.Index(fn, "__POE2_SWITCH_MODE__('price')")
	loadAt := strings.Index(fn, "__poe2DesktopLoadItem")
	rawAt := strings.Index(fn, "rawText")
	if switchAt < 0 || loadAt < 0 || rawAt < 0 {
		t.Fatal("切到裝備估價 must switch tabs and load the copied rare")
	}
	if loadAt < switchAt {
		t.Fatal("must switch to 裝備估價 before loading the copied item")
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
		"bases:",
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
