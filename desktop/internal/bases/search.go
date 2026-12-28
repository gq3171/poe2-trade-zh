package bases

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strings"
	"unicode"
)

var (
	errRateLimited = errors.New("trade2 rate limited")
	errCloudflare  = errors.New("trade2 cloudflare")
	errSearch      = errors.New("trade2 search failed")
)

const (
	endSampleN      = 10
	maxFetchIDs     = 10
	maxBinaryProbes = 3
	maxDecideCalls  = 8
	tradeTotalCap   = 10000
)

type searchResult struct {
	Listings      []Listing
	Hits          int
	Total         int
	WideMarket    bool
	MiddleOK      bool
	RangeOnly     bool
	EndsMissing   bool
	RangeLow      float64
	RangeHigh     float64
	RangeCurrency string
	Calls         int
	Err           error
}

type pageSearch struct {
	ID    string
	IDs   []string
	Total int
	Calls int
	Err   error
}

func searchBaseListings(ctx context.Context, s Searcher, league string, it Item) searchResult {
	return searchBaseListingsRates(ctx, s, league, it, CurrencyRates{})
}

func searchBaseListingsRates(ctx context.Context, s Searcher, league string, it Item, rates CurrencyRates) searchResult {
	out := searchResult{}
	if s == nil || !canSearch(it) {
		return out
	}
	league = strings.TrimSpace(league)
	if league == "" {
		league = DefaultLeague
	}

	asc := postSearch(ctx, s, league, it, "asc", priceFilter{})
	out.Calls += asc.Calls
	if asc.Err != nil {
		out.Err = asc.Err
		return out
	}
	out.Hits = len(asc.IDs)
	out.Total = asc.Total
	if out.Total < out.Hits {
		out.Total = out.Hits
	}
	if len(asc.IDs) == 0 {
		return out
	}

	if out.Total <= len(asc.IDs) {
		ids := sampleSearchIDs(asc.IDs, endSampleN)
		listings, calls, err := fetchListedIDs(ctx, s, asc.ID, ids)
		out.Calls += calls
		out.Listings = listings
		out.Err = err
		return out
	}

	out.WideMarket = true
	if out.Total >= tradeTotalCap {
		return rangeFallback(ctx, s, league, it, asc, &out, rates)
	}

	m, bracketed, n, err := probeMedianPrice(ctx, s, league, it, out.Total, maxDecideCalls-out.Calls-2)
	out.Calls += n
	if err != nil {
		out.Err = err
		return out
	}

	if bracketed && m > 0 && out.Calls+2 <= maxDecideCalls {
		mid, n, ok, werr := fetchMiddleWindow(ctx, s, league, it, m, out.Total, maxDecideCalls-out.Calls, rates)
		out.Calls += n
		if werr != nil {
			out.Err = werr
			return out
		}
		if ok {
			out.Listings = mid
			out.MiddleOK = true
			return out
		}
	}

	return rangeFallback(ctx, s, league, it, asc, &out, rates)
}

func rangeFallback(ctx context.Context, s Searcher, league string, it Item, asc pageSearch, out *searchResult, rates CurrencyRates) searchResult {
	out.RangeOnly = true
	out.Listings = nil
	if out.Calls+1 > maxDecideCalls {
		return *out
	}

	cheap, calls, err := fetchListedIDs(ctx, s, asc.ID, sampleSearchIDs(asc.IDs, endSampleN))
	out.Calls += calls
	if err != nil {
		out.Err = err
		if errors.Is(err, errRateLimited) || errors.Is(err, errCloudflare) {
			out.RangeOnly = false
			return *out
		}
		out.EndsMissing = true
		out.RangeOnly = false
		return *out
	}
	out.RangeLow = minListingExalted(cheap, rates)
	out.RangeCurrency = "崇高石"

	if out.Calls+2 > maxDecideCalls {
		return *out
	}
	desc := postSearch(ctx, s, league, it, "desc", priceFilter{})
	out.Calls += desc.Calls
	if desc.Err != nil {
		out.Err = desc.Err
		if errors.Is(desc.Err, errRateLimited) || errors.Is(desc.Err, errCloudflare) {
			out.RangeOnly = false
		}
		return *out
	}
	dearIDs := idsNotIn(sampleSearchIDs(desc.IDs, endSampleN), sampleSearchIDs(asc.IDs, endSampleN))
	dear, fc, ferr := fetchListedIDs(ctx, s, desc.ID, dearIDs)
	out.Calls += fc
	if ferr != nil {
		out.Err = ferr
		if errors.Is(ferr, errRateLimited) || errors.Is(ferr, errCloudflare) {
			out.RangeOnly = false
		}
		return *out
	}
	if len(dear) > 0 {
		if hi := maxListingExalted(dear, rates); hi > 0 {
			out.RangeHigh = hi
		}
	}
	return *out
}

