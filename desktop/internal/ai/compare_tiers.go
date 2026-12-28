package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"poe2-price-checker/internal/gamedict"
)

// TierStats summarizes numeric stats and price band for one price tier.
type TierStats struct {
	Count          int     `json:"count"`
	Lowest         float64 `json:"lowest,omitempty"`
	Median         float64 `json:"median,omitempty"`
	Highest        float64 `json:"highest,omitempty"`
	Currency       string  `json:"currency,omitempty"`
	AvgIlvl        float64 `json:"avgIlvl,omitempty"`
	AvgDPS         float64 `json:"avgDps,omitempty"`
	AvgDefence     float64 `json:"avgDefence,omitempty"`
	AvgSockets     float64 `json:"avgSockets,omitempty"`
	CorruptedRatio float64 `json:"corruptedRatio,omitempty"`
}

// AffixDiff represents a normalized mod pattern whose frequency or magnitude differs
// between High-tier and Low-tier recent market listings.
type AffixDiff struct {
	Pattern    string  `json:"pattern"`
	HighCount  int     `json:"highCount"`
	HighTotal  int     `json:"highTotal"`
	LowCount   int     `json:"lowCount"`
	LowTotal   int     `json:"lowTotal"`
	HighRate   float64 `json:"highRate"`
	LowRate    float64 `json:"lowRate"`
	RateDiff   float64 `json:"rateDiff"`
	HighAvgVal float64 `json:"highAvgVal,omitempty"`
	LowAvgVal  float64 `json:"lowAvgVal,omitempty"`
}

// TierComparison holds the structural diff between High-tier and Low-tier listings.
type TierComparison struct {
	High        TierStats        `json:"high"`
	Low         TierStats        `json:"low"`
	DiffMods    []AffixDiff      `json:"diffMods,omitempty"`
	DiffParams  []ParamDiff      `json:"diffParams,omitempty"`
	HighSamples []ListingPayload `json:"highSamples,omitempty"`
	LowSamples  []ListingPayload `json:"lowSamples,omitempty"`
	SummaryText string           `json:"summaryText,omitempty"`
}

var (
	reModTagPrefix = regexp.MustCompile(`^\[[^\]]+\]\s*`)
	reModNumber    = regexp.MustCompile(`[+-]?\d+(?:\.\d+)?`)
	reMultiSpace   = regexp.MustCompile(`\s+`)
)

// normalizeModPattern strips numeric magnitudes from a mod line so structurally
// identical affixes group together, and returns the average numeric magnitude.
func normalizeModPattern(raw string) (string, float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0, false
	}
	s = reModTagPrefix.ReplaceAllString(s, "")
	matches := reModNumber.FindAllString(s, -1)
	sum := 0.0
	cnt := 0
	for _, m := range matches {
		if v, err := strconv.ParseFloat(m, 64); err == nil {
			sum += v
			cnt++
		}
	}
	pat := reModNumber.ReplaceAllString(s, "#")
	pat = strings.TrimSpace(reMultiSpace.ReplaceAllString(pat, " "))
	if cnt > 0 {
		return pat, round2(sum / float64(cnt)), true
	}
	return pat, 0, false
}

func summarizeTierStats(rows []fetchedListing, rates CurrencyRates) TierStats {
	ts := TierStats{Count: len(rows)}
	if len(rows) == 0 {
		return ts
	}
	dist := summarizeFetchedWithRates(rows, rates)
	ts.Lowest = dist.Lowest
	ts.Median = dist.Median
	ts.Currency = dist.Currency

	// Compute highest in same currency as dist.Currency.
	maxVal := 0.0
	for _, r := range rows {
		if r.Amount <= 0 {
			continue
		}
		if dist.Normalized {
			if ex, ok := ToExalted(r.Amount, r.Currency, rates); ok {
				v := ex
				if dist.Currency == "神聖石" && rates.DivineToExalted > 0 {
					v = round2(ex / rates.DivineToExalted)
				}
				if v > maxVal {
					maxVal = v
				}
			}
		} else if currencyTW(r.Currency) == dist.Currency && r.Amount > maxVal {
			maxVal = r.Amount
		}
	}
	if maxVal == 0 {
		maxVal = ts.Median
	}
	ts.Highest = round2(maxVal)

	ilvlSum, ilvlCnt := 0.0, 0
	dpsSum, dpsCnt := 0.0, 0
	defSum, defCnt := 0.0, 0
	sockSum := 0.0
	corruptCnt := 0
	for _, r := range rows {
		if r.Ilvl > 0 {
			ilvlSum += float64(r.Ilvl)
			ilvlCnt++
		}
		if r.DPS > 0 {
			dpsSum += r.DPS
			dpsCnt++
		}
		def := r.Armour + r.Evasion + r.ES
		if def > 0 {
			defSum += def
			defCnt++
		}
		sockSum += float64(r.Sockets)
		if r.Corrupted {
			corruptCnt++
		}
	}
	if ilvlCnt > 0 {
		ts.AvgIlvl = round2(ilvlSum / float64(ilvlCnt))
	}
	if dpsCnt > 0 {
		ts.AvgDPS = round2(dpsSum / float64(dpsCnt))
	}
	if defCnt > 0 {
		ts.AvgDefence = round2(defSum / float64(defCnt))
	}
	ts.AvgSockets = round2(sockSum / float64(len(rows)))
	ts.CorruptedRatio = round2(float64(corruptCnt) / float64(len(rows)))
	return ts
}

