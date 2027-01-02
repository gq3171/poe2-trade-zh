package webpob

import (
	"strconv"
	"strings"
)

// Goal is the single judged build the Agent walks toward.
type Goal struct {
	ClassName     string
	ClassTW       string
	Ascendancy    string
	AscendTW      string
	SkillName     string
	SkillTW       string
	SkillID       string
	SupportName   string
	SupportTW     string
	SupportID     string
	Tree          []int
	TreeTitleTW   string
	Weapon        Item
	WeaponTitleTW string
	ExtraSupport  Gem
	ExtraTree     []int
	ExtraItem     Item
}

// fallbackClassStartNodeIDs mirrors classStartNodeIds in the embedded
// poe2-tree-1_0.json and is used when the tree data has not been loaded or
// fails to parse, so every class still gets its real start node.
var fallbackClassStartNodeIDs = map[string]int{
	"Shadow":    44683,
	"Monk":      44683,
	"Marauder":  47175,
	"Warrior":   47175,
	"Ranger":    50459,
	"Huntress":  50459,
	"Duelist":   50986,
	"Mercenary": 50986,
	"Witch":     54447,
	"Sorceress": 54447,
	"Templar":   61525,
	"Druid":     61525,
}

func classStart(className string) []int {
	name := strings.TrimSpace(className)
	if name == "" {
		return []int{54447}
	}
	if en, _ := resolveClassName(name); en != "" {
		name = en
	}
	if id, ok := classStartNodeID(name); ok {
		return []int{id}
	}
	if id, ok := fallbackClassStartNodeIDs[name]; ok {
		return []int{id}
	}
	return []int{54447}
}

func gem(name, id string, level, quality int) Gem {
	return Gem{NameSpec: name, SkillID: id, Level: level, Quality: quality}
}

func rareWeapon(base, title string) Item {
	return Item{
		ID:   1,
		Slot: "Weapon 1",
		Lines: []string{
			"Rarity: RARE",
			title,
			base,
			"--------",
			"Quality: 20",
			"--------",
			"Requirements:",
			"Level: 65",
			"--------",
			"Item Level: 80",
			"--------",
			"+80 to Accuracy Rating",
			"15% increased Attack Speed",
		},
	}
}

func rareRing() Item {
	return Item{
		ID:   2,
		Slot: "Ring 1",
		Lines: []string{
			"Rarity: RARE",
			"流亡戒指",
			"Ruby Ring",
			"--------",
			"Item Level: 80",
			"--------",
			"+24% to Fire Resistance",
			"+80 to maximum Life",
		},
	}
}

func rapidAttacksGem() Gem {
	return gem("Rapid Attacks", "SupportRapidAttacksPlayer", 20, 0)
}

func pierceGem() Gem {
	return gem("Pierce", "SupportPiercePlayer", 20, 0)
}

func hourglassGem() Gem {
	return gem("Hourglass", "SupportHourglassPlayer", 20, 0)
}

func steelpointStaff() Item {
	return rareWeapon("Steelpoint Quarterstaff", "流亡細杖")
}

func tenseCrossbow() Item {
	return rareWeapon("Tense Crossbow", "流亡十字弓")
}

func boneWand() Item {
	return rareWeapon("Bone Wand", "骨製法杖")
}

var (
	monkAttackPath       = []int{44683, 10364, 55342, 42857}
	mercenaryProjectile  = []int{50986, 59915, 7741, 97, 2455}
	witchSpellPath       = []int{54447, 4739, 56216, 18845, 22419}
	sorceressExtraSpell  = []int{4739, 56216, 18845}
	monkExtraEvasion     = []int{52980, 18970}
	mercenaryExtraArmour = []int{59779, 11311}
	witchExtraES         = []int{44871, 30346, 29695}
)

// DefaultGoal is 女術者／風暴編織者／電球 when the user states no other class.
func DefaultGoal() Goal {
	return sorceressGoal()
}

func sorceressGoal() Goal {
	return Goal{
		ClassName:     "Sorceress",
		ClassTW:       "女術者",
		Ascendancy:    "Stormweaver",
		AscendTW:      "風暴編織者",
		SkillName:     "Spark",
		SkillTW:       "電球",
		SkillID:       "SparkPlayer",
		SupportName:   "Considered Casting",
		SupportTW:     "細思施法",
		SupportID:     "SupportConsideredCastingPlayer",
		Tree:          append([]int(nil), esManaPath...),
		TreeTitleTW:   "配置天賦：能量護盾與魔力",
		Weapon:        siphoningWand(),
		WeaponTitleTW: "裝備主手：虹吸法杖",
		ExtraSupport:  hourglassGem(),
		ExtraTree:     append([]int(nil), sorceressExtraSpell...),
		ExtraItem:     rareRing(),
	}
}

