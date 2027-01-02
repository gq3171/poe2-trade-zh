package webpob

import (
	"fmt"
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

func TestEditPassivesUnknownIDsReturnConnectableCandidates(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Nodes:      append([]int(nil), classStart("Mercenary")...),
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20}}}},
	})
	out, err := sess.Call(ToolEditPassives, map[string]any{"add": []any{1000, 2000}})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("made-up node ids must fail, got %#v", out)
	}
	if asString(out["reason"]) != "unknownNodeIds" {
		t.Fatalf("reason=%q want unknownNodeIds, got %#v", asString(out["reason"]), out)
	}
	unknown := asInts(out["unknownNodeIds"])
	if !hasInt(unknown, 1000) || !hasInt(unknown, 2000) {
		t.Fatalf("unknownNodeIds must list 1000 and 2000, got %v", unknown)
	}
	cands, _ := out["connectableCandidates"].([]map[string]any)
	if len(cands) == 0 {
		if raw, ok := out["connectableCandidates"].([]any); ok {
			cands = make([]map[string]any, 0, len(raw))
			for _, row := range raw {
				if m, ok := row.(map[string]any); ok {
					cands = append(cands, m)
				}
			}
		}
	}
	if len(cands) < 8 || len(cands) > 12 {
		t.Fatalf("connectableCandidates want 8–12, got %d %#v", len(cands), out["connectableCandidates"])
	}
	seen := map[int]bool{}
	for _, row := range cands {
		id := asInt(row["nodeId"])
		if id == 0 || id == 1000 || id == 2000 {
			t.Fatalf("candidate must be a real tree nodeId, got %#v", row)
		}
		if seen[id] {
			t.Fatalf("duplicate candidate nodeId %d", id)
		}
		seen[id] = true
		if _, ok := treeNode(id); !ok {
			t.Fatalf("candidate nodeId %d is not on the tree", id)
		}
		if asInt(row["steps"]) <= 0 {
			t.Fatalf("candidate must include shortest-path steps, got %#v", row)
		}
		if strings.TrimSpace(asString(row["zhTw"])) == "" {
			t.Fatalf("candidate must include zh-TW name, got %#v", row)
		}
		if strings.TrimSpace(asString(row["stats"])) == "" {
			t.Fatalf("candidate must include a stat summary, got %#v", row)
		}
	}
	if hit := rejectedWriteBoilerplate(out); len(hit) > 0 {
		t.Fatalf("rejected passives must stay compact, hit %v, got %#v", hit, out)
	}
}

func candidateMaps(v any) []map[string]any {
	if rows, ok := v.([]map[string]any); ok {
		return rows
	}
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, row := range raw {
		if m, ok := row.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func TestEditPassivesUnknownIDsReturnAscendancyFrontier(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Nodes:      append([]int(nil), classStart("Mercenary")...),
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20}}}},
	})
	live := sess.live()
	if displayedAscendancyCount(live) >= maxAscendancyForLevel(live.Level) {
		t.Fatalf("fixture must have unused ascendancy budget, used=%d budget=%d", displayedAscendancyCount(live), maxAscendancyForLevel(live.Level))
	}
	out, err := sess.Call(ToolEditPassives, map[string]any{"add": []any{1000, 1001, 1005}})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("made-up node ids must fail, got %#v", out)
	}
	if asString(out["reason"]) != "unknownNodeIds" {
		t.Fatalf("reason=%q want unknownNodeIds, got %#v", asString(out["reason"]), out)
	}
	frontier := candidateMaps(out["ascendancyFrontier"])
	if len(frontier) == 0 {
		t.Fatalf("unused ascendancy budget must include ascendancyFrontier, got %#v", out)
	}
	if len(frontier) > connectableAscendancyLimit {
		t.Fatalf("ascendancyFrontier want ≤%d, got %d %#v", connectableAscendancyLimit, len(frontier), frontier)
	}
	seen := map[int]bool{}
	for _, row := range frontier {
		id := asInt(row["nodeId"])
		if id == 0 || id == 1000 || id == 1001 || id == 1005 {
			t.Fatalf("frontier must be a real ascendancy nodeId, got %#v", row)
		}
		if seen[id] {
			t.Fatalf("duplicate frontier nodeId %d", id)
		}
		seen[id] = true
		meta, ok := treeNode(id)
		if !ok {
			t.Fatalf("frontier nodeId %d is not on the tree", id)
		}
		if !strings.EqualFold(meta.asc, "Witchhunter") {
			t.Fatalf("frontier must be Witchhunter, got %#v meta=%#v", row, meta)
		}
		if asInt(row["steps"]) <= 0 {
			t.Fatalf("frontier must include shortest-path steps, got %#v", row)
		}
		if strings.TrimSpace(asString(row["zhTw"])) == "" {
			t.Fatalf("frontier must include zh-TW name, got %#v", row)
		}
		if strings.TrimSpace(asString(row["stats"])) == "" {
			t.Fatalf("frontier must include a stat summary, got %#v", row)
		}
	}
	if !strings.Contains(asString(out["detailTw"])+asString(out["hint"]), "ascendancyFrontier") {
		t.Fatalf("hint must point at ascendancyFrontier, got %#v", out)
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

func turn1StormweaverFullTree(t *testing.T) Snapshot {
	t.Helper()
	connected := walkNormalPassives(54447, 123)
	asc := ascendancyNodeIDs("Stormweaver", true)
	if len(connected) < 100 || len(asc) < 8 {
		t.Fatalf("tree walk too small: passives=%d ascendancy=%d", len(connected), len(asc))
	}
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      99,
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Nodes:      classStart("Sorceress"),
	}
	full := append(append([]int(nil), connected...), asc[:8]...)
	next := applyChosenPassives(live, full, nil, nil)
	if displayedPassiveCount(next) != 123 {
		t.Fatalf("turn 1 已配置天賦 = %d, want 123, nodes=%d", displayedPassiveCount(next), allocatedTreeCount(next))
	}
	if displayedAscendancyCount(next) != 8 {
		t.Fatalf("turn 1 昇華 = %d/8, want 8/8", displayedAscendancyCount(next))
	}
	return next
}

