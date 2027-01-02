package webpob

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// xmlReadBackLost reports stored fields the parsed XML does not match.
func xmlReadBackLost(src Snapshot, xml string) []string {
	return snapshotDiff(src, ParseSnapshot(xml))
}

// snapshotDiff compares intended fields to what was parsed / read back.
// Extra defaults on got are allowed; any intended value that differs is reported.
func snapshotDiff(want, got Snapshot) []string {
	var lost []string
	add := func(name string) {
		for _, e := range lost {
			if e == name {
				return
			}
		}
		lost = append(lost, name)
	}

	if strings.TrimSpace(want.ClassName) != "" && want.ClassName != got.ClassName {
		add("class")
	}
	if strings.TrimSpace(want.Ascendancy) != "" && want.Ascendancy != got.Ascendancy {
		add("ascendancy")
	}
	if strings.TrimSpace(want.SecondaryAscendancy) != "" && want.SecondaryAscendancy != got.SecondaryAscendancy {
		add("secondaryAscendancy")
	}
	if want.Level > 1 && got.Level != want.Level {
		add("level")
	}
	if customBuildName(want.Name) && want.Name != got.Name {
		add("name")
	}
	if strings.TrimSpace(want.Notes) != "" && want.Notes != got.Notes {
		add("notes")
	}
	if want.ActiveWeaponSet > 1 && got.ActiveWeaponSet != want.ActiveWeaponSet {
		add("activeWeaponSet")
	}
	if strings.TrimSpace(want.Bandit) != "" && want.Bandit != got.Bandit {
		add("bandit")
	}

	if !sameNodeSet(want.Nodes, got.Nodes) {
		add("nodes")
	}
	if !sameNodeSet(want.WeaponSet1, got.WeaponSet1) {
		add("weaponSet1Nodes")
	}
	if !sameNodeSet(want.WeaponSet2, got.WeaponSet2) {
		add("weaponSet2Nodes")
	}
	if !sameNodeSet(want.WeaponSet3, got.WeaponSet3) {
		add("weaponSet3Nodes")
	}
	if !sameIntStringMap(want.Mastery, got.Mastery) {
		add("mastery")
	}
	if jewelsDiffer(want, got) {
		add("jewels")
	}
	if !sameNodeSet(want.AttrStr, got.AttrStr) {
		add("attributeOverrides")
	}
	if !sameNodeSet(want.AttrDex, got.AttrDex) {
		add("attributeOverrides")
	}
	if !sameNodeSet(want.AttrInt, got.AttrInt) {
		add("attributeOverrides")
	}
	if !sameNodeOverrides(want.NodeOverrides, got.NodeOverrides) {
		add("nodeOverrides")
	}

	if skillGroupsDiffer(want.Skills, got.Skills) {
		add("skills")
	}
	if gemExtrasDiffer(want.Skills, got.Skills) {
		add("gemExtras")
	}
	if supportsDiffer(want.Skills, got.Skills) {
		add("supports")
	}
	if want.MainSkillGroup > 0 && got.MainSkillGroup != want.MainSkillGroup {
		add("mainSkillGroup")
	}

	if itemsDiffer(want.Items, got.Items) {
		add("items")
	}
	if itemRunesDiffer(want.Items, got.Items) {
		add("itemRunes")
	}
	if itemAnointsDiffer(want.Items, got.Items) {
		add("itemAnoint")
	}
	if flaskCharmActiveDiffer(want.Items, got.Items) {
		add("flaskCharmActive")
	}

	if configDiffer(want.Config, got.Config) {
		add("config")
	}
	if skillSetsDiffer(want.SkillSets, got.SkillSets) {
		add("skillSets")
	}
	if itemSetsDiffer(want.ItemSets, got.ItemSets) {
		add("itemSets")
	}
	if treeSpecsDiffer(want.TreeSpecs, got.TreeSpecs, want.Items, got.Items) {
		add("treeSpecs")
	}
	if strings.TrimSpace(want.PlannerName) != "" && want.PlannerName != got.PlannerName {
		add("planner")
	}
	if strings.TrimSpace(want.PlannerAuthor) != "" && want.PlannerAuthor != got.PlannerAuthor {
		add("planner")
	}
	if strings.TrimSpace(want.PlannerDesc) != "" && want.PlannerDesc != got.PlannerDesc {
		add("planner")
	}
	if plannerNotesDiffer(want.PlannerSlotNotes, got.PlannerSlotNotes) {
		add("planner")
	}
	return lost
}

