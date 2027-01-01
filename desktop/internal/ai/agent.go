package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"poe2-price-checker/internal/gamedict"
	"poe2-price-checker/internal/meta"
)

// RoundDelay is the polite pause between autonomous market-search rounds.
var RoundDelay = 450 * time.Millisecond

const (
	MaxSearchRounds = 4
	AgentTimeout    = 75 * time.Second
)

// MarketSearcher executes Trade2 calls through the same transport as the overlay.
type MarketSearcher interface {
	TradeDo(ctx context.Context, method, path string, body []byte) (status int, respBody []byte, err error)
}

// MetaResearcher is an optional capability on MarketSearcher for investigating price/meta spikes.
type MetaResearcher interface {
	ResearchMetaSpike(ctx context.Context, req meta.Request) (*meta.Result, error)
}

// SearchStep is one autonomous market query recorded for the UI trace.
type SearchStep struct {
	Round               int              `json:"round"`
	Kind                string           `json:"kind,omitempty"`
	Strategy            string           `json:"strategy"`
	DiffSummary         string           `json:"diffSummary,omitempty"`
	Total               int              `json:"total"`
	Lowest              float64          `json:"lowest,omitempty"`
	P10                 float64          `json:"p10,omitempty"`
	P25                 float64          `json:"p25,omitempty"`
	Median              float64          `json:"median,omitempty"`
	P75                 float64          `json:"p75,omitempty"`
	TrimmedMean         float64          `json:"trimmedMean,omitempty"`
	Currency            string           `json:"currency,omitempty"`
	PriceFixerSuspected bool             `json:"priceFixerSuspected,omitempty"`
	WeakLowOutlier      bool             `json:"weakLowOutlier,omitempty"`
	FilteredBaitCount   int              `json:"filteredBaitCount,omitempty"`
	FilteredBaitReason  string           `json:"filteredBaitReason,omitempty"`
	StaleCount7d        int              `json:"staleCount7d,omitempty"`
	FreshCount24h       int              `json:"freshCount24h,omitempty"`
	FreshRatio24h       float64          `json:"freshRatio24h,omitempty"`
	StaleRatio7d        float64          `json:"staleRatio7d,omitempty"`
	LiquidityLevel      string           `json:"liquidityLevel,omitempty"`
	TradeURL            string           `json:"tradeUrl,omitempty"`
	Error               string           `json:"error,omitempty"`
	Listings            []ListingPayload `json:"listings,omitempty"`
	Picks               []SelectedMod    `json:"-"`
}

type searchModPick struct {
	Index int      `json:"index"`
	Min   *float64 `json:"min"`
	Max   *float64 `json:"max"`
}

type pseudoStatPick struct {
	ID  string   `json:"id"`
	Min *float64 `json:"min"`
	Max *float64 `json:"max"`
}

type agentAction struct {
	Action             string           `json:"action"`
	Strategy           string           `json:"strategy"`
	Mods               []searchModPick  `json:"mods"`
	IncludeBaseType    bool             `json:"includeBaseType"`
	UseCategory        bool             `json:"useCategory"`
	Status             string           `json:"status"`
	Corrupted          string           `json:"corrupted"`
	MinTotalDps        float64          `json:"minTotalDps"`
	MinPdps            float64          `json:"minPdps"`
	MinEdps            float64          `json:"minEdps"`
	MinArmour          float64          `json:"minArmour"`
	MinEvasion         float64          `json:"minEvasion"`
	MinEs              float64          `json:"minEs"`
	MinIlvl            float64          `json:"minIlvl"`
	MinSockets         int              `json:"minSockets"`
	MinDps             float64          `json:"minDps"`
	MaxDps             float64          `json:"maxDps"`
	MaxPdps            float64          `json:"maxPdps"`
	MaxEdps            float64          `json:"maxEdps"`
	MaxArmour          float64          `json:"maxArmour"`
	MaxEvasion         float64          `json:"maxEvasion"`
	MaxEs              float64          `json:"maxEs"`
	MinSpirit          float64          `json:"minSpirit"`
	MaxSpirit          float64          `json:"maxSpirit"`
	UseType            bool             `json:"useType"`
	MinQuality         float64          `json:"minQuality"`
	MinAugmentSockets  int              `json:"minAugmentSockets"`
	Fractured          string           `json:"fractured"`
	Sanctified         string           `json:"sanctified"`
	TwiceCorrupted     string           `json:"twiceCorrupted"`
	Desecrated         string           `json:"desecrated"`
	Mirrored           string           `json:"mirrored"`
	Identified         string           `json:"identified"`
	Mutated            string           `json:"mutated"`
	MinGemLevel        int              `json:"minGemLevel"`
	MinGemSockets      int              `json:"minGemSockets"`
	MinWaystoneTier    int              `json:"minWaystoneTier"`
	MinMapPackSize     int              `json:"minMapPackSize"`
	MinMapIIR          int              `json:"minMapIIR"`
	MinMapRareMonsters int              `json:"minMapRareMonsters"`
	MinMapRevives      int              `json:"minMapRevives"`
	MinMapBonus        int              `json:"minMapBonus"`
	PseudoStats        []pseudoStatPick `json:"pseudoStats"`
	Collapse           *bool            `json:"collapse"`
	Indexed            string           `json:"indexed"`
	Category           string           `json:"category"`
	BaseType           string           `json:"baseType"`
	Rarity             string           `json:"rarity"`
	LowMaxPrice        *float64         `json:"lowMaxPrice"`
	HighMinPrice       *float64         `json:"highMinPrice"`
	PriceCurrency      string           `json:"priceCurrency"`
	BuyerDriver        string           `json:"buyerDriver"`
	QuickSellPrice     string           `json:"quickSellPrice"`
	PatientPrice       string           `json:"patientPrice"`
	Liquidity          string           `json:"liquidity"`
	SellStrategy       string           `json:"sellStrategy"`
	QuickSell          string           `json:"quickSell"`
	Recommended        string           `json:"recommended"`
	HighBall           string           `json:"highBall"`
	Confidence         string           `json:"confidence"`
	PriceFixerWarning  string           `json:"priceFixerWarning"`
	Summary            string           `json:"summary"`
	KeyMods            []SelectedMod    `json:"-"`
	VendorTrash        bool             `json:"vendorTrash,omitempty"`
	ItemNameEN         string           `json:"item_name_en,omitempty"`
	ItemNameCN         string           `json:"item_name_cn,omitempty"`
	ItemNameTW         string           `json:"item_name_tw,omitempty"`
	Reason             string           `json:"reason,omitempty"`
	MetaSpike          *MetaSpikeInfo   `json:"metaSpike,omitempty"`
	CraftingAdvice     string           `json:"craftingAdvice,omitempty"`
}

var knownCategories = map[string]bool{
	"weapon": true, "weapon.onemelee": true, "weapon.unarmed": true, "weapon.claw": true,
	"weapon.dagger": true, "weapon.onesword": true, "weapon.oneaxe": true, "weapon.onemace": true,
	"weapon.spear": true, "weapon.flail": true, "weapon.twomelee": true, "weapon.twosword": true,
	"weapon.twoaxe": true, "weapon.twomace": true, "weapon.warstaff": true, "weapon.talisman": true,
	"weapon.ranged": true, "weapon.bow": true, "weapon.crossbow": true, "weapon.caster": true,
	"weapon.wand": true, "weapon.sceptre": true, "weapon.staff": true, "weapon.rod": true, "weapon.trap": true,
	"armour": true, "armour.helmet": true, "armour.chest": true, "armour.gloves": true, "armour.boots": true,
	"armour.quiver": true, "armour.shield": true, "armour.towershield": true, "armour.targe": true,
	"armour.crestshield": true, "armour.focus": true, "armour.buckler": true,
	"accessory": true, "accessory.amulet": true, "accessory.belt": true, "accessory.ring": true,
	"gem": true, "gem.activegem": true, "gem.supportgem": true, "gem.metagem": true,
	"jewel":        true,
	"map.waystone": true, "map.tablet": true, "map.barya": true, "map.ultimatum": true,
	"map.logbook": true, "map.breachstone": true, "map.fragment": true, "map.bosskey": true,
	"flask": true, "flask.life": true, "flask.mana": true, "flask.charm": true,
	"sanctum.relic": true,
}

