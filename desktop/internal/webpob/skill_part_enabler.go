package webpob

import (
	"fmt"
	"strings"
)

// partCondition is an enemy state that a calculation part (skillPart) assumes
// is already present on the target before that part's numbers apply.
type partCondition struct {
	tok     token
	labelTw string
	hintTw  string
}

// skillPartRequiredCondition maps a selected part name to the enemy condition
// it requires. Only explicit "Vs <state>" / "Consume <state>" style parts are
// treated as conditional; a part merely named after an ailment it applies
// (e.g. "Ignite") is not a prerequisite.
func skillPartRequiredCondition(partName string) (partCondition, bool) {
	n := strings.ToLower(strings.TrimSpace(partName))
	if n == "" {
		return partCondition{}, false
	}
	conditional := strings.HasPrefix(n, "vs ") || strings.HasPrefix(n, "vs.") ||
		strings.Contains(n, "consume") || strings.Contains(n, "against ")
	if !conditional {
		return partCondition{}, false
	}
	switch {
	case strings.Contains(n, "frozen") || strings.Contains(n, "freeze"):
		return partCondition{tokFreeze, "冰凍", "能造成冰凍的冰冷傷害主動技能"}, true
	case strings.Contains(n, "shocked") || strings.Contains(n, "shock"):
		return partCondition{tokShock, "感電", "能造成感電的閃電傷害主動技能"}, true
	case strings.Contains(n, "ignited") || strings.Contains(n, "ignite"):
		return partCondition{tokIgnite, "點燃", "能造成點燃的火焰傷害主動技能"}, true
	case strings.Contains(n, "bleeding") || strings.Contains(n, "bleed"):
		return partCondition{tokBleed, "流血／失血", "能造成流血／失血的主動技能"}, true
	case strings.Contains(n, "armour broken") || strings.Contains(n, "broken armour"):
		return partCondition{tokBrokenArmour, "完全破甲", "能破甲（Armour Break）的主動技能"}, true
	case strings.Contains(n, "poison"):
		return partCondition{tokPoison, "中毒", "能造成中毒的主動技能"}, true
	}
	return partCondition{}, false
}

func gemBlobLower(info *GemInfo) string {
	if info == nil {
		return ""
	}
	parts := []string{info.En, info.Desc, info.DescZhTw}
	parts = append(parts, info.StatLines...)
	for _, p := range info.Parts {
		parts = append(parts, p.StatLines...)
	}
	return strings.ToLower(strings.Join(parts, "\n"))
}

// gemForbidsCondition reports whether a gem's own catalog text forbids
// inflicting the condition (Cannot inflict Freeze, cannot cause Freeze
// buildup, cannot inflict Elemental Ailments, Brutality-style elemental lock).
func gemForbidsCondition(info *GemInfo, cond token) bool {
	if info == nil {
		return false
	}
	blob := gemBlobLower(info)
	elemental := cond == tokFreeze || cond == tokShock || cond == tokIgnite
	if elemental {
		if supportDisablesElementalDamage(info) {
			return true
		}
		if strings.Contains(blob, "cannot inflict elemental ailments") || strings.Contains(blob, "無法造成元素異常") {
			return true
		}
	}
	var pats []string
	switch cond {
	case tokFreeze:
		pats = []string{"cannot inflict freeze", "cannot cause freeze", "cannot build up freeze", "不會累積冰凍", "無法造成冰凍", "無法施加冰凍", "不能造成冰凍"}
	case tokShock:
		pats = []string{"cannot inflict shock", "cannot cause shock", "無法造成感電", "無法施加感電"}
	case tokIgnite:
		pats = []string{"cannot ignite", "cannot inflict ignite", "cannot cause ignite", "無法點燃", "無法造成點燃"}
	case tokPoison:
		pats = []string{"cannot poison", "cannot inflict poison", "cannot cause poison", "無法造成中毒", "無法使敵人中毒"}
	case tokBleed:
		pats = []string{"cannot bleed", "cannot inflict bleed", "cannot cause bleed", "cannot inflict bleeding", "無法造成流血", "無法造成失血"}
	case tokBrokenArmour:
		pats = []string{"cannot break armour", "cannot armour break", "無法破甲"}
	}
	for _, p := range pats {
		if strings.Contains(blob, p) {
			return true
		}
	}
	return false
}

