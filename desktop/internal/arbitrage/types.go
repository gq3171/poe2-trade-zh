package arbitrage

import "time"

const (
	// DefaultLeague is the active Path of Exile 2 1.0 challenge league.
	DefaultLeague = "Conquerors of Wraeclast"

	// Official GGG BaseItemTypeId constants for the three primary reference currencies.
	BaseExalted = "Metadata/Items/Currency/CurrencyAddModToRare"
	BaseChaos   = "Metadata/Items/Currency/CurrencyRerollRare"
	BaseDivine  = "Metadata/Items/Currency/CurrencyModValues"

	// DefaultCacheTTL is the in-memory snapshot cache lifetime per league.
	DefaultCacheTTL = 12 * time.Minute

	// MinWatchInterval is the shortest allowed auto-refresh / recorded-run
	// watch period. The live interval is user-configurable (default 10 minutes).
	MinWatchInterval = 5 * time.Minute

	// DefaultWatchInterval is used when the user has not set a watch period.
	DefaultWatchInterval = 10 * time.Minute

	// DisclaimerTW is shown prominently on the Currency Arbitrage panel.
	DisclaimerTW = "提示：以下價差基於交易所「歷史成交均價（VWAP）」，非即時掛單簿買賣價。實際掛單時請以遊戲內艾瓦 Market Ratio 為準。"
)

// CurrencyRates holds cross-rates between the three primary reference currencies.
type CurrencyRates struct {
	DivineToExalted float64 `json:"divineToExalted"`
	ChaosToExalted  float64 `json:"chaosToExalted"`
	DivineToChaos   float64 `json:"divineToChaos"`
}

// ItemMeta maps a GGG BaseItemTypeId to localized names and categories.
type ItemMeta struct {
	BaseItemTypeID string `json:"baseItemTypeId"`
	APIID          string `json:"apiId"`
	NameEN         string `json:"nameEn"`
	NameTW         string `json:"nameTw"`
	CategoryID     string `json:"categoryId"`
	CategoryTW     string `json:"categoryTw"`
	IconURL        string `json:"iconUrl,omitempty"`
}

// AlvaRatio represents an integer posting ratio for Alva's Currency Exchange UI.
// ItemQty units of the item for CurrencyQty units of the reference currency.
type AlvaRatio struct {
	ItemQty     int     `json:"itemQty"`
	CurrencyQty int     `json:"currencyQty"`
	Display     string  `json:"display"`
	ExactRate   float64 `json:"exactRate"`
	ApproxRate  float64 `json:"approxRate"`
	ErrorPct    float64 `json:"errorPct"`
}

// LegSummary summarizes traded volume, VWAP, traded ratio band, and stock for one market leg.
type LegSummary struct {
	Currency      string    `json:"currency"`
	CurrencyTW    string    `json:"currencyTw"`
	VWAP          float64   `json:"vwap"`
	RatioLow      float64   `json:"ratioLow"`
	RatioHigh     float64   `json:"ratioHigh"`
	SpreadPct     float64   `json:"spreadPct"`
	VolumeItem1h  int64     `json:"volumeItem1h"`
	VolumeItem6h  int64     `json:"volumeItem6h"`
	VolumeRef6h   float64   `json:"volumeRef6h"`
	VolumeExalt6h float64   `json:"volumeExalt6h"`
	HighestStock  int64     `json:"highestStock"`
	HoursTraded   int       `json:"hoursTraded"`
	AlvaRatio     AlvaRatio `json:"alvaRatio"`
}

