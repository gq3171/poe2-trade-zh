package buypick

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"poe2-price-checker/internal/tradeq"
)

func TestParseChestSpiritLife(t *testing.T) {
	p := ParseNeed("要一件有精魂和生命的胸甲")
	if p.Category != "armour.chest" {
		t.Fatalf("category %s", p.Category)
	}
	var hasSpirit, hasLife bool
	for _, st := range p.Stats {
		if strings.Contains(st.TW, "精魂") || strings.Contains(st.EN, "Spirit") {
			hasSpirit = true
		}
		if strings.Contains(st.TW, "生命") || strings.Contains(st.EN, "Life") {
			hasLife = true
		}
		if st.ID == "" {
			t.Fatalf("stat missing id %+v", st)
		}
	}
	if !hasSpirit || !hasLife {
		t.Fatalf("stats %+v slang %v", p.Stats, p.SlangUsed)
	}
}

func TestSlangMatchesExtensionFile(t *testing.T) {
	ext := filepath.Join("..", "..", "..", "extension", "features_v130.js")
	b, err := os.ReadFile(ext)
	if err != nil {
		t.Skip("extension file not present")
	}
	src := string(b)
	for _, row := range slangAliases {
		if len(row.Aliases) == 0 {
			continue
		}
		if !strings.Contains(src, row.Aliases[0]) {
			t.Errorf("extension slang missing %q — do not rebuild a new dictionary", row.Aliases[0])
		}
	}
}

func TestPickCheapestListing(t *testing.T) {
	p := ParseNeed("要一件有精魂和生命的胸甲")
	listings := []tradeq.Listing{
		{Amount: 40, Currency: "exalted", Account: "SellerB", TypeLine: "Vaal Cuirass"},
		{Amount: 18, Currency: "exalted", Account: "SellerA", TypeLine: "Vaal Cuirass"},
		{Amount: 22, Currency: "exalted", Account: "SellerC", TypeLine: "Vaal Cuirass"},
	}
	d := PickFromListings(p, listings, 1, tradeqFlags{})
	if d.Action != ActionBuy {
		t.Fatalf("action %s", d.Action)
	}
	if d.Amount != 18 || d.Account != "SellerA" {
		t.Fatalf("picked %+v", d)
	}
	if tradeq.UserJudgmentPhrase(d.SummaryTW) {
		t.Fatalf("left judgment %s", d.SummaryTW)
	}
}

func TestPickNoListingsWaits(t *testing.T) {
	p := ParseNeed("要一件有精魂和生命的胸甲")
	d := PickFromListings(p, nil, 1, tradeqFlags{})
	if d.Action != ActionWait {
		t.Fatalf("action %s", d.Action)
	}
	if d.PriceTW != "" {
		t.Fatalf("invented %s", d.PriceTW)
	}
}

func TestQueryCap(t *testing.T) {
	if MaxQueries != 4 {
		t.Fatalf("cap %d", MaxQueries)
	}
	calls := 0
	searcher := tradeDoFunc(func(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
		calls++
		return 200, []byte(`{"id":"q","total":0,"result":[]}`), nil
	})
	d := Run(context.Background(), searcher, Request{Text: "要一件有精魂和生命的胸甲"})
	if calls > MaxQueries {
		t.Fatalf("calls %d > cap", calls)
	}
	if d.QueryCount > MaxQueries {
		t.Fatalf("queryCount %d", d.QueryCount)
	}
}

type tradeDoFunc func(ctx context.Context, method, path string, body []byte) (int, []byte, error)

func (f tradeDoFunc) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	return f(ctx, method, path, body)
}

func TestEmptyNeedDoesNotSearch(t *testing.T) {
	p := ParseNeed("")
	d := PickFromListings(p, nil, 0, tradeqFlags{})
	if d.Action != ActionWait {
		t.Fatalf("action %s", d.Action)
	}
}

func TestParseBudgetDoesNotBecomeBase(t *testing.T) {
	p := ParseNeed("要一件有精魂和生命的胸甲，最高 20 崇高石")
	if p.Category != "armour.chest" {
		t.Fatalf("category %s", p.Category)
	}
	if p.BaseEN == "Exalted Orb" || strings.Contains(strings.ToLower(p.BaseEN), "exalted") {
		t.Fatalf("budget became base %q", p.BaseEN)
	}
	if p.MaxAmount != 20 || p.MaxCurrency != "崇高石" {
		t.Fatalf("budget %+v", p)
	}
	var hasSpirit, hasLife bool
	for _, st := range p.Stats {
		if strings.Contains(st.TW, "精魂") || strings.Contains(st.EN, "Spirit") {
			hasSpirit = true
		}
		if strings.Contains(st.TW, "生命") || strings.Contains(st.EN, "Life") {
			hasLife = true
		}
	}
	if !hasSpirit || !hasLife {
		t.Fatalf("stats %+v", p.Stats)
	}
}

func TestParseDivineBudgetKeepsCurrency(t *testing.T) {
	p := ParseNeed("要一件胸甲，最高 2 神聖石")
	if p.MaxAmount != 2 || p.MaxCurrency != "神聖石" {
		t.Fatalf("budget %g %s", p.MaxAmount, p.MaxCurrency)
	}
	body, err := BuildQuery(p, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := string(body)
	if !strings.Contains(s, `"option":"divine"`) && !strings.Contains(s, `"option": "divine"`) {
		t.Fatalf("price missing divine: %s", s)
	}
}

func TestMixedCurrenciesDoNotCompareRaw(t *testing.T) {
	p := ParseNeed("要一件胸甲")
	listings := []tradeq.Listing{
		{Amount: 1, Currency: "divine", Account: "A", TypeLine: "Vaal Cuirass"},
		{Amount: 30, Currency: "exalted", Account: "B", TypeLine: "Vaal Cuirass"},
	}
	d := PickFromListings(p, listings, 1, tradeqFlags{})
	if d.Action == ActionBuy && d.Amount == 1 && d.Currency != "神聖石" {
		t.Fatalf("picked 1 divine as cheaper than 30 exalt: %+v", d)
	}
	if d.Action == ActionBuy && strings.Contains(d.SummaryTW+strings.Join(d.Reasons, ""), "在 0 筆") {
		t.Fatalf("invented comparison from 0 priced: %s", d.SummaryTW)
	}
	if d.Action != ActionWait {
		t.Fatalf("want wait on mixed currencies, got %s %s", d.Action, d.SummaryTW)
	}
}

func TestUnintelligibleDoesNotSearch(t *testing.T) {
	calls := 0
	searcher := tradeDoFunc(func(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
		calls++
		return 200, []byte(`{"id":"q","total":0,"result":[]}`), nil
	})
	d := Run(context.Background(), searcher, Request{Text: "asdf qwer zxcv"})
	if calls != 0 {
		t.Fatalf("searched unintelligible request %d times", calls)
	}
	if d.Action != ActionWait {
		t.Fatalf("action %s", d.Action)
	}
}

func TestRelaxDoesNotDropRequestedMods(t *testing.T) {
	p := ParseNeed("要一件有精魂和生命的胸甲")
	if len(p.Stats) < 2 {
		t.Fatalf("need two stats %+v", p.Stats)
	}
	b0, _ := BuildQuery(p, 0)
	b2, _ := BuildQuery(p, 2)
	for _, st := range p.Stats {
		if st.ID == "" {
			continue
		}
		if !strings.Contains(string(b0), st.ID) || !strings.Contains(string(b2), st.ID) {
			t.Fatalf("relax dropped %s: %s / %s", st.ID, b0, b2)
		}
	}
}
