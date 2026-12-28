package ai

import (
	"sort"
	"strings"
)

const (
	// MinListingsForTierSplit is the smallest already-fetched pool that can be
	// split into high and low price bands without a new Trade2 query.
	MinListingsForTierSplit = 6
	minPerPriceTier         = 3
	// minHighLowPriceGap is the required high-median / low-median ratio so we
	// only store reasons when the listings actually price apart.
	minHighLowPriceGap = 1.8
)

// SplitPriceTiers partitions already-fetched listings into high and low price
// bands. It never contacts Trade2. Listings that cannot be converted to 崇高石
// (missing rates for mixed currencies), bait rows, and rows without mods are skipped.
func SplitPriceTiers(listings []ListingPayload, rates CurrencyRates) (high, low []ListingPayload, ok bool) {
	rows := make([]priceScoredListing, 0, len(listings))
	for _, l := range listings {
		if l.IsBait || l.Amount <= 0 || !HasLearnableParams(l) {
			continue
		}
		ex, convOK := ToExalted(l.Amount, l.Currency, rates)
		if !convOK {
			continue
		}
		rows = append(rows, priceScoredListing{l: l, ex: ex})
	}
	if len(rows) < MinListingsForTierSplit {
		return nil, nil, false
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].ex != rows[j].ex {
			return rows[i].ex < rows[j].ex
		}
		return strings.Join(modLines(rows[i].l), ";") < strings.Join(modLines(rows[j].l), ";")
	})

	n := len(rows)
	band := n / 3
	if band < minPerPriceTier {
		band = minPerPriceTier
	}
	if 2*band > n {
		mid := n / 2
		if mid < minPerPriceTier || n-mid < minPerPriceTier {
			return nil, nil, false
		}
		low = payloadsFromScored(rows[:mid])
		high = payloadsFromScored(rows[mid:])
	} else {
		low = payloadsFromScored(rows[:band])
		high = payloadsFromScored(rows[n-band:])
	}
	if len(low) < minPerPriceTier || len(high) < minPerPriceTier {
		return nil, nil, false
	}

	lowMed := medianEx(rows[:len(low)])
	highMed := medianEx(rows[len(rows)-len(high):])
	if lowMed <= 0 || highMed < lowMed*minHighLowPriceGap {
		return nil, nil, false
	}
	return high, low, true
}

type priceScoredListing struct {
	l  ListingPayload
	ex float64
}

func payloadsFromScored(rows []priceScoredListing) []ListingPayload {
	out := make([]ListingPayload, len(rows))
	for i, r := range rows {
		out[i] = r.l
	}
	return out
}

func medianEx(rows []priceScoredListing) float64 {
	if len(rows) == 0 {
		return 0
	}
	vals := make([]float64, len(rows))
	for i, r := range rows {
		vals[i] = r.ex
	}
	sort.Float64s(vals)
	return Percentile(vals, 0.5)
}

func modLines(l ListingPayload) []string {
	out := make([]string, 0, len(l.Mods))
	for _, m := range l.Mods {
		if s := strings.TrimSpace(m); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func listingToFetched(l ListingPayload) fetchedListing {
	p := EffectiveListingParams(l)
	return fetchedListing{
		Amount:    l.Amount,
		Currency:  l.Currency,
		Indexed:   l.Indexed,
		Account:   l.Account,
		Online:    l.Online,
		Instant:   l.Instant,
		Mods:      append([]string(nil), l.Mods...),
		DPS:       p.DPS,
		PDPS:      p.PDPS,
		EDPS:      p.EDPS,
		Armour:    p.Armour,
		Evasion:   p.Evasion,
		ES:        p.ES,
		Ilvl:      p.Ilvl,
		Corrupted: p.Corrupted,
		Sockets:   p.Sockets,
		Summary:   l.Summary,
		Params:    p,
	}
}

func payloadsToFetched(listings []ListingPayload) []fetchedListing {
	out := make([]fetchedListing, 0, len(listings))
	for _, l := range listings {
		out = append(out, listingToFetched(l))
	}
	return out
}

// CompareListingPayloads diffs affix frequency and magnitude between already
// fetched high-price and low-price listings. It does not invent mods or prices
// that are not present on those listings.
func CompareListingPayloads(high, low []ListingPayload, rates CurrencyRates) TierComparison {
	return computeTierComparison(payloadsToFetched(high), payloadsToFetched(low), rates)
}

// ItemHasAffixPattern reports whether the item text matches a normalized
// "#" placeholder pattern produced from real listing mods.
func ItemHasAffixPattern(item ItemPayload, pattern string) bool {
	pat := strings.TrimSpace(pattern)
	if pat == "" {
		return false
	}
	for _, m := range item.Mods {
		p, _, ok := normalizeModPattern(m.Text)
		if ok && p == pat {
			return true
		}
	}
	for _, u := range item.UnmappedMods {
		p, _, ok := normalizeModPattern(u)
		if ok && p == pat {
			return true
		}
	}
	for _, u := range item.RuneMods {
		p, _, ok := normalizeModPattern(u)
		if ok && p == pat {
			return true
		}
	}
	return false
}

// MatchingLearnedHints returns stored listing-comparison hints that apply to
// this item via a matching valuation parameter or affix pattern.
func MatchingLearnedHints(req EvaluateRequest) []LearnedMarketHint {
	if len(req.LearnedMarket) == 0 {
		return nil
	}
	out := make([]LearnedMarketHint, 0, len(req.LearnedMarket))
	for _, h := range req.LearnedMarket {
		keep := false
		for _, p := range h.Patterns {
			if ItemHasAffixPattern(req.Item, p) {
				keep = true
				break
			}
		}
		if !keep {
			for _, d := range h.Params {
				if ItemMatchesParamPremium(req.Item, d) || ItemMatchesParamCheap(req.Item, d) {
					keep = true
					break
				}
			}
		}
		if keep {
			out = append(out, h)
		}
	}
	return out
}
