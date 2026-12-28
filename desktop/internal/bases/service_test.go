package bases

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type countingSearcher struct {
	calls      atomic.Int32
	status     int
	descStatus int
	failOnCall int32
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
	ncall := c.calls.Add(1)
	c.lastPath = path
	if c.failOnCall > 0 && ncall == c.failOnCall {
		return 429, []byte(`{"error":{"message":"Rate limit exceeded"}}`), nil
	}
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

type pricedRow struct {
	id       string
	amount   float64
	currency string
}

type marketSearcher struct {
	calls             atomic.Int32
	pageSize          int
	rows              []pricedRow
	omitDear          bool
	ignorePriceFilter bool
	status            int
	failOnCall        int32
	capTotal          int
	equiv             CurrencyRates
}

func (m *marketSearcher) tradeFx() CurrencyRates {
	if m.equiv.DivineToExalted > 0 || m.equiv.ChaosToExalted > 0 || len(m.equiv.Extra) > 0 {
		return m.equiv
	}
	return defaultRates()
}

func (m *marketSearcher) page() int {
	if m.pageSize > 0 {
		return m.pageSize
	}
	return 50
}

func parseTradePriceFilter(body []byte) (min, max float64, option string, desc bool) {
	var wrap struct {
		Query struct {
			Filters struct {
				Trade struct {
					Filters struct {
						Price *struct {
							Min    *float64 `json:"min"`
							Max    *float64 `json:"max"`
							Option string   `json:"option"`
						} `json:"price"`
					} `json:"filters"`
				} `json:"trade_filters"`
			} `json:"filters"`
		} `json:"query"`
		Sort struct {
			Price string `json:"price"`
		} `json:"sort"`
	}
	_ = json.Unmarshal(body, &wrap)
	if p := wrap.Query.Filters.Trade.Filters.Price; p != nil {
		if p.Min != nil {
			min = *p.Min
		}
		if p.Max != nil {
			max = *p.Max
		}
		option = p.Option
	}
	return min, max, option, wrap.Sort.Price == "desc"
}

func (m *marketSearcher) matching(min, max float64, option string) []pricedRow {
	out := make([]pricedRow, 0, len(m.rows))
	wantCur := ""
	if strings.TrimSpace(option) != "" {
		wantCur = currencyID(option)
	}
	for _, r := range m.rows {
		if wantCur != "" && currencyID(r.currency) != wantCur {
			continue
		}
		ex, ok := toExalted(r.amount, r.currency, m.tradeFx())
		if !ok {
			if wantCur != "" && currencyID(r.currency) == wantCur {
				ex = r.amount
				ok = true
			} else if min <= 0 && max <= 0 && wantCur == "" {
				out = append(out, r)
				continue
			}
		}
		if !ok {
			continue
		}
		if min > 0 && ex < min {
			continue
		}
		if max > 0 && ex > max {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (m *marketSearcher) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	ncall := m.calls.Add(1)
	if m.failOnCall > 0 && ncall == m.failOnCall {
		return 429, []byte(`{"error":{"message":"Rate limit exceeded"}}`), nil
	}
	if m.status != 0 && m.status != 200 {
		return m.status, []byte(`{"error":{"message":"upstream"}}`), nil
	}
	if strings.Contains(path, "/search/") {
		min, max, option, desc := parseTradePriceFilter(body)
		if m.ignorePriceFilter {
			min, max, option = 0, 0, ""
		}
		matched := m.matching(min, max, option)
		n := len(matched)
		if m.capTotal > 0 && n > m.capTotal {
			n = m.capTotal
		}
		page := m.page()
		ids := make([]string, 0, page)
		if desc {
			for i := n - 1; i >= 0 && len(ids) < page; i-- {
				ids = append(ids, matched[i].id)
			}
			if m.omitDear {
				ids = nil
			}
		} else {
			for i := 0; i < n && len(ids) < page; i++ {
				ids = append(ids, matched[i].id)
			}
		}
		quoted := make([]string, len(ids))
		for i, id := range ids {
			quoted[i] = `"` + id + `"`
		}
		qid := "q-asc"
		if desc {
			qid = "q-desc"
		} else if min > 0 || max > 0 {
			qid = "q-win"
		}
		return 200, []byte(`{"id":"` + qid + `","total":` + itoa(n) + `,"result":[` + strings.Join(quoted, ",") + `]}`), nil
	}
	if strings.Contains(path, "/fetch/") {
		raw := path
		if i := strings.Index(raw, "/fetch/"); i >= 0 {
			raw = raw[i+len("/fetch/"):]
		}
		if i := strings.Index(raw, "?"); i >= 0 {
			raw = raw[:i]
		}
		want := map[string]pricedRow{}
		for _, r := range m.rows {
			want[r.id] = r
		}
		parts := []string{}
		for _, id := range strings.Split(raw, ",") {
			r, ok := want[id]
			if !ok {
				continue
			}
			parts = append(parts, fmt.Sprintf(
				`{"listing":{"price":{"amount":%g,"currency":%q},"indexed":"2026-12-28T08:00:00Z"},"item":{"rarity":"Normal","ilvl":82,"explicitMods":[]}}`,
				r.amount, r.currency,
			))
		}
		return 200, []byte(`{"result":[` + strings.Join(parts, ",") + `]}`), nil
	}
	return 404, nil, nil
}

func lognormalMarket(n int, median, sigma float64) []pricedRow {
	rows := make([]pricedRow, n)
	for i := 0; i < n; i++ {
		p := (float64(i) + 0.5) / float64(n)
		z := 4 * (p - 0.5)
		price := round2(median * math.Exp(sigma*z))
		if price < 0.1 {
			price = 0.1
		}
		rows[i] = pricedRow{id: "id" + itoa(i), amount: price, currency: "exalted"}
	}
	return rows
}

func decideHeavyBelt(svc *Service, s Searcher) DecideResponse {
	return decideHeavyBeltRates(svc, s, CurrencyRates{})
}

func decideHeavyBeltRates(svc *Service, s Searcher, rates CurrencyRates) DecideResponse {
	ilvl := 82
	return svc.Decide(context.Background(), s, DecideRequest{
		League: DefaultLeague,
		Item:   Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: &ilvl},
		Rates:  rates,
	})
}

func stepTailMarket(heads []pricedRow, tailFrom, tailTo float64, total int) []pricedRow {
	used := len(heads)
	rows := append([]pricedRow(nil), heads...)
	var steps []float64
	for p := tailFrom; p <= tailTo+1e-9; p += 0.5 {
		steps = append(steps, round2(p))
	}
	remain := total - used
	if remain < 0 || len(steps) == 0 {
		return rows
	}
	base := remain / len(steps)
	extra := remain % len(steps)
	id := used
	for i, p := range steps {
		n := base
		if i < extra {
			n++
		}
		for j := 0; j < n; j++ {
			rows = append(rows, pricedRow{id: "id" + itoa(id), amount: p, currency: "exalted"})
			id++
		}
	}
	return rows
}

func stackedMarket(ns []int, prices []float64) []pricedRow {
	n := 0
	for _, c := range ns {
		n += c
	}
	rows := make([]pricedRow, 0, n)
	id := 0
	for i, c := range ns {
		p := prices[i]
		for j := 0; j < c; j++ {
			rows = append(rows, pricedRow{id: "id" + itoa(id), amount: p, currency: "exalted"})
			id++
		}
	}
	return rows
}

func mustNotLabelMedian(t *testing.T, out DecideResponse, bad float64) {
	t.Helper()
	joined := out.Decision.TitleTW + out.Decision.SummaryTW + out.Decision.EvidenceNoteTW
	if out.Decision.ListPrice != "" && (out.Decision.ListAmount > bad*0.9 && out.Decision.ListAmount < bad*1.1) {
		t.Fatalf("quoted upper bound %g as 中位: %+v", out.Decision.ListAmount, out.Decision)
	}
	if strings.Contains(joined, "中位 "+formatPrice(bad, "崇高石")) {
		t.Fatalf("labelled %g as 中位: %s", bad, joined)
	}
	if out.Decision.MiddleSampled && out.Decision.ListAmount > bad*0.5 {
		t.Fatalf("middle sample must not sit on the expensive pile: %+v", out.Decision)
	}
}

func TestDecideSkewedMarketSamplesMiddleNotEnds(t *testing.T) {
	svc := NewService(t.TempDir())
	ms := &marketSearcher{pageSize: 50, rows: lognormalMarket(1000, 5, 1.6)}
	trueMed := ms.rows[500].amount
	out := decideHeavyBelt(svc, ms)
	if ms.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d, want <= %d", ms.calls.Load(), maxDecideCalls)
	}
	if out.Decision.Insufficient || out.Decision.TitleTW == "可比掛單不足，不報價" {
		t.Fatalf("large market must not be called thin: %+v", out.Decision)
	}
	if !out.Decision.MiddleSampled || !out.Decision.WideMarket {
		t.Fatalf("expected middle sample on a wide market: %+v", out.Decision)
	}
	if out.Decision.ListPrice == "" {
		t.Fatalf("middle sample should quote a median: %+v", out.Decision)
	}
	if out.Decision.ListAmount < trueMed*0.5 || out.Decision.ListAmount > trueMed*2 {
		t.Fatalf("quoted %g, true median ~%g; blend of ends would be ~20+", out.Decision.ListAmount, trueMed)
	}
	if strings.Contains(out.Decision.EvidenceNoteTW, "低價與高價兩端") {
		t.Fatalf("must not describe a blend of ends as the median: %s", out.Decision.EvidenceNoteTW)
	}
}

func TestDecideFlatMarketWithHighTailSamplesMiddle(t *testing.T) {
	svc := NewService(t.TempDir())
	rows := make([]pricedRow, 500)
	for i := 0; i < 500; i++ {
		price := 4.5
		if i >= 400 {
			price = 80 + float64(i-400)
		} else if i < 50 {
			price = 1 + float64(i)*0.05
		}
		rows[i] = pricedRow{id: "id" + itoa(i), amount: round2(price), currency: "exalted"}
	}
	ms := &marketSearcher{pageSize: 50, rows: rows}
	out := decideHeavyBelt(svc, ms)
	if ms.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d, want <= %d", ms.calls.Load(), maxDecideCalls)
	}
	if out.Decision.ListAmount < 3 || out.Decision.ListAmount > 8 {
		t.Fatalf("quoted %g, true median ~4.5; page-end blend would be ~26", out.Decision.ListAmount)
	}
	if !out.Decision.MiddleSampled {
		t.Fatalf("expected middle sample: %+v", out.Decision)
	}
}