func customBuildName(name string) bool {
	n := strings.TrimSpace(name)
	return n != "" && n != "流亡估價師配裝" && n != "PoE2"
}

func sameIntStringMap(a, b map[int]string) bool {
	if len(a) != len(b) {
		return len(a) == 0 && len(b) == 0
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func jewelSocketKeys(s Snapshot) []int {
	seen := map[int]bool{}
	var keys []int
	add := func(n int) {
		if n <= 0 || seen[n] {
			return
		}
		seen[n] = true
		keys = append(keys, n)
	}
	for n := range s.Jewels {
		add(n)
	}
	for n := range s.JewelRefs {
		add(n)
	}
	return keys
}

func findJewelItem(s Snapshot, id int, ref string) (Item, bool) {
	ref = strings.TrimSpace(ref)
	for _, it := range s.Items {
		if ref != "" && (it.StoreID == ref || strconv.Itoa(it.ID) == ref) {
			return it, true
		}
		if id > 0 && it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

func jewelIdentityAt(s Snapshot, node int) string {
	ref := ""
	if s.JewelRefs != nil {
		ref = strings.TrimSpace(s.JewelRefs[node])
	}
	id := 0
	if s.Jewels != nil {
		id = s.Jewels[node]
	}
	if it, ok := findJewelItem(s, id, ref); ok {
		if ident := itemIdentity(it); ident != "" {
			return ident
		}
	}
	if id > 0 && ref != "" && strconv.Itoa(id) == ref {
		return "id:" + ref
	}
	if id > 0 {
		return "id:" + strconv.Itoa(id)
	}
	if ref != "" {
		return "ref:" + ref
	}
	return ""
}

func jewelsDiffer(want, got Snapshot) bool {
	wantKeys := jewelSocketKeys(want)
	gotKeys := jewelSocketKeys(got)
	if len(wantKeys) == 0 && len(gotKeys) == 0 {
		return false
	}
	if !sameNodeSet(wantKeys, gotKeys) {
		return true
	}
	for _, node := range wantKeys {
		if jewelIdentityAt(want, node) != jewelIdentityAt(got, node) {
			return true
		}
	}
	return false
}

func sameNodeOverrides(a, b []NodeOverride) bool {
	if len(a) != len(b) {
		return len(a) == 0 && len(b) == 0
	}
	idx := map[int]NodeOverride{}
	for _, o := range b {
		idx[o.NodeID] = o
	}
	for _, o := range a {
		g, ok := idx[o.NodeID]
		if !ok {
			return false
		}
		if o.Name != "" && o.Name != g.Name {
			return false
		}
		if o.ConqueredBy != "" && o.ConqueredBy != g.ConqueredBy {
			return false
		}
		if !sameStringSet(o.Stats, g.Stats) {
			return false
		}
	}
	return true
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return len(a) == 0 && len(b) == 0
	}
	left := map[string]int{}
	for _, s := range a {
		left[strings.TrimSpace(s)]++
	}
	for _, s := range b {
		k := strings.TrimSpace(s)
		if left[k] == 0 {
			return false
		}
		left[k]--
	}
	return true
}

func weaponSetsEqual(a, b []int) bool {
	na := normalizeWeaponSets(a)
	nb := normalizeWeaponSets(b)
	return sameNodeSet(na, nb)
}

func normalizeWeaponSets(ids []int) []int {
	if len(ids) == 0 {
		return []int{1, 2, 3}
	}
	return ids
}

func findGotGroup(want SkillGroup, got []SkillGroup, used map[int]bool) (SkillGroup, bool) {
	wantID := firstActiveID(want)
	if want.Label != "" {
		for i, g := range got {
			if used[i] {
				continue
			}
			if g.Label == want.Label {
				return g, true
			}
		}
	}
	if wantID != "" {
		for i, g := range got {
			if used[i] {
				continue
			}
			if firstActiveID(g) == wantID {
				return g, true
			}
		}
	}
	return SkillGroup{}, false
}

func firstActiveID(g SkillGroup) string {
	for _, gem := range g.Gems {
		if gem.SkillID == "" {
			continue
		}
		if !isSupportGem(gem) {
			return gem.SkillID
		}
	}
	if len(g.Gems) > 0 {
		return g.Gems[0].SkillID
	}
	return ""
}

func skillGroupsDiffer(want, got []SkillGroup) bool {
	if len(want) != len(got) {
		return true
	}
	used := map[int]bool{}
	for _, w := range want {
		g, ok := findGotGroup(w, got, used)
		if !ok {
			return true
		}
		for i := range got {
			if firstActiveID(got[i]) == firstActiveID(g) && got[i].Label == g.Label && !used[i] {
				used[i] = true
				break
			}
		}
		if w.Disabled != g.Disabled {
			return true
		}
		if w.FullDPS && !g.FullDPS {
			return true
		}
		if w.Label != "" && w.Label != g.Label {
			return true
		}
		if w.Slot != "" && w.Slot != g.Slot {
			return true
		}
		if w.Source != "" && w.Source != g.Source {
			return true
		}
		if !weaponSetsEqual(w.WeaponSets, g.WeaponSets) {
			return true
		}
		if len(w.Gems) != len(g.Gems) {
			return true
		}
		for _, gem := range w.Gems {
			if gem.SkillID == "" {
				continue
			}
			if !groupHasGem(g, gem.SkillID) {
				return true
			}
		}
	}
	return false
}

func gemByID(grp SkillGroup, id string) (Gem, bool) {
	for _, g := range grp.Gems {
		if g.SkillID == id || gemIDsEqual(g.SkillID, id) {
			return g, true
		}
	}
	return Gem{}, false
}

func gemExtrasDiffer(want, got []SkillGroup) bool {
	used := map[int]bool{}
	for _, w := range want {
		g, ok := findGotGroup(w, got, used)
		if !ok {
			return true
		}
		markUsedGroup(w, got, used)
		for _, wg := range w.Gems {
			if wg.SkillID == "" {
				continue
			}
			gg, ok := gemByID(g, wg.SkillID)
			if !ok {
				return true
			}
			wantLvl := wg.Level
			if wantLvl <= 0 {
				wantLvl = 1
			}
			gotLvl := gg.Level
			if gotLvl <= 0 {
				gotLvl = 1
			}
			if wantLvl != gotLvl || wg.Quality != gg.Quality {
				return true
			}
			if wg.Disabled != gg.Disabled {
				return true
			}
			if wg.Count > 0 && gg.Count != wg.Count {
				return true
			}
			if wg.StageCount > 0 && gg.StageCount != wg.StageCount {
				return true
			}
			if wg.SkillPart > 0 && gg.SkillPart != wg.SkillPart {
				return true
			}
			if wg.StatSet > 0 && gg.StatSet != wg.StatSet {
				return true
			}
			if wg.SkillMinion != "" && gg.SkillMinion != wg.SkillMinion {
				return true
			}
			if wg.SkillMinionSkill > 0 && gg.SkillMinionSkill != wg.SkillMinionSkill {
				return true
			}
			if wg.SkillMinionItemSet != "" && gg.SkillMinionItemSet != wg.SkillMinionItemSet {
				return true
			}
			if wg.FromItem && !gg.FromItem {
				return true
			}
			if wg.MineCount > 0 && gg.MineCount != wg.MineCount {
				return true
			}
			if wg.NoReservation && !gg.NoReservation {
				return true
			}
		}
	}
	return false
}

func supportsDiffer(want, got []SkillGroup) bool {
	used := map[int]bool{}
	for _, w := range want {
		g, ok := findGotGroup(w, got, used)
		if !ok {
			return true
		}
		markUsedGroup(w, got, used)
		for _, wg := range w.Gems {
			if wg.SkillID == "" || !isSupportGem(wg) {
				continue
			}
			if !groupHasGem(g, wg.SkillID) {
				return true
			}
		}
	}
	return false
}

func markUsedGroup(want SkillGroup, got []SkillGroup, used map[int]bool) {
	wantID := firstActiveID(want)
	for i, g := range got {
		if used[i] {
			continue
		}
		if want.Label != "" && g.Label == want.Label {
			used[i] = true
			return
		}
		if wantID != "" && firstActiveID(g) == wantID {
			used[i] = true
			return
		}
	}
}

func itemsDiffer(want, got []Item) bool {
	if len(want) == 0 {
		return len(got) > 0
	}
	wantEq := equippedItemCount(want)
	gotEq := equippedItemCount(got)
	if wantEq > 0 && gotEq != wantEq {
		return true
	}
	if wantEq == 0 && len(got) != len(want) {
		return true
	}
	used := map[int]bool{}
	for _, w := range want {
		if normalizeEquipmentSlot(w.Slot) == "" && len(normalizeItemLines(w.Lines)) == 0 {
			continue
		}
		idx, ok := findGotItemIndex(w, got, used)
		if !ok {
			return true
		}
		used[idx] = true
		g := got[idx]
		if slot := normalizeEquipmentSlot(w.Slot); slot != "" && normalizeEquipmentSlot(g.Slot) != slot {
			return true
		}
		if !itemLinesMatch(w.Lines, g.Lines) {
			return true
		}
	}
	return false
}

func equippedItemCount(items []Item) int {
	n := 0
	for _, it := range items {
		if normalizeEquipmentSlot(it.Slot) != "" {
			n++
		}
	}
	return n
}

func findGotItem(want Item, got []Item) (Item, bool) {
	idx, ok := findGotItemIndex(want, got, nil)
	if !ok {
		return Item{}, false
	}
	return got[idx], true
}

func findGotItemIndex(want Item, got []Item, used map[int]bool) (int, bool) {
	skip := func(i int) bool { return used != nil && used[i] }
	if slot := normalizeEquipmentSlot(want.Slot); slot != "" {
		for i, g := range got {
			if skip(i) {
				continue
			}
			if normalizeEquipmentSlot(g.Slot) == slot {
				return i, true
			}
		}
	}
	wkey := itemIdentity(want)
	wantUnslotted := normalizeEquipmentSlot(want.Slot) == ""
	if wkey != "" {
		if wantUnslotted {
			// Several unslotted jewels can share the same generated name (e.g. 鍛造珠寶).
			// Prefer matching by preserved ID first, then exact/subset line content so
			// renumbered IDs also match 1-to-1 without colliding on the first jewel.
			if want.ID > 0 {
				for i, g := range got {
					if skip(i) {
						continue
					}
					if g.ID == want.ID && normalizeEquipmentSlot(g.Slot) == "" && itemIdentity(g) == wkey {
						return i, true
					}
				}
			}
			bestIdx, bestLen := -1, -1
			for i, g := range got {
				if skip(i) {
					continue
				}
				if normalizeEquipmentSlot(g.Slot) == "" && itemIdentity(g) == wkey &&
					itemLinesMatch(want.Lines, g.Lines) {
					n := len(normalizeItemLines(g.Lines))
					if bestIdx < 0 || n < bestLen {
						bestIdx, bestLen = i, n
					}
				}
			}
			if bestIdx >= 0 {
				return bestIdx, true
			}
			for i, g := range got {
				if skip(i) {
					continue
				}
				if normalizeEquipmentSlot(g.Slot) == "" && itemIdentity(g) == wkey {
					return i, true
				}
			}
		}
		for i, g := range got {
			if skip(i) {
				continue
			}
			if itemIdentity(g) == wkey {
				return i, true
			}
		}
	}
	if want.ID > 0 {
		for i, g := range got {
			if skip(i) {
				continue
			}
			if g.ID == want.ID {
				return i, true
			}
		}
	}
	return -1, false
}

func itemIdentity(it Item) string {
	for _, line := range it.Lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Rarity:") || line == "--------" {
			continue
		}
		if strings.HasPrefix(line, "Rune:") || strings.HasPrefix(line, "Allocates ") {
			continue
		}
		return line
	}
	return strings.Join(normalizeItemLines(it.Lines), "\n")
}

func normalizeItemLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || line == "--------" {
			continue
		}
		if isRarityLine(line) {
			r := strings.ToUpper(rarityFromLine(line))
			if r == "" {
				continue
			}
			line = "Rarity: " + r
		}
		out = append(out, line)
	}
	return out
}

