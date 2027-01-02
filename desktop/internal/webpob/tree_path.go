package webpob

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxPassiveMatches = 18

// connectPassiveTargets allocates each model-chosen node the way WebPoB
// click-to-allocate does: shortest path from the currently allocated tree.
// Regular targets path from the class start / allocated regular nodes.
// Ascendancy targets path from that ascendancy's start. Unknown or
// other-ascendancy IDs are skipped (not inserted disconnected).
func connectPassiveTargets(snap Snapshot, targets []int) Snapshot {
	next, _ := connectPassiveTargetsReport(snap, targets)
	return next
}

func connectPassiveTargetsReport(snap Snapshot, targets []int) (Snapshot, []int) {
	if len(targets) == 0 {
		return cloneSnap(snap), nil
	}
	ensureTreeIndex()
	out := cloneSnap(snap)
	for _, id := range classStart(out.ClassName) {
		out = withNodes(out, []int{id})
	}
	budget := displayedPassiveBudget(out.Level)
	if budget < 0 {
		budget = 0
	}
	remainingReg := budget - displayedPassiveCount(out)
	remainingAsc := maxAscendancyForLevel(out.Level) - displayedAscendancyCount(out)
	if remainingAsc < 0 {
		remainingAsc = 0
	}
	var skipped []int
	seenTarget := map[int]bool{}
	for _, t := range targets {
		if t == 0 || seenTarget[t] {
			continue
		}
		seenTarget[t] = true
		if hasNode(out, t) {
			continue
		}
		meta, ok := treeNode(t)
		if !ok {
			continue
		}
		if meta.asc != "" {
			if out.Ascendancy != "" && !strings.EqualFold(meta.asc, out.Ascendancy) {
				continue
			}
			start := ascendancyStartID(meta.asc)
			if start != 0 && !hasNode(out, start) {
				out = withNodes(out, []int{start})
			}
			path := shortestPathFromAllocated(out, t, func(n treeNodeMeta) bool {
				return strings.EqualFold(n.asc, meta.asc)
			})
			if len(path) == 0 {
				continue
			}
			paid := 0
			for _, id := range path {
				if hasNode(out, id) {
					continue
				}
				if !nodeIsFreeAscendancyStart(id) {
					paid++
				}
			}
			if paid > remainingAsc {
				skipped = append(skipped, t)
				continue
			}
			out = withNodes(out, path)
			remainingAsc -= paid
			continue
		}
		if nodeForeignAscendancy(t, out.Ascendancy) {
			continue
		}
		path := shortestPathFromAllocated(out, t, func(n treeNodeMeta) bool {
			if n.asc != "" {
				return false
			}
			if n.unlockAsc != "" && !strings.EqualFold(n.unlockAsc, out.Ascendancy) {
				return false
			}
			return true
		})
		if len(path) == 0 {
			continue
		}
		paid := 0
		for _, id := range path {
			if hasNode(out, id) {
				continue
			}
			if nodeIsClassStart(id, out.ClassName) {
				continue
			}
			paid++
		}
		if paid > remainingReg {
			skipped = append(skipped, t)
			continue
		}
		out = withNodes(out, path)
		remainingReg -= paid
	}
	return out, skipped
}

func ascendancyStartID(asc string) int {
	asc = strings.TrimSpace(asc)
	if asc == "" {
		return 0
	}
	for _, id := range ascendancyNodeIDs(asc, false) {
		if nodeIsFreeAscendancyStart(id) {
			return id
		}
	}
	return 0
}

func shortestPathFromAllocated(snap Snapshot, target int, edgeOK func(treeNodeMeta) bool) []int {
	ensureTreeIndex()
	treeIdxMu.Lock()
	defer treeIdxMu.Unlock()
	if treeByID == nil {
		return nil
	}
	if _, ok := treeByID[target]; !ok {
		return nil
	}
	sources := map[int]bool{}
	for _, id := range snap.Nodes {
		n, ok := treeByID[id]
		if !ok || !edgeOK(n) {
			continue
		}
		sources[id] = true
	}
	if sources[target] {
		return []int{target}
	}
	if len(sources) == 0 {
		return nil
	}
	q := make([]int, 0, 64)
	prev := map[int]int{}
	seen := map[int]bool{}
	for id := range sources {
		seen[id] = true
		prev[id] = -1
		q = append(q, id)
	}
	found := false
	for len(q) > 0 {
		id := q[0]
		q = q[1:]
		n := treeByID[id]
		for _, nb := range n.adj {
			if seen[nb] {
				continue
			}
			nn, ok := treeByID[nb]
			if !ok || !edgeOK(nn) {
				continue
			}
			seen[nb] = true
			prev[nb] = id
			if nb == target {
				found = true
				q = q[:0]
				break
			}
			q = append(q, nb)
		}
	}
	if !found {
		return nil
	}
	var path []int
	for id := target; id != -1; id = prev[id] {
		path = append(path, id)
		if sources[id] {
			break
		}
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path
}

func queryLooksLikeJewelSocket(query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return false
	}
	if strings.Contains(q, "jewel socket") || strings.Contains(q, "jewelsocket") {
		return true
	}
	return strings.Contains(query, "珠寶孔") || strings.Contains(query, "珠寶插槽") || strings.Contains(query, "珠宝孔")
}

