package gamedict

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"poe2-price-checker/web"
)

type bundle struct {
	enBase    map[string]string // lower English -> canonical English
	baseTW    map[string]string // canonical English -> TW
	revBase   map[string]string // TW -> canonical English
	enUnique  map[string]string
	uniqueTW  map[string]string
	revUnique map[string]string
	byId      map[string]string
	enById    map[string]string
	modIndex  map[string][]modCand
}

type modCand struct {
	id       string
	group    string
	template string
}

type rawBundle struct {
	Stats struct {
		ByID     map[string]string            `json:"byId"`
		EnByID   map[string]string            `json:"enById"`
		Variants map[string]map[string]string `json:"variants"`
	} `json:"stats"`
	Items struct {
		Base     map[string]string `json:"base"`
		Names    map[string]string `json:"names"`
		RevBase  map[string]string `json:"revBase"`
		RevNames map[string]string `json:"revNames"`
	} `json:"items"`
}

var (
	loadOnce  sync.Once
	loaded    *bundle
	reMarkup  = regexp.MustCompile(`\[([^\]|]*)\|([^\]]*)\]`)
	reBracket = regexp.MustCompile(`\[([^\]]*)\]`)
	reNum     = regexp.MustCompile(`[+-]?\d+(?:\.\d+)?`)
	reLocal   = regexp.MustCompile(`\s*[（(]\s*(?:Local|部分|區域)\s*[)）]`)
)

var groupPriority = []string{"explicit", "implicit", "fractured", "desecrated", "crafted", "enchant", "rune", "sanctum", "skill", "pseudo"}

func get() *bundle {
	loadOnce.Do(func() {
		loaded = loadFromFS(web.Assets())
	})
	return loaded
}

func loadFromFS(fsys fs.FS) *bundle {
	b := &bundle{
		enBase:    map[string]string{},
		baseTW:    map[string]string{},
		revBase:   map[string]string{},
		enUnique:  map[string]string{},
		uniqueTW:  map[string]string{},
		revUnique: map[string]string{},
		byId:      map[string]string{},
		enById:    map[string]string{},
		modIndex:  map[string][]modCand{},
	}
	if fsys == nil {
		return b
	}
	raw, err := fs.ReadFile(fsys, "dict_bundle.js")
	if err != nil {
		return b
	}
	s := string(raw)
	idx := strings.Index(s, "=")
	if idx < 0 {
		return b
	}
	payload := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s[idx+1:]), ";"))
	var parsed rawBundle
	if json.Unmarshal([]byte(payload), &parsed) != nil {
		return b
	}
	for en, tw := range parsed.Items.Base {
		en = strings.TrimSpace(en)
		if en == "" {
			continue
		}
		b.enBase[strings.ToLower(en)] = en
		b.baseTW[en] = tw
		if tw != "" {
			b.revBase[tw] = en
		}
	}
	for tw, en := range parsed.Items.RevBase {
		if tw != "" && en != "" {
			b.revBase[tw] = en
			b.enBase[strings.ToLower(en)] = en
		}
	}
	for en, tw := range parsed.Items.Names {
		en = strings.TrimSpace(en)
		if en == "" {
			continue
		}
		b.enUnique[strings.ToLower(en)] = en
		b.uniqueTW[en] = tw
		if tw != "" {
			b.revUnique[tw] = en
		}
	}
	for tw, en := range parsed.Items.RevNames {
		if tw != "" && en != "" {
			b.revUnique[tw] = en
			b.enUnique[strings.ToLower(en)] = en
		}
	}
	if parsed.Stats.ByID != nil {
		b.byId = parsed.Stats.ByID
	}
	if parsed.Stats.EnByID != nil {
		b.enById = parsed.Stats.EnByID
	}
	add := func(text, id string) {
		if text == "" || id == "" {
			return
		}
		group := strings.Split(id, ".")[0]
		c := modCand{id: id, group: group, template: text}
		for _, k := range []string{indexKey(text), MatchKey(text), particleFold(text)} {
			if k == "" {
				continue
			}
			dup := false
			for _, existing := range b.modIndex[k] {
				if existing.id == id && existing.template == text {
					dup = true
					break
				}
			}
			if !dup {
				b.modIndex[k] = append(b.modIndex[k], c)
			}
		}
	}
	for id, tw := range parsed.Stats.ByID {
		add(tw, id)
	}
	for id, en := range parsed.Stats.EnByID {
		add(en, id)
	}
	for id, m := range parsed.Stats.Variants {
		for en, tw := range m {
			add(en, id)
			add(tw, id)
		}
	}
	return b
}