func TestEditPassivesMainTreeSetPreservesAscendancy(t *testing.T) {
	turn1 := turn1StormweaverFullTree(t)
	wantAsc := displayedAscendancyCount(turn1)
	defensive := walkNormalPassives(54447, 80)
	next := applyChosenPassives(turn1, defensive, nil, nil)
	if displayedAscendancyCount(next) != wantAsc {
		t.Fatalf("main-tree nodes SET dropped 昇華 %d/8 → %d/8", wantAsc, displayedAscendancyCount(next))
	}
	if displayedPassiveCount(next) == 0 {
		t.Fatal("main-tree SET must still allocate regular passives")
	}
	for _, id := range ascendancyIDsExcept(turn1, nil) {
		if !hasNode(next, id) {
			t.Fatalf("allocated ascendancy %d must stay after main-tree SET, nodes=%v", id, next.Nodes)
		}
	}
}

func TestEditPassivesAscendancySetPreservesMainTree(t *testing.T) {
	turn1 := turn1StormweaverFullTree(t)
	wantReg := displayedPassiveCount(turn1)
	asc := ascendancyNodeIDs("Stormweaver", true)
	next := applyChosenPassives(turn1, asc[:2], nil, nil)
	if displayedPassiveCount(next) != wantReg {
		t.Fatalf("ascendancy-only SET dropped 已配置天賦 %d → %d", wantReg, displayedPassiveCount(next))
	}
	if displayedAscendancyCount(next) != 8 {
		t.Fatalf("ascendancy-only SET must keep 8/8, got %d/8", displayedAscendancyCount(next))
	}
}

func TestEditPassivesRemoveAscendancyStillDrops(t *testing.T) {
	turn1 := turn1StormweaverFullTree(t)
	paid := make([]int, 0, 8)
	for _, id := range ascendancyIDsExcept(turn1, nil) {
		if !nodeIsFreeAscendancyStart(id) {
			paid = append(paid, id)
		}
	}
	if len(paid) < 2 {
		t.Fatalf("need paid ascendancy to remove, got %v", paid)
	}
	defensive := walkNormalPassives(54447, 80)
	removed := paid[0]
	before := displayedAscendancyCount(turn1)
	next := applyChosenPassives(turn1, defensive, nil, []int{removed})
	after := displayedAscendancyCount(next)
	if after >= before {
		t.Fatalf("explicit remove must drop 昇華, got %d/%d", after, before)
	}
	if hasNode(next, removed) {
		t.Fatalf("removed node %d must be gone, nodes=%v", removed, next.Nodes)
	}
	if ids := allocatedDisconnectedIDs(next); len(ids) > 0 {
		t.Fatalf("remove must not leave disconnected nodes %v", ids)
	}
}

func TestAlignReplyEightOver8ToWindowFour(t *testing.T) {
	asc := ascendancyNodeIDs("Stormweaver", true)
	if len(asc) < 4 {
		t.Fatalf("need Stormweaver paid nodes, got %d", len(asc))
	}
	snap := Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Nodes:      append([]int{54447, 40721}, asc[:4]...),
	}
	if got := displayedAscendancyCount(snap); got != 4 {
		t.Fatalf("fixture 昇華 = %d, want 4", got)
	}
	reply := "我認為女術者風暴編織者電弧清圖最快。昇華 8/8 已點滿。已配置天賦 123/123。"
	n, ok := claimedAscendancyPoints(reply)
	if !ok || n != 8 {
		t.Fatalf("must read 昇華 8/8, got %d ok=%v", n, ok)
	}
	got := alignDisplayedTreeCounts(reply, snap)
	if strings.Contains(got, "昇華 8/8") || strings.Contains(got, "昇華8/8") {
		t.Fatalf("must align 8/8 to window 4/8: %s", got)
	}
	if !strings.Contains(got, "昇華 4/8") && !strings.Contains(got, "昇華4/8") {
		t.Fatalf("must show 昇華 4/8: %s", got)
	}
	mismatches := replyFactMismatches(reply, snap)
	if len(mismatches) == 0 {
		t.Fatal("8/8 vs window 4/8 must be a fact mismatch")
	}
	stripped := stripFalseTreeAndGearClaims(reply, snap)
	if strings.Contains(stripped, "8/8") {
		t.Fatalf("strip must not leave 8/8: %s", stripped)
	}
	if n, ok := claimedAscendancyPoints(stripped); ok && n != 4 {
		t.Fatalf("aligned reply must report window 4, got %d: %s", n, stripped)
	}
}

func TestEditPassivesRejectsOtherAscendancy(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      99,
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Nodes:      []int{50986, 7120},
	}
	sess.setSnap(live)
	const tactician = 15044
	out := sess.toolEditPassives(map[string]any{"add": []int{tactician}})
	if asBool(out["ok"]) {
		t.Fatalf("other-ascendancy nodes must be refused, got %v", out)
	}
	if asString(out["reason"]) != "wrongAscendancy" {
		t.Fatalf("reason=%q want wrongAscendancy, out=%v", out["reason"], out)
	}
	if !strings.Contains(asString(out["error"]), "another ascendancy") {
		t.Fatalf("error must name another ascendancy, got %v", out["error"])
	}
	if !strings.Contains(asString(out["detailTw"]), "Tactician") {
		t.Fatalf("detail must name Tactician, got %v", out["detailTw"])
	}
	got := sess.live()
	if hasNode(got, tactician) {
		t.Fatalf("refused Tactician node must not be written, nodes=%v", got.Nodes)
	}
}

