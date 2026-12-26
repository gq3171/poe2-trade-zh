package experience

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/trade"
)

var (
	refreshMu       sync.Mutex
	refreshInFlight = map[string]bool{}
)

type sampledListing struct {
	Category string
	BaseType string
	Price    string
	Ilvl     int
	Mods     []string
}

var marketSampleCategories = []struct {
	Category string
	Label    string
}{
	{Category: "weapon", Label: "高價武器"},
	{Category: "armour.chest", Label: "高價胸甲"},
	{Category: "armour.boots", Label: "高價靴子"},
	{Category: "accessory.amulet", Label: "高價項鍊"},
}

func sampleCategoryHighTier(ctx context.Context, searcher ai.MarketSearcher, league, category string) []sampledListing {
	if searcher == nil {
		return nil
	}
	catCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	payload := map[string]any{
		"query": map[string]any{
			"status": map[string]any{"option": "online"},
			"filters": map[string]any{
				"type_filters": map[string]any{
					"filters": map[string]any{
						"category": map[string]any{"option": category},
					},
				},
				"trade_filters": map[string]any{
					"filters": map[string]any{
						"collapse": map[string]any{"option": "true"},
						"indexed":  map[string]any{"option": "3days"},
						"price": map[string]any{
							"min":    2,
							"max":    150,
							"option": "divine",
						},
					},
				},
			},
		},
		"sort": map[string]string{"price": "desc"},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	st, resp, err := searcher.TradeDo(trade.WithBackground(catCtx), "POST", "/api/trade2/search/poe2/"+url.PathEscape(league), body)
	if err != nil || st < 200 || st >= 300 {
		return nil
	}
	var sr struct {
		ID     string   `json:"id"`
		Result []string `json:"result"`
	}
	if json.Unmarshal(resp, &sr) != nil || len(sr.Result) == 0 {
		return nil
	}
	ids := sr.Result
	if len(ids) > 5 {
		ids = ids[:5]
	}
	path := "/api/trade2/fetch/" + strings.Join(ids, ",") + "?query=" + url.QueryEscape(sr.ID) + "&realm=poe2"
	fst, fb, err := searcher.TradeDo(trade.WithBackground(catCtx), "GET", path, nil)
	if err != nil || fst < 200 || fst >= 300 {
		return nil
	}
	var wrap struct {
		Result []struct {
			Listing struct {
				Price *struct {
					Amount   float64 `json:"amount"`
					Currency string  `json:"currency"`
				} `json:"price"`
			} `json:"listing"`
			Item struct {
				TypeLine      string   `json:"typeLine"`
				BaseType      string   `json:"baseType"`
				Ilvl          int      `json:"ilvl"`
				ExplicitMods  []string `json:"explicitMods"`
				ImplicitMods  []string `json:"implicitMods"`
				FracturedMods []string `json:"fracturedMods"`
			} `json:"item"`
		} `json:"result"`
	}
	if json.Unmarshal(fb, &wrap) != nil {
		return nil
	}
	out := make([]sampledListing, 0, len(wrap.Result))
	for _, r := range wrap.Result {
		base := strings.TrimSpace(r.Item.BaseType)
		if base == "" {
			base = strings.TrimSpace(r.Item.TypeLine)
		}
		price := ""
		if r.Listing.Price != nil && r.Listing.Price.Amount > 0 {
			price = fmt.Sprintf("%g %s", r.Listing.Price.Amount, r.Listing.Price.Currency)
		}
		mods := make([]string, 0, 6)
		mods = append(mods, r.Item.FracturedMods...)
		mods = append(mods, r.Item.ExplicitMods...)
		if len(mods) > 5 {
			mods = mods[:5]
		}
		out = append(out, sampledListing{
			Category: category,
			BaseType: base,
			Price:    price,
			Ilvl:     r.Item.Ilvl,
			Mods:     mods,
		})
	}
	return out
}

func parseLessonsFromLLM(raw, defaultCat, source string, maxCount int) []Lesson {
	cleaned := strings.TrimSpace(raw)
	if idx := strings.Index(cleaned, "["); idx >= 0 {
		if end := strings.LastIndex(cleaned, "]"); end > idx {
			var arr []struct {
				Text     string `json:"text"`
				Category string `json:"category"`
			}
			if json.Unmarshal([]byte(cleaned[idx:end+1]), &arr) == nil && len(arr) > 0 {
				out := make([]Lesson, 0, len(arr))
				now := time.Now()
				for _, item := range arr {
					txt := strings.TrimSpace(item.Text)
					if txt == "" {
						continue
					}
					cat := strings.TrimSpace(item.Category)
					if cat == "" {
						cat = defaultCat
					}
					out = append(out, Lesson{
						ID:        newID("lsn"),
						Text:      txt,
						Category:  cat,
						UpdatedAt: now,
						Source:    source,
					})
					if maxCount > 0 && len(out) >= maxCount {
						break
					}
				}
				if len(out) > 0 {
					return out
				}
			}
			var strArr []string
			if json.Unmarshal([]byte(cleaned[idx:end+1]), &strArr) == nil && len(strArr) > 0 {
				out := make([]Lesson, 0, len(strArr))
				now := time.Now()
				for _, s := range strArr {
					txt := strings.TrimSpace(s)
					if txt == "" {
						continue
					}
					out = append(out, Lesson{
						ID:        newID("lsn"),
						Text:      txt,
						Category:  defaultCat,
						UpdatedAt: now,
						Source:    source,
					})
					if maxCount > 0 && len(out) >= maxCount {
						break
					}
				}
				if len(out) > 0 {
					return out
				}
			}
		}
	}
	lines := strings.Split(cleaned, "\n")
	out := make([]Lesson, 0, 12)
	now := time.Now()
	for _, line := range lines {
		l := strings.TrimSpace(line)
		l = strings.TrimLeft(l, "-*•0123456789.、) ")
		l = strings.TrimSpace(l)
		if len([]rune(l)) < 8 || strings.HasPrefix(l, "{") || strings.HasPrefix(l, "[") || strings.HasPrefix(l, "```") {
			continue
		}
		out = append(out, Lesson{
			ID:        newID("lsn"),
			Text:      l,
			Category:  defaultCat,
			UpdatedAt: now,
			Source:    source,
		})
		if maxCount > 0 && len(out) >= maxCount {
			break
		}
	}
	return out
}

func deterministicMarketLessons(dateTag string, rates ai.CurrencyRates, trend string, samples []sampledListing) []Lesson {
	now := time.Now()
	out := []Lesson{}
	if rates.DivineToExalted > 0 {
		txt := fmt.Sprintf("[%s] 實時匯率參考：1 神聖石 ≈ %g 崇高石", dateTag, rates.DivineToExalted)
		if rates.DivineToChaos > 0 {
			txt += fmt.Sprintf("、≈ %g 混沌石", rates.DivineToChaos)
		}
		out = append(out, Lesson{ID: newID("mkt"), Text: txt, Category: "通貨匯率", UpdatedAt: now, Source: SourceMarketSnapshot})
	}
	if trend != "" {
		out = append(out, Lesson{ID: newID("mkt"), Text: fmt.Sprintf("[%s] %s", dateTag, trend), Category: "通貨趨勢", UpdatedAt: now, Source: SourceMarketSnapshot})
	}
	byCat := map[string][]sampledListing{}
	for _, s := range samples {
		byCat[s.Category] = append(byCat[s.Category], s)
	}
	catLabels := map[string]string{
		"weapon":           "武器",
		"armour.chest":     "胸甲",
		"armour.boots":     "靴子",
		"accessory.amulet": "項鍊",
	}
	for _, cat := range []string{"weapon", "armour.chest", "armour.boots", "accessory.amulet"} {
		list := byCat[cat]
		if len(list) == 0 {
			continue
		}
		bases := []string{}
		seen := map[string]bool{}
		ilvlSum, ilvlCnt := 0, 0
		for _, item := range list {
			if item.BaseType != "" && !seen[item.BaseType] {
				seen[item.BaseType] = true
				bases = append(bases, item.BaseType)
			}
			if item.Ilvl > 0 {
				ilvlSum += item.Ilvl
				ilvlCnt++
			}
		}
		if len(bases) > 3 {
			bases = bases[:3]
		}
		avgIlvl := 0
		if ilvlCnt > 0 {
			avgIlvl = ilvlSum / ilvlCnt
		}
		txt := fmt.Sprintf("[%s] 近3日高價%s（≥2神聖石）常見基底：%s", dateTag, catLabels[cat], strings.Join(bases, "、"))
		if avgIlvl > 0 {
			txt += fmt.Sprintf("（均物等約 %d）", avgIlvl)
		}
		out = append(out, Lesson{ID: newID("mkt"), Text: txt, Category: catLabels[cat], UpdatedAt: now, Source: SourceMarketSnapshot})
	}
	// v2.7.2: never persist a "no samples" placeholder lesson.
	return out
}

// RefreshMarket collects live currency rates and recent high-tier Trade2 listings,
// then distills concise league market lessons (using LLM if configured, else deterministic).
func RefreshMarket(ctx context.Context, store *Store, aiClient *ai.Client, aiSettings ai.Settings, aiConfigured bool, searcher ai.MarketSearcher, league string) (*LeagueExperience, error) {
	if store == nil {
		return nil, fmt.Errorf("experience store unavailable")
	}
	league = normalizeLeague(league)

	refreshMu.Lock()
	if refreshInFlight[league] {
		refreshMu.Unlock()
		return store.Load(league)
	}
	refreshInFlight[league] = true
	refreshMu.Unlock()
	defer func() {
		refreshMu.Lock()
		delete(refreshInFlight, league)
		refreshMu.Unlock()
	}()

	var rates ai.CurrencyRates
	if aiClient != nil && searcher != nil {
		rateCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		rates = aiClient.FetchCurrencyRatesStruct(rateCtx, searcher, league)
		cancel()
		if rates.DivineToExalted > 0 || rates.DivineToChaos > 0 || rates.ChaosToExalted > 0 {
			_, _ = store.AppendCurrencyPoint(league, CurrencyPoint{
				At:              time.Now(),
				DivineToExalted: rates.DivineToExalted,
				DivineToChaos:   rates.DivineToChaos,
				ChaosToExalted:  rates.ChaosToExalted,
			})
		}
	}

	var samples []sampledListing
	if searcher != nil {
		for _, c := range marketSampleCategories {
			if ctx.Err() != nil {
				break
			}
			got := sampleCategoryHighTier(ctx, searcher, league, c.Category)
			samples = append(samples, got...)
		}
	}

	curExp, _ := store.Load(league)
	trend := CurrencyTrendText(curExp)
	dateTag := time.Now().Format("01/02")

	var lessons []Lesson
	if aiConfigured && aiClient != nil && (rates.DivineToExalted > 0 || len(samples) > 0) {
		var snap strings.Builder
		fmt.Fprintf(&snap, "賽季：%s（日期：%s）\n", league, dateTag)
		if rates.Text != "" {
			snap.WriteString(rates.Text + "\n")
		}
		if trend != "" {
			snap.WriteString(trend + "\n")
		}
		if len(samples) > 0 {
			snap.WriteString("近期（3天內）高價直購／線上掛單樣本：\n")
			for _, s := range samples {
				fmt.Fprintf(&snap, "- [%s] %s (iLv %d) %s｜%s\n", s.Category, s.BaseType, s.Ilvl, s.Price, strings.Join(s.Mods, "；"))
			}
		}
		sysPrompt := "你是《流亡黯道 2》(PoE2) 1.0 國際服市場分析師。請根據提供的真實賽季匯率與近期高價掛單樣本，提煉 8～12 條精簡的繁體中文「本週賽季市場經驗」。每條 15～45 字，標註日期 [" + dateTag + "]，聚焦：通貨趨勢、高價熱門基底與物等、真正帶動溢價的詞綴組合。嚴禁捏造樣本中沒有的具體數字。只輸出 JSON 陣列，每項格式 {\"category\":\"分類\",\"text\":\"經驗文字\"}。"
		llmCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		raw, err := aiClient.CompleteText(llmCtx, aiSettings, sysPrompt, snap.String(), 1100)
		cancel()
		if err == nil && strings.TrimSpace(raw) != "" {
			lessons = parseLessonsFromLLM(raw, "賽季行情", SourceMarketSnapshot, 12)
		}
	}
	// Drop any placeholder the model might echo back.
	filtered := lessons[:0]
	for _, l := range lessons {
		if !IsStubLesson(l) {
			filtered = append(filtered, l)
		}
	}
	lessons = filtered

	if len(samples) == 0 {
		// No real high-value samples (Trade2 unreachable, bridge not connected yet, or
		// nothing matched). Keep existing lessons untouched, never store a stub, and do
		// not mark the scan successful so the background agent retries later.
		return store.Load(league)
	}
	if len(lessons) == 0 {
		lessons = deterministicMarketLessons(dateTag, rates, trend, samples)
	}
	return store.ReplaceLessonsBySource(league, SourceMarketSnapshot, lessons, true, false)
}

func deterministicFeedbackLessons(log []FeedbackEntry) []Lesson {
	if len(log) == 0 {
		return nil
	}
	now := time.Now()
	accurate, low, high := 0, 0, 0
	type clsStat struct {
		low, high, acc int
		actuals        []string
	}
	byCls := map[string]*clsStat{}
	for _, fb := range log {
		switch fb.Verdict {
		case "too_low":
			low++
		case "too_high":
			high++
		default:
			accurate++
		}
		key := fb.BaseType
		if key == "" {
			key = fb.ItemClass
		}
		if key == "" {
			key = "其他裝備"
		}
		st := byCls[key]
		if st == nil {
			st = &clsStat{}
			byCls[key] = st
		}
		switch fb.Verdict {
		case "too_low":
			st.low++
		case "too_high":
			st.high++
		default:
			st.acc++
		}
		if fb.ActualPrice != "" {
			st.actuals = append(st.actuals, fb.ActualPrice)
		}
	}

	out := []Lesson{
		{
			ID:        newID("fbl"),
			Text:      fmt.Sprintf("本地實戰統計（共 %d 筆）：估準 %d、估低 %d、估高 %d。", len(log), accurate, low, high),
			Category:  "實戰校準",
			UpdatedAt: now,
			Source:    SourceUserFeedback,
		},
	}

	keys := make([]string, 0, len(byCls))
	for k := range byCls {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		st := byCls[k]
		if st.low == 0 && st.high == 0 && len(st.actuals) == 0 {
			continue
		}
		bias := "估價接近實賣"
		if st.low > st.high {
			bias = fmt.Sprintf("容易估低（%d 次估低 vs %d 次估高）", st.low, st.high)
		} else if st.high > st.low {
			bias = fmt.Sprintf("容易估高（%d 次估高 vs %d 次估低）", st.high, st.low)
		}
		txt := fmt.Sprintf("【%s】%s", k, bias)
		if len(st.actuals) > 0 {
			last := st.actuals
			if len(last) > 3 {
				last = last[len(last)-3:]
			}
			txt += "；近期實賣參考：" + strings.Join(last, "、")
		}
		out = append(out, Lesson{
			ID:        newID("fbl"),
			Text:      txt,
			Category:  "賣貨校準",
			UpdatedAt: now,
			Source:    SourceUserFeedback,
		})
		if len(out) >= 6 {
			break
		}
	}
	return out
}

// DistillFeedback synthesizes the user's FeedbackLog into concise non-redundant user_feedback lessons.
func DistillFeedback(ctx context.Context, store *Store, aiClient *ai.Client, aiSettings ai.Settings, aiConfigured bool, league string) (*LeagueExperience, error) {
	if store == nil {
		return nil, fmt.Errorf("experience store unavailable")
	}
	league = normalizeLeague(league)
	exp, err := store.Load(league)
	if err != nil {
		return nil, err
	}
	if len(exp.FeedbackLog) == 0 {
		return exp, nil
	}

	recent := exp.FeedbackLog
	if len(recent) > 40 {
		recent = recent[len(recent)-40:]
	}

	var lessons []Lesson
	if aiConfigured && aiClient != nil {
		var sb strings.Builder
		fmt.Fprintf(&sb, "賽季：%s，共 %d 筆玩家真實估價／賣貨回饋：\n", league, len(recent))
		for _, fb := range recent {
			fmt.Fprintf(&sb, "- %s / %s (稀有度:%s iLv:%d)｜AI原估:%s~%s｜回饋:%s",
				fb.ItemClass, fb.BaseType, fb.Rarity, fb.Ilvl, fb.AIMin, fb.AIMax, verdictTW(fb.Verdict))
			if fb.ActualPrice != "" {
				fmt.Fprintf(&sb, "｜實賣:%s", fb.ActualPrice)
			}
			if len(fb.KeyMods) > 0 {
				fmt.Fprintf(&sb, "｜詞綴:%s", strings.Join(fb.KeyMods, "；"))
			}
			if fb.Note != "" {
				fmt.Fprintf(&sb, "｜備註:%s", fb.Note)
			}
			sb.WriteString("\n")
		}
		sysPrompt := "你是《流亡黯道 2》估價復盤助手。請根據玩家本地真實賣貨與估價回饋紀錄，提煉 3～8 條精簡、不重複的繁體中文「本地實戰賣貨經驗」，指出哪些裝備類別／基底／詞綴組合容易估高或估低，以及實際成交區間。只輸出 JSON 陣列，每項格式 {\"category\":\"賣貨校準\",\"text\":\"經驗文字\"}。"
		llmCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		raw, err := aiClient.CompleteText(llmCtx, aiSettings, sysPrompt, sb.String(), 900)
		cancel()
		if err == nil && strings.TrimSpace(raw) != "" {
			lessons = parseLessonsFromLLM(raw, "賣貨校準", SourceUserFeedback, 8)
		}
	}
	if len(lessons) == 0 {
		lessons = deterministicFeedbackLessons(recent)
	}
	return store.ReplaceLessonsBySource(league, SourceUserFeedback, lessons, false, true)
}
