package webpob

import (
	"strings"
	"testing"
)

func spiritSupportSnap() Snapshot {
	return Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Nodes:      classStart("Mercenary"),
		Skills: []SkillGroup{
			{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20}}},
			{Gems: []Gem{
				{SkillID: "WindDancerPlayer", NameSpec: "Wind Dancer", Level: 20},
				{SkillID: "VitalitySupport", NameSpec: "Vitality I", Level: 20},
				{SkillID: "SupportStrongHeartedPlayer", NameSpec: "Strong Hearted", Level: 20},
				{SkillID: "SupportDirestrikePlayer", NameSpec: "Direstrike I", Level: 20},
			}},
			{Gems: []Gem{{SkillID: "HeraldOfAshPlayer", NameSpec: "Herald of Ash", Level: 20}}},
		},
	}
}

func TestSpiritSummaryItemizesSupportSpiritAndReconciles(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	h := NewHub()
	h.lastCalc = LiveCalc{Available: true, DPS: 2410, Life: 3303, Spirit: 100, UnreservedSpirit: -15}
	s := h.ensureMCP()
	s.setSnap(spiritSupportSnap())
	s.markCalcFresh()

	out := s.toolReadBuild()
	summary, ok := out["spiritSummary"].(map[string]any)
	if !ok {
		t.Fatalf("missing spiritSummary: %#v", out)
	}
	if got := asFloat(summary["reserved"]); got != 115 {
		t.Fatalf("reserved=%v want 115", got)
	}
	rows, _ := summary["skills"].([]map[string]any)
	costs := map[string]int{}
	kinds := map[string]string{}
	for _, row := range rows {
		costs[asString(row["en"])] = asInt(row["spiritReserve"])
		kinds[asString(row["en"])] = asString(row["kind"])
	}
	want := map[string]int{"Wind Dancer": 30, "Vitality I": 20, "Strong Hearted": 15, "Direstrike I": 20, "Herald of Ash": 30}
	for en, cost := range want {
		if costs[en] != cost {
			t.Errorf("%s spiritReserve=%d want %d (rows %#v)", en, costs[en], cost, rows)
		}
	}
	if kinds["Vitality I"] != "support" || kinds["Wind Dancer"] != "skill" {
		t.Errorf("kinds not labeled: %#v", kinds)
	}
	if got := asFloat(summary["itemizedReserved"]); got != 115 {
		t.Errorf("itemizedReserved=%v want 115", got)
	}
	if _, exists := summary["unitemizedReserved"]; exists {
		t.Errorf("fully itemized breakdown must not report unitemizedReserved: %#v", summary)
	}

	// Calculated reservation that the catalog rows do not explain must be reported explicitly.
	h.lastCalc = LiveCalc{Available: true, DPS: 2410, Life: 3303, Spirit: 100, UnreservedSpirit: -25}
	s.markCalcFresh()
	out = s.toolReadBuild()
	summary, _ = out["spiritSummary"].(map[string]any)
	if got := asFloat(summary["unitemizedReserved"]); got != 10 {
		t.Errorf("unitemizedReserved=%v want 10, summary %#v", got, summary)
	}
	if !strings.Contains(asString(summary["note"]), "相差") {
		t.Errorf("missing reconciliation note: %#v", summary)
	}
}

