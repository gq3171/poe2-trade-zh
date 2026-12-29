package webpob

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var claimVerbRe = regexp.MustCompile(`(?:加了|鑲了|換成了|換成|改成|用了|帶了|裝了|點了|放了|掛了)([^，。；,.\n]+)`)

func replyNamesAbsentFromWindow(reply string, snap Snapshot) []string {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return nil
	}
	have := windowNameBlob(snap)
	var missing []string
	seen := map[string]bool{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		name = strings.Trim(name, "「」『』\"'")
		if name == "" || seen[name] || skipClaimName(name) {
			return
		}
		if windowOwnsName(have, snap, name) {
			return
		}
		seen[name] = true
		missing = append(missing, name)
	}
	for _, g := range allGems() {
		if g == nil {
			continue
		}
		if nameMentioned(reply, g.ZhTw) && !nameNegated(reply, g.ZhTw) && !windowHasGemInfo(snap, g) {
			add(g.ZhTw)
		}
		if nameMentioned(reply, g.En) && !nameNegated(reply, g.En) && !windowHasGemInfo(snap, g) {
			add(g.En)
		}
	}
	for _, phrase := range claimedPhrases(reply) {
		if !looksLikeClaimedContent(phrase) {
			continue
		}
		add(phrase)
	}
	return missing
}

func claimedPhrases(reply string) []string {
	var out []string
	for _, m := range claimVerbRe.FindAllStringSubmatch(reply, -1) {
		if len(m) < 2 {
			continue
		}
		chunk := strings.TrimSpace(m[1])
		for _, part := range strings.FieldsFunc(chunk, func(r rune) bool {
			return r == '和' || r == '、' || r == '與' || r == '&' || r == '/'
		}) {
			part = strings.TrimSpace(part)
			part = strings.TrimPrefix(part, "也")
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

func looksLikeClaimedContent(name string) bool {
	if LookupGem(name) != nil {
		return true
	}
	for _, p := range []string{
		"珠寶", "寶石", "紅寶石", "藍寶石", "綠寶石", "杖", "劍", "盾", "甲", "頭盔", "腰帶", "戒指", "護身符",
		"Jewel", "Ruby", "Wand", "Staff", "Sword",
	} {
		if strings.Contains(name, p) {
			return true
		}
	}
	return false
}

func skipClaimName(name string) bool {
	switch name {
	case "天賦", "被動", "技能", "輔助", "裝備", "珠寶", "配裝", "視窗", "主技能", "藥劑", "護符", "被動樹", "天賦樹", "頁面", "页面", "新建頁面", "新建页面":
		return true
	}
	return utf8.RuneCountInString(name) < 2
}

func nameNegated(reply, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	idx := strings.Index(reply, name)
	if idx < 0 {
		low := strings.ToLower(reply)
		n := strings.ToLower(name)
		idx = strings.Index(low, n)
		if idx < 0 {
			return false
		}
	}
	prefix := reply[:idx]
	runes := []rune(prefix)
	if len(runes) > 20 {
		prefix = string(runes[len(runes)-20:])
	}
	for _, n := range []string{"不是", "沒有", "没有", "沒加", "並非", "而非", "不要", "別用", "不是用", "並不是"} {
		if strings.Contains(prefix, n) {
			return true
		}
	}
	return false
}

func nameMentioned(reply, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) < 2 {
		return false
	}
	if isASCIIName(name) {
		if len(name) < 4 {
			return false
		}
		return englishNameMentioned(reply, name)
	}
	return cjkNameMentionedIndependently(reply, name)
}

func cjkNameMentionedIndependently(reply, name string) bool {
	if !strings.Contains(reply, name) {
		return false
	}
	for _, g := range allGems() {
		if g == nil {
			continue
		}
		for _, longer := range []string{g.ZhTw, g.En} {
			if longer == "" || longer == name || !strings.Contains(longer, name) {
				continue
			}
			if utf8.RuneCountInString(longer) <= utf8.RuneCountInString(name) {
				continue
			}
			if !strings.Contains(reply, longer) {
				continue
			}
			if !strings.Contains(strings.ReplaceAll(reply, longer, ""), name) {
				return false
			}
		}
	}
	return true
}

func isASCIIName(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}

func englishNameMentioned(reply, name string) bool {
	low := strings.ToLower(reply)
	n := strings.ToLower(name)
	if strings.Contains(n, " ") {
		return strings.Contains(low, n)
	}
	idx := 0
	for {
		i := strings.Index(low[idx:], n)
		if i < 0 {
			return false
		}
		i += idx
		beforeOK := i == 0 || !isWordChar(rune(low[i-1]))
		after := i + len(n)
		afterOK := after >= len(low) || !isWordChar(rune(low[after]))
		if beforeOK && afterOK {
			return true
		}
		idx = i + len(n)
	}
}

func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func windowOwnsName(blob string, snap Snapshot, name string) bool {
	if g := LookupGem(name); g != nil {
		return windowHasGemInfo(snap, g)
	}
	return strings.Contains(blob, strings.ToLower(name))
}

func windowHasGemInfo(snap Snapshot, g *GemInfo) bool {
	if g == nil {
		return false
	}
	ids := []string{g.ID, playerSkillID(g)}
	ids = append(ids, g.AltIDs...)
	ids = append(ids, g.SkillIDs...)
	groups := append([]SkillGroup(nil), snap.Skills...)
	for _, set := range snap.SkillSets {
		groups = append(groups, set.Skills...)
	}
	for _, grp := range groups {
		for _, gem := range grp.Gems {
			for _, id := range ids {
				if id != "" && gemIDsEqual(gem.SkillID, id) {
					return true
				}
			}
			if g.En != "" && strings.EqualFold(gem.NameSpec, g.En) {
				return true
			}
			if g.ZhTw != "" && gem.NameSpec == g.ZhTw {
				return true
			}
		}
	}
	return false
}

func windowNameBlob(snap Snapshot) string {
	var b strings.Builder
	write := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		b.WriteString(strings.ToLower(s))
		b.WriteByte('\n')
	}
	groups := append([]SkillGroup(nil), snap.Skills...)
	for _, set := range snap.SkillSets {
		groups = append(groups, set.Skills...)
	}
	for _, grp := range groups {
		write(grp.Label)
		for _, gem := range grp.Gems {
			write(gem.SkillID)
			write(gem.NameSpec)
			if info := LookupGem(gem.SkillID); info != nil {
				write(info.ZhTw)
				write(info.En)
			}
		}
	}
	for _, it := range snap.Items {
		write(itemIdentity(it))
		write(it.StoreID)
		for _, line := range it.Lines {
			write(line)
		}
	}
	for _, set := range snap.ItemSets {
		for _, it := range set.Slots {
			write(it.Slot)
			write(it.StoreID)
		}
	}
	return b.String()
}

func hasCJK(s string) bool {
	for _, r := range s {
		if r >= 0x4E00 && r <= 0x9FFF {
			return true
		}
	}
	return false
}

func gemNameTW(g Gem) string {
	if info := LookupGem(g.SkillID); info != nil {
		if n := displayNameTW(info); n != "" && hasCJK(n) {
			return n
		}
	}
	if info := LookupGem(g.NameSpec); info != nil {
		if n := displayNameTW(info); n != "" && hasCJK(n) {
			return n
		}
	}
	if g.NameSpec != "" && hasCJK(g.NameSpec) {
		return g.NameSpec
	}
	return ""
}

func itemDisplayTW(it Item) string {
	ident := itemIdentity(it)
	if hasCJK(ident) {
		return ident
	}
	for _, line := range it.Lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Rarity:") || line == "--------" {
			continue
		}
		if hasCJK(line) {
			return line
		}
	}
	return ""
}

