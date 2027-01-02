package webpob

import (
	"regexp"
	"strings"
	"sync"
)

// token is a described mechanic extracted from text, not a famous combo name.
type token string

const (
	tokShock        token = "shock"
	tokIgnite       token = "ignite"
	tokFreeze       token = "freeze"
	tokChill        token = "chill"
	tokElectrocute  token = "electrocute"
	tokInfFire      token = "infusion_fire"
	tokInfCold      token = "infusion_cold"
	tokInfLight     token = "infusion_lightning"
	tokRemnant      token = "remnant"
	tokExposure     token = "exposure"
	tokBrokenArmour token = "broken_armour"
	tokPowerCharge  token = "power_charge"
	tokBleed        token = "bleed"
	tokPoison       token = "poison"
	tokPin          token = "pin"
	tokBlind        token = "blind"
)

var (
	reReqEnemiesWith    = regexp.MustCompile(`(?i)(?:enemies|enemy|targets|target) with ([a-z][a-z0-9' -]{2,48}?)(?:[.,;:]|$| to | but | causing | making | ,)`)
	reReqAgainst        = regexp.MustCompile(`(?i)(?:against|to) ([a-z][a-z0-9' -]{2,48}?) (?:enem(?:y|ies)|targets?)`)
	reReqIfThere        = regexp.MustCompile(`(?i)if there is a ([a-z]+(?:-[a-z]+)?)`)
	reProduceInflict    = regexp.MustCompile(`(?i)inflicts? ([a-z][a-z0-9' -]{2,40}?)(?: on | when |\.|$|,)`)
	reProduceChance     = regexp.MustCompile(`(?i)chance to (?:inflict |gain |break )?([a-z][a-z0-9' -]{2,40}?)(?: on | when |\.|$|,)`)
	reProduceContrib    = regexp.MustCompile(`(?i)contributes to ([a-z][a-z0-9' -]{2,40})`)
	reProduceBreak      = regexp.MustCompile(`(?i)break(?:s|ing)? ((?:fully )?broken armour|armour)`)
	reProduceCharge     = regexp.MustCompile(`(?i)gain (?:a |an )?((?:power|frenzy|endurance) charges?)`)
	reConsumePhrase     = regexp.MustCompile(`(?i)consumes? (?:a |an |all )?((?:power|frenzy|endurance) charges?|(?:fire|cold|lightning) infusions?|fully broken armour|broken armour)`)
	reConsumeToPayoffEN = regexp.MustCompile(`(?i)consumes?\b.{0,120}\bto\b`)
)

type quoteSpan struct {
	EN string
	TW string
}

type modFact struct {
	Effect      EffectKind
	Applies     []string
	Requires    []token
	Consume     []token
	Conditional bool
	QuoteEN     string
	QuoteTW     string
}

type Facts struct {
	Types          map[string]bool
	Produce        map[token]quoteSpan
	Consume        map[token]quoteSpan
	Require        map[token]quoteSpan
	NeedPartner    map[string]quoteSpan
	Cannot         map[token]bool
	Mods           []modFact
	Channel        bool
	ReservesSpirit bool
	ReservesAll    bool
}

var (
	factsMu    sync.Mutex
	factsCache = map[string]*Facts{}
)

func factsOf(g *GemInfo) *Facts {
	if g == nil {
		return &Facts{}
	}
	key := g.Kind + "|" + g.ID + "|" + g.Desc + "|" + g.DescZhTw
	factsMu.Lock()
	if f, ok := factsCache[key]; ok {
		factsMu.Unlock()
		return f
	}
	factsMu.Unlock()
	f := extractFacts(g)
	factsMu.Lock()
	factsCache[key] = f
	factsMu.Unlock()
	return f
}

func extractFacts(g *GemInfo) *Facts {
	f := &Facts{
		Types:       map[string]bool{},
		Produce:     map[token]quoteSpan{},
		Consume:     map[token]quoteSpan{},
		Require:     map[token]quoteSpan{},
		NeedPartner: map[string]quoteSpan{},
		Cannot:      map[token]bool{},
	}
	if g == nil {
		return f
	}
	addTypes(f, g)
	for _, st := range g.StatLines {
		extractSentence(f, st, "")
	}
	enSent := sentences(g.Desc, false)
	twSent := sentences(g.DescZhTw, true)
	n := len(enSent)
	if len(twSent) > n {
		n = len(twSent)
	}
	for i := 0; i < n; i++ {
		en, tw := "", ""
		if i < len(enSent) {
			en = enSent[i]
		}
		if i < len(twSent) {
			tw = twSent[i]
		}
		extractSentence(f, en, tw)
	}
	if f.Channel {
		f.Types["channel"] = true
	}
	linkConsumeToPayoffMods(f)
	return f
}

// linkConsumeToPayoffMods treats a consume and a damage bonus on the same
// description as one conditional payoff when they name the same skill class
// (spells consume + spell damage). A consume used for something else on the
// same text is left unlinked.
func linkConsumeToPayoffMods(f *Facts) {
	if f == nil || len(f.Consume) == 0 || len(f.Mods) == 0 {
		return
	}
	for i := range f.Mods {
		m := &f.Mods[i]
		if m.Effect != EffectDamageBonus && m.Effect != EffectOther {
			continue
		}
		for tok, cq := range f.Consume {
			already := false
			for _, t := range m.Consume {
				if t == tok {
					already = true
					break
				}
			}
			if already {
				continue
			}
			if !consumePayoffLinked(cq, *m) {
				continue
			}
			m.Consume = appendUniqueToken(m.Consume, tok)
			if m.Effect == EffectDamageBonus {
				m.Conditional = true
			}
		}
	}
}

