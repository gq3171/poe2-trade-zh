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
	return mostSupportsMatch(have, sample)
}

func mostSupportsMatch(have, sample []string) bool {
	if len(sample) == 0 {
		return false
	}
	n := supportKeyOverlap(have, sample)
	if n == 0 {
		return false
	}
	if n >= 3 {
		return true
	}
	return n >= 2 && n*2 >= len(sample)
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

func allSupportKeys(snap Snapshot) []string {
	var out []string
	for _, grp := range snap.Skills {
		for _, g := range grp.Gems {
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
	}
	return out
}

func snapHasNamedSkill(snap Snapshot, name string) bool {
	want := gemMatchKey(name)
	if want == "" {
		return false
	}
	for _, grp := range snap.Skills {
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				continue
			}
			if gemMatchKey(g.SkillID) == want || gemMatchKey(g.NameSpec) == want {
				return true
			}
			if studyNameMatch(g.SkillID, name) || studyNameMatch(g.NameSpec, name) {
				return true
			}
		}
	}
	return false
}

func sampleSecondaryNames(sample map[string]any) []string {
	core := asString(sample["coreSkill"])
	coreKey := gemMatchKey(core)
	var out []string
	add := func(n string) {
		n = strings.TrimSpace(n)
		if n == "" || gemMatchKey(n) == coreKey {
			return
		}
		out = append(out, n)
	}
	for _, n := range studyStringList(sample["otherSkills"]) {
		add(n)
	}
	for _, row := range studyRows(sample["mainSkills"]) {
		add(asString(row["skill"]))
	}
	return out
}

func sampleHasSecondaryOn(snap Snapshot, sample map[string]any) bool {
	for _, n := range sampleSecondaryNames(sample) {
		if snapHasNamedSkill(snap, n) {
			return true
		}
	}
	return false
}

func sampleSupportKeys(sample map[string]any) []string {
	var names []string
	names = append(names, studyStringList(sample["supportLinks"])...)
	for k, v := range sample {
		lk := strings.ToLower(k)
		if lk == "supportlinks" {
			continue
		}
		if strings.HasSuffix(lk, "supports") || strings.HasSuffix(lk, "supportlinks") {
			names = append(names, studyStringList(v)...)
		}
	}
	return supportKeysOf(names)
}

func genericSampleSecondary(name string) bool {
	k := gemMatchKey(name)
	switch k {
	case "rapid shot", "crossbow shot":
		return true
	}
	low := strings.ToLower(strings.TrimSpace(name))
	return low == "rapid shot" || low == "crossbow shot" ||
		strings.Contains(low, "rapid shot") || strings.Contains(low, "crossbow shot")
}

func distinctiveSecondaryHits(snap Snapshot, sample map[string]any) int {
	n := 0
	seen := map[string]bool{}
	for _, name := range sampleSecondaryNames(sample) {
		if genericSampleSecondary(name) {
			continue
		}
		key := gemMatchKey(name)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		if snapHasNamedSkill(snap, name) {
			n++
		}
	}
	return n
}

func packageCopiesSampleBuild(snap Snapshot, sample map[string]any) bool {
	core := asString(sample["coreSkill"])
	if !skillMatchesSample(snap, core) {
		return false
	}
	// Distinctive secondary package (e.g. Explosive Grenade + Oil Grenade +
	// Incendiary Shot). Support-overlap percentages are not the test.
	return distinctiveSecondaryHits(snap, sample) >= 2
}

func copiedStudyWarnings(snap Snapshot, samples []map[string]any) []map[string]any {
	if len(samples) == 0 {
		return nil
	}
	var out []map[string]any
	for _, sample := range samples {
		if !packageCopiesSampleBuild(snap, sample) {
			continue
		}
		core := asString(sample["coreSkill"])
		who := asString(sample["character"])
		detail := "主技能與樣本"
		if who != "" {
			detail += " " + who
		}
		detail += " 的副技能套餐相同（例如燃油擲彈＋燃燒彈一起留下）。這是分析用參考，不是可複製的套餐。同一主技能可以留，但請改用研究裡尚未被用的互動，不要整組抄副技能。"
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