func allJewelSocketIDs() []int {
	ensureTreeIndex()
	treeIdxMu.Lock()
	defer treeIdxMu.Unlock()
	var out []int
	for id, n := range treeByID {
		if n.asc != "" {
			continue
		}
		if n.kind == "J" || strings.EqualFold(strings.TrimSpace(n.en), "Jewel Socket") {
			out = append(out, id)
		}
	}
	sort.Ints(out)
	return out
}

func regularTreeEdgeOK(ascendancy string) func(treeNodeMeta) bool {
	return func(n treeNodeMeta) bool {
		if n.asc != "" {
			return false
		}
		if n.unlockAsc != "" && !strings.EqualFold(n.unlockAsc, ascendancy) {
			return false
		}
		return true
	}
}

func nearestReachableJewelSockets(snap Snapshot, limit int) []map[string]any {
	if limit <= 0 {
		limit = 3
	}
	ids := allJewelSocketIDs()
	if len(ids) == 0 {
		return nil
	}
	allocated := map[int]bool{}
	for _, id := range snap.Nodes {
		allocated[id] = true
	}
	type hit struct {
		id   int
		paid int
		path []int
	}
	var hits []hit
	ok := regularTreeEdgeOK(snap.Ascendancy)
	for _, id := range ids {
		if allocated[id] {
			continue
		}
		path := shortestPathFromAllocated(snap, id, ok)
		if len(path) == 0 {
			continue
		}
		paid := 0
		for _, n := range path {
			if allocated[n] || nodeIsClassStart(n, snap.ClassName) {
				continue
			}
			paid++
		}
		hits = append(hits, hit{id: id, paid: paid, path: append([]int(nil), path...)})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].paid != hits[j].paid {
			return hits[i].paid < hits[j].paid
		}
		return hits[i].id < hits[j].id
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		out = append(out, map[string]any{
			"nodeId":          h.id,
			"path":            h.path,
			"add":             h.path,
			"nodesToAllocate": h.paid,
			"zhTw":            "珠寶孔",
			"en":              "Jewel Socket",
		})
	}
	return out
}

const connectableCandidateLimit = 12

func classifyRequestedPassiveIDs(snap Snapshot, ids []int) (unknown, disconnected []int) {
	ensureTreeIndex()
	allocated := map[int]bool{}
	for _, id := range snap.Nodes {
		allocated[id] = true
	}
	seen := map[int]bool{}
	ok := regularTreeEdgeOK(snap.Ascendancy)
	for _, id := range ids {
		if id == 0 || seen[id] || allocated[id] {
			continue
		}
		seen[id] = true
		meta, exists := treeNode(id)
		if !exists {
			unknown = append(unknown, id)
			continue
		}
		if nodeForeignAscendancy(id, snap.Ascendancy) {
			continue
		}
		if meta.asc != "" {
			path := shortestPathFromAllocated(snap, id, func(n treeNodeMeta) bool {
				return strings.EqualFold(n.asc, meta.asc)
			})
			if len(path) == 0 {
				disconnected = append(disconnected, id)
			}
			continue
		}
		path := shortestPathFromAllocated(snap, id, ok)
		if len(path) == 0 {
			disconnected = append(disconnected, id)
		}
	}
	sort.Ints(unknown)
	sort.Ints(disconnected)
	return unknown, disconnected
}

func nodeIsConnectableHighlight(n treeNodeMeta) bool {
	if n.asc != "" {
		return false
	}
	if n.kind == "n" || n.kind == "K" || n.kind == "J" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(n.en), "Jewel Socket")
}

func nodeIsConnectableAscendancyHighlight(n treeNodeMeta, ascendancy string) bool {
	if strings.TrimSpace(ascendancy) == "" || n.asc == "" {
		return false
	}
	if !strings.EqualFold(n.asc, ascendancy) {
		return false
	}
	return n.kind == "n" || n.kind == "K"
}

