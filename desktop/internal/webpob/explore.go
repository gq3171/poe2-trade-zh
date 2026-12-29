package webpob

import (
	"strings"
)

const maxExploreRounds = 6

// ExploreReport is the Agent's internal search, not shown as options to the user.
type ExploreReport struct {
	Rounds      int
	Rejected    int
	ReasonTW    string
	KeptKind    ChangeKind
	LocalMods   int
	NewAttempts int
}

type requestPins struct {
	class bool
	skill bool
}

func pinsFromRequest(request string) requestPins {
	orig := strings.TrimSpace(tradify(request))
	raw := strings.ToLower(orig)
	p := requestPins{
		class: hasClassRecipeKeyword(orig, raw),
		skill: findSkillInGoal(orig) != nil,
	}
	if _, ok := playstyleGoal(orig, raw); ok {
		p.class = true
	}
	return p
}

func copyGoal(g Goal) Goal {
	out := g
	out.Tree = append([]int(nil), g.Tree...)
	out.ExtraTree = append([]int(nil), g.ExtraTree...)
	return out
}

func setGoalSupport(g *Goal, info *GemInfo) {
	if info == nil {
		return
	}
	g.SupportName = info.En
	if strings.TrimSpace(g.SupportName) == "" {
		g.SupportName = info.ID
	}
	g.SupportTW = displayNameTW(info)
	g.SupportID = playerSkillID(info)
	if g.SupportID == "" {
		g.SupportID = info.ID
	}
}

func rankedSupports(main *GemInfo, limit int) []*GemInfo {
	if main == nil || limit <= 0 {
		return nil
	}
	type row struct {
		g     *GemInfo
		score int
	}
	var rows []row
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
		rows = append(rows, row{g, score})
	}
	for i := 0; i < len(rows); i++ {
		best := i
		for j := i + 1; j < len(rows); j++ {
			if rows[j].score > rows[best].score {
				best = j
			}
		}
		rows[i], rows[best] = rows[best], rows[i]
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	out := make([]*GemInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.g)
	}
	return out
}

func exploreCandidates(goal Goal, pins requestPins) []Goal {
	out := []Goal{copyGoal(goal)}
	seen := map[string]bool{candidateKey(goal): true}
	add := func(g Goal) {
		k := candidateKey(g)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, g)
	}

	if goal.ExtraItem.Slot != "" {
		g := copyGoal(goal)
		g.ExtraItem = Item{}
		add(g)
	}

	main := LookupGem(goal.SkillID)
	for i, sup := range rankedSupports(main, 3) {
		id := playerSkillID(sup)
		if id == "" {
			id = sup.ID
		}
		g := copyGoal(goal)
		if i == 0 {
			setGoalSupport(&g, sup)
		} else {
			g.ExtraSupport = gemFromInfo(sup)
		}
		add(g)
	}

	if !pins.skill && goal.ClassName == "Sorceress" {
		if sk := LookupGem("LightningConduitPlayer"); sk != nil && playerSkillID(sk) != goal.SkillID {
			g := copyGoal(goal)
			g.SkillName = sk.En
			g.SkillTW = displayNameTW(sk)
			g.SkillID = playerSkillID(sk)
			add(g)
		}
	}
	if !pins.class {
		for _, alt := range []Goal{sorceressGoal(), monkGoal(), mercenaryGoal(), witchGoal()} {
			if alt.ClassName != goal.ClassName {
				add(alt)
			}
		}
	}
	if len(out) == 1 {
		g := copyGoal(goal)
		g.ExtraItem = Item{}
		g.ExtraSupport = Gem{}
		add(g)
	}
	if len(out) > maxExploreRounds {
		out = out[:maxExploreRounds]
	}
	return out
}

func candidateKey(g Goal) string {
	return g.ClassName + "|" + g.Ascendancy + "|" + g.SkillID + "|" + g.SupportID + "|" + g.ExtraSupport.SkillID + "|" + g.ExtraItem.Slot
}

func itemLooksUnique(it Item) bool {
	for _, line := range it.Lines {
		if strings.HasPrefix(strings.TrimSpace(line), "Rarity: UNIQUE") {
			return true
		}
	}
	return false
}

func describedItemInteracts(it Item, main *GemInfo) bool {
	if main == nil {
		return false
	}
	for _, line := range it.Lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "--------") || strings.HasPrefix(line, "Rarity:") {
			continue
		}
		if g := LookupDescribed(line); g != nil {
			return JudgePair(g, main).Interacts
		}
		if g := LookupGem(line); g != nil {
			return JudgePair(g, main).Interacts
		}
	}
	return false
}

