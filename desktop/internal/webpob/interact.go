package webpob

import (
	"regexp"
	"strings"
)

// EffectKind is the concrete outcome the descriptions support, if any.
type EffectKind string

const (
	EffectNone        EffectKind = ""
	EffectDamageBonus EffectKind = "damage_bonus"
	EffectOther       EffectKind = "other"
)

// Judgment is one Agent conclusion about a pair of skills, taken from
// their WebPoB description text (English plus official zh-TW).
type Judgment struct {
	Interacts bool
	Effect    EffectKind
	Left      *GemInfo
	Right     *GemInfo
	QuoteEN   string
	QuoteTW   string
	TitleTW   string
	DetailTW  string
}

var (
	reSentenceEN = regexp.MustCompile(`[^.!?]+[.!?]?`)
	reSentenceTW = regexp.MustCompile(`[^。！？]+[。！？]?`)

	reAddedProjDmgEN  = regexp.MustCompile(`(?i)projectiles?.{0,160}(deal|gain|with).{0,80}(added|additional|extra|more|increased).{0,40}damage`)
	reAddedProjDmgEN2 = regexp.MustCompile(`(?i)(added|additional|extra) .{0,40}damage.{0,80}projectiles?`)
	reAddedProjDmgTW  = regexp.MustCompile(`投射物.{0,80}(附加|額外|更多|增加).{0,20}傷害|(附加|額外).{0,20}傷害.{0,40}投射物`)

	reConsumeInfEN  = regexp.MustCompile(`(?i)consumes? a (fire|cold|lightning) infusion`)
	reConsumeInfTW  = regexp.MustCompile(`消耗一道(火焰|冰冷|閃電)灌注`)
	reGenerateInfEN = regexp.MustCompile(`(?i)(leaves behind a|generate[sd]?).{0,40}(fire|cold|lightning) infusion`)
	reGenerateInfTW = regexp.MustCompile(`留下一道(火焰|冰冷|閃電)灌注`)

	reIgniteCauseEN = regexp.MustCompile(`(?i)\bignites?\b|\bignite\b|causes burning`)
	reIgniteCauseTW = regexp.MustCompile(`點燃`)
	reIgniteUseEN   = regexp.MustCompile(`(?i)ignited (enem|target)`)
	reIgniteUseTW   = regexp.MustCompile(`點燃的(敵人|目標)`)

	reDmgBonusEN = regexp.MustCompile(`(?i)(boosting damage|more damage|increased damage|added .{0,20}damage|extra .{0,20}damage|additional .{0,20}damage|deal significantly more damage)`)
	reDmgBonusTW = regexp.MustCompile(`提高傷害|更多傷害|附加.{0,12}傷害|額外.{0,12}傷害|傷害大幅提升`)
	reDmgStatEN  = regexp.MustCompile(`(?i)\d+%\s+(more|increased|added).{0,24}damage|added .{0,20}damage`)
)

// JudgePair reads both descriptions and decides whether they interact.
// It does not use a list of famous combos or unique-item special cases.
func JudgePair(a, b *GemInfo) Judgment {
	if a == nil || b == nil || a.ID == b.ID {
		return Judgment{}
	}
	if j, ok := judgeSupport(a, b); ok {
		return finishJudgment(j)
	}
	if j, ok := judgeSupport(b, a); ok {
		return finishJudgment(j)
	}
	if j, ok := judgeMechanic(a, b); ok {
		return finishJudgment(j)
	}
	if j, ok := judgeMechanic(b, a); ok {
		return finishJudgment(j)
	}
	return finishJudgment(Judgment{Interacts: false, Left: a, Right: b})
}

func judgeSupport(sup, skill *GemInfo) (Judgment, bool) {
	if sup == nil || skill == nil || !strings.EqualFold(sup.Cat, "support") {
		return Judgment{}, false
	}
	j := Judgment{Left: sup, Right: skill, QuoteEN: firstSentence(sup.Desc), QuoteTW: firstSentence(sup.DescZhTw)}
	if len(sup.ReqTypes) == 0 {
		return j, true
	}
	if supportExcluded(sup, skill) {
		j.Interacts = false
		return j, true
	}
	if !supportMatches(sup, skill) {
		j.Interacts = false
		return j, true
	}
	j.Interacts = true
	j.Effect = effectFromText(sup)
	return j, true
}

