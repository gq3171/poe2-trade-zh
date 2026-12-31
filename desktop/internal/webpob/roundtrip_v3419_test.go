package webpob

import (
	"strings"
	"testing"

	"poe2-price-checker/internal/ai"
)

func tenChineseGear() []any {
	return []any{
		map[string]any{"slot": "Weapon 1", "rarity": "Rare", "name": "電弧之觸", "base": "Siphoning Wand", "lines": []any{"+110 to maximum Mana", "Gain 20% of Damage as Extra Lightning Damage"}},
		map[string]any{"slot": "Offhand", "rarity": "Unique", "name": "The Eternal Spark", "base": "Crystal Focus"},
		map[string]any{"slot": "Helmet", "rarity": "Rare", "name": "雷鳴之冠", "base": "Jade Tiara", "lines": []any{"+40% 閃電抗性", "+70 最大能量護盾"}},
		map[string]any{"slot": "Body", "rarity": "Unique", "name": "Cloak of Flame", "base": "Silk Robe"},
		map[string]any{"slot": "Gloves", "rarity": "Rare", "name": "織雷手套", "base": "Expert Stitched Gloves"},
		map[string]any{"slot": "Boots", "rarity": "Unique", "name": "Wondertrap", "base": "Silk Slippers"},
		map[string]any{"slot": "Amulet", "rarity": "Rare", "name": "風暴護符", "base": "Gold Amulet", "lines": []any{"+40% 冰冷抗性", "+80 最大生命"}},
		map[string]any{"slot": "Ring 1", "rarity": "Rare", "name": "余燼戒指", "base": "Ruby Ring", "lines": []any{"+24% 火焰抗性", "+80 最大生命"}},
		map[string]any{"slot": "ring2", "rarity": "Unique", "name": "Dream Fragments", "base": "Sapphire Ring"},
		map[string]any{"slot": "Belt", "rarity": "Rare", "name": "堅韌腰帶", "base": "Rawhide Belt", "lines": []any{"+25% 混沌抗性", "+40 最大生命"}},
	}
}

func tenChineseSlots() []string {
	return []string{"Weapon 1", "Weapon 2", "Helmet", "Body Armour", "Gloves", "Boots", "Amulet", "Ring 1", "Ring 2", "Belt"}
}

func assertTenChineseItems(t *testing.T, items []Item) {
	t.Helper()
	got := map[string]Item{}
	for _, it := range items {
		slot := normalizeEquipmentSlot(it.Slot)
		if slot == "" {
			continue
		}
		got[slot] = it
	}
	for _, slot := range tenChineseSlots() {
		it, ok := got[slot]
		if !ok {
			t.Fatalf("missing slot %s in %+v", slot, items)
		}
		if it.ID <= 0 {
			t.Fatalf("slot %s has itemId %d", slot, it.ID)
		}
		text := strings.Join(it.Lines, "\n")
		switch slot {
		case "Weapon 1":
			if !strings.Contains(text, "電弧之觸") {
				t.Fatalf("%s missing 電弧之觸: %q", slot, text)
			}
		case "Weapon 2", "Body Armour", "Boots", "Ring 2":
			if !itemRarityIsUnique(it.Lines) {
				t.Fatalf("%s must stay UNIQUE, got %q", slot, text)
			}
		}
	}
}

