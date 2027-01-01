package webpob

import (
	"encoding/json"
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
	return want
}

func (s *MCPSession) wroteNewPage() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wrotePage
}

func (s *MCPSession) windowHoldsDraft() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hasAppliedWindow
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
		"hint":          "機制藍圖已記錄。現在才開始組技能／天賦／裝備。一次改一件，接著 webpob_calc 同時看輸出與防禦。不要從天梯共識當起點，也不要整組複製樣本。對玩家說明時根據本機視窗實際裝備的技能／輔助／昇華寫，不要把藍圖裡沒裝備的技能講成已裝備。",
		"importable":    false,
		"needBlueprint": false,
		"receivedKeys":  rec["keys"],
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
	campaignNote := s.campaignBeforeEndgameNote()
	s.mu.Lock()
	prevMeasured := append([]int(nil), s.measuredLevels...)
	prevDPS := s.measuredStageDPS
	s.route = route
	s.measuredLevels = nil
	s.measuredStageDPS = nil
	for _, lv := range prevMeasured {
		if lv < 90 {
			continue
		}
		s.measuredLevels = append(s.measuredLevels, lv)
		if prevDPS != nil {
			if dps, ok := prevDPS[lv]; ok {
				if s.measuredStageDPS == nil {
					s.measuredStageDPS = map[int]float64{}
				}
				s.measuredStageDPS[lv] = dps
			}
		}
	}
	s.mu.Unlock()
	var cleared []int
	for _, lv := range prevMeasured {
		if lv < 90 {
			cleared = append(cleared, lv)
		}
	}
	levels := make([]string, 0)
	for _, st := range routeStages(route) {
		if lv := asInt(st["level"]); lv > 0 {
			levels = append(levels, strconv.Itoa(lv))
		}
	}
	hint := "1–99 路線已記錄（階段 " + strings.Join(levels, "／") + "）。"
	if len(cleared) > 0 {
		clearedTxt := make([]string, 0, len(cleared))
		for _, lv := range cleared {
			clearedTxt = append(clearedTxt, strconv.Itoa(lv))
		}
		hint += " 已從 measuredLevels 清掉未滿 90 的等級：" + strings.Join(clearedTxt, "／") + "。"
	}
	if campaignNote != "" {
		hint += " " + campaignNote
	}
	if extra := s.missingRouteMilestoneNote(); extra != "" {
		hint += " " + extra
	}
	out := map[string]any{
		"ok":           true,
		"operation":    OpInspect,
		"tool":         ToolSetRoute,
		"route":        route,
		"receivedKeys": rec["keys"],
		"hint":         hint,
	}
	if missing := s.missingRouteMilestones(); len(missing) > 0 {
		out["missingRouteMilestones"] = missing
	}
	if len(cleared) > 0 {
		out["clearedMeasuredLevels"] = cleared
	}
	return out
}

func (s *MCPSession) toolAuditBuild() map[string]any {
	snap := s.live()
	calc := sessionCalc(s)
	out := map[string]any{
		"ok":         true,
		"operation":  OpInspect,
		"tool":       ToolAuditBuild,
		"emptySlots": emptyCoreSlots(snap),
		"calc":       liveWindowCalcJSON(snap, calc),
		"resGaps":    windowResGaps(snap, calc),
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
	if affix := itemAffixWarningsWithCalc(snap, calc); len(affix) > 0 {
		out["itemWarnings"] = affix
	}
	if unknown := unknownItemBases(snap); len(unknown) > 0 {
		out["unknownItemBases"] = unknown
	}
	cwarns := calcWarnings(snap, calc)
	if len(cwarns) > 0 {
		out["calcWarnings"] = cwarns
	}
	if s != nil {
		out["measuredLevels"] = s.measuredLevelList()
		out["routeMeasured"] = s.routeStagesMeasured()
		out["calcStale"] = s.calcNeedsRefresh()
	}
	attachBossBenchmark(out, snap, calc)
	out["hint"] = "webpob_audit_build 只檢查、不改配裝。看 compliant、complianceProblems、cannotUseSkills、cannotWearItems、stageFitsLevel、未滿足屬性與 calc 的 DPS／防禦。不合規就先自己修，再離開這階段或對玩家說做完。不會自動呼叫，也不會擋住 webpob_edit_level。"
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
	dps := 0.0
	if s != nil && s.hub != nil {
		c := s.hub.liveCalc()
		if c.Available {
			dps = c.DPS
		}
	}
	s.noteMeasuredStage(lv, dps)
}

func (s *MCPSession) noteAppliedCompliance(lv int, compliant bool) {
	if s == nil || lv <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make([]int, 0, len(s.appliedNoncompliantLevels)+1)
	for _, have := range s.appliedNoncompliantLevels {
		if have != lv {
			next = append(next, have)
		}
	}
	if !compliant {
		next = append(next, lv)
	}
	s.appliedNoncompliantLevels = next
}

func (s *MCPSession) appliedNoncompliantList() []int {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int(nil), s.appliedNoncompliantLevels...)
}