func currencyTW(id string) string {
	switch strings.ToLower(id) {
	case "exalted", "exalted orb":
		return "崇高石"
	case "divine", "divine orb":
		return "神聖石"
	case "chaos", "chaos orb":
		return "混沌石"
	case "regal", "regal orb":
		return "富豪石"
	case "alch", "alchemy", "orb of alchemy":
		return "點金石"
	case "vaal", "vaal orb":
		return "瓦爾寶珠"
	case "waystone":
		return "換界石"
	default:
		if id == "" {
			return ""
		}
		return id
	}
}

func medianFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return math.Round(((cp[mid-1]+cp[mid])/2)*100) / 100
}

func trimmedMeanFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	if len(cp) >= 5 {
		cut := int(math.Max(1, math.Floor(float64(len(cp))*0.1)))
		if cut*2 < len(cp) {
			cp = cp[cut : len(cp)-cut]
		}
	}
	sum := 0.0
	for _, v := range cp {
		sum += v
	}
	return math.Round((sum/float64(len(cp)))*100) / 100
}

func ageText(indexed string) string {
	if indexed == "" {
		return ""
	}
	ts, err := time.Parse(time.RFC3339, indexed)
	if err != nil {
		ts, err = time.Parse(time.RFC3339Nano, indexed)
		if err != nil {
			return ""
		}
	}
	d := time.Since(ts)
	if d < time.Minute {
		return "剛剛"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d分鐘前", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d小時前", int(d.Hours()))
	}
	return fmt.Sprintf("%d天前", int(d.Hours()/24))
}

type fetchedListing struct {
	Amount    float64
	Currency  string
	Indexed   string
	Account   string
	Online    bool
	Instant   bool
	Mods      []string
	RuneMods  []string
	DPS       float64
	PDPS      float64
	EDPS      float64
	Armour    float64
	Evasion   float64
	ES        float64
	Ilvl      int
	Corrupted bool
	Sockets   int
	Summary   string
	Params    ListingParams
}

func modLineText(line any) string {
	switch v := line.(type) {
	case string:
		return v
	case map[string]any:
		if d, ok := v["description"].(string); ok && strings.TrimSpace(d) != "" {
			return d
		}
		if d, ok := v["text"].(string); ok && strings.TrimSpace(d) != "" {
			return d
		}
	}
	return ""
}

func parseFetchListings(body []byte) []fetchedListing {
	var wrap struct {
		Result []struct {
			Listing struct {
				Indexed string `json:"indexed"`
				Fee     any    `json:"fee"`
				Method  string `json:"method"`
				Price   *struct {
					Amount   float64 `json:"amount"`
					Currency string  `json:"currency"`
					Type     string  `json:"type"`
				} `json:"price"`
				Account struct {
					Name              string `json:"name"`
					LastCharacterName string `json:"lastCharacterName"`
					Online            any    `json:"online"`
				} `json:"account"`
			} `json:"listing"`
			Item struct {
				BaseType       string         `json:"baseType"`
				TypeLine       string         `json:"typeLine"`
				Rarity         string         `json:"rarity"`
				ExplicitMods   []any          `json:"explicitMods"`
				ImplicitMods   []any          `json:"implicitMods"`
				RuneMods       []any          `json:"runeMods"`
				FracturedMods  []any          `json:"fracturedMods"`
				DesecratedMods []any          `json:"desecratedMods"`
				EnchantMods    []any          `json:"enchantMods"`
				Ilvl           int            `json:"ilvl"`
				Corrupted      bool           `json:"corrupted"`
				TwiceCorrupted bool           `json:"twiceCorrupted"`
				Duplicated     bool           `json:"duplicated"`
				Mirrored       bool           `json:"mirrored"`
				Fractured      bool           `json:"fractured"`
				Sanctified     bool           `json:"sanctified"`
				Unidentified   bool           `json:"unidentified"`
				Mutated        bool           `json:"mutated"`
				Sockets        []any          `json:"sockets"`
				Extended       map[string]any `json:"extended"`
				Properties     []struct {
					Name   string  `json:"name"`
					Values [][]any `json:"values"`
				} `json:"properties"`
				Requirements []struct {
					Name   string  `json:"name"`
					Values [][]any `json:"values"`
				} `json:"requirements"`
			} `json:"item"`
		} `json:"result"`
	}
	if json.Unmarshal(body, &wrap) != nil {
		return nil
	}
	out := make([]fetchedListing, 0, len(wrap.Result))
	for _, r := range wrap.Result {
		if r.Listing.Price == nil {
			continue
		}
		acc := r.Listing.Account.LastCharacterName
		if acc == "" {
			acc = r.Listing.Account.Name
		}
		mods := []string{}
		runeMods := []string{}
		for _, line := range r.Item.RuneMods {
			if t := gamedict.ListingModTW(modLineText(line)); t != "" {
				runeMods = append(runeMods, t)
			}
		}
		for _, arr := range [][]any{r.Item.ExplicitMods, r.Item.ImplicitMods, r.Item.RuneMods, r.Item.FracturedMods, r.Item.DesecratedMods, r.Item.EnchantMods} {
			for _, line := range arr {
				if t := gamedict.ListingModTW(modLineText(line)); t != "" {
					mods = append(mods, t)
				}
			}
		}
		if len(mods) > 12 {
			mods = mods[:12]
		}
		row := fetchedListing{
			Amount:    r.Listing.Price.Amount,
			Currency:  r.Listing.Price.Currency,
			Indexed:   r.Listing.Indexed,
			Account:   acc,
			Online:    r.Listing.Account.Online != nil,
			Instant:   r.Listing.Fee != nil || r.Listing.Method == "psapi" || r.Listing.Price.Type == "~b/o",
			Mods:      mods,
			RuneMods:  runeMods,
			Ilvl:      r.Item.Ilvl,
			Corrupted: r.Item.Corrupted,
			Sockets:   len(r.Item.Sockets),
		}
		if r.Item.Extended != nil {
			row.DPS = asFloat(r.Item.Extended["dps"])
			row.PDPS = asFloat(r.Item.Extended["pdps"])
			row.EDPS = asFloat(r.Item.Extended["edps"])
			row.Armour = asFloat(r.Item.Extended["ar"])
			row.Evasion = asFloat(r.Item.Extended["ev"])
			row.ES = asFloat(r.Item.Extended["es"])
		}
		prefixN, suffixN, slotsOK := affixSlotsFromModLines(r.Item.ExplicitMods)
		p2, s2, ok2 := affixSlotsFromModLines(r.Item.FracturedMods)
		p3, s3, ok3 := affixSlotsFromModLines(r.Item.DesecratedMods)
		if ok2 {
			prefixN += p2
			suffixN += s2
			slotsOK = true
		}
		if ok3 {
			prefixN += p3
			suffixN += s3
			slotsOK = true
		}
		if !slotsOK {
			prefixN, suffixN, slotsOK = affixSlotsFromExtended(r.Item.Extended)
		}
		row.Params = listingParamsFromFetch(r.Item.BaseType, r.Item.TypeLine, r.Item.Rarity, r.Item.Ilvl, r.Item.Corrupted, r.Item.Duplicated || r.Item.Mirrored, r.Item.Fractured, r.Item.Sanctified, len(r.Item.DesecratedMods) > 0, len(r.Item.Sockets), row, r.Item.Properties, r.Item.Requirements, runeMods, mods, listingFetchMeta{
			TwiceCorrupted: r.Item.TwiceCorrupted,
			Unidentified:   r.Item.Unidentified,
			Mutated:        r.Item.Mutated,
			ImplicitCount:  len(r.Item.ImplicitMods),
			ExplicitCount:  len(r.Item.ExplicitMods),
			PrefixCount:    prefixN,
			SuffixCount:    suffixN,
			HasAffixSlots:  slotsOK,
		})
		row.Summary = formatSampleSummary(row)
		out = append(out, row)
	}
	return out
}

