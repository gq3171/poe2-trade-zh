package webpob

import (
	"sort"
	"strconv"
	"strings"
)

func isTreeDescKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "passive", "passives", "tree", "ascendancy", "ascend":
		return true
	default:
		return false
	}
}

func searchTreeMatches(query, kind, currentAsc string, limit int) []*GemInfo {
	query = strings.TrimSpace(query)
	if query == "" || limit <= 0 {
		return nil
	}
	ensureContentCatalog()
	q := strings.ToLower(query)
	kind = strings.ToLower(strings.TrimSpace(kind))
	var pool []*GemInfo
	switch kind {
	case "ascendancy", "ascend":
		pool = allAscendancies()
	default:
		pool = append([]*GemInfo{}, allPassives()...)
		pool = append(pool, allAscendancies()...)
	}
	type scored struct {
		g     *GemInfo
		score int
	}
	var hit []scored
	seen := map[int]bool{}
	for _, g := range pool {
		if g == nil || g.NodeID == 0 || seen[g.NodeID] {
			continue
		}
		if !nodeMatchesQuery(g, q) {
			continue
		}
		seen[g.NodeID] = true
		hit = append(hit, scored{g: g, score: nodeSearchScore(g, q, currentAsc)})
	}
	sort.SliceStable(hit, func(i, j int) bool {
		if hit[i].score != hit[j].score {
			return hit[i].score > hit[j].score
		}
		return hit[i].g.NodeID < hit[j].g.NodeID
	})
	if len(hit) > limit {
		hit = hit[:limit]
	}
	out := make([]*GemInfo, 0, len(hit))
	for _, h := range hit {
		out = append(out, h.g)
	}
	return out
}

func nodeMatchesQuery(g *GemInfo, q string) bool {
	if g == nil || q == "" {
		return false
	}
	if strconv.Itoa(g.NodeID) == q {
		return true
	}
	for _, s := range []string{g.En, g.Zh, g.ZhTw, g.Desc, g.DescZhTw, g.Ascendancy} {
		if s != "" && strings.Contains(strings.ToLower(s), q) {
			return true
		}
	}
	return false
}

func nodeSearchScore(g *GemInfo, q, currentAsc string) int {
	if g == nil {
		return 0
	}
	score := 0
	en := strings.ToLower(strings.TrimSpace(g.En))
	tw := strings.ToLower(strings.TrimSpace(g.ZhTw))
	if en == q || tw == q {
		score += 25
	}
	if strings.Contains(en, q) {
		score += 15
	}
	if tw != en && strings.Contains(tw, q) {
		score += 15
	}
	if strings.Contains(strings.ToLower(g.Desc), q) {
		score += 8
	}
	if strings.Contains(strings.ToLower(g.DescZhTw), q) {
		score += 8
	}
	switch strings.ToLower(g.Cat) {
	case "keystone":
		score += 90
	case "notable":
		score += 70
	default:
		score += 5
	}
	if g.Kind == KindAscendancy {
		if currentAsc != "" && strings.EqualFold(g.Ascendancy, currentAsc) {
			score += 40
			if strings.EqualFold(g.Cat, "notable") {
				score += 20
			}
		} else if currentAsc != "" {
			score -= 50
		}
	}
	return score
}

func treeMatchRecord(g *GemInfo) map[string]any {
	if g == nil {
		return nil
	}
	return map[string]any{
		"nodeId":     g.NodeID,
		"name":       g.En,
		"zhTw":       scrubForbidden(g.ZhTw),
		"cat":        g.Cat,
		"ascendancy": g.Ascendancy,
		"descZhTw":   scrubForbidden(g.DescZhTw),
		"kind":       g.Kind,
	}
}
