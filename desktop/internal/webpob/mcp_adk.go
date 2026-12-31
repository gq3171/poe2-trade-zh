package webpob

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"poe2-price-checker/internal/ai"
)

var einoMaxIterations = maxMCPTotalTurns

// afterCapMaxIterations is a short follow-up budget when the main ReAct loop
// hits MaxIterations with the live build still unfinished. It is not a raise
// of einoMaxIterations.
var afterCapMaxIterations = 12

// leftoverUnfinishedAgents is how many extra Generate calls may follow
// unfinished speech-without-tools in the same ReAct turn. Tool calls from a
// retry keep leftover MaxIterations in this graph. It is not a raise of
// einoMaxIterations or afterCap. Continuation inserts a structural user
// separator so the HTTP request never has two consecutive assistant
// messages; that separator is not a canned continue nudge.
const leftoverUnfinishedAgents = 2

const leftoverMarkupSpeechNote = "上一則助手訊息只有 <invoke> / <tool_call> 標記，沒有真正的 function call。若還要改配裝請用 function call；若這輪要對玩家說明，請寫官方繁中，不要再輸出 <invoke>、<tool_call> 或 webpob_ 標記。"

const closingNoToolsSpeak = "這一輪工具已關閉，不能再呼叫任何工具。禁止輸出 <invoke>、<tool_call>、<function_call> 或 webpob_ 標記。必須用官方繁中寫一段根據目前視窗實際狀態的說明（裝備用 items 標籤含稀有名、天賦／昇華用已配置數字、數字用 calc／appliedWindow），不要套固定模板。"

const wrapUpSpeakGuard = "結尾禁止問「要我繼續」或請玩家再說一次。禁止簡體字（寶石不要寫成宝石、珠寶不要寫成珠宝、藥劑不要寫成药剂、等於不要寫成等于）。數值比較請用「等於」。禁止夾雜英文詞如 hammer。裝備名稱必須逐字抄自視窗標籤（例如 烏鋼鎧靴、重革腰帶），不要自己翻譯。"

// repeatedDeadWriteRetries is how many extra Generate calls may follow a
// repeated webpob_edit_passives noop, identical refused equipment write,
// equipment no-op, A→B→A→B slot flip, any repeated identical failed tool
// call (including edit_support ABAB), or a lookup tool (read_description /
// search) failing 3+ times in a row with different arguments in the same
// ReAct turn. Cap is 2 so a stubborn identical write cannot loop inside one
// Generate (those retries do not increment chatRound and are not compacted).
// After 2 retries the original tool call is returned so ADK executes it
// (real ok=false, chatRound++, next iteration compacted). Write tools are
// not intercepted for 3+ consecutive failures with new arguments. It is not
// a raise of einoMaxIterations and does not refuse the first write.
const repeatedDeadWriteRetries = 2

// speakOnceMaxAttempts is how many ChatTurns wrap-up will ask the model to
// speak after the ReAct budget is gone. It is not a raise of
// einoMaxIterations. Tools stay off so this turn cannot eat the explanation.
const speakOnceMaxAttempts = 3

const afterCapUnfinishedNudge = "工具輪次已到上限，但本機配裝尚未完成。工具仍然可用。請立刻 webpob_apply 再 webpob_calc，用 webpob_set_route 寫 1–99 並對每個戰役階段 webpob_edit_level 把天賦／昇華點完、寶石改成該角色能裝備的等級、裝備換成該等級真實底材再 calc，同時改詞綴把抗性、命中、生命／能量護盾與精魂技能拉上去。不要再寫同一件已裝備物品（progress=false／noop 不是進度；看 currentItem）。視窗橫幅若是「配裝尚未完成」就還不能對玩家說這套已完成。對玩家說明時用目前視窗 items 標籤（含稀有名）與 ascendancyTw，不要引用對話裡更早一次終局 apply 的數字，不要只唸底材官方譯名。"

func isTimeoutErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "deadline exceeded") || strings.Contains(msg, "context deadline") ||
		strings.Contains(msg, "timed out") || strings.Contains(msg, "timeout")
}

func isMaxIterationsErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, adk.ErrExceedMaxIterations) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "exceeds max iterations") || strings.Contains(msg, "max iterations")
}

func webpobGenModelInput(_ context.Context, instruction string, input *adk.AgentInput) ([]*schema.Message, error) {
	n := 0
	if instruction != "" {
		n++
	}
	if input != nil {
		n += len(input.Messages)
	}
	msgs := make([]*schema.Message, 0, n)
	if instruction != "" {
		msgs = append(msgs, schema.SystemMessage(instruction))
	}
	if input != nil {
		msgs = append(msgs, input.Messages...)
	}
	return msgs, nil
}

const recentToolResultsKeep = 8

var (
	reThinkBlock = regexp.MustCompile(`(?is)<think>.*?</think>`)
	reThinkOpen  = regexp.MustCompile(`(?is)<think>.*`)
)

func stripThinkContent(s string) string {
	s = reThinkBlock.ReplaceAllString(s, "")
	s = reThinkOpen.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

type compactingChatModel struct {
	inner model.ToolCallingChatModel
}

func wrapCompactPrompt(inner model.ToolCallingChatModel) model.ToolCallingChatModel {
	if inner == nil {
		return nil
	}
	return &compactingChatModel{inner: inner}
}

func (m *compactingChatModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if m == nil || m.inner == nil {
		return nil, errors.New("no AI client")
	}
	compacted := compactAgentMessages(input)
	var last error
	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		out, err := m.inner.Generate(ctx, compacted, opts...)
		if err == nil {
			return out, nil
		}
		last = err
		if !isTimeoutErr(err) || ctx.Err() != nil {
			return nil, err
		}
	}
	return nil, last
}

func (m *compactingChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if m == nil || m.inner == nil {
		return nil, errors.New("no AI client")
	}
	return m.inner.Stream(ctx, compactAgentMessages(input), opts...)
}

func (m *compactingChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	if m == nil || m.inner == nil {
		return m, nil
	}
	inner, err := m.inner.WithTools(tools)
	if err != nil {
		return nil, err
	}
	return &compactingChatModel{inner: inner}, nil
}

func compactAgentMessages(msgs []*schema.Message) []*schema.Message {
	if len(msgs) == 0 {
		return msgs
	}
	toolIdx := make([]int, 0, len(msgs))
	for i, m := range msgs {
		if m != nil && m.Role == schema.Tool {
			toolIdx = append(toolIdx, i)
		}
	}
	keepFrom := 0
	if n := len(toolIdx); n > recentToolResultsKeep {
		keepFrom = toolIdx[n-recentToolResultsKeep]
	}
	out := make([]*schema.Message, 0, len(msgs))
	for i, m := range msgs {
		if m == nil {
			continue
		}
		cp := *m
		cp.ReasoningContent = ""
		if cp.Role == schema.Assistant {
			cp.Content = stripThinkContent(m.Content)
		}
		if cp.Role == schema.Tool && i < keepFrom {
			cp.Content = summarizeToolResult(cp.ToolName, m.Content)
		}
		out = append(out, &cp)
	}
	return ai.SeparateConsecutiveAssistantMessages(out)
}

func summarizeToolResult(name, content string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "tool"
	}
	raw := strings.TrimSpace(content)
	if raw == "" {
		return name + " （較早一次結果已精簡）"
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		line := strings.ReplaceAll(raw, "\n", " ")
		if len([]rune(line)) > 80 {
			line = string([]rune(line)[:80]) + "…"
		}
		return name + " " + line + " （較早一次結果已精簡）"
	}
	parts := []string{name}
	if _, ok := obj["ok"]; ok {
		parts = append(parts, "ok="+strconv.FormatBool(asBool(obj["ok"])))
	}
	if lv := asInt(obj["level"]); lv > 0 {
		parts = append(parts, "level="+strconv.Itoa(lv))
	} else if lv := asInt(obj["liveLevel"]); lv > 0 {
		parts = append(parts, "level="+strconv.Itoa(lv))
	}
	if r := asString(obj["reason"]); r != "" {
		parts = append(parts, r)
	}
	if slot := asString(obj["slot"]); slot != "" {
		parts = append(parts, slot)
	}
	return strings.Join(parts, " ") + " （較早一次結果已精簡）"
}

