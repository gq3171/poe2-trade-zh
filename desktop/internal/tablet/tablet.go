package tablet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"poe2-price-checker/internal/gamedict"
	"poe2-price-checker/internal/tradeq"
)

const (
	ActionList  = "list"
	ActionCraft = "craft"
	ActionKeep  = "keep"
	ActionWait  = "wait"
	ActionNone  = "no_quote"

	SourceRules   = "rules"
	SourceCache   = "cache"
	DefaultLeague = "Conquerors of Wraeclast"
	CacheTTL      = 20 * time.Minute
	usesStatID    = "pseudo.pseudo_number_of_uses_remaining"
	MaxBatch      = 40
)

type Searcher = tradeq.Searcher

// Item is the parsed clipboard subset used for a tablet decision.
type Item struct {
	RawText       string   `json:"rawText,omitempty"`
	Name          string   `json:"name,omitempty"`
	EnName        string   `json:"enName,omitempty"`
	BaseType      string   `json:"baseType,omitempty"`
	EnBaseType    string   `json:"enBaseType,omitempty"`
	Rarity        string   `json:"rarity,omitempty"`
	ItemClass     string   `json:"itemClass,omitempty"`
	TradeCategory string   `json:"tradeCategory,omitempty"`
	Corrupted     bool     `json:"corrupted"`
	Unidentified  bool     `json:"unidentified,omitempty"`
	TabletUses    *int     `json:"tabletUses,omitempty"`
	PrefixCount   int      `json:"prefixCount,omitempty"`
	SuffixCount   int      `json:"suffixCount,omitempty"`
	OpenPrefixes  *int     `json:"openPrefixes,omitempty"`
	OpenSuffixes  *int     `json:"openSuffixes,omitempty"`
	HasAffixInfo  bool     `json:"hasAffixInfo,omitempty"`
	Mods          []string `json:"mods,omitempty"`
}

// Decision is the single action for one copied tablet.
type Decision struct {
	OK           bool     `json:"ok"`
	Action       string   `json:"action"`
	ActionTW     string   `json:"actionTw"`
	Confidence   string   `json:"confidence"`
	TitleTW      string   `json:"titleTw"`
	SummaryTW    string   `json:"summaryTw"`
	Reasons      []string `json:"reasons"`
	Steps        []string `json:"steps"`
	ListPrice    string   `json:"listPrice,omitempty"`
	ListAmount   float64  `json:"listAmount,omitempty"`
	Currency     string   `json:"currency,omitempty"`
	CraftPath    string   `json:"craftPath,omitempty"`
	CraftNote    string   `json:"craftNote,omitempty"`
	SampleCount  int      `json:"sampleCount,omitempty"`
	NameTW       string   `json:"nameTw,omitempty"`
	NameEN       string   `json:"nameEn,omitempty"`
	BaseEN       string   `json:"baseEn,omitempty"`
	Uses         int      `json:"uses,omitempty"`
	Source       string   `json:"source"`
	SourceTW     string   `json:"sourceTw"`
	UsedCache    bool     `json:"usedCache,omitempty"`
	RateLimited  bool     `json:"rateLimited,omitempty"`
	Cloudflare   bool     `json:"cloudflare,omitempty"`
	QueryFailed  bool     `json:"queryFailed,omitempty"`
	QuerySkipped bool     `json:"querySkipped,omitempty"`
	Trade2Calls  int      `json:"trade2Calls"`
	Insufficient bool     `json:"insufficient,omitempty"`
}

type Evidence struct {
	UsedCache    bool
	RateLimited  bool
	Cloudflare   bool
	QueryFailed  bool
	QuerySkipped bool
	Insufficient bool
	Searched     bool
	TradeCalls   int
}

type BatchEntry struct {
	Key        string  `json:"key"`
	NameTW     string  `json:"nameTw"`
	Uses       int     `json:"uses"`
	Rarity     string  `json:"rarity"`
	Action     string  `json:"action"`
	ActionTW   string  `json:"actionTw"`
	TitleTW    string  `json:"titleTw"`
	ListPrice  string  `json:"listPrice,omitempty"`
	ListAmount float64 `json:"listAmount,omitempty"`
	Currency   string  `json:"currency,omitempty"`
	AddedAt    string  `json:"addedAt"`
}

