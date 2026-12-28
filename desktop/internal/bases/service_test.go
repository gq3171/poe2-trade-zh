package bases

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type countingSearcher struct {
	calls      atomic.Int32
	status     int
	descStatus int
	body       []byte
	lastPath   string
	searchBody []byte
	searchDesc []byte
	fetchBody  []byte
	fetchDesc  []byte
}

func isDescSort(body []byte) bool {
	return strings.Contains(string(body), `"price":"desc"`)
}

func (c *countingSearcher) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	c.calls.Add(1)
	c.lastPath = path
	st := c.status
	if st == 0 {
		st = 200
	}
	if strings.Contains(path, "/search/") && isDescSort(body) && c.descStatus != 0 {
		st = c.descStatus
	}
	b := c.body
	if strings.Contains(path, "/search/") {
		if isDescSort(body) && c.searchDesc != nil {
			b = c.searchDesc
		} else if c.searchBody != nil {
			b = c.searchBody
		}
	}
	if strings.Contains(path, "/fetch/") {
		if strings.Contains(path, "query=q-desc") && c.fetchDesc != nil {
			b = c.fetchDesc
		} else if c.fetchBody != nil {
			b = c.fetchBody
		}
	}
	if b == nil {
		if strings.Contains(path, "/search/") {
			b = []byte(`{"id":"q1","total":2,"result":["a","b"]}`)
		} else {
			b = []byte(`{"result":[{"listing":{"price":{"amount":6,"currency":"exalted"},"indexed":"2026-12-28T08:00:00Z"},"item":{"rarity":"Normal","ilvl":82,"explicitMods":[]}},{"listing":{"price":{"amount":8,"currency":"exalted"},"indexed":"2026-12-28T07:00:00Z"},"item":{"rarity":"Normal","ilvl":82,"explicitMods":[]}}]}`)
		}
	}
	return st, b, nil
}

func searchJSON(id string, total, n int, prefix string) []byte {
	ids := make([]string, n)
	for i := 0; i < n; i++ {
		ids[i] = `"` + prefix + itoa(i) + `"`
	}
	return []byte(`{"id":"` + id + `","total":` + itoa(total) + `,"result":[` + strings.Join(ids, ",") + `]}`)
}

func fetchJSON(rarity string, amounts []float64) []byte {
	parts := make([]string, 0, len(amounts))
	for _, a := range amounts {
		parts = append(parts, fmt.Sprintf(
			`{"listing":{"price":{"amount":%g,"currency":"exalted"},"indexed":"2026-12-28T08:00:00Z"},"item":{"rarity":%q,"ilvl":82,"explicitMods":[]}}`,
			a, rarity,
		))
	}
	return []byte(`{"result":[` + strings.Join(parts, ",") + `]}`)
}

func TestRadarServiceMakesZeroTrade2Calls(t *testing.T) {
	svc := NewService(t.TempDir())
	cs := &countingSearcher{}
	_ = svc.Radar(DefaultLeague)
	if cs.calls.Load() != 0 {
		t.Fatalf("radar must not use searcher, calls=%d", cs.calls.Load())
	}
	resp := svc.Radar(DefaultLeague)
	if resp.Trade2Calls != 0 || resp.Recommendation.ListPrice != "" {
		t.Fatalf("%+v", resp.Recommendation)
	}
}

func TestDecideUsesCacheAndSkipsTrade2(t *testing.T) {
	svc := NewService(t.TempDir())
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }
	svc.cache.Put(Quote{
		League: DefaultLeague, BaseEN: "Heavy Belt", BaseTW: "重革腰帶", Ilvl: 82, IlvlMin: 82, Sockets: 0,
		SampleCount: 5, Median: 9, Lowest: 6, P25: 8, Currency: "exalted", CurrencyTW: "崇高石",
		FetchedAt: svc.now(),
	})
	cs := &countingSearcher{}
	ilvl := 82
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: &ilvl},
	})
	if cs.calls.Load() != 0 {
		t.Fatalf("cache hit still queried Trade2 %d times", cs.calls.Load())
	}
	if !out.Decision.UsedCache || out.Trade2Calls != 0 {
		t.Fatalf("decision %+v", out.Decision)
	}
	if out.Decision.ListAmount != 8 && out.Decision.ListAmount != 9 {
		t.Fatalf("list amount %g", out.Decision.ListAmount)
	}
}

