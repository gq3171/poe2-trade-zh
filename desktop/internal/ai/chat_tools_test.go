package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestChatTurnSendsToolsAndParsesCalls(t *testing.T) {
	var gotTools bool
	var gotToolChoice string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if _, ok := body["tools"]; ok {
			gotTools = true
		}
		gotToolChoice, _ = body["tool_choice"].(string)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "mock-tools",
			"choices": []map[string]any{
				{"message": map[string]any{
					"role":    "assistant",
					"content": "",
					"tool_calls": []map[string]any{
						{
							"id":   "call_refresh",
							"type": "function",
							"function": map[string]any{
								"name":      "webpob_refresh_build",
								"arguments": `{}`,
							},
						},
					},
				}},
			},
		})
	}))
	defer srv.Close()

	c := NewClient()
	res, err := c.ChatTurn(context.Background(), Settings{
		Provider: "custom",
		BaseURL:  srv.URL + "/v1",
		APIKey:   "k",
		Model:    "mock-tools",
	}, []TurnMessage{
		{Role: "system", Content: "use tools"},
		{Role: "user", Content: "我想做一套炸裂的bd"},
	}, []ToolDef{{
		Name:        "webpob_refresh_build",
		Description: "refresh",
		Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !gotTools {
		t.Fatalf("request must include tools, choice=%q", gotToolChoice)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Name != "webpob_refresh_build" {
		t.Fatalf("tool calls %+v", res.ToolCalls)
	}
	if res.ToolCalls[0].ID != "call_refresh" {
		t.Fatalf("id=%q", res.ToolCalls[0].ID)
	}
}

func TestEncodeCalledToolsArgumentsAreJSONStrings(t *testing.T) {
	raw, err := json.Marshal(encodeCalledTools([]CalledTool{
		{ID: "call_read", Name: "webpob_read_build"},
		{ID: "call_new", Name: "webpob_new_build", Arguments: map[string]any{"request": "bd"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 2 {
		t.Fatalf("calls=%d", len(decoded))
	}
	empty, ok := decoded[0]["function"].(map[string]any)["arguments"].(string)
	if !ok || empty != "{}" {
		t.Fatalf("empty arguments must be JSON string %q, got %T %v", "{}", decoded[0]["function"].(map[string]any)["arguments"], decoded[0]["function"].(map[string]any)["arguments"])
	}
	filled, ok := decoded[1]["function"].(map[string]any)["arguments"].(string)
	if !ok {
		t.Fatalf("non-empty arguments must be a JSON string, got %T %v", decoded[1]["function"].(map[string]any)["arguments"], decoded[1]["function"].(map[string]any)["arguments"])
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(filled), &obj); err != nil || obj["request"] != "bd" {
		t.Fatalf("arguments string %q: %v %+v", filled, err, obj)
	}
}

func TestEncodedFollowUpMatchesOpenAICompatibleProviders(t *testing.T) {
	providers := []Settings{
		{Provider: "openai", Model: "gpt-4o-mini"},
		{Provider: "xai", Model: "grok-3-mini"},
		{Provider: "gemini", Model: "gemini-2.5-flash"},
		{Provider: "openrouter", Model: "openai/gpt-4o-mini"},
		{Provider: "qwen", Model: "qwen-plus"},
		{Provider: "glm", Model: "glm-4-flash"},
		{Provider: "ollama", Model: "qwen2.5:7b"},
		{Provider: "custom", Model: "any"},
	}
	msgs := []TurnMessage{
		{Role: "system", Content: "use tools"},
		{Role: "user", Content: "帮我配个炸裂的BD吧，要求等级最高99级"},
		{Role: "assistant", ToolCalls: []CalledTool{
			{ID: "call_read", Name: "webpob_read_build", Arguments: map[string]any{}},
			{ID: "call_new", Name: "webpob_new_build", Arguments: map[string]any{"request": "bd", "level": 99}},
		}},
		{Role: "tool", ToolCallID: "call_read", Content: `{"ok":true}`},
		{Role: "tool", ToolCallID: "call_new", Content: `{"ok":true}`},
	}
	tools := []ToolDef{
		{Name: "webpob_read_build", Parameters: map[string]any{"type": "object", "properties": map[string]any{}}},
		{Name: "webpob_new_build", Parameters: map[string]any{"type": "object"}},
	}
	for _, s := range providers {
		t.Run(s.Provider, func(t *testing.T) {
			req := captureChatTurnBody(t, s, msgs, tools)
			assertOpenAICompatibleChatBody(t, req)
		})
	}
}

func TestParseToolArgsAcceptsStringAndObject(t *testing.T) {
	cases := []struct {
		name string
		raw  json.RawMessage
		want string
	}{
		{name: "object", raw: json.RawMessage(`{"request":"bd"}`), want: "bd"},
		{name: "string", raw: json.RawMessage(`"{\"request\":\"bd\"}"`), want: "bd"},
		{name: "empty-object", raw: json.RawMessage(`{}`), want: ""},
		{name: "empty-string", raw: json.RawMessage(`"{}"`), want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseToolArgs(tc.raw)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("got %+v", got)
				}
				return
			}
			if got["request"] != tc.want {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func captureChatTurnBody(t *testing.T, s Settings, messages []TurnMessage, tools []ToolDef) map[string]any {
	t.Helper()
	var got json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": "已讀目前配裝。"}}},
		})
	}))
	defer srv.Close()
	s.BaseURL = srv.URL + "/v1"
	if s.Provider != "ollama" && strings.TrimSpace(s.APIKey) == "" {
		s.APIKey = "k"
	}
	if _, err := NewClient().ChatTurn(context.Background(), s, messages, tools); err != nil {
		t.Fatal(err)
	}
	var req map[string]any
	if err := json.Unmarshal(got, &req); err != nil {
		t.Fatal(err)
	}
	return req
}

func assertOpenAICompatibleChatBody(t *testing.T, req map[string]any) {
	t.Helper()
	allowedTop := map[string]struct{}{
		"model": {}, "messages": {}, "tools": {}, "tool_choice": {}, "max_tokens": {}, "temperature": {},
	}
	for k := range req {
		if _, ok := allowedTop[k]; !ok {
			t.Errorf("unexpected top-level field %q (do not send provider-specific fields)", k)
		}
	}
	msgs, _ := req["messages"].([]any)
	if len(msgs) < 5 {
		t.Fatalf("messages=%d", len(msgs))
	}
	for i, raw := range msgs {
		m, _ := raw.(map[string]any)
		for k := range m {
			switch k {
			case "role", "content", "tool_calls", "tool_call_id", "reasoning_content":
			default:
				t.Errorf("messages[%d] unexpected field %q", i, k)
			}
		}
		if _, ok := m["content"].(string); !ok {
			t.Errorf("messages[%d] content must be a string, got %T %v", i, m["content"], m["content"])
		}
		if _, ok := m["reasoning_content"]; ok {
			t.Errorf("messages[%d] must not send reasoning_content unless this provider returned it", i)
		}
		role, _ := m["role"].(string)
		if role == "tool" {
			id, _ := m["tool_call_id"].(string)
			if strings.TrimSpace(id) == "" {
				t.Errorf("messages[%d] tool result missing tool_call_id", i)
			}
			if _, has := m["tool_calls"]; has {
				t.Errorf("messages[%d] tool result must not include tool_calls", i)
			}
		}
	}
	asst, _ := msgs[2].(map[string]any)
	calls, _ := asst["tool_calls"].([]any)
	if len(calls) != 2 {
		t.Fatalf("assistant tool_calls=%d", len(calls))
	}
	for j, raw := range calls {
		tc, _ := raw.(map[string]any)
		if _, ok := tc["extra_content"]; ok {
			t.Errorf("tool_calls[%d] extra_content must not be sent unless this provider returned it", j)
		}
	}
	emptyArgs := functionArgumentsOf(t, calls[0])
	if emptyArgs != "{}" {
		t.Fatalf("empty arguments must encode as %q, got %T %v", "{}", emptyArgs, emptyArgs)
	}
	filledArgs := functionArgumentsOf(t, calls[1])
	var obj map[string]any
	if err := json.Unmarshal([]byte(filledArgs), &obj); err != nil {
		t.Fatalf("non-empty arguments %q: %v", filledArgs, err)
	}
	if obj["request"] != "bd" {
		t.Fatalf("filled arguments %+v", obj)
	}
}

func functionArgumentsOf(t *testing.T, raw any) string {
	t.Helper()
	tc, _ := raw.(map[string]any)
	fn, _ := tc["function"].(map[string]any)
	args, ok := fn["arguments"].(string)
	if !ok {
		t.Fatalf("function.arguments must be a JSON string, got %T %v", fn["arguments"], fn["arguments"])
	}
	return args
}

func TestChatTurnParsesStringAndObjectArguments(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{
					"tool_calls": []map[string]any{
						{"id": "1", "type": "function", "function": map[string]any{
							"name":      "webpob_new_build",
							"arguments": map[string]any{"request": "我想做一套炸裂的bd"},
						}},
					},
				}},
			},
		})
	}))
	defer srv.Close()

	res, err := NewClient().ChatTurn(context.Background(), Settings{
		Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m",
	}, []TurnMessage{{Role: "user", Content: "bd"}}, []ToolDef{{Name: "webpob_new_build", Parameters: map[string]any{"type": "object"}}})
	if err != nil {
		t.Fatal(err)
	}
	if res.ToolCalls[0].Arguments["request"] != "我想做一套炸裂的bd" {
		t.Fatalf("args %+v", res.ToolCalls[0].Arguments)
	}
}

