package arbitrage

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Known gold fees per RECEIVED unit on Alva's Currency Exchange.
// Fees are charged on the item/currency you receive.
// Source: poe2db / timesaver.gg (2026-12); in-game UI remains authoritative.
var knownGoldFeePerUnit = map[string]int{
	"exalted":       120,
	"chaos":         160,
	"divine":        800,
	"mirror":        25000,
	"hinekoras-lock": 6000,
	"annul":         320,
	"vaal":          120,
	"regal":         100,
	"alch":          100,
	"chance":        100,
	BaseExalted:     120,
	BaseChaos:       160,
	BaseDivine:      800,
}

// GoldFeePerUnit returns the known gold fee per received unit and whether it is known.
func GoldFeePerUnit(currencyOrID string) (int, bool) {
	k := strings.ToLower(strings.TrimSpace(currencyOrID))
	if fee, ok := knownGoldFeePerUnit[k]; ok {
		return fee, true
	}
	if fee, ok := knownGoldFeePerUnit[currencyOrID]; ok {
		return fee, true
	}
	return 0, false
}

// BestAlvaRatio finds the smallest positive integer item quantity a (1 <= a <= maxDenom)
// such that b = round(rate * a) >= 1 and relative error |b/a - rate|/rate <= maxErrorPct/100.
// If no ratio meets maxErrorPct within maxDenom, returns the closest integer ratio within maxDenom.
func BestAlvaRatio(rate float64, maxDenom int, maxErrorPct float64) AlvaRatio {
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return AlvaRatio{ItemQty: 1, CurrencyQty: 1, Display: "1 : 1"}
	}
	if maxDenom <= 0 {
		maxDenom = 100
	}
	if maxErrorPct <= 0 {
		maxErrorPct = 0.4
	}

	var bestFallback AlvaRatio
	bestFallbackErr := math.MaxFloat64

	for a := 1; a <= maxDenom; a++ {
		b := int(math.Round(rate * float64(a)))
		if b < 1 {
			continue
		}
		// Reduce by gcd so we don't report redundant multiples.
		g := gcdInt(a, b)
		ra, rb := a/g, b/g
		approx := float64(rb) / float64(ra)
		errPct := math.Abs(approx-rate) / rate * 100.0
		cand := AlvaRatio{
			ItemQty:     ra,
			CurrencyQty: rb,
			Display:     fmt.Sprintf("%d : %d", ra, rb),
			ExactRate:   round4(rate),
			ApproxRate:  round4(approx),
			ErrorPct:    round3(errPct),
		}
		if errPct <= maxErrorPct {
			return cand
		}
		if errPct < bestFallbackErr {
			bestFallbackErr = errPct
			bestFallback = cand
		}
	}

	if bestFallback.ItemQty == 0 {
		// Very small rate (< 0.5 / maxDenom): invert so 1 currency buys N items.
		inv := int(math.Round(1.0 / rate))
		if inv < 1 {
			inv = 1
		}
		approx := 1.0 / float64(inv)
		errPct := math.Abs(approx-rate) / rate * 100.0
		return AlvaRatio{
			ItemQty:     inv,
			CurrencyQty: 1,
			Display:     fmt.Sprintf("%d : 1", inv),
			ExactRate:   round4(rate),
			ApproxRate:  round4(approx),
			ErrorPct:    round3(errPct),
		}
	}
	return bestFallback
}

