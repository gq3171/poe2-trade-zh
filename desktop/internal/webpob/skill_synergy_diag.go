package webpob

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

var (
	rePlusSkillLevelAffix = regexp.MustCompile(`(?i)\+\s*\d+\s+to\s+level\s+of\s+(?:all\s+)?[a-z\s]*?(?:skills|gems)\b|技能等級`)
	reElePenAffix         = regexp.MustCompile(`(?i)penetrat\w*\s+\d+%\s+(?:fire|cold|lightning|elemental)\s+resistance`)
	reAddedEleAffix       = regexp.MustCompile(`(?i)adds\s+\d+(?:\.\d+)?\s+to\s+\d+(?:\.\d+)?\s+(?:fire|cold|lightning)\s+damage`)
)

func gemTextBlobLower(info *GemInfo) string {
	if info == nil {
		return ""
	}
	parts := make([]string, 0, len(info.StatLines)+4)
	parts = append(parts, info.En, info.Desc, info.DescZhTw)
	parts = append(parts, info.StatLines...)
	return strings.ToLower(strings.Join(parts, "\n"))
}

// supportDisablesElementalDamage reports whether a support gem's own catalog
// description/stat lines forbid elemental damage (e.g. Brutality).
func supportDisablesElementalDamage(info *GemInfo) bool {
	if info == nil {
		return false
	}
	blob := gemTextBlobLower(info)
	for _, pat := range []string{
		"at the expense of all other damage types",
		"deal no elemental damage",
		"deals no elemental damage",
		"cannot deal elemental damage",
		"犧牲所有其他傷害類型",
		"不造成元素傷害",
		"無法造成元素傷害",
	} {
		if strings.Contains(blob, pat) {
			return true
		}
	}
	return false
}

// supportScalesElementalDamage reports whether a support gem specifically
// scales elemental damage, elemental penetration, or elemental ailments.
func supportScalesElementalDamage(info *GemInfo) bool {
	if info == nil {
		return false
	}
	blob := gemTextBlobLower(info)
	for _, pat := range []string{
		"penetrate enemy cold resistance",
		"penetrate enemy fire resistance",
		"penetrate enemy lightning resistance",
		"penetrate enemy elemental resistance",
		"penetrate cold resistance",
		"penetrate fire resistance",
		"penetrate lightning resistance",
		"penetrate elemental resistance",
		"more elemental damage",
		"more fire damage",
		"more cold damage",
		"more lightning damage",
		"as extra fire damage",
		"as extra cold damage",
		"as extra lightning damage",
		"穿透敵人冰冷抗性",
		"穿透敵人火焰抗性",
		"穿透敵人閃電抗性",
		"穿透敵人元素抗性",
		"更多元素傷害",
		"更多火焰傷害",
		"更多冰冷傷害",
		"更多閃電傷害",
	} {
		if strings.Contains(blob, pat) {
			return true
		}
	}
	return false
}

func activeSkillInherentPierce(info *GemInfo) bool {
	if info == nil {
		return false
	}
	blob := gemTextBlobLower(info)
	return strings.Contains(blob, "piercing") ||
		strings.Contains(blob, "always pierces") ||
		strings.Contains(blob, "pierces all") ||
		strings.Contains(blob, "穿透弩箭") ||
		strings.Contains(blob, "必然穿透")
}

func isPurePierceSupport(info *GemInfo) bool {
	if info == nil {
		return false
	}
	en := strings.ToLower(strings.TrimSpace(info.En))
	return strings.HasPrefix(en, "pierce")
}

func mainSkillGroupIdx(snap Snapshot) int {
	if snap.MainSkillGroup > 0 && snap.MainSkillGroup <= len(snap.Skills) {
		return snap.MainSkillGroup - 1
	}
	for i, grp := range snap.Skills {
		if !grp.Disabled {
			return i
		}
	}
	return -1
}

