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

// Judgment is one Agent conclusion about two described pieces of content,
// taken from WebPoB description text (English plus official zh-TW).
type Judgment struct {
	Interacts     bool
	Effect        EffectKind
	Left          *GemInfo
	Right         *GemInfo
	Bridge        *GemInfo
	QuoteEN       string
	QuoteTW       string
	BridgeQuoteEN string
	BridgeQuoteTW string
	TitleTW       string
	DetailTW      string
	ReusedLesson  bool
	BackedUp      bool
	MissedAngle   string
	ConditionTW   string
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

	reSpellLevelEN = regexp.MustCompile(`(?i)\+\s*\d+\s+to Level of (?:all )?Spell Skills`)
	reSpellLevelTW = regexp.MustCompile(`所有法術技能等級|法術技能等級\s*\+`)
	reSpellDmgEN   = regexp.MustCompile(`(?i)(?:increased|more) Spell Damage|Spell Damage with Spells`)
	reSpellDmgTW   = regexp.MustCompile(`法術傷害提高|增加.{0,16}法術傷害`)
	reSpellCritEN  = regexp.MustCompile(`(?i)trigger.{0,80}critical hit with spells|on critical hit with spells`)
	reSpellCritTW  = regexp.MustCompile(`法術暴擊時觸發`)
	reProjDmgEN    = regexp.MustCompile(`(?i)(?:increased|more) Projectile Damage`)
	reProjDmgTW    = regexp.MustCompile(`投射物傷害提高|增加.{0,16}投射物傷害`)
	reAttackDmgEN  = regexp.MustCompile(`(?i)adds? .{0,80}damage to attacks|(?:increased|more) attack damage|damage with attacks`)
	reAttackDmgTW  = regexp.MustCompile(`攻擊附加.{0,24}傷害|附加.{0,24}傷害至攻擊|攻擊傷害提高|增加.{0,16}攻擊傷害`)
)

// JudgePair reads both descriptions and decides whether they interact.
// Left and right may be skills, supports, items, passives, ascendancy nodes, or runes.
// It does not use a list of famous combos. It examines wording, types,
// resources, and (when present) a local calculation before settling.
func JudgePair(a, b *GemInfo) Judgment {
	return examinePair(a, b, examOpts{})
}

func naiveRelation(a, b *GemInfo) Judgment {
	if a == nil || b == nil || a.ID == b.ID {
		return Judgment{}
	}
	if j, ok := judgeSupport(a, b); ok {
		return j
	}
	if j, ok := judgeSupport(b, a); ok {
		return j
	}
	if j, ok := matchFacts(a, b); ok {
		return j
	}
	if j, ok := matchFacts(b, a); ok {
		return j
	}
	if j, ok := judgeMechanic(a, b); ok {
		return j
	}
	if j, ok := judgeMechanic(b, a); ok {
		return j
	}
	return Judgment{Interacts: false, Left: a, Right: b}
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
	reqs := supportReqTypes(sup)
	if len(reqs) == 0 {
		return false
	}
	and := false
	if sup != nil {
		for _, req := range sup.ReqTypes {
			if strings.EqualFold(strings.TrimSpace(req), "and") {
				and = true
				break
			}
		}
	}
	if and {
		for _, req := range reqs {
			if !gemHasType(skill, req) {
				return false
			}
		}
		return true
	}
	for _, req := range reqs {
		if gemHasType(skill, req) {
			return true
		}
	}
	return false
}

