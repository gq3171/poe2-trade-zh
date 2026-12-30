package webpob

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"poe2-price-checker/internal/ai"
)

func TestMaxIterationsDoesNotShowNodeRunError(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	prev := einoMaxIterations
	einoMaxIterations = 2
	defer func() { einoMaxIterations = prev }()

	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{Content: "這套傭兵女巫獵人還在過渡裝，還沒換成終局底材。"}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, map[string]any{}), nil
		}
		return callTool(ToolCalc, nil), nil
	}})
	res := h.StartChat("帮我做一个从lv1到99都强势的范围攻击佣兵的BD", "")
	if strings.Contains(res.Reply, "NodeRunError") || strings.Contains(res.Reply, "max iterations") || strings.Contains(res.Reply, "模型呼叫失敗") {
		t.Fatalf("must not show Eino cap as player reply: %s", res.Reply)
	}
	if strings.Contains(res.Reply, speakWithoutCanned) {
		t.Fatalf("must not substitute canned fallback: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "過渡裝") {
		t.Fatalf("must let the model speak about the live window, got %s", res.Reply)
	}
}

func TestMaxIterationsKeepsLastSpoken(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	prev := einoMaxIterations
	einoMaxIterations = 2
	defer func() { einoMaxIterations = prev }()

	spoken := "先把等級改回 99，再換成終局底材。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) == 0 {
			return ai.TurnResult{Content: "不該覆寫剛才那句。"}, nil
		}
		if !alreadyCalled(messages, ToolReadBuild) {
			return ai.TurnResult{Content: spoken, ToolCalls: []ai.CalledTool{{
				ID: "call_read", Name: ToolReadBuild, Arguments: map[string]any{},
			}}}, nil
		}
		return callTool(ToolCalc, nil), nil
	}})
	res := h.StartChat("帮我做一个从lv1到99都强势的范围攻击佣兵的BD", "")
	if strings.Contains(res.Reply, "NodeRunError") || strings.Contains(res.Reply, "模型呼叫失敗") {
		t.Fatalf("must not show Eino cap as player reply: %s", res.Reply)
	}
	if res.Reply != spoken {
		t.Fatalf("must keep the model's own last speech, got %s", res.Reply)
	}
}

func TestContinueDroppedTreeUsesEinoADK(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("mcp_model.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	start := strings.Index(src, "func (s *MCPSession) continueDroppedTree(")
	if start < 0 {
		t.Fatal("missing continueDroppedTree")
	}
	end := strings.Index(src[start+1:], "\nfunc ")
	if end < 0 {
		end = len(src) - start
	}
	fn := src[start : start+end]
	if !strings.Contains(fn, "playWithEinoADK") {
		t.Fatal("continueDroppedTree must use the Eino ADK agent loop")
	}
	if strings.Contains(fn, "model.ChatTurn") {
		t.Fatal("continueDroppedTree must not keep a separate ChatTurn loop")
	}
}