const connectableAscendancyLimit = 8

func connectableAscendancyCandidates(snap Snapshot, limit int) []map[string]any {
	asc := strings.TrimSpace(snap.Ascendancy)
	if asc == "" {
		return nil
	}
	if limit <= 0 {
		limit = connectableAscendancyLimit
	}
	ensureTreeIndex()
	allocated := map[int]bool{}
	for _, id := range snap.Nodes {
		allocated[id] = true
	}
	edgeOK := func(n treeNodeMeta) bool {
		return strings.EqualFold(n.asc, asc)
	}
	seed := cloneSnap(snap)
	if start := ascendancyStartID(asc); start != 0 && !allocated[start] {
		seed = withNodes(seed, []int{start})
		allocated[start] = true
	}
	dist := distancesFromAllocated(seed, edgeOK)
	treeIdxMu.Lock()
	var hits []connectableHit
	if treeByID != nil {
		for id, n := range treeByID {
			if allocated[id] || !nodeIsConnectableAscendancyHighlight(n, asc) {
				continue
			}
			if strings.Contains(n.sid, "Start") {
				continue
			}
			d, reach := dist[id]
			if !reach || d <= 0 {
				continue
			}
			hits = append(hits, connectableHit{
				id:    id,
				steps: d,
				kind:  n.kind,
				en:    n.en,
				st:    append([]string(nil), n.st...),
			})
		}
	}
	treeIdxMu.Unlock()
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].steps != hits[j].steps {
			return hits[i].steps < hits[j].steps
		}
		pi, pj := highlightPriority(hits[i].kind, hits[i].en), highlightPriority(hits[j].kind, hits[j].en)
		if pi != pj {
			return pi < pj
		}
		return hits[i].id < hits[j].id
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		row := map[string]any{
			"nodeId": h.id,
			"steps":  h.steps,
			"cat":    highlightCat(h.kind, h.en),
		}
		zh, stats := highlightNameAndStats(h)
		if zh != "" {
			row["zhTw"] = zh
		}
		if h.en != "" {
			row["en"] = h.en
		}
		if stats != "" {
			row["stats"] = stats
		}
		out = append(out, row)
	}
	return out
}

func distancesFromAllocated(snap Snapshot, edgeOK func(treeNodeMeta) bool) map[int]int {
	ensureTreeIndex()
	// classStart reads classStartIDs under treeIdxMu, so resolve the class
	// start before taking the lock below.
	starts := classStart(snap.ClassName)
	treeIdxMu.Lock()
	defer treeIdxMu.Unlock()
	dist := map[int]int{}
	if treeByID == nil {
		return dist
	}
	q := make([]int, 0, 64)
	for _, id := range snap.Nodes {
		n, ok := treeByID[id]
		if !ok || !edgeOK(n) {
			continue
		}
		if _, seen := dist[id]; seen {
			continue
		}
		dist[id] = 0
		q = append(q, id)
	}
	if len(q) == 0 {
		for _, id := range starts {
			n, ok := treeByID[id]
			if !ok || !edgeOK(n) {
				continue
			}
			if _, seen := dist[id]; seen {
				continue
			}
			dist[id] = 0
			q = append(q, id)
		}
	}
	for len(q) > 0 {
		id := q[0]
		q = q[1:]
		n := treeByID[id]
		d := dist[id]
		for _, nb := range n.adj {
			if _, seen := dist[nb]; seen {
				continue
			}
			nn, ok := treeByID[nb]
			if !ok || !edgeOK(nn) {
				continue
			}
			dist[nb] = d + 1
			q = append(q, nb)
		}
	}
	return dist
}

type connectableHit struct {
	id    int
	steps int
	kind  string
	en    string
	st    []string
}

