package webpob

import (
	"strings"
	"testing"
)

func TestXMLReadBackFlagsPartialFieldDrops(t *testing.T) {
	src := richPoE2Snap()
	full := RenderXML(src)
	if lost := xmlReadBackLost(src, full); len(lost) > 0 {
		t.Fatalf("honest XML must round-trip, dropped %v", lost)
	}

	twoJewels := src
	twoJewels.Jewels = map[int]int{61259: 3, 61260: 4}
	xmlJewels := RenderXML(twoJewels)
	droppedJewel := strings.Replace(xmlJewels, `<Socket nodeId="61260" itemId="4" />`, "", 1)
	lost := xmlReadBackLost(twoJewels, droppedJewel)
	if !containsDiff(lost, "jewels") {
		t.Fatalf("partial jewel drop must be flagged, got %v", lost)
	}

	partialWS := strings.Replace(full, `weaponSet2Nodes="1501,1502"`, `weaponSet2Nodes="1501"`, 1)
	partialWS = strings.Replace(partialWS, `<WeaponSet2 nodes="1501,1502" />`, `<WeaponSet2 nodes="1501" />`, 1)
	lost = xmlReadBackLost(src, partialWS)
	if !containsDiff(lost, "weaponSet2Nodes") {
		t.Fatalf("partial weapon-set nodes must be flagged, got %v", lost)
	}

	partialQ := strings.Replace(full, `quality="12"`, `quality="0"`, 1)
	lost = xmlReadBackLost(src, partialQ)
	if !containsDiff(lost, "gemExtras") {
		t.Fatalf("partial gem quality drop must be flagged, got %v", lost)
	}

	noRune := strings.Replace(full, "Rune: Desert Rune\n", "", 1)
	lost = xmlReadBackLost(src, noRune)
	if !containsDiff(lost, "itemRunes") && !containsDiff(lost, "items") {
		t.Fatalf("dropped rune line must be flagged, got %v\n%s", lost, noRune)
	}

	noAnoint := strings.Replace(full, "Allocates Unnatural Resilience", "", 1)
	lost = xmlReadBackLost(src, noAnoint)
	if !containsDiff(lost, "itemAnoint") && !containsDiff(lost, "items") {
		t.Fatalf("dropped anoint line must be flagged, got %v", lost)
	}

	noMinion := strings.Replace(full, `skillMinion="Metadata/Monsters/League/Demon"`, `skillMinion=""`, 1)
	lost = xmlReadBackLost(src, noMinion)
	if !containsDiff(lost, "gemExtras") {
		t.Fatalf("dropped spectre minion must be flagged, got %v", lost)
	}

	cfgGone := strings.Replace(full, `<Input name="enemyFireResist" number="40" />`, "", 1)
	lost = xmlReadBackLost(src, cfgGone)
	if !containsDiff(lost, "config") {
		t.Fatalf("partial config drop must be flagged, got %v", lost)
	}

	noOverride := strings.Replace(full, `conqueredBy="Baran"`, `conqueredBy=""`, 1)
	lost = xmlReadBackLost(src, noOverride)
	if !containsDiff(lost, "nodeOverrides") {
		t.Fatalf("conquered notable drop must be flagged, got %v", lost)
	}
}

func TestSnapshotDiffFlagsSupportAndSkillGroupDrops(t *testing.T) {
	src := sparkLiveSnap()
	src.Skills[0].Gems = append(src.Skills[0].Gems, Gem{NameSpec: "Hourglass", SkillID: "SupportHourglassPlayer", Level: 20})
	got := sparkLiveSnap()
	lost := snapshotDiff(src, got)
	if !containsDiff(lost, "supports") && !containsDiff(lost, "skills") {
		t.Fatalf("dropped support must be flagged, got %v", lost)
	}
	got = cloneSnap(src)
	got.Skills = got.Skills[:0]
	got.Skills = append(got.Skills, src.Skills[0])
	src.Skills = append(src.Skills, SkillGroup{Label: "Aura", Gems: []Gem{{SkillID: "HeraldOfAshPlayer", NameSpec: "Herald of Ash", Level: 20}}})
	lost = snapshotDiff(src, got)
	if !containsDiff(lost, "skills") {
		t.Fatalf("dropped skill group must be flagged, got %v", lost)
	}
}

