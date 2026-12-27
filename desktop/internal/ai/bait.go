package ai

import (
	"fmt"
	"sort"
	"strings"
)

// BaitFlag marks a single listing that was identified as an extreme low-price bait/price-fix outlier.
type BaitFlag struct {
	IsBait bool   `json:"isBait,omitempty"`
	Reason string `json:"baitReason,omitempty"`
}

// BaitFilterResult summarizes deterministic anti-bait detection on already-fetched listings.
type BaitFilterResult struct {
	FilteredCount int
	Reason        string
	Flags         []BaitFlag // aligned with original input slice indices
	CleanIndices  []int      // original indices kept for clean price statistics
}

// DetectBaitListings flags extreme low-price bait / 1E price-fix listings without making any extra requests.
// Input items must already have normalized positive prices in val (e.g. Exalted equivalent or same-currency amount).
func DetectBaitListings(items []pricedItem) BaitFilterResult {
	n := len(items)
	res := BaitFilterResult{
		Flags:        make([]BaitFlag, n),
		CleanIndices: make([]int, 0, n),
	}
	if n == 0 {
		return res
	}
	for i := 0; i < n; i++ {
		res.CleanIndices = append(res.CleanIndices, i)
	}
	// Require at least 5 priced listings so we never over-filter small samples.
	if n < 5 {
		return res
	}

	type indexedItem struct {
		origIdx int
		val     float64
		listing fetchedListing
	}
	sorted := make([]indexedItem, n)
	powers := make([]float64, 0, n)
	sockets := make([]float64, 0, n)
	for i, it := range items {
		sorted[i] = indexedItem{origIdx: i, val: it.val, listing: it.listing}
		if p := itemPower(it.listing); p > 0 {
			powers = append(powers, p)
		}
		if it.listing.Sockets > 0 {
			sockets = append(sockets, float64(it.listing.Sockets))
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].val < sorted[j].val })

	vals := make([]float64, n)
	for i, it := range sorted {
		vals[i] = it.val
	}

	medianPower := 0.0
	if len(powers) >= 3 {
		medianPower = medianFloat(powers)
	}
	medianSockets := 0.0
	if len(sockets) >= 3 {
		medianSockets = medianFloat(sockets)
	}
	isWeakerItem := func(l fetchedListing) bool {
		if medianPower > 0 {
			p := itemPower(l)
			if p > 0 && p < medianPower*0.85 {
				return true
			}
		}
		if medianSockets >= 2 && l.Sockets > 0 && float64(l.Sockets) < medianSockets {
			return true
		}
		return false
	}

	rawMedian := Percentile(vals, 0.50)
	// Also compute upper-body median (skipping up to bottom 30%, keeping >=3 items) so a 2-3 item 1E wall
	// in a 6-8 item sample doesn't hide itself by dragging down rawMedian.
	skip := n * 3 / 10
	if n-skip < 3 {
		skip = n - 3
	}
	if skip < 0 {
		skip = 0
	}
	bodyMedian := Percentile(vals[skip:], 0.50)
	refMedian := rawMedian
	if bodyMedian > refMedian {
		// Only adopt bodyMedian when there is a real floor jump above the skipped prefix.
		if skip > 0 && sorted[skip-1].val > 0 && sorted[skip].val >= sorted[skip-1].val*2.5 {
			refMedian = bodyMedian
		}
	}
	if refMedian <= 0 {
		return res
	}

	maxRemovable := n - 3
	if maxRemovable <= 0 {
		return res
	}

	flaggedSorted := make([]bool, n)
	reasonsSorted := make([]string, n)
	flaggedCount := 0

	// Pass 1: Repeated identical ultra-low listings from the exact same seller account.
	type sellerPriceKey struct {
		acc   string
		price int64 // rounded to 0.01
	}
	spIndices := map[sellerPriceKey][]int{}
	for i, it := range sorted {
		acc := strings.ToLower(strings.TrimSpace(it.listing.Account))
		if acc == "" {
			continue
		}
		if it.val <= refMedian*0.45 {
			k := sellerPriceKey{acc: acc, price: int64(it.val*100 + 0.5)}
			spIndices[k] = append(spIndices[k], i)
		}
	}
	for _, idxs := range spIndices {
		if len(idxs) < 2 {
			continue
		}
		lowVal := sorted[idxs[0]].val
		// Verify there is a meaningful gap above this repeated price.
		if refMedian < lowVal*2.0 {
			continue
		}
		for _, si := range idxs {
			if flaggedCount >= maxRemovable {
				break
			}
			if isWeakerItem(sorted[si].listing) {
				continue
			}
			if !flaggedSorted[si] {
				flaggedSorted[si] = true
				reasonsSorted[si] = "同賣家重複超低價"
				flaggedCount++
			}
		}
	}

	// Pass 2: Extreme low front wall (e.g. 1E bait or <= 25% of reference median with a sharp >= 2.5x gap).
	candidateEnd := 0
	for i := 0; i < n && i < maxRemovable; i++ {
		v := sorted[i].val
		isOneEx := v <= 1.01 && strings.Contains(strings.ToLower(sorted[i].listing.Currency), "exalt")
		if v <= refMedian*0.25 || (isOneEx && refMedian >= 4.0) {
			candidateEnd = i + 1
		} else {
			break
		}
	}
	if candidateEnd > 0 && candidateEnd < n {
		maxCandVal := sorted[candidateEnd-1].val
		firstCleanVal := sorted[candidateEnd].val
		if maxCandVal > 0 && firstCleanVal/maxCandVal >= 2.5 {
			for i := 0; i < candidateEnd; i++ {
				if flaggedSorted[i] {
					continue
				}
				if flaggedCount >= maxRemovable {
					break
				}
				if isWeakerItem(sorted[i].listing) {
					continue
				}
				flaggedSorted[i] = true
				isOneEx := sorted[i].val <= 1.01 && strings.Contains(strings.ToLower(sorted[i].listing.Currency), "exalt")
				if isOneEx {
					reasonsSorted[i] = "1 崇高石疑似釣魚單"
				} else {
					reasonsSorted[i] = "低於市價 25% 且斷層明顯"
				}
				flaggedCount++
			}
		}
	}

	if flaggedCount == 0 {
		return res
	}

	// Safety check: ensure at least 3 clean listings remain.
	if n-flaggedCount < 3 {
		return res
	}

	clean := make([]int, 0, n-flaggedCount)
	oneExCount := 0
	sameSellerCount := 0
	for i, it := range sorted {
		if flaggedSorted[i] {
			res.Flags[it.origIdx] = BaitFlag{
				IsBait: true,
				Reason: reasonsSorted[i],
			}
			if strings.Contains(reasonsSorted[i], "1 崇高石") {
				oneExCount++
			} else if strings.Contains(reasonsSorted[i], "同賣家") {
				sameSellerCount++
			}
		} else {
			clean = append(clean, it.origIdx)
		}
	}
	sort.Ints(clean)
	res.FilteredCount = flaggedCount
	res.CleanIndices = clean
	switch {
	case oneExCount == flaggedCount:
		res.Reason = fmt.Sprintf("已自動剔除 %d 筆 1 崇高石疑似釣魚單", flaggedCount)
	case sameSellerCount == flaggedCount:
		res.Reason = fmt.Sprintf("已自動剔除 %d 筆同賣家重複超低價單", flaggedCount)
	default:
		res.Reason = fmt.Sprintf("已自動剔除 %d 筆極端低價疑似釣魚單", flaggedCount)
	}
	return res
}
