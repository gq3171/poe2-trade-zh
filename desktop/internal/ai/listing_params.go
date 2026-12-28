package ai

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"poe2-price-checker/internal/gamedict"
)

// ListingParams holds the valuation fields the desktop app already uses when
// pricing an item. Learning compares these on similar market listings rather
// than price alone.
type ListingParams struct {
	BaseType     string `json:"baseType,omitempty"`
	ItemClass    string `json:"itemClass,omitempty"`
	Rarity       string `json:"rarity,omitempty"`
	QualityType  string `json:"qualityType,omitempty"`
	GrantedSkill string `json:"grantedSkill,omitempty"`

	Ilvl             int `json:"ilvl,omitempty"`
	ReqLevel         int `json:"reqLevel,omitempty"`
	Quality          int `json:"quality,omitempty"`
	Sockets          int `json:"sockets,omitempty"`
	ExtraVaalSockets int `json:"extraVaalSockets,omitempty"`
	RuneCount        int `json:"runeCount,omitempty"`
	SocketedCount    int `json:"socketedCount,omitempty"`
	GemLevel         int `json:"gemLevel,omitempty"`
	GemSockets       int `json:"gemSockets,omitempty"`
	SkillLevel       int `json:"skillLevel,omitempty"`
	OpenAffixes      int `json:"openAffixes,omitempty"`
	OpenPrefixes     int `json:"openPrefixes,omitempty"`
	OpenSuffixes     int `json:"openSuffixes,omitempty"`
	PrefixCount      int `json:"prefixCount,omitempty"`
	SuffixCount      int `json:"suffixCount,omitempty"`
	ImplicitCount    int `json:"implicitCount,omitempty"`
	ExplicitCount    int `json:"explicitCount,omitempty"`
	WaystoneTier     int `json:"waystoneTier,omitempty"`
	MapPackSize      int `json:"mapPackSize,omitempty"`
	MapIIR           int `json:"mapIir,omitempty"`
	MapRareMonsters  int `json:"mapRareMonsters,omitempty"`
	MapRevives       int `json:"mapRevives,omitempty"`
	MapBonus         int `json:"mapBonus,omitempty"`
	WaystoneDelirium int `json:"waystoneDelirium,omitempty"`
	BrickMods        int `json:"brickMods,omitempty"`
	TabletUses       int `json:"tabletUses,omitempty"`
	CharmSlots       int `json:"charmSlots,omitempty"`
	UniqueRollPct    int `json:"uniqueRollPct,omitempty"`
	MoveSpeed        int `json:"moveSpeed,omitempty"`
	ItemRarity       int `json:"itemRarity,omitempty"`

	Corrupted      bool `json:"corrupted,omitempty"`
	TwiceCorrupted bool `json:"twiceCorrupted,omitempty"`
	Sanctified     bool `json:"sanctified,omitempty"`
	Fractured      bool `json:"fractured,omitempty"`
	Desecrated     bool `json:"desecrated,omitempty"`
	Mirrored       bool `json:"mirrored,omitempty"`
	Mutated        bool `json:"mutated,omitempty"`
	Unidentified   bool `json:"unidentified,omitempty"`
	Anointed       bool `json:"anointed,omitempty"`

	DPS         float64 `json:"dps,omitempty"`
	PDPS        float64 `json:"pdps,omitempty"`
	EDPS        float64 `json:"edps,omitempty"`
	ChaosDPS    float64 `json:"chaosDps,omitempty"`
	APS         float64 `json:"aps,omitempty"`
	Crit        float64 `json:"crit,omitempty"`
	Block       float64 `json:"block,omitempty"`
	Armour      float64 `json:"armour,omitempty"`
	Evasion     float64 `json:"evasion,omitempty"`
	ES          float64 `json:"es,omitempty"`
	Spirit      float64 `json:"spirit,omitempty"`
	PdpsBare    float64 `json:"pdpsBare,omitempty"`
	EdpsBare    float64 `json:"edpsBare,omitempty"`
	DpsBare     float64 `json:"dpsBare,omitempty"`
	ArmourBare  float64 `json:"armourBare,omitempty"`
	EvasionBare float64 `json:"evasionBare,omitempty"`
	ESBare      float64 `json:"esBare,omitempty"`
	Life        float64 `json:"life,omitempty"`
	EleRes      float64 `json:"eleRes,omitempty"`
	ChaosRes    float64 `json:"chaosRes,omitempty"`
	Attributes  float64 `json:"attributes,omitempty"`

	// ParsedMods is set after Life/EleRes/etc. have been read from listing
	// mods once. Reuse must not add those values again.
	ParsedMods bool `json:"parsedMods,omitempty"`
}

// ParamDiff is one reusable market regularity: a valuation parameter that
// differs between expensive and cheap similar listings.
type ParamDiff struct {
	Key     string  `json:"key"`
	LabelTW string  `json:"labelTw"`
	Kind    string  `json:"kind"` // "avg" | "rate"
	HighAvg float64 `json:"highAvg,omitempty"`
	LowAvg  float64 `json:"lowAvg,omitempty"`
	HighN   int     `json:"highN,omitempty"`
	LowN    int     `json:"lowN,omitempty"`
}

const (
	paramKindAvg  = "avg"
	paramKindRate = "rate"
)

type paramSpec struct {
	key     string
	label   string
	kind    string
	get     func(ListingParams) float64
	minHigh float64 // ignore avg diffs below this high-side magnitude
}

