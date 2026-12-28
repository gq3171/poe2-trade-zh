package arbitrage

// worstCaseBuyVWAP is the expensive edge of the recent buy ratio band.
func worstCaseBuyVWAP(r ArbitrageRoute) float64 {
	if r.BuyLeg.RatioHigh > 0 {
		return r.BuyLeg.RatioHigh
	}
	return r.BuyLeg.VWAP
}

// worstCaseSellVWAP is the cheap edge of the recent sell ratio band.
func worstCaseSellVWAP(r ArbitrageRoute) float64 {
	if r.SellLeg.RatioLow > 0 {
		return r.SellLeg.RatioLow
	}
	return r.SellLeg.VWAP
}

// WorstCaseIntegerProfit is min-trade PnL if the buy fills at the band high
// and the sell fills at the band low. Leftover items stay unsold.
func WorstCaseIntegerProfit(r ArbitrageRoute) (float64, bool) {
	t := MinProfitableTrade(r)
	if t.BuyQty < 1 || t.SellQty < 1 {
		return 0, false
	}
	buyHi := worstCaseBuyVWAP(r)
	sellLo := worstCaseSellVWAP(r)
	if buyHi <= 0 || sellLo <= 0 {
		return 0, false
	}
	buyToEx, sellToEx, ok := exaltedFactors(r)
	if !ok {
		return 0, false
	}
	costEx := float64(t.BuyQty) * buyHi * buyToEx
	proceedsEx := float64(t.SellQty) * sellLo * sellToEx
	return round2(proceedsEx - costEx), true
}

// MinTradeSurvivesWorstCase is true only if the minimum profitable Alva trade
// still makes money at the worse edges of the recent ratio band.
func MinTradeSurvivesWorstCase(r ArbitrageRoute) bool {
	if profit, ok := WorstCaseIntegerProfit(r); ok {
		return profit > 0
	}
	return r.AdverseROI6hPct > 0
}
