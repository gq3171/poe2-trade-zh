package webpob

import (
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
	explanation := strings.TrimSpace(firstArg(args, "explanation", "mechanism", "notes"))
	unused := strings.TrimSpace(firstArg(args, "unusedInteraction", "unused"))
	differs := strings.TrimSpace(firstArg(args, "chosenVsSamples", "differsFromSamples"))
	dirs := asStrings(firstPresent(args, "comparedDirections", "directions"))
	cov := asAnyMap(firstPresent(args, "coverage", "answers"))
	if explanation == "" || unused == "" || differs == "" || len(dirs) < 2 {
		return toolFail("webpob_set_blueprint requires explanation, unusedInteraction, chosenVsSamples, and comparedDirections (at least two mechanism directions). Write a falsifiable plan before assembling gear, skills, or passives. Do not copy a studied sample package.")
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
		return toolFail("webpob_set_blueprint coverage is missing " + strings.Join(missing, ", ") + ". Answer damage_delivery, clear, boss, defense, sustain, and spirit before assembling.")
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
		"ok":          true,
		"operation":   OpInspect,
		"tool":        ToolSetBlueprint,
		"blueprint":   bp,
		"accepted":    true,
		"hint":        "機制藍圖已記錄。現在才開始組技能／天賦／裝備。一次改一件，接著 webpob_calc 同時看輸出與防禦。不要從天梯共識當起點，也不要整組複製樣本。",
		"importable":  false,
		"needBlueprint": false,
	}
	return out
}

func (s *MCPSession) toolSetRoute(args map[string]any) map[string]any {
	if args == nil {
		args = map[string]any{}
	}
	route := map[string]any{
		"stages": studyRows(firstPresent(args, "stages", "route")),
		"notes":  strings.TrimSpace(firstArg(args, "notes", "summary")),
	}
	if !levelingRouteComplete(route) {
		return toolFail("webpob_set_route requires stages from the campaign start through endgame: at least two entries, one at level ≤20 and one at level ≥90, each with level plus plan/skill. Build the 1–99 route from the endgame backward, then check a mid stage with webpob_edit_level and webpob_calc.")
	}
	s.mu.Lock()
	s.route = route
	s.mu.Unlock()
	return map[string]any{
		"ok":        true,
		"operation": OpInspect,
		"tool":      ToolSetRoute,
		"route":     route,
		"hint":      "1–99 路線已記錄。請用 webpob_edit_level 抽查一個過渡等級並 webpob_calc，再把等級改回終局。玩家回覆必須用官方繁中講這條路線。",
	}
}

func (s *MCPSession) toolAuditBuild() map[string]any {
	snap := s.live()
	calc := sessionCalc(s)
	out := map[string]any{
		"ok":          true,
		"operation":   OpInspect,
		"tool":        ToolAuditBuild,
		"emptySlots":  emptyCoreSlots(snap),
		"calc":        liveCalcJSON(calc),
		"resGaps":     resGaps(calc),
		"config":      configNames(snap),
		"unverified":  []string{},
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
	out["hint"] = "核對雙重計算、未賺到的 config、以及輸出／防禦各自來自哪些部件。改完傷害裝備後必須再看生命／抗性／有效生命。數字以 webpob_calc 為準。"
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