func (s *MCPSession) noteMeasuredStage(lv int, dps float64) {
	if s == nil || lv <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, have := range s.measuredLevels {
		if have == lv {
			found = true
			break
		}
	}
	if !found {
		s.measuredLevels = append(s.measuredLevels, lv)
	}
	if dps <= 0 {
		return
	}
	if s.measuredStageDPS == nil {
		s.measuredStageDPS = map[int]float64{}
	}
	s.measuredStageDPS[lv] = dps
}

type stageDPSCmp struct {
	CurrentLevel int
	CurrentDPS   float64
	PeakLevel    int
	PeakDPS      float64
	Weaker       bool
}

func (s *MCPSession) stageDPSComparison() stageDPSCmp {
	if s == nil {
		return stageDPSCmp{}
	}
	live := s.live()
	currentLevel := live.Level
	currentDPS := 0.0
	stale := s.calcNeedsRefresh()
	if s.hub != nil && !stale {
		if c := s.hub.liveCalc(); c.Available {
			currentDPS = c.DPS
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if currentLevel >= 90 && (stale || currentDPS == 0) && s.hasAppliedWindow && s.appliedSnap.Level >= 90 && s.appliedCalc.Available {
		currentLevel = s.appliedSnap.Level
		currentDPS = s.appliedCalc.DPS
	}
	peakLevel, peakDPS := 0, 0.0
	for lv, dps := range s.measuredStageDPS {
		if lv >= currentLevel || dps <= peakDPS {
			continue
		}
		peakDPS = dps
		peakLevel = lv
	}
	return stageDPSCmp{
		CurrentLevel: currentLevel,
		CurrentDPS:   currentDPS,
		PeakLevel:    peakLevel,
		PeakDPS:      peakDPS,
		Weaker:       currentLevel >= 90 && currentDPS > 0 && peakLevel > 0 && peakDPS > currentDPS,
	}
}

func (s *MCPSession) endgameWeakerThanMeasuredStage() bool {
	return s.stageDPSComparison().Weaker
}

type stageEHPCmp struct {
	CurrentLevel int
	CurrentEHP   float64
	PeakLevel    int
	PeakEHP      float64
	Weaker       bool
}

func (s *MCPSession) stageEHPComparison() stageEHPCmp {
	if s == nil {
		return stageEHPCmp{}
	}
	live := s.live()
	currentLevel := live.Level
	currentEHP := 0.0
	stale := s.calcNeedsRefresh()
	if s.hub != nil && !stale {
		if c := s.hub.liveCalc(); c.Available {
			currentEHP = c.EffectiveHP
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if currentLevel >= 90 && (stale || currentEHP == 0) && s.hasAppliedWindow && s.appliedSnap.Level >= 90 && s.appliedCalc.Available {
		currentLevel = s.appliedSnap.Level
		currentEHP = s.appliedCalc.EffectiveHP
	}
	peakLevel, peakEHP := 0, 0.0
	for lv, calc := range s.stageCalcs {
		if lv >= currentLevel || !calc.Available || calc.EffectiveHP <= peakEHP {
			continue
		}
		peakEHP = calc.EffectiveHP
		peakLevel = lv
	}
	return stageEHPCmp{
		CurrentLevel: currentLevel,
		CurrentEHP:   currentEHP,
		PeakLevel:    peakLevel,
		PeakEHP:      peakEHP,
		Weaker:       currentLevel >= 90 && currentEHP > 0 && peakLevel > 0 && peakEHP > currentEHP,
	}
}

func (s *MCPSession) endgameEHPWeakerThanMeasuredStage() bool {
	return s.stageEHPComparison().Weaker
}

func (s *MCPSession) measuredStageDPSList() []map[string]any {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.measuredLevels) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(s.measuredLevels))
	for _, lv := range s.measuredLevels {
		row := map[string]any{"level": lv}
		if s.measuredStageDPS != nil {
			if dps, ok := s.measuredStageDPS[lv]; ok {
				row["dps"] = dps
			}
		}
		out = append(out, row)
	}
	return out
}

func (s *MCPSession) attachStageDPSFacts(out map[string]any) {
	if s == nil || out == nil {
		return
	}
	if rows := s.measuredStageDPSList(); len(rows) > 0 {
		out["stageDPS"] = rows
	}
	cmp := s.stageDPSComparison()
	if cmp.PeakLevel > 0 {
		out["peakCampaignLevel"] = cmp.PeakLevel
		out["peakCampaignDPS"] = cmp.PeakDPS
	}
	if cmp.Weaker {
		out["endgameWeakerThanStage"] = true
	}
	ehp := s.stageEHPComparison()
	if ehp.PeakLevel > 0 {
		out["peakCampaignEHP"] = ehp.PeakEHP
		out["peakCampaignEHPLevel"] = ehp.PeakLevel
	}
	if ehp.Weaker {
		out["endgameEHPWeakerThanStage"] = true
		out["higherEHPStage"] = ehp.PeakLevel
		out["higherEHP"] = ehp.PeakEHP
	}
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
	needed := 0
	matched := 0
	for _, st := range routeStages(route) {
		lv := asInt(st["level"])
		if lv <= 0 {
			continue
		}
		needed++
		for _, m := range measured {
			if m == lv {
				matched++
				break
			}
		}
	}
	return needed > 0 && matched == needed
}

func (s *MCPSession) markBuildDirty() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.calcStale = true
	s.mu.Unlock()
}

func (s *MCPSession) markCalcFresh() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.calcStale = false
	s.mu.Unlock()
}

