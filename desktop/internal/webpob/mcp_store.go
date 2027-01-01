package webpob

import (
	"fmt"
	"strconv"
	"strings"
)

func (s *MCPSession) localResult(next Snapshot, title, part string) map[string]any {
	xml := RenderXML(next)
	s.setSnap(next)
	s.noteTitle(title)
	out := compactBuild(next)
	out["ok"] = true
	out["operation"] = OpLocal
	out["kind"] = string(ChangeLocal)
	if part != "" {
		out["part"] = part
	}
	if lost := xmlReadBackLost(next, xml); len(lost) > 0 {
		out["xmlReadBackWarning"] = lost
		out["hint"] = "本機 XML 往返會丟 " + strings.Join(lost, "、") + "。這次仍已寫入工作階段，沒有被拒絕。"
	}
	out["readBack"] = slimToolOut(compactBuild(ParseSnapshot(xml)))
	return out
}

func (s *MCPSession) toolUndo() map[string]any {
	s.mu.Lock()
	if len(s.past) == 0 {
		s.mu.Unlock()
		return toolFail("webpob_undo: nothing to undo.")
	}
	cur := cloneSnap(s.snap)
	prev := s.past[len(s.past)-1]
	s.past = s.past[:len(s.past)-1]
	s.future = append(s.future, cur)
	s.skipHistory = true
	s.mu.Unlock()
	return s.localResult(prev, "復原", "")
}

func (s *MCPSession) toolRedo() map[string]any {
	s.mu.Lock()
	if len(s.future) == 0 {
		s.mu.Unlock()
		return toolFail("webpob_redo: nothing to redo.")
	}
	cur := cloneSnap(s.snap)
	next := s.future[len(s.future)-1]
	s.future = s.future[:len(s.future)-1]
	s.past = append(s.past, cur)
	s.skipHistory = true
	s.mu.Unlock()
	return s.localResult(next, "重做", "")
}

func (s *MCPSession) toolEditMeta(args map[string]any) map[string]any {
	live := s.live()
	name := firstArg(args, "name", "title")
	_, hasLevel := args["level"]
	classQ := firstArg(args, "class", "className")
	ascQ := firstArg(args, "ascendancy", "ascend")
	sec := firstArg(args, "secondaryAscendancy", "secondary")
	_, hasWS := args["weaponSet"]
	notes := firstArg(args, "notes", "note")
	if name == "" && !hasLevel && classQ == "" && ascQ == "" && sec == "" && !hasWS && notes == "" {
		return toolFail("webpob_edit_meta requires at least one of name, level, class, ascendancy, secondaryAscendancy, weaponSet, notes.")
	}
	next := cloneSnap(live)
	if name != "" {
		next.Name = name
	}
	requestedLevel := 0
	if hasLevel {
		n := asInt(args["level"])
		if n <= 0 {
			return toolFail("webpob_edit_meta requires a positive level you chose.")
		}
		requestedLevel = n
		if n > 100 {
			n = 100
		}
		next.Level = n
	}
	if classQ != "" {
		class, _ := resolveClassName(classQ)
		if class == "" {
			return toolFail("webpob_edit_meta: unknown class " + classQ)
		}
		if class != next.ClassName {
			next.ClassName = class
			next.Nodes = classStart(class)
			next.WeaponSet1, next.WeaponSet2, next.WeaponSet3 = nil, nil, nil
			if ascQ == "" {
				next.Ascendancy = ""
			}
		}
	}
	if ascQ != "" {
		asc, _ := resolveAscendancy(ascQ)
		next.Ascendancy = asc
	}
	if owner, _ := classOwningAscendancy(next.Ascendancy); owner != "" && owner != next.ClassName {
		next.ClassName = owner
		if len(next.Nodes) == 0 {
			next.Nodes = classStart(owner)
		}
	}
	if _, ok := args["secondaryAscendancy"]; ok {
		next.SecondaryAscendancy = sec
	} else if _, ok := args["secondary"]; ok {
		next.SecondaryAscendancy = sec
	}
	if hasWS {
		ws := asInt(args["weaponSet"])
		if ws < 1 || ws > 3 {
			return toolFail("webpob_edit_meta weaponSet must be 1, 2, or 3.")
		}
		next.ActiveWeaponSet = ws
	}
	if notes != "" {
		next.Notes = notes
	}
	syncActiveTreeSpec(&next)
	out := s.localResult(next, "角色資料", string(partNone))
	if requestedLevel > 100 {
		out["requestedLevel"] = requestedLevel
		out["clampedLevel"] = 100
		prev := asString(out["hint"])
		note := "PoE2 角色等級最高 100。已寫入 100，沒有默默丟掉這次切換。"
		if prev == "" {
			out["hint"] = note
		} else {
			out["hint"] = prev + " " + note
		}
	}
	return out
}

func (s *MCPSession) toolResetPassives() map[string]any {
	live := s.live()
	next := cloneSnap(live)
	next.Nodes = classStart(live.ClassName)
	next.WeaponSet1, next.WeaponSet2, next.WeaponSet3 = nil, nil, nil
	next.Mastery, next.Jewels, next.NodeOverrides = nil, nil, nil
	next.AttrStr, next.AttrDex, next.AttrInt = nil, nil, nil
	syncActiveTreeSpec(&next)
	return s.localResult(next, "重置天賦", string(partTree))
}

type attrJob struct {
	nodeID int
	want   string
}

func parseAttributeWant(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "str", "strength":
		return "str", true
	case "dex", "dexterity":
		return "dex", true
	case "int", "intelligence":
		return "int", true
	case "", "null", "none", "clear":
		return "", true
	default:
		return "", false
	}
}