// computeTierComparison builds a structural + affix-frequency diff between High and Low tiers.
func computeTierComparison(highRows, lowRows []fetchedListing, rates CurrencyRates) TierComparison {
	cmp := TierComparison{
		High:        summarizeTierStats(highRows, rates),
		Low:         summarizeTierStats(lowRows, rates),
		HighSamples: toPayloads(highRows),
		LowSamples:  toPayloads(lowRows),
	}
	if len(cmp.HighSamples) > 4 {
		cmp.HighSamples = cmp.HighSamples[:4]
	}
	if len(cmp.LowSamples) > 4 {
		cmp.LowSamples = cmp.LowSamples[:4]
	}

	type acc struct {
		highCnt int
		lowCnt  int
		highSum float64
		highVal int
		lowSum  float64
		lowVal  int
	}
	byPat := map[string]*acc{}
	collect := func(rows []fetchedListing, isHigh bool) {
		for _, r := range rows {
			seen := map[string]bool{}
			for _, m := range r.Mods {
				pat, val, hasVal := normalizeModPattern(m)
				if pat == "" {
					continue
				}
				if tw := gamedict.ModPatternTW(pat); tw != "" {
					pat = tw
				}
				if seen[pat] {
					continue
				}
				seen[pat] = true
				a := byPat[pat]
				if a == nil {
					a = &acc{}
					byPat[pat] = a
				}
				if isHigh {
					a.highCnt++
					if hasVal {
						a.highSum += val
						a.highVal++
					}
				} else {
					a.lowCnt++
					if hasVal {
						a.lowSum += val
						a.lowVal++
					}
				}
			}
		}
	}
	collect(highRows, true)
	collect(lowRows, false)

	hTotal := len(highRows)
	lTotal := len(lowRows)
	diffs := make([]AffixDiff, 0, len(byPat))
	for pat, a := range byPat {
		if a.highCnt == 0 {
			continue
		}
		hRate := 0.0
		if hTotal > 0 {
			hRate = float64(a.highCnt) / float64(hTotal)
		}
		lRate := 0.0
		if lTotal > 0 {
			lRate = float64(a.lowCnt) / float64(lTotal)
		}
		hAvg := 0.0
		if a.highVal > 0 {
			hAvg = round2(a.highSum / float64(a.highVal))
		}
		lAvg := 0.0
		if a.lowVal > 0 {
			lAvg = round2(a.lowSum / float64(a.lowVal))
		}
		rateDiff := round2(hRate - lRate)
		strongMagGap := a.highCnt >= 2 && a.lowCnt >= 1 && lAvg > 0 && hAvg >= lAvg*1.25
		if rateDiff < 0.15 && !strongMagGap {
			continue
		}
		diffs = append(diffs, AffixDiff{
			Pattern:    pat,
			HighCount:  a.highCnt,
			HighTotal:  hTotal,
			LowCount:   a.lowCnt,
			LowTotal:   lTotal,
			HighRate:   round2(hRate),
			LowRate:    round2(lRate),
			RateDiff:   rateDiff,
			HighAvgVal: hAvg,
			LowAvgVal:  lAvg,
		})
	}

	sort.Slice(diffs, func(i, j int) bool {
		if diffs[i].RateDiff != diffs[j].RateDiff {
			return diffs[i].RateDiff > diffs[j].RateDiff
		}
		if diffs[i].HighCount != diffs[j].HighCount {
			return diffs[i].HighCount > diffs[j].HighCount
		}
		return diffs[i].Pattern < diffs[j].Pattern
	})
	if len(diffs) > 8 {
		diffs = diffs[:8]
	}
	cmp.DiffMods = diffs
	cmp.DiffParams = CompareListingParams(toPayloads(highRows), toPayloads(lowRows))

	var sb strings.Builder
	if cmp.High.Count > 0 && cmp.Low.Count > 0 {
		fmt.Fprintf(&sb, "高價檔(%d筆)中位 %g %s vs 低價檔(%d筆)中位 %g %s",
			cmp.High.Count, cmp.High.Median, cmp.High.Currency,
			cmp.Low.Count, cmp.Low.Median, cmp.Low.Currency)
		if len(cmp.DiffParams) > 0 {
			top := make([]string, 0, 3)
			for i, d := range cmp.DiffParams {
				if i >= 3 {
					break
				}
				top = append(top, d.LabelTW)
			}
			sb.WriteString("｜高價檔估價參數差：" + strings.Join(top, "、"))
		}
		if len(diffs) > 0 {
			top := make([]string, 0, 3)
			for i, d := range diffs {
				if i >= 3 {
					break
				}
				top = append(top, fmt.Sprintf("%s(%d/%d vs %d/%d)", d.Pattern, d.HighCount, d.HighTotal, d.LowCount, d.LowTotal))
			}
			sb.WriteString("｜高價常見詞綴：" + strings.Join(top, "、"))
		}
	} else if cmp.High.Count > 0 {
		fmt.Fprintf(&sb, "僅取得高價檔 %d 筆（中位 %g %s）", cmp.High.Count, cmp.High.Median, cmp.High.Currency)
	} else if cmp.Low.Count > 0 {
		fmt.Fprintf(&sb, "僅取得低價檔 %d 筆（中位 %g %s）", cmp.Low.Count, cmp.Low.Median, cmp.Low.Currency)
	}
	cmp.SummaryText = sb.String()
	return cmp
}