func witchGoal() Goal {
	return Goal{
		ClassName:     "Witch",
		ClassTW:       "女巫",
		Ascendancy:    "Infernalist",
		AscendTW:      "獄火師",
		SkillName:     "Essence Drain",
		SkillTW:       "靈魂吸取",
		SkillID:       "EssenceDrainPlayer",
		SupportName:   "Chaos Mastery",
		SupportTW:     "混沌專精",
		SupportID:     "SupportChaosMasteryPlayer",
		Tree:          append([]int(nil), witchSpellPath...),
		TreeTitleTW:   "配置天賦：法術傷害",
		Weapon:        boneWand(),
		WeaponTitleTW: "裝備主手：骨製法杖",
		ExtraSupport:  hourglassGem(),
		ExtraTree:     append([]int(nil), witchExtraES...),
		ExtraItem:     rareRing(),
	}
}

func monkGoal() Goal {
	return Goal{
		ClassName:     "Monk",
		ClassTW:       "僧侶",
		Ascendancy:    "Invoker",
		AscendTW:      "祈靈者",
		SkillName:     "Ice Strike",
		SkillTW:       "霜星連擊",
		SkillID:       "IceStrikePlayer",
		SupportName:   "Rapid Attacks",
		SupportTW:     "疾速攻擊",
		SupportID:     "SupportRapidAttacksPlayer",
		Tree:          append([]int(nil), monkAttackPath...),
		TreeTitleTW:   "配置天賦：攻擊傷害",
		Weapon:        steelpointStaff(),
		WeaponTitleTW: "裝備主手：細杖",
		ExtraSupport:  pierceGem(),
		ExtraTree:     append([]int(nil), monkExtraEvasion...),
		ExtraItem:     rareRing(),
	}
}

func mercenaryGoal() Goal {
	return Goal{
		ClassName:     "Mercenary",
		ClassTW:       "傭兵",
		Ascendancy:    "Witchhunter",
		AscendTW:      "女巫獵人",
		SkillName:     "Explosive Shot",
		SkillTW:       "爆炸箭矢",
		SkillID:       "ExplosiveShotPlayer",
		SupportName:   "Pierce",
		SupportTW:     "穿透",
		SupportID:     "SupportPiercePlayer",
		Tree:          append([]int(nil), mercenaryProjectile...),
		TreeTitleTW:   "配置天賦：投射物傷害",
		Weapon:        tenseCrossbow(),
		WeaponTitleTW: "裝備主手：十字弓",
		ExtraSupport:  rapidAttacksGem(),
		ExtraTree:     append([]int(nil), mercenaryExtraArmour...),
		ExtraItem:     rareRing(),
	}
}

// ParseGoal reads Traditional Chinese or English keywords from the overlay.
// Empty input uses DefaultGoal (女術者). Other classes are full recipes, not a
// class swap on top of 風暴編織者／電球.
func ParseGoal(goalTw string) Goal {
	orig := strings.TrimSpace(tradify(goalTw))
	raw := strings.ToLower(orig)
	if orig == "" {
		return DefaultGoal()
	}
	switch {
	case strings.Contains(orig, "僧侶") || strings.Contains(orig, "行者") || strings.Contains(raw, "monk") ||
		strings.Contains(orig, "祈靈者") || strings.Contains(orig, "祈求者") || strings.Contains(raw, "invoker") ||
		strings.Contains(orig, "霜星") || strings.Contains(raw, "ice strike"):
		return monkGoal()
	case strings.Contains(orig, "傭兵") || strings.Contains(orig, "佣兵") || strings.Contains(raw, "mercenary") ||
		strings.Contains(orig, "女巫獵") || strings.Contains(orig, "獵巫") || strings.Contains(raw, "witchhunter") ||
		strings.Contains(orig, "爆炸箭") || strings.Contains(raw, "explosive shot"):
		return mercenaryGoal()
	case strings.Contains(orig, "女巫") || strings.Contains(raw, "witch") ||
		strings.Contains(orig, "獄火") || strings.Contains(orig, "驅炎") || strings.Contains(raw, "infernalist") ||
		strings.Contains(orig, "靈魂吸取") || strings.Contains(raw, "essence drain"):
		return witchGoal()
	case strings.Contains(orig, "女術者") || strings.Contains(raw, "sorceress") ||
		strings.Contains(orig, "風暴編織者") || strings.Contains(raw, "stormweaver") ||
		strings.Contains(orig, "電球") || strings.Contains(raw, "spark"):
		return sorceressGoal()
	default:
		g := DefaultGoal()
		if skill := findSkillInGoal(orig); skill != nil {
			g.SkillName = skill.En
			if strings.TrimSpace(g.SkillName) == "" {
				g.SkillName = skill.ID
			}
			g.SkillTW = displayNameTW(skill)
			g.SkillID = playerSkillID(skill)
		}
		return g
	}
}