func TestEditPassivesAcceptsCurrentAscendancy(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      99,
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Nodes:      []int{50986, 7120},
	}
	sess.setSnap(live)
	const witchhunter = 3704
	out := sess.toolEditPassives(map[string]any{"add": []int{witchhunter}})
	if !asBool(out["ok"]) {
		t.Fatalf("current ascendancy notable must be accepted, got %v", out)
	}
	if !hasNode(sess.live(), witchhunter) {
		t.Fatalf("Witchhunter notable %d must be allocated, nodes=%v", witchhunter, sess.live().Nodes)
	}
}

func TestApplyChosenPassivesDropsForeignAscendancy(t *testing.T) {
	const tactician = 15044
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      99,
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Nodes:      []int{50986, 7120, tactician},
	}
	next := applyChosenPassives(live, nil, []int{3704}, nil)
	if hasNode(next, tactician) {
		t.Fatalf("keptAsc must drop Tactician after Witchhunter is selected, nodes=%v", next.Nodes)
	}
	if !hasNode(next, 3704) {
		t.Fatalf("Witchhunter notable must still allocate, nodes=%v", next.Nodes)
	}
}

func TestEditPassivesRejectsOracleExclusiveMechanic(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      99,
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Nodes:      []int{50986, 7120},
	}
	sess.setSnap(live)
	const hiddenForms = 479
	out := sess.toolEditPassives(map[string]any{"add": []int{hiddenForms}})
	if asBool(out["ok"]) {
		t.Fatalf("Oracle exclusive mechanic node must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "wrongAscendancy" {
		t.Fatalf("reason=%q want wrongAscendancy, got %#v", asString(out["reason"]), out)
	}
	if hasNode(sess.live(), hiddenForms) {
		t.Fatalf("Oracle exclusive node must not be written, nodes=%v", sess.live().Nodes)
	}
}

func TestEditPassivesRefusesOverAscendancyCapAtCampaignLevel(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	paid := ascendancyNodeIDs("Witchhunter", true)
	if len(paid) < 4 {
		t.Fatalf("need Witchhunter paid nodes, got %d", len(paid))
	}
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      30,
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Nodes:      append([]int{50986, 7120}, paid[:4]...),
	}
	sess.setSnap(live)
	if displayedAscendancyCount(live) < 4 {
		t.Fatalf("fixture ascendancy %d, want >=4", displayedAscendancyCount(live))
	}
	out := sess.toolEditPassives(map[string]any{"add": []int{59779}})
	if asBool(out["ok"]) {
		t.Fatalf("lv30 with 4/2 ascendancy must not accept more writes, got %#v", out)
	}
	if asString(out["reason"]) != "overAscendancyCap" {
		t.Fatalf("reason=%q want overAscendancyCap, got %#v", asString(out["reason"]), out)
	}
}

func TestEditLevelTrimsOverAscendancyCap(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	paid := ascendancyNodeIDs("Witchhunter", true)
	if len(paid) < 8 {
		t.Fatalf("need 8 Witchhunter paid nodes, got %d", len(paid))
	}
	sess.setSnap(Snapshot{
		Name:       "流亡估價師配裝",
		Level:      99,
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Nodes:      append([]int{50986, 7120}, paid[:8]...),
	})
	out := sess.toolEditLevel(map[string]any{"level": 30})
	if !asBool(out["ok"]) {
		t.Fatalf("edit_level must succeed, got %#v", out)
	}
	got := displayedAscendancyCount(sess.live())
	if got > 2 {
		t.Fatalf("lv30 ascendancy cap is 2, got %d/8 nodes=%v", got, sess.live().Nodes)
	}
}

func TestNewBuildRejectsFakeAscendancyGrenadier(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out := sess.toolNewBuild(map[string]any{
		"class":      "Mercenary",
		"skill":      "ExplosiveGrenadePlayer",
		"ascendancy": "Grenadier",
		"level":      99,
	})
	if asBool(out["ok"]) {
		t.Fatalf("Grenadier must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "unknownAscendancy" {
		t.Fatalf("reason=%q want unknownAscendancy, got %#v", asString(out["reason"]), out)
	}
	rows, _ := out["validAscendancies"].([]map[string]any)
	if len(rows) != 3 {
		t.Fatalf("mercenary validAscendancies want 3, got %#v", out["validAscendancies"])
	}
	seen := map[string]bool{}
	for _, row := range rows {
		seen[asString(row["en"])] = true
	}
	for _, want := range []string{"Witchhunter", "Gemling Legionnaire", "Tactician"} {
		if !seen[want] {
			t.Fatalf("missing %s in %#v", want, rows)
		}
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "女巫獵人") || !strings.Contains(hint, "古靈軍團") || !strings.Contains(hint, "智勇軍師") {
		t.Fatalf("hint must list official TW names, got %s", hint)
	}
	if sess.live().Ascendancy == "Grenadier" {
		t.Fatal("fake ascendancy must not be written")
	}
}

func TestReadDescriptionWitchhunterBeforeNewBuildUsesRequestedClass(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{
		ClassName: "Witch",
		Level:     1,
		Skills:    []SkillGroup{{Gems: []Gem{{SkillID: "FlameWallPlayer"}}}},
	})
	if !isPlaceholderStart(sess.live()) {
		t.Fatal("default Flame Wall Witch must count as a blank window")
	}
	cases := []struct {
		query  string
		wantEn string
	}{
		{"Witchhunter", "Witchhunter"},
		{"女巫獵人", "Witchhunter"},
		{"Gemling Legionnaire", "Gemling Legionnaire"},
		{"古靈軍團", "Gemling Legionnaire"},
	}
	for _, c := range cases {
		out := sess.toolReadDescription(map[string]any{"query": c.query, "kind": "ascendancy"})
		if !asBool(out["ok"]) {
			t.Fatalf("blank window must look up %s, got %#v", c.query, out)
		}
		got := asString(out["ascendancy"])
		if got == "" {
			got = asString(out["en"])
		}
		if got != c.wantEn {
			t.Fatalf("%s: want ascendancy %s, got %#v", c.query, c.wantEn, out)
		}
	}
	stillWitch := sess.toolReadDescription(map[string]any{"query": "Grenadier", "kind": "ascendancy"})
	if asBool(stillWitch["ok"]) {
		t.Fatalf("Grenadier must still be refused on a blank window, got %#v", stillWitch)
	}
}