var valuationParamSpecs = []paramSpec{
	{key: "ilvl", label: "物品等級", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.Ilvl) }, minHigh: 70},
	{key: "req_level", label: "需求等級", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.ReqLevel) }, minHigh: 1},
	{key: "quality", label: "品質", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.Quality) }, minHigh: 1},
	{key: "sockets", label: "插槽", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.Sockets) }, minHigh: 1},
	{key: "extra_vaal_sockets", label: "額外瓦爾插槽", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.ExtraVaalSockets) }, minHigh: 1},
	{key: "rune_count", label: "已鑲嵌符文／靈魂核心", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.RuneCount) }, minHigh: 1},
	{key: "gem_level", label: "寶石等級", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.GemLevel) }, minHigh: 1},
	{key: "gem_sockets", label: "寶石插槽", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.GemSockets) }, minHigh: 1},
	{key: "skill_level", label: "技能等級", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.SkillLevel) }, minHigh: 1},
	{key: "open_affixes", label: "空詞綴", kind: paramKindAvg, get: func(p ListingParams) float64 {
		if p.OpenAffixes > 0 {
			return float64(p.OpenAffixes)
		}
		return float64(p.OpenPrefixes + p.OpenSuffixes)
	}},
	{key: "open_prefixes", label: "空前綴", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.OpenPrefixes) }},
	{key: "open_suffixes", label: "空後綴", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.OpenSuffixes) }},
	{key: "prefix_count", label: "前綴數", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.PrefixCount) }, minHigh: 1},
	{key: "suffix_count", label: "後綴數", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.SuffixCount) }, minHigh: 1},
	{key: "implicit_count", label: "隱性詞綴數", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.ImplicitCount) }, minHigh: 1},
	{key: "explicit_count", label: "顯性詞綴數", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.ExplicitCount) }, minHigh: 1},
	{key: "waystone_tier", label: "換界石階級", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.WaystoneTier) }, minHigh: 1},
	{key: "map_pack_size", label: "怪物群大小", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.MapPackSize) }, minHigh: 1},
	{key: "map_iir", label: "換界石物品稀有度", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.MapIIR) }, minHigh: 1},
	{key: "map_rare_monsters", label: "稀有怪物", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.MapRareMonsters) }, minHigh: 1},
	{key: "map_revives", label: "復活次數", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.MapRevives) }},
	{key: "map_bonus", label: "換界石掉落", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.MapBonus) }, minHigh: 1},
	{key: "waystone_delirium", label: "譫妄塗層", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.WaystoneDelirium) }, minHigh: 1},
	{key: "brick_mods", label: "換界石毒詞", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.BrickMods) }},
	{key: "tablet_uses", label: "碑牌剩餘次數", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.TabletUses) }, minHigh: 1},
	{key: "charm_slots", label: "護符欄", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.CharmSlots) }, minHigh: 1},
	{key: "unique_roll", label: "傳奇Roll完美度", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.UniqueRollPct) }, minHigh: 1},
	{key: "move_speed", label: "移動速度", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.MoveSpeed) }, minHigh: 1},
	{key: "item_rarity", label: "物品稀有度", kind: paramKindAvg, get: func(p ListingParams) float64 { return float64(p.ItemRarity) }, minHigh: 1},
	{key: "dps", label: "總DPS", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.DPS }, minHigh: 1},
	{key: "pdps", label: "物理DPS", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.PDPS }, minHigh: 1},
	{key: "edps", label: "元素DPS", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.EDPS }, minHigh: 1},
	{key: "chaos_dps", label: "混沌DPS", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.ChaosDPS }, minHigh: 1},
	{key: "dps_bare", label: "裸裝總DPS", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.DpsBare }, minHigh: 1},
	{key: "pdps_bare", label: "裸裝物理DPS", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.PdpsBare }, minHigh: 1},
	{key: "edps_bare", label: "裸裝元素DPS", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.EdpsBare }, minHigh: 1},
	{key: "aps", label: "每秒攻擊", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.APS }, minHigh: 0.1},
	{key: "crit", label: "暴擊", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.Crit }, minHigh: 0.1},
	{key: "block", label: "格擋", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.Block }, minHigh: 1},
	{key: "armour", label: "護甲", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.Armour }, minHigh: 1},
	{key: "evasion", label: "閃避", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.Evasion }, minHigh: 1},
	{key: "es", label: "能量護盾", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.ES }, minHigh: 1},
	{key: "armour_bare", label: "裸裝護甲", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.ArmourBare }, minHigh: 1},
	{key: "evasion_bare", label: "裸裝閃避", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.EvasionBare }, minHigh: 1},
	{key: "es_bare", label: "裸裝能量護盾", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.ESBare }, minHigh: 1},
	{key: "spirit", label: "精魂", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.Spirit }, minHigh: 1},
	{key: "life", label: "最大生命", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.Life }, minHigh: 1},
	{key: "ele_res", label: "總元素抗性", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.EleRes }, minHigh: 1},
	{key: "chaos_res", label: "混沌抗性", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.ChaosRes }, minHigh: 1},
	{key: "attributes", label: "總能力值", kind: paramKindAvg, get: func(p ListingParams) float64 { return p.Attributes }, minHigh: 1},
	{key: "corrupted", label: "已汙染", kind: paramKindRate, get: func(p ListingParams) float64 {
		if p.Corrupted {
			return 1
		}
		return 0
	}},
	{key: "twice_corrupted", label: "雙重已汙染", kind: paramKindRate, get: func(p ListingParams) float64 {
		if p.TwiceCorrupted {
			return 1
		}
		return 0
	}},
	{key: "sanctified", label: "聖化", kind: paramKindRate, get: func(p ListingParams) float64 {
		if p.Sanctified {
			return 1
		}
		return 0
	}},
	{key: "fractured", label: "破裂", kind: paramKindRate, get: func(p ListingParams) float64 {
		if p.Fractured {
			return 1
		}
		return 0
	}},
	{key: "desecrated", label: "褻瀆", kind: paramKindRate, get: func(p ListingParams) float64 {
		if p.Desecrated {
			return 1
		}
		return 0
	}},
	{key: "granted_skill", label: "賦予技能", kind: paramKindRate, get: func(p ListingParams) float64 {
		if strings.TrimSpace(p.GrantedSkill) != "" {
			return 1
		}
		return 0
	}},
	{key: "catalyst", label: "催化劑品質", kind: paramKindRate, get: func(p ListingParams) float64 {
		if strings.TrimSpace(p.QualityType) != "" {
			return 1
		}
		return 0
	}},
	{key: "mirrored", label: "已複製", kind: paramKindRate, get: func(p ListingParams) float64 {
		if p.Mirrored {
			return 1
		}
		return 0
	}},
	{key: "mutated", label: "突變", kind: paramKindRate, get: func(p ListingParams) float64 {
		if p.Mutated {
			return 1
		}
		return 0
	}},
	{key: "unidentified", label: "未鑑定", kind: paramKindRate, get: func(p ListingParams) float64 {
		if p.Unidentified {
			return 1
		}
		return 0
	}},
	{key: "anointed", label: "塗油", kind: paramKindRate, get: func(p ListingParams) float64 {
		if p.Anointed {
			return 1
		}
		return 0
	}},
}

