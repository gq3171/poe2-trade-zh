package webpob

import (
	"encoding/json"
	"strings"
	"testing"
)

func t109Snap(level int, nodes []int) Snapshot {
	return Snapshot{
		Name:       "流亡估價師配裝",
		Level:      level,
		ClassName:  "Mercenary",
		Ascendancy: "Gemling Legionnaire",
		Nodes:      append([]int(nil), nodes...),
		Skills: []SkillGroup{{Gems: []Gem{
			{SkillID: "FragmentationRoundsAmmoPlayer", NameSpec: "Fragmentation Rounds", Level: 7},
			{SkillID: "SupportColdPenetrationPlayer", NameSpec: "Cold Penetration", Level: 7},
		}}},
	}
}

// Node lists recorded from the f71daca live run where Lv.30 (32/33) and
// Lv.60 (74/75) returned an empty frontier with 1 passive point left.
var t109Lv30Nodes = []int{50986, 55536, 59915, 7741, 42500, 59881, 44605, 57039, 11037, 38779, 44836, 47150, 56910, 1442, 53108, 8092, 59028, 41210, 29328, 43201, 43383, 28556, 16489, 49799, 46224, 54417, 49657, 63526, 60191, 14602, 28510, 45969, 25374, 16168, 54232, 7721}

var t109Lv60Nodes = []int{50986, 55536, 59915, 7741, 42500, 59881, 44605, 57039, 11037, 38779, 44836, 47150, 56910, 1442, 53108, 8092, 59028, 41210, 29328, 43201, 43383, 28556, 16489, 49799, 46224, 54417, 49657, 63526, 60191, 14602, 28510, 45969, 25374, 16168, 54232, 7721, 36822, 58591, 3084, 30996, 10909, 33053, 17726, 11826, 55478, 48006, 14926, 50609, 27726, 32416, 4844, 58013, 50795, 48635, 21755, 9825, 934, 48401, 35987, 19470, 10053, 9941, 38888, 18742, 62732, 50328, 28992, 29843, 20831, 24009, 34433, 32354, 18629, 64327, 62051, 17340, 29582, 19104, 6529, 5710, 22795, 42781}

func TestFrontierFallsBackToAdjacentNodesWithOnePointLeft(t *testing.T) {
	ensureTreeIndex()
	for _, c := range []struct {
		level int
		nodes []int
	}{{30, t109Lv30Nodes}, {60, t109Lv60Nodes}} {
		snap := t109Snap(c.level, c.nodes)
		used := displayedPassiveCount(snap)
		budget := displayedPassiveBudget(c.level)
		if budget-used != 1 {
			t.Fatalf("lv%d fixture: used %d budget %d, want 1 remaining", c.level, used, budget)
		}
		if hi := inBudgetFrontierHighlightsOnly(snap, 1); len(hi) != 0 {
			t.Logf("lv%d highlight frontier unexpectedly non-empty: %d", c.level, len(hi))
		}
		sess := NewHub().ensureMCP()
		sess.setSnap(snap)
		res, err := sess.Call(ToolReadBuild, nil)
		if err != nil {
			t.Fatal(err)
		}
		fr := candidateMaps(res["frontier"])
		if len(fr) == 0 {
			t.Fatalf("lv%d with 1 point left: frontier empty, got keys %v", c.level, keysOf(res))
		}
		allocated := map[int]bool{}
		for _, id := range c.nodes {
			allocated[id] = true
		}
		oneStep := 0
		for _, row := range fr {
			id := asInt(row["nodeId"])
			steps := asInt(row["steps"])
			if id <= 0 || allocated[id] || steps < 1 || steps > 1 {
				t.Fatalf("lv%d frontier row not an unallocated 1-step node: %#v", c.level, row)
			}
			if nodeIsAscendancy(id) {
				t.Fatalf("lv%d frontier row is ascendancy: %#v", c.level, row)
			}
			if steps == 1 {
				oneStep++
			}
		}
		if oneStep == 0 {
			t.Fatalf("lv%d frontier has no 1-step node", c.level)
		}
		// The listed node must actually be allocatable.
		id := asInt(fr[0]["nodeId"])
		add, err := sess.Call(ToolEditPassives, map[string]any{"add": []any{float64(id)}})
		if err != nil {
			t.Fatal(err)
		}
		if !asBool(add["ok"]) || displayedPassiveCount(sess.live()) != budget {
			t.Fatalf("lv%d adding frontier node %d failed: ok=%v used=%d", c.level, id, add["ok"], displayedPassiveCount(sess.live()))
		}
	}
}