func findSkillInGoal(orig string) *GemInfo {
	orig = strings.TrimSpace(orig)
	if orig == "" {
		return nil
	}
	lower := strings.ToLower(orig)
	var best *GemInfo
	bestLen := 0
	for _, g := range allGems() {
		if g == nil || !strings.EqualFold(g.Cat, "active") {
			continue
		}
		for _, name := range []string{g.ZhTw, g.En} {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			n := len([]rune(name))
			if n < 2 || n <= bestLen {
				continue
			}
			if strings.Contains(orig, name) || strings.Contains(lower, strings.ToLower(name)) {
				best = g
				bestLen = n
			}
		}
	}
	return best
}

func flameWallGem() Gem {
	return Gem{NameSpec: "Flame Wall", SkillID: "FlameWallPlayer", Level: 1, Quality: 0}
}

func placeholderSkills() []SkillGroup {
	return []SkillGroup{{Gems: []Gem{flameWallGem()}}}
}

// BlankStart is a PoE2 witch with 烈焰之牆 so later skill steps are visible.
func BlankStart() Snapshot {
	return Snapshot{
		Name:      "流亡估價師配裝",
		Level:     1,
		ClassName: "Witch",
		Nodes:     classStart("Witch"),
		Skills:    placeholderSkills(),
	}
}

func hasSkill(s Snapshot, skillID string) bool {
	if skillID == "" {
		return true
	}
	for _, g := range s.Skills {
		for _, gem := range g.Gems {
			if gem.SkillID == skillID {
				return true
			}
		}
	}
	return false
}

// ChangeKind is whether a step revises the current build or starts over.
// Window commands still send a full XML snapshot either way; that is transport,
// not a global rebuild.
type ChangeKind string

const (
	ChangeLocal      ChangeKind = "local"
	ChangeNewAttempt ChangeKind = "new_attempt"
)

func isPlaceholderStart(s Snapshot) bool {
	if s.ClassName == "" {
		return true
	}
	return s.ClassName == "Witch" && s.Ascendancy == "" && s.Level <= 1 && len(s.Items) == 0 &&
		hasSkill(s, "FlameWallPlayer") && len(s.Skills) <= 1
}

func skillSignature(s Snapshot) string {
	var b strings.Builder
	for _, grp := range s.Skills {
		b.WriteString(grp.Slot)
		b.WriteByte('|')
		for _, g := range grp.Gems {
			b.WriteString(g.SkillID)
			b.WriteByte('@')
			b.WriteString(strings.TrimSpace(g.NameSpec))
			b.WriteByte('/')
			b.WriteString(strconv.Itoa(g.Level))
			b.WriteByte('/')
			b.WriteString(strconv.Itoa(g.Quality))
			if g.Disabled {
				b.WriteByte('x')
			}
			if g.SkillMinion != "" {
				b.WriteByte(':')
				b.WriteString(g.SkillMinion)
			}
			b.WriteByte(',')
		}
		b.WriteByte(';')
	}
	return b.String()
}

func itemSignature(s Snapshot) string {
	var b strings.Builder
	for _, it := range s.Items {
		b.WriteString(it.Slot)
		b.WriteByte('|')
		b.WriteString(itemText(it))
		b.WriteByte(';')
	}
	return b.String()
}

func sameExceptTree(a, b Snapshot) bool {
	return a.ClassName == b.ClassName && a.Ascendancy == b.Ascendancy &&
		skillSignature(a) == skillSignature(b) && itemSignature(a) == itemSignature(b)
}

func sameExceptSkills(a, b Snapshot) bool {
	return a.ClassName == b.ClassName && a.Ascendancy == b.Ascendancy &&
		itemSignature(a) == itemSignature(b) && sameNodeSet(a.Nodes, b.Nodes)
}

func sameExceptItems(a, b Snapshot) bool {
	return a.ClassName == b.ClassName && a.Ascendancy == b.Ascendancy &&
		skillSignature(a) == skillSignature(b) && sameNodeSet(a.Nodes, b.Nodes)
}

func sameNodeSet(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[int]int, len(a))
	for _, n := range a {
		counts[n]++
	}
	for _, n := range b {
		counts[n]--
		if counts[n] < 0 {
			return false
		}
	}
	return true
}

