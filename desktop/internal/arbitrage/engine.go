package arbitrage

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

type pairKey struct {
	A string
	B string
}

func makePairKey(x, y string) pairKey {
	if x < y {
		return pairKey{A: x, B: y}
	}
	return pairKey{A: y, B: x}
}

// MarketObs stores one hour's observation for a currency exchange pair.
type MarketObs struct {
	A          string
	B          string
	VolA       int64
	VolB       int64
	HighStockA int64
	HighStockB int64
	LowRatA    int64
	LowRatB    int64
	HighRatA   int64
	HighRatB   int64
}

// HourSnapshot holds all markets for one league in a single UTC hour.
type HourSnapshot struct {
	Epoch int64
	Pairs map[pairKey]MarketObs
}

// NinjaSparkInfo holds optional 7-day trend metadata from poe.ninja overview.
type NinjaSparkInfo struct {
	Change7dPct float64
	Sparkline7d []float64
}

type directionalObs struct {
	Epoch  int64
	VWAP   float64 // units of ref per 1 unit of item
	Lo     float64
	Hi     float64
	VolX   int64
	VolY   int64
	StockX int64
	StockY int64
}

func getDirectional(h HourSnapshot, item, ref string) (directionalObs, bool) {
	obs, ok := h.Pairs[makePairKey(item, ref)]
	if !ok {
		return directionalObs{}, false
	}
	var vx, vy, sx, sy, lrx, lry, hrx, hry int64
	if obs.A == item && obs.B == ref {
		vx, vy = obs.VolA, obs.VolB
		sx, sy = obs.HighStockA, obs.HighStockB
		lrx, lry = obs.LowRatA, obs.LowRatB
		hrx, hry = obs.HighRatA, obs.HighRatB
	} else {
		vx, vy = obs.VolB, obs.VolA
		sx, sy = obs.HighStockB, obs.HighStockA
		lrx, lry = obs.LowRatB, obs.LowRatA
		hrx, hry = obs.HighRatB, obs.HighRatA
	}
	if vx <= 0 || vy <= 0 {
		return directionalObs{}, false
	}
	vwap := float64(vy) / float64(vx)
	lo, hi := vwap, vwap
	if lrx > 0 && lry > 0 && hrx > 0 && hry > 0 {
		r1 := float64(lry) / float64(lrx)
		r2 := float64(hry) / float64(hrx)
		lo = math.Min(r1, r2)
		hi = math.Max(r1, r2)
	}
	return directionalObs{
		Epoch:  h.Epoch,
		VWAP:   vwap,
		Lo:     lo,
		Hi:     hi,
		VolX:   vx,
		VolY:   vy,
		StockX: sx,
		StockY: sy,
	}, true
}

type windowSummary struct {
	VWAP         float64
	Lo           float64
	Hi           float64
	HoursTraded  int
	VolX         int64
	VolY         int64
	LastVolX     int64
	LastVWAP     float64
	HighestStock int64
}

func summarizeWindow(hours []HourSnapshot, item, ref string) (windowSummary, bool) {
	var pts []directionalObs
	for _, h := range hours {
		if d, ok := getDirectional(h, item, ref); ok {
			pts = append(pts, d)
		}
	}
	if len(pts) == 0 {
		return windowSummary{}, false
	}
	var sumVX, sumVY int64
	var maxStock int64
	los := make([]float64, 0, len(pts))
	his := make([]float64, 0, len(pts))
	for _, p := range pts {
		sumVX += p.VolX
		sumVY += p.VolY
		if p.StockX > maxStock {
			maxStock = p.StockX
		}
		los = append(los, p.Lo)
		his = append(his, p.Hi)
	}
	if sumVX <= 0 || sumVY <= 0 {
		return windowSummary{}, false
	}
	sort.Float64s(los)
	sort.Float64s(his)
	last := pts[len(pts)-1]
	return windowSummary{
		VWAP:         float64(sumVY) / float64(sumVX),
		Lo:           los[len(los)/2],
		Hi:           his[len(his)/2],
		HoursTraded:  len(pts),
		VolX:         sumVX,
		VolY:         sumVY,
		LastVolX:     last.VolX,
		LastVWAP:     last.VWAP,
		HighestStock: maxStock,
	}, true
}