func TestStaleSpiritOverReservedIsNotPresentedAsCurrent(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	h := NewHub()
	h.lastCalc = LiveCalc{Available: true, DPS: 2410, Life: 3303, Spirit: 100, UnreservedSpirit: -15}
	s := h.ensureMCP()
	s.setSnap(spiritSupportSnap())
	s.markWrotePage()
	s.markCalcFresh()

	out, err := s.Call(ToolEditSupport, map[string]any{"skill": "風魔舞者", "support": "活力 I", "remove": true})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("removing a support must still write: %#v", out)
	}
	if !asBool(out["calcStale"]) {
		t.Fatalf("expected calcStale after edit_support, got %#v", out["calcStale"])
	}
	if _, exists := out["spiritOverReserved"]; exists {
		t.Errorf("stale spiritOverReserved must not be presented as current: %#v", out["spiritOverReserved"])
	}
	if _, exists := out["spiritReserved"]; exists {
		t.Errorf("stale spiritReserved must not be presented as current: %#v", out["spiritReserved"])
	}
	if strings.Contains(asString(out["hint"]), "精魂超額保留") {
		t.Errorf("stale hint still raises the over-reservation alarm: %q", asString(out["hint"]))
	}
	stale, ok := out["staleSpirit"].(map[string]any)
	if !ok || !asBool(stale["stale"]) || asFloat(stale["spiritReserved"]) != 115 {
		t.Errorf("previous Spirit should be kept only as labeled stale values, got %#v", out["staleSpirit"])
	}

	toggle, err := s.Call(ToolToggleSkillGroup, map[string]any{"skill": "風魔舞者", "enabled": false})
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := toggle["spiritOverReserved"]; exists {
		t.Errorf("toggle after stale edit must not present stale spiritOverReserved: %#v", toggle)
	}
	if strings.Contains(asString(toggle["hint"]), "精魂超額保留") {
		t.Errorf("toggle hint still raises stale alarm: %q", asString(toggle["hint"]))
	}
}

func TestBossBenchmarkStatesLethalGapAndOffenseGap(t *testing.T) {
	snap := Snapshot{ClassName: "Mercenary", Level: 99}
	calc := LiveCalc{Available: true, DPS: 4360, Speed: 0.26, AverageHit: 14856, Life: 3303, EnergyShield: 169,
		Armour: 6304, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75}
	out := map[string]any{}
	attachBossBenchmark(out, snap, calc)
	block, _ := out["bossBenchmark"].(map[string]any)
	gaps, _ := block["survivalGaps"].([]string)
	if len(gaps) == 0 {
		t.Fatalf("lethal pinnacle hits must produce survivalGaps: %#v", block)
	}
	joined := strings.Join(gaps, "\n")
	if !strings.Contains(joined, "巔峰頭目物理重擊") || !strings.Contains(joined, "護甲") || !strings.Contains(joined, "還差") {
		t.Errorf("survival gap must state the concrete shortfall: %s", joined)
	}
	if !strings.Contains(asString(block["offenseGapTw"]), "0.26/s") {
		t.Errorf("offense gap must state measured rate: %#v", block["offenseGapTw"])
	}
}

func TestCampaignStageGapsCallOutHitChanceAndThinGear(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	snap := Snapshot{
		ClassName: "Mercenary",
		Level:     12,
		Items: []Item{
			{Slot: "Weapon 1", Lines: []string{"Rarity: Rare", "堅固十字弓", "Sturdy Crossbow", "Item Level: 12", "Adds 7 to 12 Fire Damage", "9% increased Attack Speed"}},
			{Slot: "Helmet", Lines: []string{"Rarity: Rare", "鏽鐵巨盔", "Rusted Greathelm", "Item Level: 12", "+10 to maximum Life"}},
		},
	}
	out := map[string]any{}
	attachCampaignStageGaps(out, snap, LiveCalc{Available: true, DPS: 6, HitChance: 47})
	gaps := jsonStrings(out["stageGaps"])
	joined := strings.Join(gaps, "\n")
	if !strings.Contains(joined, "命中率只有 47%") {
		t.Errorf("stageGaps must call out low hit chance, got %#v", gaps)
	}
	if !strings.Contains(joined, "只有 1–2 條詞綴") {
		t.Errorf("stageGaps must call out thin campaign gear, got %#v", gaps)
	}
	if probs := strings.Join(stageSetupProblems(snap), "\n"); strings.Contains(probs, "只有 1–2 條詞綴") {
		t.Errorf("thin gear note must stay diagnostic, not become a compliance problem: %s", probs)
	}
}