// StatMatch is a Trade2 stat resolved from a clipboard or template line.
type StatMatch struct {
	ID       string
	TW       string
	Template string
	Matched  string
	// Flipped is true when the line was matched after swapping
	// increase/decrease polarity onto a single bidirectional stat.
	Flipped bool
}

// LookupStat resolves a mod line or official template to a Trade2 stat id
// and Traditional Chinese display text. Unknown input returns empty strings.
func LookupStat(text string) (id, tw, template string) {
	m := LookupStatMatch(text)
	return m.ID, m.TW, m.Template
}

// LookupStatMatch is LookupStat plus whether polarity was flipped to hit the id.
func LookupStatMatch(text string) StatMatch {
	id, tw, tmpl, matched, flipped := lookupStat(text)
	return StatMatch{ID: id, TW: tw, Template: tmpl, Matched: matched, Flipped: flipped}
}

// CanonicalBaseEN returns the official English base type, or empty if unknown.
func CanonicalBaseEN(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	b := get()
	if en, ok := b.revBase[s]; ok {
		return en
	}
	if en, ok := b.enBase[strings.ToLower(s)]; ok {
		return en
	}
	return ""
}

// IdentityBase is the English base used for pooling. Unmapped names stay as-is.
func IdentityBase(s string) string {
	if en := CanonicalBaseEN(s); en != "" {
		return en
	}
	return strings.TrimSpace(s)
}

// BaseTW returns the official Traditional Chinese base name.
func BaseTW(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	b := get()
	if tw, ok := b.baseTW[s]; ok && tw != "" {
		return tw
	}
	if en := CanonicalBaseEN(s); en != "" {
		if tw, ok := b.baseTW[en]; ok && tw != "" {
			return tw
		}
	}
	if _, ok := b.revBase[s]; ok {
		return s
	}
	return s
}

// CanonicalUniqueEN returns the official English unique name, or empty if unknown.
func CanonicalUniqueEN(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	b := get()
	if en, ok := b.revUnique[s]; ok {
		return en
	}
	if en, ok := b.enUnique[strings.ToLower(s)]; ok {
		return en
	}
	return ""
}

func IdentityUnique(s string) string {
	if en := CanonicalUniqueEN(s); en != "" {
		return en
	}
	return strings.TrimSpace(s)
}

func UniqueTW(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	b := get()
	if tw, ok := b.uniqueTW[s]; ok && tw != "" {
		return tw
	}
	if en := CanonicalUniqueEN(s); en != "" {
		if tw, ok := b.uniqueTW[en]; ok && tw != "" {
			return tw
		}
	}
	return s
}

// EnglishTradeType is the ASCII Trade2 `type` value, or empty if we must not send CJK.
func EnglishTradeType(s string) string {
	if en := CanonicalBaseEN(s); en != "" && IsASCIIName(en) {
		return en
	}
	if IsASCIIName(s) {
		return strings.TrimSpace(s)
	}
	return ""
}

func EnglishTradeName(s string) string {
	if en := CanonicalUniqueEN(s); en != "" && IsASCIIName(en) {
		return en
	}
	if IsASCIIName(s) {
		return strings.TrimSpace(s)
	}
	return ""
}

// IsASCIIName reports a Trade2-safe English item/base name.
func IsASCIIName(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 80 {
		return false
	}
	hasLetter := false
	for _, r := range s {
		if r >= 0x3400 && r <= 0x9FFF || r >= 0xF900 && r <= 0xFAFF {
			return false
		}
		if unicode.IsLetter(r) && r < 0x250 {
			hasLetter = true
		}
	}
	return hasLetter
}

func HasCJK(s string) bool {
	for _, r := range s {
		if r >= 0x3400 && r <= 0x9FFF {
			return true
		}
	}
	return false
}

func stripMarkup(s string) string {
	s = reMarkup.ReplaceAllString(s, "$2")
	s = reBracket.ReplaceAllString(s, "$1")
	return s
}

func foldLookup(s string) string {
	t := stripMarkup(s)
	t = strings.ReplaceAll(t, "\r", "")
	t = strings.ReplaceAll(t, "\uFF0B", "+")
	t = strings.ReplaceAll(t, "\uFF0D", "-")
	t = strings.ReplaceAll(t, "\u2212", "-")
	t = strings.ReplaceAll(t, "\uFF05", "%")
	t = strings.ReplaceAll(t, "\uFF03", "#")
	t = reLocal.ReplaceAllString(t, " (local)")
	t = strings.ToLower(strings.TrimSpace(t))
	t = strings.ReplaceAll(t, ",", "、")
	t = strings.ReplaceAll(t, "，", "、")
	return t
}

