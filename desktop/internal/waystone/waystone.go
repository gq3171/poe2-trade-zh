package waystone

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"poe2-price-checker/internal/gamedict"
	"poe2-price-checker/internal/tradeq"
)

const (
	ActionRun    = "run"
	ActionReroll = "reroll"
	ActionSell   = "sell"
	ActionWait   = "wait"
	ActionNone   = "no_quote"

	DefaultLeague = "Conquerors of Wraeclast"
	CacheTTL      = 20 * time.Minute
)

type Searcher = tradeq.Searcher

type Item struct {
	RawText             string   `json:"rawText,omitempty"`
	Name                string   `json:"name,omitempty"`
	BaseType            string   `json:"baseType,omitempty"`
	EnBaseType          string   `json:"enBaseType,omitempty"`
	Rarity              string   `json:"rarity,omitempty"`
	ItemClass           string   `json:"itemClass,omitempty"`
	TradeCategory       string   `json:"tradeCategory,omitempty"`
	Corrupted           bool     `json:"corrupted"`
	WaystoneTier        *int     `json:"waystoneTier,omitempty"`
	MapPackSize         *int     `json:"mapPackSize,omitempty"`
	MapIIR              *int     `json:"mapIIR,omitempty"`
	MapRareMonsters     *int     `json:"mapRareMonsters,omitempty"`
	MapBonus            *int     `json:"mapBonus,omitempty"`
	WaystoneDeliriumPct *int     `json:"waystoneDeliriumPct,omitempty"`
	WaystoneBrickMods   []string `json:"waystoneBrickMods,omitempty"`
}

type Decision struct {
	OK          bool     `json:"ok"`
	Action      string   `json:"action"`
	ActionTW    string   `json:"actionTw"`
	Confidence  string   `json:"confidence"`
	TitleTW     string   `json:"titleTw"`
	SummaryTW   string   `json:"summaryTw"`
	Reasons     []string `json:"reasons"`
	Steps       []string `json:"steps"`
	ListPrice   string   `json:"listPrice,omitempty"`
	ListAmount  float64  `json:"listAmount,omitempty"`
	Currency    string   `json:"currency,omitempty"`
	SampleCount int      `json:"sampleCount,omitempty"`
	Tier        int      `json:"tier,omitempty"`
	BrickMods   []string `json:"brickMods,omitempty"`
	BrickCount  int      `json:"brickCount,omitempty"`
	Source      string   `json:"source"`
	SourceTW    string   `json:"sourceTw"`
	UsedCache   bool     `json:"usedCache,omitempty"`
	RateLimited bool     `json:"rateLimited,omitempty"`
	Cloudflare  bool     `json:"cloudflare,omitempty"`
	QueryFailed bool     `json:"queryFailed,omitempty"`
	Trade2Calls int      `json:"trade2Calls"`
}

type Evidence struct {
	UsedCache    bool
	RateLimited  bool
	Cloudflare   bool
	QueryFailed  bool
	Insufficient bool
	Searched     bool
	TradeCalls   int
}

type DecideRequest struct {
	League   string               `json:"league"`
	Refresh  bool                 `json:"refresh,omitempty"`
	Item     Item                 `json:"item"`
	Listings []tradeq.Listing     `json:"listings,omitempty"`
	Rates    tradeq.CurrencyRates `json:"-"`
}

type DecideResponse struct {
	OK          bool     `json:"ok"`
	Decision    Decision `json:"decision"`
	Trade2Calls int      `json:"trade2Calls"`
}

type Service struct {
	mu    sync.Mutex
	cache map[string]cacheRow
	now   func() time.Time
}

type cacheRow struct {
	Listings []tradeq.Listing
	At       time.Time
}

func NewService() *Service {
	return &Service{cache: map[string]cacheRow{}, now: time.Now}
}

func IsWaystone(it Item) bool {
	if it.WaystoneTier != nil {
		return true
	}
	s := strings.ToLower(it.ItemClass + " " + it.TradeCategory + " " + it.BaseType + " " + it.Name)
	return strings.Contains(s, "waystone") || strings.Contains(it.ItemClass, "換界石") || strings.Contains(it.ItemClass, "换界石") || strings.Contains(it.TradeCategory, "map.waystone")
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
	if it.WaystoneTier != nil {
		return fmt.Sprintf("T%d 換界石", *it.WaystoneTier)
	}
	return "這張換界石"
}