// supportDamageConflictWarnings detects factual, class-agnostic contradictions
// between equipped supports, active skills, heralds, and gear affixes.
// Purely diagnostic (never gates completion).
func supportDamageConflictWarnings(snap Snapshot) []map[string]any {
	var out []map[string]any
	mainIdx := mainSkillGroupIdx(snap)
	for gi, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		var actives []describedSkill
		var supports []describedSkill
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			if info == nil {
				continue
			}
			ds := describedSkill{gem: g, info: info}
			if isSupportGem(g) || info.Kind == KindSupport {
				supports = append(supports, ds)
			} else {
				actives = append(actives, ds)
			}
		}

		// 1. Check elemental-damage exclusion conflicts (e.g. Brutality + Cold Penetration / Ele gear / Ele Heralds).
		var eleBlockers []string
		var eleSupports []string
		for _, sp := range supports {
			if supportDisablesElementalDamage(sp.info) {
				eleBlockers = append(eleBlockers, displayNameTW(sp.info))
			} else if supportScalesElementalDamage(sp.info) {
				eleSupports = append(eleSupports, displayNameTW(sp.info))
			}
		}
		if len(eleBlockers) > 0 {
			var conflicts []string
			if len(eleSupports) > 0 {
				conflicts = append(conflicts, "同組元素輔助："+strings.Join(uniqueStrings(eleSupports), "、"))
			}
			if gi == mainIdx {
				var eleGearSlots []string
				for _, it := range snap.Items {
					if !itemSlotFilled(it) {
						continue
					}
					for _, line := range it.Lines {
						if reElePenAffix.MatchString(line) || reAddedEleAffix.MatchString(line) {
							lbl := itemWindowLabel(it)
							if lbl == "" {
								lbl = normalizeEquipmentSlot(it.Slot)
							}
							eleGearSlots = append(eleGearSlots, lbl)
							break
						}
					}
				}
				if len(eleGearSlots) > 0 {
					conflicts = append(conflicts, "裝備元素點傷／元素穿透欄位："+strings.Join(uniqueStrings(eleGearSlots), "、"))
				}
				var eleHeralds []string
				for oi, ogrp := range snap.Skills {
					if ogrp.Disabled || oi == gi {
						continue
					}
					for _, g := range ogrp.Gems {
						if g.Disabled || isSupportGem(g) {
							continue
						}
						info := LookupGem(g.SkillID)
						if info == nil {
							info = LookupGem(g.NameSpec)
						}
						if info == nil {
							continue
						}
						f := factsOf(info)
						if _, needFreeze := f.Require[tokFreeze]; needFreeze {
							eleHeralds = append(eleHeralds, displayNameTW(info)+"（需冰凍／粉碎）")
						} else if _, needShock := f.Require[tokShock]; needShock {
							eleHeralds = append(eleHeralds, displayNameTW(info)+"（需感電）")
						}
					}
				}
				if len(eleHeralds) > 0 {
					conflicts = append(conflicts, "需元素異常觸發的精魂技能："+strings.Join(uniqueStrings(eleHeralds), "、"))
				}
			}
			if len(conflicts) > 0 {
				activeLabel := "該技能組"
				if len(actives) > 0 {
					activeLabel = "「" + displayNameTW(actives[0].info) + "」"
				}
				detail := fmt.Sprintf(
					"%s 掛了「%s」（禁用非物理／元素傷害），但同時配置了衝突項目（%s），這些元素穿透、元素點傷或元素異常觸發都會被歸零失效。請二選一：拿掉「%s」改走元素／異常聯動，或把上述元素輔助／精魂／裝備詞綴全部換成純物理／攻速／暴擊／+技能等級，再 webpob_apply 實算對比。",
					activeLabel,
					strings.Join(uniqueStrings(eleBlockers), "、"),
					strings.Join(conflicts, "；"),
					strings.Join(uniqueStrings(eleBlockers), "、"),
				)
				out = append(out, map[string]any{
					"reason":   "damageTypeConflict",
					"detailTw": detail,
				})
			}
		}

		// 2. Check redundant Pierce support on a skill whose description already pierces.
		for _, act := range actives {
			if !activeSkillInherentPierce(act.info) {
				continue
			}
			for _, sp := range supports {
				if isPurePierceSupport(sp.info) {
					detail := fmt.Sprintf(
						"主技能「%s」敘述本身已具備穿透特性，再掛「%s」只佔用輔助插槽而不提供傷害倍率。建議換成能直接放大傷害或機制的相容輔助，再 webpob_apply 實算比較。",
						displayNameTW(act.info),
						displayNameTW(sp.info),
					)
					out = append(out, map[string]any{
						"reason":   "redundantSupport",
						"detailTw": detail,
					})
					break
				}
			}
		}
	}
	return out
}

