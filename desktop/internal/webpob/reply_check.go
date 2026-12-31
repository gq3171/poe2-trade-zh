package webpob

import (
	"fmt"
	"regexp"
	"sort"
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
		if zh := strings.TrimSpace(g.Zh); zh != "" {
			zh = tradify(zh)
			if nameMentioned(reply, zh) && !nameNegated(reply, zh) && !windowHasGemInfo(snap, g) {
				add(g.ZhTw)
			}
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

func cjkFollowedByHan(s string, end int) bool {
	if end >= len(s) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s[end:])
	return unicode.Is(unicode.Han, r)
}

func cjkNameMentionedIndependently(reply, name string) bool {
	if !strings.Contains(reply, name) {
		return false
	}
	search := 0
	bounded := false
	for {
		i := strings.Index(reply[search:], name)
		if i < 0 {
			break
		}
		i += search
		if !cjkFollowedByHan(reply, i+len(name)) {
			bounded = true
			break
		}
		search = i + len(name)
	}
	if !bounded {
		return false
	}
	for _, g := range allGems() {
		if g == nil {
			continue
		}
		for _, longer := range []string{g.ZhTw, g.En, g.Zh, tradify(g.Zh)} {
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
			if g.Zh != "" && (gem.NameSpec == g.Zh || gem.NameSpec == tradify(g.Zh)) {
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

func officializeGemNames(reply string) string {
	reply = strings.TrimSpace(reply)
	if reply == "" {
		return reply
	}
	type repl struct {
		from  string
		to    string
		ascii bool
	}
	var rs []repl
	seen := map[string]bool{}
	add := func(from, to string, ascii bool) {
		from = strings.TrimSpace(from)
		to = strings.TrimSpace(to)
		if from == "" || to == "" || from == to {
			return
		}
		key := from + "\x00" + to
		if seen[key] {
			return
		}
		seen[key] = true
		rs = append(rs, repl{from, to, ascii})
	}
	for _, g := range allGems() {
		if g == nil {
			continue
		}
		tw := strings.TrimSpace(g.ZhTw)
		if tw == "" || !hasCJK(tw) {
			continue
		}
		if g.En != "" {
			add(g.En, tw, true)
		}
		if g.Zh != "" {
			add(g.Zh, tw, false)
			add(tradify(g.Zh), tw, false)
		}
		if alt := strings.ReplaceAll(tw, "迴", "回"); alt != tw {
			add(alt, tw, false)
		}
	}
	sort.Slice(rs, func(i, j int) bool {
		if len(rs[i].from) != len(rs[j].from) {
			return len(rs[i].from) > len(rs[j].from)
		}
		return rs[i].from < rs[j].from
	})
	var catalogCJK []string
	seenCJK := map[string]bool{}
	for _, g := range allGems() {
		if g == nil {
			continue
		}
		for _, n := range []string{g.ZhTw, g.Zh, tradify(g.Zh)} {
			n = strings.TrimSpace(n)
			if n == "" || !hasCJK(n) || seenCJK[n] {
				continue
			}
			seenCJK[n] = true
			catalogCJK = append(catalogCJK, n)
		}
	}
	for _, r := range rs {
		if r.ascii {
			reply = replaceEnglishPhrase(reply, r.from, r.to)
		} else {
			reply = replaceIndependentCJK(reply, r.from, r.to, catalogCJK)
		}
	}
	return reply
}

func replaceEnglishPhrase(s, from, to string) string {
	if from == "" {
		return s
	}
	low := strings.ToLower(s)
	n := strings.ToLower(from)
	var b strings.Builder
	i := 0
	for {
		j := strings.Index(low[i:], n)
		if j < 0 {
			b.WriteString(s[i:])
			return b.String()
		}
		j += i
		beforeOK := j == 0 || !isWordChar(rune(low[j-1]))
		after := j + len(n)
		afterOK := after >= len(low) || !isWordChar(rune(low[after]))
		if beforeOK && afterOK {
			b.WriteString(s[i:j])
			b.WriteString(to)
			i = after
			continue
		}
		b.WriteString(s[i : j+len(n)])
		i = j + len(n)
	}
}

func replaceIndependentCJK(s, from, to string, catalogCJK []string) string {
	if from == "" || from == to {
		return s
	}
	var b strings.Builder
	i := 0
	for {
		j := strings.Index(s[i:], from)
		if j < 0 {
			b.WriteString(s[i:])
			return b.String()
		}
		j += i
		if cjkFollowedByHan(s, j+len(from)) || cjkSpanInsideLongerName(s, j, j+len(from), catalogCJK) {
			b.WriteString(s[i : j+len(from)])
			i = j + len(from)
			continue
		}
		b.WriteString(s[i:j])
		b.WriteString(to)
		i = j + len(from)
	}
}

func cjkSpanInsideLongerName(s string, start, end int, catalogCJK []string) bool {
	for _, longer := range catalogCJK {
		if longer == "" || len(longer) <= end-start || !strings.Contains(longer, s[start:end]) {
			continue
		}
		search := 0
		for {
			k := strings.Index(s[search:], longer)
			if k < 0 {
				break
			}
			k += search
			if start >= k && end <= k+len(longer) {
				return true
			}
			search = k + 1
		}
	}
	return false
}

func unofficialSupportClaims(reply string, snap Snapshot) []string {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return nil
	}
	have := windowNameBlob(snap)
	official := map[string]bool{}
	mainID := mainSkillID(snap)
	skillTW := ""
	if mainID != "" {
		skillTW = gemNameTW(Gem{SkillID: mainID})
	}
	for _, n := range uniqueTW(windowSupportNamesTW(snap, mainID, skillTW)) {
		official[n] = true
	}
	var out []string
	seen := map[string]bool{}
	for _, chunk := range supportListChunks(reply) {
		if official[chunk] || LookupGem(chunk) != nil || skipClaimName(chunk) {
			continue
		}
		if !looksLikeInventedGemName(chunk) {
			continue
		}
		if windowOwnsName(have, snap, chunk) {
			continue
		}
		if seen[chunk] {
			continue
		}
		seen[chunk] = true
		out = append(out, chunk)
	}
	return out
}

func supportListChunks(reply string) []string {
	var out []string
	for _, key := range []string{"輔助", "辅助", "支援"} {
		start := 0
		for {
			idx := strings.Index(reply[start:], key)
			if idx < 0 {
				break
			}
			idx += start + len(key)
			rest := reply[idx:]
			end := len(rest)
			for _, stop := range []string{"。", "！", "？", "；", "\n", "天賦", "装备", "裝備", "主技能", "其他", "角色"} {
				if i := strings.Index(rest, stop); i >= 0 && i < end {
					end = i
				}
			}
			piece := strings.TrimSpace(rest[:end])
			piece = strings.Trim(piece, "：: ")
			for _, part := range strings.FieldsFunc(piece, func(r rune) bool {
				return r == '、' || r == '，' || r == ',' || r == '和' || r == '與' || r == '/'
			}) {
				part = strings.TrimSpace(part)
				part = strings.Trim(part, "「」『』\"'")
				if part != "" {
					out = append(out, part)
				}
			}
			start = idx
		}
	}
	return out
}

func looksLikeInventedGemName(name string) bool {
	n := utf8.RuneCountInString(name)
	if n < 2 || n > 12 {
		return false
	}
	han := 0
	for _, r := range name {
		switch r {
		case '的', '在', '都', '是', '了', '把', '這', '那', '我', '你', '不', '沒':
			return false
		}
		if unicode.Is(unicode.Han, r) {
			han++
		}
	}
	return han >= 2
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
			if !isSupportGem(g) {
				continue
			}
			add(g)
		}
	}
	return names
}

func otherSkillGroupsTW(snap Snapshot) []string {
	idx := mainSkillGroupIndex(snap)
	var out []string
	for i, grp := range snap.Skills {
		if i == idx {
			continue
		}
		active := ""
		var sup []string
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				if n := gemNameTW(g); n != "" {
					sup = append(sup, n)
				}
				continue
			}
			if active == "" {
				active = gemNameTW(g)
				if g.Disabled {
					active += "（停用）"
				}
			}
		}
		if active == "" {
			continue
		}
		if grp.Disabled && !strings.Contains(active, "停用") {
			active += "（停用）"
		}
		if len(sup) > 0 {
			out = append(out, active+"（"+strings.Join(sup, "、")+"）")
		} else {
			out = append(out, active)
		}
	}
	return uniqueTW(out)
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
	others := otherSkillGroupsTW(snap)

	var gear []string
	for _, it := range snap.Items {
		if n := itemDisplayTW(it); n != "" {
			gear = append(gear, n)
		}
	}
	nodes := make([]int, 0, len(snap.Jewels))
	for node := range snap.Jewels {
		nodes = append(nodes, node)
	}
	sort.Ints(nodes)
	for _, node := range nodes {
		id := snap.Jewels[node]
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
		b.WriteString("，主技能輔助")
		b.WriteString(strings.Join(supports, "、"))
	}
	if len(others) > 0 {
		b.WriteString("，其他技能組")
		b.WriteString(strings.Join(others, "、"))
	}
	if len(gear) > 0 {
		b.WriteString("，裝備")
		b.WriteString(strings.Join(gear, "、"))
	}
	b.WriteString("。")
	return b.String()
}