func normalizeCurrencyOption(c string) string {
	switch strings.ToLower(strings.TrimSpace(c)) {
	case "divine", "div", "神聖石", "神聖":
		return "divine"
	case "chaos", "混沌石", "混沌":
		return "chaos"
	case "exalted", "ex", "崇高石", "崇高":
		return "exalted"
	default:
		return "exalted"
	}
}

func buildCompareTierQuery(req EvaluateRequest, act agentAction, highTier bool, indexedWindow string, fallbackExalted bool) ([]byte, error) {
	status := act.Status
	if status != "securable" && status != "online" && status != "any" {
		status = "online"
	}
	if indexedWindow == "" {
		indexedWindow = "3days"
	}
	q := map[string]any{
		"status": map[string]any{"option": status},
	}

	typeFilters := map[string]any{}
	cat := strings.TrimSpace(act.Category)
	if cat != "" && knownCategories[cat] {
		typeFilters["category"] = map[string]any{"option": cat}
	} else if (act.UseCategory || (!act.IncludeBaseType && act.BaseType == "")) && req.Item.TradeCategory != "" && knownCategories[req.Item.TradeCategory] {
		typeFilters["category"] = map[string]any{"option": req.Item.TradeCategory}
	}

	baseType := strings.TrimSpace(act.BaseType)
	if baseType == "" && act.IncludeBaseType {
		baseType = strings.TrimSpace(req.Item.EnBaseType)
		if baseType == "" {
			baseType = strings.TrimSpace(req.Item.BaseType)
		}
	}
	if baseType != "" {
		q["type"] = baseType
	}
	if r := strings.ToLower(strings.TrimSpace(act.Rarity)); r == "unique" || r == "nonunique" || r == "rare" || r == "magic" || r == "normal" {
		typeFilters["rarity"] = map[string]any{"option": r}
	}
	if act.MinIlvl > 0 {
		typeFilters["ilvl"] = map[string]any{"min": math.Round(act.MinIlvl)}
	}

	filters := map[string]any{}
	if len(typeFilters) > 0 {
		filters["type_filters"] = map[string]any{"filters": typeFilters}
	}

	equipFilters := map[string]any{}
	if act.MinSockets > 0 {
		equipFilters["rune_sockets"] = map[string]any{"min": act.MinSockets}
	}
	if len(equipFilters) > 0 {
		filters["equipment_filters"] = map[string]any{"filters": equipFilters}
	}

	miscFilters := map[string]any{}
	if act.Corrupted == "true" || act.Corrupted == "false" {
		miscFilters["corrupted"] = map[string]any{"option": act.Corrupted}
	}
	if len(miscFilters) > 0 {
		filters["misc_filters"] = map[string]any{"filters": miscFilters}
	}

	tradeFilters := map[string]any{
		"collapse": map[string]any{"option": "true"},
		"indexed":  map[string]any{"option": indexedWindow},
	}

	sortOrder := "asc"
	if highTier {
		if act.HighMinPrice != nil && *act.HighMinPrice > 0 {
			tradeFilters["price"] = map[string]any{
				"min":    *act.HighMinPrice,
				"option": normalizeCurrencyOption(act.PriceCurrency),
			}
			sortOrder = "asc"
		} else if fallbackExalted {
			tradeFilters["price"] = map[string]any{
				"min":    10,
				"max":    2000,
				"option": "exalted",
			}
			sortOrder = "desc"
		} else {
			tradeFilters["price"] = map[string]any{
				"min":    1,
				"max":    200,
				"option": "divine",
			}
			sortOrder = "desc"
		}
	} else {
		if act.LowMaxPrice != nil && *act.LowMaxPrice > 0 {
			tradeFilters["price"] = map[string]any{
				"max":    *act.LowMaxPrice,
				"option": normalizeCurrencyOption(act.PriceCurrency),
			}
		}
		sortOrder = "asc"
	}
	filters["trade_filters"] = map[string]any{"filters": tradeFilters}
	q["filters"] = filters

	payload := map[string]any{
		"query": q,
		"sort":  map[string]string{"price": sortOrder},
	}
	return json.Marshal(payload)
}

