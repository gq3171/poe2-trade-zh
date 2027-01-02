package webpob

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
)

const DefaultWindowApplyTimeout = 20 * time.Second

// ApplyReport is the local WebPoB window's result after import/replace.
// Store JSON is the build the window actually holds, not a Go reparse of our XML.
type ApplyReport struct {
	Seq        int
	Generation int
	OK         bool
	Error      string
	XML        string
	Store      json.RawMessage
	Snap       Snapshot
	Timeout    bool
}

type applyWaitKey struct {
	gen int
	seq int
}

// UseHonestWindow is for tests: the window imported our XML as-is.
func (h *Hub) UseHonestWindow() {
	h.SetWindowApply(func(c Command) ApplyReport {
		return ApplyReport{OK: true, XML: c.XML, Snap: ParseSnapshot(c.XML)}
	})
}

// SetWindowApply installs a synchronous window stand-in (tests).
func (h *Hub) SetWindowApply(fn func(Command) ApplyReport) {
	h.mu.Lock()
	h.windowApply = fn
	h.mu.Unlock()
}

func (h *Hub) SetWindowApplyTimeout(d time.Duration) {
	h.mu.Lock()
	h.applyTimeout = d
	h.mu.Unlock()
}

func (h *Hub) registerApplyWaiter(gen, seq int) chan ApplyReport {
	ch := make(chan ApplyReport, 1)
	h.mu.Lock()
	if h.applyWaiters == nil {
		h.applyWaiters = map[applyWaitKey]chan ApplyReport{}
	}
	h.applyWaiters[applyWaitKey{gen: gen, seq: seq}] = ch
	h.mu.Unlock()
	return ch
}

func (h *Hub) prepareWindowWait(seq int) (gen int, waiter chan ApplyReport, sim func(Command) ApplyReport, timeout time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	sim = h.windowApply
	timeout = h.applyTimeout
	gen = h.generation + 1
	if sim != nil {
		return gen, nil, sim, timeout
	}
	waiter = make(chan ApplyReport, 1)
	if h.applyWaiters == nil {
		h.applyWaiters = map[applyWaitKey]chan ApplyReport{}
	}
	h.applyWaiters[applyWaitKey{gen: gen, seq: seq}] = waiter
	return gen, waiter, nil, timeout
}

func (h *Hub) waitWindowApply(cmd Command, gen int, waiter chan ApplyReport, sim func(Command) ApplyReport, timeout time.Duration) ApplyReport {
	if timeout <= 0 {
		timeout = DefaultWindowApplyTimeout
	}
	if sim != nil {
		r := sim(cmd)
		r.Seq = cmd.Seq
		r.Generation = gen
		if r.OK {
			r.Snap = reportSnapshot(r)
			h.AckGen(cmd.Seq, gen)
		} else if strings.TrimSpace(r.Error) == "" {
			r.Error = "replaceBuild rejected"
		}
		return r
	}
	if waiter == nil {
		waiter = h.registerApplyWaiter(gen, cmd.Seq)
	}
	select {
	case r := <-waiter:
		if r.OK {
			r.Snap = reportSnapshot(r)
		}
		return r
	case <-time.After(timeout):
		return ApplyReport{
			Seq:        cmd.Seq,
			Generation: gen,
			OK:         false,
			Timeout:    true,
			Error:      "window did not acknowledge import",
		}
	}
}

func reportSnapshot(r ApplyReport) Snapshot {
	if r.Snap.ClassName != "" || len(r.Snap.Skills) > 0 || len(r.Snap.Items) > 0 {
		return r.Snap
	}
	if len(r.Store) > 0 && string(r.Store) != "null" {
		if snap, ok := ParseWindowStore(r.Store); ok {
			return snap
		}
	}
	if strings.TrimSpace(r.XML) != "" {
		return ParseSnapshot(r.XML)
	}
	return r.Snap
}

