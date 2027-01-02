package webpob

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func (s *MCPSession) dispatchTool(name string, args map[string]any) (map[string]any, error) {
	switch name {
	case ToolReadBuild:
		return s.toolReadBuild(), nil
	case ToolRefreshBuild:
		return s.toolRefreshBuild(), nil
	case ToolNewBuild:
		return s.toolNewBuild(args), nil
	case ToolEditPassives:
		return s.toolEditPassives(args), nil
	case ToolEditSkill:
		return s.toolEditSkill(args), nil
	case ToolEditActive:
		return s.toolEditActive(args), nil
	case ToolEditSupport:
		return s.toolEditSupport(args), nil
	case ToolEditEquipment:
		return s.toolEditEquipment(args), nil
	case ToolEditGem:
		return s.toolEditGem(args), nil
	case ToolEditLevel:
		return s.toolEditLevel(args), nil
	case ToolReadNotes:
		return s.toolReadNotes(), nil
	case ToolEditNotes:
		return s.toolEditNotes(args), nil
	case ToolImportBuild:
		return s.toolImportBuild(args), nil
	case ToolExportBuild:
		return s.toolExportBuild(args), nil
	case ToolEditClass:
		return s.toolEditClass(args), nil
	case ToolReadDesc:
		return s.toolReadDescription(args), nil
	case ToolJudgePair:
		return s.toolJudgePair(args), nil
	case ToolStudyBuilds:
		return s.toolStudyBuilds(args), nil
	case ToolResearch:
		return s.toolResearch(args), nil
	case ToolSetBlueprint:
		return s.toolSetBlueprint(args), nil
	case ToolSetRoute:
		return s.toolSetRoute(args), nil
	case ToolAuditBuild:
		return s.toolAuditBuild(), nil
	case ToolBossBenchmarks:
		return s.toolBossBenchmarks(args), nil
	case ToolCalc:
		return s.toolCalc(), nil
	case ToolApply:
		return s.toolApply(), nil
	case ToolUndo:
		return s.toolUndo(), nil
	case ToolRedo:
		return s.toolRedo(), nil
	case ToolEditMeta:
		return s.toolEditMeta(args), nil
	case ToolResetPassives:
		return s.toolResetPassives(), nil
	case ToolEditAttribute:
		return s.toolEditAttribute(args), nil
	case ToolEditMastery:
		return s.toolEditMastery(args), nil
	case ToolEditNodeOverride:
		return s.toolEditNodeOverride(args), nil
	case ToolSocketJewel:
		return s.toolSocketJewel(args), nil
	case ToolEditTreeSpec:
		return s.toolEditTreeSpec(args), nil
	case ToolEditWeaponSetNodes:
		return s.toolEditWeaponSetNodes(args), nil
	case ToolSetMainSkillGroup:
		return s.toolSetMainSkillGroup(args), nil
	case ToolToggleSkillGroup:
		return s.toolToggleSkillGroup(args), nil
	case ToolUpdateSkillGroup:
		return s.toolUpdateSkillGroup(args), nil
	case ToolAddGrantedSkill:
		return s.toolAddGrantedSkill(args), nil
	case ToolEditSkillSet:
		return s.toolEditSkillSet(args), nil
	case ToolToggleFlask:
		return s.toolToggleFlask(args), nil
	case ToolEditItemSet:
		return s.toolEditItemSet(args), nil
	case ToolEditConfig:
		return s.toolEditConfig(args), nil
	case ToolEditPlanner:
		return s.toolEditPlanner(args), nil
	default:
		return nil, fmt.Errorf("unknown tool %s", name)
	}
}

func (s *MCPSession) setSnap(next Snapshot) {
	cleaned, dropped := sanitizeTwoHandedOffhand(next)
	next = cleaned
	if len(dropped) > 0 {
		s.recordDroppedOffhand(dropped)
	}
	ensureItemIDs(&next)
	s.mu.Lock()
	prev := cloneSnap(s.snap)
	skip := s.skipHistory
	s.skipHistory = false
	if !skip && RenderXML(prev) != RenderXML(next) {
		s.past = append(s.past, prev)
		if len(s.past) > 40 {
			s.past = s.past[1:]
		}
		s.future = nil
	}
	s.snap = cloneSnap(next)
	s.mu.Unlock()
	if s.hub != nil {
		s.hub.mu.Lock()
		s.hub.lastSnap = cloneSnap(next)
		s.hub.mu.Unlock()
	}
}

func (s *MCPSession) live() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneSnap(s.snap)
}

func (s *MCPSession) noteTitle(title string) {
	title = strings.TrimSpace(title)
	if title == "" {
		return
	}
	s.mu.Lock()
	s.titles = append(s.titles, title)
	s.mu.Unlock()
}

func (s *MCPSession) toolReadBuild() map[string]any {
	live := s.live()
	out := compactBuild(live)
	out["ok"] = true
	out["operation"] = OpRefresh
	out["replaced"] = false
	calc := sessionCalc(s)
	if !s.calcNeedsRefresh() {
		attachSpiritSummary(out, live, calc)
	}
	attachBossBenchmark(out, live, calc)
	attachPassiveFrontiers(out, live)
	return out
}

// toolRefreshBuild reloads the current window build. Like refreshing a page:
// it rereads, it does not open a new BD.
func (s *MCPSession) toolRefreshBuild() map[string]any {
	live := Snapshot{}
	if s.hub != nil {
		s.hub.mu.Lock()
		live = cloneSnap(s.hub.lastSnap)
		s.hub.mu.Unlock()
	}
	if live.ClassName == "" {
		live = s.live()
	} else {
		s.mu.Lock()
		s.snap = cloneSnap(live)
		s.mu.Unlock()
	}
	out := compactBuild(live)
	out["ok"] = true
	out["operation"] = OpRefresh
	out["replaced"] = false
	return out
}

func toolFail(msg string) map[string]any {
	return map[string]any{"ok": false, "error": msg}
}

func refusedUnknownPassives(live Snapshot, unknown, disconnected []int) map[string]any {
	reason := "disconnectedNodeIds"
	if len(unknown) > 0 {
		reason = "unknownNodeIds"
	}
	out := toolFail("webpob_edit_passives refused: " + reason)
	out["tool"] = ToolEditPassives
	out["reason"] = reason
	out["progress"] = false
	if len(unknown) > 0 {
		out["unknownNodeIds"] = append([]int(nil), unknown...)
	}
	if len(disconnected) > 0 {
		out["disconnectedNodeIds"] = append([]int(nil), disconnected...)
	}
	if cands := connectablePassiveCandidates(live, connectableCandidateLimit); len(cands) > 0 {
		out["connectableCandidates"] = cands
	}
	if displayedAscendancyCount(live) < maxAscendancyForLevel(live.Level) {
		if frontier := connectableAscendancyCandidates(live, connectableAscendancyLimit); len(frontier) > 0 {
			out["ascendancyFrontier"] = frontier
		}
	}
	attachInBudgetFrontiers(out, live)
	out["detailTw"] = "這些 nodeId 不存在或從目前天賦樹連不過去。請立刻用 connectableCandidates 裡的真實 nodeId 呼叫 webpob_edit_passives add，不要再猜 1000／2000。"
	if _, ok := out["ascendancyFrontier"]; ok {
		out["detailTw"] = asString(out["detailTw"]) + " 若還有昇華預算，請用 ascendancyFrontier 的真實昇華 nodeId add，不要猜 1000／1001／1005。"
	}
	if _, ok := out["frontier"]; ok {
		out["detailTw"] = asString(out["detailTw"]) + " 剩餘點請用 frontier 裡 steps ≤ passivesRemaining 的真實 nodeId add。"
	}
	frontierHint := asString(out["hint"])
	out["hint"] = asString(out["detailTw"])
	if frontierHint != "" && frontierHint != asString(out["hint"]) {
		appendSkippedHint(out, frontierHint)
	}
	return out
}

func gemUnlockRefuse(info *GemInfo, charLevel int) map[string]any {
	if !skillGemUnlockTooHigh(info, charLevel) {
		return nil
	}
	need := gemRequiredLevelForCharacter(info)
	label := strings.TrimSpace(displayNameTW(info))
	if label == "" {
		label = strings.TrimSpace(info.En)
	}
	if label == "" {
		label = info.ID
	}
	out := toolFail(fmt.Sprintf("webpob refused: %s is gem tier %d (needs character level %d), current character is %d.", label, info.Tier, need, charLevel))
	out["reason"] = "gemTierTooHigh"
	out["skill"] = info.ID
	out["skillTw"] = label
	out["gemTier"] = info.Tier
	out["unlockLevel"] = need
	out["characterLevel"] = charLevel
	out["hint"] = fmt.Sprintf("技能「%s」是寶石階層 %d，約需角色等級 %d，目前只有 %d。戰役階段請改用這個等級能裝備的較低階技能（用 webpob_read_description 查解鎖階層），回到 99 再換高階技能。", label, info.Tier, need, charLevel)
	return out
}

func (s *MCPSession) toolNewBuild(args map[string]any) map[string]any {
	class, classTW := resolveClassName(firstArg(args, "class", "className"))
	if class == "" {
		return toolFail("webpob_new_build requires class you chose (e.g. Monk). Do not omit it or send only player speech.")
	}
	skillQ := firstArg(args, "skill", "mainSkill", "skillId")
	info := resolveGem(skillQ)
	if info == nil {
		return toolFail("webpob_new_build requires skill you chose (id or official name). Do not omit it or fall back to a recipe.")
	}
	skillID := playerSkillID(info)
	if skillID == "" {
		skillID = info.ID
	}
	skillName := info.En
	if strings.TrimSpace(skillName) == "" {
		skillName = info.ID
	}
	skillTW := displayNameTW(info)
	rawAsc := firstArg(args, "ascendancy", "ascend")
	if refused := rejectFakeAscendancy(class, rawAsc); refused != nil {
		return refused
	}
	ascend, ascendTW := resolveAscendancy(rawAsc)
	class, classTW = coerceClassForAscendancy(class, classTW, ascend)
	next := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      90,
		ClassName:  class,
		Ascendancy: ascend,
		Nodes:      classStart(class),
	}
	if n := asInt(args["level"]); n > 0 {
		next.Level = n
	} else if want := s.requestedLevel(); want > 0 {
		next.Level = want
	}
	if refused := gemUnlockRefuse(info, next.Level); refused != nil {
		return refused
	}
	if nodes := asInts(firstPresent(args, "nodes", "passives")); len(nodes) > 0 {
		next = connectPassiveTargets(next, nodes)
	}
	wear := maxWearableGemLevel(next.Level)
	if wear < 1 {
		wear = 1
	}
	next = replaceMainSkill(next, Gem{
		NameSpec: skillName,
		SkillID:  skillID,
		Level:    wear,
		Quality:  20,
	})
	for _, q := range asStrings(firstPresent(args, "supports", "support")) {
		sup := resolveGem(q)
		if sup == nil {
			continue
		}
		g := gemFromInfo(sup)
		if g.SkillID != "" && !hasSkill(next, g.SkillID) {
			next = appendSupport(next, g)
		}
	}
	incoming := itemsFromModel(firstPresent(args, "equipment", "items", "item"))
	rawItems := append([]Item(nil), incoming...)
	incoming, resolved, itemWarns := resolveItemsForWrite(incoming, baseHint{
		Class: class,
		Skill: info,
		Level: next.Level,
		Calc:  sessionCalc(s),
	})
	incoming, offWarns := dropIllegalOffhands(incoming)
	itemWarns = append(itemWarns, offWarns...)
	written := map[string]bool{}
	for _, it := range incoming {
		if it.Slot == "" || len(it.Lines) == 0 {
			continue
		}
		next = upsertItem(next, it)
		written[normalizeEquipmentSlot(it.Slot)] = true
	}
	for _, it := range rawItems {
		if written[normalizeEquipmentSlot(it.Slot)] {
			continue
		}
		s.noteRefusedItem(itemWriteFingerprint(it))
	}
	s.mu.Lock()
	s.goal.ClassName = class
	s.goal.ClassTW = classTW
	s.goal.Ascendancy = ascend
	s.goal.AscendTW = ascendTW
	s.goal.SkillName = skillName
	s.goal.SkillTW = skillTW
	s.goal.SkillID = skillID
	s.mu.Unlock()
	s.setSnap(next)
	s.markWrotePage()
	s.noteTitle("新配裝：" + classTW + "／" + skillTW)
	applied := s.applyLiveWindow(false)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpNewPage
	out["kind"] = string(ChangeNewAttempt)
	out["classTw"] = classTW
	out["skillTw"] = skillTW
	pushed := asBool(applied["ok"])
	out["applied"] = pushed
	attachResolvedBases(out, resolved, itemWarns)
	if sb := suggestedBasesBySlotForLevel(next, 3); len(sb) > 0 {
		out["suggestedBasesBySlot"] = sb
	}
	hint := "終局草稿已套用到本機視窗。請立刻 webpob_calc，再補天賦／裝備／webpob_set_route。"
	if !pushed {
		s.clearAppliedWindow()
		hint = "這是工作階段草稿，本機視窗還沒套用（仍是上一頁）。請立刻 webpob_apply 再 webpob_calc，不要把草稿當成視窗上的配裝。"
	}
	if len(itemWarns) > 0 {
		hint = "有裝備因詞綴不合法沒有寫入，那些欄位仍是空的。不要把同一組被拒詞綴再送一次。請把數值改成 itemWarnings.legalRange 列出的某一層（每個數字必須落在同一層），或先填 emptySlots 裡其他空欄。 " + hint
	}
	out["hint"] = hint
	return out
}

func assembleBuild(goal Goal) Snapshot {
	if goal.ClassName == "" {
		goal = DefaultGoal()
	}
	out := BlankStart()
	out.Name = "流亡估價師配裝"
	out.ClassName = goal.ClassName
	out.Ascendancy = goal.Ascendancy
	out.Level = 90
	out.Nodes = append([]int(nil), classStart(goal.ClassName)...)
	if len(goal.Tree) > 0 {
		out = connectPassiveTargets(out, goal.Tree)
	}
	if goal.SkillID != "" {
		out = replaceMainSkill(out, Gem{
			NameSpec: goal.SkillName,
			SkillID:  goal.SkillID,
			Level:    20,
			Quality:  20,
		})
	}
	main := LookupGem(goal.SkillID)
	if sup, j := BestSupportFor(main, goal.SupportID); sup != nil && j.Interacts {
		g := gemFromInfo(sup)
		if g.SkillID != "" && !hasSkill(out, g.SkillID) {
			out = appendSupport(out, g)
		}
	} else if goal.SupportID != "" && !hasSkill(out, goal.SupportID) {
		out = appendSupport(out, Gem{
			NameSpec: goal.SupportName,
			SkillID:  goal.SupportID,
			Level:    20,
		})
	}
	if goal.Weapon.Slot != "" {
		out = upsertItem(out, goal.Weapon)
	}
	return out
}