func chatHistoryToSchema(history []ChatMessage) []*schema.Message {
	if len(history) == 0 {
		return nil
	}
	if len(history) > maxChatHistoryMsgs {
		history = history[len(history)-maxChatHistoryMsgs:]
	}
	out := []*schema.Message{schema.SystemMessage(followUpHistoryPreamble)}
	for _, m := range history {
		text := strings.TrimSpace(m.Text)
		if text == "" {
			continue
		}
		if m.Role == "user" {
			out = append(out, schema.UserMessage(text))
			continue
		}
		out = append(out, schema.AssistantMessage(text, nil))
	}
	return out
}

type mcpADKTool struct {
	sess        *MCPSession
	def         ai.ToolDef
	userMessage string
}

func (t *mcpADKTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return ai.ToolInfo(t.def), nil
}

func (t *mcpADKTool) InvokableRun(_ context.Context, argumentsInJSON string, _ ...tool.Option) (string, error) {
	if t == nil || t.sess == nil {
		return "", errors.New("no MCP session")
	}
	args := map[string]any{}
	raw := strings.TrimSpace(argumentsInJSON)
	if raw != "" && raw != "null" {
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			args = map[string]any{"_parseError": err.Error(), "_raw": raw}
		}
		if args == nil {
			args = map[string]any{}
		}
	}
	return t.sess.runMCPTool(t.def.Name, args, t.userMessage), nil
}

func (s *MCPSession) adkTools(userMessage string) []tool.BaseTool {
	defs := mcpToolDefs()
	out := make([]tool.BaseTool, 0, len(defs))
	for _, def := range defs {
		out = append(out, &mcpADKTool{sess: s, def: def, userMessage: userMessage})
	}
	return out
}