func parseAttributeJobs(args map[string]any) ([]attrJob, string) {
	defaultWant, hasDefault := "", false
	if _, ok := args["attr"]; ok {
		w, ok := parseAttributeWant(asString(args["attr"]))
		if !ok {
			return nil, "webpob_edit_attribute attr must be str, dex, int, or empty to clear."
		}
		defaultWant, hasDefault = w, true
	}
	var jobs []attrJob
	seen := map[int]bool{}
	add := func(id int, want string, hasWant bool) {
		if id <= 0 || seen[id] || !hasWant {
			return
		}
		seen[id] = true
		jobs = append(jobs, attrJob{nodeID: id, want: want})
	}
	if raw := firstPresent(args, "assignments", "overrides"); raw != nil {
		switch t := raw.(type) {
		case []any:
			for _, x := range t {
				m, _ := x.(map[string]any)
				if m == nil {
					continue
				}
				id := asInt(firstPresent(m, "nodeId", "node_id", "node", "id"))
				rawAttr := asString(firstPresent(m, "attr", "attribute"))
				w, ok := parseAttributeWant(rawAttr)
				if rawAttr == "" && hasDefault {
					w, ok = defaultWant, true
				}
				if ok {
					add(id, w, true)
				}
			}
		case []map[string]any:
			for _, m := range t {
				id := asInt(firstPresent(m, "nodeId", "node_id", "node", "id"))
				rawAttr := asString(firstPresent(m, "attr", "attribute"))
				w, ok := parseAttributeWant(rawAttr)
				if rawAttr == "" && hasDefault {
					w, ok = defaultWant, true
				}
				if ok {
					add(id, w, true)
				}
			}
		}
	}
	ids := asInts(firstPresent(args, "nodeIds", "node_ids", "ids"))
	if id := asInt(firstPresent(args, "nodeId", "node")); id > 0 {
		ids = append([]int{id}, ids...)
	}
	if len(ids) > 0 && !hasDefault {
		if len(jobs) == 0 {
			return nil, "webpob_edit_attribute requires attr you chose (str, dex, int, or empty to clear)."
		}
	} else {
		for _, id := range ids {
			add(id, defaultWant, hasDefault)
		}
	}
	if len(jobs) == 0 {
		if asInt(firstPresent(args, "nodeId", "node")) <= 0 && len(asInts(firstPresent(args, "nodeIds", "node_ids", "ids"))) == 0 && firstPresent(args, "assignments", "overrides") == nil {
			return nil, "webpob_edit_attribute requires nodeId or nodeIds you chose."
		}
		if !hasDefault {
			return nil, "webpob_edit_attribute requires attr you chose (str, dex, int, or empty to clear)."
		}
		return nil, "webpob_edit_attribute requires a positive nodeId."
	}
	return jobs, ""
}

func attributeWantLabel(want string) string {
	switch want {
	case "dex":
		return "敏捷"
	case "int":
		return "智慧"
	case "":
		return "未覆蓋"
	default:
		return "力量"
	}
}

func attributeNodeIssue(live Snapshot, nodeID int) (reason, detail string) {
	if _, ok := treeNode(nodeID); !ok {
		return "unknownNode", "nodeId " + strconv.Itoa(nodeID) + " 不是天賦樹上的節點，沒有寫入。請用 unsetAttributeChoiceNodes／allocatedAttributeChoiceNodes 裡已配置的屬性旅行節點（Attribute Choice／屬性／+5 to any Attribute）改力量／敏捷／智慧。"
	}
	if !hasNode(live, nodeID) {
		return "unallocatedNode", "nodeId " + strconv.Itoa(nodeID) + " 還沒點在目前天賦樹上，沒有寫入。請用 unsetAttributeChoiceNodes 裡尚未覆蓋的屬性旅行節點改力量／敏捷／智慧。"
	}
	if !nodeIsAttributeTravel(nodeID) {
		return "notAttributeChoice", "nodeId " + strconv.Itoa(nodeID) + " 不是已配置的屬性旅行節點（Attribute Choice／屬性／+5 to any Attribute），沒有寫入。職業起點、昇華起點、能量護盾小點都不能改屬性。請用 unsetAttributeChoiceNodes 裡的 id。"
	}
	return "", ""
}

func applyAttributeWant(next *Snapshot, nodeID int, want string) {
	next.AttrStr = dropInt(next.AttrStr, nodeID)
	next.AttrDex = dropInt(next.AttrDex, nodeID)
	next.AttrInt = dropInt(next.AttrInt, nodeID)
	switch want {
	case "str":
		next.AttrStr = append(next.AttrStr, nodeID)
	case "dex":
		next.AttrDex = append(next.AttrDex, nodeID)
	case "int":
		next.AttrInt = append(next.AttrInt, nodeID)
	}
}

func (s *MCPSession) toolEditAttribute(args map[string]any) map[string]any {
	jobs, errMsg := parseAttributeJobs(args)
	if errMsg != "" {
		return toolFail(errMsg)
	}
	live := s.live()
	allocated := allocatedAttributeChoiceNodeIDs(live)
	unset := unsetAttributeChoiceNodeIDs(live)
	next := cloneSnap(live)
	var applied, skipped []int
	var firstErr map[string]any
	for _, job := range jobs {
		if reason, detail := attributeNodeIssue(live, job.nodeID); reason != "" {
			if firstErr == nil {
				firstErr = attributeNodeRefuse(reason, detail, allocated)
				firstErr["nodeId"] = job.nodeID
				firstErr["unsetAttributeChoiceNodes"] = unset
			}
			continue
		}
		if nodeAttributeOverride(next, job.nodeID) == job.want {
			skipped = append(skipped, job.nodeID)
			continue
		}
		applyAttributeWant(&next, job.nodeID, job.want)
		applied = append(applied, job.nodeID)
	}
	if len(applied) == 0 {
		if firstErr != nil {
			return firstErr
		}
		label := "該屬性"
		if len(jobs) == 1 {
			label = attributeWantLabel(jobs[0].want)
		}
		detail := "這些 nodeId 已經是" + label + "，沒有寫入。請改 unsetAttributeChoiceNodes 裡尚未覆蓋的節點（一次 webpob_edit_attribute 可把全部 nodeIds 傳進去），或去 webpob_calc／webpob_apply／戰役階段。"
		if len(jobs) == 1 {
			detail = "nodeId " + strconv.Itoa(jobs[0].nodeID) + " 已經是" + label + "，沒有寫入。請改 unsetAttributeChoiceNodes 裡尚未覆蓋的節點（一次 webpob_edit_attribute 可把全部 nodeIds 傳進去），或去 webpob_calc／webpob_apply／戰役階段。"
		}
		out := attributeNodeRefuse("noOp", detail, allocated)
		out["noop"] = true
		out["progress"] = false
		if len(jobs) == 1 {
			out["nodeId"] = jobs[0].nodeID
			out["attr"] = jobs[0].want
		}
		out["skippedNoOpNodeIds"] = skipped
		out["unsetAttributeChoiceNodes"] = unset
		out["hint"] = out["detailTw"]
		attachAttributeShortfall(out, live, sessionCalc(s))
		return out
	}
	syncActiveTreeSpec(&next)
	out := s.localResult(next, "屬性覆蓋", string(partTree))
	out["appliedNodeIds"] = applied
	if len(skipped) > 0 {
		out["skippedNoOpNodeIds"] = skipped
	}
	out["unsetAttributeChoiceNodes"] = unsetAttributeChoiceNodeIDs(next)
	if firstErr != nil {
		out["partial"] = true
		out["hint"] = "已寫入 " + strconv.Itoa(len(applied)) + " 個屬性旅行節點；有些 id 無效，請只用 unsetAttributeChoiceNodes。"
	}
	attrCalc := sessionCalc(s)
	if liveAttributesReported(attrCalc) {
		attrCalc.Str += 5 * (len(next.AttrStr) - len(live.AttrStr))
		attrCalc.Dex += 5 * (len(next.AttrDex) - len(live.AttrDex))
		attrCalc.Int += 5 * (len(next.AttrInt) - len(live.AttrInt))
	}
	attachAttributeShortfall(out, next, attrCalc)
	return out
}

