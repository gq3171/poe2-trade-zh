package webpob

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Gem is one socketed skill or support in a PoB XML skill group.
type Gem struct {
	NameSpec           string
	SkillID            string
	Level              int
	Quality            int
	Disabled           bool
	Count              int
	StageCount         int
	SkillPart          int
	StatSet            int
	SkillMinion        string
	SkillMinionSkill   int
	SkillMinionItemSet string
	FromItem           bool
	MineCount          int
	NoReservation      bool
}

// SkillGroup is a socket group in the PoB XML <Skills> section.
type SkillGroup struct {
	ID         string
	Label      string
	Slot       string
	Source     string
	Disabled   bool
	FullDPS    bool
	MainActive int
	WeaponSets []int
	SkillPart  int
	StatSet    int
	StageCount int
	Gems       []Gem
}

// SkillSetData is one PoB <SkillSet>.
type SkillSetData struct {
	ID             string
	Title          string
	Skills         []SkillGroup
	MainSkillGroup int
}

// ItemSetData is one PoB <ItemSet> (slot map into the item pool).
type ItemSetData struct {
	ID        string
	Title     string
	WeaponSet int
	Slots     []Item // Slot, ID, StoreID, Active; Lines unused
}

// Item is a pasted item block stored in <Items>.
type Item struct {
	ID      int
	StoreID string // WebPoB store item id (UUID or numeric string)
	Slot    string
	Lines   []string
	Active  bool // flask / charm Slot active="true"
}

// NodeOverride is a Spec <Override> (conquered notables, tattoos).
type NodeOverride struct {
	NodeID      int
	Name        string
	ConqueredBy string
	Stats       []string
}

// TreeSpecData is one PoB <Spec> (shared + weapon-set nodes, jewels, overrides).
type TreeSpecData struct {
	Title         string
	Nodes         []int
	WeaponSet1    []int
	WeaponSet2    []int
	WeaponSet3    []int
	Mastery       map[int]string
	Jewels        map[int]int
	JewelRefs     map[int]string // socketedJewels values as store item ids
	AttrStr       []int
	AttrDex       []int
	AttrInt       []int
	NodeOverrides []NodeOverride
}

// ConfigInput is one PoB <ConfigSet><Input>.
type ConfigInput struct {
	Name   string
	Kind   string // boolean, number, string
	Bool   bool
	Number float64
	Text   string
}

// PlannerNote is one <WebPoBPlanner><SlotNote>.
type PlannerNote struct {
	Slot string
	Mode string
	Text string
}

// Snapshot is one complete PoE2 Path of Building XML document.
type Snapshot struct {
	Name                string
	Level               int
	ClassName           string
	Ascendancy          string
	SecondaryAscendancy string
	ActiveWeaponSet     int
	Nodes               []int
	WeaponSet1          []int
	WeaponSet2          []int
	WeaponSet3          []int
	Mastery             map[int]string
	Jewels              map[int]int
	JewelRefs           map[int]string
	AttrStr             []int
	AttrDex             []int
	AttrInt             []int
	NodeOverrides       []NodeOverride
	TreeSpecs           []TreeSpecData
	ActiveTreeSpec      int
	Skills              []SkillGroup
	MainSkillGroup      int
	SkillSets           []SkillSetData
	ActiveSkillSet      int
	Items               []Item
	ItemSets            []ItemSetData
	ActiveItemSet       int
	Notes               string
	Config              []ConfigInput
	Bandit              string
	PlannerName         string
	PlannerAuthor       string
	PlannerDesc         string
	PlannerSlotNotes    []PlannerNote
	Tab                 string
}

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
	)
	return r.Replace(s)
}

func xmlUnescape(s string) string {
	r := strings.NewReplacer(
		"&quot;", `"`,
		"&lt;", "<",
		"&gt;", ">",
		"&amp;", "&",
	)
	return r.Replace(s)
}

func joinNodes(ids []int) string {
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ",")
}

func treeClassID(className string) string {
	switch className {
	case "Ranger":
		return "1"
	case "Huntress":
		return "2"
	case "Warrior":
		return "3"
	case "Mercenary":
		return "4"
	case "Druid":
		return "5"
	case "Witch":
		return "6"
	case "Sorceress":
		return "7"
	case "Monk":
		return "8"
	case "Duelist":
		return "3"
	case "Shadow":
		return "4"
	default:
		return "7"
	}
}

func classInternalID(className string) string {
	switch className {
	case "Witch":
		return "1"
	case "Ranger":
		return "2"
	case "Duelist":
		return "3"
	case "Shadow":
		return "4"
	case "Warrior":
		return "6"
	case "Sorceress":
		return "7"
	case "Huntress":
		return "8"
	case "Mercenary":
		return "9"
	case "Monk":
		return "10"
	case "Druid":
		return "11"
	default:
		return "7"
	}
}

// ascendInternalID maps an ascendancy (English name, official zh-TW name, or
// alias — normalized through lookupAscendancySpec) to the WebPoB frontend's
// ascendClassId and ascendClassInternalId. Empty or unknown names keep the
// old "0"/"" behavior.
func ascendInternalID(ascendancy string) (ascendClassID, internalID string) {
	name := strings.TrimSpace(ascendancy)
	if name == "" {
		return "0", ""
	}
	if spec, ok := lookupAscendancySpec(name); ok {
		name = spec.En
	}
	switch name {
	case "Infernalist":
		return "1", "Witch1"
	case "Blood Mage":
		return "2", "Witch2"
	case "Lich":
		return "3", "Witch3"
	case "Abyssal Lich":
		return "4", "Witch3b"
	case "Stormweaver":
		return "1", "Sorceress1"
	case "Chronomancer":
		return "2", "Sorceress2"
	case "Disciple of Varashta":
		return "3", "Sorceress3"
	case "Martial Artist":
		return "1", "Monk1"
	case "Invoker":
		return "2", "Monk2"
	case "Acolyte of Chayula":
		return "3", "Monk3"
	case "Tactician":
		return "1", "Mercenary1"
	case "Witchhunter":
		return "2", "Mercenary2"
	case "Gemling Legionnaire":
		return "3", "Mercenary3"
	case "Deadeye":
		return "1", "Ranger1"
	case "Pathfinder":
		return "2", "Ranger3"
	case "Amazon":
		return "1", "Huntress1"
	case "Spirit Walker":
		return "2", "Huntress2"
	case "Ritualist":
		return "3", "Huntress3"
	case "Titan":
		return "1", "Warrior1"
	case "Warbringer":
		return "2", "Warrior2"
	case "Smith of Kitava":
		return "3", "Warrior3"
	case "Oracle":
		return "1", "Druid1"
	case "Shaman":
		return "2", "Druid2"
	case "Master at Arms":
		return "1", "Duelist1"
	case "Knight":
		return "2", "Duelist2"
	case "Assassin":
		return "1", "Shadow1"
	case "Infiltrator":
		return "2", "Shadow2"
	default:
		return "0", ""
	}
}