func TestDecideCacheDoesNotReuseOtherSocketCount(t *testing.T) {
	svc := NewService(t.TempDir())
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }
	svc.cache.Put(Quote{
		League: DefaultLeague, BaseEN: "Heavy Belt", BaseTW: "重革腰帶", Ilvl: 82, IlvlMin: 82, Sockets: 2,
		SampleCount: 4, Median: 99, Lowest: 80, P25: 90, Currency: "exalted", CurrencyTW: "崇高石",
		FetchedAt: svc.now(),
	})
	cs := &countingSearcher{}
	ilvl := 82
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: &ilvl, Sockets: 0},
	})
	if cs.calls.Load() == 0 {
		t.Fatal("0-socket item must not reuse 2-socket cache")
	}
	if out.Decision.UsedCache {
		t.Fatal("used 2-socket cache for 0-socket item")
	}
	if out.Decision.ListAmount >= 80 {
		t.Fatalf("reused 2-socket list price %g", out.Decision.ListAmount)
	}
}

func TestDecideQueriesTrade2WhenNoCache(t *testing.T) {
	svc := NewService(t.TempDir())
	cs := &countingSearcher{}
	ilvl := 82
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: &ilvl},
	})
	if cs.calls.Load() != 2 {
		t.Fatalf("want search+fetch, got %d", cs.calls.Load())
	}
	if out.Decision.Action != ActionPickupList {
		t.Fatalf("action = %q %+v", out.Decision.Action, out.Decision)
	}
	if out.Decision.ListAmount < 6 || out.Decision.ListAmount > 8 {
		t.Fatalf("price %g outside samples", out.Decision.ListAmount)
	}
}

func TestDecideSuppliedListingsSkipTrade2(t *testing.T) {
	svc := NewService(t.TempDir())
	cs := &countingSearcher{}
	ilvl := 82
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", Ilvl: &ilvl},
		Listings: []Listing{
			{Amount: 5, Currency: "exalted", Rarity: "Normal", Ilvl: 82},
			{Amount: 7, Currency: "exalted", Rarity: "Normal", Ilvl: 82},
			{Amount: 9, Currency: "exalted", Rarity: "Magic", ExplicitN: 1, Ilvl: 82},
		},
	})
	if cs.calls.Load() != 0 {
		t.Fatalf("supplied listings still queried Trade2")
	}
	if out.Decision.ListAmount < 5 || out.Decision.ListAmount > 9 {
		t.Fatalf("price %g", out.Decision.ListAmount)
	}
}

func TestDecideDropsOtherIlvlFromSuppliedListings(t *testing.T) {
	svc := NewService(t.TempDir())
	ilvl := 82
	out := svc.Decide(context.Background(), nil, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", Ilvl: &ilvl},
		Listings: []Listing{
			{Amount: 5, Currency: "exalted", Rarity: "Normal", Ilvl: 70},
			{Amount: 40, Currency: "exalted", Rarity: "Normal", Ilvl: 82},
		},
	})
	if out.Decision.ListPrice != "" {
		t.Fatalf("must not price from mixed ilvl: %s", out.Decision.ListPrice)
	}
	if out.Decision.Action == ActionPickupList {
		t.Fatal("one exact listing is not enough to list")
	}
}

func TestDecide429UsesStaleCache(t *testing.T) {
	svc := NewService(t.TempDir())
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }
	svc.cache.Put(Quote{
		League: DefaultLeague, BaseEN: "Heavy Belt", BaseTW: "重革腰帶", Ilvl: 82, IlvlMin: 82, Sockets: 0,
		SampleCount: 4, Median: 11, Lowest: 8, P25: 10, CurrencyTW: "崇高石",
		FetchedAt: svc.now().Add(-30 * time.Minute),
	})
	cs := &countingSearcher{status: 429, body: []byte(`{"error":{"message":"Rate limit exceeded"}}`)}
	ilvl := 82
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League:  DefaultLeague,
		Refresh: true,
		Item:    Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", Ilvl: &ilvl},
	})
	if cs.calls.Load() < 1 {
		t.Fatal("expected a Trade2 attempt")
	}
	if !out.Decision.RateLimited || !out.Decision.UsedCache {
		t.Fatalf("decision %+v", out.Decision)
	}
	if out.Decision.ListPrice == "" {
		t.Fatal("429 should reuse cached sample price")
	}
}

