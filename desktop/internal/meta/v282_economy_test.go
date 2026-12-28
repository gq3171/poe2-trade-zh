package meta

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLeagueCurrencyRatesNinjaThenScoutFallback(t *testing.T) {
	ninja := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.RawQuery, "Broken") {
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"core":{"primary":"divine","rates":{"exalted":354.4,"chaos":24.66,"regal":50,"alch":20}},"lines":[]}`))
	}))
	defer ninja.Close()
	scout := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"Value":"Broken League","DivinePrice":200,"ChaosDivinePrice":10}]`))
	}))
	defer scout.Close()

	r := NewResearcher()
	r.PoeNinjaBaseURL = ninja.URL
	r.Poe2ScoutBaseURL = scout.URL

	q := r.LeagueCurrencyRates(context.Background(), "Econ Ninja League")
	if q.DivineToExalted != 354.4 || q.DivineToChaos != 24.66 || q.Source != "poe.ninja" {
		t.Fatalf("ninja quote = %+v", q)
	}
	if q.ChaosToExalted < 14.3 || q.ChaosToExalted > 14.4 {
		t.Fatalf("chaos->exalted = %v", q.ChaosToExalted)
	}
	if q.Extra["regal"] < 7.0 || q.Extra["regal"] > 7.2 {
		t.Fatalf("regal extra = %v, want ~7.09 (354.4/50)", q.Extra["regal"])
	}
	if q.Extra["alchemy"] < 17.6 || q.Extra["alchemy"] > 17.8 {
		t.Fatalf("alchemy extra = %v, want ~17.72 (354.4/20)", q.Extra["alchemy"])
	}
	q2 := r.LeagueCurrencyRates(context.Background(), "Broken League")
	if q2.Source != "poe2scout" || q2.DivineToExalted != 200 || q2.DivineToChaos != 10 || q2.ChaosToExalted != 20 {
		t.Fatalf("scout fallback quote = %+v", q2)
	}
}

func TestMarketUniqueSnapshotParsesDivineAndChange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"core":{"primary":"divine","rates":{"exalted":350}},"lines":[{"name":"A","baseType":"Bow","primaryValue":10,"listingCount":3,"sparkLine":{"totalChange":120.5},"explicitModifiers":[{"text":"100% increased effect of Socketed [Rune|Runes]"}]},{"name":"B","baseType":"Bow","primaryValue":50,"sparkLine":{"totalChange":-5}}]}`))
	}))
	defer srv.Close()
	r := NewResearcher()
	r.PoeNinjaBaseURL = srv.URL
	items, err := r.MarketUniqueSnapshot(context.Background(), "Snap League")
	if err != nil || len(items) != 10 {
		t.Fatalf("snapshot err=%v len=%d", err, len(items))
	}
	top := TopValued(items, 1)
	if top[0].Name != "B" || top[0].DivineValue != 50 {
		t.Fatalf("top = %+v", top)
	}
	surging := TopSurging(items, 5, 0.5)
	if len(surging) != 5 || surging[0].Change7dPct != 120.5 || surging[0].Mods[0] != "100% increased effect of Socketed Runes" {
		t.Fatalf("surging = %+v", surging)
	}
}