func indexKey(s string) string {
	t := foldLookup(s)
	t = strings.ReplaceAll(t, " ", "")
	return t
}

// MatchKey is the language-agnostic affix key used for bilingual matching.
// Numbers collapse to #; local/global markers stay so local and global stats
// do not share a key.
func MatchKey(s string) string {
	t := foldLookup(s)
	t = reNum.ReplaceAllString(t, "#")
	t = strings.ReplaceAll(t, "+#", "#")
	t = strings.ReplaceAll(t, " ", "")
	return t
}

func pickCand(cands []modCand) modCand {
	if len(cands) == 0 {
		return modCand{}
	}
	best, bestP := cands[0], 99
	for _, c := range cands {
		p := 99
		for i, g := range groupPriority {
			if c.group == g {
				p = i
				break
			}
		}
		if p < bestP {
			best, bestP = c, p
		}
	}
	return best
}

func lookupVariants(text string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, 16)
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	add(text)
	add(rewriteTrailingPolarity(text))
	add(synonymMods(text))
	add(synonymMods(rewriteTrailingPolarity(text)))
	add(compactAllSpaces(synonymMods(rewriteTrailingPolarity(text))))
	add(stripLocalMarker(text))
	add(rewriteTrailingPolarity(stripLocalMarker(text)))
	n := len(out)
	for i := 0; i < n; i++ {
		add(englishSingular(out[i]))
		add(collapseIncreasedAllAttributes(out[i]))
		add(englishSingular(collapseIncreasedAllAttributes(out[i])))
		add(raiseToIncrease(out[i]))
		add(compactNumericSpaces(out[i]))
		add(compactAllSpaces(out[i]))
		add(compactNumericSpaces(raiseToIncrease(out[i])))
		add(synonymMods(out[i]))
		add(synonymMods(compactAllSpaces(raiseToIncrease(out[i]))))
	}
	return out
}

var (
	reTrailRaise = regexp.MustCompile(`^(.+?)(?:提高|增加)\s*([+-]?\d+(?:\.\d+)?)%\s*$`)
	reTrailLower = regexp.MustCompile(`^(.+?)(?:降低|減少)\s*([+-]?\d+(?:\.\d+)?)%\s*$`)
	reLessWord   = regexp.MustCompile(`(?i)\bless\b`)
)

func rewriteTrailingPolarity(s string) string {
	s = strings.TrimSpace(s)
	if m := reTrailLower.FindStringSubmatch(s); m != nil {
		return "減少" + m[2] + "%" + m[1]
	}
	if m := reTrailRaise.FindStringSubmatch(s); m != nil {
		return "增加" + m[2] + "%" + m[1]
	}
	return s
}

func synonymMods(s string) string {
	t := s
	repl := [][2]string{
		{"怪物群落規模", "怪物群大小"},
		{"怪物群落规模", "怪物群大小"},
		{"怪物群落大小", "怪物群大小"},
		{"怪物群規模", "怪物群大小"},
		{"怪物群规模", "怪物群大小"},
		{"群落規模", "群大小"},
		{"群落规模", "群大小"},
		{"群落大小", "群大小"},
		{"規模", "大小"},
		{"规模", "大小"},
		{"裂隙", "裂痕"},
		{"地图", "地圖"},
		{"地圖內的物品數量", "地圖內找到的物品數量"},
		{"地图内的物品数量", "地圖內找到的物品數量"},
	}
	for _, p := range repl {
		t = strings.ReplaceAll(t, p[0], p[1])
	}
	return t
}

func compactAllSpaces(s string) string {
	return strings.Join(strings.Fields(s), "")
}

var particleRunes = map[rune]bool{
	'的': true, '之': true, '中': true, '內': true, '内': true, '里': true, '裡': true, '在': true,
}

