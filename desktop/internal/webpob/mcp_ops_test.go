package webpob

import (
	"fmt"
	"strings"
	"testing"
)

func sparkLiveSnap() Snapshot {
	return Snapshot{
		Name:       "流亡估價師配裝",
		Level:      90,
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Nodes:      append([]int(nil), esManaPath...),
		Skills: []SkillGroup{{
			Gems: []Gem{
				{NameSpec: "Spark", SkillID: "SparkPlayer", Level: 20, Quality: 20},
				{NameSpec: "Considered Casting", SkillID: "SupportConsideredCastingPlayer", Level: 20, Quality: 0},
			},
		}},
		Items: []Item{siphoningWand()},
		Notes: "舊筆記",
	}
}

func TestEditPassivesRemovesWrongNode(t *testing.T) {
	const wrong = 99901
	h := NewHub()
	sess := h.ensureMCP()
	seed := sparkLiveSnap()
	seed.Nodes = append(append([]int(nil), esManaPath...), wrong)
	sess.setSnap(seed)
	before := sess.live()
	out, err := sess.Call(ToolEditPassives, map[string]any{"remove": []any{wrong}})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("remove must succeed: %v", out)
	}
	after := sess.live()
	if hasNode(after, wrong) {
		t.Fatal("wrong node must be removed")
	}
	if !sameExceptTree(before, after) {
		t.Fatal("removing a passive must not change skills, equipment, or class")
	}
}

func TestEditActiveAddsAndRemovesNonMainSkill(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	before := sess.live()
	out, err := sess.Call(ToolEditActive, map[string]any{"skill": "HeraldOfAshPlayer"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("add extra skill must succeed: %v", out)
	}
	added := sess.live()
	if !hasSkill(added, "HeraldOfAshPlayer") {
		t.Fatal("extra skill group must be added")
	}
	if mainSkillID(added) != "SparkPlayer" {
		t.Fatal("main skill must stay")
	}
	if !sameNodeSet(before.Nodes, added.Nodes) || itemSignature(before) != itemSignature(added) {
		t.Fatal("extra skill must not wipe tree or equipment")
	}
	if added.ClassName != before.ClassName {
		t.Fatal("class must stay")
	}
	if !groupHasGem(added.Skills[0], "SupportConsideredCastingPlayer") {
		t.Fatal("main group supports must stay")
	}

	out, err = sess.Call(ToolEditActive, map[string]any{"skill": "HeraldOfAshPlayer", "remove": true})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("remove extra skill must succeed: %v", out)
	}
	removed := sess.live()
	if hasSkill(removed, "HeraldOfAshPlayer") {
		t.Fatal("extra skill group must be removed")
	}
	if mainSkillID(removed) != "SparkPlayer" || !hasSkill(removed, "SupportConsideredCastingPlayer") {
		t.Fatal("removing extra skill must leave main group")
	}
	if !sameNodeSet(before.Nodes, removed.Nodes) || itemSignature(before) != itemSignature(removed) {
		t.Fatal("removing extra skill must not wipe tree or equipment")
	}
}

