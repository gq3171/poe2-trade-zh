package webpob

import (
	"context"
	"regexp"
	"strings"
	"unicode"

	"poe2-price-checker/internal/ai"
)

var (
	reDSMLToken         = regexp.MustCompile(`<｜[^｜\n]*｜[^>\n]*>`)
	reToolCallXML       = regexp.MustCompile(`(?is)</?tool_calls?>`)
	reToolCallBlock     = regexp.MustCompile(`(?is)<tool_calls?>.*?</tool_calls?>`)
	reFunctionCallBlock = regexp.MustCompile(`(?is)<function_calls?>.*?</function_calls?>`)
	reInvokeXML         = regexp.MustCompile(`(?is)<invoke\b[^>]*>.*?</invoke>`)
	reInvokeTag         = regexp.MustCompile(`(?is)</?invoke\b[^>]*>`)
	reWebPoBInvokeLine  = regexp.MustCompile(`(?i)^\s*(?:DSML\b.*)?webpob_[a-z0-9_]+(\s|$|\{|<)`)
	reWebPoBBare        = regexp.MustCompile(`(?i)\bwebpob_[a-z0-9_]+\b`)
	reMultiSpace        = regexp.MustCompile(`[ \t]{2,}`)
	reMultiBlank        = regexp.MustCompile(`\n{3,}`)
	reInternalFlagEq    = regexp.MustCompile(`hasLevelingRoute\s*=\s*(true|false)`)
	reInternalFlagName  = regexp.MustCompile(`\b(endgameOutputLow|endgameDefenseThin|endgameWeakerThanStage|endgameEHPWeakerThanStage|unusedSpirit|hitChanceLow|hasLevelingRoute|calcStale|quoteTheseNumbers|resGaps|stageDPS|appliedWindow|treeFitsLevel|stageFitsLevel|campaignGear|slotsUnchangedFromStage|gearUnchangedFromStage|parkedOffEndgame|liveBuildIncomplete|emptySlots|unsetAttributeChoiceNodes|allocatedAttributeChoiceNodes|defenseLayers|openAffixSlots|openSupportSlots|mainSupportCount|mainSupportLimit|higherDPSStage|higherEHPStage|leftoverSpirit|staleBuildNotes|overcappedResistBudget|emptyJewelSockets|heraldOfThunderNoShock|heraldOfBloodNoBleed|heraldOfPlagueNoPoison|fewMainSupports|nearestJewelSockets|allocatedAscendancyNotables|equippedSpiritSkillEffects|equippedSupportEffects|spiritSummary|spiritReserved|spiritUnreserved|spiritRemaining|openJewelAffixes|uniquesUnexplored|flasksMissing|endgameApsLow|weaponMissingLocalPhys|restoredStage|restoredCalcFresh|timedFuseNoDetonator|wastedSpellAffixOnAttack|endgameDpsHeadroom|unknownAscendancy|repeatedDescQuery|validAscendancies|mergedMainTree|endgameRegressed|endgameDPSDropped|endgameDefenseDropped|resistHeadroom|stageUnspentPassives|supportIntLimit|supportStrLimit|supportDexLimit|stageGaps|gearTiers|lowAffixTier|itemLevelCap|bestLegalTier|writtenGearTier|currentGearTier|missingSkillCondition|wastedGearAffix|missingLevel1Route|missingRouteMilestones|ascendancyFrontier|skippedDueToBudget|skippedDueToAscendancyBudget|prunedDisconnected|disconnectedPassives|damageTypeConflict|redundantSupport|skillLevelGearHeadroom|endgameOffenseWeak|bossOneShotRisk|alternateSkillPartAvailable|testedEndgameSkills|mainSkillParts|mainSkillPart|skillPartsNote|invalidSkillPart|missingSkillPartEnabler|ailmentSupportConflict|lowLevelProgression)\s*(=\s*(true|false))?\b`)
	reCamelIdent        = regexp.MustCompile(`\b[a-z]+(?:[A-Z][a-zA-Z0-9]*)+\b`)
)

func containsToolMarkup(s string) bool {
	if strings.TrimSpace(s) == "" {
		return false
	}
	if strings.Contains(s, "DSML") || strings.Contains(s, "<｜") || strings.Contains(s, "｜DSML") {
		return true
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "<tool_call") || strings.Contains(low, "</tool_call>") {
		return true
	}
	if strings.Contains(low, "<function_call") {
		return true
	}
	if strings.Contains(low, "<invoke") || strings.Contains(low, "</invoke>") {
		return true
	}
	if reWebPoBInvokeLine.MatchString(strings.TrimSpace(s)) {
		return true
	}
	for _, line := range strings.Split(s, "\n") {
		if isToolMarkupLine(strings.TrimSpace(line)) {
			return true
		}
	}
	return false
}

func isToolMarkupLine(s string) bool {
	if s == "" {
		return false
	}
	if strings.Contains(s, "DSML") || strings.Contains(s, "<｜") {
		return true
	}
	low := strings.ToLower(s)
	if strings.HasPrefix(low, "<tool_call") || strings.HasPrefix(low, "</tool_call") {
		return true
	}
	if strings.HasPrefix(low, "<function_call") {
		return true
	}
	if strings.HasPrefix(low, "<invoke") || strings.HasPrefix(low, "</invoke") || strings.Contains(low, "<invoke") || strings.Contains(low, "</invoke") {
		return true
	}
	return reWebPoBInvokeLine.MatchString(s)
}