// ArbitrageRoute represents one executable cross-currency arbitrage opportunity.
type ArbitrageRoute struct {
	ID                  string     `json:"id"`
	ItemBaseID          string     `json:"itemBaseId"`
	ItemAPIID           string     `json:"itemApiId"`
	ItemNameEN          string     `json:"itemNameEn"`
	ItemNameTW          string     `json:"itemNameTw"`
	CategoryID          string     `json:"categoryId"`
	CategoryTW          string     `json:"categoryTw"`
	BuyCurrency         string     `json:"buyCurrency"`
	BuyCurrencyTW       string     `json:"buyCurrencyTw"`
	SellCurrency        string     `json:"sellCurrency"`
	SellCurrencyTW      string     `json:"sellCurrencyTw"`
	RouteKey            string     `json:"routeKey"`
	RouteLabelTW        string     `json:"routeLabelTw"`
	BuyLeg              LegSummary `json:"buyLeg"`
	SellLeg             LegSummary `json:"sellLeg"`
	ReturnRatio         AlvaRatio  `json:"returnRatio"`
	GrossROI1hPct       float64    `json:"grossRoi1hPct"`
	GrossROI6hPct       float64    `json:"grossRoi6hPct"`
	GrossROI24hPct      float64    `json:"grossRoi24hPct"`
	AdverseROI6hPct     float64    `json:"adverseRoi6hPct"`
	SuggestedQty        int        `json:"suggestedQty"`
	SellQty             int        `json:"sellQty,omitempty"`
	LeftoverQty         int        `json:"leftoverQty,omitempty"`
	ScaleMultiple       int        `json:"scaleMultiple,omitempty"`
	ScaleCapQty         int        `json:"scaleCapQty,omitempty"`
	ScaleNoteTW         string     `json:"scaleNoteTw,omitempty"`
	RequiredCapital     float64    `json:"requiredCapital"`
	RequiredCapitalTW   string     `json:"requiredCapitalTw,omitempty"`
	AvailableCapital    float64    `json:"availableCapital,omitempty"`
	MinLotCapital       float64    `json:"minLotCapital,omitempty"`
	CapitalKnown        bool       `json:"capitalKnown,omitempty"`
	CapitalSized        bool       `json:"capitalSized,omitempty"`
	CapitalBlocked      bool       `json:"capitalBlocked,omitempty"`
	SampleBuyExalted    float64    `json:"sampleBuyExalted"`
	SampleSellProceeds  float64    `json:"sampleSellProceeds"`
	SampleReturnExalted float64    `json:"sampleReturnExalted"`
	NetProfitExalted    float64    `json:"netProfitExalted"`
	GoldCostSellLeg     int        `json:"goldCostSellLeg"`
	GoldCostReturnLeg   int        `json:"goldCostReturnLeg"`
	GoldCostFullLoop    int        `json:"goldCostFullLoop"`
	ProfitPer1kGoldStop float64    `json:"profitPer1kGoldStop"`
	ProfitPer1kGoldLoop float64    `json:"profitPer1kGoldLoop"`
	LiquidityGrade      string     `json:"liquidityGrade"`
	StabilityGrade      string     `json:"stabilityGrade"`
	NeedsManualCheck    bool       `json:"needsManualCheck"`
	Score               float64    `json:"score"`

	// Analytics feed the decision engine and AI prompt. They are not shown as
	// charts for the user to interpret.
	EdgeSharpe       float64     `json:"edgeSharpe,omitempty"`
	RoiZScore        float64     `json:"roiZScore,omitempty"`
	AmihudBuy        float64     `json:"amihudBuy,omitempty"`
	AmihudSell       float64     `json:"amihudSell,omitempty"`
	VolumeFadePct    float64     `json:"volumeFadePct,omitempty"`
	ParticipationPct float64     `json:"participationPct,omitempty"`
	KellyFraction    float64     `json:"kellyFraction,omitempty"`
	HourlySamples    int         `json:"hourlySamples,omitempty"`
	Advice           RouteAdvice `json:"advice"`
}

// Decision actions. The user executes the chosen action; they do not pick among them.
const (
	ActionExecute = "execute"
	ActionProbe   = "probe"
	ActionWatch   = "watch"
	ActionSkip    = "skip"

	SourceRules = "rules"
	SourceAI    = "ai"
)

// RouteAdvice is the concrete decision for one scanned route.
type RouteAdvice struct {
	Action            string   `json:"action"`
	ActionTW          string   `json:"actionTw"`
	Confidence        string   `json:"confidence"`
	SummaryTW         string   `json:"summaryTw"`
	Reasons           []string `json:"reasons"`
	Steps             []string `json:"steps"`
	SuggestedQty      int      `json:"suggestedQty"`
	SellQty           int      `json:"sellQty,omitempty"`
	LeftoverQty       int      `json:"leftoverQty,omitempty"`
	ScaleMultiple     int      `json:"scaleMultiple,omitempty"`
	ScaleNoteTW       string   `json:"scaleNoteTw,omitempty"`
	RequiredCapital   float64  `json:"requiredCapital,omitempty"`
	RequiredCapitalTW string   `json:"requiredCapitalTw,omitempty"`
}