func TestTenItemChineseUniqueRareRoundTrip(t *testing.T) {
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
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Sorceress",
		"ascendancy": "Stormweaver",
		"skill":      "ArcPlayer",
		"supports":   []any{"SupportControlledDestructionPlayer"},
		"level":      99,
		"equipment":  tenChineseGear(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("new_build: %v", out)
	}
	live := sess.live()
	assertTenChineseItems(t, live.Items)
	xml := RenderXML(live)
	if lost := xmlReadBackLost(live, xml); len(lost) > 0 {
		t.Fatalf("new_build 10 Chinese Unique/Rare items must round-trip, dropped %v\n%s", lost, xml)
	}
	parsed := ParseSnapshot(xml)
	assertTenChineseItems(t, parsed.Items)

	out, err = sess.Call(ToolEditEquipment, map[string]any{
		"slot":  "Helmet",
		"name":  "雷鳴之冠",
		"base":  "Jade Tiara",
		"lines": []any{"+45% 閃電抗性", "+70 最大能量護盾", "+12% 火焰抗性"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_equipment: %v", out)
	}
	live = sess.live()
	assertTenChineseItems(t, live.Items)
	xml = RenderXML(live)
	if lost := xmlReadBackLost(live, xml); len(lost) > 0 {
		t.Fatalf("edit_equipment must keep 10-item round-trip, dropped %v", lost)
	}

	out, err = sess.Call(ToolEditMeta, map[string]any{"name": "風暴編織者電弧"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("rename after 10 items must not refuse XML items drop: %v", out)
	}
	if sess.live().Name != "風暴編織者電弧" {
		t.Fatalf("name=%q", sess.live().Name)
	}
	assertTenChineseItems(t, sess.live().Items)
}

func TestZeroItemIDsRoundTrip(t *testing.T) {
	src := Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Nodes:      append([]int(nil), classStart("Sorceress")...),
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ArcPlayer", NameSpec: "Arc", Level: 20}}}},
	}
	for i, row := range tenChineseGear() {
		it := itemFromModel(row)
		it.ID = 0
		if i == 1 && it.Slot != "Weapon 2" {
			t.Fatalf("Offhand must become Weapon 2, got %q", it.Slot)
		}
		src.Items = append(src.Items, it)
	}
	xml := RenderXML(src)
	if strings.Contains(xml, `itemId="0"`) {
		t.Fatalf("Slot itemId=0 must not serialize:\n%s", xml)
	}
	if lost := xmlReadBackLost(src, xml); len(lost) > 0 {
		t.Fatalf("ID=0 Unique/Rare Chinese items must round-trip, dropped %v\n%s", lost, xml)
	}
	assertTenChineseItems(t, ParseSnapshot(xml).Items)
}

func TestUUIDWindowStoreItemsRoundTrip(t *testing.T) {
	raw := []byte(`{
		"name":"風暴編織者電弧","level":99,"classId":"sorceress","ascendancyId":"Stormweaver",
		"tree":{"allocatedNodeIds":[54447]},
		"skills":[{"gems":[{"gemId":"ArcPlayer","nameSpec":"Arc","level":20}]}],
		"items":{
			"aaaaaaaa-1111-4000-8000-000000000001":{"id":"aaaaaaaa-1111-4000-8000-000000000001","name":"電弧之觸","baseName":"Siphoning Wand","rarity":"rare","rawText":"Rarity: RARE\n電弧之觸\nSiphoning Wand\n--------\n增加 88% 法術傷害"},
			"aaaaaaaa-1111-4000-8000-000000000002":{"id":"aaaaaaaa-1111-4000-8000-000000000002","name":"風暴之心","baseName":"Expert Crackling Focus","rarity":"unique","rawText":"Rarity: UNIQUE\n風暴之心\nExpert Crackling Focus\n--------\n增加 90% 能量護盾"},
			"aaaaaaaa-1111-4000-8000-000000000003":{"id":"aaaaaaaa-1111-4000-8000-000000000003","name":"雷鳴之冠","baseName":"Expert Woven Tiara","rarity":"rare","rawText":"Rarity: RARE\n雷鳴之冠\nExpert Woven Tiara\n--------\n+40% 閃電抗性"},
			"aaaaaaaa-1111-4000-8000-000000000004":{"id":"aaaaaaaa-1111-4000-8000-000000000004","name":"雷雲法衣","baseName":"Expert Spellslinger Robe","rarity":"unique","rawText":"Rarity: UNIQUE\n雷雲法衣\nExpert Spellslinger Robe\n--------\n+50% 閃電抗性"},
			"aaaaaaaa-1111-4000-8000-000000000005":{"id":"aaaaaaaa-1111-4000-8000-000000000005","name":"織雷手套","baseName":"Expert Stitched Gloves","rarity":"rare","rawText":"Rarity: RARE\n織雷手套\nExpert Stitched Gloves"},
			"aaaaaaaa-1111-4000-8000-000000000006":{"id":"aaaaaaaa-1111-4000-8000-000000000006","name":"疾風之履","baseName":"Expert Silk Slippers","rarity":"unique","rawText":"Rarity: UNIQUE\n疾風之履\nExpert Silk Slippers\n--------\n+25% 移動速度"},
			"aaaaaaaa-1111-4000-8000-000000000007":{"id":"aaaaaaaa-1111-4000-8000-000000000007","name":"風暴護符","baseName":"Gold Amulet","rarity":"rare","rawText":"Rarity: RARE\n風暴護符\nGold Amulet\n--------\n+40% 冰冷抗性"},
			"aaaaaaaa-1111-4000-8000-000000000008":{"id":"aaaaaaaa-1111-4000-8000-000000000008","name":"余燼戒指","baseName":"Ruby Ring","rarity":"rare","rawText":"Rarity: RARE\n余燼戒指\nRuby Ring\n--------\n+24% 火焰抗性"},
			"aaaaaaaa-1111-4000-8000-000000000009":{"id":"aaaaaaaa-1111-4000-8000-000000000009","name":"靜電指環","baseName":"Sapphire Ring","rarity":"unique","rawText":"Rarity: UNIQUE\n靜電指環\nSapphire Ring\n--------\n+40% 冰冷抗性"},
			"aaaaaaaa-1111-4000-8000-00000000000a":{"id":"aaaaaaaa-1111-4000-8000-00000000000a","name":"堅韌腰帶","baseName":"Leather Belt","rarity":"rare","rawText":"Rarity: RARE\n堅韌腰帶\nLeather Belt\n--------\n+30% 混沌抗性"}
		},
		"equipped":{
			"Weapon 1":"aaaaaaaa-1111-4000-8000-000000000001",
			"Offhand":"aaaaaaaa-1111-4000-8000-000000000002",
			"Helmet":"aaaaaaaa-1111-4000-8000-000000000003",
			"Body Armour":"aaaaaaaa-1111-4000-8000-000000000004",
			"Gloves":"aaaaaaaa-1111-4000-8000-000000000005",
			"Boots":"aaaaaaaa-1111-4000-8000-000000000006",
			"Amulet":"aaaaaaaa-1111-4000-8000-000000000007",
			"Ring 1":"aaaaaaaa-1111-4000-8000-000000000008",
			"Ring 2":"aaaaaaaa-1111-4000-8000-000000000009",
			"Belt":"aaaaaaaa-1111-4000-8000-00000000000a"
		},
		"itemSets":[{
			"title":"Default",
			"equipped":{
				"Weapon 1":"aaaaaaaa-1111-4000-8000-000000000001",
				"Offhand":"aaaaaaaa-1111-4000-8000-000000000002",
				"Helmet":"aaaaaaaa-1111-4000-8000-000000000003",
				"Body Armour":"aaaaaaaa-1111-4000-8000-000000000004",
				"Gloves":"aaaaaaaa-1111-4000-8000-000000000005",
				"Boots":"aaaaaaaa-1111-4000-8000-000000000006",
				"Amulet":"aaaaaaaa-1111-4000-8000-000000000007",
				"Ring 1":"aaaaaaaa-1111-4000-8000-000000000008",
				"Ring 2":"aaaaaaaa-1111-4000-8000-000000000009",
				"Belt":"aaaaaaaa-1111-4000-8000-00000000000a"
			}
		}]
	}`)
	got, ok := ParseWindowStore(raw)
	if !ok {
		t.Fatal("uuid store export must parse")
	}
	assertTenChineseItems(t, got.Items)
	xml := RenderXML(got)
	if lost := xmlReadBackLost(got, xml); len(lost) > 0 {
		t.Fatalf("UUID window store items must round-trip, dropped %v\n%s", lost, xml)
	}
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(got)
	out, err := sess.Call(ToolEditMeta, map[string]any{"name": "再命名"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("rename on UUID store snap must not refuse items drop: %v", out)
	}
	out, err = sess.Call(ToolResetPassives, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("reset_passives on UUID store snap must not refuse items drop: %v", out)
	}
	assertTenChineseItems(t, sess.live().Items)
}

func TestEditPassivesConnectsHundredAndAscendancy(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load described: %v", err)
	}
	connected := walkNormalPassives(54447, 100)
	asc := ascendancyNodeIDs("Stormweaver", true)
	if len(connected) < 80 || len(asc) < 8 {
		t.Fatalf("tree walk too small: passives=%d ascendancy=%d", len(connected), len(asc))
	}
	full := append(append([]int(nil), connected...), asc[:8]...)
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Sorceress",
		"ascendancy": "Stormweaver",
		"skill":      "ArcPlayer",
		"level":      99,
		"equipment":  tenChineseGear(),
		"nodes":      intsAsAny(liveHandfulNodes()),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("new_build: %v", out)
	}
	out, err = sess.Call(ToolEditPassives, map[string]any{"nodes": intsAsAny(full)})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("edit_passives: %v", out)
	}
	if !asBool(out["changed"]) {
		t.Fatal("edit_passives must report changed=true when connecting from a handful of nodes")
	}
	live := sess.live()
	have := displayedPassiveCount(live)
	budget := displayedPassiveBudget(99)
	if have*4 < budget*3 {
		t.Fatalf("已配置天賦 %d/%d too small, nodes=%d", have, budget, allocatedTreeCount(live))
	}
	if displayedAscendancyCount(live) < 6 {
		t.Fatalf("昇華 %d/8", displayedAscendancyCount(live))
	}
	assertTenChineseItems(t, live.Items)
	if lost := xmlReadBackLost(live, RenderXML(live)); len(lost) > 0 {
		t.Fatalf("tree+items must persist through XML, dropped %v", lost)
	}
}