func (s *MCPSession) runMCPTool(name string, args map[string]any, userMessage string) string {
	s.liveStatus(toolStatusTW(name))
	out, callErr := s.Call(name, args)
	text := ""
	if callErr != nil {
		text = callErr.Error()
	} else {
		raw, _ := json.Marshal(slimToolOut(out))
		text = string(raw)
	}
	if hint := requestedLevelHint(userMessage, s.live()); hint != "" {
		text = strings.TrimSpace(text + "\n" + hint)
	}
	if hint := campaignGearHint(s.live()); hint != "" {
		text = strings.TrimSpace(text + "\n" + hint)
	}
	if asBool(out["noop"]) {
		n := asInt(out["repeatCount"])
		head := "progress=false noop=true 這次寫入不是進度，格子沒有變。"
		if cur := asString(out["currentItem"]); cur != "" {
			head += " 目前這格是 " + cur + "。"
		}
		if n > 0 {
			head += " 同一件已重複 " + strconv.Itoa(n) + " 次，再送也不會寫入。"
		}
		head += " 目前角色等級 " + strconv.Itoa(s.live().Level) + "。這次呼叫沒有被擋住。請改其他欄或另一個底材，不要再送同一件。"
		if extra := s.parkedOffEndgameNote(); extra != "" {
			head += " " + extra
		} else if s.hasLevelingRoute() {
			head += " 1–99 路線已寫入，不要對玩家說還沒寫；對未抽查階段 webpob_edit_level 並換成該等級裝備（含武器／腰帶／護符／戒指）。"
		} else {
			head += " 需要 1–99 就 webpob_set_route 再 webpob_edit_level。"
		}
		text = head + "\n" + text
		if h := asString(out["hint"]); h != "" {
			text = strings.TrimSpace(text + "\n" + h)
		}
	} else if asBool(out["repeated"]) {
		if asString(out["reason"]) == "unknownBase" {
			n := asInt(out["repeatCount"])
			head := "progress=false unknownBase 底材不在資料庫，沒有寫入。"
			if cur := asString(out["currentItem"]); cur != "" {
				head += " 目前這格是 " + cur + "。"
			}
			if n > 0 {
				head += " 同一底材已重複 " + strconv.Itoa(n) + " 次，再送也不會寫入。"
			}
			head += " 這次呼叫沒有被擋住。請改用 suggestedBases 裡目前等級可穿的英文底材，不要再用戰役手套。"
			text = head + "\n" + text
		} else if asString(out["reason"]) == "unobtainableAffix" {
			n := asInt(out["repeatCount"])
			head := "progress=false unobtainableAffix 詞綴不能寫入。"
			if line := asString(out["illegalLine"]); line != "" {
				head += " 非法詞綴是「" + line + "」。"
			}
			if cur := asString(out["currentItem"]); cur != "" {
				head += " 目前這格是 " + cur + "。"
			} else if asBool(out["currentEmpty"]) {
				head += " 目前這格是空的。"
			}
			if names := legalRolledNames(out["legalRolled"]); names != "" {
				head += " 請改用 legalRolled 成品詞綴，例如 " + names + "。"
			}
			if n > 0 {
				head += " 同一條已重複 " + strconv.Itoa(n) + " 次，再送同一條也不會寫入。"
			}
			head += " 這次呼叫沒有被擋住。請改詞綴或先填 emptySlots 其他空欄、點天賦／昇華、webpob_apply 再 webpob_calc。"
			text = head + "\n" + text
		}
		if h := asString(out["hint"]); h != "" {
			text = strings.TrimSpace(text + "\n" + h)
		}
		if asString(out["note"]) != "" {
			text = strings.TrimSpace(text + "\n" + asString(out["note"]))
		}
		if name != ToolReadDesc && asString(out["reason"]) != "unknownBase" && asString(out["reason"]) != "unobtainableAffix" {
			text += "\n不要再送同一組被拒詞綴。請改成 legalRange 列出的某一層裡的單一骰值，或填 emptySlots 其他空欄、點昇華、webpob_calc。"
		}
	}
	switch name {
	case ToolReadDesc, ToolStudyBuilds, ToolResearch, ToolSetBlueprint, ToolCalc, ToolReadBuild, ToolAuditBuild:
		if work := s.inspectWorkHint(); work != "" {
			text = strings.TrimSpace(text + "\n" + work)
		}
	}
	if toolDirtiesCalc(name) && s.calcNeedsRefresh() && !asBool(out["noop"]) {
		text = strings.TrimSpace(text + "\ncalcStale=true 這次改動後的 DPS／平均擊中／投射物還不是視窗數字。對玩家說明前先 webpob_apply 再 webpob_calc，不要引用上一次 apply 的數字。")
	}
	switch name {
	case ToolEditEquipment, ToolEditPassives, ToolEditGem, ToolNewBuild, ToolApply, ToolCalc:
		if extra := s.missingRouteWorkNote(); extra != "" {
			text = extra + "\n" + text
		}
	}
	return text
}

