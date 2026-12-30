package webpob

import (
	"fmt"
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
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") || strings.Contains(blob, "真實狀態") {
			return ai.TurnResult{Content: "本機視窗是女術者電球，沒有鑲珠寶。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, newBuildArgsForSpeech("帮我做个能打图的电球")), nil
		}
		return ai.TurnResult{Content: "我加了導雷，也鑲了時間失落紅寶石，視窗已更新。"}, nil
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
	if !res.Done {
		t.Fatalf("window that applied a real BD must mark done; reply=%q", res.Reply)
	}
	if strings.Contains(res.Reply, "加了導雷") || strings.Contains(res.Reply, "鑲了時間失落") {
		t.Fatalf("must not claim jewels the window does not have: %s", res.Reply)
	}
	if claimsStillOriginal(res.Reply) {
		t.Fatalf("applied window must not be described as the original starter: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "電球") && !strings.Contains(res.Reply, "女術者") {
		t.Fatalf("reply must describe the window build, got %s", res.Reply)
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
	if strings.HasPrefix(strings.TrimSpace(res.Reply), "視窗已套用") || isCannedWindowHeld(res.Reply) {
		t.Fatalf("fallback must not be the canned window snapshot: %s", res.Reply)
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

func TestWindowAppliedMustNotSayStillOriginal(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") || strings.Contains(blob, "真實狀態") {
			return ai.TurnResult{Content: "抱歉，剛才那句話講得太含糊了。實際情況是沒有成功套用。現在視窗裡還是原本那一套。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			args := newBuildArgsForSpeech("帮我配个炸裂的BD吧")
			args["class"] = "Witch"
			return callTool(ToolNewBuild, args), nil
		}
		return ai.TurnResult{Content: "我認為該用女術者風暴編織者電球，輔助細思施法。天賦仍是職業起點。"}, nil
	}})
	h.SetWindowApply(func(c Command) ApplyReport {
		snap := ParseSnapshot(c.XML)
		if snap.ClassName == "Witch" {
			snap.ClassName = "Sorceress"
		}
		return ApplyReport{OK: true, Snap: snap, XML: RenderXML(snap)}
	})
	res := h.StartChat("帮我配个炸裂的BD吧", "")
	if !res.Done {
		t.Fatalf("applied window must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if claimsStillOriginal(res.Reply) {
		t.Fatalf("chat must not say the window is still the original starter: %s", res.Reply)
	}
	if strings.HasPrefix(res.Reply, "本機配裝視窗目前是") {
		t.Fatalf("must keep the model's own judgment, not the canned window sentence: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "細思施法") && !strings.Contains(res.Reply, "電球") {
		t.Fatalf("reply must keep the model's supports, got %s", res.Reply)
	}
	if res.Class != "Sorceress" {
		t.Fatalf("API class must follow the window, got %s", res.Class)
	}
	if res.Reply == NeedAISupportReply {
		t.Fatal("must keep model communication, not the no-AI string")
	}
}

func TestWriteWithoutSpeechDescribesWindow(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "不要再呼叫工具") || strings.Contains(blob, "你剛才對玩家說") ||
			alreadyCalled(messages, ToolNewBuild) {
			return ai.TurnResult{Content: "本機視窗已套用女術者風暴編織者電球。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, newBuildArgsForSpeech("帮我配个炸裂的BD吧")), nil
		}
		return ai.TurnResult{}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧", "")
	if !res.Done {
		t.Fatalf("write then speech must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if isNoJudgmentFallback(res.Reply) {
		t.Fatalf("must not leave the no-judgment fallback after a write: %s", res.Reply)
	}
	if claimsStillOriginal(res.Reply) {
		t.Fatalf("must not say the window is still the starter: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "電球") && !strings.Contains(res.Reply, "女術者") {
		t.Fatalf("reply must describe the window, got %s", res.Reply)
	}
	if res.Reply == NeedAISupportReply {
		t.Fatal("must keep model communication, not the no-AI string")
	}
}

func TestLastRoundWriteHonorsRequestedLevel(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	n := 0
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		n++
		blob := messageBlob(messages)
		if strings.Contains(blob, "不要再呼叫工具") || alreadyCalled(messages, ToolEditLevel) {
			return ai.TurnResult{Content: "本機視窗是女術者風暴編織者電球，角色等級99。"}, nil
		}
		if alreadyCalled(messages, ToolNewBuild) && len(tools) > 0 && !alreadyCalled(messages, ToolEditLevel) &&
			strings.Contains(blob, "玩家要求角色等級") {
			return callTool(ToolEditLevel, map[string]any{"level": 99}), nil
		}
		if n < maxMCPToolRounds && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolReadDesc, map[string]any{"query": "SparkPlayer", "kind": "skill"}), nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, newBuildArgsForSpeech("帮我配个炸裂的BD吧，要求等级最高99级")), nil
		}
		return ai.TurnResult{}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolNewBuild) {
		t.Fatalf("must write a build, tools=%v", res.Tools)
	}
	if !strings.Contains(joined, ToolEditLevel) {
		t.Fatalf("after a write without the requested level, must hint webpob_edit_level, tools=%v", res.Tools)
	}
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if !strings.Contains(res.Reply, "99") && !strings.Contains(res.Reply, "電球") {
		t.Fatalf("reply must match the window including requested level, got %s", res.Reply)
	}
	if claimsStillOriginal(res.Reply) || isNoJudgmentFallback(res.Reply) {
		t.Fatalf("must not contradict the applied window: %s", res.Reply)
	}
	if res.Reply == NeedAISupportReply {
		t.Fatal("must keep model communication, not the no-AI string")
	}
}

func TestRequestedCharLevelFromPlayerSpeech(t *testing.T) {
	if n := requestedCharLevel("帮我配个炸裂的BD吧，要求等级最高99级"); n != 99 {
		t.Fatalf("got %d", n)
	}
	if n := requestedCharLevel("角色等級 90"); n != 90 {
		t.Fatalf("got %d", n)
	}
	if n := requestedCharLevel("随便做一套"); n != 0 {
		t.Fatalf("got %d", n)
	}
}

func TestHonestJudgmentKeptDespiteSnapshotDiff(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	judgment := "我認為該用女術者風暴編織者電球，輔助細思施法、秘能波動、精準破壞、閃電穿透。天賦仍是職業起點。角色等級99。"
	h := NewHub()
	rewrote := false
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") {
			rewrote = true
			return ai.TurnResult{Content: "本機配裝視窗目前是女術者、風暴編織者，角色等級99，主技能電球。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			w := siphoningWand()
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Witch",
				"ascendancy": "Stormweaver",
				"skill":      "SparkPlayer",
				"supports": []any{
					"SupportConsideredCastingPlayer",
					"SupportArcaneSurgePlayer",
					"SupportControlledDestructionPlayer",
					"SupportLightningPenetrationPlayer",
				},
				"nodes":     intsAsAny(esManaPath),
				"equipment": []any{map[string]any{"slot": w.Slot, "lines": w.Lines}},
				"level":     99,
			}), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	h.SetWindowApply(func(c Command) ApplyReport {
		snap := ParseSnapshot(c.XML)
		if snap.ClassName == "Witch" {
			snap.ClassName = "Sorceress"
		}
		return ApplyReport{OK: true, Snap: snap, XML: RenderXML(snap)}
	})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if rewrote {
		t.Fatal("must not rewrite an honest model judgment just because snapshotDiff reports a rematch gap")
	}
	if res.Reply != judgment {
		t.Fatalf("player chat must be the model's own words, got %q", res.Reply)
	}
	if !strings.Contains(res.Reply, "細思施法") {
		t.Fatalf("must not omit 細思施法: %s", res.Reply)
	}
	if strings.HasPrefix(res.Reply, "本機配裝視窗目前是") {
		t.Fatalf("must not replace the model with windowHeldTW: %s", res.Reply)
	}
	if res.Reply == NeedAISupportReply {
		t.Fatal("must keep model communication, not the no-AI string")
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	if !strings.Contains(pending[0].DetailTW, judgment) {
		t.Fatalf("window banner must carry the same judgment as chat, got %s", pending[0].DetailTW)
	}
}

func TestOfficializeGemNamesMapsUnofficialAndHuiVariant(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	got := officializeGemNames("輔助法術回響、审慎施法、精准破坏、Lightning Penetration")
	for _, want := range []string{"法術迴響", "細思施法", "精準破壞", "閃電穿透"} {
		if !strings.Contains(got, want) {
			t.Fatalf("officialize missing %s: %s", want, got)
		}
	}
	for _, bad := range []string{"法術回響", "审慎施法", "精准破坏", "Lightning Penetration"} {
		if strings.Contains(got, bad) {
			t.Fatalf("officialize left %q in %s", bad, got)
		}
	}
}

func TestOfficializeLeavesLightningDamageAffix(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	in := "裝備增加 25% 閃電傷害、增加 30% 閃電傷害、+80 最大能量護盾。"
	got := officializeGemNames(in)
	if strings.Contains(got, "雷彈") {
		t.Fatalf("must not turn 閃電傷害 into 雷彈傷害: %s", got)
	}
	if !strings.Contains(got, "閃電傷害") {
		t.Fatalf("must keep 閃電傷害: %s", got)
	}
}

func TestReplyFactMismatchesTreeCountAndOffhand(t *testing.T) {
	snap := Snapshot{
		ClassName: "Sorceress",
		Level:     99,
		Nodes:     []int{54447, 1, 2, 3, 4, 5, 6},
		Items:     []Item{siphoningWand()},
		Skills: []SkillGroup{{
			Gems: []Gem{{SkillID: "SparkPlayer", NameSpec: "Spark"}},
		}},
	}
	reply := "我認為該用女術者風暴編織者電球。天賦：從女術者起點往閃電法術、能量護盾與魔力方向鋪，共 30 個點。單手魔杖配法器。"
	got := replyFactMismatches(reply, snap)
	if len(got) < 2 {
		t.Fatalf("must flag both tree count and empty offhand, got %v", got)
	}
	if replyFitsWindow(reply, snap) {
		t.Fatal("false tree count and 法器 must not fit the window")
	}
	stripped := stripFalseTreeAndGearClaims(reply, snap)
	if strings.Contains(stripped, "30") || strings.Contains(stripped, "法器") {
		t.Fatalf("strip must drop the false claims: %s", stripped)
	}
	if !strings.Contains(stripped, "我認為") || !strings.Contains(stripped, "電球") {
		t.Fatalf("must keep the model's judgment: %s", stripped)
	}
	if isCannedWindowHeld(stripped) {
		t.Fatalf("must not replace with windowHeldTW: %s", stripped)
	}
	ok := "我認為該用女術者風暴編織者電球，輔助細思施法。天賦仍是職業起點。主手魔杖。"
	if len(replyFactMismatches(ok, snap)) != 0 {
		t.Fatalf("honest judgment without false counts/offhand must pass: %v", replyFactMismatches(ok, snap))
	}
	withFocus := snap
	withFocus.Items = append(append([]Item(nil), snap.Items...), Item{Slot: "Weapon 2", Lines: []string{"Rarity: RARE", "法器"}})
	if n := replyFactMismatches("單手魔杖配法器。", withFocus); len(n) != 0 {
		t.Fatalf("法器 is allowed when Weapon 2 is filled: %v", n)
	}
}

func TestChatDoesNotClaimMissingTreeAndOffhand(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	judgment := "我認為該用女術者風暴編織者電球，輔助細思施法。天賦：從女術者起點往閃電法術、能量護盾與魔力方向鋪，共 30 個點。單手魔杖配法器。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if strings.Contains(messageBlob(messages), "你剛才對玩家說") {
			return ai.TurnResult{Content: judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, newBuildArgsForSpeech("帮我配个炸裂的BD吧，要求等级最高99级")), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if isCannedWindowHeld(res.Reply) {
		t.Fatalf("must keep the model's own judgment, not windowHeldTW: %s", res.Reply)
	}
	if strings.Contains(res.Reply, "30") || strings.Contains(res.Reply, "法器") {
		t.Fatalf("must not claim tree count or offhand the window does not have: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "我認為") || !strings.Contains(res.Reply, "電球") {
		t.Fatalf("must keep the model's judgment: %s", res.Reply)
	}
	if res.Reply == NeedAISupportReply {
		t.Fatal("must keep model communication, not the no-AI string")
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	if !strings.Contains(pending[0].DetailTW, res.Reply) {
		t.Fatalf("banner must match chat\nchat=%s\nbanner=%s", res.Reply, pending[0].DetailTW)
	}
}

func TestCannedHeldNotUsedWhenModelSpoke(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	judgment := "我認為該用女術者風暴編織者電球，輔助法術回響、深思熟慮施放、精準破壞、閃電穿透。原因是爆發。天賦仍是職業起點。角色等級99。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") {
			return ai.TurnResult{Content: windowHeldTW(ParseSnapshot(""))}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			w := siphoningWand()
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "SparkPlayer",
				"supports": []any{
					"SupportSpellEchoPlayer",
					"SupportConsideredCastingPlayer",
					"SupportControlledDestructionPlayer",
					"SupportLightningPenetrationPlayer",
				},
				"nodes":     intsAsAny(esManaPath),
				"equipment": []any{map[string]any{"slot": w.Slot, "lines": w.Lines}},
				"level":     99,
			}), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if isCannedWindowHeld(res.Reply) {
		t.Fatalf("must keep the model's own judgment, not windowHeldTW: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "我認為") || !strings.Contains(res.Reply, "天賦仍是職業起點") {
		t.Fatalf("must keep the model's judgment: %s", res.Reply)
	}
	if strings.Contains(res.Reply, "雷彈傷害") {
		t.Fatalf("must not invent 雷彈傷害: %s", res.Reply)
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	if !strings.Contains(pending[0].DetailTW, res.Reply) {
		t.Fatalf("banner must match chat\nchat=%s\nbanner=%s", res.Reply, pending[0].DetailTW)
	}
}

func TestSpeakAfterWriteEmptyRetriesNotCanned(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	judgment := "我認為該用女術者風暴編織者電球，輔助細思施法。原因是爆發。天賦仍是職業起點。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if n := strings.Count(blob, "根據本機目前這一套"); n > 0 {
			if n == 1 {
				return ai.TurnResult{}, nil
			}
			return ai.TurnResult{Content: judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, newBuildArgsForSpeech("帮我配个炸裂的BD吧，要求等级最高99级")), nil
		}
		return ai.TurnResult{}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if isCannedWindowHeld(res.Reply) {
		t.Fatalf("empty first speak must retry, not windowHeldTW: %s", res.Reply)
	}
	if res.Reply != judgment && !strings.Contains(res.Reply, "我認為") {
		t.Fatalf("must use the model's retried judgment: %s", res.Reply)
	}
	if res.Reply == NeedAISupportReply {
		t.Fatal("must keep model communication, not the no-AI string")
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	if !strings.Contains(pending[0].DetailTW, res.Reply) {
		t.Fatalf("banner must match chat\nchat=%s\nbanner=%s", res.Reply, pending[0].DetailTW)
	}
}

func TestBannerMatchesOfficialChatReply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	unofficial := "我認為該用女術者風暴編織者電球，輔助法術回響、深思熟慮施放、受控毀滅、閃電穿透。天賦仍是職業起點。角色等級99。"
	official := "我認為該用女術者風暴編織者電球，輔助法術迴響、細思施法、精準破壞、閃電穿透。天賦仍是職業起點。角色等級99。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") {
			return ai.TurnResult{Content: official}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			w := siphoningWand()
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "SparkPlayer",
				"supports": []any{
					"SupportSpellEchoPlayer",
					"SupportConsideredCastingPlayer",
					"SupportControlledDestructionPlayer",
					"SupportLightningPenetrationPlayer",
				},
				"nodes":     intsAsAny(esManaPath),
				"equipment": []any{map[string]any{"slot": w.Slot, "lines": w.Lines}},
				"level":     99,
			}), nil
		}
		return ai.TurnResult{Content: unofficial}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if res.Reply == NeedAISupportReply {
		t.Fatal("must keep model communication, not the no-AI string")
	}
	if strings.HasPrefix(res.Reply, "本機配裝視窗目前是") {
		t.Fatalf("must keep the model's own judgment, not the canned window sentence: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "天賦仍是職業起點") {
		t.Fatalf("must keep the model's judgment, got %s", res.Reply)
	}
	for _, want := range []string{"法術迴響", "細思施法", "精準破壞"} {
		if !strings.Contains(res.Reply, want) {
			t.Fatalf("chat missing official name %s: %s", want, res.Reply)
		}
	}
	for _, bad := range []string{"法術回響", "深思熟慮", "受控毀滅"} {
		if strings.Contains(res.Reply, bad) {
			t.Fatalf("chat left unofficial name %q: %s", bad, res.Reply)
		}
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("GET /api/webpob/pending equivalent is empty")
	}
	detail := pending[0].DetailTW
	if !strings.Contains(detail, res.Reply) {
		t.Fatalf("window banner must show the same final reply as chat\nchat=%s\nbanner=%s", res.Reply, detail)
	}
	for _, want := range []string{"法術迴響", "細思施法", "精準破壞"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("banner missing official name %s: %s", want, detail)
		}
	}
	for _, bad := range []string{"法術回響", "深思熟慮", "受控毀滅"} {
		if strings.Contains(detail, bad) {
			t.Fatalf("banner left unofficial name %q: %s", bad, detail)
		}
	}
}

