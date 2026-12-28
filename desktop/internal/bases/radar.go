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

func hasHan(s string) bool {
	for _, r := range s {
		if r >= 0x3400 && r <= 0x9fff {
			return true
		}
	}
	return false
}

func resolveBaseTW(en, fallback string) string {
	en = strings.TrimSpace(en)
	fallback = strings.TrimSpace(fallback)
	if en != "" {
		tw := strings.TrimSpace(arbitrage.DefaultDict().ResolveItemNameTW("", "", en))
		if hasHan(tw) && tw != en && !looksLikeInternalID(tw) {
			return tw
		}
	}
	if hasHan(fallback) && !looksLikeInternalID(fallback) {
		return fallback
	}
	return ""
}

func worthListing(q Quote) bool {
	if q.SampleCount < MinComparable || q.Median <= 0 {
		return false
	}
	if q.CurrencyTW == "崇高石" || q.Currency == "exalted" {
		return q.Median >= 2
	}
	return true
}

// BuildRadar returns pickup rules plus prices from bases the user already copied.
// It cannot see ground drops and never queries Trade2.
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
			ReasonTW: "名稱帶「符煉」的普通或魔法裝備底材，刷到就撿，留作終局胚子。掛價依稀有度分開估。",
			Source:   "craft_rule",
		},
		{
			Action: ActionPickupCraft, ActionTW: actionTW(ActionPickupCraft),
			NameTW: "符鍛底材", NameEN: "Runeforged", IlvlMin: 70,
			ReasonTW: "名稱帶「符鍛」的普通或魔法裝備底材，刷到就撿，留作終局胚子。掛價依稀有度分開估。",
			Source:   "craft_rule",
		},
		{
			Action: ActionPickupCraft, ActionTW: actionTW(ActionPickupCraft),
			NameTW: "高物等飾品", IlvlMin: 81,
			ReasonTW: "物品等級 81 以上的普通或魔法項鍊、戒指、腰帶撿起來當胚子。掛價依稀有度分開估。",
			Source:   "craft_rule",
		},
		{
			Action: ActionPickupCraft, ActionTW: actionTW(ActionPickupCraft),
			NameTW: "高物等武器／護甲", IlvlMin: 82,
			ReasonTW: "物品等級 82 以上的普通或魔法武器與護甲撿起來當胚子。掛價依稀有度分開估。",
			Source:   "craft_rule",
		},
		{
			Action: ActionVendor, ActionTW: actionTW(ActionVendor),
			NameTW:   "其餘低物等白裝",
			ReasonTW: "不是符鍛／符煉、物等又不夠的普通底材直接丟商店。稀有成品改用裝備估價。",
			Source:   "craft_rule",
		},
	}

	sort.Slice(quotes, func(i, j int) bool { return quotes[i].Median > quotes[j].Median })
	var priced []PickupKind
	for _, q := range quotes {
		if !worthListing(q) {
			continue
		}
		if !quoteIsExact(q) {
			continue
		}
		nameTW := resolveBaseTW(q.BaseEN, q.BaseTW)
		if nameTW == "" {
			nameTW = "這件底材"
		}
		price := formatPrice(q.Median, firstNonEmpty(q.CurrencyTW, currencyTW(q.Currency)))
		ilvl := q.Ilvl
		ilvlNote := ""
		if ilvl > 0 {
			ilvlNote = fmt.Sprintf("、物品等級 %d", ilvl)
		}
		sockNote := ""
		if q.Sockets >= 2 {
			sockNote = fmt.Sprintf("、%d 插槽", q.Sockets)
		}
		rtw := rarityTW(q.Rarity)
		priced = append(priced, PickupKind{
			Action: ActionPickupList, ActionTW: actionTW(ActionPickupList),
			NameTW: nameTW, NameEN: q.BaseEN, IlvlMin: ilvl,
			ListPrice: price,
			ReasonTW:  fmt.Sprintf("你複製過的這件%s（%d 筆可比掛單，中位 %s%s%s）。再刷到同基底、同物品等級的%s底材可以掛這個價。魔法帶詞綴，不和普通共用這個價。不是地上掉落偵測。", rtw, q.SampleCount, price, ilvlNote, sockNote, rtw),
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
		rec.TitleTW = "撿取規則：你複製過的「" + top.NameTW + "」可掛 " + top.ListPrice
		rec.SummaryTW = fmt.Sprintf("看不到地上掉落，也不讀遊戲記憶體。你已經複製估過的「%s」中位 %s。再刷到同基底、同物品等級、同稀有度的底材就撿並掛單；普通與魔法分開估。符鍛／符煉與高物等飾品也撿；其餘低物等白裝丟商店。稀有成品改用裝備估價。", top.NameTW, top.ListPrice)
		rec.ListPrice = top.ListPrice
		rec.BaseNameTW = top.NameTW
		rec.BaseNameEN = top.NameEN
		rec.UsedCache = true
		rec.Source = SourceCache
		rec.SourceTW = sourceTW(SourceCache)
		rec.Reasons = []string{
			top.ReasonTW,
			"這是撿取規則加上你複製過的底材價格，不是這張圖地上的偵測。",
			"符鍛、符煉底材即使還沒複製過也要撿，留作胚子。",
			"物品等級 81 以上飾品、82 以上武器護甲也撿。",
			"沒有複製過的種類不會發明價格。",
		}
		rec.Steps = []string{
			"再刷到「" + top.NameTW + "」、同物品等級、同稀有度的底材就撿，回城後以 " + top.ListPrice + " 掛出。普通與魔法分開估。",
			"看到名稱帶「符鍛」或「符煉」的普通或魔法裝備也撿，先留著當胚子。",
			"物品等級 81 以上的項鍊／戒指／腰帶、82 以上的武器護甲也撿。",
			"其餘低物等白裝直接丟商店。稀有成品複製後會改走裝備估價。",
			"複製一件再按熱鍵，我會告訴你這件該掛、留還是丟。",
		}
		pickup = append(priced, pickup...)
	} else {
		rec.Action = ActionPickupCraft
		rec.ActionTW = actionTW(ActionPickupCraft)
		rec.TitleTW = "撿取規則：符鍛／符煉與高物等飾品"
		rec.SummaryTW = "看不到地上掉落，也不讀遊戲記憶體。現在還沒有你複製過的底材掛單，所以不報價格。按規則撿：符鍛、符煉、高物等飾品與高物等武器護甲；其餘白裝丟商店。複製一件普通或魔法底材後，才會用市集掛單告訴你這件怎麼處理。"
		rec.Reasons = []string{
			"這是撿取規則，不是這張圖地上的偵測。",
			"底材不走艾瓦通貨交易所，沒有你複製過的掛單就不會發明數字。",
			"符鍛、符煉是終局做裝底材，刷到就撿。",
			"物品等級 81 以上飾品、82 以上武器護甲能出高階詞綴，也撿。",
			"低物等普通白裝丟商店。稀有成品改用裝備估價。",
		}
		rec.Steps = []string{
			"看到名稱帶「符鍛」或「符煉」的普通或魔法裝備就撿。掛價依稀有度分開估。",
			"物品等級 81 以上的項鍊、戒指、腰帶也撿。",
			"物品等級 82 以上的武器與護甲也撿。",
			"其餘低物等白裝直接丟商店。稀有成品不要當底材。",
			"複製一件普通或魔法底材再按熱鍵，我會用市集掛單告訴你這件該掛單、留作胚子還是丟掉。",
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
