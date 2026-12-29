package tradeq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
)

const (
	MaxFetchIDs   = 10
	MinComparable = 2
)

var (
	ErrRateLimited = errors.New("trade2 rate limited")
	ErrCloudflare  = errors.New("trade2 cloudflare")
	ErrSearch      = errors.New("trade2 search failed")
)

// Searcher executes Trade2 calls through the overlay's shared client.
type Searcher interface {
	TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error)
}

// Listing is one priced Trade2 row.
type Listing struct {
	ID        string   `json:"id,omitempty"`
	Amount    float64  `json:"amount"`
	Currency  string   `json:"currency"`
	Indexed   string   `json:"indexed,omitempty"`
	Account   string   `json:"account,omitempty"`
	Whisper   string   `json:"whisper,omitempty"`
	Name      string   `json:"name,omitempty"`
	TypeLine  string   `json:"typeLine,omitempty"`
	Ilvl      int      `json:"ilvl,omitempty"`
	ExplicitN int      `json:"explicitCount,omitempty"`
	Mods      []string `json:"mods,omitempty"`
	IsBait    bool     `json:"isBait,omitempty"`
}

// Result is one search + optional fetch.
type Result struct {
	Listings []Listing
	Total    int
	QueryID  string
	Calls    int
	Err      error
}

// Search posts a Trade2 item query and fetches the first page of listings.
func Search(ctx context.Context, s Searcher, league string, queryJSON []byte, maxIDs int) Result {
	out := Result{}
	if s == nil || len(queryJSON) == 0 {
		return out
	}
	league = strings.TrimSpace(league)
	if league == "" {
		league = "Conquerors of Wraeclast"
	}
	if maxIDs <= 0 || maxIDs > MaxFetchIDs {
		maxIDs = MaxFetchIDs
	}
	path := "/api/trade2/search/poe2/" + url.PathEscape(league)
	st, resp, err := s.TradeDo(ctx, "POST", path, queryJSON)
	out.Calls++
	if err != nil {
		out.Err = err
		return out
	}
	if st == 429 {
		out.Err = ErrRateLimited
		return out
	}
	if st == 403 || looksCloudflare(resp) {
		out.Err = ErrCloudflare
		return out
	}
	if st < 200 || st >= 300 {
		out.Err = ErrSearch
		return out
	}
	var sr struct {
		ID     string   `json:"id"`
		Total  int      `json:"total"`
		Result []string `json:"result"`
	}
	if json.Unmarshal(resp, &sr) != nil {
		out.Err = ErrSearch
		return out
	}
	out.QueryID = sr.ID
	out.Total = sr.Total
	ids := sr.Result
	if len(ids) > maxIDs {
		ids = ids[:maxIDs]
	}
	if out.Total < len(sr.Result) {
		out.Total = len(sr.Result)
	}
	if len(ids) == 0 {
		return out
	}
	listings, n, ferr := Fetch(ctx, s, sr.ID, ids)
	out.Calls += n
	out.Listings = listings
	if ferr != nil {
		out.Err = ferr
	}
	return out
}

// Fetch loads priced rows for search result ids.
func Fetch(ctx context.Context, s Searcher, queryID string, ids []string) ([]Listing, int, error) {
	if s == nil || len(ids) == 0 {
		return nil, 0, nil
	}
	if len(ids) > MaxFetchIDs {
		ids = ids[:MaxFetchIDs]
	}
	fetchPath := "/api/trade2/fetch/" + strings.Join(ids, ",") + "?query=" + url.QueryEscape(queryID) + "&realm=poe2"
	st, fb, err := s.TradeDo(ctx, "GET", fetchPath, nil)
	if err != nil {
		return nil, 1, err
	}
	if st == 429 {
		return nil, 1, ErrRateLimited
	}
	if st == 403 || looksCloudflare(fb) {
		return nil, 1, ErrCloudflare
	}
	if st < 200 || st >= 300 {
		return nil, 1, ErrSearch
	}
	return ParseFetch(fb), 1, nil
}

