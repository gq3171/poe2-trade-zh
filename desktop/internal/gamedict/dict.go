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
	modIndex  map[string][]modCand
}

type modCand struct {
	id    string
	group string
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
	add := func(text, id string) {
		if text == "" || id == "" {
			return
		}
		k := MatchKey(text)
		if k == "" {
			return
		}
		group := strings.Split(id, ".")[0]
		for _, c := range b.modIndex[k] {
			if c.id == id {
				return
			}
		}
		b.modIndex[k] = append(b.modIndex[k], modCand{id: id, group: group})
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

// MatchKey is the language-agnostic affix key used for bilingual matching.
func MatchKey(s string) string {
	t := stripMarkup(s)
	t = strings.ReplaceAll(t, "\r", "")
	t = strings.ReplaceAll(t, "\uFF0B", "+")
	t = strings.ReplaceAll(t, "\uFF0D", "-")
	t = strings.ReplaceAll(t, "\u2212", "-")
	t = strings.ReplaceAll(t, "\uFF05", "%")
	t = strings.ReplaceAll(t, "\uFF03", "#")
	t = reLocal.ReplaceAllString(t, "")
	t = strings.ToLower(strings.TrimSpace(t))
	t = reNum.ReplaceAllString(t, "#")
	t = strings.ReplaceAll(t, "+#", "#")
	t = strings.ReplaceAll(t, " ", "")
	t = strings.ReplaceAll(t, ",", "、")
	t = strings.ReplaceAll(t, "，", "、")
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

func lookupStat(text string) (id, tw string) {
	b := get()
	tries := []string{text}
	low := strings.ToLower(text)
	if strings.Contains(low, "reduced") {
		tries = append(tries, strings.ReplaceAll(strings.ReplaceAll(text, "reduced", "increased"), "Reduced", "Increased"))
	}
	if strings.Contains(text, "減少") {
		tries = append(tries, strings.ReplaceAll(text, "減少", "增加"))
	}
	for _, t := range tries {
		cands := b.modIndex[MatchKey(t)]
		if len(cands) == 0 {
			continue
		}
		c := pickCand(cands)
		return c.id, b.byId[c.id]
	}
	return "", ""
}

func extractAbsNumbers(s string) []string {
	ms := reNum.FindAllString(s, -1)
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		v, err := strconv.ParseFloat(m, 64)
		if err != nil {
			continue
		}
		if v < 0 {
			v = -v
		}
		if v == float64(int(v)) {
			out = append(out, strconv.Itoa(int(v)))
		} else {
			out = append(out, strconv.FormatFloat(v, 'f', -1, 64))
		}
	}
	return out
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
	id, tw := lookupStat(s)
	if tw == "" {
		return s
	}
	nums := extractAbsNumbers(s)
	i := 0
	out := strings.ReplaceAll(tw, "+#", "#")
	var b strings.Builder
	for _, r := range out {
		if r == '#' && i < len(nums) {
			b.WriteString(nums[i])
			i++
			continue
		}
		b.WriteRune(r)
	}
	out = b.String()
	low := strings.ToLower(s)
	if strings.Contains(low, "reduced") {
		out = strings.Replace(out, "增加", "減少", 1)
	}
	if strings.Contains(low, "less") {
		out = strings.Replace(out, "更多", "更少", 1)
	}
	_ = id
	return strings.TrimSpace(out)
}

func ModPatternTW(pattern string) string {
	pat := strings.TrimSpace(pattern)
	if pat == "" {
		return ""
	}
	tw := ModLineTW(pat)
	if tw == "" {
		return pat
	}
	return strings.TrimSpace(reNum.ReplaceAllString(tw, "#"))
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
