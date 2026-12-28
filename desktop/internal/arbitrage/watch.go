package arbitrage

import (
	"fmt"
	"strings"
)

func watchActionTW(action string) string {
	switch action {
	case WatchSell:
		return "賣出"
	case WatchStop:
		return "停止"
	case WatchWait:
		return "等待"
	default:
		return "繼續"
	}
}

func runItemNameTW(run ExecutionRun) string {
	name := strings.TrimSpace(run.ItemNameTW)
	name = rewriteInternalItemIDs(name)
	if officialNameTW(name) {
		return name
	}
	tw := DefaultDict().ResolveItemNameTW(run.ItemBaseID, run.ItemAPIID, run.ItemNameEN)
	if officialNameTW(tw) {
		return tw
	}
	return unknownItemNameTW
}

func sameRecordedItem(run ExecutionRun, r ArbitrageRoute) bool {
	if run.RouteID != "" && r.ID == run.RouteID {
		return true
	}
	samePair := r.BuyCurrency == run.BuyCurrency && r.SellCurrency == run.SellCurrency
	if !samePair {
		return false
	}
	if run.ItemBaseID != "" && r.ItemBaseID == run.ItemBaseID {
		return true
	}
	if run.ItemAPIID != "" && r.ItemAPIID == run.ItemAPIID {
		return true
	}
	if officialNameTW(run.ItemNameTW) && r.ItemNameTW == run.ItemNameTW {
		return true
	}
	return false
}

func findRecordedRoute(run ExecutionRun, routes []ArbitrageRoute) *ArbitrageRoute {
	for i := range routes {
		if run.RouteID != "" && routes[i].ID == run.RouteID {
			return &routes[i]
		}
	}
	for i := range routes {
		if sameRecordedItem(run, routes[i]) {
			return &routes[i]
		}
	}
	return nil
}

func reminderKey(action, buyRatio, sellRatio string, qty int) string {
	return fmt.Sprintf("%s|%s|%s|%d", action, buyRatio, sellRatio, qty)
}

// ReminderKey is the exported fingerprint of a recorded-plan watch result.
func ReminderKey(action, buyRatio, sellRatio string, qty int) string {
	return reminderKey(action, buyRatio, sellRatio, qty)
}

func clipBalloon(s string, maxRunes int) string {
	rs := []rune(strings.TrimSpace(s))
	if maxRunes < 8 {
		maxRunes = 8
	}
	if len(rs) <= maxRunes {
		return string(rs)
	}
	return string(rs[:maxRunes-1]) + "…"
}

func localizeReminder(rem RunReminder) RunReminder {
	rem.ItemNameTW = rewriteInternalItemIDs(rem.ItemNameTW)
	rem.TitleTW = rewriteInternalItemIDs(rem.TitleTW)
	rem.SummaryTW = rewriteInternalItemIDs(rem.SummaryTW)
	rem.ChangedTW = rewriteInternalItemIDs(rem.ChangedTW)
	rem.BalloonTitle = rewriteInternalItemIDs(rem.BalloonTitle)
	rem.BalloonBody = rewriteInternalItemIDs(rem.BalloonBody)
	for i := range rem.Reasons {
		rem.Reasons[i] = rewriteInternalItemIDs(rem.Reasons[i])
	}
	for i := range rem.Steps {
		rem.Steps[i] = rewriteInternalItemIDs(rem.Steps[i])
	}
	return rem
}