// Recommendation is the single panel-level decision the user should carry out.
type Recommendation struct {
	OK                bool     `json:"ok"`
	Action            string   `json:"action"`
	ActionTW          string   `json:"actionTw"`
	Confidence        string   `json:"confidence"`
	TitleTW           string   `json:"titleTw"`
	SummaryTW         string   `json:"summaryTw"`
	Reasons           []string `json:"reasons"`
	Steps             []string `json:"steps"`
	RouteID           string   `json:"routeId,omitempty"`
	ItemNameTW        string   `json:"itemNameTw,omitempty"`
	ItemNameEN        string   `json:"itemNameEn,omitempty"`
	RouteLabelTW      string   `json:"routeLabelTw,omitempty"`
	BuyCurrency       string   `json:"buyCurrency,omitempty"`
	SellCurrency      string   `json:"sellCurrency,omitempty"`
	SuggestedQty      int      `json:"suggestedQty,omitempty"`
	SellQty           int      `json:"sellQty,omitempty"`
	LeftoverQty       int      `json:"leftoverQty,omitempty"`
	ScaleMultiple     int      `json:"scaleMultiple,omitempty"`
	ScaleNoteTW       string   `json:"scaleNoteTw,omitempty"`
	RequiredCapital   float64  `json:"requiredCapital,omitempty"`
	RequiredCapitalTW string   `json:"requiredCapitalTw,omitempty"`
	CapitalKnown      bool     `json:"capitalKnown,omitempty"`
	CapitalSized      bool     `json:"capitalSized,omitempty"`
	NetProfitEx       float64  `json:"netProfitExalted,omitempty"`
	BuyRatio          string   `json:"buyRatio,omitempty"`
	SellRatio         string   `json:"sellRatio,omitempty"`
	StopCurrencyTW    string   `json:"stopCurrencyTw,omitempty"`
	Source            string   `json:"source"`
	SourceTW          string   `json:"sourceTw"`
	Model             string   `json:"model,omitempty"`
	FallbackNote      string   `json:"fallbackNote,omitempty"`
	ScannedRoutes     int      `json:"scannedRoutes"`
	SnapshotHourTW    string   `json:"snapshotHourTw,omitempty"`
	DataNoteTW        string   `json:"dataNoteTw,omitempty"`
	HourStale         bool     `json:"hourStale,omitempty"`
}

// NarrationDraft is the optional LLM overlay on top of a deterministic recommendation.
type NarrationDraft struct {
	Action     string   `json:"action"`
	RouteID    string   `json:"routeId"`
	TitleTW    string   `json:"titleTw"`
	SummaryTW  string   `json:"summaryTw"`
	Reasons    []string `json:"reasons"`
	Steps      []string `json:"steps"`
	Confidence string   `json:"confidence"`
}

// RadarItem represents a 24h surging or high-momentum currency/omen/rune/essence item.
type RadarItem struct {
	ItemBaseID       string    `json:"itemBaseId"`
	ItemAPIID        string    `json:"itemApiId"`
	ItemNameEN       string    `json:"itemNameEn"`
	ItemNameTW       string    `json:"itemNameTw"`
	CategoryID       string    `json:"categoryId"`
	CategoryTW       string    `json:"categoryTw"`
	RefCurrency      string    `json:"refCurrency"`
	RefCurrencyTW    string    `json:"refCurrencyTw"`
	PricePrev        float64   `json:"pricePrev"`
	PriceNow         float64   `json:"priceNow"`
	Change24hPct     float64   `json:"change24hPct"`
	Change7dPct      *float64  `json:"change7dPct,omitempty"`
	Volume24hItem    int64     `json:"volume24hItem"`
	Volume24hExalted float64   `json:"volume24hExalted"`
	Volume24hDivine  float64   `json:"volume24hDivine"`
	VolumeSurgePct   float64   `json:"volumeSurgePct"`
	Sparkline7d      []float64 `json:"sparkline7d,omitempty"`
}

