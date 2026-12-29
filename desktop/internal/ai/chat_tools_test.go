package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	if !gotTools || gotToolChoice != "auto" {
		t.Fatalf("request must include tools auto, tools=%v choice=%q", gotTools, gotToolChoice)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Name != "webpob_refresh_build" {
		t.Fatalf("tool calls %+v", res.ToolCalls)
	}
	if res.ToolCalls[0].ID != "call_refresh" {
		t.Fatalf("id=%q", res.ToolCalls[0].ID)
	}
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