func fetchTierListings(ctx context.Context, searcher MarketSearcher, league string, queryBody []byte, limit int) ([]fetchedListing, int, string, error) {
	status, resp, err := searcher.TradeDo(ctx, "POST", "/api/trade2/search/poe2/"+url.PathEscape(league), queryBody)
	if err != nil {
		return nil, 0, "", err
	}
	if status < 200 || status >= 300 {
		return nil, 0, "", fmt.Errorf("HTTP %d", status)
	}
	var sr struct {
		ID     string   `json:"id"`
		Total  int      `json:"total"`
		Result []string `json:"result"`
	}
	if err := json.Unmarshal(resp, &sr); err != nil {
		return nil, 0, "", err
	}
	tradeURL := ""
	if sr.ID != "" {
		tradeURL = "https://www.pathofexile.com/trade2/search/poe2/" + url.PathEscape(league) + "/" + url.PathEscape(sr.ID)
	}
	if len(sr.Result) == 0 {
		return nil, sr.Total, tradeURL, nil
	}
	ids := sr.Result
	if len(ids) > limit {
		ids = ids[:limit]
	}
	path := "/api/trade2/fetch/" + strings.Join(ids, ",") + "?query=" + url.QueryEscape(sr.ID) + "&realm=poe2"
	st, fb, err := searcher.TradeDo(ctx, "GET", path, nil)
	if err != nil {
		return nil, sr.Total, tradeURL, err
	}
	if st < 200 || st >= 300 {
		return nil, sr.Total, tradeURL, fmt.Errorf("市集明細 HTTP %d", st)
	}
	rows := parseFetchListings(fb)
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, sr.Total, tradeURL, nil
}

