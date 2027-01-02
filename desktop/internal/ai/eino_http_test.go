package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestInjectExtraContentFillsEmptyAssistantContent(t *testing.T) {
	store := newExtraStore()
	store.put("call_1", json.RawMessage(`{"google":{"thought_signature":"sig"}}`))
	raw := []byte(`{"model":"m","messages":[{"role":"assistant","tool_calls":[{"id":"call_1","type":"function","function":{"name":"webpob_read_build","arguments":"{}"}}]}]}`)
	out := injectExtraContent(raw, store)
	var req map[string]any
	if err := json.Unmarshal(out, &req); err != nil {
		t.Fatal(err)
	}
	msg, _ := req["messages"].([]any)[0].(map[string]any)
	if _, ok := msg["content"].(string); !ok {
		t.Fatalf("assistant content must be a string, got %T %v", msg["content"], msg["content"])
	}
	tc, _ := msg["tool_calls"].([]any)[0].(map[string]any)
	if tc["extra_content"] == nil {
		t.Fatal("must echo extra_content")
	}
}

func TestCaptureNormalizesIDAndObjectArguments(t *testing.T) {
	store := newExtraStore()
	raw := []byte(`{"choices":[{"message":{"tool_calls":[{"id":"1","type":"function","function":{"name":"webpob_new_build","arguments":{"request":"bd"}}}]}}]}`)
	out := captureExtraAndFlattenContent(raw, store)
	var root map[string]any
	if err := json.Unmarshal(out, &root); err != nil {
		t.Fatal(err)
	}
	if id, _ := root["id"].(string); id != "chatcmpl-local" {
		t.Fatalf("id=%v", root["id"])
	}
	msg := root["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)
	if content, _ := msg["content"].(string); content != "" {
		t.Fatalf("content=%v", msg["content"])
	}
	args, _ := msg["tool_calls"].([]any)[0].(map[string]any)["function"].(map[string]any)["arguments"].(string)
	if !strings.Contains(args, `"request"`) {
		t.Fatalf("arguments=%q", args)
	}
}

func TestTransientStatusCode500(t *testing.T) {
	err := &httpStatusError{code: 500, msg: "AI 服務回傳 HTTP 500：internal"}
	if !isTransientHTTPStatus(err) {
		t.Fatal("mapped 500 must retry")
	}
	raw := errorString("error, status code: 500, status: 500 Internal Server Error, message: internal")
	if !isTransientHTTPStatus(raw) {
		t.Fatal("go-openai 500 must retry")
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }

func TestSeparateConsecutiveAssistantMessages(t *testing.T) {
	got := SeparateConsecutiveAssistantMessages([]*schema.Message{
		schema.UserMessage("幫我配裝"),
		schema.AssistantMessage("先講機制。", nil),
		schema.AssistantMessage("再補防禦。", nil),
	})
	if len(got) != 5 {
		t.Fatalf("want user, assistant, user-sep, assistant, user-sep; got %d", len(got))
	}
	if got[2].Role != schema.User || got[2].Content != AssistantTurnSeparator {
		t.Fatalf("must insert a user separator, got %+v", got[2])
	}
	if got[4].Role != schema.User || got[4].Content != AssistantTurnSeparator {
		t.Fatalf("must not end on assistant, got %+v", got[4])
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Role == schema.Assistant && got[i].Role == schema.Assistant {
			t.Fatalf("consecutive assistants at %d", i)
		}
	}
}

func TestEinoOpenAIChatModelSendsReasoningContent(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    "chatcmpl-test",
			"model": "qwen4-35b-a3b-iq4r",
			"choices": []map[string]any{{
				"message": map[string]any{
					"role":    "assistant",
					"content": "ok",
				},
			}},
		})
	}))
	defer srv.Close()

	c := NewClient()
	cm, err := c.NewChatModel(context.Background(), Settings{
		Provider: "openai",
		BaseURL:  srv.URL + "/v1",
		APIKey:   "k",
		Model:    "qwen4-35b-a3b-iq4r",
	}, modelCallOpts{maxTokens: 64, temperature: 0.3})
	if err != nil {
		t.Fatal(err)
	}
	_, err = cm.Generate(context.Background(), []*schema.Message{
		schema.UserMessage("幫我配裝"),
		{
			Role:             schema.Assistant,
			Content:          "先看武器。",
			ReasoningContent: "keep this chain of thought for thinking mode",
		},
		schema.UserMessage("繼續"),
	})
	if err != nil {
		t.Fatal(err)
	}
	var req map[string]any
	if err := json.Unmarshal(gotBody, &req); err != nil {
		t.Fatalf("request json: %v body=%s", err, gotBody)
	}
	msgs, _ := req["messages"].([]any)
	found := false
	for _, item := range msgs {
		m, _ := item.(map[string]any)
		if m["role"] == "assistant" && m["reasoning_content"] == "keep this chain of thought for thinking mode" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Eino OpenAI ChatModel must send reasoning_content on preserved assistant turns, got %s", gotBody)
	}
	if _, ok := req["reasoning_effort"]; ok {
		t.Fatalf("empty ReasoningEffort must omit reasoning_effort, got %s", gotBody)
	}
}