func TestEditActiveReplacesNonMainSkill(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	seed := sparkLiveSnap()
	seed.Skills = append(seed.Skills, SkillGroup{Gems: []Gem{{NameSpec: "Herald of Ash", SkillID: "HeraldOfAshPlayer", Level: 20}}})
	sess.setSnap(seed)
	out, err := sess.Call(ToolEditActive, map[string]any{"skill": "HeraldOfThunderPlayer", "replace": "HeraldOfAshPlayer"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("replace extra skill: %v", out)
	}
	after := sess.live()
	if hasSkill(after, "HeraldOfAshPlayer") {
		t.Fatal("old extra skill must be gone")
	}
	if !hasSkill(after, "HeraldOfThunderPlayer") {
		t.Fatal("new extra skill must be present")
	}
	if mainSkillID(after) != "SparkPlayer" {
		t.Fatal("main skill must stay")
	}
}

func TestEditActiveWithoutSkillErrors(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	out, err := sess.Call(ToolEditActive, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("omitted skill must error: %v", out)
	}
	if hasSkill(sess.live(), "HeraldOfAshPlayer") {
		t.Fatal("must not add a recipe extra skill")
	}
}

func TestEditSupportOnSpecifiedGroup(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	seed := sparkLiveSnap()
	seed.Skills = append(seed.Skills, SkillGroup{Gems: []Gem{{NameSpec: "Herald of Ash", SkillID: "HeraldOfAshPlayer", Level: 20}}})
	sess.setSnap(seed)
	before := sess.live()
	const heraldSupport = "強化命中 I"
	out, err := sess.Call(ToolEditSupport, map[string]any{
		"skill":   "HeraldOfAshPlayer",
		"support": heraldSupport,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("add support on named group: %v", out)
	}
	added := sess.live()
	heraldIdx := skillGroupIndexByActive(added, "HeraldOfAshPlayer")
	if heraldIdx < 0 || !groupHasGem(added.Skills[heraldIdx], gemIDFromQuery(heraldSupport)) {
		t.Fatal("support must attach to the named extra group")
	}
	mainIdx := mainSkillGroupIndex(added)
	if groupHasGem(added.Skills[mainIdx], gemIDFromQuery(heraldSupport)) {
		t.Fatal("support must not be appended to Skills[0] when another group was named")
	}
	if !groupHasGem(added.Skills[mainIdx], "SupportConsideredCastingPlayer") {
		t.Fatal("main group supports must stay")
	}
	if mainSkillID(added) != "SparkPlayer" || !sameNodeSet(before.Nodes, added.Nodes) {
		t.Fatal("named-group support must not wipe the rest of the BD")
	}

	out, err = sess.Call(ToolEditSupport, map[string]any{
		"skill":   "HeraldOfAshPlayer",
		"support": heraldSupport,
		"remove":  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("remove support on named group: %v", out)
	}
	removed := sess.live()
	heraldIdx = skillGroupIndexByActive(removed, "HeraldOfAshPlayer")
	if heraldIdx < 0 || groupHasGem(removed.Skills[heraldIdx], gemIDFromQuery(heraldSupport)) {
		t.Fatal("support must be removed from the named group")
	}
	if !groupHasGem(removed.Skills[mainSkillGroupIndex(removed)], "SupportConsideredCastingPlayer") {
		t.Fatal("removing a support on an extra group must leave the main group's support")
	}
}

func TestEditSupportWithoutGroupErrors(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	before := sess.live()
	out, err := sess.Call(ToolEditSupport, map[string]any{"support": "SupportHourglassPlayer"})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("omitted group must error, not write Skills[0]: %v", out)
	}
	if hasSkill(sess.live(), "SupportHourglassPlayer") {
		t.Fatal("must not silently append to the main group")
	}
	if skillSignature(before) != skillSignature(sess.live()) {
		t.Fatal("omitted group must not change skills")
	}
}

func TestEditGemLevelAndQuality(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	out, err := sess.Call(ToolEditGem, map[string]any{"skill": "SparkPlayer", "level": 18, "quality": 10})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit gem: %v", out)
	}
	after := sess.live()
	g := after.Skills[0].Gems[0]
	if g.SkillID != "SparkPlayer" || g.Level != 18 || g.Quality != 10 {
		t.Fatalf("main gem not updated: %+v", g)
	}
	if after.Skills[0].Gems[1].SkillID != "SupportConsideredCastingPlayer" || after.Skills[0].Gems[1].Level != 20 {
		t.Fatal("other gems must stay")
	}
	out, err = sess.Call(ToolEditGem, map[string]any{"skill": "SparkPlayer"})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatal("omitted level/quality must error")
	}
}

func TestEditCharacterLevel(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	before := sess.live()
	out, err := sess.Call(ToolEditLevel, map[string]any{"level": 72})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit level: %v", out)
	}
	after := sess.live()
	if after.Level != 72 {
		t.Fatalf("level=%d", after.Level)
	}
	if highestGemLevel(after) > maxWearableGemLevel(72) {
		t.Fatalf("level 72 must cap gems to wearable max %d, got %d", maxWearableGemLevel(72), highestGemLevel(after))
	}
	if !sameNodeSet(before.Nodes, after.Nodes) || itemSignature(before) != itemSignature(after) {
		t.Fatal("level change must not wipe the tree or items")
	}
	out, err = sess.Call(ToolEditLevel, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatal("omitted level must error")
	}
}

func TestUnequipSlotLeavesOtherItems(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	seed := sparkLiveSnap()
	seed = upsertItem(seed, rareRing())
	sess.setSnap(seed)
	before := sess.live()
	if len(before.Items) < 2 {
		t.Fatal("need weapon and ring")
	}
	out, err := sess.Call(ToolEditEquipment, map[string]any{"slot": "Weapon 1", "remove": true})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("unequip: %v", out)
	}
	after := sess.live()
	for _, it := range after.Items {
		if it.Slot == "Weapon 1" {
			t.Fatal("weapon must be removed")
		}
	}
	if itemSignature(after) == "" || !strings.Contains(itemSignature(after), "Ring") {
		t.Fatal("other slots must stay")
	}
	if skillSignature(before) != skillSignature(after) || !sameNodeSet(before.Nodes, after.Nodes) {
		t.Fatal("unequip must not wipe skills or tree")
	}
}