func TestDecideMixedCurrencyConvertsDearEnd(t *testing.T) {
	svc := NewService(t.TempDir())
	rows := make([]pricedRow, 500)
	for i := 0; i < 500; i++ {
		ex := 2.0 + float64(i)*0.01
		if i >= 250 {
			rows[i] = pricedRow{id: "id" + itoa(i), amount: ex / 370, currency: "divine"}
		} else {
			rows[i] = pricedRow{id: "id" + itoa(i), amount: round2(ex), currency: "exalted"}
		}
	}
	live := CurrencyRates{DivineToExalted: 370, ChaosToExalted: 16}
	ms := &marketSearcher{pageSize: 50, rows: rows, equiv: live}
	out := decideHeavyBeltRates(svc, ms, live)
	if ms.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d", ms.calls.Load())
	}
	if out.Decision.ListPrice == "" {
		t.Fatalf("must not drop the divine end and refuse/quote cheap only: %+v", out.Decision)
	}
	if out.Decision.ListAmount <= 2.2 {
		t.Fatalf("quoted %g; dropping divine leaves only the cheap exalted end (~2)", out.Decision.ListAmount)
	}
}

func TestDecideSymmetricEndsAreNotQuotedAsMedian(t *testing.T) {
	svc := NewService(t.TempDir())
	cs := &countingSearcher{
		searchBody: searchJSON("q-asc", 51, 50, "c"),
		searchDesc: searchJSON("q-desc", 51, 50, "d"),
		fetchBody:  fetchJSON("Normal", []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}),
		fetchDesc:  fetchJSON("Normal", []float64{91, 92, 93, 94, 95, 96, 97, 98, 99, 100}),
	}
	out := decideHeavyBelt(svc, cs)
	if cs.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d", cs.calls.Load())
	}
	if out.Decision.ListAmount >= 45 && out.Decision.ListAmount <= 55 {
		t.Fatalf("blended cheap+dear as median %g; Trade2 did not sample the middle", out.Decision.ListAmount)
	}
	if out.Decision.ListPrice != "" && !out.Decision.MiddleSampled {
		t.Fatalf("must not quote a median without a middle sample: %+v", out.Decision)
	}
	if out.Decision.Insufficient || out.Decision.TitleTW == "可比掛單不足，不報價" {
		t.Fatalf("large market must not be called thin: %+v", out.Decision)
	}
	joined := out.Decision.TitleTW + out.Decision.SummaryTW + out.Decision.EvidenceNoteTW
	if out.Decision.ListPrice == "" && !strings.Contains(joined, "不是中位") && !strings.Contains(joined, "中段") {
		t.Fatalf("without a middle sample, say so: %s", joined)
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
	if !out.Decision.RangeOnly && !out.Decision.EndsMissing {
		t.Fatalf("expected rangeOnly or endsMissing, got %+v", out.Decision)
	}
	if cs.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d, want <= %d", cs.calls.Load(), maxDecideCalls)
	}
}

