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
