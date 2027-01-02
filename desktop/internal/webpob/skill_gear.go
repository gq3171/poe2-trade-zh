package webpob

import (
	"regexp"
	"strings"
)

var (
	reContributesEN = regexp.MustCompile(`(?i)(all|fire|cold|lightning|chaos|physical) damage from hits contributes to ([^.\n]+)`)
	reNoContribEN   = regexp.MustCompile(`(?i)(all|fire|cold|lightning|chaos|physical) damage from hits does not contribute to ([^.\n]+)`)
	reAddsDamageEN  = regexp.MustCompile(`(?i)(?:adds?|added|extra|gain |converted to |as extra ).{0,40}?(lightning|fire|cold|chaos|physical) damage`)
)

// skillGearSynergyWarnings infers trigger/scale needs from equipped skill and
// support descriptions, then checks gear, jewels, passives, and other skills.
// It is a diagnostic, not a completion gate.
func skillGearSynergyWarnings(snap Snapshot) []map[string]any {
	var out []map[string]any
	add := func(reason, skillTw, need, detail string) {
		row := map[string]any{
			"reason":   reason,
			"detailTw": detail,
		}
		if skillTw != "" {
			row["skillTw"] = skillTw
		}
		if need != "" {
			row["need"] = need
		}
		out = append(out, row)
	}
	blob := strings.Join(equippedSourceTexts(snap), "\n")
	contrib := parseAilmentContribution(blob)
	haveHits := hitDamageTypesFromGear(blob)
	skills := enabledDescribedSkills(snap)
	for _, sk := range skills {
		if sk.info == nil {
			continue
		}
		need := factsOf(sk.info)
		have := factsFromOthers(skills, sk, blob)
		addSelfProvidedConditions(have, need)
		unmatched := unmatchedRequires(need, have)
		unmatched = dropSelfCreatedConditions(sk.info, unmatched)
		for _, tok := range unmatched {
			if ailmentAvailableFromHits(tok, sk, skills, haveHits, contrib, need.Cannot[tok]) {
				continue
			}
			label := tokenLabelTW(tok)
			skillTw := displayNameTW(sk.info)
			detail := "技能「" + skillTw + "」的敘述需要" + label + "才能觸發或放大，但目前裝備、珠寶、天賦與其他已啟用技能都沒有能在擊中當下提供" + label + "的來源。"
			detail += usualAilmentHint(tok)
			detail += "請補上真正條件，不要從技能名的傷害類型猜。拿不準就 webpob_research 查該技能公開原文（含 URL），不要只把「沒有來源」寫進筆記。這是診斷。"
			add(synergyConditionReason(sk, tok), skillTw, string(tok), detail)
		}
		for want, q := range need.NeedPartner {
			if hasEnabledPartnerType(skills, sk, want) {
				continue
			}
			skillTw := displayNameTW(sk.info)
			quote := strings.TrimSpace(q.TW)
			if quote == "" {
				quote = strings.TrimSpace(q.EN)
			}
			detail := "技能「" + skillTw + "」需要另一個" + partnerLabelTW(want) + "才能觸發"
			if quote != "" {
				detail += "（「" + clipQuote(quote) + "」）"
			}
			detail += "，但目前沒有已啟用的相符技能。請補上該條件，再 calc。這是診斷。"
			add("missingSkillCondition", skillTw, want, detail)
		}
	}
	for _, w := range wastedGearAffixWarnings(snap) {
		out = append(out, w)
	}
	for _, w := range supportDamageConflictWarnings(snap) {
		out = append(out, w)
	}
	for _, w := range missingSkillPartEnablerWarning(snap) {
		out = append(out, w)
	}
	for _, w := range unfulfilledAilmentBuffWarnings(snap) {
		out = append(out, w)
	}
	return out
}

type describedSkill struct {
	gem  Gem
	info *GemInfo
}

func enabledDescribedSkills(snap Snapshot) []describedSkill {
	var out []describedSkill
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			if info == nil {
				continue
			}
			out = append(out, describedSkill{gem: g, info: info})
		}
	}
	return out
}

func factsFromOthers(skills []describedSkill, self describedSkill, gearBlob string) *Facts {
	have := &Facts{
		Types:       map[string]bool{},
		Produce:     map[token]quoteSpan{},
		Consume:     map[token]quoteSpan{},
		Require:     map[token]quoteSpan{},
		NeedPartner: map[string]quoteSpan{},
		Cannot:      map[token]bool{},
	}
	for _, sk := range skills {
		if sk.info == nil || sameDescribedSkill(sk, self) {
			continue
		}
		f := factsOf(sk.info)
		for t, q := range f.Produce {
			if f.Cannot[t] {
				continue
			}
			have.Produce[t] = q
		}
		for t := range f.Types {
			have.Types[t] = true
		}
	}
	addGearDirectProduce(have, gearBlob)
	return have
}