func TestSettingsConfiguredRequiresKeyForRemote(t *testing.T) {
	empty := Settings{Provider: "openai", BaseURL: "https://api.openai.com/v1", Model: "gpt"}
	if empty.Configured() {
		t.Fatal("remote without key must not be configured")
	}
	empty.APIKey = "k"
	if !empty.Configured() {
		t.Fatal("remote with key is configured")
	}
	local := Settings{Provider: "ollama", BaseURL: "http://127.0.0.1:11434/v1", Model: "qwen"}
	if !local.Configured() {
		t.Fatal("ollama may omit a key")
	}
	qianfan := Settings{Provider: "qianfan", Model: "ernie-4.0-8k", AccessKey: "ak", SecretKey: "sk"}
	if !qianfan.Configured() {
		t.Fatal("qianfan with access/secret and no base URL is configured")
	}
	claude := Settings{Provider: "claude", Model: "claude-sonnet-4-5", APIKey: "k"}
	if !claude.Configured() {
		t.Fatal("claude with API key and no base URL is configured")
	}
	bedrock := Settings{Provider: "claude-bedrock", Model: "anthropic.claude-sonnet-4-5-20250929-v1:0", AccessKey: "ak", SecretKey: "sk"}
	if !bedrock.Configured() {
		t.Fatal("bedrock with AWS keys is configured")
	}
	vertex := Settings{Provider: "claude-vertex", Model: "claude-sonnet-4-5@20250929", VertexProject: "proj"}
	if !vertex.Configured() {
		t.Fatal("vertex with project is configured")
	}
	deepseek := Settings{Provider: "deepseek", BaseURL: "https://api.deepseek.com/v1", APIKey: "k", Model: "deepseek-chat"}
	if !deepseek.Configured() {
		t.Fatal("saved deepseek config must keep working")
	}
}

