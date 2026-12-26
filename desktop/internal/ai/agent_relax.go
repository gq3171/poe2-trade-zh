package ai

import (
	"context"
	"fmt"
	"math"
	"strings"
)

func (c *Client) logf(format string, args ...any) {
	if c != nil && c.Logf != nil {
		c.Logf(format, args...)
	}
}

func previewRaw(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	r := []rune(s)
	if len(r) > 180 {
		return string(r[:180])
	}
	return s
}

func isFillerAttribute(text string) bool {
	t := strings.TrimSpace(text)
	for _, k := range []string{"智慧", "力量", "敏捷", "Intelligence", "Strength", "Dexterity"} {
		if strings.Contains(t, k) && !strings.Contains(t, "需求") {
			return true
		}
	}
	return false
}

func modPriority(m ModPayload) int {
	if m.StatID == "" || isRuneGroup(m.Group) {
		return -100
	}
	if isSkillLevelText(m.Text) || m.Exact {
		return 100
	}
	if isFillerAttribute(m.Text) {
		return 5
	}
	score := 20
	if m.Checked {
		score += 8
	}
	for _, k := range []string{"傷害", "生命", "精魂", "抗性", "移動速度", "暴擊", "能量護盾", "閃避", "護甲", "投射物", "Damage", "Life", "Spirit", "Resistance"} {
		if strings.Contains(m.Text, k) {
			score += 15
			break
		}
	}
	return score
}

func topCoreMods(req EvaluateRequest, n int) []int {
	type scored struct {
		i, score int
	}
	var list []scored
	for i, m := range req.Item.Mods {
		sc := modPriority(m)
		if sc < 0 {
			continue
		}
		list = append(list, scored{i, sc})
	}
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			if list[j].score > list[i].score {
				list[i], list[j] = list[j], list[i]
			}
		}
	}
	out := []int{}
	for _, s := range list {
		if modPriority(req.Item.Mods[s.i]) <= 5 && len(out) > 0 {
			continue
		}
		out = append(out, s.i)
		if len(out) >= n {
			break
		}
	}
	return out
}

func scaledMin(m ModPayload, ratio float64) *float64 {
	if m.Value == nil {
		return nil
	}
	v := *m.Value
	if m.Exact || isSkillLevelText(m.Text) {
		x := v
		return &x
	}
	if v > 0 {
		x := math.Floor(v * ratio)
		return &x
	}
	return nil
}

func relaxationTier(req EvaluateRequest, tier int) agentAction {
	act := agentAction{
		Action:          "search_market",
		UseCategory:     req.Item.TradeCategory != "",
		IncludeBaseType: false,
		Corrupted:       "any",
	}
	switch tier {
	case 1:
		act.Strategy = "放寬第 1 階：只保留最高優先的 2～3 條非符文核心詞綴，最小值約 80%，以物品分類查直購"
		act.Status = "securable"
		for _, i := range topCoreMods(req, 3) {
			act.Mods = append(act.Mods, searchModPick{Index: i, Min: scaledMin(req.Item.Mods[i], 0.80)})
		}
	case 2:
		act.Strategy = "放寬第 2 階：保留前 2 條核心詞綴，最小值約 75%（技能等級維持精確），改查全線上"
		act.Status = "online"
		limit := 2
		for _, i := range topCoreMods(req, limit) {
			act.Mods = append(act.Mods, searchModPick{Index: i, Min: scaledMin(req.Item.Mods[i], 0.75)})
		}
		m := req.Item.Metrics
		if m.TotalDps != nil && *m.TotalDps > 0 {
			act.MinTotalDps = math.Floor(*m.TotalDps * 0.85)
		}
		if m.ES != nil && *m.ES > 0 {
			act.MinEs = math.Floor(*m.ES * 0.85)
		} else if m.Armour != nil && *m.Armour > 0 {
			act.MinArmour = math.Floor(*m.Armour * 0.85)
		} else if m.Evasion != nil && *m.Evasion > 0 {
			act.MinEvasion = math.Floor(*m.Evasion * 0.85)
		}
	default:
		act.Strategy = "放寬第 3 階：只保留 1～2 條核心詞綴，並包含離線掛單以尋找歷史參考"
		act.Status = "any"
		for _, i := range topCoreMods(req, 2) {
			act.Mods = append(act.Mods, searchModPick{Index: i, Min: scaledMin(req.Item.Mods[i], 0.75)})
		}
	}
	return act
}

