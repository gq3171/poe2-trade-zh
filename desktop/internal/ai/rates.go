package ai

import (
	"context"
	"fmt"
	"math"
	"poe2-price-checker/internal/meta"
	"sort"
	"strings"
	"sync"
	"time"
)

// CurrencyRates holds live cross-currency conversion ratios for a league.
type CurrencyRates struct {
	DivineToExalted float64            `json:"divineToExalted"`
	DivineToChaos   float64            `json:"divineToChaos"`
	ChaosToExalted  float64            `json:"chaosToExalted"`
	Extra           map[string]float64 `json:"extra,omitempty"`
	Text            string             `json:"text"`
}

// MarketDist holds unified cross-currency distribution percentiles and listing-age signals.
type MarketDist struct {
	Lowest              float64
	P10                 float64
	P25                 float64
	Median              float64
	P75                 float64
	TrimmedMean         float64
	Currency            string
	Count               int
	PriceFixerSuspected bool
	WeakLowOutlier      bool
	StaleCount7d        int
	FreshCount24h       int
	FreshRatio24h       float64
	StaleRatio7d        float64
	LiquidityLevel      string
	Normalized          bool
	FilteredBaitCount   int
	FilteredBaitReason  string
	BaitFlags           []BaitFlag
}

func (r CurrencyRates) normalizeMissing() CurrencyRates {
	out := r
	if out.ChaosToExalted <= 0 && out.DivineToExalted > 0 && out.DivineToChaos > 0 {
		out.ChaosToExalted = round2(out.DivineToExalted / out.DivineToChaos)
	}
	if out.DivineToExalted <= 0 && out.DivineToChaos > 0 && out.ChaosToExalted > 0 {
		out.DivineToExalted = round2(out.DivineToChaos * out.ChaosToExalted)
	}
	if out.DivineToChaos <= 0 && out.DivineToExalted > 0 && out.ChaosToExalted > 0 {
		out.DivineToChaos = round2(out.DivineToExalted / out.ChaosToExalted)
	}
	parts := []string{}
	if out.DivineToExalted > 0 {
		parts = append(parts, fmt.Sprintf("1 神聖石 ≈ %g 崇高石", out.DivineToExalted))
	}
	if out.DivineToChaos > 0 {
		parts = append(parts, fmt.Sprintf("1 神聖石 ≈ %g 混沌石", out.DivineToChaos))
	}
	if out.ChaosToExalted > 0 {
		parts = append(parts, fmt.Sprintf("1 混沌石 ≈ %g 崇高石", out.ChaosToExalted))
	}
	if len(parts) > 0 {
		out.Text = "當前賽季即時匯率：" + strings.Join(parts, " ｜ ")
	}
	return out
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// ToExalted converts Divine / Exalted / Chaos amounts into Exalted using live rates.
func ToExalted(amount float64, currency string, rates CurrencyRates) (float64, bool) {
	if amount <= 0 {
		return 0, false
	}
	switch strings.ToLower(strings.TrimSpace(currency)) {
	case "exalted", "exalted orb", "崇高石":
		return amount, true
	case "divine", "divine orb", "神聖石":
		if rates.DivineToExalted > 0 {
			return amount * rates.DivineToExalted, true
		}
		return 0, false
	case "chaos", "chaos orb", "混沌石":
		if rates.ChaosToExalted > 0 {
			return amount * rates.ChaosToExalted, true
		}
		return 0, false
	default:
		return 0, false
	}
}

// Percentile computes linear-interpolated percentile p in [0, 1] on a sorted non-empty slice.
func Percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 || p <= 0 {
		return round2(sorted[0])
	}
	if p >= 1 {
		return round2(sorted[n-1])
	}
	idx := p * float64(n-1)
	lo := int(math.Floor(idx))
	hi := int(math.Ceil(idx))
	if lo == hi {
		return round2(sorted[lo])
	}
	frac := idx - float64(lo)
	return round2(sorted[lo] + (sorted[hi]-sorted[lo])*frac)
}

