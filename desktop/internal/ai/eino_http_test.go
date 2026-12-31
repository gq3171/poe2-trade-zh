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
}