func TestEditPassivesUnknownNodesFromStartErrors(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	sess.setSnap(Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Nodes:      append([]int(nil), classStart("Sorceress")...),
		Skills:     []SkillGroup{{Gems: []Gem{{SkillID: "ArcPlayer", NameSpec: "Arc", Level: 20}}}},
	})
	out, err := sess.Call(ToolEditPassives, map[string]any{"nodes": []any{999001, 999002, 999003}})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("unknown disconnected nodes must fail, got %v", out)
	}
	if asString(out["reason"]) != "unknownNodeIds" {
		t.Fatalf("reason=%q want unknownNodeIds, got %#v", asString(out["reason"]), out)
	}
	if !hasInt(asInts(out["unknownNodeIds"]), 999001) {
		t.Fatalf("unknownNodeIds must list 999001, got %#v", out["unknownNodeIds"])
	}
	if !treeIsOnlyClassStart(sess.live()) {
		t.Fatal("failed edit_passives must leave the class start tree")
	}
}

func TestNewBuildTenItemsThenPassivesApplyThroughChat(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load described: %v", err)
	}
	connected := walkNormalPassives(54447, 100)
	asc := ascendancyNodeIDs("Stormweaver", true)
	full := append(append([]int(nil), connected...), asc[:8]...)
	judgment := "我認為女術者風暴編織者電弧清圖最快。抗性與能量護盾已一起拉高。天賦已依視窗已配置天賦點完昇華。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") || strings.Contains(blob, "不要再呼叫工具") {
			return ai.TurnResult{Content: judgment}, nil
		}
		if alreadyCalled(messages, ToolNewBuild) && len(tools) > 0 && !alreadyCalled(messages, ToolEditPassives) {
			return callTool(ToolEditPassives, map[string]any{"nodes": intsAsAny(full)}), nil
		}
		if alreadyCalled(messages, ToolEditPassives) {
			return ai.TurnResult{Content: judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "ArcPlayer",
				"supports":   []any{"SupportControlledDestructionPlayer"},
				"nodes":      intsAsAny(liveHandfulNodes()),
				"equipment":  tenChineseGear(),
				"level":      99,
			}), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	res := h.StartChat("帮我做一个从1级到99级依靠传奇装备支撑和主动技能配合的大范围构建，职业你来决定", "")
	if !res.Done {
		t.Fatalf("10-item new BD must apply; reply=%q tools=%v", res.Reply, res.Tools)
	}
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolNewBuild) || !strings.Contains(joined, ToolEditPassives) {
		t.Fatalf("turn 1 must finish passives in-loop, tools=%v", res.Tools)
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	snap := ParseSnapshot(pending[0].XML)
	assertTenChineseItems(t, snap.Items)
	if lost := xmlReadBackLost(snap, pending[0].XML); len(lost) > 0 {
		t.Fatalf("applied XML dropped %v", lost)
	}
	have := displayedPassiveCount(snap)
	if have*4 < displayedPassiveBudget(99)*3 {
		t.Fatalf("turn 1 must finish the tree, 已配置天賦 %d/%d", have, displayedPassiveBudget(99))
	}
	if displayedAscendancyCount(snap) < 6 {
		t.Fatalf("turn 1 must finish ascendancy, 昇華 %d/8", displayedAscendancyCount(snap))
	}

	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") || strings.Contains(blob, "不要再呼叫工具") {
			return ai.TurnResult{Content: "這套已經點完，裝備也還在。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolEditMeta) {
			return callTool(ToolEditMeta, map[string]any{"name": "收尾"}), nil
		}
		return ai.TurnResult{Content: "這套已經點完，裝備也還在。"}, nil
	}})
	res2 := h.StartChat("你来帮我搞定全部吧", "")
	if !res2.Done {
		t.Fatalf("turn 2 must not deadlock on items XML; reply=%q tools=%v", res2.Reply, res2.Tools)
	}
	joined2 := strings.Join(res2.Tools, ",")
	if !strings.Contains(joined2, ToolEditMeta) {
		t.Fatalf("turn 2 rename must succeed, tools=%v reply=%q", res2.Tools, res2.Reply)
	}
	pending = h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("turn 2 pending missing")
	}
	snap2 := ParseSnapshot(pending[len(pending)-1].XML)
	assertTenChineseItems(t, snap2.Items)
}