type BatchSummary struct {
	OK         bool         `json:"ok"`
	Count      int          `json:"count"`
	Priced     int          `json:"priced"`
	TotalTW    string       `json:"totalTw,omitempty"`
	Entries    []BatchEntry `json:"entries"`
	Disclaimer string       `json:"disclaimer"`
}

type DecideRequest struct {
	League     string           `json:"league"`
	Refresh    bool             `json:"refresh,omitempty"`
	AddToBatch bool             `json:"addToBatch,omitempty"`
	Item       Item             `json:"item"`
	Listings   []tradeq.Listing `json:"listings,omitempty"`
}

type DecideResponse struct {
	OK          bool         `json:"ok"`
	Decision    Decision     `json:"decision"`
	Batch       BatchSummary `json:"batch"`
	Trade2Calls int          `json:"trade2Calls"`
}

type Service struct {
	mu    sync.Mutex
	dir   string
	cache map[string]cacheRow
	batch []BatchEntry
	last  Decision
	now   func() time.Time
}

type cacheRow struct {
	Listings []tradeq.Listing
	At       time.Time
}

func NewService(dir string) *Service {
	s := &Service{dir: dir, cache: map[string]cacheRow{}, now: time.Now}
	s.loadBatch()
	return s
}

func IsTablet(it Item) bool {
	cls := strings.ToLower(it.ItemClass + " " + it.TradeCategory + " " + it.BaseType + " " + it.Name)
	if strings.Contains(cls, "tablet") || strings.Contains(it.ItemClass, "碑牌") || strings.Contains(it.ItemClass, "石板") || strings.Contains(it.TradeCategory, "map.tablet") {
		return true
	}
	if strings.Contains(it.BaseType, "碑牌") || strings.Contains(it.Name, "碑牌") || strings.Contains(it.BaseType, "石板") || strings.Contains(it.Name, "石板") {
		return true
	}
	return it.TabletUses != nil
}

func nameTW(it Item) string {
	n := strings.TrimSpace(it.BaseType)
	if n == "" {
		n = strings.TrimSpace(it.Name)
	}
	if tradeq.HasHan(n) {
		return n
	}
	if en := strings.TrimSpace(it.EnBaseType); en != "" {
		if tw := gamedict.BaseTW(en); tradeq.HasHan(tw) {
			return tw
		}
	}
	return "這張碑牌"
}

func usesOf(it Item) int {
	if it.TabletUses != nil {
		return *it.TabletUses
	}
	return 0
}

func rarityKey(r string) string {
	switch strings.ToLower(strings.TrimSpace(r)) {
	case "magic":
		return "magic"
	case "rare":
		return "rare"
	case "unique":
		return "unique"
	default:
		return "normal"
	}
}

func actionTW(a string) string {
	switch a {
	case ActionList:
		return "掛市集"
	case ActionCraft:
		return "繼續加工"
	case ActionKeep:
		return "留給自己用"
	case ActionWait:
		return "先不要動"
	default:
		return "不要報價"
	}
}