func (c *Client) runCompareTiers(ctx context.Context, searcher MarketSearcher, league string, req EvaluateRequest, act agentAction, round int) (SearchStep, string) {
	strategy := act.Strategy
	if strategy == "" {
		strategy = "高低價檔逆向歸因對照"
	}
	step := SearchStep{
		Round:    round,
		Kind:     "compare_tiers",
		Strategy: strategy,
	}
	if searcher == nil {
		step.Error = "市集檢索通道不可用"
		return step, formatCompareTiersFeedback(step, TierComparison{})
	}
	indexedWindow := strings.TrimSpace(act.Indexed)
	if indexedWindow == "" {
		indexedWindow = "3days"
	}

	// Tier A: High-price recent listings
	highBody, err := buildCompareTierQuery(req, act, true, indexedWindow, false)
	if err != nil {
		step.Error = "無法建立高價檔查詢"
		return step, formatCompareTiersFeedback(step, TierComparison{})
	}
	is429 := func(e error) bool {
		return e != nil && strings.Contains(e.Error(), "429")
	}

	rateLimitedErr := error(nil)
	highRows, _, highURL, highErr := fetchTierListings(ctx, searcher, league, highBody, 6)
	if is429(highErr) {
		rateLimitedErr = highErr
	}
	if rateLimitedErr == nil && len(highRows) == 0 && act.HighMinPrice == nil {
		// Fallback to high-tier Exalted listings if no Divine listings exist in this segment.
		if fbBody, e := buildCompareTierQuery(req, act, true, indexedWindow, true); e == nil {
			rows2, _, u2, e2 := fetchTierListings(ctx, searcher, league, fbBody, 6)
			if is429(e2) {
				rateLimitedErr = e2
			} else if e2 == nil && len(rows2) > 0 {
				highRows = rows2
				highURL = u2
				highErr = nil
			}
		}
	}
	if rateLimitedErr == nil && len(highRows) < 2 && indexedWindow == "3days" {
		if fbBody, e := buildCompareTierQuery(req, act, true, "1week", act.HighMinPrice == nil && len(highRows) == 0); e == nil {
			rows2, _, u2, e2 := fetchTierListings(ctx, searcher, league, fbBody, 6)
			if is429(e2) {
				rateLimitedErr = e2
			} else if e2 == nil && len(rows2) > len(highRows) {
				highRows = rows2
				highURL = u2
				highErr = nil
			}
		}
	}

	// Tier B: Low-price recent listings (skip immediately if Tier A already hit HTTP 429)
	var lowRows []fetchedListing
	var lowURL string
	var lowErr error
	if rateLimitedErr == nil {
		lowBody, err := buildCompareTierQuery(req, act, false, indexedWindow, false)
		if err != nil {
			step.Error = "無法建立低價檔查詢"
			return step, formatCompareTiersFeedback(step, TierComparison{})
		}
		lowRows, _, lowURL, lowErr = fetchTierListings(ctx, searcher, league, lowBody, 6)
		if is429(lowErr) {
			rateLimitedErr = lowErr
		}
		if rateLimitedErr == nil && len(lowRows) < 2 && indexedWindow == "3days" {
			if fbBody, e := buildCompareTierQuery(req, act, false, "1week", false); e == nil {
				rows2, _, u2, e2 := fetchTierListings(ctx, searcher, league, fbBody, 6)
				if is429(e2) {
					rateLimitedErr = e2
				} else if e2 == nil && len(rows2) > len(lowRows) {
					lowRows = rows2
					lowURL = u2
					lowErr = nil
				}
			}
		}
	}

	if rateLimitedErr != nil {
		step.Error = "高低價對照觸發速率限制（HTTP 429）：" + rateLimitedErr.Error()
		if len(highRows) == 0 && len(lowRows) == 0 {
			return step, formatCompareTiersFeedback(step, TierComparison{})
		}
	}

	if len(highRows) == 0 && len(lowRows) == 0 {
		if highErr != nil {
			step.Error = "高低價對照失敗：" + highErr.Error()
		} else if lowErr != nil {
			step.Error = "高低價對照失敗：" + lowErr.Error()
		} else {
			step.Error = "近期無足夠高低價對照樣本"
		}
		return step, formatCompareTiersFeedback(step, TierComparison{})
	}

	rates := c.FetchCurrencyRatesStruct(ctx, searcher, league)
	cmp := computeTierComparison(highRows, lowRows, rates)
	step.Total = len(highRows) + len(lowRows)
	step.DiffSummary = cmp.SummaryText
	if highURL != "" {
		step.TradeURL = highURL
	} else {
		step.TradeURL = lowURL
	}
	if cmp.High.Count > 0 {
		step.Median = cmp.High.Median
		step.Currency = cmp.High.Currency
	}
	if cmp.Low.Count > 0 {
		step.Lowest = cmp.Low.Lowest
	}
	// Store combined top samples for trace visibility.
	combined := make([]ListingPayload, 0, len(cmp.HighSamples)+len(cmp.LowSamples))
	combined = append(combined, cmp.HighSamples...)
	combined = append(combined, cmp.LowSamples...)
	step.Listings = combined

	return step, formatCompareTiersFeedback(step, cmp)
}

