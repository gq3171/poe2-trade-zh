package arbitrage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBestAlvaRatioAndTopRatios(t *testing.T) {
	r1 := BestAlvaRatio(162.9, 100, 0.4)
	if r1.ItemQty != 1 || r1.CurrencyQty != 163 {
		t.Fatalf("BestAlvaRatio(162.9) = %d:%d, want 1:163", r1.ItemQty, r1.CurrencyQty)
	}
	if r1.ErrorPct > 0.4 {
		t.Fatalf("ErrorPct = %.3f, want <= 0.4", r1.ErrorPct)
	}

	r2 := BestAlvaRatio(15.60, 100, 0.4)
	if r2.ItemQty != 5 || r2.CurrencyQty != 78 {
		t.Fatalf("BestAlvaRatio(15.60) = %d:%d, want 5:78", r2.ItemQty, r2.CurrencyQty)
	}

	top := TopAlvaRatios(2.092, 100, 4)
	if len(top) == 0 {
		t.Fatalf("TopAlvaRatios returned empty")
	}
	for i := 1; i < len(top); i++ {
		if top[i].ItemQty < top[i-1].ItemQty {
			t.Fatalf("TopAlvaRatios not sorted ascending by ItemQty: %+v", top)
		}
	}
}

func TestCalculateFlipGoldFees(t *testing.T) {
	res := CalculateFlip(CalcRequest{
		ItemNameTW:    "浮誇精髓",
		BuyCurrency:   "exalted",
		SellCurrency:  "chaos",
		BuyRate:       162.9,
		SellRate:      15.60,
		Budget:        1200,
		IncludeReturn: false,
		DivineToExalt: 370.5,
		ChaosToExalt:  15.93,
	})
	if res.Quantity != 7 {
		t.Fatalf("Quantity = %d, want 7", res.Quantity)
	}
	if res.NetProfitExalted <= 500 {
		t.Fatalf("NetProfitExalted = %.2f, want > 500", res.NetProfitExalted)
	}
	// Sell leg receives ~109 chaos * 160 gold = 17440.
	if res.GoldCostSellLeg < 17000 || res.GoldCostSellLeg > 18000 {
		t.Fatalf("GoldCostSellLeg = %d, want ~17440", res.GoldCostSellLeg)
	}
	// Return leg receives ~1737 exalted * 120 gold = ~208440.
	if res.GoldCostReturnLeg < 200000 {
		t.Fatalf("GoldCostReturnLeg = %d, want > 200000", res.GoldCostReturnLeg)
	}
	if res.ProfitPer1kGoldStop <= res.ProfitPer1kGoldLoop {
		t.Fatalf("stopping at chaos should have higher profit/1k gold than converting back to exalted")
	}
}

func TestDictResolverTraditionalChinese(t *testing.T) {
	d := DefaultDict()
	if got := d.ResolveLeagueTW("Conquerors of Wraeclast"); got != "瓦爾克拉斯征服者" {
		t.Fatalf("ResolveLeagueTW = %q, want 瓦爾克拉斯征服者", got)
	}
	if got := d.ResolveItemNameTW(BaseExalted, "exalted", "Exalted Orb"); got != "崇高石" {
		t.Fatalf("Exalted = %q, want 崇高石", got)
	}
	if got := d.ResolveItemNameTW("", "divine", "Divine Orb"); got != "神聖石" {
		t.Fatalf("Divine = %q, want 神聖石", got)
	}
	if got := d.ResolveCategoryTW("Essences"); got != "精髓" {
		t.Fatalf("Essences category = %q, want 精髓", got)
	}
}