func consumePayoffLinked(consumeQ quoteSpan, m modFact) bool {
	if strings.TrimSpace(consumeQ.EN) != "" && consumeQ.EN == m.QuoteEN {
		return true
	}
	if strings.TrimSpace(consumeQ.TW) != "" && consumeQ.TW == m.QuoteTW {
		return true
	}
	// "Consumes X to add Lightning damage" already names its own payoff.
	// Do not hang that consume on a sibling "added Fire" / projectile line.
	if consumeSentenceHasOwnPayoff(consumeQ) {
		return false
	}
	consApplies := appliesFromSentence(strings.ToLower(consumeQ.EN), consumeQ.TW)
	return appliesOverlap(consApplies, m.Applies)
}

func consumeSentenceHasOwnPayoff(q quoteSpan) bool {
	if reConsumeToPayoffEN.MatchString(strings.ToLower(q.EN)) {
		return true
	}
	if strings.Contains(q.TW, "消耗") && containsAny(q.TW, "來", "以", "附加") {
		return true
	}
	return false
}

func appliesOverlap(a, b []string) bool {
	for _, x := range a {
		if x == "hit" {
			continue
		}
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

func addTypes(f *Facts, g *GemInfo) {
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || s == "not" || s == "and" || s == "or" {
			return
		}
		f.Types[s] = true
		switch s {
		case "projectilesfromuser", "projectiles":
			f.Types["projectile"] = true
		case "causesburning":
			f.Types["ignite"] = true
		case "generatesinfusion":
			// element filled from sentences
		case "consumesinfusion":
			// element filled from sentences
		case "channelling", "channel", "channeled":
			f.Channel = true
			f.Types["channel"] = true
		case "hasreservation":
			f.ReservesSpirit = true
			f.Types["hasreservation"] = true
		}
	}
	for _, t := range g.Stypes {
		add(t)
	}
	for _, t := range g.Tags {
		add(t)
	}
}

func extractSentence(f *Facts, en, tw string) {
	el, tl := strings.ToLower(en), tw
	q := quoteSpan{EN: strings.TrimSpace(en), TW: strings.TrimSpace(tw)}
	applies := appliesFromSentence(el, tl)

	if containsAny(el, "cannot inflict elemental ailments", "unable to inflict elemental ailments") ||
		strings.Contains(tl, "無法造成元素異常狀態") || strings.Contains(tl, "無法施加元素異常狀態") {
		f.Cannot[tokIgnite] = true
		f.Cannot[tokFreeze] = true
		f.Cannot[tokShock] = true
	}
	if containsAny(el, "cannot inflict shock", "cannot shock", "unable to shock", "unable to inflict shock") ||
		strings.Contains(tl, "無法造成感電") || strings.Contains(tl, "無法施加感電") || strings.Contains(tl, "無法感電") || strings.Contains(tl, "無法再感電") {
		f.Cannot[tokShock] = true
	}
	if containsAny(el, "cannot ignite", "cannot inflict ignite", "unable to ignite", "unable to inflict ignite") ||
		strings.Contains(tl, "無法點燃") || strings.Contains(tl, "無法再點燃") || strings.Contains(tl, "無法造成點燃") || strings.Contains(tl, "無法施加點燃") {
		f.Cannot[tokIgnite] = true
	}
	if containsAny(el, "cannot freeze", "cannot inflict freeze", "unable to freeze", "unable to inflict freeze") ||
		strings.Contains(tl, "無法冰凍") || strings.Contains(tl, "無法再冰凍") || strings.Contains(tl, "無法造成冰凍") || strings.Contains(tl, "無法施加冰凍") {
		f.Cannot[tokFreeze] = true
	}
	if containsAny(el, "cannot bleed", "cannot inflict bleed", "unable to bleed", "unable to inflict bleed") ||
		strings.Contains(tl, "無法流血") || strings.Contains(tl, "無法再流血") || strings.Contains(tl, "無法造成流血") || strings.Contains(tl, "無法施加流血") {
		f.Cannot[tokBleed] = true
	}
	if containsAny(el, "cannot poison", "cannot inflict poison", "unable to poison", "unable to inflict poison") ||
		strings.Contains(tl, "無法中毒") || strings.Contains(tl, "無法再中毒") || strings.Contains(tl, "無法造成中毒") || strings.Contains(tl, "無法施加中毒") {
		f.Cannot[tokPoison] = true
	}

	if containsAny(el, "to shocked enem", "against shocked", "if there is a shocked", "killing shocked") ||
		strings.Contains(tl, "對感電敵人") || strings.Contains(tl, "感電敵人") {
		f.Require[tokShock] = q
	}
	if containsAny(el, "ignited enem", "ignited target", "against ignited") ||
		strings.Contains(tl, "點燃的敵人") || strings.Contains(tl, "點燃的目標") {
		f.Require[tokIgnite] = q
	}
	if containsAny(el, "frozen enem", "against frozen", "to frozen") || strings.Contains(tl, "冰凍的敵人") {
		f.Require[tokFreeze] = q
	}
	if containsAny(el, "poisoned enem", "killing a poisoned", "a poisoned enemy") ||
		strings.Contains(tl, "中毒的敵人") {
		f.Require[tokPoison] = q
	}
	if containsAny(el, "killing an enemy with blood loss", "enemy with blood loss", "enemies with blood loss",
		"killing a bleeding", "bleeding enem") ||
		strings.Contains(tl, "帶有失血") || strings.Contains(tl, "失血的敵人") ||
		strings.Contains(tl, "流血的敵人") || strings.Contains(tl, "對流血") {
		f.Require[tokBleed] = q
	}
	if containsAny(el, "shatter") || strings.Contains(tl, "粉碎") {
		f.Require[tokFreeze] = q
	}

	negated := sentenceNegated(el, tl)
	if !f.Cannot[tokShock] && !negated && (containsAny(el, "inflict shock", "inflicts shock", "chance to shock", "contributes to shock", "boosts your shock", "are shocked") ||
		strings.Contains(tl, "造成感電") || strings.Contains(tl, "貢獻至感電機率") || strings.Contains(tl, "增加感電機率") || strings.Contains(tl, "受到感電") ||
		(strings.Contains(tl, "感電機率") && !strings.Contains(tl, "不會"))) {
		if _, ok := f.Require[tokShock]; !ok || containsAny(el, "contributes to shock", "chance to shock", "inflict shock", "boosts your shock", "are shocked") {
			f.Produce[tokShock] = q
		}
	}
	if !f.Cannot[tokIgnite] && (containsAny(el, "ignites", "inflict ignite", "causes burning") && !containsAny(el, "ignited enem", "ignited target") ||
		(strings.Contains(tl, "點燃") && !strings.Contains(tl, "點燃的"))) {
		if !containsAny(el, "ignited enem", "ignited target") {
			f.Produce[tokIgnite] = q
		}
	}
	if containsAny(el, "inflict freeze", "inflicts freeze") || (strings.Contains(tl, "造成冰凍") && !strings.Contains(tl, "冰凍的")) {
		f.Produce[tokFreeze] = q
	}
	if containsAny(el, "inflict exposure", "inflicts exposure", "elemental exposure") || strings.Contains(tl, "曝曬") {
		f.Produce[tokExposure] = q
	}

	if containsAny(el, "consumes a fire infusion", "consume a fire infusion") || strings.Contains(tl, "消耗一道火焰灌注") {
		f.Consume[tokInfFire] = q
	}
	if containsAny(el, "consumes a cold infusion", "consume a cold infusion") || strings.Contains(tl, "消耗一道冰冷灌注") {
		f.Consume[tokInfCold] = q
	}
	if containsAny(el, "consumes a lightning infusion", "consume a lightning infusion") || strings.Contains(tl, "消耗一道閃電灌注") {
		f.Consume[tokInfLight] = q
	}
	if containsAny(el, "leaves behind a fire infusion", "generate a fire infusion") || strings.Contains(tl, "留下一道火焰灌注") {
		f.Produce[tokInfFire] = q
	}
	if containsAny(el, "leaves behind a cold infusion", "leaving behind a cold infusion") || strings.Contains(tl, "留下一道冰冷灌注") {
		f.Produce[tokInfCold] = q
	}
	if containsAny(el, "leaves behind a lightning infusion") || strings.Contains(tl, "留下一道閃電灌注") {
		f.Produce[tokInfLight] = q
	}

	if containsAny(el, "consume freeze", "consumes freeze", "consume shock", "consumes shock") {
		if strings.Contains(el, "shock") {
			f.Consume[tokShock] = q
		}
		if strings.Contains(el, "ignite") {
			f.Consume[tokIgnite] = q
		}
		if strings.Contains(el, "freeze") {
			f.Consume[tokFreeze] = q
		}
	}

	if containsAny(el, "non-herald attack") || (strings.Contains(tl, "非捷") && strings.Contains(tl, "攻擊")) {
		f.NeedPartner["attack"] = q
	}
	if strings.Contains(el, "attack hit") && containsAny(el, "shocked") {
		f.NeedPartner["attack"] = q
		f.Require[tokShock] = q
	}
	extractGenericTokens(f, en, tw, q)

	var sentReq []token
	if _, ok := f.Require[tokShock]; ok && (containsAny(el, "shocked") || strings.Contains(tl, "感電")) {
		sentReq = append(sentReq, tokShock)
	}
	if _, ok := f.Require[tokIgnite]; ok && (containsAny(el, "ignited") || strings.Contains(tl, "點燃")) {
		sentReq = append(sentReq, tokIgnite)
	}
	if _, ok := f.Require[tokFreeze]; ok && (containsAny(el, "frozen") || strings.Contains(tl, "冰凍")) {
		sentReq = append(sentReq, tokFreeze)
	}
	for t, rq := range f.Require {
		if rq.EN == q.EN || (rq.TW != "" && rq.TW == q.TW) {
			sentReq = appendUniqueToken(sentReq, t)
		}
	}

	mod := modFact{QuoteEN: q.EN, QuoteTW: q.TW, Applies: applies, Requires: sentReq}
	hit := false
	if containsAny(el, "added fire damage", "added lightning damage", "added cold damage", "added chaos damage", "added physical damage", "deal added") ||
		strings.Contains(tl, "附加") && strings.Contains(tl, "傷害") {
		mod.Effect = EffectDamageBonus
		hit = true
	}
	if containsAny(el, "extra lightning damage", "extra fire damage", "extra cold damage", "extra chaos damage", "as extra") ||
		strings.Contains(tl, "額外的閃電傷害") || strings.Contains(tl, "額外的火焰傷害") || strings.Contains(tl, "額外的冰冷傷害") || strings.Contains(tl, "額外閃電傷害") {
		mod.Effect = EffectDamageBonus
		hit = true
	}
	if containsAny(el, "more damage", "increased damage", "significantly more damage", "boosting damage") ||
		strings.Contains(tl, "更多傷害") || strings.Contains(tl, "顯著更多傷害") || strings.Contains(tl, "提高傷害") || strings.Contains(tl, "傷害大幅提升") {
		mod.Effect = EffectDamageBonus
		hit = true
	}
	if containsAny(el, "increased spell damage", "more spell damage") || strings.Contains(tl, "法術傷害") && (strings.Contains(tl, "增加") || strings.Contains(tl, "提高")) {
		mod.Effect = EffectDamageBonus
		mod.Applies = appendUnique(mod.Applies, "spell")
		hit = true
	}
	if containsAny(el, "increased projectile damage", "more projectile damage") || strings.Contains(tl, "投射物傷害") && (strings.Contains(tl, "增加") || strings.Contains(tl, "提高")) {
		mod.Effect = EffectDamageBonus
		mod.Applies = appendUnique(mod.Applies, "projectile")
		hit = true
	}
	if containsAny(el, "increased attack damage", "more attack damage", "damage to attacks") ||
		strings.Contains(tl, "攻擊傷害") && (strings.Contains(tl, "增加") || strings.Contains(tl, "提高") || strings.Contains(tl, "附加")) {
		mod.Effect = EffectDamageBonus
		mod.Applies = appendUnique(mod.Applies, "attack")
		hit = true
	}
	if containsAny(el, "to level of") && strings.Contains(el, "spell skill") || strings.Contains(tl, "法術技能等級") {
		mod.Effect = EffectDamageBonus
		mod.Applies = appendUnique(mod.Applies, "spell")
		hit = true
	}
	if containsAny(el, "ignore") && strings.Contains(el, "resistance") {
		mod.Effect = EffectDamageBonus
		hit = true
		if strings.Contains(el, "lightning") {
			mod.Applies = appendUnique(mod.Applies, "lightning")
		}
		if strings.Contains(el, "fire") {
			mod.Applies = appendUnique(mod.Applies, "fire")
		}
		if strings.Contains(el, "cold") {
			mod.Applies = appendUnique(mod.Applies, "cold")
		}
	}
	if containsAny(el, "non-channelling spell", "non-channeling spell") || strings.Contains(tl, "非引導法術") {
		mod.Applies = appendUnique(mod.Applies, "spell")
		f.Types["nonchannel_spell_buff"] = true
		if !hit {
			mod.Effect = EffectOther
			hit = true
		}
	}
	if containsAny(el, "trigger") && containsAny(el, "spell") {
		mod.Applies = appendUnique(mod.Applies, "spell")
		if !hit {
			mod.Effect = EffectOther
			hit = true
		}
	}
	consumePayoff := (containsAny(el, "consumes a", "consume a") || strings.Contains(tl, "消耗一道")) &&
		!containsAny(el, "your spell", "your non-channelling", "your non-channeling", "spells which", "spells that", "spell skills", "projectiles fired", "to the projectiles", "to attacks")
	if consumePayoff {
		hit = false
	}
	if wordingConditional(el, tl) {
		mod.Conditional = true
	}
	for t, cq := range f.Consume {
		if cq.EN == q.EN || (cq.TW != "" && cq.TW == q.TW) {
			mod.Consume = appendUniqueToken(mod.Consume, t)
		}
	}
	if hit && mod.Effect == EffectDamageBonus && len(mod.Consume) > 0 {
		mod.Conditional = true
	}
	if containsAny(el, "reserves all spirit", "reserve all spirit") || strings.Contains(tl, "保留全部精魂") {
		f.ReservesAll = true
		f.ReservesSpirit = true
	} else if (strings.Contains(el, "spirit") && containsAny(el, "reserv")) || (strings.Contains(tl, "精魂") && strings.Contains(tl, "保留")) {
		f.ReservesSpirit = true
	}
	if hit {
		if len(mod.Applies) == 0 {
			mod.Applies = appliesFromSentence(el, tl)
		}
		f.Mods = append(f.Mods, mod)
	}
}

func wordingConditional(el, tl string) bool {
	return containsAny(el, "if able", "if possible", "if you have", "if you can", "if you are able") ||
		strings.Contains(tl, "如果可以") || strings.Contains(tl, "若可以") ||
		strings.Contains(tl, "可以時") || strings.Contains(tl, "情況許可")
}

func appendUniqueToken(dst []token, v token) []token {
	for _, x := range dst {
		if x == v {
			return dst
		}
	}
	return append(dst, v)
}

func exceptionSentence(el, tl string) bool {
	return sentenceNegated(el, tl) ||
		containsAny(el, "cannot support", "does not support", "preventing them from", "unable to inflict", "but preventing") ||
		strings.Contains(tl, "無法輔助") || strings.Contains(tl, "不會對自身") || strings.Contains(tl, "本身無法")
}

func extractGenericTokens(f *Facts, en, tw string, q quoteSpan) {
	el, tl := strings.ToLower(en), tw
	if strings.TrimSpace(en) == "" && strings.TrimSpace(tw) == "" {
		return
	}
	skipProduce := exceptionSentence(el, tl)
	addReq := func(raw string) {
		// "causing it to create patches of Chilled Ground around Frozen enemies":
		// the captured phrase is what the skill creates, not a condition it needs.
		if createdEffectPhrase(raw) {
			return
		}
		tok := normalizeToken(raw)
		if tok == "" {
			return
		}
		f.Require[tok] = q
	}
	addProd := func(raw string) {
		if skipProduce {
			return
		}
		tok := normalizeToken(raw)
		if tok == "" || f.Cannot[tok] {
			return
		}
		if _, already := f.Require[tok]; already && !containsAny(el, "inflict", "contributes", "chance to", "break", "gain") {
			return
		}
		f.Produce[tok] = q
	}
	addCons := func(raw string) {
		if skipProduce || containsAny(el, "cannot support", "skills that consume") {
			return
		}
		tok := normalizeToken(raw)
		if tok == "" {
			return
		}
		f.Consume[tok] = q
	}

	for _, m := range reReqEnemiesWith.FindAllStringSubmatch(el, -1) {
		if len(m) > 1 {
			addReq(m[1])
		}
	}
	for _, m := range reReqAgainst.FindAllStringSubmatch(el, -1) {
		if len(m) > 1 {
			addReq(m[1])
		}
	}
	for _, m := range reReqIfThere.FindAllStringSubmatch(el, -1) {
		if len(m) > 1 {
			addReq(m[1])
		}
	}
	if !skipProduce {
		for _, m := range reProduceInflict.FindAllStringSubmatch(el, -1) {
			if len(m) > 1 {
				addProd(m[1])
			}
		}
		for _, m := range reProduceChance.FindAllStringSubmatch(el, -1) {
			if len(m) > 1 {
				addProd(m[1])
			}
		}
		for _, m := range reProduceContrib.FindAllStringSubmatch(el, -1) {
			if len(m) > 1 {
				addProd(m[1])
			}
		}
		for _, m := range reProduceBreak.FindAllStringSubmatch(el, -1) {
			if len(m) > 1 {
				addProd(m[1])
			}
		}
		for _, m := range reProduceCharge.FindAllStringSubmatch(el, -1) {
			if len(m) > 1 {
				addProd(m[1])
			}
		}
	}
	if !containsAny(el, "cannot support", "skills which consume", "skills that consume") {
		for _, m := range reConsumePhrase.FindAllStringSubmatchIndex(el, -1) {
			if len(m) < 4 {
				continue
			}
			prefix := strings.ToLower(strings.TrimSpace(el[:m[0]]))
			if len(prefix) > 24 {
				prefix = prefix[len(prefix)-24:]
			}
			if strings.HasSuffix(strings.TrimSpace(prefix), "not already") ||
				strings.HasSuffix(strings.TrimSpace(prefix), "do not already") ||
				strings.HasSuffix(strings.TrimSpace(prefix), "don't already") {
				continue
			}
			raw := el[m[2]:m[3]]
			addCons(raw)
		}
	}

	if strings.Contains(tl, "完全破甲") || strings.Contains(tl, "護甲遭破壞") || strings.Contains(tl, "破甲的敵人") || strings.Contains(tl, "對完全破甲") {
		addReq("fully broken armour")
	}
	if !skipProduce && (strings.Contains(tl, "破壞的護甲") || strings.Contains(tl, "破壞護甲") || (strings.Contains(tl, "破甲") && (strings.Contains(tl, "造成") || strings.Contains(tl, "擊中")))) {
		if !strings.Contains(tl, "不會") && !strings.Contains(el, "preventing") {
			addProd("broken armour")
		}
	}
	if strings.Contains(tl, "暴擊球") {
		if strings.Contains(tl, "消耗") {
			addCons("power charge")
		}
		if !skipProduce && (strings.Contains(tl, "獲得") || strings.Contains(tl, "產生")) {
			addProd("power charge")
		}
	}
	if strings.Contains(tl, "流血的敵人") || strings.Contains(tl, "對流血") ||
		strings.Contains(tl, "帶有失血") || strings.Contains(tl, "失血的敵人") {
		addReq("bleeding")
	}
	if containsAny(el, "blood loss") && containsAny(el, "killing", "enemy with", "enemies with") {
		addReq("blood loss")
	}
	if !skipProduce && (strings.Contains(tl, "造成流血") || strings.Contains(tl, "施加流血") ||
		strings.Contains(tl, "造成失血") || strings.Contains(tl, "施加失血")) &&
		!strings.Contains(tl, "加劇") && !containsAny(el, "aggravate") {
		addProd("bleeding")
	}
}

// createdEffectPhrase reports whether a regex capture after "to"/"against" is an
// effect the skill produces ("create ...", "causing ... to deal ...") rather than
// a state the target must already be in.
func createdEffectPhrase(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return false
	}
	first := strings.Fields(s)
	if len(first) == 0 {
		return false
	}
	// Only creation verbs. Captures such as "deal more damage to frozen" still name
	// a real target state later in the phrase and must stay requirements.
	switch first[0] {
	case "create", "creates", "creating", "generate", "generates":
		return true
	}
	return strings.Contains(s, " create ") || strings.HasPrefix(s, "create")
}