func (s *MCPSession) toolEditPassives(args map[string]any) map[string]any {
	live := s.live()
	setNodes := asInts(firstPresent(args, "nodes", "passives"))
	addNodes := asInts(firstPresent(args, "add", "allocate", "add_nodes", "addNodes"))
	removeNodes := asInts(firstPresent(args, "remove", "unallocate", "drop"))
	if len(setNodes) == 0 && len(addNodes) == 0 && len(removeNodes) == 0 {
		out := toolFail("webpob_edit_passives requires the nodes you chose (nodes, add, and/or remove). Omitting the change is not a recipe tree.")
		attachInBudgetFrontiers(out, live)
		return out
	}
	if looksLikeSequentialDummyNodes(setNodes) {
		return toolFail("webpob_edit_passives: those node ids are a consecutive dummy range (for example 2..123), not talent-tree nodes. Use nodeIds from webpob_read_description (kind=passive or ascendancy). A restored Lv.99 snapshot must not be rewritten from scratch.")
	}
	foreign := foreignAscendancyRequested(live.Ascendancy, setNodes, addNodes)
	setNodes = dropForeignAscendancyIDs(live.Ascendancy, setNodes)
	addNodes = dropForeignAscendancyIDs(live.Ascendancy, addNodes)
	if len(foreign) > 0 && len(setNodes)+len(addNodes)+len(removeNodes) == 0 {
		return wrongAscendancyFail(live, foreign)
	}
	op := passiveOp{add: addNodes, remove: removeNodes, set: setNodes}
	next, mergedMain, skippedBudget, prunedFromRemove := applyChosenPassivesReport(live, setNodes, addNodes, removeNodes)
	if over := overAscendancyCapFail(live, next, len(setNodes)+len(addNodes) > 0); over != nil {
		return over
	}
	next, prunedAfter := pruneDisconnectedNodes(next)
	prunedDisconnected := mergeUniqueSortedInts(prunedFromRemove, prunedAfter)
	changed := !sameNodeSet(live.Nodes, next.Nodes)
	if !changed && (len(setNodes)+len(addNodes)) > 0 {
		unknown, disconnected := classifyRequestedPassiveIDs(live, append(append([]int(nil), setNodes...), addNodes...))
		unknown = subtractInts(unknown, skippedBudget)
		disconnected = subtractInts(disconnected, skippedBudget)
		if len(unknown)+len(disconnected) > 0 {
			return refusedUnknownPassives(live, unknown, disconnected)
		}
		if treeIsOnlyClassStart(next) && len(skippedBudget) == 0 {
			return refusedUnknownPassives(live, unknown, disconnected)
		}
	}
	passiveRepeat := func(hint string, oscillating bool) map[string]any {
		out := map[string]any{
			"ok":                false,
			"operation":         OpLocal,
			"kind":              string(ChangeLocal),
			"part":              string(partTree),
			"changed":           false,
			"noop":              true,
			"progress":          false,
			"repeated":          true,
			"reason":            "noop",
			"hint":              hint,
			"allocatedPassives": displayedPassiveCount(live),
			"passiveBudget":     displayedPassiveBudget(live.Level),
			"ascendancyUsed":    displayedAscendancyCount(live),
		}
		if oscillating {
			out["oscillating"] = true
		}
		attachInBudgetFrontiers(out, live)
		return out
	}
	oscillating := s.shrinkingPassiveOscillation(op, live, next)
	s.recordPassiveOp(op)
	if !changed && len(skippedBudget) == 0 {
		return passiveRepeat("天賦沒有變（這些節點已經在樹上，或從目前樹連不過去）。再 add 其他已配置 notable 也不會寫入。", false)
	}
	if !changed && len(skippedBudget) > 0 {
		out := compactBuild(live)
		out["ok"] = true
		out["operation"] = OpLocal
		out["kind"] = string(ChangeLocal)
		out["part"] = string(partTree)
		out["changed"] = false
		out["allocatedPassives"] = displayedPassiveCount(live)
		out["passiveBudget"] = displayedPassiveBudget(live.Level)
		out["ascendancyUsed"] = displayedAscendancyCount(live)
		attachSkippedDueToBudget(out, live, skippedBudget)
		return out
	}
	nextKey := nodeSetKey(next.Nodes)
	s.rememberTreeKey(nodeSetKey(live.Nodes))
	s.rememberTreeKey(nextKey)
	s.setSnap(next)
	s.noteTitle("再點天賦")
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	out["part"] = string(partTree)
	out["changed"] = changed
	out["allocatedPassives"] = displayedPassiveCount(next)
	out["passiveBudget"] = displayedPassiveBudget(next.Level)
	out["ascendancyUsed"] = displayedAscendancyCount(next)
	if oscillating {
		out["oscillating"] = true
		prev := asString(out["hint"])
		note := "這次 add/remove 和剛才同一個 nodeId 來回。已經寫入你選的樹，沒有被丟掉。"
		if prev == "" {
			out["hint"] = note
		} else {
			out["hint"] = prev + " " + note
		}
	}
	if mergedMain && len(setNodes) > 0 {
		out["mergedMainTree"] = true
		out["hint"] = "nodes 只含昇華或少數點時不會重寫已點的主天賦（不會把 123/123 清掉）。加昇華請用 add／add_nodes。"
	}
	if len(foreign) > 0 {
		ids := make([]int, 0, len(foreign))
		names := make([]string, 0)
		seenName := map[string]bool{}
		for _, n := range foreign {
			ids = append(ids, n.ID)
			if n.Asc == "" || seenName[n.Asc] {
				continue
			}
			seenName[n.Asc] = true
			names = append(names, n.Asc)
		}
		label := strings.Join(names, "、")
		out["droppedForeignNodes"] = ids
		out["hint"] = "已略過其他昇華專屬節點（" + label + "）。PoB 不會點上那些 id，請只點目前昇華可點的天賦。"
	}
	if len(skippedBudget) > 0 {
		attachSkippedDueToBudget(out, next, skippedBudget)
	}
	if len(prunedDisconnected) > 0 {
		out["prunedDisconnected"] = prunedDisconnected
		note := "已自動拿掉斷開的下游節點：" + joinInts(prunedDisconnected, "、") + "。"
		prev := asString(out["hint"])
		if prev == "" {
			out["hint"] = note
		} else if !strings.Contains(prev, "斷開的下游") {
			out["hint"] = prev + " " + note
		}
	}
	attachPassiveFrontiers(out, next)
	return out
}

// attachPassiveFrontiers adds deduplicated, concise in-budget reachable passive
// and ascendancy frontiers to successful build reads / passive edits whenever
// points remain, so the Agent never needs to probe with bogus node IDs.
func attachPassiveFrontiers(out map[string]any, snap Snapshot) {
	if out == nil {
		return
	}
	used := displayedPassiveCount(snap)
	budget := displayedPassiveBudget(snap.Level)
	remaining := budget - used
	if remaining < 0 {
		remaining = 0
	}
	if remaining > 0 {
		out["passivesUsed"] = used
		out["passivesBudget"] = budget
		out["passivesRemaining"] = remaining
		if _, ok := out["frontier"]; !ok {
			if frontier := inBudgetFrontier(snap, remaining, connectableCandidateLimit); len(frontier) > 0 {
				out["frontier"] = frontier
			}
		}
	}
	ascUsed := displayedAscendancyCount(snap)
	ascBudget := maxAscendancyForLevel(snap.Level)
	ascRem := ascBudget - ascUsed
	if ascRem < 0 {
		ascRem = 0
	}
	if ascRem > 0 {
		out["ascendancyUsed"] = ascUsed
		out["ascendancyBudget"] = ascBudget
		out["ascendancyRemaining"] = ascRem
		if _, ok := out["ascendancyFrontier"]; !ok {
			if frontier := inBudgetAscendancyFrontier(snap, ascRem, connectableAscendancyLimit); len(frontier) > 0 {
				out["ascendancyFrontier"] = frontier
			}
		}
	}
}

func attachInBudgetFrontiers(out map[string]any, snap Snapshot) {
	if out == nil {
		return
	}
	used := displayedPassiveCount(snap)
	budget := displayedPassiveBudget(snap.Level)
	remaining := budget - used
	if remaining < 0 {
		remaining = 0
	}
	if remaining > 0 {
		out["passivesUsed"] = used
		out["passivesBudget"] = budget
		out["passivesRemaining"] = remaining
		if frontier := inBudgetFrontier(snap, remaining, connectableCandidateLimit); len(frontier) > 0 {
			out["frontier"] = frontier
			if _, ok := out["connectableCandidates"]; !ok {
				out["connectableCandidates"] = frontier
			}
			appendSkippedHint(out, fmt.Sprintf("目前 %d/%d，還剩 %d 點。請立刻用 frontier 裡 steps ≤ %d 的真實 nodeId add。", used, budget, remaining, remaining))
		}
	}
	ascUsed := displayedAscendancyCount(snap)
	ascBudget := maxAscendancyForLevel(snap.Level)
	ascRem := ascBudget - ascUsed
	if ascRem < 0 {
		ascRem = 0
	}
	if ascRem > 0 {
		out["ascendancyUsed"] = ascUsed
		out["ascendancyBudget"] = ascBudget
		out["ascendancyRemaining"] = ascRem
		if frontier := inBudgetAscendancyFrontier(snap, ascRem, connectableAscendancyLimit); len(frontier) > 0 {
			out["ascendancyFrontier"] = frontier
			appendSkippedHint(out, fmt.Sprintf("昇華點數目前 %d/%d，還剩 %d 點。請用 ascendancyFrontier 裡 steps ≤ %d 的真實昇華 nodeId add。", ascUsed, ascBudget, ascRem, ascRem))
		}
	}
}

func attachSkippedDueToBudget(out map[string]any, snap Snapshot, skipped []int) {
	if out == nil || len(skipped) == 0 {
		return
	}
	var skippedReg, skippedAsc []int
	for _, id := range skipped {
		if nodeIsAscendancy(id) {
			skippedAsc = append(skippedAsc, id)
		} else {
			skippedReg = append(skippedReg, id)
		}
	}
	out["skippedDueToBudget"] = skipped
	if len(skippedReg) > 0 {
		used := displayedPassiveCount(snap)
		budget := displayedPassiveBudget(snap.Level)
		remaining := budget - used
		if remaining < 0 {
			remaining = 0
		}
		out["passivesUsed"] = used
		out["passivesBudget"] = budget
		out["passivesRemaining"] = remaining
		appendSkippedHint(out, budgetSkipHint(used, budget, remaining, skippedReg))
		if remaining > 0 {
			if frontier := inBudgetFrontier(snap, remaining, connectableCandidateLimit); len(frontier) > 0 {
				out["frontier"] = frontier
				out["connectableCandidates"] = frontier
			}
		}
	}
	if len(skippedAsc) > 0 {
		used := displayedAscendancyCount(snap)
		budget := maxAscendancyForLevel(snap.Level)
		remaining := budget - used
		if remaining < 0 {
			remaining = 0
		}
		out["skippedDueToAscendancyBudget"] = skippedAsc
		out["ascendancyUsed"] = used
		out["ascendancyBudget"] = budget
		out["ascendancyRemaining"] = remaining
		appendSkippedHint(out, ascendancyBudgetSkipHint(used, budget, remaining, skippedAsc))
		if remaining > 0 {
			if frontier := inBudgetAscendancyFrontier(snap, remaining, connectableAscendancyLimit); len(frontier) > 0 {
				out["ascendancyFrontier"] = frontier
			}
		}
	}
}

func appendSkippedHint(out map[string]any, note string) {
	if out == nil || note == "" {
		return
	}
	prev := asString(out["hint"])
	if prev == "" {
		out["hint"] = note
		return
	}
	if strings.Contains(prev, note) {
		return
	}
	out["hint"] = prev + " " + note
}

func budgetSkipHint(used, budget, remaining int, skipped []int) string {
	ids := joinInts(skipped, "、")
	if remaining <= 0 {
		return fmt.Sprintf("天賦預算已滿（%d/%d），這些 nodeId 沒有點上：%s。請先 remove 不需要的點，或等角色升級後再 add。", used, budget, ids)
	}
	return fmt.Sprintf("目前 %d/%d，還剩 %d 點，目標最短路徑超出剩餘點數。這些 nodeId 沒有點上：%s。請立刻用 frontier 裡 steps ≤ %d 的真實 nodeId add，不要以為預算已滿。", used, budget, remaining, ids, remaining)
}

func ascendancyBudgetSkipHint(used, budget, remaining int, skipped []int) string {
	ids := joinInts(skipped, "、")
	if remaining <= 0 {
		return fmt.Sprintf("昇華點數已滿（%d/%d），這些昇華 nodeId 沒有點上：%s。請先 remove 不需要的昇華，或等角色升級後再 add。", used, budget, ids)
	}
	return fmt.Sprintf("昇華點數目前 %d/%d，還剩 %d 點，目標昇華節點最短路徑超出剩餘昇華點數。這些 nodeId 沒有點上：%s。請立刻用 ascendancyFrontier 裡 steps ≤ %d 的真實昇華 nodeId add（例如 2 點昇華 notable），不要以為主天賦點數用完就不能點昇華。", used, budget, remaining, ids, remaining)
}

// applyChosenPassives changes only the tree. Target ids in nodes/add are
// connected along the shortest path from the current tree (class start for
// regular passives, ascendancy start for that ascendancy). Class start stays
// unless the model listed it in remove.
//
// Main-tree (123) and ascendancy (8) budgets stay separate. Replacing
// regular nodes never evicts allocated ascendancy nodes unless those ids
// are in remove; replacing only ascendancy ids never wipes the main tree.
func applyChosenPassives(live Snapshot, set, add, remove []int) Snapshot {
	next, _, _, _ := applyChosenPassivesReport(live, set, add, remove)
	next, _ = pruneDisconnectedNodes(next)
	return next
}

func applyChosenPassivesDetail(live Snapshot, set, add, remove []int) (Snapshot, bool) {
	next, merged, _, _ := applyChosenPassivesReport(live, set, add, remove)
	next, _ = pruneDisconnectedNodes(next)
	return next, merged
}

func applyChosenPassivesReport(live Snapshot, set, add, remove []int) (Snapshot, bool, []int, []int) {
	ensureTreeIndex()
	out := cloneSnap(live)
	if live.Ascendancy != "" {
		var foreign []int
		for _, id := range out.Nodes {
			if nodeForeignAscendancy(id, live.Ascendancy) {
				foreign = append(foreign, id)
			}
		}
		out = withoutNodes(out, foreign)
	}
	drop := make(map[int]bool, len(remove))
	for _, id := range remove {
		drop[id] = true
	}
	// Apply remove FIRST (and prune any newly disconnected downstream nodes) so
	// atomic swap calls carrying both remove and add free passive/ascendancy
	// budget and route from the remaining connected tree before set/add run.
	var prunedFromRemove []int
	if len(remove) > 0 {
		out = withoutNodes(out, remove)
		out, prunedFromRemove = pruneDisconnectedNodes(out)
	}
	keptAsc := ascendancyIDsExcept(out, nil)
	keptReg := regularIDsExcept(out, nil)
	replacedReg := false
	mergedMain := false
	var skipped []int
	if len(set) > 0 {
		setReg, setAsc := partitionTreeIDs(set)
		setReg = knownRegularIDs(setReg)
		keepMain := shouldKeepMainTreeOnSet(out, setReg, setAsc)
		if keepMain {
			mergedMain = true
		}
		if len(setReg) > 0 && !keepMain {
			replacedReg = true
			out.Nodes = classStart(live.ClassName)
			out = withNodes(out, keptAsc)
			var skip []int
			out, skip = connectPassiveTargetsReport(out, setReg)
			skipped = append(skipped, skip...)
		} else if len(setReg) > 0 {
			var skip []int
			out, skip = connectPassiveTargetsReport(out, setReg)
			skipped = append(skipped, skip...)
		}
		if len(setAsc) > 0 {
			var skip []int
			out, skip = connectPassiveTargetsReport(out, setAsc)
			skipped = append(skipped, skip...)
		}
	}
	if len(add) > 0 {
		var skip []int
		out, skip = connectPassiveTargetsReport(out, add)
		skipped = append(skipped, skip...)
	}
	keepStart := make([]int, 0, 1)
	for _, id := range classStart(live.ClassName) {
		if !drop[id] {
			keepStart = append(keepStart, id)
		}
	}
	out = withNodes(out, keepStart)
	out = withNodes(out, keptAsc)
	if !replacedReg {
		out = withNodes(out, keptReg)
	}
	if len(skipped) > 0 {
		var still []int
		seen := map[int]bool{}
		for _, id := range skipped {
			if id == 0 || seen[id] || hasNode(out, id) {
				continue
			}
			seen[id] = true
			still = append(still, id)
		}
		skipped = still
	}
	if len(prunedFromRemove) > 0 {
		var stillPruned []int
		seen := map[int]bool{}
		for _, id := range prunedFromRemove {
			if id == 0 || seen[id] || hasNode(out, id) {
				continue
			}
			seen[id] = true
			stillPruned = append(stillPruned, id)
		}
		prunedFromRemove = stillPruned
	}
	return out, mergedMain, skipped, prunedFromRemove
}