func allocatedTreeCount(snap Snapshot) int {
	seen := map[int]bool{}
	n := 0
	for _, id := range snap.Nodes {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		n++
	}
	return n
}

func windowHasOffhand(snap Snapshot) bool {
	for _, it := range snap.Items {
		if normalizeEquipmentSlot(it.Slot) == "Weapon 2" && itemSlotFilled(it) {
			return true
		}
	}
	return false
}

func windowConstraintFact(snap Snapshot) string {
	var b strings.Builder
	have := displayedPassiveCount(snap)
	budget := displayedPassiveBudget(snap.Level)
	asc := displayedAscendancyCount(snap)
	b.WriteString("已配置天賦")
	b.WriteString(strconv.Itoa(have))
	b.WriteString("/")
	b.WriteString(strconv.Itoa(budget))
	b.WriteString("。昇華")
	b.WriteString(strconv.Itoa(asc))
	b.WriteString("/8。")
	if weaponBlocksOffhand(snap) {
		b.WriteString("主手是雙手武器，沒有副手欄。")
	} else if !windowHasOffhand(snap) {
		b.WriteString("副手／盾牌／法器／焦點是空欄位。")
	}
	return b.String()
}

func windowHeldAfterApply(snap Snapshot) string {
	held := windowHeldTW(snap)
	rest := strings.TrimPrefix(held, "本機配裝視窗目前是")
	return "視窗已套用" + rest
}

