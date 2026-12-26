package ai

import (
	"strings"
	"testing"
)

func affixSample() ItemPayload {
	openP, openS := 1, 1
	return ItemPayload{
		Name: "魔域 靈指", BaseType: "教徒護手", Rarity: "Rare",
		PrefixCount: 2, SuffixCount: 2, OpenPrefixes: &openP, OpenSuffixes: &openS, HasAffixInfo: true,
		Mods: []ModPayload{
			{Index: 0, Text: "+40%冰冷抗性", AffixType: "suffix", Tier: 1, RollRange: "36-40", Tags: []string{"冰冷", "抗性"}},
			{Index: 1, Text: "+78護甲值", AffixType: "prefix", Tier: 2, RollRange: "70-85"},
		},
	}
}

func TestAffixFieldsInSelectModsPrompt(t *testing.T) {
	prompt := selectModsUserPrompt(SelectModsRequest{Item: affixSample()})
	for _, want := range []string{"[後 T1] +40%冰冷抗性 (區間 36-40)", "[前 T2] +78護甲值 (區間 70-85)", "2前2後", "空前綴 1"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("select prompt missing %q\n%s", want, prompt)
		}
	}
	sys := selectModsPrompt()
	if !strings.Contains(sys, "T1 是最高") {
		t.Fatalf("select system prompt missing tier reminder")
	}
}

func TestAffixFieldsInAgentPrompt(t *testing.T) {
	prompt := itemContextPrompt(EvaluateRequest{Item: affixSample()}, "")
	for _, want := range []string{"[後 T1] +40%冰冷抗性 (區間 36-40)", "2前2後"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("agent prompt missing %q\n%s", want, prompt)
		}
	}
	if !strings.Contains(agentSystemPrompt(), "T1 是最高") {
		t.Fatalf("agent system prompt missing tier reminder")
	}
}
