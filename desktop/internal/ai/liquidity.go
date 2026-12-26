package ai

import (
	"fmt"
	"math"
	"strings"
)

// Liquidity levels derived from comparable listing count and listing age.
const (
	LiquidityHigh     = "high"
	LiquidityMedium   = "medium"
	LiquidityLow      = "low"
	LiquidityIlliquid = "illiquid"
)

// ClassifyLiquidity returns the liquidity level plus the 24h-fresh and 7d-stale ratios.
// count is the number of comparable listings; sample is the number of fetched listings the
// age counts were measured on (falls back to count when unknown).
func ClassifyLiquidity(count, sample, fresh24h, stale7d int) (string, float64, float64) {
	if sample <= 0 {
		sample = count
	}
	if count <= 0 {
		count = sample
	}
	freshRatio, staleRatio := 0.0, 0.0
	if sample > 0 {
		freshRatio = round2(float64(fresh24h) / float64(sample))
		staleRatio = round2(float64(stale7d) / float64(sample))
	}
	switch {
	case count <= 1:
		return LiquidityIlliquid, freshRatio, staleRatio
	case staleRatio >= 0.6 && fresh24h == 0:
		return LiquidityIlliquid, freshRatio, staleRatio
	case count >= 10 && (fresh24h >= 3 || freshRatio >= 0.35) && staleRatio < 0.35:
		return LiquidityHigh, freshRatio, staleRatio
	case count < 5 || staleRatio >= 0.45:
		return LiquidityLow, freshRatio, staleRatio
	default:
		return LiquidityMedium, freshRatio, staleRatio
	}
}

func liquidityTW(level string) string {
	switch level {
	case LiquidityHigh:
		return "高"
	case LiquidityMedium:
		return "中"
	case LiquidityLow:
		return "低"
	case LiquidityIlliquid:
		return "有價無市"
	default:
		return ""
	}
}

func normalizeLiquidity(v string) string {
	s := strings.ToLower(strings.TrimSpace(v))
	switch s {
	case "high", "高", "流動性高":
		return LiquidityHigh
	case "medium", "mid", "中", "moderate":
		return LiquidityMedium
	case "low", "低", "偏低":
		return LiquidityLow
	case "illiquid", "none", "有價無市", "無流動性":
		return LiquidityIlliquid
	}
	switch {
	case strings.Contains(s, "illiquid") || strings.Contains(v, "有價無市"):
		return LiquidityIlliquid
	case strings.Contains(s, "high") || strings.Contains(v, "高"):
		return LiquidityHigh
	case strings.Contains(s, "low") || strings.Contains(v, "低"):
		return LiquidityLow
	case strings.Contains(s, "med") || strings.Contains(v, "中"):
		return LiquidityMedium
	}
	return ""
}

func liquidityLine(level string, freshRatio, staleRatio float64) string {
	if level == "" {
		return ""
	}
	return fmt.Sprintf("流動性評估：%s；24h 新單佔比 %.0f%%；≥7 天舊單佔比 %.0f%%。",
		liquidityTW(level), math.Round(freshRatio*100), math.Round(staleRatio*100))
}

// bestLiquidityStep picks the search step with the most comparable listings (ignoring compare_tiers).
func bestLiquidityStep(steps []SearchStep) (SearchStep, bool) {
	var best SearchStep
	found := false
	for _, st := range steps {
		if st.Kind == "compare_tiers" || st.Error != "" {
			continue
		}
		n := st.Total
		if n == 0 {
			n = len(st.Listings)
		}
		if n <= 0 || st.Median <= 0 {
			continue
		}
		bn := best.Total
		if bn == 0 {
			bn = len(best.Listings)
		}
		if !found || n > bn {
			best = st
			found = true
		}
	}
	return best, found
}

func stepLiquidity(st SearchStep) (string, float64, float64) {
	n := st.Total
	if n == 0 {
		n = len(st.Listings)
	}
	sample := len(st.Listings)
	return ClassifyLiquidity(n, sample, st.FreshCount24h, st.StaleCount7d)
}

