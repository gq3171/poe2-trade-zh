package webpob

import (
	"strings"
	"testing"
)

func richPoE2Snap() Snapshot {
	return Snapshot{
		Name:            "讀回核對配裝",
		Level:           84,
		ClassName:       "Sorceress",
		Ascendancy:      "Stormweaver",
		ActiveWeaponSet: 2,
		Nodes:           []int{54447, 2254, 36774},
		WeaponSet1:      []int{1500},
		WeaponSet2:      []int{1501, 1502},
		WeaponSet3:      []int{1503},
		Mastery:         map[int]string{9001: "10% increased Energy Shield"},
		Jewels:          map[int]int{61259: 3},
		AttrStr:         []int{2048},
		AttrDex:         []int{2049},
		AttrInt:         []int{2050},
		NodeOverrides: []NodeOverride{{
			NodeID:      777,
			Name:        "Conquered Notable",
			ConqueredBy: "Baran",
			Stats:       []string{"+10% to Fire Resistance"},
		}},
		Skills: []SkillGroup{{
			Label:      "Main",
			FullDPS:    true,
			WeaponSets: []int{1, 2},
			Gems: []Gem{
				{NameSpec: "Spark", SkillID: "SparkPlayer", Level: 17, Quality: 12, Count: 1, SkillPart: 1, StatSet: 2},
				{NameSpec: "Considered Casting", SkillID: "SupportConsideredCastingPlayer", Level: 18, Quality: 5},
			},
		}, {
			Label:    "Spectre",
			Source:   "Item:1",
			Disabled: false,
			Gems: []Gem{{
				NameSpec:         "Bind Spectre",
				SkillID:          "BindSpectrePlayer",
				Level:            16,
				Quality:          0,
				FromItem:         true,
				SkillMinion:      "Metadata/Monsters/League/Demon",
				SkillMinionSkill: 2,
			}},
		}},
		MainSkillGroup: 0,
		Items: []Item{
			{ID: 1, Slot: "Weapon 1", Lines: []string{"Rarity: RARE", "Siphoning Wand", "--------", "Rune: Desert Rune", "Allocates Unnatural Resilience"}},
			{ID: 2, Slot: "Flask 1", Active: true, Lines: []string{"Rarity: MAGIC", "Life Flask", "--------"}},
			{ID: 3, Lines: []string{"Rarity: RARE", "Time-Lost Ruby", "--------", "Jewel"}},
		},
		Notes: "筆記 & 符號",
		Config: []ConfigInput{
			{Name: "enemyIsBoss", Kind: "string", Text: "Pinnacle"},
			{Name: "usePowerCharges", Kind: "boolean", Bool: true},
			{Name: "enemyFireResist", Kind: "number", Number: 40},
		},
		PlannerName:   "讀回核對",
		PlannerAuthor: "估價師",
		PlannerDesc:   "完整欄位",
		PlannerSlotNotes: []PlannerNote{{
			Slot: "Weapon 1",
			Mode: "prepend",
			Text: "用這把杖",
		}},
	}
}