func supportMatches(sup, skill *GemInfo) bool {
	for _, req := range sup.ReqTypes {
		if gemHasType(skill, req) {
			return true
		}
	}
	return false
}

func supportExcluded(sup, skill *GemInfo) bool {
	for _, ex := range sup.ExcTypes {
		switch strings.ToLower(ex) {
		case "not", "and", "or":
			continue
		}
		if gemHasType(skill, ex) {
			return true
		}
	}
	return false
}

func judgeMechanic(mod, other *GemInfo) (Judgment, bool) {
	if mod == nil || other == nil {
		return Judgment{}, false
	}
	enSent := sentences(mod.Desc, false)
	twSent := sentences(mod.DescZhTw, true)

	if gemHasType(other, "Projectile") || hasTag(other, "projectile") {
		if qEN, qTW := matchingSentence(enSent, twSent, reAddedProjDmgEN, reAddedProjDmgTW); qEN != "" || qTW != "" {
			if qEN == "" {
				qEN, _ = matchingSentence(enSent, nil, reAddedProjDmgEN2, nil)
			}
			if qEN == "" && reAddedProjDmgEN2.MatchString(mod.Desc) {
				qEN = firstSentence(mod.Desc)
			}
			j := Judgment{
				Interacts: true,
				Effect:    EffectDamageBonus,
				Left:      mod,
				Right:     other,
				QuoteEN:   qEN,
				QuoteTW:   qTW,
			}
			if j.QuoteEN == "" {
				j.QuoteEN = firstSentence(mod.Desc)
			}
			if j.QuoteTW == "" {
				j.QuoteTW = firstSentence(mod.DescZhTw)
			}
			return j, true
		}
	}

	if igniteCause(mod) && igniteUse(other) {
		qEN, qTW := matchingSentence(enSent, twSent, reIgniteCauseEN, reIgniteCauseTW)
		return Judgment{Interacts: true, Effect: EffectOther, Left: mod, Right: other, QuoteEN: qEN, QuoteTW: qTW}, true
	}
	if igniteUse(mod) && igniteCause(other) {
		qEN, qTW := matchingSentence(enSent, twSent, reIgniteUseEN, reIgniteUseTW)
		return Judgment{Interacts: true, Effect: EffectOther, Left: mod, Right: other, QuoteEN: qEN, QuoteTW: qTW}, true
	}

	cMod := infusionConsume(mod)
	gOth := infusionGenerate(other)
	if cMod != "" && cMod == gOth {
		qEN, qTW := matchingSentence(enSent, twSent, reConsumeInfEN, reConsumeInfTW)
		return Judgment{Interacts: true, Effect: EffectOther, Left: mod, Right: other, QuoteEN: qEN, QuoteTW: qTW}, true
	}
	return Judgment{}, false
}

func igniteCause(g *GemInfo) bool {
	if g == nil {
		return false
	}
	if gemHasType(g, "CausesBurning") || hasTag(g, "ignite") {
		return true
	}
	return reIgniteCauseEN.MatchString(g.Desc) || reIgniteCauseTW.MatchString(g.DescZhTw)
}

func igniteUse(g *GemInfo) bool {
	if g == nil {
		return false
	}
	return reIgniteUseEN.MatchString(g.Desc) || reIgniteUseTW.MatchString(g.DescZhTw)
}

func infusionConsume(g *GemInfo) string {
	if g == nil {
		return ""
	}
	if m := reConsumeInfEN.FindStringSubmatch(g.Desc); len(m) == 2 {
		return strings.ToLower(m[1])
	}
	if m := reConsumeInfTW.FindStringSubmatch(g.DescZhTw); len(m) == 2 {
		switch m[1] {
		case "火焰":
			return "fire"
		case "冰冷":
			return "cold"
		case "閃電":
			return "lightning"
		}
	}
	return ""
}

func infusionGenerate(g *GemInfo) string {
	if g == nil {
		return ""
	}
	if gemHasType(g, "GeneratesInfusion") {
		if m := reGenerateInfEN.FindStringSubmatch(g.Desc); len(m) == 3 {
			return strings.ToLower(m[2])
		}
		if m := reGenerateInfTW.FindStringSubmatch(g.DescZhTw); len(m) == 2 {
			switch m[1] {
			case "火焰":
				return "fire"
			case "冰冷":
				return "cold"
			case "閃電":
				return "lightning"
			}
		}
	}
	if m := reGenerateInfEN.FindStringSubmatch(g.Desc); len(m) == 3 {
		return strings.ToLower(m[2])
	}
	return ""
}