func finishReminder(run ExecutionRun, rem RunReminder) RunReminder {
	name := runItemNameTW(run)
	if rem.ItemNameTW == "" {
		rem.ItemNameTW = name
	}
	rem.OK = true
	rem.RunID = run.ID
	rem.ActionTW = watchActionTW(rem.Action)
	if rem.BuyRatio == "" {
		rem.BuyRatio = run.BuyRatio
	}
	if rem.SellRatio == "" {
		rem.SellRatio = run.SellRatio
	}
	if rem.SuggestedQty == 0 {
		rem.SuggestedQty = run.SuggestedQty
	}
	if rem.RequiredCapitalTW == "" {
		rem.RequiredCapital = run.RequiredCapital
		rem.RequiredCapitalTW = run.RequiredCapitalTW
	}
	if rem.SellQty == 0 {
		rem.SellQty = run.SellQty
	}
	if rem.LeftoverQty == 0 {
		rem.LeftoverQty = run.LeftoverQty
	}
	if rem.ScaleMultiple == 0 {
		rem.ScaleMultiple = run.ScaleMultiple
	}
	if rem.ScaleNoteTW == "" {
		rem.ScaleNoteTW = run.ScaleNoteTW
	}
	rem.Key = reminderKey(rem.Action, rem.BuyRatio, rem.SellRatio, rem.SuggestedQty)
	if rem.BalloonTitle == "" {
		rem.BalloonTitle = clipBalloon("套利紀錄 · "+name+" · "+rem.ActionTW, 63)
	}
	if rem.BalloonBody == "" {
		body := rem.TitleTW
		if rem.ChangedTW != "" {
			body = rem.ChangedTW + " " + rem.SummaryTW
		} else if rem.SummaryTW != "" {
			body = rem.SummaryTW
		}
		if len(rem.Steps) > 0 {
			body = body + " " + rem.Steps[0]
		}
		rem.BalloonBody = clipBalloon(body, 250)
	}
	return localizeReminder(rem)
}

// ReminderShouldNotify reports whether a newly computed watch result should
// interrupt the user. The first "continue" after confirm is silent.
func ReminderShouldNotify(run ExecutionRun, rem RunReminder) bool {
	if rem.Action == "" || run.ID == "" {
		return false
	}
	if run.LastWatchAction == "" && rem.Action == WatchContinue && rem.Key == reminderKey(WatchContinue, run.BuyRatio, run.SellRatio, run.SuggestedQty) {
		return false
	}
	if rem.Action == run.LastWatchAction && rem.Key == run.LastWatchKey {
		return false
	}
	return true
}

