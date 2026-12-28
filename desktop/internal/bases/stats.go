package bases

import (
	"math"
	"sort"
	"strings"
	"time"
)

type marketStats struct {
	Count    int
	Lowest   float64
	P10      float64
	P25      float64
	Median   float64
	P75      float64
	Currency string
	Fresh24h int
	Stale7d  int
	Liq      string
}

func comparableCraftingRarity(rarity string) bool {
	r := strings.ToLower(strings.TrimSpace(rarity))
	return r == "normal" || r == "magic"
}

func listingMatchesItem(l Listing, it Item) bool {
	if l.Amount <= 0 || l.IsBait {
		return false
	}
	if !comparableCraftingRarity(l.Rarity) {
		return false
	}
	if ilvl := itemIlvl(it); ilvl > 0 {
		if l.Ilvl != ilvl {
			return false
		}
	}
	if it.Sockets >= 2 {
		if l.Sockets < it.Sockets {
			return false
		}
	} else if l.Sockets >= 2 {
		return false
	}
	return true
}

func filterComparableListings(listings []Listing, it Item) []Listing {
	out := make([]Listing, 0, len(listings))
	for _, l := range listings {
		if listingMatchesItem(l, it) {
			out = append(out, l)
		}
	}
	return out
}

func comparableBase(l Listing) bool {
	return l.Amount > 0 && !l.IsBait && comparableCraftingRarity(l.Rarity)
}

func summarizeListings(listings []Listing) marketStats {
	var comps []Listing
	for _, l := range listings {
		if comparableBase(l) {
			comps = append(comps, l)
		}
	}
	if len(comps) == 0 {
		return marketStats{}
	}

	groups := map[string][]Listing{}
	for _, l := range comps {
		cur := strings.ToLower(strings.TrimSpace(l.Currency))
		if cur == "" {
			cur = "exalted"
		}
		groups[cur] = append(groups[cur], l)
	}
	best := ""
	for cur, items := range groups {
		if best == "" || len(items) > len(groups[best]) {
			best = cur
		}
	}
	chosen := groups[best]
	sort.Slice(chosen, func(i, j int) bool { return chosen[i].Amount < chosen[j].Amount })

	if n := len(chosen); n >= 4 {
		med := percentileAmounts(chosen, 0.50)
		filtered := chosen[:0]
		for _, l := range chosen {
			if l.Amount < med*0.4 {
				continue
			}
			filtered = append(filtered, l)
		}
		if len(filtered) >= 2 {
			chosen = filtered
		}
	}

	vals := make([]float64, len(chosen))
	fresh, stale := 0, 0
	now := time.Now()
	for i, l := range chosen {
		vals[i] = l.Amount
		if h, ok := listingAgeHours(l.Indexed, now); ok {
			if h < 24 {
				fresh++
			}
			if h >= 168 {
				stale++
			}
		}
	}
	sort.Float64s(vals)
	st := marketStats{
		Count:    len(vals),
		Lowest:   vals[0],
		P10:      percentile(vals, 0.10),
		P25:      percentile(vals, 0.25),
		Median:   percentile(vals, 0.50),
		P75:      percentile(vals, 0.75),
		Currency: currencyTW(best),
		Fresh24h: fresh,
		Stale7d:  stale,
	}
	st.Liq = classifyLiq(st.Count, st.Fresh24h, st.Stale7d)
	return st
}

func percentileAmounts(items []Listing, p float64) float64 {
	vals := make([]float64, len(items))
	for i, it := range items {
		vals[i] = it.Amount
	}
	sort.Float64s(vals)
	return percentile(vals, p)
}

func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return round2(sorted[0])
	}
	if p <= 0 {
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

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func listingAgeHours(indexed string, now time.Time) (float64, bool) {
	if strings.TrimSpace(indexed) == "" {
		return 0, false
	}
	t, err := time.Parse(time.RFC3339, indexed)
	if err != nil {
		t, err = time.Parse(time.RFC3339Nano, indexed)
		if err != nil {
			return 0, false
		}
	}
	h := now.Sub(t).Hours()
	if h < 0 {
		h = 0
	}
	return h, true
}

func classifyLiq(count, fresh, stale int) string {
	if count <= 1 {
		return "illiquid"
	}
	if count > 0 && stale*2 >= count && fresh == 0 {
		return "illiquid"
	}
	if count >= 8 && fresh >= 2 {
		return "high"
	}
	if count < 4 {
		return "low"
	}
	return "medium"
}

func pickListAmount(st marketStats) float64 {
	switch st.Liq {
	case "high":
		if st.Median > 0 {
			return st.Median
		}
	case "low", "illiquid":
		if st.P10 > 0 {
			return st.P10
		}
		if st.Lowest > 0 {
			return st.Lowest
		}
	default:
		if st.P25 > 0 {
			return st.P25
		}
		if st.Median > 0 {
			return st.Median
		}
	}
	if st.Median > 0 {
		return st.Median
	}
	return st.Lowest
}

func cheapVendor(st marketStats) bool {
	if st.Median <= 0 {
		return false
	}
	cur := st.Currency
	if cur == "崇高石" || cur == "exalted" {
		return st.Median <= 1
	}
	return false
}

func quoteFromStats(league, baseEN, baseTW string, ilvl, sockets int, st marketStats, at time.Time) Quote {
	return Quote{
		Key:         quoteKey(league, baseEN, ilvl, sockets),
		League:      league,
		BaseEN:      baseEN,
		BaseTW:      baseTW,
		Ilvl:        ilvl,
		IlvlMin:     ilvl,
		Sockets:     sockets,
		SampleCount: st.Count,
		Lowest:      st.Lowest,
		P10:         st.P10,
		P25:         st.P25,
		Median:      st.Median,
		P75:         st.P75,
		Currency:    strings.ToLower(currencyCode(st.Currency)),
		CurrencyTW:  st.Currency,
		Fresh24h:    st.Fresh24h,
		Stale7d:     st.Stale7d,
		Liquidity:   st.Liq,
		FetchedAt:   at,
	}
}

func currencyCode(tw string) string {
	switch tw {
	case "神聖石":
		return "divine"
	case "混沌石":
		return "chaos"
	case "富豪石":
		return "regal"
	default:
		return "exalted"
	}
}

func statsFromQuote(q Quote) marketStats {
	return marketStats{
		Count:    q.SampleCount,
		Lowest:   q.Lowest,
		P10:      q.P10,
		P25:      q.P25,
		Median:   q.Median,
		P75:      q.P75,
		Currency: firstNonEmpty(q.CurrencyTW, currencyTW(q.Currency)),
		Fresh24h: q.Fresh24h,
		Stale7d:  q.Stale7d,
		Liq:      q.Liquidity,
	}
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func quoteKey(league, baseEN string, ilvl, sockets int) string {
	return strings.ToLower(strings.TrimSpace(league)) + "|" + strings.ToLower(strings.TrimSpace(baseEN)) + "|ilvl=" + itoa(ilvl) + "|sock=" + itoa(sockets)
}