func classifyChange(from, to Snapshot) ChangeKind {
	if isPlaceholderStart(from) || from.ClassName == "" {
		return ChangeNewAttempt
	}
	if to.ClassName != "" && from.ClassName != to.ClassName {
		return ChangeNewAttempt
	}
	return ChangeLocal
}

func isSupportGem(g Gem) bool {
	if strings.HasPrefix(g.SkillID, "Support") || strings.Contains(g.SkillID, "SupportGem") {
		return true
	}
	info := LookupGem(g.SkillID)
	if info == nil {
		info = LookupGem(g.NameSpec)
	}
	if info == nil {
		return false
	}
	return strings.EqualFold(info.Cat, "support") || strings.EqualFold(info.Kind, KindSupport)
}

func gemIDsEqual(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	return gemIDFromQuery(a) == gemIDFromQuery(b)
}

func mainSkillGroupIndex(s Snapshot) int {
	for i, grp := range s.Skills {
		for _, g := range grp.Gems {
			if !isSupportGem(g) {
				return i
			}
		}
	}
	if len(s.Skills) > 0 {
		return 0
	}
	return -1
}

func mainSkillID(s Snapshot) string {
	idx := mainSkillGroupIndex(s)
	if idx < 0 {
		return ""
	}
	for _, g := range s.Skills[idx].Gems {
		if !isSupportGem(g) {
			return g.SkillID
		}
	}
	return ""
}

func skillGroupOnly(grp SkillGroup, skillID string) bool {
	if skillID == "" || len(grp.Gems) == 0 {
		return false
	}
	for _, g := range grp.Gems {
		if g.SkillID != skillID {
			return false
		}
	}
	return true
}

// replaceMainSkill changes only the main active gem. Other skill groups stay.
func replaceMainSkill(s Snapshot, main Gem) Snapshot {
	fillWearableGemLevel(&main, s.Level)
	out := cloneSnap(s)
	idx := mainSkillGroupIndex(out)
	if idx < 0 {
		out.Skills = append([]SkillGroup{{Gems: []Gem{main}}}, out.Skills...)
		return out
	}
	grp := out.Skills[idx]
	gems := []Gem{main}
	mainInfo := LookupGem(main.SkillID)
	for _, g := range grp.Gems {
		if !isSupportGem(g) {
			continue
		}
		if mainInfo != nil {
			if info := LookupGem(g.SkillID); info != nil && !JudgePair(info, mainInfo).Interacts {
				continue
			}
		}
		gems = append(gems, g)
	}
	out.Skills[idx].Gems = gems
	filtered := make([]SkillGroup, 0, len(out.Skills))
	for i, g := range out.Skills {
		if i == idx {
			filtered = append(filtered, g)
			continue
		}
		if skillGroupOnly(g, main.SkillID) {
			continue
		}
		filtered = append(filtered, g)
	}
	out.Skills = filtered
	return out
}

func markLocal(detail string) string {
	detail = strings.TrimSpace(detail)
	if strings.HasPrefix(detail, "局部修改：") {
		return detail
	}
	if detail == "" {
		detail = "只改被點到的那一部分。"
	}
	return "局部修改：" + detail + "其餘部分保留。視窗仍寫入完整 XML，但這次只改這一部分。"
}

func markNewAttempt(detail string) string {
	detail = strings.TrimSpace(detail)
	if strings.Contains(detail, "這是新嘗試") {
		return detail
	}
	if detail == "" {
		detail = "整套從這個職業重做。"
	}
	return "這是新嘗試，不是局部修改。" + detail
}

// localDropNonInteracting removes a non-interacting support on the main group
// or a non-interacting ring/amulet/unique. Other skill groups stay.
func localDropNonInteracting(s Snapshot, want Goal) Snapshot {
	out := cloneSnap(s)
	mainID := primarySkillID(out, want)
	main := LookupGem(mainID)
	if main == nil {
		return out
	}
	idx := mainSkillGroupIndex(out)
	if idx >= 0 {
		kept := make([]Gem, 0, len(out.Skills[idx].Gems))
		for _, g := range out.Skills[idx].Gems {
			if g.SkillID == mainID || !isSupportGem(g) {
				kept = append(kept, g)
				continue
			}
			info := LookupGem(g.SkillID)
			if info != nil && !JudgePair(info, main).Interacts {
				continue
			}
			kept = append(kept, g)
		}
		out.Skills[idx].Gems = kept
	}
	items := make([]Item, 0, len(out.Items))
	for _, it := range out.Items {
		if it.Slot == "Weapon 1" || it.Slot == "Weapon 2" {
			items = append(items, it)
			continue
		}
		if describedItemInteracts(it, main) {
			items = append(items, it)
			continue
		}
		if itemLooksUnique(it) || strings.HasPrefix(it.Slot, "Ring") || it.Slot == "Amulet" {
			continue
		}
		items = append(items, it)
	}
	out.Items = items
	return out
}

