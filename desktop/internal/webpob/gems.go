package webpob

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

// GemInfo is one skill or support as stored in embedded WebPoB poe2-gems.json.
type GemInfo struct {
	ID         string
	En         string
	Zh         string
	ZhTw       string
	Cat        string
	Tags       []string
	Stypes     []string
	ReqTypes   []string
	ExcTypes   []string
	AltIDs     []string
	Desc       string
	DescZhTw   string
	StatLines  []string
	SkillIDs   []string
	Kind       string
	Slot       string
	NodeID     int
	Base       string
	ItemLines  []string
	Ascendancy string
}

type gemFile struct {
	Gems []gemJSON `json:"gems"`
}

type gemJSON struct {
	ID       string   `json:"id"`
	En       string   `json:"en"`
	Zh       string   `json:"zh"`
	ZhTw     string   `json:"zhTw"`
	Cat      string   `json:"cat"`
	Tags     []string `json:"tags"`
	Stypes   []string `json:"stypes"`
	ReqTypes []string `json:"reqTypes"`
	ExcTypes []string `json:"excTypes"`
	AltIDs   []string `json:"altIds"`
	Desc     string   `json:"desc"`
	DescZhTw string   `json:"descZhTw"`
	St       []string `json:"st"`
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

// LoadGemCatalogFromDisk looks next to the module for the vendored gems file.
func LoadGemCatalogFromDisk() error {
	candidates := []string{
		filepath.Join("web", "webpob", "app", "data", "poe2-gems.json"),
		filepath.Join("..", "..", "web", "webpob", "app", "data", "poe2-gems.json"),
		filepath.Join("..", "..", "..", "web", "webpob", "app", "data", "poe2-gems.json"),
		filepath.Join("app", "data", "poe2-gems.json"),
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, "web", "webpob", "app", "data", "poe2-gems.json"),
			filepath.Join(wd, "..", "..", "web", "webpob", "app", "data", "poe2-gems.json"),
		)
	}
	var last error
	for _, p := range candidates {
		b, err := os.ReadFile(p)
		if err != nil {
			last = err
			continue
		}
		return setGemCatalog(b)
	}
	if last == nil {
		last = os.ErrNotExist
	}
	return last
}

func ensureGemCatalog() {
	gemMu.Lock()
	n := len(gemCatalog)
	gemMu.Unlock()
	if n > 0 {
		return
	}
	_ = LoadGemCatalogFromDisk()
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
			ID:        src.ID,
			En:        src.En,
			Zh:        src.Zh,
			ZhTw:      src.ZhTw,
			Cat:       src.Cat,
			Kind:      kind,
			Tags:      append([]string(nil), src.Tags...),
			Stypes:    append([]string(nil), src.Stypes...),
			ReqTypes:  append([]string(nil), src.ReqTypes...),
			ExcTypes:  append([]string(nil), src.ExcTypes...),
			AltIDs:    append([]string(nil), src.AltIDs...),
			Desc:      strings.TrimSpace(src.Desc),
			DescZhTw:  strings.TrimSpace(src.DescZhTw),
			StatLines: append([]string(nil), src.St...),
		}
		g.SkillIDs = gemSkillIDs(g)
		out = append(out, g)
		put(g.ID, g)
		put(g.En, g)
		put(g.Zh, g)
		put(tradify(g.Zh), g)
		put(g.ZhTw, g)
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
			add(spaced)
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
	if strings.TrimSpace(g.ZhTw) != "" {
		return g.ZhTw
	}
	return g.En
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
