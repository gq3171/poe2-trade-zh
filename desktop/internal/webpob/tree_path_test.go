package webpob

import (
	"strings"
	"testing"
)

func TestReadDescriptionPassiveReturnsMultipleNotables(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{ClassName: "Sorceress", Ascendancy: "Stormweaver", Level: 99, Nodes: []int{54447, 40721}})
	out := sess.toolReadDescription(map[string]any{"query": "Lightning Damage", "kind": "passive"})
	if !asBool(out["ok"]) {
		t.Fatalf("read must succeed: %v", out)
	}
	matches, _ := out["matches"].([]map[string]any)
	if len(matches) < 2 {
		t.Fatalf("kind=passive must return multiple matches, got %d: %v", len(matches), out)
	}
	if len(matches) > maxPassiveMatches {
		t.Fatalf("matches cap %d, got %d", maxPassiveMatches, len(matches))
	}
	seen := map[int]bool{}
	hasNotable := false
	for _, m := range matches {
		id := asInt(m["nodeId"])
		if id == 0 {
			t.Fatalf("match missing nodeId: %v", m)
		}
		if seen[id] {
			t.Fatalf("duplicate nodeId %d", id)
		}
		seen[id] = true
		if asString(m["name"]) == "" || asString(m["zhTw"]) == "" {
			t.Fatalf("match missing name/zhTw: %v", m)
		}
		cat := asString(m["cat"])
		if cat == "notable" || cat == "keystone" || asString(m["kind"]) == KindAscendancy {
			hasNotable = true
		}
	}
	if !hasNotable {
		t.Fatalf("matches must prioritize notables/keystones/ascendancy, got %v", matches)
	}
	again := sess.toolReadDescription(map[string]any{"query": "Lightning Damage", "kind": "passive"})
	if !asBool(again["repeated"]) {
		t.Fatal("repeat query must set repeated")
	}
	note := asString(again["note"])
	if !strings.Contains(note, "已經查過") || !strings.Contains(note, "webpob_edit_passives") {
		t.Fatalf("repeat must tell the model to stop looping: %s", note)
	}
}

func TestReadDescriptionAscendancyReturnsStormweaverNotables(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{ClassName: "Sorceress", Ascendancy: "Stormweaver", Level: 99, Nodes: []int{54447, 40721}})
	out := sess.toolReadDescription(map[string]any{"query": "Storm", "kind": "ascendancy"})
	if !asBool(out["ok"]) {
		t.Fatalf("read must succeed: %v", out)
	}
	matches, _ := out["matches"].([]map[string]any)
	if len(matches) < 2 {
		t.Fatalf("kind=ascendancy must return multiple Stormweaver nodes, got %d: %v", len(matches), out)
	}
	foundNotable := false
	for _, m := range matches {
		if !strings.EqualFold(asString(m["ascendancy"]), "Stormweaver") {
			continue
		}
		if asString(m["cat"]) == "notable" {
			foundNotable = true
			if asInt(m["nodeId"]) == 0 || asString(m["zhTw"]) == "" {
				t.Fatalf("ascendancy notable incomplete: %v", m)
			}
		}
	}
	if !foundNotable {
		t.Fatalf("must include Stormweaver notables, matches=%v", matches)
	}
}

func TestEditPassivesShortestPathFromSorceressStart(t *testing.T) {
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      99,
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Nodes:      []int{54447},
	}
	const notable = 2254 // Pure Energy, 5 hops from 54447
	next := applyChosenPassives(live, nil, []int{notable}, nil)
	wantPath := []int{54447, 44871, 30346, 29695, 43736, notable}
	for _, id := range wantPath {
		if !hasNode(next, id) {
			t.Fatalf("shortest path from 54447 to %d must include %d, nodes=%v", notable, id, next.Nodes)
		}
	}
	if displayedPassiveCount(next) != 5 {
		t.Fatalf("displayed passives = %d, want 5 (path minus class start), nodes=%v", displayedPassiveCount(next), next.Nodes)
	}
}

func TestEditPassivesShortestPathStormweaverAscendancy(t *testing.T) {
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      99,
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Nodes:      []int{54447},
	}
	const notable = 8867 // Constant Gale
	next := applyChosenPassives(live, nil, []int{notable}, nil)
	wantPath := []int{40721, 64789, notable}
	for _, id := range wantPath {
		if !hasNode(next, id) {
			t.Fatalf("shortest path from Stormweaver start 40721 to %d must include %d, nodes=%v", notable, id, next.Nodes)
		}
	}
	if !hasNode(next, 54447) {
		t.Fatal("class start must stay")
	}
	if displayedAscendancyCount(next) != 2 {
		t.Fatalf("昇華 = %d, want 2 (small + notable, start is free), nodes=%v", displayedAscendancyCount(next), next.Nodes)
	}
}

func TestAlignReplyFiveOver123ToWindowFour(t *testing.T) {
	snap := Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Nodes:      []int{54447, 1543, 4061, 2446, 5088, 40721, 9843},
	}
	if got := displayedPassiveCount(snap); got != 4 {
		t.Fatalf("fixture 已配置天賦 = %d, want 4", got)
	}
	reply := "我認為女術者風暴編織者電球清圖最快。目前 5/123 已配置。目前天賦只配置了 5 點。"
	n, ok := claimedAllocatedNodes(reply)
	if !ok || n != 5 {
		t.Fatalf("must read 5/123, got %d ok=%v", n, ok)
	}
	if treeCountFits(n, displayedPassiveCount(snap)) {
		t.Fatal("5/123 must not fit window 4/123")
	}
	got := alignDisplayedTreeCounts(reply, snap)
	if strings.Contains(got, "5/123") || strings.Contains(got, "配置了 5 點") {
		t.Fatalf("must align 5 to window 4: %s", got)
	}
	if !strings.Contains(got, "4/123") {
		t.Fatalf("must show 4/123: %s", got)
	}
	if !strings.Contains(got, "配置了 4 點") && !strings.Contains(got, "配置了4 點") {
		t.Fatalf("must show 配置了 4 點: %s", got)
	}
	if !strings.Contains(got, "我認為") {
		t.Fatalf("must keep the model's judgment: %s", got)
	}
	stripped := stripFalseTreeAndGearClaims(reply, snap)
	if strings.Contains(stripped, "5/123") {
		t.Fatalf("strip must also align counts: %s", stripped)
	}
}
