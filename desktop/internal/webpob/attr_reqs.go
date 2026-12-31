package webpob

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// supportAttributeCapacity is how many supports of one colour the character
// can actually socket. PoE2 WebPoB uses floor(attribute / 5), not the older
// 2+attr/25 floor-3 host estimate (5/8 vs PoB's 5/31).
func supportAttributeCapacity(haveAttr int) int {
	if haveAttr < 0 {
		return 0
	}
	return haveAttr / 5
}

var reFlatAttribute = regexp.MustCompile(`(?i)^\+?(\d+(?:\.\d+)?)\s+to\s+(all\s+attributes|strength|dexterity|intelligence)\b`)

func classBaseAttributes(class string) (str, dex, intel int) {
	switch strings.ToLower(strings.TrimSpace(class)) {
	case "mercenary", "duelist":
		return 11, 11, 7
	case "warrior", "marauder":
		return 15, 7, 7
	case "ranger", "huntress":
		return 7, 15, 7
	case "monk", "shadow":
		return 7, 11, 11
	case "witch", "sorceress":
		return 7, 7, 15
	case "druid", "templar":
		return 11, 7, 11
	default:
		return 7, 7, 7
	}
}

func liveAttributesReported(calc LiveCalc) bool {
	return calc.Str > 0 || calc.Dex > 0 || calc.Int > 0
}

func characterAttributes(snap Snapshot, calc LiveCalc) (str, dex, intel int) {
	if liveAttributesReported(calc) {
		return calc.Str, calc.Dex, calc.Int
	}
	return estimatedCharacterAttributes(snap)
}

func estimatedCharacterAttributes(snap Snapshot) (str, dex, intel int) {
	baseStr, baseDex, baseInt := classBaseAttributes(snap.ClassName)
	fStr := float64(baseStr)
	fDex := float64(baseDex)
	fInt := float64(baseInt)
	assigned := map[int]bool{}
	fStr += 5 * float64(len(snap.AttrStr))
	fDex += 5 * float64(len(snap.AttrDex))
	fInt += 5 * float64(len(snap.AttrInt))
	for _, id := range snap.AttrStr {
		assigned[id] = true
	}
	for _, id := range snap.AttrDex {
		assigned[id] = true
	}
	for _, id := range snap.AttrInt {
		assigned[id] = true
	}
	for _, id := range snap.Nodes {
		if id == 0 || assigned[id] {
			continue
		}
		ds, dd, di := nodeDefaultAttributeBonus(id)
		fStr += float64(ds)
		fDex += float64(dd)
		fInt += float64(di)
	}
	added := make([]bool, len(snap.Items))
	progress := true
	for progress {
		progress = false
		for i, it := range snap.Items {
			if added[i] || !itemSlotFilled(it) {
				continue
			}
			_, needStr, needDex, needInt := itemAttributeNeedOnBuild(snap, it)
			if float64(needStr) > fStr || float64(needDex) > fDex || float64(needInt) > fInt {
				continue
			}
			s, d, n := itemFlatAttributesFloat(it.Lines)
			fStr += s
			fDex += d
			fInt += n
			added[i] = true
			progress = true
		}
	}
	return int(math.Floor(fStr)), int(math.Floor(fDex)), int(math.Floor(fInt))
}

func nodeDefaultAttributeBonus(id int) (str, dex, intel int) {
	n, ok := treeNode(id)
	if !ok || n.asc != "" {
		return 0, 0, 0
	}
	sid := strings.ToLower(strings.TrimSpace(n.sid))
	switch {
	case strings.HasPrefix(sid, "strength"):
		return 5, 0, 0
	case strings.HasPrefix(sid, "dexterity"):
		return 0, 5, 0
	case strings.HasPrefix(sid, "intelligence"):
		return 0, 0, 5
	default:
		return 0, 0, 0
	}
}

func itemFlatAttributes(lines []string) (str, dex, intel int) {
	s, d, n := itemFlatAttributesFloat(lines)
	return int(math.Floor(s)), int(math.Floor(d)), int(math.Floor(n))
}