func formatCompareTiersFeedback(step SearchStep, cmp TierComparison) string {
	var b strings.Builder
	fmt.Fprintf(&b, "第 %d 輪【高低價逆向歸因 compare_tiers】：策略「%s」。", step.Round, step.Strategy)
	if step.Error != "" {
		fmt.Fprintf(&b, "錯誤：%s。請改用 search_market 或根據現有掛單判斷。\n", step.Error)
		return b.String()
	}
	if cmp.High.Count > 0 {
		fmt.Fprintf(&b, "\n【高價檔 %d 筆】價格 %g–%g（中位 %g）%s｜均物等 %.1f｜均插槽 %.1f｜汙染率 %.0f%%",
			cmp.High.Count, cmp.High.Lowest, cmp.High.Highest, cmp.High.Median, cmp.High.Currency,
			cmp.High.AvgIlvl, cmp.High.AvgSockets, cmp.High.CorruptedRatio*100)
		if cmp.High.AvgDPS > 0 {
			fmt.Fprintf(&b, "｜均DPS %.1f", cmp.High.AvgDPS)
		}
		if cmp.High.AvgDefence > 0 {
			fmt.Fprintf(&b, "｜均防禦 %.1f", cmp.High.AvgDefence)
		}
	}
	if cmp.Low.Count > 0 {
		fmt.Fprintf(&b, "\n【低價檔 %d 筆】價格 %g–%g（中位 %g）%s｜均物等 %.1f｜均插槽 %.1f｜汙染率 %.0f%%",
			cmp.Low.Count, cmp.Low.Lowest, cmp.Low.Highest, cmp.Low.Median, cmp.Low.Currency,
			cmp.Low.AvgIlvl, cmp.Low.AvgSockets, cmp.Low.CorruptedRatio*100)
		if cmp.Low.AvgDPS > 0 {
			fmt.Fprintf(&b, "｜均DPS %.1f", cmp.Low.AvgDPS)
		}
		if cmp.Low.AvgDefence > 0 {
			fmt.Fprintf(&b, "｜均防禦 %.1f", cmp.Low.AvgDefence)
		}
	}
	if len(cmp.DiffMods) > 0 {
		b.WriteString("\n【高價檔顯著多出或數值顯著更高的詞綴差集】：\n")
		for _, d := range cmp.DiffMods {
			fmt.Fprintf(&b, "- %s｜高價檔 %d/%d (%.0f%%) vs 低價檔 %d/%d (%.0f%%)",
				d.Pattern, d.HighCount, d.HighTotal, d.HighRate*100, d.LowCount, d.LowTotal, d.LowRate*100)
			if d.HighAvgVal > 0 && d.LowAvgVal > 0 {
				fmt.Fprintf(&b, "｜均值 %.1f vs %.1f", d.HighAvgVal, d.LowAvgVal)
			} else if d.HighAvgVal > 0 {
				fmt.Fprintf(&b, "｜高價均值 %.1f", d.HighAvgVal)
			}
			b.WriteString("\n")
		}
	}
	if len(cmp.HighSamples) > 0 {
		b.WriteString("【高價檔代表樣本】：\n")
		for i, l := range cmp.HighSamples {
			if i >= 3 {
				break
			}
			fmt.Fprintf(&b, "- %s｜%s", l.Price, l.Age)
			if l.Summary != "" {
				fmt.Fprintf(&b, "｜%s", l.Summary)
			}
			if len(l.Mods) > 0 {
				fmt.Fprintf(&b, "｜%s", strings.Join(l.Mods, "；"))
			}
			b.WriteString("\n")
		}
	}
	if len(cmp.LowSamples) > 0 {
		b.WriteString("【低價檔代表樣本】：\n")
		for i, l := range cmp.LowSamples {
			if i >= 3 {
				break
			}
			fmt.Fprintf(&b, "- %s｜%s", l.Price, l.Age)
			if l.Summary != "" {
				fmt.Fprintf(&b, "｜%s", l.Summary)
			}
			if len(l.Mods) > 0 {
				fmt.Fprintf(&b, "｜%s", strings.Join(l.Mods, "；"))
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("請逆向分析買家為何願意為高價檔付溢價，並對照目前裝備是否具備這些溢價關鍵；接下來可再 search_market 精準查價，或直接輸出 final_verdict（並在 buyerDriver 欄位寫出一句「買家溢價關鍵」）。")
	return b.String()
}