func TestWindowStoreExportComparesJewelsRunesConfig(t *testing.T) {
	raw := []byte(`{
		"name":"讀回核對配裝","level":84,"classId":"sorceress","ascendancyId":"Stormweaver",
		"activeWeaponSet":2,"notes":"筆記 & 符號",
		"tree":{
			"allocatedNodeIds":[54447,2254,36774],
			"weaponSet1NodeIds":[1500],"weaponSet2NodeIds":[1501,1502],"weaponSet3NodeIds":[1503],
			"masteryEffects":{"9001":"10% increased Energy Shield"},
			"socketedJewels":{"61259":"3"},
			"attributeOverrides":{"2048":"str","2049":"dex","2050":"int"},
			"nodeOverrides":{"777":{"name":"Conquered Notable","conqueredBy":"Baran","stats":["+10% to Fire Resistance"]}}
		},
		"skills":[{
			"label":"Main","enabled":true,"includeInFullDps":true,"weaponSets":[1,2],
			"gems":[
				{"gemId":"SparkPlayer","nameSpec":"Spark","level":17,"quality":12,"enabled":true,"count":1,"skillPart":1,"statSetIndex":2},
				{"gemId":"SupportConsideredCastingPlayer","nameSpec":"Considered Casting","level":18,"quality":5,"enabled":true}
			]
		},{
			"label":"Spectre","source":"Item:1","enabled":true,
			"gems":[{"gemId":"BindSpectrePlayer","nameSpec":"Bind Spectre","level":16,"fromItem":true,"skillMinion":"Metadata/Monsters/League/Demon","skillMinionSkill":2}]
		}],
		"skillSets":[{"title":"A"},{"title":"B"}],
		"itemSets":[{"title":"Gear A"},{"title":"Gear B"}],
		"items":{"1":{"id":"1","name":"Siphoning Wand","baseName":"Siphoning Wand","rawText":"Rarity: RARE\nSiphoning Wand\n--------\nRune: Desert Rune\nAllocates Unnatural Resilience","runes":["Desert Rune"]},"2":{"id":"2","name":"Life Flask","rawText":"Rarity: MAGIC\nLife Flask\n--------"},"3":{"id":"3","name":"Time-Lost Ruby","rawText":"Rarity: RARE\nTime-Lost Ruby\n--------\nJewel"}},
		"equipped":{"Weapon 1":"1","Flask 1":"2"},
		"activeFlaskSlots":{"Flask 1":true},
		"config":{"enemyIsBoss":"Pinnacle","usePowerCharges":true,"enemyFireResist":40},
		"poe2Planner":{"name":"讀回核對","author":"估價師","description":"完整欄位","slotNotes":{"Weapon 1":{"mode":"prepend","text":"用這把杖"}}}
	}`)
	got, ok := ParseWindowStore(raw)
	if !ok {
		t.Fatal("store export must parse")
	}
	src := richPoE2Snap()
	src.SkillSets = []SkillSetData{{Title: "A"}, {Title: "B"}}
	src.ItemSets = []ItemSetData{{Title: "Gear A"}, {Title: "Gear B"}}
	if lost := snapshotDiff(src, got); len(lost) > 0 {
		t.Fatalf("window store read-back dropped %v", lost)
	}
	got.Jewels = map[int]int{61259: 1}
	got.WeaponSet2 = []int{1501}
	if lost := snapshotDiff(src, got); !containsDiff(lost, "weaponSet2Nodes") {
		t.Fatalf("store partial weapon-set drop must flag, got %v", lost)
	}
}

func TestSnapshotDiffFlagsResetPassivesLeftoverNodes(t *testing.T) {
	want := sparkLiveSnap()
	want.Nodes = nil
	got := sparkLiveSnap()
	lost := snapshotDiff(want, got)
	if !containsDiff(lost, "nodes") {
		t.Fatalf("empty intended tree vs leftover window nodes must mismatch, got %v", lost)
	}

	want = sparkLiveSnap()
	want.Nodes = append([]int(nil), classStart("Sorceress")...)
	got = sparkLiveSnap()
	lost = snapshotDiff(want, got)
	if !containsDiff(lost, "nodes") {
		t.Fatalf("reset to class start vs leftover allocated nodes must mismatch, got %v", lost)
	}
}

func TestSnapshotDiffFlagsClearedItemsAndSkillsLeftover(t *testing.T) {
	want := sparkLiveSnap()
	want.Items = nil
	got := sparkLiveSnap()
	lost := snapshotDiff(want, got)
	if !containsDiff(lost, "items") {
		t.Fatalf("unequip-all vs leftover window items must mismatch, got %v", lost)
	}

	want = sparkLiveSnap()
	want.Skills = nil
	got = sparkLiveSnap()
	lost = snapshotDiff(want, got)
	if !containsDiff(lost, "skills") {
		t.Fatalf("remove-all skills vs leftover window groups must mismatch, got %v", lost)
	}
}

