package bases

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type countingSearcher struct {
	calls      atomic.Int32
	status     int
	body       []byte
	lastPath   string
	searchBody []byte
	fetchBody  []byte
}

func (c *countingSearcher) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	c.calls.Add(1)
	c.lastPath = path
	st := c.status
	if st == 0 {
		st = 200
	}
	b := c.body
	if strings.Contains(path, "/search/") && c.searchBody != nil {
		b = c.searchBody
	}
	if strings.Contains(path, "/fetch/") && c.fetchBody != nil {
		b = c.fetchBody
	}
	if b == nil {
		if strings.Contains(path, "/search/") {
			b = []byte(`{"id":"q1","total":2,"result":["a","b"]}`)
		} else {
			b = []byte(`{"result":[{"listing":{"price":{"amount":6,"currency":"exalted"},"indexed":"2026-12-28T08:00:00Z"},"item":{"rarity":"Normal","ilvl":82,"explicitMods":[]}},{"listing":{"price":{"amount":8,"currency":"exalted"},"indexed":"2026-12-28T07:00:00Z"},"item":{"rarity":"Magic","ilvl":82,"explicitMods":["+1"]}}]}`)
		}
	}
	return st, b, nil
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

func TestDecideIncompletePageDoesNotQuoteCheapEnd(t *testing.T) {
	svc := NewService(t.TempDir())
	ids := make([]string, 10)
	for i := range ids {
		ids[i] = "c" + itoa(i)
	}
	cs := &countingSearcher{
		searchBody: []byte(`{"id":"q1","total":50,"result":["c0","c1","c2","c3","c4","c5","c6","c7","c8","c9"]}`),
		fetchBody:  []byte(`{"result":[{"listing":{"price":{"amount":1,"currency":"exalted"}},"item":{"rarity":"Normal","ilvl":82}}]}`),
	}
	ilvl := 82
	out := svc.Decide(context.Background(), cs, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: &ilvl},
	})
	if cs.calls.Load() != 1 {
		t.Fatalf("incomplete page must not fetch the cheap end, calls=%d", cs.calls.Load())
	}
	if out.Decision.ListPrice != "" {
		t.Fatalf("quoted cheap-end sample %s", out.Decision.ListPrice)
	}
	if out.Decision.Action == ActionPickupList {
		t.Fatal("must not list from an incomplete cheap page")
	}
	if !out.Decision.Insufficient {
		t.Fatal("expected insufficient representative listings")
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