func TestReadDescriptionAscendancyDoesNotReturnGrenadierNotable(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{ClassName: "Mercenary", Ascendancy: "Witchhunter", Level: 99, Nodes: []int{50986}})
	out := sess.toolReadDescription(map[string]any{"query": "Grenadier", "kind": "ascendancy"})
	if asBool(out["ok"]) {
		t.Fatalf("kind=ascendancy must not match the Grenadier notable, got %#v", out)
	}
	if asString(out["reason"]) != "unknownAscendancy" {
		t.Fatalf("reason=%q want unknownAscendancy, got %#v", asString(out["reason"]), out)
	}
	if asInt(out["nodeId"]) == 58714 {
		t.Fatal("must not leak ordinary notable node 58714")
	}
	rows, _ := out["validAscendancies"].([]map[string]any)
	if len(rows) != 3 {
		t.Fatalf("must list mercenary ascendancies, got %#v", out)
	}
}

func TestReadDescriptionIdenticalQueryStillReturns(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{ClassName: "Sorceress", Ascendancy: "Stormweaver", Level: 99, Nodes: []int{54447, 40721}})
	args := map[string]any{"query": "Lightning Damage", "kind": "passive"}
	first := sess.toolReadDescription(args)
	if !asBool(first["ok"]) {
		t.Fatalf("first read must succeed: %#v", first)
	}
	second := sess.toolReadDescription(args)
	if !asBool(second["ok"]) || !asBool(second["repeated"]) {
		t.Fatalf("second identical read must still succeed with repeated: %#v", second)
	}
	third := sess.toolReadDescription(args)
	if !asBool(third["ok"]) {
		t.Fatalf("third identical read must still return the description, got %#v", third)
	}
	if asString(third["reason"]) == "repeatedDescQuery" {
		t.Fatalf("must not refuse a repeated read, got %#v", third)
	}
}

func TestEditPassivesSmallSetDoesNotWipeFinishedTree(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	turn1 := turn1StormweaverFullTree(t)
	wantReg := displayedPassiveCount(turn1)
	if wantReg < 100 {
		t.Fatalf("need a finished main tree, got %d", wantReg)
	}
	grenadier := 58714
	if info := LookupDescribed("Grenadier"); info != nil && info.NodeID != 0 {
		grenadier = info.NodeID
	}
	next := applyChosenPassives(turn1, []int{grenadier}, nil, nil)
	got := displayedPassiveCount(next)
	if got < wantReg {
		t.Fatalf("SET of one notable must not wipe %d → %d", wantReg, got)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(turn1)
	_ = sess.toolEditPassives(map[string]any{"nodes": []any{grenadier}})
	if displayedPassiveCount(sess.live()) < wantReg {
		t.Fatalf("tool SET must keep main tree, got %d want >= %d", displayedPassiveCount(sess.live()), wantReg)
	}
}

func TestReadDescriptionJewelSocketReturnsNearestPath(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Nodes:      append([]int(nil), mercenaryProjectile...),
	}
	for _, id := range classStart("Mercenary") {
		snap.Nodes = append(snap.Nodes, id)
	}
	sess.setSnap(snap)
	out := sess.toolReadDescription(map[string]any{"query": "Jewel Socket", "kind": "passive"})
	if !asBool(out["ok"]) {
		t.Fatalf("Jewel Socket query must succeed: %#v", out)
	}
	rows, _ := out["nearestJewelSockets"].([]map[string]any)
	if len(rows) < 2 {
		t.Fatalf("must return 2–3 nearest jewel sockets with a path, got %#v", out)
	}
	if len(rows) > 3 {
		t.Fatalf("must cap nearest jewel sockets at 3, got %d", len(rows))
	}
	for i, row := range rows {
		id := asInt(row["nodeId"])
		path, ok := row["path"].([]int)
		if !ok || id == 0 || len(path) == 0 {
			t.Fatalf("row %d missing nodeId/path: %#v", i, row)
		}
		if path[len(path)-1] != id {
			t.Fatalf("path must end at the jewel socket, got %v for %d", path, id)
		}
		n, ok := treeNode(id)
		if !ok || (n.kind != "J" && !strings.EqualFold(strings.TrimSpace(n.en), "Jewel Socket")) {
			t.Fatalf("node %d is not a jewel socket: %+v", id, n)
		}
	}
	hint := asString(out["hint"])
	if !strings.Contains(hint, "webpob_edit_passives") || !strings.Contains(hint, "webpob_socket_jewel") {
		t.Fatalf("hint must tell the agent to allocate then socket, got %s", hint)
	}
}

