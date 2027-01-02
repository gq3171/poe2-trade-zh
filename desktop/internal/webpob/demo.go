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
			"+110 to maximum Mana",
			"Gain 20% of Damage as Extra Lightning Damage",
			"+3 to Level of all Spell Skills",
			"22% increased Cast Speed",
			"+28 to Intelligence",
		},
	}
}

// Command is one step pushed to the local WebPoB window.
// Command is one window update. Kind import_xml always carries a full
// snapshot; that transport does not mean the Agent globally redid the build.
type Command struct {
	Seq      int    `json:"seq"`
	Kind     string `json:"kind"`
	TitleTW  string `json:"titleTw"`
	DetailTW string `json:"detailTw,omitempty"`
	Tab      string `json:"tab,omitempty"`
	XML      string `json:"xml,omitempty"`
	Source   string `json:"source,omitempty"`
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

// DemoSequence is a fixed script used only to prove the window updates.
// It is not the Agent. Early steps use 烈焰之牆 so step 5's 電球 is visible
// (WebPoB fills an empty skill set with Spark 20/20).
func DemoSequence() []Command {
	witch := Snapshot{
		Name:      "流亡估價師示範配裝",
		Level:     1,
		ClassName: "Witch",
		Nodes:     sorceressStart,
		Skills:    placeholderSkills(),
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

	out := []Command{
		cmd(1, "載入《流亡黯道 2》空白配裝（女巫）",
			"固定示範腳本先打開一份 PoE2 空配裝，主技能先放烈焰之牆。",
			"overview", witch),
		cmd(2, "職業改為女術者",
			"示範腳本把職業改為女術者。",
			"overview", sorc),
		cmd(3, "昇華：風暴編織者",
			"示範腳本選定風暴編織者。",
			"tree", asc),
		cmd(4, "配置天賦：能量護盾與魔力",
			"示範腳本點出女術者起點到能量護盾／魔力的短路徑。",
			"tree", tree),
		cmd(5, "主技能：電球",
			"示範腳本把烈焰之牆換成 20 級電球。",
			"skills", skill),
		cmd(6, "輔助：細思施法",
			"示範腳本為電球接上細思施法輔助。",
			"skills", support),
		cmd(7, "裝備主手：虹吸法杖",
			"示範腳本為主手裝上一把法術傷害法杖。",
			"items", gear),
	}
	for i := range out {
		out[i].Source = "demo"
	}
	return out
}

// BootstrapCommand loads a PoE2 blank Witch build when the window first opens.
func BootstrapCommand() Command {
	c := DemoSequence()[0]
	c.Source = "bootstrap"
	return c
}