// SnapshotResponse is the payload served by GET /api/arbitrage/snapshot.
type SnapshotResponse struct {
	OK                   bool             `json:"ok"`
	League               string           `json:"league"`
	LeagueTW             string           `json:"leagueTw"`
	Source               string           `json:"source"`
	UpdatedAt            string           `json:"updatedAt"`
	SnapshotEpoch        int64            `json:"snapshotEpoch"`
	HoursLoaded          int              `json:"hoursLoaded"`
	Disclaimer           string           `json:"disclaimer"`
	Rates                CurrencyRates    `json:"rates"`
	Routes               []ArbitrageRoute `json:"routes"`
	Recommendation       Recommendation   `json:"recommendation"`
	Radar                []RadarItem      `json:"radar"`
	Warnings             []string         `json:"warnings,omitempty"`
	Stale                bool             `json:"stale,omitempty"`
	HourStale            bool             `json:"hourStale,omitempty"`
	HourLabelTW          string           `json:"hourLabelTw,omitempty"`
	DataNoteTW           string           `json:"dataNoteTw,omitempty"`
	Runs                 []ExecutionRun   `json:"runs,omitempty"`
	RunReminders         []RunReminder    `json:"runReminders,omitempty"`
	WatchIntervalMinutes int              `json:"watchIntervalMinutes,omitempty"`
	CapitalKnown         bool             `json:"capitalKnown,omitempty"`
}

// CalcRequest is the input to POST /api/arbitrage/calc.
type CalcRequest struct {
	ItemNameTW    string  `json:"itemNameTw"`
	BuyCurrency   string  `json:"buyCurrency"`   // exalted | chaos | divine
	SellCurrency  string  `json:"sellCurrency"`  // chaos | divine | exalted
	BuyRate       float64 `json:"buyRate"`       // buyCurrency per 1 item
	SellRate      float64 `json:"sellRate"`      // sellCurrency per 1 item
	ReturnRate    float64 `json:"returnRate"`    // buyCurrency per 1 sellCurrency (optional; uses Rates if 0)
	Budget        float64 `json:"budget"`        // budget in buyCurrency (if Quantity == 0)
	Quantity      int     `json:"quantity"`      // explicit item quantity (takes precedence over Budget)
	IncludeReturn bool    `json:"includeReturn"` // also convert sellCurrency back to buyCurrency
	MaxDenom      int     `json:"maxDenom"`      // max item denominator for Alva integer ratio search (default 100)
	DivineToExalt float64 `json:"divineToExalted"`
	ChaosToExalt  float64 `json:"chaosToExalted"`
}

// CalcResponse is the output of POST /api/arbitrage/calc.
type CalcResponse struct {
	OK                  bool        `json:"ok"`
	Error               string      `json:"error,omitempty"`
	ItemNameTW          string      `json:"itemNameTw"`
	BuyCurrency         string      `json:"buyCurrency"`
	BuyCurrencyTW       string      `json:"buyCurrencyTw"`
	SellCurrency        string      `json:"sellCurrency"`
	SellCurrencyTW      string      `json:"sellCurrencyTw"`
	Quantity            int         `json:"quantity"`
	BuyTotal            float64     `json:"buyTotal"`
	SellProceeds        float64     `json:"sellProceeds"`
	ReturnProceeds      float64     `json:"returnProceeds"`
	NetProfitBuyCur     float64     `json:"netProfitBuyCurrency"`
	NetProfitExalted    float64     `json:"netProfitExalted"`
	NetProfitDivine     float64     `json:"netProfitDivine"`
	ROIPct              float64     `json:"roiPct"`
	GoldCostSellLeg     int         `json:"goldCostSellLeg"`
	GoldCostReturnLeg   int         `json:"goldCostReturnLeg"`
	GoldCostTotal       int         `json:"goldCostTotal"`
	ProfitPer1kGoldStop float64     `json:"profitPer1kGoldStop"`
	ProfitPer1kGoldLoop float64     `json:"profitPer1kGoldLoop"`
	BuyGoldNote         string      `json:"buyGoldNote"`
	BuyRatios           []AlvaRatio `json:"buyRatios"`
	SellRatios          []AlvaRatio `json:"sellRatios"`
	ReturnRatios        []AlvaRatio `json:"returnRatios,omitempty"`
}

// LedgerEntry is a single user-recorded flip in the local arbitrage ledger.
type LedgerEntry struct {
	ID            string  `json:"id"`
	League        string  `json:"league"`
	Timestamp     string  `json:"timestamp"`
	ItemNameTW    string  `json:"itemNameTw"`
	BuyCurrency   string  `json:"buyCurrency"`
	BuyAmount     float64 `json:"buyAmount"`
	SellCurrency  string  `json:"sellCurrency"`
	SellAmount    float64 `json:"sellAmount"`
	Quantity      int     `json:"quantity"`
	GoldSpent     int     `json:"goldSpent"`
	ProfitExalted float64 `json:"profitExalted"`
	ProfitDivine  float64 `json:"profitDivine"`
	Note          string  `json:"note,omitempty"`
}