func TestEditPassivesReportsSkippedDueToBudget(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      1,
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Nodes:      classStart("Mercenary"),
	}
	sess.setSnap(live)
	const target = 44605 // Remorseless, 5 steps from Mercenary start
	out := sess.toolEditPassives(map[string]any{"add": []int{target}})
	if hasNode(sess.live(), target) {
		t.Fatalf("lv1 budget must not allocate the extra notable, nodes=%v", sess.live().Nodes)
	}
	skipped := asInts(out["skippedDueToBudget"])
	if !hasInt(skipped, target) {
		t.Fatalf("skippedDueToBudget must list %d, got %#v", target, out)
	}
	if asInt(out["passivesUsed"]) != displayedPassiveCount(sess.live()) {
		t.Fatalf("passivesUsed must match live tree, got %#v", out)
	}
	if asInt(out["passivesBudget"]) != displayedPassiveBudget(1) {
		t.Fatalf("passivesBudget must be the lv1 budget, got %#v", out)
	}
	if !strings.Contains(asString(out["hint"]), "預算") {
		t.Fatalf("hint must mention the budget skip, got %#v", out)
	}
	if remaining := displayedPassiveBudget(1) - displayedPassiveCount(sess.live()); remaining != 0 {
		t.Fatalf("lv1 remaining must be 0 so 天賦預算已滿 is accurate, remaining=%d", remaining)
	}
	if !strings.Contains(asString(out["hint"]), "天賦預算已滿") {
		t.Fatalf("remaining 0 must say 天賦預算已滿, got %#v", out)
	}
	if _, ok := out["frontier"]; ok {
		t.Fatalf("remaining 0 must not attach an in-budget frontier, got %#v", out)
	}
}

func firstNotableBeyondSteps(snap Snapshot, minSteps int) (id, steps int) {
	ensureTreeIndex()
	cands := connectablePassiveCandidates(snap, 80)
	for _, row := range cands {
		s := asInt(row["steps"])
		if s > minSteps && asInt(row["nodeId"]) > 0 {
			return asInt(row["nodeId"]), s
		}
	}
	ok := regularTreeEdgeOK(snap.Ascendancy)
	dist := distancesFromAllocated(snap, ok)
	treeIdxMu.Lock()
	defer treeIdxMu.Unlock()
	if treeByID == nil {
		return 0, 0
	}
	bestID, bestSteps := 0, 0
	for nid, n := range treeByID {
		if n.asc != "" || !nodeIsConnectableHighlight(n) {
			continue
		}
		d, reach := dist[nid]
		if !reach || d <= minSteps {
			continue
		}
		if bestID == 0 || d < bestSteps {
			bestID, bestSteps = nid, d
		}
	}
	return bestID, bestSteps
}

func TestEditPassivesPathExceedingRemainingDoesNotSayBudgetFull(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      12,
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Nodes:      classStart("Mercenary"),
	}
	sess.setSnap(live)
	budget := displayedPassiveBudget(12)
	used := displayedPassiveCount(sess.live())
	remaining := budget - used
	if remaining <= 0 {
		t.Fatalf("lv12 fixture must have remaining points, used=%d budget=%d", used, budget)
	}
	target, need := firstNotableBeyondSteps(sess.live(), remaining)
	if target == 0 || need <= remaining {
		t.Fatalf("need a notable whose path exceeds remaining %d, got id=%d steps=%d", remaining, target, need)
	}
	out := sess.toolEditPassives(map[string]any{"add": []int{target}})
	if hasNode(sess.live(), target) {
		t.Fatalf("must not allocate a %d-step notable on remaining %d, nodes=%v", need, remaining, sess.live().Nodes)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("path-over-remaining is a skip, not a refuse, got %#v", out)
	}
	skipped := asInts(out["skippedDueToBudget"])
	if !hasInt(skipped, target) {
		t.Fatalf("skippedDueToBudget must list %d, got %#v", target, out)
	}
	hint := asString(out["hint"])
	if strings.Contains(hint, "天賦預算已滿") {
		t.Fatalf("remaining %d must never say 天賦預算已滿, got %q", remaining, hint)
	}
	want := fmt.Sprintf("目前 %d/%d，還剩 %d 點，目標最短路徑超出剩餘點數", used, budget, remaining)
	if !strings.Contains(hint, want) {
		t.Fatalf("hint must state remaining vs path cost, want %q got %q", want, hint)
	}
	if asInt(out["passivesRemaining"]) != remaining {
		t.Fatalf("passivesRemaining=%v want %d, got %#v", out["passivesRemaining"], remaining, out)
	}
	frontier := candidateMaps(out["frontier"])
	if len(frontier) == 0 {
		frontier = candidateMaps(out["connectableCandidates"])
	}
	if len(frontier) == 0 {
		t.Fatalf("must attach in-budget frontier candidates, got %#v", out)
	}
	for i, row := range frontier {
		id := asInt(row["nodeId"])
		steps := asInt(row["steps"])
		if id == 0 || id == target {
			t.Fatalf("frontier[%d] must be a reachable in-budget node, got %#v", i, row)
		}
		if steps <= 0 || steps > remaining {
			t.Fatalf("frontier[%d] steps=%d must be 1..%d, got %#v", i, steps, remaining, row)
		}
		if strings.TrimSpace(asString(row["zhTw"])) == "" {
			t.Fatalf("frontier[%d] missing zh-TW name: %#v", i, row)
		}
		if strings.TrimSpace(asString(row["stats"])) == "" {
			t.Fatalf("frontier[%d] missing short stats: %#v", i, row)
		}
	}
}

func mercenaryLv30FullMainNodes() []int {
	budget := displayedPassiveBudget(30)
	raw := walkNormalPassives(50986, budget)
	out := make([]int, 0, len(raw))
	for _, id := range raw {
		if nodeIsAscendancy(id) {
			continue
		}
		out = append(out, id)
		if displayedPassiveCount(Snapshot{ClassName: "Mercenary", Nodes: out}) >= budget {
			break
		}
	}
	return out
}

