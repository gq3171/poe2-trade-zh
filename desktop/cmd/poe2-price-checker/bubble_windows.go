//go:build windows

package main

import (
	"encoding/json"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"poe2-price-checker/internal/arbitrage"
)

const (
	bubbleWidthDIP   = 380
	bubbleHeightDIP  = 248
	bubbleMarginDIP  = 16
	bubbleContinueMs = 25000

	timerBubbleAuto = 4
)

func (a *desktopApp) ensureArbCornerBubble() bool {
	if a.bubbleHwnd != 0 && isWindowValid(a.bubbleHwnd) {
		return true
	}
	className := utf16Ptr("PoE2ArbCornerBubbleClass")
	hCursor, _, _ := procLoadCursorW.Call(0, 32512)
	hBrush, _, _ := procCreateSolidBrush.Call(0x0010181D) // #1d1810 BGR
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(bubbleWndProc),
		HInstance:     a.hInst,
		HIcon:         a.hIcon,
		HIconSm:       a.hIcon,
		HCursor:       hCursor,
		HbrBackground: hBrush,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWindow|wsExLayered|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr("套利紀錄提醒"))),
		wsPopup,
		0, 0, 320, 180,
		0, 0, a.hInst, 0,
	)
	if hwnd == 0 {
		debugLog("corner bubble CreateWindowExW failed")
		return false
	}
	a.bubbleHwnd = hwnd
	procSetLayeredWindowAttributes.Call(hwnd, 0, 245, lwaAlpha)
	applyRoundedCorners(hwnd)
	return true
}

func (a *desktopApp) showArbCornerBubble(title, body, eval string, warning bool) {
	if !a.ensureArbCornerBubble() {
		return
	}
	bubble := arbitrage.CornerBubble{
		Title:      title,
		NextAction: body,
		Hint:       arbitrage.CornerBubbleHint,
		Urgent:     warning,
	}
	if eval != "" {
		var rem arbitrage.RunReminder
		if json.Unmarshal([]byte(eval), &rem) == nil {
			bubble = arbitrage.ReminderCornerBubble(rem)
		}
	}
	a.bubbleMu.Lock()
	a.bubbleTitle = bubble.Title
	a.bubbleChanged = bubble.Changed
	a.bubbleNext = bubble.NextAction
	a.bubbleHint = bubble.Hint
	a.bubbleUrgent = bubble.Urgent
	a.bubbleEval = eval
	a.bubbleMu.Unlock()

	dpi := overlayDPIForWindow(a.bubbleHwnd)
	w := scaleDIP(bubbleWidthDIP, dpi)
	h := scaleDIP(bubbleHeightDIP, dpi)
	margin := scaleDIP(bubbleMarginDIP, dpi)
	work := workAreaForWindow(a.bubbleHwnd)
	x, y := arbitrage.BottomRightRect(int(work.Left), int(work.Top), int(work.Right), int(work.Bottom), int(w), int(h), int(margin))
	procSetWindowPos.Call(
		a.bubbleHwnd,
		hwndTopmost,
		uintptr(x), uintptr(y),
		uintptr(w), uintptr(h),
		swpShowWind|swpNoActivate,
	)
	procShowWindow.Call(a.bubbleHwnd, swShowNA)
	procInvalidateRect.Call(a.bubbleHwnd, 0, 1)
	a.bubbleVis = true
	procKillTimer.Call(a.bubbleHwnd, timerBubbleAuto)
	if !bubble.Urgent {
		procSetTimer.Call(a.bubbleHwnd, timerBubbleAuto, bubbleContinueMs, 0)
	}
	debugLog("corner bubble shown urgent=%v title=%q", bubble.Urgent, bubble.Title)
}

func (a *desktopApp) hideArbCornerBubble() {
	if a.bubbleHwnd == 0 {
		return
	}
	procKillTimer.Call(a.bubbleHwnd, timerBubbleAuto)
	procShowWindow.Call(a.bubbleHwnd, swHide)
	a.bubbleVis = false
}

