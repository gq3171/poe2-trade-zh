package webpob

import (
	"strings"
	"testing"
)

func TestRenderXMLMarksPoE2AndEscapes(t *testing.T) {
	xml := RenderXML(Snapshot{
		Name:       `Demo "build"`,
		Level:      90,
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Nodes:      []int{54447, 2254},
		Skills: []SkillGroup{{
			Gems: []Gem{sparkGem(), consideredCastingGem()},
		}},
		Items: []Item{siphoningWand()},
	})
	for _, want := range []string{
		"<PathOfBuilding2",
		`treeVersion="1_0"`,
		`className="Sorceress"`,
		`ascendClassName="Stormweaver"`,
		`classId="7"`,
		`classInternalId="7"`,
		"54447,2254",
		`skillId="SparkPlayer"`,
		`nameSpec="Spark"`,
		`skillId="SupportConsideredCastingPlayer"`,
		`name="Weapon 1"`,
		"Siphoning Wand",
		"Demo &quot;build&quot;",
	} {
		if !strings.Contains(xml, want) {
			t.Errorf("XML missing %q", want)
		}
	}
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior", "webpob.pages.dev"} {
		if strings.Contains(xml, bad) {
			t.Errorf("XML contains forbidden %q", bad)
		}
	}
}

func TestRenderXMLWitchKeepsWitchIds(t *testing.T) {
	xml := RenderXML(Snapshot{ClassName: "Witch", Ascendancy: "Infernalist", Nodes: []int{54447}})
	for _, want := range []string{`className="Witch"`, `ascendClassName="Infernalist"`, `classId="6"`, `classInternalId="1"`, `ascendClassInternalId="Witch1"`} {
		if !strings.Contains(xml, want) {
			t.Errorf("witch XML missing %q\n%s", want, xml)
		}
	}
	if strings.Contains(xml, `ascendClassName="Stormweaver"`) || strings.Contains(xml, "Sorceress") {
		t.Fatal("witch XML must not switch to 女術者")
	}
}

func TestUniqueAmuletXMLKeepsNameAndSlot(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	u := LookupDescribed("Hinekora's Will")
	if u == nil {
		t.Fatal("missing Hinekora's Will")
	}
	s := BlankStart()
	s.ClassName = "Sorceress"
	s.Ascendancy = "Stormweaver"
	s.Items = nil
	s = upsertItem(s, itemFromDescribed(u))
	s = upsertItem(s, siphoningWand())
	xml := RenderXML(s)
	if !strings.Contains(xml, "Hinekora's Will") {
		t.Fatalf("unique name must keep apostrophe for WebPoB, got %s", xml)
	}
	if strings.Contains(xml, "Hinekora&apos;s Will") {
		t.Fatal("apostrophe must not be entity-escaped in item text")
	}
	if !strings.Contains(xml, `Slot name="Amulet" itemId="1"`) {
		t.Fatalf("amulet must be item 1 so WebPoB can equip it: %s", xml)
	}
	if !strings.Contains(xml, `Slot name="Weapon 1" itemId="2"`) {
		t.Fatalf("weapon must not overwrite amulet id: %s", xml)
	}
}

func TestParseSnapshotKeepsSeparateSkillGroups(t *testing.T) {
	xml := RenderXML(Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Skills: []SkillGroup{
			{Gems: []Gem{sparkGem(), consideredCastingGem()}},
			{Slot: "Weapon 1", Gems: []Gem{{NameSpec: "Flame Wall", SkillID: "FlameWallPlayer", Level: 20}}},
		},
	})
	got := ParseSnapshot(xml)
	if len(got.Skills) != 2 {
		t.Fatalf("imported XML flattened skill groups: %#v", got.Skills)
	}
	if len(got.Skills[0].Gems) != 2 || got.Skills[0].Gems[0].SkillID != "SparkPlayer" {
		t.Fatalf("first group: %#v", got.Skills[0])
	}
	if got.Skills[1].Slot != "Weapon 1" || len(got.Skills[1].Gems) != 1 || got.Skills[1].Gems[0].SkillID != "FlameWallPlayer" {
		t.Fatalf("second group: %#v", got.Skills[1])
	}
}

func TestEncodeDecodePobCodeRoundTrip(t *testing.T) {
	xml := RenderXML(Snapshot{ClassName: "Witch", Nodes: []int{54447}})
	code, err := EncodePobCode(xml)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(code, "+/=") {
		t.Fatalf("share code should be base64url without padding: %q", code)
	}
	got, err := DecodePobCode(code)
	if err != nil {
		t.Fatal(err)
	}
	if got != xml {
		t.Fatalf("round trip mismatch\nwant %q\ngot  %q", xml, got)
	}
}