func TestDecideRangeFallbackConvertsDearDivine(t *testing.T) {
	svc := NewService(t.TempDir())
	rows := make([]pricedRow, 200)
	for i := 0; i < 200; i++ {
		if i < 100 {
			rows[i] = pricedRow{id: "id" + itoa(i), amount: 1 + float64(i)*0.01, currency: "exalted"}
		} else {
			rows[i] = pricedRow{id: "id" + itoa(i), amount: 1 + float64(i-100)*0.01, currency: "divine"}
		}
	}
	live := CurrencyRates{DivineToExalted: 370, ChaosToExalted: 16}
	ms := &marketSearcher{pageSize: 50, rows: rows, ignorePriceFilter: true, equiv: live}
	out := decideHeavyBeltRates(svc, ms, live)
	if out.Decision.ListPrice != "" {
		t.Fatalf("unfilterable market must not invent a median: %+v", out.Decision)
	}
	if out.Decision.Insufficient || out.Decision.TitleTW == "可比掛單不足，不報價" {
		t.Fatalf("must not be called thin: %+v", out.Decision)
	}
	joined := out.Decision.TitleTW + out.Decision.SummaryTW + out.Decision.EvidenceNoteTW
	if strings.Contains(joined, "2 崇高石") && !strings.Contains(joined, "區間") {
		t.Fatalf("must not quote only the cheap exalted end: %s", joined)
	}
	if !out.Decision.RangeOnly {
		t.Fatalf("expected rangeOnly, got %+v", out.Decision)
	}
	if ms.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d", ms.calls.Load())
	}
}

