package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"poe2-price-checker/internal/gamedict"
)

// ErrTrade2RateLimited is returned when a learning sample hits HTTP 429.
var ErrTrade2RateLimited = errors.New("trade2 HTTP 429")

// SimilarQuery identifies comparable equipment for an independent market sample.
// When BaseType and MinIlvl=MaxIlvl are set, Trade2 is asked for that exact
// base at that exact item level. Category-only queries only discover listings;
// ingest still groups each row by its own base + item level and never compares
// mixed groups as one regularity.
type SimilarQuery struct {
	BaseType string
	Category string
	Rarity   string
	Name     string
	Indexed  string
	MinIlvl  int
	MaxIlvl  int
}

func IsTrade2RateLimited(err error, status int) bool {
	if status == http.StatusTooManyRequests {
		return true
	}
	if err == nil {
		return false
	}
	if errors.Is(err, ErrTrade2RateLimited) {
		return true
	}
	return strings.Contains(err.Error(), "429")
}

// FetchSimilarBand runs one Trade2 search + fetch for a high or low price band
// of similar listings. It reports how many HTTP calls were made.
func FetchSimilarBand(ctx context.Context, searcher MarketSearcher, league string, q SimilarQuery, high bool, limit int) ([]ListingPayload, int, error) {
	if searcher == nil {
		return nil, 0, fmt.Errorf("市集檢索通道不可用")
	}
	if limit <= 0 {
		limit = 10
	}
	body, err := buildSimilarQuery(q, high)
	if err != nil {
		return nil, 0, err
	}
	reqs := 0
	status, resp, err := searcher.TradeDo(ctx, "POST", "/api/trade2/search/poe2/"+url.PathEscape(league), body)
	reqs++
	if err != nil {
		if IsTrade2RateLimited(err, status) {
			return nil, reqs, ErrTrade2RateLimited
		}
		return nil, reqs, err
	}
	if status == http.StatusTooManyRequests {
		return nil, reqs, ErrTrade2RateLimited
	}
	if status < 200 || status >= 300 {
		return nil, reqs, fmt.Errorf("HTTP %d", status)
	}
	var sr struct {
		ID     string   `json:"id"`
		Total  int      `json:"total"`
		Result []string `json:"result"`
	}
	if err := json.Unmarshal(resp, &sr); err != nil {
		return nil, reqs, err
	}
	if len(sr.Result) == 0 {
		return nil, reqs, nil
	}
	ids := sr.Result
	if len(ids) > limit {
		ids = ids[:limit]
	}
	path := "/api/trade2/fetch/" + strings.Join(ids, ",") + "?query=" + url.QueryEscape(sr.ID) + "&realm=poe2"
	st, fb, err := searcher.TradeDo(ctx, "GET", path, nil)
	reqs++
	if err != nil {
		if IsTrade2RateLimited(err, st) {
			return nil, reqs, ErrTrade2RateLimited
		}
		return nil, reqs, err
	}
	if st == http.StatusTooManyRequests {
		return nil, reqs, ErrTrade2RateLimited
	}
	if st < 200 || st >= 300 {
		return nil, reqs, fmt.Errorf("市集明細 HTTP %d", st)
	}
	rows := parseFetchListings(fb)
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return toPayloads(rows), reqs, nil
}

func buildSimilarQuery(q SimilarQuery, high bool) ([]byte, error) {
	indexed := strings.TrimSpace(q.Indexed)
	if indexed == "" {
		indexed = "3days"
	}
	query := map[string]any{
		"status": map[string]any{"option": "online"},
	}
	if name := gamedict.EnglishTradeName(q.Name); name != "" {
		query["name"] = name
	}
	if base := gamedict.EnglishTradeType(q.BaseType); base != "" {
		query["type"] = base
	}

	typeFilters := map[string]any{}
	cat := strings.TrimSpace(q.Category)
	if cat != "" && knownCategories[cat] {
		typeFilters["category"] = map[string]any{"option": cat}
	}
	r := strings.ToLower(strings.TrimSpace(q.Rarity))
	if r == "unique" || r == "nonunique" || r == "rare" || r == "magic" || r == "normal" {
		typeFilters["rarity"] = map[string]any{"option": r}
	}
	if q.MinIlvl > 0 || q.MaxIlvl > 0 {
		ilvl := map[string]any{}
		if q.MinIlvl > 0 {
			ilvl["min"] = q.MinIlvl
		}
		if q.MaxIlvl > 0 {
			ilvl["max"] = q.MaxIlvl
		}
		typeFilters["ilvl"] = ilvl
	}

	filters := map[string]any{}
	if len(typeFilters) > 0 {
		filters["type_filters"] = map[string]any{"filters": typeFilters}
	}

	tradeFilters := map[string]any{
		"collapse": map[string]any{"option": "true"},
		"indexed":  map[string]any{"option": indexed},
	}
	sortOrder := "asc"
	if high {
		tradeFilters["price"] = map[string]any{
			"min":    1,
			"max":    200,
			"option": "divine",
		}
		sortOrder = "desc"
	}
	filters["trade_filters"] = map[string]any{"filters": tradeFilters}
	query["filters"] = filters

	return json.Marshal(map[string]any{
		"query": query,
		"sort":  map[string]string{"price": sortOrder},
	})
}