var refCodeToBase = map[string]string{
	"exalted": BaseExalted,
	"chaos":   BaseChaos,
	"divine":  BaseDivine,
}

type routePairDef struct {
	Buy      string
	Sell     string
	Key      string
	LabelTW  string
	Priority int
}

var candidateRouteDefs = []routePairDef{
	{Buy: "exalted", Sell: "chaos", Key: "exalted->chaos", LabelTW: "崇高 → 混沌", Priority: 1},
	{Buy: "exalted", Sell: "divine", Key: "exalted->divine", LabelTW: "崇高 → 神聖", Priority: 2},
	{Buy: "chaos", Sell: "divine", Key: "chaos->divine", LabelTW: "混沌 → 神聖", Priority: 3},
	{Buy: "chaos", Sell: "exalted", Key: "chaos->exalted", LabelTW: "混沌 → 崇高", Priority: 4},
	{Buy: "divine", Sell: "chaos", Key: "divine->chaos", LabelTW: "神聖 → 混沌", Priority: 5},
	{Buy: "divine", Sell: "exalted", Key: "divine->exalted", LabelTW: "神聖 → 崇高", Priority: 6},
}

// ComputeRates extracts Divine/Exalted/Chaos cross rates from the given hours (newest last).
func ComputeRates(hours []HourSnapshot) CurrencyRates {
	var r CurrencyRates
	if len(hours) == 0 {
		return r
	}
	w6 := hours
	if len(w6) > 6 {
		w6 = hours[len(hours)-6:]
	}
	if s, ok := summarizeWindow(w6, BaseDivine, BaseExalted); ok {
		r.DivineToExalted = round2(s.VWAP)
	}
	if s, ok := summarizeWindow(w6, BaseChaos, BaseExalted); ok {
		r.ChaosToExalted = round2(s.VWAP)
	}
	if s, ok := summarizeWindow(w6, BaseDivine, BaseChaos); ok {
		r.DivineToChaos = round2(s.VWAP)
	}
	if r.DivineToChaos <= 0 && r.DivineToExalted > 0 && r.ChaosToExalted > 0 {
		r.DivineToChaos = round2(r.DivineToExalted / r.ChaosToExalted)
	}
	if r.ChaosToExalted <= 0 && r.DivineToExalted > 0 && r.DivineToChaos > 0 {
		r.ChaosToExalted = round2(r.DivineToExalted / r.DivineToChaos)
	}
	if r.DivineToExalted <= 0 && r.DivineToChaos > 0 && r.ChaosToExalted > 0 {
		r.DivineToExalted = round2(r.DivineToChaos * r.ChaosToExalted)
	}
	return r
}

