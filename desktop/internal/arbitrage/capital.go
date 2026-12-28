package arbitrage

import (
	"fmt"
	"math"
)

// PlayerCapital is the amount of each starting currency the player says they hold.
// A nil pointer means unknown (do not pretend they have ~1200 exalted).
// 0 means they have none of that currency.
type PlayerCapital struct {
	Exalted *float64 `json:"exalted,omitempty"`
	Chaos   *float64 `json:"chaos,omitempty"`
	Divine  *float64 `json:"divine,omitempty"`
}

// Amount returns the saved holding for a reference currency and whether it is known.
func (p PlayerCapital) Amount(currency string) (float64, bool) {
	var ptr *float64
	switch normalizeRefCurrency(currency, "") {
	case "exalted":
		ptr = p.Exalted
	case "chaos":
		ptr = p.Chaos
	case "divine":
		ptr = p.Divine
	default:
		return 0, false
	}
	if ptr == nil || !isFinite(*ptr) || *ptr < 0 {
		return 0, false
	}
	return *ptr, true
}

func (p PlayerCapital) knownFor(currency string) bool {
	_, ok := p.Amount(currency)
	return ok
}

func lcmInt(a, b int) int {
	if a == 0 || b == 0 {
		return 0
	}
	g := gcdInt(a, b)
	if g == 0 {
		return 0
	}
	out := a / g * b
	if out < 0 {
		return -out
	}
	return out
}

func buyLotSize(buy AlvaRatio) int {
	if buy.ItemQty < 1 {
		return 1
	}
	return buy.ItemQty
}

func sellLotSize(sell AlvaRatio) int {
	if sell.ItemQty < 1 {
		return 0
	}
	return sell.ItemQty
}

// RequiredCapitalBuy is how much of the starting (buy) currency this quantity spends
// at the integer Alva buy ratio (item : currency).
func RequiredCapitalBuy(qty int, buy AlvaRatio) float64 {
	if qty <= 0 || buy.ItemQty <= 0 || buy.CurrencyQty < 0 {
		return 0
	}
	return round2(float64(qty) * float64(buy.CurrencyQty) / float64(buy.ItemQty))
}

func formatCapitalAmount(amount float64, currencyTW string) string {
	if currencyTW == "" {
		currencyTW = "崇高石"
	}
	if math.Abs(amount-math.Round(amount)) < 0.05 {
		return fmt.Sprintf("%s %s", fmtNum0(amount), currencyTW)
	}
	return fmt.Sprintf("%s %s", fmt.Sprintf("%.1f", amount), currencyTW)
}

// AlignExecutableQty snaps item quantity onto Alva integer lots.
// Prefer a multiple of LCM(buy item qty, sell item qty) so both posts clear
// without leftover. If one combined lot does not fit, keep the buy ratio executable.
func AlignExecutableQty(qty int, buy, sell AlvaRatio) int {
	if qty < 1 {
		return 0
	}
	buyLot := buyLotSize(buy)
	if qty < buyLot {
		return 0
	}
	sellLot := sellLotSize(sell)
	both := 0
	if sellLot > 0 {
		both = lcmInt(buyLot, sellLot)
	}
	if both > 0 && qty >= both {
		return (qty / both) * both
	}
	return (qty / buyLot) * buyLot
}

// MaxQtyForCapital is the largest executable item quantity the player can afford.
func MaxQtyForCapital(capital float64, buy AlvaRatio) int {
	if !isFinite(capital) || capital < 0 || buy.ItemQty < 1 || buy.CurrencyQty < 1 {
		return 0
	}
	lots := int(math.Floor(capital / float64(buy.CurrencyQty)))
	if lots < 1 {
		return 0
	}
	qty := lots * buy.ItemQty
	if qty > maxAlvaQty {
		return maxAlvaQty
	}
	return qty
}

// SizeQuantity picks one executable quantity: volume/market cap, then capital if known,
// then Alva integer lots. capQty is the pre-capital ceiling (volume / Kelly).
func SizeQuantity(capQty int, buy, sell AlvaRatio, capital float64, capitalKnown bool) int {
	maxQty := capQty
	if maxQty < 0 {
		maxQty = 0
	}
	if capitalKnown {
		afford := MaxQtyForCapital(capital, buy)
		if maxQty <= 0 || afford < maxQty {
			maxQty = afford
		}
	}
	return AlignExecutableQty(maxQty, buy, sell)
}

func minLotCapital(buy AlvaRatio) float64 {
	if buy.CurrencyQty < 1 {
		if buy.ItemQty >= 1 {
			return 0
		}
		return 0
	}
	return float64(buy.CurrencyQty)
}

