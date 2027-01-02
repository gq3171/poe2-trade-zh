package webpob

import (
	"encoding/json"
	"io/fs"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// GemInfo is one skill or support as stored in embedded WebPoB poe2-gems.json.
type GemInfo struct {
	ID              string
	En              string
	Zh              string
	ZhTw            string
	Cat             string
	Tier            int
	Tags            []string
	Stypes          []string
	ReqLv           []int
	ReqTypes        []string
	ExcTypes        []string
	AltIDs          []string
	Desc            string
	DescZhTw        string
	StatLines       []string
	SkillIDs        []string
	Kind            string
	Slot            string
	NodeID          int
	Base            string
	ItemLines       []string
	Ascendancy      string
	Cls             []string
	Color           string
	AttrStr         int
	AttrDex         int
	AttrInt         int
	SpiritReserve   int
	Cooldown        float64
	CastTime        float64
	AttackSpeedMult float64
	AttackMult      float64
	Parts           []GemPartInfo
	// LevelAttackMult maps gem level -> attack damage multiplier (%) for levels
	// whose multiplier differs from the Lv.20 default (AttackMult).
	LevelAttackMult map[int]float64
}

// GemPartInfo describes one calculation part (skillPart) of a multi-part PoE2 skill.
type GemPartInfo struct {
	Index            int
	Name             string
	AttackMultiplier float64
	Attack           bool
	Projectile       bool
	Area             bool
	StatLines        []string
	// LevelAttackMult maps gem level -> this part's attack damage multiplier (%).
	LevelAttackMult map[int]float64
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
	Am    *float64      `json:"am"`
}

type gemAstypeJSON struct {
	ID string   `json:"id"`
	St []string `json:"st"`
}

type gemPartJSON struct {
	Idx        int                          `json:"idx"`
	Stypes     []string                     `json:"stypes"`
	Astypes    []gemAstypeJSON              `json:"astypes"`
	Name       string                       `json:"name"`
	Am         float64                      `json:"am"`
	Attack     bool                         `json:"attack"`
	Projectile bool                         `json:"projectile"`
	Area       bool                         `json:"area"`
	Cmods      []gemCmodJSON                `json:"cmods"`
	Ls         map[string]gemLevelStatsJSON `json:"ls"`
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
	Astypes  []gemAstypeJSON              `json:"astypes"`
	ReqLv    []int                        `json:"reqLv"`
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
	Cd       float64                      `json:"cd"`
	Ct       float64                      `json:"ct"`
	Asm      float64                      `json:"asm"`
	Am       float64                      `json:"am"`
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
			ID:              src.ID,
			En:              src.En,
			Zh:              src.Zh,
			ZhTw:            src.ZhTw,
			Cat:             src.Cat,
			Tier:            src.Tier,
			Kind:            kind,
			Tags:            append([]string(nil), src.Tags...),
			Stypes:          mergeGemSkillTypes(src),
			ReqLv:           append([]int(nil), src.ReqLv...),
			ReqTypes:        append([]string(nil), src.ReqTypes...),
			ExcTypes:        append([]string(nil), src.ExcTypes...),
			AltIDs:          append([]string(nil), src.AltIDs...),
			Desc:            strings.TrimSpace(src.Desc),
			DescZhTw:        strings.TrimSpace(src.DescZhTw),
			StatLines:       append(append([]string(nil), src.St...), harvestGemStatExtras(src)...),
			Cls:             append([]string(nil), src.Cls...),
			Color:           strings.ToLower(strings.TrimSpace(src.Color)),
			SpiritReserve:   int(src.Sr),
			Cooldown:        src.Cd,
			CastTime:        src.Ct,
			AttackSpeedMult: src.Asm,
			AttackMult:      src.Am,
			Parts:           harvestGemParts(src.Parts),
			LevelAttackMult: harvestLevelAttackMult(src.Ls),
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

// harvestLevelAttackMult keeps the per-level attack damage multipliers stored in
// poe2-gems.json level stats (ls[level].am). Level 20 is the default and is
// usually omitted there.
func harvestLevelAttackMult(ls map[string]gemLevelStatsJSON) map[int]float64 {
	if len(ls) == 0 {
		return nil
	}
	var out map[int]float64
	for k, lv := range ls {
		if lv.Am == nil || *lv.Am <= 0 {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(k))
		if err != nil || n <= 0 {
			continue
		}
		if out == nil {
			out = map[int]float64{}
		}
		out[n] = *lv.Am
	}
	return out
}

func harvestGemParts(src []gemPartJSON) []GemPartInfo {
	if len(src) <= 1 {
		return nil
	}
	out := make([]GemPartInfo, 0, len(src))
	for i, p := range src {
		idx := p.Idx
		if idx <= 0 {
			idx = i + 1
		}
		name := strings.TrimSpace(p.Name)
		if name == "" {
			name = "Part " + string(rune('0'+idx))
		}
		var stats []string
		seen := map[string]bool{}
		// Prefer Lv.20 stat lines if available, else Lv.1, else first non-empty level.
		var chosen *gemLevelStatsJSON
		if lv, ok := p.Ls["20"]; ok && len(lv.St) > 0 {
			chosen = &lv
		} else if lv, ok := p.Ls["1"]; ok && len(lv.St) > 0 {
			chosen = &lv
		} else {
			for _, lv := range p.Ls {
				if len(lv.St) > 0 {
					copyLv := lv
					chosen = &copyLv
					break
				}
			}
		}
		if chosen != nil {
			for _, st := range chosen.St {
				st = strings.TrimSpace(st)
				if st == "" || seen[st] {
					continue
				}
				seen[st] = true
				stats = append(stats, st)
				if len(stats) >= 4 {
					break
				}
			}
		}
		out = append(out, GemPartInfo{
			Index:            idx,
			Name:             name,
			AttackMultiplier: p.Am,
			Attack:           p.Attack,
			Projectile:       p.Projectile,
			Area:             p.Area,
			StatLines:        stats,
			LevelAttackMult:  harvestLevelAttackMult(p.Ls),
		})
	}
	return out
}

func gemPartsPayload(info *GemInfo) []map[string]any {
	if info == nil || len(info.Parts) <= 1 {
		return nil
	}
	rows := make([]map[string]any, 0, len(info.Parts))
	for _, p := range info.Parts {
		row := map[string]any{
			"skillPart": p.Index,
			"name":      p.Name,
		}
		if p.AttackMultiplier > 0 {
			row["attackMultiplierPct"] = p.AttackMultiplier
		}
		var tags []string
		if p.Attack {
			tags = append(tags, "attack")
		}
		if p.Projectile {
			tags = append(tags, "projectile")
		}
		if p.Area {
			tags = append(tags, "area")
		}
		if len(tags) > 0 {
			row["tags"] = tags
		}
		if len(p.StatLines) > 0 {
			row["statLines"] = append([]string(nil), p.StatLines...)
		}
		rows = append(rows, row)
	}
	return rows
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

// mergeGemSkillTypes keeps the gem's own stypes and adds granted-effect types
// from astypes (and any part stypes/astypes). PoE2 stores types such as
// SkillConsumesFreeze only on astypes for some skills, and support exclusion
// checks read GemInfo.Stypes.
func mergeGemSkillTypes(src gemJSON) []string {
	seen := map[string]bool{}
	var out []string
	add := func(vals []string) {
		for _, v := range vals {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			key := strings.ToLower(v)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, v)
		}
	}
	add(src.Stypes)
	for _, a := range src.Astypes {
		add(a.St)
	}
	for _, p := range src.Parts {
		add(p.Stypes)
		for _, a := range p.Astypes {
			add(a.St)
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