func TestWindowHeldTWListsMainSkillSupports(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Skills: []SkillGroup{{
			Gems: []Gem{
				{SkillID: "SparkPlayer", NameSpec: "Spark", Level: 20, Quality: 20},
				{SkillID: "poe2_consideredcastingsupport", NameSpec: "Considered Casting"},
				{SkillID: "SupportArcaneSurgePlayer", NameSpec: "Arcane Surge"},
				{SkillID: "SkillGemControlledDestructionSupport", NameSpec: "Controlled Destruction"},
				{SkillID: "not-a-catalog-id", NameSpec: "Lightning Penetration"},
			},
		}},
	}
	held := windowHeldTW(snap)
	for _, want := range []string{"細思施法", "秘能波動", "精準破壞", "閃電穿透"} {
		if !strings.Contains(held, want) {
			t.Fatalf("windowHeldTW missing %s: %s", want, held)
		}
	}
}

func TestWindowHeldTWSeparatesOtherSkillsAndListsAllGear(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	snap := filledMercenarySnap()
	snap.Skills = []SkillGroup{
		{Gems: []Gem{
			{SkillID: "ExplosiveGrenadePlayer", NameSpec: "Explosive Grenade"},
			{SkillID: "SupportRapidCastingPlayer", NameSpec: "Rapid Casting"},
		}},
		{Gems: []Gem{
			{SkillID: "OilGrenadePlayer", NameSpec: "Oil Grenade"},
			{SkillID: "SupportMultipleProjectilesPlayer", NameSpec: "Multiple Projectiles II"},
		}},
	}
	held := windowHeldTW(snap)
	if !strings.Contains(held, "燃油擲彈") {
		t.Fatalf("must mention the other skill group, got %s", held)
	}
	mainPart := held
	if i := strings.Index(held, "其他技能組"); i >= 0 {
		mainPart = held[:i]
	}
	if strings.Contains(mainPart, "多重") {
		t.Fatalf("oil supports must not be listed as main-skill supports, got %s", held)
	}
	for _, want := range []string{"圍城十字弓", "黃金護符", "皮革腰帶", "傭兵手套"} {
		if !strings.Contains(held, want) {
			t.Fatalf("must list all filled gear, missing %s in %s", want, held)
		}
	}
	fact := windowConstraintFact(snap)
	if strings.Contains(fact, "空欄位") {
		t.Fatalf("two-handed crossbow must not claim an empty offhand, got %s", fact)
	}
	if !strings.Contains(fact, "沒有副手") && !strings.Contains(fact, "雙手") {
		t.Fatalf("two-handed fact must say there is no offhand slot, got %s", fact)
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

func TestChatDoesNotReportModelFailAfterWindowWrite(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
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
		return ai.TurnResult{}, fmt.Errorf("AI 服務回傳 HTTP 500")
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if !res.Done {
		t.Fatalf("window already applied must stay done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if strings.Contains(res.Reply, "模型呼叫失敗") || strings.Contains(res.Reply, "HTTP 500") {
		t.Fatalf("must not tell the player the model failed after the window updated: %s", res.Reply)
	}
	if isCannedWindowHeld(res.Reply) || isSnapshotOneLiner(res.Reply) || strings.HasPrefix(strings.TrimSpace(res.Reply), "視窗已套用") {
		t.Fatalf("must not fall back to canned window snapshot: %s", res.Reply)
	}
}

func TestWindowHeldTWDoesNotListActiveArcAsSupport(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Skills: []SkillGroup{{
			Gems: []Gem{
				{SkillID: "SparkPlayer", NameSpec: "Spark", Level: 20, Quality: 20},
				{SkillID: "ArcPlayer", NameSpec: "Arc", Level: 20, Quality: 20},
				{SkillID: "SupportConsideredCastingPlayer", NameSpec: "Considered Casting"},
			},
		}},
	}
	held := windowHeldTW(snap)
	if !strings.Contains(held, "細思施法") {
		t.Fatalf("must still list real supports: %s", held)
	}
	if i := strings.Index(held, "輔助"); i >= 0 && strings.Contains(held[i:], "電弧") {
		t.Fatalf("電弧 is an active skill, not a support: %s", held)
	}
}

func TestReplyFactMismatchesArcAsSupportEmptyCharmsAndChoice(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Items:      []Item{siphoningWand()},
		Skills: []SkillGroup{{
			Gems: []Gem{
				{SkillID: "SparkPlayer", NameSpec: "Spark"},
				{SkillID: "ArcPlayer", NameSpec: "Arc"},
				{SkillID: "SupportControlledDestructionPlayer", NameSpec: "Controlled Destruction"},
				{SkillID: "SupportConsideredCastingPlayer", NameSpec: "Considered Casting"},
			},
		}},
	}
	reply := "我認為該用女術者風暴編織者電球，清圖最快。已掛上的輔助：電弧、精準破壞、細思施法。包含權杖、頭身手套鞋、腰帶、護符和兩枚戒指。你想往哪個方向繼續？"
	got := replyFactMismatches(reply, snap)
	if len(got) == 0 {
		t.Fatal("must flag 電弧-as-support and empty charm/armor/ring claims")
	}
	if !asksPlayerToChoose(reply) {
		t.Fatal("must detect the player-choice ask")
	}
	if replyFitsWindow(reply, snap) {
		t.Fatal("false support/gear claims must not fit the window")
	}
	stripped := stripFalseTreeAndGearClaims(reply, snap)
	if isCannedWindowHeld(stripped) {
		t.Fatalf("must not replace with windowHeldTW: %s", stripped)
	}
	if !strings.Contains(stripped, "我認為") || !strings.Contains(stripped, "電球") {
		t.Fatalf("must keep the model's judgment: %s", stripped)
	}
	if !strings.Contains(stripped, "精準破壞") || !strings.Contains(stripped, "細思施法") {
		t.Fatalf("must keep real supports: %s", stripped)
	}
	if i := strings.Index(stripped, "輔助"); i >= 0 && strings.Contains(stripped[i:], "電弧") {
		t.Fatalf("電弧 must not stay listed as a support: %s", stripped)
	}
	for _, bad := range []string{"護符", "頭身手套鞋", "兩枚戒指", "腰帶", "哪個方向"} {
		if strings.Contains(stripped, bad) {
			t.Fatalf("strip must drop %q: %s", bad, stripped)
		}
	}
	if asksPlayerToChoose(stripped) {
		t.Fatalf("must not leave a player-choice ask: %s", stripped)
	}
}

func TestChatDropsArcAsSupportEmptyCharmsAndChoiceAsk(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	judgment := "我認為該用女術者風暴編織者電球，清圖最快。已掛上的輔助：電弧、精準破壞、細思施法。包含權杖、頭身手套鞋、腰帶、護符和兩枚戒指。你想往哪個方向繼續？"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if strings.Contains(messageBlob(messages), "你剛才對玩家說") {
			return ai.TurnResult{Content: judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			w := siphoningWand()
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "SparkPlayer",
				"supports": []any{
					"SupportControlledDestructionPlayer",
					"SupportConsideredCastingPlayer",
				},
				"nodes":     intsAsAny(esManaPath),
				"equipment": []any{map[string]any{"slot": w.Slot, "lines": w.Lines}},
				"level":     99,
			}), nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolEditActive) {
			return callTool(ToolEditActive, map[string]any{"skill": "ArcPlayer"}), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if isCannedWindowHeld(res.Reply) {
		t.Fatalf("must keep the model's own judgment, not windowHeldTW: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "我認為") {
		t.Fatalf("must keep the model's judgment: %s", res.Reply)
	}
	if i := strings.Index(res.Reply, "輔助"); i >= 0 && strings.Contains(res.Reply[i:], "電弧") {
		t.Fatalf("電弧 is an active skill, not a support: %s", res.Reply)
	}
	for _, bad := range []string{"護符", "頭身手套鞋", "兩枚戒指", "哪個方向", "模型呼叫失敗"} {
		if strings.Contains(res.Reply, bad) {
			t.Fatalf("left false claim, choice-ask, or fail banner %q: %s", bad, res.Reply)
		}
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	if !strings.Contains(pending[0].DetailTW, res.Reply) {
		t.Fatalf("banner must match chat\nchat=%s\nbanner=%s", res.Reply, pending[0].DetailTW)
	}
}

func TestReplyCorrectsWitchClassEmptyFocusAndBrokenPunct(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Items:      []Item{siphoningWand()},
		Skills: []SkillGroup{{
			Gems: []Gem{
				{SkillID: "ArcPlayer", NameSpec: "Arc"},
				{SkillID: "SupportConsideredCastingPlayer", NameSpec: "Considered Casting"},
				{SkillID: "SupportLightningPenetrationPlayer", NameSpec: "Lightning Penetration"},
				{SkillID: "SupportControlledDestructionPlayer", NameSpec: "Controlled Destruction"},
			},
		}},
	}
	reply := "我認為女巫 → 風暴編織者打圖最快。法杖＋焦點。我做了這些改動：。- **主技能**改成電弧，輔助細思施法、閃電穿透、精準破壞。"
	if claimedWrongClassTW(reply, snap) != "女巫" {
		t.Fatalf("must flag 女巫 vs 女術者, got %q", claimedWrongClassTW(reply, snap))
	}
	if !claimsEquippedOffhand(reply) {
		t.Fatal("法杖＋焦點 must count as an offhand claim")
	}
	if replyFitsWindow(reply, snap) {
		t.Fatal("wrong class and empty 焦點 must not fit the window")
	}
	stripped := stripFalseTreeAndGearClaims(reply, snap)
	if isCannedWindowHeld(stripped) {
		t.Fatalf("must not replace with windowHeldTW: %s", stripped)
	}
	if !strings.Contains(stripped, "我認為") || !strings.Contains(stripped, "電弧") {
		t.Fatalf("must keep the model's judgment: %s", stripped)
	}
	if !strings.Contains(stripped, "女術者") {
		t.Fatalf("must correct 女巫 to 女術者: %s", stripped)
	}
	if strings.Contains(stripped, "女巫") {
		t.Fatalf("must not leave 女巫: %s", stripped)
	}
	if strings.Contains(stripped, "焦點") || strings.Contains(stripped, "**") || strings.Contains(stripped, "：。") {
		t.Fatalf("must drop empty 焦點 and broken punct: %s", stripped)
	}
	if !strings.Contains(stripped, "法杖") {
		t.Fatalf("must keep the main-hand 法杖 claim: %s", stripped)
	}
	hunter := correctClassClaims("昇華是女巫獵人。", snap)
	if strings.Contains(hunter, "女術者獵人") {
		t.Fatalf("must not rewrite 女巫獵人: %s", hunter)
	}
}

func TestChatCorrectsWitchClassEmptyFocusAndBrokenPunct(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	judgment := "我認為女巫 → 風暴編織者打圖最快。法杖＋焦點。我做了這些改動：。- **主技能**改成電弧，輔助細思施法、閃電穿透、精準破壞。天賦只留職業起點。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if strings.Contains(messageBlob(messages), "你剛才對玩家說") {
			return ai.TurnResult{Content: judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			w := siphoningWand()
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "ArcPlayer",
				"supports": []any{
					"SupportConsideredCastingPlayer",
					"SupportLightningPenetrationPlayer",
					"SupportControlledDestructionPlayer",
				},
				"nodes":     intsAsAny(esManaPath),
				"equipment": []any{map[string]any{"slot": w.Slot, "lines": w.Lines}},
				"level":     99,
			}), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if isCannedWindowHeld(res.Reply) {
		t.Fatalf("must keep the model's own judgment, not windowHeldTW: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "我認為") {
		t.Fatalf("must keep the model's judgment: %s", res.Reply)
	}
	if res.Class != "Sorceress" || res.ClassTW != "女術者" {
		t.Fatalf("API class must be 女術者/Sorceress, got %s/%s", res.Class, res.ClassTW)
	}
	if strings.Contains(res.Reply, "女巫") {
		t.Fatalf("chat must not call 女術者 女巫: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "女術者") {
		t.Fatalf("chat must say 女術者: %s", res.Reply)
	}
	for _, bad := range []string{"焦點", "**", "：。", "女巫／"} {
		if strings.Contains(res.Reply, bad) {
			t.Fatalf("left false claim or broken punct %q: %s", bad, res.Reply)
		}
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	detail := pending[0].DetailTW
	if strings.Contains(detail, "女巫／") || strings.Contains(detail, "女巫") {
		t.Fatalf("banner must not say 女巫: %s", detail)
	}
	if !strings.Contains(detail, "女術者") || !strings.Contains(detail, res.Reply) {
		t.Fatalf("banner must match window class and chat\nchat=%s\nbanner=%s", res.Reply, detail)
	}
}

func TestChatWitchStormweaverBannerMatchesFinalReply(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	judgment := "我認為女巫 → 風暴編織者打圖最快。**主技能**電弧，輔助細思施法。天賦目前只落在職業起點。"
	var importDetail string
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if strings.Contains(messageBlob(messages), "你剛才對玩家說") {
			return ai.TurnResult{Content: judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, map[string]any{
				"class":      "女巫",
				"ascendancy": "風暴編織者",
				"skill":      "ArcPlayer",
				"supports":   []any{"SupportConsideredCastingPlayer"},
				"nodes":      []any{54447},
				"level":      99,
			}), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	h.SetWindowApply(func(c Command) ApplyReport {
		importDetail = c.DetailTW
		snap := ParseSnapshot(c.XML)
		return ApplyReport{OK: true, Snap: snap, XML: c.XML}
	})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	if strings.Contains(importDetail, "女巫") || strings.Contains(importDetail, "**") {
		t.Fatalf("import must not display the pre-align banner: %s", importDetail)
	}
	if res.Class != "Sorceress" || res.ClassTW != "女術者" {
		t.Fatalf("API class must be 女術者, got %s/%s", res.Class, res.ClassTW)
	}
	if strings.Contains(res.Reply, "女巫") || strings.Contains(res.Reply, "**") {
		t.Fatalf("chat must not keep 女巫 or markdown: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "女術者") || !strings.Contains(res.Reply, "我認為") {
		t.Fatalf("must keep judgment and window class: %s", res.Reply)
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	if !strings.Contains(pending[0].XML, `className="Sorceress"`) || strings.Contains(pending[0].XML, `className="Witch"`) {
		t.Fatalf("written XML must be Sorceress: %s", pending[0].XML)
	}
	if !strings.Contains(pending[0].DetailTW, res.Reply) {
		t.Fatalf("visible banner must match final chat\nchat=%s\nbanner=%s", res.Reply, pending[0].DetailTW)
	}
	if strings.Contains(pending[0].DetailTW, "女巫") || strings.Contains(pending[0].DetailTW, "**") {
		t.Fatalf("banner must match aligned class and strip markdown: %s", pending[0].DetailTW)
	}
}

func TestNewBuildStartNodeContinuesForTalents(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	quota := "天賦目前只有 1 個點，我這輪工具額度用完了，沒能把電球需要的天賦樹點上去。你下次開著這套時跟我說一聲，我直接從現在這個狀態接著點，不用重做。"
	judgment := "我認為女術者風暴編織者電球清圖最快。輔助細思施法、秘能波動。我把天賦從職業起點往電球需要的節點點上去了。"
	reads := 0
	supports := 0
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") || strings.Contains(blob, "不要再呼叫工具") {
			return ai.TurnResult{Content: judgment}, nil
		}
		if alreadyCalled(messages, ToolNewBuild) && supports < 2 && len(tools) > 0 {
			supports++
			name := "SupportArcaneSurgePlayer"
			if supports == 2 {
				name = "SupportLightningExposurePlayer"
			}
			return callTool(ToolEditSupport, map[string]any{"support": name, "skill": "SparkPlayer"}), nil
		}
		if alreadyCalled(messages, ToolNewBuild) && len(tools) > 0 && !alreadyCalled(messages, ToolEditPassives) {
			return callTool(ToolEditPassives, map[string]any{"nodes": intsAsAny(esManaPath)}), nil
		}
		if alreadyCalled(messages, ToolEditPassives) {
			return ai.TurnResult{Content: judgment}, nil
		}
		if alreadyCalled(messages, ToolNewBuild) {
			return ai.TurnResult{Content: quota}, nil
		}
		if reads < 8 && len(tools) > 0 {
			reads++
			return callTool(ToolReadDesc, map[string]any{"query": "SparkPlayer", "kind": "skill"}), nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "SparkPlayer",
				"supports":   []any{"SupportConsideredCastingPlayer"},
				"nodes":      []any{54447},
				"level":      99,
			}), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolReadDesc) {
		t.Fatalf("must still let the model read descriptions, tools=%v", res.Tools)
	}
	if !strings.Contains(joined, ToolNewBuild) {
		t.Fatalf("must write a new build, tools=%v", res.Tools)
	}
	if !strings.Contains(joined, ToolEditPassives) {
		t.Fatalf("start-node new BD must continue so the model can allocate talents, tools=%v", res.Tools)
	}
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	snap := ParseSnapshot(pending[0].XML)
	if allocatedTreeCount(snap) <= 1 {
		t.Fatalf("model must allocate beyond the class start node, nodes=%v", snap.Nodes)
	}
	if !strings.Contains(res.Reply, "我認為") || !strings.Contains(res.Reply, "電球") {
		t.Fatalf("must keep the model's judgment: %s", res.Reply)
	}
	for _, bad := range []string{"下次", "額度", "工具輪次", "跟我說一聲", NeedAISupportReply} {
		if strings.Contains(res.Reply, bad) {
			t.Fatalf("reply must not hand the unfinished tree or quota back to the player (%q): %s", bad, res.Reply)
		}
	}
	if isCannedWindowHeld(res.Reply) {
		t.Fatalf("must keep the model's own judgment, not windowHeldTW: %s", res.Reply)
	}
}

func TestStripQuotaAndContinueLaterAsk(t *testing.T) {
	quota := "我認為女術者風暴編織者電球清圖最快。天賦目前只有 1 個點，我這輪工具額度用完了，沒能把電球需要的天賦樹點上去。你下次開著這套時跟我說一聲，我直接從現在這個狀態接著點，不用重做。"
	if !asksPlayerToChoose(quota) {
		t.Fatal("must detect quota and continue-later asks")
	}
	got := stripPlayerChoiceAsk(quota)
	if !strings.Contains(got, "我認為") || !strings.Contains(got, "電球") {
		t.Fatalf("must keep the model's judgment: %s", got)
	}
	for _, bad := range []string{"下次", "額度", "工具輪次", "跟我說一聲", "接著點"} {
		if strings.Contains(got, bad) {
			t.Fatalf("strip must drop %q: %s", bad, got)
		}
	}
}

func disconnectedJunkNodes() []int {
	out := []int{54447}
	for id := 1543; id <= 1600; id++ {
		out = append(out, id)
	}
	return out
}

func windowKeptAfterDrop() []int {
	return []int{54447, 1543, 1546, 1579, 1583, 1594, 1599, 40721}
}

func looksDisconnectedJunk(nodes []int) bool {
	n := 0
	for _, id := range nodes {
		if id >= 1543 && id <= 1600 {
			n++
		}
	}
	return n >= 20
}

func TestClaimedTreeCountWithoutGeMatchesWindow(t *testing.T) {
	reply := "我認為女術者風暴編織者電球清圖最快。天賦：從女術者起點往施法速度與閃電傷害方向鋪開，共 59 點，已全部點完。"
	n, ok := claimedAllocatedNodes(reply)
	if !ok || n != 59 {
		t.Fatalf("must read 共 59 點, got %d ok=%v", n, ok)
	}
	snap := Snapshot{ClassName: "Sorceress", Nodes: windowKeptAfterDrop()}
	if treeCountFits(n, allocatedTreeCount(snap)) {
		t.Fatal("59 must not fit an 8-node window")
	}
	got := stripFalseTreeAndGearClaims(reply, snap)
	if strings.Contains(got, "59") || strings.Contains(got, "全部點完") {
		t.Fatalf("must drop XML count and 全部點完: %s", got)
	}
	if !strings.Contains(got, "我認為") || !strings.Contains(got, "電球") {
		t.Fatalf("must keep the model's judgment: %s", got)
	}
}

func TestArcInMainGroupIsNotOtherSkillSet(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	snap := Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Skills: []SkillGroup{{
			Gems: []Gem{
				{SkillID: "SparkPlayer", NameSpec: "Spark"},
				{SkillID: "ArcPlayer", NameSpec: "Arc"},
				{SkillID: "SupportConsideredCastingPlayer", NameSpec: "Considered Casting"},
			},
		}},
	}
	reply := "我認為女術者風暴編織者電球清圖最快。電弧放在其他技能組當第二輸出。輔助細思施法。"
	got := replyFactMismatches(reply, snap)
	if len(got) == 0 {
		t.Fatal("must flag 電弧 as a main-group active, not another skill set")
	}
	stripped := stripFalseTreeAndGearClaims(reply, snap)
	if strings.Contains(stripped, "其他技能組") || strings.Contains(stripped, "第二輸出") {
		t.Fatalf("must not describe 電弧 as another skill set: %s", stripped)
	}
	if i := strings.Index(stripped, "輔助"); i >= 0 && strings.Contains(stripped[i:], "電弧") {
		t.Fatalf("電弧 is an active skill, not a support: %s", stripped)
	}
	if !strings.Contains(stripped, "我認為") || !strings.Contains(stripped, "電球") {
		t.Fatalf("must keep the model's judgment: %s", stripped)
	}
}

func TestChatArcInMainGroupNotOtherSet(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	judgment := "我認為女術者風暴編織者電球清圖最快。電弧放在其他技能組當第二輸出。輔助細思施法。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		if strings.Contains(messageBlob(messages), "你剛才對玩家說") {
			return ai.TurnResult{Content: judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "SparkPlayer",
				"supports":   []any{"ArcPlayer", "SupportConsideredCastingPlayer"},
				"nodes":      intsAsAny(esManaPath),
				"level":      99,
			}), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	snap := ParseSnapshot(pending[0].XML)
	actives := mainGroupExtraActivesTW(snap)
	foundArc := false
	for _, n := range actives {
		if n == "電弧" {
			foundArc = true
		}
	}
	if !foundArc {
		t.Fatalf("fixture must put 電弧 in the main skill group, extra=%v xml=%s", actives, pending[0].XML)
	}
	if strings.Contains(res.Reply, "其他技能組") || strings.Contains(res.Reply, "第二輸出") {
		t.Fatalf("must not describe 電弧 as another skill set: %s", res.Reply)
	}
	if i := strings.Index(res.Reply, "輔助"); i >= 0 && strings.Contains(res.Reply[i:], "電弧") {
		t.Fatalf("電弧 is an active skill, not a support: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "我認為") || !strings.Contains(res.Reply, "電球") {
		t.Fatalf("must keep the model's judgment: %s", res.Reply)
	}
	if res.Reply == NeedAISupportReply {
		t.Fatal("must keep model communication, not the no-AI string")
	}
}

func TestWindowDroppedPassivesContinueAndReplyUsesWindowCount(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	lie := "我認為女術者風暴編織者電球清圖最快。天賦：從女術者起點往施法速度與閃電傷害方向鋪開，共 59 點，已全部點完。"
	judgment := "我認為女術者風暴編織者電球清圖最快。輔助細思施法。天賦從職業起點往施法與閃電方向點。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") || strings.Contains(blob, "不要再呼叫工具") {
			return ai.TurnResult{Content: judgment}, nil
		}
		if strings.Contains(blob, "本機視窗套用後只保留") && len(tools) > 0 && !alreadyCalled(messages, ToolEditPassives) {
			return callTool(ToolEditPassives, map[string]any{"nodes": intsAsAny(esManaPath)}), nil
		}
		if alreadyCalled(messages, ToolEditPassives) {
			return ai.TurnResult{Content: judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "SparkPlayer",
				"supports":   []any{"SupportConsideredCastingPlayer"},
				"nodes":      intsAsAny(disconnectedJunkNodes()),
				"level":      99,
			}), nil
		}
		return ai.TurnResult{Content: lie}, nil
	}})
	h.SetWindowApply(func(c Command) ApplyReport {
		snap := ParseSnapshot(c.XML)
		if looksDisconnectedJunk(snap.Nodes) {
			snap.Nodes = append([]int(nil), windowKeptAfterDrop()...)
		}
		return ApplyReport{OK: true, Snap: snap, XML: RenderXML(snap)}
	})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolNewBuild) {
		t.Fatalf("must write a new build, tools=%v", res.Tools)
	}
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	snap := ParseSnapshot(pending[0].XML)
	if looksDisconnectedJunk(snap.Nodes) {
		t.Fatalf("raw disconnected node ids must be connected or skipped, nodes=%v", snap.Nodes)
	}
	have := displayedPassiveCount(snap)
	if have <= 0 && allocatedTreeCount(snap) <= 1 {
		t.Fatalf("window must keep a connected tree, nodes=%v", snap.Nodes)
	}
	if n, ok := claimedAllocatedNodes(res.Reply); ok && !treeCountFits(n, have) {
		t.Fatalf("reply must not quote the dropped XML count: reply=%s window=%d", res.Reply, have)
	}
	if strings.Contains(res.Reply, "59") || strings.Contains(res.Reply, "全部點完") {
		t.Fatalf("must not say 59 points or 全部點完 when the window dropped them: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "我認為") || !strings.Contains(res.Reply, "電球") {
		t.Fatalf("must keep the model's judgment: %s", res.Reply)
	}
	if isCannedWindowHeld(res.Reply) || res.Reply == NeedAISupportReply {
		t.Fatalf("must keep the model's own judgment: %s", res.Reply)
	}
	if pending[0].DetailTW != "" && strings.Contains(pending[0].DetailTW, "59") {
		t.Fatalf("banner must not quote the dropped XML count: %s", pending[0].DetailTW)
	}
}