func TestXMLReadBackKeepsStoredPoE2Fields(t *testing.T) {
	src := richPoE2Snap()
	xml := RenderXML(src)
	if lost := xmlReadBackLost(src, xml); len(lost) > 0 {
		t.Fatalf("first write dropped %v\n%s", lost, xml)
	}
	got := ParseSnapshot(xml)
	if got.ClassName != "Sorceress" || got.Ascendancy != "Stormweaver" {
		t.Fatalf("class %+v", got)
	}
	if got.Level != 84 {
		t.Fatalf("level=%d", got.Level)
	}
	if got.Notes != "筆記 & 符號" {
		t.Fatalf("notes=%q", got.Notes)
	}
	if got.ActiveWeaponSet != 2 {
		t.Fatalf("weaponSet=%d", got.ActiveWeaponSet)
	}
	if !sameNodeSet(got.WeaponSet1, src.WeaponSet1) || !sameNodeSet(got.WeaponSet2, src.WeaponSet2) || !sameNodeSet(got.WeaponSet3, src.WeaponSet3) {
		t.Fatalf("weapon-set nodes got %v %v %v", got.WeaponSet1, got.WeaponSet2, got.WeaponSet3)
	}
	if got.Jewels[61259] != 3 {
		t.Fatalf("jewels=%v", got.Jewels)
	}
	if got.Mastery[9001] != "10% increased Energy Shield" {
		t.Fatalf("mastery=%v", got.Mastery)
	}
	if !sameNodeSet(got.AttrStr, src.AttrStr) || !sameNodeSet(got.AttrDex, src.AttrDex) || !sameNodeSet(got.AttrInt, src.AttrInt) {
		t.Fatalf("attr overrides %v %v %v", got.AttrStr, got.AttrDex, got.AttrInt)
	}
	if len(got.NodeOverrides) != 1 || got.NodeOverrides[0].ConqueredBy != "Baran" {
		t.Fatalf("overrides %+v", got.NodeOverrides)
	}
	if len(got.Skills) < 2 {
		t.Fatalf("skills=%d", len(got.Skills))
	}
	g := got.Skills[0].Gems[0]
	if g.Level != 17 || g.Quality != 12 || g.SkillPart != 1 || g.StatSet != 2 {
		t.Fatalf("main gem %+v", g)
	}
	minion := got.Skills[1].Gems[0]
	if minion.SkillMinion == "" || !minion.FromItem || minion.SkillMinionSkill != 2 {
		t.Fatalf("spectre gem %+v", minion)
	}
	if len(got.Config) < 3 {
		t.Fatalf("config %+v", got.Config)
	}
	names := map[string]ConfigInput{}
	for _, in := range got.Config {
		names[in.Name] = in
	}
	if names["enemyIsBoss"].Text != "Pinnacle" || !names["usePowerCharges"].Bool || names["enemyFireResist"].Number != 40 {
		t.Fatalf("stored config missing, got %+v", got.Config)
	}
	if names["resistancePenalty"].Kind != "number" || names["resistancePenalty"].Number != -60 {
		t.Fatalf("Lv.84 must write chapter resistancePenalty -60, got %+v", got.Config)
	}
	if got.PlannerName != "讀回核對" || len(got.PlannerSlotNotes) != 1 {
		t.Fatalf("planner name=%q notes=%+v", got.PlannerName, got.PlannerSlotNotes)
	}
	flaskOn := false
	hasRune, hasAnoint := false, false
	for _, it := range got.Items {
		if it.Slot == "Flask 1" && it.Active {
			flaskOn = true
		}
		for _, line := range it.Lines {
			if strings.Contains(line, "Rune: Desert Rune") {
				hasRune = true
			}
			if strings.Contains(line, "Allocates Unnatural Resilience") {
				hasAnoint = true
			}
		}
	}
	if !flaskOn {
		t.Fatalf("flask active not read back: %+v", got.Items)
	}
	if !hasRune || !hasAnoint {
		t.Fatalf("rune/anoint lines missing: rune=%v anoint=%v items=%+v", hasRune, hasAnoint, got.Items)
	}
	xml2 := RenderXML(got)
	if lost := xmlReadBackLost(got, xml2); len(lost) > 0 {
		t.Fatalf("second write dropped %v", lost)
	}
}