func TestEditPassivesSkippedAscendancyUsesAscendancyBudgetNotMain(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	ensureTreeIndex()
	nodes := mercenaryLv30FullMainNodes()
	live := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      30,
		ClassName:  "Mercenary",
		Ascendancy: "Gemling Legionnaire",
		Nodes:      nodes,
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 10}}}},
	}
	if got := displayedPassiveCount(live); got != displayedPassiveBudget(30) {
		t.Fatalf("fixture must be 33/33 main passives, got %d/%d nodes=%v", got, displayedPassiveBudget(30), live.Nodes)
	}
	if displayedAscendancyCount(live) != 0 {
		t.Fatalf("fixture must start at 0/2 昇華, got %d", displayedAscendancyCount(live))
	}
	if maxAscendancyForLevel(30) != 2 {
		t.Fatalf("lv30 ascendancy budget want 2, got %d", maxAscendancyForLevel(30))
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(live)
	const (
		integratedEfficiency   = 57819
		thaumaturgicalInfusion = 36728
		essenceOfVirtue        = 11641
	)
	out := sess.toolEditPassives(map[string]any{"add": []int{integratedEfficiency, thaumaturgicalInfusion}})
	if !asBool(out["ok"]) {
		t.Fatalf("over-budget 昇華 is a skip, not a refuse, got %#v", out)
	}
	if hasNode(sess.live(), integratedEfficiency) || hasNode(sess.live(), thaumaturgicalInfusion) {
		t.Fatalf("4-point 昇華 notables must not allocate on remaining 2, nodes=%v", sess.live().Nodes)
	}
	if displayedAscendancyCount(sess.live()) != 0 {
		t.Fatalf("lv30 skip must leave 昇華 0/2, got %d nodes=%v", displayedAscendancyCount(sess.live()), sess.live().Nodes)
	}
	skippedAsc := asInts(out["skippedDueToAscendancyBudget"])
	if !hasInt(skippedAsc, integratedEfficiency) || !hasInt(skippedAsc, thaumaturgicalInfusion) {
		t.Fatalf("skippedDueToAscendancyBudget must list 57819 and 36728, got %#v", out)
	}
	hint := asString(out["hint"])
	if strings.Contains(hint, "天賦預算已滿（") {
		t.Fatalf("full main tree must not report 天賦預算已滿（n/n） for skipped 昇華, got %q", hint)
	}
	if !strings.Contains(hint, "昇華點數目前 0/2") || !strings.Contains(hint, "還剩 2 點") {
		t.Fatalf("hint must report 昇華 0/2 remaining 2, got %q", hint)
	}
	if !strings.Contains(hint, "目標昇華節點最短路徑超出剩餘昇華點數") {
		t.Fatalf("hint must say 昇華 path exceeds remaining, got %q", hint)
	}
	if asInt(out["ascendancyUsed"]) != 0 || asInt(out["ascendancyBudget"]) != 2 || asInt(out["ascendancyRemaining"]) != 2 {
		t.Fatalf("ascendancy used/budget/remaining want 0/2/2, got %#v", out)
	}
	frontier := candidateMaps(out["ascendancyFrontier"])
	if len(frontier) == 0 {
		t.Fatalf("must attach in-budget ascendancyFrontier, got %#v", out)
	}
	foundVirtue := false
	for i, row := range frontier {
		id := asInt(row["nodeId"])
		steps := asInt(row["steps"])
		if id == 0 || steps <= 0 || steps > 2 {
			t.Fatalf("ascendancyFrontier[%d] must be reachable in remaining 2, got %#v", i, row)
		}
		meta, ok := treeNode(id)
		if !ok || !strings.EqualFold(meta.asc, "Gemling Legionnaire") {
			t.Fatalf("ascendancyFrontier[%d] must be Gemling, got %#v meta=%+v", i, row, meta)
		}
		if id == essenceOfVirtue {
			foundVirtue = true
			if !strings.Contains(asString(row["zhTw"]), "結晶美德") {
				t.Fatalf("11641 must be named 結晶美德, got %#v", row)
			}
		}
	}
	if !foundVirtue {
		t.Fatalf("lv30 remaining 2 must list 結晶美德 (11641) in ascendancyFrontier, got %#v", frontier)
	}
}

func TestEditPassivesRemovePrunesDisconnectedAscendancyDownstream(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	ensureTreeIndex()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{
		Name:       "流亡估價師配裝",
		Level:      99,
		ClassName:  "Mercenary",
		Ascendancy: "Gemling Legionnaire",
		Nodes:      append([]int(nil), classStart("Mercenary")...),
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20}}}},
	})
	const (
		essenceOfVirtue     = 11641
		qualitySmall        = 45248
		advancedThaumaturgy = 14429
		travel              = 34882
		ascStart            = 55536
	)
	add := sess.toolEditPassives(map[string]any{"add": []int{advancedThaumaturgy}})
	if !asBool(add["ok"]) {
		t.Fatalf("add 14429 must succeed, got %#v", add)
	}
	live := sess.live()
	for _, id := range []int{ascStart, travel, essenceOfVirtue, qualitySmall, advancedThaumaturgy} {
		if !hasNode(live, id) {
			t.Fatalf("path to 14429 must include %d, nodes=%v add=%#v", id, live.Nodes, add)
		}
	}
	out := sess.toolEditPassives(map[string]any{"remove": []int{essenceOfVirtue}})
	if !asBool(out["ok"]) {
		t.Fatalf("remove 11641 must succeed, got %#v", out)
	}
	after := sess.live()
	if hasNode(after, essenceOfVirtue) {
		t.Fatalf("11641 must be gone, nodes=%v", after.Nodes)
	}
	if hasNode(after, qualitySmall) || hasNode(after, advancedThaumaturgy) {
		t.Fatalf("downstream 45248/14429 must be pruned, nodes=%v out=%#v", after.Nodes, out)
	}
	if !hasNode(after, travel) || !hasNode(after, ascStart) {
		t.Fatalf("upstream 34882 and start 55536 must stay, nodes=%v", after.Nodes)
	}
	pruned := asInts(out["prunedDisconnected"])
	if !hasInt(pruned, qualitySmall) || !hasInt(pruned, advancedThaumaturgy) {
		t.Fatalf("prunedDisconnected must list 45248 and 14429, got %#v", out)
	}
	if ids := allocatedDisconnectedIDs(after); len(ids) > 0 {
		t.Fatalf("tree must be connected after prune, leftover %v nodes=%v", ids, after.Nodes)
	}
}