func renderSkills(groups []SkillGroup) string {
	var b strings.Builder
	for _, g := range groups {
		enabled := "true"
		if g.Disabled {
			enabled = "false"
		}
		main := g.MainActive
		if main < 1 {
			main = 1
		}
		sets := g.WeaponSets
		if len(sets) == 0 {
			sets = []int{1, 2, 3}
		}
		b.WriteString("\n      <Skill enabled=\"" + enabled + "\"")
		fmt.Fprintf(&b, ` mainActiveSkill="%d" mainActiveSkillCalcs="%d"`, main, main)
		if g.FullDPS {
			b.WriteString(` includeInFullDPS="true"`)
		}
		if g.Label != "" {
			fmt.Fprintf(&b, ` label="%s"`, xmlEscape(g.Label))
		}
		if g.Slot != "" {
			fmt.Fprintf(&b, ` slot="%s"`, xmlEscape(g.Slot))
		}
		if g.Source != "" {
			fmt.Fprintf(&b, ` source="%s"`, xmlEscape(g.Source))
		}
		if g.SkillPart > 0 {
			fmt.Fprintf(&b, ` skillPart="%d" skillPartCalcs="%d"`, g.SkillPart, g.SkillPart)
		}
		if g.StatSet > 0 {
			fmt.Fprintf(&b, ` statSetIndex="%d" statSetIndexCalcs="%d"`, g.StatSet, g.StatSet)
		}
		if g.StageCount > 0 {
			fmt.Fprintf(&b, ` skillStageCount="%d"`, g.StageCount)
		}
		for _, n := range []int{1, 2, 3} {
			on := "false"
			for _, s := range sets {
				if s == n {
					on = "true"
					break
				}
			}
			fmt.Fprintf(&b, ` set%d="%s"`, n, on)
		}
		b.WriteByte('>')
		for _, gem := range g.Gems {
			b.WriteString(renderGem(gem))
		}
		b.WriteString("</Skill>")
	}
	return b.String()
}