// ComputeArbitrage computes filtered, ranked cross-currency arbitrage routes from hourly snapshots.
// hours must be sorted ascending by Epoch (oldest first, newest last).
func ComputeArbitrage(hours []HourSnapshot, metaMap map[string]ItemMeta, resolver *DictResolver) ([]ArbitrageRoute, CurrencyRates) {
	if len(hours) == 0 {
		return nil, CurrencyRates{}
	}
	sort.Slice(hours, func(i, j int) bool { return hours[i].Epoch < hours[j].Epoch })

	rates := ComputeRates(hours)
	if rates.DivineToExalted <= 0 {
		rates.DivineToExalted = 370
	}
	if rates.ChaosToExalted <= 0 {
		rates.ChaosToExalted = 16
	}
	if rates.DivineToChaos <= 0 {
		rates.DivineToChaos = round2(rates.DivineToExalted / rates.ChaosToExalted)
	}

	h1 := hours[len(hours)-1:]
	h6 := hours
	if len(h6) > 6 {
		h6 = hours[len(hours)-6:]
	}
	h24 := hours
	if len(h24) > 24 {
		h24 = hours[len(hours)-24:]
	}

	refToExalted := map[string]float64{
		"exalted": 1.0,
		"chaos":   rates.ChaosToExalted,
		"divine":  rates.DivineToExalted,
	}

	// Collect all distinct non-reference items present in the latest hour.
	itemSet := map[string]struct{}{}
	for pk := range h1[0].Pairs {
		if pk.A != BaseExalted && pk.A != BaseChaos && pk.A != BaseDivine {
			itemSet[pk.A] = struct{}{}
		}
		if pk.B != BaseExalted && pk.B != BaseChaos && pk.B != BaseDivine {
			itemSet[pk.B] = struct{}{}
		}
	}

	// Adaptive thresholds when fewer than 6 hours are loaded (e.g. 1h SnapshotPairs fallback).
	minHours := 4
	minItemVol := int64(30)
	minExaltVol := 15000.0
	if len(h6) < 4 {
		minHours = 1
		minItemVol = 10
		minExaltVol = 2500.0
	}

	// Precompute cross conversion summaries for reference pairs.
	convRate := func(fromCur, toCur string, win []HourSnapshot) (windowSummary, bool) {
		if s, ok := summarizeWindow(win, refCodeToBase[fromCur], refCodeToBase[toCur]); ok {
			return s, true
		}
		// Fallback to derived rate if direct pair missing in window.
		val := refToExalted[fromCur] / refToExalted[toCur]
		return windowSummary{VWAP: val, Lo: val, Hi: val, HoursTraded: len(win)}, val > 0
	}

	var routes []ArbitrageRoute
	for itemID := range itemSet {
		meta := resolveItemMeta(itemID, metaMap, resolver)

		for _, def := range candidateRouteDefs {
			buyBase := refCodeToBase[def.Buy]
			sellBase := refCodeToBase[def.Sell]

			sBuy6, okB6 := summarizeWindow(h6, itemID, buyBase)
			sSell6, okS6 := summarizeWindow(h6, itemID, sellBase)
			if !okB6 || !okS6 {
				continue
			}

			// Liquidity filter.
			if sBuy6.HoursTraded < minHours || sSell6.HoursTraded < minHours {
				continue
			}
			if sBuy6.VolX < minItemVol || sSell6.VolX < minItemVol {
				continue
			}
			buyVolEx := float64(sBuy6.VolY) * refToExalted[def.Buy]
			sellVolEx := float64(sSell6.VolY) * refToExalted[def.Sell]
			if buyVolEx < minExaltVol || sellVolEx < minExaltVol {
				continue
			}

			// Must also have latest-hour observation on both legs.
			sBuy1, okB1 := summarizeWindow(h1, itemID, buyBase)
			sSell1, okS1 := summarizeWindow(h1, itemID, sellBase)
			if !okB1 || !okS1 {
				continue
			}

			conv6, okC6 := convRate(def.Sell, def.Buy, h6)
			conv1, okC1 := convRate(def.Sell, def.Buy, h1)
			if !okC6 || !okC1 || conv6.VWAP <= 0 || conv1.VWAP <= 0 {
				continue
			}

			gross1 := (1.0/sBuy1.VWAP)*sSell1.VWAP*conv1.VWAP - 1.0
			gross6 := (1.0/sBuy6.VWAP)*sSell6.VWAP*conv6.VWAP - 1.0

			// 24h stability window.
			gross24 := gross6
			if len(h24) > len(h6) {
				sBuy24, okB24 := summarizeWindow(h24, itemID, buyBase)
				sSell24, okS24 := summarizeWindow(h24, itemID, sellBase)
				conv24, okC24 := convRate(def.Sell, def.Buy, h24)
				if okB24 && okS24 && okC24 && sBuy24.VWAP > 0 && conv24.VWAP > 0 {
					gross24 = (1.0/sBuy24.VWAP)*sSell24.VWAP*conv24.VWAP - 1.0
				}
			}

			// Require positive 1h and 6h gross ROI (at least +3% to be actionable).
			if gross1 <= 0.03 || gross6 <= 0.03 {
				continue
			}

			// Spread / ratio band check.
			buySpreadPct := 0.0
			if sBuy6.Lo > 0 {
				buySpreadPct = (sBuy6.Hi - sBuy6.Lo) / sBuy6.Lo * 100.0
			}
			sellSpreadPct := 0.0
			if sSell6.Lo > 0 {
				sellSpreadPct = (sSell6.Hi - sSell6.Lo) / sSell6.Lo * 100.0
			}

			// Reject extreme outlier prints with absurd spread (> 300%) or absurd gross (> 200%).
			if buySpreadPct > 300 || sellSpreadPct > 300 || gross6 > 2.0 {
				continue
			}

			adverse6 := (1.0/sBuy6.Hi)*sSell6.Lo*conv6.Lo - 1.0

			needsManual := gross6 > 0.80 || gross1 > 0.80 || buySpreadPct > 80 || sellSpreadPct > 80 || gross24 <= 0
			stabilityGrade := "穩定"
			if needsManual {
				stabilityGrade = "需人工確認"
			} else if gross24 < 0.05 || len(h6) < 4 {
				stabilityGrade = "觀察"
			}

			minVolEx := math.Min(buyVolEx, sellVolEx)
			liqGrade := "中"
			if minVolEx >= 80000 && sBuy1.LastVolX >= 60 && sSell1.LastVolX >= 100 {
				liqGrade = "高"
			} else if minVolEx < 25000 || sBuy1.LastVolX < 15 {
				liqGrade = "低"
			}

			// Suggested single-lot quantity: target ~1200 Exalted, capped at <= 25% of 1h buy-leg item volume.
			itemPriceEx := sBuy1.VWAP * refToExalted[def.Buy]
			targetQty := 1
			if itemPriceEx > 0 {
				targetQty = int(math.Round(1200.0 / itemPriceEx))
			}
			maxSafeQty := int(math.Floor(float64(sBuy1.LastVolX) * 0.25))
			if maxSafeQty < 1 {
				maxSafeQty = 1
			}
			if targetQty < 1 {
				targetQty = 1
			}
			if targetQty > maxSafeQty {
				targetQty = maxSafeQty
			}

			fallbackConv := 0.0
			if refToExalted[def.Buy] > 0 {
				fallbackConv = refToExalted[def.Sell] / refToExalted[def.Buy]
			}
			hourly := hourlyTriangleSeries(h6, itemID, def.Buy, def.Sell, fallbackConv)
			analytics := computeRouteAnalytics(hourly, gross1, sBuy1.LastVolX, targetQty)
			if analytics.KellyFraction > 0 && targetQty > 1 {
				scaled := int(math.Round(float64(targetQty) * (analytics.KellyFraction / 0.25)))
				if scaled < 1 {
					scaled = 1
				}
				if scaled > maxSafeQty {
					scaled = maxSafeQty
				}
				targetQty = scaled
				if sBuy1.LastVolX > 0 {
					analytics.ParticipationPct = round2(float64(targetQty) / float64(sBuy1.LastVolX) * 100.0)
				}
			}

			sampleBuyUnits := float64(targetQty) * sBuy1.VWAP
			sampleBuyEx := sampleBuyUnits * refToExalted[def.Buy]
			sampleSellUnits := float64(targetQty) * sSell1.VWAP
			sampleReturnUnits := sampleSellUnits * conv1.VWAP
			sampleReturnEx := sampleReturnUnits * refToExalted[def.Buy]
			netProfitEx := sampleReturnEx - sampleBuyEx

			sellFeeUnit, _ := GoldFeePerUnit(def.Sell)
			buyFeeUnit, _ := GoldFeePerUnit(def.Buy)
			goldSell := int(math.Round(sampleSellUnits)) * sellFeeUnit
			goldReturn := int(math.Round(sampleReturnUnits)) * buyFeeUnit
			goldLoop := goldSell + goldReturn

			profit1kStop := 0.0
			if goldSell > 0 {
				profit1kStop = netProfitEx / float64(goldSell) * 1000.0
			}
			profit1kLoop := 0.0
			if goldLoop > 0 {
				profit1kLoop = netProfitEx / float64(goldLoop) * 1000.0
			}

			// Composite score: rewards verified stability, strong liquidity, positive adverse band, and gold efficiency.
			score := (gross6 * 100.0) * math.Log10(math.Max(minVolEx, 1000.0))
			if stabilityGrade == "穩定" {
				score *= 1.35
			} else if needsManual {
				score *= 0.45
			}
			if adverse6 > 0 {
				score *= 1.2
			}
			if liqGrade == "高" {
				score *= 1.2
			}

			route := ArbitrageRoute{
				ID:             fmt.Sprintf("%s|%s", itemID, def.Key),
				ItemBaseID:     itemID,
				ItemAPIID:      meta.APIID,
				ItemNameEN:     meta.NameEN,
				ItemNameTW:     meta.NameTW,
				CategoryID:     meta.CategoryID,
				CategoryTW:     meta.CategoryTW,
				BuyCurrency:    def.Buy,
				BuyCurrencyTW:  CurrencyNameTW(def.Buy),
				SellCurrency:   def.Sell,
				SellCurrencyTW: CurrencyNameTW(def.Sell),
				RouteKey:       def.Key,
				RouteLabelTW:   def.LabelTW,
				BuyLeg: LegSummary{
					Currency:      def.Buy,
					CurrencyTW:    CurrencyNameTW(def.Buy),
					VWAP:          round4(sBuy1.VWAP),
					RatioLow:      round4(sBuy6.Lo),
					RatioHigh:     round4(sBuy6.Hi),
					SpreadPct:     round2(buySpreadPct),
					VolumeItem1h:  sBuy1.LastVolX,
					VolumeItem6h:  sBuy6.VolX,
					VolumeRef6h:   round2(float64(sBuy6.VolY)),
					VolumeExalt6h: round2(buyVolEx),
					HighestStock:  sBuy1.HighestStock,
					HoursTraded:   sBuy6.HoursTraded,
					AlvaRatio:     BestAlvaRatio(sBuy1.VWAP, 100, 0.4),
				},
				SellLeg: LegSummary{
					Currency:      def.Sell,
					CurrencyTW:    CurrencyNameTW(def.Sell),
					VWAP:          round4(sSell1.VWAP),
					RatioLow:      round4(sSell6.Lo),
					RatioHigh:     round4(sSell6.Hi),
					SpreadPct:     round2(sellSpreadPct),
					VolumeItem1h:  sSell1.LastVolX,
					VolumeItem6h:  sSell6.VolX,
					VolumeRef6h:   round2(float64(sSell6.VolY)),
					VolumeExalt6h: round2(sellVolEx),
					HighestStock:  sSell1.HighestStock,
					HoursTraded:   sSell6.HoursTraded,
					AlvaRatio:     BestAlvaRatio(sSell1.VWAP, 100, 0.4),
				},
				ReturnRatio:         BestAlvaRatio(conv1.VWAP, 50, 0.4),
				GrossROI1hPct:       round2(gross1 * 100.0),
				GrossROI6hPct:       round2(gross6 * 100.0),
				GrossROI24hPct:      round2(gross24 * 100.0),
				AdverseROI6hPct:     round2(adverse6 * 100.0),
				SuggestedQty:        targetQty,
				SampleBuyExalted:    round2(sampleBuyEx),
				SampleSellProceeds:  round2(sampleSellUnits),
				SampleReturnExalted: round2(sampleReturnEx),
				NetProfitExalted:    round2(netProfitEx),
				GoldCostSellLeg:     goldSell,
				GoldCostReturnLeg:   goldReturn,
				GoldCostFullLoop:    goldLoop,
				ProfitPer1kGoldStop: round2(profit1kStop),
				ProfitPer1kGoldLoop: round2(profit1kLoop),
				LiquidityGrade:      liqGrade,
				StabilityGrade:      stabilityGrade,
				NeedsManualCheck:    needsManual,
				Score:               round2(score),
			}
			applyAnalytics(&route, analytics)
			route.Advice = AdviseRoute(route)
			routes = append(routes, route)
		}
	}

	sort.Slice(routes, func(i, j int) bool {
		if routes[i].NeedsManualCheck != routes[j].NeedsManualCheck {
			return !routes[i].NeedsManualCheck
		}
		if routes[i].Score != routes[j].Score {
			return routes[i].Score > routes[j].Score
		}
		return routes[i].GrossROI6hPct > routes[j].GrossROI6hPct
	})

	if len(routes) > 60 {
		routes = routes[:60]
	}
	return routes, rates
}