func slotFilled(snap Snapshot, slot string) bool {
	slot = strings.TrimSpace(slot)
	if slot == "" {
		return false
	}
	for _, it := range snap.Items {
		if strings.TrimSpace(it.Slot) != slot {
			continue
		}
		if itemSlotFilled(it) {
			return true
		}
	}
	return false
}

func itemSlotFilled(it Item) bool {
	if strings.TrimSpace(it.StoreID) != "" {
		return true
	}
	for _, line := range it.Lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Rarity:") || line == "--------" {
			continue
		}
		return true
	}
	return false
}

func charmSlotFilled(snap Snapshot) bool {
	for i := 1; i <= 6; i++ {
		if slotFilled(snap, fmt.Sprintf("Charm %d", i)) {
			return true
		}
	}
	return false
}

func gemInfoIsSupport(info *GemInfo) bool {
	if info == nil {
		return false
	}
	if strings.EqualFold(info.Cat, "support") || strings.EqualFold(info.Kind, KindSupport) {
		return true
	}
	if strings.HasPrefix(info.ID, "Support") {
		return true
	}
	for _, alt := range info.AltIDs {
		if strings.HasPrefix(alt, "Support") {
			return true
		}
	}
	return false
}

func activeSkillsClaimedAsSupports(reply string, snap Snapshot) []string {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, chunk := range supportListChunks(reply) {
		info := LookupGem(chunk)
		if info == nil || gemInfoIsSupport(info) {
			continue
		}
		name := displayNameTW(info)
		if name == "" {
			name = chunk
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func claimsEquippedCharms(reply string) bool {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return false
	}
	return listNameMentioned(reply, "護符") && !nameNegated(reply, "護符") && !offhandEmptyMention(reply, "護符")
}

func claimsArmorSet(reply string) bool {
	reply = tradify(strings.TrimSpace(reply))
	return strings.Contains(reply, "頭身手套鞋")
}

func claimsBelt(reply string) bool {
	reply = tradify(strings.TrimSpace(reply))
	return listNameMentioned(reply, "腰帶") && !nameNegated(reply, "腰帶") && !offhandEmptyMention(reply, "腰帶")
}

func listNameMentioned(reply, name string) bool {
	reply = tradify(strings.TrimSpace(reply))
	name = strings.TrimSpace(name)
	if reply == "" || name == "" || !strings.Contains(reply, name) {
		return false
	}
	search := 0
	for {
		i := strings.Index(reply[search:], name)
		if i < 0 {
			return false
		}
		i += search
		end := i + len(name)
		if end >= len(reply) {
			return true
		}
		r, _ := utf8.DecodeRuneInString(reply[end:])
		switch r {
		case '和', '與', '与', '、', '，', ',', '。', '；', '：', ':', ' ', '！', '？', '的', '欄', '槽', '格':
			return true
		}
		if !unicode.Is(unicode.Han, r) {
			return true
		}
		search = end
	}
}

func claimsTwoRings(reply string) bool {
	reply = tradify(strings.TrimSpace(reply))
	for _, p := range []string{"兩枚戒指", "兩隻戒指", "兩只戒指", "兩顆戒指"} {
		if strings.Contains(reply, p) && !nameNegated(reply, "戒指") {
			return true
		}
	}
	return false
}

func claimsWeapon(reply string) bool {
	reply = tradify(strings.TrimSpace(reply))
	for _, name := range []string{"權杖", "魔杖", "法杖"} {
		if nameMentioned(reply, name) && !nameNegated(reply, name) && !offhandEmptyMention(reply, name) {
			return true
		}
	}
	return false
}

func asksPlayerToChoose(reply string) bool {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return false
	}
	for _, p := range []string{
		"請選擇", "请选择",
		"哪個方向", "哪个方向",
		"哪邊繼續", "哪边继续",
		"往哪邊", "往哪边",
		"要往哪",
		"你想先", "你要先",
		"你比較想", "你比较想",
		"告訴我你想", "告诉我你想",
		"要不要繼續", "要不要继续",
		"你想怎麼繼續", "你想怎么继续",
		"方案一", "方案二",
		"還是想先", "还是想先",
		"你想往哪",
		"你下次", "下次開著", "下次再说", "下次再說", "下次跟我",
		"跟我說一聲", "跟我说一声",
		"從現在這個狀態接著", "从现在这个状态接着", "從現在這個狀態", "从现在这个状态",
		"等你下次", "下輪再", "下轮再", "下次來時", "下次来时",
		"工具額度", "工具额度", "額度用完", "额度用完",
		"工具輪次", "工具轮次", "輪次用完", "轮次用完",
		"這輪工具", "这轮工具", "工具用完",
		"輪次已用盡", "轮次已用尽", "工具已用盡", "工具已用尽",
		"沒有額度", "没有额度",
	} {
		if strings.Contains(reply, p) {
			return true
		}
	}
	return false
}

func claimedAllocatedNodes(reply string) (int, bool) {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return 0, false
	}
	patterns := []string{
		`已配置天賦\s*(\d{1,3})`,
		`(\d{1,3})\s*/\s*(?:1[0-2]\d)\b`,
		`目前(?:天賦)?[^\d]{0,16}(\d{1,3})\s*/`,
		`目前天賦只配置了\s*(\d{1,3})`,
		`這\s*(\d{1,3})\s*點`,
		`保留了[^\d]{0,24}(\d{1,3})\s*(?:個)?點`,
		`共\s*(\d{1,3})\s*個點`,
		`共\s*(\d{1,3})\s*點`,
		`(\d{1,3})\s*個(?:天賦)?點`,
		`點了\s*(\d{1,3})`,
		`配置了?\s*(\d{1,3})\s*(?:個)?點`,
		`(?:天賦)?(?:已)?點\s*(\d{1,3})\s*點`,
	}
	for _, p := range patterns {
		m := regexp.MustCompile(p).FindStringSubmatch(reply)
		if len(m) < 2 {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n < 1 || n > 150 {
			continue
		}
		return n, true
	}
	return 0, false
}

func treeCountFits(claimed, have int) bool {
	if claimed <= 0 || have < 0 {
		return true
	}
	return claimed == have
}

func claimsEquippedOffhand(reply string) bool {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return false
	}
	for _, name := range []string{"法器", "盾牌", "副手", "焦點"} {
		if listNameMentioned(reply, name) && !nameNegated(reply, name) && !offhandEmptyMention(reply, name) {
			return true
		}
	}
	return false
}

