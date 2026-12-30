package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrEmptyTurn is a successful HTTP response with neither assistant text nor tool calls.
var ErrEmptyTurn = errors.New("AI 服務未回傳內容或工具調用")

// chatTurnRetryWait is the pause before one replay of a transient 5xx.
// Tests set this to 0.
var chatTurnRetryWait = 400 * time.Millisecond

// ChatModel is an LLM that can call tools and then speak a reply.
type ChatModel interface {
	ChatTurn(ctx context.Context, s Settings, messages []TurnMessage, tools []ToolDef) (TurnResult, error)
}

// ToolDef is one function the model may call (OpenAI-compatible tools).
type ToolDef struct {
	Name        string
	Description string
	Parameters  map[string]any
}

// CalledTool is one tool invocation from the model.
type CalledTool struct {
	ID           string
	Name         string
	Arguments    map[string]any
	ExtraContent json.RawMessage // echo extra_content (e.g. Gemini thought_signature) only if this provider returned it
}

// TurnMessage is one role in the tool-calling conversation.
type TurnMessage struct {
	Role             string
	Content          string
	ToolCallID       string
	ToolCalls        []CalledTool
	ReasoningContent string // echo reasoning_content only if this provider returned it
}

// TurnResult is one model step: either tool calls or a spoken reply.
type TurnResult struct {
	Content          string
	ToolCalls        []CalledTool
	Model            string
	ReasoningContent string
}

// Configured reports whether these settings are enough to invoke an LLM.
// Local Ollama may omit an API key; remote providers may not.
func (s Settings) Configured() bool {
	if strings.TrimSpace(s.BaseURL) == "" || strings.TrimSpace(s.Model) == "" {
		return false
	}
	if isLocalEndpoint(s.Provider, s.BaseURL) {
		return true
	}
	return strings.TrimSpace(s.APIKey) != ""
}

var _ ChatModel = (*Client)(nil)

// ChatTurn sends the conversation and tool list to the configured model.
// The caller executes any tool calls and feeds results back in a later turn.
func (c *Client) ChatTurn(ctx context.Context, s Settings, messages []TurnMessage, tools []ToolDef) (TurnResult, error) {
	if c == nil {
		return TurnResult{}, fmt.Errorf("no AI client")
	}
	maxTok := 4096
	if len(tools) > 0 {
		maxTok = 8192
	}
	req := chatRequest{
		Model:       s.Model,
		Messages:    encodeTurnMessages(messages),
		MaxTokens:   maxTok,
		Temperature: 0.3,
	}
	if len(tools) > 0 {
		req.Tools = encodeToolDefs(tools)
		req.ToolChoice = "auto"
	}
	msg, model, _, err := c.chatOnce(ctx, s, req)
	if err != nil && isTransientHTTPStatus(err) {
		if waitErr := sleepCtx(ctx, chatTurnRetryWait); waitErr == nil {
			msg, model, _, err = c.chatOnce(ctx, s, req)
		}
	}
	if err != nil {
		return TurnResult{}, err
	}
	calls := decodeToolCalls(msg.ToolCalls)
	if strings.TrimSpace(msg.Content) == "" && len(calls) == 0 {
		return TurnResult{}, ErrEmptyTurn
	}
	return TurnResult{
		Content:          msg.Content,
		ToolCalls:        calls,
		Model:            model,
		ReasoningContent: msg.ReasoningContent,
	}, nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func encodeToolDefs(tools []ToolDef) []chatToolDef {
	out := make([]chatToolDef, 0, len(tools))
	for _, t := range tools {
		params := t.Parameters
		if params == nil {
			params = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		def := chatToolDef{Type: "function"}
		def.Function.Name = t.Name
		def.Function.Description = t.Description
		def.Function.Parameters = params
		out = append(out, def)
	}
	return out
}

func encodeTurnMessages(messages []TurnMessage) []chatMessage {
	out := make([]chatMessage, 0, len(messages))
	for _, m := range messages {
		role := strings.TrimSpace(m.Role)
		if role == "function" {
			role = "tool"
		}
		cm := chatMessage{
			Role:    role,
			Content: m.Content,
		}
		if role == "assistant" {
			cm.ReasoningContent = m.ReasoningContent
		}
		if role == "tool" {
			cm.ToolCallID = strings.TrimSpace(m.ToolCallID)
		}
		if role == "assistant" && len(m.ToolCalls) > 0 {
			cm.ToolCalls = encodeCalledTools(m.ToolCalls)
		}
		out = append(out, cm)
	}
	return out
}

func encodeCalledTools(calls []CalledTool) []chatToolCall {
	out := make([]chatToolCall, 0, len(calls))
	for _, c := range calls {
		tc := chatToolCall{ID: c.ID, Type: "function"}
		tc.Function.Name = c.Name
		tc.Function.Arguments = encodeFunctionArguments(c.Arguments)
		if extra := bytes.TrimSpace(c.ExtraContent); len(extra) > 0 && string(extra) != "null" {
			tc.ExtraContent = extra
		}
		out = append(out, tc)
	}
	return out
}

// encodeFunctionArguments is the OpenAI Chat Completions wire form of
// tool_calls[].function.arguments: a JSON string whose value is the argument
// object, or "{}" when empty. DeepSeek, OpenAI, xAI, Gemini's OpenAI-compatible
// endpoint, OpenRouter, DashScope Qwen, Zhipu GLM, Ollama /v1, and other
// OpenAI-compatible bases all deserialize this field as a string, not a map.
func encodeFunctionArguments(args map[string]any) json.RawMessage {
	obj, err := json.Marshal(args)
	if err != nil || len(args) == 0 {
		obj = []byte(`{}`)
	}
	quoted, err := json.Marshal(string(obj))
	if err != nil {
		return json.RawMessage(`"{}"`)
	}
	return quoted
}

func decodeToolCalls(raw []chatToolCall) []CalledTool {
	out := make([]CalledTool, 0, len(raw))
	for i, c := range raw {
		id := strings.TrimSpace(c.ID)
		if id == "" {
			id = fmt.Sprintf("call_%d", i+1)
		}
		extra := bytes.TrimSpace(c.ExtraContent)
		if string(extra) == "null" {
			extra = nil
		}
		out = append(out, CalledTool{
			ID:           id,
			Name:         strings.TrimSpace(c.Function.Name),
			Arguments:    parseToolArgs(c.Function.Arguments),
			ExtraContent: extra,
		})
	}
	return out
}

func parseToolArgs(raw json.RawMessage) map[string]any {
	out := map[string]any{}
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || string(b) == "null" {
		return out
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return out
		}
		b = bytes.TrimSpace([]byte(s))
		if len(b) == 0 {
			return out
		}
	}
	if err := json.Unmarshal(b, &out); err != nil {
		raw := string(b)
		if len(raw) > 400 {
			raw = raw[:400]
		}
		return map[string]any{"_parseError": err.Error(), "_raw": raw}
	}
	if out == nil {
		return map[string]any{}
	}
	return out
}
