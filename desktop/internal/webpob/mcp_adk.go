package webpob

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/cloudwego/eino/adk"
	einoModel "github.com/cloudwego/eino/components/model"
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

const afterCapUnfinishedNudge = "工具輪次已到上限，但本機配裝尚未完成。工具仍然可用。請立刻 webpob_calc 讀 DPS／生命／能量護盾／護甲／閃避／格擋／有效生命／抗性，用 webpob_set_route 與 webpob_edit_level 抽查 1–99（每個戰役階段都要重建再 calc），不要再寫同一件已裝備物品（progress=false／noop 不是進度）。對玩家說明時用視窗 items 括號內的官方繁中與 ascendancyTw，不要自己翻譯底材或昇華。"

const unfinishedContinueNudge = "本機配裝尚未完成。不要對玩家說稍後再做。請立刻用工具：換成終局底材（含手套）、給副技能掛輔助、webpob_apply 再 webpob_calc 拉輸出與防禦（生命／護甲／閃避／格擋／混沌抗／有效生命），對路線上每一個戰役等級 webpob_edit_level 後重建天賦／寶石／裝備到 stageFitsLevel 再 apply。同一件已裝備物品再寫會被擋下，請改其他欄位。"

var errStuckNoop = errors.New("identical no-op writes are not progress")

func isStuckNoopErr(err error) bool {
	return err != nil && (errors.Is(err, errStuckNoop) || strings.Contains(err.Error(), errStuckNoop.Error()))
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
	text := t.sess.runMCPTool(t.def.Name, args, t.userMessage)
	if t.sess.stuckNoProgress() {
		return text, errStuckNoop
	}
	return text, nil
}

type stuckGuardModel struct {
	inner einoModel.ToolCallingChatModel
	sess  *MCPSession
}

func (m *stuckGuardModel) Generate(ctx context.Context, input []*schema.Message, opts ...einoModel.Option) (*schema.Message, error) {
	if m != nil && m.sess != nil && m.sess.stuckNoProgress() {
		return nil, errStuckNoop
	}
	return m.inner.Generate(ctx, input, opts...)
}

func (m *stuckGuardModel) Stream(ctx context.Context, input []*schema.Message, opts ...einoModel.Option) (*schema.StreamReader[*schema.Message], error) {
	if m != nil && m.sess != nil && m.sess.stuckNoProgress() {
		return nil, errStuckNoop
	}
	return m.inner.Stream(ctx, input, opts...)
}

func (m *stuckGuardModel) WithTools(tools []*schema.ToolInfo) (einoModel.ToolCallingChatModel, error) {
	if m == nil || m.inner == nil {
		return nil, errors.New("no chat model")
	}
	inner, err := m.inner.WithTools(tools)
	if err != nil {
		return nil, err
	}
	return &stuckGuardModel{inner: inner, sess: m.sess}, nil
}

func (s *MCPSession) adkTools(userMessage string) []tool.BaseTool {
	defs := mcpToolDefs()
	out := make([]tool.BaseTool, 0, len(defs))
	for _, def := range defs {
		out = append(out, &mcpADKTool{sess: s, def: def, userMessage: userMessage})
	}
	return out
}

func toolWriteFingerprint(name string, args map[string]any, slot string) string {
	if name == ToolEditPassives {
		return name + ":" + fmt.Sprint(firstPresent(args, "nodes", "add", "remove"))
	}
	raw, err := json.Marshal(args)
	if err != nil {
		if slot == "" {
			slot = firstArg(args, "slot")
		}
		return name + ":" + slot + ":" + firstArg(args, "base") + ":" + firstArg(args, "name")
	}
	return name + ":" + string(raw)
}