func TestInspectOnlyDoesNotStopTreeAllocation(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	connected := walkNormalPassives(54447, 100)
	asc := ascendancyNodeIDs("Stormweaver", true)
	full := append(append([]int(nil), connected...), asc[:8]...)
	judgment := "我認為女術者風暴編織者電弧清圖最快。天賦已依視窗已配置天賦點完昇華。"
	calcN := 0
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") {
			return ai.TurnResult{Content: judgment}, nil
		}
		if strings.Contains(blob, "不要再呼叫工具") && !alreadyCalled(messages, ToolEditPassives) {
			t.Fatal("inspect-only calc must not force the last-round speak nudge before the tree is finished")
		}
		if alreadyCalled(messages, ToolNewBuild) && !alreadyCalled(messages, ToolEditPassives) {
			if calcN < 20 && len(tools) > 0 {
				calcN++
				return callTool(ToolCalc, nil), nil
			}
			if len(tools) > 0 {
				return callTool(ToolEditPassives, map[string]any{"nodes": intsAsAny(full)}), nil
			}
			t.Fatal("tools must stay available after inspect-only calc while the tree is short")
		}
		if alreadyCalled(messages, ToolEditPassives) {
			return ai.TurnResult{Content: judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "ArcPlayer",
				"supports":   []any{"SupportControlledDestructionPlayer"},
				"nodes":      intsAsAny(liveHandfulNodes()),
				"equipment":  tenChineseGear(),
				"level":      99,
			}), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolEditPassives) {
		t.Fatalf("must allocate after inspect-only calc, tools=%v calcN=%d", res.Tools, calcN)
	}
	if calcN != 20 {
		t.Fatalf("calcN=%d, want 20 inspects before passives", calcN)
	}
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q", res.Reply)
	}
}