func offhandEmptyMention(reply, name string) bool {
	idx := strings.Index(reply, name)
	if idx < 0 {
		return false
	}
	start := idx
	if start > 8 {
		start = idx - 8
	}
	end := idx + len(name) + 8
	if end > len(reply) {
		end = len(reply)
	}
	win := reply[start:end]
	for _, p := range []string{"空", "沒有", "没有", "沒配", "未配"} {
		if strings.Contains(win, p) {
			return true
		}
	}
	return false
}

var replyDPSNumRe = regexp.MustCompile(`(?i)(?:DPS|dps)\s*[:：]?\s*(\d+(?:\.\d+)?)|(\d+(?:\.\d+)?)\s*(?:DPS|dps)`)

func quotedReplyDPS(reply string) (float64, bool) {
	m := replyDPSNumRe.FindStringSubmatch(reply)
	if len(m) < 2 {
		return 0, false
	}
	raw := m[1]
	if raw == "" && len(m) > 2 {
		raw = m[2]
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func replyQuotesStaleCalc(reply string, live LiveCalc) bool {
	if !calcLooksLive(live) || live.DPS < 200 {
		return false
	}
	quoted, ok := quotedReplyDPS(reply)
	if !ok {
		return false
	}
	if quoted >= live.DPS*0.5 {
		return false
	}
	return quoted < 100 || quoted*10 < live.DPS
}

func alignReplyToLatestCalc(reply string, calc LiveCalc) string {
	if !calcLooksLive(calc) {
		return reply
	}
	if !replyQuotesStaleCalc(reply, calc) {
		return reply
	}
	live := strconv.FormatFloat(calc.DPS, 'f', 2, 64)
	if quoted, ok := quotedReplyDPS(reply); ok {
		old2 := strconv.FormatFloat(quoted, 'f', 2, 64)
		reply = strings.ReplaceAll(reply, old2, live)
		old := strconv.FormatFloat(quoted, 'f', -1, 64)
		if old != old2 {
			reply = strings.ReplaceAll(reply, old, live)
		}
	}
	trimLive := strconv.FormatFloat(calc.DPS, 'f', 0, 64)
	if !strings.Contains(reply, live) && !strings.Contains(reply, trimLive) {
		reply = strings.TrimSpace(reply) + " 本機最新計算 DPS " + live + "。"
	}
	return reply
}

func replyFactMismatches(reply string, snap Snapshot) []string {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return nil
	}
	var out []string
	if n, ok := claimedAllocatedNodes(reply); ok {
		have := displayedPassiveCount(snap)
		if !treeCountFits(n, have) {
			out = append(out, "你說已點"+strconv.Itoa(n)+"個天賦，視窗已配置天賦"+strconv.Itoa(have)+"/"+strconv.Itoa(displayedPassiveBudget(snap.Level))+"。")
		}
	}
	if n, ok := claimedAscendancyPoints(reply); ok {
		have := displayedAscendancyCount(snap)
		if n != have {
			out = append(out, "你說昇華"+strconv.Itoa(n)+"/8，視窗昇華"+strconv.Itoa(have)+"/8。")
		}
	}
	if claimsFullTree(reply) && !fullTreeFits(snap) {
		out = append(out, "你說天賦已全部點完，視窗已配置天賦"+strconv.Itoa(displayedPassiveCount(snap))+"/"+strconv.Itoa(displayedPassiveBudget(snap.Level))+"。")
	}
	if claimsFullAscendancy(reply) && displayedAscendancyCount(snap) < 8 {
		out = append(out, "你說昇華已點滿，視窗昇華"+strconv.Itoa(displayedAscendancyCount(snap))+"/8。")
	}
	if claimsMissingNameDatabase(reply) {
		out = append(out, "輔助沒寫進視窗不是因為資料庫缺少官方繁中名稱。")
	}
	if others := mainGroupActivesClaimedAsOtherSet(reply, snap); len(others) > 0 {
		out = append(out, strings.Join(others, "、")+"在主技能組裡，不是其他技能組。")
	}
	if claimsEquippedOffhand(reply) && !windowHasOffhand(snap) {
		out = append(out, "你說配了法器、盾牌、副手或焦點，視窗副手是空欄位。")
	}
	if wrong := claimedWrongClassTW(reply, snap); wrong != "" {
		out = append(out, "你說職業是"+wrong+"，視窗是"+windowClassTW(snap)+"。")
	}
	if actives := activeSkillsClaimedAsSupports(reply, snap); len(actives) > 0 {
		out = append(out, strings.Join(actives, "、")+"是技能不是輔助。")
	}
	if claimsEquippedCharms(reply) && !charmSlotFilled(snap) {
		out = append(out, "你說有護符，視窗護符欄是空的。")
	}
	if claimsArmorSet(reply) && (!slotFilled(snap, "Helmet") || !slotFilled(snap, "Body Armour") || !slotFilled(snap, "Gloves") || !slotFilled(snap, "Boots")) {
		out = append(out, "你說有頭身手套鞋，視窗那些欄位沒有齊。")
	}
	if claimsBelt(reply) && !slotFilled(snap, "Belt") {
		out = append(out, "你說有腰帶，視窗腰帶是空欄位。")
	}
	if claimsTwoRings(reply) && (!slotFilled(snap, "Ring 1") || !slotFilled(snap, "Ring 2")) {
		out = append(out, "你說有兩枚戒指，視窗沒有兩枚戒指。")
	}
	if claimsWeapon(reply) && !slotFilled(snap, "Weapon 1") {
		out = append(out, "你說有權杖或魔杖，視窗主手是空欄位。")
	}
	return out
}

func claimedAscendancyPoints(reply string) (int, bool) {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return 0, false
	}
	patterns := []string{
		`昇華\s*(\d{1,2})\s*/\s*8`,
		`(\d{1,2})\s*/\s*8\s*昇華`,
	}
	for _, p := range patterns {
		m := regexp.MustCompile(p).FindStringSubmatch(reply)
		if len(m) < 2 {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n < 0 || n > 8 {
			continue
		}
		return n, true
	}
	return 0, false
}

func claimsFullAscendancy(reply string) bool {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return false
	}
	for _, p := range []string{"昇華已點滿", "點滿昇華", "昇華點滿", "昇華點完", "昇華已點完"} {
		if strings.Contains(reply, p) {
			return true
		}
	}
	return false
}