// ComputeRadar detects 24h surging items by comparing recent VWAP against 24h-ago VWAP
// on each item's highest-volume reference currency pair (never poe2scout CurrentPrice).
func ComputeRadar(hours []HourSnapshot, metaMap map[string]ItemMeta, ninjaSpark map[string]NinjaSparkInfo, resolver *DictResolver, rates CurrencyRates) []RadarItem {
	if len(hours) < 2 {
		return nil
	}
	sort.Slice(hours, func(i, j int) bool { return hours[i].Epoch < hours[j].Epoch })

	if rates.DivineToExalted <= 0 {
		rates.DivineToExalted = 370
	}
	if rates.ChaosToExalted <= 0 {
		rates.ChaosToExalted = 16
	}
	refToExalted := map[string]float64{
		"exalted": 1.0,
		"chaos":   rates.ChaosToExalted,
		"divine":  rates.DivineToExalted,
	}

	// Split into baseline (oldest hours, ~24h ago) and current (latest hours).
	latestEpoch := hours[len(hours)-1].Epoch
	var prevWin, currWin []HourSnapshot
	for _, h := range hours {
		ageHours := (latestEpoch - h.Epoch) / 3600
		if ageHours <= 5 {
			currWin = append(currWin, h)
		} else if ageHours >= 18 {
			prevWin = append(prevWin, h)
		}
	}
	if len(prevWin) == 0 {
		// If fewer than 18h span, compare earliest half vs latest half.
		mid := len(hours) / 2
		prevWin = hours[:mid]
		currWin = hours[mid:]
	}
	if len(prevWin) == 0 || len(currWin) == 0 {
		return nil
	}

	itemSet := map[string]struct{}{}
	for _, h := range currWin {
		for pk := range h.Pairs {
			if pk.A != BaseExalted && pk.A != BaseChaos && pk.A != BaseDivine {
				itemSet[pk.A] = struct{}{}
			}
			if pk.B != BaseExalted && pk.B != BaseChaos && pk.B != BaseDivine {
				itemSet[pk.B] = struct{}{}
			}
		}
	}

	var radar []RadarItem
	for itemID := range itemSet {
		// Pick the reference currency with the highest Exalted-equivalent volume in currWin.
		bestCur := ""
		var bestCurr windowSummary
		bestVolEx := 0.0
		for _, cur := range []string{"divine", "chaos", "exalted"} {
			s, ok := summarizeWindow(currWin, itemID, refCodeToBase[cur])
			if !ok {
				continue
			}
			volEx := float64(s.VolY) * refToExalted[cur]
			if volEx > bestVolEx {
				bestVolEx = volEx
				bestCur = cur
				bestCurr = s
			}
		}
		if bestCur == "" || bestVolEx < 3000 {
			continue
		}

		prevSum, okPrev := summarizeWindow(prevWin, itemID, refCodeToBase[bestCur])
		if !okPrev || prevSum.VWAP <= 0 {
			continue
		}

		changePct := (bestCurr.VWAP - prevSum.VWAP) / prevSum.VWAP * 100.0
		// Filter out extreme noise or flat items.
		if math.Abs(changePct) < 5.0 || changePct > 500.0 {
			continue
		}

		// Estimate 24h volume by extrapolating hourly rate across 24h.
		currHourlyEx := bestVolEx / float64(len(currWin))
		est24hEx := currHourlyEx * 24.0
		est24hDiv := est24hEx / rates.DivineToExalted
		if est24hDiv < 15.0 {
			continue
		}

		prevHourlyEx := (float64(prevSum.VolY) * refToExalted[bestCur]) / float64(len(prevWin))
		volSurgePct := 0.0
		if prevHourlyEx > 0 {
			volSurgePct = (currHourlyEx - prevHourlyEx) / prevHourlyEx * 100.0
		}

		meta := resolveItemMeta(itemID, metaMap, resolver)
		item := RadarItem{
			ItemBaseID:       itemID,
			ItemAPIID:        meta.APIID,
			ItemNameEN:       meta.NameEN,
			ItemNameTW:       meta.NameTW,
			CategoryID:       meta.CategoryID,
			CategoryTW:       meta.CategoryTW,
			RefCurrency:      bestCur,
			RefCurrencyTW:    CurrencyNameTW(bestCur),
			PricePrev:        round4(prevSum.VWAP),
			PriceNow:         round4(bestCurr.VWAP),
			Change24hPct:     round2(changePct),
			Volume24hItem:    bestCurr.VolX * int64(24/maxInt(len(currWin), 1)),
			Volume24hExalted: round2(est24hEx),
			Volume24hDivine:  round2(est24hDiv),
			VolumeSurgePct:   round2(volSurgePct),
		}

		// Attach optional 7d sparkline from poe.ninja overview (strictly 7d, never labeled as 24h).
		if ninjaSpark != nil {
			if sp, ok := ninjaSpark[meta.APIID]; ok {
				c7 := round2(sp.Change7dPct)
				item.Change7dPct = &c7
				item.Sparkline7d = sp.Sparkline7d
			} else if sp, ok := ninjaSpark[strings.ToLower(meta.NameEN)]; ok {
				c7 := round2(sp.Change7dPct)
				item.Change7dPct = &c7
				item.Sparkline7d = sp.Sparkline7d
			}
		}

		radar = append(radar, item)
	}

	sort.Slice(radar, func(i, j int) bool {
		if radar[i].Change24hPct != radar[j].Change24hPct {
			return radar[i].Change24hPct > radar[j].Change24hPct
		}
		return radar[i].Volume24hDivine > radar[j].Volume24hDivine
	})
	if len(radar) > 50 {
		radar = radar[:50]
	}
	return radar
}

func resolveItemMeta(baseID string, metaMap map[string]ItemMeta, resolver *DictResolver) ItemMeta {
	m, ok := metaMap[baseID]
	if !ok {
		m = ItemMeta{
			BaseItemTypeID: baseID,
			CategoryID:     "other",
			CategoryTW:     "其他",
		}
	}
	if m.BaseItemTypeID == "" {
		m.BaseItemTypeID = baseID
	}
	applyLeagueCurrencyAlias(&m)
	if m.NameTW == "" || looksLikeInternalItemID(m.NameTW) {
		m.NameTW = resolver.ResolveItemNameTW(m.BaseItemTypeID, m.APIID, m.NameEN)
	}
	if m.CategoryTW == "" {
		m.CategoryTW = resolver.ResolveCategoryTW(m.CategoryID)
	}
	return m
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