func schemaAssistantText(msg *schema.Message) string {
	if msg == nil {
		return ""
	}
	if strings.TrimSpace(msg.Content) != "" {
		return msg.Content
	}
	var b strings.Builder
	for _, p := range msg.AssistantGenMultiContent {
		if p.Type == schema.ChatMessagePartTypeText {
			b.WriteString(p.Text)
		}
	}
	if b.Len() > 0 {
		return b.String()
	}
	for _, p := range msg.MultiContent {
		if p.Type == schema.ChatMessagePartTypeText {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

func (s *MCPSession) playWithEinoADK(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string) mcpPlayResult {
	return s.runEinoAgent(ctx, model, settings, history, message, einoMaxIterations, false)
}

// unfinishedSpeechModel retries Generate in the same ReAct turn when the model
// speaks without tools while the live window is still unfinished. A retry that
// returns tools keeps leftover MaxIterations; a retry that only speaks again
// keeps the first speech. Continuation places a user separator between
// assistant turns so the request never has two consecutive assistants.
type unfinishedSpeechModel struct {
	inner model.ToolCallingChatModel
	sess  *MCPSession
}

func wrapUnfinishedSpeech(inner model.ToolCallingChatModel, sess *MCPSession) model.ToolCallingChatModel {
	if inner == nil {
		return nil
	}
	return &unfinishedSpeechModel{inner: inner, sess: sess}
}

func (m *unfinishedSpeechModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	msg, err := m.inner.Generate(ctx, input, opts...)
	if err != nil || msg == nil {
		return msg, err
	}
	if m == nil || m.sess == nil {
		return m.stripInvokeContent(msg), err
	}
	if ctx != nil && ctx.Err() != nil {
		return m.stripInvokeContent(msg), err
	}
	msg, err = m.retryRepeatedDeadWrites(ctx, input, msg, opts...)
	if err != nil || msg == nil {
		return msg, err
	}
	msg = stripDegenerateSpeech(msg)
	if len(msg.ToolCalls) > 0 {
		return msg, err
	}
	if !liveBuildIncomplete(m.sess) {
		return m.stripInvokeContent(msg), err
	}
	next := append(append([]*schema.Message{}, input...), msg, schema.UserMessage(leftoverContinueNote(msg)))
	first := msg
	for i := 0; i < leftoverUnfinishedAgents; i++ {
		retry, rerr := m.inner.Generate(ctx, next, opts...)
		if rerr != nil || retry == nil {
			return m.stripInvokeContent(first), err
		}
		retry, rerr = m.retryRepeatedDeadWrites(ctx, next, retry, opts...)
		if rerr != nil || retry == nil {
			return m.stripInvokeContent(first), err
		}
		retry = stripDegenerateSpeech(retry)
		if len(retry.ToolCalls) > 0 {
			return retry, nil
		}
		next = append(next, retry, schema.UserMessage(leftoverContinueNote(retry)))
		if spokenText(schemaAssistantText(first)) == "" && spokenText(schemaAssistantText(retry)) != "" {
			first = retry
		}
	}
	return m.stripInvokeContent(first), err
}

func leftoverContinueNote(msg *schema.Message) string {
	text := schemaAssistantText(msg)
	if spokenText(text) == "" && containsToolMarkup(text) {
		return leftoverMarkupSpeechNote
	}
	return ai.AssistantTurnSeparator
}

func parseSchemaToolArgs(tc schema.ToolCall) map[string]any {
	args := map[string]any{}
	raw := strings.TrimSpace(tc.Function.Arguments)
	if raw != "" && raw != "null" {
		_ = json.Unmarshal([]byte(raw), &args)
	}
	return args
}

func (m *unfinishedSpeechModel) deadWriteToolCall(tc schema.ToolCall) bool {
	if m == nil || m.sess == nil {
		return false
	}
	name := strings.TrimSpace(tc.Function.Name)
	args := parseSchemaToolArgs(tc)
	switch name {
	case ToolEditPassives:
		if m.sess.repeatingPassiveNoopArgs(args) {
			return true
		}
	case ToolEditEquipment:
		if m.sess.repeatingDeadEquipmentArgs(args) {
			return true
		}
	}
	return m.sess.repeatingFailedToolArgs(name, args)
}

func (m *unfinishedSpeechModel) onlyRepeatingDeadWrites(msg *schema.Message) bool {
	if msg == nil || len(msg.ToolCalls) == 0 {
		return false
	}
	for _, tc := range msg.ToolCalls {
		if !m.deadWriteToolCall(tc) {
			return false
		}
	}
	return true
}

func (m *unfinishedSpeechModel) retryRepeatedDeadWrites(ctx context.Context, input []*schema.Message, msg *schema.Message, opts ...model.Option) (*schema.Message, error) {
	if !m.onlyRepeatingDeadWrites(msg) {
		return msg, nil
	}
	next := append(append([]*schema.Message{}, input...), m.withDeadWriteResults(msg)...)
	for i := 0; i < repeatedDeadWriteRetries; i++ {
		if ctx != nil && ctx.Err() != nil {
			return msg, nil
		}
		retry, rerr := m.inner.Generate(ctx, next, opts...)
		if rerr != nil || retry == nil {
			return msg, nil
		}
		if !m.onlyRepeatingDeadWrites(retry) {
			return retry, nil
		}
		next = append(next, m.withDeadWriteResults(retry)...)
		msg = retry
	}
	return msg, nil
}

func (m *unfinishedSpeechModel) withDeadWriteResults(msg *schema.Message) []*schema.Message {
	if msg == nil {
		return nil
	}
	out := []*schema.Message{msg}
	for _, tc := range msg.ToolCalls {
		id := strings.TrimSpace(tc.ID)
		if id == "" {
			id = "call_dead"
		}
		body := `{"ok":false,"noop":true,"progress":false,"repeated":true,"reason":"noop"}`
		name := strings.TrimSpace(tc.Function.Name)
		args := parseSchemaToolArgs(tc)
		if stored := m.sess.lastFailedToolJSON(name, args); stored != "" {
			body = stored
		} else if consecutiveRetryTool(name) {
			if stored := m.sess.lastFailedToolJSONByName(name); stored != "" {
				body = stored
			}
		} else if name == ToolEditEquipment {
			switch m.sess.deadEquipmentKind(args) {
			case "unobtainableAffix":
				body = `{"ok":false,"progress":false,"repeated":true,"reason":"unobtainableAffix"}`
			case "uniqueOnlyMod", "uniqueNameOnRare":
				body = `{"ok":false,"progress":false,"repeated":true,"reason":"uniqueOnlyMod"}`
			case "oscillating":
				body = `{"ok":false,"progress":false,"repeated":true,"oscillating":true,"reason":"oscillating"}`
			default:
				body = `{"ok":false,"noop":true,"progress":false,"repeated":true,"reason":"noop"}`
			}
		} else if name == ToolEditPassives {
			body = `{"ok":false,"noop":true,"progress":false,"repeated":true,"reason":"noop","hint":"天賦沒有變。請立刻 webpob_apply 再 webpob_calc、點昇華或改裝備，不要再對已配置節點送 add。"}`
		} else {
			body = `{"ok":false,"progress":false,"repeated":true,"reason":"repeatedFailedCall","hint":"這次呼叫與稍早失敗的相同，沒有寫入。請改做其他有效動作，不要再送同一個失敗呼叫。"}`
		}
		out = append(out, schema.ToolMessage(body, id, schema.WithToolName(tc.Function.Name)))
	}
	return out
}

func (m *unfinishedSpeechModel) stripInvokeContent(msg *schema.Message) *schema.Message {
	if msg == nil {
		return nil
	}
	text := schemaAssistantText(msg)
	if !containsToolMarkup(text) {
		return msg
	}
	cp := *msg
	out, _ := cleanSpeak(text)
	cp.Content = out
	cp.MultiContent = nil
	return &cp
}

func (m *unfinishedSpeechModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func (m *unfinishedSpeechModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	if m == nil || m.inner == nil {
		return m, nil
	}
	inner, err := m.inner.WithTools(tools)
	if err != nil {
		return nil, err
	}
	return &unfinishedSpeechModel{inner: inner, sess: m.sess}, nil
}

func (s *MCPSession) runEinoAgent(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string, maxIter int, afterCap bool) mcpPlayResult {
	cm, err := ai.ToolCallingModel(ctx, model, settings)
	if err != nil {
		return mcpPlayResult{
			model:  true,
			titles: s.Titles(),
			calls:  s.Calls(),
			reply:  "模型呼叫失敗：" + err.Error() + "。這不是本機規則配裝，也沒有假裝模型已經判斷。",
		}
	}
	cm = wrapCompactPrompt(cm)
	cm = wrapUnfinishedSpeech(cm, s)
	if maxIter <= 0 {
		maxIter = einoMaxIterations
	}
	agent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:        "webpob",
		Description: "本機 WebPoB 配裝 Agent",
		Instruction: modelSystemPrompt,
		Model:       cm,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools:               s.adkTools(message),
				ExecuteSequentially: true,
			},
		},
		GenModelInput: webpobGenModelInput,
		MaxIterations: maxIter,
		Middlewares: []adk.AgentMiddleware{{
			BeforeChatModel: func(context.Context, *adk.ChatModelAgentState) error {
				s.liveRound()
				s.liveStatus("正在思考流派方向…")
				return nil
			},
		}},
	})
	if err != nil {
		return mcpPlayResult{
			model:  true,
			titles: s.Titles(),
			calls:  s.Calls(),
			reply:  "模型呼叫失敗：" + err.Error() + "。這不是本機規則配裝，也沒有假裝模型已經判斷。",
		}
	}

	in := make([]*schema.Message, 0, 8)
	if ctxJSON := s.buildContextJSON(); ctxJSON != "" {
		in = append(in, schema.SystemMessage("目前本機視窗裡的配裝（請接續這套與這段對話，不要重來）："+ctxJSON))
	}
	in = append(in, chatHistoryToSchema(history)...)
	in = append(in, schema.UserMessage(message))

	s.liveStatus("正在思考流派方向…")
	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: agent})
	iter := runner.Run(ctx, in)

	var reply string
	var lastSpoken string
	var runErr error
	sawMarkup := false
	for {
		ev, ok := iter.Next()
		if !ok {
			break
		}
		if ev == nil {
			continue
		}
		if ev.Err != nil {
			runErr = ev.Err
			continue
		}
		if ev.Output == nil || ev.Output.MessageOutput == nil {
			continue
		}
		msg, msgErr := ev.Output.MessageOutput.GetMessage()
		if msgErr != nil || msg == nil || msg.Role != schema.Assistant {
			continue
		}
		content, marked := cleanSpeak(schemaAssistantText(msg))
		if marked {
			sawMarkup = true
		}
		if len(msg.ToolCalls) == 0 && isDegenerateLengthReply(content, messageFinishReason(msg)) {
			content = ""
		}
		if spokenText(content) != "" {
			lastSpoken = content
			if len(msg.ToolCalls) == 0 {
				reply = content
			}
		}
	}
	playDead := ctx != nil && ctx.Err() != nil && isTimeoutErr(ctx.Err())
	if playDead {
		err := ctx.Err()
		if isTimeoutErr(runErr) {
			err = runErr
		}
		kind, part := kindFromCalls(s.Calls())
		return mcpPlayResult{
			kind:   kind,
			part:   part,
			titles: s.Titles(),
			calls:  s.Calls(),
			reply:  webpobTimeoutReply,
			model:  true,
			err:    err,
		}
	}
	singleReqTimeout := isTimeoutErr(runErr)
	if spokenText(reply) == "" && !isDegenerateLengthReply(lastSpoken, "") {
		reply = lastSpoken
	}
	reply, marked := cleanSpeak(reply)
	if marked {
		sawMarkup = true
	}
	if isDegenerateLengthReply(reply, "") {
		reply = ""
	}
	if sawMarkup && spokenText(reply) == "" && !isDegenerateLengthReply(lastSpoken, "") {
		reply = lastSpoken
	}
	reply = stripInternalFlags(scrubForbidden(reply))
	if isMaxIterationsErr(runErr) || singleReqTimeout {
		if !afterCap && liveBuildIncomplete(s) && ctx.Err() == nil {
			extra := s.runEinoAgent(ctx, model, settings, history, strings.TrimSpace(message+"\n"+s.afterCapWorkNote()), afterCapMaxIterations, true)
			if spokenText(extra.reply) != "" {
				reply = extra.reply
			}
		}
	} else if spokenText(reply) == "" && runErr != nil {
		reply = "模型呼叫失敗：" + runErr.Error() + "。這不是本機規則配裝，也沒有假裝模型已經判斷。"
	}
	if !afterCap && ctx.Err() == nil && (runErr == nil || isMaxIterationsErr(runErr) || singleReqTimeout) {
		s.prepareEndgameWrapUp()
		if out := s.speakOnceAboutLiveWindow(ctx, model, settings, history, message); spokenText(out) != "" {
			reply = out
		}
	}
	kind, part := kindFromCalls(s.Calls())
	return mcpPlayResult{
		kind:   kind,
		part:   part,
		titles: s.Titles(),
		calls:  s.Calls(),
		reply:  tradify(stripInternalFlags(scrubForbidden(reply))),
		model:  true,
	}
}

