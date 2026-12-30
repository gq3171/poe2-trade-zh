package webpob

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const (
	blueprintCoverageDamage  = "damage_delivery"
	blueprintCoverageClear   = "clear"
	blueprintCoverageBoss    = "boss"
	blueprintCoverageDefense = "defense"
	blueprintCoverageSustain = "sustain"
	blueprintCoverageSpirit  = "spirit"
)

func blueprintCoverageKeys() []string {
	return []string{
		blueprintCoverageDamage,
		blueprintCoverageClear,
		blueprintCoverageBoss,
		blueprintCoverageDefense,
		blueprintCoverageSustain,
		blueprintCoverageSpirit,
	}
}

func (s *MCPSession) markWrotePage() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.wrotePage = true
	s.mu.Unlock()
}

func (s *MCPSession) hasMechanismPlan() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return mechanismPlanComplete(s.blueprint)
}

func (s *MCPSession) hasLevelingRoute() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return levelingRouteComplete(s.route)
}

func (s *MCPSession) needsLevelingRoute() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	want := s.wantRoute
	s.mu.Unlock()
	if want {
		return true
	}
	return askedLevelingFrom("", s)
}

func (s *MCPSession) wroteNewPage() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wrotePage
}

func mechanismPlanComplete(bp map[string]any) bool {
	if bp == nil {
		return false
	}
	if strings.TrimSpace(asString(bp["explanation"])) == "" {
		return false
	}
	if strings.TrimSpace(asString(firstPresent(bp, "unusedInteraction", "unused"))) == "" {
		return false
	}
	if strings.TrimSpace(asString(firstPresent(bp, "chosenVsSamples", "differsFromSamples"))) == "" {
		return false
	}
	dirs := asStrings(firstPresent(bp, "comparedDirections", "directions"))
	if len(dirs) < 2 {
		return false
	}
	cov := asAnyMap(firstPresent(bp, "coverage", "answers"))
	for _, k := range blueprintCoverageKeys() {
		if strings.TrimSpace(asString(cov[k])) == "" {
			return false
		}
	}
	return true
}

func levelingRouteComplete(route map[string]any) bool {
	stages := routeStages(route)
	if len(stages) < 2 {
		return false
	}
	low, high := false, false
	for _, st := range stages {
		lv := asInt(st["level"])
		plan := strings.TrimSpace(asString(firstPresent(st, "plan", "notes", "skill")))
		if lv <= 0 || plan == "" {
			return false
		}
		if lv <= 20 {
			low = true
		}
		if lv >= 90 {
			high = true
		}
	}
	return low && high
}

func routeStages(route map[string]any) []map[string]any {
	if route == nil {
		return nil
	}
	return studyRows(firstPresent(route, "stages", "route"))
}

func asAnyMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func (s *MCPSession) toolSetBlueprint(args map[string]any) map[string]any {
	if args == nil {
		args = map[string]any{}
	}
	rec := argumentRecord(args)
	fail := func(msg string) map[string]any {
		out := toolFail(msg)
		out["receivedKeys"] = rec["keys"]
		out["receivedEmpty"] = rec["empty"]
		if rec["parseError"] != nil {
			out["parseError"] = rec["parseError"]
			out["receivedRaw"] = rec["raw"]
		}
		out["hint"] = "Pass top-level strings explanation, unusedInteraction, chosenVsSamples, comparedDirections (≥2), and damage_delivery/clear/boss/defense/sustain/spirit. Empty {} is not a plan."
		return out
	}
	if pe := asString(args["_parseError"]); pe != "" {
		return fail("webpob_set_blueprint arguments did not parse as JSON (" + pe + "). The schema is top-level strings, not an empty object. Retry with the required fields filled.")
	}
	explanation := strings.TrimSpace(firstArg(args, "explanation", "mechanism", "notes"))
	unused := strings.TrimSpace(firstArg(args, "unusedInteraction", "unused"))
	differs := strings.TrimSpace(firstArg(args, "chosenVsSamples", "differsFromSamples"))
	dirs := splitMechanismDirs(firstPresent(args, "comparedDirections", "directions"))
	cov := coverageMapFromArgs(args)
	if explanation == "" || unused == "" || differs == "" || len(dirs) < 2 {
		return fail("webpob_set_blueprint requires explanation, unusedInteraction, chosenVsSamples, and comparedDirections (at least two mechanism directions). Write a falsifiable plan before assembling gear, skills, or passives. Do not copy a studied sample package.")
	}
	missing := make([]string, 0)
	coverage := map[string]any{}
	for _, k := range blueprintCoverageKeys() {
		v := strings.TrimSpace(asString(cov[k]))
		if v == "" {
			v = strings.TrimSpace(asString(args[k]))
		}
		if v == "" {
			missing = append(missing, k)
			continue
		}
		coverage[k] = v
	}
	if len(missing) > 0 {
		return fail("webpob_set_blueprint coverage is missing " + strings.Join(missing, ", ") + ". Answer damage_delivery, clear, boss, defense, sustain, and spirit before assembling. These may be top-level strings.")
	}
	bp := map[string]any{
		"explanation":        explanation,
		"unusedInteraction":  unused,
		"chosenVsSamples":    differs,
		"comparedDirections": append([]string(nil), dirs...),
		"coverage":           coverage,
		"unverified":         asStrings(firstPresent(args, "unverified", "unresolved")),
		"components":         strings.TrimSpace(firstArg(args, "components", "componentMap")),
		"rotation":           strings.TrimSpace(firstArg(args, "rotation")),
	}
	s.mu.Lock()
	s.blueprint = bp
	s.mu.Unlock()
	out := map[string]any{
		"ok":            true,
		"operation":     OpInspect,
		"tool":          ToolSetBlueprint,
		"blueprint":     bp,
		"accepted":      true,
		"hint":          "機制藍圖已記錄。現在才開始組技能／天賦／裝備。一次改一件，接著 webpob_calc 同時看輸出與防禦。不要從天梯共識當起點，也不要整組複製樣本。",
		"importable":    false,
		"needBlueprint": false,
		"receivedKeys":  rec["keys"],
	}
	if conflict := defensePlanConflict(bp, s.live()); conflict != "" {
		out["defenseMismatch"] = conflict
		out["hint"] = asString(out["hint"]) + " " + conflict
	}
	return out
}

func (s *MCPSession) toolSetRoute(args map[string]any) map[string]any {
	if args == nil {
		args = map[string]any{}
	}
	rec := argumentRecord(args)
	fail := func(msg string) map[string]any {
		out := toolFail(msg)
		out["receivedKeys"] = rec["keys"]
		out["receivedEmpty"] = rec["empty"]
		if rec["parseError"] != nil {
			out["parseError"] = rec["parseError"]
			out["receivedRaw"] = rec["raw"]
		}
		return out
	}
	route := map[string]any{
		"stages": studyRows(firstPresent(args, "stages", "route")),
		"notes":  strings.TrimSpace(firstArg(args, "notes", "summary")),
	}
	if !levelingRouteComplete(route) {
		return fail("webpob_set_route requires stages from the campaign start through endgame: at least two entries, one at level ≤20 and one at level ≥90, each with level plus plan/skill. Build the 1–99 route from the endgame backward, then check each listed stage with webpob_edit_level and webpob_calc.")
	}
	s.mu.Lock()
	s.route = route
	s.measuredLevels = nil
	s.mu.Unlock()
	levels := make([]string, 0)
	for _, st := range routeStages(route) {
		if lv := asInt(st["level"]); lv > 0 {
			levels = append(levels, strconv.Itoa(lv))
		}
	}
	return map[string]any{
		"ok":           true,
		"operation":    OpInspect,
		"tool":         ToolSetRoute,
		"route":        route,
		"receivedKeys": rec["keys"],
		"hint":         "1–99 路線已記錄。請對每個階段（" + strings.Join(levels, "／") + "）呼叫 webpob_edit_level 再 webpob_calc，量完把等級改回終局。玩家回覆會用官方繁中講這條路線。",
	}
}

