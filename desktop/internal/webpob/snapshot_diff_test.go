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
			"socketedJewels":{"61259":"jewel-uuid"},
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

func containsDiff(lost []string, name string) bool {
	for _, e := range lost {
		if e == name {
			return true
		}
	}
	return false
}