func hasNode(s Snapshot, id int) bool {
	for _, n := range s.Nodes {
		if n == id {
			return true
		}
	}
	return false
}

func cloneSnap(s Snapshot) Snapshot {
	out := s
	out.Nodes = append([]int(nil), s.Nodes...)
	out.WeaponSet1 = append([]int(nil), s.WeaponSet1...)
	out.WeaponSet2 = append([]int(nil), s.WeaponSet2...)
	out.WeaponSet3 = append([]int(nil), s.WeaponSet3...)
	out.AttrStr = append([]int(nil), s.AttrStr...)
	out.AttrDex = append([]int(nil), s.AttrDex...)
	out.AttrInt = append([]int(nil), s.AttrInt...)
	out.Mastery = cloneIntStringMap(s.Mastery)
	out.Jewels = cloneIntIntMap(s.Jewels)
	out.JewelRefs = cloneIntStringMap(s.JewelRefs)
	out.NodeOverrides = append([]NodeOverride(nil), s.NodeOverrides...)
	for i := range out.NodeOverrides {
		out.NodeOverrides[i].Stats = append([]string(nil), s.NodeOverrides[i].Stats...)
	}
	out.TreeSpecs = append([]TreeSpecData(nil), s.TreeSpecs...)
	for i := range out.TreeSpecs {
		out.TreeSpecs[i] = cloneTreeSpec(s.TreeSpecs[i])
	}
	out.Skills = append([]SkillGroup(nil), s.Skills...)
	for i := range out.Skills {
		out.Skills[i].Gems = append([]Gem(nil), s.Skills[i].Gems...)
		out.Skills[i].WeaponSets = append([]int(nil), s.Skills[i].WeaponSets...)
	}
	out.Items = append([]Item(nil), s.Items...)
	for i := range out.Items {
		out.Items[i].Lines = append([]string(nil), s.Items[i].Lines...)
	}
	out.Config = append([]ConfigInput(nil), s.Config...)
	out.PlannerSlotNotes = append([]PlannerNote(nil), s.PlannerSlotNotes...)
	out.SkillSets = append([]SkillSetData(nil), s.SkillSets...)
	for i := range out.SkillSets {
		out.SkillSets[i].Skills = append([]SkillGroup(nil), s.SkillSets[i].Skills...)
		for j := range out.SkillSets[i].Skills {
			out.SkillSets[i].Skills[j].Gems = append([]Gem(nil), s.SkillSets[i].Skills[j].Gems...)
			out.SkillSets[i].Skills[j].WeaponSets = append([]int(nil), s.SkillSets[i].Skills[j].WeaponSets...)
		}
	}
	out.ItemSets = append([]ItemSetData(nil), s.ItemSets...)
	for i := range out.ItemSets {
		out.ItemSets[i].Slots = append([]Item(nil), s.ItemSets[i].Slots...)
	}
	return out
}

func cloneTreeSpec(t TreeSpecData) TreeSpecData {
	out := t
	out.Nodes = append([]int(nil), t.Nodes...)
	out.WeaponSet1 = append([]int(nil), t.WeaponSet1...)
	out.WeaponSet2 = append([]int(nil), t.WeaponSet2...)
	out.WeaponSet3 = append([]int(nil), t.WeaponSet3...)
	out.Mastery = cloneIntStringMap(t.Mastery)
	out.Jewels = cloneIntIntMap(t.Jewels)
	out.JewelRefs = cloneIntStringMap(t.JewelRefs)
	out.AttrStr = append([]int(nil), t.AttrStr...)
	out.AttrDex = append([]int(nil), t.AttrDex...)
	out.AttrInt = append([]int(nil), t.AttrInt...)
	out.NodeOverrides = append([]NodeOverride(nil), t.NodeOverrides...)
	for i := range out.NodeOverrides {
		out.NodeOverrides[i].Stats = append([]string(nil), t.NodeOverrides[i].Stats...)
	}
	return out
}

func mainGems(s Snapshot) []Gem {
	if len(s.Skills) == 0 {
		return nil
	}
	return append([]Gem(nil), s.Skills[0].Gems...)
}

func missingAnyNode(s Snapshot, ids []int) bool {
	for _, id := range ids {
		if !hasNode(s, id) {
			return true
		}
	}
	return false
}

