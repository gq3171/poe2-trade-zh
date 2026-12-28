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
	return searchBaseListingsRates(ctx, s, league, it, defaultRates())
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
	rates = rates.withDefaults()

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
	budget := maxDecideCalls - out.Calls
	m, n, err := probeMedianPrice(ctx, s, league, it, out.Total, 0.1, budget-2)
	out.Calls += n
	if err != nil {
		out.Err = err
		if errors.Is(err, errRateLimited) || errors.Is(err, errCloudflare) {
			return out
		}
	}

	if m > 0 && out.Calls+2 <= maxDecideCalls {
		win := postSearch(ctx, s, league, it, "asc", priceFilter{
			Min: m * 0.75, Max: m * 1.4, Currency: "exalted",
		})
		out.Calls += win.Calls
		filterWorked := win.Err == nil && len(win.IDs) > 0 && win.Total > 0 && win.Total < out.Total
		if filterWorked {
			mid, fc, ferr := fetchListedIDs(ctx, s, win.ID, sampleSearchIDs(win.IDs, endSampleN))
			out.Calls += fc
			if ferr == nil && len(mid) >= MinComparable {
				out.Listings = mid
				out.MiddleOK = true
				return out
			}
			if ferr != nil {
				out.Err = ferr
			}
		} else if win.Err != nil {
			out.Err = win.Err
		}
	}

	out.RangeOnly = true
	out.Listings = nil
	if out.Calls+1 > maxDecideCalls {
		return out
	}

	cheap, calls, err := fetchListedIDs(ctx, s, asc.ID, sampleSearchIDs(asc.IDs, endSampleN))
	out.Calls += calls
	if err != nil {
		out.Err = err
		out.EndsMissing = true
		out.RangeOnly = false
		return out
	}
	out.RangeLow = minListingExalted(cheap, rates)
	out.RangeCurrency = "崇高石"

	if out.Calls+2 > maxDecideCalls {
		return out
	}
	desc := postSearch(ctx, s, league, it, "desc", priceFilter{})
	out.Calls += desc.Calls
	if desc.Err != nil {
		out.Err = desc.Err
		return out
	}
	dearIDs := idsNotIn(sampleSearchIDs(desc.IDs, endSampleN), sampleSearchIDs(asc.IDs, endSampleN))
	dear, fc, ferr := fetchListedIDs(ctx, s, desc.ID, dearIDs)
	out.Calls += fc
	if ferr != nil {
		out.Err = ferr
		return out
	}
	if len(dear) > 0 {
		out.RangeHigh = maxListingExalted(dear, rates)
	}
	return out
}

func probeMedianPrice(ctx context.Context, s Searcher, league string, it Item, total int, lo float64, probesLeft int) (float64, int, error) {
	if probesLeft < 1 || total < 2 {
		return 0, 0, nil
	}
	n := probesLeft
	if n > maxBinaryProbes {
		n = maxBinaryProbes
	}
	if lo < 0.1 {
		lo = 0.1
	}
	hi := lo * 64
	if hi < 20 {
		hi = 20
	}
	target := (total + 1) / 2
	tol := total / 10
	if tol < 25 {
		tol = 25
	}
	calls := 0
	best := 0.0
	for i := 0; i < n; i++ {
		mid := math.Sqrt(lo * hi)
		if mid < 0.1 {
			mid = 0.1
		}
		page := postSearch(ctx, s, league, it, "asc", priceFilter{Max: round2(mid), Currency: "exalted"})
		calls += page.Calls
		if page.Err != nil {
			return 0, calls, page.Err
		}
		if page.Total >= target {
			hi = mid
			best = mid
			if absInt(page.Total-target) <= tol {
				return round2(mid), calls, nil
			}
		} else {
			lo = mid
			if hi < mid*8 {
				hi = mid * 8
			}
		}
	}
	if best > 0 {
		return round2(best), calls, nil
	}
	return round2(hi), calls, nil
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