func TestDecideHighMedian40And150(t *testing.T) {
	for _, median := range []float64{40, 150} {
		svc := NewService(t.TempDir())
		ms := &marketSearcher{pageSize: 50, rows: lognormalMarket(5000, median, 1.6)}
		out := decideHeavyBelt(svc, ms)
		if ms.calls.Load() > maxDecideCalls {
			t.Fatalf("median %g calls = %d", median, ms.calls.Load())
		}
		if out.Decision.Insufficient || out.Decision.TitleTW == "可比掛單不足，不報價" {
			t.Fatalf("median %g called thin: %+v", median, out.Decision)
		}
		if out.Decision.ListPrice != "" {
			if !out.Decision.MiddleSampled {
				t.Fatalf("median %g quoted without a middle sample: %+v", median, out.Decision)
			}
			if out.Decision.ListAmount < median*0.5 || out.Decision.ListAmount > median*1.5 {
				t.Fatalf("median %g quoted %g (probe bound 92 is not the middle rank)", median, out.Decision.ListAmount)
			}
		} else {
			joined := out.Decision.TitleTW + out.Decision.SummaryTW + out.Decision.EvidenceNoteTW
			if strings.Contains(joined, "中位 92") || strings.Contains(out.Decision.EvidenceNoteTW, "中段樣本") && strings.Contains(joined, "92") {
				t.Fatalf("must not label 92.4 as the median when the middle rank was missed: %s", joined)
			}
			if !out.Decision.RangeOnly && !strings.Contains(joined, "中段") {
				t.Fatalf("median %g: say the middle was not sampled: %s", median, joined)
			}
		}
	}
}