func attributeNodeRefuse(reason, detail string, allocated []int) map[string]any {
	out := toolFail(detail)
	out["reason"] = reason
	out["detailTw"] = detail
	if allocated == nil {
		allocated = []int{}
	}
	out["allocatedTravelNodes"] = allocated
	out["allocatedAttributeChoiceNodes"] = allocated
	return out
}

func (s *MCPSession) toolEditMastery(args map[string]any) map[string]any {
	nodeID := asInt(firstPresent(args, "nodeId", "node"))
	if nodeID <= 0 {
		return toolFail("webpob_edit_mastery requires nodeId you chose.")
	}
	effect := firstArg(args, "effect", "text")
	clear := asBool(args["clear"])
	if effect == "" && !clear {
		return toolFail("webpob_edit_mastery requires effect or clear=true.")
	}
	next := cloneSnap(s.live())
	if next.Mastery == nil {
		next.Mastery = map[int]string{}
	}
	if clear {
		delete(next.Mastery, nodeID)
	} else {
		next.Mastery[nodeID] = effect
	}
	syncActiveTreeSpec(&next)
	return s.localResult(next, "精通", string(partTree))
}

func (s *MCPSession) toolEditNodeOverride(args map[string]any) map[string]any {
	nodeID := asInt(firstPresent(args, "nodeId", "node"))
	if nodeID <= 0 {
		return toolFail("webpob_edit_node_override requires nodeId you chose.")
	}
	next := cloneSnap(s.live())
	kept := make([]NodeOverride, 0, len(next.NodeOverrides))
	for _, ov := range next.NodeOverrides {
		if ov.NodeID != nodeID {
			kept = append(kept, ov)
		}
	}
	if asBool(args["clear"]) {
		next.NodeOverrides = kept
		syncActiveTreeSpec(&next)
		return s.localResult(next, "節點覆蓋", string(partTree))
	}
	ov := NodeOverride{
		NodeID:      nodeID,
		Name:        firstArg(args, "name", "dn"),
		ConqueredBy: firstArg(args, "conqueredBy", "conqueror"),
		Stats:       asStrings(firstPresent(args, "stats", "stat")),
	}
	if ov.Name == "" && ov.ConqueredBy == "" && len(ov.Stats) == 0 {
		return toolFail("webpob_edit_node_override requires name, conqueredBy, stats, or clear=true.")
	}
	next.NodeOverrides = append(kept, ov)
	syncActiveTreeSpec(&next)
	return s.localResult(next, "征服名望", string(partTree))
}

func (s *MCPSession) toolSocketJewel(args map[string]any) map[string]any {
	nodeID := asInt(firstPresent(args, "nodeId", "node"))
	if nodeID <= 0 {
		return toolFail("webpob_socket_jewel requires nodeId you chose.")
	}
	live := s.live()
	sockets := allocatedJewelSocketIDs(live)
	if nodeIsJewelSocket(nodeID) && !hasNode(live, nodeID) {
		detail := "nodeId " + strconv.Itoa(nodeID) + " 是珠寶孔，但還沒點在天賦樹上，不能鑲嵌。請先 webpob_edit_passives add 連到這個珠寶孔，再用同一個 nodeId 呼叫 webpob_socket_jewel。"
		if len(sockets) == 0 {
			detail += " 目前天賦上沒有已配置的珠寶孔。"
		} else {
			detail += " 已配置珠寶孔：" + joinInts(sockets, "、") + "。"
		}
		out := toolFail("webpob_socket_jewel refused: " + detail)
		out["reason"] = "unallocatedJewelSocket"
		out["ok"] = false
		out["nodeId"] = nodeID
		out["allocatedJewelSockets"] = sockets
		out["detailTw"] = detail
		out["hint"] = detail
		attachJewelSocketCandidates(out, live)
		return out
	}
	if !nodeIsJewelSocket(nodeID) || !hasNode(live, nodeID) {
		detail := "nodeId " + strconv.Itoa(nodeID) + " 不是珠寶孔（Jewel Socket），不能鑲嵌。不要把珠寶寫進普通屬性節點。"
		if len(sockets) == 0 {
			detail += " 目前天賦上沒有已配置的珠寶孔。請先 webpob_edit_passives 點上珠寶孔，再用那個 nodeId。"
		} else {
			detail += " 已配置珠寶孔：" + joinInts(sockets, "、") + "。"
		}
		out := toolFail("webpob_socket_jewel refused: " + detail)
		out["reason"] = "notJewelSocket"
		out["ok"] = false
		out["nodeId"] = nodeID
		out["allocatedJewelSockets"] = sockets
		out["detailTw"] = detail
		out["hint"] = detail
		if len(sockets) == 0 {
			attachJewelSocketCandidates(out, live)
		}
		return out
	}
	next := cloneSnap(live)
	if next.Jewels == nil {
		next.Jewels = map[int]int{}
	}
	if asBool(args["remove"]) {
		delete(next.Jewels, nodeID)
		syncActiveTreeSpec(&next)
		return s.localResult(next, "卸下珠寶", string(partTree))
	}
	it := itemFromModel(args)
	if len(it.Lines) == 0 {
		items := itemsFromModel(firstPresent(args, "item", "jewel"))
		if len(items) > 0 {
			it = items[0]
		}
	}
	if len(it.Lines) == 0 && firstArg(args, "name", "base") != "" {
		name := normalizeJewelBaseName(firstArg(args, "name", "base"))
		it.Lines = []string{"Rarity: RARE", name, "--------", "Jewel"}
	} else if canon := normalizeJewelBaseName(itemCatalogBase(it)); canon != "" && canon != itemCatalogBase(it) {
		it.Lines = replaceItemBase(it.Lines, canon)
	}
	if len(it.Lines) == 0 {
		return toolFail("webpob_socket_jewel requires the jewel you chose (name/lines) or remove=true.")
	}
	if refuse := jewelSocketRefuse(it, live, sockets); refuse != nil {
		return refuse
	}
	it.Slot = ""
	if it.ID <= 0 {
		it.ID = nextItemID(next)
	}
	replaced := false
	for i := range next.Items {
		if next.Items[i].ID == it.ID {
			next.Items[i] = it
			replaced = true
			break
		}
	}
	if !replaced {
		next.Items = append(next.Items, it)
	}
	next.Jewels[nodeID] = it.ID
	syncActiveTreeSpec(&next)
	return s.localResult(next, "鑲嵌珠寶", string(partTree))
}

