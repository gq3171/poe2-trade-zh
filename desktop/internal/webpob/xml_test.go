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