// LedgerSummary aggregates KPIs for the flip ledger.
type LedgerSummary struct {
	TotalTrades        int     `json:"totalTrades"`
	TodayTrades        int     `json:"todayTrades"`
	TodayProfitExalted float64 `json:"todayProfitExalted"`
	TodayProfitDivine  float64 `json:"todayProfitDivine"`
	TotalProfitExalted float64 `json:"totalProfitExalted"`
	TotalProfitDivine  float64 `json:"totalProfitDivine"`
	TotalGoldSpent     int     `json:"totalGoldSpent"`
	AvgProfitPer1kGold float64 `json:"avgProfitPer1kGold"`
}

// LedgerResponse is returned by /api/arbitrage/ledger endpoints.
type LedgerResponse struct {
	OK      bool          `json:"ok"`
	League  string        `json:"league"`
	Summary LedgerSummary `json:"summary"`
	Entries []LedgerEntry `json:"entries"`
}

// GGGDigest is the JSON structure returned by https://web.poecdn.com/api/currency-exchange/poe2/{epoch}.
type GGGDigest struct {
	NextChangeID int64       `json:"next_change_id"`
	Markets      []GGGMarket `json:"markets"`
}

// GGGMarket is one market entry inside GGGDigest.
type GGGMarket struct {
	League       string           `json:"league"`
	MarketID     string           `json:"market_id"`
	MarketPair   [2]string        `json:"market_pair"`
	VolumeTraded map[string]int64 `json:"volume_traded"`
	LowestStock  map[string]int64 `json:"lowest_stock"`
	HighestStock map[string]int64 `json:"highest_stock"`
	LowestRatio  map[string]int64 `json:"lowest_ratio"`
	HighestRatio map[string]int64 `json:"highest_ratio"`
}

// ScoutExchangeSnapshot is returned by poe2scout /poe2/Leagues/{league}/ExchangeSnapshot.
type ScoutExchangeSnapshot struct {
	Epoch             int64   `json:"Epoch"`
	Volume            float64 `json:"Volume"`
	MarketCap         float64 `json:"MarketCap"`
	BaseCurrencyApiID string  `json:"BaseCurrencyApiId"`
}

// ScoutSnapshotPair is one pair entry from poe2scout /poe2/Leagues/{league}/SnapshotPairs.
type ScoutSnapshotPair struct {
	Volume          float64           `json:"Volume"`
	CurrencyOne     ScoutCurrencyMeta `json:"CurrencyOne"`
	CurrencyTwo     ScoutCurrencyMeta `json:"CurrencyTwo"`
	CurrencyOneData ScoutCurrencyData `json:"CurrencyOneData"`
	CurrencyTwoData ScoutCurrencyData `json:"CurrencyTwoData"`
}

// ScoutCurrencyMeta holds item metadata from poe2scout SnapshotPairs.
type ScoutCurrencyMeta struct {
	ItemID         int    `json:"ItemId"`
	ApiID          string `json:"ApiId"`
	BaseItemTypeID string `json:"BaseItemTypeId"`
	Text           string `json:"Text"`
	CategoryApiID  string `json:"CategoryApiId"`
	IconURL        string `json:"IconUrl"`
}

// ScoutCurrencyData holds traded volume and stock for one side of a SnapshotPair.
type ScoutCurrencyData struct {
	ValueTraded   float64 `json:"ValueTraded"`
	RelativePrice float64 `json:"RelativePrice"`
	StockValue    float64 `json:"StockValue"`
	VolumeTraded  int64   `json:"VolumeTraded"`
	HighestStock  int64   `json:"HighestStock"`
}

// Execution-run statuses. Open runs are watched against later snapshots.
const (
	RunStatusOpen      = "open"
	RunStatusDone      = "done"
	RunStatusAbandoned = "abandoned"

	WatchContinue = "continue"
	WatchSell     = "sell"
	WatchStop     = "stop"
	WatchWait     = "wait"
)