// ReportApply records the window's import/replace result and unblocks StartChat.
func (h *Hub) ReportApply(r ApplyReport) {
	if h == nil {
		return
	}
	h.mu.Lock()
	gen := r.Generation
	if gen == 0 {
		gen = h.generation
	}
	key := applyWaitKey{gen: gen, seq: r.Seq}
	ch := h.applyWaiters[key]
	if ch != nil {
		delete(h.applyWaiters, key)
	}
	if r.OK {
		if gen == h.generation || r.Generation == 0 {
			if r.Seq > h.applied {
				h.applied = r.Seq
			}
			if len(h.steps) > 0 && h.applied >= len(h.steps) {
				h.running = false
			}
		}
	} else if gen == h.generation || r.Generation == 0 {
		h.running = false
	}
	h.mu.Unlock()
	if ch != nil {
		select {
		case ch <- r:
		default:
		}
	}
}

// ParseWindowStore turns the WebPoB zustand build export into a Snapshot.
func ParseWindowStore(raw json.RawMessage) (Snapshot, bool) {
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil || len(root) == 0 {
		return Snapshot{}, false
	}
	s := Snapshot{Name: asStoreString(root["name"]), Level: asStoreInt(root["level"])}
	s.ClassName = classFromStoreID(asStoreString(root["classId"]), asStoreString(root["className"]))
	s.Ascendancy = asStoreString(root["ascendancyId"])
	if s.Ascendancy == "" {
		s.Ascendancy = asStoreString(root["ascendancy"])
	}
	s.SecondaryAscendancy = asStoreString(root["secondaryAscendancyId"])
	if s.SecondaryAscendancy == "" {
		s.SecondaryAscendancy = asStoreString(root["secondaryAscendancy"])
	}
	s.ActiveWeaponSet = asStoreInt(root["activeWeaponSet"])
	s.Notes = asStoreString(root["notes"])
	if tree, ok := root["tree"].(map[string]any); ok {
		s.Nodes = asStoreIntSlice(tree["allocatedNodeIds"])
		s.WeaponSet1 = asStoreIntSlice(tree["weaponSet1NodeIds"])
		s.WeaponSet2 = asStoreIntSlice(tree["weaponSet2NodeIds"])
		s.WeaponSet3 = asStoreIntSlice(tree["weaponSet3NodeIds"])
		s.Mastery = asStoreIntStringMap(tree["masteryEffects"])
		s.Jewels, s.JewelRefs = asStoreJewelBindings(tree["socketedJewels"])
		s.AttrStr, s.AttrDex, s.AttrInt = asStoreAttrOverrides(tree["attributeOverrides"])
		s.NodeOverrides = asStoreNodeOverrides(tree["nodeOverrides"])
		if title := asStoreString(tree["title"]); title != "" && s.Name == "" {
			s.Name = title
		}
	}
	s.Skills = asStoreSkills(root["skills"])
	s.SkillSets = asStoreSkillSets(root["skillSets"])
	if len(s.SkillSets) > 0 && len(s.Skills) == 0 {
		idx := asStoreInt(root["activeSkillSetIndex"])
		if idx < 0 || idx >= len(s.SkillSets) {
			idx = 0
		}
		s.ActiveSkillSet = idx
		s.Skills = s.SkillSets[idx].Skills
	}
	s.Items = asStoreItems(root["items"], root["equipped"], root["activeFlaskSlots"])
	s.ItemSets = asStoreItemSets(root["itemSets"], s.Items)
	s.TreeSpecs = asStoreTreeSpecs(root["treeSpecs"])
	s.Config = asStoreConfig(root["config"])
	if planner, ok := root["poe2Planner"].(map[string]any); ok {
		s.PlannerName = asStoreString(planner["name"])
		s.PlannerAuthor = asStoreString(planner["author"])
		s.PlannerDesc = asStoreString(planner["description"])
		s.PlannerSlotNotes = asStorePlannerNotes(planner["slotNotes"])
	}
	if s.ClassName == "" && len(s.Skills) == 0 && len(s.Items) == 0 {
		return Snapshot{}, false
	}
	return s, true
}

func classFromStoreID(id, name string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "ranger", "1":
		if id == "1" {
			return "Ranger"
		}
		return "Ranger"
	case "huntress", "2":
		return "Huntress"
	case "warrior", "3":
		return "Warrior"
	case "mercenary", "4", "9":
		return "Mercenary"
	case "druid", "5":
		return "Druid"
	case "witch", "6":
		return "Witch"
	case "sorceress", "7":
		return "Sorceress"
	case "monk", "8", "10":
		return "Monk"
	case "11":
		return "Druid"
	default:
		for _, c := range []string{"Sorceress", "Witch", "Monk", "Mercenary", "Ranger", "Huntress", "Warrior", "Druid"} {
			if strings.EqualFold(c, id) {
				return c
			}
		}
		return id
	}
}

