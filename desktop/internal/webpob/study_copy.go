package webpob

import "strings"

func (h *Hub) rememberStudy(samples []map[string]any) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.lastStudy = append([]map[string]any(nil), samples...)
	h.mu.Unlock()
}

func (h *Hub) studySamples() []map[string]any {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]map[string]any(nil), h.lastStudy...)
}

func (s *MCPSession) rememberStudyFrom(out map[string]any) {
	if s == nil || s.hub == nil || out == nil {
		return
	}
	s.hub.rememberStudy(studyRows(out["samples"]))
}

func studyRows(v any) []map[string]any {
	switch t := v.(type) {
	case []map[string]any:
		return append([]map[string]any(nil), t...)
	case []any:
		out := make([]map[string]any, 0, len(t))
		for _, x := range t {
			if m, ok := x.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	default:
		return nil
	}
}

func gemMatchKey(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if g := LookupGem(name); g != nil {
		if strings.TrimSpace(g.En) != "" {
			return strings.ToLower(strings.TrimSpace(g.En))
		}
		return strings.ToLower(strings.TrimSpace(g.ID))
	}
	return strings.ToLower(name)
}

func mainGroupSupportKeys(snap Snapshot) []string {
	idx := mainSkillGroupIndex(snap)
	if idx < 0 || idx >= len(snap.Skills) {
		return nil
	}
	var out []string
	for _, g := range snap.Skills[idx].Gems {
		if !isSupportGem(g) {
			continue
		}
		key := gemMatchKey(g.SkillID)
		if key == "" {
			key = gemMatchKey(g.NameSpec)
		}
		if key != "" {
			out = append(out, key)
		}
	}
	return out
}

func supportKeysOf(names []string) []string {
	var out []string
	for _, n := range names {
		if k := gemMatchKey(n); k != "" {
			out = append(out, k)
		}
	}
	return out
}

func supportKeyOverlap(have, sample []string) int {
	if len(have) == 0 || len(sample) == 0 {
		return 0
	}
	seen := map[string]bool{}
	for _, k := range have {
		seen[k] = true
	}
	n := 0
	used := map[string]bool{}
	for _, k := range sample {
		if seen[k] && !used[k] {
			used[k] = true
			n++
		}
	}
	return n
}

func packageCopiesSample(have, sample []string) bool {
	if len(sample) < 3 {
		return false
	}
	n := supportKeyOverlap(have, sample)
	if n >= 4 {
		return true
	}
	return n >= 3 && n >= len(sample)-1
}

func skillMatchesSample(snap Snapshot, core string) bool {
	core = strings.TrimSpace(core)
	if core == "" {
		return false
	}
	id := mainSkillID(snap)
	if id == "" {
		return false
	}
	if gemMatchKey(id) == gemMatchKey(core) {
		return true
	}
	if g := LookupGem(id); g != nil {
		return studyNameMatch(g.En, core) || studyNameMatch(g.ZhTw, core) || studyNameMatch(g.ID, core)
	}
	return studyNameMatch(id, core)
}

func copiedStudyWarnings(snap Snapshot, samples []map[string]any) []map[string]any {
	if len(samples) == 0 {
		return nil
	}
	have := mainGroupSupportKeys(snap)
	var out []map[string]any
	for _, sample := range samples {
		core := asString(sample["coreSkill"])
		if !skillMatchesSample(snap, core) {
			continue
		}
		links := studyStringList(sample["supportLinks"])
		if !packageCopiesSample(have, supportKeysOf(links)) {
			continue
		}
		who := asString(sample["character"])
		detail := "主技能與輔助套餐和樣本"
		if who != "" {
			detail += " " + who
		}
		detail += " 幾乎一樣。這是分析用參考，不是可複製的套餐。請改機制或換成不同的輔助組合（同一主技能可以留，但不能整組照抄）。"
		out = append(out, map[string]any{
			"skill":     mainSkillID(snap),
			"sample":    who,
			"reason":    "copiedSample",
			"detailTw":  detail,
			"coreSkill": core,
		})
	}
	return out
}
