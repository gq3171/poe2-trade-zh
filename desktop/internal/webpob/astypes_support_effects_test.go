package webpob

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFragmentationRoundsRejectsFreezeConsumingSupports(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	skill := LookupGem("FragmentationRoundsAmmoPlayer")
	if skill == nil {
		skill = LookupGem("Fragmentation Rounds")
	}
	if skill == nil {
		t.Fatal("missing 分裂彈藥")
	}
	if !gemHasType(skill, "SkillConsumesFreeze") {
		t.Fatalf("分裂彈藥 should carry SkillConsumesFreeze from astypes, stypes=%v", skill.Stypes)
	}
	for _, name := range []string{"Biting Frost II", "刺骨冰霜II", "Morrigan's Insight", "莫里根的洞察"} {
		sup := LookupGem(name)
		if sup == nil {
			t.Fatalf("missing support %s", name)
		}
		if !supportExcluded(sup, skill) {
			t.Errorf("%s should be excluded from 分裂彈藥", name)
		}
		if !supportClearlyIncompatible(sup, skill) {
			t.Errorf("%s should be clearly incompatible with 分裂彈藥", name)
		}
	}
	snap := Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{{
			Gems: []Gem{
				{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20},
				{NameSpec: "Biting Frost II", SkillID: "poe2_bitingfrostsupporttwo", Level: 20},
				{NameSpec: "Morrigan's Insight", SkillID: "SkillGemMorrigansInsightSupport", Level: 20},
			},
		}},
	}
	warns := skillWarnings(snap)
	got := map[string]bool{}
	for _, w := range warns {
		if asString(w["reason"]) == "excludedTypes" {
			got[asString(w["supportTw"])] = true
		}
	}
	if !got["刺骨冰霜II"] || !got["莫里根的洞察"] {
		t.Fatalf("equipped incompatible supports not warned: %#v", warns)
	}
}

func TestSupportSummaryKeepsRestrictionSentences(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Biting Frost II", "Morrigan's Insight"} {
		sup := LookupGem(name)
		if sup == nil {
			t.Fatalf("missing %s", name)
		}
		sum := supportEffectSummary(sup)
		if !strings.Contains(sum, "無法輔助") && !strings.Contains(strings.ToLower(sum), "cannot support") {
			t.Errorf("%s summary dropped restriction: %q", name, sum)
		}
	}
	fork := LookupGem("Freezefork")
	if fork == nil {
		fork = LookupGem("冰凍之叉")
	}
	if fork != nil {
		sum := supportEffectSummary(fork)
		if !strings.Contains(sum, "無法造成") && !strings.Contains(sum, "不會累積") && !strings.Contains(sum, "Cannot inflict") && !strings.Contains(strings.ToLower(sum), "cannot") {
			// 冰凍之叉 may state the restriction in stat lines rather than description.
			if strings.Contains(fork.DescZhTw, "無法") || strings.Contains(strings.ToLower(fork.Desc), "cannot") {
				t.Errorf("restriction dropped from %s: %q desc=%q", displayNameTW(fork), sum, fork.DescZhTw)
			}
		}
	}
}

func TestAttachEquippedSupportEffectsIncludesPairedGroups(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	snap := Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{Gems: []Gem{
				{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20},
				{NameSpec: "Cold Penetration", SkillID: "SupportColdPenetrationPlayer", Level: 20},
			}},
			{Gems: []Gem{
				{NameSpec: "Permafrost Bolts", SkillID: "PermafrostBoltsAmmoPlayer", Level: 20},
				{NameSpec: "Freeze", SkillID: "SupportFreezePlayer", Level: 20},
			}},
		},
	}
	out := map[string]any{}
	attachEquippedSupportEffects(out, snap)
	rows, _ := out["equippedSupportEffects"].([]map[string]any)
	if len(rows) != 2 {
		t.Fatalf("want 2 equipped supports, got %#v", out["equippedSupportEffects"])
	}
	bySupport := map[string]string{}
	for _, row := range rows {
		bySupport[asString(row["zhTw"])] = asString(row["supports"]) + "|" + asString(row["summary"])
	}
	if _, ok := bySupport["冰冷穿透"]; !ok {
		t.Fatalf("missing 冰冷穿透: %#v", rows)
	}
	if !strings.HasPrefix(bySupport["冰冷穿透"], "分裂彈藥|") {
		t.Errorf("冰冷穿透 parent = %q", bySupport["冰冷穿透"])
	}
	foundPaired := false
	for name, val := range bySupport {
		if name != "冰冷穿透" && strings.HasPrefix(val, "永凍弩箭|") && strings.Contains(val, "|") && len(val) > len("永凍弩箭|") {
			foundPaired = true
		}
	}
	if !foundPaired {
		t.Errorf("paired-skill support missing: %#v", rows)
	}
}