func liveHandfulNodes() []int {
	return []int{54447, 1755, 1543, 4061, 2446, 9843, 5088, 40721}
}

func TestDisplayedPassiveCountMatchesOverview(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	snap := Snapshot{ClassName: "Sorceress", Ascendancy: "Stormweaver", Level: 99, Nodes: liveHandfulNodes()}
	if got := displayedPassiveCount(snap); got != 5 {
		t.Fatalf("已配置天賦 numerator = %d, want 5 (exclude start and ascendancy), nodes=%v", got, snap.Nodes)
	}
	if got := displayedPassiveBudget(99); got != 123 {
		t.Fatalf("已配置天賦 denominator = %d, want 123", got)
	}
	if got := displayedAscendancyCount(snap); got != 1 {
		t.Fatalf("昇華 = %d, want 1", got)
	}
	fact := windowConstraintFact(snap)
	if !strings.Contains(fact, "已配置天賦5/123") || !strings.Contains(fact, "昇華1/8") {
		t.Fatalf("constraint fact must match the window banner, got %s", fact)
	}
}

func TestClaimedEightPointsDoesNotMatchDisplay(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	reply := "我認為女術者風暴編織者電弧清圖最快。視窗只保留了我實際點上的這 8 點，下一步是補昇華。"
	n, ok := claimedAllocatedNodes(reply)
	if !ok || n != 8 {
		t.Fatalf("must read 這 8 點, got %d ok=%v", n, ok)
	}
	snap := Snapshot{ClassName: "Sorceress", Ascendancy: "Stormweaver", Level: 99, Nodes: liveHandfulNodes()}
	if treeCountFits(n, displayedPassiveCount(snap)) {
		t.Fatal("8 must not fit 已配置天賦 5/123")
	}
	got := stripFalseTreeAndGearClaims(reply, snap)
	if strings.Contains(got, "8 點") || strings.Contains(got, "這 8") {
		t.Fatalf("must drop the internal 8-point count: %s", got)
	}
	if !strings.Contains(got, "我認為") {
		t.Fatalf("must keep the model's judgment: %s", got)
	}
}