func listingAgeHours(indexed string) (float64, bool) {
	if strings.TrimSpace(indexed) == "" {
		return 0, false
	}
	t, err := time.Parse(time.RFC3339, indexed)
	if err != nil {
		return 0, false
	}
	h := time.Since(t).Hours()
	if h < 0 {
		h = 0
	}
	return h, true
}

type pricedItem struct {
	origIdx int
	val     float64
	listing fetchedListing
}

func summarizeFetchedWithRates(rows []fetchedListing, rates CurrencyRates) MarketDist {
	if len(rows) == 0 {
		return MarketDist{}
	}
	rates = rates.normalizeMissing()

	// Try unified cross-currency conversion first so minority-currency listings are NOT dropped!
	convertible := make([]pricedItem, 0, len(rows))
	distinctCurs := map[string]bool{}
	for idx, r := range rows {
		if r.Amount <= 0 {
			continue
		}
		distinctCurs[strings.ToLower(strings.TrimSpace(r.Currency))] = true
		if ex, ok := ToExalted(r.Amount, r.Currency, rates); ok {
			convertible = append(convertible, pricedItem{origIdx: idx, val: ex, listing: r})
		}
	}

	var chosen []pricedItem
	var displayCur string
	normalized := false
	divisor := 1.0

	if len(convertible) > 0 && (len(distinctCurs) > 1 || (rates.DivineToExalted > 0 || rates.ChaosToExalted > 0)) {
		chosen = convertible
		normalized = len(distinctCurs) > 1
		displayCur = "崇高石"
	} else {
		// Fallback to largest currency group when no exchange rates apply (e.g. alch/regal/vaal only)
		groups := map[string][]pricedItem{}
		for idx, r := range rows {
			if r.Amount <= 0 {
				continue
			}
			groups[r.Currency] = append(groups[r.Currency], pricedItem{origIdx: idx, val: r.Amount, listing: r})
		}
		best := ""
		for cur, items := range groups {
			if best == "" || len(items) > len(groups[best]) {
				best = cur
			}
		}
		chosen = groups[best]
		displayCur = currencyTW(best)
	}

	if len(chosen) == 0 {
		return MarketDist{}
	}

	// v2.9.0: deterministic anti-bait filtering on already-fetched listings (zero extra requests).
	baitRes := DetectBaitListings(chosen)
	baitFlags := make([]BaitFlag, len(rows))
	if baitRes.FilteredCount > 0 {
		for ci, fl := range baitRes.Flags {
			if fl.IsBait && chosen[ci].origIdx >= 0 && chosen[ci].origIdx < len(baitFlags) {
				baitFlags[chosen[ci].origIdx] = fl
			}
		}
		cleanChosen := make([]pricedItem, 0, len(baitRes.CleanIndices))
		for _, ci := range baitRes.CleanIndices {
			cleanChosen = append(cleanChosen, chosen[ci])
		}
		chosen = cleanChosen
	}

	sort.Slice(chosen, func(i, j int) bool { return chosen[i].val < chosen[j].val })

	vals := make([]float64, len(chosen))
	stale7d := 0
	fresh24h := 0
	for i, it := range chosen {
		vals[i] = it.val
		if h, ok := listingAgeHours(it.listing.Indexed); ok {
			if h >= 168 {
				stale7d++
			}
			if h < 24 {
				fresh24h++
			}
		}
	}

	medEx := Percentile(vals, 0.50)
	if displayCur == "崇高石" && rates.DivineToExalted > 0 && medEx >= rates.DivineToExalted {
		divisor = rates.DivineToExalted
		displayCur = "神聖石"
	}

	scaled := make([]float64, len(vals))
	for i, v := range vals {
		scaled[i] = round2(v / divisor)
	}

	lowest := scaled[0]
	p10 := Percentile(scaled, 0.10)
	p25 := Percentile(scaled, 0.25)
	median := Percentile(scaled, 0.50)
	p75 := Percentile(scaled, 0.75)
	trimmed := round2(trimmedMeanFloat(scaled))

	fixer := false
	weakLow := false
	if len(scaled) >= 4 && median > 0 && scaled[0] < median*0.55 {
		powers := []float64{}
		sockets := []float64{}
		for _, it := range chosen {
			p := itemPower(it.listing)
			if p > 0 {
				powers = append(powers, p)
			}
			if it.listing.Sockets > 0 {
				sockets = append(sockets, float64(it.listing.Sockets))
			}
		}
		cheapestPower := itemPower(chosen[0].listing)
		weakerPower := len(powers) >= 3 && cheapestPower > 0 && cheapestPower < medianFloat(powers)*0.85
		weakerSockets := len(sockets) >= 3 && chosen[0].listing.Sockets > 0 && float64(chosen[0].listing.Sockets) < medianFloat(sockets)
		if weakerPower || weakerSockets {
			weakLow = true
		} else {
			fixer = true
		}
	}

	liqLevel, freshRatio, staleRatio := ClassifyLiquidity(len(chosen), len(chosen), fresh24h, stale7d)

	if baitRes.FilteredCount > 0 {
		fixer = true
	}
	return MarketDist{
		FreshRatio24h:       freshRatio,
		StaleRatio7d:        staleRatio,
		LiquidityLevel:      liqLevel,
		Lowest:              lowest,
		P10:                 p10,
		P25:                 p25,
		Median:              median,
		P75:                 p75,
		TrimmedMean:         trimmed,
		Currency:            displayCur,
		Count:               len(chosen),
		PriceFixerSuspected: fixer,
		WeakLowOutlier:      weakLow,
		StaleCount7d:        stale7d,
		FreshCount24h:       fresh24h,
		Normalized:          normalized,
		FilteredBaitCount:   baitRes.FilteredCount,
		FilteredBaitReason:  baitRes.Reason,
		BaitFlags:           baitFlags,
	}
}