func TestMCPStoreOpsSurviveWindowXML(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	seed := sparkLiveSnap()
	seed.Nodes = append(append([]int(nil), seed.Nodes...), 1207)
	seed.Items = append(seed.Items, Item{
		ID: 2, Slot: "Flask 1", Active: false,
		Lines: []string{"Rarity: MAGIC", "Life Flask", "--------"},
	})
	sess.setSnap(seed)

	mustOK := func(name string, args map[string]any) Snapshot {
		t.Helper()
		out, err := sess.Call(name, args)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !asBool(out["ok"]) {
			t.Fatalf("%s failed: %v", name, out)
		}
		live := sess.live()
		xml := RenderXML(live)
		if lost := xmlReadBackLost(live, xml); len(lost) > 0 {
			t.Fatalf("%s window XML dropped %v\n%s", name, lost, xml)
		}
		back := ParseSnapshot(xml)
		if back.ClassName != live.ClassName || skillSignature(back) == "" {
			t.Fatalf("%s read-back empty: %+v", name, back)
		}
		return live
	}

	before := sess.live()
	got := mustOK(ToolEditMeta, map[string]any{"name": "核對BD", "weaponSet": 2})
	if got.Name != "核對BD" || got.ActiveWeaponSet != 2 {
		t.Fatalf("meta %+v", got)
	}
	if skillSignature(got) != skillSignature(before) {
		t.Fatal("meta must not wipe skills")
	}

	got = mustOK(ToolEditWeaponSetNodes, map[string]any{"weaponSet": 1, "nodes": []any{1500, 1501}})
	if !sameNodeSet(got.WeaponSet1, []int{1500, 1501}) {
		t.Fatalf("ws1=%v", got.WeaponSet1)
	}
	if skillSignature(got) != skillSignature(before) {
		t.Fatal("weapon-set nodes must not wipe skills")
	}

	got = mustOK(ToolEditAttribute, map[string]any{"nodeId": 1207, "attr": "str"})
	if !hasInt(got.AttrStr, 1207) {
		t.Fatalf("attr %v", got.AttrStr)
	}

	got = mustOK(ToolEditMastery, map[string]any{"nodeId": 9001, "effect": "10% increased Energy Shield"})
	if got.Mastery[9001] == "" {
		t.Fatal("mastery missing")
	}

	got = mustOK(ToolEditNodeOverride, map[string]any{
		"nodeId": 777, "conqueredBy": "Baran", "name": "Conquered Notable",
		"stats": []any{"+10% to Fire Resistance"},
	})
	if len(got.NodeOverrides) != 1 {
		t.Fatalf("override %+v", got.NodeOverrides)
	}

	const jewelSocket = 28544
	cur := sess.live()
	cur.Nodes = append(append([]int(nil), cur.Nodes...), jewelSocket)
	sess.setSnap(cur)
	jewelMods := legalRolledAffixesOnBaseAtLevel(LookupItemBase("Ruby"), "", 2, 99)
	if len(jewelMods) < 2 {
		t.Fatalf("need 2 legal Ruby jewel affixes, got %v", jewelMods)
	}
	got = mustOK(ToolSocketJewel, map[string]any{
		"nodeId": jewelSocket,
		"name":   "Ruby",
		"lines":  []any{"Rarity: RARE", "Ruby", "--------", "Jewel", jewelMods[0], jewelMods[1]},
	})
	if got.Jewels[jewelSocket] == 0 {
		t.Fatalf("jewel map %v", got.Jewels)
	}

	got = mustOK(ToolEditConfig, map[string]any{
		"name": "enemyIsBoss", "string": "Pinnacle",
	})
	if len(got.Config) == 0 || got.Config[0].Text != "Pinnacle" {
		t.Fatalf("config %+v", got.Config)
	}
	beforeSkills := skillSignature(got)

	got = mustOK(ToolEditGem, map[string]any{
		"skill": "SparkPlayer", "minion": "", "stage": 4, "count": 3, "enabled": true,
	})
	if got.Skills[0].Gems[0].StageCount != 4 || got.Skills[0].Gems[0].Count != 3 {
		t.Fatalf("gem extra %+v", got.Skills[0].Gems[0])
	}

	got = mustOK(ToolAddGrantedSkill, map[string]any{
		"skill": "HeraldOfAshPlayer", "source": "Item:1", "minion": "",
	})
	if !hasSkill(got, "HeraldOfAshPlayer") {
		t.Fatal("granted skill missing")
	}

	got = mustOK(ToolSetMainSkillGroup, map[string]any{"skill": "SparkPlayer"})
	if got.MainSkillGroup != 0 {
		t.Fatalf("main=%d", got.MainSkillGroup)
	}

	got = mustOK(ToolToggleSkillGroup, map[string]any{"skill": "HeraldOfAshPlayer", "enabled": false})
	idx := skillGroupIndexByActive(got, "HeraldOfAshPlayer")
	if idx < 0 || !got.Skills[idx].Disabled {
		t.Fatalf("toggle %+v", got.Skills)
	}

	got = mustOK(ToolUpdateSkillGroup, map[string]any{"skill": "SparkPlayer", "label": "清圖", "fullDps": true, "weaponSets": []any{1, 2}})
	if got.Skills[0].Label != "清圖" || !got.Skills[0].FullDPS {
		t.Fatalf("update group %+v", got.Skills[0])
	}

	got = mustOK(ToolToggleFlask, map[string]any{"slot": "Flask 1", "active": true})
	on := false
	for _, it := range got.Items {
		if it.Slot == "Flask 1" && it.Active {
			on = true
		}
	}
	if !on {
		t.Fatal("flask not active")
	}

	got = mustOK(ToolEditPlanner, map[string]any{"name": "規劃", "slot": "Weapon 1", "note": "主手法杖"})
	if got.PlannerName != "規劃" || len(got.PlannerSlotNotes) == 0 {
		t.Fatalf("planner %+v", got)
	}

	got = mustOK(ToolEditTreeSpec, map[string]any{"action": "add", "title": "備用樹", "clone": true})
	if len(got.TreeSpecs) < 2 {
		t.Fatalf("tree specs %d", len(got.TreeSpecs))
	}

	got = mustOK(ToolEditSkillSet, map[string]any{"action": "add", "title": "第二套", "clone": true})
	if len(got.SkillSets) < 2 {
		t.Fatalf("skill sets %d", len(got.SkillSets))
	}

	got = mustOK(ToolEditItemSet, map[string]any{"action": "add", "title": "第二套裝備", "clone": true})
	if len(got.ItemSets) < 2 {
		t.Fatalf("item sets %d", len(got.ItemSets))
	}

	if strings.Contains(beforeSkills, "HeraldOfAshPlayer") {
		t.Fatal("pre-grant signature already had granted skill")
	}

	undone, err := sess.Call(ToolUndo, nil)
	if err != nil || !asBool(undone["ok"]) {
		t.Fatalf("undo %v %v", err, undone)
	}
	redone, err := sess.Call(ToolRedo, nil)
	if err != nil || !asBool(redone["ok"]) {
		t.Fatalf("redo %v %v", err, redone)
	}

	omitted, err := sess.Call(ToolEditConfig, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(omitted["ok"]) {
		t.Fatal("omitted config must error")
	}
}

func TestResetPassivesLeavesSkillsAndItems(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	seed := sparkLiveSnap()
	seed.Nodes = append(append([]int(nil), esManaPath...), 99901)
	sess.setSnap(seed)
	before := sess.live()
	out, err := sess.Call(ToolResetPassives, nil)
	if err != nil || !asBool(out["ok"]) {
		t.Fatalf("reset %v %v", err, out)
	}
	after := sess.live()
	if skillSignature(before) != skillSignature(after) || itemSignature(before) != itemSignature(after) {
		t.Fatal("reset tree must not wipe skills or items")
	}
	if after.ClassName != before.ClassName {
		t.Fatal("class must stay")
	}
	xml := RenderXML(after)
	if lost := xmlReadBackLost(after, xml); len(lost) > 0 {
		t.Fatalf("reset xml dropped %v", lost)
	}
}

func TestFailedConfigDoesNotReportSuccess(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(sparkLiveSnap())
	out, err := sess.Call(ToolSocketJewel, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatal("missing nodeId must not succeed")
	}
	if asString(out["error"]) == "" {
		t.Fatal("failure must say so")
	}
}

func TestEditAttributeRejectsUnknownAndUnallocatedNodes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	const attrChoice = 1207
	snap := sparkLiveSnap()
	snap.Nodes = append(append([]int(nil), snap.Nodes...), attrChoice)
	sess.setSnap(snap)

	unknown, err := sess.Call(ToolEditAttribute, map[string]any{"nodeId": 99999999, "attr": "dex"})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(unknown["ok"]) {
		t.Fatalf("nonexistent node must not succeed: %#v", unknown)
	}
	if asString(unknown["reason"]) != "unknownNode" {
		t.Fatalf("reason=%v", unknown["reason"])
	}
	ids := intList(unknown["allocatedAttributeChoiceNodes"])
	if len(ids) == 0 {
		ids = intList(unknown["allocatedTravelNodes"])
	}
	if !hasInt(ids, attrChoice) {
		t.Fatalf("must return allocated Attribute Choice nodes, got %v", ids)
	}
	if hasInt(ids, 44871) {
		t.Fatalf("Energy Shield small must not be listed as Attribute Choice, got %v", ids)
	}

	unalloc, err := sess.Call(ToolEditAttribute, map[string]any{"nodeId": 4, "attr": "dex"})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(unalloc["ok"]) {
		t.Fatalf("unallocated travel node must not succeed: %#v", unalloc)
	}
	if asString(unalloc["reason"]) != "unallocatedNode" {
		t.Fatalf("reason=%v", unalloc["reason"])
	}

	okOut, err := sess.Call(ToolEditAttribute, map[string]any{"nodeId": attrChoice, "attr": "dex"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(okOut["ok"]) {
		t.Fatalf("allocated Attribute Choice node must succeed: %#v", okOut)
	}
	if !hasInt(sess.live().AttrDex, attrChoice) {
		t.Fatalf("dex override missing: %v", sess.live().AttrDex)
	}
}

func TestEditAttributeRejectsNonAttributeChoiceNodes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := sparkLiveSnap()
	snap.ClassName = "Mercenary"
	snap.Ascendancy = "Witchhunter"
	snap.Nodes = append(append([]int(nil), snap.Nodes...), 7120, 1207)
	sess.setSnap(snap)

	es, err := sess.Call(ToolEditAttribute, map[string]any{"nodeId": 44871, "attr": "dex"})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(es["ok"]) {
		t.Fatalf("Energy Shield small must not take an attribute override: %#v", es)
	}
	if asString(es["reason"]) != "notAttributeChoice" && asString(es["reason"]) != "notTravelNode" {
		t.Fatalf("reason=%v", es["reason"])
	}
	ids := intList(es["allocatedAttributeChoiceNodes"])
	if !hasInt(ids, 1207) {
		t.Fatalf("must list allocated Attribute Choice 1207, got %v", ids)
	}
	if hasInt(ids, 44871) || hasInt(ids, 7120) {
		t.Fatalf("must not list ES or Witchhunter start, got %v", ids)
	}

	start, err := sess.Call(ToolEditAttribute, map[string]any{"nodeId": 7120, "attr": "str"})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(start["ok"]) {
		t.Fatalf("Witchhunter start must not take an attribute override: %#v", start)
	}
	if asString(start["reason"]) != "notAttributeChoice" && asString(start["reason"]) != "notTravelNode" {
		t.Fatalf("witchhunter reason=%v", start["reason"])
	}
}

func TestEditAttributeSameAttrIsNoop(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	const attrChoice = 1207
	snap := sparkLiveSnap()
	snap.Nodes = append(append([]int(nil), snap.Nodes...), attrChoice)
	snap.AttrDex = []int{attrChoice}
	sess.setSnap(snap)
	out, err := sess.Call(ToolEditAttribute, map[string]any{"nodeId": attrChoice, "attr": "dex"})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("rewriting dex onto a node that already has dex must be ok=false, got %#v", out)
	}
	if asString(out["reason"]) != "noOp" {
		t.Fatalf("reason=%q want noOp, got %#v", asString(out["reason"]), out)
	}
	if !asBool(out["noop"]) {
		t.Fatalf("must set noop=true, got %#v", out)
	}
}