func toPayloads(rows []fetchedListing) []ListingPayload {
	out := make([]ListingPayload, 0, len(rows))
	for _, r := range rows {
		name := currencyTW(r.Currency)
		p := r.Params
		if p.Ilvl == 0 {
			p.Ilvl = r.Ilvl
		}
		if p.DPS == 0 {
			p.DPS = r.DPS
		}
		if p.PDPS == 0 {
			p.PDPS = r.PDPS
		}
		if p.EDPS == 0 {
			p.EDPS = r.EDPS
		}
		if p.Armour == 0 {
			p.Armour = r.Armour
		}
		if p.Evasion == 0 {
			p.Evasion = r.Evasion
		}
		if p.ES == 0 {
			p.ES = r.ES
		}
		if p.Sockets == 0 {
			p.Sockets = r.Sockets
		}
		if r.Corrupted {
			p.Corrupted = true
		}
		out = append(out, ListingPayload{
			Price:    fmt.Sprintf("%g %s", r.Amount, name),
			Amount:   r.Amount,
			Currency: r.Currency,
			Age:      ageText(r.Indexed),
			Indexed:  r.Indexed,
			Account:  r.Account,
			Online:   r.Online,
			Instant:  r.Instant,
			Mods:     r.Mods,
			RuneMods: r.RuneMods,
			Summary:  r.Summary,
			Params:   &p,
		})
	}
	return out
}

func summarizeFetched(rows []fetchedListing) (lowest, median, trimmed float64, currency string, fixer bool) {
	d := summarizeFetchedWithRates(rows, CurrencyRates{})
	return d.Lowest, d.Median, d.TrimmedMean, d.Currency, d.PriceFixerSuspected
}

// FetchCurrencyRates returns a cached Traditional Chinese exchange-rate sentence.
func (c *Client) FetchCurrencyRates(ctx context.Context, searcher MarketSearcher, league string) string {
	return c.FetchCurrencyRatesStruct(ctx, searcher, league).Text
}

func validStatus(s string) string {
	switch s {
	case "securable", "available", "online", "any":
		return s
	default:
		return "securable"
	}
}

func validIndexed(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1hour", "3hours", "12hours", "1day", "3days", "1week", "2weeks", "1month", "2months":
		return strings.ToLower(strings.TrimSpace(s))
	default:
		return ""
	}
}

func isSkillLevelText(s string) bool {
	low := strings.ToLower(s)
	if strings.Contains(s, "技能等級") || strings.Contains(s, "技能的等級") || strings.Contains(s, "寶石等級") {
		return true
	}
	return strings.Contains(low, "level of") && (strings.Contains(low, "skill") || strings.Contains(low, "gem"))
}

func buildAgentQuery(req EvaluateRequest, act agentAction) ([]byte, error) {
	filters := []map[string]any{}
	seen := map[string]bool{}
	for _, pick := range act.Mods {
		if pick.Index < 0 || pick.Index >= len(req.Item.Mods) {
			continue
		}
		mod := req.Item.Mods[pick.Index]
		if mod.StatID == "" || seen[mod.StatID] {
			continue
		}
		seen[mod.StatID] = true
		f := map[string]any{"id": mod.StatID, "disabled": false}
		minV := pick.Min
		if (mod.Exact || isSkillLevelText(mod.Text)) && mod.Value != nil {
			if minV == nil || *minV < *mod.Value {
				v := *mod.Value
				minV = &v
			}
		}
		val := map[string]any{}
		if minV != nil {
			val["min"] = *minV
		}
		if pick.Max != nil {
			val["max"] = *pick.Max
		}
		if len(val) > 0 {
			f["value"] = val
		}
		filters = append(filters, f)
	}

	query := map[string]any{
		"status": map[string]any{"option": validStatus(act.Status)},
		"stats":  []any{map[string]any{"type": "and", "filters": filters}},
	}
	if (act.IncludeBaseType || act.UseType) && strings.TrimSpace(req.Item.EnBaseType) != "" {
		query["type"] = req.Item.EnBaseType
	}
	typeFilters := map[string]any{}
	if act.UseCategory && knownCategories[req.Item.TradeCategory] {
		typeFilters["category"] = map[string]any{"option": req.Item.TradeCategory}
	}
	for _, ps := range act.PseudoStats {
		id := strings.TrimSpace(ps.ID)
		if id == "" || seen[id] {
			continue
		}
		if !strings.HasPrefix(id, "pseudo.") && !strings.HasPrefix(id, "skill.") && id != "implicit.stat_1416292992" && id != "explicit.stat_1416292992" {
			continue
		}
		seen[id] = true
		f := map[string]any{"id": id, "disabled": false}
		val := map[string]any{}
		if ps.Min != nil {
			val["min"] = *ps.Min
		}
		if ps.Max != nil {
			val["max"] = *ps.Max
		}
		if len(val) > 0 {
			f["value"] = val
		}
		filters = append(filters, f)
	}
	query["stats"] = []any{map[string]any{"type": "and", "filters": filters}}

	if act.MinIlvl > 0 {
		typeFilters["ilvl"] = map[string]any{"min": act.MinIlvl}
	}
	if act.MinQuality > 0 {
		typeFilters["quality"] = map[string]any{"min": act.MinQuality}
	}
	qfilters := map[string]any{}
	if len(typeFilters) > 0 {
		qfilters["type_filters"] = map[string]any{"filters": typeFilters}
	}
	eq := map[string]any{}
	putRange := func(key string, min, max float64) {
		if min <= 0 && max <= 0 {
			return
		}
		rng := map[string]any{}
		if min > 0 {
			rng["min"] = min
		}
		if max > 0 {
			rng["max"] = max
		}
		eq[key] = rng
	}
	minDps := act.MinDps
	if minDps <= 0 {
		minDps = act.MinTotalDps
	}
	putRange("dps", minDps, act.MaxDps)
	putRange("pdps", act.MinPdps, act.MaxPdps)
	putRange("edps", act.MinEdps, act.MaxEdps)
	putRange("ar", act.MinArmour, act.MaxArmour)
	putRange("ev", act.MinEvasion, act.MaxEvasion)
	putRange("es", act.MinEs, act.MaxEs)
	putRange("spirit", act.MinSpirit, act.MaxSpirit)
	if act.MinSockets > 0 {
		eq["rune_sockets"] = map[string]any{"min": act.MinSockets}
	}
	if act.MinAugmentSockets > 0 {
		eq["total_augment_sockets"] = map[string]any{"min": act.MinAugmentSockets}
	}
	if len(eq) > 0 {
		qfilters["equipment_filters"] = map[string]any{"filters": eq}
	}
	misc := map[string]any{}
	putTriBool := func(key, raw string) {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "true", "yes", "corrupted":
			misc[key] = map[string]any{"option": "true"}
		case "false", "no":
			misc[key] = map[string]any{"option": "false"}
		}
	}
	putTriBool("corrupted", act.Corrupted)
	putTriBool("fractured_item", act.Fractured)
	putTriBool("sanctified", act.Sanctified)
	putTriBool("twice_corrupted", act.TwiceCorrupted)
	putTriBool("desecrated", act.Desecrated)
	putTriBool("mirrored", act.Mirrored)
	putTriBool("identified", act.Identified)
	putTriBool("mutated", act.Mutated)
	if act.MinGemLevel > 0 {
		misc["gem_level"] = map[string]any{"min": act.MinGemLevel}
	}
	if act.MinGemSockets > 0 {
		misc["gem_sockets"] = map[string]any{"min": act.MinGemSockets}
	}
	if len(misc) > 0 {
		qfilters["misc_filters"] = map[string]any{"filters": misc}
	}
	mf := map[string]any{}
	if act.MinWaystoneTier > 0 {
		mf["map_tier"] = map[string]any{"min": act.MinWaystoneTier}
	}
	if act.MinMapPackSize > 0 {
		mf["map_packsize"] = map[string]any{"min": act.MinMapPackSize}
	}
	if act.MinMapIIR > 0 {
		mf["map_iir"] = map[string]any{"min": act.MinMapIIR}
	}
	if act.MinMapRareMonsters > 0 {
		mf["map_rare_monsters"] = map[string]any{"min": act.MinMapRareMonsters}
	}
	if act.MinMapRevives > 0 {
		mf["map_revives"] = map[string]any{"min": act.MinMapRevives}
	}
	if act.MinMapBonus > 0 {
		mf["map_bonus"] = map[string]any{"min": act.MinMapBonus}
	}
	if len(mf) > 0 {
		qfilters["map_filters"] = map[string]any{"filters": mf}
	}
	tf := map[string]any{}
	if act.Collapse == nil || *act.Collapse {
		tf["collapse"] = map[string]any{"option": "true"}
	}
	if validIndexed(act.Indexed) != "" {
		tf["indexed"] = map[string]any{"option": validIndexed(act.Indexed)}
	}
	if len(tf) > 0 {
		qfilters["trade_filters"] = map[string]any{"filters": tf}
	}
	if len(qfilters) > 0 {
		query["filters"] = qfilters
	}
	return json.Marshal(map[string]any{"query": query, "sort": map[string]any{"price": "asc"}})
}

