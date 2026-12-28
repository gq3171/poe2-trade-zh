package ai

import (
	"encoding/json"
	"testing"
)

func TestBuildSimilarQueryPinsExactBaseAndIlvl(t *testing.T) {
	body, err := buildSimilarQuery(SimilarQuery{
		BaseType: "Vaal Wraps",
		Rarity:   "rare",
		MinIlvl:  81,
		MaxIlvl:  81,
		Indexed:  "3days",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	q := payload["query"].(map[string]any)
	if q["type"] != "Vaal Wraps" {
		t.Fatalf("type = %#v, want exact Vaal Wraps", q["type"])
	}
	filters := q["filters"].(map[string]any)
	typeFilters := filters["type_filters"].(map[string]any)["filters"].(map[string]any)
	ilvl := typeFilters["ilvl"].(map[string]any)
	if ilvl["min"] != float64(81) || ilvl["max"] != float64(81) {
		t.Fatalf("ilvl filter = %#v, want min=max=81", ilvl)
	}
	if _, ok := typeFilters["category"]; ok {
		t.Fatal("exact-base sample must not broaden to the glove category")
	}
}

func TestBuildSimilarQueryNormalisesChineseBaseToEnglish(t *testing.T) {
	body, err := buildSimilarQuery(SimilarQuery{BaseType: "瓦爾裹手", Rarity: "rare", MinIlvl: 81, MaxIlvl: 81}, false)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	q := payload["query"].(map[string]any)
	if q["type"] != "Vaal Wraps" {
		t.Fatalf("type = %#v, want Vaal Wraps (not CJK, not Vaal Gauntlets)", q["type"])
	}
}
