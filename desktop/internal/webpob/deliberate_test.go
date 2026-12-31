package webpob

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "webpob-lessons")
	if err != nil {
		os.Exit(1)
	}
	os.Setenv("POE2_WEBPOB_LESSONS", filepath.Join(dir, "lessons.json"))
	ResetLessonStore(filepath.Join(dir, "lessons.json"))
	// Always-tools scripts rely on wrap-up after one extra batch. Production
	// afterCapMaxBatches stays 0 so the Agent is not cut off by 128+12.
	afterCapMaxBatches = 1
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func loadCatalog(t *testing.T) {
	t.Helper()
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
}

func TestMultiAngleTypeConflict(t *testing.T) {
	loadCatalog(t)
	spark := LookupGem("SparkPlayer")
	ash := LookupGem("HeraldOfAshPlayer")
	if spark == nil || ash == nil {
		t.Fatal("missing Spark or Herald of Ash")
	}
	j := JudgePair(ash, spark)
	if j.Interacts {
		t.Fatalf("灰燼之捷 × 電球 must fail the type angle: %s", j.DetailTW)
	}
	if _, _, ok := FindBridge(ash, spark); ok {
		t.Fatal("type conflict must not be rescued by a shock/ignite bridge")
	}
	_, rejected := FirstRejectedChain(spark)
	if rejected.Interacts || !strings.Contains(rejected.TitleTW, "中間效果無法銜接") {
		t.Fatalf("rejected chain: %q %s", rejected.TitleTW, rejected.DetailTW)
	}
	if !strings.Contains(rejected.DetailTW, "攻擊") {
		t.Fatalf("must explain leftover attack requirement: %s", rejected.DetailTW)
	}
}

func TestMultiAngleConditionalPowerCharge(t *testing.T) {
	loadCatalog(t)
	dir := t.TempDir()
	prev := UseLessonStore(OpenLessonStore(filepath.Join(dir, "lessons.json")))
	t.Cleanup(func() { UseLessonStore(prev) })
	spark := LookupGem("SparkPlayer")
	price := LookupDescribed("2516")
	if spark == nil || price == nil {
		t.Fatal("missing Spark or Price of Power")
	}
	naive := naiveRelation(price, spark)
	if !naive.Interacts || naive.Effect != EffectDamageBonus {
		t.Fatalf("provisional path should still see a spell damage bonus: interacts=%v effect=%q", naive.Interacts, naive.Effect)
	}
	j := JudgePair(price, spark)
	if j.Interacts && j.Effect == EffectDamageBonus {
		t.Fatalf("must back up from the provisional damage bonus: %s", j.DetailTW)
	}
	if !j.BackedUp {
		t.Fatalf("expected backup after resource/wording check, got %+v %s", j, j.DetailTW)
	}
	if j.MissedAngle != angleResource && j.MissedAngle != angleWording && j.MissedAngle != angleDamage {
		t.Fatalf("missed angle=%q, want resource/wording/damage", j.MissedAngle)
	}
	shown := j.TitleTW + j.DetailTW + j.QuoteTW + j.ConditionTW
	if !strings.Contains(shown, "如果可以") && !strings.Contains(strings.ToLower(j.QuoteEN), "if able") {
		t.Fatalf("must quote if-able wording: %s", shown)
	}
	if !strings.Contains(shown, "暴擊球") {
		t.Fatalf("must name the missing charge: %s", shown)
	}
	if j.ReusedLesson {
		t.Fatal("first check in this store must not claim a reused lesson")
	}
}