func (a *desktopApp) raiseArbCornerBubble() {
	if !a.bubbleVis || a.bubbleHwnd == 0 || !isWindowValid(a.bubbleHwnd) {
		return
	}
	procSetWindowPos.Call(
		a.bubbleHwnd,
		hwndTopmost,
		0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoActivate|swpShowWind,
	)
}

func (a *desktopApp) destroyArbCornerBubble() {
	if a.bubbleHwnd == 0 {
		return
	}
	procKillTimer.Call(a.bubbleHwnd, timerBubbleAuto)
	procDestroyWindow.Call(a.bubbleHwnd)
	a.bubbleHwnd = 0
	a.bubbleVis = false
}

func (a *desktopApp) openRecordedRunFromBubble() {
	eval := ""
	a.bubbleMu.Lock()
	eval = a.bubbleEval
	a.bubbleMu.Unlock()
	a.hideArbCornerBubble()
	var r rect
	if a.overlayHwnd != 0 {
		procGetWindowRect.Call(a.overlayHwnd, uintptr(unsafe.Pointer(&r)))
	}
	if r.Right-r.Left < 80 || r.Bottom-r.Top < 80 {
		cx, cy := centerWindowCoords(fitOverlaySizeDPI(overlayWidth, overlayHeight, overlayDPIForWindow(a.overlayHwnd)))
		a.showOverlayAt(cx, cy, true)
	} else {
		a.showOverlayAt(r.Left, r.Top, true)
	}
	if a.overlayWV == nil {
		return
	}
	js := `window.__poe2DesktopOpenArbRuns && window.__poe2DesktopOpenArbRuns(null);`
	if eval != "" {
		js = `window.__poe2DesktopOpenArbRuns && window.__poe2DesktopOpenArbRuns(` + eval + `);`
	}
	a.overlayWV.Eval(js)
}

func bubbleWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	a := globalApp
	if a == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
		return r
	}
	switch uMsg {
	case wmPaint:
		a.paintArbCornerBubble(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmTimer:
		if wParam == timerBubbleAuto {
			a.hideArbCornerBubble()
		}
		return 0
	case wmMouseActivate:
		return maNoActivate
	case wmLButtonUp:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		a.bubbleMu.Lock()
		closeR := a.bubbleClose
		a.bubbleMu.Unlock()
		if x >= closeR.Left && x < closeR.Right && y >= closeR.Top && y < closeR.Bottom {
			a.hideArbCornerBubble()
			return 0
		}
		a.openRecordedRunFromBubble()
		return 0
	case wmClose:
		a.hideArbCornerBubble()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return r
}

func (a *desktopApp) paintArbCornerBubble(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	dpi := overlayDPIForWindow(hwnd)
	pad := scaleDIP(14, dpi)
	closeSz := scaleDIP(22, dpi)

	bg, _, _ := procCreateSolidBrush.Call(0x0010181D)
	a.bubbleMu.Lock()
	title := a.bubbleTitle
	changed := a.bubbleChanged
	next := a.bubbleNext
	hint := a.bubbleHint
	urgent := a.bubbleUrgent
	a.bubbleMu.Unlock()
	borderColor := uintptr(0x005DA4C8)
	if urgent {
		borderColor = 0x004BB1F0
	}
	border, _, _ := procCreateSolidBrush.Call(borderColor)
	defer procDeleteObject.Call(bg)
	defer procDeleteObject.Call(border)
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), border)
	inner := rect{Left: rc.Left + 2, Top: rc.Top + 2, Right: rc.Right - 2, Bottom: rc.Bottom - 2}
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&inner)), bg)

	closeR := rect{
		Left:   rc.Right - pad - closeSz,
		Top:    rc.Top + pad - 2,
		Right:  rc.Right - pad + 2,
		Bottom: rc.Top + pad + closeSz,
	}
	a.bubbleMu.Lock()
	a.bubbleClose = closeR
	a.bubbleMu.Unlock()

	procSetBkMode.Call(hdc, transparent)
	titleFont := createUIFont(-scaleDIP(15, dpi), fwSemibold)
	bodyFont := createUIFont(-scaleDIP(13, dpi), 400)
	hintFont := createUIFont(-scaleDIP(11, dpi), 400)
	defer procDeleteObject.Call(titleFont)
	defer procDeleteObject.Call(bodyFont)
	defer procDeleteObject.Call(hintFont)

	procSetTextColor.Call(hdc, 0x00BCCCD4)
	drawUTF16(hdc, "×", &closeR, dtCenter|dtVCenter|dtSingleLine|dtNoprefix)

	textR := rect{Left: rc.Left + pad, Top: rc.Top + pad, Right: closeR.Left - 6, Bottom: rc.Top + pad + scaleDIP(22, dpi)}
	procSetTextColor.Call(hdc, 0x008CD0EB)
	old, _, _ := procSelectObject.Call(hdc, titleFont)
	drawUTF16(hdc, title, &textR, dtWordBreak|dtEndEllipsis|dtNoprefix)

	y := textR.Bottom + scaleDIP(6, dpi)
	if changed != "" {
		chgR := rect{Left: rc.Left + pad, Top: y, Right: rc.Right - pad, Bottom: y + scaleDIP(40, dpi)}
		procSelectObject.Call(hdc, bodyFont)
		procSetTextColor.Call(hdc, 0x004BB1F0)
		drawUTF16(hdc, changed, &chgR, dtWordBreak|dtEndEllipsis|dtNoprefix)
		y = chgR.Bottom + scaleDIP(4, dpi)
	}
	nextR := rect{Left: rc.Left + pad, Top: y, Right: rc.Right - pad, Bottom: rc.Bottom - pad - scaleDIP(22, dpi)}
	procSelectObject.Call(hdc, bodyFont)
	procSetTextColor.Call(hdc, 0x00E8F1F5)
	drawUTF16(hdc, next, &nextR, dtWordBreak|dtEndEllipsis|dtNoprefix)

	hintR := rect{Left: rc.Left + pad, Top: rc.Bottom - pad - scaleDIP(18, dpi), Right: rc.Right - pad, Bottom: rc.Bottom - pad}
	procSelectObject.Call(hdc, hintFont)
	procSetTextColor.Call(hdc, 0x00BCCCD4)
	drawUTF16(hdc, hint, &hintR, dtSingleLine|dtEndEllipsis|dtNoprefix)
	procSelectObject.Call(hdc, old)
}

func createUIFont(height, weight int32) uintptr {
	face := utf16Ptr("Microsoft JhengHei UI")
	h, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0, uintptr(weight),
		0, 0, 0, defaultCharset, 0, 0, clearTypeQuality, 0,
		uintptr(unsafe.Pointer(face)),
	)
	return h
}

func drawUTF16(hdc uintptr, s string, r *rect, format uint32) {
	if s == "" || r == nil {
		return
	}
	u, err := windows.UTF16FromString(s)
	if err != nil || len(u) == 0 {
		return
	}
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(r)), uintptr(format))
}

func workAreaForWindow(hwnd uintptr) rect {
	work := rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	var pt point
	if hwnd != 0 {
		var wr rect
		if procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr))); wr.Right > wr.Left {
			pt.X = (wr.Left + wr.Right) / 2
			pt.Y = (wr.Top + wr.Bottom) / 2
		}
	}
	if pt.X == 0 && pt.Y == 0 {
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	}
	hMon, _, _ := procMonitorFromPoint.Call(
		uintptr(uint32(pt.X))|(uintptr(uint32(pt.Y))<<32),
		monitorDefaultToNearest,
	)
	if hMon != 0 {
		var mi monitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if r, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi))); r != 0 {
			return mi.RcWork
		}
	}
	sw, _, _ := procGetSystemMetrics.Call(smCXScreen)
	sh, _, _ := procGetSystemMetrics.Call(smCYScreen)
	if sw > 0 && sh > 0 {
		work.Right = int32(sw)
		work.Bottom = int32(sh)
	}
	return work
}
