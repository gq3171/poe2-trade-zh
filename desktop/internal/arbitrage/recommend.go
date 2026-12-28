package arbitrage

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Financial methods researched for PoE2 currency exchange (hourly VWAP, volume,
// ratio bands, gold fees — not a live order book):
//
// Added (supported by the data we already fetch):
//   - Triangular / cross-rate ROI on 1h, 6h, 24h VWAP windows (already core).
//   - Worst-case (adverse) ROI from hourly ratio bands.
//   - Amihud illiquidity proxy: mean(|ΔVWAP|/VWAP / item volume) on each leg.
//   - Edge Sharpe of hourly triangle returns (mean/std, needs ≥3 hours).
//   - Z-score of the latest-hour ROI versus the hourly series (outlier print).
//   - Volume fade: latest-hour volume vs the window average.
//   - Fractional Kelly from hourly mean/variance, capped at quarter-Kelly, then
//     clipped by 25% of 1h volume (participation / impact cap).
//   - Gold-fee analog of transaction cost: stop-in-sell vs full loop.
//
// Researched and NOT added (data cannot support them):
//   - Bid/ask microstructure, order-book imbalance, fill probability.
//   - RSI / MACD / Bollinger on 6–8 hourly bars (too few observations).
//   - Option-implied volatility, GARCH, tick VaR.
//   - CAPM / factor models (no factor returns).
//
// These numbers feed AdviseRoute / BuildRecommendation. They are not extra
// charts for the user to interpret.

type hourlyTriangle struct {
	ROI      float64
	BuyVWAP  float64
	SellVWAP float64
	BuyVol   int64
	SellVol  int64
}

type routeAnalytics struct {
	EdgeSharpe       float64
	RoiZScore        float64
	AmihudBuy        float64
	AmihudSell       float64
	VolumeFadePct    float64
	ParticipationPct float64
	KellyFraction    float64
	HourlySamples    int
}

func hourlyTriangleSeries(hours []HourSnapshot, item, buy, sell string, fallbackConv float64) []hourlyTriangle {
	buyBase := refCodeToBase[buy]
	sellBase := refCodeToBase[sell]
	if buyBase == "" || sellBase == "" || item == "" {
		return nil
	}
	out := make([]hourlyTriangle, 0, len(hours))
	for _, h := range hours {
		b, okB := getDirectional(h, item, buyBase)
		s, okS := getDirectional(h, item, sellBase)
		if !okB || !okS || b.VWAP <= 0 || s.VWAP <= 0 {
			continue
		}
		conv := fallbackConv
		if d, ok := getDirectional(h, sellBase, buyBase); ok && d.VWAP > 0 {
			conv = d.VWAP
		}
		if conv <= 0 {
			continue
		}
		out = append(out, hourlyTriangle{
			ROI:      (1.0/b.VWAP)*s.VWAP*conv - 1.0,
			BuyVWAP:  b.VWAP,
			SellVWAP: s.VWAP,
			BuyVol:   b.VolX,
			SellVol:  s.VolX,
		})
	}
	return out
}

func computeRouteAnalytics(hourly []hourlyTriangle, gross1 float64, lastBuyVol int64, qty int) routeAnalytics {
	a := routeAnalytics{HourlySamples: len(hourly)}
	rois := make([]float64, 0, len(hourly))
	var volSum float64
	for _, p := range hourly {
		rois = append(rois, p.ROI)
		volSum += float64(p.BuyVol)
	}
	mean, std, n := meanStd(rois)
	if n >= 3 && std > 1e-9 {
		a.EdgeSharpe = round2(mean / std)
		a.RoiZScore = round2((gross1 - mean) / std)
		a.KellyFraction = round4(kellyFraction(mean, std))
	}
	a.AmihudBuy = round4(amihudIlliquidity(hourly, true))
	a.AmihudSell = round4(amihudIlliquidity(hourly, false))
	if n > 0 && volSum > 0 {
		avg := volSum / float64(n)
		if avg > 0 {
			a.VolumeFadePct = round2((float64(lastBuyVol) - avg) / avg * 100.0)
		}
	}
	if lastBuyVol > 0 && qty > 0 {
		a.ParticipationPct = round2(float64(qty) / float64(lastBuyVol) * 100.0)
	}
	return a
}

func applyAnalytics(r *ArbitrageRoute, a routeAnalytics) {
	if r == nil {
		return
	}
	r.EdgeSharpe = a.EdgeSharpe
	r.RoiZScore = a.RoiZScore
	r.AmihudBuy = a.AmihudBuy
	r.AmihudSell = a.AmihudSell
	r.VolumeFadePct = a.VolumeFadePct
	r.ParticipationPct = a.ParticipationPct
	r.KellyFraction = a.KellyFraction
	r.HourlySamples = a.HourlySamples
}

func meanStd(xs []float64) (mean, std float64, n int) {
	n = len(xs)
	if n == 0 {
		return 0, 0, 0
	}
	for _, x := range xs {
		mean += x
	}
	mean /= float64(n)
	if n < 2 {
		return mean, 0, n
	}
	var ss float64
	for _, x := range xs {
		d := x - mean
		ss += d * d
	}
	std = math.Sqrt(ss / float64(n-1))
	if !isFinite(std) {
		std = 0
	}
	return mean, std, n
}

func kellyFraction(mean, std float64) float64 {
	if std <= 1e-9 || mean <= 0 || !isFinite(mean) || !isFinite(std) {
		return 0
	}
	f := mean / (std * std)
	if f < 0 {
		return 0
	}
	if f > 0.25 {
		return 0.25
	}
	return f
}

func amihudIlliquidity(pts []hourlyTriangle, buyLeg bool) float64 {
	if len(pts) < 2 {
		return 0
	}
	var sum float64
	n := 0
	for i := 1; i < len(pts); i++ {
		prev, cur, vol := pts[i-1].BuyVWAP, pts[i].BuyVWAP, float64(pts[i].BuyVol)
		if !buyLeg {
			prev, cur, vol = pts[i-1].SellVWAP, pts[i].SellVWAP, float64(pts[i].SellVol)
		}
		if prev <= 0 || vol <= 0 {
			continue
		}
		sum += math.Abs(cur/prev-1.0) / vol
		n++
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func actionTW(action string) string {
	switch action {
	case ActionExecute:
		return "立即執行"
	case ActionProbe:
		return "小量試單"
	case ActionWatch:
		return "先不要做"
	default:
		return "不要掛單"
	}
}

func sourceTW(src string) string {
	if src == SourceAI {
		return "AI 決策"
	}
	return "行情規則決策"
}

func actionRank(action string) int {
	switch action {
	case ActionExecute:
		return 3
	case ActionProbe:
		return 2
	case ActionWatch:
		return 1
	default:
		return 0
	}
}

func clampAction(candidate, ceiling string) string {
	if candidate != ActionExecute && candidate != ActionProbe && candidate != ActionWatch && candidate != ActionSkip {
		return ceiling
	}
	if actionRank(candidate) > actionRank(ceiling) {
		return ceiling
	}
	return candidate
}

func probeQty(suggested int) int {
	if suggested <= 1 {
		return 1
	}
	if suggested <= 3 {
		return 1
	}
	q := suggested / 4
	if q < 1 {
		return 1
	}
	return q
}

func probeQtyAligned(suggested int, buy, sell AlvaRatio) int {
	minQty := MinSellableBuyQty(buy, sell)
	if minQty >= 1 {
		return minQty
	}
	q := probeQty(suggested)
	aligned := AlignExecutableQty(q, buy, sell)
	if aligned >= 1 {
		return aligned
	}
	buyLot := buyLotSize(buy)
	if buyLot >= 1 && buyLot <= suggested {
		return buyLot
	}
	if q < 1 {
		return 1
	}
	return q
}

func scaledProfit(r ArbitrageRoute, qty int) float64 {
	if qty <= 0 || r.SuggestedQty <= 0 {
		return 0
	}
	if qty == r.SuggestedQty {
		return r.NetProfitExalted
	}
	return round2(r.NetProfitExalted * float64(qty) / float64(r.SuggestedQty))
}

func buySpread(r ArbitrageRoute) float64 {
	return r.BuyLeg.SpreadPct
}

func sellSpread(r ArbitrageRoute) float64 {
	return r.SellLeg.SpreadPct
}

func ratioDisplay(leg LegSummary) string {
	if leg.AlvaRatio.Display != "" {
		return leg.AlvaRatio.Display
	}
	return "-"
}

func capitalNeedTW(r ArbitrageRoute, qty int) string {
	need := r.RequiredCapitalTW
	if need == "" {
		need = formatCapitalAmount(RequiredCapitalBuy(qty, r.BuyLeg.AlvaRatio), r.BuyCurrencyTW)
	}
	return need
}

// AdviseRoute turns computed market analytics into one executable decision.
func AdviseRoute(r ArbitrageRoute) RouteAdvice {
	if hasAlvaLots(r) {
		SizeRouteToMinTrade(&r)
	}
	qty := r.SuggestedQty
	action := ActionExecute
	var flags []string

	if qty < 1 {
		action = ActionSkip
		qty = 0
		flags = append(flags, fmt.Sprintf("按 %s 無法排出可執行的整數數量。", ratioDisplay(r.BuyLeg)))
	}

	absurd := r.NeedsManualCheck && (r.GrossROI6hPct > 80 || buySpread(r) > 80 || sellSpread(r) > 80)
	worstOK := MinTradeSurvivesWorstCase(r)
	switch {
	case qty < 1 && action == ActionSkip:
		// already skip
	case !worstOK:
		action = ActionWatch
		qty = 0
		if r.AdverseROI6hPct != 0 {
			flags = append(flags, fmt.Sprintf("最差成交區間（買貴賣便宜）毛利為 %+.1f%%，最小一筆在區間邊沒有正淨利。現在不要買。", r.AdverseROI6hPct))
		} else {
			flags = append(flags, "最差成交區間（買貴賣便宜）下，最小一筆沒有正淨利。現在不要買。")
		}
	case absurd:
		action = ActionSkip
		flags = append(flags, fmt.Sprintf("歷史均價價差過大（6h 毛利 %+.1f%%、買入區間 %.0f%%），很可能不是可成交的即時掛單。", r.GrossROI6hPct, buySpread(r)))
	case r.GrossROI1hPct < 3 || r.GrossROI6hPct < 3:
		action = ActionSkip
		flags = append(flags, fmt.Sprintf("1h / 6h 毛利為 %+.1f%% / %+.1f%%，扣掉掛單滑價後不夠執行。", r.GrossROI1hPct, r.GrossROI6hPct))
	case r.GrossROI24hPct < 0 && r.GrossROI6hPct < 8:
		action = ActionWatch
		flags = append(flags, fmt.Sprintf("24h 毛利已是 %+.1f%%，這條價差可能正在消失。", r.GrossROI24hPct))
	case r.NeedsManualCheck:
		action = ActionWatch
		flags = append(flags, "這條路線被標成需人工確認，系統不會讓你直接重倉。")
	default:
		if r.LiquidityGrade == "低" {
			flags = append(flags, "流動性偏低，成交可能慢或滑價。")
		}
		if r.HourlySamples >= 3 && math.Abs(r.RoiZScore) >= 2 {
			flags = append(flags, fmt.Sprintf("最新 1h 毛利偏離近幾小時（Z=%.1f），當心過期均價或薄量極端單。", r.RoiZScore))
		}
		if r.VolumeFadePct <= -40 {
			flags = append(flags, fmt.Sprintf("近 1 小時成交量較窗口均量萎縮 %.0f%%，不一定掛得掉。", -r.VolumeFadePct))
		}
		if r.StabilityGrade == "觀察" {
			flags = append(flags, "穩定度仍在觀察，先確認遊戲內艾瓦比率再加量。")
		}
		if r.GrossROI24hPct < 3 {
			flags = append(flags, fmt.Sprintf("24h 毛利只有 %+.1f%%，方向還沒站穩。", r.GrossROI24hPct))
		}
		if r.HourlySamples >= 4 && r.EdgeSharpe > 0 && r.EdgeSharpe < 0.4 {
			flags = append(flags, "近幾小時價差波動大、方向不穩。")
		}
		if len(flags) > 0 {
			action = ActionProbe
		}
	}

	if action == ActionProbe {
		// Probe uses the same minimum profitable executable trade. Shrinking
		// further would drop below one Alva sell lot.
		if hasAlvaLots(r) {
			qty = r.SuggestedQty
		} else {
			qty = probeQtyAligned(qty, r.BuyLeg.AlvaRatio, r.SellLeg.AlvaRatio)
		}
	}
	if action == ActionWatch || action == ActionSkip {
		qty = 0
	}

	reasons := make([]string, 0, 6)
	if action == ActionExecute || action == ActionProbe {
		reasons = append(reasons, fmt.Sprintf("用%s買、換成%s：1h / 6h / 24h 毛利 %+.1f%% / %+.1f%% / %+.1f%%。",
			r.BuyCurrencyTW, r.SellCurrencyTW, r.GrossROI1hPct, r.GrossROI6hPct, r.GrossROI24hPct))
		need := capitalNeedTW(r, qty)
		reasons = append(reasons, fmt.Sprintf("本方案需 %s。這是最小能得到收益的一筆，不必先填持有量。", need))
		if r.ScaleNoteTW != "" {
			reasons = append(reasons, r.ScaleNoteTW)
		}
		if r.AdverseROI6hPct > 0 {
			reasons = append(reasons, fmt.Sprintf("最差成交區間（買貴賣便宜）仍有 %+.1f%%，不是只靠均價。", r.AdverseROI6hPct))
		}
		if r.LiquidityGrade == "高" {
			reasons = append(reasons, fmt.Sprintf("買賣腿近 1 小時成交 %d / %d 件，流動性足以吃下建議數量。",
				r.BuyLeg.VolumeItem1h, r.SellLeg.VolumeItem1h))
		}
		if r.EdgeSharpe >= 1.5 {
			reasons = append(reasons, "近幾小時三角價差方向一致，不是單小時噪音。")
		}
		if r.ProfitPer1kGoldStop > 0 && r.ProfitPer1kGoldStop >= r.ProfitPer1kGoldLoop {
			reasons = append(reasons, fmt.Sprintf("賣出後停在%s，每千金幣約 +%.1f 崇高；換回%s會吃掉金幣。",
				r.SellCurrencyTW, r.ProfitPer1kGoldStop, r.BuyCurrencyTW))
		}
		if r.ParticipationPct > 0 && r.ParticipationPct <= 25 && action == ActionExecute {
			reasons = append(reasons, fmt.Sprintf("建議數量只佔近 1 小時成交約 %.0f%%，降低砸價風險。", r.ParticipationPct))
		}
	}
	reasons = append(reasons, flags...)
	if len(reasons) > 5 {
		reasons = reasons[:5]
	}
	if len(reasons) == 0 {
		reasons = []string{"目前沒有足夠把握讓你下單。"}
	}

	conf := "中"
	switch action {
	case ActionExecute:
		if r.LiquidityGrade == "高" && r.AdverseROI6hPct > 0 && math.Abs(r.RoiZScore) < 1.5 {
			conf = "高"
		}
	case ActionProbe:
		if r.LiquidityGrade == "低" || r.HourlySamples < 3 {
			conf = "低"
		}
	}

	needAmt := RequiredCapitalBuy(qty, r.BuyLeg.AlvaRatio)
	if r.RequiredCapital > 0 && qty == r.SuggestedQty {
		needAmt = r.RequiredCapital
	}
	needTW := formatCapitalAmount(needAmt, r.BuyCurrencyTW)
	if r.RequiredCapitalTW != "" && qty == r.SuggestedQty {
		needTW = r.RequiredCapitalTW
	}
	return RouteAdvice{
		Action:            action,
		ActionTW:          actionTW(action),
		Confidence:        conf,
		SummaryTW:         buildSummary(r, action, qty),
		Reasons:           reasons,
		Steps:             buildSteps(r, action, qty),
		SuggestedQty:      qty,
		SellQty:           r.SellQty,
		LeftoverQty:       r.LeftoverQty,
		ScaleMultiple:     r.ScaleMultiple,
		ScaleNoteTW:       r.ScaleNoteTW,
		RequiredCapital:   needAmt,
		RequiredCapitalTW: needTW,
	}
}

func leftoverNote(r ArbitrageRoute, qty int) string {
	sellQty := r.SellQty
	left := r.LeftoverQty
	if sellQty < 1 && sellLotSize(r.SellLeg.AlvaRatio) > 0 && qty > 0 {
		lot := sellLotSize(r.SellLeg.AlvaRatio)
		sellQty = (qty / lot) * lot
		left = qty % lot
	}
	if sellQty < 1 {
		return ""
	}
	if left > 0 {
		return fmt.Sprintf("賣出 %d 件，留下 %d 件。", sellQty, left)
	}
	return fmt.Sprintf("賣出 %d 件。", sellQty)
}

func scaleNoteShort(r ArbitrageRoute) string {
	if r.ScaleMultiple > 0 {
		return fmt.Sprintf("放大倍數：%d 倍。", r.ScaleMultiple)
	}
	if r.ScaleNoteTW != "" {
		return r.ScaleNoteTW
	}
	return ""
}

func buildSummary(r ArbitrageRoute, action string, qty int) string {
	name := routeDisplayNameTW(r, DefaultDict())
	need := capitalNeedTW(r, qty)
	switch action {
	case ActionExecute:
		bits := fmt.Sprintf("現在執行：用%s買 %d 件「%s」（最小能換成%s的一筆），再換成%s。本方案需 %s。",
			r.BuyCurrencyTW, qty, name, r.SellCurrencyTW, r.SellCurrencyTW, need)
		if extra := leftoverNote(r, qty); extra != "" {
			bits += extra
		}
		bits += fmt.Sprintf("預估淨利約 +%s 崇高（停在%s）。", fmtNum0(scaledProfit(r, qty)), r.SellCurrencyTW)
		if sn := scaleNoteShort(r); sn != "" {
			bits += sn
		}
		return bits
	case ActionProbe:
		bits := fmt.Sprintf("先確認遊戲內艾瓦比率後執行最小一筆：用%s買 %d 件「%s」（%s）。本方案需 %s。",
			r.BuyCurrencyTW, qty, name, r.RouteLabelTW, need)
		if extra := leftoverNote(r, qty); extra != "" {
			bits += extra
		}
		if sn := scaleNoteShort(r); sn != "" {
			bits += sn
		}
		return bits
	case ActionWatch:
		if !MinTradeSurvivesWorstCase(r) {
			return fmt.Sprintf("先不要買「%s」。均價看起來有利，但最差成交區間下最小一筆會虧。等區間收斂，不要掛買入單。", name)
		}
		return fmt.Sprintf("先不要掛「%s」。價差還在，但條件不夠讓你現在執行。", name)
	default:
		return fmt.Sprintf("不要掛「%s」。這條數字看起來不像可成交的套利。", name)
	}
}

func buildSteps(r ArbitrageRoute, action string, qty int) []string {
	name := routeDisplayNameTW(r, DefaultDict())
	buyR := ratioDisplay(r.BuyLeg)
	sellR := ratioDisplay(r.SellLeg)
	switch action {
	case ActionExecute, ActionProbe:
		lead := "打開艾瓦"
		if action == ActionProbe {
			lead = "打開艾瓦，先對一下遊戲內比率"
		}
		need := capitalNeedTW(r, qty)
		buyStep := fmt.Sprintf("%s，用%s買入「%s」，掛單比 %s，數量 %d 件（需 %s）。這是最小能換成%s的一筆。",
			lead, r.BuyCurrencyTW, name, buyR, qty, need, r.SellCurrencyTW)
		sellQty := r.SellQty
		left := r.LeftoverQty
		if sellQty < 1 && sellLotSize(r.SellLeg.AlvaRatio) > 0 && qty > 0 {
			lot := sellLotSize(r.SellLeg.AlvaRatio)
			sellQty = (qty / lot) * lot
			left = qty % lot
		}
		sellStep := fmt.Sprintf("買到後立刻用%s賣出，掛單比 %s。", r.SellCurrencyTW, sellR)
		if sellQty > 0 && left > 0 {
			sellStep = fmt.Sprintf("買到後立刻用%s賣出 %d 件，掛單比 %s，留下 %d 件「%s」。",
				r.SellCurrencyTW, sellQty, sellR, left, name)
		} else if sellQty > 0 {
			sellStep = fmt.Sprintf("買到後立刻用%s賣出 %d 件，掛單比 %s。",
				r.SellCurrencyTW, sellQty, sellR)
		}
		steps := []string{
			buyStep,
			sellStep,
			fmt.Sprintf("賣出後停在%s，不要換回%s。", r.SellCurrencyTW, r.BuyCurrencyTW),
		}
		if r.ScaleNoteTW != "" {
			steps = append(steps, r.ScaleNoteTW)
		} else {
			steps = append(steps, "實際成交比以遊戲內艾瓦為準；若與建議相差超過 2%，停手不要加量。")
		}
		return steps
	case ActionWatch:
		return []string{
			fmt.Sprintf("現在不要買入「%s」。", name),
			"已掛未成交的買入單請取消。",
			fmt.Sprintf("若已買到，立刻用%s賣出，掛單比 %s，賣完停在%s。", r.SellCurrencyTW, orDash(sellR), r.SellCurrencyTW),
		}
	default:
		return []string{
			"現在不要在艾瓦掛這筆套利。",
			"等行情刷新後再看新的執行建議。",
		}
	}
}

func fmtNum0(v float64) string {
	return fmt.Sprintf("%.0f", math.Round(v))
}

func firstPositive(a, b int) int {
	if a > 0 {
		return a
	}
	return b
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func recommendationFromRoute(r ArbitrageRoute) Recommendation {
	if hasAlvaLots(r) {
		SizeRouteToMinTrade(&r)
	}
	adv := r.Advice
	if adv.Action == "" {
		adv = AdviseRoute(r)
	}
	qty := adv.SuggestedQty
	rec := Recommendation{
		OK:                true,
		Action:            adv.Action,
		ActionTW:          adv.ActionTW,
		Confidence:        adv.Confidence,
		SummaryTW:         adv.SummaryTW,
		Reasons:           append([]string{}, adv.Reasons...),
		Steps:             append([]string{}, adv.Steps...),
		RouteID:           r.ID,
		ItemNameTW:        routeDisplayNameTW(r, DefaultDict()),
		ItemNameEN:        r.ItemNameEN,
		RouteLabelTW:      r.RouteLabelTW,
		BuyCurrency:       r.BuyCurrency,
		SellCurrency:      r.SellCurrency,
		SuggestedQty:      qty,
		SellQty:           firstPositive(adv.SellQty, r.SellQty),
		LeftoverQty:       firstPositive(adv.LeftoverQty, r.LeftoverQty),
		ScaleMultiple:     firstPositive(adv.ScaleMultiple, r.ScaleMultiple),
		ScaleNoteTW:       firstNonEmpty(adv.ScaleNoteTW, r.ScaleNoteTW),
		RequiredCapital:   adv.RequiredCapital,
		RequiredCapitalTW: adv.RequiredCapitalTW,
		CapitalKnown:      r.CapitalKnown,
		CapitalSized:      r.CapitalSized,
		NetProfitEx:       scaledProfit(r, qty),
		BuyRatio:          ratioDisplay(r.BuyLeg),
		SellRatio:         ratioDisplay(r.SellLeg),
		StopCurrencyTW:    r.SellCurrencyTW,
		Source:            SourceRules,
		SourceTW:          sourceTW(SourceRules),
		ScannedRoutes:     1,
	}
	name := routeDisplayNameTW(r, DefaultDict())
	switch adv.Action {
	case ActionExecute:
		rec.TitleTW = fmt.Sprintf("現在用%s買「%s」，再換成%s", r.BuyCurrencyTW, name, r.SellCurrencyTW)
	case ActionProbe:
		rec.TitleTW = fmt.Sprintf("先小量試單「%s」（%s）", name, r.RouteLabelTW)
	case ActionWatch:
		rec.TitleTW = fmt.Sprintf("先不要掛「%s」", name)
	default:
		rec.TitleTW = fmt.Sprintf("不要掛「%s」", name)
	}
	return rec
}

func emptyRecommendation(scanned int) Recommendation {
	return Recommendation{
		OK:            true,
		Action:        ActionSkip,
		ActionTW:      actionTW(ActionSkip),
		Confidence:    "中",
		TitleTW:       "現在不要做通貨套利",
		SummaryTW:     "目前沒有通過流動性與穩定度門檻的路線。你不用自己挑，等下一輪刷新即可。",
		Reasons:       []string{"系統已掃描行情，沒有同時滿足價差、流動性與穩定度的可執行路線。"},
		Steps:         []string{"現在不要在艾瓦掛套利單。", "等行情刷新後直接看新的執行建議。"},
		Source:        SourceRules,
		SourceTW:      sourceTW(SourceRules),
		ScannedRoutes: scanned,
	}
}

// BuildRecommendation picks the single action the user should carry out.
func BuildRecommendation(routes []ArbitrageRoute) Recommendation {
	if len(routes) == 0 {
		return emptyRecommendation(0)
	}
	d := DefaultDict()
	for i := range routes {
		localizeRouteItem(&routes[i], d)
	}
	bestIdx := -1
	for i, r := range routes {
		adv := r.Advice
		if adv.Action == "" {
			adv = AdviseRoute(r)
			routes[i].Advice = adv
		}
		if bestIdx < 0 {
			bestIdx = i
			continue
		}
		cur, best := routes[i].Advice, routes[bestIdx].Advice
		if actionRank(cur.Action) != actionRank(best.Action) {
			if actionRank(cur.Action) > actionRank(best.Action) {
				bestIdx = i
			}
			continue
		}
		if routes[i].Score != routes[bestIdx].Score {
			if routes[i].Score > routes[bestIdx].Score {
				bestIdx = i
			}
			continue
		}
		if routes[i].GrossROI6hPct > routes[bestIdx].GrossROI6hPct {
			bestIdx = i
		}
	}
	if bestIdx < 0 {
		return emptyRecommendation(len(routes))
	}
	rec := recommendationFromRoute(routes[bestIdx])
	rec.ScannedRoutes = len(routes)
	if rec.Action == ActionSkip && len(routes) > 1 {
		rec.SummaryTW = fmt.Sprintf("系統已比較 %d 條路線，目前沒有值得你去掛的單。", len(routes))
	}
	return rec
}

// EnsureRecommendation fills per-route advice and the panel-level decision.
func EnsureRecommendation(resp *SnapshotResponse) {
	if resp == nil {
		return
	}
	LocalizeSnapshotItemNames(resp, DefaultDict())
	AnnotateSnapshotHour(resp, time.Now().UTC())
	staleHour := resp.HourStale
	for i := range resp.Routes {
		if resp.Routes[i].Advice.Action == "" || staleHour {
			resp.Routes[i].Advice = adviseRoute(resp.Routes[i], staleHour)
		} else {
			sanitizeRouteAdvice(&resp.Routes[i].Advice)
		}
	}
	if resp.Recommendation.Action == "" || staleHour {
		resp.Recommendation = BuildRecommendation(resp.Routes)
	} else {
		resp.Recommendation.ScannedRoutes = len(resp.Routes)
		if resp.Recommendation.Source == "" {
			resp.Recommendation.Source = SourceRules
			resp.Recommendation.SourceTW = sourceTW(SourceRules)
		}
		sanitizeRecommendation(&resp.Recommendation)
	}
	if staleHour {
		clampRecommendationForStaleHour(&resp.Recommendation, resp.DataNoteTW)
	}
	applySnapshotFreshnessToRecommendation(resp)
	resp.Recommendation.OK = true
}

func adviseRoute(r ArbitrageRoute, hourStale bool) RouteAdvice {
	adv := AdviseRoute(r)
	if !hourStale {
		return adv
	}
	name := routeDisplayNameTW(r, DefaultDict())
	adv.Action = ActionWatch
	adv.ActionTW = actionTW(ActionWatch)
	adv.SuggestedQty = 0
	adv.SummaryTW = fmt.Sprintf("先不要買「%s」。%s", name, StaleHourNoteTW)
	adv.Reasons = []string{StaleHourNoteTW, DataNoteTW}
	adv.Steps = []string{
		fmt.Sprintf("現在不要買入「%s」。", name),
		"已掛未成交的買入單請取消。",
		"等新的已結束小時資料再看執行建議。",
	}
	return adv
}

func clampRecommendationForStaleHour(rec *Recommendation, note string) {
	if rec == nil {
		return
	}
	if rec.Action != ActionExecute && rec.Action != ActionProbe {
		if rec.DataNoteTW == "" {
			rec.DataNoteTW = note
		}
		return
	}
	rec.Action = ActionWatch
	rec.ActionTW = actionTW(ActionWatch)
	rec.SuggestedQty = 0
	rec.NetProfitEx = 0
	if note == "" {
		note = StaleHourNoteTW
	}
	rec.TitleTW = "先不要買：行情不是目前這一小時"
	rec.SummaryTW = note
	rec.Steps = []string{
		"現在不要買入。",
		"已掛未成交的買入單請取消。",
		"等新的已結束小時資料再看執行建議。",
	}
	rec.Reasons = []string{note}
}

func sanitizeRouteAdvice(adv *RouteAdvice) {
	if adv == nil {
		return
	}
	adv.SummaryTW = rewriteInternalItemIDs(adv.SummaryTW)
	for i := range adv.Reasons {
		adv.Reasons[i] = rewriteInternalItemIDs(adv.Reasons[i])
	}
	for i := range adv.Steps {
		adv.Steps[i] = rewriteInternalItemIDs(adv.Steps[i])
	}
}

func sanitizeRecommendation(rec *Recommendation) {
	if rec == nil {
		return
	}
	rec.TitleTW = rewriteInternalItemIDs(rec.TitleTW)
	rec.SummaryTW = rewriteInternalItemIDs(rec.SummaryTW)
	rec.ItemNameTW = rewriteInternalItemIDs(rec.ItemNameTW)
	if !officialNameTW(rec.ItemNameTW) {
		baseID := ""
		if rec.RouteID != "" {
			baseID, _, _ = strings.Cut(rec.RouteID, "|")
		}
		rec.ItemNameTW = DefaultDict().ResolveItemNameTW(baseID, "", rec.ItemNameEN)
		rec.ItemNameTW = rewriteInternalItemIDs(rec.ItemNameTW)
	}
	if !officialNameTW(rec.ItemNameTW) {
		rec.ItemNameTW = unknownItemNameTW
	}
	for i := range rec.Reasons {
		rec.Reasons[i] = rewriteInternalItemIDs(rec.Reasons[i])
	}
	for i := range rec.Steps {
		rec.Steps[i] = rewriteInternalItemIDs(rec.Steps[i])
	}
}

func userJudgmentPhrase(s string) bool {
	low := s
	needles := []string{
		"請自行", "自行判斷", "自行比較", "你可以選擇", "可自行",
		"請比較", "請評估", "視情況", "自行挑選", "自己決定",
	}
	for _, n := range needles {
		if strings.Contains(low, n) {
			return true
		}
	}
	return false
}

func sanitizeLines(lines []string, max int) []string {
	out := make([]string, 0, len(lines))
	seen := map[string]struct{}{}
	for _, raw := range lines {
		s := strings.TrimSpace(raw)
		if s == "" || userJudgmentPhrase(s) {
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

func stepsMentionSizedQty(steps []string, qty int, capitalTW string) bool {
	joined := strings.Join(steps, " ")
	if qty > 0 && !strings.Contains(joined, fmt.Sprintf("%d 件", qty)) {
		return false
	}
	if capitalTW != "" && !strings.Contains(joined, capitalTW) && !strings.Contains(joined, "需") {
		return false
	}
	return true
}

func stepsMentionRatios(steps []string, buyRatio, sellRatio string) bool {
	joined := strings.Join(steps, " ")
	if buyRatio != "" && buyRatio != "-" && !strings.Contains(joined, buyRatio) {
		return false
	}
	if sellRatio != "" && sellRatio != "-" && !strings.Contains(joined, sellRatio) {
		return false
	}
	return true
}

// MergeNarration overlays an LLM draft onto the deterministic decision.
// The model may write clearer Traditional Chinese, pick another scanned route,
// or be more conservative. It cannot be more aggressive than the rules, invent
// a route, or drop the concrete Alva ratios.
func MergeNarration(rules Recommendation, routes []ArbitrageRoute, draft NarrationDraft, model string) Recommendation {
	d := DefaultDict()
	for i := range routes {
		localizeRouteItem(&routes[i], d)
	}
	out := rules
	if out.Action == "" {
		out = BuildRecommendation(routes)
	}

	var chosen *ArbitrageRoute
	id := strings.TrimSpace(draft.RouteID)
	if id != "" {
		for i := range routes {
			if routes[i].ID == id {
				chosen = &routes[i]
				break
			}
		}
	}
	if id != "" && chosen == nil {
		out.FallbackNote = "AI 回傳了無效路線，已改用行情規則決策。"
		out.Source = SourceRules
		out.SourceTW = sourceTW(SourceRules)
		return out
	}
	if chosen != nil && chosen.ID != out.RouteID {
		cand := recommendationFromRoute(*chosen)
		cand.ScannedRoutes = len(routes)
		ceiling := chosen.Advice.Action
		if ceiling == "" {
			ceiling = AdviseRoute(*chosen).Action
		}
		if actionRank(cand.Action) > actionRank(out.Action) && actionRank(out.Action) < actionRank(ActionExecute) {
			// Switching to a stronger route is allowed only if that route's own
			// deterministic action is at least as strong as the current one.
			if actionRank(ceiling) >= actionRank(out.Action) {
				out = cand
			}
		} else {
			out = cand
		}
	}

	ceiling := out.Action
	if chosen != nil && chosen.Advice.Action != "" {
		ceiling = chosen.Advice.Action
	}
	if a := clampAction(strings.ToLower(strings.TrimSpace(draft.Action)), ceiling); a != "" {
		if a != out.Action {
			out.Action = a
			out.ActionTW = actionTW(a)
			if a == ActionProbe && chosen != nil {
				// Keep the minimum profitable executable trade; do not shrink below one sell lot.
				out.SuggestedQty = chosen.SuggestedQty
				out.SellQty = chosen.SellQty
				out.LeftoverQty = chosen.LeftoverQty
				out.ScaleMultiple = chosen.ScaleMultiple
				out.ScaleNoteTW = chosen.ScaleNoteTW
				out.NetProfitEx = scaledProfit(*chosen, out.SuggestedQty)
				out.RequiredCapital = RequiredCapitalBuy(out.SuggestedQty, chosen.BuyLeg.AlvaRatio)
				if chosen.RequiredCapitalTW != "" {
					out.RequiredCapital = chosen.RequiredCapital
					out.RequiredCapitalTW = chosen.RequiredCapitalTW
				} else {
					out.RequiredCapitalTW = formatCapitalAmount(out.RequiredCapital, chosen.BuyCurrencyTW)
				}
				out.Steps = buildSteps(*chosen, a, out.SuggestedQty)
				out.SummaryTW = buildSummary(*chosen, a, out.SuggestedQty)
			}
			if a == ActionWatch || a == ActionSkip {
				out.SuggestedQty = 0
				out.NetProfitEx = 0
				if chosen != nil {
					out.Steps = buildSteps(*chosen, a, 0)
					out.SummaryTW = buildSummary(*chosen, a, 0)
				} else {
					out.Steps = emptyRecommendation(len(routes)).Steps
				}
			}
		}
	}

	if t := strings.TrimSpace(draft.TitleTW); t != "" && !userJudgmentPhrase(t) {
		out.TitleTW = t
	}
	if s := strings.TrimSpace(draft.SummaryTW); s != "" && !userJudgmentPhrase(s) {
		out.SummaryTW = s
	}
	if rs := sanitizeLines(draft.Reasons, 5); len(rs) >= 2 {
		out.Reasons = rs
	}
	if st := sanitizeLines(draft.Steps, 5); len(st) >= 2 {
		if out.Action == ActionExecute || out.Action == ActionProbe {
			if stepsMentionRatios(st, out.BuyRatio, out.SellRatio) && stepsMentionSizedQty(st, out.SuggestedQty, out.RequiredCapitalTW) {
				out.Steps = st
			}
		} else {
			out.Steps = st
		}
	}
	if (out.Action == ActionExecute || out.Action == ActionProbe) && chosen != nil {
		if !strings.Contains(out.SummaryTW, "本方案需") && out.RequiredCapitalTW != "" {
			out.SummaryTW = buildSummary(*chosen, out.Action, out.SuggestedQty)
		}
	}
	switch strings.TrimSpace(draft.Confidence) {
	case "高", "中", "低":
		out.Confidence = strings.TrimSpace(draft.Confidence)
	}

	out.OK = true
	out.Source = SourceAI
	out.SourceTW = sourceTW(SourceAI)
	out.Model = strings.TrimSpace(model)
	out.FallbackNote = ""
	out.ScannedRoutes = len(routes)
	out.TitleTW = rewriteInternalItemIDs(out.TitleTW)
	out.SummaryTW = rewriteInternalItemIDs(out.SummaryTW)
	out.ItemNameTW = rewriteInternalItemIDs(out.ItemNameTW)
	for i := range out.Reasons {
		out.Reasons[i] = rewriteInternalItemIDs(out.Reasons[i])
	}
	for i := range out.Steps {
		out.Steps[i] = rewriteInternalItemIDs(out.Steps[i])
	}
	if !officialNameTW(out.ItemNameTW) && chosen != nil {
		out.ItemNameTW = routeDisplayNameTW(*chosen, DefaultDict())
	}
	return out
}

// BuildNarrationPrompt produces the Traditional Chinese system+user prompts
// for the LLM overlay. Numbers are already computed; the model must not invent any.
func BuildNarrationPrompt(rec Recommendation, routes []ArbitrageRoute) (system, user string) {
	system = strings.Join([]string{
		"你是《流亡黯道 2》通貨套利決策助手。使用者只負責在艾瓦按你的結論下單，不要請他比較、評估或自行判斷。",
		"全部使用繁體中文與台服術語（崇高石、混沌石、神聖石、艾瓦）。",
		"只根據提供的已計算數據寫決策。禁止編造數字、禁止發明不在清單裡的路線。",
		"routeId 必須來自候選清單。action 只能是 execute、probe、watch、skip 之一。",
		"你可以比規則更保守（execute 改 probe），但不能更激進。",
		"steps 必須是可直接執行的艾瓦步驟，執行類建議必須寫出提供的整數比、數量與本方案所需起始通貨。",
		"必須沿用提供的最小可成交數量、requiredCapital 與放大倍數。禁止把建議改成一次掛大單。放大倍數只是資訊，不是要把這一筆放大後再下單。",
		"只輸出純 JSON：",
		`{"action":"execute","routeId":"","titleTw":"","summaryTw":"","reasons":["",""],"steps":["",""],"confidence":"高"}`,
	}, "\n")

	var b strings.Builder
	b.WriteString("規則引擎已給出決策（數字已算好，請沿用）：\n")
	fmt.Fprintf(&b, "action=%s title=%s qty=%d sellQty=%d leftover=%d scaleMultiple=%d requiredCapital=%s routeId=%s buyRatio=%s sellRatio=%s profitEx=%.1f confidence=%s scanned=%d\n",
		rec.Action, rec.TitleTW, rec.SuggestedQty, rec.SellQty, rec.LeftoverQty, rec.ScaleMultiple, rec.RequiredCapitalTW, rec.RouteID, rec.BuyRatio, rec.SellRatio, rec.NetProfitEx, rec.Confidence, rec.ScannedRoutes)
	if rec.ScaleNoteTW != "" {
		fmt.Fprintf(&b, "scaleNote=%s\n", rec.ScaleNoteTW)
	}
	fmt.Fprintf(&b, "summary=%s\n", rec.SummaryTW)
	for i, r := range rec.Reasons {
		fmt.Fprintf(&b, "reason%d=%s\n", i+1, r)
	}
	b.WriteString("\n候選路線（最多 6 條，請只從這裡選）：\n")
	limit := len(routes)
	if limit > 6 {
		limit = 6
	}
	for i := 0; i < limit; i++ {
		r := routes[i]
		fmt.Fprintf(&b, "- id=%s item=%s route=%s advice=%s roi1h=%.1f roi6h=%.1f roi24h=%.1f adverse=%.1f liq=%s stab=%s qty=%d sharpe=%.2f z=%.2f fade=%.1f kelly=%.3f goldPer1k=%.1f profit=%.1f buyRatio=%s sellRatio=%s\n",
			r.ID, r.ItemNameTW, r.RouteLabelTW, r.Advice.Action,
			r.GrossROI1hPct, r.GrossROI6hPct, r.GrossROI24hPct, r.AdverseROI6hPct,
			r.LiquidityGrade, r.StabilityGrade, r.SuggestedQty,
			r.EdgeSharpe, r.RoiZScore, r.VolumeFadePct, r.KellyFraction,
			r.ProfitPer1kGoldStop, r.NetProfitExalted,
			ratioDisplay(r.BuyLeg), ratioDisplay(r.SellLeg),
		)
	}
	user = b.String()
	return system, user
}