func addGearDirectProduce(have *Facts, blob string) {
	if have == nil || strings.TrimSpace(blob) == "" {
		return
	}
	low := strings.ToLower(blob)
	q := quoteSpan{EN: blob, TW: blob}
	if containsAny(low, "chance to shock", "inflict shock", "always shock") ||
		(strings.Contains(blob, "感電機率") && !strings.Contains(blob, "作用於") && !strings.Contains(low, "contributes to")) {
		have.Produce[tokShock] = q
	}
	if containsAny(low, "chance to ignite", "inflict ignite") || strings.Contains(blob, "點燃機率") {
		have.Produce[tokIgnite] = q
	}
	if containsAny(low, "chance to freeze", "inflict freeze") || strings.Contains(blob, "冰凍") && strings.Contains(blob, "機率") {
		have.Produce[tokFreeze] = q
	}
	if containsAny(low, "chance to poison", "inflict poison") || strings.Contains(blob, "中毒機率") {
		have.Produce[tokPoison] = q
	}
	if containsAny(low, "chance to bleed", "inflict bleed", "inflict bleeding") ||
		strings.Contains(blob, "流血機率") || strings.Contains(blob, "造成失血") || strings.Contains(blob, "施加失血") {
		have.Produce[tokBleed] = q
	}
	if containsAny(low, "gain a power charge", "gain power charges") || strings.Contains(blob, "獲得暴擊球") {
		have.Produce[tokPowerCharge] = q
	}
}

func sameDescribedSkill(a, b describedSkill) bool {
	if a.info != nil && b.info != nil && a.info.ID != "" && a.info.ID == b.info.ID {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(a.gem.SkillID), strings.TrimSpace(b.gem.SkillID)) &&
		strings.TrimSpace(a.gem.SkillID) != ""
}

func hasEnabledPartnerType(skills []describedSkill, self describedSkill, want string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return true
	}
	for _, sk := range skills {
		if sk.info == nil || sameDescribedSkill(sk, self) {
			continue
		}
		if isSupportGem(sk.gem) {
			continue
		}
		f := factsOf(sk.info)
		if want == "attack" && f.Types["herald"] {
			continue
		}
		if f.Types[want] {
			return true
		}
	}
	return false
}

func partnerLabelTW(want string) string {
	switch strings.ToLower(strings.TrimSpace(want)) {
	case "attack":
		return "非捷攻擊"
	case "spell":
		return "法術"
	case "hit":
		return "擊中"
	default:
		return want
	}
}

func usualAilmentHint(t token) string {
	switch t {
	case tokShock:
		return "預設只有擊中的閃電傷害會累積感電機率；敘述寫「擊中的所有傷害作用於感電機率」或「火焰傷害作用於感電機率」這類例外也算來源。不要把「技能名有電」當成已滿足感電。"
	case tokIgnite:
		return "預設擊中的火焰傷害會累積點燃；看敘述裡的例外。"
	case tokFreeze:
		return "預設擊中的冰冷傷害會累積冰凍／粉碎；看敘述裡的例外。"
	case tokPoison:
		return "預設混沌／物理擊中可造成中毒；看敘述裡的例外。瘟疫之捷要擊殺中毒的敵人。"
	case tokBleed:
		return "失血／流血需要造成失血或流血機率的來源；不要把純火焰擊中或技能名裡的「血」當成已滿足。鮮血之捷要擊殺帶有失血的敵人。"
	default:
		return ""
	}
}

func synergyConditionReason(sk describedSkill, tok token) string {
	id := ""
	if sk.info != nil {
		id = strings.ToLower(strings.TrimSpace(sk.info.ID + " " + sk.info.En + " " + displayNameTW(sk.info)))
	}
	id += " " + strings.ToLower(strings.TrimSpace(sk.gem.SkillID+" "+sk.gem.NameSpec))
	switch {
	case tok == tokShock && (strings.Contains(id, "heraldofthunder") || strings.Contains(id, "herald of thunder") || strings.Contains(id, "閃電之捷")):
		return "heraldOfThunderNoShock"
	case tok == tokBleed && (strings.Contains(id, "heraldofblood") || strings.Contains(id, "herald of blood") || strings.Contains(id, "鮮血之捷")):
		return "heraldOfBloodNoBleed"
	case tok == tokPoison && (strings.Contains(id, "heraldofplague") || strings.Contains(id, "herald of plague") || strings.Contains(id, "瘟疫之捷") ||
		strings.Contains(id, "heraldofchayula") || strings.Contains(id, "herald of chayula") || strings.Contains(id, "夏烏拉之捷")):
		return "heraldOfPlagueNoPoison"
	default:
		return "missingSkillCondition"
	}
}