func TestDecideLargeMiddleWindowIsNotCheapEdge(t *testing.T) {
	svc := NewService(t.TempDir())
	ms := &marketSearcher{pageSize: 50, rows: lognormalMarket(5000, 5, 1.6)}
	out := decideHeavyBelt(svc, ms)
	if ms.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d", ms.calls.Load())
	}
	if out.Decision.ListAmount > 0 && out.Decision.ListAmount < 3.5 {
		t.Fatalf("quoted cheap edge of a large window %g as the median", out.Decision.ListAmount)
	}
	if out.Decision.MiddleSampled && (out.Decision.ListAmount < 4 || out.Decision.ListAmount > 6.5) {
		t.Fatalf("middle sample %g should stay near 5, not the window cheap edge", out.Decision.ListAmount)
	}
	if out.Decision.ListPrice == "" && !out.Decision.RangeOnly {
		t.Fatalf("if the window does not fit a page, show a range not a fake median: %+v", out.Decision)
	}
}

func TestDecide429OnLaterProbeStops(t *testing.T) {
	svc := NewService(t.TempDir())
	ms := &marketSearcher{pageSize: 50, rows: lognormalMarket(1000, 5, 1.6), failOnCall: 4}
	out := decideHeavyBelt(svc, ms)
	if ms.calls.Load() != 4 {
		t.Fatalf("429 on 3rd probe must stop immediately, calls=%d", ms.calls.Load())
	}
	if out.Decision.ListPrice != "" {
		t.Fatalf("429 must not quote: %s", out.Decision.ListPrice)
	}
	if !out.Decision.RateLimited {
		t.Fatalf("expected rateLimited: %+v", out.Decision)
	}
}

func TestDecide429OnWindowSearchStops(t *testing.T) {
	svc := NewService(t.TempDir())
	ms := &marketSearcher{pageSize: 50, rows: lognormalMarket(1000, 5, 1.6), failOnCall: 5}
	out := decideHeavyBelt(svc, ms)
	if ms.calls.Load() != 5 {
		t.Fatalf("429 on window search must stop immediately, calls=%d", ms.calls.Load())
	}
	if out.Decision.ListPrice != "" {
		t.Fatalf("429 must not quote: %s", out.Decision.ListPrice)
	}
	if !out.Decision.RateLimited {
		t.Fatalf("expected rateLimited: %+v", out.Decision)
	}
}

func TestDecideMixedChaosMiddleUsesEquivalent(t *testing.T) {
	svc := NewService(t.TempDir())
	rows := lognormalMarket(1000, 5, 1.6)
	for i := range rows {
		if i%2 == 1 {
			rows[i].currency = "chaos"
			rows[i].amount = round2(rows[i].amount / 16)
		}
	}
	live := CurrencyRates{DivineToExalted: 370, ChaosToExalted: 16}
	ms := &marketSearcher{pageSize: 50, rows: rows, equiv: live}
	out := decideHeavyBeltRates(svc, ms, live)
	if ms.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d", ms.calls.Load())
	}
	if out.Decision.ListAmount > 50 {
		t.Fatalf("quoted %g; exalted-only option would miss chaos and quote ~105", out.Decision.ListAmount)
	}
	if out.Decision.MiddleSampled && (out.Decision.ListAmount < 2.5 || out.Decision.ListAmount > 10) {
		t.Fatalf("mixed chaos/exalted middle %g, want near 5", out.Decision.ListAmount)
	}
}