func TestDisconnectedPassivesAreNoncompliant(t *testing.T) {
	ensureTreeIndex()
	const (
		ascStart            = 55536
		qualitySmall        = 45248
		advancedThaumaturgy = 14429
	)
	snap := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      99,
		ClassName:  "Mercenary",
		Ascendancy: "Gemling Legionnaire",
		Nodes:      []int{50986, ascStart, qualitySmall, advancedThaumaturgy},
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade", Level: 20}}}},
	}
	ids := allocatedDisconnectedIDs(snap)
	if !hasInt(ids, qualitySmall) || !hasInt(ids, advancedThaumaturgy) {
		t.Fatalf("orphan 45248/14429 must be disconnected, got %v", ids)
	}
	if hasInt(ids, ascStart) || hasInt(ids, 50986) {
		t.Fatalf("starts must stay connected, got %v", ids)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out := map[string]any{}
	sess.attachStageFit(out, snap)
	if asBool(out["compliant"]) {
		t.Fatalf("disconnected tree must be compliant=false, got %#v", out)
	}
	got := asInts(out["disconnectedPassives"])
	if !hasInt(got, qualitySmall) || !hasInt(got, advancedThaumaturgy) {
		t.Fatalf("disconnectedPassives=%v want 45248 and 14429, out=%#v", got, out)
	}
	joined := strings.Join(jsonStrings(out["complianceProblems"]), " ")
	if !strings.Contains(joined, "disconnectedPassives") {
		t.Fatalf("complianceProblems must name disconnectedPassives, got %q out=%#v", joined, out)
	}
	dummy := mercenaryGrenadeSnap()
	if extra := allocatedDisconnectedIDs(dummy); len(extra) > 0 {
		t.Fatalf("unknown dummy node ids must not be disconnectedPassives, got %v", extra)
	}
	dummyOut := map[string]any{}
	sess.attachStageFit(dummyOut, dummy)
	if _, ok := dummyOut["disconnectedPassives"]; ok {
		t.Fatalf("dummy ids 100–107 must not set disconnectedPassives, got %#v", dummyOut)
	}
}

func TestEditPassivesNoopAttachesInBudgetFrontier(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	ensureTreeIndex()
	h := NewHub()
	sess := h.ensureMCP()
	start := classStart("Mercenary")
	if len(start) == 0 {
		t.Fatal("need Mercenary class start")
	}
	connected := walkNormalPassives(start[0], 16)
	if len(connected) < 8 {
		t.Fatalf("need a small connected tree, got %v", connected)
	}
	sess.setSnap(Snapshot{
		Name:       "流亡估價師配裝",
		Level:      99,
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Nodes:      append([]int(nil), connected...),
	})
	used := displayedPassiveCount(sess.live())
	budget := displayedPassiveBudget(99)
	if budget-used <= 0 {
		t.Fatalf("fixture must have remaining points, used=%d budget=%d", used, budget)
	}
	out := sess.toolEditPassives(map[string]any{"add": connected})
	if asBool(out["ok"]) || !asBool(out["noop"]) {
		t.Fatalf("re-adding already allocated nodes must be noop, got %#v", out)
	}
	if asInt(out["passivesRemaining"]) != budget-used {
		t.Fatalf("noop must report remaining budget, got %#v", out)
	}
	frontier := candidateMaps(out["frontier"])
	if len(frontier) == 0 {
		frontier = candidateMaps(out["connectableCandidates"])
	}
	if len(frontier) == 0 {
		t.Fatalf("noop with remaining points must attach in-budget frontier, got %#v", out)
	}
	remaining := budget - used
	for i, row := range frontier {
		id := asInt(row["nodeId"])
		steps := asInt(row["steps"])
		if id == 0 || steps <= 0 || steps > remaining {
			t.Fatalf("frontier[%d] must be reachable in remaining %d, got %#v", i, remaining, row)
		}
	}
	if !strings.Contains(asString(out["hint"]), "frontier") {
		t.Fatalf("noop hint must point at frontier, got %#v", out)
	}

	miss := sess.toolEditPassives(map[string]any{"add": []any{"狂熱裁決", "NotARealNotable"}})
	if asBool(miss["ok"]) {
		t.Fatalf("unmatched names must not write, got %#v", miss)
	}
	if asInt(miss["passivesRemaining"]) != remaining {
		t.Fatalf("unmatched names must still attach remaining budget, got %#v", miss)
	}
	if len(candidateMaps(miss["frontier"]))+len(candidateMaps(miss["connectableCandidates"])) == 0 {
		t.Fatalf("unmatched names must attach in-budget frontier, got %#v", miss)
	}
}

func TestPruneDisconnectedKeepsUnknownDummyIDs(t *testing.T) {
	ensureTreeIndex()
	const dummy = 99901
	snap := Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Nodes:      []int{54447, dummy},
	}
	next, pruned := pruneDisconnectedNodes(snap)
	if hasInt(pruned, dummy) || !hasNode(next, dummy) {
		t.Fatalf("unknown dummy ids must be kept, pruned=%v nodes=%v", pruned, next.Nodes)
	}
	if len(allocatedDisconnectedIDs(next)) != 0 {
		t.Fatalf("dummy-only extra ids must not be flagged disconnected, got %v", allocatedDisconnectedIDs(next))
	}
}