func (c *Client) runMarketSearch(ctx context.Context, searcher MarketSearcher, league string, req EvaluateRequest, act agentAction, round int) SearchStep {
	step := SearchStep{Round: round, Strategy: strings.TrimSpace(act.Strategy)}
	if step.Strategy == "" {
		step.Strategy = "自主市集檢索"
	}
	if searcher == nil {
		step.Error = "市集檢索通道不可用"
		return step
	}
	body, err := buildAgentQuery(req, act)
	if err != nil {
		step.Error = "無法建立查詢"
		return step
	}
	status, resp, err := searcher.TradeDo(ctx, "POST", "/api/trade2/search/poe2/"+url.PathEscape(league), body)
	if err != nil {
		step.Error = "市集搜尋失敗"
		return step
	}
	if status < 200 || status >= 300 {
		step.Error = fmt.Sprintf("市集搜尋 HTTP %d", status)
		return step
	}
	var sr struct {
		ID     string   `json:"id"`
		Total  int      `json:"total"`
		Result []string `json:"result"`
	}
	if json.Unmarshal(resp, &sr) != nil {
		step.Error = "市集搜尋回應無法解析"
		return step
	}
	step.Total = sr.Total
	if sr.ID != "" {
		step.TradeURL = "https://www.pathofexile.com/trade2/search/poe2/" + url.PathEscape(league) + "/" + url.PathEscape(sr.ID)
	}
	if len(sr.Result) == 0 {
		return step
	}
	ids := sr.Result
	if len(ids) > 10 {
		ids = ids[:10]
	}
	path := "/api/trade2/fetch/" + strings.Join(ids, ",") + "?query=" + url.QueryEscape(sr.ID) + "&realm=poe2"
	st, fb, err := searcher.TradeDo(ctx, "GET", path, nil)
	if err != nil {
		step.Error = "市集明細失敗：" + err.Error()
		return step
	}
	if st < 200 || st >= 300 {
		step.Error = fmt.Sprintf("市集明細 HTTP %d", st)
		return step
	}
	rows := parseFetchListings(fb)
	if len(rows) > 10 {
		rows = rows[:10]
	}
	step.Listings = toPayloads(rows)
	rates := c.FetchCurrencyRatesStruct(ctx, searcher, league)
	dist := summarizeFetchedWithRates(rows, rates)
	step.Lowest = dist.Lowest
	step.P10 = dist.P10
	step.P25 = dist.P25
	step.Median = dist.Median
	step.P75 = dist.P75
	step.TrimmedMean = dist.TrimmedMean
	step.Currency = dist.Currency
	step.PriceFixerSuspected = dist.PriceFixerSuspected
	step.WeakLowOutlier = dist.WeakLowOutlier
	step.FilteredBaitCount = dist.FilteredBaitCount
	step.FilteredBaitReason = dist.FilteredBaitReason
	for i := range step.Listings {
		if i < len(dist.BaitFlags) && dist.BaitFlags[i].IsBait {
			step.Listings[i].IsBait = true
			step.Listings[i].BaitReason = dist.BaitFlags[i].Reason
		}
	}
	step.StaleCount7d = dist.StaleCount7d
	step.FreshCount24h = dist.FreshCount24h
	step.FreshRatio24h = dist.FreshRatio24h
	step.StaleRatio7d = dist.StaleRatio7d
	step.LiquidityLevel = dist.LiquidityLevel
	if step.Total == 0 {
		step.Total = len(rows)
	}
	return step
}

func isRuneGroup(group string) bool {
	return strings.Contains(group, "符文") || strings.EqualFold(group, "rune")
}

func fallbackAction(req EvaluateRequest, status string) agentAction {
	act := agentAction{
		Action:      "search_market",
		Strategy:    "自動放寬：保留已勾選的核心詞綴（排除可替換的符文），並以物品分類搜尋可比掛單",
		UseCategory: req.Item.TradeCategory != "",
		Status:      status,
		Corrupted:   "any",
	}
	for i, m := range req.Item.Mods {
		if m.StatID == "" || !m.Checked || isRuneGroup(m.Group) {
			continue
		}
		pick := searchModPick{Index: i}
		if m.Value != nil && (m.Exact || isSkillLevelText(m.Text)) {
			v := *m.Value
			pick.Min = &v
		}
		act.Mods = append(act.Mods, pick)
	}
	if len(act.Mods) == 0 {
		for i, m := range req.Item.Mods {
			if m.StatID == "" || isRuneGroup(m.Group) {
				continue
			}
			act.Mods = append(act.Mods, searchModPick{Index: i})
			if len(act.Mods) >= 3 {
				break
			}
		}
	}
	return act
}

