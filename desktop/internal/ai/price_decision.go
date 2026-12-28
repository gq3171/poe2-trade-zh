package ai

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"poe2-price-checker/internal/gamedict"
)

// PriceDecision is the single executable action shown at the top of a price-check result.
type PriceDecision struct {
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
	RelaxedNote  string   `json:"relaxedNote,omitempty"`
	Estimate     bool     `json:"estimate,omitempty"`
	Source       string   `json:"source"`
	SourceTW     string   `json:"sourceTw"`
	Model        string   `json:"model,omitempty"`
	FallbackNote string   `json:"fallbackNote,omitempty"`
	SampleCount  int      `json:"sampleCount,omitempty"`
}

const (
	actionList      = "list"
	actionImprove   = "improve"
	actionCraftBase = "craft_base"
	actionVendor    = "vendor"
	actionWait      = "wait"
	actionNoQuote   = "no_quote"

	sourceRules = "rules"
	sourceAI    = "ai"
)

var pricedAmountRe = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*(崇高石|神聖石|混沌石|富豪石|無效石|機會石)?`)

// DecidePrice builds a rules decision from the comparable listings already on screen.
// It does not call a model. The UI shows this immediately; AI may later rewrite via MergePriceAdvice.
func DecidePrice(req EvaluateRequest) PriceDecision {
	d := PriceDecision{
		OK:          true,
		Source:      sourceRules,
		SourceTW:    "行情規則決策",
		RelaxedNote: strings.TrimSpace(req.RelaxedNote),
	}

	g := primaryGroup(req.Stats)
	cur := strings.TrimSpace(g.Name)
	if cur == "" {
		cur = currencyTW(g.Currency)
	}
	if cur == "" {
		cur = dominantCurrency(req, nil)
	}
	if cur == "" {
		cur = "崇高石"
	}

	sampleN := req.Stats.Total
	if g.Count > sampleN {
		sampleN = g.Count
	}
	cleanN := 0
	for _, l := range req.Listings {
		if l.Amount > 0 && !l.IsBait {
			cleanN++
		}
	}
	if cleanN > sampleN {
		sampleN = cleanN
	}
	d.SampleCount = sampleN
	d.Currency = cur
	d.Confidence = confidenceForCount(sampleN)

	if sampleN <= 0 || (g.Median <= 0 && g.Lowest <= 0 && req.Stats.P25 <= 0 && cleanN == 0) {
		return finishNoQuote(d)
	}

	liq := normalizeLiquidity(req.Stats.Liquidity)
	if liq == "" {
		liq, _, _ = ClassifyLiquidity(sampleN, len(req.Listings), req.Stats.FreshCount24h, req.Stats.StaleCount7d)
	}

	median := g.Median
	lowest := g.Lowest
	p10, p25, p75 := req.Stats.P10, req.Stats.P25, req.Stats.P75
	if lowest <= 0 {
		lowest = listingMin(req.Listings)
	}

	if shouldVendor(req, median, cur) {
		d.Action = actionVendor
		d.ActionTW = actionLabel(actionVendor)
		d.TitleTW = "丟商店或分解，不要掛市集"
		d.SummaryTW = vendorSummary(req, median, cur, sampleN)
		d.Reasons = vendorReasons(req, median, cur, sampleN, liq)
		d.Steps = []string{"把這件裝備丟給商店或分解，不要佔倉庫掛市集。"}
		d.CraftPath = "vendor"
		return sanitizeDecision(d)
	}

	if shouldWait(liq, req.Stats.FreshCount24h, sampleN) {
		d.Action = actionWait
		d.ActionTW = actionLabel(actionWait)
		d.TitleTW = "先不要掛單"
		d.SummaryTW = waitSummary(sampleN, req.Stats.StaleCount7d, req.Stats.FreshCount24h, cur)
		d.Reasons = waitReasons(sampleN, req.Stats.StaleCount7d, req.Stats.FreshCount24h, lowest, median, cur)
		d.Steps = []string{"先不要掛單。等出現較新的可比樣本再估，現在掛出去也不容易成交。"}
		d.CraftPath = "as_is"
		if median > 0 {
			d.ListAmount = median
			d.ListPrice = formatPrice(median, cur)
		}
		return sanitizeDecision(d)
	}

	amt := pickListAmount(p10, p25, median, lowest, p75, liq)
	if amt <= 0 {
		return finishNoQuote(d)
	}
	d.ListAmount = amt
	d.ListPrice = formatPrice(amt, cur)

	path, note, estimate := decideCraftPath(req.Item, median)
	d.CraftPath = path
	d.CraftNote = note
	d.Estimate = estimate
	switch path {
	case "improve_then_list":
		d.Action = actionImprove
	case "craft_base":
		d.Action = actionCraftBase
	default:
		d.Action = actionList
	}
	d.ActionTW = actionLabel(d.Action)
	d.TitleTW = listTitle(d.Action, d.ListPrice)
	d.SummaryTW = listSummary(d, sampleN, lowest, median, liq, req)
	d.Reasons = listReasons(req, sampleN, lowest, median, p10, p25, liq, cur)
	d.Steps = listSteps(d)
	if d.RelaxedNote != "" {
		d.Reasons = append([]string{"已自動放寬：" + d.RelaxedNote}, d.Reasons...)
	}
	d = applyLearnedMarket(d, req, sampleN, lowest, median, p10, p25, liq)
	return sanitizeDecision(d)
}

func joinAffixPatterns(pats []string, limit int) string {
	if limit <= 0 || limit > len(pats) {
		limit = len(pats)
	}
	quoted := make([]string, 0, limit)
	for i, p := range pats {
		if i >= limit {
			break
		}
		p = gamedict.ModPatternTW(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		quoted = append(quoted, "「"+p+"」")
	}
	return strings.Join(quoted, "、")
}

func partitionLearnedPatterns(req EvaluateRequest) (has, missing []string) {
	seenHas := map[string]bool{}
	seenMiss := map[string]bool{}
	for _, h := range req.LearnedMarket {
		for _, p := range h.Patterns {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if ItemHasAffixPattern(req.Item, p) {
				if !seenHas[p] {
					has = append(has, p)
					seenHas[p] = true
				}
			} else if !seenMiss[p] {
				missing = append(missing, p)
				seenMiss[p] = true
			}
		}
	}
	return has, missing
}

func partitionLearnedParams(req EvaluateRequest) (premium, cheap []string) {
	seenP, seenC := map[string]bool{}, map[string]bool{}
	for _, h := range req.LearnedMarket {
		for _, d := range h.Params {
			if d.LabelTW == "" || IsGroupingParam(d.Key) {
				continue
			}
			if ItemMatchesParamPremium(req.Item, d) {
				if !seenP[d.Key] {
					premium = append(premium, d.LabelTW)
					seenP[d.Key] = true
				}
			} else if ItemMatchesParamCheap(req.Item, d) {
				if !seenC[d.Key] {
					cheap = append(cheap, d.LabelTW)
					seenC[d.Key] = true
				}
			}
		}
	}
	if len(premium) > 3 {
		premium = premium[:3]
	}
	if len(cheap) > 3 {
		cheap = cheap[:3]
	}
	return premium, cheap
}

// applyLearnedMarket uses stored market regularities (what generally makes
// similar listings expensive or cheap) to explain and, still inside this
// search's live samples, bias the list price for the item being appraised.
func applyLearnedMarket(d PriceDecision, req EvaluateRequest, sampleN int, lowest, median, p10, p25 float64, liq string) PriceDecision {
	if d.Action != actionList && d.Action != actionImprove && d.Action != actionCraftBase {
		return d
	}
	has, missing := partitionLearnedPatterns(req)
	premParams, cheapParams := partitionLearnedParams(req)
	if len(has) == 0 && len(missing) == 0 && len(premParams) == 0 && len(cheapParams) == 0 {
		return d
	}

	shifted := false
	premium := len(has) > 0 || len(premParams) > 0
	if premium {
		why := make([]string, 0, 4)
		if len(premParams) > 0 {
			why = append(why, strings.Join(premParams, "、"))
		}
		if len(has) > 0 {
			why = append(why, joinAffixPatterns(has, 2))
		}
		d.Reasons = appendUnique(d.Reasons, "市集規律：同類高價檔突出"+strings.Join(why, "、")+"。這件具備，故按可比樣本偏高側掛。")
		if p25 > 0 && d.ListAmount > 0 && d.ListAmount < p25 {
			capAmt := p25
			if median > 0 && median < capAmt {
				capAmt = median
			}
			if capAmt > d.ListAmount {
				d.ListAmount = capAmt
				shifted = true
			}
		}
	} else {
		why := make([]string, 0, 4)
		if len(cheapParams) > 0 {
			why = append(why, strings.Join(cheapParams, "、"))
		}
		if len(missing) > 0 {
			why = append(why, joinAffixPatterns(missing, 2))
		}
		d.Reasons = appendUnique(d.Reasons, "市集規律：同類高價檔突出"+strings.Join(why, "、")+"。這件沒有，故按可比樣本偏低側掛。")
		if p25 > 0 && median > 0 && d.ListAmount >= median && p25 < d.ListAmount {
			d.ListAmount = p25
			shifted = true
		}
	}
	if shifted {
		d.ListPrice = formatPrice(d.ListAmount, d.Currency)
		d.TitleTW = listTitle(d.Action, d.ListPrice)
		d.SummaryTW = listSummary(d, sampleN, lowest, median, liq, req)
		d.Steps = listSteps(d)
	}
	return d
}

// MergePriceAdvice lets a configured model rewrite the rules decision without inventing
// a price outside comparable samples or becoming more aggressive than the evidence.
func MergePriceAdvice(rules PriceDecision, adv *Advice, req EvaluateRequest) PriceDecision {
	out := rules
	if !out.OK {
		out = DecidePrice(req)
	}
	if adv == nil {
		return sanitizeDecision(out)
	}

	out.Model = adv.Model
	out.Source = sourceAI
	out.SourceTW = "AI 覆寫決策"

	lo, hi, sampleCur, extraN := sampleBoundsWithAdvice(req, adv)
	if extraN > out.SampleCount {
		out.SampleCount = extraN
	}
	if sampleCur != "" && out.Currency == "" {
		out.Currency = sampleCur
	}

	if out.Action == actionNoQuote && extraN <= 0 && (adv.NoComps || parseAdviceAmount(adv) <= 0) {
		out.FallbackNote = "AI 未改寫：沒有可比樣本，維持不要報價。"
		out.Source = sourceRules
		out.SourceTW = "行情規則決策"
		return sanitizeDecision(out)
	}

	if out.Action == actionVendor {
		if adv.VendorTrash || adv.NoComps {
			return sanitizeDecision(out)
		}
		out.FallbackNote = "AI 提議掛單，但行情顯示應丟商店，維持規則決策。"
		out.Source = sourceRules
		out.SourceTW = "行情規則決策"
		return sanitizeDecision(out)
	}

	if out.Action == actionNoQuote && extraN > 0 {
		// Agent found real listings the on-screen search missed — allowed, still grounded.
		amt := parseAdviceAmount(adv)
		amt = clampAmount(amt, lo, hi)
		if amt <= 0 {
			amt = lo
		}
		if amt <= 0 {
			return sanitizeDecision(out)
		}
		out.Action = actionList
		out.ActionTW = actionLabel(actionList)
		out.ListAmount = amt
		out.ListPrice = formatPrice(amt, firstNonEmpty(out.Currency, sampleCur, "崇高石"))
		out.TitleTW = listTitle(actionList, out.ListPrice)
		out.SummaryTW = "放寬後找到可比掛單，按樣本掛 " + out.ListPrice + "。"
		out.Steps = []string{"在市集以 " + out.ListPrice + " 掛出這件裝備。"}
		if out.RelaxedNote == "" {
			out.RelaxedNote = "AI 以較寬條件找到可比樣本"
		}
	}

	aiAmt := parseAdviceAmount(adv)
	if aiAmt > 0 && out.Action != actionVendor && out.Action != actionNoQuote && out.Action != actionWait {
		clamped := clampAmount(aiAmt, lo, hi)
		if high, _ := parsePricedAmount(adv.HighBall); high > 0 && clamped >= high && out.ListAmount > 0 && out.ListAmount < high {
			clamped = out.ListAmount
		}
		if out.ListAmount > 0 && clamped > out.ListAmount {
			// Higher than the rules list price is more aggressive; keep the rules price
			// unless it is still inside samples and the rules price was a conservative P10
			// while AI picked a still-in-range recommended. Allow up to min(rules*1.0, hi)
			// i.e. never above rules list — evidence-backed but not greedier than rules.
			clamped = out.ListAmount
		}
		if clamped > 0 {
			out.ListAmount = clamped
			out.ListPrice = formatPrice(clamped, firstNonEmpty(out.Currency, sampleCur, "崇高石"))
		}
	}

	if out.Action == actionWait {
		if adv.VendorTrash {
			out.Action = actionVendor
			out.ActionTW = actionLabel(actionVendor)
			out.TitleTW = "丟商店或分解，不要掛市集"
			out.SummaryTW = "AI 與規則都判斷這件不值得掛市集。"
			out.Steps = []string{"把這件裝備丟給商店或分解，不要佔倉庫掛市集。"}
			out.ListPrice = ""
			out.ListAmount = 0
		} else if req.Stats.FreshCount24h > 0 && lo > 0 {
			out.Action = actionList
			out.ActionTW = actionLabel(actionList)
			out.ListAmount = lo
			out.ListPrice = formatPrice(lo, firstNonEmpty(out.Currency, sampleCur, "崇高石"))
			out.TitleTW = listTitle(actionList, out.ListPrice)
			out.SummaryTW = "有較新的可比掛單，按最低成交樣本掛 " + out.ListPrice + "，不要用舊貨中位價。"
			out.Steps = []string{"在市集以 " + out.ListPrice + " 掛出這件裝備。"}
		}
	}

	if craft := strings.TrimSpace(adv.CraftingAdvice); craft != "" {
		craft, est := markEstimateIfPriced(stripJudgmentPhrases(craft))
		if est {
			out.Estimate = true
		}
		path := craftPathFromAdvice(craft, out.CraftPath)
		if actionRank(pathToAction(path)) <= actionRank(out.Action) || out.Action == actionList {
			out.CraftPath = path
			out.CraftNote = craft
			switch path {
			case "improve_then_list":
				if actionRank(actionImprove) <= actionRank(rules.Action) || rules.Action == actionList || rules.Action == actionImprove {
					out.Action = actionImprove
				}
			case "craft_base":
				if actionRank(actionCraftBase) <= actionRank(rules.Action) || rules.Action == actionList || rules.Action == actionCraftBase {
					out.Action = actionCraftBase
				}
			}
			out.ActionTW = actionLabel(out.Action)
			if out.ListPrice != "" {
				out.TitleTW = listTitle(out.Action, out.ListPrice)
			}
		}
	}

	if s := strings.TrimSpace(stripJudgmentPhrases(adv.Summary)); s != "" && out.Action != actionVendor && out.Action != actionNoQuote {
		if !strings.Contains(s, "可選擇") && !strings.Contains(s, "你可以") {
			out.SummaryTW = clampSummaryToPrice(s, out)
		}
	}

	if out.ListPrice != "" {
		out.Steps = listSteps(out)
	}
	if adv.PriceFixerWarning != "" {
		warn := normalizePriceFixerWarning(adv.PriceFixerWarning)
		if warn != "" {
			out.Reasons = appendUnique(out.Reasons, warn)
		}
	}
	return sanitizeDecision(out)
}

func finishNoQuote(d PriceDecision) PriceDecision {
	d.Action = actionNoQuote
	d.ActionTW = actionLabel(actionNoQuote)
	d.Confidence = "低"
	d.TitleTW = "沒有可比樣本，不要掛單"
	if d.RelaxedNote != "" {
		d.SummaryTW = d.RelaxedNote + "。放寬後仍沒有符合條件的標價掛單，現在不要報價、不要掛單。"
		d.Reasons = []string{"已自動放寬：" + d.RelaxedNote, "放寬後市集仍沒有可比掛單。"}
	} else {
		d.SummaryTW = "目前沒有符合條件的標價掛單，現在不要報價、不要掛單。"
		d.Reasons = []string{"市集沒有符合條件的可比掛單。"}
	}
	d.Steps = []string{"現在不要報價、不要掛單。等出現可比樣本再估。"}
	d.CraftPath = "as_is"
	return sanitizeDecision(d)
}

func shouldVendor(req EvaluateRequest, median float64, cur string) bool {
	rarity := strings.ToLower(strings.TrimSpace(req.Item.Rarity))
	if rarity == "unique" || rarity == "currency" || rarity == "gem" {
		return false
	}
	if isNonEquipmentItem(req.Item) {
		return false
	}
	if itemHasSkillMod(req.Item) {
		return false
	}
	exaltedLike := cur == "崇高石" || cur == "exalted" || cur == ""
	cheap := exaltedLike && median > 0 && median <= 1
	if req.VendorTrashHint && (cheap || median <= 0) {
		return true
	}
	if rarity == "rare" && cheap && req.Stats.Total > 0 && !itemHasSkillMod(req.Item) {
		life := 0
		if req.Item.Pseudo != nil {
			life = req.Item.Pseudo.TotalLife
		}
		if life < 60 {
			return true
		}
	}
	return false
}

func vendorSummary(req EvaluateRequest, median float64, cur string, n int) string {
	if req.VendorTrashHint {
		return "關鍵詞綴偏垃圾裝，市集成交也落在低價區，丟商店或分解比掛單划算。"
	}
	if median > 0 {
		return fmt.Sprintf("可比樣本 %d 筆，中位只有 %s，不值得佔倉庫掛市集。", n, formatPrice(median, cur))
	}
	return "這件裝備不值得掛市集，丟商店或分解。"
}

func vendorReasons(req EvaluateRequest, median float64, cur string, n int, liq string) []string {
	var rs []string
	if req.VendorTrashHint {
		rs = append(rs, "選詞結果判定為垃圾裝。")
	}
	if median > 0 {
		rs = append(rs, fmt.Sprintf("市集中位 %s（%d 筆）。", formatPrice(median, cur), n))
	}
	if tw := liquidityTW(liq); tw != "" {
		rs = append(rs, "流動性："+tw+"。")
	}
	return rs
}

func shouldWait(liq string, fresh, n int) bool {
	if n <= 0 {
		return false
	}
	return liq == LiquidityIlliquid && fresh == 0
}

func waitSummary(n, stale, fresh int, cur string) string {
	return fmt.Sprintf("找到 %d 筆掛單，但近 24 小時沒有新單、舊貨 %d 筆，現在掛出去也不容易成交。", n, stale)
}

func waitReasons(n, stale, fresh int, lowest, median float64, cur string) []string {
	rs := []string{fmt.Sprintf("可比樣本 %d 筆，24 小時內新單 %d 筆，超過 7 天未售 %d 筆。", n, fresh, stale)}
	if lowest > 0 && median > 0 {
		rs = append(rs, fmt.Sprintf("帳面最低 %s、中位 %s，都是舊貨參考，不能當成交價。", formatPrice(lowest, cur), formatPrice(median, cur)))
	}
	return rs
}

func pickListAmount(p10, p25, median, lowest, p75 float64, liq string) float64 {
	switch liq {
	case LiquidityHigh:
		if median > 0 {
			return median
		}
	case LiquidityMedium:
		if p25 > 0 {
			return p25
		}
		if median > 0 {
			return median
		}
	case LiquidityLow, LiquidityIlliquid:
		if p10 > 0 {
			return p10
		}
		if lowest > 0 {
			return lowest
		}
	}
	if p25 > 0 {
		return p25
	}
	if median > 0 {
		return median
	}
	if p10 > 0 {
		return p10
	}
	return lowest
}

func decideCraftPath(it ItemPayload, median float64) (path, note string, estimate bool) {
	if isNonEquipmentItem(it) {
		return "as_is", "", false
	}
	if locked, msg := isLockedItem(it); locked {
		return "as_is", msg + "，按現況處理。", false
	}
	rarity := strings.ToLower(strings.TrimSpace(it.Rarity))
	open := openAffixCount(it)
	if rarity == "rare" && (open >= 3 || (it.CanFracture && it.FracturableModCount > 0 && median > 0 && median <= 8)) {
		return "craft_base", "空詞綴或破裂空間大，當胚子賣；不要把未查過的成品價當事實。", false
	}

	q := 20
	if it.Quality != nil {
		q = *it.Quality
	}
	var bits []string
	if (isWeaponItem(it) || isArmourItem(it)) && q < 20 {
		bits = append(bits, "打滿 20% 品質")
	}
	if it.Sockets == 0 && (isWeaponItem(it) || isArmourItem(it)) && !isJewelleryItem(it) {
		bits = append(bits, "開符文插槽")
	}
	if len(bits) > 0 && median >= 3 {
		return "improve_then_list",
			"先" + strings.Join(bits, "、") + "再開單。下列掛價是現況可比樣本，不是加工後售價。",
			true
	}
	if rarity == "rare" && open >= 1 && open < 3 && median >= 8 {
		return "as_is", "尚有空詞綴，但現況已有可比成交，按現況掛單。", false
	}
	return "as_is", "", false
}

func listTitle(action, price string) string {
	switch action {
	case actionImprove:
		return "先加工再開 " + price
	case actionCraftBase:
		return "當胚子掛 " + price
	default:
		return "立刻掛 " + price
	}
}

func listSummary(d PriceDecision, n int, lowest, median float64, liq string, req EvaluateRequest) string {
	cur := d.Currency
	liqTW := liquidityTW(liq)
	base := fmt.Sprintf("可比樣本 %d 筆，最低 %s、中位 %s", n, formatPrice(lowest, cur), formatPrice(median, cur))
	if liqTW != "" {
		base += "，流動性" + liqTW
	}
	base += "。按規則掛 " + d.ListPrice + "。"
	if d.CraftNote != "" {
		base += d.CraftNote
	}
	if d.Estimate {
		base += "加工後售價是估計，不是實際查過的成品價。"
	}
	if d.RelaxedNote != "" {
		base = "已自動放寬：" + d.RelaxedNote + "。" + base
	}
	if req.Stats.FilteredBaitCount > 0 {
		base += fmt.Sprintf("已剔除 %d 筆疑似釣魚低價單。", req.Stats.FilteredBaitCount)
	}
	return base
}

func listReasons(req EvaluateRequest, n int, lowest, median, p10, p25 float64, liq, cur string) []string {
	rs := []string{fmt.Sprintf("市集 %d 筆可比掛單，最低 %s、中位 %s。", n, formatPrice(lowest, cur), formatPrice(median, cur))}
	if p10 > 0 && p25 > 0 {
		rs = append(rs, fmt.Sprintf("P10–P25 為 %s–%s。", formatPrice(p10, cur), formatPrice(p25, cur)))
	}
	if tw := liquidityTW(liq); tw != "" {
		rs = append(rs, fmt.Sprintf("近 24 小時新單 %d 筆、超過 7 天未售 %d 筆，流動性%s。", req.Stats.FreshCount24h, req.Stats.StaleCount7d, tw))
	}
	if req.Stats.FilteredBaitCount > 0 {
		rs = append(rs, fmt.Sprintf("已剔除 %d 筆疑似釣魚低價單。", req.Stats.FilteredBaitCount))
	}
	return rs
}

func listSteps(d PriceDecision) []string {
	price := d.ListPrice
	switch d.Action {
	case actionImprove:
		step := "先完成加工，再以 " + price + " 掛出這件裝備。"
		if d.Estimate {
			step += "此價是現況可比樣本，不是加工後售價。"
		}
		if d.CraftNote != "" {
			return []string{d.CraftNote, step}
		}
		return []string{step}
	case actionCraftBase:
		return []string{"以 " + price + " 當胚子掛出，不要當成品報價。"}
	default:
		return []string{"在市集以 " + price + " 掛出這件裝備。"}
	}
}

func actionLabel(action string) string {
	switch action {
	case actionList:
		return "立刻掛單"
	case actionImprove:
		return "先加工再開單"
	case actionCraftBase:
		return "當胚子掛單"
	case actionVendor:
		return "丟商店／分解"
	case actionWait:
		return "先不要掛單"
	case actionNoQuote:
		return "不要報價"
	default:
		return action
	}
}

func actionRank(action string) int {
	switch action {
	case actionNoQuote:
		return 0
	case actionVendor:
		return 1
	case actionWait:
		return 2
	case actionCraftBase:
		return 3
	case actionImprove:
		return 4
	case actionList:
		return 5
	default:
		return 0
	}
}

func pathToAction(path string) string {
	switch path {
	case "improve_then_list":
		return actionImprove
	case "craft_base":
		return actionCraftBase
	case "vendor":
		return actionVendor
	default:
		return actionList
	}
}

func craftPathFromAdvice(text, fallback string) string {
	s := text
	switch {
	case strings.Contains(s, "胚子") || strings.Contains(s, "做裝胚") || strings.Contains(s, "當胚"):
		return "craft_base"
	case strings.Contains(s, "打滿") || strings.Contains(s, "開孔") || strings.Contains(s, "開槽") || strings.Contains(s, "補詞") || strings.Contains(s, "先加工"):
		return "improve_then_list"
	case strings.Contains(s, "現況") || strings.Contains(s, "直接掛") || strings.Contains(s, "按現況"):
		return "as_is"
	default:
		if fallback != "" {
			return fallback
		}
		return "as_is"
	}
}

func primaryGroup(st StatsPayload) CurrencyGroupStats {
	if len(st.Groups) > 0 {
		return st.Groups[0]
	}
	return CurrencyGroupStats{}
}

func listingMin(listings []ListingPayload) float64 {
	min := 0.0
	for _, l := range listings {
		if l.IsBait || l.Amount <= 0 {
			continue
		}
		if min == 0 || l.Amount < min {
			min = l.Amount
		}
	}
	return min
}

func sampleBounds(req EvaluateRequest) (lo, hi float64, cur string) {
	cur = dominantCurrency(req, nil)
	g := primaryGroup(req.Stats)
	if g.Lowest > 0 {
		lo = g.Lowest
	}
	for _, l := range req.Listings {
		if l.IsBait || l.Amount <= 0 {
			continue
		}
		if lo <= 0 || l.Amount < lo {
			lo = l.Amount
		}
		if l.Amount > hi {
			hi = l.Amount
		}
	}
	if hi <= 0 && req.Stats.P75 > 0 {
		hi = req.Stats.P75
	}
	if hi <= 0 && g.Median > 0 {
		hi = g.Median
	}
	if lo <= 0 && g.Lowest > 0 {
		lo = g.Lowest
	}
	return lo, hi, cur
}

func sampleBoundsWithAdvice(req EvaluateRequest, adv *Advice) (lo, hi float64, cur string, extraN int) {
	lo, hi, cur = sampleBounds(req)
	if adv == nil {
		return lo, hi, cur, extraN
	}
	for _, st := range adv.Steps {
		if st.Total > extraN {
			extraN = st.Total
		}
		if len(st.Listings) > extraN {
			extraN = len(st.Listings)
		}
		for _, l := range st.Listings {
			if l.Amount <= 0 {
				continue
			}
			if lo <= 0 || l.Amount < lo {
				lo = l.Amount
			}
			if l.Amount > hi {
				hi = l.Amount
			}
			if cur == "" {
				cur = currencyTW(l.Currency)
			}
		}
	}
	if extraN == 0 && req.Stats.Total > 0 {
		extraN = req.Stats.Total
	}
	return lo, hi, cur, extraN
}

func clampAmount(amt, lo, hi float64) float64 {
	if amt <= 0 {
		return amt
	}
	if lo > 0 && amt < lo {
		amt = lo
	}
	if hi > 0 && amt > hi {
		amt = hi
	}
	return amt
}

func parsePricedAmount(s string) (float64, string) {
	s = traditionalizeCurrencyNames(stripPriceConversion(strings.TrimSpace(s)))
	m := pricedAmountRe.FindStringSubmatch(s)
	if len(m) < 2 {
		return 0, ""
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, ""
	}
	cur := ""
	if len(m) > 2 {
		cur = m[2]
	}
	return v, cur
}

func parseAdviceAmount(adv *Advice) float64 {
	if adv == nil {
		return 0
	}
	for _, s := range []string{adv.Recommended, adv.QuickSellPrice, adv.QuickSell} {
		if amt, _ := parsePricedAmount(s); amt > 0 {
			return amt
		}
	}
	return 0
}

func confidenceForCount(n int) string {
	switch {
	case n >= 8:
		return "高"
	case n >= 3:
		return "中"
	default:
		return "低"
	}
}

func openAffixCount(it ItemPayload) int {
	n := 0
	if it.OpenPrefixes != nil {
		n += *it.OpenPrefixes
	}
	if it.OpenSuffixes != nil {
		n += *it.OpenSuffixes
	}
	if n > 0 {
		return n
	}
	return 0
}

func itemHasSkillMod(it ItemPayload) bool {
	if strings.TrimSpace(it.GrantedSkill) != "" {
		return true
	}
	if it.GrantedSkillLevel != nil && *it.GrantedSkillLevel > 0 {
		return true
	}
	for _, m := range it.Mods {
		t := m.Text
		if strings.Contains(t, "技能等級") {
			return true
		}
		low := strings.ToLower(t)
		if strings.Contains(low, "skill") && (strings.Contains(low, "level") || strings.Contains(t, "+")) {
			return true
		}
	}
	return false
}

func markEstimateIfPriced(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return s, false
	}
	if strings.Contains(s, "估計") || strings.Contains(s, "未實際查") || strings.Contains(s, "不是實際") {
		return s, strings.Contains(s, "估計") || strings.Contains(s, "未實際查")
	}
	amt, _ := parsePricedAmount(s)
	if amt > 0 {
		return "此為估計，並非實際查過成品價。" + s, true
	}
	return s, false
}

func stripJudgmentPhrases(s string) string {
	repl := []string{
		"可考慮", "可以考慮", "你可以選擇", "可自行選擇", "自行判斷",
		"可取消勾選", "放寬比例後重試", "或留作",
	}
	out := s
	for _, p := range repl {
		out = strings.ReplaceAll(out, p, "")
	}
	out = strings.Join(strings.Fields(out), " ")
	return strings.TrimSpace(out)
}

func clampSummaryToPrice(summary string, d PriceDecision) string {
	s := strings.TrimSpace(summary)
	if d.ListPrice == "" {
		return s
	}
	if amt, _ := parsePricedAmount(s); amt > 0 && d.ListAmount > 0 {
		if amt > d.ListAmount*1.01 || amt < d.ListAmount*0.5 {
			return d.SummaryTW
		}
	}
	if d.Estimate && !strings.Contains(s, "估計") && pricedAmountRe.MatchString(s) {
		s = "此為估計，並非實際查過成品價。" + s
	}
	return s
}

func appendUnique(ss []string, v string) []string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ss
	}
	for _, x := range ss {
		if x == v {
			return ss
		}
	}
	return append(ss, v)
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func sanitizeDecision(d PriceDecision) PriceDecision {
	d.TitleTW = stripJudgmentPhrases(d.TitleTW)
	d.SummaryTW = stripJudgmentPhrases(d.SummaryTW)
	d.ActionTW = stripJudgmentPhrases(d.ActionTW)
	d.CraftNote = stripJudgmentPhrases(d.CraftNote)
	d.FallbackNote = stripJudgmentPhrases(d.FallbackNote)
	for i, r := range d.Reasons {
		d.Reasons[i] = stripJudgmentPhrases(r)
	}
	for i, s := range d.Steps {
		d.Steps[i] = stripJudgmentPhrases(s)
	}
	if d.SourceTW == "" {
		if d.Source == sourceAI {
			d.SourceTW = "AI 覆寫決策"
		} else {
			d.Source = sourceRules
			d.SourceTW = "行情規則決策"
		}
	}
	if d.ActionTW == "" {
		d.ActionTW = actionLabel(d.Action)
	}
	d.OK = true
	return d
}
