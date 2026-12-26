package ai

import (
	"fmt"
	"strings"
)

func affixLabel(mod ModPayload) string {
	kind := ""
	switch mod.AffixType {
	case "prefix":
		kind = "前"
	case "suffix":
		kind = "後"
	case "implicit":
		kind = "固"
	case "enchant":
		kind = "附"
	case "rune":
		kind = "符"
	case "fractured":
		kind = "裂"
	case "desecrated":
		kind = "褻"
	}
	if kind == "" && mod.Tier == 0 {
		return ""
	}
	if mod.Tier > 0 {
		if kind == "" {
			return fmt.Sprintf("[T%d]", mod.Tier)
		}
		return fmt.Sprintf("[%s T%d]", kind, mod.Tier)
	}
	return "[" + kind + "]"
}

func formatModForPrompt(mod ModPayload) string {
	label := affixLabel(mod)
	text := mod.Text
	if label != "" {
		text = label + " " + text
	}
	if mod.RollRange != "" {
		text += " (區間 " + mod.RollRange + ")"
	}
	return text
}

func affixSummaryLine(it ItemPayload) string {
	if !it.HasAffixInfo {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "詞綴結構：%d前%d後", it.PrefixCount, it.SuffixCount)
	if it.OpenPrefixes != nil || it.OpenSuffixes != nil {
		op, os := 0, 0
		if it.OpenPrefixes != nil {
			op = *it.OpenPrefixes
		}
		if it.OpenSuffixes != nil {
			os = *it.OpenSuffixes
		}
		fmt.Fprintf(&b, "，空前綴 %d，空後綴 %d", op, os)
	}
	b.WriteString("\n")
	return b.String()
}

func socketSummaryLine(it ItemPayload) string {
	if it.Sockets <= 0 {
		return ""
	}
	return fmt.Sprintf("插槽數: %d 孔\n", it.Sockets)
}
