package ai

import (
	"fmt"
	"strings"
)

func formatSampleSummary(row fetchedListing) string {
	parts := []string{}
	if row.DPS > 0 || row.PDPS > 0 || row.EDPS > 0 {
		parts = append(parts, fmt.Sprintf("DPS %g (物%g/元%g)", row.DPS, row.PDPS, row.EDPS))
	}
	if row.Armour > 0 {
		parts = append(parts, fmt.Sprintf("護甲 %g", row.Armour))
	}
	if row.Evasion > 0 {
		parts = append(parts, fmt.Sprintf("閃避 %g", row.Evasion))
	}
	if row.ES > 0 {
		parts = append(parts, fmt.Sprintf("能量護盾 %g", row.ES))
	}
	if row.Sockets > 0 {
		parts = append(parts, fmt.Sprintf("%d孔", row.Sockets))
	}
	if row.Ilvl > 0 {
		parts = append(parts, fmt.Sprintf("iLv %d", row.Ilvl))
	}
	if row.Corrupted {
		parts = append(parts, "已汙染")
	}
	if len(row.Mods) > 0 {
		parts = append(parts, strings.Join(row.Mods, ", "))
	}
	return strings.Join(parts, " | ")
}

func corruptionStatusLine(corrupted bool) string {
	if corrupted {
		return "腐化狀態: 已汙染（不可再做裝）\n"
	}
	return "腐化狀態: 未汙染（裝備名稱裡的「腐化」等字不代表已汙染）\n"
}

func exactStatsLine(m ItemMetrics) string {
	if m.TotalDps == nil && m.Pdps == nil && m.Edps == nil && m.Armour == nil && m.Evasion == nil && m.ES == nil {
		return ""
	}
	var b strings.Builder
	if m.TotalDps != nil {
		fmt.Fprintf(&b, "總 DPS %g", *m.TotalDps)
		if m.Pdps != nil || m.Edps != nil {
			pd, ed := 0.0, 0.0
			if m.Pdps != nil {
				pd = *m.Pdps
			}
			if m.Edps != nil {
				ed = *m.Edps
			}
			fmt.Fprintf(&b, " (物理 %g / 元素 %g)", pd, ed)
		}
		b.WriteString("\n")
	}
	return b.String()
}