func effectivePicks(req EvaluateRequest, act agentAction) []SelectedMod {
	out := []SelectedMod{}
	for _, pick := range act.Mods {
		if pick.Index < 0 || pick.Index >= len(req.Item.Mods) {
			continue
		}
		mod := req.Item.Mods[pick.Index]
		if mod.StatID == "" {
			continue
		}
		minV := pick.Min
		if (mod.Exact || isSkillLevelText(mod.Text)) && mod.Value != nil {
			if minV == nil || *minV < *mod.Value {
				v := *mod.Value
				minV = &v
			}
		}
		out = append(out, SelectedMod{Index: pick.Index, Min: minV, Reason: mod.Text})
	}
	return out
}

func chooseSelectedMods(req EvaluateRequest, verdictKeys []SelectedMod, steps []SearchStep) []SelectedMod {
	if len(verdictKeys) > 0 {
		out := []SelectedMod{}
		for _, k := range verdictKeys {
			if k.Index < 0 || k.Index >= len(req.Item.Mods) {
				continue
			}
			mod := req.Item.Mods[k.Index]
			minV := k.Min
			if (mod.Exact || isSkillLevelText(mod.Text)) && mod.Value != nil {
				if minV == nil || *minV < *mod.Value {
					v := *mod.Value
					minV = &v
				}
			}
			k.Min = minV
			out = append(out, k)
		}
		if len(out) > 0 {
			return out
		}
	}
	best := -1
	bestTotal := 0
	for i, st := range steps {
		if st.Total > bestTotal && len(st.Picks) > 0 {
			best = i
			bestTotal = st.Total
		}
	}
	if best < 0 {
		return nil
	}
	return steps[best].Picks
}

type compAnchor struct {
	count    int
	lowest   float64
	median   float64
	trimmed  float64
	currency string
	source   string
}

func bestCompAnchor(req EvaluateRequest, steps []SearchStep) (compAnchor, bool) {
	best := compAnchor{}
	found := false
	for _, st := range steps {
		if st.Total <= 0 && len(st.Listings) == 0 {
			continue
		}
		if !found || st.Total > best.count {
			best = compAnchor{
				count:    st.Total,
				lowest:   st.Lowest,
				median:   st.Median,
				trimmed:  st.TrimmedMean,
				currency: st.Currency,
				source:   fmt.Sprintf("第 %d 輪檢索", st.Round),
			}
			if best.count == 0 {
				best.count = len(st.Listings)
			}
			found = true
		}
	}
	if len(req.Listings) > 0 {
		vals := []float64{}
		cur := ""
		for _, l := range req.Listings {
			if l.Amount > 0 {
				vals = append(vals, l.Amount)
				if cur == "" {
					cur = currencyTW(l.Currency)
					if cur == "" {
						cur = l.Currency
					}
				}
			}
		}
		if len(vals) > 0 && (!found || len(req.Listings) >= best.count) {
			med := medianFloat(vals)
			low := vals[0]
			for _, v := range vals {
				if v < low {
					low = v
				}
			}
			best = compAnchor{
				count:    len(req.Listings),
				lowest:   low,
				median:   med,
				trimmed:  trimmedMeanFloat(vals),
				currency: cur,
				source:   "目前查價結果",
			}
			found = true
		}
	}
	return best, found
}

func formatPrice(amount float64, currency string) string {
	if currency == "" {
		currency = "崇高石"
	}
	rounded := math.Round(amount*10) / 10
	if math.Abs(rounded-math.Round(rounded)) < 0.05 {
		return fmt.Sprintf("%g %s", math.Round(rounded), currency)
	}
	return fmt.Sprintf("%g %s", rounded, currency)
}

