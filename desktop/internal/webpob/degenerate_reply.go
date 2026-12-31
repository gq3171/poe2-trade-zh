package webpob

import (
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
)

// isDegenerateLengthReply reports a truncated non-tool completion that must
// never be shown as a finished player reply. Empty (or whitespace-only)
// finish_reason=length is reasoning that used the whole max_tokens budget
// before tool calls. A repetition loop or extremely long truncated blob is
// the 38k-character flask-search failure mode.
func isDegenerateLengthReply(text, finishReason string) bool {
	text = strings.TrimSpace(text)
	lengthHit := strings.EqualFold(strings.TrimSpace(finishReason), "length")
	if text == "" {
		// finish_reason=length with no speech and no tool calls is a truncated
		// completion (reasoning used the whole max_tokens budget), not a stop.
		return lengthHit
	}
	n := utf8.RuneCountInString(text)
	repetitive := highlyRepetitiveText(text)
	if lengthHit {
		if repetitive || n > 12000 {
			return true
		}
	}
	return repetitive && n >= 800
}

// isTruncatedEmptyLengthReply is a Generate that hit max_tokens before emitting
// tool calls or player speech. ADK must not treat it as a voluntary stop.
func isTruncatedEmptyLengthReply(msg *schema.Message) bool {
	if msg == nil || len(msg.ToolCalls) > 0 {
		return false
	}
	if !strings.EqualFold(messageFinishReason(msg), "length") {
		return false
	}
	return strings.TrimSpace(schemaAssistantText(msg)) == ""
}

func highlyRepetitiveText(s string) bool {
	compact := strings.Join(strings.Fields(s), "")
	runes := []rune(compact)
	if len(runes) < 80 {
		return false
	}
	for win := 16; win <= 32 && win*4 < len(runes); win++ {
		counts := map[string]int{}
		max := 0
		step := win / 2
		if step < 1 {
			step = 1
		}
		for i := 0; i+win <= len(runes); i += step {
			key := string(runes[i : i+win])
			counts[key]++
			if counts[key] > max {
				max = counts[key]
			}
		}
		if max >= 8 {
			return true
		}
	}
	seen := map[rune]struct{}{}
	for _, r := range runes {
		seen[r] = struct{}{}
	}
	return len(runes) >= 2000 && len(seen)*20 < len(runes)
}

func messageFinishReason(msg *schema.Message) string {
	if msg != nil && msg.ResponseMeta != nil {
		return strings.TrimSpace(msg.ResponseMeta.FinishReason)
	}
	return ""
}

func stripDegenerateSpeech(msg *schema.Message) *schema.Message {
	if msg == nil || len(msg.ToolCalls) > 0 {
		return msg
	}
	if !isDegenerateLengthReply(schemaAssistantText(msg), messageFinishReason(msg)) {
		return msg
	}
	cp := *msg
	cp.Content = ""
	cp.AssistantGenMultiContent = nil
	cp.MultiContent = nil
	return &cp
}