func itemFlatAttributesFloat(lines []string) (str, dex, intel float64) {
	for _, line := range itemExplicitModLines(lines) {
		m := reFlatAttribute.FindStringSubmatch(strings.TrimSpace(line))
		if len(m) < 3 {
			continue
		}
		n, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		switch strings.ToLower(m[2]) {
		case "strength":
			str += n
		case "dexterity":
			dex += n
		case "intelligence":
			intel += n
		case "all attributes":
			str += n
			dex += n
			intel += n
		}
	}
	return str, dex, intel
}

func itemAttributeNeed(it Item) (name string, str, dex, intel int) {
	base := LookupItemBase(itemCatalogBase(it))
	if base == nil {
		return "", 0, 0, 0
	}
	label := itemSlotLabel(it)
	if label == "" {
		label = base.Name
	}
	return label, base.Str, base.Dex, base.Int
}

func itemAttributeNeedOnBuild(snap Snapshot, it Item) (name string, str, dex, intel int) {
	name, str, dex, intel = itemAttributeNeed(it)
	if name == "" {
		return name, str, dex, intel
	}
	if allocatedKeystoneID(snap, "Giant's Blood") != 0 && isMartialWeaponItem(it) {
		return name, str * 3, dex * 3, intel * 3
	}
	return name, str, dex, intel
}

func isMartialWeaponItem(it Item) bool {
	base := LookupItemBase(itemCatalogBase(it))
	if base == nil {
		return false
	}
	t := strings.ToLower(strings.TrimSpace(base.Type))
	switch t {
	case "wand", "staff", "sceptre", "focus", "shield", "quiver", "jewel", "amulet", "ring", "belt",
		"helmet", "body armour", "gloves", "boots":
		return false
	}
	blob := t
	for _, tag := range base.Tags {
		blob += " " + strings.ToLower(tag)
	}
	if strings.Contains(blob, "weapon") || strings.Contains(blob, "crossbow") || strings.Contains(blob, "bow") ||
		strings.Contains(blob, "mace") || strings.Contains(blob, "sword") || strings.Contains(blob, "axe") ||
		strings.Contains(blob, "spear") || strings.Contains(blob, "claw") || strings.Contains(blob, "dagger") ||
		strings.Contains(blob, "flail") {
		return true
	}
	return false
}

func unsetAttributeChoiceNodeIDs(snap Snapshot) []int {
	var out []int
	for _, id := range allocatedAttributeChoiceNodeIDs(snap) {
		if nodeAttributeOverride(snap, id) == "" {
			out = append(out, id)
		}
	}
	return out
}

func sampleAllocatedAttributeChoiceNodes(snap Snapshot, limit int) []int {
	ids := allocatedAttributeChoiceNodeIDs(snap)
	if limit <= 0 {
		limit = 8
	}
	if len(ids) > limit {
		return append([]int(nil), ids[:limit]...)
	}
	return append([]int(nil), ids...)
}

func attributeChoiceFlipNote(snap Snapshot, which string) (string, []int) {
	unset := unsetAttributeChoiceNodeIDs(snap)
	if len(unset) == 0 {
		return "", nil
	}
	target := strings.TrimSpace(which)
	if target == "" {
		target = "dex"
	}
	return "尚未覆蓋的屬性旅行節點：" + joinInts(unset, "、") + "。請一次 webpob_edit_attribute 把尚未覆蓋的全部 nodeIds 傳進去改成 " + target + "，不要拆成多輪、不要對已覆蓋的節點再寫一次，也不要拿掉抗性詞綴。", unset
}