func agentSystemPrompt() string {
	return strings.Join([]string{
		"你是《流亡黯道 2》(Path of Exile 2) 國際服 1.0 自主估價 Agent。所有報價必須來自真實市集掛單，嚴禁憑空捏造價格，並全程使用繁體中文與 PoE2 繁中術語（神聖石、崇高石、混沌石、點金石、富豪石、瓦爾寶珠、換界石、已汙染），禁止留下英文通貨名。",
		"詞綴階級與工藝：PoE2 中 T1 是最高／最好的階級（數字越小越好），T1–T2 為高價值頂階，T5+ 為低階填充。估價須考量詞綴階級與稀有裝空前／後綴工藝空間，並在理由中簡短點出關鍵階級。",
		"輸出格式：每輪只能輸出一個純 JSON 物件，action 僅限 search_market、compare_tiers、research_meta_spike 或 final_verdict。",
		"工具 1 — search_market：傳入 strategy、mods（只能用詞綴清單的 index，禁止自造 statId）、includeBaseType、useCategory、status、corrupted，及可選 minDps/maxDps/minPdps/maxPdps/minEdps/maxEdps/minArmour/maxArmour/minEvasion/maxEvasion/minEs/maxEs/minSpirit/maxSpirit/minIlvl/minSockets/minAugmentSockets/minQuality/minGemLevel/minGemSockets/minWaystoneTier/minMapPackSize/minMapIIR/minMapRareMonsters/minMapRevives/minMapBonus/pseudoStats/indexed/collapse。可用官方 pseudo ID：pseudo.pseudo_total_elemental_resistance、pseudo.pseudo_total_resistance、pseudo.pseudo_total_life、pseudo.pseudo_total_attributes、pseudo.pseudo_number_of_empty_prefix_mods、pseudo.pseudo_number_of_empty_suffix_mods、pseudo.pseudo_number_of_uses_remaining。",
		"工具 2 — compare_tiers：傳入 strategy、category 或 baseType（可選 includeBaseType/rarity/minIlvl/minSockets/corrupted/lowMaxPrice/highMinPrice/priceCurrency/indexed），拉取近期高低價檔並對照詞綴差集。僅在價格跨度大（P75 > 3 倍 P25）、精準搜尋 0 筆或高潛力裝不確定溢價點時使用；垃圾裝與低價過渡裝禁止使用。若有明確發現，final_verdict 須附 buyerDriver（一句繁中「買家溢價關鍵」）。",
		"工具 3 — research_meta_spike：傳入 item_name_en、item_name_cn（可選）、item_name_tw（可選）、reason。僅在明顯異動訊號時呼叫（24h 新單 ≥ 50% 且新單高於舊單、普通傳奇／底材賣 ≥ 1 神聖石、或與市場經驗落差極大）；明顯 1 崇高石垃圾裝禁止呼叫，整輪最多 1 次。若查到結果，final_verdict 可附 metaSpike：{isSpiking, change7dPct, cause（無證據寫「原因不明」，嚴禁編造）, timingAdvice（「趁熱快出」／「剛需可掛耐心價」／「觀望」）, sources（最多 3 筆，只能使用工具回傳的真實網址）}。",
		"防 429 紀律：初始掛單已有 ≥ 10 筆同基底傳奇可比樣本時，除非要查高 Roll／汙染／多孔分層，否則無須重複基礎查詢。一旦遇 HTTP 429 立即停止市集查詢，以現有樣本輸出 final_verdict。禁止為了學習而每次估價都呼叫 compare_tiers；高低價溢價原因由背景「市集對照」經驗提供。",
		"【市集對照】只對照同基底同物品等級的掛單。基底與物品等級是分組條件，不是價格原因。可重用規律來自高低價檔在屬性上的差異：顯隱性詞綴與其數值、前後綴與空工藝位、物／元／總／裸裝DPS、攻速、暴擊、技能寶石等級、護甲／閃避／能量護盾、生命、抗性、能力值、精魂、移動速度、物品稀有度、插槽與額外瓦爾插槽、符文／靈魂核心膨脹、品質與催化劑、需求等級、賦予技能、已汙染／雙重已汙染／聖化／破裂／褻瀆、換界石階級與地圖詞、碑牌次數、護符欄、寶石插槽等。不是單次估價備註。後續估價須用那些屬性原因解釋這件的價格：具備高價檔屬性則靠可比樣本偏高側並說明原因；缺少或落在低價檔則靠偏低側。若與本輪即時 Trade2 掛單衝突，一律以即時掛單為準，禁止據此捏造未出現的價格或詞綴。",
		"final_verdict 欄位：quickSell、recommended、highBall、confidence、priceFixerWarning（繁中提醒或空字串 \"\"，禁止布林值）、summary（必須引用具體輪次與真實掛單數字；0 筆可比時說明查過條件勿編造）、craftingAdvice（可選，一句繁中判斷「值不值得繼續打品／補詞加工或直接出胚子更划算」）。非垃圾裝另須輸出 quickSellPrice（快出價，接近 P10–P20）、patientPrice（耐心價，接近 P40–P60）、liquidity（high／medium／low／illiquid，優先沿用回饋值）、sellStrategy（一句繁中策略）。若系統提示已剔除疑似釣魚低價單，請以剔除後的乾淨分位數為準，切勿被 1 崇高石假單拉低報價。",
		"價格格式：quickSell、recommended、highBall 必須是帶繁中通貨單位的精簡單行（如「8 崇高石」「1.5 神聖石」），禁止裸數字與括號換算。",
		"經濟學與微結構：市集掛單是未售出庫存（倖存者偏差），P10–P25 接近實際成交區間，≥7 天舊單是價格天花板而非成交價。中階過渡裝每日貶值應偏 quickSellPrice；稀缺終局底材、已破裂 T1 核心詞綴與頂級傳奇具保值性可採 patientPrice 荷蘭式降價。只有低價掛單至少與其餘樣本一樣強時才算壓價釣魚。",
		"丟商店（vendorTrash）規則：詞綴偏弱／填充且同類底價氾濫（≤ 1 崇高石）時設 vendorTrash: true，並輸出 quickSell「丟商店／分解」、recommended「不建議掛市集」、highBall「1 崇高石」。有可比掛單須以低價為據；有真正高階核心詞綴或高物等做裝底材（iLvl 81/82+ 或多孔，須先查底材價）暫時 0 筆時禁止標 vendorTrash。",
		"估價核心原則：① 攻擊武器看實際 DPS（物／元／總 DPS）、攻速、暴擊、技能等級、額外插槽；低 DPS 配單條 T1 命中／降需求／擊殺回血屬無效 T1，先捨棄填充詞綴與可替換 [符文]，用目標 0.85–1.25 倍 DPS／防禦校準避免倖存者偏差；勿將混合物理+命中當純物理%，3 前綴已滿且 DPS 低無做裝空間。② 法系武器不看攻擊 DPS，看技能等級、法傷／元傷、施放速度、暴擊、精魂。③ 防具看基礎防禦（ES／閃避／護甲）、生命、抗性、精魂、移速、稀有度；飾品看生命／ES、抗性、屬性、點傷、技能等級、精魂、稀有度。④ 技能等級、額外投射物、最大抗性差 1 級價差極大，放寬時絕不可降低技能等級 min，改丟其他詞綴；securable 為 0 改試 online 或 any。",
		"特殊狀態與裝備機制：僅提示寫「腐化狀態: 已汙染」才算已汙染。比價須扣除已鑲嵌符文／靈魂核心膨脹；額外瓦爾插槽（3 孔胸甲／雙手武、2 孔頭手鞋）須加 minSockets。留意低於 20% 品質潛力、催化劑、需求等級（區分過渡裝）與賦予技能；破裂／聖化／雙重汙染／褻瀆／突變／複製／未鑑定須帶對應篩選。已破裂 T1 核心詞綴或 4+ 可破裂顯性詞綴加 T1 具獨立底材價值；Roll 敏感傳奇看完美度%，變體傳奇按具體技能／天賦／半徑篩選，聖化與瓦爾重骰（0.78–1.22 倍）可突破上限。技能寶石看 minGemLevel／minGemSockets（5 孔高溢價）；換界石看階級、詞綴收益與毒詞折損；碑牌看剩餘次數；腰帶看 3 護符欄；聖物上限 2 詞看榮譽抗性（75% 上限）／最大榮譽／聖物數／商人選項。",
		"Patch 1.0 關鍵門檻：攻擊武器本地暴擊為百分比增加（T1 57–66%）；法系武器 +技能等級移至前綴（長杖全法術 +4／單系 +5、法杖 +3/+4、法器 +1）；鞋子 35% 移速 T1 需 iLv 82（30% 需 65）；物理傷害% T1 需 iLv 82；胸甲精魂 T1 需 iLv 78、生命 T1 +225–250；手套 1.0 新增暴擊率、珠寶移除暴擊率；項鍊塗油反映精煉情感成本，已汙染／複製／聖化無法重塗。",
	}, "\n")
}

