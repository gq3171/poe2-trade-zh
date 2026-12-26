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
		if m.DpsAt20 != nil || m.PdpsAt20 != nil {
			fmt.Fprintf(&b, " [換算 20%% 品質約: 總DPS %g / 物DPS %g]", derefFloat(m.DpsAt20), derefFloat(m.PdpsAt20))
		}
		b.WriteString("\n")
	}
	qDef := []string{}
	if m.ArmourAt20 != nil {
		qDef = append(qDef, fmt.Sprintf("護甲 %g", *m.ArmourAt20))
	}
	if m.EvasionAt20 != nil {
		qDef = append(qDef, fmt.Sprintf("閃避 %g", *m.EvasionAt20))
	}
	if m.ESAt20 != nil {
		qDef = append(qDef, fmt.Sprintf("能量護盾 %g", *m.ESAt20))
	}
	if len(qDef) > 0 {
		fmt.Fprintf(&b, "20%% 品質換算防禦（Trade2 防具篩選預設已按滿品質計算）: %s\n", strings.Join(qDef, " / "))
	}
	return b.String()
}

func derefFloat(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func itemExtraContextLines(it ItemPayload) string {
	var b strings.Builder
	if it.Quality != nil && *it.Quality > 0 {
		if it.QualityType != "" {
			fmt.Fprintf(&b, "品質: +%d%%（催化劑類型：%s）\n", *it.Quality, it.QualityType)
		} else {
			fmt.Fprintf(&b, "品質: +%d%%\n", *it.Quality)
		}
	}
	states := []string{}
	if it.Fractured {
		states = append(states, "破裂之物（已鎖定關鍵詞綴，極高做裝胚子價值）")
	}
	if it.Sanctified {
		states = append(states, "聖化的（Sanctified，Roll 範圍突破上限且不可再改造）")
	}
	if it.TwiceCorrupted {
		states = append(states, "雙重已汙染（Twice Corrupted）")
	}
	if it.Desecrated {
		states = append(states, "褻瀆（Desecrated）")
	}
	if it.Mutated {
		states = append(states, "突變（Mutated / Cultivated）")
	}
	if it.Mirrored {
		states = append(states, "已複製（Mirrored，不可改造）")
	}
	if it.Unidentified {
		states = append(states, "未鑑定（Unidentified）")
	}
	if len(states) > 0 {
		fmt.Fprintf(&b, "特殊狀態: %s\n", strings.Join(states, "；"))
	}
	if it.GrantedSkill != "" {
		if it.GrantedSkillLevel != nil {
			fmt.Fprintf(&b, "賦予技能: 等級 %d %s", *it.GrantedSkillLevel, it.GrantedSkill)
		} else {
			fmt.Fprintf(&b, "賦予技能: %s", it.GrantedSkill)
		}
		if it.GrantedSkillStatID != "" {
			fmt.Fprintf(&b, " (statId: %s)", it.GrantedSkillStatID)
		}
		b.WriteString("\n")
	}
	if len(it.RuneMods) > 0 {
		fmt.Fprintf(&b, "已鑲嵌符文／靈魂核心（%d 條，共 %d 孔；面板 DPS/防禦/抗性已被符文拉高，比價時請區分裸裝底力與符文膨脹）: %s\n",
			len(it.RuneMods), it.Sockets, strings.Join(it.RuneMods, "；"))
	}
	if it.GemLevel != nil || it.GemSockets > 0 {
		parts := []string{}
		if it.GemLevel != nil {
			parts = append(parts, fmt.Sprintf("等級 Lv %d", *it.GemLevel))
		}
		if it.GemSockets > 0 {
			parts = append(parts, fmt.Sprintf("輔助插槽 %d 孔", it.GemSockets))
		}
		fmt.Fprintf(&b, "技能寶石資訊: %s\n", strings.Join(parts, "、"))
	}
	if it.WaystoneTier != nil || it.MapPackSize != nil || it.MapIIR != nil || it.MapRareMonsters != nil || it.MapRevives != nil || it.MapBonus != nil {
		parts := []string{}
		if it.WaystoneTier != nil {
			parts = append(parts, fmt.Sprintf("階級 T%d", *it.WaystoneTier))
		}
		if it.MapPackSize != nil {
			parts = append(parts, fmt.Sprintf("怪物群 +%d%%", *it.MapPackSize))
		}
		if it.MapIIR != nil {
			parts = append(parts, fmt.Sprintf("物品稀有度 +%d%%", *it.MapIIR))
		}
		if it.MapRareMonsters != nil {
			parts = append(parts, fmt.Sprintf("稀有怪 +%d%%", *it.MapRareMonsters))
		}
		if it.MapRevives != nil {
			parts = append(parts, fmt.Sprintf("復活次數 %d", *it.MapRevives))
		}
		if it.MapBonus != nil {
			parts = append(parts, fmt.Sprintf("換界石掉落 +%d%%", *it.MapBonus))
		}
		fmt.Fprintf(&b, "換界石資訊: %s\n", strings.Join(parts, "、"))
	}
	if it.TabletUses != nil {
		fmt.Fprintf(&b, "碑牌剩餘使用次數: %d 次（pseudo.pseudo_number_of_uses_remaining）\n", *it.TabletUses)
	}
	if it.CharmSlots != nil {
		fmt.Fprintf(&b, "腰帶護符欄位: %d 欄（3 欄為極高溢價點）\n", *it.CharmSlots)
	}
	if it.Pseudo != nil {
		p := []string{}
		if it.Pseudo.TotalEleRes > 0 {
			p = append(p, fmt.Sprintf("總元素抗性 +%d%%", it.Pseudo.TotalEleRes))
		}
		if it.Pseudo.TotalChaosRes > 0 {
			p = append(p, fmt.Sprintf("混沌抗性 +%d%%", it.Pseudo.TotalChaosRes))
		}
		if it.Pseudo.TotalLife > 0 {
			p = append(p, fmt.Sprintf("總最大生命 +%d", it.Pseudo.TotalLife))
		}
		if it.Pseudo.TotalAttributes > 0 {
			p = append(p, fmt.Sprintf("總能力值 +%d", it.Pseudo.TotalAttributes))
		}
		if len(p) > 0 {
			fmt.Fprintf(&b, "彙總 Pseudo 數值（不含符文）: %s\n", strings.Join(p, "、"))
		}
	}
	return b.String()
}