func unmetAttributeWarnings(snap Snapshot, calc LiveCalc) []map[string]any {
	haveStr, haveDex, haveInt := characterAttributes(snap, calc)
	var out []map[string]any
	add := func(reason, detail string, have, need int, which string) {
		w := map[string]any{
			"reason":   reason,
			"detailTw": detail,
			"have":     have,
			"need":     need,
			"attr":     which,
		}
		if note, ids := attributeChoiceFlipNote(snap, which); note != "" {
			w["detailTw"] = strings.TrimSpace(detail + " " + note)
			w["unsetAttributeChoiceNodes"] = ids
			w["allocatedAttributeChoiceNodes"] = sampleAllocatedAttributeChoiceNodes(snap, 8)
		}
		out = append(out, w)
	}
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		label, needStr, needDex, needInt := itemAttributeNeedOnBuild(snap, it)
		if label == "" {
			continue
		}
		if needStr > haveStr {
			add("unmetStrength", fmt.Sprintf("力量不足（目前 %d，需求 %d）：%s 需要 %d 力量。請點力量旅行節點或改詞綴／底材。", haveStr, needStr, label, needStr), haveStr, needStr, "str")
		}
		if needDex > haveDex {
			add("unmetDexterity", fmt.Sprintf("敏捷不足（目前 %d，需求 %d）：%s 需要 %d 敏捷。請點敏捷旅行節點或改詞綴／底材。", haveDex, needDex, label, needDex), haveDex, needDex, "dex")
		}
		if needInt > haveInt {
			add("unmetIntelligence", fmt.Sprintf("智慧不足（目前 %d，需求 %d）：%s 需要 %d 智慧。請點智慧旅行節點或改詞綴／底材。", haveInt, needInt, label, needInt), haveInt, needInt, "int")
		}
	}
	out = append(out, supportAttributeLimitWarnings(snap, calc)...)
	return out
}

func attachAttributeChoiceFlip(out map[string]any, snap Snapshot, calc LiveCalc) {
	if out == nil {
		return
	}
	unmet := false
	for _, w := range unmetAttributeWarnings(snap, calc) {
		switch asString(w["reason"]) {
		case "unmetStrength", "unmetDexterity", "unmetIntelligence":
			unmet = true
		}
	}
	unset := unsetAttributeChoiceNodeIDs(snap)
	if !unmet && len(unset) == 0 {
		return
	}
	if len(unset) > 0 {
		out["unsetAttributeChoiceNodes"] = unset
	}
	sample := sampleAllocatedAttributeChoiceNodes(snap, 8)
	if len(sample) > 0 {
		out["allocatedAttributeChoiceNodes"] = sample
	}
}

func unmetAttributeStatusLine(snap Snapshot, calc LiveCalc) string {
	seen := map[string]bool{}
	var parts []string
	for _, w := range unmetAttributeWarnings(snap, calc) {
		reason := asString(w["reason"])
		if reason == "" || seen[reason] {
			continue
		}
		seen[reason] = true
		d := strings.TrimSpace(asString(w["detailTw"]))
		if i := strings.Index(d, "："); i > 0 {
			d = strings.TrimSpace(d[:i])
		}
		if d == "" {
			continue
		}
		parts = append(parts, d)
	}
	if len(parts) == 0 {
		return ""
	}
	for i, p := range parts {
		parts[i] = strings.TrimRight(strings.TrimSpace(p), "。.")
	}
	return strings.Join(parts, "。") + "。"
}

func supportGemColor(g Gem) string {
	info := LookupGem(g.SkillID)
	if info == nil {
		info = LookupGem(g.NameSpec)
	}
	if info == nil || !strings.EqualFold(info.Cat, "support") {
		return ""
	}
	c := strings.ToLower(strings.TrimSpace(info.Color))
	switch c {
	case "red", "str", "strength":
		return "str"
	case "green", "dex", "dexterity":
		return "dex"
	case "blue", "int", "intelligence":
		return "int"
	case "white":
		return "white"
	}
	if info.AttrStr >= info.AttrDex && info.AttrStr >= info.AttrInt && info.AttrStr > 0 {
		return "str"
	}
	if info.AttrDex >= info.AttrInt && info.AttrDex > 0 {
		return "dex"
	}
	if info.AttrInt > 0 {
		return "int"
	}
	return ""
}

func supportAttributeCounts(snap Snapshot) (str, dex, intel int) {
	for _, grp := range snap.Skills {
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			switch supportGemColor(g) {
			case "str":
				str++
			case "dex":
				dex++
			case "int":
				intel++
			}
		}
	}
	return str, dex, intel
}

func overflowingSupportNames(snap Snapshot, color string) []string {
	var names []string
	seen := map[string]bool{}
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if g.Disabled || supportGemColor(g) != color {
				continue
			}
			name := gemLabelTW(g)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}

