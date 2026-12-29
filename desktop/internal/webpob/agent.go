package webpob

import (
	"regexp"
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

func classStart(className string) []int {
	switch className {
	case "Monk":
		return []int{44683}
	case "Mercenary":
		return []int{50986}
	default:
		return []int{54447}
	}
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
			"40% increased Damage",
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
	raw := strings.ToLower(strings.TrimSpace(goalTw))
	orig := strings.TrimSpace(goalTw)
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
	out.Skills = append([]SkillGroup(nil), s.Skills...)
	for i := range out.Skills {
		out.Skills[i].Gems = append([]Gem(nil), out.Skills[i].Gems...)
	}
	out.Items = append([]Item(nil), s.Items...)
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
	for i := range out.Items {
		if out.Items[i].Slot == it.Slot {
			id := out.Items[i].ID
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
	if len(out.Skills) == 0 {
		out.Skills = []SkillGroup{{Gems: []Gem{g}}}
		return out
	}
	out.Skills[0].Gems = append(out.Skills[0].Gems, g)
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
		out := cloneSnap(cur)
		out.ClassName = goal.ClassName
		out.Level = 90
		out.Ascendancy = ""
		out.Nodes = classStart(goal.ClassName)
		return out, "職業改為" + goal.ClassTW,
			"Agent 判斷此目標走" + goal.ClassTW + "，只顯示這一條結果。", "overview", false
	}
	if goal.Ascendancy != "" && cur.Ascendancy != goal.Ascendancy {
		out := cloneSnap(cur)
		out.Ascendancy = goal.Ascendancy
		out.Level = 90
		return out, "昇華：" + goal.AscendTW,
			"Agent 選定" + goal.AscendTW + "（" + goal.ClassTW + "），不套用其他職業的昇華。", "tree", false
	}
	if missingAnyNode(cur, goal.Tree) {
		out := withNodes(cur, goal.Tree)
		title := goal.TreeTitleTW
		if title == "" {
			title = "配置天賦"
		}
		return out, title, "Agent 依" + goal.ClassTW + "目標點出天賦路徑。", "tree", false
	}
	if goal.SkillID != "" && !hasSkill(cur, goal.SkillID) {
		out := cloneSnap(cur)
		out.Skills = []SkillGroup{{Gems: []Gem{{
			NameSpec: goal.SkillName,
			SkillID:  goal.SkillID,
			Level:    20,
			Quality:  20,
		}}}}
		return out, "主技能：" + goal.SkillTW,
			"Agent 把主技能換成" + goal.SkillTW + "。", "skills", false
	}
	if next, title, detail, tab, ok := chooseDescriptionStep(cur, goal, st); ok {
		return next, title, detail, tab, false
	}
	if goal.Weapon.Slot != "" && !hasGoalWeapon(cur, goal) {
		out := upsertItem(cur, goal.Weapon)
		title := goal.WeaponTitleTW
		if title == "" {
			title = "裝備主手"
		}
		return out, title, "Agent 為主手換上符合" + goal.ClassTW + "的武器。", "items", false
	}
	if len(goal.ExtraTree) > 0 && missingAnyNode(cur, goal.ExtraTree) {
		out := withNodes(cur, goal.ExtraTree)
		return out, "再點天賦", "目前配裝已有核心技能，Agent 繼續補天賦。", "tree", false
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
			return out, title, detail, "skills", false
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
			return out, "裝備戒指", "目前配裝已有主手，Agent 繼續補戒指。", "items", false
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

var (
	reClassName  = regexp.MustCompile(`className="([^"]*)"`)
	reAscendName = regexp.MustCompile(`ascendClassName="([^"]*)"`)
	reNodes      = regexp.MustCompile(`\snodes="([^"]*)"`)
	reSkillID    = regexp.MustCompile(`skillId="([^"]*)"`)
	reNameSpec   = regexp.MustCompile(`nameSpec="([^"]*)"`)
	reSkillBlock = regexp.MustCompile(`(?is)<Skill\b([^>]*)>(.*?)</Skill>`)
	reSkillSlot  = regexp.MustCompile(`\bslot="([^"]*)"`)
	reSlotName   = regexp.MustCompile(`<Slot name="([^"]*)"`)
	reItemBlock  = regexp.MustCompile(`(?s)<Item id="[^"]*">\s*(.*?)\s*</Item>`)
)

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

// ParseSnapshot reads the fields the Agent needs from a PoE2 XML document.
func ParseSnapshot(xml string) Snapshot {
	s := Snapshot{Name: "流亡估價師配裝", Level: 1}
	if m := reClassName.FindStringSubmatch(xml); len(m) == 2 && m[1] != "" {
		s.ClassName = m[1]
	}
	if m := reAscendName.FindStringSubmatch(xml); len(m) == 2 && m[1] != "" && m[1] != "None" {
		s.Ascendancy = m[1]
	}
	if m := reNodes.FindStringSubmatch(xml); len(m) == 2 {
		s.Nodes = nil
		for _, p := range strings.Split(m[1], ",") {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			n, err := strconv.Atoi(p)
			if err == nil {
				s.Nodes = append(s.Nodes, n)
			}
		}
	}
	if groups := parseSkillGroups(xml); len(groups) > 0 {
		s.Skills = groups
	}
	slots := reSlotName.FindAllStringSubmatch(xml, -1)
	blocks := reItemBlock.FindAllStringSubmatch(xml, -1)
	for i, sl := range slots {
		it := Item{ID: i + 1, Slot: sl[1]}
		if i < len(blocks) {
			it.Lines = strings.Split(strings.TrimSpace(blocks[i][1]), "\n")
		} else {
			it.Lines = []string{"Rarity: RARE", "Imported", "--------"}
		}
		s.Items = append(s.Items, it)
	}
	if s.ClassName == "" {
		s.ClassName = "Witch"
	}
	if len(s.Nodes) == 0 {
		s.Nodes = classStart(s.ClassName)
	}
	if len(s.Skills) == 0 {
		s.Skills = placeholderSkills()
	}
	if s.Level <= 1 && s.ClassName != "Witch" && s.Ascendancy != "" {
		s.Level = 90
	}
	return s
}

func parseSkillGroups(xml string) []SkillGroup {
	blocks := reSkillBlock.FindAllStringSubmatch(xml, -1)
	if len(blocks) == 0 {
		ids := reSkillID.FindAllStringSubmatch(xml, -1)
		names := reNameSpec.FindAllStringSubmatch(xml, -1)
		if len(ids) == 0 {
			return nil
		}
		gems := make([]Gem, 0, len(ids))
		for i, id := range ids {
			g := Gem{SkillID: id[1], Level: 1}
			if i < len(names) {
				g.NameSpec = names[i][1]
			}
			gems = append(gems, g)
		}
		return []SkillGroup{{Gems: gems}}
	}
	out := make([]SkillGroup, 0, len(blocks))
	for _, block := range blocks {
		grp := SkillGroup{}
		if len(block) > 1 {
			if m := reSkillSlot.FindStringSubmatch(block[1]); len(m) == 2 {
				grp.Slot = m[1]
			}
		}
		inner := ""
		if len(block) > 2 {
			inner = block[2]
		}
		ids := reSkillID.FindAllStringSubmatch(inner, -1)
		names := reNameSpec.FindAllStringSubmatch(inner, -1)
		for i, id := range ids {
			g := Gem{SkillID: id[1], Level: 1}
			if i < len(names) {
				g.NameSpec = names[i][1]
			}
			grp.Gems = append(grp.Gems, g)
		}
		if len(grp.Gems) > 0 {
			out = append(out, grp)
		}
	}
	return out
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