func alignDisplayedTreeCounts(reply string, snap Snapshot) string {
	s := strings.TrimSpace(reply)
	if s == "" {
		return s
	}
	have := displayedPassiveCount(snap)
	budget := displayedPassiveBudget(snap.Level)
	want := strconv.Itoa(have)
	if budget >= 40 {
		reSlash := regexp.MustCompile(`(\d{1,3})\s*/\s*` + strconv.Itoa(budget) + `\b`)
		s = reSlash.ReplaceAllString(s, want+"/"+strconv.Itoa(budget))
	}
	reConfigured := regexp.MustCompile(`(已配置天賦\s*)(\d{1,3})`)
	s = reConfigured.ReplaceAllString(s, "${1}"+want)
	reDian := regexp.MustCompile(`((?:目前)?(?:天賦)?(?:只)?配置了\s*)(\d{1,3})(\s*(?:個)?點)`)
	s = reDian.ReplaceAllString(s, "${1}"+want+"${3}")
	reZhe := regexp.MustCompile(`(這\s*)(\d{1,3})(\s*點)`)
	s = reZhe.ReplaceAllString(s, "${1}"+want+"${3}")
	reGong := regexp.MustCompile(`(共\s*)(\d{1,3})(\s*(?:個)?點)`)
	s = reGong.ReplaceAllString(s, "${1}"+want+"${3}")
	asc := displayedAscendancyCount(snap)
	ascWant := strconv.Itoa(asc)
	reAsc := regexp.MustCompile(`((?:昇華|升華|升华)\s*)(\d{1,2})(\s*/\s*8)`)
	s = reAsc.ReplaceAllString(s, "${1}"+ascWant+"${3}")
	reAscFlip := regexp.MustCompile(`(\d{1,2})(\s*/\s*8\s*(?:昇華|升華|升华))`)
	s = reAscFlip.ReplaceAllString(s, ascWant+"${2}")
	return s
}