func uniqueTW(names []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] || !hasCJK(n) {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

func windowSupportNamesTW(snap Snapshot, mainID, skillTW string) []string {
	idx := mainSkillGroupIndex(snap)
	groups := append([]SkillGroup(nil), snap.Skills...)
	for _, set := range snap.SkillSets {
		groups = append(groups, set.Skills...)
	}
	var names []string
	add := func(g Gem) {
		n := gemNameTW(g)
		if n == "" || n == skillTW {
			return
		}
		names = append(names, n)
	}
	if idx >= 0 && idx < len(snap.Skills) {
		for _, g := range snap.Skills[idx].Gems {
			if mainID != "" && (g.SkillID == mainID || gemIDsEqual(g.SkillID, mainID)) {
				continue
			}
			add(g)
		}
	}
	for i, grp := range groups {
		if i == idx {
			continue
		}
		for _, g := range grp.Gems {
			if !isSupportGem(g) {
				continue
			}
			add(g)
		}
	}
	return names
}

// windowHeldTW is a short Traditional Chinese sentence of what the window holds.
// It is not a BD recipe or keyword judgment.
func windowHeldTW(snap Snapshot) string {
	_, classTW := resolveClassName(snap.ClassName)
	_, ascTW := resolveAscendancy(snap.Ascendancy)
	who := uniqueTW([]string{classTW, ascTW})

	skillTW := ""
	mainID := mainSkillID(snap)
	if mainID != "" {
		skillTW = gemNameTW(Gem{SkillID: mainID})
	}
	supports := uniqueTW(windowSupportNamesTW(snap, mainID, skillTW))

	var gear []string
	for _, it := range snap.Items {
		if n := itemDisplayTW(it); n != "" {
			gear = append(gear, n)
		}
	}
	for node, id := range snap.Jewels {
		ref := ""
		if snap.JewelRefs != nil {
			ref = snap.JewelRefs[node]
		}
		if it, ok := findJewelItem(snap, id, ref); ok {
			if n := itemDisplayTW(it); n != "" {
				gear = append(gear, n)
			}
		}
	}
	gear = uniqueTW(gear)
	if len(gear) > 4 {
		gear = gear[:4]
	}

	var b strings.Builder
	b.WriteString("本機配裝視窗目前是")
	if len(who) > 0 {
		b.WriteString(strings.Join(who, "、"))
	} else {
		b.WriteString("這一套")
	}
	if snap.Level > 1 {
		b.WriteString("，角色等級")
		b.WriteString(strconv.Itoa(snap.Level))
	}
	if skillTW != "" {
		b.WriteString("，主技能")
		b.WriteString(skillTW)
	}
	if len(supports) > 0 {
		b.WriteString("，輔助")
		b.WriteString(strings.Join(supports, "、"))
	}
	if len(gear) > 0 {
		b.WriteString("，裝備")
		b.WriteString(strings.Join(gear, "、"))
	}
	b.WriteString("。")
	return b.String()
}
