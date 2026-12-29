package webpob

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	KindSkill      = "skill"
	KindSupport    = "support"
	KindUnique     = "unique"
	KindAffix      = "affix"
	KindPassive    = "passive"
	KindAscendancy = "ascendancy"
	KindRune       = "rune"
)

type uniqueFile struct {
	Uniques []uniqueJSON `json:"uniques"`
}

type uniqueJSON struct {
	En   string   `json:"en"`
	Zh   string   `json:"zh"`
	B    string   `json:"b"`
	BzTw string   `json:"bzTw"`
	S    string   `json:"s"`
	I    []string `json:"i"`
	E    []string `json:"e"`
}

type treeFile struct {
	Nodes []treeNodeJSON `json:"nodes"`
}

type treeNodeJSON struct {
	ID  int      `json:"id"`
	En  string   `json:"en"`
	Zh  string   `json:"zh"`
	K   string   `json:"k"`
	St  []string `json:"st"`
	Sz  []string `json:"sz"`
	Stz []string `json:"stz"`
	Asc string   `json:"asc"`
}

type i18nFile struct {
	Nodes     map[string]string   `json:"nodes"`
	NodeStats map[string][]string `json:"nodeStats"`
	Uniques   map[string]string   `json:"uniques"`
}

type runeFile struct {
	Runes map[string]map[string]runeSpec `json:"runes"`
}

type runeSpec struct {
	Lines  []string `json:"lines"`
	Bonded []string `json:"bonded"`
}

type modsFile struct {
	Mods []modJSON `json:"mods"`
}

type modJSON struct {
	ID  string   `json:"id"`
	A   string   `json:"a"`
	S   []string `json:"s"`
	Stw []string `json:"stw"`
}

var (
	uniqueCatalog  []*GemInfo
	passiveCatalog []*GemInfo
	ascendCatalog  []*GemInfo
	runeCatalog    []*GemInfo
	contentByKey   map[string]*GemInfo
	contentLoaded  bool
)

// LoadDescribedCatalogFS reads gems plus uniques, tree, runes, affixes, and zh-TW names.
func LoadDescribedCatalogFS(root fs.FS) error {
	if err := LoadGemCatalogFS(root); err != nil {
		return err
	}
	return loadContentFS(func(name string) ([]byte, error) {
		return fs.ReadFile(root, "data/"+name)
	})
}

// LoadDescribedCatalogFromDisk loads all described-content files next to poe2-gems.json.
func LoadDescribedCatalogFromDisk() error {
	if err := LoadGemCatalogFromDisk(); err != nil {
		return err
	}
	dir := findDataDir()
	if dir == "" {
		return os.ErrNotExist
	}
	return loadContentFS(func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(dir, name))
	})
}

func ensureContentCatalog() {
	ensureGemCatalog()
	gemMu.Lock()
	loaded := contentLoaded
	gemMu.Unlock()
	if loaded {
		return
	}
	_ = LoadDescribedCatalogFromDisk()
}

func findDataDir() string {
	for _, p := range dataFileCandidates("poe2-gems.json") {
		if _, err := os.Stat(p); err == nil {
			return filepath.Dir(p)
		}
	}
	return ""
}

func dataFileCandidates(name string) []string {
	candidates := []string{
		filepath.Join("web", "webpob", "app", "data", name),
		filepath.Join("..", "..", "web", "webpob", "app", "data", name),
		filepath.Join("..", "..", "..", "web", "webpob", "app", "data", name),
		filepath.Join("app", "data", name),
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, "web", "webpob", "app", "data", name),
			filepath.Join(wd, "..", "..", "web", "webpob", "app", "data", name),
		)
	}
	return candidates
}

