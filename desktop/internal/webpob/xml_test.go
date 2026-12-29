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