// IsGroupingParam reports identity fields used to form a comparable pool
// (exact base, exact item level, class, rarity). They are not the attributes
// a learned reason may cite; requirement level is not grouping.
func IsGroupingParam(key string) bool {
	switch strings.TrimSpace(key) {
	case "ilvl", "base_type", "item_class", "rarity":
		return true
	default:
		return false
	}
}

// ValuationParamKeys is the set of ItemPayload / listing fields learning
// actually diffs. Base type, item class, rarity and item level group similar
// items (pool key) instead of appearing here as a numeric regularity.
func ValuationParamKeys() []string {
	out := make([]string, 0, len(valuationParamSpecs)+3)
	out = append(out, "base_type", "item_class", "rarity")
	for _, spec := range valuationParamSpecs {
		out = append(out, spec.key)
	}
	return out
}

// HasLearnableParams reports whether a listing has any valuation field besides price.
func HasLearnableParams(l ListingPayload) bool {
	if l.IsBait || l.Amount <= 0 {
		return false
	}
	if len(modLines(l)) > 0 {
		return true
	}
	p := EffectiveListingParams(l)
	return p.Ilvl > 0 || p.DPS > 0 || p.PDPS > 0 || p.EDPS > 0 ||
		p.Armour+p.Evasion+p.ES > 0 || p.Sockets > 0 || p.Life > 0 ||
		p.Quality > 0 || p.WaystoneTier > 0 || p.CharmSlots > 0 ||
		p.TabletUses > 0 || p.GemLevel > 0 || p.Spirit > 0 ||
		p.PrefixCount+p.SuffixCount > 0 || p.ExplicitCount > 0 ||
		p.Corrupted || p.Fractured || p.Sanctified || p.Desecrated
}

// EffectiveListingParams merges explicit listing params with values derived
// from mod text using the same families the clipboard parser already understands.
func EffectiveListingParams(l ListingPayload) ListingParams {
	p := ListingParams{}
	if l.Params != nil {
		p = *l.Params
	}
	if !p.ParsedMods {
		if len(l.Mods) > 0 || len(l.RuneMods) > 0 {
			resetModDerivedAggregates(&p)
			enrichParamsFromMods(&p, l.Mods, l.RuneMods)
		}
		p.ParsedMods = true
	}
	if p.OpenAffixes == 0 {
		p.OpenAffixes = p.OpenPrefixes + p.OpenSuffixes
	}
	if p.ExtraVaalSockets == 0 && p.Sockets >= 2 {
		p.ExtraVaalSockets = p.Sockets
	}
	return p
}

func resetModDerivedAggregates(p *ListingParams) {
	p.Life = 0
	p.EleRes = 0
	p.ChaosRes = 0
	p.Attributes = 0
	p.Spirit = 0
	p.ItemRarity = 0
	p.SkillLevel = 0
	p.MoveSpeed = 0
	p.BrickMods = 0
	p.GrantedSkill = ""
}

func enrichParamsFromMods(p *ListingParams, mods, runeMods []string) {
	if p.RuneCount == 0 {
		p.RuneCount = len(runeMods)
	}
	runeSet := map[string]bool{}
	for _, r := range runeMods {
		tw := gamedict.ModLineTW(strings.TrimSpace(r))
		runeSet[strings.TrimSpace(r)] = true
		if tw != "" {
			runeSet[tw] = true
		}
	}
	for _, raw := range mods {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		tw := gamedict.ModLineTW(s)
		if runeSet[s] || runeSet[tw] || strings.Contains(s, "[符文]") || strings.Contains(s, "[符]") || strings.Contains(strings.ToLower(s), "(rune)") {
			if p.RuneCount == 0 {
				p.RuneCount++
			}
			continue
		}
		line := s
		if tw != "" {
			line = tw
		}
		pat, val, ok := normalizeModPattern(line)
		if !ok {
			pat, val, ok = normalizeModPattern(s)
			line = s
		}
		if !ok {
			continue
		}
		applyModPatternToParams(p, pat, val, line)
	}
}

