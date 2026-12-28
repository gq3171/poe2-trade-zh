package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParseCompareTiersAction(t *testing.T) {
	raw := `{
		"action": "compare_tiers",
		"strategy": "對照高價與低價戰杖詞綴差異",
		"category": "weapon.warstaff",
		"baseType": "Gothic Quarterstaff",
		"includeBaseType": true,
		"rarity": "rare",
		"minIlvl": 81,
		"minSockets": 2,
		"corrupted": "false",
		"lowMaxPrice": 20,
		"highMinPrice": 5,
		"priceCurrency": "divine",
		"indexed": "3days"
	}`
	act, ok := parseAgentAction(raw)
	if !ok {
		t.Fatal("expected parseAgentAction to accept compare_tiers")
	}
	if act.Action != "compare_tiers" {
		t.Fatalf("got action %q, want compare_tiers", act.Action)
	}
	if act.Category != "weapon.warstaff" || act.BaseType != "Gothic Quarterstaff" {
		t.Fatalf("unexpected category/baseType: %q / %q", act.Category, act.BaseType)
	}
	if act.LowMaxPrice == nil || *act.LowMaxPrice != 20 {
		t.Fatalf("unexpected lowMaxPrice: %v", act.LowMaxPrice)
	}
	if act.HighMinPrice == nil || *act.HighMinPrice != 5 {
		t.Fatalf("unexpected highMinPrice: %v", act.HighMinPrice)
	}
	if act.PriceCurrency != "divine" || act.Indexed != "3days" {
		t.Fatalf("unexpected currency/indexed: %q / %q", act.PriceCurrency, act.Indexed)
	}

	verdictRaw := `{"action":"final_verdict","quickSell":"4 神聖石","recommended":"5 神聖石","highBall":"6 神聖石","confidence":"高","priceFixerWarning":"","buyerDriver":"高價檔 80% 同時具備 +4 攻擊技能與高額暴擊率","summary":"對照後確認核心溢價點。"}`
	vAct, ok := parseAgentAction(verdictRaw)
	if !ok || vAct.Action != "final_verdict" {
		t.Fatalf("expected final_verdict parse ok, got %v %q", ok, vAct.Action)
	}
	if !strings.Contains(vAct.BuyerDriver, "+4 攻擊技能") {
		t.Fatalf("expected buyerDriver parsed, got %q", vAct.BuyerDriver)
	}
}

func TestBuildCompareTierQuery(t *testing.T) {
	req := EvaluateRequest{
		League: "Conquerors of Wraeclast",
		Item: ItemPayload{
			TradeCategory: "armour.boots",
			EnBaseType:    "Slink Greaves",
		},
	}
	highMin := 3.0
	lowMax := 15.0
	act := agentAction{
		Action:          "compare_tiers",
		IncludeBaseType: true,
		UseCategory:     true,
		MinIlvl:         82,
		MinSockets:      2,
		Corrupted:       "false",
		HighMinPrice:    &highMin,
		LowMaxPrice:     &lowMax,
		PriceCurrency:   "divine",
	}

	highBody, err := buildCompareTierQuery(req, act, true, "3days", false)
	if err != nil {
		t.Fatalf("buildCompareTierQuery high err: %v", err)
	}
	var hMap map[string]any
	if err := json.Unmarshal(highBody, &hMap); err != nil {
		t.Fatalf("invalid high JSON: %v", err)
	}
	hq := hMap["query"].(map[string]any)
	if hq["type"] != "Slink Greaves" {
		t.Fatalf("expected type Slink Greaves, got %v", hq["type"])
	}
	hf := hq["filters"].(map[string]any)
	tf := hf["trade_filters"].(map[string]any)["filters"].(map[string]any)
	if tf["collapse"].(map[string]any)["option"] != "true" {
		t.Fatalf("expected collapse=true")
	}
	if tf["indexed"].(map[string]any)["option"] != "3days" {
		t.Fatalf("expected indexed=3days")
	}
	price := tf["price"].(map[string]any)
	if price["min"].(float64) != 3 || price["option"] != "divine" {
		t.Fatalf("unexpected high price filter: %v", price)
	}

	lowBody, err := buildCompareTierQuery(req, act, false, "3days", false)
	if err != nil {
		t.Fatalf("buildCompareTierQuery low err: %v", err)
	}
	var lMap map[string]any
	_ = json.Unmarshal(lowBody, &lMap)
	lf := lMap["query"].(map[string]any)["filters"].(map[string]any)["trade_filters"].(map[string]any)["filters"].(map[string]any)
	if lf["price"].(map[string]any)["max"].(float64) != 15 {
		t.Fatalf("expected low max=15, got %v", lf["price"])
	}
}

