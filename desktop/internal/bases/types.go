package bases

import (
	"context"
	"time"
)

const (
	ActionPickupList  = "pickup_list"
	ActionPickupCraft = "pickup_craft"
	ActionVendor      = "vendor"
	ActionWait        = "wait"
	ActionNoQuote     = "no_quote"
	ActionNotBase     = "not_base"

	SourceRules = "rules"
	SourceCache = "cache"

	DefaultLeague = "Conquerors of Wraeclast"

	// CacheTTL is how long a Trade2 base quote may be reused without a new search.
	CacheTTL = 20 * time.Minute

	DisclaimerTW = "底材在市集以物品掛單成交，不是艾瓦通貨交易所。價格只來自可比掛單；沒有樣本就不會發明數字。刷圖時不會在背景掃 Trade2。"
)

// Searcher executes Trade2 calls through the overlay's shared client (pacing + 429).
type Searcher interface {
	TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error)
}

// Decision is the single action the player should take for a copied base or for mapping pickup.
type Decision struct {
	OK             bool     `json:"ok"`
	Action         string   `json:"action"`
	ActionTW       string   `json:"actionTw"`
	Confidence     string   `json:"confidence"`
	TitleTW        string   `json:"titleTw"`
	SummaryTW      string   `json:"summaryTw"`
	Reasons        []string `json:"reasons"`
	Steps          []string `json:"steps"`
	ListPrice      string   `json:"listPrice,omitempty"`
	ListAmount     float64  `json:"listAmount,omitempty"`
	Currency       string   `json:"currency,omitempty"`
	SampleCount    int      `json:"sampleCount,omitempty"`
	BaseNameTW     string   `json:"baseNameTw,omitempty"`
	BaseNameEN     string   `json:"baseNameEn,omitempty"`
	Ilvl           int      `json:"ilvl,omitempty"`
	Quality        int      `json:"quality,omitempty"`
	Sockets        int      `json:"sockets,omitempty"`
	Rarity         string   `json:"rarity,omitempty"`
	Tier           string   `json:"tier,omitempty"`
	TierTW         string   `json:"tierTw,omitempty"`
	CraftNote      string   `json:"craftNote,omitempty"`
	Source         string   `json:"source"`
	SourceTW       string   `json:"sourceTw"`
	RateLimited    bool     `json:"rateLimited,omitempty"`
	UsedCache      bool     `json:"usedCache,omitempty"`
	Trade2Calls    int      `json:"trade2Calls"`
	EvidenceNoteTW string   `json:"evidenceNoteTw,omitempty"`
	Cloudflare     bool     `json:"cloudflare,omitempty"`
}

// Quote is one cached Trade2 listing summary for a base type + item-level band.
type Quote struct {
	Key         string    `json:"key"`
	League      string    `json:"league"`
	BaseEN      string    `json:"baseEn"`
	BaseTW      string    `json:"baseTw"`
	IlvlMin     int       `json:"ilvlMin"`
	SampleCount int       `json:"sampleCount"`
	Lowest      float64   `json:"lowest"`
	P10         float64   `json:"p10"`
	P25         float64   `json:"p25"`
	Median      float64   `json:"median"`
	P75         float64   `json:"p75"`
	Currency    string    `json:"currency"`
	CurrencyTW  string    `json:"currencyTw"`
	Fresh24h    int       `json:"fresh24h"`
	Stale7d     int       `json:"stale7d"`
	Liquidity   string    `json:"liquidity"`
	FetchedAt   time.Time `json:"fetchedAt"`
}

// PickupKind is one mapping pickup instruction already decided by the product.
type PickupKind struct {
	Action    string `json:"action"`
	ActionTW  string `json:"actionTw"`
	NameTW    string `json:"nameTw"`
	NameEN    string `json:"nameEn,omitempty"`
	IlvlMin   int    `json:"ilvlMin,omitempty"`
	ListPrice string `json:"listPrice,omitempty"`
	ReasonTW  string `json:"reasonTw"`
	Source    string `json:"source"`
}

// RadarResponse is GET /api/bases/radar. It never queries Trade2.
type RadarResponse struct {
	OK             bool         `json:"ok"`
	League         string       `json:"league"`
	LeagueTW       string       `json:"leagueTw"`
	UpdatedAt      string       `json:"updatedAt"`
	Disclaimer     string       `json:"disclaimer"`
	Recommendation Decision     `json:"recommendation"`
	Pickup         []PickupKind `json:"pickup,omitempty"`
	CachedQuotes   int          `json:"cachedQuotes"`
	Trade2Calls    int          `json:"trade2Calls"`
}

// DecideRequest is POST /api/bases/decide.
type DecideRequest struct {
	League   string    `json:"league"`
	Refresh  bool      `json:"refresh,omitempty"`
	Item     Item      `json:"item"`
	Listings []Listing `json:"listings,omitempty"`
}

// DecideResponse is the payload for a copied item.
type DecideResponse struct {
	OK          bool     `json:"ok"`
	Decision    Decision `json:"decision"`
	Quote       *Quote   `json:"quote,omitempty"`
	Trade2Calls int      `json:"trade2Calls"`
}

// Item is the subset of parsed clipboard fields used for a base decision.
type Item struct {
	RawText       string `json:"rawText,omitempty"`
	Name          string `json:"name,omitempty"`
	EnName        string `json:"enName,omitempty"`
	BaseType      string `json:"baseType"`
	EnBaseType    string `json:"enBaseType,omitempty"`
	Rarity        string `json:"rarity"`
	ItemClass     string `json:"itemClass,omitempty"`
	TradeCategory string `json:"tradeCategory,omitempty"`
	Ilvl          *int   `json:"ilvl,omitempty"`
	ReqLevel      *int   `json:"reqLevel,omitempty"`
	Quality       *int   `json:"quality,omitempty"`
	Corrupted     bool   `json:"corrupted"`
	Sockets       int    `json:"sockets,omitempty"`
	SocketedCount int    `json:"socketedCount,omitempty"`
	Mirrored      bool   `json:"mirrored,omitempty"`
	Sanctified    bool   `json:"sanctified,omitempty"`
	Unidentified  bool   `json:"unidentified,omitempty"`
	GrantedSkill  string `json:"grantedSkill,omitempty"`
	PrefixCount   int    `json:"prefixCount,omitempty"`
	SuffixCount   int    `json:"suffixCount,omitempty"`
	OpenPrefixes  *int   `json:"openPrefixes,omitempty"`
	OpenSuffixes  *int   `json:"openSuffixes,omitempty"`
	HasAffixInfo  bool   `json:"hasAffixInfo,omitempty"`
	GemLevel      *int   `json:"gemLevel,omitempty"`
	WaystoneTier  *int   `json:"waystoneTier,omitempty"`
	TabletUses    *int   `json:"tabletUses,omitempty"`
}

// Listing is one priced Trade2 row already fetched (or returned from this package's search).
type Listing struct {
	Amount    float64  `json:"amount"`
	Currency  string   `json:"currency"`
	Indexed   string   `json:"indexed,omitempty"`
	Rarity    string   `json:"rarity,omitempty"`
	Ilvl      int      `json:"ilvl,omitempty"`
	Sockets   int      `json:"sockets,omitempty"`
	ExplicitN int      `json:"explicitCount,omitempty"`
	Mods      []string `json:"mods,omitempty"`
	IsBait    bool     `json:"isBait,omitempty"`
}