type dmgKind string

const (
	dmgAll       dmgKind = "all"
	dmgLightning dmgKind = "lightning"
	dmgFire      dmgKind = "fire"
	dmgCold      dmgKind = "cold"
	dmgChaos     dmgKind = "chaos"
	dmgPhysical  dmgKind = "physical"
)

type ailmentContrib struct {
	include map[dmgKind]bool
	exclude map[dmgKind]bool
	allHits bool
}

func defaultContrib(t token) ailmentContrib {
	c := ailmentContrib{include: map[dmgKind]bool{}, exclude: map[dmgKind]bool{}}
	switch t {
	case tokShock:
		c.include[dmgLightning] = true
	case tokIgnite:
		c.include[dmgFire] = true
	case tokFreeze, tokChill:
		c.include[dmgCold] = true
	case tokPoison:
		c.include[dmgChaos] = true
		c.include[dmgPhysical] = true
	case tokBleed:
		// Physical hits do not inherently count as a Blood Loss source.
	}
	return c
}

func parseAilmentContribution(blob string) map[token]ailmentContrib {
	out := map[token]ailmentContrib{}
	apply := func(t token, kind dmgKind, add bool) {
		if t == "" || kind == "" {
			return
		}
		cur, ok := out[t]
		if !ok {
			cur = defaultContrib(t)
		}
		if kind == dmgAll {
			if add {
				cur.allHits = true
			}
		} else if add {
			cur.include[kind] = true
			delete(cur.exclude, kind)
		} else {
			cur.exclude[kind] = true
			delete(cur.include, kind)
			if kind == dmgLightning && t == tokShock {
				delete(cur.include, dmgLightning)
			}
		}
		out[t] = cur
	}
	low := strings.ToLower(blob)
	for _, m := range reContributesEN.FindAllStringSubmatch(low, -1) {
		if len(m) < 3 {
			continue
		}
		kind := parseDmgKind(m[1])
		target, instead := splitInstead(m[2])
		apply(ailmentFromPhrase(target), kind, true)
		if instead != "" {
			apply(ailmentFromPhrase(instead), kind, false)
		}
	}
	for _, m := range reNoContribEN.FindAllStringSubmatch(low, -1) {
		if len(m) < 3 {
			continue
		}
		apply(ailmentFromPhrase(m[2]), parseDmgKind(m[1]), false)
	}
	if strings.Contains(blob, "所有傷害") && (strings.Contains(blob, "感電") || strings.Contains(strings.ToLower(blob), "shock")) {
		apply(tokShock, dmgAll, true)
	}
	if strings.Contains(blob, "火焰傷害") && strings.Contains(blob, "感電") {
		apply(tokShock, dmgFire, true)
	}
	if strings.Contains(blob, "不會") && strings.Contains(blob, "感電") && strings.Contains(blob, "閃電") {
		apply(tokShock, dmgLightning, false)
	}
	return out
}

func splitInstead(s string) (target, instead string) {
	s = strings.TrimSpace(s)
	low := strings.ToLower(s)
	if i := strings.Index(low, "instead of"); i >= 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+len("instead of"):])
	}
	if i := strings.Index(s, "而不是"); i >= 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+len("而不是"):])
	}
	return s, ""
}

func parseDmgKind(s string) dmgKind {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "all":
		return dmgAll
	case "lightning", "閃電":
		return dmgLightning
	case "fire", "火焰":
		return dmgFire
	case "cold", "冰冷", "冰霜":
		return dmgCold
	case "chaos", "混沌":
		return dmgChaos
	case "physical", "物理":
		return dmgPhysical
	default:
		return ""
	}
}

func ailmentFromPhrase(s string) token {
	sl := strings.ToLower(s)
	switch {
	case strings.Contains(sl, "shock") || strings.Contains(s, "感電"):
		return tokShock
	case strings.Contains(sl, "ignite") || strings.Contains(sl, "flammability") || strings.Contains(s, "點燃"):
		return tokIgnite
	case strings.Contains(sl, "freeze") || strings.Contains(s, "冰凍"):
		return tokFreeze
	case strings.Contains(sl, "chill") || strings.Contains(s, "冰緩"):
		return tokChill
	case strings.Contains(sl, "electrocute") || strings.Contains(s, "觸電"):
		return tokElectrocute
	case strings.Contains(sl, "poison") || strings.Contains(s, "中毒"):
		return tokPoison
	case strings.Contains(sl, "bleed") || strings.Contains(sl, "blood loss") || strings.Contains(s, "失血") || strings.Contains(s, "流血"):
		return tokBleed
	default:
		return ""
	}
}