// WatchRecordedRun compares one confirmed execution record to the latest
// snapshot and returns the next concrete action for that record.
func WatchRecordedRun(run ExecutionRun, snap *SnapshotResponse) RunReminder {
	name := runItemNameTW(run)
	buyTW := run.BuyCurrencyTW
	if buyTW == "" {
		buyTW = CurrencyNameTW(run.BuyCurrency)
	}
	sellTW := run.SellCurrencyTW
	if sellTW == "" {
		sellTW = CurrencyNameTW(run.SellCurrency)
	}
	qty := run.SuggestedQty
	if qty < 1 {
		qty = 1
	}

	if snap == nil {
		return finishReminder(run, RunReminder{
			Action:    WatchWait,
			TitleTW:   fmt.Sprintf("紀錄「%s」：先等待", name),
			ChangedTW: "暫時讀不到這筆紀錄的行情。",
			SummaryTW: "這筆已確認的套利先暫停，不要加量。",
			Reasons:   []string{"系統還沒拿到新的交易所快照，不能判斷這筆紀錄能不能繼續。"},
			Steps:     []string{"現在不要加買「" + name + "」。", "等下一則針對這筆紀錄的提醒再動。"},
		})
	}

	route := findRecordedRoute(run, snap.Routes)
	if route == nil {
		action := WatchStop
		title := fmt.Sprintf("紀錄「%s」：停止", name)
		if run.SellRatio != "" && run.SellRatio != "-" {
			action = WatchSell
			title = fmt.Sprintf("紀錄「%s」：立刻賣出", name)
		}
		return finishReminder(run, RunReminder{
			Action:    action,
			TitleTW:   title,
			ChangedTW: "這筆已確認的路線已從行情消失。",
			SummaryTW: fmt.Sprintf("不要再買入「%s」。若已買到，立刻換成%s後停手。", name, sellTW),
			Reasons: []string{
				fmt.Sprintf("系統已重新掃描，找不到你確認的「%s」（%s → %s）。", name, buyTW, sellTW),
			},
			Steps: []string{
				fmt.Sprintf("不要再買入「%s」。", name),
				"已掛未成交的買入單請取消。",
				fmt.Sprintf("若已買到，立刻在艾瓦換成%s，掛單比 %s，賣完停在%s。", sellTW, orDash(run.SellRatio), sellTW),
			},
			BuyRatio:     run.BuyRatio,
			SellRatio:    run.SellRatio,
			SuggestedQty: 0,
		})
	}

	adv := route.Advice
	if adv.Action == "" {
		adv = AdviseRoute(*route)
	}
	buyR := ratioDisplay(route.BuyLeg)
	sellR := ratioDisplay(route.SellLeg)

	switch adv.Action {
	case ActionSkip:
		action := WatchStop
		title := fmt.Sprintf("紀錄「%s」：停止", name)
		if sellR != "" && sellR != "-" {
			action = WatchSell
			title = fmt.Sprintf("紀錄「%s」：立刻賣出", name)
		}
		return finishReminder(run, RunReminder{
			Action:    action,
			TitleTW:   title,
			ChangedTW: fmt.Sprintf("這筆紀錄的 1h / 6h 毛利現在是 %+.1f%% / %+.1f%%，已不夠執行。", route.GrossROI1hPct, route.GrossROI6hPct),
			SummaryTW: fmt.Sprintf("不要再買入「%s」。若已買到，立刻換成%s。", name, sellTW),
			Reasons: append([]string{
				fmt.Sprintf("你確認時 6h 毛利約 %+.1f%%，現在是 %+.1f%%。", run.GrossROI6hPct, route.GrossROI6hPct),
			}, adv.Reasons...),
			Steps: []string{
				fmt.Sprintf("不要再買入「%s」。", name),
				"已掛未成交的買入單請取消。",
				fmt.Sprintf("若已買到，立刻用%s賣出，掛單比 %s，賣完停在%s。", sellTW, orDash(sellR), sellTW),
			},
			BuyRatio:     buyR,
			SellRatio:    sellR,
			SuggestedQty: 0,
		})
	case ActionWatch:
		return finishReminder(run, RunReminder{
			Action:    WatchWait,
			TitleTW:   fmt.Sprintf("紀錄「%s」：先等待", name),
			ChangedTW: fmt.Sprintf("這筆紀錄還在，但條件已不夠讓你繼續執行（現在 6h 毛利 %+.1f%%）。", route.GrossROI6hPct),
			SummaryTW: fmt.Sprintf("「%s」這筆已確認的套利先暫停，不要加量。", name),
			Reasons:   adv.Reasons,
			Steps: []string{
				fmt.Sprintf("不要加買「%s」。", name),
				"已掛的單先維持，不要加量。",
				"等下一則針對這筆紀錄的提醒再動。",
			},
			BuyRatio:     buyR,
			SellRatio:    sellR,
			SuggestedQty: 0,
		})
	}

	buyChanged := run.BuyRatio != "" && buyR != "" && run.BuyRatio != buyR
	sellChanged := run.SellRatio != "" && sellR != "" && run.SellRatio != sellR
	roiCollapsed := run.GrossROI6hPct >= 8 && route.GrossROI6hPct <= run.GrossROI6hPct-20

	if roiCollapsed {
		return finishReminder(run, RunReminder{
			Action:    WatchStop,
			TitleTW:   fmt.Sprintf("紀錄「%s」：停止", name),
			ChangedTW: fmt.Sprintf("這筆紀錄的 6h 毛利從 %+.1f%% 掉到 %+.1f%%。", run.GrossROI6hPct, route.GrossROI6hPct),
			SummaryTW: fmt.Sprintf("停止「%s」這筆已確認的套利。不要再買入。", name),
			Reasons: []string{
				fmt.Sprintf("價差已大幅收斂，繼續按原計畫買入會吃掉預期淨利。"),
			},
			Steps: []string{
				fmt.Sprintf("不要再買入「%s」。", name),
				"已掛未成交的買入單請取消。",
				fmt.Sprintf("若已買到，立刻用%s賣出，掛單比 %s，賣完停在%s。", sellTW, orDash(sellR), sellTW),
			},
			BuyRatio:     buyR,
			SellRatio:    sellR,
			SuggestedQty: 0,
		})
	}

	if adv.Action == ActionProbe && run.Action == ActionExecute {
		return finishReminder(run, RunReminder{
			Action:       WatchWait,
			TitleTW:      fmt.Sprintf("紀錄「%s」：先等待", name),
			ChangedTW:    "這筆紀錄從「立即執行」變成只能小量，先不要加倉。",
			SummaryTW:    fmt.Sprintf("「%s」這筆已確認的套利先暫停加量。", name),
			Reasons:      adv.Reasons,
			Steps:        []string{fmt.Sprintf("不要加買「%s」。", name), "已掛的單先維持。", "等下一則針對這筆紀錄的提醒再動。"},
			BuyRatio:     buyR,
			SellRatio:    sellR,
			SuggestedQty: adv.SuggestedQty,
		})
	}

	changedBits := make([]string, 0, 3)
	if buyChanged {
		changedBits = append(changedBits, fmt.Sprintf("買入比從 %s 改為 %s", run.BuyRatio, buyR))
	}
	if sellChanged {
		changedBits = append(changedBits, fmt.Sprintf("賣出比從 %s 改為 %s", run.SellRatio, sellR))
	}
	changed := "這筆已確認的套利仍可執行。"
	if len(changedBits) > 0 {
		changed = "這筆紀錄繼續做，但掛單比已更新：" + strings.Join(changedBits, "；") + "。"
	}

	nextQty := qty
	if buyChanged || sellChanged {
		if route.SuggestedQty > 0 {
			nextQty = route.SuggestedQty
		} else if adv.SuggestedQty > 0 {
			nextQty = adv.SuggestedQty
		}
	}
	need := formatCapitalAmount(RequiredCapitalBuy(nextQty, route.BuyLeg.AlvaRatio), buyTW)
	if run.RequiredCapitalTW != "" && nextQty == run.SuggestedQty {
		need = run.RequiredCapitalTW
	}
	sellQty := run.SellQty
	left := run.LeftoverQty
	if route.SellQty > 0 && (buyChanged || sellChanged || sellQty == 0) {
		sellQty = route.SellQty
		left = route.LeftoverQty
	}
	scaleN := route.ScaleMultiple
	scaleNote := route.ScaleNoteTW
	if scaleNote == "" {
		scaleNote = run.ScaleNoteTW
		scaleN = run.ScaleMultiple
	}
	sellStep := fmt.Sprintf("買到後立刻用%s賣出，掛單比 %s。", sellTW, orDash(sellR))
	if sellQty > 0 && left > 0 {
		sellStep = fmt.Sprintf("買到後立刻用%s賣出 %d 件，掛單比 %s，留下 %d 件「%s」。",
			sellTW, sellQty, orDash(sellR), left, name)
	} else if sellQty > 0 {
		sellStep = fmt.Sprintf("買到後立刻用%s賣出 %d 件，掛單比 %s。", sellTW, sellQty, orDash(sellR))
	}
	steps := []string{
		fmt.Sprintf("繼續這筆紀錄：用%s買入「%s」，掛單比 %s，數量 %d 件（需 %s）。這是最小能得到收益的一筆。", buyTW, name, orDash(buyR), nextQty, need),
		sellStep,
		fmt.Sprintf("賣出後停在%s，不要換回%s。", sellTW, buyTW),
	}
	if scaleNote != "" {
		steps = append(steps, scaleNote)
	}
	summary := fmt.Sprintf("按更新後的步驟繼續執行「%s」，數量仍是 %d 件（需 %s）。", name, nextQty, need)
	if scaleN > 0 {
		summary += fmt.Sprintf("放大倍數：%d 倍。", scaleN)
	} else if scaleNote != "" {
		summary += scaleNote
	}
	return finishReminder(run, RunReminder{
		Action:            WatchContinue,
		TitleTW:           fmt.Sprintf("紀錄「%s」：繼續", name),
		ChangedTW:         changed,
		SummaryTW:         summary,
		Reasons:           adv.Reasons,
		Steps:             steps,
		BuyRatio:          buyR,
		SellRatio:         sellR,
		SuggestedQty:      nextQty,
		SellQty:           sellQty,
		LeftoverQty:       left,
		ScaleMultiple:     scaleN,
		ScaleNoteTW:       scaleNote,
		RequiredCapital:   RequiredCapitalBuy(nextQty, route.BuyLeg.AlvaRatio),
		RequiredCapitalTW: need,
	})
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

// RunFromDecision builds a durable execution record from the decision the user confirmed.
func RunFromDecision(rec Recommendation, routes []ArbitrageRoute, league, leagueTW string, epoch int64) ExecutionRun {
	name := rec.ItemNameTW
	if !officialNameTW(name) {
		name = rewriteInternalItemIDs(name)
	}
	run := ExecutionRun{
		Status:            RunStatusOpen,
		League:            league,
		LeagueTW:          leagueTW,
		RouteID:           rec.RouteID,
		ItemNameEN:        rec.ItemNameEN,
		ItemNameTW:        name,
		RouteLabelTW:      rec.RouteLabelTW,
		BuyCurrency:       rec.BuyCurrency,
		BuyCurrencyTW:     CurrencyNameTW(rec.BuyCurrency),
		SellCurrency:      rec.SellCurrency,
		SellCurrencyTW:    CurrencyNameTW(rec.SellCurrency),
		SuggestedQty:      rec.SuggestedQty,
		SellQty:           rec.SellQty,
		LeftoverQty:       rec.LeftoverQty,
		ScaleMultiple:     rec.ScaleMultiple,
		ScaleNoteTW:       rec.ScaleNoteTW,
		RequiredCapital:   rec.RequiredCapital,
		RequiredCapitalTW: rec.RequiredCapitalTW,
		BuyRatio:          rec.BuyRatio,
		SellRatio:         rec.SellRatio,
		NetProfitEx:       rec.NetProfitEx,
		StopCurrencyTW:    rec.StopCurrencyTW,
		Action:            rec.Action,
		ActionTW:          rec.ActionTW,
		TitleTW:           rewriteInternalItemIDs(rec.TitleTW),
		SummaryTW:         rewriteInternalItemIDs(rec.SummaryTW),
		Reasons:           append([]string{}, rec.Reasons...),
		Steps:             append([]string{}, rec.Steps...),
		SnapshotEpoch:     epoch,
	}
	for i := range run.Reasons {
		run.Reasons[i] = rewriteInternalItemIDs(run.Reasons[i])
	}
	for i := range run.Steps {
		run.Steps[i] = rewriteInternalItemIDs(run.Steps[i])
	}
	if route := findRecordedRoute(run, routes); route != nil {
		run.RouteID = route.ID
		run.ItemBaseID = route.ItemBaseID
		run.ItemAPIID = route.ItemAPIID
		run.ItemNameEN = route.ItemNameEN
		if officialNameTW(route.ItemNameTW) {
			run.ItemNameTW = route.ItemNameTW
		}
		run.BuyCurrency = route.BuyCurrency
		run.BuyCurrencyTW = route.BuyCurrencyTW
		run.SellCurrency = route.SellCurrency
		run.SellCurrencyTW = route.SellCurrencyTW
		run.RouteLabelTW = route.RouteLabelTW
		run.GrossROI1hPct = route.GrossROI1hPct
		run.GrossROI6hPct = route.GrossROI6hPct
		if run.BuyRatio == "" {
			run.BuyRatio = ratioDisplay(route.BuyLeg)
		}
		if run.SellRatio == "" {
			run.SellRatio = ratioDisplay(route.SellLeg)
		}
		if run.SuggestedQty < 1 && route.Advice.SuggestedQty > 0 {
			run.SuggestedQty = route.Advice.SuggestedQty
		}
		if run.SellQty < 1 && route.SellQty > 0 {
			run.SellQty = route.SellQty
			run.LeftoverQty = route.LeftoverQty
		}
		if run.ScaleMultiple < 1 && route.ScaleMultiple > 0 {
			run.ScaleMultiple = route.ScaleMultiple
		}
		if run.ScaleNoteTW == "" {
			run.ScaleNoteTW = route.ScaleNoteTW
		}
		if run.RequiredCapitalTW == "" {
			if rec.RequiredCapitalTW != "" {
				run.RequiredCapital = rec.RequiredCapital
				run.RequiredCapitalTW = rec.RequiredCapitalTW
			} else {
				run.RequiredCapital = RequiredCapitalBuy(run.SuggestedQty, route.BuyLeg.AlvaRatio)
				run.RequiredCapitalTW = formatCapitalAmount(run.RequiredCapital, run.BuyCurrencyTW)
			}
		}
		if run.StopCurrencyTW == "" {
			run.StopCurrencyTW = route.SellCurrencyTW
		}
	}
	if !officialNameTW(run.ItemNameTW) {
		run.ItemNameTW = DefaultDict().ResolveItemNameTW(run.ItemBaseID, run.ItemAPIID, run.ItemNameEN)
	}
	run.ItemNameTW = rewriteInternalItemIDs(run.ItemNameTW)
	if run.LeagueTW == "" {
		run.LeagueTW = DefaultDict().ResolveLeagueTW(run.League)
	}
	return run
}