func normalizeToken(raw string) token {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.Trim(s, " .,;:'\"")
	for _, p := range []string{"a ", "an ", "the ", "your ", "all "} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.Index(s, " on "); i > 0 {
		s = s[:i]
	}
	if i := strings.Index(s, " from "); i > 0 {
		s = s[:i]
	}
	if i := strings.Index(s, " per "); i > 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if strings.Contains(s, "consume") || strings.Contains(s, "already") {
		return ""
	}
	syn := map[string]token{
		"shock": tokShock, "shocked": tokShock, "shock chance": tokShock, "shock chance.": tokShock,
		"ignite": tokIgnite, "ignited": tokIgnite, "ignites": tokIgnite, "burning": tokIgnite,
		"freeze": tokFreeze, "frozen": tokFreeze, "freezes": tokFreeze,
		"chill": tokChill, "chilled": tokChill,
		"electrocute": tokElectrocute, "electrocuted": tokElectrocute, "electrocution": tokElectrocute, "electrocution buildup": tokElectrocute,
		"fire infusion": tokInfFire, "a fire infusion": tokInfFire,
		"cold infusion": tokInfCold, "a cold infusion": tokInfCold,
		"lightning infusion": tokInfLight, "a lightning infusion": tokInfLight,
		"exposure": tokExposure, "elemental exposure": tokExposure,
		"remnant": tokRemnant, "remnants": tokRemnant,
		"fully broken armour": tokBrokenArmour, "broken armour": tokBrokenArmour, "armour": tokBrokenArmour,
		"power charge": tokPowerCharge, "power charges": tokPowerCharge,
		"bleed": tokBleed, "bleeding": tokBleed, "blood loss": tokBleed, "blood-loss": tokBleed,
		"poison": tokPoison, "poisoned": tokPoison,
		"pin": tokPin, "pinned": tokPin,
		"blind": tokBlind, "blinded": tokBlind,
	}
	if t, ok := syn[s]; ok {
		return t
	}
	s = strings.TrimSuffix(s, " chance")
	s = strings.TrimSuffix(s, " buildup")
	s = strings.TrimSuffix(s, " magnitude")
	s = strings.TrimSuffix(s, " enemies")
	s = strings.TrimSuffix(s, " enemy")
	if t, ok := syn[s]; ok {
		return t
	}
	if isStopToken(s) {
		return ""
	}
	if len(s) < 3 || len(s) > 48 {
		return ""
	}
	return token(strings.ReplaceAll(s, " ", "_"))
}