func TestReasoningEffortInjectedWhenSetAndOmittedWhenEmpty(t *testing.T) {
	openaiPayload := []byte(`{"model":"qwen4-35b-a3b-iq4r","messages":[{"role":"user","content":"幫我配裝"}]}`)
	got := injectOutgoingJSON(openaiPayload, newExtraStore(), injectOutgoingOpts{
		flattenContentArrays: true,
		reasoningEffort:      "high",
	})
	var with map[string]any
	if err := json.Unmarshal(got, &with); err != nil {
		t.Fatal(err)
	}
	if with["reasoning_effort"] != "high" {
		t.Fatalf("set effort must inject reasoning_effort, got %#v", with["reasoning_effort"])
	}

	empty := injectOutgoingJSON(openaiPayload, newExtraStore(), injectOutgoingOpts{
		flattenContentArrays: true,
		reasoningEffort:      "",
	})
	var omitted map[string]any
	if err := json.Unmarshal(empty, &omitted); err != nil {
		t.Fatal(err)
	}
	if _, ok := omitted["reasoning_effort"]; ok {
		t.Fatalf("empty effort must omit reasoning_effort, got %s", empty)
	}

	var captured []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":      "chatcmpl-test",
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": "ok"}}},
		})
	}))
	defer srv.Close()
	c := NewClient()
	cm, err := c.NewChatModel(context.Background(), Settings{
		Provider:        "openai",
		BaseURL:         srv.URL + "/v1",
		APIKey:          "k",
		Model:           "qwen4-35b-a3b-iq4r",
		ReasoningEffort: "xhigh",
	}, modelCallOpts{maxTokens: 64, temperature: 0.3})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("幫我配裝")}); err != nil {
		t.Fatal(err)
	}
	var live map[string]any
	if err := json.Unmarshal(captured, &live); err != nil {
		t.Fatalf("live request json: %v body=%s", err, captured)
	}
	if live["reasoning_effort"] != "xhigh" {
		t.Fatalf("OpenAI /chat/completions must send reasoning_effort=xhigh, got %s", captured)
	}

	captured = nil
	lowCtx := WithReasoningEffortOverride(context.Background(), "low")
	if _, err := cm.Generate(lowCtx, []*schema.Message{schema.UserMessage("幫我配裝")}); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(captured, &live); err != nil {
		t.Fatalf("override request json: %v body=%s", err, captured)
	}
	if live["reasoning_effort"] != "low" {
		t.Fatalf("context override must send reasoning_effort=low for this request only, got %s", captured)
	}

	captured = nil
	if _, err := cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("幫我配裝")}); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(captured, &live); err != nil {
		t.Fatalf("follow-up request json: %v body=%s", err, captured)
	}
	if live["reasoning_effort"] != "xhigh" {
		t.Fatalf("later turns must keep saved xhigh, got %s", captured)
	}
}