func inBudgetFrontierHighlightsOnly(snap Snapshot, remaining int) []map[string]any {
	raw := connectablePassiveCandidates(snap, 64)
	var out []map[string]any
	for _, row := range raw {
		if s := asInt(row["steps"]); s > 0 && s <= remaining {
			out = append(out, row)
		}
	}
	return out
}

func keysOf(m map[string]any) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestEditGemReportsGemLevelWithoutClobberingCharacterLevel(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	sess := NewHub().ensureMCP()
	snap := t109Snap(60, t109Lv60Nodes)
	sess.setSnap(snap)
	out, err := sess.Call(ToolEditGem, map[string]any{"skill": "FragmentationRoundsAmmoPlayer", "level": 13})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit gem failed: %#v", out)
	}
	if asInt(out["level"]) != 60 {
		t.Fatalf("top-level level must stay character level 60, got %v", out["level"])
	}
	if asInt(out["gemLevel"]) != 13 {
		t.Fatalf("gemLevel must be 13, got %v", out["gemLevel"])
	}
	text := sess.runMCPTool(ToolEditGem, map[string]any{"skill": "FragmentationRoundsAmmoPlayer", "quality": 5}, "")
	var m map[string]any
	if i := strings.Index(text, "{"); i >= 0 {
		_ = json.NewDecoder(strings.NewReader(text[i:])).Decode(&m)
	}
	if asInt(m["level"]) != 60 || asInt(m["gemLevel"]) != 13 {
		t.Fatalf("model-facing edit_gem level=%v gemLevel=%v", m["level"], m["gemLevel"])
	}
}