func rescaleRouteToQty(r *ArbitrageRoute, newQty int) {
	if r == nil {
		return
	}
	oldQty := r.SuggestedQty
	if oldQty <= 0 {
		oldQty = 1
	}
	if newQty < 0 {
		newQty = 0
	}
	if newQty == r.SuggestedQty {
		r.RequiredCapital = RequiredCapitalBuy(newQty, r.BuyLeg.AlvaRatio)
		r.RequiredCapitalTW = formatCapitalAmount(r.RequiredCapital, r.BuyCurrencyTW)
		return
	}
	scale := float64(newQty) / float64(oldQty)
	r.SuggestedQty = newQty
	r.SampleBuyExalted = round2(r.SampleBuyExalted * scale)
	r.SampleSellProceeds = round2(r.SampleSellProceeds * scale)
	r.SampleReturnExalted = round2(r.SampleReturnExalted * scale)
	r.NetProfitExalted = round2(r.NetProfitExalted * scale)
	r.GoldCostSellLeg = int(math.Round(float64(r.GoldCostSellLeg) * scale))
	r.GoldCostReturnLeg = int(math.Round(float64(r.GoldCostReturnLeg) * scale))
	r.GoldCostFullLoop = r.GoldCostSellLeg + r.GoldCostReturnLeg
	if r.BuyLeg.VolumeItem1h > 0 && newQty > 0 {
		r.ParticipationPct = round2(float64(newQty) / float64(r.BuyLeg.VolumeItem1h) * 100.0)
	}
	r.RequiredCapital = RequiredCapitalBuy(newQty, r.BuyLeg.AlvaRatio)
	r.RequiredCapitalTW = formatCapitalAmount(r.RequiredCapital, r.BuyCurrencyTW)
}

// SizeRouteForCapital aligns quantity to executable Alva ratios and, when holdings
// are known, cuts it to what the player can afford. Profit is recomputed for that qty.
func SizeRouteForCapital(r *ArbitrageRoute, cap PlayerCapital) {
	if r == nil {
		return
	}
	buy := r.BuyLeg.AlvaRatio
	sell := r.SellLeg.AlvaRatio
	qty := r.SuggestedQty
	if qty < 1 {
		qty = 1
	}

	marketQty := AlignExecutableQty(qty, buy, sell)
	amount, known := cap.Amount(r.BuyCurrency)
	r.CapitalKnown = known
	r.CapitalSized = false
	r.CapitalBlocked = false
	r.MinLotCapital = minLotCapital(buy)

	sized := marketQty
	if known {
		sized = SizeQuantity(marketQty, buy, sell, amount, true)
		if sized > 0 && sized < marketQty {
			r.CapitalSized = true
		}
		if sized < 1 {
			r.CapitalBlocked = true
			if marketQty > 0 {
				rescaleRouteToQty(r, marketQty)
			}
			r.SuggestedQty = 0
			r.NetProfitExalted = 0
			r.SampleBuyExalted = 0
			r.SampleSellProceeds = 0
			r.SampleReturnExalted = 0
			r.RequiredCapital = r.MinLotCapital
			r.RequiredCapitalTW = formatCapitalAmount(r.RequiredCapital, r.BuyCurrencyTW)
			r.AvailableCapital = amount
			return
		}
	}
	if sized < 1 {
		r.SuggestedQty = 0
		r.RequiredCapital = r.MinLotCapital
		r.RequiredCapitalTW = formatCapitalAmount(r.RequiredCapital, r.BuyCurrencyTW)
		return
	}
	rescaleRouteToQty(r, sized)
	if known {
		r.AvailableCapital = amount
	}
}

func cloneRoutes(in []ArbitrageRoute) []ArbitrageRoute {
	if in == nil {
		return nil
	}
	out := make([]ArbitrageRoute, len(in))
	copy(out, in)
	return out
}

// ApplyPlayerCapital clones routes, sizes each to saved holdings, and rebuilds the
// single panel decision. Unknown capital still produces one decision and states
// how much of the starting currency the plan needs.
func ApplyPlayerCapital(resp *SnapshotResponse, cap PlayerCapital) {
	if resp == nil {
		return
	}
	resp.Routes = cloneRoutes(resp.Routes)
	for i := range resp.Routes {
		SizeRouteForCapital(&resp.Routes[i], cap)
		resp.Routes[i].Advice = RouteAdvice{}
	}
	resp.Recommendation = Recommendation{}
	EnsureRecommendation(resp)
	resp.CapitalKnown = cap.knownFor(resp.Recommendation.BuyCurrency)
	if resp.Recommendation.BuyCurrency == "" && len(resp.Routes) > 0 {
		resp.CapitalKnown = cap.knownFor(resp.Routes[0].BuyCurrency)
	}
}