func TestComputeArbitrageAndRadar(t *testing.T) {
	itemHysteria := "Metadata/Items/Currency/CurrencyEssenceHysteria"
	itemFracture := "Metadata/Items/Currency/CurrencyFracturingOrb"
	metaMap := map[string]ItemMeta{
		itemHysteria: {BaseItemTypeID: itemHysteria, APIID: "essence-of-hysteria", NameEN: "Essence of Hysteria", NameTW: "浮誇精髓", CategoryID: "Essences", CategoryTW: "精髓"},
		itemFracture: {BaseItemTypeID: itemFracture, APIID: "fracturing-orb", NameEN: "Fracturing Orb", NameTW: "破裂石", CategoryID: "Currency", CategoryTW: "通貨"},
	}

	var hours []HourSnapshot
	baseEpoch := int64(1798300800)
	// Add 24h-ago anchor hours (lower price for Fracture so radar detects +30% surge).
	for i := 0; i < 2; i++ {
		ep := baseEpoch - int64(24-i)*3600
		hours = append(hours, HourSnapshot{
			Epoch: ep,
			Pairs: map[pairKey]MarketObs{
				makePairKey(BaseDivine, BaseExalted): {A: BaseExalted, B: BaseDivine, VolA: 370500, VolB: 1000, LowRatA: 368, LowRatB: 1, HighRatA: 373, HighRatB: 1},
				makePairKey(BaseChaos, BaseExalted):  {A: BaseExalted, B: BaseChaos, VolA: 159300, VolB: 10000, LowRatA: 158, LowRatB: 10, HighRatA: 161, HighRatB: 10},
				makePairKey(itemFracture, BaseDivine): {A: itemFracture, B: BaseDivine, VolA: 1000, VolB: 2000, LowRatA: 1, LowRatB: 2, HighRatA: 1, HighRatB: 2},
			},
		})
	}
	// Add latest 6 hours with real arbitrage spread on Hysteria + surging Fracture.
	for i := 0; i < 6; i++ {
		ep := baseEpoch - int64(5-i)*3600
		hours = append(hours, HourSnapshot{
			Epoch: ep,
			Pairs: map[pairKey]MarketObs{
				makePairKey(BaseDivine, BaseExalted):  {A: BaseExalted, B: BaseDivine, VolA: 370500, VolB: 1000, LowRatA: 368, LowRatB: 1, HighRatA: 373, HighRatB: 1},
				makePairKey(BaseChaos, BaseExalted):   {A: BaseExalted, B: BaseChaos, VolA: 159300, VolB: 10000, LowRatA: 158, LowRatB: 10, HighRatA: 161, HighRatB: 10},
				makePairKey(itemHysteria, BaseExalted): {A: BaseExalted, B: itemHysteria, VolA: 14661, VolB: 90, HighStockA: 50000, HighStockB: 300, LowRatA: 155, LowRatB: 1, HighRatA: 170, HighRatB: 1},
				makePairKey(itemHysteria, BaseChaos):   {A: itemHysteria, B: BaseChaos, VolA: 600, VolB: 9360, HighStockA: 500, HighStockB: 8000, LowRatA: 5, LowRatB: 75, HighRatA: 5, HighRatB: 80},
				makePairKey(itemFracture, BaseDivine):  {A: itemFracture, B: BaseDivine, VolA: 1000, VolB: 2650, HighStockA: 400, HighStockB: 1000, LowRatA: 10, LowRatB: 26, HighRatA: 10, HighRatB: 27},
			},
		})
	}

	routes, rates := ComputeArbitrage(hours, metaMap, DefaultDict())
	if rates.DivineToExalted < 365 || rates.DivineToExalted > 375 {
		t.Fatalf("DivineToExalted = %.2f", rates.DivineToExalted)
	}
	if len(routes) == 0 {
		t.Fatalf("expected at least 1 arbitrage route")
	}
	found := false
	for _, r := range routes {
		if r.ItemNameTW == "浮誇精髓" && r.RouteKey == "exalted->chaos" {
			found = true
			if r.GrossROI6hPct < 30 {
				t.Fatalf("expected Hysteria ROI > 30%%, got %.2f%%", r.GrossROI6hPct)
			}
			if r.StabilityGrade != "穩定" {
				t.Fatalf("expected StabilityGrade=穩定, got %q", r.StabilityGrade)
			}
		}
	}
	if !found {
		t.Fatalf("Hysteria exalted->chaos route not found in %+v", routes)
	}

	radar := ComputeRadar(hours, metaMap, nil, DefaultDict(), rates)
	if len(radar) == 0 {
		t.Fatalf("expected radar to detect surging Fracturing Orb")
	}
	if radar[0].ItemNameTW != "破裂石" || radar[0].Change24hPct < 25 {
		t.Fatalf("unexpected top radar item: %+v", radar[0])
	}
}

func TestLedgerStoreCRUD(t *testing.T) {
	dir := t.TempDir()
	store := NewLedgerStore(dir)
	fixed := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return fixed }

	resp, err := store.Add(LedgerEntry{
		League:        DefaultLeague,
		ItemNameTW:    "浮誇精髓",
		BuyCurrency:   "exalted",
		BuyAmount:     1140,
		SellCurrency:  "chaos",
		SellAmount:    109,
		Quantity:      7,
		GoldSpent:     17440,
		ProfitExalted: 596,
		ProfitDivine:  1.61,
	})
	if err != nil {
		t.Fatalf("Add failed: %v", err)
	}
	if resp.Summary.TodayTrades != 1 || resp.Summary.TodayProfitExalted != 596 {
		t.Fatalf("unexpected summary: %+v", resp.Summary)
	}
	if resp.Summary.AvgProfitPer1kGold < 30 {
		t.Fatalf("unexpected avgProfitPer1kGold: %.2f", resp.Summary.AvgProfitPer1kGold)
	}

	// Verify persistence on disk.
	store2 := NewLedgerStore(dir)
	store2.now = func() time.Time { return fixed }
	listed := store2.List(DefaultLeague)
	if len(listed.Entries) != 1 || filepath.Base(store2.filePath()) != "arbitrage_ledger.json" {
		t.Fatalf("persistence failed: %+v", listed)
	}

	delResp, err := store2.Delete(listed.Entries[0].ID, DefaultLeague)
	if err != nil || len(delResp.Entries) != 0 {
		t.Fatalf("Delete failed: err=%v len=%d", err, len(delResp.Entries))
	}
}

