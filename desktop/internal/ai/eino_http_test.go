package ai

import (
	"encoding/json"
	"strings"
	"testing"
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