func isJewelItemBase(b *ItemBase) bool {
	if b == nil {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(b.Type), "Jewel") {
		return true
	}
	for _, t := range b.Tags {
		if strings.EqualFold(t, "jewel") {
			return true
		}
	}
	return false
}

func attachJewelSocketCandidates(out map[string]any, live Snapshot) {
	if out == nil {
		return
	}
	rows := nearestReachableJewelSockets(live, 3)
	if len(rows) == 0 {
		return
	}
	out["nearestJewelSockets"] = rows
	hint := asString(out["hint"])
	extra := "nearestJewelSockets 列出目前天賦樹可連的珠寶孔（含 shortest-path add）。請先 webpob_edit_passives add 其中一條 path，再用那個 nodeId 鑲 Ruby／Emerald／Sapphire／Diamond。"
	if hint == "" {
		out["hint"] = extra
	} else if !strings.Contains(hint, "nearestJewelSockets") {
		out["hint"] = hint + " " + extra
	}
}

func canonicalJewelBases() []string {
	return []string{
		"Ruby", "Emerald", "Sapphire", "Diamond",
		"Time-Lost Ruby", "Time-Lost Emerald", "Time-Lost Sapphire", "Time-Lost Diamond",
	}
}

func normalizeJewelBaseName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if b := LookupItemBase(name); b != nil && isJewelItemBase(b) {
		return b.Name
	}
	low := strings.ToLower(name)
	if strings.HasSuffix(low, " jewel") {
		stripped := strings.TrimSpace(name[:len(name)-len(" jewel")])
		if b := LookupItemBase(stripped); b != nil && isJewelItemBase(b) {
			return b.Name
		}
	}
	for _, suffix := range []string{"珠寶", "珠宝"} {
		if strings.HasSuffix(name, suffix) {
			stripped := strings.TrimSpace(strings.TrimSuffix(name, suffix))
			if b := LookupItemBase(stripped); b != nil && isJewelItemBase(b) {
				return b.Name
			}
		}
	}
	return name
}

func jewelSocketRefuse(it Item, live Snapshot, sockets []int) map[string]any {
	charLevel := live.Level
	name := itemCatalogBase(it)
	if name == "" {
		name = firstNonEmptyLine(it.Lines)
	}
	name = normalizeJewelBaseName(name)
	base := LookupItemBase(name)
	if base == nil {
		base = LookupItemBase(normalizeJewelBaseName(itemRareName(it.Lines)))
	}
	if base == nil || !isJewelItemBase(base) {
		detail := "珠寶底材「" + strings.TrimSpace(name) + "」不在 PoE2 目錄。請用 " + strings.Join(canonicalJewelBases(), "／") + "（不要寫 Ruby Jewel），不要寫 Vivid Crimson Jewel 這種杜撰名稱。"
		out := toolFail("webpob_socket_jewel refused: " + detail)
		out["reason"] = "unknownJewelBase"
		out["ok"] = false
		out["base"] = name
		out["allocatedJewelSockets"] = sockets
		out["detailTw"] = detail
		out["hint"] = detail
		return out
	}
	if refuse := rareJewelAffixCountRefuse(it, live, sockets, base); refuse != nil {
		return refuse
	}
	for _, w := range itemAffixWarningsForJewel(it, charLevel) {
		reason := asString(w["reason"])
		if reason == "" {
			reason = "unobtainableAffix"
		}
		line := asString(w["line"])
		detail := asString(w["detailTw"])
		if detail == "" {
			detail = "珠寶詞綴「" + line + "」無法寫入。"
		}
		out := toolFail("webpob_socket_jewel refused: " + detail)
		out["reason"] = reason
		out["ok"] = false
		out["line"] = line
		out["base"] = base.Name
		out["allocatedJewelSockets"] = sockets
		out["detailTw"] = detail
		out["hint"] = detail
		return out
	}
	return nil
}

func rareJewelAffixCountRefuse(it Item, live Snapshot, sockets []int, base *ItemBase) map[string]any {
	charLevel := live.Level
	if itemRarityIsUnique(it.Lines) {
		return nil
	}
	kind := itemRarityKind(it.Lines)
	n := len(itemExplicitModLines(it.Lines))
	if kind == "magic" {
		if n >= 1 && n <= 2 {
			return nil
		}
	} else if n >= 2 && n <= 4 {
		return nil
	}
	reason := "emptyJewelAffixes"
	switch {
	case n == 0:
		reason = "emptyJewelAffixes"
	case n == 1 && kind != "magic":
		reason = "tooFewJewelAffixes"
	case n > 4 || (kind == "magic" && n > 2):
		reason = "tooManyJewelAffixes"
	}
	examples := jewelT1ExampleHintFor(charLevel, live)
	baseName := ""
	if base != nil {
		baseName = base.Name
	}
	detail := fmt.Sprintf("稀有珠寶必須有 2–4 條能骰的珠寶詞綴，這次只有 %d 條，沒有寫入。不要存空的「稀有珠寶」。請寫 Ruby／Emerald／Sapphire（紅玉／翡翠／藍玉）的 T1 成品詞綴，例如 %s。", n, examples)
	if kind == "magic" {
		detail = fmt.Sprintf("魔法珠寶必須有 1–2 條能骰的珠寶詞綴，這次只有 %d 條，沒有寫入。請寫 Ruby／Emerald／Sapphire 的 T1 成品詞綴，例如 %s。", n, examples)
	}
	out := toolFail("webpob_socket_jewel refused: " + detail)
	out["reason"] = reason
	out["ok"] = false
	out["affixCount"] = n
	out["base"] = baseName
	out["allocatedJewelSockets"] = sockets
	out["legalRolled"] = jewelT1ExampleLinesFor(charLevel, live)
	out["detailTw"] = detail
	out["hint"] = detail
	return out
}

func jewelBaseTW(name string, base *ItemBase) string {
	if base != nil {
		if tw := strings.TrimSpace(base.ZhTw); tw != "" {
			return tw
		}
	}
	switch name {
	case "Ruby":
		return "紅玉"
	case "Emerald":
		return "翡翠"
	case "Sapphire":
		return "藍玉"
	default:
		return name
	}
}

func jewelAffixRequiresShield(line string) bool {
	s := strings.TrimSpace(line)
	if s == "" {
		return false
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "from equipped shield") || strings.Contains(low, "equipped shield") {
		return true
	}
	stripped := strings.ReplaceAll(low, "maximum energy shield", "")
	stripped = strings.ReplaceAll(stripped, "energy shield", "")
	if strings.Contains(stripped, "shield") || strings.Contains(stripped, "block") {
		return true
	}
	tw := strings.ReplaceAll(s, "能量護盾", "")
	tw = strings.ReplaceAll(tw, "能量护盾", "")
	if strings.Contains(tw, "盾") || strings.Contains(tw, "格擋") || strings.Contains(tw, "格挡") {
		return true
	}
	return false
}

