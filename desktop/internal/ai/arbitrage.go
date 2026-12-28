package ai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// ArbitrageNarration is the LLM overlay on a deterministic currency-arbitrage decision.
type ArbitrageNarration struct {
	Action     string   `json:"action"`
	RouteID    string   `json:"routeId"`
	TitleTW    string   `json:"titleTw"`
	SummaryTW  string   `json:"summaryTw"`
	Reasons    []string `json:"reasons"`
	Steps      []string `json:"steps"`
	Confidence string   `json:"confidence"`
}

// ParseArbitrageNarration extracts a decision JSON object from an LLM reply.
func ParseArbitrageNarration(content string) (ArbitrageNarration, error) {
	var out ArbitrageNarration
	raw := extractJSONObject(content)
	if raw == "" {
		return out, errors.New("AI 未回傳決策 JSON")
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return out, errors.New("AI 決策 JSON 無法解析")
	}
	out.Action = strings.ToLower(strings.TrimSpace(out.Action))
	out.RouteID = strings.TrimSpace(out.RouteID)
	out.TitleTW = strings.TrimSpace(out.TitleTW)
	out.SummaryTW = strings.TrimSpace(out.SummaryTW)
	out.Confidence = strings.TrimSpace(out.Confidence)
	return out, nil
}

// CompleteArbitrageNarration asks the configured model to write the decision in Traditional Chinese.
func (c *Client) CompleteArbitrageNarration(ctx context.Context, s Settings, systemPrompt, userPrompt string) (ArbitrageNarration, string, error) {
	content, model, _, err := c.doChat(ctx, s, chatRequest{
		Model: s.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		MaxTokens:   700,
		Temperature: 0.2,
	})
	if err != nil {
		return ArbitrageNarration{}, model, err
	}
	parsed, perr := ParseArbitrageNarration(content)
	if perr != nil {
		return ArbitrageNarration{}, model, perr
	}
	return parsed, model, nil
}