func withNodes(s Snapshot, ids []int) Snapshot {
	out := cloneSnap(s)
	for _, id := range ids {
		if !hasNode(out, id) {
			out.Nodes = append(out.Nodes, id)
		}
	}
	return out
}

func withoutNodes(s Snapshot, ids []int) Snapshot {
	if len(ids) == 0 {
		return cloneSnap(s)
	}
	drop := make(map[int]bool, len(ids))
	for _, id := range ids {
		drop[id] = true
	}
	out := cloneSnap(s)
	kept := make([]int, 0, len(out.Nodes))
	for _, id := range out.Nodes {
		if !drop[id] {
			kept = append(kept, id)
		}
	}
	out.Nodes = kept
	return out
}

func itemText(it Item) string {
	return strings.Join(it.Lines, "\n")
}

func hasGoalWeapon(s Snapshot, goal Goal) bool {
	if goal.Weapon.Slot == "" {
		return true
	}
	want := ""
	if len(goal.Weapon.Lines) >= 3 {
		want = goal.Weapon.Lines[2]
	}
	if want == "" {
		return len(s.Items) > 0
	}
	for _, it := range s.Items {
		if strings.Contains(itemText(it), want) {
			return true
		}
	}
	return false
}

func nextItemID(s Snapshot) int {
	max := 0
	for _, it := range s.Items {
		if it.ID > max {
			max = it.ID
		}
	}
	return max + 1
}

func upsertItem(s Snapshot, it Item) Snapshot {
	out := cloneSnap(s)
	it.Slot = normalizeEquipmentSlot(it.Slot)
	for i := range out.Items {
		if normalizeEquipmentSlot(out.Items[i].Slot) == it.Slot && it.Slot != "" {
			id := out.Items[i].ID
			if id <= 0 {
				id = nextItemID(out)
			}
			out.Items[i] = it
			out.Items[i].ID = id
			return out
		}
	}
	it.ID = nextItemID(out)
	out.Items = append(out.Items, it)
	return out
}

func appendSupport(s Snapshot, g Gem) Snapshot {
	out := cloneSnap(s)
	idx := mainSkillGroupIndex(out)
	if idx < 0 {
		out.Skills = []SkillGroup{{Gems: []Gem{g}}}
		return out
	}
	out.Skills[idx].Gems = append(out.Skills[idx].Gems, g)
	return out
}

type walkState struct {
	companionDone    bool
	supportDone      bool
	uniqueDone       bool
	passiveDone      bool
	ascendancyDone   bool
	buffDone         bool
	chainDone        bool
	rejectedChain    bool
	nonInteract      bool
	nonInteractItem  bool
	conditionalBlock bool
}

