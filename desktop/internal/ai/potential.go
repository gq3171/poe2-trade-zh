package ai

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// ItemPotential summarizes local 20% quality & rune socket potential without extra requests.
type ItemPotential struct {
	Show          bool     `json:"show"`
	Category      string   `json:"category,omitempty"`
	Headline      string   `json:"headline,omitempty"`
	Details       []string `json:"details,omitempty"`
	CorruptedNote string   `json:"corruptedNote,omitempty"`
}

// CraftingGuide holds deterministic local crafting / upgrade tips in Traditional Chinese.
type CraftingGuide struct {
	Show bool     `json:"show"`
	Tips []string `json:"tips,omitempty"`
}

var (
	reLocalIncPhysTW = regexp.MustCompile("增加\\s*([0-9]+(?:\\.[0-9]+)?)%\\s*物理傷害")
	reLocalIncPhysEN = regexp.MustCompile("(?i)([0-9]+(?:\\.[0-9]+)?)%\\s*increased\\s+Physical\\s+Damage")
)

func isNonEquipmentItem(it ItemPayload) bool {
	cls := strings.ToLower(strings.TrimSpace(it.ItemClass))
	cat := strings.ToLower(strings.TrimSpace(it.TradeCategory))
	rarity := strings.ToLower(strings.TrimSpace(it.Rarity))
	if rarity == "currency" || rarity == "gem" {
		return true
	}
	for _, kw := range []string{
		"currency", "通貨", "gem", "寶石", "waystone", "換界石",
		"tablet", "碑牌", "relic", "聖物", "flask", "藥劑", "charm", "護符",
		"omen", "預兆", "rune", "符文", "soul core", "靈魂核心", "catalyst", "催化劑",
	} {
		if strings.Contains(cls, kw) || strings.Contains(cat, kw) {
			return true
		}
	}
	if it.WaystoneTier != nil || it.TabletUses != nil || it.GemLevel != nil {
		return true
	}
	return false
}

func isAmuletItem(it ItemPayload) bool {
	cls := strings.ToLower(it.ItemClass)
	cat := strings.ToLower(it.TradeCategory)
	return strings.Contains(cls, "項鍊") || strings.Contains(cls, "amulet") || strings.Contains(cat, "amulet")
}

func isJewelleryItem(it ItemPayload) bool {
	cls := strings.ToLower(it.ItemClass)
	cat := strings.ToLower(it.TradeCategory)
	for _, kw := range []string{"項鍊", "amulet", "戒指", "ring", "腰帶", "belt", "珠寶", "jewel"} {
		if strings.Contains(cls, kw) || strings.Contains(cat, kw) {
			return true
		}
	}
	return false
}

func isWeaponItem(it ItemPayload) bool {
	if it.Metrics.TotalDps != nil && *it.Metrics.TotalDps > 0 {
		return true
	}
	if it.Metrics.Pdps != nil && *it.Metrics.Pdps > 0 {
		return true
	}
	cat := strings.ToLower(it.TradeCategory)
	return strings.HasPrefix(cat, "weapon")
}

func isArmourItem(it ItemPayload) bool {
	m := it.Metrics
	if (m.Armour != nil && *m.Armour > 0) || (m.Evasion != nil && *m.Evasion > 0) || (m.ES != nil && *m.ES > 0) {
		return true
	}
	cat := strings.ToLower(it.TradeCategory)
	return strings.HasPrefix(cat, "armour")
}

func isLockedItem(it ItemPayload) (bool, string) {
	if it.TwiceCorrupted {
		return true, "裝備為雙重已汙染，品質與插槽已鎖定無法再加工"
	}
	if it.Corrupted {
		return true, "裝備已汙染，品質與插槽已鎖定無法再加工"
	}
	if it.Mirrored {
		return true, "裝備已複製（Mirrored），無法再打品質、開槽或加工"
	}
	if it.Sanctified {
		return true, "裝備已聖化（Sanctified），詞綴與品質已鎖定無法再改造"
	}
	return false, ""
}

func parseExistingIncPhys(it ItemPayload) float64 {
	total := 0.0
	for _, m := range it.Mods {
		if isRuneGroup(m.Group) {
			continue
		}
		if sm := reLocalIncPhysTW.FindStringSubmatch(m.Text); len(sm) >= 2 {
			if v, err := strconv.ParseFloat(sm[1], 64); err == nil {
				total += v
			}
		} else if sm := reLocalIncPhysEN.FindStringSubmatch(m.Text); len(sm) >= 2 {
			if v, err := strconv.ParseFloat(sm[1], 64); err == nil {
				total += v
			}
		}
	}
	return total
}