func isStopToken(s string) bool {
	stop := map[string]bool{
		"nearby": true, "all": true, "other": true, "surrounding": true, "additional": true,
		"many": true, "more": true, "less": true, "damage": true, "hit": true, "hits": true,
		"skill": true, "skills": true, "you": true, "your": true, "them": true, "area": true,
		"spell": true, "spells": true, "attack": true, "attacks": true, "projectile": true,
		"projectiles": true, "target": true, "targets": true, "enemy": true, "enemies": true,
		"those": true, "these": true, "that": true, "this": true, "close": true, "far": true,
		"random": true, "same": true, "supported": true, "use": true, "used": true, "deal": true,
		"physical": true, "elemental": true, "maximum": true, "missing": true, "portion": true,
		"cone": true, "front": true, "down": true, "lightning": true, "fire": true, "cold": true,
	}
	if stop[s] {
		return true
	}
	for _, w := range strings.Fields(s) {
		if stop[w] {
			return true
		}
	}
	return false
}

func appliesFromSentence(el, tl string) []string {
	var out []string
	if strings.Contains(el, "projectile") || strings.Contains(tl, "投射物") {
		out = appendUnique(out, "projectile")
	}
	if strings.Contains(el, "non-channelling spell") || strings.Contains(el, "spell skill") || strings.Contains(el, "spells") || strings.Contains(tl, "法術") {
		out = appendUnique(out, "spell")
	}
	if strings.Contains(el, "attack") || strings.Contains(tl, "攻擊") {
		out = appendUnique(out, "attack")
	}
	if strings.Contains(el, "hit") || strings.Contains(tl, "擊中") {
		out = appendUnique(out, "hit")
	}
	if strings.Contains(el, "lightning") || strings.Contains(tl, "閃電") {
		out = appendUnique(out, "lightning")
	}
	return out
}