func itemLinesMatch(want, got []string) bool {
	w := normalizeItemLines(want)
	g := normalizeItemLines(got)
	if len(w) == 0 {
		return true
	}
	have := map[string]int{}
	for _, line := range g {
		have[line]++
	}
	for _, line := range w {
		if have[line] == 0 {
			return false
		}
		have[line]--
	}
	return true
}

func itemRunesDiffer(want, got []Item) bool {
	for _, w := range want {
		need := itemLinesWithPrefix(w.Lines, "Rune:")
		if len(need) == 0 {
			continue
		}
		g, ok := findGotItem(w, got)
		if !ok {
			return true
		}
		have := itemLinesWithPrefix(g.Lines, "Rune:")
		if !sameStringSet(need, have) {
			return true
		}
	}
	return false
}

func itemAnointsDiffer(want, got []Item) bool {
	for _, w := range want {
		need := itemLinesWithPrefix(w.Lines, "Allocates ")
		if len(need) == 0 {
			continue
		}
		g, ok := findGotItem(w, got)
		if !ok {
			return true
		}
		have := itemLinesWithPrefix(g.Lines, "Allocates ")
		if !sameStringSet(need, have) {
			return true
		}
	}
	return false
}

func itemLinesWithPrefix(lines []string, prefix string) []string {
	var out []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, prefix) {
			out = append(out, line)
		}
	}
	return out
}

