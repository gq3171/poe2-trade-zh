package webpob

import (
	"sort"
	"strconv"
	"strings"
)

const maxClosestCatalogMatches = 5

type catalogName struct {
	label  string
	family string
	tier   int
}

func closestCatalogNames(query string, limit int) []string {
	query = strings.TrimSpace(query)
	if query == "" || limit <= 0 {
		return nil
	}
	qFam, qTier := parseNameTier(query)
	cands := catalogNameCandidates(hasCJK(query))
	type scored struct {
		label string
		score int
	}
	var ranked []scored
	seen := map[string]bool{}
	for _, c := range cands {
		key := strings.ToLower(c.label)
		if key == "" || seen[key] || strings.EqualFold(c.label, query) {
			continue
		}
		score := catalogNameScore(query, qFam, qTier, c)
		if score < 0 {
			continue
		}
		seen[key] = true
		ranked = append(ranked, scored{label: c.label, score: score})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score < ranked[j].score
		}
		return ranked[i].label < ranked[j].label
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	out := make([]string, 0, len(ranked))
	for _, r := range ranked {
		out = append(out, r.label)
	}
	return out
}

func catalogFamilyCeiling(query string) (highest string, queryAbove bool) {
	query = strings.TrimSpace(query)
	qFam, qTier := parseNameTier(query)
	if qFam == "" || qTier <= 0 {
		return "", false
	}
	maxTier := 0
	for _, c := range catalogNameCandidates(hasCJK(query)) {
		if !strings.EqualFold(c.family, qFam) || c.tier <= 0 {
			continue
		}
		if c.tier > maxTier {
			maxTier = c.tier
			highest = c.label
		}
	}
	if highest == "" {
		return "", false
	}
	return highest, qTier > maxTier
}

func catalogNameCandidates(preferTW bool) []catalogName {
	var out []catalogName
	seen := map[string]bool{}
	add := func(label string) {
		label = strings.TrimSpace(label)
		if label == "" {
			return
		}
		key := strings.ToLower(label)
		if seen[key] {
			return
		}
		seen[key] = true
		fam, tier := parseNameTier(label)
		out = append(out, catalogName{label: label, family: fam, tier: tier})
	}
	pick := func(en, zhTw string) {
		if preferTW && strings.TrimSpace(zhTw) != "" {
			add(zhTw)
			return
		}
		if strings.TrimSpace(en) != "" {
			add(en)
			return
		}
		add(zhTw)
	}
	for _, g := range allGems() {
		if g == nil {
			continue
		}
		pick(g.En, g.ZhTw)
	}
	return out
}

func catalogNameScore(query, qFam string, qTier int, c catalogName) int {
	if strings.EqualFold(c.family, qFam) && qFam != "" && c.tier > 0 && qTier > 0 {
		d := c.tier - qTier
		if d < 0 {
			d = -d
		}
		return d
	}
	dist := levenshteinFold(query, c.label)
	if dist > 12 && dist > len(query)/2+3 {
		return -1
	}
	return 100 + dist
}

func parseNameTier(name string) (family string, tier int) {
	name = strings.TrimSpace(name)
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return "", 0
	}
	if len(parts) == 1 {
		return name, 0
	}
	last := parts[len(parts)-1]
	if n, ok := romanToInt(last); ok {
		return strings.Join(parts[:len(parts)-1], " "), n
	}
	if n, err := strconv.Atoi(last); err == nil && n > 0 {
		return strings.Join(parts[:len(parts)-1], " "), n
	}
	return name, 0
}

func romanToInt(s string) (int, bool) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		switch r {
		case 'I', 'V', 'X', 'L', 'C', 'D', 'M':
		default:
			return 0, false
		}
	}
	vals := map[rune]int{'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100, 'D': 500, 'M': 1000}
	n := 0
	prev := 0
	for i := len(s) - 1; i >= 0; i-- {
		v := vals[rune(s[i])]
		if v < prev {
			n -= v
		} else {
			n += v
			prev = v
		}
	}
	return n, n > 0
}

func levenshteinFold(a, b string) int {
	ar := []rune(strings.ToLower(strings.TrimSpace(a)))
	br := []rune(strings.ToLower(strings.TrimSpace(b)))
	if len(ar) == 0 {
		return len(br)
	}
	if len(br) == 0 {
		return len(ar)
	}
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			ins := cur[j-1] + 1
			del := prev[j] + 1
			sub := prev[j-1] + cost
			cur[j] = ins
			if del < cur[j] {
				cur[j] = del
			}
			if sub < cur[j] {
				cur[j] = sub
			}
		}
		prev, cur = cur, prev
	}
	return prev[len(br)]
}
