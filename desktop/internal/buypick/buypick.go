package buypick

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"poe2-price-checker/internal/gamedict"
	"poe2-price-checker/internal/trade"
	"poe2-price-checker/internal/tradeq"
)

const (
	ActionBuy     = "buy"
	ActionWait    = "wait"
	MaxQueries    = 4
	DefaultLeague = "Conquerors of Wraeclast"
)

type Searcher = tradeq.Searcher

type StatNeed struct {
	ID     string  `json:"id"`
	EN     string  `json:"en,omitempty"`
	TW     string  `json:"tw,omitempty"`
	Min    float64 `json:"min,omitempty"`
	HasMin bool    `json:"hasMin,omitempty"`
	Alias  string  `json:"alias,omitempty"`
}

type ParsedNeed struct {
	Raw         string     `json:"raw"`
	Category    string     `json:"category,omitempty"`
	CategoryTW  string     `json:"categoryTw,omitempty"`
	BaseEN      string     `json:"baseEn,omitempty"`
	BaseTW      string     `json:"baseTw,omitempty"`
	Stats       []StatNeed `json:"stats,omitempty"`
	MaxAmount   float64    `json:"maxAmount,omitempty"`
	MaxCurrency string     `json:"maxCurrency,omitempty"`
	QueryJSON   []byte     `json:"-"`
	PastedQuery bool       `json:"pastedQuery,omitempty"`
	SlangUsed   []string   `json:"slangUsed,omitempty"`
	NoteTW      string     `json:"noteTw,omitempty"`
}

type Pick struct {
	OK          bool       `json:"ok"`
	Action      string     `json:"action"`
	ActionTW    string     `json:"actionTw"`
	Confidence  string     `json:"confidence"`
	TitleTW     string     `json:"titleTw"`
	SummaryTW   string     `json:"summaryTw"`
	Reasons     []string   `json:"reasons"`
	Steps       []string   `json:"steps"`
	PriceTW     string     `json:"priceTw,omitempty"`
	Amount      float64    `json:"amount,omitempty"`
	Currency    string     `json:"currency,omitempty"`
	Account     string     `json:"account,omitempty"`
	ItemNameTW  string     `json:"itemNameTw,omitempty"`
	Whisper     string     `json:"whisper,omitempty"`
	Reasonable  bool       `json:"reasonable"`
	SampleCount int        `json:"sampleCount,omitempty"`
	QueryCount  int        `json:"queryCount"`
	Parsed      ParsedNeed `json:"parsed"`
	SourceTW    string     `json:"sourceTw"`
	RateLimited bool       `json:"rateLimited,omitempty"`
	Cloudflare  bool       `json:"cloudflare,omitempty"`
	QueryFailed bool       `json:"queryFailed,omitempty"`
	Yielded     bool       `json:"yielded,omitempty"`
	DroppedMods []string   `json:"droppedMods,omitempty"`
}

type Request struct {
	League   string           `json:"league"`
	Text     string           `json:"text"`
	Query    json.RawMessage  `json:"query,omitempty"`
	Listings []tradeq.Listing `json:"listings,omitempty"`
}

