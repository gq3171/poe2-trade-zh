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
	if tf["rarity"].(map[string]any)["option"] != "normal" {
		t.Fatalf("rarity %#v, want normal so rares do not occupy the sample", tf["rarity"])
	}
	if strings.Contains(s, "nonunique") {
		t.Fatal("nonunique lets rares occupy sample slots")
	}
	eq := q["filters"].(map[string]any)["equipment_filters"].(map[string]any)["filters"].(map[string]any)["rune_sockets"].(map[string]any)
	if eq["min"].(float64) != 0 || eq["max"].(float64) != 0 {
		t.Fatalf("0-socket query must be exact, got %#v", eq)
	}
}

func TestBuildSearchQueryExactSocketsAndMagicRarity(t *testing.T) {
	raw, err := BuildSearchQuery(Item{EnBaseType: "Heavy Belt", Rarity: "Magic", Ilvl: intPtr(82), Sockets: 2})
	if err != nil {
		t.Fatal(err)
	}
	var wrap map[string]any
	if json.Unmarshal(raw, &wrap) != nil {
		t.Fatal(string(raw))
	}
	q := wrap["query"].(map[string]any)
	tf := q["filters"].(map[string]any)["type_filters"].(map[string]any)["filters"].(map[string]any)
	if tf["rarity"].(map[string]any)["option"] != "magic" {
		t.Fatalf("magic item must query magic, got %#v", tf["rarity"])
	}
	eq := q["filters"].(map[string]any)["equipment_filters"].(map[string]any)["filters"].(map[string]any)["rune_sockets"].(map[string]any)
	if eq["min"].(float64) != 2 || eq["max"].(float64) != 2 {
		t.Fatalf("2-socket query must be exact, got %#v", eq)
	}
}

func TestBuildSearchQueryPriceFilter(t *testing.T) {
	raw, err := buildSearchQuery(Item{EnBaseType: "Heavy Belt", Rarity: "Normal", Ilvl: intPtr(82)}, "asc", priceFilter{Min: 3.75, Max: 7})
	if err != nil {
		t.Fatal(err)
	}
	var wrap map[string]any
	if json.Unmarshal(raw, &wrap) != nil {
		t.Fatal(string(raw))
	}
	tf := wrap["query"].(map[string]any)["filters"].(map[string]any)["trade_filters"].(map[string]any)["filters"].(map[string]any)
	price := tf["price"].(map[string]any)
	if _, ok := price["option"]; ok {
		t.Fatalf("price option = %#v; omit it so Trade2 uses exalted equivalent, not exalted-only", price["option"])
	}
	if price["min"].(float64) != 3.75 || price["max"].(float64) != 7 {
		t.Fatalf("price window = %#v", price)
	}
}

func TestBuildSearchQueryDescendingSort(t *testing.T) {
	raw, err := buildSearchQuery(Item{EnBaseType: "Heavy Belt", Rarity: "Normal", Ilvl: intPtr(82)}, "desc", priceFilter{})
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if !strings.Contains(s, `"price":"desc"`) {
		t.Fatalf("desc search must sort price desc: %s", s)
	}
	if strings.Contains(s, `"price":"asc"`) {
		t.Fatal("desc search still sorts asc")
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

func TestSampleSearchIDsCoversFullRangeNotShiftedPage(t *testing.T) {
	ids := make([]string, 11)
	for i := range ids {
		ids[i] = "id" + itoa(i)
	}
	got := sampleSearchIDs(ids, 10)
	if len(got) != 10 {
		t.Fatalf("len = %d", len(got))
	}
	if got[0] != ids[0] || got[len(got)-1] != ids[len(ids)-1] {
		t.Fatalf("complete 11-hit market must include cheapest and dearest, got %v", got)
	}
	shifted := true
	for i := 0; i < 10; i++ {
		if got[i] != ids[i+1] {
			shifted = false
			break
		}
	}
	if shifted {
		t.Fatalf("11 results must not sample positions 1-10: %v", got)
	}

	ids12 := make([]string, 12)
	for i := range ids12 {
		ids12[i] = "x" + itoa(i)
	}
	got12 := sampleSearchIDs(ids12, 10)
	shifted12 := true
	for i := 0; i < 10; i++ {
		if got12[i] != ids12[i+1] {
			shifted12 = false
			break
		}
	}
	if shifted12 {
		t.Fatalf("12 results must not sample positions 1-10: %v", got12)
	}
	if got12[0] != ids12[0] || got12[len(got12)-1] != ids12[len(ids12)-1] {
		t.Fatalf("complete 12-hit market must include cheapest and dearest, got %v", got12)
	}
}

func TestEvenSampleMedianOfFullMarketIsNotShifted(t *testing.T) {
	ids := make([]string, 100)
	listings := make([]Listing, 0, 10)
	for i := range ids {
		ids[i] = "n" + itoa(i+1)
	}
	for _, id := range sampleSearchIDs(ids, 10) {
		n := 0
		fmtS := strings.TrimPrefix(id, "n")
		for _, ch := range fmtS {
			n = n*10 + int(ch-'0')
		}
		listings = append(listings, Listing{Amount: float64(n), Currency: "exalted", Rarity: "Normal", Ilvl: 82})
	}
	st := summarizeListings(listings)
	if st.Median < 45 || st.Median > 55 {
		t.Fatalf("median of 1..100 even sample = %g, want ~50 (not cheapest page, not 0.4-trimmed 57)", st.Median)
	}
	if pickListAmount(st) != st.Median {
		t.Fatalf("list amount %g must be the median", pickListAmount(st))
	}
}
