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

func toolFail(msg string) map[string]any {
	return map[string]any{"ok": false, "error": msg}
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
	ascend, ascendTW := resolveAscendancy(firstArg(args, "ascendancy", "ascend"))
	next := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      90,
		ClassName:  class,
		Ascendancy: ascend,
		Nodes:      classStart(class),
	}
	if n := asInt(args["level"]); n > 0 {
		next.Level = n
	}
	if nodes := asInts(firstPresent(args, "nodes", "passives")); len(nodes) > 0 {
		next = withNodes(next, nodes)
	}
	next = replaceMainSkill(next, Gem{
		NameSpec: skillName,
		SkillID:  skillID,
		Level:    20,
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
	for _, it := range itemsFromModel(firstPresent(args, "equipment", "items", "item")) {
		if it.Slot == "" || len(it.Lines) == 0 {
			continue
		}
		next = upsertItem(next, it)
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
	s.noteTitle("新配裝：" + classTW + "／" + skillTW)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpNewPage
	out["kind"] = string(ChangeNewAttempt)
	out["classTw"] = classTW
	out["skillTw"] = skillTW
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
	nodes := asInts(firstPresent(args, "nodes", "passives"))
	if len(nodes) == 0 {
		return toolFail("webpob_edit_passives requires nodes you chose. Omitting nodes is not a recipe tree.")
	}
	next := withNodes(live, nodes)
	s.setSnap(next)
	s.noteTitle("再點天賦")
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
	query := firstArg(args, "skill", "skillId")
	info := resolveGem(query)
	if info == nil {
		return toolFail("webpob_edit_skill requires skill you chose (id or official name).")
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
	query := firstArg(args, "support", "supportId")
	remove := asBool(args["remove"])
	if query == "" {
		return toolFail("webpob_edit_support requires support you chose.")
	}
	next := live
	title := "輔助"
	if remove {
		info := resolveGem(query)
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
		info := resolveGem(query)
		if info == nil {
			return toolFail("unknown support: " + query)
		}
		g := gemFromInfo(info)
		if g.SkillID != "" && !hasSkill(next, g.SkillID) {
			next = appendSupport(next, g)
			title = displayNameTW(info)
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
	it := itemFromModel(args)
	if len(it.Lines) == 0 {
		items := itemsFromModel(firstPresent(args, "item", "equipment"))
		if len(items) > 0 {
			it = items[0]
		}
	}
	if it.Slot == "" || len(it.Lines) == 0 {
		return toolFail("webpob_edit_equipment requires the item you chose (slot plus base/name/lines). Slot alone is not enough.")
	}
	next := upsertItem(live, it)
	title := "裝備"
	if len(it.Lines) >= 2 {
		title = "裝備：" + it.Lines[1]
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
	class, classTW := resolveClassName(firstArg(args, "class", "className"))
	if class == "" {
		return toolFail("webpob_edit_class requires class you chose.")
	}
	ascend, ascendTW := resolveAscendancy(firstArg(args, "ascendancy", "ascend"))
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
	s.noteTitle("新嘗試：職業改為" + classTW)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpNewPage
	out["kind"] = string(ChangeNewAttempt)
	out["classTw"] = classTW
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
	goal = fillDisplayNames(goal, live)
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
	return findSkillInGoal(tradify(query))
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

func resolveAscendancy(s string) (string, string) {
	orig := strings.TrimSpace(tradify(s))
	if orig == "" {
		return "", ""
	}
	raw := strings.ToLower(orig)
	known := map[string][2]string{
		"stormweaver":        {"Stormweaver", "風暴編織者"},
		"風暴編織者":              {"Stormweaver", "風暴編織者"},
		"invoker":            {"Invoker", "祈靈者"},
		"祈靈者":                {"Invoker", "祈靈者"},
		"infernalist":        {"Infernalist", "獄火師"},
		"獄火師":                {"Infernalist", "獄火師"},
		"witchhunter":        {"Witchhunter", "女巫獵人"},
		"女巫獵人":               {"Witchhunter", "女巫獵人"},
		"deadeye":            {"Deadeye", "銳眼"},
		"pathfinder":         {"Pathfinder", "追獵者"},
		"amazon":             {"Amazon", "亞馬遜"},
		"ritualist":          {"Ritualist", "祭祀者"},
		"titan":              {"Titan", "泰坦"},
		"warbringer":         {"Warbringer", "戰爭使者"},
		"tactician":          {"Tactician", "戰略家"},
		"chronomancer":       {"Chronomancer", "時空之術士"},
		"blood mage":         {"Blood Mage", "血法師"},
		"acolyte of chayula": {"Acolyte of Chayula", "夏烏拉侍僧"},
	}
	if v, ok := known[raw]; ok {
		return v[0], v[1]
	}
	if v, ok := known[orig]; ok {
		return v[0], v[1]
	}
	return orig, orig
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
		return Item{Slot: "Weapon 1", Lines: splitItemLines(block)}
	case map[string]any:
		slot := strings.TrimSpace(asString(t["slot"]))
		if slot == "" {
			slot = "Weapon 1"
		}
		if raw := strings.TrimSpace(asString(t["item"])); raw != "" {
			return Item{Slot: slot, Lines: splitItemLines(raw)}
		}
		if lines := asStrings(t["lines"]); len(lines) > 0 {
			return Item{Slot: slot, Lines: lines}
		}
		name := strings.TrimSpace(asString(firstPresent(t, "name", "title")))
		base := strings.TrimSpace(asString(firstPresent(t, "base", "baseType", "type")))
		if name == "" && base == "" {
			return Item{}
		}
		rarity := strings.TrimSpace(asString(t["rarity"]))
		if rarity == "" {
			rarity = "RARE"
		}
		lines := []string{"Rarity: " + rarity}
		if name != "" {
			lines = append(lines, name)
		}
		if base != "" {
			lines = append(lines, base)
		}
		return Item{Slot: slot, Lines: lines}
	default:
		return Item{}
	}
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