func jewelAffixUniversallyUseful(line string) bool {
	blob := strings.ToLower(affixTemplate(line) + " " + line)
	for _, k := range []string{
		"life", "armour", "evasion", "energyshield", "elemental", "fire", "projectile", "area", "attack", "crit",
		"生命", "護甲", "閃避", "闪避", "能量護盾", "能量护盾", "元素", "火焰", "投射", "範圍", "范围", "攻擊", "攻击", "暴擊", "暴击",
	} {
		if strings.Contains(blob, strings.ToLower(k)) || strings.Contains(line, k) {
			return true
		}
	}
	return false
}

func equippedShield(snap Snapshot) bool {
	it := slotItem(snap, "Weapon 2")
	if !itemSlotFilled(it) {
		return false
	}
	if b := itemBaseOf(it); b != nil {
		t := strings.ToLower(strings.TrimSpace(b.Type))
		if t == "shield" || strings.Contains(t, "shield") {
			return true
		}
		for _, tag := range b.Tags {
			if strings.EqualFold(strings.TrimSpace(tag), "shield") {
				return true
			}
		}
	}
	blob := strings.ToLower(strings.Join(it.Lines, "\n"))
	return strings.Contains(blob, "shield") || strings.Contains(blob, "盾")
}

func jewelT1ExampleLines(charLevel int) []string {
	return jewelT1ExampleLinesFor(charLevel, Snapshot{})
}

func jewelT1ExampleLinesFor(charLevel int, snap Snapshot) []string {
	if charLevel <= 0 {
		charLevel = 99
	}
	allowShield := equippedShield(snap)
	type pick struct {
		label string
		dmg   string
		def   string
	}
	usable := func(r string) bool {
		r = strings.TrimSpace(r)
		if r == "" {
			return false
		}
		return allowShield || !jewelAffixRequiresShield(r)
	}
	better := func(cur, next string) bool {
		if next == "" {
			return false
		}
		if cur == "" {
			return true
		}
		return !jewelAffixUniversallyUseful(cur) && jewelAffixUniversallyUseful(next)
	}
	var picks []pick
	seen := map[string]bool{}
	for _, name := range []string{"Ruby", "Emerald", "Sapphire"} {
		base := LookupItemBase(name)
		label := jewelBaseTW(name, base)
		row := pick{label: label}
		for _, r := range legalRolledAffixesOnBaseAtLevel(base, "", 24, charLevel) {
			r = strings.TrimSpace(r)
			if !usable(r) || seen[r] {
				continue
			}
			switch affixRoleBucket(r) {
			case "damage":
				if better(row.dmg, r) {
					row.dmg = r
				}
			case "defense", "resist":
				if better(row.def, r) {
					row.def = r
				}
			}
		}
		picks = append(picks, row)
	}
	var out []string
	add := func(label, line string) {
		line = strings.TrimSpace(line)
		if label == "" || line == "" || seen[line] || len(out) >= 4 {
			return
		}
		if !allowShield && jewelAffixRequiresShield(line) {
			return
		}
		seen[line] = true
		out = append(out, label+"："+line)
	}
	// One roll per jewel base first so 紅玉／翡翠／藍玉 all appear, then a second mix of offence/defence.
	for i, p := range picks {
		if i%2 == 0 {
			add(p.label, p.dmg)
			if p.dmg == "" {
				add(p.label, p.def)
			}
		} else {
			add(p.label, p.def)
			if p.def == "" {
				add(p.label, p.dmg)
			}
		}
	}
	for _, p := range picks {
		add(p.label, p.def)
		add(p.label, p.dmg)
	}
	if len(out) < 3 {
		for _, name := range []string{"Ruby", "Emerald", "Sapphire"} {
			base := LookupItemBase(name)
			label := jewelBaseTW(name, base)
			for _, r := range legalRolledAffixesOnBaseAtLevel(base, "", 12, charLevel) {
				if usable(r) {
					add(label, r)
				}
			}
		}
	}
	return out
}

func jewelT1ExampleHint(charLevel int) string {
	return jewelT1ExampleHintFor(charLevel, Snapshot{})
}

func jewelT1ExampleHintFor(charLevel int, snap Snapshot) string {
	return strings.Join(jewelT1ExampleLinesFor(charLevel, snap), "；")
}

func jewelAffixExampleLines(charLevel int) []string {
	return jewelT1ExampleLines(charLevel)
}

func jewelAffixExamples(charLevel int) string {
	if hint := jewelT1ExampleHint(charLevel); hint != "" {
		return hint
	}
	return "+12% to Fire Resistance；12% increased Magnitude of Damaging Ailments you inflict；+8% to Cold Resistance"
}

func firstNonEmptyLine(lines []string) string {
	for _, line := range lines {
		s := strings.TrimSpace(line)
		if s == "" || s == "--------" {
			continue
		}
		low := strings.ToLower(s)
		if strings.HasPrefix(low, "rarity:") {
			continue
		}
		return s
	}
	return ""
}

