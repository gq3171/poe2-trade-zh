package ai

import (
	"regexp"
	"strings"
)

var barePriceRe = regexp.MustCompile(`^\s*\d+(?:\.\d+)?(?:\s*[-~～–—]\s*\d+(?:\.\d+)?)?\s*$`)

func ensurePriceUnit(priceStr, dominantCurrency string) string {
	s := strings.TrimSpace(priceStr)
	if s == "" || dominantCurrency == "" {
		return s
	}
	if barePriceRe.MatchString(s) {
		return s + " " + dominantCurrency
	}
	return s
}

func normalizePriceFixerWarning(raw string) string {
	s := strings.TrimSpace(raw)
	switch strings.ToLower(s) {
	case "", "false", "none", "無", "null", "nil", "0", "no":
		return ""
	case "true", "yes", "1":
		return "底部掛單疑有壓價釣魚，建議參考中位數附近掛價"
	default:
		return s
	}
}

func dominantCurrency(req EvaluateRequest, steps []SearchStep) string {
	bestCount := -1
	best := ""
	for _, st := range steps {
		if st.Total <= 0 && len(st.Listings) == 0 {
			continue
		}
		cur := currencyTW(strings.TrimSpace(st.Currency))
		if cur == "" && len(st.Listings) > 0 {
			cur = currencyTW(st.Listings[0].Currency)
			if cur == "" {
				cur = currencyFromPriceText(st.Listings[0].Price)
			}
		}
		count := st.Total
		if len(st.Listings) > count {
			count = len(st.Listings)
		}
		if cur != "" && count >= bestCount {
			bestCount = count
			best = cur
		}
	}
	if best != "" {
		return best
	}
	for _, g := range req.Stats.Groups {
		if g.Name != "" {
			return g.Name
		}
		if g.Currency != "" {
			return currencyTW(g.Currency)
		}
	}
	for _, l := range req.Listings {
		if c := currencyTW(l.Currency); c != "" {
			return c
		}
		if c := currencyFromPriceText(l.Price); c != "" {
			return c
		}
	}
	return "崇高石"
}

func currencyFromPriceText(price string) string {
	for _, name := range []string{"崇高石", "神聖石", "混沌石", "富豪石", "無效石", "機會石", "崇高", "神聖", "混沌"} {
		if strings.Contains(price, name) {
			if !strings.HasSuffix(name, "石") {
				return name + "石"
			}
			return name
		}
	}
	return ""
}

func normalizeVerdictPrices(adv *Advice, req EvaluateRequest, steps []SearchStep) {
	if adv == nil || adv.NoComps {
		if adv != nil {
			adv.PriceFixerWarning = normalizePriceFixerWarning(adv.PriceFixerWarning)
		}
		return
	}
	cur := dominantCurrency(req, steps)
	adv.QuickSell = ensurePriceUnit(adv.QuickSell, cur)
	adv.Recommended = ensurePriceUnit(adv.Recommended, cur)
	adv.HighBall = ensurePriceUnit(adv.HighBall, cur)
	adv.PriceFixerWarning = normalizePriceFixerWarning(adv.PriceFixerWarning)
}