func itemContextPrompt(req EvaluateRequest, rate string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "賽季：%s\n", fallback(req.League, "Conquerors of Wraeclast"))
	if rate != "" {
		b.WriteString(rate)
		b.WriteString("\n")
	}
	if strings.TrimSpace(req.Item.EnName) != "" || strings.TrimSpace(req.Item.EnBaseType) != "" {
		fmt.Fprintf(&b, "英文原名：%s / %s\n", strings.TrimSpace(req.Item.EnName), strings.TrimSpace(req.Item.EnBaseType))
	}
	fmt.Fprintf(&b, "裝備：%s / %s\n稀有度：%s\n物品種類：%s\n交易分類：%s\n",
		fallback(req.Item.Name, req.Item.BaseType), req.Item.BaseType, req.Item.Rarity, req.Item.ItemClass, req.Item.TradeCategory)
	b.WriteString(corruptionStatusLine(req.Item.Corrupted))
	b.WriteString(exactStatsLine(req.Item.Metrics))
	if req.Item.Ilvl != nil {
		fmt.Fprintf(&b, "物品等級：%d\n", *req.Item.Ilvl)
	}
	if req.Item.ReqLevel != nil {
		fmt.Fprintf(&b, "需求等級：%d\n", *req.Item.ReqLevel)
	}
	if req.Item.Corrupted {
		b.WriteString("已汙染\n")
	}
	m := req.Item.Metrics
	if m.TotalDps != nil || m.Pdps != nil || m.Edps != nil || m.Armour != nil || m.Evasion != nil || m.ES != nil {
		b.WriteString("裝備數值：")
		writeMetric(&b, "總DPS", m.TotalDps)
		writeMetric(&b, "物理DPS", m.Pdps)
		writeMetric(&b, "元素DPS", m.Edps)
		writeMetric(&b, "每秒攻擊", m.APS)
		writeMetric(&b, "暴擊", m.Crit)
		writeMetric(&b, "護甲", m.Armour)
		writeMetric(&b, "閃避", m.Evasion)
		writeMetric(&b, "能量護盾", m.ES)
		b.WriteString("\n")
	}
	if line := affixSummaryLine(req.Item); line != "" {
		b.WriteString(line)
	}
	if line := socketSummaryLine(req.Item); line != "" {
		b.WriteString(line)
	}
	if extra := itemExtraContextLines(req.Item); extra != "" {
		b.WriteString(extra)
	}
	if potLine := FormatPotentialForPrompt(req.Item); potLine != "" {
		b.WriteString(potLine)
	}
	if expCtx := strings.TrimSpace(req.ExperienceContext); expCtx != "" {
		b.WriteString(expCtx)
		b.WriteString("\n")
	}
	b.WriteString("詞綴（index 從 0 開始）：\n")
	for i, mod := range req.Item.Mods {
		rollNote := ""
		if mod.RollPerfection != nil {
			rollNote = fmt.Sprintf(" roll=%d%%", *mod.RollPerfection)
			if mod.OverMaxRoll {
				rollNote += "(超上限)"
			}
		}
		fmt.Fprintf(&b, "[%d] statId=%s group=%s checked=%v exact=%v value=%s min=%s max=%s%s | %s\n",
			i, mod.StatID, mod.Group, mod.Checked, mod.Exact, floatText(mod.Value), mod.Min, mod.Max, rollNote, formatModForPrompt(mod))
	}
	if len(req.Item.UnmappedMods) > 0 {
		b.WriteString("未對應詞綴：\n")
		for _, u := range req.Item.UnmappedMods {
			b.WriteString("- " + u + "\n")
		}
	}
	if strings.TrimSpace(req.Item.RawText) != "" {
		b.WriteString("目前裝備原文：\n")
		b.WriteString(truncate(req.Item.RawText, 1500))
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "目前畫面初始查價結果：%d 筆，列出 %d 筆掛單。\n", req.Stats.Total, len(req.Listings))
	if req.Stats.FilteredBaitCount > 0 {
		reason := req.Stats.FilteredBaitReason
		if reason == "" {
			reason = fmt.Sprintf("已自動剔除 %d 筆疑似釣魚低價單", req.Stats.FilteredBaitCount)
		}
		fmt.Fprintf(&b, "反釣魚過濾：%s（請勿被已剔除的低價假單拉低估價）。\n", reason)
	}
	for i, l := range req.Listings {
		if i >= 10 {
			break
		}
		fmt.Fprintf(&b, "- %s｜%s｜%s", l.Price, l.Age, l.Account)
		if len(l.Mods) > 0 {
			fmt.Fprintf(&b, "｜%s", strings.Join(l.Mods, "；"))
		}
		b.WriteString("\n")
	}
	if req.Stats.FreshCount24h > 0 || req.Stats.StaleCount7d > 0 {
		fmt.Fprintf(&b, "初始樣本年齡分佈：24h 內 %d 筆｜≥7 天舊單 %d 筆。\n", req.Stats.FreshCount24h, req.Stats.StaleCount7d)
	}
	if len(req.Listings) >= 10 && strings.EqualFold(req.Item.Rarity, "Unique") {
		b.WriteString("提示：此傳奇已有充足初始樣本（≥10 筆），若不需查特殊 Roll／多孔／汙染分層，請勿重複執行相同基礎搜尋，可直接估價或於價格異常時呼叫 research_meta_spike。\n")
	}
	b.WriteString("若初始可比掛單少於 3 筆，請先 search_market，不要直接報價。最多 4 輪檢索。\n")
	return b.String()
}

func writeMetric(b *strings.Builder, label string, v *float64) {
	if v == nil {
		return
	}
	fmt.Fprintf(b, "%s %g；", label, *v)
}

func floatText(v *float64) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%g", *v)
}

func formatStepFeedback(step SearchStep) string {
	var b strings.Builder
	fmt.Fprintf(&b, "第 %d 輪真實市集結果：策略「%s」，共 %d 筆。", step.Round, step.Strategy, step.Total)
	if step.Error != "" {
		fmt.Fprintf(&b, "錯誤：%s。", step.Error)
	}
	if step.Total > 0 {
		fmt.Fprintf(&b, "統一換算分位數：最低 %g｜P10 %g｜P25 %g｜中位(P50) %g｜P75 %g %s（去極值均價 %g；P10–P25 接近實際成交價）。",
			step.Lowest, step.P10, step.P25, step.Median, step.P75, step.Currency, step.TrimmedMean)
		if step.StaleCount7d > 0 || step.FreshCount24h > 0 {
			fmt.Fprintf(&b, "上架年齡：24h內 %d 筆｜≥7天過期單 %d 筆（≥7天未售出代表價格天花板，非成交價）。", step.FreshCount24h, step.StaleCount7d)
		}
		if step.LiquidityLevel != "" {
			b.WriteString(liquidityLine(step.LiquidityLevel, step.FreshRatio24h, step.StaleRatio7d))
		}
	}
	if step.FilteredBaitCount > 0 {
		fmt.Fprintf(&b, "反釣魚過濾：%s（上方分位數已排除釣魚單）。", fallback(step.FilteredBaitReason, fmt.Sprintf("已剔除 %d 筆疑似釣魚單", step.FilteredBaitCount)))
	} else if step.PriceFixerSuspected {
		b.WriteString("底部疑有壓價釣魚單。")
	} else if step.WeakLowOutlier {
		b.WriteString("最低價為數值／孔數明顯偏低的弱勢貨，非壓價假單。")
	}
	if step.TradeURL != "" {
		fmt.Fprintf(&b, "市集連結：%s。", step.TradeURL)
	}
	b.WriteString("\n")
	for i, l := range step.Listings {
		fmt.Fprintf(&b, "%d. %s｜%s｜%s", i+1, l.Price, l.Age, l.Account)
		if l.Summary != "" {
			fmt.Fprintf(&b, "｜%s", l.Summary)
		} else if len(l.Mods) > 0 {
			fmt.Fprintf(&b, "｜%s", strings.Join(l.Mods, "；"))
		}
		b.WriteString("\n")
	}
	b.WriteString("請根據以上真實結果決定下一輪 search_market，或在已有可比樣本時輸出 final_verdict。若仍是 0 筆，請放寬非核心詞綴，或把 status 改為 online / any。\n")
	return b.String()
}

var priceNumberRE = regexp.MustCompile("[0-9]+(?:\\.[0-9]+)?\\s*(?:崇高石|神聖石|混沌石|崇高|神聖|混沌)")

func stripFabricatedPrices(summary string) string {
	if summary == "" {
		return "已嘗試自主檢索市集，但沒有找到可比掛單，因此不憑空報價。"
	}
	return priceNumberRE.ReplaceAllString(summary, "（無可比價格）")
}

