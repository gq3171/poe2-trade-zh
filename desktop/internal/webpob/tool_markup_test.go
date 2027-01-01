package webpob

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"poe2-price-checker/internal/ai"
)

func TestStripHasLevelingRouteFlag(t *testing.T) {
	raw := "這套主技能是爆炸擲彈。hasLevelingRoute=false，1–99 路線我稍後再寫。"
	got := stripInternalFlags(raw)
	if strings.Contains(got, "hasLevelingRoute") {
		t.Fatalf("must strip hasLevelingRoute, got %q", got)
	}
	if !strings.Contains(got, "爆炸擲彈") || !strings.Contains(got, "1–99 路線我稍後再寫") {
		t.Fatalf("must keep the model's own sentence, got %q", got)
	}
}

func TestLeakedColloquialPromptPhraseNeverReachesPlayers(t *testing.T) {
	raw := "攻速和暴擊分開算。" + leakedColloquialPromptPhrase + "生命也夠。"
	got := stripInternalFlags(raw)
	if strings.Contains(got, leakedColloquialPromptPhrase) {
		t.Fatalf("stripInternalFlags must drop leaked phrase, got %q", got)
	}
	if !strings.Contains(got, "攻速和暴擊分開算") || !strings.Contains(got, "生命也夠") {
		t.Fatalf("must keep surrounding speech, got %q", got)
	}
	spoken, _ := cleanSpeak(raw)
	if strings.Contains(spoken, leakedColloquialPromptPhrase) {
		t.Fatalf("cleanSpeak must drop leaked phrase, got %q", spoken)
	}
	err := filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		b, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if !strings.Contains(string(b), leakedColloquialPromptPhrase) {
			return nil
		}
		if filepath.Base(path) != "tool_markup.go" {
			t.Errorf("%s must not embed leaked colloquial phrase", path)
			return nil
		}
		for i, line := range strings.Split(string(b), "\n") {
			if !strings.Contains(line, leakedColloquialPromptPhrase) {
				continue
			}
			if strings.Contains(line, "leakedColloquialPromptPhrase") || strings.Contains(line, "ReplaceAll") {
				continue
			}
			t.Errorf("%s:%d still embeds leaked phrase outside the strip helper", path, i+1)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestStripInternalNoteFlagsDropsCamelCaseDiagnostics(t *testing.T) {
	raw := "目前 DPS 偏低。endgameOutputLow=true，endgameDefenseThin 防禦偏薄。"
	got := stripInternalNoteFlags(raw)
	for _, flag := range []string{"endgameOutputLow", "endgameDefenseThin"} {
		if strings.Contains(got, flag) {
			t.Fatalf("notes must drop %s, got %q", flag, got)
		}
	}
	if !strings.Contains(got, "目前 DPS 偏低") || !strings.Contains(got, "防禦偏薄") {
		t.Fatalf("must keep Traditional Chinese, got %q", got)
	}
}

func TestStripInvokeMarkup(t *testing.T) {
	raw := "30／55／80 三個過渡階段還沒重建抽查，這是我接下來要補的。\n<invoke name=\"webpob_set_route\">\n{\"stages\":[{\"level\":12}]}\n</invoke>"
	if !containsToolMarkup(raw) {
		t.Fatal("raw <invoke name=\"webpob_set_route\"> must be detected as tool markup")
	}
	got, marked := cleanSpeak(raw)
	if !marked {
		t.Fatal("cleanSpeak must report that invoke markup was present")
	}
	if strings.Contains(got, "<invoke") || strings.Contains(got, "webpob_set_route") {
		t.Fatalf("must strip invoke markup, got %q", got)
	}
	if !strings.Contains(got, "這是我接下來要補的") {
		t.Fatalf("must keep the model's own sentence, got %q", got)
	}
}

func TestStripStrayClosingInvoke(t *testing.T) {
	raw := "這套還沒完成，主技能是爆炸擲彈。\n</invoke>"
	if !containsToolMarkup(raw) {
		t.Fatal("stray </invoke> must be detected as tool markup")
	}
	got, marked := cleanSpeak(raw)
	if !marked {
		t.Fatal("cleanSpeak must report stray </invoke>")
	}
	if strings.Contains(got, "</invoke>") || strings.Contains(got, "<invoke") {
		t.Fatalf("must strip stray </invoke>, got %q", got)
	}
	if !strings.Contains(got, "這套還沒完成") || !strings.Contains(got, "爆炸擲彈") {
		t.Fatalf("must keep the model's own sentence, got %q", got)
	}

	blocks := "這套還沒完成，主技能是爆炸擲彈，請繼續改裝備。\n<invoke name=\"webpob_read_description\">{\"query\":\"Stun IV\"}</invoke>\n<invoke name=\"webpob_read_description\">{\"query\":\"Stun V\"}</invoke>\n<invoke name=\"webpob_new_build\">{\"class\":\"Mercenary\"}</invoke>\n<invoke name=\"webpob_edit_support\">{\"support\":\"Stun III\"}</invoke>\n<invoke name=\"webpob_apply\">{}</invoke>\n</invoke>"
	out, marked := cleanSpeak(blocks)
	if !marked {
		t.Fatal("paired invokes plus stray close must be marked")
	}
	if strings.Contains(out, "<invoke") || strings.Contains(out, "</invoke>") {
		t.Fatalf("must strip paired and stray invoke tags, got %q", out)
	}
	if !strings.Contains(out, "這套還沒完成") || !strings.Contains(out, "爆炸擲彈") {
		t.Fatalf("must keep player text, got %q", out)
	}
}

func TestStripDSMLAndWebPoBMarkup(t *testing.T) {
	raw := "<｜DSML｜function_calls begin｜>\nDSML invoke webpob_apply {\"xml\":\"<Build/>\"}\n<tool_call>webpob_apply</tool_call>\nwebpob_calc {}"
	if !containsToolMarkup(raw) {
		t.Fatal("raw DeepSeek DSML / webpob_apply must be detected as tool markup")
	}
	got, marked := cleanSpeak(raw)
	if !marked {
		t.Fatal("cleanSpeak must report that markup was present")
	}
	if got != "" {
		t.Fatalf("stripping DSML-only content must leave empty player text, got %q", got)
	}
	for _, bad := range []string{"DSML", "webpob_apply", "webpob_calc", "<tool_call>", "<｜"} {
		if strings.Contains(got, bad) {
			t.Fatalf("stripped text still contains %q: %q", bad, got)
		}
	}

	mixed := "這套傭兵女巫獵人已經配好攻城十字弓了。\nDSML invoke webpob_apply {\"slot\":\"Weapon 1\"}\n<tool_call>webpob_edit_equipment</tool_call>"
	out, marked := cleanSpeak(mixed)
	if !marked {
		t.Fatal("mixed DSML must be marked")
	}
	if !strings.Contains(out, "這套傭兵女巫獵人已經配好攻城十字弓了") {
		t.Fatalf("must keep the human sentence, got %q", out)
	}
	for _, bad := range []string{"DSML", "webpob_apply", "webpob_edit_equipment", "<tool_call>"} {
		if strings.Contains(out, bad) {
			t.Fatalf("mixed strip left %q in %q", bad, out)
		}
	}
}

func TestPlayWithModelStripsDSMLAndRunsFinalSummary(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	const dsml = "<｜DSML｜function_calls begin｜>\nDSML invoke webpob_apply {\"xml\":\"<PathOfBuilding/>\"}\n</tool_call>"
	const summary = "傭兵女巫獵人這套攻城十字弓爆彈投擲已寫入視窗。目前 DPS 3902，生命 1891，有效生命 4290，火焰／冰冷／閃電抗性 75%。"
	h := NewHub()
	h.UseHonestWindow()
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available:    true,
		DPS:          3902,
		Life:         1891,
		EffectiveHP:  4290,
		FireRes:      75,
		ColdRes:      75,
		LightningRes: 75,
		ChaosRes:     50,
		Armour:       1195,
		Evasion:      346,
	})
	start := classStart("Mercenary")[0]
	connected := walkNormalPassives(start, 100)
	asc := ascendancyNodeIDs("Witchhunter", true)
	if len(asc) > 8 {
		asc = asc[:8]
	}
	full := append(append([]int(nil), connected...), asc...)
	var summaryCalls int
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			summaryCalls++
			return ai.TurnResult{Content: summary}, nil
		}
		if alreadyCalled(messages, ToolNewBuild) {
			return ai.TurnResult{Content: dsml}, nil
		}
		return callTool(ToolNewBuild, map[string]any{
			"class":      "Mercenary",
			"ascendancy": "Witchhunter",
			"skill":      "ExplosiveGrenadePlayer",
			"level":      99,
			"nodes":      intsAsAny(full),
			"equipment": []any{
				map[string]any{"slot": "Weapon 1", "rarity": "Rare", "name": "圍城之弩", "base": "Siege Crossbow"},
				map[string]any{"slot": "Helmet", "rarity": "Rare", "name": "鬥士之冠", "base": "Gladiatorial Helm"},
				map[string]any{"slot": "Body Armour", "rarity": "Rare", "name": "瓦爾胸甲", "base": "Vaal Cuirass"},
				map[string]any{"slot": "Gloves", "rarity": "Rare", "name": "黑鋼護手", "base": "Blacksteel Gauntlets"},
				map[string]any{"slot": "Boots", "rarity": "Rare", "name": "瓦爾脛甲", "base": "Vaal Greaves"},
				map[string]any{"slot": "Belt", "rarity": "Rare", "name": "華美腰帶", "base": "Ornate Belt"},
				map[string]any{"slot": "Amulet", "rarity": "Rare", "name": "星辰護符", "base": "Stellar Amulet"},
				map[string]any{"slot": "Ring 1", "rarity": "Rare", "name": "藍玉戒指", "base": "Sapphire Ring"},
				map[string]any{"slot": "Ring 2", "rarity": "Rare", "name": "紅玉戒指", "base": "Ruby Ring"},
			},
		}), nil
	}})
	res := h.StartChat("幫我做一套佣兵女巫獵人爆彈投擲，等級99", "")
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if summaryCalls == 0 {
		t.Fatalf("markup-only wrap-up must retry a tools-off summary turn, summaryCalls=%d", summaryCalls)
	}
	if res.Reply != summary {
		t.Fatalf("markup-only wrap-up must keep the model's own summary, got %q", res.Reply)
	}
	if containsToolMarkup(res.Reply) {
		t.Fatalf("chat must not leak DSML / tool-call markup: %s", res.Reply)
	}
	for _, bad := range []string{"DSML", "webpob_apply", "<tool_call>", "<｜", "webpob_"} {
		if strings.Contains(res.Reply, bad) {
			t.Fatalf("chat leaked %q: %s", bad, res.Reply)
		}
	}
	if strings.Contains(res.Reply, speakWithoutCanned) {
		t.Fatalf("empty DSML speech must not become the canned fallback: %s", res.Reply)
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("banner command missing")
	}
	detail := pending[0].DetailTW
	if containsToolMarkup(detail) {
		t.Fatalf("banner must not leak DSML: %s", detail)
	}
	for _, bad := range []string{"DSML", "webpob_apply", "<tool_call>", "<｜"} {
		if strings.Contains(detail, bad) {
			t.Fatalf("banner leaked %q: %s", bad, detail)
		}
	}
	if strings.Contains(detail, "\n") {
		t.Fatalf("banner detail must stay one line, got %q", detail)
	}
	if res.Reply != "" && len([]rune(res.Reply)) >= 20 && strings.Contains(detail, res.Reply) {
		t.Fatalf("banner must not paste the whole player reply\nchat=%s\nbanner=%s", res.Reply, detail)
	}
}

