package webpob

import (
	"strconv"
	"strings"
	"sync"
)

// CalcReport is a local WebPoB number check. Available is false when the
// window has not produced a calculation yet; the Agent then skips this angle.
type CalcReport struct {
	Available bool
	Supports  bool
	NoteTW    string
}

type CalcFunc func(j Judgment) CalcReport

type examOpts struct {
	Snap *Snapshot
	Calc CalcFunc
}

var (
	examMu      sync.Mutex
	examSnap    *Snapshot
	examCalc    CalcFunc
	examSnapGen int
	examCalcGen int
)

func mergeExam(opt examOpts) examOpts {
	examMu.Lock()
	defer examMu.Unlock()
	if opt.Snap == nil {
		opt.Snap = examSnap
	}
	if opt.Calc == nil {
		opt.Calc = examCalc
	}
	return opt
}

func setExamSnapshot(s *Snapshot) func() {
	examMu.Lock()
	prev := examSnap
	examSnapGen++
	id := examSnapGen
	examSnap = s
	examMu.Unlock()
	return func() {
		examMu.Lock()
		if examSnapGen == id {
			examSnap = prev
		}
		examMu.Unlock()
	}
}

func setExamCalc(fn CalcFunc) func() {
	examMu.Lock()
	prev := examCalc
	examCalcGen++
	id := examCalcGen
	examCalc = fn
	examMu.Unlock()
	return func() {
		examMu.Lock()
		if examCalcGen == id {
			examCalc = prev
		}
		examMu.Unlock()
	}
}

func examinePair(a, b *GemInfo, opt examOpts) Judgment {
	if a == nil || b == nil || a.ID == b.ID {
		return Judgment{}
	}
	opt = mergeExam(opt)
	j := naiveRelation(a, b)
	if j.Left == nil {
		j.Left = a
	}
	if j.Right == nil {
		j.Right = b
	}

	if j.Interacts {
		if applyStoredLessons(&j, a, b, opt) {
			// Stored checked failure participates before the relation is accepted.
		} else if drop, angle, cond := failAngles(j, a, b, opt); drop {
			j.Interacts = false
			j.Effect = EffectNone
			j.BackedUp = true
			j.MissedAngle = angle
			j.ConditionTW = cond
			fillConditionalQuotes(&j, a, b)
		}
	}

	key, outcome := lessonPattern(a, b, j)
	if key != "" && !j.ReusedLesson {
		st := currentStore()
		if les, ok := st.lookup(key); ok && les.Outcome == outcome {
			j.ReusedLesson = true
			if les.ConditionTW != "" && j.ConditionTW == "" {
				j.ConditionTW = les.ConditionTW
			}
			st.bumpReuse(key)
		} else {
			st.remember(Lesson{
				Key:         key,
				Angle:       firstNonEmpty(j.MissedAngle, angleFromOutcome(outcome)),
				Outcome:     outcome,
				ConditionTW: j.ConditionTW,
				QuoteTW:     j.QuoteTW,
				QuoteEN:     j.QuoteEN,
				Checked:     true,
			})
		}
	}
	return finishJudgment(j)
}

func candidateLessonKeys(a, b *GemInfo) []string {
	var keys []string
	seen := map[string]bool{}
	add := func(k string) {
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		keys = append(keys, k)
	}
	for _, g := range []*GemInfo{a, b} {
		if g == nil {
			continue
		}
		f := factsOf(g)
		for _, m := range f.Mods {
			if !m.Conditional || (m.Effect != EffectDamageBonus && m.Effect != EffectOther) {
				continue
			}
			for _, t := range m.Consume {
				add("consume_if_able:" + string(t) + "|unmet")
			}
		}
		for t := range f.NeedPartner {
			add("need_partner:" + t + "|unmet")
		}
	}
	return keys
}

func lessonToken(key string) token {
	k := strings.TrimPrefix(key, "consume_if_able:")
	k = strings.TrimSuffix(k, "|unmet")
	return token(k)
}

func lessonResourceMet(tok token, a, b *GemInfo, opt examOpts) bool {
	if tok == "" {
		return false
	}
	for _, g := range []*GemInfo{a, b} {
		if g == nil {
			continue
		}
		if _, ok := factsOf(g).Produce[tok]; ok {
			return true
		}
	}
	return snapshotProduces(opt.Snap, tok)
}

func relationPayoffDependsOn(j Judgment, a, b *GemInfo, tok token) bool {
	if tok == "" || (j.Effect != EffectDamageBonus && j.Effect != EffectOther) {
		return false
	}
	for _, pair := range [][2]*GemInfo{{a, b}, {b, a}} {
		need, have := pair[0], pair[1]
		if need == nil || have == nil {
			continue
		}
		haveF := factsOf(have)
		for _, m := range factsOf(need).Mods {
			quoted := (j.QuoteEN != "" && m.QuoteEN == j.QuoteEN) || (j.QuoteTW != "" && m.QuoteTW == j.QuoteTW)
			if !quoted {
				continue
			}
			if m.Effect != EffectDamageBonus && m.Effect != EffectOther {
				continue
			}
			if !modAppliesTo(m, haveF) {
				continue
			}
			for _, t := range m.Consume {
				if t == tok {
					return true
				}
			}
		}
	}
	return false
}

