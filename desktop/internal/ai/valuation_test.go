package ai

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRangeFiltersAndParsing(t *testing.T) {
	act, ok := parseAgentAction(`{"action":"search_market","min_dps":170,"maxDps":230,"minPdps":140,"max_pdps":190,"min_es":10,"maxEs":40}`)
	if !ok {
		t.Fatal("parse failed")
	}
	if act.MinDps != 170 || act.MaxDps != 230 || act.MinPdps != 140 || act.MaxPdps != 190 || act.MinEs != 10 || act.MaxEs != 40 {
		t.Fatalf("range fields: %+v", act)
	}
	raw, err := buildAgentQuery(EvaluateRequest{}, act)
	if err != nil {
		t.Fatal(err)
	}
	var q map[string]any
	if err := json.Unmarshal(raw, &q); err != nil {
		t.Fatal(err)
	}
	eq := q["query"].(map[string]any)["filters"].(map[string]any)["equipment_filters"].(map[string]any)["filters"].(map[string]any)
	dps := eq["dps"].(map[string]any)
	if dps["min"].(float64) != 170 || dps["max"].(float64) != 230 {
		t.Fatalf("dps range %#v", dps)
	}
}

func TestFormatSampleSummary(t *testing.T) {
	body := []byte(`{"result":[{"listing":{"price":{"amount":5,"currency":"chaos"}},"item":{"ilvl":78,"extended":{"dps":205,"pdps":170,"edps":35},"sockets":[{},{}],"explicitMods":["+55% physical damage","+420 accuracy","-10% requirements"]}}]}`)
	rows := parseFetchListings(body)
	if len(rows) != 1 {
		t.Fatalf("rows %d", len(rows))
	}
	sum := formatSampleSummary(rows[0])
	for _, want := range []string{"DPS 205", "物170", "元35", "2孔"} {
		if !strings.Contains(sum, want) {
			t.Fatalf("summary %q missing %q", sum, want)
		}
	}
	if strings.Contains(sum, "accuracy") || strings.Contains(sum, "+420 accuracy") {
		t.Fatalf("untranslated English must not appear in listing summary: %q", sum)
	}
}

func TestExactDpsAndCorruptionPrompt(t *testing.T) {
	total, pd, ed := 192.5, 161.3, 31.3
	item := ItemPayload{Name: "腐化 加護", BaseType: "尖錐魔符", Rarity: "Rare", Metrics: ItemMetrics{TotalDps: &total, Pdps: &pd, Edps: &ed}}
	prompt := itemContextPrompt(EvaluateRequest{Item: item}, "")
	if !strings.Contains(prompt, "總 DPS 192.5 (物理 161.3 / 元素 31.3)") {
		t.Fatalf("missing exact dps:\n%s", prompt)
	}
	if !strings.Contains(prompt, "腐化狀態: 未汙染") {
		t.Fatalf("missing uncorrupted status:\n%s", prompt)
	}
	sel := selectModsUserPrompt(SelectModsRequest{Item: item})
	if !strings.Contains(sel, "總 DPS 192.5 (物理 161.3 / 元素 31.3)") || !strings.Contains(sel, "腐化狀態: 未汙染") {
		t.Fatalf("select prompt missing stats:\n%s", sel)
	}
}