func TestServiceFallbackToScout(t *testing.T) {
	itemHysteria := "Metadata/Items/Currency/CurrencyEssenceHysteria"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/api/currency-exchange/poe2/"):
			http.Error(w, "rate limited", http.StatusTooManyRequests)
		case strings.HasSuffix(r.URL.Path, "/ExchangeSnapshot"):
			_ = json.NewEncoder(w).Encode(ScoutExchangeSnapshot{Epoch: 1798336800})
		case strings.HasSuffix(r.URL.Path, "/SnapshotPairs"):
			pairs := []ScoutSnapshotPair{
				{
					CurrencyOne:     ScoutCurrencyMeta{BaseItemTypeID: BaseDivine, ApiID: "divine", Text: "Divine Orb", CategoryApiID: "Currency"},
					CurrencyTwo:     ScoutCurrencyMeta{BaseItemTypeID: BaseExalted, ApiID: "exalted", Text: "Exalted Orb", CategoryApiID: "Currency"},
					CurrencyOneData: ScoutCurrencyData{VolumeTraded: 1000},
					CurrencyTwoData: ScoutCurrencyData{VolumeTraded: 370500},
				},
				{
					CurrencyOne:     ScoutCurrencyMeta{BaseItemTypeID: BaseChaos, ApiID: "chaos", Text: "Chaos Orb", CategoryApiID: "Currency"},
					CurrencyTwo:     ScoutCurrencyMeta{BaseItemTypeID: BaseExalted, ApiID: "exalted", Text: "Exalted Orb", CategoryApiID: "Currency"},
					CurrencyOneData: ScoutCurrencyData{VolumeTraded: 10000},
					CurrencyTwoData: ScoutCurrencyData{VolumeTraded: 159300},
				},
				{
					CurrencyOne:     ScoutCurrencyMeta{BaseItemTypeID: itemHysteria, ApiID: "essence-of-hysteria", Text: "Essence of Hysteria", CategoryApiID: "Essences"},
					CurrencyTwo:     ScoutCurrencyMeta{BaseItemTypeID: BaseExalted, ApiID: "exalted", Text: "Exalted Orb", CategoryApiID: "Currency"},
					CurrencyOneData: ScoutCurrencyData{VolumeTraded: 90, HighestStock: 200},
					CurrencyTwoData: ScoutCurrencyData{VolumeTraded: 14661, HighestStock: 30000},
				},
				{
					CurrencyOne:     ScoutCurrencyMeta{BaseItemTypeID: itemHysteria, ApiID: "essence-of-hysteria", Text: "Essence of Hysteria", CategoryApiID: "Essences"},
					CurrencyTwo:     ScoutCurrencyMeta{BaseItemTypeID: BaseChaos, ApiID: "chaos", Text: "Chaos Orb", CategoryApiID: "Currency"},
					CurrencyOneData: ScoutCurrencyData{VolumeTraded: 600, HighestStock: 500},
					CurrencyTwoData: ScoutCurrencyData{VolumeTraded: 9360, HighestStock: 8000},
				},
			}
			_ = json.NewEncoder(w).Encode(pairs)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	svc := NewService()
	svc.HasProxy = false
	svc.DirectClient = ts.Client()
	svc.GGGBaseURL = ts.URL
	svc.ScoutBaseURL = ts.URL
	svc.NinjaBaseURL = ts.URL

	snap, err := svc.Snapshot(context.Background(), DefaultLeague, true)
	if err != nil {
		t.Fatalf("Snapshot fallback failed: %v", err)
	}
	if !strings.Contains(snap.Source, "poe2scout") {
		t.Fatalf("expected poe2scout fallback source, got %q", snap.Source)
	}
	if len(snap.Routes) == 0 {
		t.Fatalf("expected routes from fallback SnapshotPairs")
	}
	if snap.Disclaimer == "" {
		t.Fatalf("expected non-empty disclaimer")
	}
}