func (s *MCPSession) toolEditTreeSpec(args map[string]any) map[string]any {
	action := strings.ToLower(firstArg(args, "action"))
	if action == "" {
		return toolFail("webpob_edit_tree_spec requires action you chose (switch, add, delete, rename, reorder).")
	}
	next := cloneSnap(s.live())
	ensureTreeSpecs(&next)
	switch action {
	case "switch":
		idx := asInt(args["index"])
		if idx < 0 || idx >= len(next.TreeSpecs) {
			return toolFail("webpob_edit_tree_spec switch requires a valid index.")
		}
		syncActiveTreeSpec(&next)
		next.ActiveTreeSpec = idx
		applyTree(&next, next.TreeSpecs[idx])
	case "add":
		title := firstArg(args, "title", "name")
		if title == "" {
			title = "Tree " + itoa(len(next.TreeSpecs)+1)
		}
		spec := snapshotTree(next)
		if !asBool(args["clone"]) {
			spec.Nodes = classStart(next.ClassName)
			spec.WeaponSet1, spec.WeaponSet2, spec.WeaponSet3 = nil, nil, nil
			spec.Mastery, spec.Jewels, spec.NodeOverrides = nil, nil, nil
			spec.AttrStr, spec.AttrDex, spec.AttrInt = nil, nil, nil
		}
		spec.Title = title
		syncActiveTreeSpec(&next)
		next.TreeSpecs = append(next.TreeSpecs, spec)
		next.ActiveTreeSpec = len(next.TreeSpecs) - 1
		applyTree(&next, spec)
	case "delete":
		idx := asInt(args["index"])
		if len(next.TreeSpecs) <= 1 {
			return toolFail("webpob_edit_tree_spec cannot delete the last spec.")
		}
		if idx < 0 || idx >= len(next.TreeSpecs) {
			return toolFail("webpob_edit_tree_spec delete requires a valid index.")
		}
		next.TreeSpecs = append(next.TreeSpecs[:idx], next.TreeSpecs[idx+1:]...)
		if next.ActiveTreeSpec >= len(next.TreeSpecs) {
			next.ActiveTreeSpec = len(next.TreeSpecs) - 1
		}
		applyTree(&next, next.TreeSpecs[next.ActiveTreeSpec])
	case "rename":
		idx := asInt(args["index"])
		title := firstArg(args, "title", "name")
		if title == "" {
			return toolFail("webpob_edit_tree_spec rename requires title.")
		}
		if idx < 0 || idx >= len(next.TreeSpecs) {
			idx = next.ActiveTreeSpec
		}
		next.TreeSpecs[idx].Title = title
		if idx == next.ActiveTreeSpec {
			next.Name = title
		}
	case "reorder":
		from, to := asInt(args["from"]), asInt(args["to"])
		if from < 0 || from >= len(next.TreeSpecs) || to < 0 || to >= len(next.TreeSpecs) {
			return toolFail("webpob_edit_tree_spec reorder requires from and to indexes.")
		}
		spec := next.TreeSpecs[from]
		rest := append([]TreeSpecData(nil), next.TreeSpecs[:from]...)
		rest = append(rest, next.TreeSpecs[from+1:]...)
		if to > from {
			to--
		}
		next.TreeSpecs = append(rest[:to], append([]TreeSpecData{spec}, rest[to:]...)...)
		if next.ActiveTreeSpec == from {
			next.ActiveTreeSpec = to
		} else if from < next.ActiveTreeSpec && to >= next.ActiveTreeSpec {
			next.ActiveTreeSpec--
		} else if from > next.ActiveTreeSpec && to <= next.ActiveTreeSpec {
			next.ActiveTreeSpec++
		}
	default:
		return toolFail("webpob_edit_tree_spec action must be switch, add, delete, rename, or reorder.")
	}
	return s.localResult(next, "天賦方案", string(partTree))
}

func (s *MCPSession) toolEditWeaponSetNodes(args map[string]any) map[string]any {
	ws := asInt(firstPresent(args, "weaponSet", "set"))
	if ws < 1 || ws > 3 {
		return toolFail("webpob_edit_weapon_set_nodes requires weaponSet 1, 2, or 3.")
	}
	setNodes := asInts(firstPresent(args, "nodes", "passives"))
	addNodes := asInts(firstPresent(args, "add"))
	removeNodes := asInts(firstPresent(args, "remove"))
	if len(setNodes) == 0 && len(addNodes) == 0 && len(removeNodes) == 0 {
		return toolFail("webpob_edit_weapon_set_nodes requires nodes, add, and/or remove.")
	}
	next := cloneSnap(s.live())
	cur := weaponSetNodes(next, ws)
	if len(setNodes) > 0 {
		cur = append([]int(nil), setNodes...)
	}
	cur = withoutList(cur, removeNodes)
	for _, id := range addNodes {
		if !hasInt(cur, id) {
			cur = append(cur, id)
		}
	}
	setWeaponSetNodes(&next, ws, cur)
	syncActiveTreeSpec(&next)
	return s.localResult(next, "武器組天賦", string(partTree))
}

func (s *MCPSession) toolSetMainSkillGroup(args map[string]any) map[string]any {
	live := s.live()
	idx := groupIndexFromArgs(live, args)
	if idx < 0 {
		return toolFail("webpob_set_main_skill_group requires skill or index you chose.")
	}
	next := cloneSnap(live)
	next.MainSkillGroup = idx
	return s.localResult(next, "主技能組", string(partSkill))
}

func (s *MCPSession) toolToggleSkillGroup(args map[string]any) map[string]any {
	live := s.live()
	idx := groupIndexFromArgs(live, args)
	if idx < 0 {
		return toolFail("webpob_toggle_skill_group requires skill or index you chose.")
	}
	next := cloneSnap(live)
	if _, ok := args["enabled"]; ok {
		next.Skills[idx].Disabled = !asBool(args["enabled"])
	} else {
		next.Skills[idx].Disabled = !next.Skills[idx].Disabled
	}
	out := s.localResult(next, "技能組開關", string(partSkill))
	s.attachSpiritReservation(out, next)
	return out
}

func (s *MCPSession) toolUpdateSkillGroup(args map[string]any) map[string]any {
	live := s.live()
	idx := groupIndexFromArgs(live, args)
	if idx < 0 {
		return toolFail("webpob_update_skill_group requires skill or index you chose.")
	}
	_, hasLabel := args["label"]
	_, hasSlot := args["slot"]
	_, hasWS := args["weaponSets"]
	_, hasMain := args["mainActive"]
	_, hasDPS := args["fullDps"]
	if !hasLabel && !hasSlot && !hasWS && !hasMain && !hasDPS {
		return toolFail("webpob_update_skill_group requires label, slot, weaponSets, mainActive, or fullDps.")
	}
	next := cloneSnap(live)
	if hasLabel {
		next.Skills[idx].Label = asString(args["label"])
	}
	if hasSlot {
		next.Skills[idx].Slot = asString(args["slot"])
	}
	if hasWS {
		next.Skills[idx].WeaponSets = asInts(args["weaponSets"])
	}
	if hasMain {
		next.Skills[idx].MainActive = asInt(args["mainActive"])
	}
	if hasDPS {
		next.Skills[idx].FullDPS = asBool(args["fullDps"])
	}
	return s.localResult(next, "技能組", string(partSkill))
}

func (s *MCPSession) toolAddGrantedSkill(args map[string]any) map[string]any {
	query := firstArg(args, "skill", "gem")
	if query == "" {
		return toolFail("webpob_add_granted_skill requires skill you chose.")
	}
	live := s.live()
	g, info := chosenActiveGem(query, live.Level)
	if info == nil && g.SkillID == "" {
		g = Gem{NameSpec: query, SkillID: query, Level: wearableGemLevel(live.Level), FromItem: true}
	}
	if n := asInt(args["level"]); n > 0 {
		g.Level = n
	}
	g.FromItem = true
	g.SkillMinion = firstArg(args, "minion", "skillMinion")
	if hasSkill(live, g.SkillID) {
		return toolFail("webpob_add_granted_skill: that skill group already exists.")
	}
	next := cloneSnap(live)
	grp := SkillGroup{
		Label:  firstArg(args, "label"),
		Source: firstArg(args, "source"),
		Slot:   firstArg(args, "slot"),
		Gems:   []Gem{g},
	}
	if grp.Source == "" {
		grp.Source = "Item"
	}
	next.Skills = append(next.Skills, grp)
	return s.localResult(next, "物品授予技能", string(partSkill))
}