func loadContentFS(read func(string) ([]byte, error)) error {
	gemMu.Lock()
	defer gemMu.Unlock()
	if contentLoaded {
		return nil
	}
	idx := contentByKey
	if idx == nil {
		idx = map[string]*GemInfo{}
	}
	put := func(key string, g *GemInfo) {
		key = strings.ToLower(strings.TrimSpace(key))
		if key == "" {
			return
		}
		if _, ok := idx[key]; !ok {
			idx[key] = g
		}
	}

	var i18n i18nFile
	if raw, err := read("poe2-i18n-zh-TW.json"); err == nil {
		_ = json.Unmarshal(raw, &i18n)
	}

	if raw, err := read("poe2-uniques.json"); err == nil {
		var file uniqueFile
		if err := json.Unmarshal(raw, &file); err == nil {
			for i := range file.Uniques {
				src := file.Uniques[i]
				if strings.TrimSpace(src.En) == "" {
					continue
				}
				desc := joinLines(src.I, src.E)
				if strings.TrimSpace(desc) == "" {
					continue
				}
				zhTw := src.En
				if i18n.Uniques != nil {
					if tw := strings.TrimSpace(i18n.Uniques[src.En]); tw != "" {
						zhTw = tw
					}
				}
				g := &GemInfo{
					ID:        src.En,
					En:        src.En,
					ZhTw:      zhTw,
					Kind:      KindUnique,
					Slot:      src.S,
					Base:      src.B,
					Desc:      desc,
					DescZhTw:  desc,
					StatLines: append(append([]string(nil), src.I...), src.E...),
					ItemLines: uniqueItemLines(src),
				}
				uniqueCatalog = append(uniqueCatalog, g)
				put(g.En, g)
				put(g.ZhTw, g)
			}
		}
	}

	if raw, err := read("poe2-tree-1_0.json"); err == nil {
		var file treeFile
		if err := json.Unmarshal(raw, &file); err == nil {
			for i := range file.Nodes {
				src := file.Nodes[i]
				if src.K != "n" && src.K != "K" && src.K != "s" {
					continue
				}
				if len(src.St) == 0 {
					continue
				}
				idKey := strconv.Itoa(src.ID)
				zhTw := src.En
				if i18n.Nodes != nil {
					if tw := strings.TrimSpace(i18n.Nodes[idKey]); tw != "" {
						zhTw = tw
					}
				}
				descTW := strings.Join(src.Sz, "\n")
				if i18n.NodeStats != nil {
					if tw := i18n.NodeStats[idKey]; len(tw) > 0 {
						descTW = strings.Join(tw, "\n")
					}
				}
				if len(src.Stz) > 0 {
					descTW = strings.Join(src.Stz, "\n")
				}
				kind := KindPassive
				if strings.TrimSpace(src.Asc) != "" {
					kind = KindAscendancy
				}
				cat := "small"
				switch src.K {
				case "n":
					cat = "notable"
				case "K":
					cat = "keystone"
				}
				g := &GemInfo{
					ID:         idKey,
					En:         src.En,
					ZhTw:       zhTw,
					Cat:        cat,
					Kind:       kind,
					NodeID:     src.ID,
					Ascendancy: src.Asc,
					Desc:       strings.Join(src.St, "\n"),
					DescZhTw:   descTW,
					StatLines:  append([]string(nil), src.St...),
				}
				if kind == KindAscendancy {
					ascendCatalog = append(ascendCatalog, g)
				} else {
					passiveCatalog = append(passiveCatalog, g)
				}
				put(idKey, g)
				put(src.En, g)
				put(zhTw, g)
			}
		}
	}

	if raw, err := read("poe2-runes.json"); err == nil {
		var file runeFile
		if err := json.Unmarshal(raw, &file); err == nil {
			for name, slots := range file.Runes {
				for slot, spec := range slots {
					desc := joinLines(spec.Lines, spec.Bonded)
					if strings.TrimSpace(desc) == "" {
						continue
					}
					id := name + "@" + slot
					g := &GemInfo{
						ID:        id,
						En:        name,
						ZhTw:      name,
						Kind:      KindRune,
						Slot:      slot,
						Desc:      desc,
						DescZhTw:  desc,
						StatLines: append([]string(nil), spec.Lines...),
					}
					runeCatalog = append(runeCatalog, g)
					put(id, g)
					put(name, g)
				}
			}
		}
	}

	if raw, err := read("poe2-item-mods.json"); err == nil {
		var file modsFile
		if err := json.Unmarshal(raw, &file); err == nil {
			for i := range file.Mods {
				src := file.Mods[i]
				desc := strings.Join(src.S, "\n")
				if strings.TrimSpace(desc) == "" {
					continue
				}
				zhTw := strings.TrimSpace(src.A)
				if tw := strings.Join(src.Stw, "\n"); strings.TrimSpace(tw) != "" {
					zhTw = firstSentence(tw)
					if zhTw == "" {
						zhTw = tw
					}
				}
				if zhTw == "" {
					zhTw = src.ID
				}
				g := &GemInfo{
					ID:        src.ID,
					En:        src.A,
					ZhTw:      zhTw,
					Kind:      KindAffix,
					Desc:      desc,
					DescZhTw:  strings.Join(src.Stw, "\n"),
					StatLines: append([]string(nil), src.S...),
				}
				put(src.ID, g)
			}
		}
	}

	contentByKey = idx
	contentLoaded = true
	return nil
}

func joinLines(parts ...[]string) string {
	var b strings.Builder
	for _, p := range parts {
		for _, line := range p {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(line)
		}
	}
	return b.String()
}

func uniqueItemLines(src uniqueJSON) []string {
	name := strings.TrimSpace(src.En)
	base := strings.TrimSpace(src.B)
	class := uniqueItemClass(src.S)
	lines := []string{"Rarity: UNIQUE", name, base, "--------"}
	if class != "" {
		lines = append(lines, class, "--------")
	}
	if len(src.I) > 0 {
		lines = append(lines, src.I...)
		lines = append(lines, "--------")
	}
	lines = append(lines, src.E...)
	return lines
}

func uniqueItemClass(slot string) string {
	switch slot {
	case "Amulet":
		return "Amulet"
	case "Ring 1", "Ring 2":
		return "Ring"
	case "Belt":
		return "Belt"
	case "Body Armour":
		return "Body Armour"
	case "Helmet":
		return "Helmet"
	case "Gloves":
		return "Gloves"
	case "Boots":
		return "Boots"
	case "Weapon 1", "Weapon 2":
		return ""
	default:
		return slot
	}
}

// LookupDescribed finds a skill, unique, passive, ascendancy, rune, or affix by id or name.
func LookupDescribed(idOrName string) *GemInfo {
	if g := LookupGem(idOrName); g != nil {
		return g
	}
	ensureContentCatalog()
	key := strings.ToLower(strings.TrimSpace(idOrName))
	if key == "" {
		return nil
	}
	gemMu.Lock()
	defer gemMu.Unlock()
	if contentByKey == nil {
		return nil
	}
	return contentByKey[key]
}

func allUniques() []*GemInfo {
	ensureContentCatalog()
	gemMu.Lock()
	defer gemMu.Unlock()
	return uniqueCatalog
}

func allPassives() []*GemInfo {
	ensureContentCatalog()
	gemMu.Lock()
	defer gemMu.Unlock()
	return passiveCatalog
}

func allAscendancies() []*GemInfo {
	ensureContentCatalog()
	gemMu.Lock()
	defer gemMu.Unlock()
	return ascendCatalog
}

func allRunes() []*GemInfo {
	ensureContentCatalog()
	gemMu.Lock()
	defer gemMu.Unlock()
	return runeCatalog
}