func DecideFromEvidence(it Item, st tradeq.Stats, ev Evidence) Decision {
	d := Decision{
		OK:           true,
		Source:       SourceRules,
		SourceTW:     "碑牌規則決策",
		NameTW:       nameTW(it),
		NameEN:       strings.TrimSpace(it.EnName),
		BaseEN:       ResolveEnglishBase(it),
		Uses:         usesOf(it),
		Trade2Calls:  ev.TradeCalls,
		UsedCache:    ev.UsedCache,
		RateLimited:  ev.RateLimited,
		Cloudflare:   ev.Cloudflare,
		QueryFailed:  ev.QueryFailed,
		QuerySkipped: ev.QuerySkipped,
		SampleCount:  st.Count,
		Confidence:   tradeq.ConfidenceFor(st.Count),
	}
	if ev.UsedCache {
		d.Source = SourceCache
		d.SourceTW = "快取市集掛單"
	}
	if !IsTablet(it) {
		d.Action = ActionNone
		d.ActionTW = actionTW(d.Action)
		d.Confidence = "高"
		d.TitleTW = "這不是碑牌"
		d.SummaryTW = "剪貼簿物品不是碑牌。改用裝備估價或底材決策。"
		d.Reasons = []string{"物品種類不是碑牌。"}
		d.Steps = []string{"把滑鼠移到碑牌上再按熱鍵。"}
		return finish(d)
	}

	enough := st.HasMedian && st.Count >= tradeq.MinComparable && !ev.Insufficient
	if enough {
		d.ListAmount = st.Median
		d.Currency = st.Currency
		d.ListPrice = tradeq.FormatPrice(st.Median, st.Currency)
		if d.BaseEN != "" {
			d.Reasons = append(d.Reasons, fmt.Sprintf("同基底、剩餘 %d 次的可比掛單 %d 筆，中位 %s。", d.Uses, st.Count, d.ListPrice))
		} else {
			d.Reasons = append(d.Reasons, fmt.Sprintf("未限定種類的碑牌掛單 %d 筆，中位 %s。種類無法辨識，不能說是同一種碑牌。", st.Count, d.ListPrice))
		}
	} else if st.Count > 0 {
		d.Insufficient = true
		d.Reasons = append(d.Reasons, "同款碑牌掛單不足兩筆，不報價，也不會發明價格。")
	} else if ev.Searched || ev.UsedCache {
		d.Reasons = append(d.Reasons, "市集搜尋沒有回傳可比掛單，不會發明價格。")
	} else if ev.QuerySkipped {
		d.Reasons = append(d.Reasons, "這次沒有查市集，不能說市集上沒有可比掛單。")
	} else {
		d.Reasons = append(d.Reasons, "這次沒有查市集，不能說市集上沒有可比掛單。")
	}

	if d.Uses > 0 {
		d.Reasons = append(d.Reasons, fmt.Sprintf("剩餘使用次數 %d 次。", d.Uses))
	}
	if _, omitted := modSearchFilters(it.Mods); len(omitted) > 0 {
		d.Reasons = append(d.Reasons, fmt.Sprintf("有 %d 條詞綴未納入可比搜尋。", len(omitted)))
	}
	rk := rarityKey(it.Rarity)
	switch rk {
	case "normal":
		d.Reasons = append(d.Reasons, "這張是普通碑牌。")
	case "magic":
		d.Reasons = append(d.Reasons, "這張是魔法碑牌。")
	case "rare":
		d.Reasons = append(d.Reasons, "這張是稀有碑牌。")
	}

	craft := craftAdvice(it)
	if craft != "" && !it.Corrupted {
		d.Action = ActionCraft
		d.CraftPath = craft
		d.CraftNote = craftNote(craft)
		d.TitleTW = "用" + craft + "繼續加工"
		d.SummaryTW = fmt.Sprintf("這張「%s」還能加工。立刻用%s，不要現在掛市集。", d.NameTW, craft)
		if ev.RateLimited {
			d.Reasons = append(d.Reasons, "市集限流，加工不需要價格。")
		}
		if ev.Cloudflare {
			d.Reasons = append(d.Reasons, "市集需要驗證，加工不需要價格。")
		}
		if d.ListPrice != "" {
			d.SummaryTW += "加工完成後再估；現在的 " + d.ListPrice + " 是現況樣本，不是加工後售價。"
			d.ListPrice, d.ListAmount = "", 0
		}
		d.Steps = []string{"對這張碑牌使用" + craft + "。", "加工後再按熱鍵，我會告訴你掛還是留給自己用。"}
		if ev.UsedCache {
			d.Reasons = append(d.Reasons, "這次沿用 20 分鐘內查過的掛單，沒有再打 Trade2。")
		}
		return finish(d)
	}

	if ev.Cloudflare && st.Count == 0 {
		d.Action = ActionWait
		d.TitleTW = "先驗證市集，再估這張碑牌"
		d.SummaryTW = "國際服市集需要 Cloudflare 驗證。先按驗證，通過後再複製這張碑牌。"
		d.Reasons = append(d.Reasons, "Trade2 回傳需要驗證，沒有取得掛單樣本。")
		d.Steps = []string{"按標題列「驗證」。", "通過後再複製這張碑牌。"}
		d.ListPrice, d.ListAmount = "", 0
		return finish(d)
	}
	if ev.RateLimited && st.Count == 0 {
		d.Action = ActionWait
		d.TitleTW = "市集限流，先不要再查"
		d.SummaryTW = "Trade2 回傳 HTTP 429。這張先留著，等幾秒後再估。"
		d.Reasons = append(d.Reasons, "沒有可用快取，也不會發明價格。")
		d.Steps = []string{"這張先留在背包。", "等幾秒後再複製一次。"}
		return finish(d)
	}
	if ev.QueryFailed && st.Count == 0 {
		d.Action = ActionWait
		d.TitleTW = "價格尚未查到，先不要丟"
		d.SummaryTW = "市集查詢失敗，這次沒有查到價格。現在不要當沒人要而丟掉。"
		d.Reasons = append(d.Reasons, "Trade2 沒有回傳可用掛單。")
		d.Steps = []string{"這張先留在背包。", "稍後再複製一次。"}
		return finish(d)
	}

	switch {
	case enough && d.ListPrice != "":
		d.Action = ActionList
		d.TitleTW = "掛 " + d.ListPrice
		d.SummaryTW = fmt.Sprintf("這張「%s」剩餘 %d 次，按可比掛單掛 %s。", d.NameTW, d.Uses, d.ListPrice)
		d.Steps = []string{"在市集以 " + d.ListPrice + " 掛出這張碑牌。", "不要改遊戲內掛價熱鍵以外的操作，本程式不會代你上架。"}
	default:
		d.Action = ActionKeep
		d.TitleTW = "留給自己用，不要掛市集"
		if ev.Searched || ev.UsedCache {
			d.SummaryTW = fmt.Sprintf("這張「%s」沒有足夠可比掛單，不會發明價格。拿去刷圖自己用。", d.NameTW)
		} else {
			d.SummaryTW = fmt.Sprintf("這張「%s」這次沒有查到市集樣本，不會發明價格。先留給自己用。", d.NameTW)
		}
		d.Steps = []string{"把這張碑牌留在地圖裝置自己用。", "現在不要掛市集。"}
		d.ListPrice, d.ListAmount = "", 0
	}
	if ev.UsedCache {
		d.Reasons = append(d.Reasons, "這次沿用 20 分鐘內查過的掛單，沒有再打 Trade2。")
	}
	return finish(d)
}

