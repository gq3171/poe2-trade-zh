package bases

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"poe2-price-checker/internal/arbitrage"
)

func leagueTW(league string) string {
	return arbitrage.DefaultDict().ResolveLeagueTW(league)
}

func resolveBaseTW(en, fallback string) string {
	en = strings.TrimSpace(en)
	if en == "" {
		return strings.TrimSpace(fallback)
	}
	tw := arbitrage.DefaultDict().ResolveItemNameTW("", "", en)
	if tw != "" && tw != en && !looksLikeInternalID(tw) {
		return tw
	}
	if strings.TrimSpace(fallback) != "" {
		return fallback
	}
	return en
}

func worthListing(q Quote) bool {
	if q.SampleCount < 2 || q.Median <= 0 {
		return false
	}
	if q.CurrencyTW == "崇高石" || q.Currency == "exalted" {
		return q.Median >= 2
	}
	return true
}

// BuildRadar returns the mapping pickup decision from craft rules plus cached quotes.
// It never queries Trade2.
func BuildRadar(league string, quotes []Quote, now time.Time) RadarResponse {
	if strings.TrimSpace(league) == "" {
		league = DefaultLeague
	}
	if now.IsZero() {
		now = time.Now()
	}

	pickup := []PickupKind{
		{
			Action: ActionPickupCraft, ActionTW: actionTW(ActionPickupCraft),
			NameTW: "符煉底材", NameEN: "Runemastered", IlvlMin: 70,
			ReasonTW: "名稱帶「符煉」的裝備底材，刷到就撿，留作終局胚子。",
			Source:   "craft_rule",
		},
		{
			Action: ActionPickupCraft, ActionTW: actionTW(ActionPickupCraft),
			NameTW: "符鍛底材", NameEN: "Runeforged", IlvlMin: 70,
			ReasonTW: "名稱帶「符鍛」的裝備底材，刷到就撿，留作終局胚子。",
			Source:   "craft_rule",
		},
		{
			Action: ActionPickupCraft, ActionTW: actionTW(ActionPickupCraft),
			NameTW: "高物等飾品", IlvlMin: 81,
			ReasonTW: "物品等級 81 以上的項鍊、戒指、腰帶撿起來當胚子。",
			Source:   "craft_rule",
		},
		{
			Action: ActionPickupCraft, ActionTW: actionTW(ActionPickupCraft),
			NameTW: "高物等武器／護甲", IlvlMin: 82,
			ReasonTW: "物品等級 82 以上的武器與護甲撿起來當胚子。",
			Source:   "craft_rule",
		},
		{
			Action: ActionVendor, ActionTW: actionTW(ActionVendor),
			NameTW:   "其餘低物等白裝",
			ReasonTW: "不是符鍛／符煉、物等又不夠的普通底材直接丟商店。",
			Source:   "craft_rule",
		},
	}

	sort.Slice(quotes, func(i, j int) bool { return quotes[i].Median > quotes[j].Median })
	var priced []PickupKind
	for _, q := range quotes {
		if !worthListing(q) {
			continue
		}
		nameTW := resolveBaseTW(q.BaseEN, q.BaseTW)
		price := formatPrice(q.Median, firstNonEmpty(q.CurrencyTW, currencyTW(q.Currency)))
		ilvlNote := ""
		if q.IlvlMin > 0 {
			ilvlNote = fmt.Sprintf("（物品等級 ≥ %d）", q.IlvlMin)
		}
		priced = append(priced, PickupKind{
			Action: ActionPickupList, ActionTW: actionTW(ActionPickupList),
			NameTW: nameTW, NameEN: q.BaseEN, IlvlMin: q.IlvlMin,
			ListPrice: price,
			ReasonTW:  fmt.Sprintf("最近查過的可比掛單 %d 筆，中位 %s%s。刷到就撿並掛單。", q.SampleCount, price, ilvlNote),
			Source:    SourceCache,
		})
		if len(priced) >= 4 {
			break
		}
	}

	rec := Decision{
		OK:          true,
		Source:      SourceRules,
		SourceTW:    sourceTW(SourceRules),
		Trade2Calls: 0,
		Confidence:  "中",
	}

	if len(priced) > 0 {
		top := priced[0]
		rec.Action = ActionPickupList
		rec.ActionTW = actionTW(ActionPickupList)
		rec.TitleTW = "刷圖時撿並掛「" + top.NameTW + "」"
		rec.SummaryTW = fmt.Sprintf("你最近查過的底材市集裡，「%s」中位 %s。刷圖時這類底材撿起來掛單；符鍛／符煉與高物等飾品也撿；其餘低物等白裝丟商店。", top.NameTW, top.ListPrice)
		rec.ListPrice = top.ListPrice
		rec.BaseNameTW = top.NameTW
		rec.BaseNameEN = top.NameEN
		rec.UsedCache = true
		rec.Source = SourceCache
		rec.SourceTW = sourceTW(SourceCache)
		rec.Reasons = []string{
			top.ReasonTW,
			"符鍛、符煉底材即使還沒查過掛單也要撿，留作胚子。",
			"物品等級 81 以上飾品、82 以上武器護甲也撿。",
			"沒有樣本的種類不會發明價格。",
		}
		rec.Steps = []string{
			"看到「" + top.NameTW + "」就撿，回城後以 " + top.ListPrice + " 掛出。",
			"看到名稱帶「符鍛」或「符煉」的裝備也撿，先留著當胚子。",
			"物品等級 81 以上的項鍊／戒指／腰帶、82 以上的武器護甲也撿。",
			"其餘低物等白裝直接丟商店。",
			"複製一件再按熱鍵，我會告訴你這件該掛、留還是丟。",
		}
		pickup = append(priced, pickup...)
	} else {
		rec.Action = ActionPickupCraft
		rec.ActionTW = actionTW(ActionPickupCraft)
		rec.TitleTW = "刷圖時撿符鍛／符煉與高物等飾品"
		rec.SummaryTW = "現在還沒有這台查過的底材掛單快取，所以不報價格。刷圖時按規則撿：符鍛、符煉、高物等飾品與高物等武器護甲；其餘白裝丟商店。複製一件後會用市集掛單告訴你這件怎麼處理。"
		rec.Reasons = []string{
			"底材不走艾瓦通貨交易所，沒有快取掛單就不會發明數字。",
			"符鍛、符煉是終局做裝底材，刷到就撿。",
			"物品等級 81 以上飾品、82 以上武器護甲能出高階詞綴，也撿。",
			"低物等普通白裝丟商店，不要佔背包。",
		}
		rec.Steps = []string{
			"看到名稱帶「符鍛」或「符煉」的裝備就撿。",
			"物品等級 81 以上的項鍊、戒指、腰帶也撿。",
			"物品等級 82 以上的武器與護甲也撿。",
			"其餘低物等白裝直接丟商店。",
			"複製一件（Ctrl+C）再按熱鍵，我會用市集掛單告訴你這件該掛單、留作胚子還是丟掉。",
		}
	}

	return RadarResponse{
		OK:             true,
		League:         league,
		LeagueTW:       leagueTW(league),
		UpdatedAt:      now.UTC().Format(time.RFC3339),
		Disclaimer:     DisclaimerTW,
		Recommendation: sanitizeDecision(rec),
		Pickup:         pickup,
		CachedQuotes:   len(quotes),
		Trade2Calls:    0,
	}
}