// ComputeItemPotential calculates local 20% quality & rune potential for weapons, armour, and jewellery.
func ComputeItemPotential(it ItemPayload) ItemPotential {
	if isNonEquipmentItem(it) {
		return ItemPotential{}
	}
	locked, lockedMsg := isLockedItem(it)
	q := 0
	if it.Quality != nil && *it.Quality > 0 {
		q = *it.Quality
	}
	emptySockets := it.Sockets - it.SocketedCount
	if emptySockets < 0 {
		emptySockets = 0
	}

	// 1. Weapons with attack DPS
	if isWeaponItem(it) && ((it.Metrics.TotalDps != nil && *it.Metrics.TotalDps > 0) || (it.Metrics.Pdps != nil && *it.Metrics.Pdps > 0)) {
		curDps := derefFloat(it.Metrics.TotalDps)
		curPdps := derefFloat(it.Metrics.Pdps)
		curEdps := derefFloat(it.Metrics.Edps)
		curChaos := derefFloat(it.Metrics.ChaosDps)
		if curDps <= 0 {
			curDps = curPdps + curEdps + curChaos
		}
		out := ItemPotential{Show: true, Category: "weapon"}
		if locked {
			out.Headline = fmt.Sprintf("當前 DPS %g（物 %g / 元 %g）", round1(curDps), round1(curPdps), round1(curEdps))
			out.CorruptedNote = lockedMsg
			return out
		}

		dps20 := curDps
		pdps20 := curPdps
		if q < 20 && curPdps > 0 {
			if it.Metrics.PdpsAt20 != nil && *it.Metrics.PdpsAt20 > 0 {
				pdps20 = *it.Metrics.PdpsAt20
			} else {
				pdps20 = round1(curPdps * (1.2 / (1.0 + float64(q)/100.0)))
			}
			if it.Metrics.DpsAt20 != nil && *it.Metrics.DpsAt20 > 0 {
				dps20 = *it.Metrics.DpsAt20
			} else {
				dps20 = round1(pdps20 + curEdps + curChaos)
			}
		}

		if q < 20 && dps20 > curDps+0.5 {
			gainPct := int(math.Round((dps20/curDps - 1.0) * 100))
			out.Headline = fmt.Sprintf("當前 DPS %g → 滿 20%% 品 ~%g (+%d%%)", round1(curDps), round1(dps20), gainPct)
		} else {
			out.Headline = fmt.Sprintf("當前 DPS %g（物 %g / 元 %g · 品質 +%d%%）", round1(curDps), round1(curPdps), round1(curEdps), q)
		}

		// Iron Rune potential on physical weapons with empty sockets (each Iron Rune = +20% local increased Physical Damage)
		if curPdps > 0 && emptySockets > 0 {
			existingInc := parseExistingIncPhys(it)
			// Base multiplier includes 100% + existing local % phys; iron runes add 20% each additively.
			mult := (100.0 + existingInc + float64(emptySockets*20)) / (100.0 + existingInc)
			pdpsWithRunes := round1(pdps20 * mult)
			dpsWithRunes := round1(pdpsWithRunes + curEdps + curChaos)
			out.Details = append(out.Details, fmt.Sprintf("空 %d 符文槽（補滿鐵符文理論 DPS ~%g）", emptySockets, dpsWithRunes))
		}
		return out
	}

	// 2. Armour (Body / Helmet / Gloves / Boots / Shield / Focus)
	if isArmourItem(it) {
		out := ItemPotential{Show: true, Category: "armour"}
		m := it.Metrics
		defParts := []string{}
		qFactor := 1.0
		if !locked && q < 20 {
			qFactor = 1.2 / (1.0 + float64(q)/100.0)
		}
		addDef := func(label string, cur *float64, at20 *float64) {
			if cur == nil || *cur <= 0 {
				return
			}
			cVal := math.Round(*cur)
			if !locked && q < 20 {
				p20 := math.Round(cVal * qFactor)
				if at20 != nil && *at20 > 0 {
					p20 = math.Round(*at20)
				}
				if p20 > cVal {
					defParts = append(defParts, fmt.Sprintf("%s %g → 滿品 ~%g", label, cVal, p20))
					return
				}
			}
			defParts = append(defParts, fmt.Sprintf("%s %g", label, cVal))
		}
		addDef("護甲", m.Armour, m.ArmourAt20)
		addDef("閃避", m.Evasion, m.EvasionAt20)
		addDef("護盾", m.ES, m.ESAt20)
		if len(defParts) > 0 {
			out.Headline = strings.Join(defParts, " ｜ ")
		}

		resParts := []string{}
		if it.Pseudo != nil {
			if it.Pseudo.TotalEleRes > 0 {
				resParts = append(resParts, fmt.Sprintf("總元素抗性 +%d%%", it.Pseudo.TotalEleRes))
			}
			if it.Pseudo.TotalChaosRes > 0 {
				resParts = append(resParts, fmt.Sprintf("混沌抗性 +%d%%", it.Pseudo.TotalChaosRes))
			}
			if it.Pseudo.TotalLife > 0 {
				resParts = append(resParts, fmt.Sprintf("最大生命 +%d", it.Pseudo.TotalLife))
			}
		}
		if len(resParts) > 0 {
			out.Details = append(out.Details, strings.Join(resParts, " · "))
		}
		if locked {
			out.CorruptedNote = lockedMsg
		} else if emptySockets > 0 {
			out.Details = append(out.Details, fmt.Sprintf("空 %d 符文槽（可補抗性／防禦符文）", emptySockets))
		}
		if out.Headline == "" && len(out.Details) > 0 {
			out.Headline = out.Details[0]
			out.Details = out.Details[1:]
		}
		out.Show = out.Headline != "" || len(out.Details) > 0 || out.CorruptedNote != ""
		return out
	}

	// 3. Jewellery (Rings / Amulets / Belts) — resistance & life summary
	if isJewelleryItem(it) && it.Pseudo != nil {
		parts := []string{}
		if it.Pseudo.TotalEleRes > 0 {
			parts = append(parts, fmt.Sprintf("總元素抗性 +%d%%", it.Pseudo.TotalEleRes))
		}
		if it.Pseudo.TotalChaosRes > 0 {
			parts = append(parts, fmt.Sprintf("混沌抗性 +%d%%", it.Pseudo.TotalChaosRes))
		}
		if it.Pseudo.TotalLife > 0 {
			parts = append(parts, fmt.Sprintf("最大生命 +%d", it.Pseudo.TotalLife))
		}
		if len(parts) > 0 {
			out := ItemPotential{
				Show:     true,
				Category: "jewellery",
				Headline: strings.Join(parts, " · "),
			}
			if locked {
				out.CorruptedNote = lockedMsg
			}
			return out
		}
	}

	return ItemPotential{}
}