func (s *MCPSession) toolAuditBuild() map[string]any {
	snap := s.live()
	calc := sessionCalc(s)
	out := map[string]any{
		"ok":         true,
		"operation":  OpInspect,
		"tool":       ToolAuditBuild,
		"emptySlots": emptyCoreSlots(snap),
		"calc":       liveCalcJSON(calc),
		"resGaps":    resGaps(calc),
		"config":     configNames(snap),
		"unverified": []string{},
	}
	if s != nil {
		s.mu.Lock()
		if s.blueprint != nil {
			out["blueprint"] = s.blueprint
			out["unverified"] = asStrings(s.blueprint["unverified"])
		}
		if s.route != nil {
			out["route"] = s.route
		}
		s.mu.Unlock()
	}
	warns := sessionSkillWarnings(s, snap)
	if len(warns) > 0 {
		out["skillWarnings"] = warns
	}
	if affix := itemAffixWarnings(snap); len(affix) > 0 {
		out["itemWarnings"] = affix
	}
	if unknown := unknownItemBases(snap); len(unknown) > 0 {
		out["unknownItemBases"] = unknown
	}
	cwarns := calcWarnings(snap, calc)
	if len(cwarns) > 0 {
		out["calcWarnings"] = cwarns
	}
	if defenseLooksWeak(snap, calc) {
		out["weakDefense"] = true
	}
	if offenceLooksWeak(snap, calc) {
		out["weakOffense"] = true
	}
	if s != nil {
		s.mu.Lock()
		bp := s.blueprint
		s.mu.Unlock()
		if conflict := defensePlanConflict(bp, snap); conflict != "" {
			out["defenseMismatch"] = conflict
		}
		out["measuredLevels"] = s.measuredLevelList()
		out["routeMeasured"] = s.routeStagesMeasured()
	}
	out["hint"] = "核對雙重計算、未賺到的 config、以及輸出／防禦各自來自哪些部件。改完傷害裝備後必須再看生命／抗性／有效生命。90 級以上生命池不到 2800、純護甲胸護甲不到 1500、或 DPS 只有幾千，這套還沒完成。數字以 webpob_calc 為準。"
	return out
}

func configNames(snap Snapshot) []string {
	out := make([]string, 0, len(snap.Config))
	for _, in := range snap.Config {
		if strings.TrimSpace(in.Name) != "" {
			out = append(out, in.Name)
		}
	}
	return out
}

func splitMechanismDirs(v any) []string {
	dirs := asStrings(v)
	if len(dirs) >= 2 {
		return dirs
	}
	if len(dirs) != 1 {
		return dirs
	}
	parts := strings.FieldsFunc(dirs[0], func(r rune) bool {
		return r == '\n' || r == ';' || r == '；' || r == '、' || r == '|'
	})
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p), "-"))
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) >= 2 {
		return out
	}
	return dirs
}

func coverageMapFromArgs(args map[string]any) map[string]any {
	raw := firstPresent(args, "coverage", "answers")
	if m := asAnyMap(raw); len(m) > 0 {
		return m
	}
	if s := strings.TrimSpace(asString(raw)); strings.HasPrefix(s, "{") {
		var parsed map[string]any
		if json.Unmarshal([]byte(s), &parsed) == nil && len(parsed) > 0 {
			return parsed
		}
	}
	return map[string]any{}
}

func (s *MCPSession) noteMeasuredLevel(lv int) {
	if s == nil || lv <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, have := range s.measuredLevels {
		if have == lv {
			return
		}
	}
	s.measuredLevels = append(s.measuredLevels, lv)
}

func (s *MCPSession) measuredLevelList() []int {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int(nil), s.measuredLevels...)
}

func (s *MCPSession) routeStagesMeasured() bool {
	if s == nil || !s.needsLevelingRoute() || !s.wroteNewPage() {
		return true
	}
	if !s.hasLevelingRoute() {
		return false
	}
	s.mu.Lock()
	measured := append([]int(nil), s.measuredLevels...)
	route := s.route
	s.mu.Unlock()
	for _, st := range routeStages(route) {
		lv := asInt(st["level"])
		if lv <= 0 || lv >= 90 {
			continue
		}
		for _, m := range measured {
			if m == lv {
				return true
			}
		}
	}
	return false
}

func bodyItemBase(snap Snapshot) *ItemBase {
	return itemBaseOf(slotItem(snap, "Body Armour"))
}

func bodyIsPureArmour(snap Snapshot) bool {
	b := bodyItemBase(snap)
	if b == nil {
		return false
	}
	if hasBaseTag(b, "str_armour") && !hasBaseTag(b, "dex_armour") && !hasBaseTag(b, "int_armour") {
		return true
	}
	return b.Armour > 0 && b.Evasion == 0 && b.EnergyShield == 0
}