func stripFalseTreeAndGearClaims(reply string, snap Snapshot) string {
	s := strings.TrimSpace(reply)
	if s == "" {
		return s
	}
	s = alignDisplayedTreeCounts(s, snap)
	if n, ok := claimedAllocatedNodes(s); ok && !treeCountFits(n, displayedPassiveCount(snap)) {
		s = dropSentencesWithWrongTreeCount(s)
	}
	if n, ok := claimedAscendancyPoints(s); ok && n != displayedAscendancyCount(snap) {
		s = dropSentencesWithWrongAscendancyCount(s)
	}
	if claimsFullTree(s) && !fullTreeFits(snap) {
		s = dropSentencesWithFullTreeClaim(s)
	}
	if claimsFullAscendancy(s) && displayedAscendancyCount(snap) < 8 {
		s = dropSentencesWithFullAscendancyClaim(s)
	}
	if claimsMissingNameDatabase(s) {
		s = dropSentencesWithDatabaseBlame(s)
	}
	if claimsEquippedOffhand(s) && !windowHasOffhand(snap) {
		s = dropOffhandClaims(s)
	}
	s = correctClassClaims(s, snap)
	s = dropActivesFromSupportLists(s, snap)
	s = dropMainActivesAsOtherSet(s, snap)
	s = dropEmptyEquippedSlotClaims(s, snap)
	s = stripPlayerChoiceAsk(s)
	s = tidyBrokenReplyPunct(s)
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "，、；")
	return s
}

func knownClassTW() []string {
	return []string{"女術者", "女巫", "僧侶", "傭兵", "遊俠", "女獵手", "戰士", "德魯伊"}
}

func windowClassTW(snap Snapshot) string {
	_, tw := resolveClassName(snap.ClassName)
	if tw != "" {
		return tw
	}
	return ""
}

func claimedWrongClassTW(reply string, snap Snapshot) string {
	have := windowClassTW(snap)
	if have == "" {
		return ""
	}
	reply = tradify(strings.TrimSpace(reply))
	for _, name := range knownClassTW() {
		if name == have {
			continue
		}
		if listNameMentioned(reply, name) && !nameNegated(reply, name) {
			return name
		}
	}
	return ""
}

func correctClassClaims(s string, snap Snapshot) string {
	have := windowClassTW(snap)
	if have == "" {
		return s
	}
	for _, name := range knownClassTW() {
		if name == have {
			continue
		}
		if listNameMentioned(s, name) {
			s = replaceIndependentName(s, name, have)
		}
	}
	return s
}

func replaceIndependentName(s, from, to string) string {
	if from == "" || from == to || !strings.Contains(s, from) {
		return s
	}
	var b strings.Builder
	search := 0
	for {
		i := strings.Index(s[search:], from)
		if i < 0 {
			b.WriteString(s[search:])
			break
		}
		i += search
		end := i + len(from)
		if cjkFollowedByHan(s, end) {
			b.WriteString(s[search:end])
			search = end
			continue
		}
		b.WriteString(s[search:i])
		b.WriteString(to)
		search = end
	}
	return b.String()
}

func tidyBrokenReplyPunct(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	for strings.Contains(s, "：。") {
		s = strings.ReplaceAll(s, "：。", "：")
	}
	s = strings.ReplaceAll(s, "：.", "：")
	s = strings.ReplaceAll(s, ":。", "：")
	s = regexp.MustCompile(`([：:。])\s*-\s+`).ReplaceAllString(s, "$1")
	s = strings.ReplaceAll(s, "＋＋", "＋")
	s = strings.ReplaceAll(s, "＋。", "。")
	s = strings.ReplaceAll(s, "＋，", "，")
	s = strings.TrimSpace(s)
	return s
}

func dropActivesFromSupportLists(s string, snap Snapshot) string {
	actives := activeSkillsClaimedAsSupports(s, snap)
	if len(actives) == 0 {
		return s
	}
	parts := regexp.MustCompile(`[。！？\n]`).Split(s, -1)
	var keep []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.Contains(p, "輔助") || strings.Contains(p, "辅助") || strings.Contains(p, "支援") {
			for _, n := range actives {
				p = dropListItem(p, n)
			}
			p = tidyClaimPunct(p)
			if onlySupportLabel(p) {
				continue
			}
		}
		if p != "" {
			keep = append(keep, p)
		}
	}
	if len(keep) == 0 {
		return ""
	}
	return strings.Join(keep, "。") + "。"
}

func onlySupportLabel(p string) bool {
	p = strings.TrimSpace(p)
	p = strings.Trim(p, "：: ，、。")
	p = strings.TrimPrefix(p, "已掛上的")
	p = strings.TrimPrefix(p, "已挂上的")
	p = strings.TrimSpace(p)
	return p == "輔助" || p == "辅助" || p == "支援" || p == ""
}