// activeSkillCanSupplyCondition reports whether an enabled active skill can
// itself put the condition on an enemy, judged from catalog tags/text.
func activeSkillCanSupplyCondition(info *GemInfo, cond token) bool {
	if info == nil || info.Kind == KindSupport || gemForbidsCondition(info, cond) {
		return false
	}
	blob := gemBlobLower(info)
	persistentBuff := gemHasTag(info, "persistent") && (gemHasTag(info, "buff") || gemHasTag(info, "herald"))
	switch cond {
	case tokFreeze:
		if persistentBuff && !strings.Contains(blob, "freeze buildup") && !strings.Contains(blob, "inflict freeze") {
			return false
		}
		return gemHasTag(info, "cold") || strings.Contains(blob, "cold damage") ||
			strings.Contains(blob, "converted to cold") || strings.Contains(blob, "freez")
	case tokShock:
		if persistentBuff && !strings.Contains(blob, "shock") {
			return false
		}
		return gemHasTag(info, "lightning") || strings.Contains(blob, "lightning damage") ||
			strings.Contains(blob, "converted to lightning")
	case tokIgnite:
		if persistentBuff && !strings.Contains(blob, "ignite") {
			return false
		}
		return gemHasTag(info, "fire") || strings.Contains(blob, "fire damage") ||
			strings.Contains(blob, "converted to fire")
	case tokBleed:
		return strings.Contains(blob, "bleed") || strings.Contains(blob, "blood loss") ||
			strings.Contains(blob, "流血") || strings.Contains(blob, "失血")
	case tokPoison:
		return strings.Contains(blob, "poison") || strings.Contains(blob, "中毒")
	case tokBrokenArmour:
		return strings.Contains(blob, "break armour") || strings.Contains(blob, "breaks armour") ||
			strings.Contains(blob, "armour break") || strings.Contains(blob, "broken armour") ||
			strings.Contains(blob, "破甲") || gemHasTag(info, "armour_break")
	}
	return false
}

func lookupGemOf(g Gem) *GemInfo {
	info := LookupGem(g.SkillID)
	if info == nil {
		info = LookupGem(g.NameSpec)
	}
	return info
}

// groupConditionBlockers lists enabled supports in a group that forbid the condition.
func groupConditionBlockers(grp SkillGroup, cond token) []string {
	var out []string
	for _, g := range grp.Gems {
		if g.Disabled {
			continue
		}
		info := lookupGemOf(g)
		if info == nil || !(isSupportGem(g) || info.Kind == KindSupport) {
			continue
		}
		if gemForbidsCondition(info, cond) {
			out = append(out, displayNameTW(info))
		}
	}
	return uniqueStrings(out)
}

func gearSuppliesCondition(snap Snapshot, cond token) bool {
	var lines []string
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		lines = append(lines, it.Lines...)
	}
	blob := strings.Join(lines, "\n")
	low := strings.ToLower(blob)
	switch cond {
	case tokFreeze:
		return containsAny(low, "chance to freeze", "always freeze", "inflict freeze") ||
			(strings.Contains(blob, "冰凍") && strings.Contains(blob, "機率"))
	case tokShock:
		return containsAny(low, "chance to shock", "always shock", "inflict shock") ||
			(strings.Contains(blob, "感電") && strings.Contains(blob, "機率") && !strings.Contains(low, "contributes to"))
	case tokIgnite:
		return containsAny(low, "chance to ignite", "always ignite", "inflict ignite") ||
			(strings.Contains(blob, "點燃") && strings.Contains(blob, "機率"))
	case tokPoison:
		return containsAny(low, "chance to poison", "always poison", "inflict poison") ||
			(strings.Contains(blob, "中毒") && strings.Contains(blob, "機率"))
	case tokBleed:
		return containsAny(low, "chance to bleed", "inflict bleed", "inflict bleeding", "chance to inflict bleeding") ||
			strings.Contains(blob, "流血機率") || strings.Contains(blob, "失血機率")
	}
	return false
}

func selectedPartName(info *GemInfo, part int) string {
	if info == nil || len(info.Parts) == 0 {
		return ""
	}
	for _, p := range info.Parts {
		if p.Index == part {
			return p.Name
		}
	}
	if part >= 1 && part <= len(info.Parts) {
		return info.Parts[part-1].Name
	}
	return ""
}