func TestLowLevelCatchesHeraldAndLineageSupport(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	herald := LookupGem("HeraldOfChayulaPlayer")
	if herald == nil {
		herald = LookupGem("夏烏拉之捷")
	}
	if herald == nil {
		t.Fatal("missing 夏烏拉之捷")
	}
	if gemCatalogRequiredLevel(herald) < 11 {
		t.Fatalf("夏烏拉之捷 required level = %d, reqLv=%v", gemCatalogRequiredLevel(herald), herald.ReqLv)
	}
	if !skillGemUnlockTooHigh(herald, 1) {
		t.Fatal("夏烏拉之捷 should be too high for Lv.1")
	}
	if skillGemUnlockTooHigh(herald, 11) {
		t.Fatal("夏烏拉之捷 should be legal at Lv.11")
	}
	lineage := LookupGem("SkillGemMorrigansInsightSupport")
	if lineage == nil {
		t.Fatal("missing 莫里根的洞察")
	}
	if !gemIsLineageSupport(lineage) {
		t.Fatalf("莫里根的洞察 should be lineage, tags=%v", lineage.Tags)
	}
	if !skillGemUnlockTooHigh(lineage, 1) {
		t.Fatal("lineage support should be too high at Lv.1")
	}
	if skillGemUnlockTooHigh(lineage, 65) {
		t.Fatal("lineage support should be legal at Lv.65")
	}
	snap := Snapshot{
		Level:          1,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{
			{Gems: []Gem{
				{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 1},
				{NameSpec: "Morrigan's Insight", SkillID: "SkillGemMorrigansInsightSupport", Level: 1},
			}},
			{Gems: []Gem{
				{NameSpec: "Herald of Chayula", SkillID: "HeraldOfChayulaPlayer", Level: 1},
			}},
		},
	}
	got := map[string]bool{}
	for _, row := range stageCannotUseSkills(snap) {
		got[asString(row["skillTw"])] = true
	}
	if !got["夏烏拉之捷"] {
		t.Errorf("Lv.1 cannotUseSkills missed 夏烏拉之捷: %#v", stageCannotUseSkills(snap))
	}
	if !got["莫里根的洞察"] {
		t.Errorf("Lv.1 cannotUseSkills missed lineage 莫里根的洞察: %#v", stageCannotUseSkills(snap))
	}
	probs := strings.Join(stageSetupProblems(snap), "\n")
	if !strings.Contains(probs, "夏烏拉之捷") {
		t.Errorf("stageSetupProblems missed 夏烏拉之捷: %s", probs)
	}
}

func TestUniquesUnexploredIsGeneric(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	snap := Snapshot{
		Level:          99,
		ClassName:      "Mercenary",
		MainSkillGroup: 1,
		Skills: []SkillGroup{{
			Gems: []Gem{{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20}},
		}},
		Items: []Item{{
			Slot:  "Weapon 1",
			Lines: []string{"Rarity: RARE", "鍛造十字弓", "Siege Crossbow"},
		}},
	}
	var detail string
	for _, w := range calcWarnings(snap, LiveCalc{Available: true, DPS: 1000, Life: 2000}) {
		if asString(w["reason"]) == "uniquesUnexplored" {
			detail = asString(w["detailTw"])
		}
	}
	if detail == "" {
		t.Fatal("expected uniquesUnexplored")
	}
	if !strings.Contains(detail, "還沒試過任何傳奇") {
		t.Fatalf("unexpected detail: %s", detail)
	}
	for _, name := range []string{"先祖鋼弩", "雙重視界", "臨終悲歌", "迷霧低語者", "冰霜之捷", "閃電之捷", "風魔舞者", "這套主手可查", "精魂可查"} {
		if strings.Contains(detail, name) {
			t.Errorf("uniquesUnexplored still names %s: %s", name, detail)
		}
	}
}

func TestEquippedSupportEffectsJSON(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatal(err)
	}
	snap := Snapshot{
		Level: 99,
		Skills: []SkillGroup{{
			Gems: []Gem{
				{NameSpec: "Fragmentation Rounds", SkillID: "FragmentationRoundsAmmoPlayer", Level: 20},
				{NameSpec: "Biting Frost II", SkillID: "poe2_bitingfrostsupporttwo", Level: 20},
			},
		}},
	}
	rows := equippedSupportEffects(snap)
	b, _ := json.Marshal(rows)
	if !strings.Contains(string(b), "無法輔助") && !strings.Contains(string(b), "Cannot support") {
		t.Fatalf("equipped support effect lost restriction: %s", b)
	}
}
