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
	rep.ReasonTW = "Agent 已自行多輪摸索，核對技能、裝備、天賦與參數互動後留下這一套。說要一套新的 BD 就新做；點到哪一塊就只改那一塊。"
	return kept.snap, kept.titles, rep
}

func treeVariants(live Snapshot, goal Goal) [][]int {
	var out [][]int
	add := func(ids []int) {
		if len(ids) == 0 {
			return
		}
		missing := false
		for _, id := range ids {
			if !hasNode(live, id) {
				missing = true
				break
			}
		}
		if !missing {
			return
		}
		out = append(out, append([]int(nil), ids...))
	}
	add(goal.ExtraTree)
	add(continueNodes)
	main := LookupGem(primarySkillID(live, goal))
	if p, j := BestPassiveFor(main); p != nil && j.Interacts && p.NodeID != 0 {
		add([]int{p.NodeID})
	}
	if a, j := BestAscendancyFor(main, goal.Ascendancy); a != nil && j.Interacts && a.NodeID != 0 {
		add([]int{a.NodeID})
	}
	if main != nil {
		for _, g := range allPassives() {
			if len(out) >= maxExploreRounds {
				break
			}
			if g == nil || g.NodeID == 0 || hasNode(live, g.NodeID) {
				continue
			}
			if !JudgePair(g, main).Interacts {
				continue
			}
			add([]int{g.NodeID})
		}
	}
	if len(out) == 0 && len(goal.ExtraTree) > 0 {
		out = append(out, append([]int(nil), continueNodes...))
	}
	if len(out) > maxExploreRounds {
		out = out[:maxExploreRounds]
	}
	return out
}

func reviseTreeBySwap(live Snapshot, goal Goal) Snapshot {
	out := cloneSnap(live)
	if len(goal.ExtraTree) == 0 {
		return withNodes(out, continueNodes)
	}
	drop := make(map[int]bool, len(goal.ExtraTree))
	for _, id := range goal.ExtraTree {
		drop[id] = true
	}
	kept := make([]int, 0, len(out.Nodes))
	for _, n := range out.Nodes {
		if !drop[n] {
			kept = append(kept, n)
		}
	}
	out.Nodes = kept
	return withNodes(out, continueNodes)
}

func pointedOK(live, next Snapshot, part pointedPart) bool {
	switch part {
	case partTree:
		return sameExceptTree(live, next) && !sameNodeSet(live.Nodes, next.Nodes)
	case partSkill, partSupport:
		return sameExceptSkills(live, next) && skillSignature(live) != skillSignature(next)
	case partItem:
		return sameExceptItems(live, next) && itemSignature(live) != itemSignature(next)
	default:
		return false
	}
}

func applyPointed(live Snapshot, part pointedPart, goal Goal, variant []int) (Snapshot, string) {
	out := cloneSnap(live)
	switch part {
	case partTree:
		if len(variant) == 0 {
			return out, ""
		}
		out = withNodes(out, variant)
		return out, "再點天賦"
	case partSkill:
		if goal.SkillID == "" || mainSkillID(out) == goal.SkillID {
			return out, ""
		}
		out = replaceMainSkill(out, Gem{
			NameSpec: goal.SkillName,
			SkillID:  goal.SkillID,
			Level:    20,
			Quality:  20,
		})
		return out, "主技能：" + goal.SkillTW
	case partSupport:
		if goal.ExtraSupport.SkillID != "" && !hasSkill(out, goal.ExtraSupport.SkillID) {
			out = appendSupport(out, goal.ExtraSupport)
			return out, "再接輔助"
		}
		main := LookupGem(primarySkillID(out, goal))
		if sup, j := BestSupportFor(main, goal.SupportID); sup != nil && j.Interacts {
			g := gemFromInfo(sup)
			if g.SkillID != "" && !hasSkill(out, g.SkillID) {
				out = appendSupport(out, g)
				return out, j.TitleTW
			}
		}
		return localDropNonInteracting(out, goal), "局部修改：輔助"
	case partItem:
		if goal.Weapon.Slot != "" {
			out = upsertItem(out, goal.Weapon)
			return out, "裝備主手"
		}
		if goal.ExtraItem.Slot != "" {
			out = upsertItem(out, goal.ExtraItem)
			return out, "裝備戒指"
		}
		return out, ""
	default:
		return out, ""
	}
}

// ExplorePointed changes only the part the player pointed at (指哪打哪).
func ExplorePointed(live Snapshot, part pointedPart, goal Goal, request string) (Snapshot, []string, ExploreReport) {
	if goal.ClassName == "" {
		goal = DefaultGoal()
	}
	rep := ExploreReport{
		KeptKind: ChangeLocal,
		ReasonTW: "指哪打哪：只改玩家點到的那一部分，其餘保留。",
	}
	if isPlaceholderStart(live) {
		snap, titles, full := ExploreBuild(BlankStart(), goal, request)
		full.KeptKind = ChangeNewAttempt
		return snap, titles, full
	}

	type att struct {
		snap   Snapshot
		titles []string
		ok     bool
	}
	var kept, fallback att
	try := func(next Snapshot, title string) {
		if rep.Rounds >= maxExploreRounds {
			return
		}
		rep.Rounds++
		rep.LocalMods++
		titles := []string{}
		if title != "" {
			titles = []string{title}
		}
		ok := pointedOK(live, next, part)
		a := att{snap: next, titles: titles, ok: ok}
		if !ok {
			rep.Rejected++
			if fallback.snap.ClassName == "" {
				fallback = a
			}
			return
		}
		if kept.snap.ClassName == "" {
			kept = a
		}
	}

	switch part {
	case partTree:
		for _, ids := range treeVariants(live, goal) {
			next, title := applyPointed(live, partTree, goal, ids)
			try(next, title)
		}
		if kept.snap.ClassName == "" {
			next := reviseTreeBySwap(live, goal)
			try(next, "再點天賦")
		}
	case partSkill:
		next, title := applyPointed(live, partSkill, goal, nil)
		try(next, title)
		if mainSkillID(live) == goal.SkillID || goal.SkillID == "" {
			if sk := LookupGem("LightningConduitPlayer"); sk != nil && live.ClassName == "Sorceress" && mainSkillID(live) != playerSkillID(sk) {
				g := goal
				g.SkillName = sk.En
				g.SkillTW = displayNameTW(sk)
				g.SkillID = playerSkillID(sk)
				next, title = applyPointed(live, partSkill, g, nil)
				try(next, title)
			}
		}
	default:
		next, title := applyPointed(live, part, goal, nil)
		try(next, title)
	}
	if kept.snap.ClassName == "" {
		kept = fallback
	}
	if kept.snap.ClassName == "" {
		kept = att{snap: cloneSnap(live)}
	}
	if rep.Rounds == 0 {
		rep.Rounds = 1
		rep.LocalMods = 1
	}
	return kept.snap, kept.titles, rep
}