var (
	priceRe   = regexp.MustCompile(`(?i)(?:最高|不要超過|不超过|最多|budget|max)\s*([0-9]+(?:\.[0-9]+)?)\s*(崇高石|神聖石|神圣石|混沌石|exalted(?:\s*orb)?|exalts?|ex|divine(?:\s*orb)?|chaos(?:\s*orb)?)?`)
	numStatRe = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*(%?)`)
)

type slot struct {
	Keys []string
	Cat  string
	TW   string
}

var slots = []slot{
	{[]string{"胸甲", "身體護甲", "身体护甲", "chest", "body armour"}, "armour.chest", "胸甲"},
	{[]string{"頭盔", "头盔", "helmet"}, "armour.helmet", "頭盔"},
	{[]string{"手套", "gloves"}, "armour.gloves", "手套"},
	{[]string{"鞋子", "靴子", "boots"}, "armour.boots", "鞋子"},
	{[]string{"盾", "shield"}, "armour.shield", "盾牌"},
	{[]string{"項鍊", "项链", "護身符", "amulet"}, "accessory.amulet", "項鍊"},
	{[]string{"戒指", "ring"}, "accessory.ring", "戒指"},
	{[]string{"腰帶", "腰带", "belt"}, "accessory.belt", "腰帶"},
	{[]string{"法杖", "wand"}, "weapon.wand", "法杖"},
	{[]string{"長杖", "长杖", "staff"}, "weapon.staff", "長杖"},
	{[]string{"弓", "bow"}, "weapon.bow", "弓"},
	{[]string{"法器", "focus"}, "armour.focus", "法器"},
	{[]string{"箭袋", "quiver"}, "armour.quiver", "箭袋"},
	{[]string{"珠寶", "珠宝", "jewel"}, "jewel", "珠寶"},
}

func ParseNeed(text string) ParsedNeed {
	p := ParsedNeed{Raw: strings.TrimSpace(text)}
	if p.Raw == "" {
		p.NoteTW = "沒有輸入需求。"
		return p
	}
	if looksLikeQueryJSON(p.Raw) {
		p.PastedQuery = true
		p.QueryJSON = []byte(p.Raw)
		p.NoteTW = "使用你貼上的市集搜尋。"
		return p
	}
	work := p.Raw
	if m := priceRe.FindStringSubmatch(work); len(m) >= 2 {
		p.MaxAmount, _ = strconv.ParseFloat(m[1], 64)
		if len(m) >= 3 && strings.TrimSpace(m[2]) != "" {
			p.MaxCurrency = tradeq.CurrencyTW(m[2])
		}
		work = strings.TrimSpace(priceRe.ReplaceAllString(work, " "))
	}
	for _, sl := range slots {
		for _, k := range sl.Keys {
			if strings.Contains(work, k) {
				p.Category = sl.Cat
				p.CategoryTW = sl.TW
				break
			}
		}
		if p.Category != "" {
			break
		}
	}
	tokens := splitNeed(work)
	used := map[string]bool{}
	for _, tok := range tokens {
		if tradeq.KnownCurrency(tok) {
			continue
		}
		if en := gamedict.CanonicalBaseEN(tok); en != "" && p.BaseEN == "" && !looksLikeCurrencyBase(en) {
			p.BaseEN = en
			p.BaseTW = gamedict.BaseTW(en)
			continue
		}
		if targets := slangTargets(tok); len(targets) > 0 {
			for i, en := range targets {
				id, tw, _ := gamedict.LookupStat(en)
				if id == "" {
					continue
				}
				if used[id] {
					continue
				}
				used[id] = true
				st := StatNeed{ID: id, EN: en, TW: tw, Alias: tok}
				if i == 0 {
					if min, ok := nearbyMin(work, tok); ok {
						st.Min = min
						st.HasMin = true
					}
				}
				p.Stats = append(p.Stats, st)
				p.SlangUsed = append(p.SlangUsed, tok)
			}
			continue
		}
		id, tw, tmpl := gamedict.LookupStat(tok)
		if id != "" && !used[id] {
			used[id] = true
			st := StatNeed{ID: id, EN: tmpl, TW: tw}
			if min, ok := nearbyMin(work, tok); ok {
				st.Min = min
				st.HasMin = true
			}
			p.Stats = append(p.Stats, st)
		}
	}
	if len(p.Stats) > 4 {
		p.Stats = p.Stats[:4]
	}
	if p.Category == "" && p.BaseEN == "" && len(p.Stats) == 0 {
		p.NoteTW = "無法從這句話對到官方部位或詞綴。改寫成例如「要一件有精魂和生命的胸甲」。"
	}
	return p
}

func looksLikeCurrencyBase(en string) bool {
	low := strings.ToLower(en)
	return strings.Contains(low, "orb") || strings.Contains(low, "shard") || strings.HasSuffix(low, " stone")
}

func intelligible(p ParsedNeed) bool {
	return p.PastedQuery || p.Category != "" || p.BaseEN != "" || len(p.Stats) > 0
}

func looksLikeQueryJSON(s string) bool {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "{") {
		return false
	}
	var obj map[string]any
	if json.Unmarshal([]byte(s), &obj) != nil {
		return false
	}
	_, hasQ := obj["query"]
	return hasQ
}

func splitNeed(s string) []string {
	repl := strings.NewReplacer("、", " ", "，", " ", ",", " ", "和", " ", "與", " ", "与", " ", "有", " ", "的", " ", "要", " ", "一件", " ", "一個", " ", "一个", " ")
	s = repl.Replace(s)
	fields := strings.Fields(s)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" || len([]rune(f)) < 1 {
			continue
		}
		if _, err := strconv.ParseFloat(f, 64); err == nil {
			continue
		}
		out = append(out, f)
	}
	return out
}

func nearbyMin(raw, tok string) (float64, bool) {
	i := strings.Index(raw, tok)
	if i < 0 {
		return 0, false
	}
	window := raw
	if i >= 8 {
		window = raw[i-8:]
	}
	if len(window) > len(tok)+16 {
		window = window[:len(tok)+16]
	}
	m := numStatRe.FindStringSubmatch(window)
	if len(m) < 2 {
		return 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

func BuildQuery(p ParsedNeed, relax int) ([]byte, error) {
	if p.PastedQuery && len(p.QueryJSON) > 0 {
		return p.QueryJSON, nil
	}
	stats := p.Stats
	filters := make([]any, 0, len(stats))
	for _, st := range stats {
		if st.ID == "" {
			continue
		}
		f := map[string]any{"id": st.ID, "disabled": false}
		if st.HasMin && relax == 0 {
			f["value"] = map[string]any{"min": st.Min}
		} else {
			f["value"] = map[string]any{"min": 1}
		}
		filters = append(filters, f)
	}
	q := map[string]any{
		"status": map[string]any{"option": "securable"},
		"stats":  []any{map[string]any{"type": "and", "filters": filters}},
	}
	if p.BaseEN != "" && relax < 3 {
		q["type"] = p.BaseEN
	}
	typeFilters := map[string]any{}
	if p.Category != "" && (p.BaseEN == "" || relax >= 1) {
		typeFilters["category"] = map[string]any{"option": p.Category}
	}
	trade := map[string]any{"collapse": map[string]any{"option": "true"}}
	if p.MaxAmount > 0 && relax < 3 {
		price := map[string]any{"max": p.MaxAmount}
		if id := tradeq.TradeCurrencyID(p.MaxCurrency); id != "" {
			price["option"] = id
		}
		trade["price"] = price
	}
	q["filters"] = map[string]any{
		"type_filters":  map[string]any{"filters": typeFilters},
		"trade_filters": map[string]any{"filters": trade},
	}
	return json.Marshal(map[string]any{"query": q, "sort": map[string]any{"price": "asc"}})
}

func PickFromListings(p ParsedNeed, listings []tradeq.Listing, queries int, ev tradeqFlags) Pick {
	d := Pick{
		OK: true, Parsed: p, QueryCount: queries, SourceTW: "求購規則決策",
		RateLimited: ev.RateLimited, Cloudflare: ev.Cloudflare, QueryFailed: ev.QueryFailed, Yielded: ev.Yielded,
	}
	if ev.Yielded {
		d.Action = ActionWait
		d.TitleTW = "前景正在查價，這次讓路"
		d.SummaryTW = "背景求購讓路給你正在做的查價。不會插隊打 Trade2。"
		d.Reasons = []string{"前景查價進行中。"}
		d.Steps = []string{"等前景查價結束再查這句需求。"}
		return finishPick(d)
	}
	st := tradeq.Summarize(listings)
	d.SampleCount = st.Count
	d.Confidence = tradeq.ConfidenceFor(st.Count)
	if p.NoteTW != "" && p.Category == "" && p.BaseEN == "" && len(p.Stats) == 0 && !p.PastedQuery {
		d.Action = ActionWait
		d.TitleTW = "需求看不懂，先不要買"
		d.SummaryTW = p.NoteTW
		d.Reasons = []string{p.NoteTW}
		d.Steps = []string{"改寫成部位加詞綴，例如「要一件有精魂和生命的胸甲」。"}
		return finishPick(d)
	}
	if ev.Cloudflare {
		d.Action = ActionWait
		d.TitleTW = "先驗證市集，再買"
		d.SummaryTW = "國際服市集需要 Cloudflare 驗證。通過後再查這句需求。"
		d.Steps = []string{"按標題列「驗證」。", "通過後再送出這句需求。"}
		return finishPick(d)
	}
	if ev.RateLimited {
		d.Action = ActionWait
		d.TitleTW = "市集限流，先不要連查"
		d.SummaryTW = "Trade2 回傳 HTTP 429。先等，不要連打。"
		d.Steps = []string{"等幾秒後再查一次。"}
		return finishPick(d)
	}
	if ev.QueryFailed && st.Count == 0 {
		d.Action = ActionWait
		d.TitleTW = "沒有查到掛單，先不要買"
		d.SummaryTW = "這次市集查詢失敗。不會發明一筆該買的單。"
		d.Steps = []string{"稍後再查。"}
		return finishPick(d)
	}
	best, pricedN, mixed := cheapestComparable(listings, p.MaxCurrency)
	if mixed {
		d.Action = ActionWait
		d.TitleTW = "掛單通貨不一致，先不要買"
		d.SummaryTW = "這次結果混用不同通貨，沒有匯率可換算，不會把 1 神聖石當成比 30 崇高石便宜。"
		d.Reasons = []string{"有標價的掛單不是同一種通貨，無法比較。"}
		d.Steps = []string{"現在不要買。", "改用單一通貨上限再查。"}
		return finishPick(d)
	}
	if best == nil {
		d.Action = ActionWait
		d.TitleTW = "沒有可買的掛單，繼續等"
		d.SummaryTW = "這句需求目前沒有可比掛單。不會發明價格，也不要自己亂點搜尋結果。"
		d.Reasons = append(d.Reasons, "Trade2 沒有回傳有標價的列。")
		d.Steps = []string{"放寬需求或稍後再查。", "現在不要買。"}
		return finishPick(d)
	}
	price := tradeq.FormatPrice(best.Amount, best.Currency)
	name := listingNameTW(*best)
	reasonable := st.HasMedian && tradeq.CurrencyTW(best.Currency) == st.Currency && best.Amount <= st.Median*1.05
	if pricedN <= 1 || st.Count == 1 {
		reasonable = false
	}
	why := fmt.Sprintf("在 %d 筆同一通貨、有標價的結果裡，這筆 %s 最低。", pricedN, price)
	if st.HasMedian {
		why += fmt.Sprintf("樣本中位 %s。", tradeq.FormatPrice(st.Median, st.Currency))
	}
	if p.MaxAmount > 0 {
		maxTW := tradeq.FormatPrice(p.MaxAmount, p.MaxCurrency)
		if tradeq.CurrencyTW(best.Currency) == p.MaxCurrency && best.Amount > p.MaxAmount {
			d.Action = ActionWait
			d.TitleTW = "先不要買，超過你的上限"
			d.SummaryTW = fmt.Sprintf("目前最低是 %s，高於你設的 %s。繼續等。", price, maxTW)
			d.Reasons = []string{why, "超過你寫的預算。"}
			d.Steps = []string{"不要密這位賣家。", "等出現 ≤ " + maxTW + " 的單再買。"}
			d.PriceTW = price
			return finishPick(d)
		}
	}
	d.Action = ActionBuy
	d.Amount = best.Amount
	d.Currency = tradeq.CurrencyTW(best.Currency)
	d.PriceTW = price
	d.Account = best.Account
	d.ItemNameTW = name
	d.Whisper = best.Whisper
	d.Reasonable = reasonable
	d.TitleTW = "買這一單：" + price
	d.SummaryTW = fmt.Sprintf("買「%s」，%s。賣家 %s。", name, price, orDash(best.Account))
	if reasonable {
		d.SummaryTW += "這個價在樣本中位附近，合理。"
	} else if st.Count < 3 {
		d.SummaryTW += "樣本很少，這是目前唯一能指出的一單，不是保證划算。"
		d.Confidence = "低"
	} else if best.Amount > st.Median {
		d.SummaryTW += "比樣本中位高，但仍是這次搜尋裡該買的最低一單。"
	}
	d.Reasons = append(d.Reasons, why)
	if len(p.SlangUsed) > 0 {
		d.Reasons = append(d.Reasons, "俗稱已對到官方詞：「"+strings.Join(p.SlangUsed, "、")+"」。")
	}
	if p.CategoryTW != "" {
		d.Reasons = append(d.Reasons, "部位："+p.CategoryTW+"。")
	}
	step := "到遊戲密語賣家「" + orDash(best.Account) + "」，買 " + price + " 這一單。"
	d.Steps = []string{step, "本程式不會代你購買或送出密語。"}
	return finishPick(d)
}

type tradeqFlags struct {
	RateLimited bool
	Cloudflare  bool
	QueryFailed bool
	Yielded     bool
}

func cheapestComparable(listings []tradeq.Listing, budgetCurrency string) (*tradeq.Listing, int, bool) {
	want := ""
	if strings.TrimSpace(budgetCurrency) != "" {
		want = tradeq.CurrencyTW(budgetCurrency)
	}
	var same []int
	seen := map[string]int{}
	for i := range listings {
		l := &listings[i]
		if l.Amount <= 0 || l.IsBait {
			continue
		}
		cur := tradeq.CurrencyTW(l.Currency)
		if want != "" && cur != want {
			continue
		}
		seen[cur]++
		same = append(same, i)
	}
	if len(same) == 0 {
		return nil, 0, false
	}
	if want == "" && len(seen) > 1 {
		return nil, len(same), true
	}
	best := &listings[same[0]]
	for _, i := range same[1:] {
		l := &listings[i]
		if l.Amount < best.Amount {
			best = l
		}
	}
	return best, len(same), false
}

func listingNameTW(l tradeq.Listing) string {
	n := strings.TrimSpace(l.Name)
	if !tradeq.HasHan(n) {
		if tw := gamedict.UniqueTW(n); tradeq.HasHan(tw) {
			n = tw
		}
	}
	t := strings.TrimSpace(l.TypeLine)
	if !tradeq.HasHan(t) {
		if tw := gamedict.BaseTW(t); tradeq.HasHan(tw) {
			t = tw
		}
	}
	if tradeq.HasHan(n) && n != "" {
		if tradeq.HasHan(t) && t != "" && t != n {
			return n + " " + t
		}
		return n
	}
	if tradeq.HasHan(t) && t != "" {
		return t
	}
	return "這件"
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "（未顯示帳號）"
	}
	return s
}

func finishPick(d Pick) Pick {
	if d.Action == ActionBuy {
		d.ActionTW = "買這一單"
	} else {
		d.ActionTW = "先不要買"
	}
	d.Reasons = tradeq.SanitizeLines(d.Reasons, 6)
	d.Steps = tradeq.SanitizeLines(d.Steps, 6)
	if d.Confidence == "" {
		d.Confidence = "中"
	}
	return d
}

// Pick executes up to MaxQueries Trade2 searches and returns one listing to buy.
func Run(ctx context.Context, searcher Searcher, req Request) Pick {
	league := strings.TrimSpace(req.League)
	if league == "" {
		league = DefaultLeague
	}
	p := ParseNeed(req.Text)
	if len(req.Query) > 0 && looksLikeQueryJSON(string(req.Query)) {
		p.PastedQuery = true
		p.QueryJSON = []byte(req.Query)
	}
	if len(req.Listings) > 0 {
		return PickFromListings(p, req.Listings, 0, tradeqFlags{})
	}
	if !intelligible(p) {
		return PickFromListings(p, nil, 0, tradeqFlags{})
	}
	if searcher == nil {
		return PickFromListings(p, nil, 0, tradeqFlags{})
	}
	var listings []tradeq.Listing
	var flags tradeqFlags
	queries := 0
	for relax := 0; relax < MaxQueries; relax++ {
		if p.PastedQuery && relax > 0 {
			break
		}
		body, err := BuildQuery(p, relax)
		if err != nil {
			flags.QueryFailed = true
			break
		}
		res := tradeq.Search(ctx, searcher, league, body, tradeq.MaxFetchIDs)
		queries++
		if res.Err != nil {
			if errors.Is(res.Err, trade.ErrBackgroundYielded) {
				flags.Yielded = true
				break
			}
			if errors.Is(res.Err, tradeq.ErrRateLimited) {
				flags.RateLimited = true
				break
			}
			if errors.Is(res.Err, tradeq.ErrCloudflare) {
				flags.Cloudflare = true
				break
			}
			flags.QueryFailed = true
			continue
		}
		if len(res.Listings) > 0 {
			listings = res.Listings
			break
		}
	}
	return PickFromListings(p, listings, queries, flags)
}