func reachableAllocatedNodeSet(snap Snapshot) (reached map[int]bool, checkReg, checkAsc bool) {
	ensureTreeIndex()
	allocated := map[int]bool{}
	for _, id := range snap.Nodes {
		if id != 0 {
			allocated[id] = true
		}
	}
	reached = map[int]bool{}
	walk := func(seeds []int, edgeOK func(treeNodeMeta) bool) {
		q := make([]int, 0, len(seeds)+8)
		seen := map[int]bool{}
		for _, id := range seeds {
			if id == 0 || seen[id] || !allocated[id] {
				continue
			}
			if _, ok := treeNode(id); !ok {
				continue
			}
			seen[id] = true
			reached[id] = true
			q = append(q, id)
		}
		for len(q) > 0 {
			id := q[0]
			q = q[1:]
			n, ok := treeNode(id)
			if !ok {
				continue
			}
			for _, nb := range n.adj {
				if seen[nb] || !allocated[nb] {
					continue
				}
				nn, ok := treeNode(nb)
				if !ok || !edgeOK(nn) {
					continue
				}
				seen[nb] = true
				reached[nb] = true
				q = append(q, nb)
			}
		}
	}
	var classSeeds []int
	for _, id := range classStart(snap.ClassName) {
		if allocated[id] {
			classSeeds = append(classSeeds, id)
		}
	}
	if len(classSeeds) > 0 {
		checkReg = true
		walk(classSeeds, regularTreeEdgeOK(snap.Ascendancy))
	}
	if asc := strings.TrimSpace(snap.Ascendancy); asc != "" {
		if start := ascendancyStartID(asc); start != 0 && allocated[start] {
			checkAsc = true
			walk([]int{start}, func(n treeNodeMeta) bool {
				return strings.EqualFold(n.asc, asc)
			})
		}
	}
	return reached, checkReg, checkAsc
}

func allocatedDisconnectedIDs(snap Snapshot) []int {
	reached, checkReg, checkAsc := reachableAllocatedNodeSet(snap)
	if !checkReg && !checkAsc {
		return nil
	}
	seen := map[int]bool{}
	var out []int
	for _, id := range snap.Nodes {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		n, ok := treeNode(id)
		if !ok {
			continue
		}
		if n.asc != "" {
			if snap.Ascendancy != "" && !strings.EqualFold(n.asc, snap.Ascendancy) {
				continue
			}
			if !checkAsc {
				continue
			}
		} else if !checkReg {
			continue
		}
		if reached[id] {
			continue
		}
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

func pruneDisconnectedNodes(snap Snapshot) (Snapshot, []int) {
	pruned := allocatedDisconnectedIDs(snap)
	if len(pruned) == 0 {
		return cloneSnap(snap), nil
	}
	return withoutNodes(snap, pruned), pruned
}

func inBudgetAscendancyFrontier(snap Snapshot, remaining, limit int) []map[string]any {
	if remaining <= 0 {
		return nil
	}
	if limit <= 0 {
		limit = connectableAscendancyLimit
	}
	raw := connectableAscendancyCandidates(snap, 32)
	out := make([]map[string]any, 0, limit)
	seen := make(map[int]bool, limit)
	for _, row := range raw {
		id := asInt(row["nodeId"])
		steps := asInt(row["steps"])
		if id <= 0 || seen[id] || steps <= 0 || steps > remaining {
			continue
		}
		seen[id] = true
		out = append(out, row)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// inBudgetFrontier returns connectable notables/keystones/sockets whose
// shortest path from the current tree costs at most remaining passive points.
func inBudgetFrontier(snap Snapshot, remaining, limit int) []map[string]any {
	if remaining <= 0 {
		return nil
	}
	if limit <= 0 {
		limit = connectableCandidateLimit
	}
	raw := connectablePassiveCandidates(snap, 64)
	out := make([]map[string]any, 0, limit)
	seen := make(map[int]bool, limit)
	for _, row := range raw {
		id := asInt(row["nodeId"])
		steps := asInt(row["steps"])
		if id <= 0 || seen[id] || steps <= 0 || steps > remaining {
			continue
		}
		seen[id] = true
		out = append(out, row)
		if len(out) >= limit {
			break
		}
	}
	if len(out) == 0 {
		// No notable/keystone/socket is affordable within the remaining points
		// (typically 1-2 points left). Fall back to the adjacent connectable
		// nodes themselves (small passives, attribute travel nodes, ...) so the
		// frontier is never empty while points remain and a node can be reached.
		return adjacentInBudgetFrontier(snap, remaining, limit)
	}
	return out
}

// adjacentInBudgetFrontier lists unallocated regular-tree nodes reachable from
// the allocated tree within remaining points, nearest first. Unlike
// connectablePassiveCandidates it does not filter to highlights.
func adjacentInBudgetFrontier(snap Snapshot, remaining, limit int) []map[string]any {
	if remaining <= 0 {
		return nil
	}
	if limit <= 0 {
		limit = connectableCandidateLimit
	}
	ensureTreeIndex()
	allocated := map[int]bool{}
	for _, id := range snap.Nodes {
		allocated[id] = true
	}
	ok := regularTreeEdgeOK(snap.Ascendancy)
	dist := distancesFromAllocated(snap, ok)
	treeIdxMu.Lock()
	var hits []connectableHit
	if treeByID != nil {
		for id, n := range treeByID {
			if allocated[id] || n.asc != "" || n.kind == "S" || !ok(n) {
				continue
			}
			d, reach := dist[id]
			if !reach || d <= 0 || d > remaining {
				continue
			}
			hits = append(hits, connectableHit{
				id:    id,
				steps: d,
				kind:  n.kind,
				en:    n.en,
				st:    append([]string(nil), n.st...),
			})
		}
	}
	treeIdxMu.Unlock()
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].steps != hits[j].steps {
			return hits[i].steps < hits[j].steps
		}
		pi, pj := highlightPriority(hits[i].kind, hits[i].en), highlightPriority(hits[j].kind, hits[j].en)
		if pi != pj {
			return pi < pj
		}
		return hits[i].id < hits[j].id
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		row := map[string]any{
			"nodeId": h.id,
			"steps":  h.steps,
			"cat":    highlightCat(h.kind, h.en),
		}
		zh, stats := highlightNameAndStats(h)
		if zh == "" {
			zh = stats
		}
		if stats == "" {
			stats = zh
		}
		if zh != "" {
			row["zhTw"] = zh
		}
		if h.en != "" {
			row["en"] = h.en
		}
		if stats != "" {
			row["stats"] = stats
		}
		out = append(out, row)
	}
	return out
}

func connectablePassiveCandidates(snap Snapshot, limit int) []map[string]any {
	if limit <= 0 {
		limit = connectableCandidateLimit
	}
	ensureTreeIndex()
	allocated := map[int]bool{}
	for _, id := range snap.Nodes {
		allocated[id] = true
	}
	ok := regularTreeEdgeOK(snap.Ascendancy)
	dist := distancesFromAllocated(snap, ok)
	treeIdxMu.Lock()
	var hits []connectableHit
	if treeByID != nil {
		for id, n := range treeByID {
			if allocated[id] || !nodeIsConnectableHighlight(n) {
				continue
			}
			d, reach := dist[id]
			if !reach || d <= 0 {
				continue
			}
			hits = append(hits, connectableHit{
				id:    id,
				steps: d,
				kind:  n.kind,
				en:    n.en,
				st:    append([]string(nil), n.st...),
			})
		}
	}
	treeIdxMu.Unlock()
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].steps != hits[j].steps {
			return hits[i].steps < hits[j].steps
		}
		pi, pj := highlightPriority(hits[i].kind, hits[i].en), highlightPriority(hits[j].kind, hits[j].en)
		if pi != pj {
			return pi < pj
		}
		return hits[i].id < hits[j].id
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		row := map[string]any{
			"nodeId": h.id,
			"steps":  h.steps,
			"cat":    highlightCat(h.kind, h.en),
		}
		zh, stats := highlightNameAndStats(h)
		if zh != "" {
			row["zhTw"] = zh
		}
		if h.en != "" {
			row["en"] = h.en
		}
		if stats != "" {
			row["stats"] = stats
		}
		out = append(out, row)
	}
	return out
}

