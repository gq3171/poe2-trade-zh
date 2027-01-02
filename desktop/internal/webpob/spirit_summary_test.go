package webpob

import (
	"strings"
	"testing"
)

func TestSpiritSummaryExposesRealReservationAndPerSkillCosts(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	h := NewHub()
	h.lastCalc = LiveCalc{
		Available:        true,
		DPS:              5294,
		Life:             3855,
		EffectiveHP:      10806,
		Spirit:           100,
		UnreservedSpirit: 40,
		FireRes:          75,
		ColdRes:          75,
		LightningRes:     75,
		ChaosRes:         51,
	}
	s := h.ensureMCP()
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Gemling Legionnaire",
		Level:      99,
		Nodes:      classStart("Mercenary"),
		Skills: []SkillGroup{
			{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", Level: 20}}},
			{Gems: []Gem{{SkillID: "HeraldOfAshPlayer", NameSpec: "Herald of Ash", Level: 20}}},
			{Gems: []Gem{{SkillID: "WindDancerPlayer", NameSpec: "Wind Dancer", Level: 20}}},
			{Gems: []Gem{{SkillID: "PurityOfFirePlayer", NameSpec: "Purity of Fire", Level: 20}}},
		},
	}
	s.setSnap(snap)
	s.markCalcFresh()

	checkSummary := func(where string, out map[string]any) {
		t.Helper()
		raw, ok := out["spiritSummary"].(map[string]any)
		if !ok {
			t.Fatalf("%s missing spiritSummary: %#v", where, out)
		}
		if got := asFloat(raw["total"]); got != 100 {
			t.Errorf("%s total=%v, want 100", where, got)
		}
		if got := asFloat(raw["reserved"]); got != 60 {
			t.Errorf("%s reserved=%v, want 60", where, got)
		}
		if got := asFloat(raw["unreserved"]); got != 40 {
			t.Errorf("%s unreserved=%v, want 40", where, got)
		}
		if label := asString(raw["labelTw"]); !strings.Contains(label, "60") || !strings.Contains(label, "100") || !strings.Contains(label, "40") {
			t.Errorf("%s unexpected labelTw=%q", where, label)
		}
		if got := asFloat(out["spiritReserved"]); got != 60 {
			t.Errorf("%s top spiritReserved=%v, want 60", where, got)
		}
		skills, ok := raw["skills"].([]map[string]any)
		if !ok || len(skills) < 3 {
			t.Fatalf("%s expected 3 spirit skills, got %#v", where, raw["skills"])
		}
		seenReserve := map[string]int{}
		for _, row := range skills {
			if v, ok := row["spiritReserve"]; ok {
				seenReserve[asString(row["en"])] = asInt(v)
			}
		}
		if seenReserve["Herald of Ash"] != 30 {
			t.Errorf("%s Herald of Ash spiritReserve=%d, want 30", where, seenReserve["Herald of Ash"])
		}
		if seenReserve["Wind Dancer"] != 30 {
			t.Errorf("%s Wind Dancer spiritReserve=%d, want 30", where, seenReserve["Wind Dancer"])
		}
		if got, exists := seenReserve["Purity of Fire"]; !exists || got != 0 {
			t.Errorf("%s Purity of Fire spiritReserve=%d (exists=%v), want 0", where, got, exists)
		}
	}

	readOut := s.toolReadBuild()
	checkSummary("toolReadBuild", readOut)

	applyOut := s.applyLiveWindow(false)
	checkSummary("toolApply", applyOut)

	if calcMap, ok := applyOut["calc"].(map[string]any); !ok || asFloat(calcMap["spiritReserved"]) != 60 {
		t.Errorf("toolApply calc.spiritReserved=%v, want 60", applyOut["calc"])
	}

	// When calc is stale, spiritSummary must NOT be emitted with stale/invented numbers.
	s.markBuildDirty()
	staleRead := s.toolReadBuild()
	if _, exists := staleRead["spiritSummary"]; exists {
		t.Errorf("stale toolReadBuild should omit spiritSummary, got %#v", staleRead["spiritSummary"])
	}
}