func TestDecide429WithoutCacheDoesNotInvent(t *testing.T) {
	svc := NewService(t.TempDir())
	cs := &countingSearcher{status: 429, body: []byte(`{"error":{"message":"Rate limit exceeded"}}`)}
	ilvl := 82
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "符鍛重革腰帶", EnBaseType: "Runeforged Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", Ilvl: &ilvl},
	})
	if out.Decision.ListPrice != "" {
		t.Fatalf("invented %s", out.Decision.ListPrice)
	}
	if out.Decision.Action != ActionWait {
		t.Fatalf("action = %q", out.Decision.Action)
	}
}

func TestDecideHTTP500DoesNotVendor(t *testing.T) {
	svc := NewService(t.TempDir())
	cs := &countingSearcher{status: 500, body: []byte(`{"error":{"message":"upstream"}}`)}
	ilvl := 12
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "粗製弓", EnBaseType: "Crude Bow", Rarity: "Normal", ItemClass: "弓", TradeCategory: "weapon.bow", Ilvl: &ilvl},
	})
	if out.Decision.Action == ActionVendor {
		t.Fatalf("500 must not vendor: %+v", out.Decision)
	}
	if out.Decision.Action != ActionWait {
		t.Fatalf("action = %q", out.Decision.Action)
	}
	if !out.Decision.QueryFailed {
		t.Fatal("expected queryFailed")
	}
}

func TestRadarUsesFreshCachedQuotesWithoutTrade2(t *testing.T) {
	svc := NewService(t.TempDir())
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }
	svc.cache.Put(Quote{
		League: DefaultLeague, BaseEN: "Heavy Belt", BaseTW: "重革腰帶", Ilvl: 82, IlvlMin: 82, Sockets: 0,
		SampleCount: 6, Median: 8, Lowest: 5, Currency: "exalted", CurrencyTW: "崇高石",
		FetchedAt: svc.now(),
	})
	resp := svc.Radar(DefaultLeague)
	if resp.Trade2Calls != 0 {
		t.Fatalf("radar queried Trade2: %d", resp.Trade2Calls)
	}
	if resp.Recommendation.Action != ActionPickupList {
		t.Fatalf("action = %q", resp.Recommendation.Action)
	}
	if !strings.Contains(resp.Recommendation.ListPrice, "崇高石") {
		t.Fatalf("price = %q", resp.Recommendation.ListPrice)
	}
}

func TestDecideLargeMarketQuotesBothPriceEnds(t *testing.T) {
	svc := NewService(t.TempDir())
	cheap := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	dear := []float64{91, 92, 93, 94, 95, 96, 97, 98, 99, 100}
	cs := &countingSearcher{
		searchBody: searchJSON("q-asc", 51, 50, "c"),
		searchDesc: searchJSON("q-desc", 51, 50, "d"),
		fetchBody:  fetchJSON("Normal", cheap),
		fetchDesc:  fetchJSON("Normal", dear),
	}
	ilvl := 82
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: &ilvl},
	})
	if cs.calls.Load() != 4 {
		t.Fatalf("large market should be 2 searches + 2 fetches, calls=%d", cs.calls.Load())
	}
	if out.Decision.Insufficient || strings.Contains(out.Decision.SummaryTW, "可比掛單不足") || strings.Contains(out.Decision.EvidenceNoteTW, "可比掛單不足") {
		t.Fatalf("large market must not be called thin: %+v", out.Decision)
	}
	if out.Decision.ListPrice == "" || out.Decision.Action != ActionPickupList {
		t.Fatalf("should quote from both ends: %+v", out.Decision)
	}
	if out.Decision.ListAmount < 45 || out.Decision.ListAmount > 55 {
		t.Fatalf("both-end median = %g, want ~50 not the cheap page", out.Decision.ListAmount)
	}
	if !out.Decision.WideMarket {
		t.Fatal("expected wideMarket")
	}
}

