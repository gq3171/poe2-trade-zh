package webpob

import (
	"encoding/json"
	"io/fs"
	"strings"
	"sync"
	"unicode"
)

// GemInfo is one skill or support as stored in embedded WebPoB poe2-gems.json.
type GemInfo struct {
	ID            string
	En            string
	Zh            string
	ZhTw          string
	Cat           string
	Tier          int
	Tags          []string
	Stypes        []string
	ReqTypes      []string
	ExcTypes      []string
	AltIDs        []string
	Desc          string
	DescZhTw      string
	StatLines     []string
	SkillIDs      []string
	Kind          string
	Slot          string
	NodeID        int
	Base          string
	ItemLines     []string
	Ascendancy    string
	Cls           []string
	Color         string
	AttrStr       int
	AttrDex       int
	AttrInt       int
	SpiritReserve int
}

type gemFile struct {
	Gems []gemJSON `json:"gems"`
}

type gemCmodJSON struct {
	N string `json:"n"`
}

type gemLevelStatsJSON struct {
	St    []string      `json:"st"`
	Cmods []gemCmodJSON `json:"cmods"`
}

type gemPartJSON struct {
	Cmods []gemCmodJSON                `json:"cmods"`
	Ls    map[string]gemLevelStatsJSON `json:"ls"`
}

type gemJSON struct {
	ID       string                       `json:"id"`
	En       string                       `json:"en"`
	Zh       string                       `json:"zh"`
	ZhTw     string                       `json:"zhTw"`
	Cat      string                       `json:"cat"`
	Tier     int                          `json:"tier"`
	Tags     []string                     `json:"tags"`
	Stypes   []string                     `json:"stypes"`
	ReqTypes []string                     `json:"reqTypes"`
	ExcTypes []string                     `json:"excTypes"`
	AltIDs   []string                     `json:"altIds"`
	Desc     string                       `json:"desc"`
	DescZhTw string                       `json:"descZhTw"`
	St       []string                     `json:"st"`
	Cls      []string                     `json:"cls"`
	Color    string                       `json:"color"`
	Attr     []float64                    `json:"attr"`
	Cmods    []gemCmodJSON                `json:"cmods"`
	Parts    []gemPartJSON                `json:"parts"`
	Ls       map[string]gemLevelStatsJSON `json:"ls"`
	Sr       float64                      `json:"sr"`
}

var (
	gemMu      sync.Mutex
	gemCatalog []*GemInfo
	gemByKey   map[string]*GemInfo
)

// LoadGemCatalogFS reads poe2-gems.json from a WebPoB asset root (app/).
func LoadGemCatalogFS(root fs.FS) error {
	b, err := fs.ReadFile(root, "data/poe2-gems.json")
	if err != nil {
		return err
	}
	return setGemCatalog(b)
}

// LoadGemCatalogFromDisk loads gems from the binary embed.FS (name kept for tests).
func LoadGemCatalogFromDisk() error {
	return LoadGemCatalogFS(embeddedWebPoB())
}

func ensureGemCatalog() {
	gemMu.Lock()
	n := len(gemCatalog)
	gemMu.Unlock()
	if n > 0 {
		return
	}
	_ = LoadGemCatalogFS(embeddedWebPoB())
}

func setGemCatalog(raw []byte) error {
	gemMu.Lock()
	defer gemMu.Unlock()
	if len(gemCatalog) > 0 {
		return nil
	}
	var file gemFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return err
	}
	out := make([]*GemInfo, 0, len(file.Gems))
	idx := make(map[string]*GemInfo, len(file.Gems)*4)
	put := func(key string, g *GemInfo) {
		key = strings.ToLower(strings.TrimSpace(key))
		if key == "" {
			return
		}
		if _, ok := idx[key]; !ok {
			idx[key] = g
		}
	}
	for i := range file.Gems {
		src := file.Gems[i]
		if strings.TrimSpace(src.Desc) == "" && strings.TrimSpace(src.DescZhTw) == "" {
			continue
		}
		kind := KindSkill
		if strings.EqualFold(src.Cat, "support") {
			kind = KindSupport
		}
		g := &GemInfo{
			ID:            src.ID,
			En:            src.En,
			Zh:            src.Zh,
			ZhTw:          src.ZhTw,
			Cat:           src.Cat,
			Tier:          src.Tier,
			Kind:          kind,
			Tags:          append([]string(nil), src.Tags...),
			Stypes:        append([]string(nil), src.Stypes...),
			ReqTypes:      append([]string(nil), src.ReqTypes...),
			ExcTypes:      append([]string(nil), src.ExcTypes...),
			AltIDs:        append([]string(nil), src.AltIDs...),
			Desc:          strings.TrimSpace(src.Desc),
			DescZhTw:      strings.TrimSpace(src.DescZhTw),
			StatLines:     append(append([]string(nil), src.St...), harvestGemStatExtras(src)...),
			Cls:           append([]string(nil), src.Cls...),
			Color:         strings.ToLower(strings.TrimSpace(src.Color)),
			SpiritReserve: int(src.Sr),
		}
		if len(src.Attr) > 0 {
			g.AttrStr = int(src.Attr[0])
		}
		if len(src.Attr) > 1 {
			g.AttrDex = int(src.Attr[1])
		}
		if len(src.Attr) > 2 {
			g.AttrInt = int(src.Attr[2])
		}
		g.SkillIDs = gemSkillIDs(g)
		out = append(out, g)
		put(g.ID, g)
		put(g.En, g)
		put(g.Zh, g)
		put(tradify(g.Zh), g)
		put(g.ZhTw, g)
		if official := officialGemNameTW(g); official != "" && official != g.ZhTw {
			put(official, g)
		}
		for _, alt := range g.AltIDs {
			put(alt, g)
		}
		for _, sid := range g.SkillIDs {
			put(sid, g)
		}
		for _, alias := range gemNameAliases(g) {
			put(alias, g)
		}
	}
	gemCatalog = out
	gemByKey = idx
	return nil
}