func initialLiquidity(req EvaluateRequest) (string, bool) {
	n := req.Stats.Total
	if n == 0 {
		n = len(req.Listings)
	}
	if n <= 0 {
		return "", false
	}
	lvl, _, _ := ClassifyLiquidity(n, len(req.Listings), req.Stats.FreshCount24h, req.Stats.StaleCount7d)
	return lvl, true
}

func priceRange(lo, hi float64, currency string) string {
	lo, hi = round2(lo), round2(hi)
	if hi <= lo {
		return formatPrice(lo, currency)
	}
	return fmt.Sprintf("%g–%g %s", lo, hi, currency)
}

func deterministicSellStrategy(level string, fractured bool) string {
	switch level {
	case LiquidityHigh:
		return "流動性高、成交快：想快速變現可掛快出價，想多賺一些可先掛耐心價，數日未售再逐步降價。"
	case LiquidityLow:
		return "流動性偏低：建議以快出價附近掛出，或先掛耐心價並每 1–2 天小幅降價，避免變成 7 天以上舊單。"
	case LiquidityIlliquid:
		return "有價無市：掛單多為長期未售的舊單，標價偏離實際成交；若要賣出需明顯低於最舊底價，或暫不掛市集。"
	default:
		if fractured {
			return "流動性中等且具做裝選擇價值：可先掛耐心價，未售再以荷蘭式拍賣逐步降價。"
		}
		return "流動性中等：一般過渡稀有裝會隨時間貶值，建議偏向快出價盡快換成神聖石；頂級或稀缺裝備可掛耐心價再逐步降價。"
	}
}

// applyEconomics fills liquidity and, when missing, deterministic dual prices and sell strategy.
func applyEconomics(adv *Advice, req EvaluateRequest, steps []SearchStep) {
	if adv == nil {
		return
	}
	if adv.VendorTrash {
		adv.QuickSellPrice = ""
		adv.PatientPrice = ""
		adv.SellStrategy = ""
		adv.Liquidity = ""
		return
	}
	if adv.NoComps {
		adv.QuickSellPrice = ""
		adv.PatientPrice = ""
		adv.SellStrategy = ""
		adv.Liquidity = ""
		return
	}

	adv.Liquidity = normalizeLiquidity(adv.Liquidity)
	st, hasStep := bestLiquidityStep(steps)
	if adv.Liquidity == "" {
		if hasStep {
			adv.Liquidity, _, _ = stepLiquidity(st)
		} else if lvl, ok := initialLiquidity(req); ok {
			adv.Liquidity = lvl
		}
	}

	if strings.TrimSpace(adv.QuickSellPrice) == "" && hasStep {
		lo, hi := st.P10, st.P25
		if lo <= 0 {
			lo = st.Lowest
		}
		if hi <= 0 {
			hi = st.Median
		}
		if lo > 0 {
			// Near P10–P20: lower half of the P10–P25 clearing band.
			adv.QuickSellPrice = priceRange(lo, lo+(hi-lo)*0.5, st.Currency)
		}
	}
	if strings.TrimSpace(adv.QuickSellPrice) == "" {
		adv.QuickSellPrice = strings.TrimSpace(adv.QuickSell)
	}

	if strings.TrimSpace(adv.PatientPrice) == "" && hasStep && st.Median > 0 {
		hi := st.P75
		if hi < st.Median {
			hi = st.Median
		}
		// Near P40–P60: median up to the midpoint of median and P75.
		adv.PatientPrice = priceRange(st.Median, st.Median+(hi-st.Median)*0.5, st.Currency)
	}
	if strings.TrimSpace(adv.PatientPrice) == "" {
		adv.PatientPrice = strings.TrimSpace(adv.Recommended)
	}

	if strings.TrimSpace(adv.SellStrategy) == "" {
		adv.SellStrategy = deterministicSellStrategy(adv.Liquidity, req.Item.Fractured)
	}
}