func TestMultiAnglePowerChargeAppliesWhenProduced(t *testing.T) {
	loadCatalog(t)
	spark := LookupGem("SparkPlayer")
	price := LookupDescribed("2516")
	devour := LookupGem("WyvernDevourPlayer")
	if devour == nil {
		devour = LookupGem("Devour")
	}
	if spark == nil || price == nil || devour == nil {
		t.Fatal("missing Spark, Price of Power, or Devour")
	}
	if _, ok := factsOf(devour).Produce[tokPowerCharge]; !ok {
		t.Fatalf("fixture Devour must produce a power charge: %q", devour.Desc)
	}
	sid := playerSkillID(devour)
	snap := Snapshot{Skills: []SkillGroup{{Gems: []Gem{{
		NameSpec: devour.En,
		SkillID:  sid,
		Level:    20,
	}}}}}
	got := snapshotDescribed(&snap)
	if len(got) == 0 {
		t.Fatalf("snapshot did not resolve Devour skillId=%q name=%q", sid, devour.En)
	}
	foundCharge := false
	for _, g := range got {
		if _, ok := factsOf(g).Produce[tokPowerCharge]; ok {
			foundCharge = true
		}
	}
	if !foundCharge {
		t.Fatalf("snapshot gems %#v do not produce power charges", func() []string {
			var n []string
			for _, g := range got {
				n = append(n, g.ID+"/"+g.En)
			}
			return n
		}())
	}
	j := examinePair(price, spark, examOpts{Snap: &snap})
	if !j.Interacts || j.Effect != EffectDamageBonus {
		t.Fatalf("with a described charge source the bonus can apply: interacts=%v effect=%q %s", j.Interacts, j.Effect, j.DetailTW)
	}
}

func TestMultiAngleArmourBreakChain(t *testing.T) {
	loadCatalog(t)
	spark := LookupGem("SparkPlayer")
	hvr := LookupGem("HighVelocityRoundsPlayer")
	if spark == nil || hvr == nil {
		t.Fatal("missing Spark or High Velocity Rounds")
	}
	if JudgePair(hvr, spark).Interacts {
		t.Fatalf("direct pair must fail without broken armour: %s", JudgePair(hvr, spark).DetailTW)
	}
	bridge, j, ok := FindBridge(hvr, spark)
	if !ok || bridge == nil {
		t.Fatal("must connect via a described armour-break effect")
	}
	if strings.Contains(j.TitleTW, "導雷") || hvr.ZhTw == "導雷" {
		t.Fatalf("must not be a named 導雷 pair: %s", j.TitleTW)
	}
	if !strings.Contains(j.TitleTW, "經") {
		t.Fatalf("title must show the intermediate: %q", j.TitleTW)
	}
	ev := j.DetailTW + j.QuoteTW + bridge.DescZhTw
	if !strings.Contains(ev, "破甲") && !strings.Contains(ev, "護甲") {
		t.Fatalf("must quote armour-break evidence: %s", j.DetailTW)
	}
	other, br, best := BestChainFor(spark, "Warbringer")
	if other == nil || br == nil || !best.Interacts {
		t.Fatalf("Warbringer search must find a described chain: %s", best.TitleTW)
	}
	if playerSkillID(other) == "LightningConduitPlayer" || other.ZhTw == "導雷" {
		t.Fatalf("must not prefer 導雷 by name: %s", best.TitleTW)
	}
}

func TestCalcRefutesDamageBonus(t *testing.T) {
	loadCatalog(t)
	spark := LookupGem("SparkPlayer")
	arch := LookupGem("ArchmagePlayer")
	if spark == nil || arch == nil {
		t.Fatal("missing Spark or Archmage")
	}
	ok := JudgePair(arch, spark)
	if !ok.Interacts || ok.Effect != EffectDamageBonus {
		t.Fatalf("without a calc the descriptions still support 大法師: %s", ok.DetailTW)
	}
	restore := setExamCalc(func(j Judgment) CalcReport {
		return CalcReport{Available: true, Supports: false, NoteTW: "計算未出現傷害上升"}
	})
	defer restore()
	j := JudgePair(arch, spark)
	if j.Interacts {
		t.Fatalf("available calc that does not support the bonus must back up: %s", j.DetailTW)
	}
	if !j.BackedUp || j.MissedAngle != angleCalc {
		t.Fatalf("missed angle=%q backed=%v", j.MissedAngle, j.BackedUp)
	}
	if !strings.Contains(j.TitleTW+j.DetailTW, "計算") {
		t.Fatalf("must mention the calculation: %s", j.DetailTW)
	}
}

