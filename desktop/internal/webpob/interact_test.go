package webpob

import (
	"strings"
	"testing"
)

func TestJudgePairSupportedInteraction(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	spark := LookupGem("SparkPlayer")
	wall := LookupGem("FlameWallPlayer")
	cast := LookupGem("SupportConsideredCastingPlayer")
	if spark == nil || wall == nil || cast == nil {
		t.Fatalf("missing gems spark=%v wall=%v cast=%v", spark, cast != nil, wall != nil)
	}
	j := JudgePair(wall, spark)
	if !j.Interacts || j.Effect != EffectDamageBonus {
		t.Fatalf("Flame Wall × Spark: interacts=%v effect=%q detail=%s", j.Interacts, j.Effect, j.DetailTW)
	}
	if !strings.Contains(strings.ToLower(j.QuoteEN), "projectile") || !strings.Contains(strings.ToLower(j.QuoteEN), "damage") {
		t.Fatalf("must quote projectile damage from the description, got %q", j.QuoteEN)
	}
	if !strings.Contains(j.DetailTW, "烈焰之牆") || !strings.Contains(j.DetailTW, "電球") {
		t.Fatalf("judgment must use official zh-TW names: %s", j.DetailTW)
	}
	if strings.Contains(j.TitleTW+j.DetailTW, "藏身处战神") || strings.Contains(j.TitleTW+j.DetailTW, "Hideout Warrior") {
		t.Fatal("forbidden name")
	}

	js := JudgePair(cast, spark)
	if !js.Interacts || js.Effect != EffectDamageBonus {
		t.Fatalf("Considered Casting × Spark: interacts=%v effect=%q %s", js.Interacts, js.Effect, js.DetailTW)
	}
}

func TestJudgePairNoInteraction(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	spark := LookupGem("SparkPlayer")
	rapid := LookupGem("SupportRapidAttacksPlayer")
	if spark == nil || rapid == nil {
		t.Fatal("missing Spark or Rapid Attacks")
	}
	j := JudgePair(rapid, spark)
	if j.Interacts {
		t.Fatalf("Rapid Attacks should not support Spark: %+v %s", j, j.DetailTW)
	}
	if !strings.Contains(j.TitleTW, "不互動") {
		t.Fatalf("title=%q", j.TitleTW)
	}
	if !strings.Contains(j.DetailTW, "疾速攻擊") || !strings.Contains(j.DetailTW, "電球") {
		t.Fatalf("must name both skills in zh-TW: %s", j.DetailTW)
	}

	ice := LookupGem("IceStrikePlayer")
	cast := LookupGem("SupportConsideredCastingPlayer")
	ji := JudgePair(cast, ice)
	if ji.Interacts {
		t.Fatalf("Considered Casting should not support Ice Strike: %s", ji.DetailTW)
	}
}

func TestAgentSequenceAppliesInteractionAndRecordsNonInteraction(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	seq := AgentSequence(BlankStart(), DefaultGoal())
	var sawInteract, sawNon, linkedCast, addedWall bool
	for _, s := range seq {
		if strings.HasPrefix(s.TitleTW, "互動：") {
			sawInteract = true
			if !strings.Contains(s.DetailTW, "敘述") && !strings.Contains(s.DetailTW, "「") {
				t.Errorf("interaction step missing description evidence: %s %s", s.TitleTW, s.DetailTW)
			}
		}
		if strings.HasPrefix(s.TitleTW, "不互動：") {
			sawNon = true
			if strings.Contains(s.XML, `skillId="SupportRapidAttacksPlayer"`) && strings.Contains(s.TitleTW, "疾速") {
				t.Error("non-interaction must not link Rapid Attacks to Spark")
			}
		}
		if strings.Contains(s.XML, `skillId="SupportConsideredCastingPlayer"`) {
			linkedCast = true
		}
		if strings.Contains(s.XML, `skillId="FlameWallPlayer"`) && strings.Contains(s.XML, `skillId="SparkPlayer"`) {
			addedWall = true
		}
		for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
			if strings.Contains(s.TitleTW+s.DetailTW+s.XML, bad) {
				t.Errorf("forbidden %q", bad)
			}
		}
	}
	if !sawInteract {
		t.Fatalf("Agent path missing an interaction judgment: %#v", titlesOf(seq))
	}
	if !sawNon {
		t.Fatalf("Agent path missing a non-interaction judgment: %#v", titlesOf(seq))
	}
	if !linkedCast {
		t.Fatal("supported interaction must change links (細思施法 on 電球)")
	}
	if !addedWall {
		t.Fatal("supported interaction must change skills (keep 烈焰之牆 with 電球)")
	}
}