func TestDecideUnconvertedRegalIsNotMedian(t *testing.T) {
	svc := NewService(t.TempDir())
	rows := make([]pricedRow, 80)
	for i := 0; i < 80; i++ {
		rows[i] = pricedRow{id: "id" + itoa(i), amount: 5, currency: "regal"}
	}
	ms := &marketSearcher{pageSize: 50, rows: rows}
	out := decideHeavyBelt(svc, ms)
	if out.Decision.ListPrice != "" && out.Decision.MiddleSampled {
		t.Fatalf("unconverted regal must not be a median: %+v", out.Decision)
	}
}

func TestDecideBimodal20And250IsNotUpperBound(t *testing.T) {
	cases := []struct {
		ns      []int
		prices  []float64
		trueMed float64
	}{
		{[]int{600, 400}, []float64{20, 250}, 20},
		{[]int{3000, 2000}, []float64{20, 250}, 20},
		{[]int{600, 200, 200}, []float64{20, 100, 250}, 20},
	}
	for _, tc := range cases {
		svc := NewService(t.TempDir())
		ms := &marketSearcher{pageSize: 50, rows: stackedMarket(tc.ns, tc.prices)}
		out := decideHeavyBelt(svc, ms)
		if ms.calls.Load() > maxDecideCalls {
			t.Fatalf("%v calls = %d", tc.ns, ms.calls.Load())
		}
		mustNotLabelMedian(t, out, 250)
		if out.Decision.ListPrice != "" && out.Decision.ListAmount > 40 {
			t.Fatalf("%v quoted %g; true median %g", tc.ns, out.Decision.ListAmount, tc.trueMed)
		}
		joined := out.Decision.TitleTW + out.Decision.SummaryTW + out.Decision.EvidenceNoteTW
		if out.Decision.ListPrice == "" && !out.Decision.RangeOnly && !strings.Contains(joined, "中段") && !strings.Contains(joined, "不是中位") {
			t.Fatalf("%v: say the median was not obtained: %s", tc.ns, joined)
		}
	}
}

func TestWindowBelowMaxExcludesWinMin(t *testing.T) {
	if round2(1.5*0.999) != 1.5 {
		t.Fatal("expected round2(1.5*0.999) to collide with 1.5; the below probe must not rely on 0.1%")
	}
	for _, winMin := range []float64{0.1, 0.5, 1, 1.5, 2, 4.27, 4.75} {
		below := windowBelowMax(winMin)
		if below >= winMin {
			t.Fatalf("windowBelowMax(%g)=%g must be strictly less than winMin", winMin, below)
		}
	}
	if got := windowBelowMax(1.5); got != 1.49 {
		t.Fatalf("windowBelowMax(1.5)=%g, want 1.49", got)
	}
}

func TestDecideHalfStep7036DoesNotQuote1Point5(t *testing.T) {
	heads := stackedMarket(
		[]int{1181, 1277, 590, 388, 289},
		[]float64{0.1, 0.5, 1, 1.5, 2},
	)
	rows := stepTailMarket(heads, 2.5, 40, 7036)
	if len(rows) != 7036 {
		t.Fatalf("rows = %d, want 7036", len(rows))
	}
	svc := NewService(t.TempDir())
	ms := &marketSearcher{pageSize: 50, rows: rows}
	out := decideHeavyBelt(svc, ms)
	joined := out.Decision.TitleTW + out.Decision.SummaryTW + out.Decision.EvidenceNoteTW
	if strings.Contains(joined, "中位 "+formatPrice(1.5, "崇高石")) {
		t.Fatalf("double-counted winMin 1.5 as 中位; true median is 2: %s", joined)
	}
	if out.Decision.ListPrice != "" && out.Decision.ListAmount >= 1.4 && out.Decision.ListAmount < 1.7 {
		t.Fatalf("quoted %g as 中位; window of 1.5 ended before halfway rank 3518", out.Decision.ListAmount)
	}
	if ms.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d", ms.calls.Load())
	}
}

