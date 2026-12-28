package bases

import (
	"fmt"
)

func confidenceFor(n int, keep bool) string {
	switch {
	case n >= 8:
		return "高"
	case n >= 3:
		return "中"
	case keep && n == 0:
		return "中"
	default:
		return "低"
	}
}

func nameOf(it Item) string {
	n := displayBaseTW(it)
	if n == "" {
		n = displayBaseEN(it)
	}
	if n == "" {
		n = "這件底材"
	}
	return n
}

// DecideFromEvidence turns parsed fields plus optional listing stats into one action.
// It never invents a list price: ListPrice is set only when SampleCount >= MinComparable.
func DecideFromEvidence(it Item, st marketStats, flags EvidenceFlags) Decision {
	d := Decision{
		Source:       SourceRules,
		SourceTW:     sourceTW(SourceRules),
		Trade2Calls:  flags.TradeCalls,
		UsedCache:    flags.UsedCache,
		RateLimited:  flags.RateLimited,
		Cloudflare:   flags.Cloudflare,
		QueryFailed:  flags.QueryFailed,
		Insufficient: flags.Insufficient,
		BaseNameTW:   displayBaseTW(it),
		BaseNameEN:   displayBaseEN(it),
		Ilvl:         itemIlvl(it),
		Quality:      itemQuality(it),
		Sockets:      it.Sockets,
		Rarity:       it.Rarity,
	}
	if flags.UsedCache {
		d.Source = SourceCache
		d.SourceTW = sourceTW(SourceCache)
	}

	if isUniqueLike(it) || isRareLike(it) || isNonEquipment(it) {
		d.Action = ActionNotBase
		d.ActionTW = actionTW(ActionNotBase)
		d.Confidence = "高"
		d.TitleTW = "這不是底材，改用裝備估價"
		d.SummaryTW = "傳奇、稀有成品、通貨、寶石或地圖類物品不走底材決策。切到裝備估價，按熱鍵查這件的掛單價。"
		d.Reasons = []string{"剪貼簿物品不是普通或魔法做裝底材。"}
		d.Steps = []string{"切到「裝備估價」。", "再按熱鍵查這件的掛單決策。"}
		return sanitizeDecision(d)
	}
	if !isBaseCandidate(it) {
		d.Action = ActionNoQuote
		d.ActionTW = actionTW(ActionNoQuote)
		d.Confidence = "低"
		d.TitleTW = "無法辨識底材"
		d.SummaryTW = "剪貼簿內容缺少基底名稱，現在不要報價。"
		d.Reasons = []string{"解析結果沒有底材名稱。"}
		d.Steps = []string{"把滑鼠移到遊戲內裝備上再複製。"}
		return sanitizeDecision(d)
	}

	g := GradeItem(it)
	d.Tier = g.Tier
	d.TierTW = g.TierTW
	d.SampleCount = st.Count
	d.Confidence = confidenceFor(st.Count, g.Keep)
	d.Reasons = append([]string{}, g.Why...)

	if flags.Cloudflare {
		d.Action = ActionWait
		d.ActionTW = actionTW(ActionWait)
		d.TitleTW = "先驗證市集，再估這件底材"
		d.SummaryTW = "國際服市集需要 Cloudflare 驗證。先按驗證，通過後再複製這件底材。"
		d.Reasons = append(d.Reasons, "Trade2 回傳需要驗證，沒有取得掛單樣本。")
		d.Steps = []string{"按標題列「驗證」。", "通過後再複製這件底材，我會告訴你撿、掛還是丟。"}
		if g.Keep {
			d.CraftNote = "依物品欄位這件值得留，但還沒有市集樣本，不會發明價格。"
		}
		return sanitizeDecision(d)
	}

	if flags.QueryFailed && st.Count == 0 {
		d.Action = ActionWait
		d.ActionTW = actionTW(ActionWait)
		d.TitleTW = "價格尚未查到，先不要丟"
		d.SummaryTW = "市集查詢失敗，這次沒有查到價格。現在不要用「沒有掛單」當結論去丟商店。"
		d.Reasons = append(d.Reasons, "Trade2 沒有回傳可用掛單，也不是限流或驗證頁。")
		if g.Keep {
			d.Steps = []string{"這件先留在背包。", "稍後再複製一次，查到掛單後再決定掛還是留著做裝。"}
		} else {
			d.Steps = []string{"先不要丟商店。", "稍後再複製一次，查到價格再決定。"}
		}
		return sanitizeDecision(d)
	}

	if flags.RateLimited && st.Count == 0 {
		d.Action = ActionWait
		d.ActionTW = actionTW(ActionWait)
		d.TitleTW = "市集限流，先不要再查"
		d.SummaryTW = "Trade2 回傳 HTTP 429。現在不要連打熱鍵，等幾秒後再估這件。"
		d.Reasons = append(d.Reasons, "沒有可用快取，也沒有新的掛單樣本，不會發明價格。")
		if g.Keep {
			d.Steps = []string{"這件先留在背包，不要丟。", "等幾秒後再複製一次，用新的掛單決定要掛還是留著做裝。"}
		} else {
			d.Steps = []string{"先不要再查市集。", "等幾秒後再複製一次。"}
		}
		return sanitizeDecision(d)
	}

	enough := st.Count >= MinComparable && !flags.Insufficient
	if enough {
		amt := pickListAmount(st)
		if amt > 0 {
			d.ListAmount = amt
			d.Currency = st.Currency
			d.ListPrice = formatPrice(amt, st.Currency)
		}
		d.EvidenceNoteTW = fmt.Sprintf("同基底、同物品等級可比掛單 %d 筆，最低 %s、中位 %s。",
			st.Count, formatPrice(st.Lowest, st.Currency), formatPrice(st.Median, st.Currency))
		d.Reasons = append(d.Reasons, d.EvidenceNoteTW)
		if st.Fresh24h > 0 || st.Stale7d > 0 {
			d.Reasons = append(d.Reasons, fmt.Sprintf("近 24 小時新單 %d 筆、超過 7 天未售 %d 筆。", st.Fresh24h, st.Stale7d))
		}
	} else if flags.Insufficient || st.Count > 0 {
		d.Insufficient = true
		d.EvidenceNoteTW = "同基底、同物品等級的普通／魔法掛單不足，不報價，也不會用其他物等來發明價格。"
		d.Reasons = append(d.Reasons, d.EvidenceNoteTW)
	} else {
		d.EvidenceNoteTW = "沒有可比底材掛單，不會發明價格。"
		d.Reasons = append(d.Reasons, d.EvidenceNoteTW)
	}

	switch {
	case d.Insufficient:
		if g.Keep {
			d.Action = ActionPickupCraft
			d.TitleTW = "撿起來當胚子，先不報價"
			d.SummaryTW = "這件" + g.TierTW + "值得留作做裝。同基底同物品等級的可比掛單不足，現在不報價、不掛單。"
			d.Steps = []string{"撿起來放進倉庫當胚子。", "現在不要用其他物等的掛單來報價。"}
		} else {
			d.Action = ActionNoQuote
			d.TitleTW = "可比掛單不足，不報價"
			d.SummaryTW = "同基底、同物品等級的普通／魔法掛單不夠，現在不報價。這不是「查到沒人買」的丟商店結論。"
			d.Steps = []string{"先留在背包或地上再看。", "不要用其他物品等級的掛單來發明價格。"}
		}
		d.ListPrice = ""
		d.ListAmount = 0
	case enough && st.Liq == "illiquid" && st.Fresh24h == 0 && !g.Keep:
		d.Action = ActionVendor
		d.TitleTW = "丟商店，不要掛市集"
		d.SummaryTW = nameOf(it) + "沒有新的底材掛單，也不值得留作胚子。丟商店或分解。"
		d.Steps = []string{"把這件丟給商店或分解，不要佔倉庫。"}
		d.ListPrice = ""
		d.ListAmount = 0
	case enough && st.Liq == "illiquid" && st.Fresh24h == 0 && g.Keep:
		d.Action = ActionPickupCraft
		d.TitleTW = "撿起來當胚子，先不要掛單"
		d.SummaryTW = "這件" + g.TierTW + "值得留，但市集近 24 小時沒有新的底材掛單。掛出去也不容易成交，先留著做裝。"
		d.Steps = []string{"撿起來放進倉庫當胚子。", "現在不要掛市集。"}
		d.ListPrice = ""
		d.ListAmount = 0
		d.CraftNote = "沒有新鮮掛單當成交價，不會用舊貨中位價當報價。"
	case enough && cheapVendor(st) && !g.Keep:
		d.Action = ActionVendor
		d.TitleTW = "丟商店，不要掛市集"
		d.SummaryTW = fmt.Sprintf("可比樣本中位只有 %s，這件也不是終局胚子。丟商店比掛單划算。", d.ListPrice)
		d.Steps = []string{"把這件丟給商店或分解，不要佔倉庫掛市集。"}
	case enough && cheapVendor(st) && g.Keep:
		d.Action = ActionPickupCraft
		d.TitleTW = "撿起來當胚子，不要掛 " + d.ListPrice
		d.SummaryTW = fmt.Sprintf("市集底材只要 %s，掛單不划算。這件是%s，留著自己做裝。", d.ListPrice, g.TierTW)
		d.Steps = []string{"撿起來放進倉庫當胚子。", "不要以 " + d.ListPrice + " 掛市集。"}
		d.CraftNote = "掛價來自現況可比樣本，留著做裝不是因為發明了更高的成品價。"
		d.ListPrice = ""
		d.ListAmount = 0
	case enough && d.ListPrice != "":
		d.Action = ActionPickupList
		d.TitleTW = "撿起來掛 " + d.ListPrice
		d.SummaryTW = fmt.Sprintf("這件「%s」按同基底、同物品等級的可比底材掛單掛 %s。", nameOf(it), d.ListPrice)
		if g.Keep {
			d.SummaryTW += g.TierTW + "，刷到就撿。"
		}
		d.Steps = listSteps(it, d.ListPrice)
		if itemQuality(it) < 20 && isWeaponOrArmour(it) && !it.Corrupted && st.Median >= 3 {
			d.CraftNote = "先打滿 20% 品質再開單。上列掛價是現況底材樣本，不是加工後售價。"
			d.Steps = []string{d.CraftNote, "在市集以 " + d.ListPrice + " 掛出這件底材。"}
		}
	case g.Keep:
		d.Action = ActionPickupCraft
		d.TitleTW = "撿起來當胚子"
		d.SummaryTW = "這件" + g.TierTW + "值得留作做裝。市集目前沒有可比底材掛單，所以現在不報價、不掛單。"
		d.Steps = []string{"撿起來放進倉庫當胚子。", "現在不要掛市集報價。"}
	default:
		d.Action = ActionVendor
		d.TitleTW = "丟商店，不要撿"
		d.SummaryTW = "這件不是符鍛／符煉，物品等級也不夠當終局胚子，市集又沒有可比底材掛單。直接丟商店。"
		d.Steps = []string{"不要撿。若已在背包，丟給商店或分解。"}
	}

	if flags.UsedCache {
		d.Reasons = append(d.Reasons, "這次沿用 "+itoa(int(CacheTTL.Minutes()))+" 分鐘內查過的掛單，沒有再打 Trade2。")
	}
	d.ActionTW = actionTW(d.Action)
	return sanitizeDecision(d)
}

func listSteps(it Item, price string) []string {
	name := nameOf(it)
	steps := []string{"撿起「" + name + "」。", "在市集以 " + price + " 掛出這件底材。"}
	if it.Unidentified {
		steps = []string{"撿起來並鑑定。", "鑑定後在市集以 " + price + " 掛出。"}
	}
	return steps
}
