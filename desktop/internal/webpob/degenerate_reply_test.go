package webpob

import (
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestDegenerateLengthReplyDetected(t *testing.T) {
	loop := strings.Repeat("找不到藥劑底材，無法寫入生命藥劑。", 900)
	if !isDegenerateLengthReply(loop, "length") {
		t.Fatal("finish_reason=length repetition loop must be degenerate")
	}
	if !isDegenerateLengthReply(loop, "") {
		t.Fatal("huge repetition must be degenerate even without finish_reason")
	}
	ok := "這套傭兵生命 2995，護甲 2448，閃避 2236，有效生命 9357，四抗 75。主手是圍城十字弓。"
	if isDegenerateLengthReply(ok, "stop") {
		t.Fatalf("normal wrap-up must not be degenerate: %q", ok)
	}
	if isDegenerateLengthReply(ok, "length") {
		t.Fatal("short non-repetitive truncated wrap-up must still be shown")
	}
	if !isDegenerateLengthReply("", "length") {
		t.Fatal("empty finish_reason=length must be truncated, not a voluntary stop")
	}
	if !isDegenerateLengthReply("   ", "length") {
		t.Fatal("whitespace-only finish_reason=length must be truncated")
	}
	if isDegenerateLengthReply("", "stop") {
		t.Fatal("empty stop must not be treated as a length truncation")
	}
	emptyLen := &schema.Message{
		Role:             schema.Assistant,
		Content:          "",
		ReasoningContent: "planned four equipment writes but used the whole budget",
		ResponseMeta:     &schema.ResponseMeta{FinishReason: "length"},
	}
	if !isTruncatedEmptyLengthReply(emptyLen) {
		t.Fatal("empty length with reasoning and no tool_calls must be truncated")
	}
	if isTruncatedEmptyLengthReply(&schema.Message{
		Role:         schema.Assistant,
		Content:      "",
		ResponseMeta: &schema.ResponseMeta{FinishReason: "stop"},
	}) {
		t.Fatal("empty stop must not look like a length truncation")
	}
	if isTruncatedEmptyLengthReply(&schema.Message{
		Role:         schema.Assistant,
		Content:      "這套傭兵生命 2995。",
		ResponseMeta: &schema.ResponseMeta{FinishReason: "length"},
	}) {
		t.Fatal("non-empty length wrap-up is not an empty truncation")
	}
	if isTruncatedEmptyLengthReply(&schema.Message{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{{
			Function: schema.FunctionCall{Name: ToolReadBuild},
		}},
		ResponseMeta: &schema.ResponseMeta{FinishReason: "length"},
	}) {
		t.Fatal("tool-call turns must not be retried as empty length")
	}
	msg := &schema.Message{
		Role:    schema.Assistant,
		Content: loop,
		ResponseMeta: &schema.ResponseMeta{
			FinishReason: "length",
		},
	}
	got := stripDegenerateSpeech(msg)
	if spokenText(schemaAssistantText(got)) != "" {
		t.Fatalf("stripped degenerate speech must be empty, got %q", schemaAssistantText(got))
	}
	if stripDegenerateSpeech(&schema.Message{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{{
			Function: schema.FunctionCall{Name: ToolReadDesc},
		}},
		Content: loop,
	}).Content != loop {
		t.Fatal("tool-call turns must not be stripped as player speech")
	}
}