func TestIncrementalEditModelPayloadIsSlim(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	sess := NewHub().ensureMCP()
	sess.setSnap(t109Snap(99, t109Lv60Nodes))
	gear := []map[string]any{
		{"slot": "Weapon 1", "base": "Siege Crossbow", "rarity": "rare", "lines": []any{"Adds 45 to 70 Physical Damage", "174% increased Physical Damage", "+5 to Level of all Projectile Skills", "60% increased Critical Hit Chance", "+600 to Accuracy Rating", "+30 to Dexterity"}},
		{"slot": "Helmet", "base": "Cassis Helm", "rarity": "rare", "lines": []any{"+150 to maximum Life", "90% increased Armour and Evasion", "+40% to Fire Resistance", "+40% to Cold Resistance"}},
		{"slot": "Body Armour", "base": "Trailblazer Armour", "rarity": "rare", "lines": []any{"+160 to maximum Life", "90% increased Armour and Evasion", "+40% to Lightning Resistance", "+40% to Cold Resistance"}},
		{"slot": "Gloves", "base": "Zealot Gauntlets", "rarity": "rare", "lines": []any{"+120 to maximum Life", "80% increased Armour and Evasion", "+40% to Fire Resistance", "+150 to Accuracy Rating"}},
		{"slot": "Boots", "base": "Bastion Sabatons", "rarity": "rare", "lines": []any{"+120 to maximum Life", "30% increased Movement Speed", "+40% to Lightning Resistance", "+40% to Fire Resistance"}},
		{"slot": "Belt", "base": "Heavy Belt", "rarity": "rare", "lines": []any{"+140 to maximum Life", "+40% to Fire Resistance", "+40% to Cold Resistance", "+30 to Strength"}},
		{"slot": "Amulet", "base": "Pearlescent Amulet", "rarity": "rare", "lines": []any{"+80 to maximum Life", "+30 to Dexterity", "+35% to Lightning Resistance", "+35% to Cold Resistance"}},
		{"slot": "Ring 1", "base": "Emerald Ring", "rarity": "rare", "lines": []any{"+80 to maximum Life", "+35% to Fire Resistance", "+35% to Lightning Resistance", "+150 to Accuracy Rating"}},
		{"slot": "Ring 2", "base": "Topaz Ring", "rarity": "rare", "lines": []any{"+80 to maximum Life", "+35% to Cold Resistance", "+35% to Fire Resistance", "+30 to Dexterity"}},
	}
	for _, g := range gear {
		out, err := sess.Call(ToolEditEquipment, g)
		if err != nil {
			t.Fatal(err)
		}
		if !asBool(out["ok"]) {
			t.Logf("equip %v refused: %v %v %v", g["slot"], out["reason"], out["error"], out["detailTw"])
		}
	}
	measure := map[string]any{"slot": "Helmet", "base": "Cassis Helm", "rarity": "rare", "lines": []any{"+155 to maximum Life", "90% increased Armour and Evasion", "+40% to Fire Resistance", "+41% to Cold Resistance"}}
	full, err := sess.Call(ToolEditEquipment, measure)
	if err != nil {
		t.Fatal(err)
	}
	fullSlim, _ := json.Marshal(slimToolOut(full))
	model := sess.runMCPTool(ToolEditEquipment, map[string]any{"slot": "Helmet", "base": "Cassis Helm", "rarity": "rare", "lines": []any{"+156 to maximum Life", "90% increased Armour and Evasion", "+40% to Fire Resistance", "+42% to Cold Resistance"}}, "")
	modelJSON := model
	t.Logf("model text: %s", model[:min(len(model), 1500)])
	t.Logf("edit_equipment call payload=%d model-facing=%d", len(fullSlim), len(modelJSON))
	var dbg map[string]any
	if i := strings.Index(model, "{"); i >= 0 {
		_ = json.NewDecoder(strings.NewReader(model[i:])).Decode(&dbg)
	}
	for k, v := range dbg {
		b, _ := json.Marshal(v)
		if len(b) > 150 {
			t.Logf("key %s %d %s", k, len(b), string(b[:min(len(b), 300)]))
		}
	}
	var mm map[string]any
	_ = json.NewDecoder(strings.NewReader(modelJSON)).Decode(&mm)
	for _, k := range []string{"gearTiers", "equippedSupportEffects", "mainSkillBaseFacts", "gems", "skillGroups"} {
		if _, ok := mm[k]; ok {
			t.Errorf("incremental edit still carries repeated block %s", k)
		}
	}
	if len(modelJSON) > 5000 {
		t.Errorf("model-facing edit_equipment payload %d chars, want <= 5000", len(modelJSON))
	}
	if len(modelJSON)*4 > len(fullSlim) {
		t.Errorf("model-facing payload not dramatically smaller: %d vs %d", len(modelJSON), len(fullSlim))
	}
	read := sess.runMCPTool(ToolReadBuild, nil, "")
	var rm map[string]any
	if i := strings.Index(read, "{"); i >= 0 {
		_ = json.NewDecoder(strings.NewReader(read[i:])).Decode(&rm)
	}
	for _, k := range []string{"gearTiers", "equippedSupportEffects", "mainSkillBaseFacts", "gems", "skillGroups"} {
		if _, ok := rm[k]; !ok {
			t.Errorf("read_build lost verified fact block %s", k)
		}
	}
	if rows, ok := rm["gearTiers"].([]any); ok && len(rows) > 0 {
		if row, ok := rows[0].(map[string]any); ok {
			if aff, ok := row["affixes"].([]any); ok && len(aff) > 0 {
				a := aff[0].(map[string]any)
				if _, ok := a["tier"]; !ok {
					t.Errorf("read_build gearTiers lost tier: %#v", a)
				}
			}
		}
	}
}