// ParseFetch reads a Trade2 fetch payload.
func ParseFetch(body []byte) []Listing {
	var wrap struct {
		Result []struct {
			ID      string `json:"id"`
			Listing struct {
				Indexed string `json:"indexed"`
				Whisper string `json:"whisper"`
				Account struct {
					Name string `json:"name"`
				} `json:"account"`
				Price *struct {
					Amount   float64 `json:"amount"`
					Currency string  `json:"currency"`
				} `json:"price"`
			} `json:"listing"`
			Item struct {
				Name         string   `json:"name"`
				TypeLine     string   `json:"typeLine"`
				Ilvl         int      `json:"ilvl"`
				ExplicitMods []string `json:"explicitMods"`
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
		mods := append([]string{}, r.Item.ExplicitMods...)
		out = append(out, Listing{
			ID:        r.ID,
			Amount:    r.Listing.Price.Amount,
			Currency:  r.Listing.Price.Currency,
			Indexed:   r.Listing.Indexed,
			Account:   r.Listing.Account.Name,
			Whisper:   r.Listing.Whisper,
			Name:      r.Item.Name,
			TypeLine:  r.Item.TypeLine,
			Ilvl:      r.Item.Ilvl,
			ExplicitN: len(r.Item.ExplicitMods),
			Mods:      mods,
		})
	}
	return out
}

func looksCloudflare(body []byte) bool {
	s := strings.ToLower(string(body))
	return strings.Contains(s, "just a moment") || strings.Contains(s, "cloudflare") || strings.Contains(s, "attention required")
}

// CurrencyTW maps a Trade2 currency id to official Traditional Chinese.
func CurrencyTW(id string) string {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "exalted", "exalted orb", "崇高石":
		return "崇高石"
	case "divine", "divine orb", "神聖石", "神圣石":
		return "神聖石"
	case "chaos", "chaos orb", "混沌石":
		return "混沌石"
	case "regal", "regal orb", "富豪石":
		return "富豪石"
	case "alch", "alchemy", "orb of alchemy", "點金石", "点金石":
		return "點金石"
	case "transmutation", "orb of transmutation", "蛻變石", "蜕变石":
		return "蛻變石"
	default:
		s := strings.TrimSpace(id)
		if s == "" {
			return "崇高石"
		}
		return s
	}
}

// TradeCurrencyID is the Trade2 price filter option, or empty if unknown.
func TradeCurrencyID(id string) string {
	if strings.TrimSpace(id) == "" {
		return ""
	}
	switch CurrencyTW(id) {
	case "神聖石":
		return "divine"
	case "混沌石":
		return "chaos"
	case "崇高石":
		if strings.TrimSpace(id) == "" {
			return ""
		}
		return "exalted"
	default:
		return ""
	}
}

// KnownCurrency reports whether s names an orb, without defaulting blank input to 崇高石.
func KnownCurrency(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	switch strings.ToLower(s) {
	case "exalted", "exalted orb", "崇高石",
		"divine", "divine orb", "神聖石", "神圣石",
		"chaos", "chaos orb", "混沌石",
		"regal", "regal orb", "富豪石",
		"alch", "alchemy", "orb of alchemy", "點金石", "点金石":
		return true
	}
	return false
}

// FormatPrice renders amount + official TW currency. Never invents an amount.
func FormatPrice(amount float64, currency string) string {
	if amount <= 0 {
		return ""
	}
	cur := CurrencyTW(currency)
	if amount > 0 && amount < 0.1 {
		rounded := math.Round(amount*100) / 100
		if rounded < 0.01 {
			rounded = 0.01
		}
		return fmt.Sprintf("%g %s", rounded, cur)
	}
	rounded := math.Round(amount*10) / 10
	if math.Abs(rounded-math.Round(rounded)) < 0.05 {
		return fmt.Sprintf("%g %s", math.Round(rounded), cur)
	}
	return fmt.Sprintf("%g %s", rounded, cur)
}

// CurrencyRates converts listing prices into exalted for comparison.
type CurrencyRates struct {
	DivineToExalted float64
	ChaosToExalted  float64
	Extra           map[string]float64
}

func currencyID(cur string) string {
	switch strings.ToLower(strings.TrimSpace(cur)) {
	case "divine", "divine orb", "神聖石", "神圣石":
		return "divine"
	case "chaos", "chaos orb", "混沌石":
		return "chaos"
	case "regal", "regal orb", "富豪石":
		return "regal"
	case "alch", "alchemy", "orb of alchemy", "點金石", "点金石":
		return "alchemy"
	case "exalted", "exalted orb", "崇高石", "":
		return "exalted"
	default:
		return strings.ToLower(strings.TrimSpace(cur))
	}
}

// ToExalted converts a priced amount into exalted using known rates.
// Exalted amounts convert without rates. Other currencies need a positive rate.
func ToExalted(amount float64, currency string, rates CurrencyRates) (float64, bool) {
	if amount <= 0 {
		return 0, false
	}
	id := currencyID(currency)
	switch id {
	case "exalted":
		return amount, true
	case "divine":
		if rates.DivineToExalted > 0 {
			return amount * rates.DivineToExalted, true
		}
		return 0, false
	case "chaos":
		if rates.ChaosToExalted > 0 {
			return amount * rates.ChaosToExalted, true
		}
		return 0, false
	default:
		if rates.Extra != nil && rates.Extra[id] > 0 {
			return amount * rates.Extra[id], true
		}
		return 0, false
	}
}

// Stats is a same-currency price summary. Amounts stay in the dominant listing currency
// unless ExaltedMedian is set from a converted comparison.
type Stats struct {
	Count         int
	Lowest        float64
	Median        float64
	HasMedian     bool
	Currency      string
	ExaltedMedian float64
	HasExalted    bool
}

// Summarize keeps listings in their original currency if they share one;
// mixed currencies are dropped rather than converted without rates.
func Summarize(listings []Listing) Stats {
	var comps []Listing
	for _, l := range listings {
		if l.Amount > 0 && !l.IsBait {
			comps = append(comps, l)
		}
	}
	if len(comps) == 0 {
		return Stats{}
	}
	cur := CurrencyTW(comps[0].Currency)
	same := true
	vals := make([]float64, 0, len(comps))
	for _, l := range comps {
		if CurrencyTW(l.Currency) != cur {
			same = false
			break
		}
		vals = append(vals, l.Amount)
	}
	if !same {
		return Stats{}
	}
	sortFloats(vals)
	st := Stats{Count: len(vals), Lowest: vals[0], Currency: cur}
	st.Median = percentile(vals, 0.5)
	st.HasMedian = st.Median > 0
	if st.HasMedian && cur == "崇高石" {
		st.ExaltedMedian = st.Median
		st.HasExalted = true
	}
	return st
}

// SummarizeExalted converts each listing into exalted and summarises those that convert.
func SummarizeExalted(listings []Listing, rates CurrencyRates) Stats {
	vals := make([]float64, 0, len(listings))
	for _, l := range listings {
		if l.Amount <= 0 || l.IsBait {
			continue
		}
		ex, ok := ToExalted(l.Amount, l.Currency, rates)
		if !ok {
			continue
		}
		vals = append(vals, ex)
	}
	if len(vals) == 0 {
		return Stats{}
	}
	sortFloats(vals)
	st := Stats{Count: len(vals), Lowest: vals[0], Currency: "崇高石"}
	st.Median = percentile(vals, 0.5)
	st.HasMedian = st.Median > 0
	st.ExaltedMedian = st.Median
	st.HasExalted = st.HasMedian
	return st
}

// SummarizeForCompare quotes in the original currency when every sample converts,
// and always exposes an exalted median for cheap/sell checks.
func SummarizeForCompare(listings []Listing, rates CurrencyRates) Stats {
	orig := Summarize(listings)
	ex := SummarizeExalted(listings, rates)
	if ex.HasExalted && ex.Count >= MinComparable {
		if orig.HasMedian && orig.Count == ex.Count {
			orig.ExaltedMedian = ex.Median
			orig.HasExalted = true
			return orig
		}
		return ex
	}
	if orig.HasMedian && orig.Currency == "崇高石" {
		return orig
	}
	return orig
}

func sortFloats(v []float64) {
	for i := 1; i < len(v); i++ {
		j := i
		for j > 0 && v[j] < v[j-1] {
			v[j], v[j-1] = v[j-1], v[j]
			j--
		}
	}
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0]
	}
	idx := int(math.Round(p * float64(len(sorted)-1)))
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

// ConfidenceFor maps sample size to 高/中/低.
func ConfidenceFor(n int) string {
	switch {
	case n >= 8:
		return "高"
	case n >= 3:
		return "中"
	default:
		return "低"
	}
}

// UserJudgmentPhrase reports copy that leaves the choice to the player.
func UserJudgmentPhrase(s string) bool {
	needles := []string{
		"請自行", "自行判斷", "自行比較", "你可以選擇", "可自行",
		"請比較", "請評估", "視情況", "自行挑選", "自己決定",
	}
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

func SanitizeLines(lines []string, max int) []string {
	out := make([]string, 0, len(lines))
	seen := map[string]struct{}{}
	for _, raw := range lines {
		s := strings.TrimSpace(raw)
		if s == "" || UserJudgmentPhrase(s) {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
		if max > 0 && len(out) >= max {
			break
		}
	}
	return out
}

func HasHan(s string) bool {
	for _, r := range s {
		if r >= 0x3400 && r <= 0x9fff {
			return true
		}
	}
	return false
}