func TestInjectPreservesAnthropicMessageContentBlocks(t *testing.T) {
	payload := []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"plan the build"},{"type":"tool_use","id":"toolu_1","name":"webpob_read_build","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"ok"}]}]}`)
	req, err := http.NewRequest(http.MethodPost, "https://api.anthropic.com/v1/messages", strings.NewReader(string(payload)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("x-api-key", "k")
	req.Header.Set("Content-Type", "application/json")

	cap := &captureRoundTripper{}
	tr := &einoTransport{base: cap, extra: newExtraStore(), reasoningEffort: "high"}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	var got map[string]any
	if err := json.Unmarshal(cap.body, &got); err != nil {
		t.Fatalf("anthropic body: %v %s", err, cap.body)
	}
	if _, ok := got["reasoning_effort"]; ok {
		t.Fatalf("Anthropic /v1/messages must not get reasoning_effort, got %s", cap.body)
	}
	msgs, _ := got["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages=%d want 2, body=%s", len(msgs), cap.body)
	}
	asst, _ := msgs[0].(map[string]any)
	content, ok := asst["content"].([]any)
	if !ok || len(content) != 2 {
		t.Fatalf("assistant content must stay a block array, got %T %#v", asst["content"], asst["content"])
	}
	think, _ := content[0].(map[string]any)
	if think["type"] != "thinking" || think["thinking"] != "plan the build" {
		t.Fatalf("thinking block corrupted: %#v", think)
	}
	use, _ := content[1].(map[string]any)
	if use["type"] != "tool_use" || use["name"] != "webpob_read_build" {
		t.Fatalf("tool_use block corrupted: %#v", use)
	}
	user, _ := msgs[1].(map[string]any)
	uc, ok := user["content"].([]any)
	if !ok || len(uc) != 1 {
		t.Fatalf("tool_result content must stay a block array, got %T %#v", user["content"], user["content"])
	}
	trBlock, _ := uc[0].(map[string]any)
	if trBlock["type"] != "tool_result" {
		t.Fatalf("tool_result block corrupted: %#v", trBlock)
	}

	openaiArr := []byte(`{"model":"m","messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}]}`)
	flat := injectOutgoingJSON(openaiArr, newExtraStore(), injectOutgoingOpts{flattenContentArrays: true})
	var oai map[string]any
	if err := json.Unmarshal(flat, &oai); err != nil {
		t.Fatal(err)
	}
	om, _ := oai["messages"].([]any)[0].(map[string]any)
	if om["content"] != "hi" {
		t.Fatalf("OpenAI array content must still flatten to string, got %#v", om["content"])
	}
}

type captureRoundTripper struct {
	body []byte
}

func (c *captureRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req != nil && req.Body != nil {
		c.body, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
	}
	return &http.Response{
		StatusCode: 200,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"id":"msg_1","type":"message","role":"assistant","content":[]}`)),
	}, nil
}

func TestInjectOutgoingJSONAppliesQwenThinkingAntiRepetitionDefaults(t *testing.T) {
	payload := []byte(`{"model":"qwen4-35b-a3b-iq4r","temperature":0.3,"messages":[{"role":"user","content":"hi"}]}`)
	out := injectOutgoingJSON(payload, newExtraStore(), injectOutgoingOpts{
		flattenContentArrays: true,
		reasoningEffort:      "high",
	})
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got["reasoning_effort"] != "high" {
		t.Fatalf("reasoning_effort=%#v want high", got["reasoning_effort"])
	}
	if got["temperature"] != 0.6 {
		t.Fatalf("qwen thinking temperature=%#v want 0.6", got["temperature"])
	}
	if got["top_p"] != 0.95 {
		t.Fatalf("qwen thinking top_p=%#v want 0.95", got["top_p"])
	}
	if got["presence_penalty"] != 1.5 {
		t.Fatalf("qwen thinking presence_penalty=%#v want 1.5", got["presence_penalty"])
	}

	// Non-thinking (effort=none) or non-Qwen models must not get Qwen defaults.
	noneOut := injectOutgoingJSON(payload, newExtraStore(), injectOutgoingOpts{
		flattenContentArrays: true,
		reasoningEffort:      "none",
	})
	var noneGot map[string]any
	if err := json.Unmarshal(noneOut, &noneGot); err != nil {
		t.Fatal(err)
	}
	if noneGot["temperature"] != 0.3 {
		t.Fatalf("effort=none temperature=%#v want 0.3", noneGot["temperature"])
	}
	if _, ok := noneGot["presence_penalty"]; ok {
		t.Fatalf("effort=none must not inject presence_penalty, got %#v", noneGot["presence_penalty"])
	}

	nonQwen := []byte(`{"model":"gpt-4o","temperature":0.3,"messages":[{"role":"user","content":"hi"}]}`)
	otherOut := injectOutgoingJSON(nonQwen, newExtraStore(), injectOutgoingOpts{
		flattenContentArrays: true,
		reasoningEffort:      "high",
	})
	var otherGot map[string]any
	if err := json.Unmarshal(otherOut, &otherGot); err != nil {
		t.Fatal(err)
	}
	if otherGot["temperature"] != 0.3 {
		t.Fatalf("non-Qwen temperature=%#v want 0.3", otherGot["temperature"])
	}
	if _, ok := otherGot["presence_penalty"]; ok {
		t.Fatalf("non-Qwen must not inject presence_penalty, got %#v", otherGot["presence_penalty"])
	}
}

func TestSamplingOverrideInjectsOneShotFieldsOnOpenAIOnly(t *testing.T) {
	temp, topP, pp := 0.75, 0.95, 1.5
	ctx := WithSamplingOverride(WithReasoningEffortOverride(context.Background(), "none"), SamplingOverride{
		Temperature:     &temp,
		TopP:            &topP,
		PresencePenalty: &pp,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1:8080/v1/chat/completions", strings.NewReader(`{"model":"qwen4-35b-a3b-iq4r","temperature":0.3,"messages":[{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	cap := &captureRoundTripper{}
	tr := &einoTransport{base: cap, extra: newExtraStore(), reasoningEffort: "high"}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	var got map[string]any
	if err := json.Unmarshal(cap.body, &got); err != nil {
		t.Fatal(err)
	}
	if got["reasoning_effort"] != "none" || got["temperature"] != 0.75 || got["top_p"] != 0.95 || got["presence_penalty"] != 1.5 {
		t.Fatalf("sampling override not applied: %s", cap.body)
	}
}