func mergeUniqueSortedInts(a, b []int) []int {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	seen := make(map[int]bool, len(a)+len(b))
	out := make([]int, 0, len(a)+len(b))
	for _, list := range [][]int{a, b} {
		for _, id := range list {
			if id == 0 || seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Ints(out)
	return out
}

func shouldKeepMainTreeOnSet(live Snapshot, setReg, setAsc []int) bool {
	if len(setReg) == 0 && len(setAsc) > 0 {
		return true
	}
	liveN := displayedPassiveCount(live)
	if liveN < 40 || len(setReg) == 0 {
		return false
	}
	trial := cloneSnap(live)
	trial.Nodes = classStart(live.ClassName)
	trial = connectPassiveTargets(trial, setReg)
	trialN := displayedPassiveCount(trial)
	if trialN*2 >= liveN {
		return false
	}
	if len(setAsc) > 0 {
		return true
	}
	return len(setReg) <= 20
}

func partitionTreeIDs(ids []int) (reg, asc []int) {
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if nodeIsAscendancy(id) {
			asc = append(asc, id)
		} else {
			reg = append(reg, id)
		}
	}
	return reg, asc
}

func knownRegularIDs(ids []int) []int {
	var out []int
	for _, id := range ids {
		n, ok := treeNode(id)
		if !ok || n.asc != "" {
			continue
		}
		out = append(out, id)
	}
	return out
}

func ascendancyIDsExcept(snap Snapshot, drop map[int]bool) []int {
	seen := map[int]bool{}
	var out []int
	for _, id := range snap.Nodes {
		if id == 0 || seen[id] || drop[id] {
			continue
		}
		if !nodeIsAscendancy(id) {
			continue
		}
		if nodeForeignAscendancy(id, snap.Ascendancy) {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func overAscendancyCapFail(live, next Snapshot, adding bool) map[string]any {
	cap := maxAscendancyForLevel(next.Level)
	used := displayedAscendancyCount(next)
	prev := displayedAscendancyCount(live)
	if used <= cap {
		return nil
	}
	if !adding && used < prev {
		return nil
	}
	out := toolFail(fmt.Sprintf("webpob_edit_passives refused: ascendancy %d/%d at character level %d (cap %d). Campaign caps are 0 at lv12, 2 at lv30, 6 at lv60, 8 at lv99.", used, 8, next.Level, cap))
	out["reason"] = "overAscendancyCap"
	out["ok"] = false
	out["ascendancyUsed"] = used
	out["ascendancyBudget"] = cap
	out["level"] = next.Level
	out["detailTw"] = fmt.Sprintf("目前角色等級 %d，昇華上限是 %d 點（戰役：12 級 0、30 級 2、60 級 6、99 級 8），這次會變成 %d/%d。沒有寫入。請 remove 多的昇華節點，或等更高等級再點。", next.Level, cap, used, cap)
	out["hint"] = out["detailTw"]
	out["allocatedPassives"] = displayedPassiveCount(live)
	out["passiveBudget"] = displayedPassiveBudget(live.Level)
	return out
}

func wrongAscendancyFail(live Snapshot, foreign []foreignAscNode) map[string]any {
	ids := make([]int, 0, len(foreign))
	names := make([]string, 0, len(foreign))
	seenName := map[string]bool{}
	for _, n := range foreign {
		ids = append(ids, n.ID)
		if n.Asc == "" || seenName[n.Asc] {
			continue
		}
		seenName[n.Asc] = true
		names = append(names, n.Asc)
	}
	label := strings.Join(names, "、")
	if label == "" {
		label = "another ascendancy"
	}
	out := toolFail("webpob_edit_passives refused: node ids belong to another ascendancy (" + label + "). PoB ignores those nodes.")
	out["reason"] = "wrongAscendancy"
	out["foreignNodes"] = ids
	out["foreignAscendancy"] = names
	out["currentAscendancy"] = live.Ascendancy
	out["detailTw"] = "這些天賦屬於其他昇華（" + label + "），目前是 " + live.Ascendancy + "。PoB 不會點上，沒有寫入。請只點目前昇華的節點，或改做主天賦／webpob_apply／webpob_calc。"
	out["allocatedPassives"] = displayedPassiveCount(live)
	out["passiveBudget"] = displayedPassiveBudget(live.Level)
	out["ascendancyUsed"] = displayedAscendancyCount(live)
	return out
}

func regularIDsExcept(snap Snapshot, drop map[int]bool) []int {
	seen := map[int]bool{}
	var out []int
	for _, id := range snap.Nodes {
		if id == 0 || seen[id] || drop[id] {
			continue
		}
		if nodeIsAscendancy(id) || nodeIsClassStart(id, snap.ClassName) {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func (s *MCPSession) toolEditSkill(args map[string]any) map[string]any {
	live := s.live()
	query := firstArg(args, "skill", "skillId")
	info := resolveGem(query)
	if info == nil {
		return toolFail("webpob_edit_skill requires skill you chose (id or official name).")
	}
	if refused := gemUnlockRefuse(info, live.Level); refused != nil {
		return refused
	}
	gem := Gem{
		NameSpec: info.En,
		SkillID:  playerSkillID(info),
		Level:    wearableGemLevel(live.Level),
		Quality:  20,
	}
	if gem.SkillID == "" {
		gem.SkillID = info.ID
	}
	if strings.TrimSpace(gem.NameSpec) == "" {
		gem.NameSpec = info.ID
	}
	next := replaceMainSkill(live, gem)
	s.mu.Lock()
	s.goal.SkillName = gem.NameSpec
	s.goal.SkillTW = displayNameTW(info)
	s.goal.SkillID = gem.SkillID
	s.mu.Unlock()
	s.setSnap(next)
	s.noteTitle("主技能：" + displayNameTW(info))
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	out["part"] = string(partSkill)
	out["skillTw"] = displayNameTW(info)
	if parts := gemPartsPayload(info); len(parts) > 0 {
		out["skillParts"] = parts
	}
	return out
}

func (s *MCPSession) toolEditActive(args map[string]any) map[string]any {
	live := s.live()
	query := firstArg(args, "skill", "skillId")
	if query == "" {
		return toolFail("webpob_edit_active requires skill you chose (id or official name).")
	}
	remove := asBool(args["remove"])
	replaceFrom := firstArg(args, "replace", "from")
	mainIdx := mainSkillGroupIndex(live)
	if remove {
		idx := skillGroupIndexByActive(live, query)
		if idx < 0 {
			return toolFail("webpob_edit_active: no extra skill group matching " + query)
		}
		if idx == mainIdx {
			return toolFail("webpob_edit_active cannot remove the main skill; use webpob_edit_skill.")
		}
		removedID := groupActiveID(live.Skills[idx])
		next := removeSkillGroupAt(live, idx)
		s.setSnap(next)
		s.noteActiveToggle(removedID, "remove")
		s.noteTitle("去掉技能")
		return s.activeEditOut(next, query)
	}
	gem, info := chosenActiveGem(query, live.Level)
	if info == nil || gem.SkillID == "" {
		out := toolFail("webpob_edit_active: 找不到技能「" + query + "」。這不是缺 skill 參數。")
		out["reason"] = "unknownSkill"
		out["query"] = query
		out["candidates"] = suggestActiveSkillCandidates(query, 8)
		return out
	}
	if refused := gemUnlockRefuse(info, live.Level); refused != nil {
		return refused
	}
	if isSupportGem(gem) {
		return toolFail("webpob_edit_active is for active skills, not supports. Use webpob_edit_support.")
	}
	if replaceFrom != "" {
		idx := skillGroupIndexByActive(live, replaceFrom)
		if idx < 0 {
			return toolFail("webpob_edit_active: no skill group matching " + replaceFrom)
		}
		if idx == mainIdx {
			return toolFail("webpob_edit_active cannot replace the main skill; use webpob_edit_skill.")
		}
		next := replaceActiveInGroup(live, idx, gem)
		s.setSnap(next)
		s.noteTitle("技能：" + displayNameTW(info))
		return s.activeEditOut(next, displayNameTW(info))
	}
	if mainSkillID(live) == gem.SkillID {
		return toolFail("that skill is already the main skill; use webpob_edit_skill.")
	}
	already := hasSkill(live, gem.SkillID)
	next := addExtraSkillGroup(live, gem)
	s.setSnap(next)
	if !already {
		s.noteActiveToggle(gem.SkillID, "add")
	}
	s.noteTitle("技能：" + displayNameTW(info))
	return s.activeEditOut(next, displayNameTW(info))
}

func (s *MCPSession) activeEditOut(next Snapshot, skillTw string) map[string]any {
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	out["part"] = string(partSkill)
	out["skillTw"] = skillTw
	s.attachSpiritReservation(out, next)
	return out
}

func (s *MCPSession) toolEditSupport(args map[string]any) map[string]any {
	live := s.live()
	query := firstArg(args, "support", "supportId")
	groupQ := firstArg(args, "skill", "group", "on")
	if query == "" {
		return toolFail("webpob_edit_support requires support you chose.")
	}
	if groupQ == "" {
		return toolFail("webpob_edit_support requires the skill group you chose (skill). Supports attach to that group, not a default recipe.")
	}
	idx := skillGroupIndexByActive(live, groupQ)
	if idx < 0 {
		return toolFail("webpob_edit_support: no skill group matching " + groupQ)
	}
	remove := asBool(args["remove"])
	replaceFrom := firstArg(args, "replace", "from")
	next := live
	title := "輔助"
	active := groupActiveInfo(live.Skills[idx])
	activeID := groupActiveID(live.Skills[idx])
	if remove {
		next = dropSupportAt(live, idx, gemIDFromQuery(query))
		title = "去掉輔助"
	} else {
		info := resolveGem(query)
		if info == nil {
			s.noteFailedSupport(query)
			out := toolFail(unknownSupportHint(query))
			out["reason"] = "unknownSupport"
			attachCompatibleSupports(out, live, idx)
			return out
		}
		g := gemFromInfo(info)
		if g.SkillID == "" || !isSupportGem(g) {
			s.noteFailedSupport(query)
			label := displayNameTW(info)
			if label == "" {
				label = query
			}
			out := toolFail("webpob_edit_support refused: " + label + " is an active skill, not a support gem. Use webpob_edit_active / webpob_edit_skill for actives.")
			out["reason"] = "notASupport"
			attachCompatibleSupports(out, live, idx)
			return out
		}
		if supportSocketedInOtherGroup(live, g.SkillID, idx) && !supportAllowsDuplicate(info) {
			name := displayNameTW(info)
			return map[string]any{
				"ok":        false,
				"error":     "webpob_edit_support refused: " + name + " is already socketed on another skill group. PoE2 does not allow the same support gem on two groups unless gem data says otherwise.",
				"reason":    "duplicateSupport",
				"support":   g.SkillID,
				"supportTw": name,
				"detailTw":  "輔助「" + name + "」已經插在另一個技能組。PoE2 同一顆輔助寶石不能同時插在兩個技能組（除非資料允許重複）。這次沒有寫入。",
			}
		}
		if refused := gemUnlockRefuse(info, live.Level); refused != nil {
			return refused
		}
		if !groupHasGem(live.Skills[idx], g.SkillID) {
			if mismatch := supportIncompatibleWith(info, active); mismatch != "" {
				s.noteFailedSupport(query)
				return incompatibleSupportResult(live, idx, active, info, mismatch)
			}
		}
		if replaceFrom != "" {
			next = dropSupportAt(next, idx, gemIDFromQuery(replaceFrom))
		}
		if !groupHasGem(next.Skills[idx], g.SkillID) {
			next = appendSupportAt(next, idx, g)
		}
		s.clearFailedSupport(query)
		title = displayNameTW(info)
	}
	if sameGemLoadout(live, next) {
		return supportNoopResult(live, idx, query, remove)
	}
	s.setSnap(next)
	if remove {
		s.noteSupportToggle(activeID, gemIDFromQuery(query), "remove")
	} else {
		s.noteSupportToggle(activeID, gemIDFromQuery(query), "add")
	}
	s.noteTitle(title)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	out["part"] = string(partSupport)
	return out
}

func sameGemLoadout(a, b Snapshot) bool {
	if len(a.Skills) != len(b.Skills) {
		return false
	}
	for i := range a.Skills {
		if gemLoadoutKey(a.Skills[i]) != gemLoadoutKey(b.Skills[i]) {
			return false
		}
	}
	return true
}

func gemLoadoutKey(grp SkillGroup) string {
	parts := make([]string, 0, len(grp.Gems))
	for _, g := range grp.Gems {
		parts = append(parts, fmt.Sprintf("%s|%d|%d|%t", g.SkillID, g.Level, g.Quality, g.Disabled))
	}
	return strings.Join(parts, ";")
}

func supportNoopResult(live Snapshot, idx int, query string, remove bool) map[string]any {
	label := strings.TrimSpace(query)
	reason := "noOp"
	detail := "輔助「" + label + "」不在這個技能組上，沒有拿掉，也沒有寫入。"
	if !remove {
		reason = "duplicateSupport"
		detail = "輔助「" + label + "」已經在這個技能組上，等級／品質／啟用狀態都沒變，沒有寫入。"
	}
	out := toolFail("webpob_edit_support made no change: " + detail)
	out["ok"] = false
	out["noop"] = true
	out["progress"] = false
	out["reason"] = reason
	out["support"] = query
	out["detailTw"] = detail
	out["hint"] = detail + " 請改掛其他 compatibleSupports，不要再送同一顆輔助。"
	attachCompatibleSupports(out, live, idx)
	return out
}

func wearableGemLevel(charLevel int) int {
	n := maxWearableGemLevel(charLevel)
	if n < 1 {
		return 1
	}
	if n > maxSkillGemLevel {
		return maxSkillGemLevel
	}
	return n
}

func fillWearableGemLevel(g *Gem, charLevel int) {
	if g == nil {
		return
	}
	if g.Level <= 0 {
		g.Level = wearableGemLevel(charLevel)
	}
}

func chosenActiveGem(query string, charLevel int) (Gem, *GemInfo) {
	info := resolveGem(query)
	if info == nil {
		return Gem{}, nil
	}
	gem := Gem{
		NameSpec: info.En,
		SkillID:  playerSkillID(info),
		Level:    wearableGemLevel(charLevel),
		Quality:  20,
	}
	if gem.SkillID == "" {
		gem.SkillID = info.ID
	}
	if strings.TrimSpace(gem.NameSpec) == "" {
		gem.NameSpec = info.ID
	}
	return gem, info
}

func gemIDFromQuery(query string) string {
	info := resolveGem(query)
	if info == nil {
		return strings.TrimSpace(query)
	}
	g := gemFromInfo(info)
	if g.SkillID != "" {
		return g.SkillID
	}
	id := playerSkillID(info)
	if id == "" {
		id = info.ID
	}
	return id
}

func skillGroupIndexByActive(s Snapshot, query string) int {
	q := strings.TrimSpace(query)
	if q == "" {
		return -1
	}
	if strings.EqualFold(q, "main") {
		return mainSkillGroupIndex(s)
	}
	want := gemIDFromQuery(q)
	for i, grp := range s.Skills {
		if groupActiveID(grp) == want {
			return i
		}
		for _, g := range grp.Gems {
			if g.SkillID == want || strings.EqualFold(g.NameSpec, q) {
				return i
			}
		}
	}
	return -1
}

func groupActiveID(grp SkillGroup) string {
	for _, g := range grp.Gems {
		if !isSupportGem(g) {
			return g.SkillID
		}
	}
	return ""
}

func groupActiveInfo(grp SkillGroup) *GemInfo {
	for _, g := range grp.Gems {
		if isSupportGem(g) {
			continue
		}
		info := LookupGem(g.SkillID)
		if info == nil {
			info = LookupGem(g.NameSpec)
		}
		if info != nil {
			return info
		}
	}
	return nil
}

func groupHasGem(grp SkillGroup, skillID string) bool {
	if skillID == "" {
		return false
	}
	for _, g := range grp.Gems {
		if gemIDsEqual(g.SkillID, skillID) {
			return true
		}
	}
	return false
}

func supportAllowsDuplicate(info *GemInfo) bool {
	if info == nil {
		return false
	}
	for _, t := range info.Tags {
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "allowduplicate", "allow_duplicate", "duplicateok":
			return true
		}
	}
	return false
}

func supportSocketedInOtherGroup(snap Snapshot, skillID string, except int) bool {
	if skillID == "" {
		return false
	}
	for i, grp := range snap.Skills {
		if i == except {
			continue
		}
		if groupHasGem(grp, skillID) {
			return true
		}
	}
	return false
}

func appendSupportAt(s Snapshot, idx int, g Gem) Snapshot {
	out := cloneSnap(s)
	if idx < 0 || idx >= len(out.Skills) {
		out.Skills = append(out.Skills, SkillGroup{Gems: []Gem{g}})
		return out
	}
	if groupHasGem(out.Skills[idx], g.SkillID) {
		return out
	}
	out.Skills[idx].Gems = append(out.Skills[idx].Gems, g)
	return out
}

func dropSupportAt(s Snapshot, idx int, skillID string) Snapshot {
	if skillID == "" || idx < 0 || idx >= len(s.Skills) {
		return cloneSnap(s)
	}
	out := cloneSnap(s)
	kept := make([]Gem, 0, len(out.Skills[idx].Gems))
	for _, g := range out.Skills[idx].Gems {
		if gemIDsEqual(g.SkillID, skillID) {
			continue
		}
		kept = append(kept, g)
	}
	out.Skills[idx].Gems = kept
	return out
}

func addExtraSkillGroup(s Snapshot, g Gem) Snapshot {
	fillWearableGemLevel(&g, s.Level)
	out := cloneSnap(s)
	if g.SkillID != "" && hasSkill(out, g.SkillID) {
		return out
	}
	out.Skills = append(out.Skills, SkillGroup{Gems: []Gem{g}})
	return out
}

func removeSkillGroupAt(s Snapshot, idx int) Snapshot {
	if idx < 0 || idx >= len(s.Skills) {
		return cloneSnap(s)
	}
	out := cloneSnap(s)
	out.Skills = append(append([]SkillGroup(nil), out.Skills[:idx]...), out.Skills[idx+1:]...)
	return out
}

func replaceActiveInGroup(s Snapshot, idx int, main Gem) Snapshot {
	fillWearableGemLevel(&main, s.Level)
	out := cloneSnap(s)
	if idx < 0 || idx >= len(out.Skills) {
		return out
	}
	gems := []Gem{main}
	for _, g := range out.Skills[idx].Gems {
		if isSupportGem(g) {
			gems = append(gems, g)
		}
	}
	out.Skills[idx].Gems = gems
	return out
}

func (s *MCPSession) toolEditEquipment(args map[string]any) map[string]any {
	live := s.live()
	if bad := malformedEquipmentArgs(args); bad != nil {
		return bad
	}
	if asBool(args["remove"]) {
		slot := normalizeEquipmentSlot(firstArg(args, "slot"))
		if slot == "" {
			return toolFail("webpob_edit_equipment remove requires slot you chose.")
		}
		next := removeItemSlot(live, slot)
		s.setSnap(next)
		s.noteTitle("卸下：" + slot)
		out := compactBuild(next)
		out["ok"] = true
		out["operation"] = OpLocal
		out["kind"] = string(ChangeLocal)
		out["part"] = string(partItem)
		return out
	}
	it := itemFromModel(args)
	omittedBase := false
	preservedBase := ""
	if reused, omitted := equipmentArgsWithCurrentBase(live, args); omitted {
		omittedBase = true
		preservedBase = asString(reused["base"])
		if preservedBase != "" {
			it = itemFromModel(reused)
		}
	}
	if len(it.Lines) == 0 {
		items := itemsFromModel(firstPresent(args, "item", "equipment"))
		if len(items) > 0 {
			it = items[0]
		}
	}
	if it.Slot == "" || len(it.Lines) == 0 {
		return toolFail("webpob_edit_equipment requires the item you chose (slot plus base/name/lines). Slot alone is not enough.")
	}
	if normalizeEquipmentSlot(it.Slot) == "Weapon 2" {
		if w := illegalOffhandWarning(slotItem(live, "Weapon 1"), it); w != nil {
			out := toolFail("webpob_edit_equipment refused: " + asString(w["detailTw"]))
			out["reason"] = asString(w["reason"])
			out["detailTw"] = asString(w["detailTw"])
			out["hint"] = asString(w["detailTw"])
			attachCurrentSlotFacts(out, live, it.Slot)
			compact := compactBuild(live)
			out["items"] = compact["items"]
			out["emptySlots"] = emptyCoreSlots(live)
			return out
		}
	}
	if omittedBase && preservedBase == "" {
		current := slotItem(live, it.Slot)
		out := toolFail("webpob_edit_equipment refused: base was omitted and this slot has no current non-unique base to reuse.")
		out["reason"] = "missingBase"
		detail := "這次只提供了詞綴，沒有提供底材，也無法沿用目前裝備，所以沒有寫入。請明確指定一個真實底材。"
		if base := itemBaseOf(current); base != nil {
			detail += "目前這格的底材是 " + base.Name + "。"
		}
		suggestions := suggestWearableBases(baseHint{Slot: it.Slot, Class: live.ClassName, Skill: LookupGem(mainSkillID(live)), Level: live.Level}, 5)
		if len(suggestions) > 0 {
			out["suggestedBases"] = suggestions
			detail += "可選底材例如 " + suggestedBasesWithLevels(suggestions) + "。"
		}
		out["slot"] = it.Slot
		out["detailTw"] = detail
		out["hint"] = detail
		return out
	}
	fixed, resolved, itemWarns := resolveItemsForWrite([]Item{it}, baseHint{
		Class:         live.ClassName,
		Skill:         LookupGem(mainSkillID(live)),
		Level:         live.Level,
		Calc:          sessionCalc(s),
		RejectGeneric: true,
	})
	if len(fixed) == 0 {
		out := toolFail("webpob_edit_equipment refused to write this item: an affix cannot exist on that base, a value is outside the embedded tier range, the line is still a catalog (lo-hi) range instead of a rolled value, prefix/suffix count exceeds the rarity limit, or two explicits share the same mod group.")
		n := s.noteRefusedItem(itemWriteFingerprint(it))
		if n > 1 {
			out["repeated"] = true
			out["repeatCount"] = n
		}
		attachResolvedBases(out, resolved, itemWarns)
		pick := map[string]any{}
		for _, w := range itemWarns {
			switch asString(w["reason"]) {
			case "uniqueNameOnRare", "uniqueOnlyMod", "unknownUnique", "wrongSlot", "unknownBase", "unobtainableAffix", "invalidAffixFormat", "unrolledAffix", "tooManyPrefixes", "tooManySuffixes", "duplicateModGroup", "affixTooHighIlvl", "itemLevelTooHigh", "itemReqLevelTooHigh", "rawBaseStat", "twoHandedOffhand", "crossbowNoQuiver":
				pick = w
			}
			if len(pick) > 0 {
				break
			}
		}
		if len(pick) == 0 && len(itemWarns) > 0 {
			pick = itemWarns[0]
		}
		if r := asString(pick["reason"]); r != "" {
			out["reason"] = r
		}
		if sb := pick["suggestedBases"]; sb != nil {
			out["suggestedBases"] = sb
		} else if r := asString(out["reason"]); r == "unknownBase" || r == "wrongSlot" {
			if suggest := suggestWearableBases(baseHint{Slot: it.Slot, Class: live.ClassName, Skill: LookupGem(mainSkillID(live)), Level: live.Level}, 5); len(suggest) > 0 {
				out["suggestedBases"] = suggest
			}
		}
		if lr := asString(pick["legalRange"]); lr != "" {
			out["legalRange"] = lr
		}
		if alts := pick["legalRolled"]; alts != nil {
			out["legalRolled"] = alts
		}
		if prefs := pick["legalPrefixes"]; prefs != nil {
			out["legalPrefixes"] = prefs
		}
		if sfx := pick["legalSuffixes"]; sfx != nil {
			out["legalSuffixes"] = sfx
		}
		if line := asString(pick["line"]); line != "" {
			out["illegalLine"] = line
		}
		if d := asString(pick["detailTw"]); d != "" {
			out["detailTw"] = d
		}
		if lines := pick["prefixLines"]; lines != nil {
			out["prefixLines"] = lines
		}
		if lines := pick["suffixLines"]; lines != nil {
			out["suffixLines"] = lines
		}
		if lines := pick["illegalLines"]; lines != nil {
			out["illegalLines"] = lines
		}
		if lines := pick["illegalPrefixes"]; lines != nil {
			out["illegalPrefixes"] = lines
		}
		if lines := pick["illegalSuffixes"]; lines != nil {
			out["illegalSuffixes"] = lines
		}
		if lines := pick["keepPrefixes"]; lines != nil {
			out["keepPrefixes"] = lines
		}
		if lines := pick["keepSuffixes"]; lines != nil {
			out["keepSuffixes"] = lines
		}
		if facts := pick["defensiveAffixFacts"]; facts != nil {
			out["defensiveAffixFacts"] = facts
		}
		if n := pick["legalCount"]; n != nil {
			out["legalCount"] = n
		}
		if n := pick["count"]; n != nil {
			out["count"] = n
		}
		if n := pick["limit"]; n != nil {
			out["limit"] = n
		}
		for _, k := range []string{"requiredItemLevel", "itemLevel", "characterLevel", "legalIlvlCap", "bestLegalTier", "maxLegalIlvl"} {
			if pick[k] != nil {
				out[k] = pick[k]
			}
		}
		if tag := asString(pick["spawnTag"]); tag != "" {
			out["spawnTag"] = tag
			out["spawnWeight"] = pick["spawnWeight"]
		}
		if en := asString(pick["uniqueEn"]); en != "" {
			out["uniqueEn"] = en
			out["uniqueTw"] = pick["uniqueTw"]
			out["uniqueBase"] = pick["uniqueBase"]
			out["uniqueSlot"] = pick["uniqueSlot"]
		}
		if pick["exampleArgs"] != nil {
			out["exampleArgs"] = pick["exampleArgs"]
		} else if r := asString(out["reason"]); r == "unknownUnique" || r == "uniqueNameOnRare" || r == "uniqueOnlyMod" {
			attachUniqueWriteExample(out, it, nil)
		}
		attachCurrentSlotFacts(out, live, it.Slot)
		if asString(out["reason"]) == "unknownBase" {
			out["error"] = "webpob_edit_equipment refused: this base is not in the WebPoB catalog (unknownBase). Use a suggestedBases English name wearable at this character level."
			hint := "底材不在資料庫，沒有寫入。"
			if names := suggestedBasesWithLevels(warningMaps(out["suggestedBases"])); names != "" {
				hint += " 角色等級 " + strconv.Itoa(live.Level) + " 可穿的真實底材例如 " + names + "。請用其中一個英文底材名再寫。"
			}
			if cur := asString(out["currentItem"]); cur != "" {
				hint += " 目前這格是 " + cur + "。"
			}
			if n > 1 {
				hint += " 同一底材已拒絕 " + strconv.Itoa(n) + " 次，再送也不會寫入。"
			}
			hint += " 這次呼叫沒有寫入。請用 suggestedBases 裡目前等級可穿的英文底材，不要再用這個不存在的名字或戰役 lv0–16 手套。"
			out["hint"] = hint
		} else if asString(out["reason"]) == "tooManyPrefixes" || asString(out["reason"]) == "tooManySuffixes" {
			hint := asString(out["detailTw"])
			if hint == "" {
				hint = "前綴／後綴數量超過稀有上限，沒有寫入。"
			}
			if illegal := asStrings(out["illegalLines"]); len(illegal) > 0 {
				lead := "不合法：" + strings.Join(illegal, "、") + "。"
				if !strings.Contains(hint, lead) {
					hint = lead + hint
				}
			}
			if extra := legalPrefixSuffixHintTW(asStrings(out["legalPrefixes"]), asStrings(out["legalSuffixes"])); extra != "" && !strings.Contains(hint, "此欄可寫前綴") && !strings.Contains(hint, "此欄可寫後綴") {
				hint += extra
			}
			hint += " 立刻刪掉 illegalLines／illegalSuffixes／illegalPrefixes 列出的那幾條，留下 keepPrefixes／keepSuffixes，再用 legalPrefixes／legalSuffixes 的成品一次寫入。host 不會幫你選裝。不要對同一護符／戒指／腰帶重寫幾十次。"
			if facts, ok := out["defensiveAffixFacts"].(map[string]any); ok {
				if note := asString(facts["noteTw"]); note != "" && !strings.Contains(hint, "防禦詞綴事實") {
					hint += " " + note
				}
			}
			out["hint"] = hint
		} else if asString(out["reason"]) == "unknownUnique" {
			hint := asString(out["detailTw"])
			if hint == "" {
				hint = "Rarity: UNIQUE 必須是傳奇目錄裡的真實傳奇，並寫入該傳奇的官方詞綴。"
			}
			if ex := uniqueWriteExampleJSON(it.Slot, nil); ex != "" && !strings.Contains(hint, ex) {
				hint += " 可直接用 exampleArgs，例如 " + ex + "。"
			}
			out["hint"] = hint
		} else if asString(out["reason"]) == "twoHandedOffhand" || asString(out["reason"]) == "crossbowNoQuiver" {
			hint := asString(out["detailTw"])
			if hint == "" {
				hint = "主手是雙手武器或十字弓，不能再寫 Weapon 2 箭袋／副手。沒有寫入。"
			}
			out["hint"] = hint
		} else if asString(out["reason"]) == "uniqueOnlyMod" || asString(out["reason"]) == "uniqueNameOnRare" {
			hint := asString(out["detailTw"])
			if hint == "" {
				hint = "傳奇專屬詞綴不能寫在 Rarity: RARE 上。請用 rarity: \"UNIQUE\" 與傳奇目錄的 name／base 裝備完整傳奇，不要把傳奇詞綴貼到稀有物品上。"
			}
			out["hint"] = hint
		} else if asString(out["reason"]) == "invalidAffixFormat" {
			hint := asString(out["detailTw"])
			if hint == "" {
				hint = "詞綴缺少必要數值，沒有寫入。請寫骰出的成品數字，例如 18% increased Attack Speed。"
			}
			out["hint"] = hint
		} else if asString(out["reason"]) == "unobtainableAffix" {
			illegal := asString(out["illegalLine"])
			hint := "詞綴不能寫入這個底材。"
			if illegal != "" {
				hint = "詞綴「" + illegal + "」不能寫入這個底材。"
			}
			if cur := asString(out["currentItem"]); cur != "" {
				hint += " 目前這格是 " + cur + "。"
			} else if asBool(out["currentEmpty"]) {
				hint += " 目前這格是空的。"
			}
			if names := legalRolledNames(out["legalRolled"]); names != "" {
				hint += " 可寫入例如 " + names + "。"
			} else if lr := asString(out["legalRange"]); lr != "" && !strings.HasPrefix(lr, "none ") {
				hint += " 請把數值改成 legalRange 列出的某一層裡的單一骰值。"
			}
			if extra := legalPrefixSuffixHintTW(asStrings(out["legalPrefixes"]), asStrings(out["legalSuffixes"])); extra != "" && !strings.Contains(hint, "前綴") {
				hint += " 請用 legalPrefixes／legalSuffixes 的成品補滿前綴與後綴。"
			}
			hint += " 終局稀有請寫滿 3 前綴 + 3 後綴。"
			if facts, ok := out["defensiveAffixFacts"].(map[string]any); ok {
				if note := asString(facts["noteTw"]); note != "" && !strings.Contains(hint, "防禦詞綴事實") {
					hint += " " + note
				}
			}
			if n > 1 {
				hint += " 同一條已拒絕 " + strconv.Itoa(n) + " 次，再送同一條也不會寫入。"
			}
			out["hint"] = hint
		} else if asString(out["reason"]) == "rawBaseStat" {
			illegal := asString(out["illegalLine"])
			hint := "底材固有數值不能當詞綴寫入。"
			if illegal != "" {
				hint = "「" + illegal + "」是底材固有數值，不是可骰詞綴，沒有寫入。"
			}
			hint += " 請刪掉 attacks per second／傷害區間／暴擊率這類底材行，改寫 legalRolled 成品詞綴。"
			out["hint"] = hint
		} else if asString(out["reason"]) == "affixTooHighIlvl" || asString(out["reason"]) == "itemLevelTooHigh" || asString(out["reason"]) == "itemReqLevelTooHigh" {
			hint := asString(out["detailTw"])
			if hint == "" {
				hint = "詞綴、物品等級或底材需求等級高過目前角色等級，沒有寫入。"
			}
			if cap := asInt(out["legalIlvlCap"]); cap > 0 && !strings.Contains(hint, "合法 ilvl 上限") {
				hint += " 合法 ilvl 上限是 " + strconv.Itoa(cap) + "。"
			}
			if names := suggestedBasesWithLevels(warningMaps(out["suggestedBases"])); names != "" && asString(out["reason"]) == "itemReqLevelTooHigh" {
				hint += " 立刻改用 suggestedBases 例如 " + names + "。"
			} else if names := legalRolledNames(out["legalRolled"]); names != "" {
				hint += " 此上限可寫例如 " + names + "。"
			}
			hint += " 不要再送同一條高 ilvl／高需求詞綴。"
			out["hint"] = hint
		} else if n > 1 {
			out["hint"] = "這件物品剛才已經被拒絕 " + strconv.Itoa(n) + " 次，不要用同一組詞綴再寫。請把數值改成 legalRange 列出的某一層裡的單一骰值（不要寫 +(60-79) 這種層級範圍），或先填 emptySlots 裡的其他空欄、點天賦、webpob_calc。"
		}
		return out
	}
	it = fixed[0]
	if normalizeEquipmentSlot(it.Slot) == "Weapon 2" {
		if w := illegalOffhandWarning(slotItem(live, "Weapon 1"), it); w != nil {
			out := toolFail("webpob_edit_equipment refused: " + asString(w["detailTw"]))
			out["reason"] = asString(w["reason"])
			out["detailTw"] = asString(w["detailTw"])
			out["hint"] = asString(w["detailTw"])
			attachCurrentSlotFacts(out, live, it.Slot)
			compact := compactBuild(live)
			out["items"] = compact["items"]
			out["emptySlots"] = emptyCoreSlots(live)
			return out
		}
	}
	fp := itemWriteFingerprint(it)
	curSlotItem := slotItem(live, it.Slot)
	if itemWriteFingerprint(curSlotItem) == fp && fp != "" && itemDeclaredItemLevel(curSlotItem) == itemDeclaredItemLevel(it) {
		n := s.noteWrittenItem(fp)
		out := equipmentUnchangedResult(live, it, n)
		attachResolvedBases(out, resolved, itemWarns)
		return out
	}
	prev := itemWriteFingerprint(slotItem(live, it.Slot))
	s.recordSlotWrite(it.Slot, prev)
	s.noteWrittenItem(fp)
	s.recordSlotWrite(it.Slot, fp)
	next := upsertItem(live, it)
	title := "裝備"
	if n := itemCatalogBase(it); n != "" {
		title = "裝備：" + n
	} else if len(it.Lines) >= 2 {
		title = "裝備：" + it.Lines[1]
	}
	s.setSnap(next)
	s.noteTitle(title)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	out["part"] = string(partItem)
	attachResolvedBases(out, resolved, itemWarns)
	if row := itemGearTierReport(it, next.Level); row != nil {
		out["writtenGearTier"] = row
	}
	attachGearTiers(out, next)
	return out
}

func legalRolledNames(v any) string {
	switch t := v.(type) {
	case []string:
		if len(t) == 0 {
			return ""
		}
		n := len(t)
		if n > 4 {
			n = 4
		}
		return strings.Join(t[:n], "；")
	case []any:
		var parts []string
		for _, x := range t {
			if s := strings.TrimSpace(asString(x)); s != "" {
				parts = append(parts, s)
			}
			if len(parts) >= 4 {
				break
			}
		}
		return strings.Join(parts, "；")
	default:
		return ""
	}
}

func attachCurrentSlotFacts(out map[string]any, live Snapshot, slot string) {
	if out == nil {
		return
	}
	slot = normalizeEquipmentSlot(slot)
	if slot != "" {
		out["slot"] = slot
	}
	current := slotItem(live, slot)
	if !itemSlotFilled(current) {
		out["currentEmpty"] = true
		return
	}
	if label := itemSlotLabel(current); label != "" {
		out["currentItem"] = label
	}
	if base := itemCatalogBase(current); base != "" {
		out["currentBase"] = base
	}
	if b := itemBaseOf(current); b != nil {
		if zh := strings.TrimSpace(b.ZhTw); zh != "" {
			out["currentZhTw"] = zh
		}
	}
	if name := itemRareName(current.Lines); name != "" {
		out["currentName"] = name
	}
	if row := itemGearTierReport(current, live.Level); row != nil {
		out["currentGearTier"] = row
	}
}

func equipmentUnchangedResult(live Snapshot, attempted Item, n int) map[string]any {
	current := slotItem(live, attempted.Slot)
	label := itemSlotLabel(current)
	base := itemCatalogBase(current)
	zh := ""
	if b := itemBaseOf(current); b != nil {
		zh = strings.TrimSpace(b.ZhTw)
	}
	hint := "這格沒有變。"
	if label != "" {
		hint = "目前這格是 " + label + "。這次寫入沒有改格子。"
	}
	if base != "" {
		hint += " 不要再送同一件 " + base + "。"
	} else {
		hint += " 不要再送同一件。"
	}
	hint += " 目前角色等級 " + strconv.Itoa(live.Level) + "。請改 campaignGear／emptySlots 其他欄、webpob_edit_level 下一個未抽查階段，或 webpob_edit_level 回到終局。這次呼叫沒有被擋住。"
	out := map[string]any{
		"ok":          false,
		"noop":        true,
		"progress":    false,
		"unchanged":   true,
		"repeated":    true,
		"repeatCount": n,
		"reason":      "noop",
		"slot":        attempted.Slot,
		"liveLevel":   live.Level,
		"currentItem": label,
		"currentBase": base,
		"currentZhTw": zh,
		"operation":   OpLocal,
		"kind":        string(ChangeLocal),
		"part":        string(partItem),
		"hint":        hint,
	}
	if name := itemRareName(current.Lines); name != "" {
		out["currentName"] = name
	}
	if attemptedBase := itemCatalogBase(attempted); attemptedBase != "" {
		out["attemptedBase"] = attemptedBase
	}
	compact := compactBuild(live)
	out["items"] = compact["items"]
	out["emptySlots"] = emptyCoreSlots(live)
	if left := campaignGearLeft(live); len(left) > 0 {
		out["campaignGear"] = left
	}
	if suggest := suggestWearableBases(baseHint{Slot: attempted.Slot, Level: live.Level}, 6); len(suggest) > 0 {
		out["suggestedBases"] = suggest
	}
	return out
}

func removeItemSlot(s Snapshot, slot string) Snapshot {
	slot = normalizeEquipmentSlot(strings.TrimSpace(slot))
	out := cloneSnap(s)
	if slot == "" {
		return out
	}
	kept := make([]Item, 0, len(out.Items))
	for _, it := range out.Items {
		if normalizeEquipmentSlot(it.Slot) == slot {
			continue
		}
		kept = append(kept, it)
	}
	out.Items = kept
	for i := range out.ItemSets {
		slots := make([]Item, 0, len(out.ItemSets[i].Slots))
		for _, sl := range out.ItemSets[i].Slots {
			if normalizeEquipmentSlot(sl.Slot) == slot {
				continue
			}
			slots = append(slots, sl)
		}
		out.ItemSets[i].Slots = slots
	}
	return out
}

func (s *MCPSession) toolEditGem(args map[string]any) map[string]any {
	live := s.live()
	query := firstArg(args, "skill", "gem", "support")
	if query == "" {
		return toolFail("webpob_edit_gem requires the gem you chose (skill).")
	}
	_, hasLevel := args["level"]
	_, hasQuality := args["quality"]
	_, hasEnabled := args["enabled"]
	_, hasCount := args["count"]
	_, hasStage := args["stage"]
	_, hasPart := args["skillPart"]
	_, hasStat := args["statSet"]
	hasMinion := firstArg(args, "minion", "skillMinion") != "" || args["minion"] != nil
	_, hasMinionSkill := args["minionSkill"]
	_, hasMinionSet := args["minionItemSet"]
	_, hasName := args["nameSpec"]
	if !hasLevel && !hasQuality && !hasEnabled && !hasCount && !hasStage && !hasPart && !hasStat && !hasMinion && !hasMinionSkill && !hasMinionSet && !hasName {
		return toolFail("webpob_edit_gem requires a gem field you chose (level, quality, enabled, count, stage, skillPart, statSet, minion).")
	}
	grpIdx, gemIdx := findGemIndex(live, firstArg(args, "group", "on"), query)
	if grpIdx == -2 {
		return toolFail("webpob_edit_gem: gem is on more than one group; pass group.")
	}
	if grpIdx < 0 || gemIdx < 0 {
		return toolFail("webpob_edit_gem: no gem matching " + query)
	}
	next := cloneSnap(live)
	if hasLevel {
		n := asInt(args["level"])
		if n < 1 {
			n = wearableGemLevel(live.Level)
		}
		wear := maxWearableGemLevel(live.Level)
		if n > wear {
			need := gemRequiredCharacterLevel(n)
			out := toolFail(fmt.Sprintf("webpob_edit_gem refused: gem level %d exceeds what character level %d can equip (max %d, required character level %d). Do not set gem level to the character level.", n, live.Level, wear, need))
			out["reason"] = "gemLevelTooHigh"
			out["gemLevel"] = n
			out["characterLevel"] = live.Level
			out["wearableMax"] = wear
			out["requiredCharacterLevel"] = need
			out["hint"] = fmt.Sprintf("寶石等級 %d 這個角色等級 %d 裝備不了（上限 %d，需求角色等級 %d）。請改成 1–%d，不要把寶石等級設成角色等級。", n, live.Level, wear, need, wear)
			return out
		}
		next.Skills[grpIdx].Gems[gemIdx].Level = n
	}
	if hasQuality {
		q := asInt(args["quality"])
		if q < 0 {
			q = 0
		}
		next.Skills[grpIdx].Gems[gemIdx].Quality = q
	}
	if hasEnabled {
		next.Skills[grpIdx].Gems[gemIdx].Disabled = !asBool(args["enabled"])
	}
	if hasCount {
		next.Skills[grpIdx].Gems[gemIdx].Count = asInt(args["count"])
	}
	if hasStage {
		next.Skills[grpIdx].Gems[gemIdx].StageCount = asInt(args["stage"])
	}
	if hasPart {
		part := asInt(args["skillPart"])
		g := next.Skills[grpIdx].Gems[gemIdx]
		info := LookupGem(g.SkillID)
		if info == nil {
			info = LookupGem(g.NameSpec)
		}
		if info != nil && len(info.Parts) > 1 && (part < 1 || part > len(info.Parts)) {
			out := toolFail(fmt.Sprintf("webpob_edit_gem refused: skillPart %d out of range for %s (valid: 1..%d).", part, displayNameTW(info), len(info.Parts)))
			out["reason"] = "invalidSkillPart"
			out["skillParts"] = gemPartsPayload(info)
			return out
		}
		next.Skills[grpIdx].Gems[gemIdx].SkillPart = part
	}
	if hasStat {
		next.Skills[grpIdx].Gems[gemIdx].StatSet = asInt(args["statSet"])
	}
	if hasMinion {
		next.Skills[grpIdx].Gems[gemIdx].SkillMinion = firstArg(args, "minion", "skillMinion")
	}
	if hasMinionSkill {
		next.Skills[grpIdx].Gems[gemIdx].SkillMinionSkill = asInt(args["minionSkill"])
	}
	if hasMinionSet {
		next.Skills[grpIdx].Gems[gemIdx].SkillMinionItemSet = firstArg(args, "minionItemSet")
	}
	if hasName {
		next.Skills[grpIdx].Gems[gemIdx].NameSpec = firstArg(args, "nameSpec")
	}
	s.setSnap(next)
	s.noteTitle("寶石等級")
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	out["part"] = string(partSkill)
	// Top-level "level" stays the character level from compactBuild; the gem's
	// own level is reported separately so the two never collide.
	out["level"] = next.Level
	out["gemLevel"] = next.Skills[grpIdx].Gems[gemIdx].Level
	out["quality"] = next.Skills[grpIdx].Gems[gemIdx].Quality
	if next.Skills[grpIdx].Gems[gemIdx].SkillPart > 0 {
		out["skillPart"] = next.Skills[grpIdx].Gems[gemIdx].SkillPart
	}
	s.attachSpiritReservation(out, next)
	return out
}

func findGemIndex(s Snapshot, groupQ, gemQ string) (grpIdx, gemIdx int) {
	want := gemIDFromQuery(gemQ)
	if want == "" {
		return -1, -1
	}
	if groupQ != "" {
		idx := skillGroupIndexByActive(s, groupQ)
		if idx < 0 {
			return -1, -1
		}
		for j, g := range s.Skills[idx].Gems {
			if gemIDsEqual(g.SkillID, want) {
				return idx, j
			}
		}
		return idx, -1
	}
	found, gi := -1, -1
	for i, grp := range s.Skills {
		for j, g := range grp.Gems {
			if !gemIDsEqual(g.SkillID, want) {
				continue
			}
			if found >= 0 {
				return -2, -1
			}
			found, gi = i, j
		}
	}
	return found, gi
}

func (s *MCPSession) toolEditLevel(args map[string]any) map[string]any {
	live := s.live()
	if _, ok := args["level"]; !ok {
		return toolFail("webpob_edit_level requires level you chose.")
	}
	n := asInt(args["level"])
	if n <= 0 {
		return toolFail("webpob_edit_level requires a positive level you chose.")
	}
	requested := n
	if n > 100 {
		n = 100
	}
	from := live.Level
	campaignEarlyNote := ""
	if n < 90 {
		campaignEarlyNote = s.campaignBeforeEndgameNote()
	}
	leftStage := map[string]any{}
	if from != n {
		leftStage = s.flushStageBeingLeft(from)
	} else if !s.calcNeedsRefresh() {
		s.saveStageSnap(from, live)
		if calc := sessionCalc(s); calcLooksLive(calc) {
			s.saveStageCalc(from, calc)
		}
	}
	var next Snapshot
	restored := false
	if saved, ok := s.loadStageSnap(n); ok {
		next = saved
		next.Level = n
		restored = true
	} else {
		next = cloneSnap(live)
		next.Level = n
		next = fitSnapshotToLevel(next)
	}
	if !restored && (displayedAscendancyCount(next) > maxAscendancyForLevel(n) || displayedPassiveCount(next) > displayedPassiveBudget(n)) {
		next = fitSnapshotToLevel(next)
	} else if restored && (displayedAscendancyCount(next) > maxAscendancyForLevel(n) || displayedPassiveCount(next) > displayedPassiveBudget(n)) {
		next = fitSnapshotToLevel(next)
	}
	if n < 90 {
		next = scaleSnapshotGemsToWearable(next)
	}
	s.setSnap(next)
	s.noteTitle("等級")
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	out["fromLevel"] = from
	if requested != n {
		out["requestedLevel"] = requested
		out["clampedLevel"] = n
		out["hint"] = "PoE2 角色等級最高 100。已寫入 100，沒有默默丟掉這次切換。"
	}
	if restored {
		out["restoredStage"] = true
	} else if from != n {
		out["fittedToLevel"] = true
	}
	have := displayedPassiveCount(next)
	budget := displayedPassiveBudget(n)
	asc := displayedAscendancyCount(next)
	out["allocatedPassives"] = have
	out["passiveBudget"] = budget
	out["ascendancyUsed"] = asc
	out["treeFitsLevel"] = have <= budget
	s.attachStageFit(out, next)
	if restored {
		savedCalc, _ := s.loadStageCalc(n)
		calc := s.applyRestoredSnapshot(next, savedCalc)
		if calcLooksLive(calc) {
			out["restoredCalcFresh"] = true
			out["quoteTheseNumbers"] = true
			out["hint"] = "已還原等級 " + strconv.Itoa(n) + " 上次存的整套天賦／昇華／寶石／裝備／珠寶／藥劑，並已套用且計算。這次 calc 才是目前 " + strconv.Itoa(n) + " 的數字，不要引用其他等級的 DPS／生命／抗性，也不要重寫天賦（不要送 2..123 連續假 nodeId）。這次呼叫沒有被擋住。"
		} else {
			out["hint"] = "已還原等級 " + strconv.Itoa(n) + " 上次存的整套天賦／昇華／寶石／裝備。請立刻 webpob_apply 再 webpob_calc，不要把上一階段的 DPS／生命當成這一級，也不要重寫天賦。這次呼叫沒有被擋住。"
		}
	} else if from != n {
		if sb := suggestedBasesBySlotForLevel(next, 3); len(sb) > 0 {
			out["suggestedBasesBySlot"] = sb
		}
		out["hint"] = "這個等級還沒存檔。已把超過這等級預算的天賦與超過能裝備上限的寶石收到等級 " + strconv.Itoa(n) + " 的上限（低於上限的寶石沒有被拉高）。請改用 suggestedBasesBySlot 裡該等級可穿的真實英文底材再 apply。只改天賦不算這個階段重建。回到終局會還原剛才存的 99 套。"
		if trimmed := displayedPassiveCount(live) - displayedPassiveCount(next); trimmed > 0 {
			out["trimmedPassives"] = trimmed
		}
	}
	if campaignEarlyNote != "" {
		if asString(out["hint"]) != "" {
			out["hint"] = asString(out["hint"]) + " " + campaignEarlyNote
		} else {
			out["hint"] = campaignEarlyNote
		}
	}
	if probs := s.stageSetupProblemsHere(next); len(probs) > 0 {
		if extra := stageProblemsHintFor(probs); extra != "" {
			if asString(out["hint"]) != "" {
				out["hint"] = asString(out["hint"]) + " " + extra
			} else {
				out["hint"] = extra
			}
		}
	}
	if left := campaignGearLeft(next); len(left) > 0 {
		out["campaignGear"] = left
		if hint := campaignGearHint(next); hint != "" {
			if asString(out["hint"]) != "" {
				out["hint"] = asString(out["hint"]) + "\n" + hint
			} else {
				out["hint"] = hint
			}
		}
	}
	for k, v := range leftStage {
		if k == "stageLeaveHint" {
			continue
		}
		out[k] = v
	}
	if leave := asString(leftStage["stageLeaveHint"]); leave != "" {
		if asString(out["hint"]) != "" {
			out["hint"] = leave + " " + asString(out["hint"])
		} else {
			out["hint"] = leave
		}
	}
	s.attachMeasuredWorkNotes(out, n >= 90)
	attachPassiveFrontiers(out, next)
	return out
}

func (s *MCPSession) toolReadNotes() map[string]any {
	live := s.live()
	return map[string]any{
		"ok":        true,
		"operation": OpInspect,
		"notes":     live.Notes,
	}
}

func (s *MCPSession) toolEditNotes(args map[string]any) map[string]any {
	notes := strings.TrimSpace(asString(firstPresent(args, "notes", "note", "text")))
	if notes == "" {
		return toolFail("webpob_edit_notes requires notes you chose.")
	}
	clean := stripInternalNoteFlags(notes)
	clean = rewriteUnmeasuredStageClaims(clean, s.measuredLevelList())
	live := s.live()
	next := cloneSnap(live)
	if asBool(args["append"]) {
		next = appendNote(next, clean)
		next.Notes = rewriteUnmeasuredStageClaims(stripInternalNoteFlags(next.Notes), s.measuredLevelList())
	} else {
		next.Notes = clean
	}
	s.setSnap(next)
	s.rememberNotesFingerprint(next)
	s.noteTitle("筆記")
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	out["notes"] = next.Notes
	out["hint"] = "筆記已寫入，這不是給玩家的聊天回覆。請用白話記錄目前 DPS／防禦與已抽查階段。不要把內部欄位名寫進筆記。請用官方繁中直接對玩家說明機制、玩法、輔助、防禦與你實際抽查過的 1–99。"
	if clean != notes {
		out["hint"] = asString(out["hint"]) + " 已去掉內部診斷欄位名。筆記只用白話繁中。"
	}
	if n := s.toolCallCount(ToolEditNotes); n >= 2 {
		out["hint"] = asString(out["hint"]) + " 你已經寫過筆記。請停止 edit_notes／export，去把還沒抽查的戰役階段 calc／apply 做完。"
	}
	return out
}

func (s *MCPSession) toolImportBuild(args map[string]any) map[string]any {
	raw := firstArg(args, "xml", "code", "pob", "build")
	if raw == "" {
		return toolFail("webpob_import_build requires xml or PoB code you chose.")
	}
	xml := strings.TrimSpace(raw)
	if !strings.Contains(xml, "<PathOfBuilding") {
		decoded, err := DecodePobCode(xml)
		if err != nil || !strings.Contains(decoded, "<PathOfBuilding") {
			return toolFail("webpob_import_build could not parse xml or PoB code.")
		}
		xml = decoded
	}
	next := ParseSnapshot(xml)
	if strings.TrimSpace(next.ClassName) == "" {
		return toolFail("webpob_import_build could not parse xml or PoB code.")
	}
	s.setSnap(next)
	s.noteTitle("匯入配裝")
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpNewPage
	out["kind"] = string(ChangeNewAttempt)
	return out
}

func (s *MCPSession) toolExportBuild(args map[string]any) map[string]any {
	live := s.live()
	xml := RenderXML(live)
	format := strings.ToLower(firstArg(args, "format"))
	out := map[string]any{
		"ok":        true,
		"operation": OpInspect,
		"class":     live.ClassName,
	}
	if format != "pob" && format != "code" {
		out["buildXml"] = xml
	}
	if format != "xml" {
		if code, err := EncodePobCode(xml); err == nil {
			out["pobCode"] = code
		}
	}
	out["hint"] = "匯出不改配裝、也不算抽查。不要反覆 webpob_export_build。請去 webpob_calc／webpob_apply，並對每個戰役階段 12／30／60 重建後 calc。"
	if n := s.toolCallCount(ToolExportBuild); n >= 2 {
		out["hint"] = asString(out["hint"]) + " 你已經匯出過。請停止 export／edit_notes，把缺少的戰役階段做完。"
	}
	return out
}

func (s *MCPSession) toolEditClass(args map[string]any) map[string]any {
	class, classTW := resolveClassName(firstArg(args, "class", "className"))
	if class == "" {
		return toolFail("webpob_edit_class requires class you chose.")
	}
	rawAsc := firstArg(args, "ascendancy", "ascend")
	if refused := rejectFakeAscendancy(class, rawAsc); refused != nil {
		return refused
	}
	ascend, ascendTW := resolveAscendancy(rawAsc)
	class, classTW = coerceClassForAscendancy(class, classTW, ascend)
	next := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      90,
		ClassName:  class,
		Ascendancy: ascend,
		Nodes:      classStart(class),
		Skills:     placeholderSkills(),
	}
	s.mu.Lock()
	s.goal.ClassName = class
	s.goal.ClassTW = classTW
	s.goal.Ascendancy = ascend
	s.goal.AscendTW = ascendTW
	s.mu.Unlock()
	s.setSnap(next)
	s.markWrotePage()
	s.noteTitle("新嘗試：職業改為" + classTW)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpNewPage
	out["kind"] = string(ChangeNewAttempt)
	out["classTw"] = classTW
	return out
}

func (s *MCPSession) attachJewelSocketPaths(out map[string]any) {
	if s == nil || out == nil {
		return
	}
	live := s.live()
	if len(live.Nodes) == 0 {
		return
	}
	rows := nearestReachableJewelSockets(live, 3)
	if len(rows) == 0 {
		return
	}
	out["nearestJewelSockets"] = rows
	out["hint"] = "從目前天賦樹最近的珠寶孔已列出 nearestJewelSockets（含最短路徑 path／add）。請立刻 webpob_edit_passives add 其中一條 path，再用 webpob_socket_jewel 鑲 Ruby／Emerald／Sapphire／Diamond。不要再連查 Jewel Socket。"
	if recs, ok := out["matches"].([]map[string]any); ok {
		seen := map[int]bool{}
		for _, rec := range recs {
			seen[asInt(rec["nodeId"])] = true
		}
		for _, row := range rows {
			id := asInt(row["nodeId"])
			if id == 0 || seen[id] {
				continue
			}
			recs = append(recs, map[string]any{
				"nodeId": id,
				"en":     "Jewel Socket",
				"zhTw":   "珠寶孔",
				"kind":   KindPassive,
				"cat":    "socket",
				"path":   row["path"],
				"add":    row["add"],
			})
			seen[id] = true
		}
		out["matches"] = recs
	}
}

func (s *MCPSession) toolReadDescription(args map[string]any) map[string]any {
	query := strings.TrimSpace(asString(args["query"]))
	if query == "" {
		query = strings.TrimSpace(asString(args["id"]))
	}
	kind := firstArg(args, "kind")
	listSkill := strings.TrimSpace(asString(firstPresent(args, "skill", "forSkill")))
	offset := asInt(firstPresent(args, "offset", "from"))
	limit := asInt(firstPresent(args, "limit"))
	total, _ := s.noteDescQuery(kind, strings.TrimSpace(listSkill+" "+query))
	if listSkill != "" && !isTreeDescKind(kind) && !strings.EqualFold(kind, KindItem) && !strings.EqualFold(kind, "rune") {
		return s.listCompatibleSupports(listSkill, query, offset, limit, total)
	}
	if isAscendancyDescKind(kind) {
		return s.readAscendancyDescription(query, total, firstArg(args, "class"))
	}
	classFilter := firstArg(args, "class", "className")
	playstyleFilter := firstArg(args, "playstyle", "tag", "style")
	weaponFilter := firstArg(args, "weapon", "weaponType")
	if strings.EqualFold(kind, "skill") || strings.EqualFold(kind, "active") {
		exact := LookupGem(query)
		browseRequested := query == "" || playstyleFilter != "" || weaponFilter != "" || (classFilter != "" && exact == nil) || (exact == nil)
		if browseRequested {
			asc := ""
			if classFilter == "" && s != nil {
				live := s.live()
				if live.ClassName != "" && s.windowHoldsDraft() {
					classFilter = live.ClassName
					asc = live.Ascendancy
				}
			}
			cat := discoverCatalogActiveSkills(classFilter, asc, playstyleFilter, weaponFilter, query, offset, limit)
			cat["ok"] = true
			cat["operation"] = OpInspect
			cat["kind"] = "skill"
			cat["query"] = query
			return cat
		}
	}
	slotFilter := firstArg(args, "slot", "weapon", "itemType")
	grantedSkillOnly := asBool(args["grantedSkill"])
	isUniqueKind := strings.EqualFold(kind, "unique") || strings.EqualFold(kind, "uniques") ||
		(strings.EqualFold(kind, KindItem) && strings.EqualFold(firstArg(args, "rarity"), "unique"))
	info := LookupDescribed(query)
	if info == nil {
		info = LookupGem(query)
	}
	if isUniqueKind {
		// If the caller asked for an exact unique by name without extra browse filters,
		// fall through to the detailed single-item card; otherwise browse the local unique catalog.
		if info == nil || info.Kind != KindUnique || slotFilter != "" || grantedSkillOnly || query == "" {
			if browsed := browseCatalogUniques(query, slotFilter, grantedSkillOnly, true, offset, limit); browsed != nil {
				return browsed
			}
			return map[string]any{
				"ok":        true,
				"operation": OpInspect,
				"kind":      "unique",
				"query":     query,
				"slot":      slotFilter,
				"matches":   []map[string]any{},
				"total":     0,
				"hint":      "本機傳奇目錄沒有同時符合這些條件的傳奇。請放寬 query 關鍵字，或只傳 slot（如 Weapon 1 / Crossbow / Amulet / Helmet / Body Armour / Gloves / Boots / Ring / Belt / Jewel）再瀏覽。",
			}
		}
	}
	if info == nil && strings.EqualFold(kind, KindItem) {
		if browsed := browseCatalogUniques(query, slotFilter, grantedSkillOnly, slotFilter != "" || grantedSkillOnly, offset, limit); browsed != nil {
			return browsed
		}
	}
	treeKind := isTreeDescKind(kind) || (info != nil && (info.Kind == KindPassive || info.Kind == KindAscendancy))
	if treeKind {
		asc := ""
		if s != nil {
			asc = s.live().Ascendancy
		}
		searchKind := kind
		if !isTreeDescKind(searchKind) && info != nil {
			if info.Kind == KindAscendancy {
				searchKind = "ascendancy"
			} else {
				searchKind = "passive"
			}
		}
		matches := searchTreeMatches(query, searchKind, asc, maxPassiveMatches)
		if info == nil && len(matches) > 0 {
			info = matches[0]
		}
		if info == nil {
			return descriptionNotFound(query, kind)
		}
		out := map[string]any{
			"ok":         true,
			"operation":  OpInspect,
			"id":         info.ID,
			"en":         info.En,
			"zhTw":       scrubForbidden(info.ZhTw),
			"kind":       info.Kind,
			"cat":        info.Cat,
			"desc":       scrubForbidden(info.Desc),
			"descZhTw":   scrubForbidden(info.DescZhTw),
			"nodeId":     info.NodeID,
			"slot":       info.Slot,
			"ascendancy": info.Ascendancy,
		}
		recs := make([]map[string]any, 0, len(matches))
		for _, g := range matches {
			if rec := treeMatchRecord(g); rec != nil {
				recs = append(recs, rec)
			}
		}
		out["matches"] = recs
		if s != nil && queryLooksLikeJewelSocket(query) {
			s.attachJewelSocketPaths(out)
		}
		if total > 1 {
			out["repeated"] = true
			out["note"] = "你已經查過這個 query。matches 已優先給 notable／keystone／目前昇華。請改用其中還沒點的 nodeId 呼叫 webpob_edit_passives，或改查不同 notable／昇華名稱，不要重複搜同一個小天賦。"
		}
		if s != nil && s.windowHoldsDraft() {
			out["windowExists"] = true
			extra := "本機視窗已有配裝。再讀敘述不會寫入 1–99。用 skillGroups／items 視窗標籤（含稀有名）對玩家說明。"
			if note := asString(out["note"]); note == "" {
				out["note"] = extra
			} else if !strings.Contains(note, extra) {
				out["note"] = note + " " + extra
			}
		}
		return out
	}
	if info == nil {
		if s != nil && queryLooksLikeJewelSocket(query) {
			out := map[string]any{
				"ok":        true,
				"operation": OpInspect,
				"kind":      KindPassive,
				"query":     query,
				"en":        "Jewel Socket",
				"zhTw":      "珠寶孔",
			}
			s.attachJewelSocketPaths(out)
			if _, ok := out["nearestJewelSockets"]; ok {
				return out
			}
		}
		return descriptionNotFound(query, kind)
	}
	out := map[string]any{
		"ok":        true,
		"operation": OpInspect,
		"id":        info.ID,
		"en":        info.En,
		"zhTw":      scrubForbidden(info.ZhTw),
		"kind":      info.Kind,
		"cat":       info.Cat,
		"desc":      scrubForbidden(info.Desc),
		"descZhTw":  scrubForbidden(info.DescZhTw),
		"nodeId":    info.NodeID,
		"slot":      info.Slot,
	}
	if s != nil && queryLooksLikeJewelSocket(query) {
		s.attachJewelSocketPaths(out)
	}
	if info.Kind == KindItem && isGenericFlaskName(query) {
		lv := 99
		if s != nil {
			if n := s.live().Level; n > 0 {
				lv = n
			}
		}
		rows := suggestWearableBases(baseHint{Slot: info.Slot, From: query, Level: lv}, 8)
		if len(rows) > 0 {
			out["suggestedBases"] = rows
			out["note"] = "這是泛稱，不是可寫入底材。請改用 suggestedBases 裡的真實藥劑／符咒底材，slot 用 Flask 1／Flask 2／Charm 1。"
		}
	}
	decorateSkillDescription(out, info, offset, limit)
	if total > 1 {
		out["repeated"] = true
		out["note"] = "你已經查過這個技能／輔助。請用 tags／skillTypes／compatibleSupports 選真正匹配的輔助，呼叫 webpob_edit_support，再用 webpob_calc 核對，不要連查同一顆寶石幾十次。"
		if s != nil {
			live := s.live()
			calc := LiveCalc{}
			if s.hub != nil {
				calc = s.hub.liveCalc()
			}
			if hint := liveFeedbackHint(emptyCoreSlots(live), skillWarnings(live), live, calc, calcWarnings(live, calc), unknownItemBases(live)); hint != "" {
				out["hint"] = hint
			}
		}
	}
	if s != nil && s.windowHoldsDraft() {
		out["windowExists"] = true
		extra := "本機視窗已有配裝。再讀敘述不會寫入 1–99，也不會重做技能。用 skillGroups／items 視窗標籤（含稀有名）對玩家說明。"
		if note := asString(out["note"]); note == "" {
			out["note"] = extra
		} else if !strings.Contains(note, extra) {
			out["note"] = note + " " + extra
		}
	}
	return out
}

func (s *MCPSession) toolJudgePair(args map[string]any) map[string]any {
	left := LookupDescribed(asString(args["left"]))
	right := LookupDescribed(asString(args["right"]))
	if left == nil {
		left = LookupGem(asString(args["left"]))
	}
	if right == nil {
		right = LookupGem(asString(args["right"]))
	}
	j := JudgePair(left, right)
	return map[string]any{
		"ok":        true,
		"operation": OpInspect,
		"interacts": j.Interacts,
		"effect":    string(j.Effect),
		"quoteEn":   scrubForbidden(j.QuoteEN),
		"quoteTw":   scrubForbidden(j.QuoteTW),
		"titleTw":   scrubForbidden(j.TitleTW),
		"detailTw":  scrubForbidden(j.DetailTW),
		"condition": scrubForbidden(j.ConditionTW),
		"missed":    j.MissedAngle,
		"reused":    j.ReusedLesson,
	}
}

func (s *MCPSession) toolCalc() map[string]any {
	stale := s != nil && s.calcNeedsRefresh()
	calc := LiveCalc{}
	if s != nil && s.hub != nil {
		calc = s.hub.waitFreshCalc(0)
	}
	live := Snapshot{}
	prevSameLevelSnap, prevSameLevelCalc := Snapshot{}, LiveCalc{}
	if s != nil {
		live = s.live()
		prevSameLevelSnap, prevSameLevelCalc, _ = s.lastCalculatedStageSnap(live.Level)
	}
	fits := treeFitsLevel(live)
	stageOK := s.stageFitsHere(live)
	measureOK := s == nil || !s.stageBlocksMeasurementCalc(live, calc)
	if s != nil && !stale && measureOK {
		s.noteMeasuredStage(live.Level, calc.DPS)
		if calcLooksLive(calc) {
			s.saveStageCalc(live.Level, calc)
			s.noteTestedEndgameSkill(live, calc)
		}
	}
	out := liveWindowCalcJSON(live, calc)
	out["ok"] = true
	out["operation"] = OpInspect
	out["treeFitsLevel"] = fits
	out["allocatedPassives"] = displayedPassiveCount(live)
	out["passiveBudget"] = displayedPassiveBudget(live.Level)
	out["unspentPassives"] = unspentPassiveCount(live)
	out["unspentAscendancy"] = unspentAscendancyCount(live)
	if unusedSpirit(live, calc) {
		out["unusedSpirit"] = true
	}
	if under := underlinkedSkillGroups(live); len(under) > 0 {
		out["underlinkedSkillGroups"] = under
	}
	s.attachStageFitCalc(out, live, calc)
	if stale {
		out["stale"] = true
		out["calcStale"] = true
		out["hint"] = "這些數字是改裝備／天賦／等級之前視窗回報的，不是目前這一套。請先 webpob_apply 再 webpob_calc，不要把舊 DPS／生命當成已量完。"
	} else if !measureOK {
		out["hint"] = stageProblemsHintFor(s.stageSetupProblemsWithCalc(live, calc))
		if asString(out["hint"]) == "" {
			out["hint"] = "這次不算 1–99 抽查：cannotUseSkills／cannotWearItems 仍不合規。host 不會幫你換，也不會擋住 webpob_edit_level。"
		}
	} else if !stageOK {
		out["hint"] = jewelleryLeftoverMeasureHint(live, s.stageSetupProblemsWithCalc(live, calc))
	} else {
		out["hint"] = "這是可選的唯讀檢視，回傳與 webpob_apply 同一批 live 事實。自己看這次 calc 的輸出和防禦層。筆記不是給玩家的回覆。"
		if extra := unfinishedWindowWorkHint(live, calc); extra != "" {
			out["hint"] = asString(out["hint"]) + " " + extra
		}
	}
	if s != nil && s.wroteNewPage() && !s.hasLevelingRoute() {
		out["hasLevelingRoute"] = false
		extra := "1–99 路線尚未寫入。這次 calc 只是目前等級。已量測等級：" + joinInts(s.measuredLevelList(), "／") + "。"
		prev := strings.TrimSpace(asString(out["hint"]))
		if prev == "" {
			out["hint"] = extra
		} else if !strings.Contains(prev, extra) {
			out["hint"] = prev + " " + extra
		}
	}
	if warns := calcWarnings(live, calc); len(warns) > 0 {
		out["calcWarnings"] = warns
		attachMissingSkillResearchHint(out, warns)
	}
	attachAttributeChoiceFlip(out, live, calc)
	attachSupportLimitFix(out, live, calc)
	attachCampaignStageGaps(out, live, calc)
	attachGearTiers(out, live)
	s.attachSameLevelEndgameDelta(out, live, calc, prevSameLevelCalc, prevSameLevelSnap)
	attachMainSkillParts(out, live)
	if s != nil && live.Level >= 90 {
		annotateTestedEndgameSkills(out, s.testedEndgameSkillsPayload())
	}
	attachBossBenchmark(out, live, calc)
	return out
}

func (s *MCPSession) toolApply() map[string]any {
	return s.applyLiveWindow(true)
}

func (s *MCPSession) applyLiveWindow(waitCalc bool) map[string]any {
	live := s.live()
	s.mu.Lock()
	goal := s.goal
	s.mu.Unlock()
	if s.hub == nil {
		return map[string]any{"ok": false, "error": "no hub"}
	}
	xml := RenderXML(live)
	if lost := xmlReadBackLost(live, xml); len(lost) > 0 {
		out := toolFail("webpob_apply refused: window XML would drop " + strings.Join(lost, ", ") + ". Not written.")
		out["xmlReadBackLost"] = lost
		return out
	}
	goal = fillDisplayNames(goal, live)
	reply := ChatReply(goal, live, s.Titles(), false, ChangeNewAttempt, partNone, "", s.Calls())
	c := chatFinishedCommand(live, goal, reply)
	c.Source = "mcp"
	c.XML = xml
	c.TitleTW = applyBannerTitle(s, live, sessionCalc(s), reply)
	c.DetailTW = applyBannerDetail(c.TitleTW, goal, live, sessionCalc(s))
	if push := s.hub.beginRun("mcp", ChatNote, []Command{c}); push != nil {
		push()
	}
	calc := LiveCalc{}
	if waitCalc {
		calc = s.hub.waitFreshCalc(0)
		if !calcLooksLive(calc) {
			if liveCalc := s.hub.liveCalc(); calcLooksLive(liveCalc) {
				calc = liveCalc
			}
		}
	} else if liveCalc := s.hub.liveCalc(); calcLooksLive(liveCalc) {
		calc = liveCalc
	}
	c.TitleTW = applyBannerTitle(s, live, calc, reply)
	c.DetailTW = applyBannerDetail(c.TitleTW, goal, live, calc)
	s.hub.updateCommandBanner(c.Seq, c.TitleTW, c.DetailTW)
	back := ParseSnapshot(xml)
	fits := treeFitsLevel(live)
	stageOK := s.stageFitsHere(live)
	prevSameLevelSnap, prevSameLevelCalc, _ := s.lastCalculatedStageSnap(live.Level)
	s.saveStageSnap(live.Level, live)
	if calcLooksLive(calc) {
		s.saveStageCalc(live.Level, calc)
		s.noteTestedEndgameSkill(live, calc)
	}
	s.noteAppliedWindow(live, calc)
	if waitCalc {
		s.markCalcFresh()
	} else {
		s.markBuildDirty()
	}
	s.markWrotePage()
	measureOK := !s.stageBlocksMeasurementCalc(live, calc)
	if measureOK {
		s.noteMeasuredStage(live.Level, calc.DPS)
	}
	out := map[string]any{
		"ok":            true,
		"operation":     OpLocal,
		"applied":       true,
		"titleTw":       c.TitleTW,
		"detailTw":      c.DetailTW,
		"readBack":      slimToolOut(compactBuild(back)),
		"calc":          liveWindowCalcJSON(live, calc),
		"treeFitsLevel": fits,
		"level":         live.Level,
	}
	s.attachStageFitCalc(out, live, calc)
	s.noteAppliedCompliance(live.Level, asBool(out["compliant"]))
	if warns := calcWarnings(live, calc); len(warns) > 0 {
		out["calcWarnings"] = warns
		attachMissingSkillResearchHint(out, warns)
	}
	attachAttributeChoiceFlip(out, live, calc)
	attachSupportLimitFix(out, live, calc)
	attachCampaignStageGaps(out, live, calc)
	if !measureOK {
		out["hint"] = stageProblemsHintFor(s.stageSetupProblemsWithCalc(live, calc))
		if asString(out["hint"]) == "" {
			out["hint"] = "這次不算 1–99 抽查：cannotUseSkills／cannotWearItems 仍不合規。host 不會幫你換，也不會擋住 webpob_edit_level。"
		}
	} else if !stageOK {
		out["hint"] = jewelleryLeftoverMeasureHint(live, s.stageSetupProblemsWithCalc(live, calc))
		if extra := unfinishedWindowWorkHint(live, calc); extra != "" {
			out["hint"] = asString(out["hint"]) + " " + extra
		}
	} else {
		out["hint"] = "這次 apply 已帶目前視窗 calc，這個等級在合格時已列入 measuredLevels。自己看輸出和防禦層。筆記不是給玩家的回覆。"
		if extra := unfinishedWindowWorkHint(live, calc); extra != "" {
			out["hint"] = asString(out["hint"]) + " " + extra
		}
	}
	s.attachSameLevelEndgameDelta(out, live, calc, prevSameLevelCalc, prevSameLevelSnap)
	attachGearTiers(out, live)
	s.attachMeasuredWorkNotes(out, live.Level >= 90 || len(s.measuredLevelList()) > 0)
	s.attachStaleBuildNotes(out, live, calc)
	attachAllocatedAscendancyNotables(out, live)
	attachEquippedSpiritSkillEffects(out, live)
	attachEquippedSupportEffects(out, live)
	attachEquippedUniqueEffects(out, live)
	attachMainSkillBaseFacts(out, live)
	attachSpiritSummary(out, live, calc)
	attachSocketedJewelFacts(out, live)
	attachEquippedActiveSkillsTW(out, live)
	attachMainSkillParts(out, live)
	if live.Level >= 90 {
		annotateTestedEndgameSkills(out, s.testedEndgameSkillsPayload())
	}
	attachBossBenchmark(out, live, calc)
	return out
}

func (s *MCPSession) Titles() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.titles...)
}

func appendRequest(users []string, req string) []string {
	req = strings.TrimSpace(req)
	if req == "" {
		return users
	}
	if len(users) > 0 && users[len(users)-1] == req {
		return users
	}
	return append(users, req)
}

func firstArg(args map[string]any, keys ...string) string {
	return strings.TrimSpace(asString(firstPresent(args, keys...)))
}

func firstPresent(args map[string]any, keys ...string) any {
	if args == nil {
		return nil
	}
	for _, k := range keys {
		if v, ok := args[k]; ok && v != nil {
			if s, isStr := v.(string); isStr && strings.TrimSpace(s) == "" {
				continue
			}
			return v
		}
	}
	return nil
}

func resolveGem(query string) *GemInfo {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	if g := LookupGem(query); g != nil {
		return g
	}
	if g := findSupportByName(query); g != nil {
		return g
	}
	return findSkillInGoal(tradify(query))
}

func findSupportByName(query string) *GemInfo {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	lower := strings.ToLower(query)
	for _, g := range allGems() {
		if g == nil || !strings.EqualFold(g.Cat, "support") {
			continue
		}
		for _, name := range []string{g.ZhTw, g.En, g.Zh} {
			if strings.EqualFold(strings.TrimSpace(name), query) {
				return g
			}
		}
		for _, alias := range gemNameAliases(g) {
			if strings.EqualFold(alias, query) || strings.ToLower(alias) == lower {
				return g
			}
		}
	}
	return nil
}

func descriptionNotFound(query, kind string) map[string]any {
	out := map[string]any{"ok": false, "error": "not found", "query": query, "reason": "notFound"}
	if strings.TrimSpace(kind) != "" {
		out["kind"] = kind
	}
	matches := closestCatalogNames(query, maxClosestCatalogMatches)
	if len(matches) > 0 {
		out["closestMatches"] = matches
	}
	if maxTier, above := catalogFamilyCeiling(query); maxTier != "" && above {
		out["maxTier"] = maxTier
		out["hint"] = "沒有更高層級（現有最高 " + maxTier + "）。請改用 closestMatches 裡的真實名稱，不要再枚舉羅馬數字。"
	} else if len(matches) > 0 {
		out["hint"] = "找不到這個名稱。請改用 closestMatches 裡的真實名稱，不要猜測不存在的層級。"
	}
	return out
}

func (s *MCPSession) listCompatibleSupports(skillQuery, query string, offset, limit, descTotal int) map[string]any {
	info := LookupGem(skillQuery)
	if info == nil {
		info = LookupDescribed(skillQuery)
	}
	if info == nil || strings.EqualFold(info.Cat, "support") {
		return descriptionNotFound(skillQuery, KindSupport)
	}
	out := map[string]any{
		"ok":        true,
		"operation": OpInspect,
		"kind":      KindSupport,
		"skill":     info.ID,
		"skillTw":   displayNameTW(info),
		"query":     query,
	}
	attachCompatibleSupportPage(out, info, query, offset, limit)
	if descTotal > 1 {
		out["repeated"] = true
		out["note"] = "相容輔助可以換 query／offset 繼續翻，不必連讀同一頁。"
	}
	return out
}

func attachCompatibleSupports(out map[string]any, live Snapshot, groupIdx int) {
	if out == nil || groupIdx < 0 || groupIdx >= len(live.Skills) {
		return
	}
	var skill *GemInfo
	for _, g := range live.Skills[groupIdx].Gems {
		if isSupportGem(g) {
			continue
		}
		skill = LookupGem(g.SkillID)
		if skill == nil {
			skill = LookupGem(g.NameSpec)
		}
		if skill != nil {
			break
		}
	}
	if skill == nil {
		return
	}
	names := compatibleSupportNames(skill, maxSuggestedSupports)
	_, total, truncated := compatibleSupportPage(skill, "", 0, maxSuggestedSupports)
	out["compatibleSupportsTotal"] = total
	out["compatibleSupportsOffset"] = 0
	out["compatibleSupportsLimit"] = maxSuggestedSupports
	if truncated {
		out["compatibleSupportsTruncated"] = true
	}
	if len(names) == 0 {
		return
	}
	out["compatibleSupports"] = names
	out["suggestedSupports"] = append([]string(nil), names...)
	prev := strings.TrimSpace(asString(out["hint"]))
	hint := "請改用這些真實輔助：" + strings.Join(names, "、")
	if truncated {
		hint += fmt.Sprintf(" 相容輔助共 %d 顆，這不是全部。請 webpob_read_description kind=support skill=%s query=穿透／元素／範圍／傷害 offset=0 翻頁。", total, displayNameTW(skill))
	}
	if prev == "" {
		out["hint"] = hint
	} else if !strings.Contains(prev, "真實輔助") {
		out["hint"] = prev + " " + hint
	}
}

const (
	minSuggestedSupports = 5
	maxSuggestedSupports = 8
)

func incompatibleSupportResult(live Snapshot, idx int, skill, sup *GemInfo, mismatch string) map[string]any {
	skillTw := displayNameTW(skill)
	supTw := displayNameTW(sup)
	if skillTw == "" {
		skillTw = "這個技能"
	}
	if supTw == "" {
		supTw = "這顆輔助"
	}
	if mismatch == "" {
		mismatch = "requireSkillTypes"
	}
	out := toolFail("webpob_edit_support refused: " + supTw + " is incompatible with " + skillTw + " (" + mismatch + "). Not written.")
	out["ok"] = false
	out["reason"] = "incompatibleSupport"
	out["mismatch"] = mismatch
	if skill != nil {
		out["skill"] = skill.ID
		out["skillTw"] = skillTw
	}
	if sup != nil {
		out["support"] = sup.ID
		out["supportTw"] = supTw
	}
	out["detailTw"] = "輔助「" + supTw + "」與主動技能「" + skillTw + "」不相容（" + mismatch + "）。這次沒有寫入。請立刻改用 suggestedSupports 裡的相容輔助，不要對同一顆再送。不要只改輔助：請 webpob_apply 把草稿套到視窗，再 webpob_calc／webpob_edit_passives。"
	out["hint"] = asString(out["detailTw"])
	attachCompatibleSupports(out, live, idx)
	return out
}

func compatibleSupportNames(skill *GemInfo, limit int) []string {
	rows := compatibleSupports(skill, limit)
	if len(rows) == 0 {
		return nil
	}
	out := make([]string, 0, len(rows))
	seen := map[string]bool{}
	for _, row := range rows {
		name := strings.TrimSpace(asString(row["zhTw"]))
		if name == "" {
			name = strings.TrimSpace(asString(row["en"]))
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func unknownSupportHint(query string) string {
	hint := "unknown support: " + query + "。這不是資料庫缺少官方繁中名稱。請改用官方繁中名稱再呼叫 webpob_edit_support"
	if sug := suggestSupportTW(query); sug != "" {
		hint += "，例如 " + sug
	}
	return hint + "。"
}

func suggestSupportTW(query string) string {
	if g := findSupportByName(query); g != nil {
		return displayNameTW(g)
	}
	lower := strings.ToLower(query)
	var best *GemInfo
	bestLen := 0
	for _, g := range allGems() {
		if g == nil || !strings.EqualFold(g.Cat, "support") {
			continue
		}
		en := strings.ToLower(strings.TrimSpace(g.En))
		if en == "" || len(en) <= bestLen {
			continue
		}
		if strings.Contains(lower, en) || strings.Contains(en, lower) {
			best = g
			bestLen = len(en)
		}
	}
	return displayNameTW(best)
}

func resolveClassName(s string) (string, string) {
	orig := strings.TrimSpace(tradify(s))
	if orig == "" {
		return "", ""
	}
	raw := strings.ToLower(orig)
	switch {
	case raw == "monk" || orig == "僧侶":
		return "Monk", "僧侶"
	case raw == "mercenary" || orig == "傭兵":
		return "Mercenary", "傭兵"
	case raw == "witch" || orig == "女巫":
		return "Witch", "女巫"
	case raw == "sorceress" || orig == "女術者":
		return "Sorceress", "女術者"
	case raw == "ranger" || orig == "遊俠" || orig == "游俠":
		return "Ranger", "遊俠"
	case raw == "huntress" || orig == "女獵手" || orig == "獵手":
		return "Huntress", "女獵手"
	case raw == "warrior" || orig == "戰士" || orig == "勇士":
		return "Warrior", "戰士"
	case raw == "druid" || orig == "德魯伊" || orig == "德鲁伊":
		return "Druid", "德魯伊"
	default:
		return "", ""
	}
}

func effectiveClassName(class, ascend string) string {
	if owner, _ := classOwningAscendancy(ascend); owner != "" {
		return owner
	}
	if strings.TrimSpace(class) == "" {
		return "Sorceress"
	}
	return class
}

func resolveAscendancy(s string) (string, string) {
	spec, ok := lookupAscendancySpec(s)
	if !ok {
		return "", ""
	}
	return spec.En, spec.ZhTw
}

func rejectFakeAscendancy(class, raw string) map[string]any {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if ascend, _ := resolveAscendancy(raw); ascend == "" {
		return unknownAscendancyFail(class, raw)
	}
	return nil
}

func coerceClassForAscendancy(class, classTW, ascend string) (string, string) {
	owner, ownerTW := classOwningAscendancy(ascend)
	if owner == "" {
		return class, classTW
	}
	if class == "" || class != owner {
		return owner, ownerTW
	}
	return class, classTW
}

func (s *MCPSession) liveClassName() string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(s.live().ClassName)
}

func resolveRequestedClass(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if en, _ := resolveClassName(raw); en != "" {
		return en
	}
	if owner, _ := classOwningAscendancy(raw); owner != "" {
		return owner
	}
	return raw
}

// windowClassForAscendancyLookup uses a real written class. A blank or
// placeholder Witch window must not steal Mercenary ascendancy lookups.
func (s *MCPSession) windowClassForAscendancyLookup(requested string) string {
	requested = resolveRequestedClass(requested)
	if s == nil || isPlaceholderStart(s.live()) {
		return requested
	}
	if live := s.liveClassName(); live != "" {
		return live
	}
	return requested
}

func (s *MCPSession) readAscendancyDescription(query string, total int, requestedClass string) map[string]any {
	class := s.windowClassForAscendancyLookup(requestedClass)
	asc := ""
	if s != nil && !isPlaceholderStart(s.live()) {
		asc = s.live().Ascendancy
	}
	searchQ := query
	if named, _ := resolveAscendancy(query); named != "" {
		if class != "" && !ascendancyBelongsToClass(named, class) {
			return unknownAscendancyFail(class, query)
		}
		if class == "" {
			class, _ = classOwningAscendancy(named)
		}
		searchQ = named
		if strings.TrimSpace(asc) == "" {
			asc = named
		}
	}
	matches := searchTreeMatches(searchQ, "ascendancy", asc, maxPassiveMatches)
	var real []*GemInfo
	for _, g := range matches {
		if g == nil || g.Kind != KindAscendancy {
			continue
		}
		real = append(real, g)
	}
	if len(real) == 0 {
		return unknownAscendancyFail(class, query)
	}
	info := real[0]
	out := map[string]any{
		"ok":         true,
		"operation":  OpInspect,
		"id":         info.ID,
		"en":         info.En,
		"zhTw":       scrubForbidden(info.ZhTw),
		"kind":       KindAscendancy,
		"cat":        info.Cat,
		"desc":       scrubForbidden(info.Desc),
		"descZhTw":   scrubForbidden(info.DescZhTw),
		"nodeId":     info.NodeID,
		"slot":       info.Slot,
		"ascendancy": info.Ascendancy,
	}
	recs := make([]map[string]any, 0, len(real))
	for _, g := range real {
		if rec := treeMatchRecord(g); rec != nil {
			recs = append(recs, rec)
		}
	}
	out["matches"] = recs
	if total > 1 {
		out["repeated"] = true
		out["note"] = "你已經查過這個昇華。請用 matches 裡的 nodeId 呼叫 webpob_edit_passives add，不要再讀同一個昇華。"
	}
	if s != nil && s.windowHoldsDraft() {
		out["windowExists"] = true
		extra := "本機視窗已有配裝。再讀敘述不會寫入 1–99。請 webpob_edit_passives add 真實昇華節點，或用 skillGroups／items 視窗標籤對玩家說明。"
		if note := asString(out["note"]); note == "" {
			out["note"] = extra
		} else if !strings.Contains(note, extra) {
			out["note"] = note + " " + extra
		}
	}
	return out
}

func isRarityWord(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "rare", "magic", "normal", "unique", "稀有", "魔法", "普通", "傳奇", "传奇":
		return true
	default:
		return false
	}
}

func malformedEquipmentArgs(args map[string]any) map[string]any {
	if asBool(args["remove"]) {
		return nil
	}
	slot := normalizeEquipmentSlot(firstArg(args, "slot"))
	base := firstArg(args, "base", "baseType")
	if base == "" {
		typ := firstArg(args, "type")
		if typ != "" && !isRarityWord(typ) {
			base = typ
		}
	}
	itemPaste := strings.TrimSpace(asString(args["item"]))
	lines := asStrings(args["lines"])
	hasItem := len(itemsFromModel(firstPresent(args, "item", "equipment"))) > 0
	aliases := equipmentAliasKeys(args)
	valid := slot != "" && (base != "" || itemPaste != "" || len(lines) > 0 || hasItem)
	if valid {
		return nil
	}
	out := toolFail("webpob_edit_equipment refused: unrecognized or missing required arguments (slot plus base/lines/item). Did not write a blank item.")
	out["reason"] = "malformedArgs"
	out["expectedKeys"] = []string{"slot", "rarity", "base", "name", "lines", "item", "remove"}
	if len(aliases) > 0 {
		out["unrecognizedKeys"] = aliases
	}
	out["hint"] = "必須傳 slot 和真實底材英文名 base（或 item 全文／lines）。不要用 itemName／baseName／mods 這種別名；缺參數或別名不會寫入空白戒指。"
	return out
}

func equipmentAliasKeys(args map[string]any) []string {
	if args == nil {
		return nil
	}
	var out []string
	for _, k := range []string{"itemName", "item_name", "baseName", "base_name", "mods", "affixes", "explicitMods"} {
		if _, ok := args[k]; ok {
			out = append(out, k)
		}
	}
	return out
}

func itemFromModel(v any) Item {
	switch t := v.(type) {
	case nil:
		return Item{}
	case string:
		block := strings.TrimSpace(t)
		if block == "" {
			return Item{}
		}
		return Item{Slot: "Weapon 1", Lines: rewritePrefixedItemLines(splitItemLines(block))}
	case map[string]any:
		slot := normalizeEquipmentSlot(asString(t["slot"]))
		if nested, ok := t["item"].(map[string]any); ok {
			it := itemFromModel(nested)
			if it.Slot == "" {
				it.Slot = slot
			}
			return it
		}
		if raw, ok := t["item"].(string); ok {
			if raw = strings.TrimSpace(raw); raw != "" {
				if slot == "" {
					slot = "Weapon 1"
				}
				return Item{Slot: slot, Lines: rewritePrefixedItemLines(splitItemLines(raw))}
			}
		}
		name := strings.TrimSpace(asString(firstPresent(t, "name", "title")))
		base := strings.TrimSpace(asString(firstPresent(t, "base", "baseType")))
		rarity := strings.TrimSpace(asString(t["rarity"]))
		if typ := strings.TrimSpace(asString(t["type"])); typ != "" {
			if isRarityWord(typ) {
				if rarity == "" {
					rarity = typ
				}
			} else if base == "" {
				base = typ
			}
		}
		given := asStrings(t["lines"])
		if name == "" && base == "" && len(given) == 0 {
			return Item{}
		}
		return Item{Slot: slot, Lines: assembleItemLines(rarity, name, base, given)}
	default:
		return Item{}
	}
}

// normalizeEquipmentSlot maps model offhand aliases to the WebPoB slot the
// equipment page reads. Weapon 1 and other real slots stay as written.
func normalizeEquipmentSlot(slot string) string {
	s := strings.TrimSpace(slot)
	if s == "" {
		return ""
	}
	key := strings.ToLower(s)
	key = strings.ReplaceAll(key, "-", " ")
	key = strings.ReplaceAll(key, "_", " ")
	key = strings.Join(strings.Fields(key), " ")
	switch key {
	case "offhand", "off hand", "focus", "shield", "weapon2", "weapon 2",
		"副手", "法器", "盾牌", "焦點", "焦点":
		return "Weapon 2"
	case "weapon1", "weapon 1", "mainhand", "main hand", "主手":
		return "Weapon 1"
	case "body", "body armour", "body armor", "chest", "armour", "armor",
		"胸甲", "身體", "身体", "衣服", "上衣":
		return "Body Armour"
	case "helm", "helmet", "頭盔", "头盔":
		return "Helmet"
	case "glove", "gloves", "手套":
		return "Gloves"
	case "boot", "boots", "鞋子", "足部":
		return "Boots"
	case "amulet", "護符", "护符", "項鍊", "项链":
		return "Amulet"
	case "belt", "腰帶", "腰带":
		return "Belt"
	case "ring", "ring1", "ring 1", "戒指", "戒指1", "戒指 1":
		return "Ring 1"
	case "ring2", "ring 2", "戒指2", "戒指 2":
		return "Ring 2"
	case "flask", "flask1", "flask 1", "life flask", "藥劑", "药剂", "生命藥劑", "生命药剂":
		return "Flask 1"
	case "flask2", "flask 2", "mana flask", "魔力藥劑", "魔力药剂":
		return "Flask 2"
	case "charm", "charm1", "charm 1", "符咒":
		return "Charm 1"
	default:
		return s
	}
}

var itemTypeLabelTW = map[string]string{
	"Helmet":         "頭盔",
	"Body Armour":    "胸甲",
	"Gloves":         "手套",
	"Boots":          "鞋子",
	"Belt":           "腰帶",
	"Amulet":         "護符",
	"Ring":           "戒指",
	"Shield":         "盾",
	"Focus":          "法器",
	"Quiver":         "箭袋",
	"Crossbow":       "十字弓",
	"Bow":            "弓",
	"Wand":           "法杖",
	"Staff":          "長杖",
	"Sceptre":        "權杖",
	"Spear":          "長矛",
	"Dagger":         "匕首",
	"Claw":           "爪",
	"Flail":          "連枷",
	"One Hand Sword": "單手劍",
	"Two Hand Sword": "雙手劍",
	"One Hand Axe":   "單手斧",
	"Two Hand Axe":   "雙手斧",
	"One Hand Mace":  "單手錘",
	"Two Hand Mace":  "雙手錘",
	"Quarterstaff":   "長棍",
	"Jewel":          "珠寶",
	"Life Flask":     "生命藥劑",
	"Mana Flask":     "魔力藥劑",
	"Charm":          "符咒",
}

func isWeaponItemType(t string) bool {
	switch t {
	case "Crossbow", "Bow", "Wand", "Staff", "Sceptre", "Spear", "Dagger", "Claw", "Flail",
		"One Hand Sword", "Two Hand Sword", "One Hand Axe", "Two Hand Axe",
		"One Hand Mace", "Two Hand Mace", "Quarterstaff":
		return true
	}
	low := strings.ToLower(t)
	return strings.Contains(low, "weapon") || strings.Contains(low, "crossbow")
}

func craftedRareNameFromBaseString(base string) string {
	low := strings.ToLower(strings.TrimSpace(base))
	switch {
	case strings.Contains(low, "crossbow"):
		return "鍛造十字弓"
	case strings.Contains(low, "bow"):
		return "鍛造弓"
	case strings.Contains(low, "wand"):
		return "鍛造法杖"
	case strings.Contains(low, "staff"):
		return "鍛造長杖"
	case strings.Contains(low, "helm"):
		return "鍛造頭盔"
	case strings.Contains(low, "gauntlet"), strings.Contains(low, "glove"), strings.Contains(low, "mitt"):
		return "鍛造手套"
	case strings.Contains(low, "greave"), strings.Contains(low, "boot"):
		return "鍛造鞋子"
	case strings.Contains(low, "belt"):
		return "鍛造腰帶"
	case strings.Contains(low, "ring"):
		return "鍛造戒指"
	case strings.Contains(low, "amulet"):
		return "鍛造護符"
	case strings.Contains(low, "shield"):
		return "鍛造盾"
	case strings.Contains(low, "cuirass"), strings.Contains(low, "armour"), strings.Contains(low, "armor"),
		strings.Contains(low, "robe"), strings.Contains(low, "vest"), strings.Contains(low, "garb"):
		return "鍛造胸甲"
	default:
		return "鍛造物品"
	}
}

func craftedRareNameTW(base string) string {
	if b := LookupItemBase(base); b != nil {
		tw := itemTypeLabelTW[b.Type]
		if tw == "" {
			tw = itemTypeLabelTW[strings.TrimSpace(b.Type)]
		}
		if tw != "" {
			return "鍛造" + tw
		}
	}
	return craftedRareNameFromBaseString(base)
}

func looksLikeCraftedPlaceholder(name, base string) bool {
	n := strings.TrimSpace(name)
	if n == "" {
		return true
	}
	if strings.EqualFold(n, "Crafted Item") || strings.EqualFold(n, "Rare Item") || strings.EqualFold(n, "Rare") {
		return true
	}
	if base != "" && strings.EqualFold(n, base) {
		return true
	}
	return false
}

func rarityIsRare(rarity string) bool {
	r := strings.ToLower(strings.TrimSpace(rarity))
	return r == "rare" || r == "稀有"
}

func flaskCharmOfficialName(base string) string {
	b := LookupItemBase(base)
	if b == nil || !isFlaskCharmType(b.Type) {
		return ""
	}
	if tw := strings.TrimSpace(b.ZhTw); tw != "" {
		return tw
	}
	if tw := strings.TrimSpace(b.Zh); tw != "" {
		return tw
	}
	return itemTypeLabelTW[strings.TrimSpace(b.Type)]
}

func isFlaskCharmType(typ string) bool {
	switch strings.TrimSpace(typ) {
	case "Life Flask", "Mana Flask", "Charm":
		return true
	}
	return false
}

func looksLikeGenericRareFlaskName(name string) bool {
	n := strings.TrimSpace(name)
	if n == "" {
		return false
	}
	if strings.HasPrefix(n, "稀有") && (strings.Contains(n, "藥劑") || strings.Contains(n, "药剂") || strings.Contains(n, "符咒")) {
		return true
	}
	return n == "稀有物品"
}

func assembleItemLines(rarity, name, base string, given []string) []string {
	extraRarity, extraName, extraBase, peeled, prefixed := peelPrefixedItemFields(given)
	if prefixed {
		if rarity == "" {
			rarity = extraRarity
		}
		if name == "" {
			name = extraName
		}
		if base == "" {
			base = extraBase
		}
		given = peeled
	}
	mods := given
	if len(mods) > 0 && isRarityLine(mods[0]) {
		if rarity == "" {
			rarity = rarityFromLine(mods[0])
		}
		mods = mods[1:]
	}
	name = strings.TrimSpace(name)
	base = strings.TrimSpace(base)
	if name != "" && len(mods) > 0 && strings.EqualFold(strings.TrimSpace(mods[0]), name) {
		mods = mods[1:]
	}
	if base != "" && len(mods) > 0 && strings.EqualFold(strings.TrimSpace(mods[0]), base) {
		mods = mods[1:]
	}
	if name == "" && base == "" {
		return given
	}
	if official := flaskCharmOfficialName(base); official != "" {
		if rarity == "" || rarityIsRare(rarity) {
			rarity = "NORMAL"
		}
		if looksLikeCraftedPlaceholder(name, base) || looksLikeGenericRareFlaskName(name) {
			name = official
		}
	}
	if rarity == "" {
		rarity = "RARE"
	}
	out := []string{"Rarity: " + rarity}
	if rarityIsRare(rarity) {
		rareName := name
		if looksLikeCraftedPlaceholder(rareName, base) {
			rareName = craftedRareNameTW(base)
		}
		out = append(out, rareName)
		if base != "" {
			out = append(out, base)
		}
		return append(out, mods...)
	}
	if name != "" {
		out = append(out, name)
	}
	if base != "" && !strings.EqualFold(base, name) {
		out = append(out, base)
	}
	return append(out, mods...)
}

func isRarityLine(s string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "rarity:")
}

func rarityFromLine(s string) string {
	s = strings.TrimSpace(s)
	i := strings.Index(s, ":")
	if i < 0 {
		return ""
	}
	return strings.TrimSpace(s[i+1:])
}

func itemsFromModel(v any) []Item {
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		out := make([]Item, 0, len(t))
		for _, x := range t {
			it := itemFromModel(x)
			if it.Slot != "" && len(it.Lines) > 0 {
				out = append(out, it)
			}
		}
		return out
	default:
		it := itemFromModel(t)
		if it.Slot == "" || len(it.Lines) == 0 {
			return nil
		}
		return []Item{it}
	}
}

func splitItemLines(block string) []string {
	block = strings.ReplaceAll(block, "\r\n", "\n")
	parts := strings.Split(block, "\n")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimRight(p, "\r"))
	}
	return out
}

func argsFromGoal(g Goal) map[string]any {
	args := map[string]any{
		"class":      g.ClassName,
		"ascendancy": g.Ascendancy,
		"skill":      g.SkillID,
	}
	if g.SupportID != "" {
		args["supports"] = []any{g.SupportID}
	}
	if len(g.Tree) > 0 {
		nodes := make([]any, len(g.Tree))
		for i, n := range g.Tree {
			nodes[i] = n
		}
		args["nodes"] = nodes
	}
	if g.Weapon.Slot != "" && len(g.Weapon.Lines) > 0 {
		args["equipment"] = []any{map[string]any{
			"slot":  g.Weapon.Slot,
			"lines": g.Weapon.Lines,
		}}
	}
	return args
}
