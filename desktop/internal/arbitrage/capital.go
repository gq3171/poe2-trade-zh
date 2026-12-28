package arbitrage

import (
	"fmt"
	"math"
)

// PlayerCapital is an optional saved holding. It is not required to produce a
// recommendation and must not change the executable action away from the
// smallest profitable Alva trade.
type PlayerCapital struct {
	Exalted *float64 `json:"exalted,omitempty"`
	Chaos   *float64 `json:"chaos,omitempty"`
	Divine  *float64 `json:"divine,omitempty"`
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

func hasAlvaLots(r ArbitrageRoute) bool {
	return r.BuyLeg.AlvaRatio.ItemQty >= 1 && r.SellLeg.AlvaRatio.ItemQty >= 1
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

// MinSellableBuyQty is the smallest buy-lot multiple that can complete at least
// one sell-lot on Alva. Buy 17 : 3 and sell 1125 : 1 → 67 buy lots = 1139 items.
func MinSellableBuyQty(buy, sell AlvaRatio) int {
	buyLot := buyLotSize(buy)
	sellLot := sellLotSize(sell)
	if sellLot < 1 {
		return buyLot
	}
	lots := (sellLot + buyLot - 1) / buyLot
	if lots < 1 {
		lots = 1
	}
	qty := lots * buyLot
	if qty > maxAlvaQty {
		return 0
	}
	return qty
}

func volumeCapFrom1h(vol int64) int {
	if vol <= 0 {
		return 0
	}
	cap := int(math.Floor(float64(vol) * 0.25))
	if cap < 1 {
		return 1
	}
	return cap
}

func volumeSafetyCap(r ArbitrageRoute) (cap int, ok bool) {
	buyVol := r.BuyLeg.VolumeItem1h
	sellVol := r.SellLeg.VolumeItem1h
	if buyVol <= 0 || sellVol <= 0 {
		return 0, false
	}
	buyCap := volumeCapFrom1h(buyVol)
	sellCap := volumeCapFrom1h(sellVol)
	cap = buyCap
	if sellCap < cap {
		cap = sellCap
	}
	return cap, true
}

func impliedBuyExalted(r ArbitrageRoute) float64 {
	if r.SampleBuyExalted > 0 {
		return r.SampleBuyExalted
	}
	qty := r.SuggestedQty
	if qty < 1 {
		qty = 1
	}
	if r.BuyLeg.VWAP > 0 && (r.BuyCurrency == "exalted" || r.BuyCurrency == "") {
		return float64(qty) * r.BuyLeg.VWAP
	}
	return 0
}

func sampleReturnExalted(r ArbitrageRoute) float64 {
	if r.SampleReturnExalted > 0 {
		return r.SampleReturnExalted
	}
	buy := impliedBuyExalted(r)
	if r.SuggestedQty > 0 && (r.NetProfitExalted != 0 || buy > 0) {
		return round2(buy + r.NetProfitExalted)
	}
	return 0
}

func exaltedFactors(r ArbitrageRoute) (buyToEx, sellToEx float64, ok bool) {
	qty := r.SuggestedQty
	if qty < 1 {
		qty = 1
	}
	buyUnits := float64(qty) * r.BuyLeg.VWAP
	buyEx := impliedBuyExalted(r)
	if buyUnits > 0 && buyEx > 0 {
		buyToEx = buyEx / buyUnits
	} else if r.BuyCurrency == "exalted" || r.BuyCurrency == "" {
		buyToEx = 1
	}
	sellQty := qty
	if r.SellQty > 0 {
		sellQty = r.SellQty
	}
	sellUnits := float64(sellQty) * r.SellLeg.VWAP
	ret := sampleReturnExalted(r)
	if sellUnits > 0 && ret > 0 {
		sellToEx = ret / sellUnits
	}
	ok = buyToEx > 0 && sellToEx > 0 && isFinite(buyToEx) && isFinite(sellToEx)
	return buyToEx, sellToEx, ok
}

// IntegerTrade describes one Alva-executable cycle: buy a multiple of the buy
// lot, sell complete sell lots, leave leftover items unsold.
type IntegerTrade struct {
	BuyQty    int
	BuyLots   int
	BuyCost   float64
	SellQty   int
	SellLots  int
	Leftover  int
	SellGets  float64
	ProfitEx  float64
	ProfitOK  bool
	MissingTW string
}

func integerTradeAt(r ArbitrageRoute, buyQty int) IntegerTrade {
	buy := r.BuyLeg.AlvaRatio
	sell := r.SellLeg.AlvaRatio
	t := IntegerTrade{BuyQty: buyQty}
	buyLot := buyLotSize(buy)
	sellLot := sellLotSize(sell)
	if buyLot > 0 {
		t.BuyLots = buyQty / buyLot
	}
	t.BuyCost = RequiredCapitalBuy(buyQty, buy)
	if sellLot > 0 {
		t.SellLots = buyQty / sellLot
		t.SellQty = t.SellLots * sellLot
		t.Leftover = buyQty % sellLot
		if sell.CurrencyQty > 0 {
			t.SellGets = float64(t.SellLots * sell.CurrencyQty)
		}
	}
	if t.SellLots < 1 {
		t.MissingTW = "這一筆買入量還不夠換成賣出腿的整數比。"
		return t
	}
	buyToEx, sellToEx, ok := exaltedFactors(r)
	if !ok {
		t.MissingTW = "缺少可把賣出通貨換成崇高石的匯率，無法核對這一筆淨利。"
		return t
	}
	t.ProfitEx = round2(t.SellGets*sellToEx - t.BuyCost*buyToEx)
	t.ProfitOK = true
	return t
}

// MinProfitableTrade is the smallest Alva-complete trade whose integer cash
// flows are still profitable. It does not use player holdings.
func MinProfitableTrade(r ArbitrageRoute) IntegerTrade {
	buy := r.BuyLeg.AlvaRatio
	sell := r.SellLeg.AlvaRatio
	qty := MinSellableBuyQty(buy, sell)
	if qty < 1 {
		return IntegerTrade{MissingTW: "無法排出可執行的艾瓦整數比。"}
	}
	sellLot := sellLotSize(sell)
	buyLot := buyLotSize(buy)
	last := IntegerTrade{}
	for n := 0; n < 64; n++ {
		t := integerTradeAt(r, qty)
		last = t
		if !t.ProfitOK {
			return t
		}
		if t.ProfitEx > 0 {
			return t
		}
		if sellLot < 1 {
			break
		}
		nextSell := (t.SellLots + 1) * sellLot
		nextQty := ((nextSell + buyLot - 1) / buyLot) * buyLot
		if nextQty <= t.BuyQty || nextQty > maxAlvaQty {
			break
		}
		qty = nextQty
	}
	if last.ProfitOK && last.ProfitEx <= 0 {
		last.MissingTW = "最小可成交一筆按目前匯率沒有正淨利。"
		last.ProfitOK = false
	}
	return last
}

func scaleMultipleNote(multiple, capQty, minQty int, volOK bool) string {
	if !volOK {
		return "缺少近 1 小時買入或賣出腿成交量，無法估計可放大倍數。"
	}
	if minQty < 1 {
		return "沒有最小可成交數量，無法估計可放大倍數。"
	}
	if capQty < minQty {
		return fmt.Sprintf("近 1 小時買賣腿成交量 25%% 安全上限只有 %d 件，低於最小一筆 %d 件，無法估計可放大倍數。", capQty, minQty)
	}
	return fmt.Sprintf("放大倍數：%d 倍（以近 1 小時買入與賣出腿成交量 25%% 的較小值為安全上限，約 %d 件）。先做這一筆，不要一次改掛成大單。", multiple, capQty)
}

func minLotCapital(buy AlvaRatio) float64 {
	if buy.CurrencyQty < 1 {
		return 0
	}
	return float64(buy.CurrencyQty)
}

func applyScaleFields(r *ArbitrageRoute, minQty int) {
	if r == nil {
		return
	}
	capQty, volOK := volumeSafetyCap(*r)
	r.ScaleCapQty = capQty
	r.ScaleMultiple = 0
	if volOK && minQty > 0 && capQty >= minQty {
		r.ScaleMultiple = capQty / minQty
	}
	r.ScaleNoteTW = scaleMultipleNote(r.ScaleMultiple, capQty, minQty, volOK)
}

// SizeRouteToMinTrade sets the executable quantity to the smallest profitable
// Alva trade and records how many times both 25% 1h volume caps can absorb it.
func SizeRouteToMinTrade(r *ArbitrageRoute) {
	if r == nil {
		return
	}
	r.CapitalBlocked = false
	r.CapitalSized = false
	r.MinLotCapital = minLotCapital(r.BuyLeg.AlvaRatio)

	if !hasAlvaLots(*r) {
		if r.SuggestedQty > 0 {
			r.RequiredCapital = RequiredCapitalBuy(r.SuggestedQty, r.BuyLeg.AlvaRatio)
			r.RequiredCapitalTW = formatCapitalAmount(r.RequiredCapital, r.BuyCurrencyTW)
		}
		applyScaleFields(r, r.SuggestedQty)
		if r.ScaleNoteTW == "" {
			r.ScaleNoteTW = "缺少艾瓦整數比，無法估計可放大倍數。"
		}
		return
	}

	t := MinProfitableTrade(*r)
	if t.BuyQty < 1 {
		r.SuggestedQty = 0
		r.SellQty = 0
		r.LeftoverQty = 0
		r.ScaleNoteTW = t.MissingTW
		if r.ScaleNoteTW == "" {
			r.ScaleNoteTW = "無法排出最小可成交一筆。"
		}
		r.RequiredCapital = r.MinLotCapital
		r.RequiredCapitalTW = formatCapitalAmount(r.RequiredCapital, r.BuyCurrencyTW)
		return
	}

	oldQty := r.SuggestedQty
	if oldQty < 1 {
		oldQty = 1
	}
	scale := float64(t.BuyQty) / float64(oldQty)
	buyToEx, _, convOK := exaltedFactors(*r)

	r.SuggestedQty = t.BuyQty
	r.SellQty = t.SellQty
	r.LeftoverQty = t.Leftover
	r.RequiredCapital = t.BuyCost
	r.RequiredCapitalTW = formatCapitalAmount(t.BuyCost, r.BuyCurrencyTW)

	if t.ProfitOK {
		r.NetProfitExalted = t.ProfitEx
		r.SampleSellProceeds = round2(t.SellGets)
		if convOK {
			r.SampleBuyExalted = round2(t.BuyCost * buyToEx)
			r.SampleReturnExalted = round2(r.SampleBuyExalted + t.ProfitEx)
		} else {
			r.SampleBuyExalted = round2(r.SampleBuyExalted * scale)
			r.SampleReturnExalted = round2(sampleReturnExalted(*r) * scale)
		}
	} else {
		r.SampleBuyExalted = round2(r.SampleBuyExalted * scale)
		r.SampleSellProceeds = round2(r.SampleSellProceeds * scale)
		r.SampleReturnExalted = round2(sampleReturnExalted(*r) * scale)
		r.NetProfitExalted = round2(r.NetProfitExalted * scale)
		if t.MissingTW != "" {
			r.ScaleNoteTW = t.MissingTW
		}
	}
	r.GoldCostSellLeg = int(math.Round(float64(r.GoldCostSellLeg) * scale))
	r.GoldCostReturnLeg = int(math.Round(float64(r.GoldCostReturnLeg) * scale))
	r.GoldCostFullLoop = r.GoldCostSellLeg + r.GoldCostReturnLeg
	if r.BuyLeg.VolumeItem1h > 0 && t.BuyQty > 0 {
		r.ParticipationPct = round2(float64(t.BuyQty) / float64(r.BuyLeg.VolumeItem1h) * 100.0)
	}
	if t.ProfitOK || t.MissingTW == "" {
		applyScaleFields(r, t.BuyQty)
	} else if r.ScaleNoteTW == "" {
		applyScaleFields(r, t.BuyQty)
		if t.MissingTW != "" {
			r.ScaleNoteTW = t.MissingTW + " " + r.ScaleNoteTW
		}
	} else {
		applyScaleFields(r, t.BuyQty)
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

// ApplyMinTradeSizing clones routes and sizes each to the smallest profitable
// executable Alva trade, then rebuilds the single panel decision.
func ApplyMinTradeSizing(resp *SnapshotResponse) {
	if resp == nil {
		return
	}
	resp.Routes = cloneRoutes(resp.Routes)
	for i := range resp.Routes {
		SizeRouteToMinTrade(&resp.Routes[i])
		resp.Routes[i].Advice = RouteAdvice{}
	}
	resp.Recommendation = Recommendation{}
	EnsureRecommendation(resp)
}

// ApplyPlayerCapital keeps the previous snapshot hook. Holdings are not
// required and do not replace the minimum-trade action.
func ApplyPlayerCapital(resp *SnapshotResponse, _ PlayerCapital) {
	ApplyMinTradeSizing(resp)
}