func ailmentAvailableFromHits(t token, self describedSkill, skills []describedSkill, gearHits map[dmgKind]bool, contrib map[token]ailmentContrib, selfCannot bool) bool {
	hits := map[dmgKind]bool{}
	for k, v := range gearHits {
		if v {
			hits[k] = true
		}
	}
	for _, sk := range skills {
		if sk.info == nil || sameDescribedSkill(sk, self) {
			continue
		}
		f := factsOf(sk.info)
		if f.Cannot[t] {
			continue
		}
		if !skillCanHit(f) {
			continue
		}
		for _, k := range skillHitDamageKinds(sk.info, f) {
			hits[k] = true
		}
	}
	rule, ok := contrib[t]
	if !ok {
		rule = defaultContrib(t)
	}
	if selfCannot {
		// The requiring skill cannot supply the ailment itself (e.g. bolts that cannot shock).
	}
	if rule.allHits {
		for _, v := range hits {
			if v {
				return true
			}
		}
	}
	for k := range rule.include {
		if rule.exclude[k] {
			continue
		}
		if k == dmgAll {
			continue
		}
		if hits[k] {
			return true
		}
	}
	return false
}

func skillCanHit(f *Facts) bool {
	if f == nil {
		return false
	}
	return f.Types["hit"] || f.Types["attack"] || f.Types["spell"]
}

func skillHitDamageKinds(g *GemInfo, f *Facts) []dmgKind {
	var out []dmgKind
	add := func(k dmgKind) { out = append(out, k) }
	if f.Types["lightning"] {
		add(dmgLightning)
	}
	if f.Types["fire"] {
		add(dmgFire)
	}
	if f.Types["cold"] {
		add(dmgCold)
	}
	if f.Types["chaos"] {
		add(dmgChaos)
	}
	if f.Types["physical"] {
		add(dmgPhysical)
	}
	blob := strings.ToLower(g.Desc + " " + strings.Join(g.StatLines, " "))
	if strings.Contains(blob, "converted to lightning") || strings.Contains(g.DescZhTw, "轉化為閃電") {
		add(dmgLightning)
	}
	if len(out) == 0 && skillCanHit(f) && !f.Types["herald"] {
		add(dmgPhysical)
	}
	return out
}

func hitDamageTypesFromGear(blob string) map[dmgKind]bool {
	out := map[dmgKind]bool{}
	for _, line := range strings.Split(blob, "\n") {
		low := strings.ToLower(line)
		if strings.Contains(low, "contributes to") || strings.Contains(line, "作用於") || strings.Contains(low, "resistance") || strings.Contains(line, "抗性") {
			continue
		}
		if !containsAny(low, "adds ", "added ", "extra ", "converted to", "gain ") {
			continue
		}
		for _, m := range reAddsDamageEN.FindAllStringSubmatch(low, -1) {
			if len(m) > 1 {
				if k := parseDmgKind(m[1]); k != "" {
					out[k] = true
				}
			}
		}
		if strings.Contains(low, "lightning damage") || strings.Contains(line, "閃電傷害") {
			out[dmgLightning] = true
		}
		if strings.Contains(low, "fire damage") || strings.Contains(line, "火焰傷害") {
			out[dmgFire] = true
		}
		if strings.Contains(low, "cold damage") || strings.Contains(line, "冰冷傷害") {
			out[dmgCold] = true
		}
	}
	return out
}

func equippedSourceTexts(snap Snapshot) []string {
	var out []string
	jewelIDs := map[int]bool{}
	for _, id := range snap.Jewels {
		if id != 0 {
			jewelIDs[id] = true
		}
	}
	for _, it := range snap.Items {
		slot := normalizeEquipmentSlot(it.Slot)
		if slot == "" && !jewelIDs[it.ID] {
			continue
		}
		out = append(out, it.Lines...)
	}
	for _, id := range snap.Nodes {
		n, ok := treeNode(id)
		if !ok {
			continue
		}
		out = append(out, n.st...)
	}
	for _, ov := range snap.NodeOverrides {
		out = append(out, ov.Stats...)
	}
	return out
}