func TestSnapshotDiffFlagsDifferentJewelInSameSocket(t *testing.T) {
	want := richPoE2Snap()
	got := cloneSnap(want)
	got.Jewels = map[int]int{61259: 4}
	got.Items = append(got.Items, Item{ID: 4, Lines: []string{"Rarity: RARE", "Crimson Jewel", "--------", "Jewel"}})
	lost := snapshotDiff(want, got)
	if !containsDiff(lost, "jewels") {
		t.Fatalf("same socket with a different jewel id must mismatch, got %v", lost)
	}

	raw := []byte(`{
		"name":"讀回核對配裝","level":84,"classId":"sorceress","ascendancyId":"Stormweaver",
		"tree":{"allocatedNodeIds":[54447,2254,36774],"socketedJewels":{"61259":"other-uuid"}},
		"skills":[{"gems":[{"gemId":"SparkPlayer","nameSpec":"Spark","level":17}]}],
		"items":{
			"1":{"id":"1","name":"Siphoning Wand","rawText":"Rarity: RARE\nSiphoning Wand\n--------"},
			"jewel-uuid":{"id":"3","name":"Time-Lost Ruby","rawText":"Rarity: RARE\nTime-Lost Ruby\n--------\nJewel"},
			"other-uuid":{"id":"4","name":"Crimson Jewel","rawText":"Rarity: RARE\nCrimson Jewel\n--------\nJewel"}
		}
	}`)
	parsed, ok := ParseWindowStore(raw)
	if !ok {
		t.Fatal("store export must parse")
	}
	lost = snapshotDiff(want, parsed)
	if !containsDiff(lost, "jewels") {
		t.Fatalf("store jewel uuid pointing at a different jewel must mismatch, got %v", lost)
	}
}

func TestSnapshotDiffFlagsInactiveTreeSpecAndItemSetContent(t *testing.T) {
	want := sparkLiveSnap()
	want.TreeSpecs = []TreeSpecData{
		{Title: "Main", Nodes: append([]int(nil), esManaPath...)},
		{Title: "Alt", Nodes: []int{54447, 99901}},
	}
	got := cloneSnap(want)
	got.TreeSpecs[1].Nodes = nil
	lost := snapshotDiff(want, got)
	if !containsDiff(lost, "treeSpecs") {
		t.Fatalf("inactive tree spec nodes dropped must mismatch, got %v", lost)
	}

	want = sparkLiveSnap()
	want.ItemSets = []ItemSetData{
		{Title: "Gear A", Slots: []Item{{ID: 1, Slot: "Weapon 1"}}},
		{Title: "Gear B", Slots: []Item{{ID: 1, Slot: "Weapon 1"}, {ID: 2, Slot: "Flask 1", Active: true}}},
	}
	got = cloneSnap(want)
	got.ItemSets[1].Slots = nil
	lost = snapshotDiff(want, got)
	if !containsDiff(lost, "itemSets") {
		t.Fatalf("inactive item set equipment dropped must mismatch, got %v", lost)
	}

	raw := []byte(`{
		"name":"讀回核對配裝","level":84,"classId":"sorceress","ascendancyId":"Stormweaver",
		"tree":{"allocatedNodeIds":[54447,44871,30346,29695,43736,2254,13769,59636]},
		"treeSpecs":[
			{"title":"Main","allocatedNodeIds":[54447,44871,30346,29695,43736,2254,13769,59636]},
			{"title":"Alt","allocatedNodeIds":[54447]}
		],
		"skills":[{"gems":[{"gemId":"SparkPlayer","nameSpec":"Spark","level":20}]}],
		"items":{"1":{"id":"1","name":"Siphoning Wand","rawText":"Rarity: RARE\nSiphoning Wand\n--------"},"2":{"id":"2","name":"Life Flask","rawText":"Rarity: MAGIC\nLife Flask\n--------"}},
		"itemSets":[
			{"title":"Gear A","equipped":{"Weapon 1":"1"}},
			{"title":"Gear B"}
		]
	}`)
	parsed, ok := ParseWindowStore(raw)
	if !ok {
		t.Fatal("store export must parse")
	}
	src := sparkLiveSnap()
	src.TreeSpecs = []TreeSpecData{
		{Title: "Main", Nodes: append([]int(nil), esManaPath...)},
		{Title: "Alt", Nodes: []int{54447, 99901}},
	}
	src.ItemSets = []ItemSetData{
		{Title: "Gear A", Slots: []Item{{ID: 1, Slot: "Weapon 1"}}},
		{Title: "Gear B", Slots: []Item{{ID: 1, Slot: "Weapon 1"}, {ID: 2, Slot: "Flask 1", Active: true}}},
	}
	lost = snapshotDiff(src, parsed)
	if !containsDiff(lost, "treeSpecs") {
		t.Fatalf("window export omitting inactive spec nodes must mismatch, got %v", lost)
	}
	if !containsDiff(lost, "itemSets") {
		t.Fatalf("window export omitting inactive set equipment must mismatch, got %v", lost)
	}
}