func renderGem(gem Gem) string {
	level := gem.Level
	if level <= 0 {
		level = 1
	}
	enabled := "true"
	if gem.Disabled {
		enabled = "false"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<Gem nameSpec="%s" skillId="%s" level="%d" quality="%d" enabled="%s"`,
		xmlEscape(gem.NameSpec), xmlEscape(gem.SkillID), level, gem.Quality, enabled)
	if gem.Count > 0 {
		fmt.Fprintf(&b, ` count="%d"`, gem.Count)
	}
	if gem.SkillPart > 0 {
		fmt.Fprintf(&b, ` skillPart="%d" skillPartCalcs="%d"`, gem.SkillPart, gem.SkillPart)
	}
	if gem.StatSet > 0 {
		fmt.Fprintf(&b, ` statSetIndex="%d" statSetIndexCalcs="%d"`, gem.StatSet, gem.StatSet)
	}
	if gem.StageCount > 0 {
		fmt.Fprintf(&b, ` skillStageCount="%d"`, gem.StageCount)
	}
	if gem.SkillMinion != "" {
		fmt.Fprintf(&b, ` skillMinion="%s"`, xmlEscape(gem.SkillMinion))
	}
	if gem.SkillMinionSkill > 0 {
		fmt.Fprintf(&b, ` skillMinionSkill="%d"`, gem.SkillMinionSkill)
	}
	if gem.SkillMinionItemSet != "" {
		fmt.Fprintf(&b, ` skillMinionItemSet="%s"`, xmlEscape(gem.SkillMinionItemSet))
	}
	if gem.FromItem {
		b.WriteString(` fromItem="true"`)
	}
	if gem.MineCount > 0 {
		fmt.Fprintf(&b, ` skillMineCount="%d"`, gem.MineCount)
	}
	if gem.NoReservation {
		b.WriteString(` noReservation="true"`)
	}
	b.WriteString(`/>`)
	return b.String()
}

func renderAllSkills(s Snapshot) string {
	sets := s.SkillSets
	if len(sets) == 0 {
		return renderSkillSet(SkillSetData{ID: "1", Skills: s.Skills, MainSkillGroup: s.MainSkillGroup})
	}
	sets = append([]SkillSetData(nil), sets...)
	idx := s.ActiveSkillSet
	if idx < 0 || idx >= len(sets) {
		idx = 0
	}
	sets[idx].Skills = s.Skills
	sets[idx].MainSkillGroup = s.MainSkillGroup
	var b strings.Builder
	for i, set := range sets {
		if i > 0 {
			b.WriteByte('\n')
		}
		if set.ID == "" {
			set.ID = strconv.Itoa(i + 1)
		}
		b.WriteString(renderSkillSet(set))
	}
	return b.String()
}

func renderSkillSet(set SkillSetData) string {
	id := set.ID
	if id == "" {
		id = "1"
	}
	title := ""
	if set.Title != "" {
		title = fmt.Sprintf(` title="%s"`, xmlEscape(set.Title))
	}
	inner := renderSkills(set.Skills)
	if strings.TrimSpace(inner) == "" {
		return fmt.Sprintf(`    <SkillSet id="%s"%s></SkillSet>`, xmlEscape(id), title)
	}
	return fmt.Sprintf(`    <SkillSet id="%s"%s>%s`+"\n    </SkillSet>", xmlEscape(id), title, inner)
}

func renderAllItems(s Snapshot) string {
	ws := s.ActiveWeaponSet
	if ws < 1 {
		ws = 1
	}
	pool := s.Items
	sets := s.ItemSets
	if len(sets) == 0 {
		return renderItems(pool, ws)
	}
	var b strings.Builder
	seen := map[int]bool{}
	for _, it := range pool {
		id := it.ID
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		fmt.Fprintf(&b, "    <Item id=\"%d\">\n%s\n    </Item>\n", id, xmlEscape(strings.Join(it.Lines, "\n")))
	}
	for i, set := range sets {
		setWS := set.WeaponSet
		if setWS < 1 {
			setWS = ws
		}
		id := set.ID
		if id == "" {
			id = strconv.Itoa(i + 1)
		}
		title := ""
		if set.Title != "" {
			title = fmt.Sprintf(` title="%s"`, xmlEscape(set.Title))
		}
		fmt.Fprintf(&b, `    <ItemSet id="%s"%s weaponSet="%d" useSecondWeaponSet="%s">`,
			xmlEscape(id), title, setWS, boolXML(setWS == 2))
		slots := set.Slots
		if i == s.ActiveItemSet && len(slots) == 0 {
			for _, it := range pool {
				if it.Slot != "" {
					slots = append(slots, it)
				}
			}
		}
		for _, it := range slots {
			if it.Slot == "" || it.ID <= 0 {
				continue
			}
			active := ""
			if it.Active {
				active = ` active="true"`
			}
			fmt.Fprintf(&b, "\n      <Slot name=\"%s\" itemId=\"%d\"%s />", xmlEscape(normalizeEquipmentSlot(it.Slot)), it.ID, active)
		}
		if i == s.ActiveItemSet {
			for nodeID, itemID := range s.Jewels {
				fmt.Fprintf(&b, "\n      <Slot name=\"Jewel Socket %d\" itemId=\"%d\" />", nodeID, itemID)
			}
		}
		b.WriteString("\n    </ItemSet>")
		if i < len(sets)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func renderItems(items []Item, weaponSet int) string {
	if weaponSet < 1 {
		weaponSet = 1
	}
	ws := fmt.Sprintf(` weaponSet="%d" useSecondWeaponSet="%s"`, weaponSet, boolXML(weaponSet == 2))
	if len(items) == 0 {
		return `    <ItemSet id="1"` + ws + `></ItemSet>`
	}
	var b strings.Builder
	for _, it := range items {
		if it.ID <= 0 {
			continue
		}
		fmt.Fprintf(&b, "    <Item id=\"%d\">\n%s\n    </Item>\n", it.ID, xmlEscape(strings.Join(it.Lines, "\n")))
	}
	fmt.Fprintf(&b, `    <ItemSet id="1"%s>`, ws)
	for _, it := range items {
		if it.Slot == "" {
			continue
		}
		active := ""
		if it.Active {
			active = ` active="true"`
		}
		fmt.Fprintf(&b, "\n      <Slot name=\"%s\" itemId=\"%d\"%s />", xmlEscape(normalizeEquipmentSlot(it.Slot)), it.ID, active)
	}
	b.WriteString("\n    </ItemSet>")
	return b.String()
}

func boolXML(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func renderTree(s Snapshot) string {
	specs := s.TreeSpecs
	if len(specs) == 0 {
		specs = []TreeSpecData{snapshotTree(s)}
	} else {
		specs = append([]TreeSpecData(nil), specs...)
		idx := s.ActiveTreeSpec
		if idx < 0 || idx >= len(specs) {
			idx = 0
		}
		specs[idx] = snapshotTree(s)
	}
	active := s.ActiveTreeSpec + 1
	if active < 1 {
		active = 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<Tree activeSpec=\"%d\">\n", active)
	className := effectiveClassName(s.ClassName, s.Ascendancy)
	for _, spec := range specs {
		b.WriteString(renderSpec(s, spec, className))
	}
	b.WriteString("</Tree>")
	return b.String()
}

func snapshotTree(s Snapshot) TreeSpecData {
	title := s.Name
	if title == "" {
		title = "PoE2"
	}
	return TreeSpecData{
		Title:         title,
		Nodes:         append([]int(nil), s.Nodes...),
		WeaponSet1:    append([]int(nil), s.WeaponSet1...),
		WeaponSet2:    append([]int(nil), s.WeaponSet2...),
		WeaponSet3:    append([]int(nil), s.WeaponSet3...),
		Mastery:       cloneIntStringMap(s.Mastery),
		Jewels:        cloneIntIntMap(s.Jewels),
		JewelRefs:     cloneIntStringMap(s.JewelRefs),
		AttrStr:       append([]int(nil), s.AttrStr...),
		AttrDex:       append([]int(nil), s.AttrDex...),
		AttrInt:       append([]int(nil), s.AttrInt...),
		NodeOverrides: append([]NodeOverride(nil), s.NodeOverrides...),
	}
}

func applyTree(s *Snapshot, spec TreeSpecData) {
	s.Nodes = append([]int(nil), spec.Nodes...)
	s.WeaponSet1 = append([]int(nil), spec.WeaponSet1...)
	s.WeaponSet2 = append([]int(nil), spec.WeaponSet2...)
	s.WeaponSet3 = append([]int(nil), spec.WeaponSet3...)
	s.Mastery = cloneIntStringMap(spec.Mastery)
	s.Jewels = cloneIntIntMap(spec.Jewels)
	s.JewelRefs = cloneIntStringMap(spec.JewelRefs)
	s.AttrStr = append([]int(nil), spec.AttrStr...)
	s.AttrDex = append([]int(nil), spec.AttrDex...)
	s.AttrInt = append([]int(nil), spec.AttrInt...)
	s.NodeOverrides = append([]NodeOverride(nil), spec.NodeOverrides...)
	if spec.Title != "" {
		s.Name = spec.Title
	}
}

func cloneIntStringMap(m map[int]string) map[int]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[int]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func cloneIntIntMap(m map[int]int) map[int]int {
	if len(m) == 0 {
		return nil
	}
	out := make(map[int]int, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func renderSpec(s Snapshot, spec TreeSpecData, className string) string {
	ascendClassID, ascendInternal := ascendInternalID(s.Ascendancy)
	ascendInternalAttr := ""
	if ascendInternal != "" {
		ascendInternalAttr = fmt.Sprintf(` ascendClassInternalId="%s"`, xmlEscape(ascendInternal))
	}
	title := spec.Title
	if title == "" {
		title = s.Name
	}
	if title == "" {
		title = "PoE2"
	}
	ws1, ws2, ws3 := joinNodes(spec.WeaponSet1), joinNodes(spec.WeaponSet2), joinNodes(spec.WeaponSet3)
	wsAttrs := fmt.Sprintf(` weaponSet1Nodes="%s" weaponSet2Nodes="%s"`, ws1, ws2)
	if ws3 != "" {
		wsAttrs += ` weaponSet3Nodes="` + ws3 + `"`
	}
	mastery := ""
	if len(spec.Mastery) > 0 {
		ids := make([]int, 0, len(spec.Mastery))
		for id := range spec.Mastery {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		parts := make([]string, 0, len(ids))
		for _, id := range ids {
			parts = append(parts, fmt.Sprintf("{%d,%s}", id, xmlEscape(spec.Mastery[id])))
		}
		mastery = ` masteryEffects="` + strings.Join(parts, ",") + `"`
	}
	hasChildren := len(spec.WeaponSet1) > 0 || len(spec.WeaponSet2) > 0 || len(spec.WeaponSet3) > 0 ||
		len(spec.Jewels) > 0 || len(spec.AttrStr)+len(spec.AttrDex)+len(spec.AttrInt) > 0 || len(spec.NodeOverrides) > 0
	header := fmt.Sprintf(`    <Spec title="%s" treeVersion="1_0" classId="%s" classInternalId="%s" ascendClassId="%s"%s nodes="%s"%s%s`,
		xmlEscape(title), treeClassID(className), classInternalID(className), ascendClassID, ascendInternalAttr, joinNodes(spec.Nodes), wsAttrs, mastery)
	if !hasChildren {
		return header + "/>\n"
	}
	var b strings.Builder
	b.WriteString(header + ">\n")
	if len(spec.WeaponSet1) > 0 {
		fmt.Fprintf(&b, `      <WeaponSet1 nodes="%s" />`+"\n", ws1)
	}
	if len(spec.WeaponSet2) > 0 {
		fmt.Fprintf(&b, `      <WeaponSet2 nodes="%s" />`+"\n", ws2)
	}
	if len(spec.WeaponSet3) > 0 {
		fmt.Fprintf(&b, `      <WeaponSet3 nodes="%s" />`+"\n", ws3)
	}
	if len(spec.Jewels) > 0 {
		b.WriteString("      <Sockets>\n")
		nodeIDs := make([]int, 0, len(spec.Jewels))
		for nodeID := range spec.Jewels {
			nodeIDs = append(nodeIDs, nodeID)
		}
		sort.Ints(nodeIDs)
		for _, nodeID := range nodeIDs {
			fmt.Fprintf(&b, `        <Socket nodeId="%d" itemId="%d" />`+"\n", nodeID, spec.Jewels[nodeID])
		}
		b.WriteString("      </Sockets>\n")
	}
	if len(spec.AttrStr)+len(spec.AttrDex)+len(spec.AttrInt) > 0 || len(spec.NodeOverrides) > 0 {
		b.WriteString("      <Overrides>\n")
		if len(spec.AttrStr)+len(spec.AttrDex)+len(spec.AttrInt) > 0 {
			fmt.Fprintf(&b, `        <AttributeOverride strNodes="%s" dexNodes="%s" intNodes="%s" />`+"\n",
				joinNodes(spec.AttrStr), joinNodes(spec.AttrDex), joinNodes(spec.AttrInt))
		}
		for _, ov := range spec.NodeOverrides {
			dn, owner := "", ""
			if ov.Name != "" {
				dn = fmt.Sprintf(` dn="%s"`, xmlEscape(ov.Name))
			}
			if ov.ConqueredBy != "" {
				owner = fmt.Sprintf(` conqueredBy="%s"`, xmlEscape(ov.ConqueredBy))
			}
			if len(ov.Stats) == 0 {
				fmt.Fprintf(&b, `        <Override nodeId="%d"%s%s />`+"\n", ov.NodeID, dn, owner)
				continue
			}
			fmt.Fprintf(&b, `        <Override nodeId="%d"%s%s>`+"\n", ov.NodeID, dn, owner)
			for _, st := range ov.Stats {
				b.WriteString("          " + xmlEscape(st) + "\n")
			}
			b.WriteString("        </Override>\n")
		}
		b.WriteString("      </Overrides>\n")
	}
	b.WriteString("    </Spec>\n")
	return b.String()
}

func renderConfig(inputs []ConfigInput) string {
	if len(inputs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n<Config activeConfigSet=\"1\">\n    <ConfigSet id=\"1\">\n")
	for _, in := range inputs {
		if strings.TrimSpace(in.Name) == "" {
			continue
		}
		switch in.Kind {
		case "boolean":
			fmt.Fprintf(&b, `      <Input name="%s" boolean="%s" />`+"\n", xmlEscape(in.Name), boolXML(in.Bool))
		case "number":
			fmt.Fprintf(&b, `      <Input name="%s" number="%s" />`+"\n", xmlEscape(in.Name), strconv.FormatFloat(in.Number, 'f', -1, 64))
		default:
			fmt.Fprintf(&b, `      <Input name="%s" string="%s" />`+"\n", xmlEscape(in.Name), xmlEscape(in.Text))
		}
	}
	b.WriteString("    </ConfigSet>\n  </Config>")
	return b.String()
}

func renderPlanner(s Snapshot) string {
	if s.PlannerName == "" && s.PlannerAuthor == "" && s.PlannerDesc == "" && len(s.PlannerSlotNotes) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n  <WebPoBPlanner version=\"1\"")
	if s.PlannerName != "" {
		fmt.Fprintf(&b, ` name="%s"`, xmlEscape(s.PlannerName))
	}
	if s.PlannerAuthor != "" {
		fmt.Fprintf(&b, ` author="%s"`, xmlEscape(s.PlannerAuthor))
	}
	b.WriteString(">\n")
	if s.PlannerDesc != "" {
		fmt.Fprintf(&b, "    <Description>%s</Description>\n", xmlEscape(s.PlannerDesc))
	}
	for _, n := range s.PlannerSlotNotes {
		mode := n.Mode
		if mode == "" {
			mode = "prepend"
		}
		fmt.Fprintf(&b, `    <SlotNote slot="%s" mode="%s">%s</SlotNote>`+"\n", xmlEscape(n.Slot), xmlEscape(mode), xmlEscape(n.Text))
	}
	b.WriteString("  </WebPoBPlanner>")
	return b.String()
}

// ensureItemIDs assigns stable 1-based item ids so Slot itemId never
// serializes as 0 (ParseSnapshot drops those slots, which then looks like
// an "items" XML round-trip loss and deadlocks later writes).
func ensureItemIDs(s *Snapshot) {
	if s == nil {
		return
	}
	used := map[int]bool{}
	next := 1
	for i := range s.Items {
		id := s.Items[i].ID
		if id > 0 && !used[id] {
			used[id] = true
			if id >= next {
				next = id + 1
			}
			continue
		}
		s.Items[i].ID = next
		used[next] = true
		next++
	}
	byStore := map[string]int{}
	bySlot := map[string]int{}
	for _, it := range s.Items {
		if it.StoreID != "" {
			byStore[it.StoreID] = it.ID
		}
		if slot := normalizeEquipmentSlot(it.Slot); slot != "" {
			bySlot[slot] = it.ID
		}
	}
	for si := range s.ItemSets {
		for i := range s.ItemSets[si].Slots {
			sl := &s.ItemSets[si].Slots[i]
			if sl.StoreID != "" {
				if id, ok := byStore[sl.StoreID]; ok {
					sl.ID = id
				}
			}
			if sl.ID <= 0 {
				if id, ok := bySlot[normalizeEquipmentSlot(sl.Slot)]; ok {
					sl.ID = id
				}
			}
		}
	}
}

// campaignElementalResistPenalty is the Fire/Cold/Lightning area penalty for
// a PoE2 chapter, keyed by character/area level. Act 1 none, Act 2 −10, Act 3
// −20, Act 4 −30, Act 5 areas 54–59 −40, end of Act 5 / Act 6 (60–64) −50,
// maps/endgame (65+) −60. Chaos has no campaign penalty.
func campaignElementalResistPenalty(level int) int {
	switch {
	case level < 16:
		return 0
	case level < 31:
		return -10
	case level < 45:
		return -20
	case level < 54:
		return -30
	case level < 60:
		return -40
	case level < 65:
		return -50
	default:
		return -60
	}
}

func ensureResistPenaltyConfig(s *Snapshot) {
	if s == nil {
		return
	}
	want := float64(campaignElementalResistPenalty(s.Level))
	for i, in := range s.Config {
		if strings.EqualFold(in.Name, "resistancePenalty") {
			s.Config[i].Kind = "number"
			s.Config[i].Number = want
			return
		}
	}
	s.Config = append(s.Config, ConfigInput{Name: "resistancePenalty", Kind: "number", Number: want})
}

// RenderXML builds a PathOfBuilding2 document that WebPoB's codec treats as PoE 2.
func RenderXML(s Snapshot) string {
	ensureResistPenaltyConfig(&s)
	ensureItemIDs(&s)
	level := s.Level
	if level <= 0 {
		level = 1
	}
	className := effectiveClassName(s.ClassName, s.Ascendancy)
	ascend := s.Ascendancy
	if ascend == "" {
		ascend = "None"
	}
	notes := ""
	if strings.TrimSpace(s.Notes) != "" {
		notes = "\n<Notes>\n" + xmlEscape(s.Notes) + "\n</Notes>"
	}
	mainGroup := s.MainSkillGroup + 1
	if mainGroup < 1 {
		mainGroup = 1
	}
	ws := s.ActiveWeaponSet
	if ws < 1 {
		ws = 1
	}
	activeSkillSet := s.ActiveSkillSet + 1
	if activeSkillSet < 1 {
		activeSkillSet = 1
	}
	activeItemSet := s.ActiveItemSet + 1
	if activeItemSet < 1 {
		activeItemSet = 1
	}
	secAsc := ""
	if s.SecondaryAscendancy != "" {
		secAsc = fmt.Sprintf(` secondaryAscendClassName="%s"`, xmlEscape(s.SecondaryAscendancy))
	}
	bandit := ""
	if s.Bandit != "" {
		bandit = fmt.Sprintf(` bandit="%s"`, xmlEscape(s.Bandit))
	}
	return fmt.Sprintf(`<PathOfBuilding2>
<Build level="%d" targetVersion="1_0" className="%s" ascendClassName="%s"%s%s characterLevel="%d" mainSocketGroup="%d" activeWeaponSet="%d">
</Build>
%s
<Skills activeSkillSet="%d">
%s
</Skills>
<Items activeItemSet="%d" weaponSet="%d" useSecondWeaponSet="%s">
%s
</Items>%s%s%s
</PathOfBuilding2>
`,
		level,
		xmlEscape(className),
		xmlEscape(ascend),
		secAsc,
		bandit,
		level,
		mainGroup,
		ws,
		renderTree(s),
		activeSkillSet,
		renderAllSkills(s),
		activeItemSet,
		ws,
		boolXML(ws == 2),
		renderAllItems(s),
		renderConfig(s.Config),
		notes,
		renderPlanner(s),
	)
}

var (
	reXMLClassName   = regexp.MustCompile(`className="([^"]*)"`)
	reXMLAscendName  = regexp.MustCompile(`ascendClassName="([^"]*)"`)
	reXMLSecAscend   = regexp.MustCompile(`secondaryAscendClassName="([^"]*)"`)
	reXMLBandit      = regexp.MustCompile(`\bbandit="([^"]*)"`)
	reXMLCharLevel   = regexp.MustCompile(`characterLevel="(\d+)"`)
	reXMLMainGroup   = regexp.MustCompile(`mainSocketGroup="(\d+)"`)
	reXMLActiveWS    = regexp.MustCompile(`activeWeaponSet="(\d+)"`)
	reXMLActiveSpec  = regexp.MustCompile(`<Tree[^>]*activeSpec="(\d+)"`)
	reXMLActiveSkill = regexp.MustCompile(`<Skills[^>]*activeSkillSet="(\d+)"`)
	reXMLActiveItem  = regexp.MustCompile(`<Items[^>]*activeItemSet="(\d+)"`)
	reXMLNotes       = regexp.MustCompile(`(?s)<Notes>(.*?)</Notes>`)
	reXMLSpec        = regexp.MustCompile(`(?s)<Spec\b([^>]*)(?:/>|>(.*?)</Spec>)`)
	reXMLSkillSet    = regexp.MustCompile(`(?s)<SkillSet\b([^>]*)>(.*?)</SkillSet>`)
	reXMLSkill       = regexp.MustCompile(`(?is)<Skill\b([^>]*)>(.*?)</Skill>`)
	reXMLGem         = regexp.MustCompile(`(?i)<Gem\b([^>]*)/?>`)
	reXMLItem        = regexp.MustCompile(`(?s)<Item id="([^"]*)">\s*(.*?)\s*</Item>`)
	reXMLItemSet     = regexp.MustCompile(`(?s)<ItemSet\b([^>]*)>(.*?)</ItemSet>`)
	reXMLSlot        = regexp.MustCompile(`(?i)<Slot\b([^>]*)/?>`)
	reXMLConfigIn    = regexp.MustCompile(`(?i)<Input\b([^>]*)/?>`)
	reXMLSocket      = regexp.MustCompile(`(?i)<Socket\b([^>]*)/?>`)
	reXMLOverride    = regexp.MustCompile(`(?s)<Override\b([^>]*)(?:/>|>(.*?)</Override>)`)
	reXMLAttrOver    = regexp.MustCompile(`(?i)<AttributeOverride\b([^>]*)/?>`)
	reXMLWSChild     = regexp.MustCompile(`(?i)<WeaponSet([123])\b([^>]*)/?>`)
	reXMLPlanner     = regexp.MustCompile(`(?s)<WebPoBPlanner\b([^>]*)>(.*?)</WebPoBPlanner>`)
	reXMLSlotNote    = regexp.MustCompile(`(?s)<SlotNote\b([^>]*)>(.*?)</SlotNote>`)
	reXMLDesc        = regexp.MustCompile(`(?s)<Description>(.*?)</Description>`)
	reXMLMastery     = regexp.MustCompile(`\{(\d+),([^}]*)\}`)
)