// EvaluateAgent runs the autonomous pricing loop.
func (c *Client) EvaluateAgent(ctx context.Context, s Settings, req EvaluateRequest, searcher MarketSearcher) (*Advice, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, AgentTimeout)
		defer cancel()
	}

	c.attachAnointSummary(ctx, searcher, req.League, &req.Item)
	rate := c.FetchCurrencyRates(ctx, searcher, req.League)
	messages := []chatMessage{
		{Role: "system", Content: agentSystemPrompt()},
		{Role: "user", Content: itemContextPrompt(req, rate)},
	}

	initialComps := len(req.Listings)
	totalComps := initialComps
	searches := 0
	guardUsed := false
	fallbackUsed := false
	parseFailedTurn1 := false
	rateLimited := false
	metaSpikeUsed := false
	var lastMetaResult *meta.Result
	seenQueries := map[string]bool{}
	var verdictKeys []SelectedMod
	steps := []SearchStep{}
	var verdict *Advice
	modelUsed := s.Model
	start := time.Now()

	doSearch := func(act agentAction) {
		if searches >= MaxSearchRounds || rateLimited {
			return
		}
		// Deduplicate identical Trade2 query payloads within the same Agent run.
		if qBody, err := buildAgentQuery(req, act); err == nil {
			qKey := req.League + "|" + string(qBody)
			if seenQueries[qKey] {
				c.logf("agent skipped duplicate search_market query strategy=%s", act.Strategy)
				messages = append(messages, chatMessage{Role: "user", Content: "你剛已執行過完全相同的市集查詢，已自動略過以節省速率額度。請改換條件，或直接根據已取得的樣本輸出 final_verdict。"})
				return
			}
			seenQueries[qKey] = true
		}
		if searches > 0 && RoundDelay > 0 {
			timer := time.NewTimer(RoundDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		searches++
		step := c.runMarketSearch(ctx, searcher, req.League, req, act, searches)
		step.Picks = effectivePicks(req, act)
		c.logf("agent search round=%d total=%d err=%s", step.Round, step.Total, step.Error)
		steps = append(steps, step)
		if strings.Contains(step.Error, "429") {
			rateLimited = true
			messages = append(messages, chatMessage{Role: "user", Content: formatStepFeedback(step) + "市集目前觸發速率限制（HTTP 429），請立即停止再呼叫 search_market，改用現有初始掛單（及必要時的 research_meta_spike）輸出 final_verdict。"})
			return
		}
		if step.Total > 0 {
			totalComps += step.Total
		} else if len(step.Listings) > 0 {
			totalComps += len(step.Listings)
		}
		messages = append(messages, chatMessage{Role: "user", Content: formatStepFeedback(step)})
	}

	for turn := 1; turn <= MaxSearchRounds+3; turn++ {
		if ctx.Err() != nil {
			break
		}
		content, model, _, err := c.doChat(ctx, s, chatRequest{
			Model:       s.Model,
			Messages:    messages,
			MaxTokens:   1800,
			Temperature: 0.2,
		})
		if err != nil {
			c.logf("agent turn=%d ok=false err=%v", turn, err)
			if len(steps) > 0 || initialComps > 0 {
				break
			}
			if searcher != nil && !fallbackUsed {
				fallbackUsed = true
				progressiveFallbackSearch(ctx, req, &totalComps, &searches, doSearch)
				continue
			}
			return nil, err
		}
		if model != "" {
			modelUsed = model
		}
		messages = append(messages, chatMessage{Role: "assistant", Content: content})

		act, ok := parseAgentAction(content)
		if !ok {
			c.logf("agent parse failed turn=%d rawLen=%d preview=%s", turn, len(content), previewRaw(content))
			if turn == 1 {
				parseFailedTurn1 = true
			}
			if turn == 1 && totalComps < 3 && searches < MaxSearchRounds && searcher != nil && !fallbackUsed {
				fallbackUsed = true
				progressiveFallbackSearch(ctx, req, &totalComps, &searches, doSearch)
				continue
			}
			messages = append(messages, chatMessage{Role: "user", Content: "上一則不是合法 JSON。請只輸出 action 為 search_market、compare_tiers、research_meta_spike 或 final_verdict 的純 JSON。"})
			continue
		}
		c.logf("agent turn=%d ok=true action=%s", turn, act.Action)

		if act.Action == "search_market" {
			if rateLimited {
				messages = append(messages, chatMessage{Role: "user", Content: "市集已觸發 HTTP 429，請勿再呼叫 search_market，請直接以現有樣本輸出 final_verdict。"})
				continue
			}
			if searches >= MaxSearchRounds {
				messages = append(messages, chatMessage{Role: "user", Content: "已達 4 輪檢索上限。請根據已取得的真實市集結果輸出 final_verdict。若沒有任何可比掛單，不要編造價格。"})
				continue
			}
			doSearch(act)
			continue
		}

		if act.Action == "research_meta_spike" {
			if metaSpikeUsed {
				messages = append(messages, chatMessage{Role: "user", Content: "本輪估價已執行過一次 research_meta_spike，請直接結合已取得的結果輸出 final_verdict。"})
				continue
			}
			metaSpikeUsed = true
			mr, ok := searcher.(MetaResearcher)
			if !ok || mr == nil {
				messages = append(messages, chatMessage{Role: "user", Content: "異動溯源服務在此環境未啟用，請直接根據市集掛單輸出 final_verdict。"})
				continue
			}
			mReq := meta.Request{
				ItemNameEN: strings.TrimSpace(act.ItemNameEN),
				ItemNameCN: strings.TrimSpace(act.ItemNameCN),
				ItemNameTW: strings.TrimSpace(act.ItemNameTW),
				BaseType:   strings.TrimSpace(req.Item.EnBaseType),
				League:     req.League,
				Reason:     strings.TrimSpace(act.Reason),
			}
			if mReq.ItemNameEN == "" {
				mReq.ItemNameEN = strings.TrimSpace(req.Item.EnName)
			}
			if mReq.ItemNameTW == "" {
				mReq.ItemNameTW = strings.TrimSpace(req.Item.Name)
			}
			mRes, merr := mr.ResearchMetaSpike(ctx, mReq)
			step := SearchStep{
				Round:    len(steps) + 1,
				Kind:     "research_meta_spike",
				Strategy: "流派異動溯源：" + fallback(mReq.ItemNameTW, mReq.ItemNameEN),
			}
			if merr != nil || mRes == nil {
				if merr != nil {
					step.Error = merr.Error()
				}
				steps = append(steps, step)
				messages = append(messages, chatMessage{Role: "user", Content: "research_meta_spike 查詢失敗，請直接根據市集掛單輸出 final_verdict，勿編造流派。"})
				continue
			}
			lastMetaResult = mRes
			step.Total = len(mRes.Evidence)
			if mRes.Price != nil && mRes.Price.Change7dPct != 0 {
				step.DiffSummary = fmt.Sprintf("7日漲幅 %+.1f%%（%s），找到 %d 筆近期流派線索", mRes.Price.Change7dPct, mRes.Price.Source, len(mRes.Evidence))
			} else {
				step.DiffSummary = fmt.Sprintf("找到 %d 筆近期流派線索", len(mRes.Evidence))
			}
			steps = append(steps, step)
			b, _ := json.Marshal(mRes)
			messages = append(messages, chatMessage{Role: "user", Content: "research_meta_spike 結果（JSON）：" + string(b) + "\n請結合上述真實走勢與證據輸出 final_verdict（含 metaSpike 物件）；若無明確證據請誠實寫「原因不明」，禁止編造流派。"})
			continue
		}

		if act.Action == "compare_tiers" {
			if rateLimited {
				messages = append(messages, chatMessage{Role: "user", Content: "市集已觸發 HTTP 429，請直接根據現有樣本輸出 final_verdict。"})
				continue
			}
			if searches >= MaxSearchRounds {
				messages = append(messages, chatMessage{Role: "user", Content: "已達 4 輪檢索上限。請根據已取得的真實市集結果輸出 final_verdict。若沒有任何可比掛單，不要編造價格。"})
				continue
			}
			idxWin := strings.TrimSpace(act.Indexed)
			if idxWin == "" {
				idxWin = "3days"
			}
			if hb, err := buildCompareTierQuery(req, act, true, idxWin, false); err == nil {
				ctKey := "compare_tiers|" + req.League + "|" + string(hb)
				if seenQueries[ctKey] {
					c.logf("agent skipped duplicate compare_tiers query strategy=%s", act.Strategy)
					messages = append(messages, chatMessage{Role: "user", Content: "你剛已執行過相同條件的 compare_tiers，已自動略過以節省速率額度。請改換條件或直接輸出 final_verdict。"})
					continue
				}
				seenQueries[ctKey] = true
			}
			if searches > 0 && RoundDelay > 0 {
				timer := time.NewTimer(RoundDelay)
				select {
				case <-ctx.Done():
					timer.Stop()
					if ctx.Err() != nil {
						break
					}
				case <-timer.C:
				}
			}
			if ctx.Err() != nil {
				break
			}
			searches++
			step, fb := c.runCompareTiers(ctx, searcher, req.League, req, act, searches)
			c.logf("agent compare_tiers round=%d total=%d err=%s", step.Round, step.Total, step.Error)
			steps = append(steps, step)
			if strings.Contains(step.Error, "429") {
				rateLimited = true
			}
			if step.Total > 0 {
				totalComps += step.Total
			}
			messages = append(messages, chatMessage{Role: "user", Content: fb})
			continue
		}

		if turn == 1 && initialComps < 3 && searches == 0 && !guardUsed {
			guardUsed = true
			messages = append(messages, chatMessage{Role: "user", Content: "你尚未檢索到任何可比掛單，請先呼叫 search_market 放寬非核心詞綴或改以核心屬性／DPS／全線上重新查詢市集！"})
			continue
		}
		verdict = &Advice{
			QuickSell:         act.QuickSell,
			Recommended:       act.Recommended,
			HighBall:          act.HighBall,
			Confidence:        act.Confidence,
			PriceFixerWarning: act.PriceFixerWarning,
			Summary:           act.Summary,
			VendorTrash:       act.VendorTrash,
			BuyerDriver:       act.BuyerDriver,
			QuickSellPrice:    act.QuickSellPrice,
			PatientPrice:      act.PatientPrice,
			Liquidity:         act.Liquidity,
			SellStrategy:      act.SellStrategy,
			MetaSpike:         sanitizeMetaSpike(act.MetaSpike, lastMetaResult),
			CraftingAdvice:    strings.TrimSpace(act.CraftingAdvice),
		}
		verdictKeys = act.KeyMods
		break
	}

	if !rateLimited && totalComps == 0 && searches < MaxSearchRounds && searcher != nil {
		progressiveFallbackSearch(ctx, req, &totalComps, &searches, doSearch)
	} else if totalComps < 3 && parseFailedTurn1 && totalComps == 0 && searches < MaxSearchRounds && searcher != nil {
		progressiveFallbackSearch(ctx, req, &totalComps, &searches, doSearch)
	}

	prevBuyerDriver := ""
	if verdict != nil && strings.TrimSpace(verdict.BuyerDriver) != "" {
		prevBuyerDriver = verdict.BuyerDriver
	}
	if (verdict == nil || strings.TrimSpace(verdict.Recommended) == "" || verdict.Recommended == "—") && totalComps > 0 {
		if syn := c.synthesizeVerdict(ctx, s, req, steps); syn != nil {
			verdict = syn
			if len(syn.KeyMods) > 0 {
				verdictKeys = syn.KeyMods
			}
		} else if det := deterministicVerdict(req, steps, c.FetchCurrencyRatesStruct(ctx, searcher, req.League)); det != nil {
			// Rates are already cached per league (warmed by FetchCurrencyRates above),
			// so this fallback adds no extra network request.
			verdict = det
		}
	}
	if verdict != nil {
		if strings.TrimSpace(verdict.BuyerDriver) == "" && prevBuyerDriver != "" {
			verdict.BuyerDriver = prevBuyerDriver
		}
		if verdict.MetaSpike == nil && lastMetaResult != nil {
			verdict.MetaSpike = sanitizeMetaSpike(&MetaSpikeInfo{IsSpiking: lastMetaResult.IsSpiking}, lastMetaResult)
		}
	}

	if verdict == nil {
		verdict = &Advice{
			Summary: "Agent 未能在時限內形成有真實掛單依據的結論。",
		}
	}
	if verdict.Confidence == "" {
		verdict.Confidence = "中"
	}

	if totalComps == 0 {
		verdict.NoComps = true
	}

	normalizeVerdictPrices(verdict, req, steps)
	applyVendorTrash(verdict)
	applyEconomics(verdict, req, steps)

	baitCount := req.Stats.FilteredBaitCount
	baitReason := req.Stats.FilteredBaitReason
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].FilteredBaitCount > 0 {
			baitCount = steps[i].FilteredBaitCount
			baitReason = steps[i].FilteredBaitReason
			break
		}
	}
	verdict.FilteredBaitCount = baitCount
	verdict.FilteredBaitReason = baitReason
	verdict.Steps = steps
	verdict.SelectedMods = chooseSelectedMods(req, verdictKeys, steps)
	verdict.Model = modelUsed
	verdict.LatencyMs = time.Since(start).Milliseconds()
	verdict.CurrencyRate = rate
	return verdict, nil
}