func TestDecideWideMarketMissingEndDoesNotSayThin(t *testing.T) {
	svc := NewService(t.TempDir())
	cs := &countingSearcher{
		searchBody: searchJSON("q-asc", 5000, 50, "c"),
		searchDesc: searchJSON("q-desc", 5000, 0, "d"),
		fetchBody:  fetchJSON("Normal", []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}),
	}
	ilvl := 82
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "重革腰帶", EnBaseType: "High Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: &ilvl},
	})
	joined := out.Decision.TitleTW + out.Decision.SummaryTW + out.Decision.EvidenceNoteTW
	if out.Decision.Insufficient || out.Decision.TitleTW == "可比掛單不足，不報價" {
		t.Fatalf("large market must not be called thin: %+v", out.Decision)
	}
	if !strings.Contains(joined, "不是可比掛單不足") {
		t.Fatalf("should say the market is not thin: %s", joined)
	}
	if out.Decision.ListPrice != "" {
		t.Fatalf("must not quote cheap end only: %s", out.Decision.ListPrice)
	}
	if !out.Decision.EndsMissing {
		t.Fatalf("expected endsMissing, got %+v", out.Decision)
	}
}

func TestDecideCacheDoesNotReuseOtherRarity(t *testing.T) {
	svc := NewService(t.TempDir())
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }
	svc.cache.Put(Quote{
		League: DefaultLeague, BaseEN: "Heavy Belt", BaseTW: "重革腰帶",
		Rarity: "Normal", Ilvl: 82, IlvlMin: 82, Sockets: 0,
		SampleCount: 6, Median: 13, Lowest: 10, P25: 12, Currency: "exalted", CurrencyTW: "崇高石",
		FetchedAt: svc.now(),
	})
	cs := &countingSearcher{
		fetchBody: fetchJSON("Magic", []float64{40, 43, 46}),
	}
	ilvl := 82
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Magic", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: &ilvl},
	})
	if cs.calls.Load() == 0 {
		t.Fatal("magic item reused the normal cache")
	}
	if out.Decision.UsedCache {
		t.Fatal("used normal cache for a magic base")
	}
	if out.Decision.ListAmount < 40 || out.Decision.ListAmount > 46 {
		t.Fatalf("magic quote %g, want ~43 not the cached 13", out.Decision.ListAmount)
	}

	svc2 := NewService(t.TempDir())
	svc2.now = svc.now
	svc2.cache.Put(Quote{
		League: DefaultLeague, BaseEN: "Heavy Belt", BaseTW: "重革腰帶",
		Rarity: "Magic", Ilvl: 82, IlvlMin: 82, Sockets: 0,
		SampleCount: 6, Median: 43, Lowest: 40, P25: 42, Currency: "exalted", CurrencyTW: "崇高石",
		FetchedAt: svc2.now(),
	})
	cs2 := &countingSearcher{}
	out2 := svc2.Decide(context.Background(), cs2, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: &ilvl},
	})
	if cs2.calls.Load() == 0 {
		t.Fatal("normal item reused the magic cache")
	}
	if out2.Decision.ListAmount >= 40 {
		t.Fatalf("reused magic list price %g", out2.Decision.ListAmount)
	}
}

func TestRadarIgnoresOldBandCacheKeys(t *testing.T) {
	svc := NewService(t.TempDir())
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }
	svc.cache.Put(Quote{
		Key:    "conquerors of wraeclast|heavy belt|82",
		League: DefaultLeague, BaseEN: "Heavy Belt", BaseTW: "重革腰帶",
		IlvlMin: 82, Ilvl: 0, SampleCount: 6, Median: 50, Lowest: 20, CurrencyTW: "崇高石",
		FetchedAt: svc.now(),
	})
	resp := svc.Radar(DefaultLeague)
	if resp.Recommendation.Action == ActionPickupList {
		t.Fatalf("old band quote shown as exact price: %+v", resp.Recommendation)
	}
	if strings.Contains(resp.Recommendation.TitleTW, "50") || strings.Contains(resp.Recommendation.ListPrice, "50") {
		t.Fatal("old level-band quote leaked into radar")
	}
}

func TestDecideRareDoesNotSearch(t *testing.T) {
	svc := NewService(t.TempDir())
	cs := &countingSearcher{}
	ilvl := 81
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "瓦爾裹手", EnBaseType: "Vaal Gauntlets", Rarity: "Rare", ItemClass: "手套", TradeCategory: "armour.gloves", Ilvl: &ilvl},
	})
	if cs.calls.Load() != 0 {
		t.Fatalf("rare must not query Trade2 as a base, calls=%d", cs.calls.Load())
	}
	if out.Decision.Action != ActionNotBase {
		t.Fatalf("action = %q", out.Decision.Action)
	}
}
