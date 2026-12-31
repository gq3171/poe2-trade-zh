package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	einoopenai "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	openai "github.com/meguminnnnnnnnn/go-openai"
)

func (c *Client) generateTurn(ctx context.Context, s Settings, messages []TurnMessage, tools []ToolDef, call modelCallOpts) (TurnResult, error) {
	if c == nil {
		return TurnResult{}, fmt.Errorf("no AI client")
	}
	if c.extra == nil {
		c.extra = newExtraStore()
	}
	cm, err := c.NewChatModel(ctx, s, call)
	if err != nil {
		return TurnResult{}, err
	}
	infos := toolDefsToInfo(tools)
	if len(infos) > 0 {
		cm, err = cm.WithTools(infos)
		if err != nil {
			return TurnResult{}, err
		}
	}
	in := SeparateConsecutiveAssistantMessages(turnMessagesToSchema(messages, c.extra))
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, RequestTimeout)
		defer cancel()
	}
	out, err := cm.Generate(ctx, in)
	if err != nil && (isTransientHTTPStatus(err) || isRequestTimeoutErr(err)) && ctx.Err() == nil {
		if waitErr := sleepCtx(ctx, chatTurnRetryWait); waitErr == nil {
			out, err = cm.Generate(ctx, in)
		}
	}
	if err != nil {
		return TurnResult{}, mapEinoErr(err, s.APIKey)
	}
	res := schemaToTurnResult(out, s.Model, c.extra)
	if strings.TrimSpace(res.Content) == "" && len(res.ToolCalls) == 0 {
		// finish_reason=length with empty speech is a truncated completion,
		// not a blank stop. Callers must see FinishReason so they can retry.
		if !strings.EqualFold(strings.TrimSpace(res.FinishReason), "length") {
			return TurnResult{}, ErrEmptyTurn
		}
	}
	return res, nil
}

func (c *Client) doChat(ctx context.Context, s Settings, req chatRequest) (string, string, int64, error) {
	msgs := make([]TurnMessage, 0, len(req.Messages))
	for _, m := range req.Messages {
		msgs = append(msgs, TurnMessage{
			Role:             m.Role,
			Content:          m.Content,
			ToolCallID:       m.ToolCallID,
			ReasoningContent: m.ReasoningContent,
		})
	}
	temp := float32(req.Temperature)
	start := time.Now()
	res, err := c.generateTurn(ctx, s, msgs, nil, modelCallOpts{
		maxTokens:   req.MaxTokens,
		temperature: temp,
	})
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return "", s.Model, latency, err
	}
	modelName := res.Model
	if modelName == "" {
		modelName = s.Model
	}
	return res.Content, modelName, latency, nil
}

