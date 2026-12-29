package webpob

import (
	"strings"
	"testing"
	"time"

	"poe2-price-checker/internal/ai"
)

func TestWindowImportFailureDoesNotClaimSuccess(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if strings.Contains(messageBlob(messages), "真實狀態") {
			return ai.TurnResult{Content: "本機視窗沒有套用這次配裝，不能當成已改好。原因是 import 被拒絕。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, newBuildArgsForSpeech("帮我做个能打图的电球")), nil
		}
		return ai.TurnResult{Content: "我已經換上主手武器，視窗已更新。"}, nil
	}})
	h.SetWindowApply(func(Command) ApplyReport {
		return ApplyReport{OK: false, Error: "replaceBuild rejected"}
	})
	res := h.StartChat("帮我做个能打图的电球", "")
	if res.Done {
		t.Fatal("failed window import must not mark chat done")
	}
	if strings.Contains(res.Reply, "視窗已更新") && !mentionsWindowNotUpdated(res.Reply) {
		t.Fatalf("must not leave the success claim standing: %s", res.Reply)
	}
	if !mentionsWindowNotUpdated(res.Reply) && !strings.Contains(res.Reply, "沒有") {
		t.Fatalf("player reply must say the window was not updated: %s", res.Reply)
	}
	if strings.Contains(res.Reply, NeedAISupportReply) {
		t.Fatal("must keep model communication, not the no-AI string")
	}
}

func TestWindowReadBackMismatchDoesNotClaimSuccess(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if strings.Contains(messageBlob(messages), "真實狀態") {
			return ai.TurnResult{Content: "珠寶和符文沒有出現在本機視窗讀回裡，所以不能說已經改好。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, newBuildArgsForSpeech("帮我做个能打图的电球")), nil
		}
		return ai.TurnResult{Content: "我已經把珠寶鑲上了，視窗已更新。"}, nil
	}})
	h.SetWindowApply(func(c Command) ApplyReport {
		snap := ParseSnapshot(c.XML)
		if len(snap.Skills) > 0 && len(snap.Skills[0].Gems) > 1 {
			snap.Skills[0].Gems = snap.Skills[0].Gems[:1]
		}
		snap.Items = nil
		snap.Jewels = map[int]int{}
		return ApplyReport{OK: true, Snap: snap, XML: RenderXML(snap)}
	})
	res := h.StartChat("帮我做个能打图的电球", "")
	if res.Done {
		t.Fatal("window mismatch must not report success")
	}
	if strings.Contains(res.Reply, "視窗已更新") && !mentionsWindowNotUpdated(res.Reply) {
		t.Fatalf("must not claim the window has the change: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "不能說已經改好") && !strings.Contains(res.Reply, "沒有出現") && !mentionsWindowNotUpdated(res.Reply) {
		t.Fatalf("reply must match window read-back: %s", res.Reply)
	}
}

func TestWindowNeverAcksDoesNotClaimSuccess(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if strings.Contains(messageBlob(messages), "真實狀態") {
			return ai.TurnResult{Content: "本機視窗沒有回報套用，不能當成已改好。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, newBuildArgsForSpeech("帮我做个能打图的电球")), nil
		}
		return ai.TurnResult{Content: "我已經做好配裝，視窗已更新。"}, nil
	}})
	h.windowApply = nil
	h.SetWindowApplyTimeout(40 * time.Millisecond)
	res := h.StartChat("帮我做个能打图的电球", "")
	if res.Done {
		t.Fatal("missing window ack must not claim done")
	}
	if !mentionsWindowNotUpdated(res.Reply) && !strings.Contains(res.Reply, "沒有回報") {
		t.Fatalf("timeout must tell the player the window was not updated: %s", res.Reply)
	}
}

func TestSuccessfulApplyRewritesReplyNamingAbsentWindowContent(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if strings.Contains(messageBlob(messages), "你剛才對玩家說") {
			return ai.TurnResult{Content: "視窗裡是 Sorceress 電球加細思施法，沒有導雷，也沒有鑲時間失落紅寶石。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, newBuildArgsForSpeech("帮我做个能打图的电球")), nil
		}
		return ai.TurnResult{Content: "我加了導雷和細思施法，也鑲了時間失落紅寶石。"}, nil
	}})
	res := h.StartChat("帮我做个能打图的电球", "")
	if !res.Done {
		t.Fatalf("honest window apply must still count as success; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if res.Reply == NeedAISupportReply {
		t.Fatal("must keep model communication, not the no-AI string")
	}
	if strings.Contains(res.Reply, "加了導雷") || strings.Contains(res.Reply, "鑲了時間失落") {
		t.Fatalf("successful apply must not leave a claim the window does not have: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "電球") && !strings.Contains(res.Reply, "細思") {
		t.Fatalf("rewrite must describe the window build, got %s", res.Reply)
	}
}

func TestRewriteThatRepeatsAbsentNamesIsNotShown(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if strings.Contains(messageBlob(messages), "你剛才對玩家說") {
			return ai.TurnResult{Content: "我加了導雷，也鑲了時間失落紅寶石。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, newBuildArgsForSpeech("帮我做个能打图的电球")), nil
		}
		return ai.TurnResult{Content: "我加了導雷和細思施法，也鑲了時間失落紅寶石。"}, nil
	}})
	res := h.StartChat("帮我做个能打图的电球", "")
	if !res.Done {
		t.Fatalf("honest window apply must still count as success; reply=%q", res.Reply)
	}
	if res.Reply == NeedAISupportReply {
		t.Fatal("must keep model communication, not the no-AI string")
	}
	if strings.Contains(res.Reply, "加了導雷") || strings.Contains(res.Reply, "鑲了時間失落") {
		t.Fatalf("rewrite that repeats absent names must not be shown: %s", res.Reply)
	}
	if strings.Contains(res.Reply, "{") || strings.Contains(res.Reply, "SparkPlayer") || strings.Contains(res.Reply, "Stormweaver") {
		t.Fatalf("fallback must not show JSON or English ids: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "電球") && !strings.Contains(res.Reply, "風暴編織者") {
		t.Fatalf("fallback must use official Traditional Chinese window names: %s", res.Reply)
	}
	t.Logf("fallback: %s", res.Reply)
}

