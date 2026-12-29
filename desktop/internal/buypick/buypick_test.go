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