func (s *MCPSession) toolEditSkillSet(args map[string]any) map[string]any {
	action := strings.ToLower(firstArg(args, "action"))
	if action == "" {
		return toolFail("webpob_edit_skill_set requires action you chose (switch, add, delete).")
	}
	next := cloneSnap(s.live())
	ensureSkillSets(&next)
	switch action {
	case "switch":
		idx := asInt(args["index"])
		if idx < 0 || idx >= len(next.SkillSets) {
			return toolFail("webpob_edit_skill_set switch requires a valid index.")
		}
		syncActiveSkillSet(&next)
		next.ActiveSkillSet = idx
		next.Skills = append([]SkillGroup(nil), next.SkillSets[idx].Skills...)
		next.MainSkillGroup = next.SkillSets[idx].MainSkillGroup
	case "add":
		title := firstArg(args, "title", "name")
		if title == "" {
			title = "Skill Set " + itoa(len(next.SkillSets)+1)
		}
		syncActiveSkillSet(&next)
		set := SkillSetData{ID: itoa(len(next.SkillSets) + 1), Title: title, Skills: placeholderSkills()}
		if asBool(args["clone"]) {
			set.Skills = append([]SkillGroup(nil), next.Skills...)
			set.MainSkillGroup = next.MainSkillGroup
		}
		next.SkillSets = append(next.SkillSets, set)
		next.ActiveSkillSet = len(next.SkillSets) - 1
		next.Skills = append([]SkillGroup(nil), set.Skills...)
		next.MainSkillGroup = set.MainSkillGroup
	case "delete":
		idx := asInt(args["index"])
		if len(next.SkillSets) <= 1 {
			return toolFail("webpob_edit_skill_set cannot delete the last set.")
		}
		if idx < 0 || idx >= len(next.SkillSets) {
			return toolFail("webpob_edit_skill_set delete requires a valid index.")
		}
		next.SkillSets = append(next.SkillSets[:idx], next.SkillSets[idx+1:]...)
		if next.ActiveSkillSet >= len(next.SkillSets) {
			next.ActiveSkillSet = len(next.SkillSets) - 1
		}
		next.Skills = append([]SkillGroup(nil), next.SkillSets[next.ActiveSkillSet].Skills...)
		next.MainSkillGroup = next.SkillSets[next.ActiveSkillSet].MainSkillGroup
	default:
		return toolFail("webpob_edit_skill_set action must be switch, add, or delete.")
	}
	return s.localResult(next, "技能方案", string(partSkill))
}

func (s *MCPSession) toolToggleFlask(args map[string]any) map[string]any {
	slot := firstArg(args, "slot")
	if slot == "" {
		return toolFail("webpob_toggle_flask requires slot you chose (Flask 1 or Charm 1).")
	}
	next := cloneSnap(s.live())
	found := false
	for i := range next.Items {
		if !strings.EqualFold(next.Items[i].Slot, slot) {
			continue
		}
		found = true
		if _, ok := args["active"]; ok {
			next.Items[i].Active = asBool(args["active"])
		} else {
			next.Items[i].Active = !next.Items[i].Active
		}
	}
	if !found {
		return toolFail("webpob_toggle_flask: no item in slot " + slot)
	}
	return s.localResult(next, "藥劑開關", string(partItem))
}

func (s *MCPSession) toolEditItemSet(args map[string]any) map[string]any {
	action := strings.ToLower(firstArg(args, "action"))
	if action == "" {
		return toolFail("webpob_edit_item_set requires action you chose (switch, add, delete).")
	}
	next := cloneSnap(s.live())
	ensureItemSets(&next)
	switch action {
	case "switch":
		idx := asInt(args["index"])
		if idx < 0 || idx >= len(next.ItemSets) {
			return toolFail("webpob_edit_item_set switch requires a valid index.")
		}
		syncActiveItemSet(&next)
		next.ActiveItemSet = idx
		applyItemSetSlots(&next, next.ItemSets[idx])
		if next.ItemSets[idx].WeaponSet > 0 {
			next.ActiveWeaponSet = next.ItemSets[idx].WeaponSet
		}
	case "add":
		title := firstArg(args, "title", "name")
		if title == "" {
			title = "Item Set " + itoa(len(next.ItemSets)+1)
		}
		syncActiveItemSet(&next)
		set := ItemSetData{ID: itoa(len(next.ItemSets) + 1), Title: title, WeaponSet: next.ActiveWeaponSet}
		if asBool(args["clone"]) {
			set.Slots = equippedSlots(next)
		}
		next.ItemSets = append(next.ItemSets, set)
		next.ActiveItemSet = len(next.ItemSets) - 1
		applyItemSetSlots(&next, set)
	case "delete":
		idx := asInt(args["index"])
		if len(next.ItemSets) <= 1 {
			return toolFail("webpob_edit_item_set cannot delete the last set.")
		}
		if idx < 0 || idx >= len(next.ItemSets) {
			return toolFail("webpob_edit_item_set delete requires a valid index.")
		}
		next.ItemSets = append(next.ItemSets[:idx], next.ItemSets[idx+1:]...)
		if next.ActiveItemSet >= len(next.ItemSets) {
			next.ActiveItemSet = len(next.ItemSets) - 1
		}
		applyItemSetSlots(&next, next.ItemSets[next.ActiveItemSet])
	default:
		return toolFail("webpob_edit_item_set action must be switch, add, or delete.")
	}
	return s.localResult(next, "裝備方案", string(partItem))
}

func (s *MCPSession) toolEditConfig(args map[string]any) map[string]any {
	inputs := configInputsFromArgs(args)
	if len(inputs) == 0 {
		return toolFail("webpob_edit_config requires at least one input {name, boolean|number|string}.")
	}
	next := cloneSnap(s.live())
	byName := map[string]int{}
	for i, in := range next.Config {
		byName[in.Name] = i
	}
	for _, in := range inputs {
		if i, ok := byName[in.Name]; ok {
			next.Config[i] = in
			continue
		}
		byName[in.Name] = len(next.Config)
		next.Config = append(next.Config, in)
	}
	return s.localResult(next, "計算設定", "")
}