func deterministicVerdict(req EvaluateRequest, steps []SearchStep) *Advice {
	anchor, ok := bestCompAnchor(req, steps)
	if !ok || anchor.median <= 0 {
		return nil
	}
	quick := anchor.median * 0.875
	high := anchor.median * 1.125
	if anchor.count >= 3 && anchor.lowest > 0 {
		quick = anchor.lowest
	}
	conf := "低"
	summary := fmt.Sprintf("僅找到 %d 筆參考掛單（%s），已直接依市集現貨給出保守區間。", anchor.count, formatPrice(anchor.median, anchor.currency))
	if anchor.count >= 3 {
		conf = "中"
		summary = fmt.Sprintf("根據%s共 %d 筆參考掛單，最低 %s、中位數 %s，已直接依真實市集價格給出區間。", anchor.source, anchor.count, formatPrice(anchor.lowest, anchor.currency), formatPrice(anchor.median, anchor.currency))
	}
	return &Advice{
		QuickSell:   formatPrice(quick, anchor.currency),
		Recommended: formatPrice(anchor.median, anchor.currency),
		HighBall:    formatPrice(high, anchor.currency),
		Confidence:  conf,
		Summary:     summary,
	}
}

func compsListingText(req EvaluateRequest, steps []SearchStep) string {
	var b strings.Builder
	b.WriteString("以下是已取得的真實可比掛單，請只根據這些數字輸出最終報價 JSON，欄位只要 quickSell、recommended、highBall、confidence、summary。\n")
	for i, l := range req.Listings {
		if i >= 10 {
			break
		}
		fmt.Fprintf(&b, "初始掛單 %d：%s｜%s\n", i+1, l.Price, l.Age)
	}
	for _, st := range steps {
		fmt.Fprintf(&b, "第 %d 輪「%s」共 %d 筆", st.Round, st.Strategy, st.Total)
		if st.Total > 0 {
			fmt.Fprintf(&b, "，最低 %g %s，中位數 %g %s", st.Lowest, st.Currency, st.Median, st.Currency)
		}
		b.WriteString("\n")
		for i, l := range st.Listings {
			fmt.Fprintf(&b, "  %d. %s｜%s\n", i+1, l.Price, l.Age)
		}
	}
	return b.String()
}

func (c *Client) synthesizeVerdict(ctx context.Context, s Settings, req EvaluateRequest, steps []SearchStep) *Advice {
	content, _, _, err := c.doChat(ctx, s, chatRequest{
		Model: s.Model,
		Messages: []chatMessage{
			{Role: "system", Content: "你是 PoE2 估價助手。只輸出純 JSON：{\"quickSell\":\"\",\"recommended\":\"\",\"highBall\":\"\",\"confidence\":\"\",\"summary\":\"\"}。全部使用繁體中文。價格必須來自提供的真實掛單，禁止憑空報價。"},
			{Role: "user", Content: compsListingText(req, steps)},
		},
		MaxTokens:   900,
		Temperature: 0.1,
	})
	if err != nil {
		c.logf("agent synthesis failed: %v", err)
		return nil
	}
	act, ok := parseAgentAction(content)
	if !ok || strings.TrimSpace(act.Recommended) == "" {
		c.logf("agent synthesis parse failed rawLen=%d preview=%s", len(content), previewRaw(content))
		return nil
	}
	return &Advice{
		QuickSell:         act.QuickSell,
		Recommended:       act.Recommended,
		HighBall:          act.HighBall,
		Confidence:        act.Confidence,
		PriceFixerWarning: act.PriceFixerWarning,
		Summary:           act.Summary,
		KeyMods:           act.KeyMods,
		VendorTrash:       act.VendorTrash,
		BuyerDriver:       act.BuyerDriver,
		QuickSellPrice:    act.QuickSellPrice,
		PatientPrice:      act.PatientPrice,
		Liquidity:         act.Liquidity,
		SellStrategy:      act.SellStrategy,
	}
}

func progressiveFallbackSearch(ctx context.Context, req EvaluateRequest, totalComps *int, searches *int, doSearch func(agentAction)) {
	for tier := 1; tier <= 3; tier++ {
		if *searches >= MaxSearchRounds || ctx.Err() != nil {
			return
		}
		if *totalComps > 0 && tier > 1 {
			return
		}
		before := *totalComps
		doSearch(relaxationTier(req, tier))
		if *totalComps > before && *totalComps > 0 {
			return
		}
	}
}
