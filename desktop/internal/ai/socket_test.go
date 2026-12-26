package ai

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSocketsInPromptsAndQuery(t *testing.T) {
	item := ItemPayload{Name: "腐化 加護", BaseType: "尖錐魔符", Rarity: "Rare", Sockets: 2}
	sel := selectModsUserPrompt(SelectModsRequest{Item: item})
	if !strings.Contains(sel, "插槽數: 2 孔") {
		t.Fatalf("select prompt missing sockets:\n%s", sel)
	}
	agent := itemContextPrompt(EvaluateRequest{Item: item}, "")
	if !strings.Contains(agent, "插槽數: 2 孔") {
		t.Fatalf("agent prompt missing sockets:\n%s", agent)
	}
	act, ok := parseAgentAction(`{"action":"search_market","min_sockets":2}`)
	if !ok || act.MinSockets != 2 {
		t.Fatalf("min_sockets parse failed ok=%v min=%d", ok, act.MinSockets)
	}
	raw, err := buildAgentQuery(EvaluateRequest{Item: item}, agentAction{Action: "search_market", MinSockets: 2, Status: "any"})
	if err != nil {
		t.Fatal(err)
	}
	var q map[string]any
	if err := json.Unmarshal(raw, &q); err != nil {
		t.Fatal(err)
	}
	query := q["query"].(map[string]any)
	filters := query["filters"].(map[string]any)
	eq := filters["equipment_filters"].(map[string]any)["filters"].(map[string]any)
	sock := eq["rune_sockets"].(map[string]any)
	if sock["min"].(float64) != 2 {
		t.Fatalf("rune_sockets min = %#v", sock["min"])
	}
}