// ExecutionRun is a durable record of a decision the user confirmed they will execute.
type ExecutionRun struct {
	ID                string       `json:"id"`
	Status            string       `json:"status"`
	CreatedAt         string       `json:"createdAt"`
	UpdatedAt         string       `json:"updatedAt"`
	League            string       `json:"league"`
	LeagueTW          string       `json:"leagueTw"`
	RouteID           string       `json:"routeId,omitempty"`
	ItemBaseID        string       `json:"itemBaseId,omitempty"`
	ItemAPIID         string       `json:"itemApiId,omitempty"`
	ItemNameEN        string       `json:"itemNameEn,omitempty"`
	ItemNameTW        string       `json:"itemNameTw"`
	RouteLabelTW      string       `json:"routeLabelTw,omitempty"`
	BuyCurrency       string       `json:"buyCurrency"`
	BuyCurrencyTW     string       `json:"buyCurrencyTw,omitempty"`
	SellCurrency      string       `json:"sellCurrency"`
	SellCurrencyTW    string       `json:"sellCurrencyTw,omitempty"`
	SuggestedQty      int          `json:"suggestedQty"`
	SellQty           int          `json:"sellQty,omitempty"`
	LeftoverQty       int          `json:"leftoverQty,omitempty"`
	ScaleMultiple     int          `json:"scaleMultiple,omitempty"`
	ScaleNoteTW       string       `json:"scaleNoteTw,omitempty"`
	RequiredCapital   float64      `json:"requiredCapital,omitempty"`
	RequiredCapitalTW string       `json:"requiredCapitalTw,omitempty"`
	BuyRatio          string       `json:"buyRatio,omitempty"`
	SellRatio         string       `json:"sellRatio,omitempty"`
	NetProfitEx       float64      `json:"netProfitExalted,omitempty"`
	GrossROI1hPct     float64      `json:"grossRoi1hPct,omitempty"`
	GrossROI6hPct     float64      `json:"grossRoi6hPct,omitempty"`
	StopCurrencyTW    string       `json:"stopCurrencyTw,omitempty"`
	Action            string       `json:"action"`
	ActionTW          string       `json:"actionTw"`
	TitleTW           string       `json:"titleTw"`
	SummaryTW         string       `json:"summaryTw"`
	Reasons           []string     `json:"reasons,omitempty"`
	Steps             []string     `json:"steps"`
	SnapshotEpoch     int64        `json:"snapshotEpoch,omitempty"`
	LastWatchAction   string       `json:"lastWatchAction,omitempty"`
	LastWatchKey      string       `json:"lastWatchKey,omitempty"`
	LastReminder      *RunReminder `json:"lastReminder,omitempty"`
}

// RunReminder is the next concrete action for one saved execution record.
type RunReminder struct {
	OK                bool     `json:"ok"`
	RunID             string   `json:"runId"`
	ItemNameTW        string   `json:"itemNameTw"`
	Action            string   `json:"action"`
	ActionTW          string   `json:"actionTw"`
	TitleTW           string   `json:"titleTw"`
	SummaryTW         string   `json:"summaryTw"`
	ChangedTW         string   `json:"changedTw"`
	Reasons           []string `json:"reasons,omitempty"`
	Steps             []string `json:"steps"`
	BuyRatio          string   `json:"buyRatio,omitempty"`
	SellRatio         string   `json:"sellRatio,omitempty"`
	SuggestedQty      int      `json:"suggestedQty,omitempty"`
	SellQty           int      `json:"sellQty,omitempty"`
	LeftoverQty       int      `json:"leftoverQty,omitempty"`
	ScaleMultiple     int      `json:"scaleMultiple,omitempty"`
	ScaleNoteTW       string   `json:"scaleNoteTw,omitempty"`
	RequiredCapital   float64  `json:"requiredCapital,omitempty"`
	RequiredCapitalTW string   `json:"requiredCapitalTw,omitempty"`
	BalloonTitle      string   `json:"balloonTitle"`
	BalloonBody       string   `json:"balloonBody"`
	Key               string   `json:"key"`
}

// RunListResponse is returned by /api/arbitrage/runs.
type RunListResponse struct {
	OK        bool           `json:"ok"`
	League    string         `json:"league"`
	Runs      []ExecutionRun `json:"runs"`
	Reminders []RunReminder  `json:"reminders,omitempty"`
}