func TestDecideHalfStep4347DoesNotQuote1Point5(t *testing.T) {
	heads := stackedMarket(
		[]int{700, 800, 400, 239, 200},
		[]float64{0.1, 0.5, 1, 1.5, 2},
	)
	if n := 700 + 800 + 400 + 239; n != 2139 {
		t.Fatalf("listings <= 1.5 = %d, want 2139", n)
	}
	rows := stepTailMarket(heads, 2.5, 40, 4347)
	if len(rows) != 4347 {
		t.Fatalf("rows = %d, want 4347", len(rows))
	}
	svc := NewService(t.TempDir())
	ms := &marketSearcher{pageSize: 50, rows: rows}
	out := decideHeavyBelt(svc, ms)
	joined := out.Decision.TitleTW + out.Decision.SummaryTW + out.Decision.EvidenceNoteTW
	if strings.Contains(joined, "中位 "+formatPrice(1.5, "崇高石")) {
		t.Fatalf("quoted 1.5 as 中位; 2139 listings <= 1.5, halfway rank 2174, true median 2: %s", joined)
	}
	if out.Decision.ListPrice != "" && out.Decision.ListAmount >= 1.4 && out.Decision.ListAmount < 1.7 {
		t.Fatalf("quoted %g as 中位; 1.5 ended before the halfway rank", out.Decision.ListAmount)
	}
	if ms.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d", ms.calls.Load())
	}
}

type regalFirstFetchSearcher struct {
	inner   *marketSearcher
	fetches atomic.Int32
}

func (r *regalFirstFetchSearcher) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	st, resp, err := r.inner.TradeDo(ctx, method, path, body)
	if strings.Contains(path, "/fetch/") && r.fetches.Add(1) == 1 {
		resp = []byte(strings.Replace(string(resp), `"currency":"exalted"`, `"currency":"regal"`, 1))
	}
	return st, resp, err
}

func TestDecideRegalInFirstWindowIsNotMedian(t *testing.T) {
	svc := NewService(t.TempDir())
	inner := &marketSearcher{pageSize: 50, rows: lognormalMarket(1000, 5, 1.6)}
	out := decideHeavyBelt(svc, &regalFirstFetchSearcher{inner: inner})
	if inner.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d", inner.calls.Load())
	}
	if out.Decision.ListPrice != "" && strings.Contains(out.Decision.EvidenceNoteTW, "中位") {
		t.Fatalf("must not quote 中位 after dropping unconverted regal: %+v", out.Decision)
	}
	if out.Decision.MiddleSampled {
		t.Fatalf("first window had regal; later exalted-only sample is not a median: %+v", out.Decision)
	}
}

func TestDecideMissingLiveRatesMixedIsNotMedian(t *testing.T) {
	svc := NewService(t.TempDir())
	rows := lognormalMarket(1000, 5, 1.6)
	for i := range rows {
		rows[i].currency = "chaos"
		rows[i].amount = rows[i].amount / 10
	}
	site := CurrencyRates{DivineToExalted: 250, ChaosToExalted: 10}
	ms := &marketSearcher{pageSize: 50, rows: rows, equiv: site}
	out := decideHeavyBeltRates(svc, ms, CurrencyRates{})
	if out.Decision.ListPrice != "" && strings.Contains(out.Decision.EvidenceNoteTW, "中位") {
		t.Fatalf("mixed currency without live rates must not be labelled 中位: %+v", out.Decision)
	}
	if out.Decision.MiddleSampled {
		t.Fatalf("defaults must not convert chaos into a median: %+v", out.Decision)
	}
	if out.Decision.ListAmount > 6 {
		t.Fatalf("defaults 16 would quote ~7.6; got %g", out.Decision.ListAmount)
	}
}