func tierOf(it Item) int {
	if it.WaystoneTier != nil {
		return *it.WaystoneTier
	}
	return 0
}

func brickList(it Item) []string {
	out := make([]string, 0, len(it.WaystoneBrickMods))
	seen := map[string]struct{}{}
	for _, raw := range it.WaystoneBrickMods {
		s := strings.TrimSpace(gamedict.ModLineTW(raw))
		if s == "" {
			s = strings.TrimSpace(raw)
		}
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func brickSeverity(mod string) int {
	s := strings.ToLower(mod)
	severe := []string{
		"玩家最大", "maximum player resistances", "無法回復", "cannot regenerate",
		"無法偷取", "cannot leech", "怪物穿透", "monsters penetrate",
	}
	for _, k := range severe {
		if strings.Contains(s, k) {
			return 2
		}
	}
	medium := []string{"恢復率降低", "less recovery", "怪物", "critical", "暴擊"}
	for _, k := range medium {
		if strings.Contains(s, k) {
			return 1
		}
	}
	return 1
}

func shouldReroll(bricks []string, corrupted bool) bool {
	if len(bricks) == 0 || corrupted {
		return false
	}
	score := 0
	for _, b := range bricks {
		score += brickSeverity(b)
	}
	return len(bricks) >= 2 || score >= 2
}

func actionTW(a string) string {
	switch a {
	case ActionRun:
		return "拿去跑"
	case ActionReroll:
		return "重骰"
	case ActionSell:
		return "賣掉"
	case ActionWait:
		return "先不要動"
	default:
		return "不要報價"
	}
}

func DecideFromEvidence(it Item, st tradeq.Stats, ev Evidence) Decision {
	d := Decision{
		OK:          true,
		Source:      "rules",
		SourceTW:    "換界石規則決策",
		Tier:        tierOf(it),
		BrickMods:   brickList(it),
		Trade2Calls: ev.TradeCalls,
		UsedCache:   ev.UsedCache,
		RateLimited: ev.RateLimited,
		Cloudflare:  ev.Cloudflare,
		QueryFailed: ev.QueryFailed,
		SampleCount: st.Count,
		Confidence:  tradeq.ConfidenceFor(st.Count),
	}
	d.BrickCount = len(d.BrickMods)
	name := nameTW(it)
	if !IsWaystone(it) {
		d.Action = ActionNone
		d.Confidence = "高"
		d.TitleTW = "這不是換界石"
		d.SummaryTW = "剪貼簿物品不是換界石。改用裝備估價。"
		d.Reasons = []string{"物品種類不是換界石。"}
		d.Steps = []string{"把滑鼠移到換界石上再按熱鍵。"}
		return finish(d)
	}

	if d.BrickCount > 0 {
		d.Reasons = append(d.Reasons, fmt.Sprintf("毒詞 %d 條：%s。", d.BrickCount, strings.Join(d.BrickMods, "；")))
	} else {
		d.Reasons = append(d.Reasons, "沒有偵測到高危毒詞。")
	}
	if d.Tier > 0 {
		d.Reasons = append(d.Reasons, fmt.Sprintf("換界石階級 T%d。", d.Tier))
	}
	if it.WaystoneDeliriumPct != nil && *it.WaystoneDeliriumPct > 0 {
		d.Reasons = append(d.Reasons, fmt.Sprintf("譫妄塗層 %d%%。", *it.WaystoneDeliriumPct))
	}

	exMed, compared := compareExalted(st)
	enough := compared && st.Count >= tradeq.MinComparable && !ev.Insufficient
	if enough {
		d.ListAmount = st.Median
		d.Currency = st.Currency
		d.ListPrice = tradeq.FormatPrice(st.Median, st.Currency)
		d.Reasons = append(d.Reasons, fmt.Sprintf("同階級可比掛單 %d 筆，中位 %s。", st.Count, d.ListPrice))
	} else if st.HasMedian && !compared {
		d.Reasons = append(d.Reasons, fmt.Sprintf("掛單是%s，沒有匯率不能換成崇高石比較，不報賣價。", st.Currency))
	} else if st.Count > 0 {
		d.Reasons = append(d.Reasons, "同階級掛單不足兩筆，不報賣價。")
	} else if ev.Searched || ev.UsedCache {
		d.Reasons = append(d.Reasons, "沒有可比的換界石掛單，不會發明賣價。")
	} else {
		d.Reasons = append(d.Reasons, "這次沒有查市集，不能說市集上沒有可比掛單。")
	}

	reroll := shouldReroll(d.BrickMods, it.Corrupted)
	if reroll {
		d.Action = ActionReroll
		d.TitleTW = "重骰這張換界石"
		d.SummaryTW = fmt.Sprintf("毒詞「%s」會讓這張圖很難跑。用富豪石或點金石重骰，不要拿去跑，也不要掛市集。", strings.Join(d.BrickMods, "、"))
		if ev.RateLimited {
			d.Reasons = append(d.Reasons, "市集限流，重骰不需要價格。")
		}
		if ev.Cloudflare {
			d.Reasons = append(d.Reasons, "市集需要驗證，重骰不需要價格。")
		}
		d.Steps = []string{"對這張換界石重骰，直到高危毒詞消失。", "重骰後再按熱鍵，我會告訴你跑還是賣。"}
		d.ListPrice, d.ListAmount = "", 0
		if ev.UsedCache {
			d.Reasons = append(d.Reasons, "這次沿用 20 分鐘內查過的掛單，沒有再打 Trade2。")
		}
		return finish(d)
	}

	if ev.Cloudflare && st.Count == 0 {
		d.Action = ActionWait
		d.TitleTW = "先驗證市集，再估這張換界石"
		d.SummaryTW = "國際服市集需要 Cloudflare 驗證。先按驗證，通過後再複製。"
		d.Steps = []string{"按標題列「驗證」。", "通過後再複製這張換界石。"}
		d.ListPrice, d.ListAmount = "", 0
		return finish(d)
	}
	if (ev.RateLimited || ev.QueryFailed) && st.Count == 0 {
		d.Action = ActionWait
		d.TitleTW = "價格尚未查到，先不要丟"
		d.SummaryTW = "這次沒有查到市集價格。先留著，不要當垃圾丟掉。"
		d.Steps = []string{"這張先留在背包。", "稍後再複製一次。"}
		d.ListPrice, d.ListAmount = "", 0
		return finish(d)
	}

	cheap := enough && exMed <= 2
	juiced := it.WaystoneDeliriumPct != nil && *it.WaystoneDeliriumPct >= 40 && d.BrickCount == 0

	switch {
	case enough && !cheap && d.BrickCount == 0:
		d.Action = ActionSell
		d.TitleTW = "賣掉，掛 " + d.ListPrice
		d.SummaryTW = fmt.Sprintf("這張「%s」沒有高危毒詞，市集中位 %s。掛這個價賣掉，不要自己跑。", name, d.ListPrice)
		d.Steps = []string{"在市集以 " + d.ListPrice + " 掛出這張換界石。"}
	case juiced:
		d.Action = ActionRun
		d.TitleTW = "拿去跑"
		d.SummaryTW = fmt.Sprintf("這張「%s」沒有高危毒詞，且有譫妄塗層，自己跑比掛單划算。", name)
		d.Steps = []string{"把這張換界石放進地圖裝置跑。"}
		d.ListPrice, d.ListAmount = "", 0
	default:
		d.Action = ActionRun
		d.TitleTW = "拿去跑"
		if it.Corrupted && d.BrickCount > 0 {
			if enough {
				d.SummaryTW = fmt.Sprintf("這張已汙染，毒詞「%s」無法重骰。市集中位 %s，但汙染毒詞不好賣。拿去跑掉。", strings.Join(d.BrickMods, "、"), d.ListPrice)
			} else {
				d.SummaryTW = fmt.Sprintf("這張已汙染，毒詞「%s」無法重骰。拿去跑掉。", strings.Join(d.BrickMods, "、"))
			}
		} else if enough && cheap {
			d.SummaryTW = fmt.Sprintf("市集只要 %s，掛單不划算。這張沒有高危毒詞，拿去跑。", d.ListPrice)
		} else if enough && d.BrickCount > 0 {
			d.SummaryTW = fmt.Sprintf("毒詞「%s」還能跑。市集中位 %s，但有毒詞不好掛。拿去跑。", strings.Join(d.BrickMods, "、"), d.ListPrice)
		} else if enough {
			d.SummaryTW = fmt.Sprintf("這張「%s」市集中位 %s。拿去跑。", name, d.ListPrice)
		} else {
			d.SummaryTW = fmt.Sprintf("這張「%s」沒有足夠可比賣價，不會發明價格。拿去跑。", name)
		}
		d.Steps = []string{"把這張換界石放進地圖裝置跑。", "現在不要掛市集。"}
		if !enough {
			d.ListPrice, d.ListAmount = "", 0
		}
	}
	if ev.UsedCache {
		d.Reasons = append(d.Reasons, "這次沿用 20 分鐘內查過的掛單，沒有再打 Trade2。")
	}
	return finish(d)
}

func compareExalted(st tradeq.Stats) (float64, bool) {
	if st.HasExalted && st.ExaltedMedian > 0 {
		return st.ExaltedMedian, true
	}
	if st.HasMedian && st.Currency == "崇高石" && st.Median > 0 {
		return st.Median, true
	}
	return 0, false
}

func finish(d Decision) Decision {
	d.OK = true
	d.ActionTW = actionTW(d.Action)
	d.Reasons = tradeq.SanitizeLines(d.Reasons, 6)
	d.Steps = tradeq.SanitizeLines(d.Steps, 6)
	if d.Confidence == "" {
		d.Confidence = "中"
	}
	return d
}

func (s *Service) Decide(ctx context.Context, searcher Searcher, req DecideRequest) DecideResponse {
	league := strings.TrimSpace(req.League)
	if league == "" {
		league = DefaultLeague
	}
	it := req.Item
	listings := req.Listings
	supplied := len(listings) > 0
	ev := Evidence{}
	if !supplied && IsWaystone(it) && searcher != nil && (IsASCIIBase(it.EnBaseType) || tierOf(it) > 0) {
		key := fmt.Sprintf("%s|t%d|%s", league, tierOf(it), rarityKey(it.Rarity))
		if !req.Refresh && s != nil {
			s.mu.Lock()
			row, ok := s.cache[key]
			s.mu.Unlock()
			if ok && s.now().Sub(row.At) < CacheTTL {
				st := tradeq.SummarizeForCompare(row.Listings, req.Rates)
				d := DecideFromEvidence(it, st, Evidence{UsedCache: true, Searched: true})
				return DecideResponse{OK: true, Decision: d, Trade2Calls: 0}
			}
		}
		body, err := BuildSearchQuery(it)
		if err == nil {
			res := tradeq.Search(ctx, searcher, league, body, tradeq.MaxFetchIDs)
			ev.Searched = true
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
			ev.QueryFailed = true
		}
	}
	st := tradeq.SummarizeForCompare(listings, req.Rates)
	if supplied {
		ev.Searched = true
		if st.Count < tradeq.MinComparable {
			ev.Insufficient = true
		}
	}
	d := DecideFromEvidence(it, st, ev)
	return DecideResponse{OK: true, Decision: d, Trade2Calls: ev.TradeCalls}
}

func IsASCIIBase(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	hasLetter := false
	for _, r := range s {
		if unicode.In(r, unicode.Han) {
			return false
		}
		if unicode.IsLetter(r) {
			hasLetter = true
		}
	}
	return hasLetter
}

func BuildSearchQuery(it Item) ([]byte, error) {
	q := map[string]any{
		"status": map[string]any{"option": "securable"},
		"stats":  []any{map[string]any{"type": "and", "filters": []any{}}},
	}
	if IsASCIIBase(it.EnBaseType) {
		q["type"] = strings.TrimSpace(it.EnBaseType)
	}
	typeFilters := map[string]any{
		"category": map[string]any{"option": "map.waystone"},
	}
	if rk := rarityKey(it.Rarity); rk != "" {
		typeFilters["rarity"] = map[string]any{"option": rk}
	}
	mapFilters := map[string]any{}
	if t := tierOf(it); t > 0 {
		mapFilters["map_tier"] = map[string]any{"min": t, "max": t}
	}
	filters := map[string]any{
		"type_filters":  map[string]any{"filters": typeFilters},
		"trade_filters": map[string]any{"filters": map[string]any{"collapse": map[string]any{"option": "true"}}},
	}
	if len(mapFilters) > 0 {
		filters["map_filters"] = map[string]any{"filters": mapFilters}
	}
	q["filters"] = filters
	return json.Marshal(map[string]any{"query": q, "sort": map[string]any{"price": "asc"}})
}