// TopAlvaRatios returns up to count progressively more accurate small-integer Alva ratios
// (Pareto frontier of small ItemQty vs low ErrorPct) using continued fractions + bounded search.
func TopAlvaRatios(rate float64, maxDenom int, count int) []AlvaRatio {
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return nil
	}
	if maxDenom <= 0 {
		maxDenom = 100
	}
	if count <= 0 {
		count = 4
	}

	seen := map[[2]int]bool{}
	var frontier []AlvaRatio
	bestErr := math.MaxFloat64

	// Walk a = 1..maxDenom and record every new strict improvement in relative error.
	for a := 1; a <= maxDenom; a++ {
		b := int(math.Round(rate * float64(a)))
		if b < 1 {
			continue
		}
		g := gcdInt(a, b)
		ra, rb := a/g, b/g
		key := [2]int{ra, rb}
		if seen[key] {
			continue
		}
		approx := float64(rb) / float64(ra)
		errPct := math.Abs(approx-rate) / rate * 100.0
		if errPct < bestErr-1e-9 {
			seen[key] = true
			bestErr = errPct
			frontier = append(frontier, AlvaRatio{
				ItemQty:     ra,
				CurrencyQty: rb,
				Display:     fmt.Sprintf("%d : %d", ra, rb),
				ExactRate:   round4(rate),
				ApproxRate:  round4(approx),
				ErrorPct:    round3(errPct),
			})
			if errPct < 0.005 {
				break
			}
		}
	}

	if len(frontier) == 0 {
		return []AlvaRatio{BestAlvaRatio(rate, maxDenom, 0.4)}
	}
	if len(frontier) <= count {
		return frontier
	}
	// Keep the simplest ratio, the best <= 0.4% ratio, and the most accurate ratios.
	out := make([]AlvaRatio, 0, count)
	out = append(out, frontier[0])
	// Pick evenly spaced / best remaining up to count.
	rem := frontier[1:]
	sort.Slice(rem, func(i, j int) bool {
		if rem[i].ErrorPct != rem[j].ErrorPct {
			return rem[i].ErrorPct < rem[j].ErrorPct
		}
		return rem[i].ItemQty < rem[j].ItemQty
	})
	for _, r := range rem {
		if len(out) >= count {
			break
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ItemQty < out[j].ItemQty })
	return out
}

const (
	maxAlvaRate     = 1e7
	maxAlvaBudget   = 1e9
	maxAlvaQty      = 1_000_000
	maxAlvaGoldCost = 1_000_000_000
)

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func safeGoldCost(units float64, feePerUnit int) int {
	if !isFinite(units) || units <= 0 || feePerUnit <= 0 {
		return 0
	}
	raw := math.Round(units) * float64(feePerUnit)
	if !isFinite(raw) || raw >= float64(maxAlvaGoldCost) {
		return maxAlvaGoldCost
	}
	return int(raw)
}