func particleFold(s string) string {
	t := MatchKey(s)
	if t == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range t {
		if particleRunes[r] {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// DecreaseLine reports a reduced/less clipboard line (not the swapped lookup form).
func DecreaseLine(s string) bool {
	low := strings.ToLower(s)
	if strings.Contains(s, "減少") || strings.Contains(s, "降低") {
		return true
	}
	if strings.Contains(low, "reduced") || reLessWord.MatchString(low) {
		return true
	}
	return false
}

func raiseToIncrease(s string) string {
	t := s
	t = strings.ReplaceAll(t, "提高", "增加")
	t = strings.ReplaceAll(t, "降低", "減少")
	return t
}

var (
	reSpaceNum = regexp.MustCompile(`\s*([+-]?\d+(?:\.\d+)?)\s*`)
	reSpacePct = regexp.MustCompile(`\s*%\s*`)
)

func compactNumericSpaces(s string) string {
	s = reSpaceNum.ReplaceAllString(s, "$1")
	s = reSpacePct.ReplaceAllString(s, "%")
	return s
}

func swapPolarity(s string) string {
	t := s
	low := strings.ToLower(t)
	if strings.Contains(low, "reduced") {
		t = strings.ReplaceAll(strings.ReplaceAll(t, "reduced", "increased"), "Reduced", "Increased")
	}
	if strings.Contains(t, "減少") {
		t = strings.ReplaceAll(t, "減少", "增加")
	}
	if strings.Contains(t, "降低") {
		t = strings.ReplaceAll(t, "降低", "增加")
	}
	if strings.Contains(t, "提高") {
		t = strings.ReplaceAll(t, "提高", "增加")
	}
	if strings.Contains(low, "less") {
		t = strings.ReplaceAll(strings.ReplaceAll(t, "less", "more"), "Less", "More")
	}
	if strings.Contains(t, "更少") {
		t = strings.ReplaceAll(t, "更少", "更多")
	}
	return t
}

func stripLocalMarker(s string) string {
	return strings.TrimSpace(reLocal.ReplaceAllString(s, ""))
}

var (
	reSlots   = regexp.MustCompile(`(?i)\bslots\b`)
	reSeconds = regexp.MustCompile(`(?i)\bseconds\b`)
	reAllAttr = regexp.MustCompile(`(?i)(increased|reduced)\s+all\s+attributes`)
)

func englishSingular(s string) string {
	s = reSlots.ReplaceAllString(s, "slot")
	s = reSeconds.ReplaceAllString(s, "second")
	return s
}

func collapseIncreasedAllAttributes(s string) string {
	return reAllAttr.ReplaceAllString(s, "$1 attributes")
}

func lookupStat(text string) (id, tw, tmpl, matched string, flipped bool) {
	if hit := lookupStatVariants(text, lookupVariants(text), false); hit.ID != "" {
		return hit.ID, hit.TW, hit.Template, hit.Matched, false
	}
	var swapped []string
	for _, t := range lookupVariants(text) {
		sw := swapPolarity(t)
		if sw != t {
			swapped = append(swapped, sw)
		}
	}
	if hit := lookupStatVariants(text, swapped, true); hit.ID != "" {
		return hit.ID, hit.TW, hit.Template, hit.Matched, true
	}
	return "", "", "", "", false
}

func lookupStatVariants(source string, variants []string, flipped bool) StatMatch {
	b := get()
	srcEN := !HasCJK(source)
	for _, t := range variants {
		var cands []modCand
		cands = append(cands, b.modIndex[indexKey(t)]...)
		cands = append(cands, b.modIndex[MatchKey(t)]...)
		cands = append(cands, b.modIndex[particleFold(t)]...)
		cands = filterTemplateMatch(cands, t, srcEN)
		if len(cands) == 0 {
			continue
		}
		c := pickCand(cands)
		return StatMatch{ID: c.id, TW: b.byId[c.id], Template: c.template, Matched: t, Flipped: flipped}
	}
	return StatMatch{}
}

func filterTemplateMatch(cands []modCand, source string, preferEN bool) []modCand {
	if len(cands) == 0 {
		return nil
	}
	src := foldLookup(source)
	match := func(langOnly bool) []modCand {
		var hit []modCand
		seen := map[string]bool{}
		for _, c := range cands {
			key := c.id + "\n" + c.template
			if seen[key] {
				continue
			}
			if langOnly {
				if preferEN && HasCJK(c.template) {
					continue
				}
				if !preferEN && !HasCJK(c.template) {
					continue
				}
			}
			if !templateMatches(c.template, src) {
				continue
			}
			seen[key] = true
			hit = append(hit, c)
		}
		return hit
	}
	if hit := match(true); len(hit) > 0 {
		return hit
	}
	return match(false)
}

func templateMatches(tmpl, foldedSrc string) bool {
	if re := templateRegex(tmpl); re != nil && re.MatchString(foldedSrc) {
		return true
	}
	if !HasCJK(tmpl) && !HasCJK(foldedSrc) {
		return false
	}
	t2 := stripParticles(tmpl)
	s2 := stripParticles(foldedSrc)
	if t2 == "" || (t2 == tmpl && s2 == foldedSrc) {
		return false
	}
	if re := templateRegex(t2); re != nil && re.MatchString(s2) {
		return true
	}
	return false
}

func stripParticles(s string) string {
	var b strings.Builder
	for _, r := range s {
		if particleRunes[r] {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func templateRegex(tmpl string) *regexp.Regexp {
	t := foldLookup(tmpl)
	if t == "" {
		return nil
	}
	var b strings.Builder
	b.WriteString("(?i)^")
	for i := 0; i < len(t); {
		if t[i] == '#' {
			// Accept a filled magnitude or another "#" placeholder so
			// English Trade2 templates match Traditional Chinese clipboard lines.
			// Game text often has spaces around the number and % (「增加 30% 地圖…」).
			b.WriteString(`\s*([+-]?(?:\d+(?:\.\d+)?|#))\s*`)
			i++
			continue
		}
		if t[i] == '%' {
			b.WriteString(`\s*%\s*`)
			i++
			continue
		}
		j := i + 1
		for j < len(t) && t[j] != '#' && t[j] != '%' {
			j++
		}
		b.WriteString(regexp.QuoteMeta(t[i:j]))
		i = j
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	return re
}

func numbersForHashes(tmpl, source string) []string {
	re := templateRegex(tmpl)
	if re == nil {
		return nil
	}
	m := re.FindStringSubmatch(foldLookup(source))
	if len(m) < 2 {
		return nil
	}
	out := make([]string, 0, len(m)-1)
	for _, g := range m[1:] {
		out = append(out, formatFilledNumber(g))
	}
	return out
}

func formatFilledNumber(raw string) string {
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return raw
	}
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	} else if strings.HasPrefix(strings.TrimSpace(raw), "+") {
		sign = "+"
	}
	if v == float64(int(v)) {
		return sign + strconv.Itoa(int(v))
	}
	return sign + strconv.FormatFloat(v, 'f', -1, 64)
}

func fillHashes(tw string, nums []string) string {
	out := strings.ReplaceAll(tw, "+#", "#")
	i := 0
	var b strings.Builder
	for _, r := range out {
		if r == '#' && i < len(nums) {
			b.WriteString(nums[i])
			i++
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// ModLineTW renders an English or Chinese listing mod in official Traditional Chinese.
func ModLineTW(line string) string {
	s := strings.TrimSpace(stripMarkup(line))
	if s == "" {
		return ""
	}
	if HasCJK(s) {
		return s
	}
	id, tw, tmpl, matched, _ := lookupStat(s)
	if tw == "" {
		return s
	}
	nums := numbersForHashes(tmpl, matched)
	if len(nums) == 0 {
		nums = numbersForHashes(tmpl, s)
	}
	if len(nums) == 0 && tmpl != "" {
		if en := get().enById[id]; en != "" {
			nums = numbersForHashes(en, matched)
			if len(nums) == 0 {
				nums = numbersForHashes(en, s)
			}
		}
	}
	out := fillHashes(tw, nums)
	low := strings.ToLower(s)
	if strings.Contains(low, "reduced") {
		out = strings.Replace(out, "增加", "減少", 1)
	}
	if strings.Contains(low, "less") {
		out = strings.Replace(out, "更多", "更少", 1)
	}
	return strings.TrimSpace(out)
}

func ModPatternTW(pattern string) string {
	pat := strings.TrimSpace(pattern)
	if pat == "" {
		return ""
	}
	tw := ModLineTW(pat)
	if tw == "" || !HasCJK(tw) {
		return tw
	}
	return strings.TrimSpace(reNum.ReplaceAllString(tw, "#"))
}

// ListingModTW is ModLineTW for stored listing text. Untranslated English is
// dropped so it cannot become a learned reason or user-facing lesson line.
func ListingModTW(line string) string {
	tw := ModLineTW(line)
	if tw == "" || !HasCJK(tw) {
		return ""
	}
	return tw
}

// AffixKeysMatch reports whether two mod lines/patterns are the same affix
// across English Trade2 text and Traditional Chinese clipboard text.
func AffixKeysMatch(a, b string) bool {
	ka, kb := MatchKey(ModLineTW(a)), MatchKey(ModLineTW(b))
	if ka == "" || kb == "" {
		return false
	}
	return ka == kb
}
