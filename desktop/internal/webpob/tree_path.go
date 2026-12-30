package webpob

import (
	"strings"
)

const maxPassiveMatches = 18

// connectPassiveTargets allocates each model-chosen node the way WebPoB
// click-to-allocate does: shortest path from the currently allocated tree.
// Regular targets path from the class start / allocated regular nodes.
// Ascendancy targets path from that ascendancy's start. Unknown or
// other-ascendancy IDs are skipped (not inserted disconnected).
func connectPassiveTargets(snap Snapshot, targets []int) Snapshot {
	if len(targets) == 0 {
		return cloneSnap(snap)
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
			continue
		}
		out = withNodes(out, path)
		remainingReg -= paid
	}
	return out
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
