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
	"sync"
	"time"

	"poe2-price-checker/internal/meta"
)

// RoundDelay is the polite pause between autonomous market-search rounds.
var RoundDelay = 450 * time.Millisecond

const (
	MaxSearchRounds = 4
	AgentTimeout    = 75 * time.Second
	currencyTTL     = 10 * time.Minute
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
	Action            string          `json:"action"`
	Strategy          string          `json:"strategy"`
	Mods              []searchModPick `json:"mods"`
	IncludeBaseType   bool            `json:"includeBaseType"`
	UseCategory       bool            `json:"useCategory"`
	Status            string          `json:"status"`
	Corrupted         string          `json:"corrupted"`
	MinTotalDps       float64         `json:"minTotalDps"`
	MinPdps           float64         `json:"minPdps"`
	MinEdps           float64         `json:"minEdps"`
	MinArmour         float64         `json:"minArmour"`
	MinEvasion        float64         `json:"minEvasion"`
	MinEs             float64         `json:"minEs"`
	MinIlvl           float64         `json:"minIlvl"`
	MinSockets        int             `json:"minSockets"`
	MinDps            float64         `json:"minDps"`
	MaxDps            float64         `json:"maxDps"`
	MaxPdps           float64         `json:"maxPdps"`
	MaxEdps           float64         `json:"maxEdps"`
	MaxArmour         float64         `json:"maxArmour"`
	MaxEvasion        float64         `json:"maxEvasion"`
	MaxEs             float64         `json:"maxEs"`
	MinSpirit         float64         `json:"minSpirit"`
	MaxSpirit         float64         `json:"maxSpirit"`
	UseType           bool             `json:"useType"`
	MinQuality        float64          `json:"minQuality"`
	MinAugmentSockets int              `json:"minAugmentSockets"`
	Fractured         string           `json:"fractured"`
	Sanctified        string           `json:"sanctified"`
	TwiceCorrupted    string           `json:"twiceCorrupted"`
	Desecrated        string           `json:"desecrated"`
	Mirrored          string           `json:"mirrored"`
	Identified        string           `json:"identified"`
	Mutated           string           `json:"mutated"`
	MinGemLevel       int              `json:"minGemLevel"`
	MinGemSockets     int              `json:"minGemSockets"`
	MinWaystoneTier   int              `json:"minWaystoneTier"`
	MinMapPackSize    int              `json:"minMapPackSize"`
	MinMapIIR         int              `json:"minMapIIR"`
	MinMapRareMonsters int             `json:"minMapRareMonsters"`
	MinMapRevives     int              `json:"minMapRevives"`
	MinMapBonus       int              `json:"minMapBonus"`
	PseudoStats       []pseudoStatPick `json:"pseudoStats"`
	Collapse          *bool            `json:"collapse"`
	Indexed           string           `json:"indexed"`
	Category          string           `json:"category"`
	BaseType          string           `json:"baseType"`
	Rarity            string           `json:"rarity"`
	LowMaxPrice       *float64         `json:"lowMaxPrice"`
	HighMinPrice      *float64         `json:"highMinPrice"`
	PriceCurrency     string           `json:"priceCurrency"`
	BuyerDriver       string           `json:"buyerDriver"`
	QuickSellPrice    string           `json:"quickSellPrice"`
	PatientPrice      string           `json:"patientPrice"`
	Liquidity         string           `json:"liquidity"`
	SellStrategy      string           `json:"sellStrategy"`
	QuickSell         string           `json:"quickSell"`
	Recommended       string          `json:"recommended"`
	HighBall          string          `json:"highBall"`
	Confidence        string          `json:"confidence"`
	PriceFixerWarning string          `json:"priceFixerWarning"`
	Summary           string          `json:"summary"`
	KeyMods           []SelectedMod   `json:"-"`
	VendorTrash       bool            `json:"vendorTrash,omitempty"`
	ItemNameEN        string          `json:"item_name_en,omitempty"`
	ItemNameCN        string          `json:"item_name_cn,omitempty"`
	ItemNameTW        string          `json:"item_name_tw,omitempty"`
	Reason            string          `json:"reason,omitempty"`
	MetaSpike         *MetaSpikeInfo  `json:"metaSpike,omitempty"`
}

