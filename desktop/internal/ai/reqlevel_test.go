package ai

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReqLevelInPrompts(t *testing.T) {
	ilvl, req := 82, 65
	item := ItemPayload{Name: "底材", BaseType: "華麗胸甲", Rarity: "Normal", Ilvl: &ilvl, ReqLevel: &req}
	sel := selectModsUserPrompt(SelectModsRequest{Item: item})
	agent := itemContextPrompt(EvaluateRequest{Item: item}, "")
	for _, prompt := range []string{sel, agent} {
		if !strings.Contains(prompt, "需求等級：65") || !strings.Contains(prompt, "物品等級：82") {
			t.Fatalf("missing levels:\n%s", prompt)
		}
	}
}

func TestCompIlvlRenderedAndMinIlvlQuery(t *testing.T) {
	body := []byte(`{"result":[{"listing":{"price":{"amount":3,"currency":"exalted"}},"item":{"ilvl":82,"explicitMods":["+50 to maximum Life"]}}]}`)
	rows := parseFetchListings(body)
	if len(rows) != 1 || rows[0].Ilvl != 82 {
		t.Fatalf("ilvl parse failed: %+v", rows)
	}
	sum := formatSampleSummary(rows[0])
	if !strings.Contains(sum, "iLv 82") {
		t.Fatalf("comp summary missing ilvl: %q", sum)
	}
	raw, err := buildAgentQuery(EvaluateRequest{}, agentAction{Action: "search_market", MinIlvl: 81, Status: "any"})
	if err != nil {
		t.Fatal(err)
	}
	var q map[string]any
	if err := json.Unmarshal(raw, &q); err != nil {
		t.Fatal(err)
	}
	ilvl := q["query"].(map[string]any)["filters"].(map[string]any)["type_filters"].(map[string]any)["filters"].(map[string]any)["ilvl"].(map[string]any)
	if ilvl["min"].(float64) != 81 {
		t.Fatalf("minIlvl %#v", ilvl)
	}
}