func sentenceNegated(el, tl string) bool {
	return containsAny(el, "does not contribute", "do not contribute", "cannot inflict", "does not inflict", "will not inflict") ||
		strings.Contains(tl, "不會作用於") || strings.Contains(tl, "無法造成") || strings.Contains(tl, "無法施加") ||
		strings.Contains(tl, "不會作用")
}

func containsAny(s string, parts ...string) bool {
	for _, p := range parts {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

func appendUnique(dst []string, v string) []string {
	for _, x := range dst {
		if x == v {
			return dst
		}
	}
	return append(dst, v)
}

func hasTypeFact(f *Facts, want string) bool {
	if f == nil {
		return false
	}
	return f.Types[strings.ToLower(want)]
}

func modAppliesTo(m modFact, f *Facts) bool {
	if f == nil {
		return false
	}
	for _, t := range m.Requires {
		if _, ok := f.Produce[t]; !ok {
			return false
		}
	}
	if len(m.Applies) == 0 {
		return false
	}
	for _, a := range m.Applies {
		if f.Types[a] {
			if a == "spell" && f.Channel && containsAny(strings.ToLower(m.QuoteEN+" "+m.QuoteTW), "non-channelling", "non-channeling", "非引導") {
				return false
			}
			return true
		}
	}
	return false
}

func attackOnlyMod(m modFact) bool {
	hasAtk, hasOther := false, false
	for _, a := range m.Applies {
		if a == "attack" {
			hasAtk = true
		} else if a != "hit" && a != "lightning" && a != "fire" && a != "cold" {
			hasOther = true
		}
	}
	return hasAtk && !hasOther
}

// matchFacts decides a direct relation from extracted description facts.
func matchFacts(left, right *GemInfo) (Judgment, bool) {
	if left == nil || right == nil {
		return Judgment{}, false
	}
	fl, fr := factsOf(left), factsOf(right)
	j := Judgment{Left: left, Right: right}
	if !partnerTypesOK(fl, fr) {
		return Judgment{}, false
	}

	for tok, q := range fl.Consume {
		if fr.Cannot[tok] {
			continue
		}
		if pq, ok := fr.Produce[tok]; ok {
			j.Interacts = true
			j.Effect = EffectOther
			j.QuoteEN = firstNonEmpty(q.EN, pq.EN)
			j.QuoteTW = firstNonEmpty(q.TW, pq.TW)
			if effectFromText(left) == EffectDamageBonus || effectFromText(right) == EffectDamageBonus {
				j.Effect = EffectDamageBonus
			}
			return j, true
		}
	}
	for tok, q := range fl.Require {
		if fr.Cannot[tok] {
			continue
		}
		if pq, ok := fr.Produce[tok]; ok {
			j.Interacts = true
			j.Effect = EffectOther
			j.QuoteEN = firstNonEmpty(q.EN, pq.EN)
			j.QuoteTW = firstNonEmpty(q.TW, pq.TW)
			for _, m := range fl.Mods {
				if m.Effect == EffectDamageBonus {
					j.Effect = EffectDamageBonus
					if m.QuoteTW != "" {
						j.QuoteTW = m.QuoteTW
					}
					if m.QuoteEN != "" {
						j.QuoteEN = m.QuoteEN
					}
				}
			}
			return j, true
		}
	}
	for _, m := range fl.Mods {
		if !modAppliesTo(m, fr) {
			continue
		}
		if attackOnlyMod(m) && !hasTypeFact(fr, "attack") {
			continue
		}
		j.Interacts = true
		j.Effect = m.Effect
		if j.Effect == EffectNone {
			j.Effect = EffectOther
		}
		j.QuoteEN = m.QuoteEN
		j.QuoteTW = m.QuoteTW
		return j, true
	}
	return Judgment{}, false
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func partnerTypesOK(need, have *Facts) bool {
	if need == nil || have == nil {
		return true
	}
	for t := range need.NeedPartner {
		if !have.Types[t] {
			return false
		}
	}
	return true
}

func unmatchedRequireOnly(need, have *Facts) []token {
	return unmatchedFrom(need, have, false)
}

func unmatchedRequires(need, have *Facts) []token {
	return unmatchedFrom(need, have, true)
}

func unmatchedFrom(need, have *Facts, includeConsume bool) []token {
	var out []token
	if need == nil || have == nil {
		return nil
	}
	seen := map[token]bool{}
	check := func(t token) {
		if seen[t] {
			return
		}
		seen[t] = true
		if have.Cannot[t] {
			out = append(out, t)
			return
		}
		if _, ok := have.Produce[t]; ok {
			return
		}
		out = append(out, t)
	}
	for t := range need.Require {
		check(t)
	}
	if includeConsume {
		for t := range need.Consume {
			check(t)
		}
	}
	return out
}

func producesFor(c, target *GemInfo, t token) bool {
	fc, ft := factsOf(c), factsOf(target)
	if fc.Cannot[t] {
		return false
	}
	pq, ok := fc.Produce[t]
	if !ok {
		return false
	}
	qblob := strings.ToLower(pq.EN + " " + pq.TW)
	if strings.Contains(qblob, "electrocute") || strings.Contains(pq.TW, "觸電") {
		return hasTypeFact(ft, "electrocute")
	}
	if strings.Contains(qblob, "hit") || strings.Contains(pq.TW, "擊中") {
		return hasTypeFact(ft, "hit")
	}
	if strings.Contains(qblob, "attack") || strings.Contains(pq.TW, "攻擊") {
		return hasTypeFact(ft, "attack")
	}
	if strings.Contains(qblob, "spell") || strings.Contains(pq.TW, "法術") {
		return hasTypeFact(ft, "spell")
	}
	return true
}

func withProduce(base, extra *Facts) *Facts {
	if base == nil {
		base = &Facts{Produce: map[token]quoteSpan{}}
	}
	out := *base
	out.Produce = map[token]quoteSpan{}
	for k, v := range base.Produce {
		out.Produce[k] = v
	}
	if extra != nil {
		for k, v := range extra.Produce {
			out.Produce[k] = v
		}
	}
	return &out
}

func isPersistentBuff(g *GemInfo) bool {
	if g == nil {
		return false
	}
	f := factsOf(g)
	if f.Types["persistent"] || f.Types["buff"] && f.Types["hasreservation"] {
		return true
	}
	el := strings.ToLower(g.Desc)
	return strings.Contains(el, "while active") || strings.Contains(g.DescZhTw, "啟動時")
}

func allDescribed() []*GemInfo {
	var out []*GemInfo
	out = append(out, allGems()...)
	out = append(out, allUniques()...)
	out = append(out, allPassives()...)
	out = append(out, allAscendancies()...)
	out = append(out, allRunes()...)
	return out
}

var (
	prodOnce  sync.Once
	producers map[token][]*GemInfo
)

func producerIndex() map[token][]*GemInfo {
	prodOnce.Do(func() {
		producers = map[token][]*GemInfo{}
		for _, g := range allDescribed() {
			if g == nil {
				continue
			}
			f := factsOf(g)
			for t := range f.Produce {
				producers[t] = append(producers[t], g)
			}
		}
	})
	return producers
}

func scoreBridge(c *GemInfo, ascendancy string) int {
	if c == nil {
		return 0
	}
	n := 1
	if c.Kind == KindAscendancy {
		n += 3
	}
	if ascendancy != "" && strings.EqualFold(c.Ascendancy, ascendancy) {
		n += 4
	}
	if c.Cat == "notable" || c.Cat == "keystone" {
		n++
	}
	return n
}

func chainEffect(need *GemInfo) EffectKind {
	if need == nil {
		return EffectOther
	}
	for _, m := range factsOf(need).Mods {
		if m.Effect == EffectDamageBonus {
			return EffectDamageBonus
		}
	}
	return effectFromText(need)
}

func makeChainJudgment(need, target, bridge *GemInfo, tok token) Judgment {
	fn, fb := factsOf(need), factsOf(bridge)
	q := fn.Require[tok]
	if q.EN == "" && q.TW == "" {
		q = fn.Consume[tok]
	}
	for _, m := range fn.Mods {
		if m.Effect == EffectDamageBonus {
			if m.QuoteTW != "" || m.QuoteEN != "" {
				q.EN = firstNonEmpty(m.QuoteEN, q.EN)
				q.TW = firstNonEmpty(m.QuoteTW, q.TW)
			}
			break
		}
	}
	pq := fb.Produce[tok]
	j := Judgment{
		Interacts:     true,
		Effect:        chainEffect(need),
		Left:          need,
		Right:         target,
		Bridge:        bridge,
		QuoteEN:       q.EN,
		QuoteTW:       q.TW,
		BridgeQuoteEN: pq.EN,
		BridgeQuoteTW: pq.TW,
	}
	return finishJudgment(j)
}

// FindBridge looks for a third described piece that produces what one side
// requires, so a pair with no direct relation can still connect.
func FindBridge(a, b *GemInfo) (*GemInfo, Judgment, bool) {
	return findBridgePref(a, b, "")
}

func findBridgePref(a, b *GemInfo, ascendancy string) (*GemInfo, Judgment, bool) {
	if a == nil || b == nil {
		return nil, Judgment{}, false
	}
	if br, j, ok := searchBridge(a, b, ascendancy); ok {
		return br, j, true
	}
	return searchBridge(b, a, ascendancy)
}

func unmetModResources(need, have *Facts) []token {
	var out []token
	if need == nil {
		return nil
	}
	for _, m := range need.Mods {
		if !m.Conditional {
			continue
		}
		for _, t := range m.Consume {
			if have != nil {
				if _, ok := have.Produce[t]; ok {
					continue
				}
			}
			out = appendUniqueToken(out, t)
		}
	}
	return out
}

func tokenLabelTW(t token) string {
	switch t {
	case tokPowerCharge:
		return "暴擊球"
	case tokBrokenArmour:
		return "完全破甲"
	case tokShock:
		return "感電"
	case tokIgnite:
		return "點燃"
	case tokFreeze:
		return "冰凍"
	case tokChill:
		return "冰緩"
	case tokElectrocute:
		return "觸電"
	case tokInfFire:
		return "火焰灌注"
	case tokInfCold:
		return "冰冷灌注"
	case tokInfLight:
		return "閃電灌注"
	case tokBleed:
		return "失血／流血"
	case tokPoison:
		return "中毒"
	default:
		s := strings.ReplaceAll(string(t), "_", " ")
		if s == "" {
			return "條件"
		}
		return s
	}
}

func searchBridge(need, target *GemInfo, ascendancy string) (*GemInfo, Judgment, bool) {
	fn, ft := factsOf(need), factsOf(target)
	if !partnerTypesOK(fn, ft) {
		return nil, Judgment{}, false
	}
	needTok := unmatchedRequireOnly(fn, ft)
	for _, t := range unmetModResources(fn, ft) {
		needTok = appendUniqueToken(needTok, t)
	}
	if len(needTok) == 0 {
		return nil, Judgment{}, false
	}
	idx := producerIndex()
	var best *GemInfo
	var bestTok token
	bestScore := 0
	for _, tok := range needTok {
		for _, c := range idx[tok] {
			if c == nil || c.ID == need.ID || c.ID == target.ID {
				continue
			}
			if !producesFor(c, target, tok) {
				continue
			}
			merged := withProduce(ft, factsOf(c))
			if len(unmatchedRequires(fn, merged)) > 0 {
				continue
			}
			if !partnerTypesOK(fn, ft) {
				continue
			}
			score := scoreBridge(c, ascendancy)
			if score > bestScore {
				bestScore = score
				best = c
				bestTok = tok
			}
		}
	}
	if best == nil {
		return nil, Judgment{}, false
	}
	return best, makeChainJudgment(need, target, best, bestTok), true
}

// BestPersistentModifier picks a persistent skill whose text modifies main
// (for example extra lightning on non-channelling spells).
func BestPersistentModifier(main *GemInfo) (*GemInfo, Judgment) {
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
		if !isPersistentBuff(g) {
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

// BestChainFor finds a described pair that needs a third piece to connect.
func BestChainFor(main *GemInfo, ascendancy string) (other, bridge *GemInfo, j Judgment) {
	if main == nil {
		return nil, nil, Judgment{}
	}
	bestScore := 0
	for _, g := range allGems() {
		if g == nil || g.ID == main.ID || !strings.EqualFold(g.Cat, "active") {
			continue
		}
		if JudgePair(g, main).Interacts {
			continue
		}
		br, cj, ok := findBridgePref(g, main, ascendancy)
		if !ok {
			continue
		}
		score := 1
		if cj.Effect == EffectDamageBonus {
			score = 4
		}
		score += scoreBridge(br, ascendancy)
		if score > bestScore {
			bestScore = score
			other, bridge, j = g, br, cj
		}
	}
	return other, bridge, j
}

// FirstRejectedChain is a pair that still fails after searching for a bridge.
func FirstRejectedChain(main *GemInfo) (*GemInfo, Judgment) {
	if main == nil {
		return nil, Judgment{}
	}
	var typed, leftover *GemInfo
	for _, g := range allGems() {
		if g == nil || !strings.EqualFold(g.Cat, "active") || g.ID == main.ID {
			continue
		}
		if JudgePair(g, main).Interacts {
			continue
		}
		fg, fm := factsOf(g), factsOf(main)
		if !partnerTypesOK(fg, fm) {
			if typed == nil {
				typed = g
			}
			continue
		}
		if len(unmatchedRequireOnly(fg, fm)) == 0 {
			continue
		}
		if _, _, ok := FindBridge(g, main); ok {
			continue
		}
		if leftover == nil {
			leftover = g
		}
	}
	if typed != nil {
		return typed, rejectChainJudgment(typed, main)
	}
	if leftover != nil {
		return leftover, rejectChainJudgment(leftover, main)
	}
	return nil, Judgment{}
}

func rejectChainJudgment(a, b *GemInfo) Judgment {
	j := finishJudgment(Judgment{Interacts: false, Left: a, Right: b})
	left, right := displayNameTW(a), displayNameTW(b)
	j.TitleTW = "不互動：" + left + " × " + right + "　中間效果無法銜接"
	hint := "兩邊敘述沒有直接對上，也找不到能同時滿足條件與標籤的中間效果。"
	if a != nil && b != nil && !partnerTypesOK(factsOf(a), factsOf(b)) {
		need := "攻擊"
		for t := range factsOf(a).NeedPartner {
			switch t {
			case "attack":
				need = "攻擊"
			case "spell":
				need = "法術"
			default:
				need = t
			}
			break
		}
		hint = "即使有中間效果可提供所需狀態，" + left + "仍要求" + need + "擊中，而" + right + "不是" + need + "。"
	} else if a != nil && b != nil {
		if leftover := unmatchedRequires(factsOf(a), factsOf(b)); len(leftover) > 0 {
			hint = "兩邊敘述沒有直接對上，目錄裡也沒有能補上所需條件的中間效果。"
		}
	}
	j.DetailTW = "Agent 讀" + pairKindLabel(a, b) + "敘述後判斷無法經中間效果銜接。" + quoteReason(j) + hint
	return j
}