func flaskCharmActiveDiffer(want, got []Item) bool {
	for _, w := range want {
		if !isFlaskOrCharmSlot(w.Slot) {
			continue
		}
		g, ok := findGotItem(w, got)
		if !ok || g.Active != w.Active {
			return true
		}
	}
	return false
}

func isFlaskOrCharmSlot(slot string) bool {
	s := strings.ToLower(strings.TrimSpace(slot))
	return strings.HasPrefix(s, "flask") || strings.HasPrefix(s, "charm")
}

func configDiffer(want, got []ConfigInput) bool {
	if len(want) == 0 {
		return false
	}
	idx := map[string]ConfigInput{}
	for _, c := range got {
		idx[c.Name] = c
	}
	for _, w := range want {
		if w.Name == "" {
			continue
		}
		g, ok := idx[w.Name]
		if !ok {
			return true
		}
		switch w.Kind {
		case "boolean":
			if g.Bool != w.Bool {
				return true
			}
		case "number":
			if g.Number != w.Number {
				return true
			}
		default:
			if g.Text != w.Text {
				return true
			}
		}
	}
	return false
}

func skillSetsDiffer(want, got []SkillSetData) bool {
	if len(want) <= 1 {
		return false
	}
	if len(got) < len(want) {
		return true
	}
	for i := range want {
		if i >= len(got) {
			return true
		}
		if want[i].Title != "" && want[i].Title != got[i].Title {
			return true
		}
		if skillGroupsDiffer(want[i].Skills, got[i].Skills) {
			return true
		}
	}
	return false
}