func hasTag(g *GemInfo, tag string) bool {
	if g == nil {
		return false
	}
	for _, t := range g.Tags {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}

func effectFromText(g *GemInfo) EffectKind {
	if g == nil {
		return EffectOther
	}
	blob := g.Desc + "\n" + g.DescZhTw + "\n" + strings.Join(g.StatLines, "\n")
	if reDmgBonusEN.MatchString(blob) || reDmgBonusTW.MatchString(blob) || reDmgStatEN.MatchString(blob) {
		return EffectDamageBonus
	}
	return EffectOther
}

func sentences(text string, zh bool) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var out []string
	if zh {
		for _, m := range reSentenceTW.FindAllString(text, -1) {
			m = strings.TrimSpace(m)
			if m != "" {
				out = append(out, m)
			}
		}
		return out
	}
	for _, m := range reSentenceEN.FindAllString(text, -1) {
		m = strings.TrimSpace(m)
		if m != "" {
			out = append(out, m)
		}
	}
	return out
}

func firstSentence(text string) string {
	ss := sentences(text, strings.ContainsAny(text, "。！？"))
	if len(ss) == 0 {
		return strings.TrimSpace(text)
	}
	return ss[0]
}

func matchingSentence(en, tw []string, reEN, reTW *regexp.Regexp) (string, string) {
	var qEN, qTW string
	if reEN != nil {
		for _, s := range en {
			if reEN.MatchString(s) {
				qEN = s
				break
			}
		}
	}
	if reTW != nil {
		for _, s := range tw {
			if reTW.MatchString(s) {
				qTW = s
				break
			}
		}
	}
	return qEN, qTW
}

func finishJudgment(j Judgment) Judgment {
	left := displayNameTW(j.Left)
	right := displayNameTW(j.Right)
	if left == "" || right == "" {
		return j
	}
	if j.QuoteEN == "" && j.Left != nil {
		j.QuoteEN = firstSentence(j.Left.Desc)
	}
	if j.QuoteTW == "" && j.Left != nil {
		j.QuoteTW = firstSentence(j.Left.DescZhTw)
	}
	if j.Interacts {
		effectTW := "其他效果"
		if j.Effect == EffectDamageBonus {
			effectTW = "傷害加成"
		}
		j.TitleTW = "互動：" + left + " × " + right + "　" + effectTW
		j.DetailTW = "Agent 讀技能敘述後判斷兩者互動，效果是" + effectTW + "。" + quoteReason(j)
	} else {
		j.TitleTW = "不互動：" + left + " × " + right
		j.DetailTW = "Agent 讀技能敘述後判斷兩者不互動，因此不連結、不改裝備。" + quoteReason(j) + mismatchHint(j)
	}
	return j
}