func TestComputeTierComparisonAffixDiff(t *testing.T) {
	rates := CurrencyRates{DivineToExalted: 100, DivineToChaos: 50, ChaosToExalted: 2}
	highRows := []fetchedListing{
		{Amount: 5, Currency: "divine", Ilvl: 82, Sockets: 2, Mods: []string{"增加 35% 移動速度", "+112 最大生命", "+42% 閃電抗性"}},
		{Amount: 6, Currency: "divine", Ilvl: 82, Sockets: 2, Mods: []string{"增加 35% 移動速度", "+105 最大生命", "+38% 火焰抗性"}},
		{Amount: 7, Currency: "divine", Ilvl: 83, Sockets: 2, Mods: []string{"增加 35% 移動速度", "+120 最大生命", "+40% 冰冷抗性"}},
		{Amount: 8, Currency: "divine", Ilvl: 82, Sockets: 2, Mods: []string{"增加 35% 移動速度", "+98 最大生命", "物品稀有度增加 24%"}},
	}
	lowRows := []fetchedListing{
		{Amount: 10, Currency: "exalted", Ilvl: 76, Sockets: 1, Mods: []string{"+45 最大生命", "+22% 火焰抗性"}},
		{Amount: 15, Currency: "exalted", Ilvl: 77, Sockets: 1, Mods: []string{"+50 最大生命", "+20% 冰冷抗性"}},
		{Amount: 18, Currency: "exalted", Ilvl: 75, Sockets: 1, Mods: []string{"+40 最大生命", "增加 15% 移動速度"}},
		{Amount: 20, Currency: "exalted", Ilvl: 78, Sockets: 1, Mods: []string{"+55 最大生命", "+18% 閃電抗性"}},
	}

	cmp := computeTierComparison(highRows, lowRows, rates)
	if cmp.High.Count != 4 || cmp.Low.Count != 4 {
		t.Fatalf("expected 4 high & 4 low, got %d & %d", cmp.High.Count, cmp.Low.Count)
	}
	if len(cmp.DiffMods) == 0 {
		t.Fatal("expected non-empty DiffMods")
	}
	foundSpeed := false
	foundLifeMag := false
	for _, d := range cmp.DiffMods {
		if d.Pattern == "增加 #% 移動速度" && d.HighCount == 4 && d.LowCount == 1 {
			foundSpeed = true
		}
		if strings.Contains(d.Pattern, "最大生命") && d.HighAvgVal > d.LowAvgVal*1.8 {
			foundLifeMag = true
		}
	}
	if !foundSpeed {
		t.Fatalf("expected movement speed frequency diff, got %+v", cmp.DiffMods)
	}
	if !foundLifeMag {
		t.Fatalf("expected life magnitude diff, got %+v", cmp.DiffMods)
	}
	if !strings.Contains(cmp.SummaryText, "高價檔(4筆)") {
		t.Fatalf("unexpected SummaryText: %q", cmp.SummaryText)
	}
}

type mockCompareSearcher struct {
	searchCalls int
}

func (m *mockCompareSearcher) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	if method == "POST" && strings.Contains(path, "/api/trade2/search/") {
		m.searchCalls++
		if strings.Contains(string(body), `"divine"`) && strings.Contains(string(body), `"min":1`) {
			return 200, []byte(`{"id":"qh","total":4,"result":["h1","h2","h3"]}`), nil
		}
		return 200, []byte(`{"id":"ql","total":20,"result":["l1","l2","l3"]}`), nil
	}
	if method == "GET" && strings.Contains(path, "/api/trade2/fetch/h1") {
		return 200, []byte(`{"result":[
			{"listing":{"indexed":"2026-12-26T01:00:00Z","price":{"amount":5,"currency":"divine"},"account":{"name":"s1","online":{}}},"item":{"ilvl":82,"explicitMods":["增加 35% 移動速度","+110 最大生命"]}},
			{"listing":{"indexed":"2026-12-26T02:00:00Z","price":{"amount":6,"currency":"divine"},"account":{"name":"s2","online":{}}},"item":{"ilvl":82,"explicitMods":["增加 35% 移動速度","+115 最大生命"]}},
			{"listing":{"indexed":"2026-12-26T03:00:00Z","price":{"amount":7,"currency":"divine"},"account":{"name":"s3","online":{}}},"item":{"ilvl":83,"explicitMods":["增加 35% 移動速度","+108 最大生命"]}}
		]}`), nil
	}
	if method == "GET" && strings.Contains(path, "/api/trade2/fetch/l1") {
		return 200, []byte(`{"result":[
			{"listing":{"indexed":"2026-12-26T01:00:00Z","price":{"amount":10,"currency":"exalted"},"account":{"name":"b1","online":{}}},"item":{"ilvl":76,"explicitMods":["+45 最大生命","+20% 火焰抗性"]}},
			{"listing":{"indexed":"2026-12-26T02:00:00Z","price":{"amount":12,"currency":"exalted"},"account":{"name":"b2","online":{}}},"item":{"ilvl":77,"explicitMods":["+50 最大生命","+22% 冰冷抗性"]}},
			{"listing":{"indexed":"2026-12-26T03:00:00Z","price":{"amount":15,"currency":"exalted"},"account":{"name":"b3","online":{}}},"item":{"ilvl":75,"explicitMods":["+40 最大生命","+18% 閃電抗性"]}}
		]}`), nil
	}
	return 200, []byte(`{"id":"r","total":0,"result":[]}`), nil
}