func TestCrossbowWeapon1DoesNotDuplicateWeapon2(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolNewBuild, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "ExplosiveGrenadePlayer",
		"level":      99,
		"equipment": []any{
			map[string]any{"slot": "Weapon 1", "rarity": "Rare", "name": "圍城之弩", "base": "Siege Crossbow", "lines": []any{"增加 15% 攻擊速度"}},
			map[string]any{"slot": "Weapon 2", "rarity": "Rare", "name": "圍城之弩", "base": "Siege Crossbow", "lines": []any{"增加 15% 攻擊速度"}},
			map[string]any{"slot": "Helmet", "rarity": "Rare", "name": "鬥士之冠", "base": "Gladiatorial Helm"},
			map[string]any{"slot": "Body Armour", "rarity": "Rare", "name": "瓦爾胸甲", "base": "Vaal Cuirass"},
			map[string]any{"slot": "Gloves", "rarity": "Rare", "name": "黑鋼護手", "base": "Blacksteel Gauntlets"},
			map[string]any{"slot": "Boots", "rarity": "Rare", "name": "瓦爾脛甲", "base": "Vaal Greaves"},
			map[string]any{"slot": "Belt", "rarity": "Rare", "name": "華美腰帶", "base": "Ornate Belt"},
			map[string]any{"slot": "Amulet", "rarity": "Rare", "name": "星辰護符", "base": "Stellar Amulet"},
			map[string]any{"slot": "Ring 1", "rarity": "Rare", "name": "藍玉戒指", "base": "Sapphire Ring"},
			map[string]any{"slot": "Ring 2", "rarity": "Rare", "name": "紅玉戒指", "base": "Ruby Ring"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("new_build: %v", out)
	}
	live := sess.live()
	var w1, w2 Item
	for _, it := range live.Items {
		switch normalizeEquipmentSlot(it.Slot) {
		case "Weapon 1":
			w1 = it
		case "Weapon 2":
			w2 = it
		}
	}
	if itemDeclaredBase(w1.Lines) != "Siege Crossbow" && !strings.Contains(strings.Join(w1.Lines, "\n"), "Siege Crossbow") {
		t.Fatalf("Weapon 1 must stay Siege Crossbow, lines=%q", w1.Lines)
	}
	if itemSlotFilled(w2) {
		t.Fatalf("Weapon 2 must not keep a duplicate two-handed crossbow: %+v", w2)
	}
	if twoHandedDuplicated(live) {
		t.Fatal("sanitized crossbow build must not flag twoHandedDuplicated")
	}
	empty := jsonStrings(out["emptySlots"])
	if containsStr(empty, "Weapon 2") {
		t.Fatalf("Weapon 1 Crossbow must not list Weapon 2 in emptySlots: %v", empty)
	}
	read, err := sess.Call(ToolReadBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	if containsStr(jsonStrings(read["emptySlots"]), "Weapon 2") {
		t.Fatalf("read_build emptySlots must omit Weapon 2 for a crossbow: %v", read["emptySlots"])
	}

	if _, err := sess.Call(ToolNewBuild, map[string]any{
		"class": "Ranger",
		"skill": "SparkPlayer",
		"equipment": []any{
			map[string]any{"slot": "Weapon 1", "rarity": "Rare", "name": "遊俠之弓", "base": "Artillery Bow"},
			map[string]any{"slot": "Weapon 2", "rarity": "Rare", "name": "鈍頭箭袋", "base": "Blunt Quiver"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	var bowOff Item
	for _, it := range sess.live().Items {
		if normalizeEquipmentSlot(it.Slot) == "Weapon 2" {
			bowOff = it
		}
	}
	if !itemSlotFilled(bowOff) || itemDeclaredBase(bowOff.Lines) != "Blunt Quiver" {
		t.Fatalf("Bow must keep a Quiver in Weapon 2, got %+v", bowOff)
	}

	staffOut, err := sess.Call(ToolNewBuild, map[string]any{
		"class": "Sorceress",
		"skill": "SparkPlayer",
		"equipment": []any{
			map[string]any{"slot": "Weapon 1", "rarity": "Rare", "name": "灰燼法杖", "base": "Ashen Staff"},
			map[string]any{"slot": "Weapon 2", "rarity": "Rare", "name": "灰燼法杖", "base": "Ashen Staff"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var staffOff Item
	for _, it := range sess.live().Items {
		if normalizeEquipmentSlot(it.Slot) == "Weapon 2" {
			staffOff = it
		}
	}
	if itemSlotFilled(staffOff) {
		t.Fatalf("Staff must not duplicate into Weapon 2: %+v", staffOff)
	}
	if containsStr(jsonStrings(staffOut["emptySlots"]), "Weapon 2") {
		t.Fatalf("Staff must not list Weapon 2 in emptySlots: %v", staffOut["emptySlots"])
	}
}

func TestCleanSpeakStripsEnglishReasoning(t *testing.T) {
	raw := "<think>plan the tree</think>\nThe user wants a mercenary build. I should flip attribute nodes.\n這套傭兵女巫獵人主手是攻城十字弓，但敏捷只有 44。"
	got, _ := cleanSpeak(raw)
	if strings.Contains(got, "<think>") || strings.Contains(got, "The user wants") || strings.Contains(got, "attribute nodes") {
		t.Fatalf("player reply must not keep internal English reasoning, got %q", got)
	}
	if !strings.Contains(got, "攻城十字弓") || !strings.Contains(got, "敏捷只有 44") {
		t.Fatalf("must keep the Traditional Chinese judgment, got %q", got)
	}
}

func TestApplyBannerDetailIsOneLineUnmetDex(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Mercenary",
		Ascendancy: "Witchhunter",
		Level:      99,
		Items: []Item{{
			Slot:  "Weapon 1",
			Lines: []string{"Rarity: RARE", "Crafted Item", "Siege Crossbow"},
		}},
	}
	calc := LiveCalc{Available: true, DPS: 1927, Str: 44, Dex: 44, Int: 20}
	got := applyBannerDetail("配裝尚未完成", Goal{ClassTW: "傭兵", AscendTW: "女巫獵人", SkillTW: "爆炸擲彈"}, snap, calc)
	if strings.Contains(got, "\n") {
		t.Fatalf("banner must stay one line, got %q", got)
	}
	if !strings.Contains(got, "敏捷不足") || !strings.Contains(got, "44") {
		t.Fatalf("window banner must warn unmet dex, got %q", got)
	}
	if strings.Contains(got, "。。") {
		t.Fatalf("banner must not double ideographic periods, got %q", got)
	}
	reply := "The user wants more dexterity. 這套還沒完成，攻城十字弓需要 89 敏捷。"
	if strings.Contains(got, reply) {
		t.Fatalf("banner must not paste the player reply, got %q", got)
	}
}

func TestStripInternalFlagsTidiesLeftoverParens(t *testing.T) {
	raw := "Lv.30 抽查完成（stageFitsLevel=true，四階段 12/30/60/99 都量過）。回終局還原。"
	got := stripInternalFlags(raw)
	if strings.Contains(got, "stageFitsLevel") {
		t.Fatalf("must strip stageFitsLevel, got %q", got)
	}
	if strings.Contains(got, "（，") || strings.Contains(got, "（）") {
		t.Fatalf("must tidy leftover punctuation after stripping flags, got %q", got)
	}
	if !strings.Contains(got, "四階段") {
		t.Fatalf("must keep the rest of the sentence, got %q", got)
	}
	notes := stripInternalNoteFlags("有效生命 eHP 9964。hasLevelingRoute=true")
	if strings.Contains(notes, "eHP") || strings.Contains(notes, "hasLevelingRoute") {
		t.Fatalf("notes must use 有效生命 not eHP, got %q", notes)
	}
	if !strings.Contains(notes, "有效生命") {
		t.Fatalf("must keep 有效生命, got %q", notes)
	}
}
