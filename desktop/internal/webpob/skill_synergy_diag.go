package webpob

import (
	"fmt"
	"math"
	"regexp"
	"sort"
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

		// 2. Check same-skill ailment-block vs ailment-inflict-dependent support conflicts
		// (e.g. Immolate "unable to Ignite" + Wildfire "Spreading Ignites it inflicts" on the same skill).
		type ailmentInfo struct {
			tok token
			tw  string
		}
		ailments := []ailmentInfo{
			{tokIgnite, "點燃"},
			{tokFreeze, "冰凍"},
			{tokShock, "感電"},
			{tokBleed, "流血"},
			{tokPoison, "中毒"},
		}
		for _, ai := range ailments {
			var blockers []string
			var dependents []string
			for _, sp := range supports {
				f := factsOf(sp.info)
				if f.Cannot[ai.tok] {
					blockers = append(blockers, displayNameTW(sp.info))
					continue
				}
				if supportRequiresOwnAilmentInflict(sp.info, ai.tok) {
					dependents = append(dependents, displayNameTW(sp.info))
				}
			}
			if len(blockers) > 0 && len(dependents) > 0 {
				activeLabel := "該技能組"
				if len(actives) > 0 {
					activeLabel = "「" + displayNameTW(actives[0].info) + "」"
				}
				detail := fmt.Sprintf(
					"%s 同時掛了「%s」（使該技能無法造成%s）與「%s」（依賴該技能自身造成%s才會觸發或增幅），兩者在同一技能組上自相矛盾，導致「%s」完全失效。請二選一：拿掉「%s」讓該技能正常觸發%s，或把「%s」換成不依賴自身造成%s的增傷輔助，再 webpob_apply 實算。",
					activeLabel,
					strings.Join(uniqueStrings(blockers), "、"),
					ai.tw,
					strings.Join(uniqueStrings(dependents), "、"),
					ai.tw,
					strings.Join(uniqueStrings(dependents), "、"),
					strings.Join(uniqueStrings(blockers), "、"),
					ai.tw,
					strings.Join(uniqueStrings(dependents), "、"),
					ai.tw,
				)
				out = append(out, map[string]any{
					"reason":   "ailmentSupportConflict",
					"detailTw": detail,
				})
			}
		}

		// 3. Check redundant Pierce support on a skill whose description already pierces.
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

	// 1b. Multi-part active skill still calculated on default Part 1 (non-gating, class-agnostic).
	// Surfaces both high-multiplier conditional payoff parts (e.g. Vs Frozen) AND secondary multi-hit/sub-explosion
	// parts (e.g. Mini Grenades) so the Agent never underestimates or abandons a multi-part skill from Part 1 alone.
	if _, mainInfo, curPart := mainSkillPartInfo(snap); mainInfo != nil && len(mainInfo.Parts) > 1 && curPart <= 1 {
		part1 := mainInfo.Parts[0]
		var altDescs []string
		hasHigherAlt := false
		hasSecondaryDamagePart := false
		for _, p := range mainInfo.Parts[1:] {
			if p.AttackMultiplier > 0 && (part1.AttackMultiplier <= 0 || p.AttackMultiplier >= part1.AttackMultiplier*1.5) {
				hasHigherAlt = true
			}
			if p.AttackMultiplier > 0 || len(p.StatLines) > 0 || strings.TrimSpace(p.Name) != "" {
				hasSecondaryDamagePart = true
			}
			desc := fmt.Sprintf("skillPart=%d（%s", p.Index, p.Name)
			if p.AttackMultiplier > 0 {
				desc += fmt.Sprintf("，倍率 %.0f%%", p.AttackMultiplier)
			}
			if len(p.StatLines) > 0 {
				desc += "，" + p.StatLines[0]
			}
			desc += "）"
			altDescs = append(altDescs, desc)
		}
		if (hasHigherAlt || hasSecondaryDamagePart) && len(altDescs) > 0 {
			p1Desc := part1.Name
			if part1.AttackMultiplier > 0 {
				p1Desc = fmt.Sprintf("%s，倍率 %.0f%%", part1.Name, part1.AttackMultiplier)
			}
			skillTw := displayNameTW(mainInfo)
			if hasHigherAlt {
				add("alternateSkillPartAvailable", fmt.Sprintf(
					"目前主技能「%s」WebPoB 正在計算預設 skillPart=1（%s），但此技能另有高倍率計算分段：%s。若你的技能組已實際裝備對應觸發／前置技能（切勿在未裝備前置技能時虛構觸發），可用 webpob_edit_gem({skill: %q, skillPart: N}) 切換到實戰觸發分段再 webpob_apply 實算。",
					skillTw, p1Desc, strings.Join(altDescs, "；"), skillTw,
				))
			} else {
				add("alternateSkillPartAvailable", fmt.Sprintf(
					"目前主技能「%s」WebPoB 僅顯示預設 skillPart=1（%s）的單段數值，但此技能另有次級／多重擊中計算分段：%s。不要只看 skillPart=1 的單段面板就誤判或放棄此技能，請用 webpob_edit_gem({skill: %q, skillPart: N}) 檢視各段傷害，並配齊技能等級、滿槽輔助與聯動技能後評估綜合實戰輸出。",
					skillTw, p1Desc, strings.Join(altDescs, "；"), skillTw,
				))
			}
		}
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
			"Lv.%d 終局視窗 DPS 僅 %.0f（單擊 %.0f、速率 %.2f/s）%s：對未加成任務版灰燼仲裁者需約 %.0f 秒、萬眾歸一．烈許需約 %.0f 秒，實戰巔峰頭目將明顯偏慢。請不要只看單一裸技能就停手，先系統檢查：(1) 若主技能有多個計算分段（mainSkillParts）且已裝好觸發前置，先用 webpob_edit_gem 切換對應 skillPart；(2) 寶石等級／品質與裝備 +技能等級；(3) 輔助是否滿槽且互不衝突、搭配鋪墊／觸發／引爆／詛咒／印記／精魂之捷的綜合聯動；(4) 若配齊後綜合輸出依然偏弱，請直接用 webpob_edit_skill 換成目錄裡另外 1–2 顆候選主動技能配輔助做 webpob_apply 實算對比，擇優保留再定版終局。",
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

	// 4. Dead defense affixes (e.g. +Evasion on rings when live Evasion is 0).
	for _, w := range deadDefenseAffixWarnings(snap, calc) {
		out = append(out, w)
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

func mainSkillPartInfo(snap Snapshot) (Gem, *GemInfo, int) {
	idx := mainSkillGroupIdx(snap)
	if idx < 0 || idx >= len(snap.Skills) {
		return Gem{}, nil, 0
	}
	for _, g := range snap.Skills[idx].Gems {
		if g.Disabled || isSupportGem(g) {
			continue
		}
		info := LookupGem(g.SkillID)
		if info == nil {
			info = LookupGem(g.NameSpec)
		}
		part := g.SkillPart
		if part <= 0 {
			part = 1
		}
		return g, info, part
	}
	return Gem{}, nil, 0
}

func attachMainSkillParts(out map[string]any, snap Snapshot) {
	if out == nil {
		return
	}
	_, info, curPart := mainSkillPartInfo(snap)
	parts := gemPartsPayload(info)
	if len(parts) == 0 {
		return
	}
	out["mainSkillPart"] = curPart
	out["mainSkillParts"] = parts
}

func (s *MCPSession) noteTestedEndgameSkill(snap Snapshot, calc LiveCalc) {
	if s == nil || snap.Level < 90 || !calc.Available || !calcLooksLive(calc) {
		return
	}
	gem, info, curPart := mainSkillPartInfo(snap)
	skillID := strings.TrimSpace(gem.SkillID)
	if skillID == "" && info != nil {
		skillID = strings.TrimSpace(info.ID)
	}
	if skillID == "" {
		skillID = strings.TrimSpace(gem.NameSpec)
	}
	if skillID == "" {
		return
	}
	key := strings.ToLower(skillID)
	skillTW := gemDisplayTW(gem)
	if info != nil && strings.TrimSpace(displayNameTW(info)) != "" {
		skillTW = displayNameTW(info)
	}
	partName := ""
	if info != nil && curPart >= 1 && curPart <= len(info.Parts) {
		partName = info.Parts[curPart-1].Name
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.testedEndgameSkills == nil {
		s.testedEndgameSkills = map[string]*testedEndgameSkill{}
	}
	entry, ok := s.testedEndgameSkills[key]
	if !ok {
		s.testedEndgameSkills[key] = &testedEndgameSkill{
			SkillID:   skillID,
			SkillTW:   skillTW,
			SkillPart: curPart,
			PartName:  partName,
			BestDPS:   calc.DPS,
			BestEHP:   calc.EffectiveHP,
			Level:     snap.Level,
			Count:     1,
		}
		return
	}
	entry.Count++
	if calc.DPS > entry.BestDPS || (calc.DPS == entry.BestDPS && calc.EffectiveHP > entry.BestEHP) {
		entry.BestDPS = calc.DPS
		entry.BestEHP = calc.EffectiveHP
		entry.SkillPart = curPart
		entry.PartName = partName
		entry.Level = snap.Level
		if skillTW != "" {
			entry.SkillTW = skillTW
		}
	}
}

func (s *MCPSession) testedEndgameSkillsPayload() []map[string]any {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.testedEndgameSkills) == 0 {
		return nil
	}
	list := make([]*testedEndgameSkill, 0, len(s.testedEndgameSkills))
	for _, e := range s.testedEndgameSkills {
		cp := *e
		list = append(list, &cp)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].BestDPS != list[j].BestDPS {
			return list[i].BestDPS > list[j].BestDPS
		}
		return list[i].SkillID < list[j].SkillID
	})
	rows := make([]map[string]any, 0, len(list))
	for _, e := range list {
		row := map[string]any{
			"skillId": e.SkillID,
			"skillTw": e.SkillTW,
			"bestDps": math.Round(e.BestDPS*100) / 100,
			"bestEhp": math.Round(e.BestEHP),
			"level":   e.Level,
			"runs":    e.Count,
		}
		if e.SkillPart > 0 {
			row["skillPart"] = e.SkillPart
		}
		if e.PartName != "" {
			row["partName"] = e.PartName
		}
		rows = append(rows, row)
	}
	return rows
}

func annotateTestedEndgameSkills(out map[string]any, tested []map[string]any) {
	if out == nil || len(tested) == 0 {
		return
	}
	out["testedEndgameSkills"] = tested
	warns := warningMaps(out["calcWarnings"])
	if len(warns) == 0 {
		return
	}
	var parts []string
	for _, row := range tested {
		label := asString(row["skillTw"])
		if label == "" {
			label = asString(row["skillId"])
		}
		if pn := asString(row["partName"]); pn != "" {
			label += fmt.Sprintf("（part %d: %s）", asInt(row["skillPart"]), pn)
		}
		parts = append(parts, fmt.Sprintf("%s %.0f DPS", label, asFloat(row["bestDps"])))
	}
	var suffix string
	if len(tested) == 1 {
		suffix = fmt.Sprintf(" 目前終局僅實算過 1 顆主技能（%s）；若這顆配齊等級、計算分段與輔助後仍偏弱，請直接用 webpob_edit_skill 換另一顆目錄裡的候選主動技能做 webpob_apply 實算對比，擇優保留。", parts[0])
	} else {
		suffix = fmt.Sprintf(" 目前終局已實算對比 %d 顆主技能：%s。", len(tested), strings.Join(parts, "；"))
	}
	changed := false
	for i := range warns {
		if asString(warns[i]["reason"]) == "endgameOffenseWeak" {
			warns[i]["detailTw"] = asString(warns[i]["detailTw"]) + suffix
			changed = true
		}
	}
	if changed {
		out["calcWarnings"] = warns
	}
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

// supportRequiresOwnAilmentInflict reports whether a support gem relies on the
// supported skill itself inflicting tok (spreading/triggering/scaling ailments
// inflicted by that skill), as opposed to merely granting bonus damage against
// enemies already affected by an ailment from another skill.
// heraldRequiredAilment inspects a persistent buff/herald gem's catalog
// description for an enemy-ailment trigger prerequisite (data-driven from
// poe2-gems.json, no hardcoded skill names).
func heraldRequiredAilment(info *GemInfo) (partCondition, bool) {
	if info == nil {
		return partCondition{}, false
	}
	if !gemHasTag(info, "herald") && !(gemHasTag(info, "persistent") && gemHasTag(info, "buff")) {
		return partCondition{}, false
	}
	desc := strings.ToLower(strings.TrimSpace(info.Desc))
	if desc == "" {
		return partCondition{}, false
	}
	switch {
	case containsAny(desc, "killing shocked", "shocked enemies", "shocked enemy") && !containsAny(desc, "inflict shock", "hits shock"):
		return partCondition{tokShock, "感電", "能穩定造成感電的閃電技能或感電機率來源"}, true
	case containsAny(desc, "killing a poisoned", "poisoned enemies", "poisoned enemy") && !containsAny(desc, "inflict poison", "hits poison"):
		return partCondition{tokPoison, "中毒", "能穩定造成中毒的混沌／中毒技能或中毒機率來源"}, true
	case containsAny(desc, "shattering an enemy", "shattering enemies", "killing a frozen", "frozen enemy", "frozen enemies") && !containsAny(desc, "inflict freeze", "hits freeze"):
		return partCondition{tokFreeze, "冰凍／碎冰", "能穩定造成冰凍的冰冷技能或冰凍來源"}, true
	case containsAny(desc, "enemy with blood loss", "enemies with blood loss", "bleeding enemy", "bleeding enemies") && !containsAny(desc, "inflict bleed", "inflict bleeding", "inflict blood loss"):
		return partCondition{tokBleed, "流血／失血", "能造成流血／失血的物理技能或流血機率來源"}, true
	case containsAny(desc, "killing an ignited", "ignited enemy", "ignited enemies") && !containsAny(desc, "inflict ignite", "hits ignite"):
		return partCondition{tokIgnite, "點燃", "能穩定造成點燃的火焰技能或點燃機率來源"}, true
	}
	return partCondition{}, false
}

func supportGrantsAilmentChance(info *GemInfo, cond token) bool {
	if info == nil || gemForbidsCondition(info, cond) {
		return false
	}
	blob := gemBlobLower(info)
	switch cond {
	case tokShock:
		return containsAny(blob, "chance to shock", "always shock", "inflict shock", "感電機率")
	case tokPoison:
		return containsAny(blob, "chance to poison", "always poison", "inflict poison", "中毒機率")
	case tokFreeze:
		return containsAny(blob, "chance to freeze", "always freeze", "inflict freeze", "freeze buildup", "冰凍累積", "冰凍機率")
	case tokBleed:
		return containsAny(blob, "chance to bleed", "chance to inflict bleeding", "inflict bleed", "流血機率")
	case tokIgnite:
		return containsAny(blob, "chance to ignite", "always ignite", "inflict ignite", "點燃機率")
	}
	return false
}

// unfulfilledAilmentBuffWarnings checks whether any enabled persistent buff or
// herald requires killing/hitting enemies affected by a specific ailment that
// no other enabled active skill, support, or gear item in the build supplies.
func unfulfilledAilmentBuffWarnings(snap Snapshot) []map[string]any {
	var out []map[string]any
	for bi, bgrp := range snap.Skills {
		if bgrp.Disabled {
			continue
		}
		for _, bg := range bgrp.Gems {
			if bg.Disabled || isSupportGem(bg) {
				continue
			}
			binfo := lookupGemOf(bg)
			cond, ok := heraldRequiredAilment(binfo)
			if !ok {
				continue
			}
			supplied := gearSuppliesCondition(snap, cond.tok)
			if !supplied {
				for gi, grp := range snap.Skills {
					if grp.Disabled || gi == bi {
						continue
					}
					if len(groupConditionBlockers(grp, cond.tok)) > 0 {
						continue
					}
					hasNonHeraldActive := false
					for _, g := range grp.Gems {
						if g.Disabled || isSupportGem(g) {
							continue
						}
						oi := lookupGemOf(g)
						if oi == nil || oi.Kind == KindSupport || gemHasTag(oi, "herald") {
							continue
						}
						hasNonHeraldActive = true
						if activeSkillCanSupplyCondition(oi, cond.tok) {
							supplied = true
							break
						}
					}
					if !supplied && hasNonHeraldActive {
						for _, g := range grp.Gems {
							if g.Disabled || !isSupportGem(g) {
								continue
							}
							if supportGrantsAilmentChance(lookupGemOf(g), cond.tok) {
								supplied = true
								break
							}
						}
					}
					if supplied {
						break
					}
				}
			}
			if supplied {
				continue
			}
			buffTw := displayNameTW(binfo)
			spiritNote := ""
			if binfo.SpiritReserve > 0 {
				spiritNote = fmt.Sprintf("（佔用 %d 精魂）", binfo.SpiritReserve)
			}
			detail := fmt.Sprintf(
				"精魂增益「%s」%s需要擊殺／擊中處於「%s」狀態的敵人才能觸發，但目前沒有其他已啟用主動技能、輔助或裝備提供穩定的%s來源。請補上%s，或換成構筑實際能觸發的精魂技能，避免浪費精魂。",
				buffTw, spiritNote, cond.labelTw, cond.labelTw, cond.hintTw,
			)
			out = append(out, map[string]any{
				"reason":   "unfulfilledAilmentBuff",
				"skillTw":  buffTw,
				"need":     string(cond.tok),
				"detailTw": detail,
			})
		}
	}
	return out
}

// deadDefenseAffixWarnings flags pure Evasion / Energy Shield / Armour explicit
// affixes on rare items when the live WebPoB calculation reports 0 for that
// defense layer (for example +Evasion on rings while Evasion = 0). Hybrid lines
// (such as "Armour and Evasion") are ignored when the paired defense is > 0.
func deadDefenseAffixWarnings(snap Snapshot, calc LiveCalc) []map[string]any {
	if !calc.Available {
		return nil
	}
	type defCheck struct {
		labelTw string
		zero    bool
		match   func(low string) bool
	}
	checks := []defCheck{
		{
			labelTw: "閃避（Evasion = 0）",
			zero:    calc.Evasion <= 0,
			match: func(low string) bool {
				if !strings.Contains(low, "evasion") {
					return false
				}
				if strings.Contains(low, "armour") && calc.Armour > 0 {
					return false
				}
				if strings.Contains(low, "energy shield") && calc.EnergyShield > 0 {
					return false
				}
				return strings.Contains(low, "to evasion") || strings.Contains(low, "increased evasion")
			},
		},
		{
			labelTw: "能量護盾（Energy Shield = 0）",
			zero:    calc.EnergyShield <= 0,
			match: func(low string) bool {
				if !strings.Contains(low, "energy shield") {
					return false
				}
				if strings.Contains(low, "armour") && calc.Armour > 0 {
					return false
				}
				if strings.Contains(low, "evasion") && calc.Evasion > 0 {
					return false
				}
				return strings.Contains(low, "maximum energy shield") || strings.Contains(low, "increased energy shield")
			},
		},
		{
			labelTw: "護甲（Armour = 0）",
			zero:    calc.Armour <= 0,
			match: func(low string) bool {
				if !strings.Contains(low, "armour") {
					return false
				}
				if strings.Contains(low, "evasion") && calc.Evasion > 0 {
					return false
				}
				if strings.Contains(low, "energy shield") && calc.EnergyShield > 0 {
					return false
				}
				return strings.Contains(low, "to armour") || strings.Contains(low, "increased armour")
			},
		},
	}
	var out []map[string]any
	for _, dc := range checks {
		if !dc.zero {
			continue
		}
		var hits []string
		for _, it := range snap.Items {
			if !itemSlotFilled(it) || itemRarityIsUnique(it.Lines) {
				continue
			}
			slot := normalizeEquipmentSlot(it.Slot)
			for _, line := range itemExplicitModLines(it.Lines) {
				if dc.match(strings.ToLower(line)) {
					hits = append(hits, slot+"「"+strings.TrimSpace(line)+"」")
				}
			}
		}
		if len(hits) == 0 {
			continue
		}
		out = append(out, map[string]any{
			"reason":   "deadDefenseAffix",
			"detailTw": fmt.Sprintf("角色目前 %s，但稀有裝備仍帶有純對應防禦詞綴：%s。這些詞綴目前沒有生效，建議改換成生命、有效抗性、護甲或輸出詞綴。", dc.labelTw, strings.Join(hits, "、")),
		})
	}
	return out
}

func supportRequiresOwnAilmentInflict(info *GemInfo, tok token) bool {
	if info == nil {
		return false
	}
	if factsOf(info).Cannot[tok] {
		return false
	}
	blob := gemTextBlobLower(info)
	switch tok {
	case tokIgnite:
		return containsAny(blob,
			"ignites it inflicts", "ignite it inflicts", "spreading ignites",
			"when supported skills ignite", "ignited by supported", "on igniting",
			"chance to ignite", "more likely to ignite",
			"magnitude of ignite", "ignite magnitude",
			"其造成的點燃", "將其造成的點燃", "被輔助技能點燃", "點燃機率", "點燃幅度", "更容易點燃",
		)
	case tokFreeze:
		return containsAny(blob,
			"freezes it inflicts", "freeze it inflicts", "spreading freeze",
			"when supported skills freeze", "frozen by supported", "on freezing",
			"chance to freeze", "more likely to freeze", "freeze buildup",
			"其造成的冰凍", "被輔助技能冰凍", "冰凍累積", "更容易冰凍",
		)
	case tokShock:
		return containsAny(blob,
			"shocks it inflicts", "shock it inflicts", "spreading shock",
			"when supported skills shock", "shocked by supported", "on shocking",
			"chance to shock", "more likely to shock",
			"magnitude of shock", "shock magnitude",
			"其造成的感電", "被輔助技能感電", "感電機率", "感電幅度", "更容易感電",
		)
	case tokBleed:
		return containsAny(blob,
			"bleeding it inflicts", "bleed it inflicts", "bleeding inflicted by",
			"when supported skills inflict bleed", "bleeding enemies they",
			"chance to bleed", "more likely to bleed",
			"magnitude of bleeding", "bleeding magnitude",
			"其造成的流血", "被輔助技能流血", "流血機率", "流血幅度", "更容易流血",
		)
	case tokPoison:
		return containsAny(blob,
			"poisons it inflicts", "poison it inflicts", "poison inflicted by",
			"when supported skills poison", "poisoned by supported",
			"chance to poison", "more likely to poison",
			"magnitude of poison", "poison magnitude",
			"其造成的中毒", "被輔助技能中毒", "中毒機率", "中毒幅度", "更容易中毒",
		)
	default:
		return false
	}
}