func applyStoredLessons(j *Judgment, a, b *GemInfo, opt examOpts) bool {
	if j == nil || !j.Interacts {
		return false
	}
	st := currentStore()
	if st == nil {
		return false
	}
	for _, key := range candidateLessonKeys(a, b) {
		les, ok := st.lookup(key)
		if !ok {
			continue
		}
		switch les.Outcome {
		case outcomeBlockUncond:
			tok := lessonToken(key)
			if lessonResourceMet(tok, a, b, opt) {
				continue
			}
			if !relationPayoffDependsOn(*j, a, b, tok) {
				continue
			}
			j.Interacts = false
			j.Effect = EffectNone
			j.BackedUp = true
			j.ReusedLesson = true
			j.MissedAngle = firstNonEmpty(les.Angle, angleResource)
			j.ConditionTW = firstNonEmpty(les.ConditionTW, "傷害加成需"+tokenLabelTW(tok))
			if j.QuoteEN == "" {
				j.QuoteEN = les.QuoteEN
			}
			if j.QuoteTW == "" {
				j.QuoteTW = les.QuoteTW
			}
			fillConditionalQuotes(j, a, b)
			st.bumpReuse(key)
			return true
		case outcomeTypeConflict:
			fa, fb := factsOf(a), factsOf(b)
			if partnerTypesOK(fa, fb) && partnerTypesOK(fb, fa) {
				continue
			}
			j.Interacts = false
			j.Effect = EffectNone
			j.BackedUp = true
			j.ReusedLesson = true
			j.MissedAngle = angleTypes
			j.ConditionTW = firstNonEmpty(les.ConditionTW, "技能類型衝突")
			st.bumpReuse(key)
			return true
		}
	}
	return false
}

func failAngles(j Judgment, a, b *GemInfo, opt examOpts) (drop bool, angle, cond string) {
	fa, fb := factsOf(a), factsOf(b)
	if !partnerTypesOK(fa, fb) || !partnerTypesOK(fb, fa) {
		return true, angleTypes, "技能類型衝突"
	}

	if tok, ok := quotedUnmetConsume(j, a, b, opt); ok {
		return true, angleResource, "傷害加成需" + tokenLabelTW(tok)
	}

	uncond := hasApplicableUnconditionalMod(fa, fb, opt) || hasApplicableUnconditionalMod(fb, fa, opt)
	if uncond {
		return failCalc(j, opt)
	}

	unmet := filterAvailable(unmetModResources(fa, fb), opt.Snap)
	need := a
	if len(unmet) == 0 {
		unmet = filterAvailable(unmetModResources(fb, fa), opt.Snap)
		need = b
	}
	if len(unmet) > 0 && (j.Effect == EffectDamageBonus || effectFromText(need) == EffectDamageBonus) {
		return true, angleResource, "傷害加成需" + tokenLabelTW(unmet[0])
	}

	if factsOf(a).ReservesAll && factsOf(b).ReservesSpirit || factsOf(b).ReservesAll && factsOf(a).ReservesSpirit {
		return true, angleResource, "精魂不足"
	}
	return failCalc(j, opt)
}

func failCalc(j Judgment, opt examOpts) (bool, string, string) {
	if opt.Calc == nil || j.Effect != EffectDamageBonus {
		return false, "", ""
	}
	rep := opt.Calc(j)
	if !rep.Available || rep.Supports {
		return false, "", ""
	}
	note := strings.TrimSpace(rep.NoteTW)
	if note == "" {
		note = "計算未支持此傷害加成"
	}
	return true, angleCalc, note
}

func filterAvailable(toks []token, snap *Snapshot) []token {
	if snap == nil || len(toks) == 0 {
		return toks
	}
	var still []token
	for _, t := range toks {
		if snapshotProduces(snap, t) {
			continue
		}
		still = append(still, t)
	}
	return still
}

func resourceUnmet(m modFact, have *Facts, opt examOpts) bool {
	for _, t := range m.Consume {
		if have != nil {
			if _, ok := have.Produce[t]; ok {
				continue
			}
		}
		if snapshotProduces(opt.Snap, t) {
			continue
		}
		return true
	}
	return false
}

func hasApplicableUnconditionalMod(need, have *Facts, opt examOpts) bool {
	if need == nil || have == nil {
		return false
	}
	for _, m := range need.Mods {
		if m.Effect != EffectDamageBonus && m.Effect != EffectOther {
			continue
		}
		if !modAppliesTo(m, have) {
			continue
		}
		if m.Conditional && resourceUnmet(m, have, opt) {
			continue
		}
		return true
	}
	return false
}

func quotedUnmetConsume(j Judgment, a, b *GemInfo, opt examOpts) (token, bool) {
	for _, pair := range [][2]*GemInfo{{a, b}, {b, a}} {
		need, have := pair[0], pair[1]
		if need == nil || have == nil {
			continue
		}
		haveF := factsOf(have)
		for _, m := range factsOf(need).Mods {
			quoted := (j.QuoteEN != "" && m.QuoteEN == j.QuoteEN) || (j.QuoteTW != "" && m.QuoteTW == j.QuoteTW)
			if !quoted || !m.Conditional || len(m.Consume) == 0 {
				continue
			}
			if resourceUnmet(m, haveF, opt) {
				return m.Consume[0], true
			}
		}
	}
	return "", false
}