func TestJudgeUniqueAndAffixAcrossTypes(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load described catalog: %v", err)
	}
	spark := LookupGem("SparkPlayer")
	hinekora := LookupDescribed("Hinekora's Will")
	fell := LookupDescribed("Fellflight")
	affix := LookupDescribed("SpellDamageOnWeapon1")
	atk := LookupDescribed("AddedFireDamage1")
	if spark == nil || hinekora == nil || fell == nil || affix == nil || atk == nil {
		t.Fatalf("missing described content spark=%v unique=%v fell=%v affix=%v atk=%v", spark != nil, hinekora != nil, fell != nil, affix != nil, atk != nil)
	}

	j := JudgePair(hinekora, spark)
	if !j.Interacts || j.Effect != EffectDamageBonus {
		t.Fatalf("悉妮蔻拉之志 × 電球: interacts=%v effect=%q %s", j.Interacts, j.Effect, j.DetailTW)
	}
	if !strings.Contains(strings.ToLower(j.QuoteEN), "spell") || !strings.Contains(strings.ToLower(j.QuoteEN), "level") {
		t.Fatalf("must quote +level of spell skills from the item text, got %q", j.QuoteEN)
	}
	if !strings.Contains(j.DetailTW, "+1 to Level of all Spell Skills") {
		t.Fatalf("visible evidence must quote the spell-level line, got %s", j.DetailTW)
	}
	if strings.Contains(j.DetailTW, "Future-Past") {
		t.Fatalf("must not quote an unrelated granted-skill line as the evidence: %s", j.DetailTW)
	}
	if !strings.Contains(j.TitleTW+j.DetailTW, "悉妮蔻拉之志") || !strings.Contains(j.DetailTW, "電球") {
		t.Fatalf("must use official zh-TW names: %s %s", j.TitleTW, j.DetailTW)
	}
	if !strings.Contains(j.DetailTW, "道具") {
		t.Fatalf("cross-type judgment should say it read item text: %s", j.DetailTW)
	}

	jn := JudgePair(fell, spark)
	if jn.Interacts {
		t.Fatalf("邪掠 (attack damage) should not interact with Spark: %s", jn.DetailTW)
	}
	if !strings.Contains(jn.TitleTW, "不互動") || !strings.Contains(jn.TitleTW, "邪掠") {
		t.Fatalf("title=%q", jn.TitleTW)
	}

	ja := JudgePair(affix, spark)
	if !ja.Interacts || ja.Effect != EffectDamageBonus {
		t.Fatalf("spell-damage affix × Spark: interacts=%v effect=%q %s", ja.Interacts, ja.Effect, ja.DetailTW)
	}
	jn2 := JudgePair(atk, spark)
	if jn2.Interacts {
		t.Fatalf("attack-damage affix should not interact with Spark: %s", jn2.DetailTW)
	}
}