func quoteReason(j Judgment) string {
	var b strings.Builder
	if j.Left != nil {
		name := displayNameTW(j.Left)
		if j.QuoteTW != "" {
			b.WriteString(name + "：「" + clipQuote(j.QuoteTW) + "」")
		} else if j.QuoteEN != "" {
			b.WriteString(name + "：「" + clipQuote(j.QuoteEN) + "」")
		}
		if j.Right != nil && strings.TrimSpace(j.Right.DescZhTw) != "" {
			if b.Len() > 0 {
				b.WriteString(" ")
			}
			b.WriteString(displayNameTW(j.Right) + "：「" + clipQuote(firstSentence(j.Right.DescZhTw)) + "」")
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return b.String()
}

func mismatchHint(j Judgment) string {
	if j.Left == nil || j.Right == nil {
		return ""
	}
	sup, skill := j.Left, j.Right
	if !strings.EqualFold(sup.Cat, "support") {
		if strings.EqualFold(skill.Cat, "support") {
			sup, skill = skill, sup
		} else {
			return "兩邊敘述都沒有寫出可套用的條件、觸發或傷害修正。"
		}
	}
	if strings.EqualFold(sup.Cat, "support") && len(sup.ReqTypes) > 0 && !supportMatches(sup, skill) {
		return "輔助條件是" + strings.Join(sup.ReqTypes, "/") + "，但" + displayNameTW(skill) + "的敘述與標籤對不上。"
	}
	return "兩邊敘述都沒有寫出可套用的條件、觸發或傷害修正。"
}

func clipQuote(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'「」`)
	if len([]rune(s)) > 120 {
		r := []rune(s)
		return string(r[:117]) + "…"
	}
	return s
}

func judgmentNote(j Judgment) string {
	if j.TitleTW == "" {
		return ""
	}
	return j.TitleTW + "\n" + j.DetailTW
}

// BestCompanionActive picks an active skill whose description modifies the main skill.
func BestCompanionActive(main *GemInfo) (*GemInfo, Judgment) {
	if main == nil {
		return nil, Judgment{}
	}
	var best *GemInfo
	var bestJ Judgment
	bestScore := 0
	for _, g := range allGems() {
		if g == nil || g.ID == main.ID || !strings.EqualFold(g.Cat, "active") {
			continue
		}
		j := JudgePair(g, main)
		if !j.Interacts {
			continue
		}
		score := 1
		if j.Effect == EffectDamageBonus {
			score = 4
		}
		if score > bestScore {
			bestScore = score
			best = g
			bestJ = j
		}
	}
	return best, bestJ
}

// BestSupportFor picks a support whose description actually applies to main.
func BestSupportFor(main *GemInfo, preferID string) (*GemInfo, Judgment) {
	if main == nil {
		return nil, Judgment{}
	}
	if preferID != "" {
		if g := LookupGem(preferID); g != nil {
			j := JudgePair(g, main)
			if j.Interacts {
				return g, j
			}
		}
	}
	var best *GemInfo
	var bestJ Judgment
	bestScore := 0
	for _, g := range allGems() {
		if g == nil || !strings.EqualFold(g.Cat, "support") {
			continue
		}
		j := JudgePair(g, main)
		if !j.Interacts {
			continue
		}
		score := 1
		if j.Effect == EffectDamageBonus {
			score = 3
		}
		if score > bestScore {
			bestScore = score
			best = g
			bestJ = j
		}
	}
	return best, bestJ
}

// FirstNonInteraction finds a catalog pair that the descriptions do not support.
func FirstNonInteraction(main *GemInfo) (*GemInfo, Judgment) {
	if main == nil {
		return nil, Judgment{}
	}
	prefer := []string{"SupportRapidAttacksPlayer", "SupportConsideredCastingPlayer", "SupportPiercePlayer"}
	for _, id := range prefer {
		g := LookupGem(id)
		if g == nil {
			continue
		}
		j := JudgePair(g, main)
		if !j.Interacts {
			return g, j
		}
	}
	for _, g := range allGems() {
		if g == nil || !strings.EqualFold(g.Cat, "support") {
			continue
		}
		j := JudgePair(g, main)
		if !j.Interacts {
			return g, j
		}
	}
	return nil, Judgment{}
}

func primarySkillID(s Snapshot, goal Goal) string {
	if goal.SkillID != "" && hasSkill(s, goal.SkillID) {
		return goal.SkillID
	}
	if len(s.Skills) == 0 || len(s.Skills[0].Gems) == 0 {
		return ""
	}
	return s.Skills[0].Gems[0].SkillID
}

func appendSkillGroup(s Snapshot, g Gem) Snapshot {
	out := cloneSnap(s)
	out.Skills = append(out.Skills, SkillGroup{Gems: []Gem{g}})
	return out
}

func appendNote(s Snapshot, note string) Snapshot {
	note = strings.TrimSpace(note)
	if note == "" {
		return s
	}
	out := cloneSnap(s)
	if strings.TrimSpace(out.Notes) == "" {
		out.Notes = note
		return out
	}
	if strings.Contains(out.Notes, note) {
		return out
	}
	out.Notes = out.Notes + "\n\n" + note
	return out
}

func gemFromInfo(g *GemInfo) Gem {
	id := g.ID
	for _, alt := range g.AltIDs {
		if strings.HasSuffix(alt, "Player") || strings.HasSuffix(alt, "Support") {
			id = alt
			if strings.Contains(alt, "Player") && !strings.HasPrefix(alt, "Support") {
				break
			}
		}
	}
	name := g.En
	if name == "" {
		name = g.ZhTw
	}
	return Gem{NameSpec: name, SkillID: id, Level: 20, Quality: 0}
}
