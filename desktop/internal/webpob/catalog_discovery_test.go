package webpob

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestStudyBuildsOfflineReturnsDiverseCatalogCandidatesAcrossClasses(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	withStudyFetch(t, func(_ context.Context, _ string) (int, []byte, error) {
		return 403, []byte("<html><body>Just a moment... cf-mitigated: challenge</body></html>"), nil
	})

	h := NewHub()
	sess := h.ensureMCP()

	// 1. Mercenary + area: must return diverse real PoE2 area skills (not just Explosive Grenade), no hardcoded Zensaki sample.
	mercOut, err := sess.Call(ToolStudyBuilds, map[string]any{
		"class":     "Mercenary",
		"playstyle": "範圍攻擊 area",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(mercOut["reachable"]) || asBool(mercOut["cached"]) {
		t.Fatalf("offline Mercenary study must be reachable=false, cached=false: %#v", mercOut)
	}
	if _, hasSamples := mercOut["samples"]; hasSamples {
		t.Fatalf("offline study must not force hardcoded samples: %#v", mercOut["samples"])
	}
	mercCands := studySampleMaps(mercOut["catalogCandidates"])
	if len(mercCands) < 10 {
		t.Fatalf("expected >=10 Mercenary area catalogCandidates, got %d: %#v", len(mercCands), mercCands)
	}
	seenEn := map[string]bool{}
	nonGrenadeCount := 0
	for _, row := range mercCands {
		en := asString(row["en"])
		zh := asString(row["zhTw"])
		if en == "" || zh == "" {
			t.Fatalf("candidate missing en/zhTw: %#v", row)
		}
		tags := studyStringList(row["tags"])
		if len(tags) == 0 {
			t.Fatalf("candidate %s missing tags: %#v", en, row)
		}
		seenEn[strings.ToLower(en)] = true
		if !strings.Contains(strings.ToLower(en), "grenade") {
			nonGrenadeCount++
		}
	}
	if nonGrenadeCount < 5 {
		t.Fatalf("Mercenary area catalog must include diverse non-grenade AoE skills, got %d: %#v", nonGrenadeCount, mercCands)
	}
	blob, _ := json.Marshal(mercOut)
	if strings.Contains(strings.ToLower(string(blob)), "zensaki_cow") {
		t.Fatalf("offline result leaked hardcoded Zensaki_CoW sample: %s", blob)
	}

	// 2. Monk + cold: class-agnostic catalog discovery for another class.
	monkOut, err := sess.Call(ToolStudyBuilds, map[string]any{
		"class":     "Monk",
		"playstyle": "冰冷 cold",
	})
	if err != nil {
		t.Fatal(err)
	}
	monkCands := studySampleMaps(monkOut["catalogCandidates"])
	if len(monkCands) < 4 {
		t.Fatalf("expected >=4 Monk cold catalogCandidates, got %d: %#v", len(monkCands), monkCands)
	}
	for _, row := range monkCands {
		if asString(row["en"]) == "" || asString(row["zhTw"]) == "" {
			t.Fatalf("Monk candidate missing en/zhTw: %#v", row)
		}
	}

	// 3. Ranger + projectile: class-agnostic catalog discovery for a third class.
	rangerOut, err := sess.Call(ToolStudyBuilds, map[string]any{
		"class":     "Ranger",
		"playstyle": "projectile",
	})
	if err != nil {
		t.Fatal(err)
	}
	rangerCands := studySampleMaps(rangerOut["catalogCandidates"])
	if len(rangerCands) < 6 {
		t.Fatalf("expected >=6 Ranger projectile catalogCandidates, got %d: %#v", len(rangerCands), rangerCands)
	}
}

func TestReadDescriptionBrowseSkillAndItemCatalog(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()

	// Browse active skills by class + playstyle.
	out, err := sess.Call(ToolReadDesc, map[string]any{
		"kind":      "skill",
		"class":     "Mercenary",
		"playstyle": "ammunition",
		"limit":     12,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("browse skill catalog failed: %#v", out)
	}
	cands := studySampleMaps(out["candidates"])
	if len(cands) < 5 {
		t.Fatalf("expected >=5 Mercenary ammunition skills, got %d: %#v", len(cands), out)
	}

	// Exact single-skill lookup still works as before.
	exact, err := sess.Call(ToolReadDesc, map[string]any{
		"kind":  "skill",
		"query": "Galvanic Rounds",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(exact["ok"]) || asString(exact["en"]) != "Galvanic Rounds" {
		t.Fatalf("exact skill lookup failed: %#v", exact)
	}

	// Browse uniques by keyword when exact name is unknown.
	items, err := sess.Call(ToolReadDesc, map[string]any{
		"kind":  "item",
		"query": "Crossbow",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(items["ok"]) {
		t.Fatalf("item catalog browse failed: %#v", items)
	}
	if matches := studySampleMaps(items["matches"]); len(matches) == 0 {
		t.Fatalf("expected unique crossbow matches, got %#v", items)
	}
}

func TestSuccessfulEditPassivesAndReadBuildAttachDeduplicatedFrontier(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()

	nbOut, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Galvanic Rounds",
		"level":      30,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(nbOut["ok"]) {
		t.Fatalf("new_build failed: %#v", nbOut)
	}

	// 1. webpob_read_build with remaining points must attach deduplicated frontier & ascendancyFrontier.
	readOut, err := sess.Call(ToolReadBuild, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	assertValidFrontier := func(label string, raw any) []map[string]any {
		t.Helper()
		rows := candidateMaps(raw)
		if len(rows) == 0 {
			t.Fatalf("%s: expected non-empty frontier", label)
		}
		seen := map[int]bool{}
		for i, row := range rows {
			id := asInt(row["nodeId"])
			steps := asInt(row["steps"])
			if id <= 0 || steps <= 0 {
				t.Fatalf("%s[%d]: invalid nodeId/steps: %#v", label, i, row)
			}
			if seen[id] {
				t.Fatalf("%s: duplicate nodeId %d in %#v", label, id, rows)
			}
			seen[id] = true
			if asString(row["zhTw"]) == "" {
				t.Fatalf("%s[%d]: missing zhTw: %#v", label, i, row)
			}
		}
		return rows
	}

	readFrontier := assertValidFrontier("read_build.frontier", readOut["frontier"])
	assertValidFrontier("read_build.ascendancyFrontier", readOut["ascendancyFrontier"])

	// 2. Successful webpob_edit_passives with remaining points must also attach deduplicated frontier.
	targetID := asInt(readFrontier[0]["nodeId"])
	editOut, err := sess.Call(ToolEditPassives, map[string]any{
		"add": []any{targetID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(editOut["ok"]) {
		t.Fatalf("expected successful edit_passives, got %#v", editOut)
	}
	assertValidFrontier("edit_passives.frontier", editOut["frontier"])
	assertValidFrontier("edit_passives.ascendancyFrontier", editOut["ascendancyFrontier"])

	// 3. Verify JSON payload sent to model preserves frontier & ascendancyFrontier (not stripped).
	rawJSON, err := json.Marshal(editOut)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawJSON), `"frontier":`) || !strings.Contains(string(rawJSON), `"ascendancyFrontier":`) {
		t.Fatalf("model-visible JSON missing frontier fields: %s", rawJSON)
	}
}