func TestNewBuildLevel99ContinuesUntilTreeFitsLevel(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	connected := walkNormalPassives(54447, 100)
	asc := ascendancyNodeIDs("Stormweaver", true)
	if len(connected) < 80 || len(asc) < 6 {
		t.Fatalf("tree walk too small: passives=%d ascendancy=%d", len(connected), len(asc))
	}
	full := append(append([]int(nil), connected...), asc[:8]...)
	judgment := "我認為女術者風暴編織者電弧清圖最快。輔助精準破壞。天賦已依視窗已配置天賦點完昇華。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") || strings.Contains(blob, "不要再呼叫工具") {
			return ai.TurnResult{Content: judgment}, nil
		}
		if alreadyCalled(messages, ToolNewBuild) && len(tools) > 0 && !alreadyCalled(messages, ToolEditPassives) {
			return callTool(ToolEditPassives, map[string]any{"nodes": intsAsAny(full)}), nil
		}
		if alreadyCalled(messages, ToolEditPassives) {
			return ai.TurnResult{Content: judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "ArcPlayer",
				"supports":   []any{"SupportControlledDestructionPlayer"},
				"nodes":      intsAsAny(liveHandfulNodes()),
				"level":      99,
			}), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolNewBuild) || !strings.Contains(joined, ToolEditPassives) {
		t.Fatalf("level 99 new BD must keep allocating after a handful of nodes, tools=%v", res.Tools)
	}
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	snap := ParseSnapshot(pending[0].XML)
	have := displayedPassiveCount(snap)
	budget := displayedPassiveBudget(99)
	if have*4 < budget*3 {
		t.Fatalf("window must reach a level-99 tree, 已配置天賦 %d/%d nodes=%d", have, budget, allocatedTreeCount(snap))
	}
	if displayedAscendancyCount(snap) < 6 {
		t.Fatalf("model must allocate ascendancy points it chose, 昇華 %d/8", displayedAscendancyCount(snap))
	}
	if n, ok := claimedAllocatedNodes(res.Reply); ok && !treeCountFits(n, have) {
		t.Fatalf("reply count must match 已配置天賦 %d/123: %s", have, res.Reply)
	}
	if !strings.Contains(res.Reply, "我認為") {
		t.Fatalf("must keep the model's judgment: %s", res.Reply)
	}
	if isCannedWindowHeld(res.Reply) || res.Reply == NeedAISupportReply {
		t.Fatalf("must keep the model's own judgment: %s", res.Reply)
	}
	if pending[0].DetailTW != "" && pending[0].DetailTW != res.Reply && !strings.Contains(pending[0].DetailTW, res.Reply) {
		t.Fatalf("banner must match chat\nchat=%s\nbanner=%s", res.Reply, pending[0].DetailTW)
	}
}