// ChooseNext picks one change from live toward goal. done is true when the
// judged build (including continue-from-import extras) is complete.
func ChooseNext(live Snapshot, goal Goal, st *walkState) (next Snapshot, title, detail, tab string, done bool) {
	if st == nil {
		st = &walkState{}
	}
	if goal.ClassName == "" {
		goal = DefaultGoal()
	}
	cur := cloneSnap(live)
	if cur.ClassName == "" {
		cur.ClassName = "Witch"
	}
	if len(cur.Skills) == 0 {
		cur.Skills = placeholderSkills()
	}

	if cur.ClassName != goal.ClassName {
		out := Snapshot{
			Name:      cur.Name,
			Level:     90,
			ClassName: goal.ClassName,
			Nodes:     classStart(goal.ClassName),
			Skills:    placeholderSkills(),
		}
		if strings.TrimSpace(out.Name) == "" {
			out.Name = "流亡估價師配裝"
		}
		return out, "新嘗試：職業改為" + goal.ClassTW,
			markNewAttempt("職業更換會重設昇華、天賦樹、技能與裝備，從" + goal.ClassTW + "整套重做。視窗仍寫入完整 XML，那是傳輸方式，不代表這是局部修改。"),
			"overview", false
	}
	if goal.Ascendancy != "" && cur.Ascendancy != goal.Ascendancy {
		out := cloneSnap(cur)
		out.Ascendancy = goal.Ascendancy
		out.Level = 90
		return out, "昇華：" + goal.AscendTW,
			markLocal("選定" + goal.AscendTW + "（" + goal.ClassTW + "），不套用其他職業的昇華。"), "tree", false
	}
	if missingAnyNode(cur, goal.Tree) {
		out := withNodes(cur, goal.Tree)
		title := goal.TreeTitleTW
		if title == "" {
			title = "配置天賦"
		}
		return out, title, markLocal("依" + goal.ClassTW + "目標點出天賦路徑。"), "tree", false
	}
	if goal.SkillID != "" && mainSkillID(cur) != goal.SkillID {
		out := replaceMainSkill(cur, Gem{
			NameSpec: goal.SkillName,
			SkillID:  goal.SkillID,
			Level:    20,
			Quality:  20,
		})
		return out, "主技能：" + goal.SkillTW,
			markLocal("只把主技能換成" + goal.SkillTW + "，其餘技能組保留。"), "skills", false
	}
	if next, title, detail, tab, ok := chooseDescriptionStep(cur, goal, st); ok {
		return next, title, markLocal(detail), tab, false
	}
	if goal.Weapon.Slot != "" && !hasGoalWeapon(cur, goal) {
		out := upsertItem(cur, goal.Weapon)
		title := goal.WeaponTitleTW
		if title == "" {
			title = "裝備主手"
		}
		return out, title, markLocal("為主手換上符合" + goal.ClassTW + "的武器。"), "items", false
	}
	if len(goal.ExtraTree) > 0 && missingAnyNode(cur, goal.ExtraTree) {
		out := withNodes(cur, goal.ExtraTree)
		return out, "再點天賦", markLocal("目前配裝已有核心技能，Agent 繼續補天賦。"), "tree", false
	}
	if goal.ExtraSupport.SkillID != "" && !hasSkill(cur, goal.ExtraSupport.SkillID) {
		main := LookupGem(primarySkillID(cur, goal))
		extra := LookupGem(goal.ExtraSupport.SkillID)
		j := JudgePair(extra, main)
		if j.Interacts {
			out := appendSupport(cur, goal.ExtraSupport)
			out = appendNote(out, judgmentNote(j))
			title := j.TitleTW
			if title == "" {
				title = "再接輔助"
			}
			detail := j.DetailTW
			if detail == "" {
				detail = "目前配裝已有主技能，Agent 繼續接輔助。"
			}
			return out, title, markLocal(detail), "skills", false
		}
	}
	if goal.ExtraItem.Slot != "" {
		found := false
		for _, it := range cur.Items {
			if it.Slot == goal.ExtraItem.Slot {
				found = true
				break
			}
		}
		if !found {
			out := upsertItem(cur, goal.ExtraItem)
			return out, "裝備戒指", markLocal("目前配裝已有主手，Agent 繼續補戒指。"), "items", false
		}
	}
	return cur, "", "", "", true
}

var continueNodes = []int{34006, 22419, 17248, 11311, 18970, 18845, 42857}

// ContinueImported adds a further judged change when the imported snapshot
// already matches the whole recipe, so the Agent does not stop after reading it.
func ContinueImported(live Snapshot) (next Snapshot, title, detail, tab string, ok bool) {
	for _, id := range continueNodes {
		if !hasNode(live, id) {
			return withNodes(live, []int{id}), "再點天賦",
				"既有配裝已對上目標，Agent 繼續補天賦。", "tree", true
		}
	}
	if len(live.Skills) > 0 && len(live.Skills[0].Gems) > 0 {
		g := live.Skills[0].Gems[0]
		if g.Level < 20 || g.Quality < 20 {
			out := cloneSnap(live)
			if out.Skills[0].Gems[0].Level < 20 {
				out.Skills[0].Gems[0].Level = 20
			}
			if out.Skills[0].Gems[0].Quality < 20 {
				out.Skills[0].Gems[0].Quality = 20
			}
			return out, "強化主技能", "既有配裝已有主技能，Agent 把等級／品質拉滿。", "skills", true
		}
	}
	if len(live.Items) < 2 {
		out := upsertItem(live, rareRing())
		return out, "裝備戒指", "既有配裝已有核心，Agent 繼續補戒指。", "items", true
	}
	return live, "", "", "", false
}

// ParseImported accepts PoE2 XML or a PoB share code.
func ParseImported(raw string) Snapshot {
	xml := strings.TrimSpace(raw)
	if xml == "" {
		return BlankStart()
	}
	if !strings.Contains(xml, "<PathOfBuilding") {
		if decoded, err := DecodePobCode(xml); err == nil && strings.Contains(decoded, "<PathOfBuilding") {
			xml = decoded
		}
	}
	return ParseSnapshot(xml)
}