func craftAdvice(it Item) string {
	if it.Corrupted {
		return ""
	}
	rk := rarityKey(it.Rarity)
	if rk == "normal" {
		return "點金石"
	}
	if rk == "magic" {
		return "富豪石"
	}
	return ""
}

func craftNote(orb string) string {
	if orb == "點金石" {
		return "普通碑牌用點金石做成稀有，再估一次。"
	}
	if orb == "富豪石" {
		return "魔法碑牌用富豪石做成稀有，再估一次。"
	}
	return ""
}

func finish(d Decision) Decision {
	d.OK = true
	d.ActionTW = actionTW(d.Action)
	d.TitleTW = strings.TrimSpace(d.TitleTW)
	d.SummaryTW = strings.TrimSpace(d.SummaryTW)
	d.Reasons = tradeq.SanitizeLines(d.Reasons, 6)
	d.Steps = tradeq.SanitizeLines(d.Steps, 6)
	if d.Confidence == "" {
		d.Confidence = "中"
	}
	return d
}

func cacheKey(league string, it Item) string {
	mods := strings.Join(it.Mods, ";")
	return strings.ToLower(strings.TrimSpace(league) + "|" + strings.TrimSpace(it.EnBaseType) + "|" + rarityKey(it.Rarity) + "|" + fmt.Sprintf("%d", usesOf(it)) + "|" + mods)
}

