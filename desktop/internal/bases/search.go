package bases

import (
	"context"
	"encoding/json"
	"errors"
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
	endSampleN  = 10
	maxFetchIDs = 10
)

type searchResult struct {
	Listings    []Listing
	Hits        int
	Total       int
	WideMarket  bool
	EndsMissing bool
	Calls       int
	Err         error
}

type pageSearch struct {
	ID    string
	IDs   []string
	Total int
	Calls int
	Err   error
}

func searchBaseListings(ctx context.Context, s Searcher, league string, it Item) searchResult {
	out := searchResult{}
	if s == nil || !canSearch(it) {
		return out
	}
	league = strings.TrimSpace(league)
	if league == "" {
		league = DefaultLeague
	}

	asc := postSearch(ctx, s, league, it, "asc")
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

	// Larger than one page: do not treat that as a thin market, and do not quote
	// only the cheap ascending page. One descending search covers the other end.
	out.WideMarket = true
	desc := postSearch(ctx, s, league, it, "desc")
	out.Calls += desc.Calls
	if desc.Err != nil {
		out.Err = desc.Err
		out.EndsMissing = true
		return out
	}

	cheapIDs := sampleSearchIDs(asc.IDs, endSampleN)
	dearIDs := idsNotIn(sampleSearchIDs(desc.IDs, endSampleN), cheapIDs)
	cheapList, c1, err := fetchListedIDs(ctx, s, asc.ID, cheapIDs)
	out.Calls += c1
	if err != nil {
		out.Err = err
		out.EndsMissing = true
		return out
	}
	dearList, c2, err := fetchListedIDs(ctx, s, desc.ID, dearIDs)
	out.Calls += c2
	if err != nil {
		out.Err = err
		out.EndsMissing = true
		return out
	}
	if len(dearIDs) == 0 && len(dearList) == 0 && out.Total > len(asc.IDs)+len(desc.IDs) {
		// Desc page fully overlapped the cheap sample of a still-huge market.
		out.EndsMissing = true
		return out
	}
	out.Listings = append(cheapList, dearList...)
	return out
}

func postSearch(ctx context.Context, s Searcher, league string, it Item, sortDir string) pageSearch {
	out := pageSearch{}
	body, err := buildSearchQuery(it, sortDir)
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

// sampleSearchIDs picks up to n IDs evenly across a complete price-sorted
// result list, including both cheapest and dearest of that page.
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
