package webpob

import (
	"strings"
)

const maxMCPToolRounds = 12
const maxMCPTotalTurns = 128
const extraNewBuildTreeRounds = 6
const extraHighLevelTreeRounds = 24

type mcpPlayResult struct {
	kind        ChangeKind
	part        pointedPart
	titles      []string
	calls       []string
	reply       string
	model       bool
	err         error
	finalSpeech bool
}

// Play is the no-AI fallback. It routes by keywords only. Callers must not
// present this as a model judgment or as multi-round exploration.
func (s *MCPSession) Play(message string, followUp bool) mcpPlayResult {
	s.mu.Lock()
	s.calls = nil
	s.titles = nil
	s.mu.Unlock()

	part := pointedPartOf(message)
	newBD := !followUp || wantsNewBuild(message)
	live := s.live()
	hasLive := !isPlaceholderStart(live) && live.ClassName != ""
	s.mu.Lock()
	goal := s.goal
	s.mu.Unlock()

	// Refresh the current page first. That is a reread, not a new BD.
	_, _ = s.Call(ToolRefreshBuild, nil)

	kind := ChangeLocal
	switch {
	case newBD:
		_, _ = s.Call(ToolNewBuild, argsFromGoal(goal))
		kind = ChangeNewAttempt
		s.completeNewBuild()
	case followUp && hasLive && part != partNone:
		s.editPointed(part, message)
		kind = ChangeLocal
	case followUp && hasLive && goal.ClassName != "" && goal.ClassName != live.ClassName:
		_, _ = s.Call(ToolNewBuild, argsFromGoal(goal))
		kind = ChangeNewAttempt
		s.completeNewBuild()
	case followUp && hasLive && goal.SkillID != "" && mainSkillID(live) != goal.SkillID:
		_, _ = s.Call(ToolEditSkill, map[string]any{"skill": goal.SkillID})
		part = partSkill
		kind = ChangeLocal
		s.readAndJudgeMain()
	default:
		if followUp && hasLive {
			s.editPointed(partTree, message)
			part = partTree
			kind = ChangeLocal
		} else {
			_, _ = s.Call(ToolNewBuild, argsFromGoal(goal))
			kind = ChangeNewAttempt
			s.completeNewBuild()
		}
	}
	_, _ = s.Call(ToolCalc, nil)
	return mcpPlayResult{
		kind:   kind,
		part:   part,
		titles: s.Titles(),
		calls:  s.Calls(),
	}
}

func (s *MCPSession) completeNewBuild() {
	if len(s.Calls()) >= maxMCPToolRounds {
		return
	}
	live := s.live()
	mainID := mainSkillID(live)
	if mainID != "" {
		_, _ = s.Call(ToolReadDesc, map[string]any{"query": mainID, "kind": "skill"})
	}
	supportID := ""
	for _, grp := range live.Skills {
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				supportID = g.SkillID
				break
			}
		}
		if supportID != "" {
			break
		}
	}
	if supportID != "" {
		_, _ = s.Call(ToolReadDesc, map[string]any{"query": supportID, "kind": "support"})
		if mainID != "" {
			out, _ := s.Call(ToolJudgePair, map[string]any{"left": supportID, "right": mainID})
			if title, _ := out["titleTw"].(string); strings.HasPrefix(title, "互動：") {
				s.noteTitle(title)
			}
		}
	}
	s.mu.Lock()
	goal := s.goal
	s.mu.Unlock()
	if len(goal.ExtraTree) > 0 && missingAnyNode(s.live(), goal.ExtraTree) {
		_, _ = s.Call(ToolEditPassives, map[string]any{"add": goal.ExtraTree})
	}
	if goal.Weapon.Slot != "" && !hasGoalWeapon(s.live(), goal) {
		_, _ = s.Call(ToolEditEquipment, map[string]any{
			"slot":  goal.Weapon.Slot,
			"lines": goal.Weapon.Lines,
		})
	}
}

func playPassiveArgs(s *MCPSession) map[string]any {
	s.mu.Lock()
	extra := append([]int(nil), s.goal.ExtraTree...)
	tree := append([]int(nil), s.goal.Tree...)
	s.mu.Unlock()
	if len(extra) > 0 {
		return map[string]any{"add": extra}
	}
	if len(tree) > 0 {
		return map[string]any{"nodes": tree}
	}
	return map[string]any{}
}

func (s *MCPSession) editPointed(part pointedPart, message string) {
	live := s.live()
	mainID := mainSkillID(live)
	switch part {
	case partTree:
		if mainID != "" {
			_, _ = s.Call(ToolReadDesc, map[string]any{"query": mainID, "kind": "skill"})
		}
		_, _ = s.Call(ToolEditPassives, playPassiveArgs(s))
	case partSkill:
		s.mu.Lock()
		skill := s.goal.SkillID
		s.mu.Unlock()
		_, _ = s.Call(ToolEditSkill, map[string]any{"skill": skill})
		s.readAndJudgeMain()
	case partSupport:
		s.mu.Lock()
		sup := s.goal.SupportID
		s.mu.Unlock()
		_, _ = s.Call(ToolEditSupport, map[string]any{"support": sup, "skill": mainID})
		s.readAndJudgeMain()
	case partItem:
		s.mu.Lock()
		w := s.goal.Weapon
		s.mu.Unlock()
		_, _ = s.Call(ToolEditEquipment, map[string]any{"slot": w.Slot, "lines": w.Lines})
	default:
		_, _ = s.Call(ToolEditPassives, playPassiveArgs(s))
	}
}

func (s *MCPSession) readAndJudgeMain() {
	live := s.live()
	mainID := mainSkillID(live)
	if mainID == "" {
		return
	}
	_, _ = s.Call(ToolReadDesc, map[string]any{"query": mainID, "kind": "skill"})
	for _, grp := range live.Skills {
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				_, _ = s.Call(ToolJudgePair, map[string]any{"left": g.SkillID, "right": mainID})
				return
			}
		}
	}
}