func (s *Service) Decide(ctx context.Context, searcher Searcher, req DecideRequest) DecideResponse {
	league := strings.TrimSpace(req.League)
	if league == "" {
		league = DefaultLeague
	}
	it := req.Item
	if en := ResolveEnglishBase(it); en != "" {
		it.EnBaseType = en
	}
	if tw := gamedict.BaseTW(it.EnBaseType); tw != "" && !tradeq.HasHan(it.BaseType) {
		it.BaseType = tw
	}
	listings := req.Listings
	supplied := len(listings) > 0
	ev := Evidence{}
	if !supplied && IsTablet(it) && searcher != nil {
		key := cacheKey(league, it)
		if !req.Refresh && s != nil {
			s.mu.Lock()
			row, ok := s.cache[key]
			s.mu.Unlock()
			if ok && s.now().Sub(row.At) < CacheTTL {
				st := tradeq.Summarize(row.Listings)
				d := DecideFromEvidence(it, st, Evidence{UsedCache: true, Searched: true})
				return s.wrap(d, 0, req.AddToBatch)
			}
		}
		body, err := BuildSearchQuery(it)
		if err == nil {
			ev.Searched = true
			res := tradeq.Search(ctx, searcher, league, body, tradeq.MaxFetchIDs)
			ev.TradeCalls = res.Calls
			if res.Err != nil {
				if errors.Is(res.Err, tradeq.ErrRateLimited) {
					ev.RateLimited = true
				} else if errors.Is(res.Err, tradeq.ErrCloudflare) {
					ev.Cloudflare = true
				} else {
					ev.QueryFailed = true
				}
			}
			listings = res.Listings
			if len(listings) > 0 && len(listings) < tradeq.MinComparable && res.Total < tradeq.MinComparable {
				ev.Insufficient = true
			}
			if res.Err == nil && s != nil {
				s.mu.Lock()
				if s.cache == nil {
					s.cache = map[string]cacheRow{}
				}
				s.cache[key] = cacheRow{Listings: listings, At: s.now()}
				s.mu.Unlock()
			}
		} else {
			ev.QuerySkipped = true
			ev.QueryFailed = true
		}
	} else if !supplied && IsTablet(it) && searcher == nil {
		ev.QuerySkipped = true
	}
	st := tradeq.Summarize(listings)
	if supplied && st.Count < tradeq.MinComparable {
		ev.Insufficient = true
	}
	if supplied {
		ev.Searched = true
	}
	d := DecideFromEvidence(it, st, ev)
	return s.wrap(d, ev.TradeCalls, req.AddToBatch)
}

func (s *Service) wrap(d Decision, calls int, add bool) DecideResponse {
	if s != nil {
		s.mu.Lock()
		s.last = d
		s.mu.Unlock()
		if add {
			s.addBatch(d)
		}
	}
	return DecideResponse{OK: true, Decision: d, Batch: s.Batch(), Trade2Calls: calls}
}

func (s *Service) AddLastToBatch() BatchSummary {
	if s == nil {
		return BatchSummary{OK: true, Disclaimer: batchDisclaimer()}
	}
	s.mu.Lock()
	d := s.last
	s.mu.Unlock()
	s.addBatch(d)
	return s.Batch()
}