func (s *MCPSession) toolEditPlanner(args map[string]any) map[string]any {
	name := firstArg(args, "name")
	author := firstArg(args, "author")
	desc := firstArg(args, "description", "desc")
	slot := firstArg(args, "slot")
	note := firstArg(args, "note", "text")
	clearSlot := asBool(args["clearSlot"])
	if name == "" && author == "" && desc == "" && slot == "" {
		return toolFail("webpob_edit_planner requires name, author, description, or a slot note.")
	}
	if slot != "" && note == "" && !clearSlot {
		return toolFail("webpob_edit_planner slot note requires note or clearSlot=true.")
	}
	next := cloneSnap(s.live())
	if name != "" {
		next.PlannerName = name
	}
	if author != "" {
		next.PlannerAuthor = author
	}
	if desc != "" {
		next.PlannerDesc = desc
	}
	if slot != "" {
		kept := make([]PlannerNote, 0, len(next.PlannerSlotNotes))
		for _, n := range next.PlannerSlotNotes {
			if !strings.EqualFold(n.Slot, slot) {
				kept = append(kept, n)
			}
		}
		if !clearSlot {
			mode := firstArg(args, "mode")
			if mode == "" {
				mode = "prepend"
			}
			kept = append(kept, PlannerNote{Slot: slot, Mode: mode, Text: note})
		}
		next.PlannerSlotNotes = kept
	}
	return s.localResult(next, "規劃註記", "")
}

func ensureTreeSpecs(s *Snapshot) {
	if len(s.TreeSpecs) > 0 {
		return
	}
	s.TreeSpecs = []TreeSpecData{snapshotTree(*s)}
	s.ActiveTreeSpec = 0
}

func syncActiveTreeSpec(s *Snapshot) {
	ensureTreeSpecs(s)
	idx := s.ActiveTreeSpec
	if idx < 0 || idx >= len(s.TreeSpecs) {
		idx = 0
		s.ActiveTreeSpec = 0
	}
	s.TreeSpecs[idx] = snapshotTree(*s)
}

func ensureSkillSets(s *Snapshot) {
	if len(s.SkillSets) > 0 {
		return
	}
	s.SkillSets = []SkillSetData{{ID: "1", Title: "Default", Skills: append([]SkillGroup(nil), s.Skills...), MainSkillGroup: s.MainSkillGroup}}
	s.ActiveSkillSet = 0
}

func syncActiveSkillSet(s *Snapshot) {
	ensureSkillSets(s)
	idx := s.ActiveSkillSet
	if idx < 0 || idx >= len(s.SkillSets) {
		idx = 0
		s.ActiveSkillSet = 0
	}
	s.SkillSets[idx].Skills = append([]SkillGroup(nil), s.Skills...)
	s.SkillSets[idx].MainSkillGroup = s.MainSkillGroup
}

func ensureItemSets(s *Snapshot) {
	if len(s.ItemSets) > 0 {
		return
	}
	s.ItemSets = []ItemSetData{{ID: "1", Title: "Default", WeaponSet: s.ActiveWeaponSet, Slots: equippedSlots(*s)}}
	s.ActiveItemSet = 0
}

func syncActiveItemSet(s *Snapshot) {
	ensureItemSets(s)
	idx := s.ActiveItemSet
	if idx < 0 || idx >= len(s.ItemSets) {
		idx = 0
		s.ActiveItemSet = 0
	}
	s.ItemSets[idx].Slots = equippedSlots(*s)
	s.ItemSets[idx].WeaponSet = s.ActiveWeaponSet
}

func equippedSlots(s Snapshot) []Item {
	out := make([]Item, 0, len(s.Items))
	for _, it := range s.Items {
		if it.Slot == "" {
			continue
		}
		out = append(out, Item{ID: it.ID, Slot: normalizeEquipmentSlot(it.Slot), Active: it.Active})
	}
	return out
}

func groupIndexFromArgs(s Snapshot, args map[string]any) int {
	if _, ok := args["index"]; ok {
		idx := asInt(args["index"])
		if idx >= 0 && idx < len(s.Skills) {
			return idx
		}
		return -1
	}
	q := firstArg(args, "skill", "group")
	if q == "" {
		return -1
	}
	return skillGroupIndexByActive(s, q)
}

func weaponSetNodes(s Snapshot, ws int) []int {
	switch ws {
	case 2:
		return append([]int(nil), s.WeaponSet2...)
	case 3:
		return append([]int(nil), s.WeaponSet3...)
	default:
		return append([]int(nil), s.WeaponSet1...)
	}
}

func setWeaponSetNodes(s *Snapshot, ws int, nodes []int) {
	switch ws {
	case 2:
		s.WeaponSet2 = nodes
	case 3:
		s.WeaponSet3 = nodes
	default:
		s.WeaponSet1 = nodes
	}
}

func dropInt(ids []int, drop int) []int {
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id != drop {
			out = append(out, id)
		}
	}
	return out
}

func withoutList(ids, drop []int) []int {
	if len(drop) == 0 {
		return ids
	}
	skip := map[int]bool{}
	for _, id := range drop {
		skip[id] = true
	}
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if !skip[id] {
			out = append(out, id)
		}
	}
	return out
}

func hasInt(ids []int, want int) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func configInputsFromArgs(args map[string]any) []ConfigInput {
	var out []ConfigInput
	raw := firstPresent(args, "inputs", "config")
	switch t := raw.(type) {
	case []any:
		for _, x := range t {
			m, _ := x.(map[string]any)
			if in, ok := configInputFromMap(m); ok {
				out = append(out, in)
			}
		}
	case []map[string]any:
		for _, m := range t {
			if in, ok := configInputFromMap(m); ok {
				out = append(out, in)
			}
		}
	}
	if in, ok := configInputFromMap(args); ok {
		out = append(out, in)
	}
	return out
}

func configInputFromMap(m map[string]any) (ConfigInput, bool) {
	if m == nil {
		return ConfigInput{}, false
	}
	name := strings.TrimSpace(asString(m["name"]))
	if name == "" || name == asString(m["action"]) {
		return ConfigInput{}, false
	}
	in := ConfigInput{Name: name}
	if _, ok := m["boolean"]; ok {
		in.Kind = "boolean"
		in.Bool = asBool(m["boolean"])
		return in, true
	}
	if _, ok := m["number"]; ok {
		in.Kind = "number"
		in.Number = asFloat(m["number"])
		return in, true
	}
	if _, ok := m["string"]; ok {
		in.Kind = "string"
		in.Text = asString(m["string"])
		return in, true
	}
	return ConfigInput{}, false
}

func asFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case string:
		n := 0.0
		_, _ = fmtSscanf(t, &n)
		return n
	default:
		return float64(asInt(v))
	}
}

func fmtSscanf(s string, n *float64) (int, error) {
	var ip, frac int
	neg := false
	i := 0
	if strings.HasPrefix(s, "-") {
		neg = true
		i++
	}
	dot := false
	div := 1
	for ; i < len(s); i++ {
		c := s[i]
		if c == '.' && !dot {
			dot = true
			continue
		}
		if c < '0' || c > '9' {
			break
		}
		if !dot {
			ip = ip*10 + int(c-'0')
		} else {
			frac = frac*10 + int(c-'0')
			div *= 10
		}
	}
	v := float64(ip)
	if div > 1 {
		v += float64(frac) / float64(div)
	}
	if neg {
		v = -v
	}
	*n = v
	return 1, nil
}
