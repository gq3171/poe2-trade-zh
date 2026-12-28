package bases

import "strings"

// CurrencyRates converts divine/chaos listing prices into exalted for comparison.
type CurrencyRates struct {
	DivineToExalted float64
	ChaosToExalted  float64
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
	case "exalted", "exalted orb", "崇高石", "":
		return "exalted"
	default:
		return strings.ToLower(strings.TrimSpace(cur))
	}
}

func toExalted(amount float64, currency string, rates CurrencyRates) (float64, bool) {
	if amount <= 0 {
		return 0, false
	}
	rates = rates.withDefaults()
	switch currencyID(currency) {
	case "exalted":
		return amount, true
	case "divine":
		return amount * rates.DivineToExalted, true
	case "chaos":
		return amount * rates.ChaosToExalted, true
	default:
		return 0, false
	}
}

func listingExalted(l Listing, rates CurrencyRates) (float64, bool) {
	return toExalted(l.Amount, l.Currency, rates)
}