func xmlAttr(attrs, key string) string {
	prefix := key + `="`
	i := strings.Index(attrs, prefix)
	if i < 0 {
		return ""
	}
	rest := attrs[i+len(prefix):]
	j := strings.Index(rest, `"`)
	if j < 0 {
		return ""
	}
	return xmlUnescape(rest[:j])
}

func xmlAttrInt(attrs, key string) int {
	n, _ := strconv.Atoi(xmlAttr(attrs, key))
	return n
}

func xmlAttrBoolFalse(attrs, key string) bool {
	v := strings.ToLower(xmlAttr(attrs, key))
	return v == "false" || v == "0"
}

func xmlAttrTrue(attrs, key string) bool {
	v := strings.ToLower(xmlAttr(attrs, key))
	return v == "true" || v == "1"
}

func parseNodeCSV(s string) []int {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, err := strconv.Atoi(p)
		if err == nil {
			out = append(out, n)
		}
	}
	return out
}

// ParseSnapshot reads PoE2 PathOfBuilding XML into the fields WebPoB stores.
func ParseSnapshot(xml string) Snapshot {
	s := Snapshot{Name: "流亡估價師配裝", Level: 1}
	if m := reXMLClassName.FindStringSubmatch(xml); len(m) == 2 && m[1] != "" {
		s.ClassName = m[1]
	}
	if m := reXMLAscendName.FindStringSubmatch(xml); len(m) == 2 && m[1] != "" && m[1] != "None" {
		s.Ascendancy = m[1]
	}
	if owner, _ := classOwningAscendancy(s.Ascendancy); owner != "" {
		s.ClassName = owner
	}
	if m := reXMLSecAscend.FindStringSubmatch(xml); len(m) == 2 {
		s.SecondaryAscendancy = m[1]
	}
	if m := reXMLBandit.FindStringSubmatch(xml); len(m) == 2 {
		s.Bandit = m[1]
	}
	parsedLevel := false
	if m := reXMLCharLevel.FindStringSubmatch(xml); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			s.Level = n
			parsedLevel = true
		}
	}
	if m := reXMLNotes.FindStringSubmatch(xml); len(m) == 2 {
		s.Notes = strings.TrimSpace(xmlUnescape(m[1]))
	}
	if m := reXMLMainGroup.FindStringSubmatch(xml); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			s.MainSkillGroup = n - 1
		}
	}
	if m := reXMLActiveWS.FindStringSubmatch(xml); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			s.ActiveWeaponSet = n
		}
	}
	if m := reXMLActiveSpec.FindStringSubmatch(xml); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			s.ActiveTreeSpec = n - 1
		}
	}
	if m := reXMLActiveSkill.FindStringSubmatch(xml); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			s.ActiveSkillSet = n - 1
		}
	}
	if m := reXMLActiveItem.FindStringSubmatch(xml); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			s.ActiveItemSet = n - 1
		}
	}

	s.TreeSpecs = parseTreeSpecs(xml)
	if len(s.TreeSpecs) > 0 {
		idx := s.ActiveTreeSpec
		if idx < 0 || idx >= len(s.TreeSpecs) {
			idx = 0
			s.ActiveTreeSpec = 0
		}
		applyTree(&s, s.TreeSpecs[idx])
	}

	s.SkillSets = parseSkillSets(xml)
	if len(s.SkillSets) > 0 {
		idx := s.ActiveSkillSet
		if idx < 0 || idx >= len(s.SkillSets) {
			idx = 0
			s.ActiveSkillSet = 0
		}
		s.Skills = append([]SkillGroup(nil), s.SkillSets[idx].Skills...)
		if s.SkillSets[idx].MainSkillGroup > 0 {
			s.MainSkillGroup = s.SkillSets[idx].MainSkillGroup
		}
	}

	pool, sets := parseItemSets(xml)
	s.Items = pool
	s.ItemSets = sets
	if len(sets) > 0 {
		idx := s.ActiveItemSet
		if idx < 0 || idx >= len(sets) {
			idx = 0
			s.ActiveItemSet = 0
		}
		applyItemSetSlots(&s, sets[idx])
		if s.ActiveWeaponSet < 1 && sets[idx].WeaponSet > 0 {
			s.ActiveWeaponSet = sets[idx].WeaponSet
		}
	}

	if jewels := parseJewelSlots(xml); len(jewels) > 0 {
		if s.Jewels == nil {
			s.Jewels = map[int]int{}
		}
		for nodeID, itemID := range jewels {
			if s.Jewels[nodeID] == 0 {
				s.Jewels[nodeID] = itemID
			}
		}
	}
	s.Config = parseConfigInputs(xml)
	parsePlanner(&s, xml)

	if s.ClassName == "" {
		s.ClassName = "Witch"
	}
	if len(s.Nodes) == 0 {
		s.Nodes = classStart(s.ClassName)
	}
	if len(s.Skills) == 0 {
		s.Skills = placeholderSkills()
	}
	if !parsedLevel && s.Level <= 1 && s.ClassName != "Witch" && s.Ascendancy != "" {
		s.Level = 90
	}
	return s
}