func TestFollowUpEchoesOnlyReturnedProviderFields(t *testing.T) {
	n := 0
	var followUp json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{
					"role":              "assistant",
					"content":           "",
					"reasoning_content": "thinking-ds",
					"tool_calls": []map[string]any{{
						"id":            "call_1",
						"type":          "function",
						"extra_content": map[string]any{"google": map[string]any{"thought_signature": "sig-gemini"}},
						"function":      map[string]any{"name": "webpob_read_build", "arguments": `{}`},
					}},
				}}},
			})
			return
		}
		followUp = body
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": "已讀。"}}},
		})
	}))
	defer srv.Close()
	c := NewClient()
	s := Settings{Provider: "gemini", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "gemini-2.5-flash"}
	first, err := c.ChatTurn(context.Background(), s, []TurnMessage{{Role: "user", Content: "bd"}}, []ToolDef{{Name: "webpob_read_build", Parameters: map[string]any{"type": "object"}}})
	if err != nil {
		t.Fatal(err)
	}
	if first.ReasoningContent != "thinking-ds" {
		t.Fatalf("must capture reasoning_content, got %q", first.ReasoningContent)
	}
	if string(first.ToolCalls[0].ExtraContent) == "" || !strings.Contains(string(first.ToolCalls[0].ExtraContent), "thought_signature") {
		t.Fatalf("must capture extra_content, got %s", first.ToolCalls[0].ExtraContent)
	}
	_, err = c.ChatTurn(context.Background(), s, []TurnMessage{
		{Role: "user", Content: "bd"},
		{Role: "assistant", Content: first.Content, ToolCalls: first.ToolCalls, ReasoningContent: first.ReasoningContent},
		{Role: "tool", ToolCallID: first.ToolCalls[0].ID, Content: `{"ok":true}`},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var req map[string]any
	if err := json.Unmarshal(followUp, &req); err != nil {
		t.Fatal(err)
	}
	asst, _ := req["messages"].([]any)[1].(map[string]any)
	if asst["reasoning_content"] != "thinking-ds" {
		t.Fatalf("must echo reasoning_content only because this turn returned it, got %v", asst["reasoning_content"])
	}
	tc, _ := asst["tool_calls"].([]any)[0].(map[string]any)
	rawExtra, _ := json.Marshal(tc["extra_content"])
	if !strings.Contains(string(rawExtra), "sig-gemini") {
		t.Fatalf("must echo extra_content thought_signature, got %s", rawExtra)
	}
}

func TestChatTurnRejectsEmptyMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": ""}}},
		})
	}))
	defer srv.Close()
	_, err := NewClient().ChatTurn(context.Background(), Settings{
		Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m",
	}, []TurnMessage{{Role: "user", Content: "hi"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "未回傳") {
		t.Fatalf("err=%v", err)
	}
}

func TestChatTurnRetriesTransientHTTP500(t *testing.T) {
	prev := chatTurnRetryWait
	chatTurnRetryWait = 0
	defer func() { chatTurnRetryWait = prev }()

	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"message":"internal"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "mock",
			"choices": []map[string]any{
				{"message": map[string]any{"role": "assistant", "content": "我認為該用女術者。"}},
			},
		})
	}))
	defer srv.Close()

	res, err := NewClient().ChatTurn(context.Background(), Settings{
		Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m",
	}, []TurnMessage{{Role: "user", Content: "帮我配个炸裂的BD吧，要求等级最高99级"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n.Load() != 2 {
		t.Fatalf("transient 500 must retry once, calls=%d", n.Load())
	}
	if !strings.Contains(res.Content, "我認為") {
		t.Fatalf("retry must return the 200 body: %q", res.Content)
	}
}

func TestChatTurnDoesNotRetryHTTP401(t *testing.T) {
	prev := chatTurnRetryWait
	chatTurnRetryWait = 0
	defer func() { chatTurnRetryWait = prev }()

	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
	}))
	defer srv.Close()

	_, err := NewClient().ChatTurn(context.Background(), Settings{
		Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m",
	}, []TurnMessage{{Role: "user", Content: "hi"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err=%v", err)
	}
	if n.Load() != 1 {
		t.Fatalf("401 must not retry, calls=%d", n.Load())
	}
}

func TestChatTurnDecodesArrayAndNullContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"model":"mock",
			"choices":[{"message":{"role":"assistant","content":[{"type":"text","text":"我認為該用女術者，"},{"type":"text","text":"主技能電弧。"}]}}]
		}`))
	}))
	defer srv.Close()
	res, err := NewClient().ChatTurn(context.Background(), Settings{
		Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m",
	}, []TurnMessage{{Role: "user", Content: "bd"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "我認為該用女術者，主技能電弧。" {
		t.Fatalf("array content=%q", res.Content)
	}

	nullTools := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"1","type":"function","function":{"name":"webpob_read_build","arguments":"{}"}}]}}]
		}`))
	}))
	defer nullTools.Close()
	res, err = NewClient().ChatTurn(context.Background(), Settings{
		Provider: "custom", BaseURL: nullTools.URL + "/v1", APIKey: "k", Model: "m",
	}, []TurnMessage{{Role: "user", Content: "bd"}}, []ToolDef{{Name: "webpob_read_build", Parameters: map[string]any{"type": "object"}}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "" || len(res.ToolCalls) != 1 || res.ToolCalls[0].Name != "webpob_read_build" {
		t.Fatalf("null content with tools: %+v", res)
	}
}

func TestChatTurnTokenBudgetXHigh(t *testing.T) {
	if got := ChatTurnTokenBudget(Settings{}); got != ChatTurnMaxTokens {
		t.Fatalf("default ChatTurnTokenBudget=%d want %d", got, ChatTurnMaxTokens)
	}
	if got := ChatTurnTokenBudget(Settings{ReasoningEffort: "high"}); got != ChatTurnMaxTokensXHigh {
		t.Fatalf("high ChatTurnTokenBudget=%d want %d", got, ChatTurnMaxTokensXHigh)
	}
	if got := ChatTurnTokenBudget(Settings{ReasoningEffort: " HIGH "}); got != ChatTurnMaxTokensXHigh {
		t.Fatalf("HIGH ChatTurnTokenBudget=%d want %d", got, ChatTurnMaxTokensXHigh)
	}
	if got := ChatTurnTokenBudget(Settings{ReasoningEffort: "xhigh"}); got != ChatTurnMaxTokensXHigh {
		t.Fatalf("xhigh ChatTurnTokenBudget=%d want %d", got, ChatTurnMaxTokensXHigh)
	}
	if got := ChatTurnTokenBudget(Settings{ReasoningEffort: " XHIGH "}); got != ChatTurnMaxTokensXHigh {
		t.Fatalf("XHIGH ChatTurnTokenBudget=%d want %d", got, ChatTurnMaxTokensXHigh)
	}
}

func TestChatTurnUsesHigherMaxTokensWithTools(t *testing.T) {
	withTools := captureChatTurnBody(t, Settings{Provider: "custom", Model: "m"}, []TurnMessage{
		{Role: "user", Content: "bd"},
	}, []ToolDef{{
		Name:        "webpob_set_blueprint",
		Description: "blueprint",
		Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
	}})
	n, _ := withTools["max_tokens"].(float64)
	if int(n) != ChatTurnMaxTokens {
		t.Fatalf("tool turns must leave room for reasoning plus tool calls, max_tokens=%v want %d", withTools["max_tokens"], ChatTurnMaxTokens)
	}
	high := captureChatTurnBody(t, Settings{Provider: "custom", Model: "m", ReasoningEffort: "high"}, []TurnMessage{
		{Role: "user", Content: "bd"},
	}, []ToolDef{{
		Name:        "webpob_set_blueprint",
		Description: "blueprint",
		Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
	}})
	hn, _ := high["max_tokens"].(float64)
	if int(hn) != ChatTurnMaxTokensXHigh {
		t.Fatalf("high tool turns must raise max_tokens=%v want %d", high["max_tokens"], ChatTurnMaxTokensXHigh)
	}
	xhigh := captureChatTurnBody(t, Settings{Provider: "custom", Model: "m", ReasoningEffort: "xhigh"}, []TurnMessage{
		{Role: "user", Content: "bd"},
	}, []ToolDef{{
		Name:        "webpob_set_blueprint",
		Description: "blueprint",
		Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
	}})
	xn, _ := xhigh["max_tokens"].(float64)
	if int(xn) != ChatTurnMaxTokensXHigh {
		t.Fatalf("xhigh tool turns must raise max_tokens=%v want %d", xhigh["max_tokens"], ChatTurnMaxTokensXHigh)
	}
	without := captureChatTurnBody(t, Settings{Provider: "custom", Model: "m", ReasoningEffort: "xhigh"}, []TurnMessage{
		{Role: "user", Content: "bd"},
	}, nil)
	speak, _ := without["max_tokens"].(float64)
	if int(speak) != SpeakMaxTokens {
		t.Fatalf("speak turns must leave room for wrap-up after reasoning, max_tokens=%v want %d", without["max_tokens"], SpeakMaxTokens)
	}
}

func TestToolCallingModelUsesReasoningMaxTokens(t *testing.T) {
	var got json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": "已讀目前配裝。"}}},
		})
	}))
	defer srv.Close()
	cm, err := ToolCallingModel(context.Background(), NewClient(), Settings{
		Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("bd")}); err != nil {
		t.Fatal(err)
	}
	var req map[string]any
	if err := json.Unmarshal(got, &req); err != nil {
		t.Fatal(err)
	}
	n, _ := req["max_tokens"].(float64)
	if int(n) != ChatTurnMaxTokens {
		t.Fatalf("ReAct turns must leave room for reasoning plus tool calls, max_tokens=%v want %d", req["max_tokens"], ChatTurnMaxTokens)
	}

	got = nil
	cm, err = ToolCallingModel(context.Background(), NewClient(), Settings{
		Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m", ReasoningEffort: "xhigh",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("bd")}); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got, &req); err != nil {
		t.Fatal(err)
	}
	n, _ = req["max_tokens"].(float64)
	if int(n) != ChatTurnMaxTokensXHigh {
		t.Fatalf("xhigh ReAct turns must raise max_tokens=%v want %d", req["max_tokens"], ChatTurnMaxTokensXHigh)
	}

	got = nil
	cm, err = ToolCallingModel(context.Background(), NewClient(), Settings{
		Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m", ReasoningEffort: "high",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("bd")}); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got, &req); err != nil {
		t.Fatal(err)
	}
	n, _ = req["max_tokens"].(float64)
	if int(n) != ChatTurnMaxTokensXHigh {
		t.Fatalf("high ReAct turns must raise max_tokens=%v want %d", req["max_tokens"], ChatTurnMaxTokensXHigh)
	}
}