func dropEmptyEquippedSlotClaims(s string, snap Snapshot) string {
	if claimsArmorSet(s) && (!slotFilled(snap, "Helmet") || !slotFilled(snap, "Body Armour") || !slotFilled(snap, "Gloves") || !slotFilled(snap, "Boots")) {
		s = strings.ReplaceAll(s, "頭身手套鞋", "")
		s = strings.ReplaceAll(s, "头身手套鞋", "")
	}
	if claimsBelt(s) && !slotFilled(snap, "Belt") {
		s = dropListItem(s, "腰帶")
		s = dropListItem(s, "腰带")
	}
	if claimsEquippedCharms(s) && !charmSlotFilled(snap) {
		s = dropListItem(s, "護符")
		s = dropListItem(s, "护符")
	}
	if claimsTwoRings(s) && (!slotFilled(snap, "Ring 1") || !slotFilled(snap, "Ring 2")) {
		for _, n := range []string{"兩枚戒指", "兩隻戒指", "兩只戒指", "兩顆戒指", "两枚戒指", "两只戒指"} {
			s = dropListItem(s, n)
		}
	}
	if claimsWeapon(s) && !slotFilled(snap, "Weapon 1") {
		for _, n := range []string{"權杖", "魔杖", "法杖", "权杖"} {
			s = dropListItem(s, n)
		}
	}
	s = tidyClaimPunct(s)
	parts := regexp.MustCompile(`[。！？\n]`).Split(s, -1)
	var keep []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, "，、；")
		if p == "" || p == "包含" || p == "裝備包含" || p == "装备包含" {
			continue
		}
		keep = append(keep, p)
	}
	if len(keep) == 0 {
		return ""
	}
	return strings.Join(keep, "。") + "。"
}

func dropListItem(s, name string) string {
	if name == "" || !strings.Contains(s, name) {
		return s
	}
	s = strings.ReplaceAll(s, "、"+name+"、", "、")
	s = strings.ReplaceAll(s, "、"+name, "")
	s = strings.ReplaceAll(s, name+"、", "")
	s = strings.ReplaceAll(s, "和"+name, "")
	s = strings.ReplaceAll(s, "與"+name, "")
	s = strings.ReplaceAll(s, "与"+name, "")
	s = strings.ReplaceAll(s, name, "")
	return s
}

func tidyClaimPunct(s string) string {
	for strings.Contains(s, "、、") {
		s = strings.ReplaceAll(s, "、、", "、")
	}
	s = strings.ReplaceAll(s, "，，", "，")
	s = strings.ReplaceAll(s, "、和", "和")
	s = strings.ReplaceAll(s, "、與", "與")
	s = strings.ReplaceAll(s, "、与", "与")
	for _, p := range []string{"包含、", "包含和", "包含與", "包含与"} {
		for strings.Contains(s, p) {
			s = strings.ReplaceAll(s, p, "包含")
		}
	}
	s = strings.Trim(s, "、，")
	s = strings.ReplaceAll(s, "  ", " ")
	return strings.TrimSpace(s)
}

func stripPlayerChoiceAsk(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || !asksPlayerToChoose(s) {
		return s
	}
	parts := regexp.MustCompile(`[。！？?\n]`).Split(s, -1)
	var keep []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || asksPlayerToChoose(p) {
			continue
		}
		keep = append(keep, p)
	}
	if len(keep) == 0 {
		return ""
	}
	return strings.Join(keep, "。") + "。"
}

func claimsFullTree(reply string) bool {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return false
	}
	for _, p := range []string{"全部點完", "已全部點完", "點滿天賦", "天賦點滿", "點滿了"} {
		if strings.Contains(reply, p) {
			return true
		}
	}
	return false
}

func fullTreeFits(snap Snapshot) bool {
	budget := displayedPassiveBudget(snap.Level)
	have := displayedPassiveCount(snap)
	if budget >= 40 {
		return have >= budget-15
	}
	return have >= 40
}

func claimsMissingNameDatabase(reply string) bool {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return false
	}
	hasDB := strings.Contains(reply, "資料庫") || strings.Contains(reply, "數據庫") || strings.Contains(reply, "数据库") || strings.Contains(reply, "本地庫") || strings.Contains(reply, "本地数据库")
	if !hasDB {
		return false
	}
	return strings.Contains(reply, "找不到") || strings.Contains(reply, "找不到官方") ||
		strings.Contains(reply, "沒有官方") || strings.Contains(reply, "無法找到") ||
		strings.Contains(reply, "查不到") || strings.Contains(reply, "沒找到")
}

func dropSentencesWithDatabaseBlame(s string) string {
	parts := regexp.MustCompile(`[。！？\n]`).Split(s, -1)
	var keep []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || claimsMissingNameDatabase(p) {
			continue
		}
		keep = append(keep, p)
	}
	if len(keep) == 0 {
		return ""
	}
	return strings.Join(keep, "。") + "。"
}