func (s *MCPSession) speakOnceAboutLiveWindow(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string) string {
	if model == nil {
		return ""
	}
	s.refreshWrapUpNotes()
	if ctx == nil {
		ctx = context.Background()
	}
	msgs := []ai.TurnMessage{{Role: "system", Content: modelSystemPrompt}}
	msgs = appendChatHistory(msgs, history)
	if strings.TrimSpace(message) != "" {
		msgs = append(msgs, ai.TurnMessage{Role: "user", Content: message})
	}
	speak := closingNoToolsSpeak + " " + wrapUpSpeakGuard + " 這是給玩家的完整配裝說明，不是「抽查完成／回終局還原」這種進度句。請用官方繁中寫機制、主技能與輔助、裝備（含藥劑／符咒的官方繁中底材名）、天賦／昇華數字，以及目前視窗最終數字與已抽查的 12／30／60／99。視窗橫幅若是「配裝尚未完成」，不要說這套已完成，要把還沒解決的警告講出來。不要套固定模板。不要唸內部英文欄位名。"
	if s.hasLevelingRoute() {
		speak += " 並講實際抽查過的 1–99。"
	} else if s.needsLevelingRoute() {
		speak += " 1–99 路線還沒寫入。對玩家說明用目前視窗這一套，不要唸內部欄位名。"
	}
	parked, _, _ := s.parkedOffEndgame()
	if extra := s.parkedOffEndgameNote(); extra != "" {
		speak += " " + extra
	}
	if note := s.closingWindowSpeakNote(); note != "" {
		speak += " " + note
	}
	if s.calcNeedsRefresh() || parked {
		speak += " 對話裡更早一次終局 apply 不是目前視窗。不要報那次 DPS／抗性／裝備。對玩家說明用目前視窗最終數字。"
	}
	msgs = append(msgs, ai.TurnMessage{Role: "user", Content: speak})
	shortSpeak := closingNoToolsSpeak + " " + wrapUpSpeakGuard + " 請用官方繁中對玩家說明目前本機視窗最後一次寫入後這一套。裝備名稱用物品視窗標籤，天賦／昇華用已配置數字。不要套固定模板。不要唸內部英文欄位名。"
	if note := s.closingWindowSpeakNote(); note != "" {
		shortSpeak += " " + note
	}
	short := []ai.TurnMessage{
		{Role: "system", Content: modelSystemPrompt},
		{Role: "user", Content: shortSpeak},
	}
	attempts := [][]ai.TurnMessage{msgs, short}
	for i := 0; i < speakOnceMaxAttempts; i++ {
		if i == speakOnceMaxAttempts-1 {
			if out := s.finalCleanSummary(ctx, model, settings, msgs); spokenText(out) != "" {
				return out
			}
			continue
		}
		ask := msgs
		if i < len(attempts) {
			ask = attempts[i]
		}
		turn, err := model.ChatTurn(ctx, settings, ask, nil)
		if blankModelTurn(err) {
			continue
		}
		if err != nil {
			return ""
		}
		if len(turn.ToolCalls) > 0 && strings.TrimSpace(turn.Content) == "" {
			continue
		}
		out, _ := cleanSpeak(turn.Content)
		out = scrubForbidden(out)
		if containsToolMarkup(out) {
			continue
		}
		if isDegenerateLengthReply(out, turn.FinishReason) {
			continue
		}
		if spokenText(out) != "" {
			return tradify(out)
		}
	}
	return ""
}