func supportExcluded(sup, skill *GemInfo) bool {
	if sup == nil || skill == nil {
		return false
	}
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

func supportIncompatibleWith(sup, skill *GemInfo) string {
	if sup == nil || skill == nil {
		return ""
	}
	if supportExcluded(sup, skill) {
		return "excludeSkillTypes"
	}
	if len(supportReqTypes(sup)) > 0 && !supportMatches(sup, skill) {
		return "requireSkillTypes"
	}
	return ""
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
			if j.QuoteTW == "" && strings.TrimSpace(mod.DescZhTw) != "" && mod.DescZhTw != mod.Desc {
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

	spell := gemHasType(other, "Spell") || hasTag(other, "spell")
	proj := gemHasType(other, "Projectile") || hasTag(other, "projectile")
	attack := gemHasType(other, "Attack") || hasTag(other, "attack")
	if spell {
		if j, ok := mechanicHit(mod, other, enSent, twSent, reSpellLevelEN, reSpellLevelTW, EffectDamageBonus); ok {
			return j, true
		}
		if j, ok := mechanicHit(mod, other, enSent, twSent, reSpellDmgEN, reSpellDmgTW, EffectDamageBonus); ok {
			return j, true
		}
		if j, ok := mechanicHit(mod, other, enSent, twSent, reSpellCritEN, reSpellCritTW, EffectOther); ok {
			return j, true
		}
	}
	if proj {
		if j, ok := mechanicHit(mod, other, enSent, twSent, reProjDmgEN, reProjDmgTW, EffectDamageBonus); ok {
			return j, true
		}
	}
	if attack {
		if j, ok := mechanicHit(mod, other, enSent, twSent, reAttackDmgEN, reAttackDmgTW, EffectDamageBonus); ok {
			return j, true
		}
	}
	return Judgment{}, false
}

func mechanicHit(mod, other *GemInfo, enSent, twSent []string, reEN, reTW *regexp.Regexp, effect EffectKind) (Judgment, bool) {
	qEN, qTW := matchingSentence(enSent, twSent, reEN, reTW)
	if qEN == "" && qTW == "" {
		return Judgment{}, false
	}
	j := Judgment{
		Interacts: true,
		Effect:    effect,
		Left:      mod,
		Right:     other,
		QuoteEN:   qEN,
		QuoteTW:   qTW,
	}
	if j.QuoteEN == "" {
		j.QuoteEN = firstSentence(mod.Desc)
	}
	if j.QuoteTW == "" && strings.TrimSpace(mod.DescZhTw) != "" && mod.DescZhTw != mod.Desc {
		j.QuoteTW = firstSentence(mod.DescZhTw)
	}
	return j, true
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
	add := func(chunk string) {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			return
		}
		var parts []string
		if zh {
			parts = reSentenceTW.FindAllString(chunk, -1)
		} else {
			parts = reSentenceEN.FindAllString(chunk, -1)
		}
		if len(parts) == 0 {
			out = append(out, chunk)
			return
		}
		for _, m := range parts {
			m = strings.TrimSpace(m)
			if m != "" {
				out = append(out, m)
			}
		}
	}
	if strings.Contains(text, "\n") {
		for _, line := range strings.Split(text, "\n") {
			add(line)
		}
		return out
	}
	add(text)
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
	if j.QuoteEN == "" && j.Left != nil && !j.BackedUp {
		if !j.Interacts {
			if qEN, _ := matchingSentence(sentences(j.Left.Desc, false), nil, reAttackDmgEN, nil); qEN != "" {
				j.QuoteEN = qEN
			}
		}
		if j.QuoteEN == "" {
			j.QuoteEN = firstSentence(j.Left.Desc)
		}
	}
	if j.QuoteTW == "" && !j.BackedUp && j.Left != nil && strings.TrimSpace(j.Left.DescZhTw) != "" && j.Left.DescZhTw != j.Left.Desc {
		j.QuoteTW = firstSentence(j.Left.DescZhTw)
	}
	if j.Interacts {
		effectTW := "其他效果"
		if j.Effect == EffectDamageBonus {
			effectTW = "傷害加成"
		}
		via := ""
		if j.Bridge != nil {
			via = "　經 " + displayNameTW(j.Bridge)
		}
		j.TitleTW = "互動：" + left + " × " + right + via + "　" + effectTW
		if j.Bridge != nil {
			j.DetailTW = "兩邊敘述沒有直接對上。Agent 讀" + kindLabel(j.Bridge) + "「" + displayNameTW(j.Bridge) + "」後判斷可經此中間效果銜接，效果是" + effectTW + "。" + quoteReason(j)
		} else {
			j.DetailTW = "Agent 讀" + pairKindLabel(j.Left, j.Right) + "敘述後判斷兩者互動，效果是" + effectTW + "。" + quoteReason(j)
		}
		if j.ReusedLesson {
			j.DetailTW += "先前已核對過同樣條件的敘述。"
		}
	} else if strings.TrimSpace(j.ConditionTW) != "" {
		j.TitleTW = "不互動：" + left + " × " + right + "　" + j.ConditionTW
		reason := "Agent 讀" + pairKindLabel(j.Left, j.Right) + "敘述後核對條件與資源，判斷不能把傷害加成當已成立。"
		if j.MissedAngle == "calc" {
			reason = "Agent 讀本機計算後判斷數字未支持此傷害加成，因此撤回。敘述判斷當下沒有這筆計算。"
		} else if j.MissedAngle == "types" {
			reason = "Agent 讀" + pairKindLabel(j.Left, j.Right) + "敘述後判斷技能類型衝突，因此不套用。"
		}
		if j.ReusedLesson {
			reason += "先前已核對過同樣條件的敘述。"
		}
		j.DetailTW = reason + quoteReason(j)
	} else {
		j.TitleTW = "不互動：" + left + " × " + right
		j.DetailTW = "Agent 讀" + pairKindLabel(j.Left, j.Right) + "敘述後判斷兩者不互動，因此不連結、不改裝備。" + quoteReason(j) + mismatchHint(j)
	}
	return j
}

func kindLabel(g *GemInfo) string {
	if g == nil {
		return "內容"
	}
	switch g.Kind {
	case KindUnique, KindAffix:
		return "道具"
	case KindPassive:
		return "天賦"
	case KindAscendancy:
		return "昇華"
	case KindRune:
		return "符文"
	case KindSupport:
		return "輔助"
	default:
		if strings.EqualFold(g.Cat, "support") {
			return "輔助"
		}
		return "技能"
	}
}

func pairKindLabel(a, b *GemInfo) string {
	la, lb := kindLabel(a), kindLabel(b)
	if la == lb {
		return "兩邊" + la
	}
	return la + "與" + lb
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
		if j.Bridge != nil {
			bq := strings.TrimSpace(j.BridgeQuoteTW)
			if bq == "" {
				bq = strings.TrimSpace(j.BridgeQuoteEN)
			}
			if bq == "" && strings.TrimSpace(j.Bridge.DescZhTw) != "" && j.Bridge.DescZhTw != j.Bridge.Desc {
				bq = firstSentence(j.Bridge.DescZhTw)
			}
			if bq == "" {
				bq = firstSentence(j.Bridge.Desc)
			}
			if bq != "" {
				if b.Len() > 0 {
					b.WriteString(" ")
				}
				b.WriteString(displayNameTW(j.Bridge) + "：「" + clipQuote(bq) + "」")
			}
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
		if isPersistentBuff(g) {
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
		mf, ff := factsOf(g), factsOf(main)
		for _, m := range mf.Mods {
			if !modAppliesTo(m, ff) {
				continue
			}
			for _, a := range m.Applies {
				if a == "projectile" && hasTypeFact(ff, "projectile") {
					score += 2
				}
			}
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

func canEquipUnique(g *GemInfo) bool {
	if g == nil {
		return false
	}
	switch g.Slot {
	case "Amulet", "Ring 1", "Belt", "Body Armour", "Helmet", "Gloves", "Boots":
		return true
	default:
		return false
	}
}

func scoreJudgment(j Judgment, g *GemInfo) int {
	if !j.Interacts || g == nil {
		return 0
	}
	n := 1
	if j.Effect == EffectDamageBonus {
		n = 4
	}
	if g.Kind == KindUnique && canEquipUnique(g) {
		n += 2
	}
	if g.Cat == "notable" || g.Cat == "keystone" {
		n++
	}
	return n
}

func bestFromCatalog(main *GemInfo, catalog []*GemInfo, allow func(*GemInfo) bool) (*GemInfo, Judgment) {
	if main == nil {
		return nil, Judgment{}
	}
	var best *GemInfo
	var bestJ Judgment
	bestScore := 0
	for _, g := range catalog {
		if g == nil || g.ID == main.ID {
			continue
		}
		if allow != nil && !allow(g) {
			continue
		}
		j := JudgePair(g, main)
		if !j.Interacts {
			continue
		}
		score := scoreJudgment(j, g)
		if score > bestScore {
			bestScore = score
			best = g
			bestJ = j
		}
	}
	return best, bestJ
}

// BestUniqueFor picks an item whose description relates to the main skill.
func BestUniqueFor(main *GemInfo) (*GemInfo, Judgment) {
	return bestFromCatalog(main, allUniques(), canEquipUnique)
}

// BestPassiveFor picks a tree passive whose description relates to the main skill.
func BestPassiveFor(main *GemInfo) (*GemInfo, Judgment) {
	return bestFromCatalog(main, allPassives(), func(g *GemInfo) bool {
		return g != nil && g.NodeID != 0
	})
}

// BestAscendancyFor picks an ascendancy notable matching the goal ascendancy.
func BestAscendancyFor(main *GemInfo, ascendancy string) (*GemInfo, Judgment) {
	return bestFromCatalog(main, allAscendancies(), func(g *GemInfo) bool {
		if g == nil || g.NodeID == 0 {
			return false
		}
		if strings.TrimSpace(ascendancy) == "" {
			return true
		}
		return strings.EqualFold(g.Ascendancy, ascendancy)
	})
}

// FirstNonInteractionItem finds an item/rune/affix the descriptions do not connect to main.
func FirstNonInteractionItem(main *GemInfo) (*GemInfo, Judgment) {
	if main == nil {
		return nil, Judgment{}
	}
	prefer := []string{"Fellflight", "Bonemeld", "Astramentis"}
	for _, id := range prefer {
		g := LookupDescribed(id)
		if g == nil {
			continue
		}
		j := JudgePair(g, main)
		if !j.Interacts && j.TitleTW != "" {
			return g, j
		}
	}
	for _, g := range allUniques() {
		if g == nil {
			continue
		}
		j := JudgePair(g, main)
		if !j.Interacts && j.TitleTW != "" {
			return g, j
		}
	}
	for _, g := range allRunes() {
		if g == nil {
			continue
		}
		j := JudgePair(g, main)
		if !j.Interacts && j.TitleTW != "" {
			return g, j
		}
	}
	return nil, Judgment{}
}

func itemFromDescribed(g *GemInfo) Item {
	slot := g.Slot
	if slot == "" {
		slot = "Amulet"
	}
	lines := g.ItemLines
	if len(lines) == 0 {
		lines = []string{"Rarity: UNIQUE", g.En, g.Base, "--------"}
	}
	return Item{Slot: slot, Lines: append([]string(nil), lines...)}
}

func applyChain(s Snapshot, other, bridge *GemInfo, j Judgment) Snapshot {
	out := s
	if other != nil && strings.EqualFold(other.Cat, "active") {
		g := gemFromInfo(other)
		if g.SkillID != "" && !hasSkill(out, g.SkillID) {
			out = appendSkillGroup(out, g)
		}
	}
	if bridge != nil {
		if bridge.NodeID != 0 && !hasNode(out, bridge.NodeID) {
			out = withNodes(out, []int{bridge.NodeID})
		} else if canEquipUnique(bridge) && !hasDescribedItem(out, bridge) {
			out = upsertItem(out, itemFromDescribed(bridge))
		} else if strings.EqualFold(bridge.Cat, "active") {
			g := gemFromInfo(bridge)
			if g.SkillID != "" && !hasSkill(out, g.SkillID) {
				out = appendSkillGroup(out, g)
			}
		}
	}
	return appendNote(out, judgmentNote(j))
}

func hasDescribedItem(s Snapshot, g *GemInfo) bool {
	if g == nil {
		return true
	}
	needle := strings.TrimSpace(g.En)
	if needle == "" {
		return false
	}
	for _, it := range s.Items {
		if strings.Contains(itemText(it), needle) {
			return true
		}
	}
	return false
}