func supportAttributeLimitWarnings(snap Snapshot, calc LiveCalc) []map[string]any {
	strN, dexN, intN := supportAttributeCounts(snap)
	haveStr, haveDex, haveInt := characterAttributes(snap, calc)
	strCap := supportAttributeCapacity(haveStr)
	dexCap := supportAttributeCapacity(haveDex)
	intCap := supportAttributeCapacity(haveInt)
	var out []map[string]any
	add := func(reason, which, label string, have, limit, attr int) {
		need := have - limit
		if need < 1 {
			need = 1
		}
		ids := supportLimitAttributeNodeIDs(snap, which, need)
		overflowing := overflowingSupportNames(snap, which)
		detail := fmt.Sprintf("%s輔助上限超出（%d/%d；目前%s %d）", label, have, limit, label, attr)
		if len(overflowing) > 0 {
			detail += "：超出的" + label + "輔助是「" + strings.Join(overflowing, "、") + "」"
		}
		if len(ids) > 0 {
			detail += fmt.Sprintf("。請一次 webpob_edit_attribute nodeIds=[%s] attr=%s 把剛好 %d 個屬性旅行節點改成%s（每點 +5 %s，上限從 %d 升到 %d）。或立刻把多的%s輔助換成其他屬性輔助。不要一顆一顆拔輔助。", joinInts(ids, ","), which, len(ids), label, label, limit, limit+len(ids), label)
		} else {
			detail += fmt.Sprintf("。需要把 %d 個屬性旅行節點改成%s，但樹上沒有可改的屬性旅行節點時，立刻把多的%s輔助換成其他屬性輔助。不要一顆一顆拔。", need, label, label)
		}
		w := map[string]any{
			"reason":   reason,
			"detailTw": detail,
			"have":     have,
			"limit":    limit,
			"current":  attr,
			"attr":     which,
			"need":     need,
		}
		if len(overflowing) > 0 {
			w["overflowingSupports"] = overflowing
		}
		if len(ids) > 0 {
			w["nodeIds"] = ids
			w["allocatedAttributeChoiceNodes"] = ids
		}
		out = append(out, w)
	}
	if strN > strCap {
		add("supportStrLimit", "str", "力量", strN, strCap, haveStr)
	}
	if dexN > dexCap {
		add("supportDexLimit", "dex", "敏捷", dexN, dexCap, haveDex)
	}
	if intN > intCap {
		add("supportIntLimit", "int", "智慧", intN, intCap, haveInt)
	}
	return out
}

func supportLimitAttributeNodeIDs(snap Snapshot, attr string, need int) []int {
	if need < 1 {
		need = 1
	}
	unset := unsetAttributeChoiceNodeIDs(snap)
	picked := append([]int(nil), unset...)
	if len(picked) >= need {
		return picked[:need]
	}
	seen := map[int]bool{}
	for _, id := range picked {
		seen[id] = true
	}
	for _, id := range allocatedAttributeChoiceNodeIDs(snap) {
		if seen[id] {
			continue
		}
		if nodeAttributeOverride(snap, id) == attr {
			continue
		}
		picked = append(picked, id)
		seen[id] = true
		if len(picked) >= need {
			break
		}
	}
	if len(picked) > need {
		return picked[:need]
	}
	return picked
}

func attachSupportLimitFix(out map[string]any, snap Snapshot, calc LiveCalc) {
	if out == nil {
		return
	}
	warns := supportAttributeLimitWarnings(snap, calc)
	if len(warns) == 0 {
		return
	}
	var parts []string
	var ids []int
	attr := ""
	for _, w := range warns {
		d := strings.TrimSpace(asString(w["detailTw"]))
		if d != "" {
			parts = append(parts, d)
		}
		if attr == "" {
			attr = asString(w["attr"])
		}
		if raw, ok := w["nodeIds"].([]int); ok {
			ids = append(ids, raw...)
		}
	}
	if len(parts) == 0 {
		return
	}
	hint := strings.Join(parts, " ")
	prev := strings.TrimSpace(asString(out["hint"]))
	if prev == "" {
		out["hint"] = hint
	} else if !strings.Contains(prev, "輔助上限超出") {
		out["hint"] = hint + " " + prev
	}
	if len(ids) > 0 {
		if out["allocatedAttributeChoiceNodes"] == nil {
			out["allocatedAttributeChoiceNodes"] = ids
		}
		if attr != "" {
			out["supportLimitAttr"] = attr
		}
	}
}