func TestDecideLiveRates250And10NearTrueMedian(t *testing.T) {
	svc := NewService(t.TempDir())
	rows := lognormalMarket(1000, 5, 1.6)
	for i := range rows {
		if i%2 == 1 {
			rows[i].currency = "chaos"
			rows[i].amount = rows[i].amount / 10
		}
	}
	live := CurrencyRates{DivineToExalted: 250, ChaosToExalted: 10}
	ms := &marketSearcher{pageSize: 50, rows: rows, equiv: live}
	out := decideHeavyBeltRates(svc, ms, live)
	if ms.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d", ms.calls.Load())
	}
	if out.Decision.MiddleSampled && (out.Decision.ListAmount < 2.5 || out.Decision.ListAmount > 7.5) {
		t.Fatalf("live 10 chaos should quote near 5, not defaults-16 ~7.6; got %g", out.Decision.ListAmount)
	}
	if out.Decision.ListAmount > 7 {
		t.Fatalf("quoted %g; site chaos 10 should stay near 5, defaults 16 quoted ~7.6", out.Decision.ListAmount)
	}
}

func TestDecideCappedTotalIsNotMedian(t *testing.T) {
	svc := NewService(t.TempDir())
	ms := &marketSearcher{pageSize: 50, rows: lognormalMarket(20000, 5, 1.6), capTotal: 10000}
	out := decideHeavyBelt(svc, ms)
	if out.Decision.MiddleSampled || (out.Decision.ListPrice != "" && strings.Contains(out.Decision.EvidenceNoteTW, "中位")) {
		t.Fatalf("capped total 10000 must not label a cheap-half price as 中位: %+v", out.Decision)
	}
	if out.Decision.Insufficient || out.Decision.TitleTW == "可比掛單不足，不報價" {
		t.Fatalf("capped large market must not be called thin: %+v", out.Decision)
	}
	if ms.calls.Load() > maxDecideCalls {
		t.Fatalf("calls = %d", ms.calls.Load())
	}
}

func TestDecideDuplicatePriceStepsQuoteFive(t *testing.T) {
	svc := NewService(t.TempDir())
	prices := []float64{1, 2, 3, 5, 8, 10, 20}
	rows := make([]pricedRow, 0, 2100)
	id := 0
	for _, p := range prices {
		for i := 0; i < 300; i++ {
			rows = append(rows, pricedRow{id: "id" + itoa(id), amount: p, currency: "exalted"})
			id++
		}
	}
	ms := &marketSearcher{pageSize: 50, rows: rows}
	out := decideHeavyBelt(svc, ms)
	if out.Decision.ListAmount != 5 {
		t.Fatalf("quoted %g, want 5", out.Decision.ListAmount)
	}
	if !out.Decision.MiddleSampled {
		t.Fatalf("expected middle sample: %+v", out.Decision)
	}
}

func TestDecideAllSamePriceDoesNotSayDearMissing(t *testing.T) {
	svc := NewService(t.TempDir())
	rows := make([]pricedRow, 1000)
	for i := 0; i < 1000; i++ {
		rows[i] = pricedRow{id: "id" + itoa(i), amount: 5, currency: "exalted"}
	}
	ms := &marketSearcher{pageSize: 50, rows: rows}
	out := decideHeavyBelt(svc, ms)
	joined := out.Decision.TitleTW + out.Decision.SummaryTW + out.Decision.EvidenceNoteTW
	if strings.Contains(joined, "高價端未取到") {
		t.Fatalf("expensive end was fetched and is also 5: %s", joined)
	}
	if out.Decision.ListAmount != 5 && out.Decision.RangeOnly {
		if !strings.Contains(joined, "區間不是中位") {
			t.Fatalf("range of 5–5 must not say dear missing: %s", joined)
		}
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