func chooseDescriptionStep(cur Snapshot, goal Goal, st *walkState) (next Snapshot, title, detail, tab string, ok bool) {
	restore := setExamSnapshot(&cur)
	defer restore()
	mainID := primarySkillID(cur, goal)
	if mainID == "" {
		return cur, "", "", "", false
	}
	main := LookupGem(mainID)
	if main == nil {
		return cur, "", "", "", false
	}
	noted := func(title string) bool {
		return title != "" && strings.Contains(cur.Notes, title)
	}

	if !st.companionDone {
		st.companionDone = true
		if comp, j := BestCompanionActive(main); comp != nil && j.Interacts && !noted(j.TitleTW) {
			g := gemFromInfo(comp)
			if g.SkillID != "" && g.SkillID != mainID && !hasSkill(cur, g.SkillID) {
				out := appendSkillGroup(cur, g)
				out = appendNote(out, judgmentNote(j))
				return out, j.TitleTW, j.DetailTW, "skills", true
			}
		}
	}
	if !st.supportDone {
		st.supportDone = true
		if sup, j := BestSupportFor(main, goal.SupportID); sup != nil && j.Interacts && !noted(j.TitleTW) {
			g := gemFromInfo(sup)
			if g.SkillID != "" && !hasSkill(cur, g.SkillID) {
				out := appendSupport(cur, g)
				out = appendNote(out, judgmentNote(j))
				return out, j.TitleTW, j.DetailTW, "skills", true
			}
		}
	}
	if !st.uniqueDone {
		st.uniqueDone = true
		if u, j := BestUniqueFor(main); u != nil && j.Interacts && !noted(j.TitleTW) && !hasDescribedItem(cur, u) {
			out := upsertItem(cur, itemFromDescribed(u))
			out = appendNote(out, judgmentNote(j))
			return out, j.TitleTW, j.DetailTW, "items", true
		}
	}
	if !st.passiveDone {
		st.passiveDone = true
		if p, j := BestPassiveFor(main); p != nil && j.Interacts && p.NodeID != 0 && !hasNode(cur, p.NodeID) && !noted(j.TitleTW) {
			out := withNodes(cur, []int{p.NodeID})
			out = appendNote(out, judgmentNote(j))
			return out, j.TitleTW, j.DetailTW, "tree", true
		}
	}
	if !st.ascendancyDone {
		st.ascendancyDone = true
		if a, j := BestAscendancyFor(main, goal.Ascendancy); a != nil && j.Interacts && a.NodeID != 0 && !hasNode(cur, a.NodeID) && !noted(j.TitleTW) {
			out := withNodes(cur, []int{a.NodeID})
			out = appendNote(out, judgmentNote(j))
			return out, j.TitleTW, j.DetailTW, "tree", true
		}
	}
	if !st.buffDone {
		st.buffDone = true
		if buff, j := BestPersistentModifier(main); buff != nil && j.Interacts && !noted(j.TitleTW) {
			g := gemFromInfo(buff)
			if g.SkillID != "" && g.SkillID != mainID && !hasSkill(cur, g.SkillID) {
				out := appendSkillGroup(cur, g)
				out = appendNote(out, judgmentNote(j))
				return out, j.TitleTW, j.DetailTW, "skills", true
			}
		}
	}
	if !st.conditionalBlock {
		st.conditionalBlock = true
		if other, j := FirstConditionalBlock(main); other != nil && !j.Interacts && j.TitleTW != "" && !noted(j.TitleTW) {
			out := appendNote(cur, judgmentNote(j))
			tab := "tree"
			if other.NodeID == 0 {
				tab = "skills"
			}
			return out, j.TitleTW, j.DetailTW, tab, true
		}
	}
	if !st.chainDone {
		st.chainDone = true
		if other, bridge, j := BestChainFor(main, goal.Ascendancy); other != nil && bridge != nil && j.Interacts && !noted(j.TitleTW) {
			out := applyChain(cur, other, bridge, j)
			tab := "skills"
			if bridge.NodeID != 0 {
				tab = "tree"
			}
			return out, j.TitleTW, j.DetailTW, tab, true
		}
	}
	if !st.rejectedChain {
		st.rejectedChain = true
		if other, j := FirstRejectedChain(main); other != nil && !j.Interacts && j.TitleTW != "" && !noted(j.TitleTW) {
			out := appendNote(cur, judgmentNote(j))
			return out, j.TitleTW, j.DetailTW, "skills", true
		}
	}
	if !st.nonInteract {
		st.nonInteract = true
		if other, j := FirstNonInteraction(main); other != nil && !j.Interacts && j.TitleTW != "" && !noted(j.TitleTW) {
			out := appendNote(cur, judgmentNote(j))
			return out, j.TitleTW, j.DetailTW, "skills", true
		}
	}
	if !st.nonInteractItem {
		st.nonInteractItem = true
		if other, j := FirstNonInteractionItem(main); other != nil && !j.Interacts && j.TitleTW != "" && !noted(j.TitleTW) {
			out := appendNote(cur, judgmentNote(j))
			return out, j.TitleTW, j.DetailTW, "items", true
		}
	}
	return cur, "", "", "", false
}