func quoteConditional(f *Facts) quoteSpan {
	if f == nil {
		return quoteSpan{}
	}
	for _, m := range f.Mods {
		if m.Conditional {
			return quoteSpan{EN: m.QuoteEN, TW: m.QuoteTW}
		}
	}
	return quoteSpan{}
}

func snapshotProduces(s *Snapshot, t token) bool {
	if s == nil {
		return false
	}
	for _, g := range snapshotDescribed(s) {
		if g == nil {
			continue
		}
		if _, ok := factsOf(g).Produce[t]; ok {
			return true
		}
	}
	return false
}

func snapshotDescribed(s *Snapshot) []*GemInfo {
	if s == nil {
		return nil
	}
	var out []*GemInfo
	seen := map[string]bool{}
	add := func(g *GemInfo) {
		if g == nil || seen[g.Kind+"|"+g.ID] {
			return
		}
		seen[g.Kind+"|"+g.ID] = true
		out = append(out, g)
	}
	for _, grp := range s.Skills {
		for _, gem := range grp.Gems {
			add(LookupGem(gem.SkillID))
			if gem.NameSpec != "" {
				add(LookupDescribed(gem.NameSpec))
			}
		}
	}
	for _, id := range s.Nodes {
		add(LookupDescribed(strconv.Itoa(id)))
	}
	for _, it := range s.Items {
		for _, line := range it.Lines {
			line = strings.TrimSpace(line)
			if line == "" || strings.Contains(line, ":") {
				continue
			}
			add(LookupDescribed(line))
		}
	}
	return out
}

func lessonPattern(a, b *GemInfo, j Judgment) (key, outcome string) {
	if a == nil || b == nil {
		return "", ""
	}
	if j.BackedUp && j.MissedAngle == angleCalc {
		return "calc_refute|damage_bonus", outcomeCalcRefute
	}
	if j.BackedUp && j.MissedAngle == angleTypes {
		need := typeNeedKey(a, b)
		if need == "" {
			return "", ""
		}
		return "need_partner:" + need + "|unmet", outcomeTypeConflict
	}
	if j.BackedUp {
		fa, fb := factsOf(a), factsOf(b)
		toks := unmetModResources(fa, fb)
		if len(toks) == 0 {
			toks = unmetModResources(fb, fa)
		}
		if len(toks) == 0 {
			return "", ""
		}
		return "consume_if_able:" + string(toks[0]) + "|unmet", outcomeBlockUncond
	}
	if j.Bridge != nil && j.Interacts {
		fa := factsOf(j.Left)
		for t := range fa.Require {
			return "require:" + string(t) + "|bridge", outcomeChainOK
		}
		for _, t := range unmetModResources(fa, &Facts{Produce: map[token]quoteSpan{}}) {
			return "require:" + string(t) + "|bridge", outcomeChainOK
		}
	}
	return "", ""
}

func typeNeedKey(a, b *GemInfo) string {
	for _, g := range []*GemInfo{a, b} {
		for t := range factsOf(g).NeedPartner {
			return t
		}
	}
	return ""
}

func angleFromOutcome(outcome string) string {
	switch outcome {
	case outcomeBlockUncond:
		return angleResource
	case outcomeTypeConflict:
		return angleTypes
	case outcomeChainOK:
		return angleLink
	case outcomeCalcRefute:
		return angleCalc
	default:
		return angleWording
	}
}

func fillConditionalQuotes(j *Judgment, a, b *GemInfo) {
	if j == nil {
		return
	}
	if strings.TrimSpace(j.QuoteTW) != "" || strings.TrimSpace(j.QuoteEN) != "" {
		return
	}
	q := quoteConditional(factsOf(a))
	if q.EN == "" && q.TW == "" {
		q = quoteConditional(factsOf(b))
	}
	if j.QuoteEN == "" {
		j.QuoteEN = q.EN
	}
	if j.QuoteTW == "" {
		j.QuoteTW = q.TW
	}
}

func FirstConditionalBlock(main *GemInfo) (*GemInfo, Judgment) {
	if main == nil {
		return nil, Judgment{}
	}
	scan := make([]*GemInfo, 0, 256)
	scan = append(scan, allAscendancies()...)
	scan = append(scan, allPassives()...)
	for _, g := range scan {
		if g == nil || g.ID == main.ID {
			continue
		}
		j := JudgePair(g, main)
		if j.Interacts || !j.BackedUp {
			continue
		}
		if j.MissedAngle != angleResource && j.MissedAngle != angleDamage && j.MissedAngle != angleWording {
			continue
		}
		if !strings.Contains(j.ConditionTW, "傷害加成") {
			continue
		}
		if strings.TrimSpace(j.TitleTW) == "" {
			continue
		}
		return g, j
	}
	return nil, Judgment{}
}