func TestLessonPersistAndReuse(t *testing.T) {
	loadCatalog(t)
	spark := LookupGem("SparkPlayer")
	price := LookupDescribed("2516")
	if spark == nil || price == nil {
		t.Fatal("missing Spark or Price of Power")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "lessons.json")
	prev := currentStore()
	t.Cleanup(func() { UseLessonStore(prev) })
	s1 := ResetLessonStore(path)
	first := JudgePair(price, spark)
	if first.ReusedLesson {
		t.Fatal("first run must not claim a lesson was reused")
	}
	if first.Interacts && first.Effect == EffectDamageBonus {
		t.Fatalf("first run still accepted an unconditional bonus: %s", first.DetailTW)
	}
	if !s1.HasPattern("consume_if_able:power_charge") {
		t.Fatalf("must store a wording/resource pattern, not a named combo, store=%s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("persist: %v", err)
	}
	if strings.Contains(string(raw), "導雷") || strings.Contains(string(raw), "LightningConduit") {
		t.Fatalf("lesson file must not be a named 導雷 table: %s", raw)
	}

	s2 := OpenLessonStore(path)
	UseLessonStore(s2)
	second := JudgePair(price, spark)
	if !second.ReusedLesson {
		t.Fatal("later run must reuse the stored checked result")
	}
	if second.Interacts && second.Effect == EffectDamageBonus {
		t.Fatalf("reused lesson must still block the unconditional bonus: %s", second.DetailTW)
	}
	if !strings.Contains(second.DetailTW, "先前已核對") {
		t.Fatalf("reused lesson must say so: %s", second.DetailTW)
	}
	if !s2.HasPattern("consume_if_able:power_charge") {
		t.Fatal("reloaded store missing the checked pattern")
	}
}

func similarConsumeSpellBonus() *GemInfo {
	return &GemInfo{
		ID:       "audit-similar-consume-spell",
		En:       "Similar Charge Payoff",
		ZhTw:     "相似球加成",
		Kind:     "notable",
		Desc:     "Your spells consume a Power Charge. 40% increased Spell Damage.",
		DescZhTw: "你的法術消耗一個暴擊球。法術傷害提高 40%。",
	}
}

func unrelatedConsumeMention() *GemInfo {
	return &GemInfo{
		ID:       "audit-unrelated-consume-mention",
		En:       "Charge Dash",
		ZhTw:     "球衝刺",
		Kind:     "notable",
		Desc:     "You consume a Power Charge to Dash. Projectiles deal 10% increased Damage.",
		DescZhTw: "你消耗一個暴擊球來衝刺。投射物傷害提高 10%。",
	}
}

func TestFirstEncounterSimilarConsumeRejects(t *testing.T) {
	loadCatalog(t)
	dir := t.TempDir()
	prev := UseLessonStore(OpenLessonStore(filepath.Join(dir, "lessons.json")))
	t.Cleanup(func() { UseLessonStore(prev) })

	spark := LookupGem("SparkPlayer")
	later := similarConsumeSpellBonus()
	if spark == nil {
		t.Fatal("missing Spark")
	}
	if _, ok := factsOf(later).Consume[tokPowerCharge]; !ok {
		t.Fatalf("fixture must consume a power charge: %#v", factsOf(later))
	}
	linked := false
	for _, m := range factsOf(later).Mods {
		if m.Effect != EffectDamageBonus {
			continue
		}
		for _, tok := range m.Consume {
			if tok == tokPowerCharge && m.Conditional {
				linked = true
			}
		}
	}
	if !linked {
		t.Fatalf("spell consume must be linked to the spell-damage payoff: %#v", factsOf(later).Mods)
	}

	naive := naiveRelation(later, spark)
	if !naive.Interacts || naive.Effect != EffectDamageBonus {
		t.Fatalf("provisional path should still see a spell damage bonus: interacts=%v effect=%q", naive.Interacts, naive.Effect)
	}

	j := JudgePair(later, spark)
	if j.Interacts && j.Effect == EffectDamageBonus {
		t.Fatalf("first encounter must reject the unmet consume payoff without a stored lesson: %s", j.DetailTW)
	}
	if !j.BackedUp {
		t.Fatalf("expected resource backup, got %+v %s", j, j.DetailTW)
	}
	if j.ReusedLesson {
		t.Fatal("first encounter must not claim a reused lesson")
	}
	shown := j.TitleTW + j.DetailTW + j.ConditionTW
	if !strings.Contains(shown, "暴擊球") {
		t.Fatalf("must name the missing charge: %s", shown)
	}
}

func TestFirstEncounterConsumeAppliesWhenChargePresent(t *testing.T) {
	loadCatalog(t)
	dir := t.TempDir()
	prev := UseLessonStore(OpenLessonStore(filepath.Join(dir, "lessons.json")))
	t.Cleanup(func() { UseLessonStore(prev) })

	spark := LookupGem("SparkPlayer")
	later := similarConsumeSpellBonus()
	devour := LookupGem("WyvernDevourPlayer")
	if devour == nil {
		devour = LookupGem("Devour")
	}
	if spark == nil || devour == nil {
		t.Fatal("missing Spark or Devour")
	}
	if _, ok := factsOf(devour).Produce[tokPowerCharge]; !ok {
		t.Fatalf("fixture Devour must produce a power charge: %q", devour.Desc)
	}
	sid := playerSkillID(devour)
	snap := Snapshot{Skills: []SkillGroup{{Gems: []Gem{{
		NameSpec: devour.En,
		SkillID:  sid,
		Level:    20,
	}}}}}
	j := examinePair(later, spark, examOpts{Snap: &snap})
	if !j.Interacts || j.Effect != EffectDamageBonus {
		t.Fatalf("current build produces the charge, so the similar bonus can apply: interacts=%v effect=%q %s", j.Interacts, j.Effect, j.DetailTW)
	}
	if j.ReusedLesson {
		t.Fatal("first encounter with a produced charge must not claim a reused lesson")
	}
}

func TestLessonChangesLaterSimilarJudgment(t *testing.T) {
	loadCatalog(t)
	dir := t.TempDir()
	prev := UseLessonStore(OpenLessonStore(filepath.Join(dir, "lessons.json")))
	t.Cleanup(func() { UseLessonStore(prev) })

	spark := LookupGem("SparkPlayer")
	price := LookupDescribed("2516")
	later := similarConsumeSpellBonus()
	if spark == nil || price == nil {
		t.Fatal("missing Spark or Price of Power")
	}

	first := JudgePair(later, spark)
	if first.Interacts && first.Effect == EffectDamageBonus {
		t.Fatalf("first similar consume must already be rejected from the descriptions: %s", first.DetailTW)
	}
	if first.ReusedLesson {
		t.Fatal("first check in this store must not claim a reused lesson")
	}

	_ = JudgePair(price, spark)
	st := currentStore()
	if st == nil || !st.HasPattern("consume_if_able:power_charge") {
		t.Fatal("checked failure must store the unmet consume pattern")
	}

	withLesson := JudgePair(later, spark)
	if withLesson.Interacts && withLesson.Effect == EffectDamageBonus {
		t.Fatalf("stored lesson must still reject the similar consume payoff: %s", withLesson.DetailTW)
	}
	if !withLesson.ReusedLesson {
		t.Fatal("later similar consume payoff must read the stored lesson")
	}
	if !strings.Contains(withLesson.DetailTW, "先前已核對") {
		t.Fatalf("must say the similar description reused a checked lesson: %s", withLesson.DetailTW)
	}
}

func TestStoredConsumeLessonDoesNotBlockUnrelated(t *testing.T) {
	loadCatalog(t)
	dir := t.TempDir()
	prev := UseLessonStore(OpenLessonStore(filepath.Join(dir, "lessons.json")))
	t.Cleanup(func() { UseLessonStore(prev) })

	spark := LookupGem("SparkPlayer")
	price := LookupDescribed("2516")
	other := unrelatedConsumeMention()
	if spark == nil || price == nil {
		t.Fatal("missing Spark or Price of Power")
	}
	if _, ok := factsOf(other).Consume[tokPowerCharge]; !ok {
		t.Fatalf("unrelated fixture must still mention consuming a power charge: %#v", factsOf(other))
	}
	for _, m := range factsOf(other).Mods {
		if m.Effect != EffectDamageBonus {
			continue
		}
		for _, tok := range m.Consume {
			if tok == tokPowerCharge {
				t.Fatalf("projectile damage must not inherit the dash consume: %#v", factsOf(other).Mods)
			}
		}
	}

	empty := JudgePair(other, spark)
	if !empty.Interacts || empty.Effect != EffectDamageBonus {
		t.Fatalf("unrelated projectile bonus must apply before any lesson: interacts=%v effect=%q %s", empty.Interacts, empty.Effect, empty.DetailTW)
	}

	checked := JudgePair(price, spark)
	if checked.Interacts && checked.Effect == EffectDamageBonus {
		t.Fatalf("力量的代價 must still be a checked unmet consume: %s", checked.DetailTW)
	}
	if !currentStore().HasPattern("consume_if_able:power_charge") {
		t.Fatal("must have stored the unmet consume lesson")
	}

	later := JudgePair(other, spark)
	if !later.Interacts || later.Effect != EffectDamageBonus {
		t.Fatalf("stored unmet consume must not reject an unrelated projectile interaction: %s", later.DetailTW)
	}
	if later.ReusedLesson {
		t.Fatal("unrelated interaction must not be labeled as the consume payoff lesson")
	}
}

func TestLessonDoesNotBlockWhenResourceNowPresent(t *testing.T) {
	loadCatalog(t)
	dir := t.TempDir()
	prev := UseLessonStore(OpenLessonStore(filepath.Join(dir, "lessons.json")))
	t.Cleanup(func() { UseLessonStore(prev) })

	spark := LookupGem("SparkPlayer")
	price := LookupDescribed("2516")
	devour := LookupGem("WyvernDevourPlayer")
	if devour == nil {
		devour = LookupGem("Devour")
	}
	later := similarConsumeSpellBonus()
	if spark == nil || price == nil || devour == nil {
		t.Fatal("missing Spark, Price of Power, or Devour")
	}
	_ = JudgePair(price, spark)

	sid := playerSkillID(devour)
	snap := Snapshot{Skills: []SkillGroup{{Gems: []Gem{{
		NameSpec: devour.En,
		SkillID:  sid,
		Level:    20,
	}}}}}
	j := examinePair(later, spark, examOpts{Snap: &snap})
	if !j.Interacts || j.Effect != EffectDamageBonus {
		t.Fatalf("current build now has the missing resource, so the earlier unmet lesson must not block: interacts=%v effect=%q %s", j.Interacts, j.Effect, j.DetailTW)
	}
}

func TestFailAnglesNeedPartnerOneSided(t *testing.T) {
	loadCatalog(t)
	spark := LookupGem("SparkPlayer")
	if spark == nil {
		t.Fatal("missing Spark")
	}
	need := &GemInfo{
		ID:       "audit-need-attack",
		En:       "Need Attack",
		ZhTw:     "需攻擊",
		Cat:      "active",
		Kind:     "notable",
		Desc:     "Non-herald attacks deal 40% more Damage. 40% increased Spell Damage.",
		DescZhTw: "非捷光環攻擊造成 40% 更多傷害。法術傷害提高 40%。",
	}
	if _, ok := factsOf(need).NeedPartner["attack"]; !ok {
		t.Fatalf("fixture must require an attack partner: %#v", factsOf(need))
	}
	j := JudgePair(need, spark)
	if j.Interacts {
		t.Fatalf("one-sided attack requirement must drop: %s", j.DetailTW)
	}
	if j.MissedAngle != angleTypes && !strings.Contains(j.TitleTW+j.DetailTW, "攻擊") {
		t.Fatalf("must fail the type angle or name the leftover attack requirement: angle=%q %s", j.MissedAngle, j.DetailTW)
	}
}

func TestQuotedConditionalWinsOverUncondSibling(t *testing.T) {
	loadCatalog(t)
	spark := LookupGem("SparkPlayer")
	if spark == nil {
		t.Fatal("missing Spark")
	}
	mixed := &GemInfo{
		ID:       "audit-cond-first",
		En:       "Mixed Notable",
		ZhTw:     "混合要點",
		Kind:     "notable",
		Desc:     "Spells which do not already consume Power Charges consume a Power Charge if able to deal 40% more Damage. Projectiles deal 10% increased Damage.",
		DescZhTw: "原本不消耗暴擊球的法術會在可以時消耗一個暴擊球，使傷害總增 40%。投射物傷害提高 10%。",
	}
	naive := naiveRelation(mixed, spark)
	if !naive.Interacts || naive.Effect != EffectDamageBonus {
		t.Fatalf("provisional path should see a damage bonus: %+v", naive)
	}
	if !strings.Contains(strings.ToLower(naive.QuoteEN), "if able") && !strings.Contains(naive.QuoteTW, "如果可以") {
		t.Fatalf("provisional quote should be the if-able consume: en=%q tw=%q", naive.QuoteEN, naive.QuoteTW)
	}
	j := JudgePair(mixed, spark)
	if j.Interacts && j.Effect == EffectDamageBonus {
		t.Fatalf("unconditional sibling must not keep the quoted if-able bonus: %s", j.DetailTW)
	}
	if !j.BackedUp {
		t.Fatalf("expected resource backup, got %+v %s", j, j.DetailTW)
	}
}

func TestConsumeSkipsNotAlreadyButKeepsAlreadyWording(t *testing.T) {
	skip := &GemInfo{
		ID:   "audit-not-already",
		En:   "Skip Consume",
		ZhTw: "略過消耗",
		Kind: "notable",
		Desc: "You do not already consume a Power Charge when you use a Skill.",
	}
	if _, ok := factsOf(skip).Consume[tokPowerCharge]; ok {
		t.Fatalf("must not tag consume on 'not already consume': %#v", factsOf(skip).Consume)
	}
	keep := &GemInfo{
		ID:       "audit-already-consume",
		En:       "Keep Consume",
		ZhTw:     "保留消耗",
		Kind:     "notable",
		Desc:     "Your spells already consume a Power Charge if able to deal 40% more Damage.",
		DescZhTw: "如果可以，你的法術已消耗一個暴擊球以造成 40% 更多傷害。",
	}
	if _, ok := factsOf(keep).Consume[tokPowerCharge]; !ok {
		t.Fatalf("must still tag consume when wording is 'already consume': %#v", factsOf(keep))
	}
}

func TestAgentSequenceShowsConditionalCharge(t *testing.T) {
	loadCatalog(t)
	seq := AgentSequence(BlankStart(), DefaultGoal())
	var sawConditional, sawRejected, sawChain bool
	for _, s := range seq {
		blob := s.TitleTW + s.DetailTW
		if strings.Contains(s.TitleTW, "傷害加成需") || strings.Contains(s.TitleTW, "力量的代價") {
			sawConditional = true
			if !strings.Contains(blob, "暴擊球") && !strings.Contains(blob, "如果可以") {
				t.Errorf("conditional step missing charge evidence: %s", blob)
			}
			if strings.Contains(s.XML, `nodes="`) && strings.Contains(s.XML, "2516") && strings.HasPrefix(s.TitleTW, "互動：") {
				t.Error("must not allocate 力量的代價 as an applied damage-bonus change")
			}
		}
		if strings.Contains(s.TitleTW, "中間效果無法銜接") {
			sawRejected = true
		}
		if strings.Contains(s.TitleTW, "經") && strings.HasPrefix(s.TitleTW, "互動：") {
			sawChain = true
		}
		for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
			if strings.Contains(blob, bad) {
				t.Errorf("forbidden %q", bad)
			}
		}
	}
	if !sawConditional {
		t.Fatalf("missing conditional charge judgment: %#v", titlesOf(seq))
	}
	if !sawRejected {
		t.Fatalf("missing rejected type-conflict chain: %#v", titlesOf(seq))
	}
	if !sawChain {
		t.Fatalf("missing intermediate chain: %#v", titlesOf(seq))
	}
}