func TestEditPassivesAtomicSwapAtFullBudget(t *testing.T) {
	ensureTreeIndex()
	full := turn1StormweaverFullTree(t)
	if got := displayedPassiveCount(full); got != 123 {
		t.Fatalf("setup must be at full 123/123 budget, got %d", got)
	}

	// Find an allocated regular node whose removal (plus any disconnected tail)
	// frees at least 3 regular passive points while leaving the rest connected,
	// and an unallocated connected target (preferring a Jewel Socket) reachable
	// within the freed budget from the post-remove tree.
	var removeID, targetID, freedPoints int
	var expectedPruned []int
	for _, id := range full.Nodes {
		if nodeIsClassStart(id, full.ClassName) || nodeIsAscendancy(id) {
			continue
		}
		trial := withoutNodes(full, []int{id})
		trial, pruned := pruneDisconnectedNodes(trial)
		freed := displayedPassiveCount(full) - displayedPassiveCount(trial)
		if freed < 3 || freed > 25 {
			continue
		}
		candidates := inBudgetFrontier(trial, freed, 32)
		if len(candidates) == 0 {
			continue
		}
		chosen := 0
		for _, c := range candidates {
			cid := asInt(c["nodeId"])
			if cid != 0 && !hasNode(full, cid) {
				if strings.EqualFold(asString(c["kind"]), "jewel") || strings.Contains(strings.ToLower(asString(c["name"])), "jewel") {
					chosen = cid
					break
				}
				if chosen == 0 {
					chosen = cid
				}
			}
		}
		if chosen != 0 {
			removeID = id
			targetID = chosen
			freedPoints = freed
			expectedPruned = pruned
			break
		}
	}
	if removeID == 0 || targetID == 0 {
		t.Fatal("could not find a full-budget swap pair (remove + reachable unallocated target)")
	}

	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(full)
	out := sess.toolEditPassives(map[string]any{
		"remove": []int{removeID},
		"add":    []int{targetID},
	})
	if !asBool(out["ok"]) || !asBool(out["changed"]) {
		t.Fatalf("atomic swap at 123/123 must succeed and change tree, got %#v", out)
	}
	if skipped := asInts(out["skippedDueToBudget"]); len(skipped) > 0 {
		t.Fatalf("atomic swap must not skip target %d due to budget (freed %d), got skipped=%v out=%#v", targetID, freedPoints, skipped, out)
	}
	after := sess.live()
	if !hasNode(after, targetID) {
		t.Fatalf("target %d must be allocated after atomic swap, nodes=%v", targetID, after.Nodes)
	}
	if hasNode(after, removeID) {
		t.Fatalf("removed node %d must not remain allocated, nodes=%v", removeID, after.Nodes)
	}
	if used := displayedPassiveCount(after); used > 123 {
		t.Fatalf("atomic swap must respect 123 passive budget, got %d", used)
	}
	if disc := allocatedDisconnectedIDs(after); len(disc) > 0 {
		t.Fatalf("atomic swap must leave connected tree, disconnected=%v", disc)
	}
	// Any pruned node that wasn't reconnected along the new add path must be reported.
	reportedPruned := asInts(out["prunedDisconnected"])
	for _, pid := range expectedPruned {
		if !hasNode(after, pid) && !hasInt(reportedPruned, pid) {
			t.Fatalf("pruned downstream node %d missing from prunedDisconnected=%v", pid, reportedPruned)
		}
	}
}

func TestEditPassivesAtomicAscendancySwapAtFullCap(t *testing.T) {
	ensureTreeIndex()
	full := turn1StormweaverFullTree(t)
	if got := displayedAscendancyCount(full); got != 8 {
		t.Fatalf("setup must be at full 8/8 ascendancy cap, got %d", got)
	}
	allAsc := ascendancyNodeIDs("Stormweaver", true)
	var unalloc int
	for _, id := range allAsc {
		if !hasNode(full, id) {
			unalloc = id
			break
		}
	}
	if unalloc == 0 {
		t.Skip("Stormweaver has no extra unallocated ascendancy nodes in tree")
	}
	var removeAsc int
	for _, id := range ascendancyIDsExcept(full, nil) {
		if nodeIsFreeAscendancyStart(id) {
			continue
		}
		trial := withoutNodes(full, []int{id})
		trial, _ = pruneDisconnectedNodes(trial)
		freed := 8 - displayedAscendancyCount(trial)
		if freed <= 0 {
			continue
		}
		for _, c := range inBudgetAscendancyFrontier(trial, freed, 16) {
			if asInt(c["nodeId"]) == unalloc {
				removeAsc = id
				break
			}
		}
		if removeAsc != 0 {
			break
		}
	}
	if removeAsc == 0 {
		t.Skip("no single-remove ascendancy swap pair reaches unallocated node")
	}

	next, _, skipped, _ := applyChosenPassivesReport(full, nil, []int{unalloc}, []int{removeAsc})
	if len(skipped) > 0 {
		t.Fatalf("atomic ascendancy swap must not skip %d, skipped=%v", unalloc, skipped)
	}
	if !hasNode(next, unalloc) || hasNode(next, removeAsc) {
		t.Fatalf("atomic ascendancy swap failed: has(%d)=%v has(%d)=%v", unalloc, hasNode(next, unalloc), removeAsc, hasNode(next, removeAsc))
	}
	if got := displayedAscendancyCount(next); got > 8 {
		t.Fatalf("ascendancy cap exceeded: %d/8", got)
	}
	if disc := allocatedDisconnectedIDs(next); len(disc) > 0 {
		t.Fatalf("ascendancy swap left disconnected nodes: %v", disc)
	}
}