func itemPower(it fetchedListing) float64 {
	if it.DPS > 0 {
		return it.DPS
	}
	if it.ES > 0 {
		return it.ES
	}
	if it.Evasion > 0 {
		return it.Evasion
	}
	return it.Armour
}

// FetchCurrencyRatesStruct returns live exchange rates for a league from poe.ninja
// (fallback poe2scout), cached in memory for 15 minutes. v2.8.2: it never calls GGG Trade2,
// so currency conversion no longer consumes the shared Trade2 rate-limit bucket.
// The searcher argument is kept for API compatibility and is intentionally unused.
func (c *Client) FetchCurrencyRatesStruct(ctx context.Context, searcher MarketSearcher, league string) CurrencyRates {
	_ = searcher
	league = strings.TrimSpace(league)
	if league == "" {
		return CurrencyRates{}
	}
	q := EconomySource().LeagueCurrencyRates(ctx, league)
	return CurrencyRates{
		DivineToExalted: q.DivineToExalted,
		DivineToChaos:   q.DivineToChaos,
		ChaosToExalted:  q.ChaosToExalted,
		Extra:           q.Extra,
	}.normalizeMissing()
}

// EconomyProvider supplies league economy data from poe.ninja / poe2scout (never GGG Trade2).
type EconomyProvider interface {
	LeagueCurrencyRates(ctx context.Context, league string) meta.CurrencyQuote
	EmotionPricesExalted(ctx context.Context, league string) map[string]float64
}

var (
	economySourceMu sync.RWMutex
	economySource   EconomyProvider
)

// EconomySource returns the configured economy provider (default: meta.DefaultEconomy()).
func EconomySource() EconomyProvider {
	economySourceMu.RLock()
	defer economySourceMu.RUnlock()
	if economySource == nil {
		return meta.DefaultEconomy()
	}
	return economySource
}

// SetEconomySource overrides the economy provider (used by tests). Passing nil restores the default.
func SetEconomySource(p EconomyProvider) {
	economySourceMu.Lock()
	economySource = p
	economySourceMu.Unlock()
}