func TestTurn2EditPassivesAndRenameKeepsAscendancy(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	connected := walkNormalPassives(54447, 123)
	asc := ascendancyNodeIDs("Stormweaver", true)
	if len(connected) < 100 || len(asc) < 8 {
		t.Fatalf("tree walk too small: passives=%d ascendancy=%d", len(connected), len(asc))
	}
	full := append(append([]int(nil), connected...), asc[:8]...)
	defensive := walkNormalPassives(54447, 90)
	turn1Judgment := "我認為女術者風暴編織者電弧清圖最快。已配置天賦 123/123。昇華 8/8。"
	turn2Judgment := "抗性與防禦已再核對。已把這套 BD 改名為「機制清圖99」。已配置天賦 123/123。昇華 8/8。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") || strings.Contains(blob, "不要再呼叫工具") {
			return ai.TurnResult{Content: turn1Judgment}, nil
		}
		if alreadyCalled(messages, ToolNewBuild) && len(tools) > 0 && !alreadyCalled(messages, ToolEditPassives) {
			return callTool(ToolEditPassives, map[string]any{"nodes": intsAsAny(full)}), nil
		}
		if alreadyCalled(messages, ToolEditPassives) {
			return ai.TurnResult{Content: turn1Judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "ArcPlayer",
				"supports":   []any{"SupportControlledDestructionPlayer"},
				"nodes":      intsAsAny(liveHandfulNodes()),
				"equipment":  tenChineseGear(),
				"level":      99,
			}), nil
		}
		return ai.TurnResult{Content: turn1Judgment}, nil
	}})
	res := h.StartChat("帮我做一个从1级到99级依靠传奇装备支撑和主动技能配合的大范围构建，职业你来决定", "")
	if !res.Done {
		t.Fatalf("turn 1 must apply; reply=%q tools=%v", res.Reply, res.Tools)
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("turn 1 pending missing")
	}
	snap := ParseSnapshot(pending[0].XML)
	if displayedPassiveCount(snap) != 123 {
		t.Fatalf("turn 1 已配置天賦 = %d/123", displayedPassiveCount(snap))
	}
	if displayedAscendancyCount(snap) != 8 {
		t.Fatalf("turn 1 昇華 = %d/8", displayedAscendancyCount(snap))
	}

	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") || strings.Contains(blob, "不要再呼叫工具") {
			return ai.TurnResult{Content: turn2Judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolEditPassives) {
			return callTool(ToolEditPassives, map[string]any{"nodes": intsAsAny(defensive)}), nil
		}
		if alreadyCalled(messages, ToolEditPassives) && !alreadyCalled(messages, ToolEditMeta) && len(tools) > 0 {
			return callTool(ToolEditMeta, map[string]any{"name": "機制清圖99"}), nil
		}
		return ai.TurnResult{Content: turn2Judgment}, nil
	}})
	res2 := h.StartChat("帮我把抗性和防御面再核对强化一下，然后把这套BD改名为「机制清图99」", "")
	if !res2.Done {
		t.Fatalf("turn 2 must apply; reply=%q tools=%v", res2.Reply, res2.Tools)
	}
	joined2 := strings.Join(res2.Tools, ",")
	if !strings.Contains(joined2, ToolEditPassives) || !strings.Contains(joined2, ToolEditMeta) {
		t.Fatalf("turn 2 must edit passives then rename, tools=%v", res2.Tools)
	}
	pending = h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("turn 2 pending missing")
	}
	snap2 := ParseSnapshot(pending[len(pending)-1].XML)
	if snap2.Name != "機制清圖99" {
		t.Fatalf("rename = %q, want 機制清圖99", snap2.Name)
	}
	if displayedAscendancyCount(snap2) != 8 {
		t.Fatalf("turn 2 must keep 昇華 8/8, got %d/8", displayedAscendancyCount(snap2))
	}
	if n, ok := claimedAscendancyPoints(res2.Reply); ok && n != 8 {
		t.Fatalf("reply claimed 昇華 %d/8, window is 8/8: %s", n, res2.Reply)
	}
	if strings.Contains(res2.Reply, "昇華 4/8") || strings.Contains(res2.Reply, "昇華4/8") {
		t.Fatalf("reply must not report dropped ascendancy: %s", res2.Reply)
	}
}

func TestModelSystemPromptCoversOffenseDefenseAndFinishTree(t *testing.T) {
	for _, want := range []string{
		"webpob_calc",
		"火／冰／電抗",
		"混沌抗",
		"有效生命池",
		"玻璃大炮",
		"下一步我會把天賦點滿",
		"tags／skillTypes",
		"compatibleSupports",
		"四抗拉滿",
		"填滿所有核心欄位",
		"佣兵／傭兵就是 Mercenary",
		"不要發明假底材",
		"resolvedBases",
		"dpsZero",
		"webpob_study_builds",
		"webpob_research",
		"不要憑記憶猜",
		"不要複製天梯成品",
		"0.13",
		"第一階段",
		"第二階段",
		"5–6 詞綴",
		"3 前綴+3 後綴",
	} {
		if !strings.Contains(modelSystemPrompt, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
	if strings.Contains(modelSystemPrompt, lastRoundSpeakNudge) {
		t.Fatal("last-round speak nudge must stay out of the system prompt")
	}
}