func itemSetSlotsDiffer(want, got []Item) bool {
	if len(want) == 0 {
		return len(got) > 0
	}
	if len(got) != len(want) {
		return true
	}
	for _, w := range want {
		g, ok := findGotItem(w, got)
		if !ok {
			return true
		}
		if slot := normalizeEquipmentSlot(w.Slot); slot != "" && normalizeEquipmentSlot(g.Slot) != slot {
			return true
		}
		if w.ID > 0 && g.ID > 0 && w.ID != g.ID {
			if !itemIDsCompatible(w, g) {
				return true
			}
		}
		if isFlaskOrCharmSlot(w.Slot) && w.Active != g.Active {
			return true
		}
	}
	return false
}

func itemIDsCompatible(a, b Item) bool {
	if a.ID == b.ID {
		return true
	}
	if a.StoreID != "" && (a.StoreID == b.StoreID || a.StoreID == strconv.Itoa(b.ID)) {
		return true
	}
	if b.StoreID != "" && (b.StoreID == a.StoreID || b.StoreID == strconv.Itoa(a.ID)) {
		return true
	}
	return false
}

func itemSetsDiffer(want, got []ItemSetData) bool {
	if len(want) <= 1 && len(got) <= 1 {
		return false
	}
	if len(want) != len(got) {
		return len(want) > 1 || len(got) > 1
	}
	if len(want) <= 1 {
		return false
	}
	for i := range want {
		if want[i].Title != "" && want[i].Title != got[i].Title {
			return true
		}
		if itemSetSlotsDiffer(want[i].Slots, got[i].Slots) {
			return true
		}
	}
	return false
}

