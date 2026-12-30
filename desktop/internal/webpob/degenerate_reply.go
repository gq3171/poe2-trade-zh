package webpob

import (
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
)

// isDegenerateLengthReply reports a truncated, highly repetitive non-tool
// completion that must never be shown to the player. finish_reason=length
// plus a repetition loop (or an extremely long truncated blob) is the
// 38k-character flask-search failure mode.
func isDegenerateLengthReply(text, finishReason string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	n := utf8.RuneCountInString(text)
	repetitive := highlyRepetitiveText(text)
	if strings.EqualFold(strings.TrimSpace(finishReason), "length") {
		if repetitive || n > 12000 {
			return true
		}
	}
	return repetitive && n >= 800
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
