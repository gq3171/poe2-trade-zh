package webpob

import "strings"

func equippedUniqueNames(snap Snapshot) []string {
	var out []string
	for _, it := range snap.Items {
		if skipAffixSlot(it.Slot) || !itemSlotFilled(it) || !itemRarityIsUnique(it.Lines) {
			continue
		}
		name := ""
		for _, line := range it.Lines {
			l := strings.TrimSpace(line)
			if l == "" || strings.HasPrefix(l, "Rarity:") || l == "--------" {
				continue
			}
			name = l
			break
		}
		if name == "" {
			name = it.Slot
		}
		out = append(out, name)
	}
	return out
}

func (s *MCPSession) noteTestedUniqueItems(snap Snapshot) {
	if s == nil {
		return
	}
	names := equippedUniqueNames(snap)
	if len(names) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.testedUniqueItems == nil {
		s.testedUniqueItems = map[string]bool{}
	}
	for _, n := range names {
		s.testedUniqueItems[n] = true
	}
}

func (s *MCPSession) testedUniqueItemNames() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for n := range s.testedUniqueItems {
		out = append(out, n)
	}
	return out
}

// dropExploredUniquesWarning removes the "no unique tried yet" diagnostic once
// this session has actually equipped a unique item, even if the current window
// is back on a stronger rare.
func (s *MCPSession) dropExploredUniquesWarning(warns []map[string]any) []map[string]any {
	if s == nil || len(warns) == 0 || len(s.testedUniqueItemNames()) == 0 {
		return warns
	}
	out := make([]map[string]any, 0, len(warns))
	for _, w := range warns {
		if asString(w["reason"]) == "uniquesUnexplored" {
			continue
		}
		out = append(out, w)
	}
	return out
}