func (s *MCPSession) runMCPTool(name string, args map[string]any, userMessage string) string {
	s.liveStatus(toolStatusTW(name))
	fp := toolWriteFingerprint(name, args, "")
	if (name == ToolEditEquipment || name == ToolEditPassives) && s.writeIsBlocked(fp) {
		s.markAbortStuck()
		return "progress=false noop=true blocked=true 同一件寫入已被擋下，不會再消耗進度。請立刻改做 webpob_calc／webpob_edit_level／其他欄位／副技能輔助。"
	}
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
	writeTool := name == ToolEditEquipment || name == ToolEditPassives
	identical := writeTool && s.sameWrite(fp)
	if writeTool {
		s.rememberWrite(fp)
	}
	if writeTool && (asBool(out["noop"]) || asBool(out["repeated"]) || identical) {
		n := s.noteNoop(fp)
		head := "progress=false noop=true 這次寫入不是進度，格子沒有變。"
		if asInt(out["repeatCount"]) > 0 {
			head += " 同一件已重複 " + strconv.Itoa(asInt(out["repeatCount"])) + " 次。"
		}
		if n >= 2 {
			head += " 再寫同一件不會消耗更多進度，請立刻改做 calc／edit_level／其他欄位／副技能輔助。"
		} else {
			head += " 不要再送同一件。請改天賦／昇華、補副技能、webpob_apply 再 webpob_calc、webpob_set_route 與 webpob_edit_level。"
		}
		text = head + "\n" + text
		if h := asString(out["hint"]); h != "" {
			text = strings.TrimSpace(text + "\n" + h)
		}
	} else if asBool(out["ok"]) {
		s.noteProgress()
	} else if asBool(out["repeated"]) {
		if h := asString(out["hint"]); h != "" {
			text = strings.TrimSpace(text + "\n" + h)
		}
		text += "\n不要再送同一組被拒詞綴。請改成 legalRange 列出的某一層裡的單一骰值，或填 emptySlots 其他空欄、點昇華、webpob_calc。"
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
	remaining := einoMaxIterations
	extraLeft := afterCapMaxIterations
	var last mcpPlayResult
	first := true
	speechOnlyContinues := 0
	noopContinues := 0
	for {
		budget := remaining
		if budget <= 0 {
			budget = extraLeft
			extraLeft = 0
		}
		if budget <= 0 {
			break
		}
		msg := message
		if !first {
			msg = strings.TrimSpace(message + "\n" + unfinishedContinueNudge)
		}
		first = false
		usedBefore := s.modelRoundCount()
		callsBefore := len(s.Calls())
		s.clearAbortStuck()
		last = s.runEinoAgent(ctx, model, settings, history, msg, budget)
		used := s.modelRoundCount() - usedBefore
		if used < 1 {
			used = 1
		}
		if remaining > 0 {
			remaining -= used
			if remaining < 0 {
				remaining = 0
			}
		}
		if !liveBuildIncomplete(s) {
			break
		}
		if remaining+extraLeft <= 0 {
			break
		}
		toolsThisRun := len(s.Calls()) - callsBefore
		emptyReply := spokenText(last.reply) == ""
		if toolsThisRun == 0 && emptyReply && !s.stuckNoProgress() {
			continue
		}
		if toolsThisRun == 0 && speechOnlyContinues < 1 {
			speechOnlyContinues++
			continue
		}
		if s.stuckNoProgress() && remaining > 0 && noopContinues < 1 {
			noopContinues++
			continue
		}
		if remaining <= 0 && extraLeft > 0 {
			continue
		}
		break
	}
	if spokenText(last.reply) == "" && remaining <= 0 {
		if out := s.speakOnceAboutLiveWindow(ctx, model, settings, history, message); spokenText(out) != "" {
			last.reply = out
		}
	}
	last.calls = s.Calls()
	last.titles = s.Titles()
	kind, part := kindFromCalls(s.Calls())
	last.kind = kind
	last.part = part
	last.model = true
	return last
}

func (s *MCPSession) runEinoAgent(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string, maxIter int) mcpPlayResult {
	cm, err := ai.ToolCallingModel(ctx, model, settings)
	if err != nil {
		return mcpPlayResult{
			model:  true,
			titles: s.Titles(),
			calls:  s.Calls(),
			reply:  "模型呼叫失敗：" + err.Error() + "。這不是本機規則配裝，也沒有假裝模型已經判斷。",
		}
	}
	if maxIter <= 0 {
		maxIter = einoMaxIterations
	}
	cm = &stuckGuardModel{inner: cm, sess: s}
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
				s.bumpModelRound()
				s.liveStatus("正在思考流派方向…")
				if s.stuckNoProgress() {
					return errStuckNoop
				}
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
			if isStuckNoopErr(runErr) || isMaxIterationsErr(runErr) {
				break
			}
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
		if spokenText(content) != "" {
			lastSpoken = content
			if len(msg.ToolCalls) == 0 {
				reply = content
			}
		}
	}
	if spokenText(reply) == "" {
		reply = lastSpoken
	}
	reply, marked := cleanSpeak(reply)
	if marked {
		sawMarkup = true
	}
	if sawMarkup && spokenText(reply) == "" {
		reply = lastSpoken
	}
	reply = scrubForbidden(reply)
	if spokenText(reply) == "" && runErr != nil && !isMaxIterationsErr(runErr) && !isStuckNoopErr(runErr) {
		reply = "模型呼叫失敗：" + runErr.Error() + "。這不是本機規則配裝，也沒有假裝模型已經判斷。"
	}
	kind, part := kindFromCalls(s.Calls())
	return mcpPlayResult{
		kind:   kind,
		part:   part,
		titles: s.Titles(),
		calls:  s.Calls(),
		reply:  reply,
		model:  true,
	}
}

func (s *MCPSession) speakOnceAboutLiveWindow(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string) string {
	if model == nil {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	msgs := []ai.TurnMessage{{Role: "system", Content: modelSystemPrompt}}
	if ctxJSON := s.buildContextJSON(); ctxJSON != "" {
		msgs = append(msgs, ai.TurnMessage{
			Role:    "system",
			Content: "目前本機視窗裡的配裝：" + ctxJSON,
		})
	}
	msgs = appendChatHistory(msgs, history)
	if strings.TrimSpace(message) != "" {
		msgs = append(msgs, ai.TurnMessage{Role: "user", Content: message})
	}
	msgs = append(msgs, ai.TurnMessage{
		Role:    "user",
		Content: "工具輪次已結束。請用官方繁中對玩家說明目前本機視窗這一套：技能、輔助、裝備名稱必須逐字使用 items 括號內與 skillGroups 的官方繁中。不要說稍後再做。不要套固定模板。",
	})
	turn, err := model.ChatTurn(ctx, settings, msgs, nil)
	if err != nil {
		return ""
	}
	out, _ := cleanSpeak(turn.Content)
	return scrubForbidden(out)
}
