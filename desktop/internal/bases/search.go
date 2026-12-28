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

type searchResult struct {
	Listings   []Listing
	Hits       int
	Total      int
	Incomplete bool
	Calls      int
	Err        error
}

func searchBaseListings(ctx context.Context, s Searcher, league string, it Item) searchResult {
	out := searchResult{}
	if s == nil || !canSearch(it) {
		return out
	}
	body, err := BuildSearchQuery(it)
	if err != nil {
		out.Err = err
		return out
	}
	league = strings.TrimSpace(league)
	if league == "" {
		league = DefaultLeague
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
	out.Hits = len(sr.Result)
	out.Total = sr.Total
	if out.Total < out.Hits {
		out.Total = out.Hits
	}
	// Price-ascending search only returns the cheap end of a larger market.
	if out.Total > out.Hits {
		out.Incomplete = true
		return out
	}
	if len(sr.Result) == 0 {
		return out
	}
	ids := sampleSearchIDs(sr.Result, 10)
	if len(ids) == 0 {
		return out
	}
	fetchPath := "/api/trade2/fetch/" + strings.Join(ids, ",") + "?query=" + url.QueryEscape(sr.ID) + "&realm=poe2"
	fst, fb, err := s.TradeDo(ctx, "GET", fetchPath, nil)
	out.Calls++
	if err != nil {
		out.Err = err
		return out
	}
	if fst == 429 {
		out.Err = errRateLimited
		return out
	}
	if fst == 403 || looksCloudflare(fb) {
		out.Err = errCloudflare
		return out
	}
	if fst < 200 || fst >= 300 {
		out.Err = errSearch
		return out
	}
	out.Listings = parseFetch(fb)
	return out
}

// sampleSearchIDs picks up to n IDs evenly across a complete price-sorted
// result list, including both cheapest and dearest, so the quote is not the
// first page and is not shifted by skipping the cheap end.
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