func harvestGemStatExtras(src gemJSON) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	addCmod := func(n string) {
		switch strings.ToLower(strings.TrimSpace(n)) {
		case "cannotshock":
			add("Cannot inflict Shock")
		case "cannotignite":
			add("Cannot ignite")
		case "cannotfreeze":
			add("Cannot inflict freeze")
		case "cannotpoison":
			add("Cannot poison")
		}
	}
	for _, c := range src.Cmods {
		addCmod(c.N)
	}
	for _, lv := range src.Ls {
		for _, st := range lv.St {
			add(st)
		}
		for _, c := range lv.Cmods {
			addCmod(c.N)
		}
	}
	for _, p := range src.Parts {
		for _, c := range p.Cmods {
			addCmod(c.N)
		}
		for _, lv := range p.Ls {
			for _, st := range lv.St {
				add(st)
			}
			for _, c := range lv.Cmods {
				addCmod(c.N)
			}
		}
	}
	return out
}

func gemNameAliases(g *GemInfo) []string {
	if g == nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[strings.ToLower(s)] {
			return
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
	}
	for _, alt := range g.AltIDs {
		core := stripGemIDAffixes(alt)
		if core == "" || len(core) < 8 {
			continue
		}
		add(core)
		if spaced := camelToSpaced(core); spaced != core {
			if !isGenericFlaskName(spaced) && !strings.Contains(strings.ToLower(spaced), "flask") {
				add(spaced)
			}
		}
	}
	return out
}

func stripGemIDAffixes(alt string) string {
	s := strings.TrimSpace(alt)
	for _, p := range []string{"Metadata/Items/Gems/", "Metadata/Items/Gem/", "SupportGem", "SkillGem", "Support", "Skill"} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.TrimSuffix(s, "Player")
	s = strings.TrimSuffix(s, "Support")
	return s
}

func camelToSpaced(s string) string {
	var b strings.Builder
	prevLower := false
	for _, r := range s {
		if unicode.IsUpper(r) && prevLower {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
		prevLower = unicode.IsLower(r)
	}
	return b.String()
}

func gemSkillIDs(g *GemInfo) []string {
	var ids []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		ids = append(ids, s)
	}
	add(g.ID)
	for _, alt := range g.AltIDs {
		add(alt)
		if strings.HasSuffix(alt, "Player") || strings.HasSuffix(alt, "Support") {
			add(alt)
		}
	}
	return ids
}

// LookupGem finds a skill by PoB skillId, English name, or Traditional Chinese name.
func LookupGem(idOrName string) *GemInfo {
	ensureGemCatalog()
	key := strings.ToLower(strings.TrimSpace(idOrName))
	if key == "" {
		return nil
	}
	gemMu.Lock()
	defer gemMu.Unlock()
	if gemByKey == nil {
		return nil
	}
	return gemByKey[key]
}

func allGems() []*GemInfo {
	ensureGemCatalog()
	gemMu.Lock()
	defer gemMu.Unlock()
	return gemCatalog
}

func playerSkillID(g *GemInfo) string {
	if g == nil {
		return ""
	}
	for _, alt := range g.AltIDs {
		if strings.HasSuffix(alt, "Player") && !strings.HasPrefix(alt, "Support") {
			return alt
		}
	}
	return g.ID
}

func displayNameTW(g *GemInfo) string {
	if g == nil {
		return ""
	}
	if tw := officialGemNameTW(g); tw != "" {
		return tw
	}
	return g.En
}

// officialGemNameTW is the Traditional Chinese gem name shown to the Agent.
// GGG's zh-TW dump sometimes localizes English idioms (Short Fuse → 易怒)
// instead of the fuse gem name (短暂引信). Prefer the Traditional form of
// the official zh name in that case.
func officialGemNameTW(g *GemInfo) string {
	if g == nil {
		return ""
	}
	tw := strings.TrimSpace(g.ZhTw)
	zh := strings.TrimSpace(g.Zh)
	if zh != "" {
		trad := strings.TrimSpace(tradify(zh))
		if shortFuseIdiomTW(tw) && fuseGemNameTW(trad) {
			return trad
		}
		if tw == "" {
			return trad
		}
	}
	return tw
}

func shortFuseIdiomTW(tw string) bool {
	return strings.Contains(tw, "易怒")
}

func fuseGemNameTW(name string) bool {
	return strings.Contains(name, "引信") || strings.Contains(name, "引線")
}

func suggestActiveSkillCandidates(query string, limit int) []map[string]any {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || limit <= 0 {
		return nil
	}
	var out []map[string]any
	for _, g := range allGems() {
		if g == nil || strings.EqualFold(g.Cat, "support") || g.Kind == KindSupport {
			continue
		}
		blob := strings.ToLower(strings.Join([]string{g.ID, g.En, g.Zh, g.ZhTw, strings.Join(g.AltIDs, " ")}, " "))
		if !strings.Contains(blob, q) {
			continue
		}
		out = append(out, map[string]any{
			"id":   g.ID,
			"en":   g.En,
			"zhTw": displayNameTW(g),
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}

func gemHasType(g *GemInfo, want string) bool {
	if g == nil || want == "" {
		return false
	}
	w := strings.ToLower(strings.TrimSpace(want))
	if w == "not" || w == "and" || w == "or" {
		return false
	}
	for _, t := range g.Stypes {
		if strings.EqualFold(t, want) {
			return true
		}
	}
	for _, t := range g.Tags {
		if strings.EqualFold(t, want) {
			return true
		}
	}
	return false
}