func TestRenderXMLWritesOffhandAsWeapon2(t *testing.T) {
	xml := RenderXML(Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Items: []Item{{
			ID:   1,
			Slot: "Offhand",
			Lines: []string{
				"Rarity: RARE",
				"雷鳴之核",
				"Expert Crackling Focus",
				"增加 90% 能量護盾",
			},
		}},
	})
	if !strings.Contains(xml, `Slot name="Weapon 2"`) {
		t.Fatalf("existing Offhand must serialize as Weapon 2:\n%s", xml)
	}
	if strings.Contains(xml, `Slot name="Offhand"`) {
		t.Fatal("XML must not keep Offhand")
	}
	got := ParseSnapshot(xml)
	found := false
	for _, it := range got.Items {
		if it.Slot == "Weapon 2" {
			found = true
		}
		if it.Slot == "Offhand" {
			t.Fatal("parse must not restore Offhand")
		}
	}
	if !found {
		t.Fatalf("parsed items=%+v", got.Items)
	}
}

func TestRenderXMLWitchStormweaverWritesSorceress(t *testing.T) {
	xml := RenderXML(Snapshot{
		ClassName:  "Witch",
		Ascendancy: "Stormweaver",
		Nodes:      []int{54447},
	})
	if !strings.Contains(xml, `className="Sorceress"`) || !strings.Contains(xml, `classId="7"`) {
		t.Fatalf("Witch+Stormweaver must serialize as Sorceress:\n%s", xml)
	}
	if strings.Contains(xml, `className="Witch"`) || strings.Contains(xml, `classId="6"`) {
		t.Fatal("must not write Witch when ascendancy is Stormweaver")
	}
	got := ParseSnapshot(xml)
	if got.ClassName != "Sorceress" || got.Ascendancy != "Stormweaver" {
		t.Fatalf("parsed %+v", got)
	}
}

// webpobAscendancyIDs is the WebPoB frontend's ascendancy map (DS + U2 in
// app/assets/index-CEAQjb0w.js): ascendancy name -> ascendClassId and
// ascendClassInternalId.
var webpobAscendancyIDs = map[string][2]string{
	"Deadeye":              {"1", "Ranger1"},
	"Pathfinder":           {"2", "Ranger3"},
	"Amazon":               {"1", "Huntress1"},
	"Spirit Walker":        {"2", "Huntress2"},
	"Ritualist":            {"3", "Huntress3"},
	"Titan":                {"1", "Warrior1"},
	"Warbringer":           {"2", "Warrior2"},
	"Smith of Kitava":      {"3", "Warrior3"},
	"Tactician":            {"1", "Mercenary1"},
	"Witchhunter":          {"2", "Mercenary2"},
	"Gemling Legionnaire":  {"3", "Mercenary3"},
	"Oracle":               {"1", "Druid1"},
	"Shaman":               {"2", "Druid2"},
	"Infernalist":          {"1", "Witch1"},
	"Blood Mage":           {"2", "Witch2"},
	"Lich":                 {"3", "Witch3"},
	"Abyssal Lich":         {"4", "Witch3b"},
	"Stormweaver":          {"1", "Sorceress1"},
	"Chronomancer":         {"2", "Sorceress2"},
	"Disciple of Varashta": {"3", "Sorceress3"},
	"Martial Artist":       {"1", "Monk1"},
	"Invoker":              {"2", "Monk2"},
	"Acolyte of Chayula":   {"3", "Monk3"},
	"Master at Arms":       {"1", "Duelist1"},
	"Knight":               {"2", "Duelist2"},
	"Assassin":             {"1", "Shadow1"},
	"Infiltrator":          {"2", "Shadow2"},
}

func specAttrsOf(t *testing.T, xml string) string {
	t.Helper()
	m := reXMLSpec.FindStringSubmatch(xml)
	if len(m) < 2 {
		t.Fatalf("XML has no <Spec> element: %s", xml)
	}
	return m[1]
}

func TestAscendInternalIDCoversAllAscendancies(t *testing.T) {
	if len(webpobAscendancyIDs) != len(poe2Ascendancies) {
		t.Fatalf("frontend map has %d entries, poe2Ascendancies has %d", len(webpobAscendancyIDs), len(poe2Ascendancies))
	}
	for _, spec := range poe2Ascendancies {
		want, ok := webpobAscendancyIDs[spec.En]
		if !ok {
			t.Fatalf("no frontend expectation for %q", spec.En)
		}
		queries := append([]string{spec.En, spec.ZhTw}, spec.Aliases...)
		for _, q := range queries {
			id, internal := ascendInternalID(q)
			if id != want[0] || internal != want[1] {
				t.Errorf("ascendInternalID(%q) = %q,%q want %q,%q", q, id, internal, want[0], want[1])
			}
		}
	}
	// Empty and unknown names keep the old "0"/"" behavior.
	for _, q := range []string{"", "   ", "None", "Grenadier"} {
		id, internal := ascendInternalID(q)
		if id != "0" || internal != "" {
			t.Errorf("ascendInternalID(%q) = %q,%q want \"0\",\"\"", q, id, internal)
		}
	}
}