func (s *MCPSession) calcNeedsRefresh() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wrotePage && s.calcStale
}

func (s *MCPSession) saveStageSnap(lv int, snap Snapshot) {
	if s == nil || lv <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stageSnaps == nil {
		s.stageSnaps = map[int]Snapshot{}
	}
	if prev, ok := s.stageSnaps[lv]; ok && looksLikeSequentialDummyNodes(snap.Nodes) && !looksLikeSequentialDummyNodes(prev.Nodes) {
		return
	}
	s.stageSnaps[lv] = cloneSnap(snap)
}

func (s *MCPSession) saveStageCalc(lv int, calc LiveCalc) {
	if s == nil || lv <= 0 || !calcLooksLive(calc) {
		return
	}
	if lv >= 90 {
		s.considerBestEndgameCalc(calc, s.live())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stageCalcs == nil {
		s.stageCalcs = map[int]LiveCalc{}
	}
	s.stageCalcs[lv] = calc
}

func (s *MCPSession) loadStageCalc(lv int) (LiveCalc, bool) {
	if s == nil || lv <= 0 {
		return LiveCalc{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	calc, ok := s.stageCalcs[lv]
	if !ok || !calcLooksLive(calc) {
		return LiveCalc{}, false
	}
	return calc, true
}

func (s *MCPSession) loadStageSnap(lv int) (Snapshot, bool) {
	if s == nil || lv <= 0 {
		return Snapshot{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, ok := s.stageSnaps[lv]
	if !ok {
		return Snapshot{}, false
	}
	return cloneSnap(snap), true
}

func (s *MCPSession) noteAppliedWindow(snap Snapshot, calc LiveCalc) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appliedSnap = cloneSnap(snap)
	s.appliedCalc = calc
	s.hasAppliedWindow = true
}

func (s *MCPSession) clearAppliedWindow() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hasAppliedWindow = false
	s.appliedSnap = Snapshot{}
	s.appliedCalc = LiveCalc{}
}

func (s *MCPSession) attachUnappliedDraftHint(out map[string]any) {
	if s == nil || out == nil || !s.wroteNewPage() {
		return
	}
	s.mu.Lock()
	applied := s.hasAppliedWindow
	s.mu.Unlock()
	if applied {
		return
	}
	extra := "這份草稿還沒 webpob_apply，本機視窗仍是套用前那一頁。請套用後 webpob_calc，不要只在草稿裡反覆 edit_support。"
	prev := strings.TrimSpace(asString(out["hint"]))
	if prev == "" {
		out["hint"] = extra
		return
	}
	if !strings.Contains(prev, "webpob_apply") {
		out["hint"] = prev + " " + extra
	}
}

func (s *MCPSession) liveDiffersFromLastApplied() bool {
	if s == nil {
		return false
	}
	live := s.live()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasAppliedWindow || s.appliedSnap.Level != live.Level {
		return false
	}
	return RenderXML(live) != RenderXML(s.appliedSnap)
}

func (s *MCPSession) lastCalculatedStageSnap(lv int) (Snapshot, LiveCalc, bool) {
	if s == nil || lv <= 0 {
		return Snapshot{}, LiveCalc{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hasAppliedWindow && s.appliedSnap.Level == lv {
		calc := s.appliedCalc
		if !calcLooksLive(calc) {
			if c, ok := s.stageCalcs[lv]; ok {
				calc = c
			}
		}
		return cloneSnap(s.appliedSnap), calc, true
	}
	if saved, ok := s.stageSnaps[lv]; ok {
		calc := LiveCalc{}
		if c, okCalc := s.stageCalcs[lv]; okCalc {
			calc = c
		}
		return cloneSnap(saved), calc, true
	}
	return Snapshot{}, LiveCalc{}, false
}

func (s *MCPSession) appliedWindowJSON() map[string]any {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if !s.hasAppliedWindow {
		s.mu.Unlock()
		return nil
	}
	snap := cloneSnap(s.appliedSnap)
	calc := s.appliedCalc
	stale := s.wrotePage && s.calcStale
	s.mu.Unlock()
	liveLv := s.live().Level
	if liveLv > 0 && liveLv != snap.Level {
		return map[string]any{
			"appliedLevel":                 snap.Level,
			"liveLevel":                    liveLv,
			"appliedWindowNotCurrentLevel": true,
			"quoteTheseNumbers":            false,
			"stale":                        true,
		}
	}
	items := make([]string, 0, len(snap.Items))
	for _, it := range snap.Items {
		items = append(items, itemWindowLabel(it))
	}
	out := map[string]any{
		"level":             snap.Level,
		"appliedLevel":      snap.Level,
		"liveLevel":         liveLv,
		"class":             snap.ClassName,
		"ascendancy":        snap.Ascendancy,
		"allocatedPassives": displayedPassiveCount(snap),
		"passiveBudget":     displayedPassiveBudget(snap.Level),
		"unspentPassives":   unspentPassiveCount(snap),
		"unspentAscendancy": unspentAscendancyCount(snap),
		"ascendancyUsed":    displayedAscendancyCount(snap),
		"ascendancyBudget":  maxAscendancyForLevel(snap.Level),
		"items":             items,
		"emptySlots":        emptyCoreSlots(snap),
		"dps":               calc.DPS,
		"speed":             calc.Speed,
		"life":              calc.Life,
		"energyShield":      calc.EnergyShield,
		"effectiveHP":       calc.EffectiveHP,
		"fireRes":           calc.FireRes,
		"coldRes":           calc.ColdRes,
		"lightningRes":      calc.LightningRes,
		"chaosRes":          calc.ChaosRes,
		"armour":            calc.Armour,
		"evasion":           calc.Evasion,
		"block":             calc.Block,
		"hitChance":         calc.HitChance,
		"spirit":            calc.Spirit,
		"spiritReserved":    spiritReservedAmount(calc),
		"spiritUnreserved":  calc.UnreservedSpirit,
		"spiritRemaining":   calc.UnreservedSpirit,
		"quoteTheseNumbers": calc.Available && !stale,
	}
	if stale {
		out["stale"] = true
	}
	s.attachStageDPSFacts(out)
	out["resGaps"] = windowResGaps(snap, calc)
	if layers := endgameDefenseLayers(calc); len(layers) > 0 {
		out["defenseLayers"] = layers
	}
	if endgameOutputLow(snap, calc) {
		out["endgameOutputLow"] = true
	}
	if endgameDefenseThin(snap, calc) {
		out["endgameDefenseThin"] = true
	}
	if unusedSpirit(snap, calc) {
		out["unusedSpirit"] = true
	}
	if hitChanceLow(calc) {
		out["hitChanceLow"] = true
	}
	if _, tw := resolveClassName(snap.ClassName); tw != "" {
		out["classTw"] = tw
	}
	if _, tw := resolveAscendancy(snap.Ascendancy); tw != "" {
		out["ascendancyTw"] = tw
	}
	if left := campaignGearLeft(snap); len(left) > 0 {
		out["campaignGear"] = left
	}
	return out
}

func isSnapshotOneLiner(reply string) bool {
	s := strings.TrimSpace(reply)
	return strings.HasPrefix(s, "本機配裝視窗目前是") || strings.HasPrefix(s, "視窗已套用")
}