func hasPlusSkillLevelGear(snap Snapshot) bool {
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		for _, line := range it.Lines {
			if rePlusSkillLevelAffix.MatchString(line) {
				return true
			}
		}
	}
	return false
}

func maxUncappedElementalRes(snap Snapshot, calc LiveCalc) (fire, cold, light, maxVal float64) {
	itemF, itemC, itemL, _ := itemResistTotals(snap)
	live := calcLooksLive(calc)
	fire = displayedUncappedRes(itemF, calc.FireRes, calc.FireResOverCap, calc.ResOverCapKnown, snap.Level, live)
	cold = displayedUncappedRes(itemC, calc.ColdRes, calc.ColdResOverCap, calc.ResOverCapKnown, snap.Level, live)
	light = displayedUncappedRes(itemL, calc.LightningRes, calc.LightningResOverCap, calc.ResOverCapKnown, snap.Level, live)
	maxVal = math.Max(fire, math.Max(cold, light))
	return fire, cold, light, maxVal
}

// endgameSynergyHeadroomWarnings produces objective, non-gating diagnostics
// for endgame builds covering +skill-level gear headroom, weak endgame DPS
// relative to PoE2 boss HP, and pinnacle boss one-shot risks.
func endgameSynergyHeadroomWarnings(snap Snapshot, calc LiveCalc) []map[string]any {
	if snap.Level < 90 || !calcLooksLive(calc) {
		return nil
	}
	var out []map[string]any
	add := func(reason, detail string) {
		out = append(out, map[string]any{
			"reason":   reason,
			"detailTw": detail,
		})
	}

	// 1. +Level to Skills gear headroom when endgame DPS is still modest.
	if calc.DPS > 0 && calc.DPS < 5000 && !hasPlusSkillLevelGear(snap) {
		lvl := highestGemLevel(snap)
		if lvl <= 0 {
			lvl = 20
		}
		examples := legalSkillLevelExamplesForSnapshot(snap)
		detail := fmt.Sprintf(
			"目前主技能寶石為 Lv.%d，但武器／護符／手套均沒有「+N 技能等級」詞綴（目前視窗 DPS %.0f）。《流亡黯道 2》中裝備上的 +投射物／攻擊／近戰／法術／召喚物技能等級是核心傷害乘區之一，建議在主手、護符或手套補上對應 +技能等級詞綴並與輔助／聯動技能一起 webpob_apply 實算對比。",
			lvl, calc.DPS,
		)
		row := map[string]any{
			"reason":   "skillLevelGearHeadroom",
			"detailTw": detail,
		}
		if len(examples) > 0 {
			var parts []string
			for _, slot := range []string{"Weapon 1", "Weapon 2", "Amulet", "Gloves", "Helmet"} {
				if ex := examples[slot]; len(ex) > 0 {
					parts = append(parts, slot+": "+strings.Join(ex, " / "))
				}
			}
			if len(parts) > 0 {
				row["detailTw"] = detail + " 目前已裝備底材可合法骰出的 +技能等級詞綴（請直接照抄英文詞綴原文，不要自造 Crossbow Skill Gems）：" + strings.Join(parts, "；") + "。"
				row["legalSkillLevelExamples"] = examples
			}
		}
		out = append(out, row)
	}

	// 2. Weak endgame offense relative to PoE2 boss baseline (non-gating).
	if calc.DPS >= 100 && calc.DPS < 3000 {
		arbSec := 147381.0 / calc.DPS
		xeshtSec := 357869.0 / calc.DPS
		projNote := ""
		if calc.Projectiles > 1 {
			projNote = fmt.Sprintf("（目前投射物 %.0f，視窗顯示為單發／單次命中 DPS）", calc.Projectiles)
		}
		add("endgameOffenseWeak", fmt.Sprintf(
			"Lv.%d 終局視窗 DPS 僅 %.0f（單擊 %.0f、速率 %.2f/s）%s：對未加成任務版灰燼仲裁者需約 %.0f 秒、萬眾歸一．烈許需約 %.0f 秒，實戰巔峰頭目將明顯偏慢。請不要只看單一裸技能就停手，先系統檢查：(1) 寶石等級／品質與裝備 +技能等級；(2) 輔助是否滿槽且互不衝突、避免多格浪費在重複或未觸發條件的功能輔助；(3) 搭配鋪墊／觸發／引爆／詛咒／印記／精魂之捷的綜合聯動；(4) 若配齊後綜合輸出依然偏弱，請實際用 webpob_edit_active + webpob_apply 實測對比另外 2–3 個不同候選主動技能，再定版終局。",
			snap.Level, calc.DPS, calc.AverageHit, calc.Speed, projNote, arbSec, xeshtSec,
		))
	}

	// 3. Boss one-shot risks + direct link to severe elemental resist overcap.
	eval := evaluateBuildAgainstBossTier(snap, calc)
	if eval.CalcAvailable && len(eval.OneShotRisks) > 0 {
		risks := eval.OneShotRisks
		if len(risks) > 3 {
			risks = risks[:3]
		}
		detail := fmt.Sprintf("頭目存活參考（%s）：%s 仍有 %d 組單擊致命風險：%s。",
			eval.TierNameTw, eval.SurvivalSummary, len(eval.OneShotRisks), strings.Join(risks, "；"))
		f, c, l, maxUncapped := maxUncappedElementalRes(snap, calc)
		if maxUncapped > 110 {
			detail += fmt.Sprintf(" 同時元素抗嚴重超額（火 %.0f%%／冰 %.0f%%／電 %.0f%%），請把多餘元素抗後綴換成生命／能量護盾／護甲／閃避／混沌抗或傷害詞綴；在仍有頭目單擊致命風險時，不要對玩家聲稱防禦層已足夠。", f, c, l)
		} else {
			detail += " 請優先拉高有效血盾與對應減傷層，並在回覆玩家時如實說明剩餘致命風險，不要宣稱防禦層已足夠。"
		}
		add("bossOneShotRisk", detail)
	}

	return out
}