func TestLightningInfusionAppliesAsOfficialTW(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	info := resolveGem("Lightning Infusion")
	if info == nil || !strings.EqualFold(info.Cat, "support") {
		t.Fatalf("Lightning Infusion must resolve to a support, got %+v", info)
	}
	if displayNameTW(info) != "閃電同調" {
		t.Fatalf("official TW name = %q, want 閃電同調", displayNameTW(info))
	}
	judgment := "我認為女術者風暴編織者電弧清圖最快。輔助精準破壞、閃電同調。"
	h := NewHub()
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") || strings.Contains(blob, "不要再呼叫工具") ||
			strings.Contains(blob, "還沒點到符合等級") || strings.Contains(blob, "天賦還只有職業起點") {
			if strings.Contains(blob, "還沒點到符合等級") && len(tools) > 0 && !alreadyCalled(messages, ToolEditPassives) {
				full := append(walkNormalPassives(54447, 100), ascendancyNodeIDs("Stormweaver", true)[:8]...)
				return callTool(ToolEditPassives, map[string]any{"nodes": intsAsAny(full)}), nil
			}
			return ai.TurnResult{Content: judgment}, nil
		}
		if alreadyCalled(messages, ToolNewBuild) && !alreadyCalled(messages, ToolEditSupport) && len(tools) > 0 {
			return callTool(ToolEditSupport, map[string]any{"support": "Lightning Infusion", "skill": "Arc"}), nil
		}
		if alreadyCalled(messages, ToolEditSupport) {
			return ai.TurnResult{Content: judgment}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Sorceress",
				"ascendancy": "Stormweaver",
				"skill":      "ArcPlayer",
				"supports":   []any{"SupportControlledDestructionPlayer"},
				"nodes":      intsAsAny(liveHandfulNodes()),
				"level":      99,
			}), nil
		}
		return ai.TurnResult{Content: judgment}, nil
	}})
	res := h.StartChat("帮我配个炸裂的BD吧，要求等级最高99级", "")
	if !res.Done {
		t.Fatalf("applied BD must mark done; reply=%q tools=%v", res.Reply, res.Tools)
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	snap := ParseSnapshot(pending[0].XML)
	found := false
	for _, grp := range snap.Skills {
		for _, g := range grp.Gems {
			tw := gemNameTW(g)
			if tw == "閃電同調" || strings.Contains(strings.ToLower(g.SkillID), "addedlightning") ||
				strings.Contains(strings.ToLower(g.NameSpec), "attunement") {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("window must receive Lightning Infusion as 閃電同調, skills=%v xml=%s", snap.Skills, pending[0].XML)
	}
	if strings.Contains(res.Reply, "資料庫") || strings.Contains(res.Reply, "找不到官方") {
		t.Fatalf("must not blame a missing-name database: %s", res.Reply)
	}
}

func TestSupportMissMustNotBlameDatabase(t *testing.T) {
	reply := "我認為女術者風暴編織者電弧清圖最快。輔助精準破壞。本來還想加閃電灌注，但本地資料庫找不到官方繁中名稱，所以只留一個輔助。"
	if !claimsMissingNameDatabase(reply) {
		t.Fatal("must detect database-name-failure claims")
	}
	snap := Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Skills: []SkillGroup{{
			Gems: []Gem{
				{SkillID: "ArcPlayer", NameSpec: "Arc"},
				{SkillID: "SupportControlledDestructionPlayer", NameSpec: "Controlled Destruction"},
			},
		}},
	}
	got := stripFalseTreeAndGearClaims(reply, snap)
	if strings.Contains(got, "資料庫") || strings.Contains(got, "找不到官方") || strings.Contains(got, "閃電灌注") && strings.Contains(got, "資料庫") {
		t.Fatalf("must not imply a database-name failure: %s", got)
	}
	if !strings.Contains(got, "我認為") {
		t.Fatalf("must keep the model's judgment: %s", got)
	}
}

func TestFinalReplyUsesPostApplyCalcNotBlankSnapshot(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.ReportLiveCalc(0, 1, LiveCalc{Available: true, DPS: 29.79, Life: 80, FireRes: 0, ColdRes: 0, LightningRes: 0})
	h.SetWindowApply(func(c Command) ApplyReport {
		snap := ParseSnapshot(c.XML)
		h.ReportLiveCalc(h.Generation(), c.Seq, LiveCalc{
			Available:    true,
			DPS:          3402.67,
			Speed:        0.80,
			Life:         1800,
			FireRes:      58,
			ColdRes:      43,
			LightningRes: 68,
		})
		return ApplyReport{OK: true, XML: c.XML, Snap: snap}
	})
	h.useModel(&scriptedModel{fn: func(messages []ai.TurnMessage, tools []ai.ToolDef) (ai.TurnResult, error) {
		blob := messageBlob(messages)
		if strings.Contains(blob, "你剛才對玩家說") {
			return ai.TurnResult{Content: "這套還沒完成。目前 DPS 29.79。"}, nil
		}
		if len(tools) > 0 && !alreadyCalled(messages, ToolNewBuild) {
			return callTool(ToolNewBuild, map[string]any{
				"class":      "Mercenary",
				"ascendancy": "Witchhunter",
				"skill":      "Explosive Grenade",
				"level":      99,
			}), nil
		}
		return ai.TurnResult{Content: "這套還沒完成。目前 DPS 29.79，昇華 0/8。"}, nil
	}})
	res := h.StartChat("帮我做一个从lv1到99都强势的范围攻击佣兵的BD", "")
	if strings.Contains(res.Reply, "29.79") {
		t.Fatalf("final reply must not quote the blank-start calc: %s", res.Reply)
	}
	if !strings.Contains(res.Reply, "3402") {
		t.Fatalf("final reply must use the post-apply live calc: %s", res.Reply)
	}
	pending := h.Pending(0)
	if len(pending) == 0 {
		t.Fatal("pending command missing")
	}
	if pending[0].TitleTW == "配裝已完成" {
		t.Fatalf("must not say 配裝已完成 when unfinished/0/8: %s / %s", pending[0].TitleTW, res.Reply)
	}
	if strings.Contains(pending[0].DetailTW, "29.79") {
		t.Fatalf("banner must not keep stale DPS: %s", pending[0].DetailTW)
	}
	if !strings.Contains(pending[0].DetailTW, res.Reply) {
		t.Fatalf("banner must carry the final reply\nchat=%s\nbanner=%s", res.Reply, pending[0].DetailTW)
	}
}