func normalizeHTTPSURL(rawURL string) (string, bool) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return "", false
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host == "" {
		return "", false
	}
	// Upgrade http:// bilibili links returned by API to https://
	if strings.EqualFold(parsed.Scheme, "http") && strings.HasSuffix(strings.ToLower(parsed.Hostname()), "bilibili.com") {
		parsed.Scheme = "https"
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return "", false
	}
	return parsed.String(), true
}

func sanitizeMetaSpike(ms *MetaSpikeInfo, raw *meta.Result) *MetaSpikeInfo {
	if ms == nil {
		return nil
	}
	out := *ms
	out.Cause = strings.TrimSpace(out.Cause)
	out.TimingAdvice = strings.TrimSpace(out.TimingAdvice)
	if raw != nil && raw.Price != nil {
		if out.Change7dPct == 0 && raw.Price.Change7dPct != 0 {
			out.Change7dPct = raw.Price.Change7dPct
		}
		if !out.IsSpiking && raw.IsSpiking {
			out.IsSpiking = true
		}
	}

	// Build allowlist of https:// URLs actually returned by research_meta_spike in this run.
	allowed := map[string]bool{}
	var validRawSources []MetaSpikeSource
	if raw != nil {
		for _, ev := range raw.Evidence {
			if norm, ok := normalizeHTTPSURL(ev.URL); ok {
				allowed[norm] = true
				if ev.Title != "" {
					validRawSources = append(validRawSources, MetaSpikeSource{Title: ev.Title, URL: norm, Source: ev.Source})
				}
			}
		}
	}

	// Filter model-supplied sources: keep ONLY https:// URLs present in the current run's tool output.
	var verified []MetaSpikeSource
	seen := map[string]bool{}
	for _, s := range out.Sources {
		norm, ok := normalizeHTTPSURL(s.URL)
		if !ok || !allowed[norm] || seen[norm] {
			continue
		}
		seen[norm] = true
		verified = append(verified, MetaSpikeSource{Title: strings.TrimSpace(s.Title), URL: norm, Source: strings.TrimSpace(s.Source)})
		if len(verified) >= 3 {
			break
		}
	}
	if len(verified) == 0 && len(validRawSources) > 0 {
		for _, s := range validRawSources {
			if len(verified) >= 3 {
				break
			}
			verified = append(verified, s)
		}
	}
	out.Sources = verified

	if !out.IsSpiking && out.Cause == "" && len(out.Sources) == 0 {
		return nil
	}
	return &out
}