func stripToolMarkup(s string) string {
	if s == "" {
		return ""
	}
	s = reToolCallBlock.ReplaceAllString(s, "\n")
	s = reFunctionCallBlock.ReplaceAllString(s, "\n")
	s = reInvokeXML.ReplaceAllString(s, "\n")
	s = reInvokeTag.ReplaceAllString(s, "\n")
	s = reDSMLToken.ReplaceAllString(s, "\n")
	s = reToolCallXML.ReplaceAllString(s, "\n")
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		trim := strings.TrimSpace(line)
		if isToolMarkupLine(trim) {
			continue
		}
		if reWebPoBBare.MatchString(trim) && (strings.Contains(trim, "DSML") || strings.Contains(trim, "{") || strings.HasPrefix(strings.ToLower(trim), "webpob_")) {
			continue
		}
		lines = append(lines, line)
	}
	s = strings.Join(lines, "\n")
	s = strings.TrimSpace(s)
	s = reMultiSpace.ReplaceAllString(s, " ")
	s = reMultiBlank.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func playerTextTooThin(s string) bool {
	n := 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || unicode.IsLetter(r) {
			n++
			if n >= 12 {
				return false
			}
		}
	}
	return true
}

const leakedColloquialPromptPhrase = "講的時候不要混"

func stripInternalFlags(s string) string {
	if s == "" {
		return s
	}
	out := reInternalFlagEq.ReplaceAllString(s, "")
	out = reInternalFlagName.ReplaceAllString(out, "")
	out = strings.ReplaceAll(out, "hasLevelingRoute", "")
	out = strings.ReplaceAll(out, leakedColloquialPromptPhrase, "")
	out = strings.ReplaceAll(out, "eHP", "有效生命")
	out = strings.ReplaceAll(out, "EHP", "有效生命")
	out = reMultiSpace.ReplaceAllString(out, " ")
	out = strings.TrimSpace(out)
	out = strings.TrimLeft(out, "。．，,;；")
	return tidyStrippedPunct(out)
}

func tidyStrippedPunct(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	repl := [][2]string{
		{"（，", "（"},
		{"（、", "（"},
		{"（ ", "（"},
		{"，）", "）"},
		{"、）", "）"},
		{" ）", "）"},
		{"（）", ""},
		{"（ ）", ""},
		{"()", ""},
		{"( )", ""},
		{"，，", "，"},
		{"、、", "、"},
	}
	for changed := true; changed; {
		changed = false
		for _, pair := range repl {
			if strings.Contains(s, pair[0]) {
				s = strings.ReplaceAll(s, pair[0], pair[1])
				changed = true
			}
		}
	}
	s = reMultiSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func stripInternalNoteFlags(s string) string {
	out := stripInternalFlags(s)
	out = reCamelIdent.ReplaceAllString(out, "")
	out = reMultiSpace.ReplaceAllString(out, " ")
	out = strings.ReplaceAll(out, "  ", " ")
	out = strings.TrimSpace(out)
	out = strings.TrimLeft(out, "。．，,;；:= ")
	return strings.TrimSpace(out)
}

func cleanSpeak(raw string) (string, bool) {
	marked := containsToolMarkup(raw)
	out := strings.TrimSpace(stripToolMarkup(raw))
	out = stripThinkContent(out)
	out = stripEnglishReasoningPreamble(out)
	out = stripInternalFlags(out)
	if marked && playerTextTooThin(out) {
		out = ""
	}
	return out, marked
}

func stripEnglishReasoningPreamble(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	runes := []rune(s)
	firstCJK := -1
	for i, r := range runes {
		if unicode.Is(unicode.Han, r) {
			firstCJK = i
			break
		}
	}
	if firstCJK <= 0 {
		return s
	}
	pre := strings.TrimSpace(string(runes[:firstCJK]))
	if pre == "" {
		return strings.TrimSpace(string(runes[firstCJK:]))
	}
	latin, letters := 0, 0
	for _, r := range pre {
		if unicode.IsLetter(r) {
			letters++
			if r < 0x80 {
				latin++
			}
		}
	}
	if letters >= 8 && latin*5 >= letters*4 {
		return strings.TrimSpace(string(runes[firstCJK:]))
	}
	return s
}

func (s *MCPSession) finalCleanSummary(ctx context.Context, model ai.ChatModel, settings ai.Settings, msgs []ai.TurnMessage) string {
	if model == nil {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	nudge := "這一輪工具已關閉。不要再呼叫工具，也不要輸出 <invoke>、<tool_call>、<function_call>、DSML 或 webpob_ 標記。只用官方繁中對玩家說明這套配裝：職業與昇華、主技能與輔助、關鍵裝備底材、已配置天賦與昇華，以及目前視窗最終數字裡的真實 DPS、生命、能量護盾、護甲、閃避、格擋、有效生命、抗性、屬性、天賦與已抽查戰役階段。數字必須用下面這份白話快照，不可引用對話裡更早一次 apply 的防禦或抗性，也不要唸內部英文欄位名。\n"
	if s != nil {
		if note := s.closingWindowSpeakNote(); note != "" {
			nudge += note + "\n"
		}
	}
	turn, err := model.ChatTurn(ctx, settings, append(append([]ai.TurnMessage{}, msgs...), ai.TurnMessage{Role: "user", Content: nudge}), nil)
	if err != nil {
		return ""
	}
	out, _ := cleanSpeak(turn.Content)
	if out == "" || isCannedWindowHeld(out) || containsToolMarkup(out) {
		return ""
	}
	if isDegenerateLengthReply(out, turn.FinishReason) {
		return ""
	}
	return out
}