func (s *Service) addBatch(d Decision) {
	if s == nil || d.Action == ActionNone || d.NameTW == "" {
		return
	}
	ent := BatchEntry{
		Key:        batchKey(d),
		NameTW:     d.NameTW,
		Uses:       d.Uses,
		Action:     d.Action,
		ActionTW:   d.ActionTW,
		TitleTW:    d.TitleTW,
		ListPrice:  d.ListPrice,
		ListAmount: d.ListAmount,
		Currency:   d.Currency,
		AddedAt:    s.now().Format(time.RFC3339),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, old := range s.batch {
		if old.Key == ent.Key {
			s.batch[i] = ent
			s.saveBatchLocked()
			return
		}
	}
	s.batch = append([]BatchEntry{ent}, s.batch...)
	if len(s.batch) > MaxBatch {
		s.batch = s.batch[:MaxBatch]
	}
	s.saveBatchLocked()
}

func batchKey(d Decision) string {
	return strings.ToLower(d.NameTW) + "|" + fmt.Sprintf("%d", d.Uses) + "|" + d.Action + "|" + d.ListPrice
}

func (s *Service) Batch() BatchSummary {
	if s == nil {
		return BatchSummary{OK: true, Disclaimer: batchDisclaimer()}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return summarizeBatch(s.batch)
}

func (s *Service) ClearBatch() BatchSummary {
	if s == nil {
		return BatchSummary{OK: true, Disclaimer: batchDisclaimer()}
	}
	s.mu.Lock()
	s.batch = nil
	s.saveBatchLocked()
	s.mu.Unlock()
	return s.Batch()
}

func summarizeBatch(entries []BatchEntry) BatchSummary {
	out := BatchSummary{OK: true, Count: len(entries), Entries: entries, Disclaimer: batchDisclaimer()}
	totals := map[string]float64{}
	for _, e := range entries {
		if e.ListAmount > 0 && e.Currency != "" {
			totals[e.Currency] += e.ListAmount
			out.Priced++
		}
	}
	if len(totals) == 1 {
		for cur, amt := range totals {
			out.TotalTW = tradeq.FormatPrice(amt, cur)
		}
	} else if len(totals) > 1 {
		parts := make([]string, 0, len(totals))
		for cur, amt := range totals {
			parts = append(parts, tradeq.FormatPrice(amt, cur))
		}
		out.TotalTW = strings.Join(parts, " + ")
	}
	return out
}

func batchDisclaimer() string {
	return "批次合計只加有真實掛單價格的碑牌。沒有樣本的不會發明數字。不會在物品欄上畫價格，也不會代你點通貨或上架。按「加入批次」才會列入。"
}

func (s *Service) batchPath() string {
	return filepath.Join(s.dir, "tablet_batch.json")
}

func (s *Service) loadBatch() {
	if s == nil || s.dir == "" {
		return
	}
	b, err := os.ReadFile(s.batchPath())
	if err != nil {
		return
	}
	var entries []BatchEntry
	if json.Unmarshal(b, &entries) != nil {
		return
	}
	s.batch = entries
}

func (s *Service) saveBatchLocked() {
	if s == nil || s.dir == "" {
		return
	}
	_ = os.MkdirAll(s.dir, 0o755)
	b, err := json.MarshalIndent(s.batch, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(s.batchPath(), append(b, '\n'), 0o600)
}

var numInMod = regexp.MustCompile(`-?\d+(?:\.\d+)?`)

func BuildSearchQuery(it Item) ([]byte, error) {
	base := ResolveEnglishBase(it)
	q := map[string]any{
		"status": map[string]any{"option": "securable"},
		"stats":  []any{map[string]any{"type": "and", "filters": []any{}}},
	}
	if IsASCIIBase(base) {
		q["type"] = base
	}
	filters := []any{}
	if uses := usesOf(it); uses > 0 {
		filters = append(filters, map[string]any{
			"id": usesStatID, "disabled": false,
			"value": map[string]any{"min": uses, "max": uses},
		})
	}
	modFilters, _ := modSearchFilters(it.Mods)
	filters = append(filters, modFilters...)
	q["stats"] = []any{map[string]any{"type": "and", "filters": filters}}
	typeFilters := map[string]any{
		"category": map[string]any{"option": "map.tablet"},
	}
	if rk := rarityKey(it.Rarity); rk != "" {
		typeFilters["rarity"] = map[string]any{"option": rk}
	}
	q["filters"] = map[string]any{
		"type_filters":  map[string]any{"filters": typeFilters},
		"trade_filters": map[string]any{"filters": map[string]any{"collapse": map[string]any{"option": "true"}}},
	}
	return json.Marshal(map[string]any{"query": q, "sort": map[string]any{"price": "asc"}})
}

func isPropertyModLine(s string) bool {
	t := strings.ToLower(strings.TrimSpace(s))
	for _, p := range []string{
		"剩餘使用次數", "剩余使用次数", "剩餘次數", "剩余次数",
		"uses remaining", "物品等級", "物品等级", "item level",
	} {
		pl := strings.ToLower(p)
		if !strings.HasPrefix(t, pl) {
			continue
		}
		rest := strings.TrimSpace(t[len(pl):])
		if rest == "" || strings.HasPrefix(rest, ":") || strings.HasPrefix(rest, "：") {
			return true
		}
		if rest != "" && rest[0] >= '0' && rest[0] <= '9' {
			return true
		}
	}
	return false
}

func firstPositive(mod string) (float64, bool) {
	m := numInMod.FindString(mod)
	if m == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(m, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func modSearchFilters(mods []string) (filters []any, omitted []string) {
	seenStat := map[string]bool{}
	for _, mod := range mods {
		mod = strings.TrimSpace(mod)
		if mod == "" || isPropertyModLine(mod) {
			continue
		}
		hit := gamedict.LookupStatMatch(mod)
		if hit.ID == "" || seenStat[hit.ID] {
			if hit.ID == "" {
				omitted = append(omitted, mod)
			}
			continue
		}
		seenStat[hit.ID] = true
		f := map[string]any{"id": hit.ID, "disabled": false}
		n, ok := firstPositive(mod)
		if gamedict.DecreaseLine(mod) && hit.Flipped {
			if !ok {
				n = 1
			}
			f["value"] = map[string]any{"max": -n}
		} else if ok {
			f["value"] = map[string]any{"min": n}
		} else {
			f["value"] = map[string]any{"min": 1}
		}
		filters = append(filters, f)
	}
	return filters, omitted
}