func applyModPatternToParams(p *ListingParams, pat string, val float64, raw string) {
	lowPat := strings.ToLower(pat)
	lowRaw := strings.ToLower(raw)
	hasPct := strings.Contains(pat, "%") || strings.Contains(lowPat, "%")
	switch {
	case strings.Contains(pat, "移動速度") || strings.Contains(lowPat, "movement speed"):
		if int(val) > p.MoveSpeed {
			p.MoveSpeed = int(val)
		}
	case (strings.Contains(pat, "最大生命") || strings.Contains(lowPat, "maximum life")) && !strings.Contains(pat, "%") && !strings.Contains(lowPat, "%"):
		p.Life += val
	case strings.Contains(pat, "全部元素抗性") || (strings.Contains(pat, "元素抗性") && strings.Contains(pat, "全部")) || strings.Contains(lowPat, "all elemental resistances"):
		p.EleRes += val * 3
	case (strings.Contains(pat, "火焰抗性") || strings.Contains(lowPat, "fire resistance")) && !strings.Contains(pat, "最大") && !strings.Contains(lowPat, "maximum"):
		p.EleRes += val
	case (strings.Contains(pat, "冰冷抗性") || strings.Contains(lowPat, "cold resistance")) && !strings.Contains(pat, "最大") && !strings.Contains(lowPat, "maximum"):
		p.EleRes += val
	case (strings.Contains(pat, "閃電抗性") || strings.Contains(lowPat, "lightning resistance")) && !strings.Contains(pat, "最大") && !strings.Contains(lowPat, "maximum"):
		p.EleRes += val
	case (strings.Contains(pat, "混沌抗性") || strings.Contains(lowPat, "chaos resistance")) && !strings.Contains(pat, "最大") && !strings.Contains(lowPat, "maximum"):
		p.ChaosRes += val
	case strings.Contains(pat, "精魂") || (strings.Contains(lowPat, "spirit") && !strings.Contains(lowPat, "inspiration")):
		p.Spirit += val
	case strings.Contains(pat, "物品稀有度") || strings.Contains(lowPat, "item rarity") || strings.Contains(lowPat, "rarity of items"):
		p.ItemRarity += int(val)
	case !hasPct && (strings.Contains(pat, "全部能力") || strings.Contains(pat, "全能力") || strings.Contains(lowPat, "all attributes")):
		p.Attributes += val * 3
	case !hasPct && (strings.Contains(pat, "力量") || strings.Contains(lowPat, "strength")) && !strings.Contains(pat, "需求") && !strings.Contains(lowPat, "requirement") && !strings.Contains(pat, "每") && !strings.Contains(lowPat, "per "):
		p.Attributes += val
	case !hasPct && (strings.Contains(pat, "敏捷") || strings.Contains(lowPat, "dexterity")) && !strings.Contains(pat, "需求") && !strings.Contains(lowPat, "requirement") && !strings.Contains(pat, "每") && !strings.Contains(lowPat, "per "):
		p.Attributes += val
	case !hasPct && (strings.Contains(pat, "智慧") || strings.Contains(lowPat, "intelligence")) && !strings.Contains(pat, "需求") && !strings.Contains(lowPat, "requirement") && !strings.Contains(pat, "每") && !strings.Contains(lowPat, "per "):
		p.Attributes += val
	case strings.Contains(pat, "技能等級") || strings.Contains(pat, "技能的等級") || strings.Contains(lowRaw, "level of all") || strings.Contains(lowPat, "level of all"):
		if int(val) > p.SkillLevel {
			p.SkillLevel = int(val)
		}
	case strings.Contains(raw, "賦予技能") || strings.Contains(strings.ToLower(raw), "grants skill"):
		if p.GrantedSkill == "" {
			p.GrantedSkill = strings.TrimSpace(raw)
		}
		if int(val) > p.SkillLevel {
			p.SkillLevel = int(val)
		}
	case strings.Contains(raw, "塗油") || strings.Contains(strings.ToLower(raw), "anoint"):
		p.Anointed = true
	case strings.Contains(raw, "已汙染") || strings.Contains(raw, "已污染"):
		p.Corrupted = true
	}
	if p.WaystoneTier > 0 && isWaystoneBrickMod(raw) {
		p.BrickMods++
	}
}