func dropSentencesWithFullTreeClaim(s string) string {
	parts := regexp.MustCompile(`[。！？\n]`).Split(s, -1)
	var keep []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || claimsFullTree(p) {
			continue
		}
		keep = append(keep, p)
	}
	if len(keep) == 0 {
		return ""
	}
	return strings.Join(keep, "。") + "。"
}

func mainGroupExtraActivesTW(snap Snapshot) []string {
	idx := mainSkillGroupIndex(snap)
	if idx < 0 || idx >= len(snap.Skills) {
		return nil
	}
	mainID := mainSkillID(snap)
	var names []string
	seen := map[string]bool{}
	for _, g := range snap.Skills[idx].Gems {
		if isSupportGem(g) {
			continue
		}
		if mainID != "" && (g.SkillID == mainID || gemIDsEqual(g.SkillID, mainID)) {
			continue
		}
		n := gemNameTW(g)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
	}
	return names
}

func otherSkillSetPhrases() []string {
	return []string{
		"其他技能組", "其他技能组",
		"第二技能組", "第二技能组",
		"另一個技能組", "另一个技能组",
		"另一組", "另一组",
		"第二組", "第二组",
		"第二輸出", "第二输出",
		"副技能組", "副技能组",
	}
}

func sentenceClaimsOtherSkillSet(p string) bool {
	p = tradify(p)
	for _, phrase := range otherSkillSetPhrases() {
		if strings.Contains(p, phrase) {
			return true
		}
	}
	return false
}

func mainGroupActivesClaimedAsOtherSet(reply string, snap Snapshot) []string {
	reply = tradify(strings.TrimSpace(reply))
	if reply == "" {
		return nil
	}
	names := mainGroupExtraActivesTW(snap)
	if len(names) == 0 {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	parts := regexp.MustCompile(`[。！？?\n]`).Split(reply, -1)
	for _, p := range parts {
		if !sentenceClaimsOtherSkillSet(p) {
			continue
		}
		for _, n := range names {
			if strings.Contains(p, n) && !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

func dropMainActivesAsOtherSet(s string, snap Snapshot) string {
	flagged := mainGroupActivesClaimedAsOtherSet(s, snap)
	if len(flagged) == 0 {
		return s
	}
	parts := regexp.MustCompile(`[。！？\n]`).Split(s, -1)
	var keep []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if sentenceClaimsOtherSkillSet(p) {
			hit := false
			for _, n := range flagged {
				if strings.Contains(tradify(p), n) {
					hit = true
					break
				}
			}
			if hit {
				continue
			}
		}
		keep = append(keep, p)
	}
	if len(keep) == 0 {
		return ""
	}
	return strings.Join(keep, "。") + "。"
}

func dropSentencesWithWrongTreeCount(s string) string {
	parts := regexp.MustCompile(`[。！？\n]`).Split(s, -1)
	var keep []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if n, ok := claimedAllocatedNodes(p); ok && n > 0 {
			continue
		}
		keep = append(keep, p)
	}
	if len(keep) == 0 {
		return ""
	}
	return strings.Join(keep, "。") + "。"
}

func dropSentencesWithWrongAscendancyCount(s string) string {
	parts := regexp.MustCompile(`[。！？\n]`).Split(s, -1)
	var keep []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, ok := claimedAscendancyPoints(p); ok {
			continue
		}
		keep = append(keep, p)
	}
	if len(keep) == 0 {
		return ""
	}
	return strings.Join(keep, "。") + "。"
}

func dropSentencesWithFullAscendancyClaim(s string) string {
	parts := regexp.MustCompile(`[。！？\n]`).Split(s, -1)
	var keep []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || claimsFullAscendancy(p) {
			continue
		}
		keep = append(keep, p)
	}
	if len(keep) == 0 {
		return ""
	}
	return strings.Join(keep, "。") + "。"
}

func dropOffhandClaims(s string) string {
	reps := []string{
		"配法器", "與法器", "和法器", "、法器", "法器、",
		"配盾牌", "與盾牌", "和盾牌", "、盾牌", "盾牌、",
		"副手法器", "副手盾牌", "配副手",
		"＋焦點", "+焦點", "與焦點", "和焦點", "、焦點", "焦點、", "配焦點",
		"＋焦点", "+焦点",
	}
	for _, from := range reps {
		s = strings.ReplaceAll(s, from, "")
	}
	if claimsEquippedOffhand(s) {
		s = strings.ReplaceAll(s, "法器", "")
		s = strings.ReplaceAll(s, "盾牌", "")
		s = strings.ReplaceAll(s, "焦點", "")
		s = strings.ReplaceAll(s, "焦点", "")
	}
	s = strings.ReplaceAll(s, "  ", " ")
	s = strings.ReplaceAll(s, "，，", "，")
	s = strings.ReplaceAll(s, "、、", "、")
	s = strings.ReplaceAll(s, "＋＋", "＋")
	s = strings.Trim(s, "＋+")
	return strings.TrimSpace(s)
}