func TestJudgePassiveAscendancyAndRune(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load described catalog: %v", err)
	}
	spark := LookupGem("SparkPlayer")
	ice := LookupGem("IceStrikePlayer")
	node := LookupDescribed("2335")
	asc := LookupDescribed("12882")
	runeWand := LookupDescribed("Iron Rune@wand")
	runeAtk := LookupDescribed("Desert Rune@weapon")
	if spark == nil || ice == nil || node == nil || asc == nil || runeWand == nil || runeAtk == nil {
		t.Fatalf("missing tree/rune content node=%v asc=%v rune=%v desert=%v", node != nil, asc != nil, runeWand != nil, runeAtk != nil)
	}

	jp := JudgePair(node, spark)
	if !jp.Interacts || jp.Effect != EffectDamageBonus {
		t.Fatalf("spell-damage notable × Spark: %v %q %s", jp.Interacts, jp.Effect, jp.DetailTW)
	}
	if !strings.Contains(jp.DetailTW, "天賦") {
		t.Fatalf("passive judgment should mention 天賦: %s", jp.DetailTW)
	}

	ja := JudgePair(asc, spark)
	if !ja.Interacts {
		t.Fatalf("Tempest Caller × Spark should interact: %s", ja.DetailTW)
	}
	if !strings.Contains(ja.DetailTW, "昇華") && !strings.Contains(ja.TitleTW, "暴風召喚者") {
		t.Fatalf("ascendancy names: %s %s", ja.TitleTW, ja.DetailTW)
	}

	jr := JudgePair(runeWand, spark)
	if !jr.Interacts || jr.Effect != EffectDamageBonus {
		t.Fatalf("Iron Rune wand spell damage × Spark: %v %q %s", jr.Interacts, jr.Effect, jr.DetailTW)
	}
	jn := JudgePair(runeAtk, spark)
	if jn.Interacts {
		t.Fatalf("Desert Rune weapon added fire should not interact with Spark: %s", jn.DetailTW)
	}
	jnIce := JudgePair(node, ice)
	if jnIce.Interacts {
		t.Fatalf("spell-damage notable should not apply to Ice Strike: %s", jnIce.DetailTW)
	}
}

func TestAgentSequenceAppliesCrossTypeJudgments(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load described catalog: %v", err)
	}
	seq := AgentSequence(BlankStart(), DefaultGoal())
	var sawItemInteract, sawPassiveOrAsc, sawItemNon bool
	var uniqueXML, allocatedNode bool
	for _, s := range seq {
		blob := s.TitleTW + s.DetailTW
		if strings.HasPrefix(s.TitleTW, "互動：") && (strings.Contains(s.DetailTW, "道具") || strings.Contains(s.XML, "Rarity: UNIQUE")) {
			sawItemInteract = true
			if !strings.Contains(s.DetailTW, "「") {
				t.Errorf("item interaction missing quoted evidence: %s", s.DetailTW)
			}
		}
		if strings.HasPrefix(s.TitleTW, "互動：") && (strings.Contains(s.DetailTW, "天賦") || strings.Contains(s.DetailTW, "昇華")) {
			sawPassiveOrAsc = true
		}
		if strings.HasPrefix(s.TitleTW, "不互動：") && (strings.Contains(s.DetailTW, "道具") || strings.Contains(s.DetailTW, "符文") || strings.Contains(s.DetailTW, "天賦")) {
			sawItemNon = true
			if strings.Contains(s.XML, `skillId="SupportRapidAttacksPlayer"`) && strings.Contains(s.TitleTW, "疾速") {
				t.Error("item non-interaction step must not be the Rapid Attacks skill pair")
			}
		}
		if strings.Contains(s.XML, "Rarity: UNIQUE") && (strings.Contains(s.XML, "Hinekora") || strings.Contains(s.XML, "Choir of the Storm")) {
			uniqueXML = true
		}
		if strings.Contains(s.XML, "2335") || strings.Contains(s.XML, "12882") || strings.Contains(s.XML, "nodes=") {
			if strings.Contains(s.XML, "2335") || strings.Contains(s.XML, "12882") {
				allocatedNode = true
			}
		}
		for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
			if strings.Contains(blob+s.XML, bad) {
				t.Errorf("forbidden %q", bad)
			}
		}
	}
	if !sawItemInteract {
		t.Fatalf("Agent path missing item×skill interaction: %#v", titlesOf(seq))
	}
	if !sawPassiveOrAsc {
		t.Fatalf("Agent path missing passive/ascendancy interaction: %#v", titlesOf(seq))
	}
	if !sawItemNon {
		t.Fatalf("Agent path missing unsupported item/rune/passive relation: %#v", titlesOf(seq))
	}
	if !uniqueXML {
		t.Fatalf("supported unique relation must change items XML: %#v", titlesOf(seq))
	}
	if !allocatedNode {
		t.Fatalf("supported passive/ascendancy relation must allocate a node: %#v", titlesOf(seq))
	}
}

func TestMonkDoesNotLinkSpellSupport(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	seq := AgentSequence(BlankStart(), ParseGoal("僧侶"))
	for _, s := range seq {
		if strings.Contains(s.XML, `skillId="SupportConsideredCastingPlayer"`) {
			t.Fatalf("僧侶/霜星連擊 must not link 細思施法: %s", s.TitleTW)
		}
	}
}