func mainSkillLevelKeywords(snap Snapshot) []string {
	var kw []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" && !seen[s] {
			seen[s] = true
			kw = append(kw, s)
		}
	}
	for _, g := range snap.Skills {
		for _, gem := range g.Gems {
			if isSupportGem(gem) {
				continue
			}
			info := LookupGem(gem.SkillID)
			if info == nil {
				info = LookupGem(gem.NameSpec)
			}
			if info == nil || info.Kind == KindSupport {
				continue
			}
			blob := strings.ToLower(strings.Join(append(append([]string{info.En, info.Desc}, info.Tags...), info.StatLines...), " "))
			for _, tag := range []string{"projectile", "melee", "spell", "minion", "trap", "fire", "cold", "lightning", "chaos", "physical"} {
				if strings.Contains(blob, tag) {
					add(tag)
				}
			}
			if strings.Contains(blob, "crossbow") || strings.Contains(blob, "bow") || strings.Contains(blob, "bolt") || strings.Contains(blob, "arrow") {
				add("projectile")
			}
			break
		}
		if len(kw) > 0 {
			break
		}
	}
	return kw
}

func legalSkillLevelExamplesForSnapshot(snap Snapshot) map[string][]string {
	kw := mainSkillLevelKeywords(snap)
	out := map[string][]string{}
	wantSlots := map[string]bool{
		"Weapon 1": true,
		"Weapon 2": true,
		"Amulet":   true,
		"Gloves":   true,
		"Helmet":   true,
	}
	for _, it := range snap.Items {
		if !wantSlots[it.Slot] || !itemSlotFilled(it) {
			continue
		}
		base := itemBaseOf(it)
		if base == nil {
			continue
		}
		if ex := legalPlusSkillLevelExamplesOnBase(base, snap.Level, kw, 2); len(ex) > 0 {
			out[it.Slot] = ex
		}
	}
	return out
}