// CompareListingParams diffs valuation attributes between high and low bands.
// Item level, base type, class and rarity are grouping conditions and are skipped.
func CompareListingParams(high, low []ListingPayload) []ParamDiff {
	highP := make([]ListingParams, 0, len(high))
	lowP := make([]ListingParams, 0, len(low))
	for _, l := range high {
		highP = append(highP, EffectiveListingParams(l))
	}
	for _, l := range low {
		lowP = append(lowP, EffectiveListingParams(l))
	}
	out := make([]ParamDiff, 0, 8)
	for _, spec := range valuationParamSpecs {
		if IsGroupingParam(spec.key) {
			continue
		}
		d, ok := diffParam(spec, highP, lowP)
		if ok {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		gi := paramGap(out[i])
		gj := paramGap(out[j])
		if gi != gj {
			return gi > gj
		}
		return out[i].Key < out[j].Key
	})
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func paramGap(d ParamDiff) float64 {
	a, b := d.HighAvg, d.LowAvg
	if a < b {
		a, b = b, a
	}
	if d.Kind == paramKindRate {
		return a - b
	}
	if b <= 0 {
		return a
	}
	return a / b
}

func diffParam(spec paramSpec, high, low []ListingParams) (ParamDiff, bool) {
	skipZero := spec.kind != paramKindRate
	if spec.kind == paramKindRate {
		skipZero = false
	}
	hAvg, hN := avgParam(high, spec.get, skipZero)
	lAvg, lN := avgParam(low, spec.get, skipZero)
	if spec.kind == paramKindRate {
		if hN < 3 || lN < 3 {
			return ParamDiff{}, false
		}
		if math.Abs(hAvg-lAvg) < 0.25 {
			return ParamDiff{}, false
		}
		return ParamDiff{
			Key: spec.key, LabelTW: spec.label, Kind: paramKindRate,
			HighAvg: round2(hAvg), LowAvg: round2(lAvg), HighN: hN, LowN: lN,
		}, true
	}
	if hN < 3 && lN < 3 {
		return ParamDiff{}, false
	}
	if hN == 0 {
		hAvg = 0
	}
	if lN == 0 {
		lAvg = 0
	}
	peak := hAvg
	if lAvg > peak {
		peak = lAvg
	}
	if spec.minHigh > 0 && peak < spec.minHigh {
		return ParamDiff{}, false
	}
	delta := math.Abs(hAvg - lAvg)
	highMore := hAvg >= lAvg*1.15 && (lAvg == 0 || hAvg-lAvg >= 1)
	lowMore := lAvg >= hAvg*1.15 && (hAvg == 0 || lAvg-hAvg >= 1)
	strong := highMore || lowMore
	switch spec.key {
	case "ilvl":
		strong = delta >= 3
	case "sockets", "extra_vaal_sockets", "charm_slots", "skill_level", "prefix_count", "suffix_count", "open_affixes", "open_prefixes", "open_suffixes", "gem_sockets":
		strong = delta >= 0.8
	case "brick_mods", "map_revives":
		strong = delta >= 0.8
	}
	if !strong {
		return ParamDiff{}, false
	}
	return ParamDiff{
		Key: spec.key, LabelTW: spec.label, Kind: paramKindAvg,
		HighAvg: round2(hAvg), LowAvg: round2(lAvg), HighN: hN, LowN: lN,
	}, true
}

func avgParam(rows []ListingParams, get func(ListingParams) float64, skipZero bool) (float64, int) {
	sum := 0.0
	n := 0
	for _, r := range rows {
		v := get(r)
		if skipZero && v == 0 {
			continue
		}
		sum += v
		n++
	}
	if n == 0 {
		return 0, 0
	}
	return sum / float64(n), n
}

// ItemParamValue reads one valuation parameter from the item the overlay already parsed.
func ItemParamValue(it ItemPayload, key string) (float64, bool) {
	m := it.Metrics
	switch key {
	case "ilvl":
		if it.Ilvl != nil {
			return float64(*it.Ilvl), true
		}
	case "req_level":
		if it.ReqLevel != nil {
			return float64(*it.ReqLevel), true
		}
	case "quality":
		if it.Quality != nil {
			return float64(*it.Quality), true
		}
	case "sockets":
		return float64(it.Sockets), it.Sockets > 0
	case "extra_vaal_sockets":
		return float64(it.Sockets), it.Sockets >= 2
	case "rune_count":
		n := len(it.RuneMods)
		if n == 0 {
			n = it.SocketedCount
		}
		return float64(n), n > 0
	case "gem_level":
		if it.GemLevel != nil {
			return float64(*it.GemLevel), true
		}
	case "gem_sockets":
		return float64(it.GemSockets), it.GemSockets > 0
	case "skill_level":
		if it.GrantedSkillLevel != nil {
			return float64(*it.GrantedSkillLevel), true
		}
		for _, needle := range []string{"技能的等級", "技能等級", "Level of all", "level of all"} {
			if v, ok := maxModPatternValue(it, needle); ok {
				return v, true
			}
		}
	case "open_affixes":
		n := openAffixCount(it)
		return float64(n), it.HasAffixInfo || n > 0
	case "open_prefixes":
		if it.OpenPrefixes != nil {
			return float64(*it.OpenPrefixes), true
		}
	case "open_suffixes":
		if it.OpenSuffixes != nil {
			return float64(*it.OpenSuffixes), true
		}
	case "prefix_count":
		return float64(it.PrefixCount), it.PrefixCount > 0 || it.HasAffixInfo
	case "suffix_count":
		return float64(it.SuffixCount), it.SuffixCount > 0 || it.HasAffixInfo
	case "implicit_count":
		n := countModsByGroup(it, "implicit")
		return float64(n), n > 0
	case "explicit_count":
		n := countModsByGroup(it, "explicit")
		if n == 0 {
			n = countExplicitMods(it)
		}
		return float64(n), n > 0
	case "waystone_tier":
		if it.WaystoneTier != nil {
			return float64(*it.WaystoneTier), true
		}
	case "map_pack_size":
		if it.MapPackSize != nil {
			return float64(*it.MapPackSize), true
		}
	case "map_iir":
		if it.MapIIR != nil {
			return float64(*it.MapIIR), true
		}
	case "map_rare_monsters":
		if it.MapRareMonsters != nil {
			return float64(*it.MapRareMonsters), true
		}
	case "map_revives":
		if it.MapRevives != nil {
			return float64(*it.MapRevives), true
		}
	case "map_bonus":
		if it.MapBonus != nil {
			return float64(*it.MapBonus), true
		}
	case "waystone_delirium":
		if it.WaystoneDeliriumPct != nil {
			return float64(*it.WaystoneDeliriumPct), true
		}
	case "brick_mods":
		n := len(it.WaystoneBrickMods)
		return float64(n), n > 0
	case "tablet_uses":
		if it.TabletUses != nil {
			return float64(*it.TabletUses), true
		}
	case "charm_slots":
		if it.CharmSlots != nil {
			return float64(*it.CharmSlots), true
		}
	case "unique_roll":
		if it.UniqueRollPct != nil {
			return float64(*it.UniqueRollPct), true
		}
	case "move_speed":
		if v, ok := maxModPatternValue(it, "移動速度"); ok {
			return v, true
		}
	case "item_rarity":
		if v, ok := maxModPatternValue(it, "物品稀有度"); ok {
			return v, true
		}
	case "dps":
		if m.TotalDps != nil {
			return *m.TotalDps, true
		}
	case "pdps":
		if m.Pdps != nil {
			return *m.Pdps, true
		}
	case "edps":
		if m.Edps != nil {
			return *m.Edps, true
		}
	case "chaos_dps":
		if m.ChaosDps != nil {
			return *m.ChaosDps, true
		}
	case "dps_bare":
		if m.DpsBare != nil {
			return *m.DpsBare, true
		}
	case "pdps_bare":
		if m.PdpsBare != nil {
			return *m.PdpsBare, true
		}
	case "edps_bare":
		if m.EdpsBare != nil {
			return *m.EdpsBare, true
		}
	case "aps":
		if m.APS != nil {
			return *m.APS, true
		}
	case "crit":
		if m.Crit != nil {
			return *m.Crit, true
		}
	case "block":
		if m.Block != nil {
			return *m.Block, true
		}
	case "armour":
		if m.Armour != nil {
			return *m.Armour, true
		}
	case "evasion":
		if m.Evasion != nil {
			return *m.Evasion, true
		}
	case "es":
		if m.ES != nil {
			return *m.ES, true
		}
	case "armour_bare":
		if m.ArmourBare != nil {
			return *m.ArmourBare, true
		}
	case "evasion_bare":
		if m.EvasionBare != nil {
			return *m.EvasionBare, true
		}
	case "es_bare":
		if m.ESBare != nil {
			return *m.ESBare, true
		}
	case "spirit":
		if m.Spirit != nil {
			return *m.Spirit, true
		}
		if v, ok := sumModPatternValue(it, "精魂"); ok {
			return v, true
		}
	case "life":
		if it.Pseudo != nil && it.Pseudo.TotalLife > 0 {
			return float64(it.Pseudo.TotalLife), true
		}
		if v, ok := sumModPatternValue(it, "最大生命"); ok {
			return v, true
		}
	case "ele_res":
		if it.Pseudo != nil && it.Pseudo.TotalEleRes > 0 {
			return float64(it.Pseudo.TotalEleRes), true
		}
		sum := 0.0
		found := false
		for _, needle := range []string{"火焰抗性", "冰冷抗性", "閃電抗性", "Fire Resistance", "Cold Resistance", "Lightning Resistance"} {
			if v, ok := sumModPatternValue(it, needle); ok {
				sum += v
				found = true
			}
		}
		if v, ok := sumModPatternValue(it, "全部元素抗性"); ok {
			sum += v * 3
			found = true
		}
		if found {
			return sum, true
		}
	case "chaos_res":
		if it.Pseudo != nil && it.Pseudo.TotalChaosRes > 0 {
			return float64(it.Pseudo.TotalChaosRes), true
		}
	case "attributes":
		if v, ok := sumFlatAttributes(it); ok {
			return v, true
		}
		if it.Pseudo != nil && it.Pseudo.TotalAttributes != 0 {
			return float64(it.Pseudo.TotalAttributes), true
		}
	case "corrupted":
		if it.Corrupted {
			return 1, true
		}
		return 0, true
	case "twice_corrupted":
		if it.TwiceCorrupted {
			return 1, true
		}
		return 0, true
	case "sanctified":
		if it.Sanctified {
			return 1, true
		}
		return 0, true
	case "fractured":
		if it.Fractured {
			return 1, true
		}
		return 0, true
	case "desecrated":
		if it.Desecrated {
			return 1, true
		}
		return 0, true
	case "granted_skill":
		if itemHasSkillMod(it) {
			return 1, true
		}
		return 0, true
	case "catalyst":
		if strings.TrimSpace(it.QualityType) != "" {
			return 1, true
		}
		return 0, true
	case "mirrored":
		if it.Mirrored {
			return 1, true
		}
		return 0, true
	case "mutated":
		if it.Mutated {
			return 1, true
		}
		return 0, true
	case "unidentified":
		if it.Unidentified {
			return 1, true
		}
		return 0, true
	case "anointed":
		if strings.TrimSpace(it.AnointNotable) != "" || strings.TrimSpace(it.AnointSummary) != "" {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func maxModPatternValue(it ItemPayload, needle string) (float64, bool) {
	best := 0.0
	found := false
	for _, m := range it.Mods {
		pat, val, ok := normalizeModPattern(m.Text)
		if !ok || !strings.Contains(pat, needle) {
			continue
		}
		if !found || val > best {
			best = val
			found = true
		}
	}
	return best, found
}

func sumModPatternValue(it ItemPayload, needle string) (float64, bool) {
	sum := 0.0
	found := false
	for _, m := range it.Mods {
		if strings.EqualFold(m.Group, "rune") || strings.EqualFold(m.AffixType, "rune") {
			continue
		}
		pat, val, ok := normalizeModPattern(m.Text)
		if !ok || !strings.Contains(pat, needle) {
			continue
		}
		sum += val
		found = true
	}
	return sum, found
}

func sumFlatAttributes(it ItemPayload) (float64, bool) {
	sum := 0.0
	found := false
	for _, m := range it.Mods {
		if strings.EqualFold(m.Group, "rune") || strings.EqualFold(m.AffixType, "rune") {
			continue
		}
		pat, val, ok := normalizeModPattern(m.Text)
		if !ok || strings.Contains(pat, "%") {
			continue
		}
		lowPat := strings.ToLower(pat)
		switch {
		case strings.Contains(pat, "全部能力") || strings.Contains(pat, "全能力") || strings.Contains(lowPat, "all attributes"):
			sum += val * 3
			found = true
		case (strings.Contains(pat, "力量") || strings.Contains(lowPat, "strength")) && !strings.Contains(pat, "需求") && !strings.Contains(lowPat, "requirement") && !strings.Contains(pat, "每") && !strings.Contains(lowPat, "per "):
			sum += val
			found = true
		case (strings.Contains(pat, "敏捷") || strings.Contains(lowPat, "dexterity")) && !strings.Contains(pat, "需求") && !strings.Contains(lowPat, "requirement") && !strings.Contains(pat, "每") && !strings.Contains(lowPat, "per "):
			sum += val
			found = true
		case (strings.Contains(pat, "智慧") || strings.Contains(lowPat, "intelligence")) && !strings.Contains(pat, "需求") && !strings.Contains(lowPat, "requirement") && !strings.Contains(pat, "每") && !strings.Contains(lowPat, "per "):
			sum += val
			found = true
		}
	}
	return sum, found
}

// ItemMatchesParamPremium reports whether the appraised item sits on the
// expensive side of a stored parameter regularity.
func ItemMatchesParamPremium(it ItemPayload, d ParamDiff) bool {
	v, ok := ItemParamValue(it, d.Key)
	if d.Kind == paramKindRate && !ok {
		v = 0
		ok = true
	}
	if !ok {
		return d.HighAvg < d.LowAvg
	}
	return math.Abs(v-d.HighAvg) <= math.Abs(v-d.LowAvg)+1e-9 && d.HighAvg != d.LowAvg
}

func ItemMatchesParamCheap(it ItemPayload, d ParamDiff) bool {
	v, ok := ItemParamValue(it, d.Key)
	if d.Kind == paramKindRate && !ok {
		v = 0
		ok = true
	}
	if !ok {
		return d.HighAvg > d.LowAvg
	}
	return math.Abs(v-d.LowAvg) < math.Abs(v-d.HighAvg)-1e-9 && d.HighAvg != d.LowAvg
}

type listingFetchMeta struct {
	TwiceCorrupted bool
	Unidentified   bool
	Mutated        bool
	ImplicitCount  int
	ExplicitCount  int
	PrefixCount    int
	SuffixCount    int
	HasAffixSlots  bool
}

func affixSlotsFromModLines(lines []any) (prefix, suffix int, ok bool) {
	for _, line := range lines {
		m, isMap := line.(map[string]any)
		if !isMap {
			continue
		}
		nested, _ := m["mods"].([]any)
		sawP, sawS := false, false
		for _, raw := range nested {
			nm, _ := raw.(map[string]any)
			if nm == nil {
				continue
			}
			tier := strings.ToUpper(strings.TrimSpace(fmt.Sprint(nm["tier"])))
			if isLetterTier(tier, 'P') {
				sawP = true
			} else if isLetterTier(tier, 'S') {
				sawS = true
			}
		}
		// One displayed explicitMods line is one affix, even when mods[]
		// holds several hybrid component tiers (P9+P6 on Cultist Crown life).
		if sawP {
			prefix++
			ok = true
		} else if sawS {
			suffix++
			ok = true
		}
	}
	return prefix, suffix, ok
}

func affixSlotsFromExtended(ext map[string]any) (prefix, suffix int, ok bool) {
	if ext == nil {
		return 0, 0, false
	}
	mods, _ := ext["mods"].(map[string]any)
	if mods == nil {
		return 0, 0, false
	}
	for _, bucket := range []string{"explicit", "fractured", "desecrated"} {
		arr, _ := mods[bucket].([]any)
		p, s, hit := affixSlotsFromModLines(arr)
		if hit {
			prefix += p
			suffix += s
			ok = true
			continue
		}
		for _, raw := range arr {
			m, _ := raw.(map[string]any)
			if m == nil {
				continue
			}
			tier := strings.ToUpper(strings.TrimSpace(fmt.Sprint(m["tier"])))
			if isLetterTier(tier, 'P') {
				prefix++
				ok = true
			} else if isLetterTier(tier, 'S') {
				suffix++
				ok = true
			}
		}
	}
	return prefix, suffix, ok
}

func isLetterTier(tier string, letter byte) bool {
	if len(tier) < 2 || tier[0] != letter {
		return false
	}
	for i := 1; i < len(tier); i++ {
		if tier[i] < '0' || tier[i] > '9' {
			return false
		}
	}
	return true
}

func listingParamsFromFetch(baseType, typeLine, rarity string, ilvl int, corrupted, duplicated, fractured, sanctified, desecrated bool, sockets int, row fetchedListing, properties, requirements []struct {
	Name   string  `json:"name"`
	Values [][]any `json:"values"`
}, runeMods, mods []string, meta listingFetchMeta) ListingParams {
	p := ListingParams{
		BaseType:       gamedict.IdentityBase(baseType),
		Rarity:         rarity,
		Ilvl:           ilvl,
		Sockets:        sockets,
		Corrupted:      corrupted,
		TwiceCorrupted: meta.TwiceCorrupted,
		Mirrored:       duplicated,
		Fractured:      fractured,
		Sanctified:     sanctified,
		Desecrated:     desecrated,
		Unidentified:   meta.Unidentified,
		Mutated:        meta.Mutated,
		DPS:            row.DPS,
		PDPS:           row.PDPS,
		EDPS:           row.EDPS,
		Armour:         row.Armour,
		Evasion:        row.Evasion,
		ES:             row.ES,
		RuneCount:      len(runeMods),
		SocketedCount:  len(runeMods),
		ImplicitCount:  meta.ImplicitCount,
		ExplicitCount:  meta.ExplicitCount,
		PrefixCount:    meta.PrefixCount,
		SuffixCount:    meta.SuffixCount,
	}
	if p.BaseType == "" {
		p.BaseType = gamedict.IdentityBase(typeLine)
	}
	for _, prop := range properties {
		applyListingProperty(&p, prop.Name, parsePropNumber(prop.Values))
	}
	for _, req := range requirements {
		if strings.EqualFold(req.Name, "Level") || req.Name == "等級" {
			p.ReqLevel = int(parsePropNumber(req.Values))
		}
	}
	enrichParamsFromMods(&p, mods, runeMods)
	if p.Sockets >= 2 {
		p.ExtraVaalSockets = p.Sockets
	}
	if meta.HasAffixSlots {
		p.PrefixCount = meta.PrefixCount
		p.SuffixCount = meta.SuffixCount
		if strings.EqualFold(p.Rarity, "rare") {
			if p.PrefixCount <= 3 {
				p.OpenPrefixes = 3 - p.PrefixCount
			}
			if p.SuffixCount <= 3 {
				p.OpenSuffixes = 3 - p.SuffixCount
			}
			p.OpenAffixes = p.OpenPrefixes + p.OpenSuffixes
		}
	}
	p.ParsedMods = true
	return p
}

func applyListingProperty(p *ListingParams, name string, v float64) {
	n := strings.TrimSpace(name)
	low := strings.ToLower(n)
	switch {
	case strings.HasPrefix(low, "quality ("):
		p.QualityType = strings.TrimSuffix(strings.TrimPrefix(n, "Quality ("), ")")
		if v > 0 {
			p.Quality = int(v)
		}
	case strings.EqualFold(n, "Quality") || n == "品質":
		if v > 0 {
			p.Quality = int(v)
		}
	case strings.Contains(n, "Armour") || n == "護甲":
		if p.Armour == 0 && v > 0 {
			p.Armour = v
		}
	case strings.Contains(n, "Evasion") || n == "閃避":
		if p.Evasion == 0 && v > 0 {
			p.Evasion = v
		}
	case strings.Contains(n, "Energy Shield") || n == "能量護盾":
		if p.ES == 0 && v > 0 {
			p.ES = v
		}
	case strings.Contains(n, "Attacks per Second") || strings.Contains(n, "每秒攻擊"):
		p.APS = v
	case strings.Contains(n, "Critical") || strings.Contains(n, "暴擊"):
		p.Crit = v
	case strings.Contains(n, "Block") || strings.Contains(n, "格擋"):
		p.Block = v
	case strings.EqualFold(n, "Spirit") || n == "精魂":
		if v > 0 {
			p.Spirit = v
		}
	case (strings.Contains(n, "Waystone") && strings.Contains(n, "Tier")) || strings.Contains(n, "換界石階級") || strings.Contains(n, "地圖階級") || strings.Contains(low, "map tier"):
		p.WaystoneTier = int(v)
	case strings.Contains(n, "Monster Pack") || strings.Contains(n, "怪物群"):
		p.MapPackSize = int(v)
	case strings.Contains(n, "Item Rarity") || n == "物品稀有度":
		p.MapIIR = int(v)
	case strings.Contains(n, "Rare Monsters") || strings.Contains(n, "稀有怪物"):
		p.MapRareMonsters = int(v)
	case strings.Contains(n, "Revives") || strings.Contains(n, "復活"):
		p.MapRevives = int(v)
	case strings.Contains(n, "Waystone Drop") || strings.Contains(n, "換界石掉落"):
		p.MapBonus = int(v)
	case strings.Contains(n, "Charm Slot") || strings.Contains(n, "護符欄"):
		p.CharmSlots = int(v)
	case strings.Contains(n, "Uses Remaining") || (strings.Contains(n, "剩餘") && strings.Contains(n, "次")):
		p.TabletUses = int(v)
	case strings.Contains(n, "Gem Socket") || strings.Contains(n, "寶石插槽") || strings.Contains(n, "輔助寶石"):
		p.GemSockets = int(v)
	case strings.Contains(n, "Deliri") || strings.Contains(n, "譫妄"):
		p.WaystoneDelirium = int(v)
	case strings.EqualFold(n, "Level") || n == "等級":
		if p.GemLevel == 0 && v > 0 {
			p.GemLevel = int(v)
		}
	}
}

func countModsByGroup(it ItemPayload, group string) int {
	n := 0
	g := strings.ToLower(strings.TrimSpace(group))
	for _, m := range it.Mods {
		if strings.EqualFold(m.Group, g) {
			n++
		}
	}
	return n
}

func isWaystoneBrickMod(raw string) bool {
	s := strings.ToLower(raw)
	needles := []string{
		"玩家最大", "maximum player resistances",
		"恢復率降低", "less recovery rate",
		"怪物穿透", "monsters penetrate",
		"無法偷取", "cannot leech",
		"無法回復", "cannot regenerate",
	}
	for _, n := range needles {
		if strings.Contains(s, n) || strings.Contains(raw, n) {
			return true
		}
	}
	return false
}

func parsePropNumber(values [][]any) float64 {
	if len(values) == 0 || len(values[0]) == 0 {
		return 0
	}
	s := strings.TrimSpace(strings.Trim(asStringAny(values[0][0]), "+%"))
	s = strings.ReplaceAll(s, ",", "")
	if i := strings.IndexAny(s, "-–—/"); i > 0 {
		// physical damage ranges are ignored here; DPS comes from extended
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

func asStringAny(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return ""
	}
}