func defensePlanConflict(bp map[string]any, snap Snapshot) string {
	if bp == nil || !bodyIsPureArmour(snap) {
		return ""
	}
	cov := asAnyMap(firstPresent(bp, "coverage", "answers"))
	text := strings.ToLower(asString(cov["defense"]) + " " + asString(bp["explanation"]) + " " + asString(bp["defense"]))
	text = tradify(text)
	hybrid := strings.Contains(text, "hybrid") ||
		strings.Contains(text, "混合") ||
		strings.Contains(text, "armour and evasion") ||
		strings.Contains(text, "armor and evasion") ||
		strings.Contains(text, "護甲和閃避") ||
		strings.Contains(text, "護甲／閃避") ||
		strings.Contains(text, "護甲/閃避") ||
		(strings.Contains(text, "閃避") && (strings.Contains(text, "護甲") || strings.Contains(text, "armour") || strings.Contains(text, "armor")))
	if !hybrid {
		return ""
	}
	name := "純護甲胸甲"
	if b := bodyItemBase(snap); b != nil {
		if tw := strings.TrimSpace(b.ZhTw); tw != "" {
			name = tw
		} else if b.Name != "" {
			name = b.Name
		}
	}
	return "胸甲是純護甲底材（" + name + "／str_armour），防禦敘述寫護甲／閃避混合會對不上。請改胸甲或改藍圖 defense。"
}

func defenseLooksWeak(snap Snapshot, calc LiveCalc) bool {
	if !calc.Available || snap.Level < 90 {
		return false
	}
	pool := calc.Life + calc.EnergyShield
	if calc.EffectiveHP > pool {
		pool = calc.EffectiveHP
	}
	if pool > 0 && pool < 2800 {
		return true
	}
	if bodyIsPureArmour(snap) && calc.Armour > 0 && calc.Armour < 1500 {
		return true
	}
	return false
}

func offenceLooksWeak(snap Snapshot, calc LiveCalc) bool {
	if !calc.Available || snap.Level < 90 {
		return false
	}
	return calc.DPS > 0 && calc.DPS < 20000
}

func isSnapshotOneLiner(reply string) bool {
	s := strings.TrimSpace(reply)
	return strings.HasPrefix(s, "本機配裝視窗目前是") || strings.HasPrefix(s, "視窗已套用")
}