func wastedGearAffixWarnings(snap Snapshot) []map[string]any {
	var out []map[string]any
	hasMinion := false
	hasSpell := false
	hasAttack := false
	for _, sk := range enabledDescribedSkills(snap) {
		if sk.info == nil || isSupportGem(sk.gem) {
			continue
		}
		f := factsOf(sk.info)
		if f.Types["minion"] {
			hasMinion = true
		}
		if f.Types["spell"] && !f.Types["attack"] {
			hasSpell = true
		}
		if f.Types["attack"] {
			hasAttack = true
		}
	}
	if mainSkillLooksAttack(snap) {
		hasAttack = true
	}
	var minionSlots []string
	var attackOnSpell []string
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		slot := itemWindowLabel(it)
		if slot == "" {
			slot = normalizeEquipmentSlot(it.Slot)
		}
		for _, line := range it.Lines {
			low := strings.ToLower(line)
			if !hasMinion && (strings.Contains(low, "minion") || strings.Contains(line, "召喚物")) {
				minionSlots = append(minionSlots, slot)
				break
			}
			if hasSpell && !hasAttack && attackOnlyOffensiveAffix(line) {
				attackOnSpell = append(attackOnSpell, slot)
				break
			}
		}
	}
	if len(minionSlots) > 0 {
		out = append(out, map[string]any{
			"reason":   "wastedGearAffix",
			"detailTw": "目前沒有召喚物技能，但 " + strings.Join(uniqueStrings(minionSlots), "、") + " 寫了召喚物詞綴，對已裝備技能沒有效用。請改成這套技能用得到的詞綴，再 calc。這是診斷。",
		})
	}
	if len(attackOnSpell) > 0 {
		out = append(out, map[string]any{
			"reason":   "wastedGearAffix",
			"detailTw": "這是法術構築，但 " + strings.Join(uniqueStrings(attackOnSpell), "、") + " 寫了攻擊專用進攻詞綴。請改成法術傷害／法術暴擊／施速，再 calc。這是診斷。",
		})
	}
	return out
}

func attackOnlyOffensiveAffix(line string) bool {
	s := strings.TrimSpace(line)
	if s == "" {
		return false
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "spell") || strings.Contains(s, "法術") {
		return false
	}
	if strings.Contains(low, "to attacks") || strings.Contains(low, "attack damage") || strings.Contains(low, "increased attack speed") {
		return true
	}
	if strings.Contains(s, "攻擊傷害") || strings.Contains(s, "攻擊速度") {
		return true
	}
	return false
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// addSelfProvidedConditions counts conditions the skill or support itself produces.
// A support that breaks armour itself is a source of broken armour for its own payoff.
// Conditions the gem says it cannot inflict are not counted.
func addSelfProvidedConditions(have, need *Facts) {
	if have == nil || need == nil {
		return
	}
	if have.Produce == nil {
		have.Produce = map[token]quoteSpan{}
	}
	for t, q := range need.Produce {
		if need.Cannot[t] {
			continue
		}
		if _, ok := have.Produce[t]; !ok {
			have.Produce[t] = q
		}
	}
}

// dropSelfCreatedConditions removes requirements that name an effect the same gem
// creates (for example a support that creates Chilled Ground, or one that culls).
func dropSelfCreatedConditions(info *GemInfo, toks []token) []token {
	if info == nil || len(toks) == 0 {
		return toks
	}
	blob := strings.ToLower(info.Desc + "\n" + info.DescZhTw + "\n" + strings.Join(info.StatLines, "\n"))
	var out []token
	for _, t := range toks {
		if gemCreatesCondition(blob, t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func gemCreatesCondition(blob string, t token) bool {
	name := strings.ReplaceAll(strings.ToLower(string(t)), "_", " ")
	if name == "" {
		return false
	}
	// Creation verbs immediately governing the named effect.
	for _, verb := range []string{"create ", "creates ", "creating ", "generate ", "generates ", "causing it to create ", "leave ", "leaves "} {
		if strings.Contains(blob, verb) && strings.Contains(blob, name) {
			// The phrase itself may be the created effect.
			if strings.Contains(name, "create") || strings.Contains(blob, verb+name) || strings.Contains(name, "ground") {
				return true
			}
		}
	}
	if strings.Contains(name, "chilled ground") || strings.Contains(name, "ground") {
		if strings.Contains(blob, "create") && strings.Contains(blob, "ground") {
			return true
		}
		if strings.Contains(blob, "創造") && strings.Contains(blob, "地面") {
			return true
		}
	}
	if name == "cull" {
		if strings.Contains(blob, "to cull") || strings.Contains(blob, "causing") && strings.Contains(blob, "cull") || strings.Contains(blob, "撲殺") {
			return true
		}
	}
	return false
}
