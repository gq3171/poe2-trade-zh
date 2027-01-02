package webpob

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestJudgePairSupportedInteraction(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	dir := t.TempDir()
	prev := UseLessonStore(OpenLessonStore(filepath.Join(dir, "lessons.json")))
	t.Cleanup(func() { UseLessonStore(prev) })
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

func TestJudgePairArchmageNotPhrasePattern(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	spark := LookupGem("SparkPlayer")
	arch := LookupGem("ArchmagePlayer")
	if spark == nil || arch == nil {
		t.Fatal("missing Spark or Archmage")
	}
	if reSpellDmgEN.MatchString(arch.Desc) || reSpellLevelEN.MatchString(arch.Desc) ||
		reAddedProjDmgEN.MatchString(arch.Desc) || reAddedProjDmgEN2.MatchString(arch.Desc) ||
		reProjDmgEN.MatchString(arch.Desc) {
		t.Fatalf("Archmage must not match the old phrase regexes: %q", arch.Desc)
	}
	j := JudgePair(arch, spark)
	if !j.Interacts || j.Effect != EffectDamageBonus {
		t.Fatalf("大法師 × 電球 from full text: interacts=%v effect=%q %s", j.Interacts, j.Effect, j.DetailTW)
	}
	if !strings.Contains(j.QuoteTW, "非引導法術") || !strings.Contains(j.QuoteTW, "額外的閃電傷害") {
		t.Fatalf("must quote official zh-TW Archmage text, got QuoteTW=%q Detail=%s", j.QuoteTW, j.DetailTW)
	}
	if !strings.Contains(j.TitleTW, "大法師") || !strings.Contains(j.TitleTW, "電球") {
		t.Fatalf("title=%q", j.TitleTW)
	}
}

func TestJudgePairChainViaIntermediate(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	spark := LookupGem("SparkPlayer")
	conduit := LookupGem("LightningConduitPlayer")
	shaper := LookupDescribed("39640")
	if spark == nil || conduit == nil || shaper == nil {
		t.Fatalf("missing spark=%v conduit=%v shaper=%v", spark != nil, conduit != nil, shaper != nil)
	}
	direct := JudgePair(conduit, spark)
	if direct.Interacts {
		t.Fatalf("導雷 × 電球 must not interact directly: %s", direct.DetailTW)
	}
	bridge, j, ok := FindBridge(conduit, spark)
	if !ok || bridge == nil || bridge.NodeID != 39640 {
		t.Fatalf("expected 風暴雕塑者 bridge, got %+v ok=%v title=%s", bridge, ok, j.TitleTW)
	}
	if !j.Interacts || j.Effect != EffectDamageBonus {
		t.Fatalf("chain should be a damage bonus: %+v %s", j, j.DetailTW)
	}
	if !strings.Contains(j.TitleTW, "經") || !strings.Contains(j.TitleTW, "風暴雕塑者") {
		t.Fatalf("title must show intermediate: %q", j.TitleTW)
	}
	if !strings.Contains(j.DetailTW, "對感電敵人造成顯著更多傷害") {
		t.Fatalf("must quote 導雷 zh-TW: %s", j.DetailTW)
	}
	if !strings.Contains(j.DetailTW, "擊中的所有傷害貢獻至感電機率") {
		t.Fatalf("must quote 風暴雕塑者 zh-TW: %s", j.DetailTW)
	}
	if !strings.Contains(j.DetailTW, "電球") {
		t.Fatalf("must name Spark in zh-TW: %s", j.DetailTW)
	}
}

func TestJudgePairRejectedChain(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	spark := LookupGem("SparkPlayer")
	herald := LookupGem("HeraldOfThunderPlayer")
	if spark == nil || herald == nil {
		t.Fatal("missing Spark or Herald of Thunder")
	}
	if JudgePair(herald, spark).Interacts {
		t.Fatal("閃電之捷 × 電球 must not interact directly")
	}
	if _, _, ok := FindBridge(herald, spark); ok {
		t.Fatal("chain must be rejected: Spark is not an Attack, even if shock can be provided")
	}
	_, j := FirstRejectedChain(spark)
	if j.Interacts || !strings.Contains(j.TitleTW, "中間效果無法銜接") {
		t.Fatalf("rejected chain title: %q %s", j.TitleTW, j.DetailTW)
	}
	if !strings.Contains(j.DetailTW, "電球") {
		t.Fatalf("must name Spark in zh-TW: %s", j.DetailTW)
	}
	if !strings.Contains(j.DetailTW, "攻擊") {
		t.Fatalf("must explain leftover attack requirement: %s", j.DetailTW)
	}
}

func TestJudgePairOutOfClosedVocab(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	spark := LookupGem("SparkPlayer")
	price := LookupDescribed("2516")
	if spark == nil || price == nil {
		t.Fatal("missing Spark or Price of Power")
	}
	blob := strings.ToLower(price.Desc)
	if !strings.Contains(blob, "power charge") {
		t.Fatalf("fixture must be the power-charge notable: %q", price.Desc)
	}
	for _, closed := range []string{"shock", "ignite", "freeze", "chill", "electrocute", "infusion", "remnant", "exposure"} {
		if strings.Contains(blob, closed) {
			t.Fatalf("out-of-vocab fixture still mentions %s: %q", closed, price.Desc)
		}
	}
	if reSpellDmgEN.MatchString(price.Desc) || reSpellLevelEN.MatchString(price.Desc) || reAddedProjDmgEN.MatchString(price.Desc) {
		t.Fatalf("must not lean on the old phrase regexes: %q", price.Desc)
	}
	j := JudgePair(price, spark)
	if j.Interacts && j.Effect == EffectDamageBonus {
		t.Fatalf("力量的代價 × 電球 must not be an unconditional damage bonus: %s", j.DetailTW)
	}
	if !j.BackedUp && j.Interacts {
		t.Fatalf("expected a backed-up or rejected judgment, got interacts=%v %s", j.Interacts, j.DetailTW)
	}
	shown := j.TitleTW + j.DetailTW + j.QuoteTW + j.QuoteEN + j.ConditionTW
	if !strings.Contains(shown, "暴擊球") && !strings.Contains(strings.ToLower(shown), "power charge") {
		t.Fatalf("must quote power-charge evidence: QuoteTW=%q %s", j.QuoteTW, j.DetailTW)
	}
	if !strings.Contains(shown, "如果可以") && !strings.Contains(strings.ToLower(j.QuoteEN), "if able") {
		t.Fatalf("must keep if-able wording: QuoteTW=%q %s", j.QuoteTW, j.DetailTW)
	}
}

func TestFindBridgeFromTextNotPreferredName(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	spark := LookupGem("SparkPlayer")
	hvr := LookupGem("HighVelocityRoundsPlayer")
	if spark == nil || hvr == nil {
		t.Fatal("missing Spark or High Velocity Rounds")
	}
	if JudgePair(hvr, spark).Interacts {
		t.Fatalf("高速彈藥 requires fully broken armour; Spark does not provide it directly: %s", JudgePair(hvr, spark).DetailTW)
	}
	bridge, j, ok := FindBridge(hvr, spark)
	if !ok || bridge == nil {
		t.Fatal("must connect 高速彈藥 × 電球 through a described armour-break effect, without a named 導雷 recipe")
	}
	if strings.Contains(j.TitleTW, "導雷") || strings.EqualFold(hvr.ZhTw, "導雷") {
		t.Fatalf("this chain must not be the 導雷 demo pair: %s", j.TitleTW)
	}
	if !strings.Contains(j.TitleTW, "經") {
		t.Fatalf("title must show the intermediate: %q", j.TitleTW)
	}
	ev := strings.ToLower(j.DetailTW + j.QuoteEN + j.QuoteTW + bridge.Desc + bridge.DescZhTw)
	if !strings.Contains(ev, "armour") && !strings.Contains(j.DetailTW, "破甲") && !strings.Contains(j.DetailTW, "護甲") {
		t.Fatalf("must quote armour-break evidence: %s", j.DetailTW)
	}
}

func TestBestChainForNoPreferredName(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	spark := LookupGem("SparkPlayer")
	other, bridge, j := BestChainFor(spark, "Warbringer")
	if other == nil || bridge == nil || !j.Interacts {
		t.Fatalf("general search must find a chain: other=%v bridge=%v %s", other != nil, bridge != nil, j.TitleTW)
	}
	if playerSkillID(other) == "LightningConduitPlayer" || other.ZhTw == "導雷" {
		t.Fatalf("must not prefer 導雷 by name when another described chain scores higher: %s via %s", j.TitleTW, displayNameTW(bridge))
	}
	if !strings.Contains(j.TitleTW, "經") {
		t.Fatalf("title=%q", j.TitleTW)
	}
	t.Logf("Warbringer chain: %s", j.TitleTW)
}

func TestParseGoalCatalogSkill(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	g := ParseGoal("導雷")
	if g.SkillID != "LightningConduitPlayer" || g.SkillTW != "導雷" {
		t.Fatalf("導雷 must not fall back to Spark: %+v", g)
	}
	empty := ParseGoal("")
	if empty.SkillID != "SparkPlayer" {
		t.Fatalf("empty still DefaultGoal Spark, got %s", empty.SkillID)
	}
}

func TestAgentSequenceShowsDeduction(t *testing.T) {
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	seq := AgentSequence(BlankStart(), DefaultGoal())
	var sawArchmage, sawChain, sawRejected bool
	for _, s := range seq {
		blob := s.TitleTW + s.DetailTW
		if strings.Contains(s.TitleTW, "大法師") && strings.HasPrefix(s.TitleTW, "互動：") {
			sawArchmage = true
			if !strings.Contains(s.DetailTW, "非引導法術") && !strings.Contains(s.DetailTW, "額外的閃電傷害") {
				t.Errorf("Archmage step missing TW evidence: %s", s.DetailTW)
			}
			if !strings.Contains(s.XML, "Archmage") {
				t.Errorf("Archmage step must change skills XML")
			}
		}
		if strings.Contains(s.TitleTW, "經") && strings.HasPrefix(s.TitleTW, "互動：") {
			sawChain = true
			if !strings.Contains(s.DetailTW, "「") {
				t.Errorf("chain step missing quoted evidence: %s", s.DetailTW)
			}
			if !strings.Contains(s.DetailTW, "中間效果") && !strings.Contains(s.DetailTW, "經此") {
				t.Errorf("chain step must say it used an intermediate effect: %s", s.DetailTW)
			}
		}
		if strings.Contains(s.TitleTW, "中間效果無法銜接") {
			sawRejected = true
		}
		for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
			if strings.Contains(blob+s.XML, bad) {
				t.Errorf("forbidden %q", bad)
			}
		}
	}
	if !sawArchmage {
		t.Fatalf("missing non-phrase persistent judgment: %#v", titlesOf(seq))
	}
	if !sawChain {
		t.Fatalf("missing intermediate chain step: %#v", titlesOf(seq))
	}
	if !sawRejected {
		t.Fatalf("missing rejected chain step: %#v", titlesOf(seq))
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