func playerReplyHasToolFacts(reply string, s *MCPSession) bool {
	if s == nil {
		return false
	}
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return false
	}
	s.mu.Lock()
	bp := s.blueprint
	route := s.route
	s.mu.Unlock()
	expl := tradify(strings.TrimSpace(asString(bp["explanation"])))
	if expl != "" && !strings.Contains(reply, expl) {
		return false
	}
	if s.needsLevelingRoute() {
		found := false
		for _, st := range routeStages(route) {
			plan := tradify(strings.TrimSpace(asString(firstPresent(st, "plan", "notes", "skill"))))
			if plan != "" && strings.Contains(reply, plan) {
				found = true
				break
			}
			if lv := asInt(st["level"]); lv > 0 && lv <= 20 && strings.Contains(reply, strconv.Itoa(lv)) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return expl != ""
}

func composePlayerBrief(s *MCPSession) string {
	if s == nil || !s.wroteNewPage() {
		return ""
	}
	s.mu.Lock()
	bp := s.blueprint
	route := s.route
	s.mu.Unlock()
	if !mechanismPlanComplete(bp) {
		return ""
	}
	snap := s.live()
	calc := sessionCalc(s)
	var b strings.Builder
	write := func(s string) {
		s = strings.TrimSpace(tradify(s))
		if s == "" {
			return
		}
		b.WriteString(s)
		if !strings.HasSuffix(s, "。") && !strings.HasSuffix(s, "：") {
			b.WriteString("。")
		}
	}
	write("機制：" + asString(bp["explanation"]))
	write("這套與樣本的差異：" + asString(bp["chosenVsSamples"]))
	write("尚未被用的互動：" + asString(bp["unusedInteraction"]))
	if rot := asString(bp["rotation"]); rot != "" {
		write("玩法：" + rot)
	}
	cov := asAnyMap(bp["coverage"])
	if v := asString(cov["damage_delivery"]); v != "" {
		write("傷害投送：" + v)
	}
	if v := asString(cov["clear"]); v != "" {
		write("清圖：" + v)
	}
	if v := asString(cov["boss"]); v != "" {
		write("Boss：" + v)
	}
	if v := asString(cov["defense"]); v != "" {
		write("防禦構想：" + v)
	}
	if v := asString(cov["sustain"]); v != "" {
		write("續航：" + v)
	}
	if v := asString(cov["spirit"]); v != "" {
		write("精魂：" + v)
	}
	if conflict := defensePlanConflict(bp, snap); conflict != "" {
		write(conflict)
	}

	mainID := mainSkillID(snap)
	skillTW := gemNameTW(Gem{SkillID: mainID})
	if skillTW != "" {
		write("主技能：" + skillTW)
	}
	if supports := uniqueTW(windowSupportNamesTW(snap, mainID, skillTW)); len(supports) > 0 {
		write("主技能輔助：" + strings.Join(supports, "、"))
	}
	var other []string
	for i, grp := range snap.Skills {
		if i == mainSkillGroupIndex(snap) {
			continue
		}
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				continue
			}
			if n := gemNameTW(g); n != "" {
				other = append(other, n)
			}
		}
	}
	other = uniqueTW(other)
	if len(other) > 0 {
		write("其他技能：" + strings.Join(other, "、"))
	}

	if calc.Available {
		write(fmt.Sprintf("計算：DPS %.0f，生命 %.0f，能量護盾 %.0f，有效生命 %.0f，護甲 %.0f，閃避 %.0f，格擋 %.0f，火抗 %.0f，冰抗 %.0f，電抗 %.0f，混沌抗 %.0f",
			calc.DPS, calc.Life, calc.EnergyShield, calc.EffectiveHP, calc.Armour, calc.Evasion, calc.Block,
			calc.FireRes, calc.ColdRes, calc.LightningRes, calc.ChaosRes))
	}
	if defenseLooksWeak(snap, calc) || offenceLooksWeak(snap, calc) {
		write("輸出或防禦還太弱，這套還沒完成，請繼續改裝備／天賦並 webpob_calc")
	}

	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		slot := normalizeEquipmentSlot(it.Slot)
		name := itemDisplayTW(it)
		if name == "" {
			name = itemIdentity(it)
		}
		mods := itemModLinesTW(it)
		line := slot + "：" + tradify(name)
		if mods != "" {
			line += "，詞綴 " + mods
		}
		write(line)
	}

	if s.needsLevelingRoute() && levelingRouteComplete(route) {
		write("1 到 99 升級路線（從終局往回）")
		for _, st := range routeStages(route) {
			lv := asInt(st["level"])
			plan := strings.TrimSpace(asString(firstPresent(st, "plan", "notes", "skill")))
			if lv <= 0 || plan == "" {
				continue
			}
			measured := ""
			for _, m := range s.measuredLevelList() {
				if m == lv {
					measured = "（已抽查計算）"
					break
				}
			}
			write(fmt.Sprintf("%d 級：%s%s", lv, tradify(plan), measured))
		}
		if !s.routeStagesMeasured() {
			write("過渡等級還沒用 webpob_edit_level 加 webpob_calc 抽查，路線尚未量完")
		}
	}

	if un := asStrings(bp["unverified"]); len(un) > 0 {
		write("尚未驗證：" + strings.Join(un, "、"))
	}
	out := strings.TrimSpace(b.String())
	s.mu.Lock()
	s.playerBrief = out
	s.mu.Unlock()
	return out
}

func itemModLinesTW(it Item) string {
	var mods []string
	for _, line := range it.Lines {
		line = strings.TrimSpace(line)
		if line == "" || line == "--------" || strings.HasPrefix(line, "Rarity:") ||
			strings.HasPrefix(line, "Quality:") || strings.HasPrefix(line, "Requirements:") ||
			strings.HasPrefix(line, "Item Level:") || strings.HasPrefix(line, "Level:") {
			continue
		}
		if strings.Contains(line, "%") || strings.Contains(line, "+") || strings.Contains(line, "increased") ||
			strings.Contains(line, "to ") || strings.Contains(line, "增加") || strings.Contains(line, "抗性") {
			mods = append(mods, tradify(line))
		}
		if len(mods) >= 6 {
			break
		}
	}
	return strings.Join(mods, "、")
}

func deliverPlayerReply(s *MCPSession, reply string) string {
	brief := composePlayerBrief(s)
	reply = strings.TrimSpace(reply)
	if brief == "" {
		return reply
	}
	if reply == "" || isSnapshotOneLiner(reply) || isNoJudgmentFallback(reply) || playerTextTooThin(reply) {
		return brief
	}
	if playerReplyHasToolFacts(reply, s) {
		return reply
	}
	return strings.TrimSpace(reply + "\n\n" + brief)
}