func parseTreeSpecs(xml string) []TreeSpecData {
	blocks := reXMLSpec.FindAllStringSubmatch(xml, -1)
	if len(blocks) == 0 {
		return nil
	}
	out := make([]TreeSpecData, 0, len(blocks))
	for _, block := range blocks {
		attrs := block[1]
		inner := ""
		if len(block) > 2 {
			inner = block[2]
		}
		spec := TreeSpecData{
			Title:      xmlAttr(attrs, "title"),
			Nodes:      parseNodeCSV(xmlAttr(attrs, "nodes")),
			WeaponSet1: parseNodeCSV(xmlAttr(attrs, "weaponSet1Nodes")),
			WeaponSet2: parseNodeCSV(xmlAttr(attrs, "weaponSet2Nodes")),
			WeaponSet3: parseNodeCSV(xmlAttr(attrs, "weaponSet3Nodes")),
			Mastery:    parseMastery(xmlAttr(attrs, "masteryEffects")),
		}
		for _, ws := range reXMLWSChild.FindAllStringSubmatch(inner, -1) {
			nodes := parseNodeCSV(xmlAttr(ws[2], "nodes"))
			switch ws[1] {
			case "1":
				if len(nodes) > 0 {
					spec.WeaponSet1 = nodes
				}
			case "2":
				if len(nodes) > 0 {
					spec.WeaponSet2 = nodes
				}
			case "3":
				if len(nodes) > 0 {
					spec.WeaponSet3 = nodes
				}
			}
		}
		spec.Jewels = map[int]int{}
		for _, sock := range reXMLSocket.FindAllStringSubmatch(inner, -1) {
			nodeID := xmlAttrInt(sock[1], "nodeId")
			itemID := xmlAttrInt(sock[1], "itemId")
			if nodeID > 0 && itemID > 0 {
				spec.Jewels[nodeID] = itemID
				if spec.JewelRefs == nil {
					spec.JewelRefs = map[int]string{}
				}
				spec.JewelRefs[nodeID] = strconv.Itoa(itemID)
			}
		}
		if len(spec.Jewels) == 0 {
			spec.Jewels = nil
		}
		for _, ao := range reXMLAttrOver.FindAllStringSubmatch(inner, -1) {
			spec.AttrStr = parseNodeCSV(xmlAttr(ao[1], "strNodes"))
			spec.AttrDex = parseNodeCSV(xmlAttr(ao[1], "dexNodes"))
			spec.AttrInt = parseNodeCSV(xmlAttr(ao[1], "intNodes"))
		}
		for _, ov := range reXMLOverride.FindAllStringSubmatch(inner, -1) {
			n := NodeOverride{
				NodeID:      xmlAttrInt(ov[1], "nodeId"),
				Name:        xmlAttr(ov[1], "dn"),
				ConqueredBy: xmlAttr(ov[1], "conqueredBy"),
			}
			if len(ov) > 2 {
				for _, line := range strings.Split(ov[2], "\n") {
					line = strings.TrimSpace(xmlUnescape(line))
					if line != "" {
						n.Stats = append(n.Stats, line)
					}
				}
			}
			if n.NodeID > 0 {
				spec.NodeOverrides = append(spec.NodeOverrides, n)
			}
		}
		out = append(out, spec)
	}
	return out
}