func TestEvaluateAgentCompareTiersAndPromptInjection(t *testing.T) {
	origDelay := RoundDelay
	RoundDelay = 0
	defer func() { RoundDelay = origDelay }()

	var turn int32
	var sawExpCtx bool
	var sawCompareFeedback bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		for _, m := range req.Messages {
			if strings.Contains(m.Content, "本週 35% 移速靴溢價高") {
				sawExpCtx = true
			}
			if strings.Contains(m.Content, "高低價逆向歸因 compare_tiers") && strings.Contains(m.Content, "增加 #% 移動速度") {
				sawCompareFeedback = true
			}
		}
		n := atomic.AddInt32(&turn, 1)
		reply := ""
		if n == 1 {
			reply = `{"action":"compare_tiers","strategy":"對照高價與低價靴子詞綴差異","category":"armour.boots","minIlvl":82}`
		} else {
			reply = `{"action":"final_verdict","quickSell":"4.5 神聖石","recommended":"5.5 神聖石","highBall":"7 神聖石","confidence":"高","priceFixerWarning":"","buyerDriver":"高價檔 100% 具備 35% 移動速度與高額生命","summary":"第 1 輪高低價對照顯示 35% 移速搭配高生命是主要溢價點。"}`
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "mock-model",
			"choices": []map[string]any{
				{"message": map[string]any{"content": reply}},
			},
		})
	}))
	defer srv.Close()

	ilvl := 82
	req := EvaluateRequest{
		League:            "Conquerors of Wraeclast",
		ExperienceContext: "【賽季市場經驗】\n- [自訂] 本週 35% 移速靴溢價高",
		Item: ItemPayload{
			Name:          "風暴之靴",
			BaseType:      "精細脛甲",
			EnBaseType:    "Slink Greaves",
			Rarity:        "Rare",
			ItemClass:     "靴子",
			TradeCategory: "armour.boots",
			Ilvl:          &ilvl,
			Mods: []ModPayload{
				{StatID: "explicit.stat_2250533757", Text: "增加 35% 移動速度", Checked: true},
				{StatID: "explicit.stat_3299347043", Text: "+110 最大生命", Checked: true},
			},
		},
	}

	cli := NewClient()
	adv, err := cli.EvaluateAgent(context.Background(), Settings{
		Provider: "custom",
		BaseURL:  srv.URL,
		APIKey:   "test-key",
		Model:    "mock-model",
	}, req, &mockCompareSearcher{})
	if err != nil {
		t.Fatalf("EvaluateAgent failed: %v", err)
	}
	if !sawExpCtx {
		t.Fatal("expected ExperienceContext to be injected into EvaluateAgent prompt")
	}
	if !sawCompareFeedback {
		t.Fatal("expected compare_tiers diff feedback to be sent to LLM on turn 2")
	}
	if len(adv.Steps) != 1 || adv.Steps[0].Kind != "compare_tiers" {
		t.Fatalf("expected 1 compare_tiers step, got %+v", adv.Steps)
	}
	if adv.Steps[0].DiffSummary == "" {
		t.Fatal("expected non-empty DiffSummary on compare_tiers step")
	}
	if !strings.Contains(adv.BuyerDriver, "35% 移動速度") {
		t.Fatalf("expected BuyerDriver propagated to Advice, got %q", adv.BuyerDriver)
	}
}

func TestSelectModsExperiencePromptInjection(t *testing.T) {
	var sawExp bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		for _, m := range req.Messages {
			if strings.Contains(m.Content, "高暴擊戰杖溢價高") {
				sawExp = true
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "mock-model",
			"choices": []map[string]any{
				{"message": map[string]any{"content": `{"selectedMods":[{"index":0,"min":4}],"reason":"核心技能等級","vendorTrash":false}`}},
			},
		})
	}))
	defer srv.Close()

	cli := NewClient()
	val := 4.0
	res, err := cli.SelectMods(context.Background(), Settings{
		Provider: "custom",
		BaseURL:  srv.URL,
		APIKey:   "test-key",
		Model:    "mock-model",
	}, SelectModsRequest{
		League:            "Conquerors of Wraeclast",
		ExperienceContext: "【賽季市場經驗】\n- [自訂] 高暴擊戰杖溢價高",
		Item: ItemPayload{
			BaseType: "戰杖",
			Rarity:   "Rare",
			Mods:     []ModPayload{{StatID: "s1", Text: "所有攻擊技能等級 +4", Value: &val, Exact: true}},
		},
	})
	if err != nil || !res.OK {
		t.Fatalf("SelectMods failed: %v %+v", err, res)
	}
	if !sawExp {
		t.Fatal("expected ExperienceContext to be injected into SelectMods prompt")
	}
}