func probeMedianPrice(ctx context.Context, s Searcher, league string, it Item, total, probesLeft int) (float64, bool, int, error) {
	if probesLeft < 1 || total < 2 {
		return 0, false, 0, nil
	}
	n := probesLeft
	if n > maxBinaryProbes {
		n = maxBinaryProbes
	}
	target := (total + 1) / 2
	p := 1.0
	var loP, hiP float64
	var loT, hiT int
	calls := 0
	for i := 0; i < n; i++ {
		if i == n-1 && hiP == 0 && loP > 0 {
			p = loP * 32
		}
		if p < 0.1 {
			p = 0.1
		}
		page := postSearch(ctx, s, league, it, "asc", priceFilter{Max: round2(p)})
		calls += page.Calls
		if page.Err != nil {
			return 0, false, calls, page.Err
		}
		if page.Total >= target {
			hiP, hiT = p, page.Total
			if loP > 0 {
				p = (loP + hiP) / 2
			} else {
				p = p / 8
			}
		} else {
			loP, loT = p, page.Total
			if hiP > 0 {
				p = (loP + hiP) / 2
			} else {
				p = p * 8
			}
		}
	}
	if hiP <= 0 {
		return 0, false, calls, nil
	}
	tol := total / 10
	if tol < 25 {
		tol = 25
	}
	nearMiddle := absInt(hiT-target) <= tol
	wholeMarket := hiT >= total
	// No probe counted listings below the halfway rank. hiP is then an upper
	// bound (often the whole book), not a median, unless its count is
	// actually near T/2.
	if loT == 0 || loP <= 0 {
		if nearMiddle && !wholeMarket {
			return round2(hiP), true, calls, nil
		}
		return 0, false, calls, nil
	}
	if loT < target && hiT >= target {
		if wholeMarket && hiP > loP*8 {
			return 0, false, calls, nil
		}
		// A tiny loT means almost all of the jump landed at hiP (a price pile).
		// Log-interpolating from ~0 would sit on the cheap edge of that pile.
		if loT < 25 {
			return round2(hiP), true, calls, nil
		}
		span := float64(hiT - loT)
		if span <= 0 {
			if nearMiddle {
				return round2(hiP), true, calls, nil
			}
			return 0, false, calls, nil
		}
		frac := float64(target-loT) / span
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		m := math.Exp(math.Log(math.Max(loP, 0.1)) + frac*(math.Log(hiP)-math.Log(math.Max(loP, 0.1))))
		return round2(m), true, calls, nil
	}
	if nearMiddle {
		return round2(hiP), true, calls, nil
	}
	return 0, false, calls, nil
}

func fetchMiddleWindow(ctx context.Context, s Searcher, league string, it Item, m float64, marketTotal, budget int, rates CurrencyRates) ([]Listing, int, bool, error) {
	if m <= 0 || budget < 2 {
		return nil, 0, false, nil
	}
	target := (marketTotal + 1) / 2
	bands := [][2]float64{{0.95, 1.06}, {0.97, 1.03}}
	calls := 0
	for _, b := range bands {
		if budget-calls < 2 {
			break
		}
		win := postSearch(ctx, s, league, it, "asc", priceFilter{Min: m * b[0], Max: m * b[1]})
		calls += win.Calls
		if win.Err != nil {
			return nil, calls, false, win.Err
		}
		if win.Total >= marketTotal {
			break
		}
		if win.Total <= 0 {
			break
		}
		if len(win.IDs) < MinComparable {
			continue
		}
		complete := win.Total <= len(win.IDs)
		nearPage := win.Total <= len(win.IDs)+len(win.IDs)/5
		if budget-calls < 2 {
			break
		}
		winMin := round2(m * b[0])
		belowMax := windowBelowMax(winMin)
		belowTotal := 0
		if belowMax > 0 {
			below := postSearch(ctx, s, league, it, "asc", priceFilter{Max: belowMax})
			calls += below.Calls
			if below.Err != nil {
				return nil, calls, false, below.Err
			}
			belowTotal = below.Total
		}
		if belowTotal >= target || belowTotal+win.Total < target {
			continue
		}
		mid, fc, ferr := fetchListedIDs(ctx, s, win.ID, sampleSearchIDs(win.IDs, endSampleN))
		calls += fc
		if ferr != nil {
			return nil, calls, false, ferr
		}
		if len(mid) < MinComparable {
			continue
		}
		if !allListingsConvertible(mid, rates) {
			return nil, calls, false, nil
		}
		if complete || nearPage || listingsFlatExalted(mid, rates) {
			return mid, calls, true, nil
		}
	}
	return nil, calls, false, nil
}