func containsDiff(lost []string, name string) bool {
	for _, e := range lost {
		if e == name {
			return true
		}
	}
	return false
}

func TestItemsDifferSameNameUnslottedJewels(t *testing.T) {
	jewel := func(id int, extra ...string) Item {
		return Item{ID: id, Lines: append([]string{"Rarity: RARE", "鍛造珠寶", "Ruby", "15% increased Armour"}, extra...)}
	}
	want := []Item{
		{ID: 1, Slot: "Helmet", Lines: []string{"Rarity: RARE", "鍛造頭盔", "Gladiatorial Helm"}},
		jewel(13),
		jewel(14, "10% increased Fire Damage"),
		jewel(15, "10% increased Fire Damage", "15% increased Critical Damage Bonus"),
	}
	got := append([]Item(nil), want...)
	if itemsDiffer(want, got) {
		t.Fatal("unchanged jewels with the same name must not differ")
	}
	reordered := []Item{want[0], want[3], want[1], want[2]}
	if itemsDiffer(want, reordered) {
		t.Fatal("reordering unchanged jewels must not differ")
	}

	changed := append([]Item(nil), want...)
	changed[2] = jewel(14, "5% increased Fire Damage")
	if !itemsDiffer(want, changed) {
		t.Fatal("changed jewel modifier must be detected")
	}

	dropped := []Item{want[0], want[1], want[3]}
	if !itemsDiffer(want, dropped) {
		t.Fatal("dropped jewel must be detected")
	}
}

func TestItemsDifferSameNameUnslottedJewelsRenumberedIDs(t *testing.T) {
	jewel := func(id int, extra ...string) Item {
		return Item{ID: id, Lines: append([]string{"Rarity: RARE", "鍛造珠寶", "Ruby", "15% increased Armour"}, extra...)}
	}
	want := []Item{
		{ID: 1, Slot: "Helmet", Lines: []string{"Rarity: RARE", "鍛造頭盔", "Gladiatorial Helm"}},
		jewel(13),
		jewel(14, "10% increased Fire Damage"),
		jewel(15, "10% increased Fire Damage", "15% increased Critical Damage Bonus"),
	}
	// Renumbered IDs in reversed order so subset jewel(13) is checked while superset jewel(15) appears first.
	renumbered := []Item{
		want[0],
		jewel(105, "10% increased Fire Damage", "15% increased Critical Damage Bonus"),
		jewel(104, "10% increased Fire Damage"),
		jewel(103),
	}
	if itemsDiffer(want, renumbered) {
		t.Fatal("same-name jewels with renumbered IDs and preserved lines must not differ")
	}

	// Renumbered IDs with extra default metadata line allowed by itemLinesMatch.
	renumberedWithMeta := []Item{
		want[0],
		jewel(205, "Item Level: 82", "10% increased Fire Damage", "15% increased Critical Damage Bonus"),
		jewel(204, "Item Level: 82", "10% increased Fire Damage"),
		jewel(203, "Item Level: 82"),
	}
	if itemsDiffer(want, renumberedWithMeta) {
		t.Fatal("same-name jewels with renumbered IDs and extra default lines must not differ")
	}

	// Duplicate identical jewels: dropping one must still be detected even when equipped items exist.
	dupWant := []Item{
		want[0],
		jewel(13, "10% increased Fire Damage"),
		jewel(14, "10% increased Fire Damage"),
	}
	dupDropped := []Item{
		want[0],
		jewel(201, "10% increased Fire Damage"),
	}
	if !itemsDiffer(dupWant, dupDropped) {
		t.Fatal("dropping one of two identical same-name unslotted jewels must be detected")
	}
}
