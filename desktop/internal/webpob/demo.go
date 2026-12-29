package webpob

// Official PoE 2 0.5/1.0 Sorceress start and a short connected ES/mana path
// (same node IDs WebPoB's sample Stormweaver Spark build uses).
var (
	sorceressStart = []int{54447}
	esManaPath     = []int{54447, 44871, 30346, 29695, 43736, 2254, 13769, 59636}
)

const wandItemName = "喚雷尖杖"

func sparkGem() Gem {
	return Gem{NameSpec: "Spark", SkillID: "SparkPlayer", Level: 20, Quality: 20}
}

func consideredCastingGem() Gem {
	return Gem{NameSpec: "Considered Casting", SkillID: "SupportConsideredCastingPlayer", Level: 20, Quality: 0}
}

func siphoningWand() Item {
	return Item{
		ID:   1,
		Slot: "Weapon 1",
		Lines: []string{
			"Rarity: RARE",
			wandItemName,
			"Siphoning Wand",
			"--------",
			"Wand",
			"Quality: 20",
			"--------",
			"Requirements:",
			"Level: 72",
			"--------",
			"Item Level: 80",
			"--------",
			"88% increased Spell Damage",
			"52% increased Lightning Damage",
			"22% increased Cast Speed",
			"+110 to maximum Mana",
			"+28 to Intelligence",
		},
	}
}

// Command is one Agent step pushed to the local WebPoB window.
type Command struct {
	Seq      int    `json:"seq"`
	Kind     string `json:"kind"`
	TitleTW  string `json:"titleTw"`
	DetailTW string `json:"detailTw,omitempty"`
	Tab      string `json:"tab,omitempty"`
	XML      string `json:"xml,omitempty"`
}

func cmd(seq int, title, detail, tab string, snap Snapshot) Command {
	snap.Tab = tab
	return Command{
		Seq:      seq,
		Kind:     "import_xml",
		TitleTW:  title,
		DetailTW: detail,
		Tab:      tab,
		XML:      RenderXML(snap),
	}
}

// DemoSequence is a concrete Agent-driven PoE2 build path.
// Each step is a complete XML snapshot so the local WebPoB window can show
// class, ascendancy, tree, skill, support, and weapon changes in order.
// This is not a full automatic generator: it demonstrates the update path
// with one judged result, not a comparison of alternatives.
func DemoSequence() []Command {
	witch := Snapshot{
		Name:      "流亡估價師示範配裝",
		Level:     1,
		ClassName: "Witch",
		Nodes:     sorceressStart,
	}
	sorc := witch
	sorc.ClassName = "Sorceress"
	sorc.Level = 90

	asc := sorc
	asc.Ascendancy = "Stormweaver"

	tree := asc
	tree.Nodes = append([]int(nil), esManaPath...)

	skill := tree
	skill.Skills = []SkillGroup{{
		Gems: []Gem{sparkGem()},
	}}

	support := skill
	support.Skills = []SkillGroup{{
		Gems: []Gem{sparkGem(), consideredCastingGem()},
	}}

	gear := support
	gear.Items = []Item{siphoningWand()}

	return []Command{
		cmd(1, "載入《流亡黯道 2》空白配裝（女巫）",
			"Agent 選定從女巫起手，先在本機配裝視窗打開一份 PoE2 空配裝。",
			"overview", witch),
		cmd(2, "職業改為女術者",
			"Agent 判斷此路線以法術閃電為主，職業改為女術者。",
			"overview", sorc),
		cmd(3, "昇華：風暴編織者",
			"Agent 選定風暴編織者，不列出其他昇華給你比較。",
			"tree", asc),
		cmd(4, "配置天賦：能量護盾與魔力",
			"Agent 點出女術者起點到能量護盾／魔力的短路徑。",
			"tree", tree),
		cmd(5, "主技能：電球",
			"Agent 裝上 20 級電球作為主技能。",
			"skills", skill),
		cmd(6, "輔助：細思施法",
			"Agent 為電球接上細思施法輔助。",
			"skills", support),
		cmd(7, "裝備主手：虹吸法杖",
			"Agent 為主手裝上一把法術傷害法杖，完成本次示範配裝。",
			"items", gear),
	}
}

// BootstrapCommand loads a PoE2 blank Witch build when the window first opens.
func BootstrapCommand() Command {
	return DemoSequence()[0]
}