func parseMastery(attr string) map[int]string {
	if strings.TrimSpace(attr) == "" {
		return nil
	}
	out := map[int]string{}
	for _, m := range reXMLMastery.FindAllStringSubmatch(attr, -1) {
		id, _ := strconv.Atoi(m[1])
		if id > 0 {
			out[id] = xmlUnescape(m[2])
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseSkillSets(xml string) []SkillSetData {
	blocks := reXMLSkillSet.FindAllStringSubmatch(xml, -1)
	if len(blocks) == 0 {
		groups := parseSkillGroupsInner(xml)
		if len(groups) == 0 {
			return nil
		}
		return []SkillSetData{{ID: "1", Skills: groups}}
	}
	out := make([]SkillSetData, 0, len(blocks))
	for i, block := range blocks {
		attrs := block[1]
		inner := ""
		if len(block) > 2 {
			inner = block[2]
		}
		id := xmlAttr(attrs, "id")
		if id == "" {
			id = strconv.Itoa(i + 1)
		}
		out = append(out, SkillSetData{
			ID:     id,
			Title:  xmlAttr(attrs, "title"),
			Skills: parseSkillGroupsInner(inner),
		})
	}
	return out
}

func parseSkillGroupsInner(xml string) []SkillGroup {
	blocks := reXMLSkill.FindAllStringSubmatch(xml, -1)
	if len(blocks) == 0 {
		return nil
	}
	out := make([]SkillGroup, 0, len(blocks))
	for _, block := range blocks {
		attrs := block[1]
		inner := ""
		if len(block) > 2 {
			inner = block[2]
		}
		grp := SkillGroup{
			Label:      xmlAttr(attrs, "label"),
			Slot:       xmlAttr(attrs, "slot"),
			Source:     xmlAttr(attrs, "source"),
			Disabled:   xmlAttrBoolFalse(attrs, "enabled"),
			FullDPS:    xmlAttrTrue(attrs, "includeInFullDPS"),
			MainActive: xmlAttrInt(attrs, "mainActiveSkill"),
			SkillPart:  xmlAttrInt(attrs, "skillPart"),
			StatSet:    xmlAttrInt(attrs, "statSetIndex"),
			StageCount: xmlAttrInt(attrs, "skillStageCount"),
		}
		var sets []int
		for n := 1; n <= 3; n++ {
			if xmlAttrTrue(attrs, "set"+strconv.Itoa(n)) {
				sets = append(sets, n)
			}
		}
		grp.WeaponSets = sets
		grp.Gems = parseGemsInner(inner)
		if len(grp.Gems) > 0 {
			out = append(out, grp)
		}
	}
	return out
}

func parseGemsInner(inner string) []Gem {
	tags := reXMLGem.FindAllStringSubmatch(inner, -1)
	if len(tags) == 0 {
		return nil
	}
	out := make([]Gem, 0, len(tags))
	for _, tag := range tags {
		attrs := tag[1]
		g := Gem{
			SkillID:            xmlAttr(attrs, "skillId"),
			NameSpec:           xmlAttr(attrs, "nameSpec"),
			Level:              1,
			Quality:            xmlAttrInt(attrs, "quality"),
			Disabled:           xmlAttrBoolFalse(attrs, "enabled"),
			Count:              xmlAttrInt(attrs, "count"),
			StageCount:         xmlAttrInt(attrs, "skillStageCount"),
			SkillPart:          xmlAttrInt(attrs, "skillPart"),
			StatSet:            xmlAttrInt(attrs, "statSetIndex"),
			SkillMinion:        xmlAttr(attrs, "skillMinion"),
			SkillMinionSkill:   xmlAttrInt(attrs, "skillMinionSkill"),
			SkillMinionItemSet: xmlAttr(attrs, "skillMinionItemSet"),
			FromItem:           xmlAttrTrue(attrs, "fromItem"),
			MineCount:          xmlAttrInt(attrs, "skillMineCount"),
			NoReservation:      xmlAttrTrue(attrs, "noReservation"),
		}
		if n := xmlAttrInt(attrs, "level"); n > 0 {
			g.Level = n
		}
		if g.SkillID != "" {
			out = append(out, g)
		}
	}
	return out
}

func parseItemSets(xml string) ([]Item, []ItemSetData) {
	pool := []Item{}
	byID := map[int]Item{}
	for _, block := range reXMLItem.FindAllStringSubmatch(xml, -1) {
		id, _ := strconv.Atoi(block[1])
		if id <= 0 {
			id = len(pool) + 1
		}
		rawLines := strings.Split(strings.TrimSpace(xmlUnescape(block[2])), "\n")
		lines := make([]string, 0, len(rawLines))
		for _, ln := range rawLines {
			lines = append(lines, strings.TrimRight(strings.TrimSpace(ln), "\r"))
		}
		it := Item{ID: id, Lines: lines}
		byID[id] = it
		pool = append(pool, it)
	}
	sets := []ItemSetData{}
	for i, block := range reXMLItemSet.FindAllStringSubmatch(xml, -1) {
		attrs := block[1]
		inner := ""
		if len(block) > 2 {
			inner = block[2]
		}
		id := xmlAttr(attrs, "id")
		if id == "" {
			id = strconv.Itoa(i + 1)
		}
		ws := xmlAttrInt(attrs, "weaponSet")
		if ws < 1 && xmlAttrTrue(attrs, "useSecondWeaponSet") {
			ws = 2
		}
		set := ItemSetData{ID: id, Title: xmlAttr(attrs, "title"), WeaponSet: ws}
		for _, sl := range reXMLSlot.FindAllStringSubmatch(inner, -1) {
			name := xmlAttr(sl[1], "name")
			itemID := xmlAttrInt(sl[1], "itemId")
			if name == "" || itemID <= 0 {
				continue
			}
			if strings.HasPrefix(strings.ToLower(name), "jewel") {
				continue
			}
			it := Item{ID: itemID, Slot: normalizeEquipmentSlot(name), Active: xmlAttrTrue(sl[1], "active")}
			if src, ok := byID[itemID]; ok {
				it.Lines = src.Lines
			}
			set.Slots = append(set.Slots, it)
		}
		sets = append(sets, set)
	}
	return pool, sets
}

func applyItemSetSlots(s *Snapshot, set ItemSetData) {
	byID := map[int]Item{}
	for _, it := range s.Items {
		byID[it.ID] = it
	}
	equipped := make([]Item, 0, len(set.Slots))
	used := map[int]bool{}
	for _, sl := range set.Slots {
		it := sl
		if src, ok := byID[sl.ID]; ok {
			it.Lines = src.Lines
			it.ID = src.ID
		}
		equipped = append(equipped, it)
		used[it.ID] = true
	}
	for _, it := range s.Items {
		if used[it.ID] {
			continue
		}
		it.Slot = ""
		it.Active = false
		equipped = append(equipped, it)
	}
	s.Items = equipped
}

func parseJewelSlots(xml string) map[int]int {
	out := map[int]int{}
	for _, sl := range reXMLSlot.FindAllStringSubmatch(xml, -1) {
		name := xmlAttr(sl[1], "name")
		itemID := xmlAttrInt(sl[1], "itemId")
		if itemID <= 0 {
			continue
		}
		low := strings.ToLower(name)
		if !strings.HasPrefix(low, "jewel") {
			continue
		}
		n := 0
		for _, c := range name {
			if c >= '0' && c <= '9' {
				n = n*10 + int(c-'0')
			} else if n > 0 {
				break
			}
		}
		if n > 0 {
			out[n] = itemID
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseConfigInputs(xml string) []ConfigInput {
	tags := reXMLConfigIn.FindAllStringSubmatch(xml, -1)
	if len(tags) == 0 {
		return nil
	}
	out := make([]ConfigInput, 0, len(tags))
	for _, tag := range tags {
		attrs := tag[1]
		name := xmlAttr(attrs, "name")
		if name == "" {
			continue
		}
		in := ConfigInput{Name: name}
		if v := xmlAttr(attrs, "boolean"); v != "" {
			in.Kind = "boolean"
			in.Bool = strings.EqualFold(v, "true") || v == "1"
		} else if v := xmlAttr(attrs, "number"); v != "" {
			in.Kind = "number"
			in.Number, _ = strconv.ParseFloat(v, 64)
		} else {
			in.Kind = "string"
			in.Text = xmlAttr(attrs, "string")
		}
		out = append(out, in)
	}
	return out
}

func parsePlanner(s *Snapshot, xml string) {
	m := reXMLPlanner.FindStringSubmatch(xml)
	if len(m) < 2 {
		return
	}
	s.PlannerName = xmlAttr(m[1], "name")
	s.PlannerAuthor = xmlAttr(m[1], "author")
	inner := ""
	if len(m) > 2 {
		inner = m[2]
	}
	if d := reXMLDesc.FindStringSubmatch(inner); len(d) == 2 {
		s.PlannerDesc = strings.TrimSpace(xmlUnescape(d[1]))
	}
	for _, n := range reXMLSlotNote.FindAllStringSubmatch(inner, -1) {
		s.PlannerSlotNotes = append(s.PlannerSlotNotes, PlannerNote{
			Slot: xmlAttr(n[1], "slot"),
			Mode: xmlAttr(n[1], "mode"),
			Text: strings.TrimSpace(xmlUnescape(n[2])),
		})
	}
}