func highlightPriority(kind, en string) int {
	switch {
	case kind == "K":
		return 0
	case kind == "n":
		return 1
	case kind == "J" || strings.EqualFold(strings.TrimSpace(en), "Jewel Socket"):
		return 2
	default:
		return 3
	}
}

func highlightCat(kind, en string) string {
	switch {
	case kind == "K":
		return "keystone"
	case kind == "n":
		return "notable"
	case kind == "J" || strings.EqualFold(strings.TrimSpace(en), "Jewel Socket"):
		return "socket"
	default:
		return "passive"
	}
}

func highlightNameAndStats(h connectableHit) (zhTw, stats string) {
	if strings.EqualFold(strings.TrimSpace(h.en), "Jewel Socket") || h.kind == "J" {
		return "珠寶孔", "珠寶孔"
	}
	if g := LookupDescribed(strconv.Itoa(h.id)); g != nil {
		zhTw = strings.TrimSpace(g.ZhTw)
		if zhTw == "" {
			zhTw = strings.TrimSpace(g.En)
		}
		stats = strings.TrimSpace(g.DescZhTw)
		if stats == "" {
			stats = strings.TrimSpace(g.Desc)
		}
	}
	if zhTw == "" {
		zhTw = tradify(strings.TrimSpace(h.en))
	}
	if stats == "" && len(h.st) > 0 {
		stats = tradify(strings.TrimSpace(h.st[0]))
	}
	if i := strings.IndexAny(stats, "\n"); i >= 0 {
		stats = stats[:i]
	}
	return clipRunes(zhTw, 24), clipRunes(tradify(stats), 48)
}

func clipRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	if n <= 0 || s == "" {
		return s
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