func TestImportExportBuild(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	src := sparkLiveSnap()
	src.Notes = "匯入筆記"
	xml := RenderXML(src)
	code, err := EncodePobCode(xml)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(BlankStart())
	out, err := sess.Call(ToolImportBuild, map[string]any{"code": code})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("import: %v", out)
	}
	got := sess.live()
	if got.ClassName != "Sorceress" || mainSkillID(got) != "SparkPlayer" {
		t.Fatalf("imported snap %+v", got)
	}
	if got.Notes != "匯入筆記" {
		t.Fatalf("notes=%q", got.Notes)
	}
	if got.Level != 90 {
		t.Fatalf("imported level=%d", got.Level)
	}

	exp, err := sess.Call(ToolExportBuild, map[string]any{"format": "both"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(exp["ok"]) {
		t.Fatalf("export: %v", exp)
	}
	buildXML, _ := exp["buildXml"].(string)
	pob, _ := exp["pobCode"].(string)
	if !strings.Contains(buildXML, `className="Sorceress"`) || !strings.Contains(buildXML, `skillId="SparkPlayer"`) {
		t.Fatalf("export xml: %s", buildXML)
	}
	if pob == "" {
		t.Fatal("export must include PoB code")
	}
	round, err := DecodePobCode(pob)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(round, `className="Sorceress"`) {
		t.Fatal("exported PoB code must round-trip")
	}

	bad, err := sess.Call(ToolImportBuild, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(bad["ok"]) {
		t.Fatal("omitted import payload must error")
	}
}

func TestReadWriteNotes(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	read, err := sess.Call(ToolReadNotes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asString(read["notes"]) != "舊筆記" {
		t.Fatalf("read notes=%v", read["notes"])
	}
	before := sess.live()
	out, err := sess.Call(ToolEditNotes, map[string]any{"notes": "研究筆記：電球清圖"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("write notes: %v", out)
	}
	if !strings.Contains(asString(out["hint"]), "不是給玩家") {
		t.Fatalf("edit_notes must say notes are not the player reply, got %#v", out["hint"])
	}
	after := sess.live()
	if after.Notes != "研究筆記：電球清圖" {
		t.Fatalf("notes=%q", after.Notes)
	}
	if skillSignature(before) != skillSignature(after) || !sameNodeSet(before.Nodes, after.Nodes) || itemSignature(before) != itemSignature(after) {
		t.Fatal("notes must not wipe the BD")
	}
	out, err = sess.Call(ToolEditNotes, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatal("omitted notes must error")
	}
}

func TestParseSnapshotKeepsGemLevelAndNotes(t *testing.T) {
	src := sparkLiveSnap()
	src.Skills[0].Gems[0].Level = 17
	src.Skills[0].Gems[0].Quality = 12
	src.Notes = "筆記 & 符號"
	got := ParseSnapshot(RenderXML(src))
	if got.Level != 90 {
		t.Fatalf("level=%d", got.Level)
	}
	if len(got.Skills) == 0 || len(got.Skills[0].Gems) == 0 {
		t.Fatal("skills missing")
	}
	g := got.Skills[0].Gems[0]
	if g.Level != 17 || g.Quality != 12 {
		t.Fatalf("gem %+v", g)
	}
	if got.Notes != "筆記 & 符號" {
		t.Fatalf("notes=%q", got.Notes)
	}
}

func TestOffhandAliasesBecomeWeapon2(t *testing.T) {
	for _, alias := range []string{"Offhand", "Focus", "Shield", "Weapon2", "副手", "法器", "盾牌", "焦點"} {
		it := itemFromModel(map[string]any{
			"slot":  alias,
			"base":  "Expert Crackling Focus",
			"name":  "雷鳴之核",
			"lines": []any{"增加 90% 能量護盾"},
		})
		if it.Slot != "Weapon 2" {
			t.Errorf("slot %q -> %q, want Weapon 2", alias, it.Slot)
		}
	}
	if got := normalizeEquipmentSlot("Weapon 2"); got != "Weapon 2" {
		t.Fatalf("Weapon 2 stayed %q", got)
	}
	if got := normalizeEquipmentSlot("Weapon 1"); got != "Weapon 1" {
		t.Fatalf("Weapon 1 must not remap, got %q", got)
	}
}

func TestItemFromModelKeepsNameBaseWithLines(t *testing.T) {
	it := itemFromModel(map[string]any{
		"slot":  "Offhand",
		"base":  "Expert Crackling Focus",
		"name":  "雷鳴之核",
		"lines": []any{"增加 90% 能量護盾"},
	})
	want := []string{"Rarity: RARE", "雷鳴之核", "Expert Crackling Focus", "增加 90% 能量護盾"}
	if it.Slot != "Weapon 2" {
		t.Fatalf("slot=%q", it.Slot)
	}
	if strings.Join(it.Lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("lines=%q", it.Lines)
	}
	only := itemFromModel(map[string]any{
		"slot": "Focus",
		"name": "雷鳴之核",
		"base": "Expert Crackling Focus",
	})
	if strings.Join(only.Lines, "\n") != strings.Join([]string{"Rarity: RARE", "雷鳴之核", "Expert Crackling Focus"}, "\n") {
		t.Fatalf("name/base only: %q", only.Lines)
	}
	mods := itemFromModel(map[string]any{
		"slot":  "Offhand",
		"lines": []any{"增加 90% 能量護盾"},
	})
	if mods.Slot != "Weapon 2" || strings.Join(mods.Lines, "\n") != "增加 90% 能量護盾" {
		t.Fatalf("lines-only must keep mods and map slot: %+v", mods)
	}
}

func TestNewBuildDraftIsAppliedToWindow(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Gemling Legionnaire",
		"skill":      "Explosive Grenade",
		"level":      99,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("new build: %#v", out)
	}
	if !asBool(out["applied"]) {
		t.Fatalf("new_build must push the draft onto the window, got %#v", out)
	}
	if !sess.windowHoldsDraft() {
		t.Fatalf("window must hold the new_build draft")
	}
	if live := sess.live(); live.ClassName != "Mercenary" || live.Level != 99 {
		t.Fatalf("draft class/level: %+v", live)
	}
	hint := sess.inspectWorkHint()
	if strings.Contains(hint, "還沒套用到本機視窗") {
		t.Fatalf("applied new_build must not say the window is still the previous page, got %q", hint)
	}
}

func TestNewBuildOffhandWritesWeapon2XML(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Sorceress",
		"ascendancy": "Stormweaver",
		"skill":      "ArcPlayer",
		"level":      99,
		"equipment": []any{map[string]any{
			"slot":  "Offhand",
			"base":  "Expert Crackling Focus",
			"name":  "雷鳴之核",
			"lines": []any{"增加 90% 能量護盾"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("new build: %v", out)
	}
	live := sess.live()
	found := false
	for _, it := range live.Items {
		if it.Slot == "Offhand" {
			t.Fatal("live snapshot must not keep Offhand")
		}
		if it.Slot != "Weapon 2" {
			continue
		}
		found = true
		text := strings.Join(it.Lines, "\n")
		for _, want := range []string{"Rarity: RARE", "雷鳴之核", "增加 90% 能量護盾"} {
			if !strings.Contains(text, want) {
				t.Errorf("item missing %q in %q", want, text)
			}
		}
		base := itemDeclaredBase(it.Lines)
		info := LookupItemBase(base)
		if info == nil || info.Type != "Focus" {
			t.Errorf("Offhand fake base must resolve to a real Focus, got %q in %q", base, text)
		}
	}
	if !found {
		t.Fatalf("live items=%+v", live.Items)
	}
	xml := RenderXML(live)
	if !strings.Contains(xml, `Slot name="Weapon 2"`) {
		t.Fatalf("XML must write Weapon 2:\n%s", xml)
	}
	if strings.Contains(xml, `Slot name="Offhand"`) {
		t.Fatal("XML must not write Offhand")
	}
}

func TestEditEquipmentOffhandBecomesWeapon2(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":  "Offhand",
		"name":  "雷鳴之核",
		"base":  "Expert Crackling Focus",
		"lines": []any{"增加 90% 能量護盾"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit: %v", out)
	}
	var off Item
	for _, it := range sess.live().Items {
		if it.Slot == "Weapon 2" {
			off = it
		}
		if it.Slot == "Offhand" {
			t.Fatal("edit must not leave Offhand")
		}
	}
	if off.Slot != "Weapon 2" || !strings.Contains(strings.Join(off.Lines, "\n"), "雷鳴之核") {
		t.Fatalf("weapon 2=%+v", off)
	}
	out, err = sess.Call(ToolEditEquipment, map[string]any{"slot": "Offhand", "remove": true})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("remove: %v", out)
	}
	for _, it := range sess.live().Items {
		if it.Slot == "Weapon 2" || it.Slot == "Offhand" {
			t.Fatalf("Offhand remove must drop Weapon 2, still %+v", it)
		}
	}
}

func TestNewBuildWitchStormweaverBecomesSorceress(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "女巫",
		"ascendancy": "風暴編織者",
		"skill":      "ArcPlayer",
		"level":      99,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("new build: %v", out)
	}
	live := sess.live()
	if live.ClassName != "Sorceress" || live.Ascendancy != "Stormweaver" {
		t.Fatalf("live class=%q ascend=%q", live.ClassName, live.Ascendancy)
	}
	if asString(out["classTw"]) != "女術者" {
		t.Fatalf("classTw=%v", out["classTw"])
	}
	xml := RenderXML(live)
	if !strings.Contains(xml, `className="Sorceress"`) || !strings.Contains(xml, `ascendClassName="Stormweaver"`) {
		t.Fatalf("XML must write Sorceress/Stormweaver:\n%s", xml)
	}
	if strings.Contains(xml, `className="Witch"`) || strings.Contains(xml, `classId="6"`) {
		t.Fatal("XML must not keep Witch ids")
	}
	if !strings.Contains(xml, `classId="7"`) {
		t.Fatalf("tree classId must be Sorceress 7:\n%s", xml)
	}
}

func TestEditGemRefusesLevelAboveWearable(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	snap := sparkLiveSnap()
	snap.Level = 30
	sess.setSnap(snap)
	out, err := sess.Call(ToolEditGem, map[string]any{"skill": "SparkPlayer", "level": 30})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("gem 30 at character 30 must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "gemLevelTooHigh" {
		t.Fatalf("reason=%v", out["reason"])
	}
	if asInt(out["wearableMax"]) != maxWearableGemLevel(30) {
		t.Fatalf("wearableMax=%v want %d", out["wearableMax"], maxWearableGemLevel(30))
	}
	if sess.live().Skills[0].Gems[0].Level == 30 {
		t.Fatal("refused gem level must not be written")
	}
}

func TestEditEquipmentRefusesGenericRing(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot": "Ring 1",
		"base": "Ring",
		"name": "測試戒指",
		"lines": []any{
			"Rarity: Rare",
			"測試戒指",
			"Ring",
			"--------",
			"+24% to Fire Resistance",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("generic Ring must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "unknownBase" {
		t.Fatalf("reason=%v", out["reason"])
	}
	suggest := fmt.Sprint(out["suggestedBases"])
	if !strings.Contains(suggest, "Ruby") && !strings.Contains(suggest, "Gold") && !strings.Contains(suggest, "Sapphire") && !strings.Contains(suggest, "Iron") && !strings.Contains(suggest, "Amethyst") && !strings.Contains(suggest, "Prismatic") {
		t.Fatalf("suggestedBases must list real ring bases, got %s", suggest)
	}
}

func TestUnknownGenericSlotBasesReturnFourToSixWearableWithLevel(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	cases := []struct {
		slot string
		base string
		want []string
	}{
		{"Belt", "Belt", []string{"Belt"}},
		{"Amulet", "Amulet", []string{"Amulet"}},
		{"Ring 1", "Ring", []string{"Ring"}},
		{"Flask 1", "Life Flask", []string{"Life Flask"}},
		{"Charm 1", "Charm", []string{"Charm"}},
	}
	for _, c := range cases {
		out, err := sess.Call(ToolEditEquipment, map[string]any{
			"slot":   c.slot,
			"base":   c.base,
			"rarity": "Rare",
		})
		if err != nil {
			t.Fatalf("%s %s: %v", c.slot, c.base, err)
		}
		if asBool(out["ok"]) {
			t.Fatalf("%s generic %q must be refused, got %#v", c.slot, c.base, out)
		}
		if asString(out["reason"]) != "unknownBase" {
			t.Fatalf("%s reason=%q want unknownBase, got %#v", c.slot, asString(out["reason"]), out)
		}
		rows := warningMaps(out["suggestedBases"])
		if n := len(rows); n < 4 || n > 6 {
			t.Fatalf("%s suggestedBases want 4–6 rows, got %d %#v", c.slot, n, rows)
		}
		blob := suggestedBasesWithLevels(rows) + asString(out["hint"]) + asString(out["detailTw"])
		if !strings.Contains(blob, "需求等級") {
			t.Fatalf("%s must include required levels, got %s %#v", c.slot, blob, rows)
		}
		hit := false
		for _, row := range rows {
			name := asString(row["name"])
			if name == "" || asInt(row["level"]) <= 0 {
				t.Fatalf("%s suggestion missing name/level: %#v", c.slot, row)
			}
			for _, w := range c.want {
				if strings.Contains(name, w) {
					hit = true
				}
			}
		}
		if !hit {
			t.Fatalf("%s suggestions must match slot type %v, got %#v", c.slot, c.want, rows)
		}
	}
}

func TestEditEquipmentFlaskBasesFromMetadata(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if LookupItemBase("Ultimate Life Flask") == nil || LookupItemBase("Lesser Mana Flask") == nil {
		t.Fatal("metadata flask names must be in the item catalog")
	}
	if LookupItemBase("Life Flask") != nil {
		t.Fatal("generic Life Flask must not be a catalog base")
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	okOut, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Flask 1",
		"base":   "Ultimate Life Flask",
		"rarity": "Magic",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(okOut["ok"]) {
		t.Fatalf("Ultimate Life Flask on Flask 1 must write, got %#v", okOut)
	}
	got := slotItem(sess.live(), "Flask 1")
	blob := strings.Join(got.Lines, "\n")
	if !strings.Contains(blob, "Ultimate Life Flask") {
		t.Fatalf("flask slot must keep the catalog base, got %q", blob)
	}
	bad, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot": "Flask 1",
		"base": "Life Flask",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(bad["ok"]) {
		t.Fatalf("generic Life Flask must be refused, got %#v", bad)
	}
	if asString(bad["reason"]) != "unknownBase" {
		t.Fatalf("reason=%v", bad["reason"])
	}
	suggest := fmt.Sprint(bad["suggestedBases"])
	if !strings.Contains(suggest, "Life Flask") || strings.Contains(suggest, "Life Bounty") {
		t.Fatalf("suggestedBases must list real life flasks, got %s", suggest)
	}
	desc, err := sess.Call(ToolReadDesc, map[string]any{"query": "Life Flask"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(desc["ok"]) {
		t.Fatalf("read_description Life Flask must resolve, got %#v", desc)
	}
	descBlob := fmt.Sprintf("%v", desc)
	if strings.Contains(descBlob, "Life Bounty") || strings.Contains(asString(desc["en"]), "Life Bounty") {
		t.Fatalf("Life Flask must not resolve to the Life Bounty support, got %#v", desc)
	}
	if asString(desc["kind"]) != KindItem {
		t.Fatalf("kind=%v want item", desc["kind"])
	}
	if !strings.Contains(descBlob, "Ultimate Life Flask") && !strings.Contains(fmt.Sprint(desc["suggestedBases"]), "Life Flask") {
		t.Fatalf("description must name real flask bases, got %#v", desc)
	}
	exact, err := sess.Call(ToolReadDesc, map[string]any{"query": "Ultimate Life Flask"})
	if err != nil {
		t.Fatal(err)
	}
	if asString(exact["en"]) != "Ultimate Life Flask" || asString(exact["kind"]) != KindItem {
		t.Fatalf("exact flask base description, got %#v", exact)
	}
}

func TestAssembleRareWithoutNameKeepsPoBBaseLine(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	weapon := assembleItemLines("RARE", "", "Siege Crossbow", []string{"Adds 8 to 12 Physical Damage"})
	if len(weapon) < 3 || !strings.EqualFold(weapon[0], "Rarity: RARE") || weapon[1] != "鍛造十字弓" || weapon[2] != "Siege Crossbow" {
		t.Fatalf("rare weapon without name must be Rarity + Traditional Chinese rare name + base, got %#v", weapon)
	}
	_, headers, _ := itemHeaderParts(weapon)
	if len(headers) < 2 {
		t.Fatal("PoB rare format requires two header lines before mods")
	}
	wb := LookupItemBase(headers[1])
	if wb == nil || wb.WeaponMin+wb.WeaponMax <= 0 {
		t.Fatalf("PoB base %q must have weapon damage, got %+v", headers[1], wb)
	}
	same := assembleItemLines("Rare", "Siege Crossbow", "Siege Crossbow", nil)
	_, sameH, _ := itemHeaderParts(same)
	if len(sameH) < 2 || sameH[0] != "鍛造十字弓" || sameH[1] != "Siege Crossbow" {
		t.Fatalf("name==base must still emit a distinct Traditional Chinese rare name line, got %#v", same)
	}

	helm := assembleItemLines("rare", "", "Gladiatorial Helm", []string{"+70 to maximum Life"})
	_, hh, _ := itemHeaderParts(helm)
	if len(hh) < 2 || hh[0] != "鍛造頭盔" || hh[1] != "Gladiatorial Helm" {
		t.Fatalf("rare helm without name must keep the Traditional Chinese rare name + base line, got %#v", helm)
	}
	hb := LookupItemBase(hh[1])
	if hb == nil || hb.Armour <= 0 {
		t.Fatalf("PoB helm base %q must have armour, got %+v", hh[1], hb)
	}

	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"base":   "Siege Crossbow",
		"rarity": "Rare",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("write rare without name must succeed, got %#v", out)
	}
	var got []string
	for _, it := range sess.live().Items {
		if normalizeEquipmentSlot(it.Slot) != "Weapon 1" {
			continue
		}
		got = it.Lines
	}
	_, liveH, _ := itemHeaderParts(got)
	if len(liveH) < 2 || liveH[0] != "鍛造十字弓" || liveH[1] != "Siege Crossbow" {
		t.Fatalf("written rare without name must keep Traditional Chinese rare name + base, got %#v", got)
	}
	english := assembleItemLines("RARE", "Crafted Item", "Siege Crossbow", nil)
	_, enH, _ := itemHeaderParts(english)
	if len(enH) < 1 || enH[0] == "Crafted Item" || strings.Contains(strings.Join(english, "\n"), "Crafted Item") {
		t.Fatalf("must never save English Crafted Item, got %#v", english)
	}
	liveBase := LookupItemBase(liveH[1])
	if liveBase == nil || liveBase.WeaponMin+liveBase.WeaponMax <= 0 {
		t.Fatalf("written weapon must resolve to a damaging PoB base, got %+v", liveBase)
	}
}

func TestEditSkillRefusesOverTierOilGrenadeAt20(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 20
	sess.setSnap(snap)
	out, err := sess.Call(ToolEditSkill, map[string]any{"skill": "Oil Grenade"})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("Oil Grenade tier 9 at character 20 must be refused, got %#v", out)
	}
	if asString(out["reason"]) != "gemTierTooHigh" {
		t.Fatalf("reason=%v", out["reason"])
	}
	if asInt(out["unlockLevel"]) != gemUnlockCharacterLevel(9) {
		t.Fatalf("unlockLevel=%v want %d", out["unlockLevel"], gemUnlockCharacterLevel(9))
	}
}

func TestEditActiveAllowsOilGrenadeAt40(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Level = 40
	sess.setSnap(snap)
	out, err := sess.Call(ToolEditActive, map[string]any{"skill": "Oil Grenade"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("Oil Grenade at character 40 must be allowed, got %#v", out)
	}
}

func TestEditSupportUnknownReturnsCompatibleSupports(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())

	active, err := sess.Call(ToolEditSupport, map[string]any{
		"skill":   "Explosive Grenade",
		"support": "分裂彈藥",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(active["ok"]) {
		t.Fatalf("active skill used as support must fail, got %#v", active)
	}
	if asString(active["reason"]) != "notASupport" {
		t.Fatalf("reason=%q want notASupport, got %#v", asString(active["reason"]), active)
	}
	comps := jsonStrings(active["suggestedSupports"])
	if len(comps) == 0 {
		comps = jsonStrings(active["compatibleSupports"])
	}
	if len(comps) == 0 {
		t.Fatalf("must list real compatible supports, got %#v", active)
	}
	if asInt(active["compatibleSupportsTotal"]) < len(comps) {
		t.Fatalf("fail path must still report compatibleSupportsTotal, got %#v", active)
	}
	for _, name := range comps {
		if strings.Contains(name, "分裂彈藥") {
			t.Fatalf("compatibleSupports must not include the active skill, got %v", comps)
		}
	}

	unknown, err := sess.Call(ToolEditSupport, map[string]any{
		"skill":   "Explosive Grenade",
		"support": "InventedSupportXYZ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(unknown["ok"]) {
		t.Fatalf("unknown support must fail, got %#v", unknown)
	}
	if asString(unknown["reason"]) != "unknownSupport" {
		t.Fatalf("reason=%q want unknownSupport, got %#v", asString(unknown["reason"]), unknown)
	}
	if len(jsonStrings(unknown["compatibleSupports"])) == 0 {
		t.Fatalf("unknown support must still list compatibleSupports, got %#v", unknown)
	}
}

func TestMalformedEquipmentArgsRejected(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	before := len(sess.live().Items)

	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":     "Ring 1",
		"itemName": "金戒指",
		"mods":     []any{"+20 to maximum Life"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("malformed args must not write, got %#v", out)
	}
	if asString(out["reason"]) != "malformedArgs" {
		t.Fatalf("reason=%q want malformedArgs, got %#v", asString(out["reason"]), out)
	}
	nameOnly, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot": "Ring 1",
		"name": "Gold Ring",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(nameOnly["ok"]) {
		t.Fatalf("name without base must not write a blank ring, got %#v", nameOnly)
	}
	if len(sess.live().Items) != before {
		t.Fatalf("malformed writes must not add items, before=%d after=%d", before, len(sess.live().Items))
	}
}

func TestRawBaseStatLineRejected(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	out, err := sess.Call(ToolEditEquipment, map[string]any{
		"slot":   "Weapon 1",
		"base":   "Siege Crossbow",
		"rarity": "Rare",
		"lines":  []any{"1.80 attacks per Second", "Adds 8 to 12 Physical Damage"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("raw base stat line must not write, got %#v", out)
	}
	if asString(out["reason"]) != "rawBaseStat" {
		t.Fatalf("reason=%q want rawBaseStat, got %#v", asString(out["reason"]), out)
	}
}

func TestReadDescriptionNotFoundReturnsClosestMatches(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolReadDesc, map[string]any{"query": "Stun IV"})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("Stun IV must not exist, got %#v", out)
	}
	if asString(out["reason"]) != "notFound" {
		t.Fatalf("reason=%q want notFound, got %#v", asString(out["reason"]), out)
	}
	got := jsonStrings(out["closestMatches"])
	if !containsStr(got, "Stun II") || !containsStr(got, "Stun III") {
		t.Fatalf("closestMatches must include Stun II and Stun III, got %v", got)
	}
	if containsStr(got, "Stun IV") {
		t.Fatalf("closestMatches must not include the missing query, got %v", got)
	}
	if asString(out["maxTier"]) != "Stun III" {
		t.Fatalf("maxTier=%q want Stun III, got %#v", asString(out["maxTier"]), out)
	}
	if !strings.Contains(asString(out["hint"]), "沒有更高層級") || !strings.Contains(asString(out["hint"]), "Stun III") {
		t.Fatalf("hint must say no higher tier exists, got %s", asString(out["hint"]))
	}

	ok, err := sess.Call(ToolReadDesc, map[string]any{"query": "Stun III"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(ok["ok"]) {
		t.Fatalf("Stun III must exist, got %#v", ok)
	}
}

func TestEditSupportAlreadyPresentIsNoop(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	before := skillSignature(sess.live())
	out, err := sess.Call(ToolEditSupport, map[string]any{
		"skill":   "Explosive Grenade",
		"support": "Rapid Casting",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("adding a support already on the group must not be ok=true, got %#v", out)
	}
	reason := asString(out["reason"])
	if reason != "noOp" && reason != "duplicateSupport" {
		t.Fatalf("reason=%q want noOp or duplicateSupport, got %#v", reason, out)
	}
	if !asBool(out["noop"]) {
		t.Fatalf("must set noop=true, got %#v", out)
	}
	if skillSignature(sess.live()) != before {
		t.Fatal("noop edit_support must not change gems")
	}
}

func TestEditSupportRemoveMissingIsNoop(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	before := skillSignature(sess.live())
	out, err := sess.Call(ToolEditSupport, map[string]any{
		"skill":   "Explosive Grenade",
		"support": "Payload",
		"remove":  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("removing a support that is not present must not be ok=true, got %#v", out)
	}
	if asString(out["reason"]) != "noOp" {
		t.Fatalf("reason=%q want noOp, got %#v", asString(out["reason"]), out)
	}
	if skillSignature(sess.live()) != before {
		t.Fatal("missing remove must not change gems")
	}
}

func TestAssembleFlaskUsesOfficialTraditionalChineseBase(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	life := assembleItemLines("RARE", "", "Ultimate Life Flask", nil)
	blob := strings.Join(life, "\n")
	if strings.Contains(blob, "稀有生命藥劑") || strings.Contains(blob, "稀有") {
		t.Fatalf("flasks must not be named 稀有…, got %#v", life)
	}
	if !strings.Contains(blob, "終極生命藥劑") || !strings.Contains(blob, "Ultimate Life Flask") {
		t.Fatalf("flask must use official Traditional Chinese base name, got %#v", life)
	}
	if !strings.Contains(strings.ToUpper(life[0]), "NORMAL") && !strings.Contains(strings.ToUpper(life[0]), "MAGIC") {
		t.Fatalf("flask rarity must be Normal/Magic, got %#v", life)
	}
	charm := assembleItemLines("", "", "Staunching Charm", nil)
	cblob := strings.Join(charm, "\n")
	if strings.Contains(cblob, "稀有符咒") {
		t.Fatalf("charms must not be named 稀有符咒, got %#v", charm)
	}
	if !strings.Contains(cblob, "止血護符") && !strings.Contains(cblob, "Staunching Charm") {
		t.Fatalf("charm must keep official name, got %#v", charm)
	}
	it := Item{Slot: "Flask 1", Lines: life}
	label := itemWindowLabel(it)
	if strings.Contains(label, "稀有生命藥劑") {
		t.Fatalf("window label must not prepend 稀有, got %q", label)
	}
	if !strings.Contains(label, "終極生命藥劑") && !strings.Contains(label, "Ultimate Life Flask") {
		t.Fatalf("window label must show official flask name, got %q", label)
	}
}

func TestEditSupportRefusesIncompatibleMinionInstabilityOnOilGrenade(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := mercenaryGrenadeSnap()
	snap.Skills = append(snap.Skills, SkillGroup{Gems: []Gem{
		{SkillID: "OilGrenadePlayer", NameSpec: "Oil Grenade", Level: 20},
	}})
	sess.setSnap(snap)
	before := sess.live()
	out, err := sess.Call(ToolEditSupport, map[string]any{
		"skill":   "燃油擲彈",
		"support": "復仇之靈",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("incompatible support must not write as ok=true: %#v", out)
	}
	if asString(out["reason"]) != "incompatibleSupport" {
		t.Fatalf("reason=%q want incompatibleSupport, got %#v", asString(out["reason"]), out)
	}
	if asString(out["mismatch"]) != "requireSkillTypes" {
		t.Fatalf("mismatch=%q want requireSkillTypes, got %#v", asString(out["mismatch"]), out)
	}
	oilIdx := skillGroupIndexByActive(sess.live(), "燃油擲彈")
	if oilIdx < 0 {
		t.Fatal("oil grenade group missing")
	}
	if groupHasGem(sess.live().Skills[oilIdx], gemIDFromQuery("復仇之靈")) {
		t.Fatal("復仇之靈 must not be written onto 燃油擲彈")
	}
	if !sameGemLoadout(before, sess.live()) {
		t.Fatal("refused incompatible support must not change the loadout")
	}
	sug := jsonStrings(out["suggestedSupports"])
	if n := len(sug); n < minSuggestedSupports || n > maxSuggestedSupports {
		t.Fatalf("suggestedSupports want %d–%d names, got %d %#v", minSuggestedSupports, maxSuggestedSupports, n, sug)
	}
	oil := LookupGem("燃油擲彈")
	if oil == nil {
		oil = LookupGem("OilGrenadePlayer")
	}
	if oil == nil {
		t.Fatal("oil grenade gem missing from catalog")
	}
	for _, name := range sug {
		if strings.Contains(name, "復仇之靈") {
			t.Fatalf("suggestedSupports must not include the incompatible gem, got %v", sug)
		}
		info := resolveGem(name)
		if info == nil {
			t.Fatalf("suggestedSupports %q is not a real gem", name)
		}
		if mismatch := supportIncompatibleWith(info, oil); mismatch != "" {
			t.Fatalf("suggested support %q is still incompatible (%s)", name, mismatch)
		}
	}
}

func TestEditSupportRepeatedToggleStillWrites(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(mercenaryGrenadeSnap())
	argsAdd := map[string]any{"skill": "爆炸擲彈", "support": "承載"}
	argsRemove := map[string]any{"skill": "爆炸擲彈", "support": "承載", "remove": true}
	mustOK := func(step string, args map[string]any) {
		t.Helper()
		out, err := sess.Call(ToolEditSupport, args)
		if err != nil {
			t.Fatal(err)
		}
		if !asBool(out["ok"]) {
			t.Fatalf("%s must succeed, got %#v", step, out)
		}
	}
	mustOK("add 1", argsAdd)
	mustOK("remove 1", argsRemove)
	mustOK("add 2", argsAdd)
	mustOK("remove 2", argsRemove)
	out, err := sess.Call(ToolEditSupport, argsAdd)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("third add after two add/remove cycles must still write, got %#v", out)
	}
	if asString(out["reason"]) == "repeatedSupportToggle" {
		t.Fatalf("must not refuse with repeatedSupportToggle, got %#v", out)
	}
	idx := skillGroupIndexByActive(sess.live(), "爆炸擲彈")
	if idx < 0 || !groupHasGem(sess.live().Skills[idx], gemIDFromQuery("承載")) {
		t.Fatal("third add must write 承載 back onto 爆炸擲彈")
	}
}