func scoreAttempt(snap Snapshot, want Goal, pins requestPins) (score int, fail string) {
	if pins.class && want.ClassName != "" && snap.ClassName != want.ClassName {
		return -1000, "wrong class"
	}
	if pins.skill && want.SkillID != "" && !hasSkill(snap, want.SkillID) {
		return -1000, "missing skill"
	}
	mainID := primarySkillID(snap, want)
	main := LookupGem(mainID)
	if main == nil {
		return -1000, "no main skill"
	}
	interacting := 0
	for _, grp := range snap.Skills {
		for _, gem := range grp.Gems {
			if gem.SkillID == "" || gem.SkillID == mainID {
				continue
			}
			info := LookupGem(gem.SkillID)
			if info == nil {
				continue
			}
			j := JudgePair(info, main)
			if j.Interacts {
				interacting++
				if j.Effect == EffectDamageBonus {
					score += 4
				} else {
					score += 2
				}
				continue
			}
			if strings.EqualFold(info.Cat, "support") {
				return score - 12, "non-interacting support"
			}
		}
	}
	for _, it := range snap.Items {
		if it.Slot == "Weapon 1" || it.Slot == "Weapon 2" {
			score++
			continue
		}
		if describedItemInteracts(it, main) {
			interacting++
			score += 5
			continue
		}
		if itemLooksUnique(it) || strings.HasPrefix(it.Slot, "Ring") || it.Slot == "Amulet" {
			return score - 8, "non-interacting item"
		}
	}
	if strings.Contains(snap.Notes, "互動：") {
		score += 3
		interacting++
	}
	if interacting == 0 {
		return score - 20, "no interaction"
	}
	return score, ""
}

// ExploreBuild proposes builds, checks them against the request and
// description interactions, rejects failures internally, and keeps one.
func ExploreBuild(live Snapshot, goal Goal, request string) (Snapshot, []string, ExploreReport) {
	if goal.ClassName == "" {
		goal = DefaultGoal()
	}
	pins := pinsFromRequest(request)
	if pins.skill {
		pins.class = true
	}
	cands := exploreCandidates(goal, pins)
	if len(cands) < 2 {
		g := copyGoal(goal)
		g.ExtraItem = Item{}
		cands = append(cands, g)
	}

	type att struct {
		snap   Snapshot
		titles []string
		score  int
		fail   string
		goal   Goal
		kind   ChangeKind
	}
	var kept, fallback att
	rep := ExploreReport{}
	var working Snapshot
	hasWorking := false

	for _, cand := range cands {
		if rep.Rounds >= maxExploreRounds {
			break
		}
		rep.Rounds++
		kind := ChangeNewAttempt
		start := BlankStart()
		if hasWorking && working.ClassName == cand.ClassName {
			kind = ChangeLocal
			start = working
		} else if !isPlaceholderStart(live) && live.ClassName == cand.ClassName {
			kind = ChangeLocal
			start = live
		}
		if kind == ChangeLocal {
			rep.LocalMods++
		} else {
			rep.NewAttempts++
		}
		snap, titles := FinishBuild(start, cand)
		if kind == ChangeLocal {
			snap = localDropNonInteracting(snap, cand)
		}
		working = snap
		hasWorking = true
		score, fail := scoreAttempt(snap, goal, pins)
		a := att{snap: snap, titles: titles, score: score, fail: fail, goal: cand, kind: kind}
		if fail != "" {
			rep.Rejected++
			if fallback.snap.ClassName == "" || score > fallback.score {
				fallback = a
			}
			continue
		}
		if kept.snap.ClassName == "" || score > kept.score {
			kept = a
		}
	}
	if kept.snap.ClassName == "" {
		kept = fallback
	}
	if kept.snap.ClassName == "" {
		snap, titles := FinishBuild(live, goal)
		kept = att{snap: snap, titles: titles, goal: goal, kind: classifyChange(live, snap)}
		if rep.Rounds == 0 {
			rep.Rounds = 1
		}
	}
	rep.KeptKind = classifyChange(live, kept.snap)
	rep.ReasonTW = "Agent 已自行多輪摸索，核對技能、裝備、天賦與參數互動後留下這一套。局部修改只改當前配裝被點到的那一部分；整套重做會標成新嘗試。"
	return kept.snap, kept.titles, rep
}