func TestReadOnlyStarterDoesNotClaimWindowUpdated(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "真實狀態") || strings.Contains(blob, "你剛才對玩家說") {
			return ai.TurnResult{Content: "本機配裝視窗沒有更新，仍是女巫烈焰之牆，不能當成已改好。"}, nil
		}
		if strings.Contains(blob, "還沒有把配裝寫進") {
			return ai.TurnResult{Content: "目前這套已經寫進本機視窗，角色等級是 99，我開了風暴編織者電球。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, map[string]any{}), nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolReadDesc) {
			return callTool(ToolReadDesc, map[string]any{"query": "SparkPlayer", "kind": "skill"}), nil
		}
		return ai.TurnResult{Content: "目前這套已經寫進本機視窗，角色等級是 99，我開了風暴編織者電球。"}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if res.Done {
		t.Fatal("unchanged starter must not mark chat done")
	}
	joined := strings.Join(res.Tools, ",")
	if strings.Contains(joined, ToolNewBuild) || strings.Contains(joined, ToolEditClass) || strings.Contains(joined, ToolEditLevel) {
		t.Fatalf("this script only reads; must not inject a keyword write, tools=%v", res.Tools)
	}
	if !strings.Contains(joined, ToolReadBuild) && !strings.Contains(joined, ToolReadDesc) {
		t.Fatalf("model still used tools, got %v", res.Tools)
	}
	if claimsWindowUpdated(res.Reply) && !mentionsWindowNotUpdated(res.Reply) {
		t.Fatalf("must not leave the false window-written claim: %s", res.Reply)
	}
	if !mentionsWindowNotUpdated(res.Reply) && !strings.Contains(res.Reply, "沒有") {
		t.Fatalf("player reply must say the window was not updated: %s", res.Reply)
	}
	if strings.Contains(res.Reply, NeedAISupportReply) {
		t.Fatal("must keep model communication, not the no-AI string")
	}
	if res.Class == "Sorceress" && res.Skill == "SparkPlayer" {
		t.Fatal("must not substitute the keyword recipe when the window is still the starter")
	}
}

func TestModelAppliesAfterReadOnlyNudge(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "還沒有把配裝寫進") && !alreadyCalled(messages, ToolNewBuild) {
			w := siphoningWand()
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "SparkPlayer",
				"supports":   []any{"SupportConsideredCastingPlayer"},
				"nodes":      intsAsAny(esManaPath),
				"equipment":  []any{map[string]any{"slot": w.Slot, "lines": w.Lines}},
				"level":      99,
			}), nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolReadBuild) {
			return callTool(ToolReadBuild, map[string]any{}), nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolReadDesc) {
			return callTool(ToolReadDesc, map[string]any{"query": "SparkPlayer", "kind": "skill"}), nil
		}
		if alreadyCalled(messages, ToolNewBuild) {
			return ai.TurnResult{Content: "我認為該新開女術者風暴編織者電球，等級 99。原因是你要一套新的爆發 BD。目前這套已經寫進本機視窗。"}, nil
		}
		return ai.TurnResult{Content: "目前這套已經寫進本機視窗，角色等級是 99。"}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolReadDesc) && !strings.Contains(joined, ToolReadBuild) {
		t.Fatalf("must still explore by reading first, tools=%v", res.Tools)
	}
	if !strings.Contains(joined, ToolNewBuild) {
		t.Fatalf("after the write nudge the model must apply its own BD, tools=%v", res.Tools)
	}
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if res.Class != "Sorceress" || res.Skill != "SparkPlayer" {
		t.Fatalf("window must follow the model's write, class=%s skill=%s", res.Class, res.Skill)
	}
	if strings.Contains(res.Reply, NeedAISupportReply) {
		t.Fatal("must keep model communication")
	}
}

func TestNeedAIReplyUnchangedWhenWindowUnused(t *testing.T) {
	h := NewHub()
	res := h.StartChat("帮我做个能打图的电球", "")
	if res.Reply != NeedAISupportReply {
		t.Fatalf("no AI must stay exact, got %q", res.Reply)
	}
}

func TestWebPoBStoreHasNoSkillOrItemSetRename(t *testing.T) {
	for _, name := range MCPTools() {
		n, _ := name["name"].(string)
		d, _ := name["description"].(string)
		if n == ToolEditSkillSet || n == ToolEditItemSet {
			if strings.Contains(d, "rename") {
				t.Fatalf("%s must not advertise rename; store has no renameSkillSet/renameItemSet", n)
			}
		}
		if n == ToolEditTreeSpec && !strings.Contains(d, "rename") {
			t.Fatal("tree spec rename exists in the store and must stay in MCP")
		}
	}
}