func isRequestTimeoutErr(err error) bool {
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

func mapEinoErr(err error, apiKey string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(strings.ToLower(err.Error()), "timeout") {
		return errors.New("AI 服務連線逾時（35 秒），請檢查網路或更換模型")
	}
	code := 0
	detail := ""
	var ext *einoopenai.APIError
	if errors.As(err, &ext) && ext != nil {
		code = ext.HTTPStatusCode
		detail = ext.Message
	}
	var oai *openai.APIError
	if code == 0 && errors.As(err, &oai) && oai != nil {
		code = oai.HTTPStatusCode
		detail = oai.Message
	}
	var reqErr *openai.RequestError
	if code == 0 && errors.As(err, &reqErr) && reqErr != nil {
		code = reqErr.HTTPStatusCode
		if reqErr.Err != nil {
			detail = reqErr.Err.Error()
		}
	}
	if code == 0 {
		msg := err.Error()
		for _, n := range []int{401, 403, 404, 429, 500, 502, 503, 504} {
			if strings.Contains(msg, fmt.Sprintf("status code: %d", n)) || strings.Contains(msg, fmt.Sprintf("HTTP %d", n)) {
				code = n
				break
			}
		}
	}
	if code == 0 {
		return fmt.Errorf("無法連線至 AI 服務：%s", sanitizeString(err.Error(), apiKey))
	}
	detail = sanitizeString(detail, apiKey)
	if detail != "" {
		detail = "：" + truncate(detail, 140)
	}
	switch code {
	case 401:
		return errors.New("API Key 無效或未授權 (HTTP 401)" + detail)
	case 403:
		return errors.New("無權限存取此模型或區域受限 (HTTP 403)" + detail)
	case 404:
		return errors.New("找不到指定的模型或端點，請確認 Base URL 與 Model 名稱 (HTTP 404)" + detail)
	case 429:
		return errors.New("API 請求頻率超限或帳戶餘額不足 (HTTP 429)" + detail)
	default:
		msg := fmt.Sprintf("AI 服務回傳 HTTP %d%s", code, detail)
		if code >= 500 && code <= 599 {
			return &httpStatusError{code: code, msg: msg}
		}
		return errors.New(msg)
	}
}

func toolDefsToInfo(tools []ToolDef) []*schema.ToolInfo {
	out := make([]*schema.ToolInfo, 0, len(tools))
	for _, t := range tools {
		if strings.TrimSpace(t.Name) == "" {
			continue
		}
		out = append(out, &schema.ToolInfo{
			Name:        t.Name,
			Desc:        t.Description,
			ParamsOneOf: schema.NewParamsOneOfByJSONSchema(jsonSchemaFromMap(t.Parameters)),
		})
	}
	return out
}

func toolInfosToDefs(tools []*schema.ToolInfo) []ToolDef {
	out := make([]ToolDef, 0, len(tools))
	for _, t := range tools {
		if t == nil || strings.TrimSpace(t.Name) == "" {
			continue
		}
		params := map[string]any{"type": "object", "properties": map[string]any{}}
		if t.ParamsOneOf != nil {
			if js, err := t.ParamsOneOf.ToJSONSchema(); err == nil && js != nil {
				if raw, err := json.Marshal(js); err == nil {
					_ = json.Unmarshal(raw, &params)
				}
			}
		}
		out = append(out, ToolDef{Name: t.Name, Description: t.Desc, Parameters: params})
	}
	return out
}

func turnMessagesToSchema(messages []TurnMessage, extra *extraStore) []*schema.Message {
	out := make([]*schema.Message, 0, len(messages))
	for _, m := range messages {
		role := schema.RoleType(strings.TrimSpace(m.Role))
		if role == "function" {
			role = schema.Tool
		}
		msg := &schema.Message{
			Role:             role,
			Content:          m.Content,
			ToolCallID:       m.ToolCallID,
			ReasoningContent: m.ReasoningContent,
		}
		if role == schema.Assistant && len(m.ToolCalls) > 0 {
			msg.ToolCalls = make([]schema.ToolCall, 0, len(m.ToolCalls))
			for _, c := range m.ToolCalls {
				args, _ := json.Marshal(c.Arguments)
				if len(c.Arguments) == 0 {
					args = []byte(`{}`)
				}
				if extra != nil && len(c.ExtraContent) > 0 {
					extra.put(c.ID, c.ExtraContent)
				}
				tc := schema.ToolCall{
					ID:   c.ID,
					Type: "function",
					Function: schema.FunctionCall{
						Name:      c.Name,
						Arguments: string(args),
					},
				}
				if len(c.ExtraContent) > 0 {
					tc.Extra = map[string]any{"extra_content": json.RawMessage(c.ExtraContent)}
				}
				msg.ToolCalls = append(msg.ToolCalls, tc)
			}
		}
		out = append(out, msg)
	}
	return SeparateConsecutiveAssistantMessages(out)
}

// AssistantTurnSeparator is a structural user message inserted between
// consecutive assistant turns so OpenAI-compatible APIs never see two
// assistant messages in a row. It is not a canned continue nudge.
const AssistantTurnSeparator = "（接續）"

func SeparateConsecutiveAssistantMessages(msgs []*schema.Message) []*schema.Message {
	if len(msgs) == 0 {
		return msgs
	}
	out := make([]*schema.Message, 0, len(msgs)+4)
	for _, m := range msgs {
		if m == nil {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Role == schema.Assistant && m.Role == schema.Assistant {
			out = append(out, schema.UserMessage(AssistantTurnSeparator))
		}
		out = append(out, m)
	}
	if n := len(out); n > 0 && out[n-1].Role == schema.Assistant && len(out[n-1].ToolCalls) == 0 {
		out = append(out, schema.UserMessage(AssistantTurnSeparator))
	}
	return out
}

func schemaToTurnResult(msg *schema.Message, fallbackModel string, extra *extraStore) TurnResult {
	if msg == nil {
		return TurnResult{Model: fallbackModel}
	}
	calls := make([]CalledTool, 0, len(msg.ToolCalls))
	for i, tc := range msg.ToolCalls {
		id := strings.TrimSpace(tc.ID)
		if id == "" {
			id = fmt.Sprintf("call_%d", i+1)
		}
		ex := extra.get(id)
		if len(ex) == 0 && tc.Extra != nil {
			if raw, err := json.Marshal(tc.Extra["extra_content"]); err == nil {
				ex = raw
			}
		}
		calls = append(calls, CalledTool{
			ID:           id,
			Name:         strings.TrimSpace(tc.Function.Name),
			Arguments:    parseToolArgs(json.RawMessage(tc.Function.Arguments)),
			ExtraContent: ex,
		})
	}
	reason := ""
	if msg.ResponseMeta != nil {
		reason = strings.TrimSpace(msg.ResponseMeta.FinishReason)
	}
	return TurnResult{
		Content:          schemaMessageText(msg),
		ToolCalls:        calls,
		Model:            fallbackModel,
		ReasoningContent: msg.ReasoningContent,
		FinishReason:     reason,
	}
}

func schemaMessageText(m *schema.Message) string {
	if m == nil {
		return ""
	}
	if strings.TrimSpace(m.Content) != "" {
		return m.Content
	}
	var b strings.Builder
	for _, p := range m.AssistantGenMultiContent {
		if p.Type == schema.ChatMessagePartTypeText {
			b.WriteString(p.Text)
		}
	}
	if b.Len() > 0 {
		return b.String()
	}
	for _, p := range m.MultiContent {
		if p.Type == schema.ChatMessagePartTypeText {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

func schemaToTurnMessages(in []*schema.Message) []TurnMessage {
	out := make([]TurnMessage, 0, len(in))
	for _, m := range in {
		if m == nil {
			continue
		}
		tm := TurnMessage{
			Role:             string(m.Role),
			Content:          schemaMessageText(m),
			ToolCallID:       m.ToolCallID,
			ReasoningContent: m.ReasoningContent,
		}
		if len(m.ToolCalls) > 0 {
			tm.ToolCalls = make([]CalledTool, 0, len(m.ToolCalls))
			for i, tc := range m.ToolCalls {
				id := strings.TrimSpace(tc.ID)
				if id == "" {
					id = fmt.Sprintf("call_%d", i+1)
				}
				tm.ToolCalls = append(tm.ToolCalls, CalledTool{
					ID:        id,
					Name:      tc.Function.Name,
					Arguments: parseToolArgs(json.RawMessage(tc.Function.Arguments)),
				})
			}
		}
		out = append(out, tm)
	}
	return out
}

// chatTurnAdapter lets scripted tests implement ChatTurn while Eino ADK owns the ReAct loop.
type chatTurnAdapter struct {
	inner    ChatModel
	settings Settings
	tools    []*schema.ToolInfo
}

func NewChatTurnAdapter(inner ChatModel, settings Settings) model.ToolCallingChatModel {
	return &chatTurnAdapter{inner: inner, settings: settings}
}

func (m *chatTurnAdapter) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if m == nil || m.inner == nil {
		return nil, fmt.Errorf("no AI client")
	}
	common := model.GetCommonOptions(&model.Options{}, opts...)
	tools := m.tools
	if common.Tools != nil {
		tools = common.Tools
	}
	settings := m.settings
	if over := ReasoningEffortOverride(ctx); over != "" {
		settings.ReasoningEffort = over
	}
	turn, err := m.inner.ChatTurn(ctx, settings, schemaToTurnMessages(input), toolInfosToDefs(tools))
	if err != nil {
		if errors.Is(err, ErrEmptyTurn) {
			return &schema.Message{Role: schema.Assistant}, nil
		}
		return nil, err
	}
	msg := &schema.Message{
		Role:             schema.Assistant,
		Content:          turn.Content,
		ReasoningContent: turn.ReasoningContent,
	}
	if fr := strings.TrimSpace(turn.FinishReason); fr != "" {
		msg.ResponseMeta = &schema.ResponseMeta{FinishReason: fr}
	}
	if len(turn.ToolCalls) > 0 {
		msg.ToolCalls = make([]schema.ToolCall, 0, len(turn.ToolCalls))
		for _, c := range turn.ToolCalls {
			args, _ := json.Marshal(c.Arguments)
			if len(c.Arguments) == 0 {
				args = []byte(`{}`)
			}
			msg.ToolCalls = append(msg.ToolCalls, schema.ToolCall{
				ID:   c.ID,
				Type: "function",
				Function: schema.FunctionCall{
					Name:      c.Name,
					Arguments: string(args),
				},
			})
		}
	}
	return msg, nil
}

func (m *chatTurnAdapter) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func (m *chatTurnAdapter) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	cp := *m
	cp.tools = tools
	return &cp, nil
}
