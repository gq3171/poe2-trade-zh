package webpob

import (
	"fmt"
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
	case ToolEditSupport:
		return s.toolEditSupport(args), nil
	case ToolEditEquipment:
		return s.toolEditEquipment(args), nil
	case ToolEditClass:
		return s.toolEditClass(args), nil
	case ToolReadDesc:
		return s.toolReadDescription(args), nil
	case ToolJudgePair:
		return s.toolJudgePair(args), nil
	case ToolCalc:
		return s.toolCalc(), nil
	case ToolApply:
		return s.toolApply(), nil
	default:
		return nil, fmt.Errorf("unknown tool %s", name)
	}
}

func (s *MCPSession) setSnap(next Snapshot) {
	s.mu.Lock()
	s.snap = next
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
	out := compactBuild(s.live())
	out["ok"] = true
	out["operation"] = OpRefresh
	out["replaced"] = false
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

func (s *MCPSession) toolNewBuild(args map[string]any) map[string]any {
	req := strings.TrimSpace(asString(args["request"]))
	s.mu.Lock()
	if req != "" {
		s.users = appendRequest(s.users, req)
	}
	s.goal = GoalFromChat(s.users)
	goal := s.goal
	s.mu.Unlock()
	next := assembleBuild(goal)
	s.setSnap(next)
	s.noteTitle("新配裝：" + goal.ClassTW + "／" + goal.SkillTW)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpNewPage
	out["kind"] = string(ChangeNewAttempt)
	out["classTw"] = goal.ClassTW
	out["skillTw"] = goal.SkillTW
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
		out = withNodes(out, goal.Tree)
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
	s.mu.Lock()
	goal := s.goal
	s.mu.Unlock()
	if goal.ClassName == "" {
		goal = DefaultGoal()
	}
	nodes := asInts(args["nodes"])
	next := live
	title := "再點天賦"
	if len(nodes) > 0 {
		next = withNodes(live, nodes)
	} else {
		vars := treeVariants(live, goal)
		if len(vars) > 0 {
			next = withNodes(live, vars[0])
		} else {
			next = reviseTreeBySwap(live, goal)
		}
	}
	if sameNodeSet(live.Nodes, next.Nodes) {
		next = reviseTreeBySwap(live, goal)
	}
	s.setSnap(next)
	s.noteTitle(title)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	out["part"] = string(partTree)
	out["changed"] = !sameNodeSet(live.Nodes, next.Nodes)
	return out
}

func (s *MCPSession) toolEditSkill(args map[string]any) map[string]any {
	live := s.live()
	query := strings.TrimSpace(asString(args["skill"]))
	info := LookupGem(query)
	if info == nil {
		info = findSkillInGoal(tradify(query))
	}
	s.mu.Lock()
	goal := s.goal
	s.mu.Unlock()
	if info == nil && goal.SkillID != "" {
		info = LookupGem(goal.SkillID)
	}
	if info == nil {
		out := compactBuild(live)
		out["ok"] = false
		out["error"] = "no skill"
		return out
	}
	gem := Gem{
		NameSpec: info.En,
		SkillID:  playerSkillID(info),
		Level:    20,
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
	return out
}

func (s *MCPSession) toolEditSupport(args map[string]any) map[string]any {
	live := s.live()
	s.mu.Lock()
	goal := s.goal
	s.mu.Unlock()
	query := strings.TrimSpace(asString(args["support"]))
	remove := asBool(args["remove"])
	next := live
	title := "輔助"
	if remove && query != "" {
		info := LookupGem(query)
		id := query
		if info != nil {
			id = playerSkillID(info)
			if id == "" {
				id = info.ID
			}
		}
		next = dropSupport(live, id)
		title = "去掉輔助"
	} else {
		var info *GemInfo
		if query != "" {
			info = LookupGem(query)
		}
		if info == nil {
			main := LookupGem(primarySkillID(live, goal))
			info, _ = BestSupportFor(main, goal.SupportID)
		}
		if info != nil {
			g := gemFromInfo(info)
			if g.SkillID != "" && !hasSkill(next, g.SkillID) {
				next = appendSupport(next, g)
				title = displayNameTW(info)
			}
		}
	}
	s.setSnap(next)
	s.noteTitle(title)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	out["part"] = string(partSupport)
	return out
}

func dropSupport(s Snapshot, skillID string) Snapshot {
	if skillID == "" {
		return s
	}
	out := cloneSnap(s)
	idx := mainSkillGroupIndex(out)
	if idx < 0 {
		return out
	}
	kept := make([]Gem, 0, len(out.Skills[idx].Gems))
	for _, g := range out.Skills[idx].Gems {
		if g.SkillID == skillID {
			continue
		}
		kept = append(kept, g)
	}
	out.Skills[idx].Gems = kept
	return out
}

func (s *MCPSession) toolEditEquipment(args map[string]any) map[string]any {
	live := s.live()
	s.mu.Lock()
	goal := s.goal
	s.mu.Unlock()
	next := live
	title := "裝備"
	slot := strings.TrimSpace(asString(args["slot"]))
	if slot == "" || strings.EqualFold(slot, "Weapon 1") || strings.EqualFold(slot, "weapon") {
		if goal.Weapon.Slot != "" {
			next = upsertItem(live, goal.Weapon)
			title = goal.WeaponTitleTW
		}
	} else if goal.ExtraItem.Slot != "" {
		next = upsertItem(live, goal.ExtraItem)
		title = "裝備戒指"
	}
	s.setSnap(next)
	s.noteTitle(title)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	out["part"] = string(partItem)
	return out
}

func (s *MCPSession) toolEditClass(args map[string]any) map[string]any {
	query := strings.TrimSpace(asString(args["class"]) + " " + asString(args["ascendancy"]))
	if query == "" {
		query = asString(args["request"])
	}
	goal := ParseGoal(query)
	next := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      90,
		ClassName:  goal.ClassName,
		Ascendancy: goal.Ascendancy,
		Nodes:      classStart(goal.ClassName),
		Skills:     placeholderSkills(),
	}
	s.mu.Lock()
	s.goal.ClassName = goal.ClassName
	s.goal.ClassTW = goal.ClassTW
	s.goal.Ascendancy = goal.Ascendancy
	s.goal.AscendTW = goal.AscendTW
	s.mu.Unlock()
	s.setSnap(next)
	s.noteTitle("新嘗試：職業改為" + goal.ClassTW)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpNewPage
	out["kind"] = string(ChangeNewAttempt)
	out["classTw"] = goal.ClassTW
	return out
}

func (s *MCPSession) toolReadDescription(args map[string]any) map[string]any {
	query := strings.TrimSpace(asString(args["query"]))
	if query == "" {
		query = strings.TrimSpace(asString(args["id"]))
	}
	info := LookupDescribed(query)
	if info == nil {
		info = LookupGem(query)
	}
	if info == nil {
		return map[string]any{"ok": false, "error": "not found", "query": query}
	}
	return map[string]any{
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
	out := map[string]any{"ok": true, "operation": OpInspect, "available": false, "dps": 0}
	if s.hub == nil {
		return out
	}
	s.hub.mu.Lock()
	ok := s.hub.lastDPSValid
	dps := s.hub.lastDPS
	s.hub.mu.Unlock()
	out["available"] = ok
	out["dps"] = dps
	return out
}

func (s *MCPSession) toolApply() map[string]any {
	live := s.live()
	s.mu.Lock()
	goal := s.goal
	s.mu.Unlock()
	if s.hub == nil {
		return map[string]any{"ok": false, "error": "no hub"}
	}
	if goal.ClassName == "" {
		goal = DefaultGoal()
	}
	reply := ChatReply(goal, live, s.Titles(), false, ChangeNewAttempt, partNone, "", s.Calls())
	c := chatFinishedCommand(live, goal, reply)
	c.Source = "mcp"
	if push := s.hub.beginRun("mcp", ChatNote, []Command{c}); push != nil {
		push()
	}
	return map[string]any{"ok": true, "operation": OpLocal, "applied": true, "titleTw": c.TitleTW}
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