// windowBelowMax is an inclusive price.max that still excludes every listing at
// winMin. Trade2's max filter is inclusive, and round2(winMin*0.999) equals
// winMin whenever winMin < 5 (the 0.1% gap is smaller than 0.005).
func windowBelowMax(winMin float64) float64 {
	if winMin <= 0 {
		return 0
	}
	below := math.Min(round2(winMin*0.999), round2(winMin-0.01))
	if below >= winMin {
		below = round2(winMin - 0.01)
	}
	if below <= 0 {
		return 0
	}
	return below
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func minListingExalted(listings []Listing, rates CurrencyRates) float64 {
	min := 0.0
	for _, l := range listings {
		ex, ok := listingExalted(l, rates)
		if !ok {
			continue
		}
		if min <= 0 || ex < min {
			min = ex
		}
	}
	return min
}

func maxListingExalted(listings []Listing, rates CurrencyRates) float64 {
	max := 0.0
	for _, l := range listings {
		ex, ok := listingExalted(l, rates)
		if !ok {
			continue
		}
		if ex > max {
			max = ex
		}
	}
	return max
}

func postSearch(ctx context.Context, s Searcher, league string, it Item, sortDir string, pf priceFilter) pageSearch {
	out := pageSearch{}
	body, err := buildSearchQuery(it, sortDir, pf)
	if err != nil {
		out.Err = err
		return out
	}
	path := "/api/trade2/search/poe2/" + url.PathEscape(league)
	st, resp, err := s.TradeDo(ctx, "POST", path, body)
	out.Calls++
	if err != nil {
		out.Err = err
		return out
	}
	if st == 429 {
		out.Err = errRateLimited
		return out
	}
	if st == 403 || looksCloudflare(resp) {
		out.Err = errCloudflare
		return out
	}
	if st < 200 || st >= 300 {
		out.Err = errSearch
		return out
	}
	var sr struct {
		ID     string   `json:"id"`
		Total  int      `json:"total"`
		Result []string `json:"result"`
	}
	if json.Unmarshal(resp, &sr) != nil {
		out.Err = errSearch
		return out
	}
	out.ID = sr.ID
	out.IDs = sr.Result
	out.Total = sr.Total
	if out.Total < len(out.IDs) {
		out.Total = len(out.IDs)
	}
	return out
}

func fetchListedIDs(ctx context.Context, s Searcher, queryID string, ids []string) ([]Listing, int, error) {
	if len(ids) == 0 {
		return nil, 0, nil
	}
	if len(ids) > maxFetchIDs {
		ids = ids[:maxFetchIDs]
	}
	fetchPath := "/api/trade2/fetch/" + strings.Join(ids, ",") + "?query=" + url.QueryEscape(queryID) + "&realm=poe2"
	st, fb, err := s.TradeDo(ctx, "GET", fetchPath, nil)
	if err != nil {
		return nil, 1, err
	}
	if st == 429 {
		return nil, 1, errRateLimited
	}
	if st == 403 || looksCloudflare(fb) {
		return nil, 1, errCloudflare
	}
	if st < 200 || st >= 300 {
		return nil, 1, errSearch
	}
	return parseFetch(fb), 1, nil
}

func idsNotIn(ids, skip []string) []string {
	seen := map[string]struct{}{}
	for _, id := range skip {
		seen[id] = struct{}{}
	}
	var out []string
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func sampleSearchIDs(ids []string, n int) []string {
	if n <= 0 || len(ids) == 0 {
		return nil
	}
	if len(ids) <= n {
		return append([]string(nil), ids...)
	}
	out := make([]string, 0, n)
	seen := map[int]struct{}{}
	den := n - 1
	for i := 0; i < n; i++ {
		idx := i * (len(ids) - 1) / den
		if _, ok := seen[idx]; ok {
			continue
		}
		seen[idx] = struct{}{}
		out = append(out, ids[idx])
	}
	return out
}

func looksCloudflare(body []byte) bool {
	s := strings.ToLower(string(body))
	return strings.Contains(s, "just a moment") || strings.Contains(s, "cloudflare") || strings.Contains(s, "attention required")
}

func parseFetch(body []byte) []Listing {
	var wrap struct {
		Result []struct {
			Listing struct {
				Indexed string `json:"indexed"`
				Price   *struct {
					Amount   float64 `json:"amount"`
					Currency string  `json:"currency"`
				} `json:"price"`
			} `json:"listing"`
			Item struct {
				Rarity       string `json:"rarity"`
				Ilvl         int    `json:"ilvl"`
				Sockets      []any  `json:"sockets"`
				ExplicitMods []any  `json:"explicitMods"`
			} `json:"item"`
		} `json:"result"`
	}
	if json.Unmarshal(body, &wrap) != nil {
		return nil
	}
	out := make([]Listing, 0, len(wrap.Result))
	for _, r := range wrap.Result {
		if r.Listing.Price == nil || r.Listing.Price.Amount <= 0 {
			continue
		}
		out = append(out, Listing{
			Amount:    r.Listing.Price.Amount,
			Currency:  r.Listing.Price.Currency,
			Indexed:   r.Listing.Indexed,
			Rarity:    r.Item.Rarity,
			Ilvl:      r.Item.Ilvl,
			Sockets:   len(r.Item.Sockets),
			ExplicitN: len(r.Item.ExplicitMods),
		})
	}
	return out
}

func looksLikeInternalID(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" {
		return false
	}
	if strings.Contains(t, "Metadata/") {
		return true
	}
	for _, r := range t {
		if unicode.Is(unicode.Han, r) || unicode.IsSpace(r) {
			return false
		}
	}
	return false
}