type currencyCacheEntry struct {
	text  string
	rates CurrencyRates
	at    time.Time
}

var (
	currencyMu    sync.Mutex
	currencyCache = map[string]currencyCacheEntry{}
)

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
	"jewel": true,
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
	Amount   float64
	Currency string
	Indexed  string
	Account  string
	Online   bool
	Instant  bool
	Mods      []string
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
}

func modLineText(line any) string {
	switch v := line.(type) {
	case string:
		return v
	case map[string]any:
		if d, ok := v["description"].(string); ok {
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
				ExplicitMods   []any          `json:"explicitMods"`
				ImplicitMods   []any          `json:"implicitMods"`
				RuneMods       []any          `json:"runeMods"`
				FracturedMods  []any          `json:"fracturedMods"`
				DesecratedMods []any          `json:"desecratedMods"`
				EnchantMods    []any          `json:"enchantMods"`
				Ilvl           int            `json:"ilvl"`
				Corrupted      bool           `json:"corrupted"`
				Sockets        []any          `json:"sockets"`
				Extended       map[string]any `json:"extended"`
				Properties     []struct {
					Name   string `json:"name"`
					Values [][]any `json:"values"`
				} `json:"properties"`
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
		for _, arr := range [][]any{r.Item.ExplicitMods, r.Item.ImplicitMods, r.Item.RuneMods, r.Item.FracturedMods, r.Item.DesecratedMods, r.Item.EnchantMods} {
			for _, line := range arr {
				if t := modLineText(line); t != "" {
					mods = append(mods, t)
				}
			}
		}
		if len(mods) > 5 {
			mods = mods[:5]
		}
		row := fetchedListing{
			Amount:    r.Listing.Price.Amount,
			Currency:  r.Listing.Price.Currency,
			Indexed:   r.Listing.Indexed,
			Account:   acc,
			Online:    r.Listing.Account.Online != nil,
			Instant:   r.Listing.Fee != nil || r.Listing.Method == "psapi" || r.Listing.Price.Type == "~b/o",
			Mods:      mods,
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
		row.Summary = formatSampleSummary(row)
		out = append(out, row)
	}
	return out
}

func toPayloads(rows []fetchedListing) []ListingPayload {
	out := make([]ListingPayload, 0, len(rows))
	for _, r := range rows {
		name := currencyTW(r.Currency)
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
			Summary:  r.Summary,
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

func fetchPairRate(ctx context.Context, searcher MarketSearcher, league, itemType, priceCurrency string) float64 {
	payload := map[string]any{
		"query": map[string]any{
			"status": map[string]any{"option": "online"},
			"type":   itemType,
			"filters": map[string]any{
				"trade_filters": map[string]any{
					"filters": map[string]any{
						"price": map[string]any{"option": priceCurrency},
					},
				},
			},
		},
		"sort": map[string]any{"price": "asc"},
	}
	body, _ := json.Marshal(payload)
	status, resp, err := searcher.TradeDo(ctx, "POST", "/api/trade2/search/poe2/"+url.PathEscape(league), body)
	if err != nil || status < 200 || status >= 300 {
		return 0
	}
	var sr struct {
		ID     string   `json:"id"`
		Result []string `json:"result"`
	}
	if json.Unmarshal(resp, &sr) != nil || len(sr.Result) == 0 {
		return 0
	}
	ids := sr.Result
	if len(ids) > 10 {
		ids = ids[:10]
	}
	path := "/api/trade2/fetch/" + strings.Join(ids, ",") + "?query=" + url.QueryEscape(sr.ID) + "&realm=poe2"
	st, fb, err := searcher.TradeDo(ctx, "GET", path, nil)
	if err != nil || st < 200 || st >= 300 {
		return 0
	}
	rows := parseFetchListings(fb)
	vals := []float64{}
	for _, r := range rows {
		if r.Amount > 0 && (r.Currency == priceCurrency || r.Currency == "") {
			vals = append(vals, r.Amount)
		}
	}
	if len(vals) == 0 {
		return 0
	}
	return medianFloat(vals)
}

func fetchDivineRate(ctx context.Context, searcher MarketSearcher, league string) string {
	divEx := fetchPairRate(ctx, searcher, league, "Divine Orb", "exalted")
	divChaos := fetchPairRate(ctx, searcher, league, "Divine Orb", "chaos")
	chaosEx := fetchPairRate(ctx, searcher, league, "Chaos Orb", "exalted")
	parts := []string{}
	if divEx > 0 {
		parts = append(parts, fmt.Sprintf("1 神聖石 ≈ %g 崇高石", divEx))
	}
	if divChaos > 0 {
		parts = append(parts, fmt.Sprintf("1 神聖石 ≈ %g 混沌石", divChaos))
	}
	if chaosEx > 0 {
		parts = append(parts, fmt.Sprintf("1 混沌石 ≈ %g 崇高石", chaosEx))
	}
	if len(parts) == 0 {
		return ""
	}
	return "當前賽季即時匯率：" + strings.Join(parts, " ｜ ")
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
	if err != nil || st < 200 || st >= 300 {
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
		"你是《流亡黯道 2》(Path of Exile 2) 國際服 1.0 的自主估價 Agent。你必須根據真實市集掛單報價，禁止憑空捏造價格。",
		"詞綴階級：在 PoE2 中 T1 是最高／最好的階級（數字越小越好）。T1–T2 是高價值頂階，T5 以上是低階填充。估價與 vendorTrash 判斷要考慮詞綴階級，以及稀有裝備的空前綴／空後綴工藝空間，並在繁體中文理由中簡短點出關鍵階級。",
		"每一輪你只能輸出一個純 JSON 物件，action 只能是 search_market、compare_tiers、research_meta_spike 或 final_verdict。",
		"research_meta_spike（流派異動溯源工具）：可傳入 item_name_en（英文名）、item_name_cn（簡中名，可選）、item_name_tw（繁中名，可選）、reason（為何懷疑異動）。僅在出現明顯異動訊號時才呼叫（例如 24h 新單佔比 ≥ 50% 且新單價高於舊單、看似普通傳奇或底材卻賣 ≥ 1 神聖石、或與市場經驗落差極大）；明顯 1 崇高石垃圾裝禁止呼叫，整輪估價最多呼叫 1 次。",
		"若透過 research_meta_spike 查到異動資訊，final_verdict 可附加 metaSpike 物件：{isSpiking(bool), change7dPct(數值), cause(簡短繁中說明哪個流派或影片帶動；查無證據請寫「原因不明」，嚴禁編造), timingAdvice(只能是「趁熱快出」／「剛需可掛耐心價」／「觀望」), sources(最多 3 筆 {title, url, source})}。",
		"防重複與防 429 紀律：若初始掛單已有 ≥ 10 筆同基底傳奇可比樣本，除非要驗證特定高 Roll／汙染／多孔分層，否則無須重複執行相同的基礎 search_market，可直接根據初始樣本報價（或必要時呼叫 research_meta_spike）。若市集回傳 HTTP 429，請立即停止再呼叫 search_market，改以現有初始樣本與 research_meta_spike 輸出 final_verdict。",
		"compare_tiers（高低價逆向歸因工具）：可傳入 strategy、category 或 baseType（可選 includeBaseType、rarity、minIlvl、minSockets、corrupted、lowMaxPrice、highMinPrice、priceCurrency、indexed）。它會同時拉取近期（3天內，自動折疊賣家）高價檔與低價檔掛單，並計算詞綴出現率差集，幫你逆向分析買家目前到底在為哪些詞綴組合付溢價。",
		"何時使用 compare_tiers：當初始查價或 search_market 出現價格跨度極大（例如 P75 > 3 倍 P25）、精準搜尋 0 筆、或遇到高潛力稀有裝／底材／傳奇但不確定當下熱門溢價點時，呼叫 compare_tiers 做逆向歸因。遇到明顯垃圾裝或低價過渡裝時禁止呼叫 compare_tiers，以保持查價速度。",
		"凡是透過 compare_tiers 或逆向對照看出明確溢價因子時，final_verdict 請額外輸出 buyerDriver（一句簡潔繁體中文「買家溢價關鍵」，例如「高價檔 80% 同時具備 +4 攻擊技能與 35% 移速」），並在 summary 中呼應。",
		"search_market 必須包含 strategy、mods（使用詞綴 index）、includeBaseType、useCategory、status、corrupted，以及可選的 minTotalDps、minPdps、minEdps、minArmour、minEvasion、minEs、minIlvl、minSockets。",
		"符文插槽：在 PoE2 中，額外符文插槽會明顯提高價值，尤其是瓦爾汙染多出的 1 孔，例如 3 孔胸甲或雙手武器，以及 2 孔頭盔、手套、靴子。當插槽數會實質影響價格時，search_market 應加上 minSockets。",
		"mods.index 必須是裝備詞綴清單中的編號，禁止自行編造 statId。",
		"final_verdict 必須包含 quickSell、recommended、highBall、confidence、priceFixerWarning、summary。",
		"經濟學雙價：非垃圾裝的 final_verdict 還必須輸出 quickSellPrice（快出價，接近 P10–P20，用於快速變現）、patientPrice（耐心價，接近 P40–P60，可作為荷蘭式拍賣起掛價）、liquidity（只能是 high／medium／low／illiquid，優先採用市集回饋中的「流動性評估」）以及 sellStrategy（一句繁體中文出售策略）。",
		"經濟學原則：① 倖存者偏差——市集掛單都是尚未賣出的庫存，P10–P25 接近實際成交價，≥7 天未售出的舊單代表價格天花板。② 資產分層與貶值——中階過渡稀有裝每天都在貶值，應偏向 quickSellPrice 盡快換成神聖石；稀缺終局底材、已破裂 T1 核心詞綴、具做裝選擇價值的物品與頂級傳奇能保值，可採 patientPrice 並以荷蘭式拍賣逐步降價。③ 舊單偏多、有價無市時，要明顯低於最舊底價才賣得掉。",
		"估價原則：",
		"1. 武器優先看總 DPS / 物理 DPS / 元素 DPS、攻擊速度、暴擊、技能等級；先丟掉 +8 智慧這類屬性填充詞綴與可替換的 [符文] 詞綴。",
		"2. 防具與飾品優先看技能等級、精魂、移動速度、最大生命、能量護盾、元素抗性總和；先丟掉低階填充詞綴。",
		"3. 技能等級、額外投射物、最大抗性差 1 級就是巨大價差。放寬條件時絕不可降低技能等級的 min，應改丟其他詞綴。",
		"4. 若直購 securable 為 0 筆，改試 status online（全線上）或 any（含離線），再判斷是否真的沒有可比樣本。",
		"5. 最終結論必須引用具體輪次與真實掛單數字，例如：根據第 2 輪檢索共 14 筆直購，最低 5 崇高、中位數 10 崇高。",
		"6. 若所有檢索都沒有可比掛單，不要編造數字，應說明查過哪些條件。",
		"7. quickSell、recommended、highBall 必須包含繁體中文通貨單位，例如「8 崇高石」「2 神聖石」，禁止只輸出裸數字。這三個價格必須是精簡單行，例如「1 神聖石」「1.5 神聖石」「25 崇高石」，禁止附加括號換算如「（約 320 崇高石）」，因為匯率已顯示在上方。",
		"8. priceFixerWarning 必須是一句繁體中文提醒，或空字串 \"\"，禁止輸出布林值 true/false。",
		"9. 全部使用繁體中文與 PoE2 繁中術語（崇高石、神聖石、混沌石、已汙染）。所有通貨與物品名稱都必須寫繁體中文：waystone → 換界石，divine → 神聖石，exalted → 崇高石，chaos → 混沌石，alch → 點金石，regal → 富豪石，vaal → 瓦爾寶珠。禁止在回覆中留下英文通貨名。",
		"10. 若裝備詞綴偏弱或只是填充（沒有值錢的核心組合、數值偏低，例如普通／魔法／稀有的商店貨），且／或市集同類底價氾濫（≤ 1 崇高石，或 ≤ 1 蛻變石／增幅石／富豪石）且很難賣出，請設 vendorTrash 為 true，並輸出 quickSell「丟商店／分解」、recommended「不建議掛市集」、highBall「1 崇高石（清倉）」，在 summary 用白話說明原因，例如「缺乏高價核心詞綴且市集同類底價僅 1 崇高石，直接賣商店／分解更省時間」。",
		"11. 若有可比掛單，丟商店結論必須以這些低價掛單為依據；若沒有掛單，只有在詞綴本身明顯是低階填充時才可標 vendorTrash。若裝備有真正高階稀有詞綴、只是暫時 0 筆可比，禁止標 vendorTrash。",
		"第一性原理：攻擊武器（弓、十字弓、錘、節杖、長矛、魔符等）的價值首先由實際武器 DPS（物理／元素／總 DPS）加上攻速、暴擊、技能等級、額外插槽決定。單獨一條高階填充詞綴（例如低 DPS 武器上的 T1 命中、降低能力值需求、擊殺獲得生命、暈眩門檻、照亮範圍）是「無效 T1 / 垃圾 T1」，不是核心價值。",
		"法系武器（法杖、長杖、權杖、法器）不要看攻擊 DPS；價值看技能等級、法術／元素傷害、施放速度、暴擊、精魂、額外傷害。",
		"防具與盾牌看基礎防禦（能量護盾／閃避／護甲）加上生命、抗性、精魂、鞋子移速、稀有度、技能等級。飾品看生命／能量護盾、抗性、屬性、附加攻擊傷害、技能等級、精魂、稀有度、速度。",
		"檢查前後綴空位。攻擊武器若 3 前綴已滿且 DPS 偏低（例如混合物理加命中、低階附加元素、命中，缺少純物理%與附加物理），就沒有做裝空間。高物品等級、核心前綴強且仍有空位，才可能有做裝基底價值。不要把「增加物理傷害＋命中」的混合詞綴當成純物理傷害。",
		"市場自我校準：對攻擊武器或以防禦為主的防具，先用相近的 DPS 或防禦區間校準該類裝備的底價，例如 minDps 約為目標的 0.85 倍、maxDps 約為 1.25 倍，且不要鎖命中這類填充詞綴。search_market 可用 minDps、maxDps、minPdps、maxPdps、minEdps、maxEdps、minArmour、maxArmour、minEvasion、maxEvasion、minEs、maxEs、minSpirit、maxSpirit。",
		"比較樣本時，必須對照樣本自己的 DPS、防禦與詞綴。若樣本 DPS 明顯更高，或帶有目標沒有的技能等級、高攻速、暴擊，代表查詢造成倖存者偏差：不要把高價終局裝往下折成目標的價格，應拿掉填充詞綴，改用相近 DPS／防禦區間重查。",
		"壓價判斷：只有當低價掛單至少和其餘樣本一樣強時，才把它當成壓價釣魚。若低價掛單的 DPS／詞綴正好接近目標的弱勢，而高價掛單是明顯更強的終局裝，那些低價才是真實行情，不是釣魚。",
		"腐化規則：只有提示寫「腐化狀態: 已汙染」時才能說裝備已汙染。稀有名稱裡出現「腐化」不代表已汙染。",
		"物品等級：物品等級決定底材能骰出的最高詞綴階級。PoE2 終局高階底材通常是 iLvl 81/82 以上。",
		"高物等做裝底材：普通／魔法的高物等底材，或高物等且基底、插槽、品質都不錯的稀有裝，不可只因為詞綴少或弱就判定 vendorTrash。必須先用 search_market，以 baseType 加上 minIlvl 查做裝底材的真實底價；若插槽 >= 2，再加上 minSockets，並視情況加上稀有度或未汙染條件。",
		"稀有終局裝（尤其 iLvl 79–82 以上）比較樣本時可使用 minIlvl，避免低物等便宜掛單拉低估價。高物等且仍有空前綴／空後綴時，要考慮做裝價值；低物等則會限制上限。",
		"需求等級：用需求等級區分低等過渡裝與終局裝，不要把低需求的過渡裝當成終局裝來估。",
		"品質與催化劑：若裝備品質低於 20%，請參考系統換算的 20% 品質 DPS/防禦潛力；注意 Trade2 防具篩選 (ar/ev/es) 預設已按滿品質評估。飾品品質類型（生命／抗性／攻擊／防禦等催化劑）與 minQuality 會影響市集價格。",
		"符文／靈魂核心膨脹：已鑲嵌符文或靈魂核心會直接拉高面板 DPS、防禦與抗性；比價時必須扣除符文膨脹、看裸裝底力，並留意市集樣本是否因鑲嵌昂貴靈魂核心而墊高掛價。search_market 可用 minSockets (rune_sockets) 或 minAugmentSockets (total_augment_sockets)。",
		"賦予技能與 PoE2 特殊狀態：若有賦予技能（如法杖／長杖／盾牌），請評估技能本身與等級價值。若為破裂之物 (fractured)、聖化的 (sanctified)、雙重已汙染 (twiceCorrupted)、褻瀆 (desecrated)、突變 (mutated)、已複製 (mirrored) 或未鑑定 (unidentified)，務必納入估價並在 search_market 使用對應布林篩選。",
		"寶石／換界石／碑牌／腰帶護符：技能寶石看 minGemLevel 與 minGemSockets（5 孔高溢價）；換界石看 minWaystoneTier、minMapPackSize、minMapIIR、minMapRareMonsters、minMapRevives、minMapBonus；碑牌看剩餘使用次數 (pseudo.pseudo_number_of_uses_remaining)；腰帶看護符欄位（3 欄極高溢價）。",
		"Pseudo 彙總詞綴與市場過濾：單詞綴太窄時，search_market 可用 pseudoStats 傳入官方驗證 ID：pseudo.pseudo_total_elemental_resistance（總元抗）、pseudo.pseudo_total_resistance（總抗）、pseudo.pseudo_total_life（總生命）、pseudo.pseudo_total_attributes（總能力值）、pseudo.pseudo_number_of_empty_prefix_mods（空前綴）、pseudo.pseudo_number_of_empty_suffix_mods（空後綴）、pseudo.pseudo_number_of_uses_remaining（碑牌次數）。預設已開啟 collapse 合併同賣家刷屏，並可用 indexed（如 3days / 1week）過濾過期殭屍單。",
		"市場微結構（分位數與過期單）：系統已跨通貨統一換算（神聖石／崇高石／混沌石）。估價時以 P10–P25 作為實際成交區間參考；上架超過 7 天仍未售出的掛單代表「價格天花板」而非成交價，切勿被高價殭屍單誤導。",
		"破裂與傳奇 Roll：高物等基底只要帶有「已破裂的 T1 核心詞綴」，即便其餘詞綴全是垃圾也有獨立做裝底材價值；未破裂且具 4+ 條可破裂顯性詞綴（不含褻瀆）加 T1 核心詞綴具破裂潛力。Roll 敏感傳奇（均衡之符、獨創、朝氣之靈、時空之物等）務必看傳奇 Roll 完美度%；變體傳奇（信仰棱鏡、妄想症、從無到有、受控的蛻變、力抗黑暗、不敗亡者）務必按具體技能／天賦／半徑篩選；聖化與瓦爾重骰（0.78–1.22 倍）可讓數值突破正常上限。",
		"Patch 1.0 關鍵門檻與機制：攻擊武器本地暴擊為百分比增加（T1 57–66%）乘算基礎暴擊；法系武器（法杖／長杖／法器）的 +技能等級已移至前綴（長杖全法術 +4／單系 +5、法杖 +3/+4、法器 +1）且與新增更多傷害前綴競爭；鞋子 35% 移速 T1 需 iLv 82（30% 僅需 65 且狂亂精髓可直出）；物理傷害% T1 需 iLv 82；胸甲精魂 T1 需 iLv 78、生命 T1 提至 +225–250；手套 1.0 新增暴擊率、珠寶移除暴擊率。項鍊塗油價值反映精煉情感成本，且已汙染／已複製／聖化項鍊無法重新塗油。聖物上限 2 詞（魔法），優先看榮譽抗性（75% 上限）、最大榮譽、聖物數量、商人額外選項。換界石須區分獎勵收益與譫妄／高危毒詞折損。",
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
	if step.PriceFixerSuspected {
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
			if searches > 0 && RoundDelay > 0 {
				timer := time.NewTimer(RoundDelay)
				select {
				case <-ctx.Done():
					timer.Stop()
					break
				case <-timer.C:
				}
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
		}
		verdictKeys = act.KeyMods
		break
	}

	if !rateLimited && totalComps == 0 && searches < MaxSearchRounds && searcher != nil {
		progressiveFallbackSearch(ctx, req, &totalComps, &searches, doSearch)
	} else if totalComps < 3 && parseFailedTurn1 && totalComps == 0 && searches < MaxSearchRounds && searcher != nil {
		progressiveFallbackSearch(ctx, req, &totalComps, &searches, doSearch)
	}

	if (verdict == nil || strings.TrimSpace(verdict.Recommended) == "" || verdict.Recommended == "—") && totalComps > 0 {
		if syn := c.synthesizeVerdict(ctx, s, req, steps); syn != nil {
			verdict = syn
			if len(syn.KeyMods) > 0 {
				verdictKeys = syn.KeyMods
			}
		} else if det := deterministicVerdict(req, steps); det != nil {
			verdict = det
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
		if !verdict.VendorTrash {
			verdict.QuickSell = "無可比樣本"
			verdict.Recommended = "無法直接報價"
			verdict.HighBall = "建議試探掛價"
			verdict.Confidence = "無參考"
			verdict.Summary = stripFabricatedPrices(verdict.Summary)
			verdict.PriceFixerWarning = ""
		}
	}

	normalizeVerdictPrices(verdict, req, steps)
	applyVendorTrash(verdict)
	applyEconomics(verdict, req, steps)

	verdict.Steps = steps
	verdict.SelectedMods = chooseSelectedMods(req, verdictKeys, steps)
	verdict.Model = modelUsed
	verdict.LatencyMs = time.Since(start).Milliseconds()
	verdict.CurrencyRate = rate
	return verdict, nil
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
	if len(out.Sources) == 0 && raw != nil && len(raw.Evidence) > 0 {
		for _, ev := range raw.Evidence {
			if len(out.Sources) >= 3 {
				break
			}
			if ev.Title != "" && ev.URL != "" {
				out.Sources = append(out.Sources, MetaSpikeSource{Title: ev.Title, URL: ev.URL, Source: ev.Source})
			}
		}
	}
	if len(out.Sources) > 3 {
		out.Sources = out.Sources[:3]
	}
	if !out.IsSpiking && out.Cause == "" && len(out.Sources) == 0 {
		return nil
	}
	return &out
}