func TestRenderXMLAscendancyIDsForAllAscendancies(t *testing.T) {
	for _, spec := range poe2Ascendancies {
		want, ok := webpobAscendancyIDs[spec.En]
		if !ok {
			t.Fatalf("no frontend expectation for %q", spec.En)
		}
		snap := Snapshot{
			Name:       "流亡估價師配裝",
			Level:      90,
			ClassName:  spec.Class,
			Ascendancy: spec.En,
			Nodes:      classStart(spec.Class),
			Skills:     placeholderSkills(),
		}
		xml := RenderXML(snap)
		attrs := specAttrsOf(t, xml)
		if got := xmlAttr(attrs, "ascendClassId"); got != want[0] {
			t.Errorf("%s: ascendClassId=%q want %q", spec.En, got, want[0])
		}
		if got := xmlAttr(attrs, "ascendClassInternalId"); got != want[1] {
			t.Errorf("%s: ascendClassInternalId=%q want %q", spec.En, got, want[1])
		}
		// Export → import → export must keep the same ids.
		back := ParseSnapshot(xml)
		if back.ClassName != spec.Class || back.Ascendancy != spec.En {
			t.Errorf("%s: round trip class=%q ascend=%q", spec.En, back.ClassName, back.Ascendancy)
			continue
		}
		attrs2 := specAttrsOf(t, RenderXML(back))
		if got := xmlAttr(attrs2, "ascendClassId"); got != want[0] {
			t.Errorf("%s: re-export ascendClassId=%q want %q", spec.En, got, want[0])
		}
		if got := xmlAttr(attrs2, "ascendClassInternalId"); got != want[1] {
			t.Errorf("%s: re-export ascendClassInternalId=%q want %q", spec.En, got, want[1])
		}
	}
}

func TestTreeClassIDAndClassInternalID(t *testing.T) {
	// Existing classes keep their current results.
	for class, ids := range map[string][2]string{
		"Witch":     {"6", "1"},
		"Ranger":    {"1", "2"},
		"Warrior":   {"3", "6"},
		"Sorceress": {"7", "7"},
		"Huntress":  {"2", "8"},
		"Mercenary": {"4", "9"},
		"Monk":      {"8", "10"},
		"Druid":     {"5", "11"},
	} {
		if got := treeClassID(class); got != ids[0] {
			t.Errorf("treeClassID(%q)=%q want %q", class, got, ids[0])
		}
		if got := classInternalID(class); got != ids[1] {
			t.Errorf("classInternalID(%q)=%q want %q", class, got, ids[1])
		}
	}
	// Duelist and Shadow follow the WebPoB frontend class map (3 and 4).
	for class, id := range map[string]string{"Duelist": "3", "Shadow": "4"} {
		if got := treeClassID(class); got != id {
			t.Errorf("treeClassID(%q)=%q want %q", class, got, id)
		}
		if got := classInternalID(class); got != id {
			t.Errorf("classInternalID(%q)=%q want %q", class, got, id)
		}
	}
}

func TestRenderXMLDuelistShadowIDs(t *testing.T) {
	cases := []struct {
		class, ascend                          string
		classID, ascendClassID, ascendInternal string
	}{
		{"Duelist", "Master at Arms", "3", "1", "Duelist1"},
		{"Duelist", "Knight", "3", "2", "Duelist2"},
		{"Shadow", "Assassin", "4", "1", "Shadow1"},
		{"Shadow", "Infiltrator", "4", "2", "Shadow2"},
	}
	for _, tc := range cases {
		xml := RenderXML(Snapshot{
			ClassName:  tc.class,
			Ascendancy: tc.ascend,
			Nodes:      classStart(tc.class),
		})
		attrs := specAttrsOf(t, xml)
		if got := xmlAttr(attrs, "classId"); got != tc.classID {
			t.Errorf("%s/%s: classId=%q want %q", tc.class, tc.ascend, got, tc.classID)
		}
		if got := xmlAttr(attrs, "classInternalId"); got != tc.classID {
			t.Errorf("%s/%s: classInternalId=%q want %q", tc.class, tc.ascend, got, tc.classID)
		}
		if got := xmlAttr(attrs, "ascendClassId"); got != tc.ascendClassID {
			t.Errorf("%s/%s: ascendClassId=%q want %q", tc.class, tc.ascend, got, tc.ascendClassID)
		}
		if got := xmlAttr(attrs, "ascendClassInternalId"); got != tc.ascendInternal {
			t.Errorf("%s/%s: ascendClassInternalId=%q want %q", tc.class, tc.ascend, got, tc.ascendInternal)
		}
	}
}
