package bases

import "strings"

// CurrencyRates converts listing prices into exalted for comparison.
// Divine/chaos come from the app's live economy quote when the server has one;
// Extra holds other currencies (regal, alchemy, …) when a rate is known.
type CurrencyRates struct {
	DivineToExalted float64
	ChaosToExalted  float64
	Extra           map[string]float64
}

func defaultRates() CurrencyRates {
	return CurrencyRates{DivineToExalted: 370, ChaosToExalted: 16}
}

func (r CurrencyRates) withDefaults() CurrencyRates {
	out := r
	if out.DivineToExalted <= 0 {
		out.DivineToExalted = 370
	}
	if out.ChaosToExalted <= 0 {
		out.ChaosToExalted = 16
	}
	return out
}

func currencyID(cur string) string {
	switch strings.ToLower(strings.TrimSpace(cur)) {
	case "divine", "divine orb", "神聖石":
		return "divine"
	case "chaos", "chaos orb", "混沌石":
		return "chaos"
	case "regal", "regal orb", "富豪石":
		return "regal"
	case "alch", "alchemy", "orb of alchemy", "點金石":
		return "alchemy"
	case "exalted", "exalted orb", "崇高石", "":
		return "exalted"
	default:
		return strings.ToLower(strings.TrimSpace(cur))
	}
}

func extraRate(rates CurrencyRates, id string) float64 {
	if rates.Extra == nil {
		return 0
	}
	return rates.Extra[id]
}

func toExalted(amount float64, currency string, rates CurrencyRates) (float64, bool) {
	if amount <= 0 {
		return 0, false
	}
	rates = rates.withDefaults()
	id := currencyID(currency)
	switch id {
	case "exalted":
		return amount, true
	case "divine":
		return amount * rates.DivineToExalted, true
	case "chaos":
		return amount * rates.ChaosToExalted, true
	default:
		if r := extraRate(rates, id); r > 0 {
			return amount * r, true
		}
		return 0, false
	}
}

func listingExalted(l Listing, rates CurrencyRates) (float64, bool) {
	return toExalted(l.Amount, l.Currency, rates)
}

func allListingsConvertible(listings []Listing, rates CurrencyRates) bool {
	if len(listings) == 0 {
		return false
	}
	for _, l := range listings {
		if _, ok := listingExalted(l, rates); !ok {
			return false
		}
	}
	return true
}

func listingsFlatExalted(listings []Listing, rates CurrencyRates) bool {
	min, max := 0.0, 0.0
	n := 0
	for _, l := range listings {
		ex, ok := listingExalted(l, rates)
		if !ok {
			return false
		}
		if n == 0 || ex < min {
			min = ex
		}
		if ex > max {
			max = ex
		}
		n++
	}
	if n == 0 || min <= 0 {
		return false
	}
	return round2(max) == round2(min) || max-min <= 0.05
}