func asStoreString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		if t == float64(int(t)) {
			return strconv.Itoa(int(t))
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return ""
	}
}

func asStoreInt(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(t))
		return n
	default:
		return 0
	}
}

func asStoreBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true" || t == "1"
	default:
		return false
	}
}

func asStoreIntSlice(v any) []int {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]int, 0, len(arr))
	for _, x := range arr {
		if n := asStoreInt(x); n != 0 {
			out = append(out, n)
		}
	}
	return out
}

func asStoreIntStringMap(v any) map[int]string {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := map[int]string{}
	for k, val := range m {
		n, err := strconv.Atoi(k)
		if err != nil || n == 0 {
			continue
		}
		out[n] = asStoreString(val)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func asStoreJewelBindings(v any) (map[int]int, map[int]string) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, nil
	}
	ids := map[int]int{}
	refs := map[int]string{}
	for k, val := range m {
		n, err := strconv.Atoi(k)
		if err != nil || n == 0 {
			continue
		}
		ref := asStoreString(val)
		if ref == "" {
			continue
		}
		refs[n] = ref
		if num, err := strconv.Atoi(ref); err == nil && num > 0 && strconv.Itoa(num) == ref {
			ids[n] = num
		}
	}
	if len(ids) == 0 {
		ids = nil
	}
	if len(refs) == 0 {
		refs = nil
	}
	return ids, refs
}

func asStoreAttrOverrides(v any) (str, dex, intl []int) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, nil, nil
	}
	for k, val := range m {
		n, err := strconv.Atoi(k)
		if err != nil || n == 0 {
			continue
		}
		switch strings.ToLower(asStoreString(val)) {
		case "str":
			str = append(str, n)
		case "dex":
			dex = append(dex, n)
		case "int":
			intl = append(intl, n)
		}
	}
	return str, dex, intl
}

func asStoreNodeOverrides(v any) []NodeOverride {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	var out []NodeOverride
	for k, val := range m {
		n, err := strconv.Atoi(k)
		if err != nil || n == 0 {
			continue
		}
		ov := NodeOverride{NodeID: n}
		if fields, ok := val.(map[string]any); ok {
			ov.Name = asStoreString(fields["name"])
			ov.ConqueredBy = asStoreString(fields["conqueredBy"])
			if stats, ok := fields["stats"].([]any); ok {
				for _, st := range stats {
					if s := asStoreString(st); s != "" {
						ov.Stats = append(ov.Stats, s)
					}
				}
			}
		}
		out = append(out, ov)
	}
	return out
}

func asStoreSkills(v any) []SkillGroup {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]SkillGroup, 0, len(arr))
	for _, row := range arr {
		m, ok := row.(map[string]any)
		if !ok {
			continue
		}
		grp := SkillGroup{
			Label:      asStoreString(m["label"]),
			Slot:       asStoreString(m["slot"]),
			Source:     asStoreString(m["source"]),
			Disabled:   m["enabled"] != nil && !asStoreBool(m["enabled"]),
			FullDPS:    asStoreBool(m["includeInFullDps"]),
			WeaponSets: asStoreIntSlice(m["weaponSets"]),
		}
		if gems, ok := m["gems"].([]any); ok {
			for _, g := range gems {
				gm, ok := g.(map[string]any)
				if !ok {
					continue
				}
				id := asStoreString(gm["gemId"])
				if id == "" {
					id = asStoreString(gm["skillId"])
				}
				if id == "" {
					id = asStoreString(gm["skillIdAttr"])
				}
				nameSpec := asStoreString(gm["nameSpec"])
				if id == "" {
					id = nameSpec
				}
				if id == "" && nameSpec == "" {
					continue
				}
				gem := Gem{
					SkillID:          id,
					NameSpec:         nameSpec,
					Level:            asStoreInt(gm["level"]),
					Quality:          asStoreInt(gm["quality"]),
					Disabled:         gm["enabled"] != nil && !asStoreBool(gm["enabled"]),
					Count:            asStoreInt(gm["count"]),
					StageCount:       asStoreInt(gm["stageCount"]),
					SkillPart:        asStoreInt(gm["skillPart"]),
					StatSet:          asStoreInt(gm["statSetIndex"]),
					SkillMinion:      asStoreString(gm["skillMinion"]),
					SkillMinionSkill: asStoreInt(gm["skillMinionSkill"]),
					FromItem:         asStoreBool(gm["fromItem"]),
				}
				grp.Gems = append(grp.Gems, gem)
			}
		}
		if len(grp.Gems) > 0 {
			out = append(out, grp)
		}
	}
	return out
}

