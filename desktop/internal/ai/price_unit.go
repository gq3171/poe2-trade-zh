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

var conversionNoteRe = regexp.MustCompile(`\s*[（(]\s*(?:約|約為|大約|about|approx\.?)[^）)]*[）)]\s*`)

var englishCurrencyNames = []struct {
	en string
	tw string
}{
	{"waystones", "換界石"},
	{"waystone", "換界石"},
	{"divine orbs", "神聖石"},
	{"divine orb", "神聖石"},
	{"divine", "神聖石"},
	{"exalted orbs", "崇高石"},
	{"exalted orb", "崇高石"},
	{"exalted", "崇高石"},
	{"chaos orbs", "混沌石"},
	{"chaos orb", "混沌石"},
	{"chaos", "混沌石"},
	{"alchemy", "點金石"},
	{"alch", "點金石"},
	{"regal orbs", "富豪石"},
	{"regal orb", "富豪石"},
	{"regal", "富豪石"},
	{"vaal orbs", "瓦爾寶珠"},
	{"vaal orb", "瓦爾寶珠"},
	{"vaal", "瓦爾寶珠"},
}

func stripPriceConversion(price string) string {
	return strings.TrimSpace(conversionNoteRe.ReplaceAllString(price, ""))
}

func traditionalizeCurrencyNames(text string) string {
	out := text
	lower := strings.ToLower(out)
	for _, pair := range englishCurrencyNames {
		if !strings.Contains(lower, pair.en) {
			continue
		}
		re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(pair.en))
		out = re.ReplaceAllString(out, pair.tw)
		lower = strings.ToLower(out)
	}
	return out
}

func normalizeVerdictPrices(adv *Advice, req EvaluateRequest, steps []SearchStep) {
	if adv == nil || adv.NoComps {
		if adv != nil {
			adv.PriceFixerWarning = normalizePriceFixerWarning(adv.PriceFixerWarning)
		}
		return
	}
	cur := dominantCurrency(req, steps)
	adv.QuickSell = ensurePriceUnit(traditionalizeCurrencyNames(stripPriceConversion(adv.QuickSell)), cur)
	adv.Recommended = ensurePriceUnit(traditionalizeCurrencyNames(stripPriceConversion(adv.Recommended)), cur)
	adv.HighBall = ensurePriceUnit(traditionalizeCurrencyNames(stripPriceConversion(adv.HighBall)), cur)
	adv.Summary = traditionalizeCurrencyNames(adv.Summary)
	adv.PriceFixerWarning = traditionalizeCurrencyNames(adv.PriceFixerWarning)
	adv.PriceFixerWarning = normalizePriceFixerWarning(adv.PriceFixerWarning)
}
