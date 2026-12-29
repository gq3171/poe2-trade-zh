package webpob

import (
	"fmt"
	"strconv"
	"strings"
)

// Gem is one socketed skill or support in a PoB XML skill group.
type Gem struct {
	NameSpec string
	SkillID  string
	Level    int
	Quality  int
}

// SkillGroup is a socket group in the PoB XML <Skills> section.
type SkillGroup struct {
	Slot string
	Gems []Gem
}

// Item is a pasted item block stored in <Items>.
type Item struct {
	ID    int
	Slot  string
	Lines []string
}

// Snapshot is one complete PoE2 Path of Building XML document.
type Snapshot struct {
	Name       string
	Level      int
	ClassName  string
	Ascendancy string
	Nodes      []int
	Skills     []SkillGroup
	Items      []Item
	Tab        string
}

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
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

func classInternalID(className string) string {
	switch className {
	case "Witch":
		return "1"
	case "Sorceress":
		return "7"
	default:
		return "7"
	}
}

func ascendInternalID(ascendancy string) (ascendClassID, internalID string) {
	switch ascendancy {
	case "Stormweaver":
		return "1", "Sorceress1"
	default:
		return "0", ""
	}
}

func renderSkills(groups []SkillGroup) string {
	if len(groups) == 0 {
		return `    <SkillSet id="1"></SkillSet>`
	}
	var b strings.Builder
	b.WriteString(`    <SkillSet id="1">`)
	for _, g := range groups {
		b.WriteString("\n      <Skill enabled=\"true\" mainActiveSkill=\"1\" set1=\"true\" set2=\"true\"")
		if g.Slot != "" {
			fmt.Fprintf(&b, ` slot="%s"`, xmlEscape(g.Slot))
		}
		b.WriteByte('>')
		for _, gem := range g.Gems {
			level := gem.Level
			if level <= 0 {
				level = 1
			}
			fmt.Fprintf(&b,
				`<Gem nameSpec="%s" skillId="%s" level="%d" quality="%d" enabled="true"/>`,
				xmlEscape(gem.NameSpec), xmlEscape(gem.SkillID), level, gem.Quality,
			)
		}
		b.WriteString("</Skill>")
	}
	b.WriteString("\n    </SkillSet>")
	return b.String()
}

func renderItems(items []Item) string {
	if len(items) == 0 {
		return `    <ItemSet id="1" useSecondWeaponSet="false"></ItemSet>`
	}
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "    <Item id=\"%d\">\n%s\n    </Item>\n", it.ID, xmlEscape(strings.Join(it.Lines, "\n")))
	}
	b.WriteString(`    <ItemSet id="1" useSecondWeaponSet="false">`)
	for _, it := range items {
		if it.Slot == "" {
			continue
		}
		fmt.Fprintf(&b, "\n      <Slot name=\"%s\" itemId=\"%d\" />", xmlEscape(it.Slot), it.ID)
	}
	b.WriteString("\n    </ItemSet>")
	return b.String()
}

// RenderXML builds a PathOfBuilding2 document that WebPoB's codec treats as PoE 2.
func RenderXML(s Snapshot) string {
	level := s.Level
	if level <= 0 {
		level = 1
	}
	className := s.ClassName
	if className == "" {
		className = "Sorceress"
	}
	ascend := s.Ascendancy
	if ascend == "" {
		ascend = "None"
	}
	ascendClassID, ascendInternal := ascendInternalID(s.Ascendancy)
	ascendInternalAttr := ""
	if ascendInternal != "" {
		ascendInternalAttr = fmt.Sprintf(` ascendClassInternalId="%s"`, xmlEscape(ascendInternal))
	}
	name := s.Name
	if name == "" {
		name = "PoE2"
	}
	return fmt.Sprintf(`<PathOfBuilding2>
<Build level="%d" targetVersion="1_0" className="%s" ascendClassName="%s" characterLevel="%d" mainSocketGroup="1">
</Build>
<Tree activeSpec="1">
<Spec title="%s" treeVersion="1_0" classId="%s" classInternalId="%s" ascendClassId="%s"%s nodes="%s"/>
</Tree>
<Skills activeSkillSet="1">
%s
</Skills>
<Items activeItemSet="1">
%s
</Items>
</PathOfBuilding2>
`,
		level,
		xmlEscape(className),
		xmlEscape(ascend),
		level,
		xmlEscape(name),
		classInternalID(className),
		classInternalID(className),
		ascendClassID,
		ascendInternalAttr,
		joinNodes(s.Nodes),
		renderSkills(s.Skills),
		renderItems(s.Items),
	)
}