func asStoreSkillSets(v any) []SkillSetData {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]SkillSetData, 0, len(arr))
	for i, row := range arr {
		m, ok := row.(map[string]any)
		if !ok {
			continue
		}
		out = append(out, SkillSetData{
			ID:     strconv.Itoa(i + 1),
			Title:  asStoreString(m["title"]),
			Skills: asStoreSkills(m["skills"]),
		})
	}
	return out
}

func asStoreItems(items any, equipped any, flasks any) []Item {
	active := map[string]bool{}
	if fm, ok := flasks.(map[string]any); ok {
		for k, v := range fm {
			active[k] = asStoreBool(v)
		}
	}
	slotOf := map[string]string{}
	if em, ok := equipped.(map[string]any); ok {
		for slot, id := range em {
			slotOf[asStoreString(id)] = normalizeEquipmentSlot(slot)
		}
	}
	var out []Item
	switch t := items.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for id := range t {
			keys = append(keys, id)
		}
		sort.Strings(keys)
		n := 1
		for _, id := range keys {
			it := storeItem(t[id], n, id, slotOf, active)
			n++
			out = append(out, it)
		}
	case []any:
		for i, row := range t {
			it := storeItem(row, i+1, "", slotOf, active)
			out = append(out, it)
		}
	}
	return out
}

func storeItem(row any, fallbackID int, storeID string, slotOf map[string]string, active map[string]bool) Item {
	m, _ := row.(map[string]any)
	if m == nil {
		return Item{ID: fallbackID}
	}
	id := asStoreInt(m["id"])
	if id <= 0 {
		id = fallbackID
	}
	it := Item{ID: id, StoreID: storeID, Slot: asStoreString(m["slot"])}
	if it.StoreID == "" {
		it.StoreID = asStoreString(m["id"])
	}
	if it.Slot == "" && storeID != "" {
		it.Slot = slotOf[storeID]
	}
	if it.Slot == "" {
		it.Slot = slotOf[asStoreString(m["id"])]
	}
	if raw := asStoreString(m["rawText"]); raw != "" {
		it.Lines = strings.Split(raw, "\n")
	}
	if len(it.Lines) == 0 {
		var lines []string
		if r := asStoreString(m["rarity"]); r != "" {
			lines = append(lines, "Rarity: "+strings.ToUpper(r))
		}
		if n := asStoreString(m["name"]); n != "" {
			lines = append(lines, n)
		}
		if b := asStoreString(m["baseName"]); b != "" {
			lines = append(lines, b)
		}
		if runes, ok := m["runes"].([]any); ok {
			for _, r := range runes {
				if s := asStoreString(r); s != "" {
					lines = append(lines, "Rune: "+s)
				}
			}
		}
		if impl, ok := m["implicits"].([]any); ok {
			for _, line := range impl {
				if s := asStoreString(line); s != "" {
					lines = append(lines, s)
				}
			}
		}
		if expl, ok := m["explicits"].([]any); ok {
			for _, line := range expl {
				if s := asStoreString(line); s != "" {
					lines = append(lines, s)
				}
			}
		}
		it.Lines = lines
	}
	if runes, ok := m["runes"].([]any); ok {
		for _, r := range runes {
			s := asStoreString(r)
			if s == "" {
				continue
			}
			line := s
			if !strings.HasPrefix(line, "Rune:") {
				line = "Rune: " + s
			}
			if !containsLine(it.Lines, line) && !containsLine(it.Lines, s) {
				it.Lines = append(it.Lines, line)
			}
		}
	}
	it.Slot = normalizeEquipmentSlot(it.Slot)
	it.Active = active[it.Slot] || asStoreBool(m["active"])
	return it
}

