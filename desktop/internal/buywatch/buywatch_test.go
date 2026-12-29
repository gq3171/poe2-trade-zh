package buywatch

import (
	"strings"
	"testing"

	"poe2-price-checker/internal/buypick"
)

func TestFirstTickWaits(t *testing.T) {
	w := Watch{ID: "1", Text: "胸甲 精魂 生命", Active: true}
	p := buypick.Pick{
		OK: true, Action: buypick.ActionBuy, Amount: 20, Currency: "崇高石", PriceTW: "20 崇高石",
		Account: "S", ItemNameTW: "胸甲", SampleCount: 4, Confidence: "中",
	}
	d := DecideFromPick(w, p, false)
	if d.Action != ActionWait {
		t.Fatalf("first tick should wait, got %s %s", d.Action, d.SummaryTW)
	}
}

func TestDropTriggersBuy(t *testing.T) {
	w := Watch{ID: "1", LastLowest: 20, LastCurrency: "崇高石", Active: true}
	p := buypick.Pick{
		OK: true, Action: buypick.ActionBuy, Amount: 15, Currency: "崇高石", PriceTW: "15 崇高石",
		Account: "S", ItemNameTW: "胸甲", SampleCount: 4, Confidence: "中",
	}
	d := DecideFromPick(w, p, false)
	if d.Action != ActionBuy {
		t.Fatalf("action %s %s", d.Action, d.SummaryTW)
	}
	if !strings.Contains(d.SummaryTW, "15 崇高石") {
		t.Fatalf("summary %s", d.SummaryTW)
	}
}

func TestMaxPriceBuyNow(t *testing.T) {
	w := Watch{ID: "1", MaxAmount: 18, MaxCurrency: "崇高石", LastLowest: 25, LastCurrency: "崇高石"}
	p := buypick.Pick{
		OK: true, Action: buypick.ActionBuy, Amount: 16, Currency: "崇高石", PriceTW: "16 崇高石",
		Account: "S", ItemNameTW: "胸甲",
	}
	d := DecideFromPick(w, p, false)
	if d.Action != ActionBuy {
		t.Fatalf("action %s", d.Action)
	}
}

func TestBuyNowDecisionIsTraditional(t *testing.T) {
	w := Watch{ID: "1", MaxAmount: 18, MaxCurrency: "崇高石", LastLowest: 25, LastCurrency: "崇高石"}
	p := buypick.Pick{
		OK: true, Action: buypick.ActionBuy, Amount: 16, Currency: "崇高石", PriceTW: "16 崇高石",
		Account: "S", ItemNameTW: "胸甲",
	}
	d := DecideFromPick(w, p, false)
	if d.ActionTW != "現在買" {
		t.Fatalf("actionTw %s", d.ActionTW)
	}
	if d.TitleTW == "" || d.SummaryTW == "" || len(d.Steps) == 0 {
		t.Fatalf("incomplete decision %+v", d)
	}
}

func TestYieldWaits(t *testing.T) {
	w := Watch{ID: "1"}
	d := DecideFromPick(w, buypick.Pick{}, true)
	if d.Action != ActionWait {
		t.Fatalf("action %s", d.Action)
	}
	if !strings.Contains(d.SummaryTW, "讓路") {
		t.Fatalf("summary %s", d.SummaryTW)
	}
}