func countExplicitMods(it ItemPayload) int {
	n := 0
	for _, m := range it.Mods {
		g := strings.ToLower(strings.TrimSpace(m.Group))
		aff := strings.ToLower(strings.TrimSpace(m.AffixType))
		if g == "implicit" || g == "固定" || g == "enchant" || g == "附魔" ||
			g == "rune" || g == "符文" || g == "skill" || g == "技能" ||
			aff == "implicit" || aff == "enchant" || aff == "rune" {
			continue
		}
		n++
	}
	return n
}

// ComputeCraftingSuggestions returns 1-4 concise, practical Traditional Chinese crafting tips.
func ComputeCraftingSuggestions(it ItemPayload) CraftingGuide {
	if isNonEquipmentItem(it) {
		return CraftingGuide{}
	}
	rarity := strings.ToLower(strings.TrimSpace(it.Rarity))
	if rarity == "normal" && (it.Ilvl == nil || *it.Ilvl < 80) {
		return CraftingGuide{}
	}

	if locked, msg := isLockedItem(it); locked {
		return CraftingGuide{Show: true, Tips: []string{msg}}
	}

	tips := []string{}
	q := 0
	if it.Quality != nil && *it.Quality > 0 {
		q = *it.Quality
	}
	isWep := isWeaponItem(it)
	isArm := isArmourItem(it)

	// 1. Quality < 20%
	if q < 20 && (isWep || isArm) {
		gainPct := int(math.Round((1.2/(1.0+float64(q)/100.0) - 1.0) * 100))
		if isWep && it.Metrics.Pdps != nil && *it.Metrics.Pdps > 0 {
			tips = append(tips, fmt.Sprintf("尚未打滿 20%% 品質（目前 +%d%%），補滿磨刀石後物理 DPS 約可再升 +%d%%", q, gainPct))
		} else if isArm && ((it.Metrics.Armour != nil && *it.Metrics.Armour > 0) || (it.Metrics.Evasion != nil && *it.Metrics.Evasion > 0) || (it.Metrics.ES != nil && *it.Metrics.ES > 0)) {
			tips = append(tips, fmt.Sprintf("尚未打滿 20%% 品質（目前 +%d%%），補滿護甲片後基礎防禦約可再升 +%d%%", q, gainPct))
		}
	}

	// 2. Empty or missing rune sockets
	emptySockets := it.Sockets - it.SocketedCount
	if emptySockets > 0 {
		if isWep {
			tips = append(tips, fmt.Sprintf("尚有 %d 個空符文插槽，可補鐵符文或元素傷害符文直接提升面板與賣相", emptySockets))
		} else {
			tips = append(tips, fmt.Sprintf("尚有 %d 個空符文插槽，可補元素抗性或防禦符文提升賣相", emptySockets))
		}
	} else if it.Sockets == 0 && (isWep || isArm) && !isJewelleryItem(it) {
		tips = append(tips, "尚未開啟符文插槽，可用工匠石開孔後補核心符文提升成交率")
	}

	// 3. Rare item open affix headroom
	if rarity == "rare" {
		if it.HasAffixInfo {
			openP := 0
			openS := 0
			if it.OpenPrefixes != nil {
				openP = *it.OpenPrefixes
			}
			if it.OpenSuffixes != nil {
				openS = *it.OpenSuffixes
			}
			if openP > 0 || openS > 0 {
				var openParts []string
				if openP > 0 {
					openParts = append(openParts, fmt.Sprintf("%d 空前綴", openP))
				}
				if openS > 0 {
					openParts = append(openParts, fmt.Sprintf("%d 空後綴", openS))
				}
				tips = append(tips, fmt.Sprintf("目前 %d 前 %d 後（尚有 %s），可考慮崇高石補詞或留作做裝胚子",
					it.PrefixCount, it.SuffixCount, strings.Join(openParts, "、")))
			}
		} else {
			expCount := countExplicitMods(it)
			if expCount > 0 && expCount < 6 {
				tips = append(tips, fmt.Sprintf("目前僅 %d 條顯性詞綴（預估尚有 %d 個詞綴空位），可考慮崇高石補詞或直接出胚子",
					expCount, 6-expCount))
			}
		}
		if it.CanFracture && len(tips) < 4 {
			tips = append(tips, fmt.Sprintf("具備破裂胚子潛力（%d 條可破裂詞綴），若含 T1 核心詞綴可優先當胚子定價", it.FracturableModCount))
		}
	}

	// 4. Amulet anoint check
	if isAmuletItem(it) && strings.TrimSpace(it.AnointNotable) == "" && len(tips) < 4 {
		tips = append(tips, "項鍊尚未塗油，若具高價值可考慮依熱門流派補上精煉情感塗油提升賣相")
	}

	if len(tips) > 4 {
		tips = tips[:4]
	}
	return CraftingGuide{Show: len(tips) > 0, Tips: tips}
}

// FormatPotentialForPrompt renders a concise Traditional Chinese summary for AI Agent context.
func FormatPotentialForPrompt(it ItemPayload) string {
	pot := ComputeItemPotential(it)
	craft := ComputeCraftingSuggestions(it)
	if !pot.Show && !craft.Show {
		return ""
	}
	var b strings.Builder
	if pot.Show {
		b.WriteString("本地潛力預估：")
		if pot.Headline != "" {
			b.WriteString(pot.Headline)
		}
		if len(pot.Details) > 0 {
			b.WriteString("；" + strings.Join(pot.Details, "；"))
		}
		if pot.CorruptedNote != "" {
			b.WriteString("（" + pot.CorruptedNote + "）")
		}
		b.WriteString("\n")
	}
	if craft.Show {
		b.WriteString("本地加工空間：")
		b.WriteString(strings.Join(craft.Tips, "；"))
		b.WriteString("\n")
	}
	return b.String()
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
