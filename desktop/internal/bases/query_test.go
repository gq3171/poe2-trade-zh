package bases

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildSearchQueryUsesItemListingsNotExchange(t *testing.T) {
	raw, err := BuildSearchQuery(Item{EnBaseType: "Heavy Belt", Ilvl: intPtr(82), Sockets: 0})
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if strings.Contains(s, "currency-exchange") || strings.Contains(s, "market_pair") {
		t.Fatalf("must not query currency exchange: %s", s)
	}
	var wrap map[string]any
	if json.Unmarshal(raw, &wrap) != nil {
		t.Fatal(s)
	}
	q := wrap["query"].(map[string]any)
	if q["type"] != "Heavy Belt" {
		t.Fatalf("type = %#v", q["type"])
	}
	tf := q["filters"].(map[string]any)["type_filters"].(map[string]any)["filters"].(map[string]any)
	ilvl := tf["ilvl"].(map[string]any)
	if ilvl["min"].(float64) != 82 || ilvl["max"].(float64) != 82 {
		t.Fatalf("ilvl must be exact 82, got %#v", tf["ilvl"])
	}
	if tf["rarity"].(map[string]any)["option"] != "nonunique" {
		t.Fatalf("rarity %#v", tf["rarity"])
	}
}

func TestBuildSearchQueryFiltersLowIlvlExactly(t *testing.T) {
	raw, err := BuildSearchQuery(Item{EnBaseType: "Crude Bow", Ilvl: intPtr(12)})
	if err != nil {
		t.Fatal(err)
	}
	var wrap map[string]any
	if json.Unmarshal(raw, &wrap) != nil {
		t.Fatal(string(raw))
	}
	tf := wrap["query"].(map[string]any)["filters"].(map[string]any)["type_filters"].(map[string]any)["filters"].(map[string]any)
	ilvl := tf["ilvl"].(map[string]any)
	if ilvl["min"].(float64) != 12 || ilvl["max"].(float64) != 12 {
		t.Fatalf("low ilvl must still be exact, got %#v", tf["ilvl"])
	}
}

func TestBuildSearchQueryRejectsCJKType(t *testing.T) {
	raw, err := BuildSearchQuery(Item{EnBaseType: "重革腰帶", Ilvl: intPtr(82)})
	if err != nil {
		t.Fatal(err)
	}
	var wrap map[string]any
	if err := json.Unmarshal(raw, &wrap); err != nil {
		t.Fatal(err)
	}
	q := wrap["query"].(map[string]any)
	if _, ok := q["type"]; ok {
		t.Fatalf("CJK type must not be sent: %#v", q["type"])
	}
}

func TestParseFetchReadsRarityAndMods(t *testing.T) {
	body := []byte(`{"result":[{"listing":{"price":{"amount":5,"currency":"exalted"},"indexed":"2026-12-28T00:00:00Z"},"item":{"rarity":"Normal","ilvl":82,"explicitMods":[],"sockets":[{}]}},{"listing":{"price":{"amount":7,"currency":"exalted"}},"item":{"rarity":"Rare","ilvl":82,"explicitMods":["a","b","c","d"]}}]}`)
	rows := parseFetch(body)
	if len(rows) != 2 {
		t.Fatalf("rows = %d", len(rows))
	}
	if rows[0].Rarity != "Normal" || rows[0].ExplicitN != 0 || rows[0].Ilvl != 82 {
		t.Fatalf("row0 %+v", rows[0])
	}
	if comparableBase(rows[1]) {
		t.Fatal("rares must not count as comparable crafting bases")
	}
	if comparableBase(Listing{Amount: 4, Rarity: "Rare", ExplicitN: 1, Ilvl: 82}) {
		t.Fatal("few-mod rares are still rares, not crafting bases")
	}
}

func TestSampleSearchIDsSkipsCheapestPage(t *testing.T) {
	ids := make([]string, 40)
	for i := range ids {
		ids[i] = string(rune('A'+i%26)) + itoa(i)
	}
	got := sampleSearchIDs(ids, 10)
	if len(got) != 10 {
		t.Fatalf("len = %d", len(got))
	}
	if got[0] == ids[0] && got[1] == ids[1] && got[9] == ids[9] {
		t.Fatalf("sampled the cheapest page: %v", got)
	}
	cheapest := map[string]struct{}{}
	for _, id := range ids[:10] {
		cheapest[id] = struct{}{}
	}
	overlap := 0
	for _, id := range got {
		if _, ok := cheapest[id]; ok {
			overlap++
		}
	}
	if overlap > 3 {
		t.Fatalf("too many cheapest-page IDs in sample: %v", got)
	}
}