func TestEditAttributeBatchSetsUnsetNodes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	snap := sparkLiveSnap()
	snap.Nodes = append(append([]int(nil), snap.Nodes...), 1207, 2847, 3446)
	snap.AttrDex = []int{1207}
	sess.setSnap(snap)
	out, err := sess.Call(ToolEditAttribute, map[string]any{
		"nodeIds": []any{1207, 2847, 3446},
		"attr":    "str",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("batch str on unset + one already-dex node must write, got %#v", out)
	}
	got := sess.live()
	if nodeAttributeOverride(got, 2847) != "str" || nodeAttributeOverride(got, 3446) != "str" {
		t.Fatalf("unset nodes must become str, 2847=%q 3446=%q", nodeAttributeOverride(got, 2847), nodeAttributeOverride(got, 3446))
	}
	if nodeAttributeOverride(got, 1207) != "str" {
		t.Fatalf("already-dex node flipping to str in the same batch must write, got %q", nodeAttributeOverride(got, 1207))
	}
	alias, err := sess.Call(ToolEditAttribute, map[string]any{
		"node_ids": []any{1207, 2847},
		"attr":     "str",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(alias["ok"]) {
		t.Fatalf("second batch onto already-str nodes must be noOp, got %#v", alias)
	}
	if asString(alias["reason"]) != "noOp" {
		t.Fatalf("reason=%q want noOp, got %#v", asString(alias["reason"]), alias)
	}
}

func TestSocketJewelRejectsAttributeNodeAndFakeBase(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	const attrNode = 1207
	const jewelSocket = 28544
	snap := sparkLiveSnap()
	snap.Nodes = append(append([]int(nil), snap.Nodes...), attrNode, jewelSocket)
	sess.setSnap(snap)

	fake, err := sess.Call(ToolSocketJewel, map[string]any{
		"nodeId": attrNode,
		"name":   "Vivid Crimson Jewel",
		"lines":  []any{"Rarity: RARE", "Vivid Crimson Jewel", "--------", "Jewel"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(fake["ok"]) {
		t.Fatalf("attribute node must not take a jewel, got %#v", fake)
	}
	if asString(fake["reason"]) != "notJewelSocket" {
		t.Fatalf("reason=%q want notJewelSocket, got %#v", asString(fake["reason"]), fake)
	}
	ids := intList(fake["allocatedJewelSockets"])
	if !hasInt(ids, jewelSocket) {
		t.Fatalf("must list allocated jewel sockets, got %v", ids)
	}
	if sess.live().Jewels[attrNode] != 0 {
		t.Fatal("must not write jewel onto an attribute node")
	}

	unknown, err := sess.Call(ToolSocketJewel, map[string]any{
		"nodeId": jewelSocket,
		"name":   "Vivid Crimson Jewel",
		"lines":  []any{"Rarity: RARE", "Vivid Crimson Jewel", "--------", "Jewel"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(unknown["ok"]) {
		t.Fatalf("invented jewel base must be refused, got %#v", unknown)
	}
	if asString(unknown["reason"]) != "unknownJewelBase" {
		t.Fatalf("reason=%q want unknownJewelBase, got %#v", asString(unknown["reason"]), unknown)
	}

	empty, err := sess.Call(ToolSocketJewel, map[string]any{
		"nodeId": jewelSocket,
		"name":   "Time-Lost Ruby",
		"lines":  []any{"Rarity: RARE", "Time-Lost Ruby", "--------", "Jewel"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(empty["ok"]) {
		t.Fatalf("0-affix rare jewel must be refused, got %#v", empty)
	}
	if asString(empty["reason"]) != "emptyJewelAffixes" && asString(empty["reason"]) != "tooFewJewelAffixes" {
		t.Fatalf("reason=%q want emptyJewelAffixes, got %#v", asString(empty["reason"]), empty)
	}
	if asInt(empty["affixCount"]) != 0 {
		t.Fatalf("affixCount must be 0, got %#v", empty)
	}
	hint := asString(empty["hint"]) + asString(empty["detailTw"]) + strings.Join(jsonStrings(empty["legalRolled"]), "；")
	if !strings.Contains(hint, "Ruby") && !strings.Contains(hint, "Emerald") && !strings.Contains(hint, "Sapphire") {
		t.Fatalf("0-affix jewel refuse must show legal Ruby/Emerald/Sapphire mods, got %s", hint)
	}
	if !strings.Contains(hint, "紅玉") || !strings.Contains(hint, "翡翠") || !strings.Contains(hint, "藍玉") {
		t.Fatalf("emptyJewelAffixes must attach 紅玉／翡翠／藍玉 T1 examples, got %s", hint)
	}
	rolled := jsonStrings(empty["legalRolled"])
	if len(rolled) < 3 {
		t.Fatalf("emptyJewelAffixes legalRolled must list T1 jewel examples, got %#v", empty["legalRolled"])
	}
	rolledBlob := strings.ToLower(strings.Join(rolled, "；") + hint)
	for _, bad := range []string{"from equipped shield", "equipped shield"} {
		if strings.Contains(rolledBlob, bad) {
			t.Fatalf("no-shield jewel refuse must not suggest %q, got %s", bad, hint)
		}
	}

	rolls := legalRolledAffixesOnBaseAtLevel(LookupItemBase("Ruby"), "", 2, 99)
	if len(rolls) < 2 {
		t.Fatalf("need 2 legal Ruby jewel affixes, got %v", rolls)
	}
	okOut, err := sess.Call(ToolSocketJewel, map[string]any{
		"nodeId": jewelSocket,
		"name":   "Ruby",
		"lines":  []any{"Rarity: RARE", "Ruby", "--------", "Jewel", rolls[0], rolls[1]},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(okOut["ok"]) {
		t.Fatalf("catalog jewel with 2–4 affixes on allocated socket must succeed, got %#v", okOut)
	}
	if sess.live().Jewels[jewelSocket] == 0 {
		t.Fatal("jewel must be socketed")
	}
}

func TestSocketJewelNormalizesJewelSuffixAndUnallocatedSocket(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load described: %v", err)
	}
	h := NewHub()
	sess := h.ensureMCP()
	const jewelSocket = 28544
	snap := sparkLiveSnap()
	sess.setSnap(snap)

	unalloc, err := sess.Call(ToolSocketJewel, map[string]any{
		"nodeId": jewelSocket,
		"base":   "Ruby Jewel",
		"lines":  []any{"Rarity: RARE", "Ruby Jewel", "--------", "Jewel"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(unalloc["ok"]) {
		t.Fatalf("unallocated jewel socket must be refused, got %#v", unalloc)
	}
	if asString(unalloc["reason"]) != "unallocatedJewelSocket" {
		t.Fatalf("reason=%q want unallocatedJewelSocket, got %#v", asString(unalloc["reason"]), unalloc)
	}
	if unalloc["nearestJewelSockets"] == nil {
		t.Fatalf("must return nearby jewel socket candidates, got %#v", unalloc)
	}
	hint := asString(unalloc["hint"]) + asString(unalloc["detailTw"])
	if !strings.Contains(hint, "webpob_edit_passives") {
		t.Fatalf("must tell the Agent to allocate the socket first, got %s", hint)
	}

	snap.Nodes = append(append([]int(nil), snap.Nodes...), jewelSocket)
	sess.setSnap(snap)
	rolls := legalRolledAffixesOnBaseAtLevel(LookupItemBase("Ruby"), "", 2, 99)
	if len(rolls) < 2 {
		t.Fatalf("need 2 legal Ruby jewel affixes, got %v", rolls)
	}
	okOut, err := sess.Call(ToolSocketJewel, map[string]any{
		"nodeId": jewelSocket,
		"base":   "Ruby Jewel",
		"lines":  []any{"Rarity: RARE", "Ruby Jewel", "--------", rolls[0], rolls[1]},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(okOut["ok"]) {
		t.Fatalf("Ruby Jewel must normalize to catalog Ruby and socket, got %#v", okOut)
	}
	if sess.live().Jewels[jewelSocket] == 0 {
		t.Fatal("normalized Ruby jewel must be socketed")
	}
}

func intList(v any) []int {
	switch t := v.(type) {
	case []int:
		return append([]int(nil), t...)
	case []any:
		out := make([]int, 0, len(t))
		for _, x := range t {
			out = append(out, asInt(x))
		}
		return out
	default:
		return nil
	}
}