func containsLine(lines []string, want string) bool {
	want = strings.TrimSpace(want)
	for _, line := range lines {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

func asStoreItemSets(v any, pool []Item) []ItemSetData {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	byStore := map[string]Item{}
	byID := map[int]Item{}
	for _, it := range pool {
		if it.StoreID != "" {
			byStore[it.StoreID] = it
			byStore[strconv.Itoa(it.ID)] = it
		}
		if it.ID > 0 {
			byID[it.ID] = it
		}
	}
	out := make([]ItemSetData, 0, len(arr))
	for i, row := range arr {
		m, ok := row.(map[string]any)
		if !ok {
			continue
		}
		set := ItemSetData{
			ID:        strconv.Itoa(i + 1),
			Title:     asStoreString(m["title"]),
			WeaponSet: asStoreInt(m["weaponSet"]),
		}
		active := map[string]bool{}
		if fm, ok := m["activeFlaskSlots"].(map[string]any); ok {
			for k, v := range fm {
				active[normalizeEquipmentSlot(k)] = asStoreBool(v)
			}
		}
		if em, ok := m["equipped"].(map[string]any); ok {
			for slot, rawID := range em {
				key := asStoreString(rawID)
				it, found := byStore[key]
				if !found {
					if n := asStoreInt(rawID); n > 0 {
						it, found = byID[n]
					}
				}
				if !found {
					continue
				}
				slotName := normalizeEquipmentSlot(slot)
				set.Slots = append(set.Slots, Item{
					ID:      it.ID,
					StoreID: it.StoreID,
					Slot:    slotName,
					Active:  active[slotName] || asStoreBool(m["active"]),
				})
			}
		} else if len(arr) == 1 {
			for _, it := range pool {
				if normalizeEquipmentSlot(it.Slot) == "" {
					continue
				}
				set.Slots = append(set.Slots, Item{ID: it.ID, StoreID: it.StoreID, Slot: it.Slot, Active: it.Active})
			}
		}
		out = append(out, set)
	}
	return out
}

func asStoreTreeSpecs(v any) []TreeSpecData {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]TreeSpecData, 0, len(arr))
	for _, row := range arr {
		m, ok := row.(map[string]any)
		if !ok {
			continue
		}
		spec := TreeSpecData{
			Title:      asStoreString(m["title"]),
			Nodes:      asStoreIntSlice(m["allocatedNodeIds"]),
			WeaponSet1: asStoreIntSlice(m["weaponSet1NodeIds"]),
			WeaponSet2: asStoreIntSlice(m["weaponSet2NodeIds"]),
			WeaponSet3: asStoreIntSlice(m["weaponSet3NodeIds"]),
			Mastery:    asStoreIntStringMap(m["masteryEffects"]),
		}
		spec.Jewels, spec.JewelRefs = asStoreJewelBindings(m["socketedJewels"])
		spec.AttrStr, spec.AttrDex, spec.AttrInt = asStoreAttrOverrides(m["attributeOverrides"])
		spec.NodeOverrides = asStoreNodeOverrides(m["nodeOverrides"])
		out = append(out, spec)
	}
	return out
}

func asStoreConfig(v any) []ConfigInput {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	var out []ConfigInput
	for name, val := range m {
		in := ConfigInput{Name: name}
		switch t := val.(type) {
		case bool:
			in.Kind = "boolean"
			in.Bool = t
		case float64:
			in.Kind = "number"
			in.Number = t
		case json.Number:
			in.Kind = "number"
			in.Number, _ = t.Float64()
		default:
			in.Kind = "string"
			in.Text = asStoreString(val)
		}
		out = append(out, in)
	}
	return out
}

func asStorePlannerNotes(v any) []PlannerNote {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	var out []PlannerNote
	for slot, row := range m {
		n := PlannerNote{Slot: slot}
		if fields, ok := row.(map[string]any); ok {
			n.Text = asStoreString(fields["text"])
			n.Mode = asStoreString(fields["mode"])
		} else {
			n.Text = asStoreString(row)
		}
		out = append(out, n)
	}
	return out
}
