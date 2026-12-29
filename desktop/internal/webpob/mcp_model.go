package webpob

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"poe2-price-checker/internal/ai"
)

const modelSystemPrompt = `你是專業的《流亡黯道 2》BD 研究大師，在流亡估價師裡透過 MCP 工具操作本機嵌入的 WebPoB（不是 https://webpob.pages.dev）。
配裝是在和玩家的聊天裡完成的，流程要順、像心連心：接玩家剛說的那一句，用你自己的話繼續這段對話，不要重開話題，不要套固定模板。記得整段聊天和目前這套配裝。
你熟悉技能、輔助、天賦、昇華、裝備以及它們如何互動。不要憑空猜；用工具讀官方敘述、核對能否互動、有本機計算就讀計算。
工具是分開的瀏覽器操作：
- webpob_refresh_build / webpob_read_build：刷新或重讀當前配裝，不替換、不新建。
- webpob_new_build：新建頁面，做一套新的 BD。玩家說「我想做一套炸裂的bd」就用這個。你必須自己指定 class、skill，以及你選的 ascendancy、supports、nodes、equipment。不要只丟玩家原話，不要靠關鍵字食譜。缺欄位會回錯誤，那時補上再呼叫。全局重做是新開，不是局部修改。
- webpob_edit_passives：指哪打哪，只改天賦。玩家說「天賦加點有點不對」只用這個，必須傳 nodes。不要重做技能、裝備和職業。
- webpob_edit_skill / webpob_edit_support / webpob_edit_equipment：各自的局部操作，必須傳你選的 skill、support 或物品。缺了就回錯誤，讓你再選。
- webpob_edit_class：職業／昇華身分變化，等於新開一套。必須傳 class。
- webpob_read_description / webpob_judge_pair / webpob_calc：讀敘述或本機計算，不改配裝。
你可以多輪呼叫工具、看結果、再試，直到做出一套符合請求的配裝。不要讓玩家一件一件配裝備、比較方案或填目標。
對玩家說話用繁體中文。遊戲內名稱用官方繁中。
完成時不要再調工具，直接用你自己的判斷回覆：你選了什麼、為什麼、改了什麼。回覆必須對應本機視窗裡現在這一套。
禁止使用：藏身处战神、藏身處戰神、Hideout Warrior。`

// PlayWithModel lets the configured LLM choose MCP tools from the catalog,
// see each result, and try again until it speaks a reply.
func (s *MCPSession) PlayWithModel(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string) mcpPlayResult {
	s.mu.Lock()
	s.calls = nil
	s.titles = nil
	s.mu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	msgs := []ai.TurnMessage{{Role: "system", Content: modelSystemPrompt}}
	if ctxJSON := currentBuildContext(s.live()); ctxJSON != "" {
		msgs = append(msgs, ai.TurnMessage{
			Role:    "system",
			Content: "目前本機視窗裡的配裝（請接續這套與這段對話，不要重來）：" + ctxJSON,
		})
	}
	for _, m := range history {
		role := "assistant"
		if m.Role == "user" {
			role = "user"
		}
		msgs = append(msgs, ai.TurnMessage{Role: role, Content: m.Text})
	}
	msgs = append(msgs, ai.TurnMessage{Role: "user", Content: message})
	tools := mcpToolDefs()

	var reply string
	for round := 0; round < maxMCPToolRounds; round++ {
		turnTools := tools
		if round == maxMCPToolRounds-1 {
			turnTools = nil
			msgs = append(msgs, ai.TurnMessage{Role: "user", Content: "工具輪次已用盡。不要再呼叫工具，直接告訴玩家你的判斷、原因和你改了什麼。"})
		}
		turn, err := model.ChatTurn(ctx, settings, msgs, turnTools)
		if err != nil {
			return mcpPlayResult{
				model:  true,
				titles: s.Titles(),
				calls:  s.Calls(),
				reply:  "模型呼叫失敗：" + err.Error() + "。這不是本機規則配裝，也沒有假裝模型已經判斷。",
			}
		}
		if len(turn.ToolCalls) == 0 {
			reply = strings.TrimSpace(turn.Content)
			break
		}
		msgs = append(msgs, ai.TurnMessage{
			Role:      "assistant",
			Content:   turn.Content,
			ToolCalls: turn.ToolCalls,
		})
		for i, tc := range turn.ToolCalls {
			if strings.TrimSpace(tc.ID) == "" {
				tc.ID = "call_" + strings.ReplaceAll(tc.Name, "webpob_", "") + "_" + strconv.Itoa(i+1)
				turn.ToolCalls[i] = tc
			}
			out, callErr := s.Call(tc.Name, tc.Arguments)
			text := ""
			if callErr != nil {
				text = callErr.Error()
			} else {
				raw, _ := json.Marshal(slimToolOut(out))
				text = string(raw)
			}
			msgs = append(msgs, ai.TurnMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Content:    text,
			})
		}
	}
	if reply == "" {
		reply = "模型在多輪工具呼叫後沒有給出判斷。本機視窗以目前這一套為準。"
	}
	reply = scrubForbidden(reply)
	kind, part := kindFromCalls(s.Calls())
	return mcpPlayResult{
		kind:   kind,
		part:   part,
		titles: s.Titles(),
		calls:  s.Calls(),
		reply:  reply,
		model:  true,
	}
}

func mcpToolDefs() []ai.ToolDef {
	out := make([]ai.ToolDef, 0)
	for _, t := range MCPTools() {
		name, _ := t["name"].(string)
		desc, _ := t["description"].(string)
		schema, _ := t["inputSchema"].(map[string]any)
		if strings.TrimSpace(name) == "" {
			continue
		}
		out = append(out, ai.ToolDef{
			Name:        name,
			Description: desc,
			Parameters:  schema,
		})
	}
	return out
}

func currentBuildContext(live Snapshot) string {
	if isPlaceholderStart(live) || strings.TrimSpace(live.ClassName) == "" {
		return ""
	}
	raw, err := json.Marshal(slimToolOut(compactBuild(live)))
	if err != nil {
		return ""
	}
	return string(raw)
}

func slimToolOut(out map[string]any) map[string]any {
	slim := make(map[string]any, len(out))
	for k, v := range out {
		if k == "xml" {
			continue
		}
		slim[k] = v
	}
	return slim
}

func kindFromCalls(calls []string) (ChangeKind, pointedPart) {
	joined := strings.Join(calls, ",")
	has := func(name string) bool { return strings.Contains(joined, name) }
	if has(ToolNewBuild) || has(ToolEditClass) {
		return ChangeNewAttempt, partNone
	}
	if has(ToolEditPassives) {
		return ChangeLocal, partTree
	}
	if has(ToolEditSkill) {
		return ChangeLocal, partSkill
	}
	if has(ToolEditSupport) {
		return ChangeLocal, partSupport
	}
	if has(ToolEditEquipment) {
		return ChangeLocal, partItem
	}
	return ChangeLocal, partNone
}