// CalculateFlip computes optimal Alva posting ratios, gold fees, net profit, ROI %,
// and profit per 1,000 gold for a custom or pre-filled flip setup.
func CalculateFlip(req CalcRequest) CalcResponse {
	if !isFinite(req.BuyRate) || !isFinite(req.SellRate) ||
		!isFinite(req.ReturnRate) || !isFinite(req.Budget) ||
		!isFinite(req.DivineToExalt) || !isFinite(req.ChaosToExalt) {
		return CalcResponse{OK: false, Error: "輸入數值不可為 NaN 或無窮大"}
	}
	if req.BuyRate <= 0 || req.SellRate <= 0 || req.BuyRate > maxAlvaRate || req.SellRate > maxAlvaRate {
		return CalcResponse{OK: false, Error: "買入與賣出匯率必須大於 0 且不超過 10,000,000"}
	}
	if req.Budget < 0 || req.Budget > maxAlvaBudget {
		return CalcResponse{OK: false, Error: "預算必須介於 0 與 1,000,000,000 之間"}
	}
	if req.ReturnRate < 0 || req.ReturnRate > maxAlvaRate {
		return CalcResponse{OK: false, Error: "回程匯率超出合理範圍"}
	}

	buyCur := normalizeRefCurrency(req.BuyCurrency, "exalted")
	sellCur := normalizeRefCurrency(req.SellCurrency, "chaos")
	maxDenom := req.MaxDenom
	if maxDenom <= 0 || maxDenom > 500 {
		maxDenom = 100
	}

	d2e := req.DivineToExalt
	if d2e <= 0 || d2e > maxAlvaRate {
		d2e = 370.0
	}
	c2e := req.ChaosToExalt
	if c2e <= 0 || c2e > maxAlvaRate {
		c2e = 16.0
	}

	toExalted := func(cur string, amt float64) float64 {
		switch cur {
		case "divine":
			return amt * d2e
		case "chaos":
			return amt * c2e
		default:
			return amt
		}
	}

	retRate := req.ReturnRate
	if retRate <= 0 {
		retRate = toExalted(sellCur, 1.0) / toExalted(buyCur, 1.0)
	}

	qty := req.Quantity
	if qty <= 0 && req.Budget > 0 && req.BuyRate > 0 {
		rawQty := math.Floor(req.Budget / req.BuyRate)
		if !isFinite(rawQty) || rawQty >= float64(maxAlvaQty) {
			qty = maxAlvaQty
		} else {
			qty = int(rawQty)
		}
	}
	if qty < 1 {
		qty = 1
	}
	if qty > maxAlvaQty {
		qty = maxAlvaQty
	}

	buyTotal := float64(qty) * req.BuyRate
	sellProceeds := float64(qty) * req.SellRate
	returnProceeds := sellProceeds * retRate

	netProfitBuy := returnProceeds - buyTotal
	netProfitEx := toExalted(buyCur, netProfitBuy)
	netProfitDiv := 0.0
	if d2e > 0 {
		netProfitDiv = netProfitEx / d2e
	}

	roiPct := 0.0
	if buyTotal > 0 {
		roiPct = (netProfitBuy / buyTotal) * 100.0
	}

	sellFeeUnit, _ := GoldFeePerUnit(sellCur)
	buyFeeUnit, _ := GoldFeePerUnit(buyCur)
	goldSell := safeGoldCost(sellProceeds, sellFeeUnit)
	goldReturn := safeGoldCost(returnProceeds, buyFeeUnit)
	goldTotal := goldSell
	if req.IncludeReturn {
		if goldTotal > maxAlvaGoldCost-goldReturn {
			goldTotal = maxAlvaGoldCost
		} else {
			goldTotal += goldReturn
		}
	}

	profitPer1kStop := 0.0
	if goldSell > 0 {
		profitPer1kStop = netProfitEx / float64(goldSell) * 1000.0
	}
	profitPer1kLoop := 0.0
	if goldSell+goldReturn > 0 {
		profitPer1kLoop = netProfitEx / float64(goldSell+goldReturn) * 1000.0
	}

	return CalcResponse{
		OK:                  true,
		ItemNameTW:          strings.TrimSpace(req.ItemNameTW),
		BuyCurrency:         buyCur,
		BuyCurrencyTW:       CurrencyNameTW(buyCur),
		SellCurrency:        sellCur,
		SellCurrencyTW:      CurrencyNameTW(sellCur),
		Quantity:            qty,
		BuyTotal:            round2(buyTotal),
		SellProceeds:        round2(sellProceeds),
		ReturnProceeds:      round2(returnProceeds),
		NetProfitBuyCur:     round2(netProfitBuy),
		NetProfitExalted:    round2(netProfitEx),
		NetProfitDivine:     round3(netProfitDiv),
		ROIPct:              round2(roiPct),
		GoldCostSellLeg:     goldSell,
		GoldCostReturnLeg:   goldReturn,
		GoldCostTotal:       goldTotal,
		ProfitPer1kGoldStop: round2(profitPer1kStop),
		ProfitPer1kGoldLoop: round2(profitPer1kLoop),
		BuyGoldNote:         "買入腿收到物品之金幣費依物品而異，請以遊戲內顯示為準",
		BuyRatios:           TopAlvaRatios(req.BuyRate, maxDenom, 4),
		SellRatios:          TopAlvaRatios(req.SellRate, maxDenom, 4),
		ReturnRatios:        TopAlvaRatios(retRate, maxDenom, 3),
	}
}

func normalizeRefCurrency(raw, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "exalted", "exalt", "e":
		return "exalted"
	case "chaos", "c":
		return "chaos"
	case "divine", "div", "d":
		return "divine"
	default:
		return fallback
	}
}

func gcdInt(a, b int) int {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	if a == 0 {
		return 1
	}
	return a
}

func round2(v float64) float64 {
	if !isFinite(v) {
		return 0
	}
	return math.Round(v*100) / 100
}
func round3(v float64) float64 {
	if !isFinite(v) {
		return 0
	}
	return math.Round(v*1000) / 1000
}
func round4(v float64) float64 {
	if !isFinite(v) {
		return 0
	}
	return math.Round(v*10000) / 10000
}
