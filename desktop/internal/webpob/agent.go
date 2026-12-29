package webpob

import (
	"regexp"
	"strconv"
	"strings"
)

// Goal is the single judged build the Agent walks toward.
type Goal struct {
	ClassName  string
	Ascendancy string
	SkillName  string
	SkillID    string
	SupportID  string
	Tree       []int
	Weapon     bool
}

// DefaultGoal is 女術者／風暴編織者／電球. The Agent does not offer alternatives.
func DefaultGoal() Goal {
	return Goal{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		SkillName:  "Spark",
		SkillID:    "SparkPlayer",
		SupportID:  "SupportConsideredCastingPlayer",
		Tree:       append([]int(nil), esManaPath...),
		Weapon:     true,
	}
}

// ParseGoal reads Traditional Chinese or English keywords from the overlay.
func ParseGoal(goalTw string) Goal {
	g := DefaultGoal()
	raw := strings.ToLower(strings.TrimSpace(goalTw))
	if raw == "" {
		return g
	}
	switch {
	case strings.Contains(goalTw, "女術者") || strings.Contains(raw, "sorceress"):
		g.ClassName = "Sorceress"
	case strings.Contains(goalTw, "女巫") || strings.Contains(raw, "witch"):
		g.ClassName = "Witch"
	}
	if strings.Contains(goalTw, "風暴編織者") || strings.Contains(raw, "stormweaver") {
		g.Ascendancy = "Stormweaver"
	}
	if strings.Contains(goalTw, "電球") || strings.Contains(raw, "spark") {
		g.SkillName = "Spark"
		g.SkillID = "SparkPlayer"
	}
	return g
}

func flameWallGem() Gem {
	return Gem{NameSpec: "Flame Wall", SkillID: "FlameWallPlayer", Level: 1, Quality: 0}
}

func placeholderSkills() []SkillGroup {
	return []SkillGroup{{Gems: []Gem{flameWallGem()}}}
}

// BlankStart is a PoE2 witch with 烈焰之牆 so the later Spark step is visible.
func BlankStart() Snapshot {
	return Snapshot{
		Name:      "流亡估價師配裝",
		Level:     1,
		ClassName: "Witch",
		Nodes:     append([]int(nil), sorceressStart...),
		Skills:    placeholderSkills(),
	}
}

func hasSkill(s Snapshot, skillID string) bool {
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
		out.Skills[i].Gems = append([]Gem(nil), s.Skills[i].Gems...)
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

// ChooseNext picks one change from live toward goal. done is true when the
// judged build is complete. This is a local rule chooser, not a full generator.
func ChooseNext(live Snapshot, goal Goal) (next Snapshot, title, detail, tab string, done bool) {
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
		return out, "職業改為女術者", "Agent 判斷此目標以法術閃電為主，職業改為女術者。", "overview", false
	}
	if goal.Ascendancy != "" && cur.Ascendancy != goal.Ascendancy {
		out := cloneSnap(cur)
		out.Ascendancy = goal.Ascendancy
		return out, "昇華：風暴編織者", "Agent 選定風暴編織者，不列出其他昇華給你比較。", "tree", false
	}
	missingTree := false
	treeOut := cloneSnap(cur)
	for _, id := range goal.Tree {
		if !hasNode(treeOut, id) {
			treeOut.Nodes = append(treeOut.Nodes, id)
			missingTree = true
		}
	}
	if missingTree {
		return treeOut, "配置天賦：能量護盾與魔力", "Agent 依目標點出能量護盾／魔力路徑。", "tree", false
	}
	if goal.SkillID != "" && !hasSkill(cur, goal.SkillID) {
		out := cloneSnap(cur)
		out.Skills = []SkillGroup{{Gems: []Gem{sparkGem()}}}
		return out, "主技能：電球", "Agent 把主技能換成 20 級電球（先前是烈焰之牆，所以這一步看得到變化）。", "skills", false
	}
	if goal.SupportID != "" && hasSkill(cur, goal.SkillID) && !hasSkill(cur, goal.SupportID) {
		out := cloneSnap(cur)
		gems := mainGems(out)
		gems = append(gems, consideredCastingGem())
		out.Skills = []SkillGroup{{Gems: gems}}
		return out, "輔助：細思施法", "Agent 為電球接上細思施法輔助。", "skills", false
	}
	if goal.Weapon && len(cur.Items) == 0 {
		out := cloneSnap(cur)
		out.Items = []Item{siphoningWand()}
		return out, "裝備主手：虹吸法杖", "Agent 為主手裝上一把法術傷害法杖。", "items", false
	}
	return cur, "", "", "", true
}

var (
	reClassName  = regexp.MustCompile(`className="([^"]*)"`)
	reAscendName = regexp.MustCompile(`ascendClassName="([^"]*)"`)
	reNodes      = regexp.MustCompile(`\snodes="([^"]*)"`)
	reSkillID    = regexp.MustCompile(`skillId="([^"]*)"`)
	reNameSpec   = regexp.MustCompile(`nameSpec="([^"]*)"`)
	reSlotName   = regexp.MustCompile(`<Slot name="([^"]*)"`)
)

// ParseSnapshot reads the fields the Agent needs from a PoE2 XML document.
func ParseSnapshot(xml string) Snapshot {
	s := BlankStart()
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
	ids := reSkillID.FindAllStringSubmatch(xml, -1)
	names := reNameSpec.FindAllStringSubmatch(xml, -1)
	if len(ids) > 0 {
		gems := make([]Gem, 0, len(ids))
		for i, id := range ids {
			g := Gem{SkillID: id[1], Level: 1}
			if i < len(names) {
				g.NameSpec = names[i][1]
			}
			gems = append(gems, g)
		}
		s.Skills = []SkillGroup{{Gems: gems}}
	}
	if reSlotName.MatchString(xml) && strings.Contains(xml, "Siphoning Wand") {
		s.Items = []Item{siphoningWand()}
	}
	if s.Level <= 1 && s.ClassName == "Sorceress" {
		s.Level = 90
	}
	return s
}