func treeSpecsDiffer(want, got []TreeSpecData, wantItems, gotItems []Item) bool {
	if len(want) <= 1 && len(got) <= 1 {
		return false
	}
	if len(want) != len(got) {
		return len(want) > 1 || len(got) > 1
	}
	if len(want) <= 1 {
		return false
	}
	for i := range want {
		if want[i].Title != "" && want[i].Title != got[i].Title {
			return true
		}
		if !sameNodeSet(want[i].Nodes, got[i].Nodes) {
			return true
		}
		if !sameNodeSet(want[i].WeaponSet1, got[i].WeaponSet1) {
			return true
		}
		if !sameNodeSet(want[i].WeaponSet2, got[i].WeaponSet2) {
			return true
		}
		if !sameNodeSet(want[i].WeaponSet3, got[i].WeaponSet3) {
			return true
		}
		if !sameIntStringMap(want[i].Mastery, got[i].Mastery) {
			return true
		}
		if jewelsDiffer(Snapshot{Jewels: want[i].Jewels, JewelRefs: want[i].JewelRefs, Items: wantItems}, Snapshot{Jewels: got[i].Jewels, JewelRefs: got[i].JewelRefs, Items: gotItems}) {
			return true
		}
		if !sameNodeSet(want[i].AttrStr, got[i].AttrStr) || !sameNodeSet(want[i].AttrDex, got[i].AttrDex) || !sameNodeSet(want[i].AttrInt, got[i].AttrInt) {
			return true
		}
		if !sameNodeOverrides(want[i].NodeOverrides, got[i].NodeOverrides) {
			return true
		}
	}
	return false
}

func plannerNotesDiffer(want, got []PlannerNote) bool {
	if len(want) == 0 {
		return false
	}
	if len(got) < len(want) {
		return true
	}
	idx := map[string]PlannerNote{}
	for _, n := range got {
		idx[n.Slot] = n
	}
	for _, w := range want {
		g, ok := idx[w.Slot]
		if !ok || g.Text != w.Text {
			return true
		}
		if w.Mode != "" && g.Mode != w.Mode {
			return true
		}
	}
	return false
}

func formatDiffList(lost []string) string {
	if len(lost) == 0 {
		return ""
	}
	cp := append([]string(nil), lost...)
	sort.Strings(cp)
	return strings.Join(cp, "、")
}

func diffDetail(lost []string) string {
	if len(lost) == 0 {
		return ""
	}
	return fmt.Sprintf("讀回對不上：%s", formatDiffList(lost))
}
