package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestV26PromptContextAllFeatures(t *testing.T) {
	q := 15
	pdps := 300.0
	pdps20 := 313.0
	dps := 350.0
	dps20 := 363.0
	es20 := 420.0
	gsLv := 18
	gemLv := 20
	wsTier := 15
	pack := 25
	uses := 10
	charms := 3

	req := EvaluateRequest{
		League: "Conquerors of Wraeclast",
		Item: ItemPayload{
			Name:               "測試聖化法杖",
			BaseType:           "Dualstring Bow",
			Rarity:             "Rare",
			ItemClass:          "弓",
			TradeCategory:      "weapon.bow",
			Quality:            &q,
			QualityType:        "攻擊詞綴",
			Fractured:          true,
			Sanctified:         true,
			TwiceCorrupted:     true,
			Desecrated:         true,
			Mirrored:           true,
			Unidentified:       true,
			Mutated:            true,
			GrantedSkill:       "火彈",
			GrantedSkillLevel:  &gsLv,
			GrantedSkillStatID: "skill.firebolt",
			Sockets:            3,
			SocketedCount:      2,
			RuneMods:           []string{"增加 20% 物理傷害", "+12% 火焰抗性"},
			GemLevel:           &gemLv,
			GemSockets:         5,
			WaystoneTier:       &wsTier,
			MapPackSize:        &pack,
			TabletUses:         &uses,
			CharmSlots:         &charms,
			Metrics: ItemMetrics{
				Pdps:     &pdps,
				TotalDps: &dps,
				PdpsAt20: &pdps20,
				DpsAt20:  &dps20,
				ESAt20:   &es20,
			},
			Pseudo: &PseudoSummary{
				TotalEleRes:     112,
				TotalLife:       140,
				TotalAttributes: 65,
			},
		},
	}

	ctxPrompt := itemContextPrompt(req, "")
	smPrompt := selectModsUserPrompt(SelectModsRequest{Item: req.Item})

	for _, want := range []string{
		"催化劑類型：攻擊詞綴",
		"換算 20% 品質約",
		"20% 品質換算防禦",
		"破裂之物",
		"聖化的",
		"雙重已汙染",
		"褻瀆",
		"突變",
		"已複製",
		"未鑑定",
		"賦予技能: 等級 18 火彈 (statId: skill.firebolt)",
		"已鑲嵌符文／靈魂核心",
		"技能寶石資訊: 等級 Lv 20、輔助插槽 5 孔",
		"換界石資訊: 階級 T15、怪物群 +25%",
		"碑牌剩餘使用次數: 10 次",
		"腰帶護符欄位: 3 欄",
		"總元素抗性 +112%",
	} {
		if !strings.Contains(ctxPrompt, want) {
			t.Errorf("itemContextPrompt missing %q", want)
		}
		if !strings.Contains(smPrompt, want) {
			t.Errorf("selectModsUserPrompt missing %q", want)
		}
	}
}

func TestV26BuildAgentQueryFiltersAndPseudo(t *testing.T) {
	raw := `{
		"action": "search_market",
		"strategy": "完整條件測試",
		"useCategory": true,
		"status": "securable",
		"minQuality": 18,
		"minSockets": 3,
		"minAugmentSockets": 3,
		"fractured": true,
		"sanctified": "true",
		"twiceCorrupted": "false",
		"desecrated": true,
		"mirrored": false,
		"identified": true,
		"mutated": false,
		"minGemLevel": 20,
		"minGemSockets": 5,
		"minWaystoneTier": 15,
		"minMapPackSize": 20,
		"minMapIIR": 50,
		"minMapRareMonsters": 30,
		"minMapRevives": 2,
		"minMapBonus": 100,
		"indexed": "3days",
		"pseudoStats": [
			{"id": "pseudo.pseudo_total_elemental_resistance", "min": 90},
			{"id": "pseudo.pseudo_number_of_uses_remaining", "min": 8}
		]
	}`
	act, ok := parseAgentAction(raw)
	if !ok || act.Action != "search_market" {
		t.Fatalf("parse failed: ok=%v act=%+v", ok, act)
	}
	req := EvaluateRequest{Item: ItemPayload{TradeCategory: "map.waystone"}}
	body, err := buildAgentQuery(req, act)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	q := out["query"].(map[string]any)
	filters := q["filters"].(map[string]any)

	tf := filters["type_filters"].(map[string]any)["filters"].(map[string]any)
	if tf["quality"].(map[string]any)["min"].(float64) != 18 {
		t.Fatalf("quality filter mismatch: %+v", tf)
	}
	eq := filters["equipment_filters"].(map[string]any)["filters"].(map[string]any)
	if eq["rune_sockets"].(map[string]any)["min"].(float64) != 3 || eq["total_augment_sockets"].(map[string]any)["min"].(float64) != 3 {
		t.Fatalf("eq filter mismatch: %+v", eq)
	}
	misc := filters["misc_filters"].(map[string]any)["filters"].(map[string]any)
	for k, want := range map[string]string{
		"fractured_item":  "true",
		"sanctified":      "true",
		"twice_corrupted": "false",
		"desecrated":      "true",
		"mirrored":        "false",
		"identified":      "true",
		"mutated":         "false",
	} {
		if misc[k].(map[string]any)["option"] != want {
			t.Fatalf("misc %s = %+v, want %s", k, misc[k], want)
		}
	}
	if misc["gem_level"].(map[string]any)["min"].(float64) != 20 || misc["gem_sockets"].(map[string]any)["min"].(float64) != 5 {
		t.Fatalf("gem filter mismatch: %+v", misc)
	}
	mf := filters["map_filters"].(map[string]any)["filters"].(map[string]any)
	if mf["map_tier"].(map[string]any)["min"].(float64) != 15 || mf["map_packsize"].(map[string]any)["min"].(float64) != 20 || mf["map_bonus"].(map[string]any)["min"].(float64) != 100 {
		t.Fatalf("map filter mismatch: %+v", mf)
	}
	trf := filters["trade_filters"].(map[string]any)["filters"].(map[string]any)
	if trf["collapse"].(map[string]any)["option"] != "true" || trf["indexed"].(map[string]any)["option"] != "3days" {
		t.Fatalf("trade filter mismatch: %+v", trf)
	}
	stats := q["stats"].([]any)[0].(map[string]any)["filters"].([]any)
	if len(stats) != 2 {
		t.Fatalf("expected 2 pseudo stats, got %d", len(stats))
	}
}