// missingSkillPartEnablerWarning checks whether the main skill's selected
// calculation part needs an enemy condition that the build can actually apply.
// Non-gating diagnostic.
func missingSkillPartEnablerWarning(snap Snapshot) []map[string]any {
	mainIdx := mainSkillGroupIdx(snap)
	if mainIdx < 0 || mainIdx >= len(snap.Skills) || snap.Skills[mainIdx].Disabled {
		return nil
	}
	gem, info, curPart := mainSkillPartInfo(snap)
	if info == nil || len(info.Parts) <= 1 || curPart <= 1 {
		return nil
	}
	partName := selectedPartName(info, curPart)
	cond, ok := skillPartRequiredCondition(partName)
	if !ok {
		return nil
	}
	mainGrp := snap.Skills[mainIdx]
	blockers := groupConditionBlockers(mainGrp, cond.tok)
	mainSelfBlocked := gemForbidsCondition(info, cond.tok)
	mainSupplies := !mainSelfBlocked && len(blockers) == 0 && activeSkillCanSupplyCondition(info, cond.tok)

	var suppliers []string
	for gi, grp := range snap.Skills {
		if grp.Disabled || gi == mainIdx {
			continue
		}
		if len(groupConditionBlockers(grp, cond.tok)) > 0 {
			continue
		}
		for _, g := range grp.Gems {
			if g.Disabled || isSupportGem(g) {
				continue
			}
			oi := lookupGemOf(g)
			if oi == nil || oi.Kind == KindSupport {
				continue
			}
			if oi.ID != "" && oi.ID == info.ID {
				continue
			}
			if activeSkillCanSupplyCondition(oi, cond.tok) {
				suppliers = append(suppliers, displayNameTW(oi))
			}
		}
	}
	if mainSupplies || len(suppliers) > 0 || gearSuppliesCondition(snap, cond.tok) {
		return nil
	}

	skillTw := displayNameTW(info)
	if skillTw == "" {
		skillTw = gemDisplayTW(gem)
	}
	var why []string
	if len(blockers) > 0 {
		wwhy := fmt.Sprintf("主技能組的「%s」帶有 Cannot inflict %s（阻止被輔助技能造成%s）", strings.Join(blockers, "、"), conditionEnglishName(cond.tok), cond.labelTw)
		why = append(why, wwhy)
	}
	if mainSelfBlocked {
		wwhy := fmt.Sprintf("主技能「%s」本身在目錄中就帶有 Cannot inflict %s", skillTw, conditionEnglishName(cond.tok))
		why = append(why, wwhy)
	}
	if len(why) == 0 {
		wwhy := fmt.Sprintf("主技能「%s」本身不是穩定的%s來源", skillTw, cond.labelTw)
		why = append(why, wwhy)
	}
	fixTw := fmt.Sprintf("另外裝備一顆真正能造成%s的主動技能（%s，放在獨立技能組並確認它沒有被同類禁止輔助鎖住）", cond.labelTw, cond.hintTw)
	if len(blockers) > 0 && !mainSelfBlocked {
		fixTw += fmt.Sprintf("，或拿掉「%s」讓主技能本身能造成%s", strings.Join(blockers, "、"), cond.labelTw)
	} else if len(blockers) > 0 {
		fixTw += fmt.Sprintf("；「%s」本身不提供%s，若它沒有其他必要作用可以換掉", strings.Join(blockers, "、"), cond.labelTw)
	}
	detail := fmt.Sprintf(
		"主技能「%s」目前計算的是 skillPart=%d（%s），這一段要敵人已經處於「%s」狀態才會生效；但%s，而且其他已啟用的技能組與裝備也沒有能造成%s的來源。這樣 WebPoB 算出的高倍率在實戰中無法穩定觸發，技能閉環不成立。請%s，再用 webpob_apply 實算。回覆玩家時不要把阻止%s的輔助說成%s來源。",
		skillTw, curPart, partName, cond.labelTw,
		strings.Join(why, "，且"),
		cond.labelTw, fixTw, cond.labelTw, cond.labelTw,
	)
	row := map[string]any{
		"reason":    "missingSkillPartEnabler",
		"detailTw":  detail,
		"skillTw":   skillTw,
		"skillPart": curPart,
		"partName":  partName,
		"need":      string(cond.tok),
	}
	if len(blockers) > 0 {
		row["blockingSupports"] = blockers
	}
	return []map[string]any{row}
}

func conditionEnglishName(cond token) string {
	switch cond {
	case tokFreeze:
		return "Freeze"
	case tokShock:
		return "Shock"
	case tokIgnite:
		return "Ignite"
	case tokPoison:
		return "Poison"
	case tokBleed:
		return "Bleeding"
	case tokBrokenArmour:
		return "Armour Break"
	}
	return string(cond)
}