func TestV26StrengthAwarePriceFixer(t *testing.T) {
	// Cheapest listing has clearly weaker DPS (180 vs median 420) -> NOT a price fixer!
	weakRows := []fetchedListing{
		{Amount: 5, Currency: "exalted", DPS: 180},
		{Amount: 20, Currency: "exalted", DPS: 410},
		{Amount: 22, Currency: "exalted", DPS: 420},
		{Amount: 25, Currency: "exalted", DPS: 430},
	}
	_, _, _, _, fixerWeak := summarizeFetched(weakRows)
	if fixerWeak {
		t.Fatalf("weak low listing should NOT be flagged as price fixer")
	}

	// Cheapest listing has equal/stronger DPS (430 vs median 420) -> SHOULD be flagged as price fixer!
	strongRows := []fetchedListing{
		{Amount: 5, Currency: "exalted", DPS: 430},
		{Amount: 20, Currency: "exalted", DPS: 410},
		{Amount: 22, Currency: "exalted", DPS: 420},
		{Amount: 25, Currency: "exalted", DPS: 430},
	}
	_, _, _, _, fixerStrong := summarizeFetched(strongRows)
	if !fixerStrong {
		t.Fatalf("equal-strength suspiciously low listing SHOULD be flagged as price fixer")
	}
}

type multiCurrencyMarket struct{}

func (m *multiCurrencyMarket) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	if method == "POST" {
		s := string(body)
		switch {
		case strings.Contains(s, "Divine Orb") && strings.Contains(s, "exalted"):
			return 200, []byte(`{"id":"q1","result":["d1"]}`), nil
		case strings.Contains(s, "Divine Orb") && strings.Contains(s, "chaos"):
			return 200, []byte(`{"id":"q2","result":["d2"]}`), nil
		case strings.Contains(s, "Chaos Orb") && strings.Contains(s, "exalted"):
			return 200, []byte(`{"id":"q3","result":["d3"]}`), nil
		}
	}
	switch {
	case strings.Contains(path, "d1"):
		return 200, []byte(`{"result":[{"listing":{"price":{"amount":300,"currency":"exalted"}}}]}`), nil
	case strings.Contains(path, "d2"):
		return 200, []byte(`{"result":[{"listing":{"price":{"amount":60,"currency":"chaos"}}}]}`), nil
	case strings.Contains(path, "d3"):
		return 200, []byte(`{"result":[{"listing":{"price":{"amount":5,"currency":"exalted"}}}]}`), nil
	}
	return 404, nil, nil
}

func TestV26MultiCurrencyLiveRates(t *testing.T) {
	rate := NewClient().FetchCurrencyRates(context.Background(), &multiCurrencyMarket{}, "MultiCurrencyTestLeague")
	for _, want := range []string{"1 神聖石 ≈ 300 崇高石", "1 神聖石 ≈ 60 混沌石", "1 混沌石 ≈ 5 崇高石"} {
		if !strings.Contains(rate, want) {
			t.Fatalf("rate %q missing %q", rate, want)
		}
	}
}
