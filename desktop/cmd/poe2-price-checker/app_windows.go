//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"

	"poe2-price-checker/internal/bridge"
	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/server"
	"poe2-price-checker/internal/trade"
)

const (
	overlayWidth  = 640 // logical DIPs
	overlayHeight = 860 // logical DIPs
	verifyWidth   = 1120
	verifyHeight  = 780

	timerPollPoE2 = 1
	timerDrag     = 2
	hotkeyCtrlD   = 1
	hotkeyEsc     = 2
	trayIconID    = 100

	menuCheckClipboard = 1001
	menuOpenVerify     = 1002
	menuOpenTradeWeb   = 1003
	menuToggleOverlay  = 1004
	menuExit           = 1005
)

type bridgeResult struct {
	ID             string `json:"id"`
	Status         int    `json:"status"`
	ContentType    string `json:"contentType"`
	Body           string `json:"body"`
	Err            string `json:"err"`
	RetryAfter     string `json:"retryAfter,omitempty"`
	RateLimit      string `json:"rateLimit,omitempty"`
	RateLimitState string `json:"rateLimitState,omitempty"`
	CfMitigated    string `json:"cfMitigated,omitempty"`
	Page           string `json:"page,omitempty"`
	PageChallenged bool   `json:"pageChallenged,omitempty"`
	Title          string `json:"title,omitempty"`
}

type desktopApp struct {
	hInst    uintptr
	hIcon    uintptr
	dataPath string
	srv      *server.Server
	client   *trade.Client

	overlayHwnd uintptr
	overlayWV   *edge.Chromium
	overlayVis  bool

	verifyHwnd  uintptr
	verifyWV    *edge.Chromium
	verifyReady bool

	hotkeyActive             bool
	escHotkeyActive          bool
	lastLoggedFG             uintptr
	lastPoE2Hwnd             uintptr
	pendingHotkey            string
	hotkeyMu                 sync.Mutex
	hotkeyName               string
	hotkeyMods               uint32
	hotkeyVK                 uint16
	hotkeyScan               uint16
	opacityMu                sync.Mutex
	pendingOpacity           int
	opacity                  int
	ctrlDBusy                atomic.Bool
	sendInputBlockedNotified bool

	dragActive      bool
	dragStartCursor point
	dragStartRect   rect
	dragStartedAt   time.Time

	dispatchMu sync.Mutex
	dispatchQ  []func()

	bridgeMu      sync.Mutex
	bridgeSeq     atomic.Uint64
	bridgePending map[string]chan bridgeResult

	urlMu      sync.Mutex
	pendingURL string

	searchBlockedMu     sync.Mutex
	lastSearchBlockedAt time.Time
	lastClearanceDropAt time.Time
	lastPageChallenged  bool
	verifyNavMu         sync.Mutex
	lastVerifyNav       time.Time
}

var globalApp *desktopApp

func runDesktopApp() {
	runtime.LockOSThread()
	enableDPIAwareness()

	mutexHandle, ok := acquireSingleInstanceMutex("Local\\PoE2PriceCheckerDesktopMutex")
	if !ok {
		showInfoBox(
			"流亡估價師",
			"程式已在右下角系統托盤中運行。\n\n在《流亡黯道 2》（無邊框視窗模式）中把滑鼠移到裝備上按 Ctrl+3 即可查價。",
		)
		return
	}
	defer procCloseHandle.Call(mutexHandle)

	procOleInitialize.Call(0)
	defer procOleUninitialize.Call()

	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		localAppData = os.TempDir()
	}
	dataPath := filepath.Join(localAppData, "PoE2PriceChecker", "WebView2Data")
	_ = os.MkdirAll(dataPath, 0o755)

	client := trade.NewClient()
	client.Logf = debugLog

	// Start local WebSocket bridge (127.0.0.1:47821) for zero-login Edge/Chrome extension cooperation.
	// If the port is busy, skip gracefully so the desktop app still runs normally.
	extBridge, bErr := bridge.Start(func(connected bool) {
		debugLog("extension bridge connected=%v", connected)
		if globalApp != nil {
			globalApp.dispatch(func() {
				if globalApp.overlayWV != nil {
					globalApp.overlayWV.Eval(fmt.Sprintf("window.__poe2DesktopExtensionStatus && window.__poe2DesktopExtensionStatus(%v);", connected))
				}
			})
		}
	})
	if bErr != nil {
		debugLog("extension bridge disabled (port busy): %v", bErr)
	} else {
		defer extBridge.Close()
		client.SetExtensionBridgeWithHeaders(extBridge.FetchWithHeaders, extBridge.Connected)
		debugLog("extension bridge listening on %s", extBridge.Addr())
	}

	srv, err := server.Start(client)
	if err == nil && srv.AIClient != nil {
		srv.AIClient.Logf = debugLog
		srv.Logf = debugLog
	}
	if err != nil {
		showInfoBox("流亡估價師 - 啟動失敗", "無法啟動本機服務："+err.Error())
		return
	}
	defer srv.Close()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	hIcon := loadEmbeddedAppIcon(32)
	defer procDestroyIcon.Call(hIcon)

	app := &desktopApp{
		hInst:         hInst,
		hIcon:         hIcon,
		dataPath:      dataPath,
		srv:           srv,
		client:        client,
		bridgePending: make(map[string]chan bridgeResult),
	}
	globalApp = app
	cfgLoaded := config.LoadConfig()
	loaded := lookupHotkey(cfgLoaded.Hotkey)
	app.opacity = cfgLoaded.Opacity
	app.hotkeyName = loaded.Name
	app.hotkeyMods = loaded.Mods
	app.hotkeyVK = loaded.VK
	app.hotkeyScan = loaded.Scan

	srv.SetHotkeyHandler(func(hotkey string) {
		app.hotkeyMu.Lock()
		app.pendingHotkey = hotkey
		app.hotkeyMu.Unlock()
		if app.overlayHwnd != 0 {
			procPostMessageW.Call(app.overlayHwnd, wmAppSetHotkey, 0, 0)
		}
	})

	srv.SetOpacityHandler(func(opacity int) {
		app.opacityMu.Lock()
		app.pendingOpacity = opacity
		app.opacityMu.Unlock()
		if app.overlayHwnd != 0 {
			procPostMessageW.Call(app.overlayHwnd, wmAppSetOpacity, 0, 0)
		}
	})

	srv.SetSearchBlockedHandler(func(kind string) {
		app.dispatch(func() {
			app.recoverBlockedSearch(kind)
		})
	})

	srv.SetWindowHandler(func(action, rawURL string) {
		debugLog("http window action=%s", action)
		if app.overlayHwnd == 0 {
			debugLog("window action ignored: overlay hwnd is 0")
			return
		}
		switch action {
		case "drag-start":
			procPostMessageW.Call(app.overlayHwnd, wmAppDragStart, 0, 0)
		case "hide":
			procPostMessageW.Call(app.overlayHwnd, wmAppHide, 0, 0)
		case "open-auth":
			procPostMessageW.Call(app.overlayHwnd, wmAppOpenAuth, 0, 0)
		case "check-clipboard":
			procPostMessageW.Call(app.overlayHwnd, wmAppClipboard, 0, 0)
		case "open-url":
			app.urlMu.Lock()
			app.pendingURL = rawURL
			app.urlMu.Unlock()
			procPostMessageW.Call(app.overlayHwnd, wmAppOpenURL, 0, 0)
		}
	})

	if err := app.initOverlayWindow(); err != nil {
		showInfoBox("流亡估價師 - 啟動失敗", err.Error())
		return
	}

	// Re-attach the built-in verify WebView2 (same %LOCALAPPDATA%\PoE2PriceChecker\WebView2Data
	// profile) without showing the window. Otherwise this process has no fetch bridge until
	// the user opens 驗證, and every Trade2 call falls through to via=direct (Cloudflare 403).
	app.restoreVerifySession()

	app.addTrayIcon()
	app.updateTrayTip()
	defer app.removeTrayIcon()

	// Start 200ms foreground-window poller on the UI thread for dynamic Ctrl+D registration
	procSetTimer.Call(app.overlayHwnd, timerPollPoE2, 200, 0)
	defer procKillTimer.Call(app.overlayHwnd, timerPollPoE2)

	// Show welcome overlay centered on first launch so user sees it is running
	cx, cy := centerWindowCoords(fitOverlaySizeDPI(overlayWidth, overlayHeight, overlayDPIForWindow(app.overlayHwnd)))
	app.showOverlayAt(cx, cy, true)

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (a *desktopApp) dispatch(fn func()) {
	a.dispatchMu.Lock()
	a.dispatchQ = append(a.dispatchQ, fn)
	a.dispatchMu.Unlock()
	if a.overlayHwnd != 0 {
		procPostMessageW.Call(a.overlayHwnd, wmAppDispatch, 0, 0)
	}
}

func (a *desktopApp) drainDispatch() {
	for {
		a.dispatchMu.Lock()
		if len(a.dispatchQ) == 0 {
			a.dispatchMu.Unlock()
			return
		}
		fn := a.dispatchQ[0]
		a.dispatchQ = a.dispatchQ[1:]
		a.dispatchMu.Unlock()
		fn()
	}
}

func (a *desktopApp) initOverlayWindow() error {
	className := utf16Ptr("PoE2PriceCheckerOverlayClass")
	hCursor, _, _ := procLoadCursorW.Call(0, 32512)       // IDC_ARROW
	hBrush, _, _ := procCreateSolidBrush.Call(0x000A0D0F) // #0f0d0a in BGR

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(overlayWndProc),
		HInstance:     a.hInst,
		HIcon:         a.hIcon,
		HIconSm:       a.hIcon,
		HCursor:       hCursor,
		HbrBackground: hBrush,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	fitW, fitH := fitOverlaySizeDPI(overlayWidth, overlayHeight, overlayDPIForWindow(a.overlayHwnd))
	cx, cy := centerWindowCoords(fitW, fitH)
	hwnd, _, _ := procCreateWindowExW.Call(
		wsExTopmost|wsExLayered|wsExToolWindow,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr("流亡估價師"))),
		wsPopup|wsClipChildren,
		uintptr(cx), uintptr(cy),
		uintptr(fitW), uintptr(fitH),
		0, 0, a.hInst, 0,
	)
	if hwnd == 0 {
		return errors.New("建立浮窗失敗 (CreateWindowExW)")
	}
	a.overlayHwnd = hwnd

	// Semi-transparent (~93% opacity) + Windows 11 rounded corners
	a.applyOpacity(a.opacity)
	applyRoundedCorners(hwnd)

	wv := edge.NewChromium()
	wv.DataPath = a.dataPath
	wv.MessageCallback = a.handleOverlayMessage
	wv.AcceleratorKeyCallback = func(vkey uint) bool {
		if vkey == vkEscape {
			a.hideOverlay(true)
			return true
		}
		return false
	}
	if !wv.Embed(hwnd) {
		return errors.New("初始化 WebView2 失敗：請確認系統已安裝 Microsoft Edge WebView2 Runtime。")
	}
	if ctrl := wv.GetController(); ctrl != nil {
		if ctrl2 := ctrl.GetICoreWebView2Controller2(); ctrl2 != nil {
			_ = ctrl2.PutDefaultBackgroundColor(edge.COREWEBVIEW2_COLOR{A: 255, R: 15, G: 13, B: 10})
		}
	}
	wv.Resize()
	wv.Navigate(a.srv.URL() + "/")
	a.overlayWV = wv
	return nil
}

func (a *desktopApp) showOverlayAt(x, y int32, focus bool) {
	if a.overlayHwnd == 0 {
		return
	}
	fitW, fitH := fitOverlaySizeDPI(overlayWidth, overlayHeight, overlayDPIForWindow(a.overlayHwnd))
	procSetWindowPos.Call(
		a.overlayHwnd,
		hwndTopmost,
		uintptr(x), uintptr(y),
		uintptr(fitW), uintptr(fitH),
		swpShowWind,
	)
	procShowWindow.Call(a.overlayHwnd, swShow)
	if a.overlayWV != nil {
		_ = a.overlayWV.Show()
		a.overlayWV.Resize()
		if focus {
			procSetForegroundWindow.Call(a.overlayHwnd)
			a.overlayWV.Focus()
		}
	}
	a.overlayVis = true
}

// beginDrag starts a UI-thread cursor poll. GetCursorPos, GetWindowRect and
// SetWindowPos all use physical screen pixels for a per-monitor DPI-aware process,
// so WebView2 zoom/DPI does not affect the delta.
func (a *desktopApp) beginDrag() {
	if a.overlayHwnd == 0 || !a.overlayVis {
		return
	}
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	var r rect
	procGetWindowRect.Call(a.overlayHwnd, uintptr(unsafe.Pointer(&r)))
	a.dragStartCursor = pt
	a.dragStartRect = r
	a.dragStartedAt = time.Now()
	a.dragActive = true
	procSetTimer.Call(a.overlayHwnd, timerDrag, 10, 0)
}

func (a *desktopApp) stopDrag() {
	if !a.dragActive && a.overlayHwnd == 0 {
		return
	}
	a.dragActive = false
	if a.overlayHwnd != 0 {
		procKillTimer.Call(a.overlayHwnd, timerDrag)
	}
}

func (a *desktopApp) tickDrag() {
	if !a.dragActive || a.overlayHwnd == 0 || !a.overlayVis {
		a.stopDrag()
		return
	}
	// Safety stop so a missed button-up can never leave the window glued to the cursor.
	if time.Since(a.dragStartedAt) > 2*time.Minute {
		a.stopDrag()
		return
	}
	down, _, _ := procGetAsyncKeyState.Call(vkLButton)
	if down&0x8000 == 0 {
		a.stopDrag()
		return
	}
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	newX := a.dragStartRect.Left + (pt.X - a.dragStartCursor.X)
	newY := a.dragStartRect.Top + (pt.Y - a.dragStartCursor.Y)
	procSetWindowPos.Call(
		a.overlayHwnd,
		0,
		uintptr(int32(newX)),
		uintptr(int32(newY)),
		0,
		0,
		swpNoSize|swpNoZOrder|swpNoActivate,
	)
}

func (a *desktopApp) hideOverlay(restorePoE2 bool) {
	debugLog("overlay hidden restorePoE2=%v", restorePoE2)
	if a.overlayHwnd == 0 {
		return
	}
	if a.overlayWV != nil {
		_ = a.overlayWV.Hide()
	}
	procShowWindow.Call(a.overlayHwnd, swHide)
	a.overlayVis = false
	a.stopDrag()
	if restorePoE2 && a.lastPoE2Hwnd != 0 && isPoE2Window(a.lastPoE2Hwnd) {
		procSetForegroundWindow.Call(a.lastPoE2Hwnd)
	}
}

func (a *desktopApp) toggleOverlay() {
	if a.overlayVis {
		a.hideOverlay(false)
	} else {
		cx, cy := centerWindowCoords(fitOverlaySizeDPI(overlayWidth, overlayHeight, overlayDPIForWindow(a.overlayHwnd)))
		a.showOverlayAt(cx, cy, true)
	}
}

func (a *desktopApp) loadItemInOverlay(text string, nearCursor bool) {
	if nearCursor {
		x, y := computeOverlayPositionNearCursor(fitOverlaySizeDPI(overlayWidth, overlayHeight, overlayDPIForWindow(a.overlayHwnd)))
		a.showOverlayAt(x, y, true)
	} else {
		var r rect
		procGetWindowRect.Call(a.overlayHwnd, uintptr(unsafe.Pointer(&r)))
		if !a.overlayVis {
			cx, cy := centerWindowCoords(fitOverlaySizeDPI(overlayWidth, overlayHeight, overlayDPIForWindow(a.overlayHwnd)))
			a.showOverlayAt(cx, cy, true)
		} else {
			a.showOverlayAt(r.Left, r.Top, true)
		}
	}
	if a.overlayWV != nil {
		a.overlayWV.Eval("window.__poe2DesktopSwitchToAppraisal && window.__poe2DesktopSwitchToAppraisal();")
		encoded, _ := json.Marshal(text)
		a.overlayWV.Eval(fmt.Sprintf("window.__poe2DesktopLoadItem && window.__poe2DesktopLoadItem(%s);", string(encoded)))
	}
}

func (a *desktopApp) handleOverlayMessage(raw string) {
	var msg struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	}
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		return
	}
	switch msg.Type {
	case "startDrag":
		// WebView2's child HWND keeps mouse capture, so WM_NCLBUTTONDOWN/HTCAPTION
		// is ignored. Track the physical cursor on the UI thread instead.
		a.dispatch(a.beginDrag)
	case "hide":
		a.hideOverlay(true)
	case "openExternal":
		if strings.HasPrefix(msg.URL, "https://") || strings.HasPrefix(msg.URL, "http://") {
			openURLInBrowser(msg.URL)
		}
	case "openVerify":
		debugLog("overlay requested openVerify")
		// Do not create the second WebView2 inside the WebView2 message callback.
		// Embed() runs a nested GetMessage loop; doing that re-entrantly from
		// MessageReceived can hang or never finish controller creation.
		a.dispatch(a.openVerifyWindow)
	case "checkClipboard":
		a.checkCurrentClipboard(false)
	}
}

func (a *desktopApp) pollPoE2Foreground() {
	fg, _, _ := procGetForegroundWindow.Call()
	if fg != a.lastLoggedFG {
		a.lastLoggedFG = fg
		debugLog("foreground hwnd=%#x title=%q exe=%q poe2=%v overlay=%v", fg, getWindowTitle(fg), getWindowProcessExe(fg), isPoE2Window(fg), foregroundBelongsTo(fg, a.overlayHwnd))
	}

	poe2Focused := isPoE2Window(fg)
	overlayWithPoE2 := a.overlayVis && foregroundBelongsTo(fg, a.overlayHwnd) && isWindowValid(a.lastPoE2Hwnd) && isPoE2Window(a.lastPoE2Hwnd)

	if poe2Focused {
		a.lastPoE2Hwnd = fg
	}
	if poe2Focused || overlayWithPoE2 {
		if !a.hotkeyActive {
			r, _, err := procRegisterHotKey.Call(a.overlayHwnd, hotkeyCtrlD, uintptr(a.hotkeyMods), uintptr(a.hotkeyVK))
			if r != 0 {
				a.hotkeyActive = true
				debugLog("RegisterHotKey price-check ok (poe2=%v overlay=%v)", poe2Focused, overlayWithPoE2)
			} else {
				debugLog("RegisterHotKey price-check failed: %v", err)
			}
		}
	} else if a.hotkeyActive {
		procUnregisterHotKey.Call(a.overlayHwnd, hotkeyCtrlD)
		a.hotkeyActive = false
		debugLog("UnregisterHotKey price-check")
	}

	// Esc is handled natively while the overlay (or its WebView2 child) is foreground,
	// so closing does not depend on the WebView2 postMessage bridge.
	overlayFocused := a.overlayVis && foregroundBelongsTo(fg, a.overlayHwnd)
	if overlayFocused && !a.escHotkeyActive {
		r, _, err := procRegisterHotKey.Call(a.overlayHwnd, hotkeyEsc, modNoRepeat, vkEscape)
		if r != 0 {
			a.escHotkeyActive = true
			debugLog("RegisterHotKey Esc ok")
		} else {
			debugLog("RegisterHotKey Esc failed: %v", err)
		}
	} else if !overlayFocused && a.escHotkeyActive {
		procUnregisterHotKey.Call(a.overlayHwnd, hotkeyEsc)
		a.escHotkeyActive = false
	}
}

func (a *desktopApp) handleCtrlDHotkey() {
	fg, _, _ := procGetForegroundWindow.Call()
	var targetPoE2 uintptr
	needRefocus := false

	if isPoE2Window(fg) {
		targetPoE2 = fg
		a.lastPoE2Hwnd = fg
	} else if foregroundBelongsTo(fg, a.overlayHwnd) && isWindowValid(a.lastPoE2Hwnd) && isPoE2Window(a.lastPoE2Hwnd) {
		// User pressed Ctrl+D on a 2nd item while the overlay from the 1st check still had focus!
		targetPoE2 = a.lastPoE2Hwnd
		needRefocus = true
	} else {
		debugLog("Ctrl+D ignored: fg=%#x is neither PoE2 nor overlay with valid lastPoE2=%#x", fg, a.lastPoE2Hwnd)
		return
	}

	if !a.ctrlDBusy.CompareAndSwap(false, true) {
		debugLog("Ctrl+D skipped: previous check still capturing clipboard")
		return
	}

	debugLog("Ctrl+D start fg=%#x targetPoE2=%#x needRefocus=%v", fg, targetPoE2, needRefocus)
	if a.overlayWV != nil {
		a.overlayWV.Eval("window.__poe2DesktopSwitchToAppraisal && window.__poe2DesktopSwitchToAppraisal();")
	}
	if needRefocus {
		procSetForegroundWindow.Call(targetPoE2)
	}

	// Run Ctrl+C + clipboard wait off the UI thread so Win32 message pump stays responsive
	go func() {
		defer a.ctrlDBusy.Store(false)

		if needRefocus {
			time.Sleep(60 * time.Millisecond)
		} else {
			time.Sleep(25 * time.Millisecond)
		}

		beforeSeq := getClipboardSeq()
		sentAlt, ctrlHeldAlt, dHeldAlt, errAlt := sendCtrlAltC(a.hotkeyVK, a.hotkeyScan)
		debugLog("Ctrl+D sendCtrlAltC sent=%d ctrlHeld=%v dHeld=%v err=%v", sentAlt, ctrlHeldAlt, dHeldAlt, errAlt)
		releaseLeftAltIfUp()
		waitClipboardAlt := func(maxWait time.Duration) uint32 {
			deadline := time.Now().Add(maxWait)
			for time.Now().Before(deadline) {
				time.Sleep(18 * time.Millisecond)
				if cur := getClipboardSeq(); cur != beforeSeq {
					return cur
				}
			}
			return getClipboardSeq()
		}
		altSeq := waitClipboardAlt(320 * time.Millisecond)
		altText := readClipboardText()
		if altSeq != beforeSeq && looksLikePoE2ItemGo(altText) {
			debugLog("capture=ctrl+alt+c clipboard seq %d->%d len=%d validItem=true", beforeSeq, altSeq, len(altText))
			a.dispatch(func() {
				a.loadItemInOverlay(altText, true)
			})
			return
		}
		debugLog("capture=ctrl+alt+c missed seq %d->%d validItem=%v, falling back to Ctrl+C", beforeSeq, altSeq, looksLikePoE2ItemGo(altText))
		beforeSeq = getClipboardSeq()

		sent1, ctrlHeld1, dHeld1, err1 := sendCtrlC(a.hotkeyVK, a.hotkeyScan)
		debugLog("Ctrl+D sendCtrlC attempt=%d sent=%d ctrlHeld=%v dHeld=%v err=%v", 1, sent1, ctrlHeld1, dHeld1, err1)

		waitClipboard := func(maxWait time.Duration) uint32 {
			deadline := time.Now().Add(maxWait)
			for time.Now().Before(deadline) {
				time.Sleep(18 * time.Millisecond)
				if cur := getClipboardSeq(); cur != beforeSeq {
					return cur
				}
			}
			return getClipboardSeq()
		}

		afterSeq := waitClipboard(320 * time.Millisecond)
		sent2 := sent1
		if afterSeq == beforeSeq {
			debugLog("Ctrl+D attempt 1 clipboard unchanged (seq=%d), retrying Ctrl+C", beforeSeq)
			if needRefocus || targetPoE2 != 0 {
				procSetForegroundWindow.Call(targetPoE2)
			}
			time.Sleep(60 * time.Millisecond)
			var ctrlHeld2, dHeld2 bool
			var err2 error
			sent2, ctrlHeld2, dHeld2, err2 = sendCtrlC(a.hotkeyVK, a.hotkeyScan)
			debugLog("Ctrl+D sendCtrlC attempt=%d sent=%d ctrlHeld=%v dHeld=%v err=%v", 2, sent2, ctrlHeld2, dHeld2, err2)
			releaseLeftCtrlIfUp()
			afterSeq = waitClipboard(320 * time.Millisecond)
		}

		if sent1 == 0 && sent2 == 0 {
			debugLog("Ctrl+D SendInput blocked on both attempts (possible UIPI/admin mismatch)")
			a.dispatch(func() {
				a.showSendInputBlockedNotice()
			})
			return
		}

		text := readClipboardText()
		valid := looksLikePoE2ItemGo(text)
		debugLog("capture=ctrl+c clipboard seq %d->%d len=%d validItem=%v", beforeSeq, afterSeq, len(text), valid)
		if !valid {
			return
		}
		a.dispatch(func() {
			a.loadItemInOverlay(text, true)
		})
	}()
}

func (a *desktopApp) showSendInputBlockedNotice() {
	if a.sendInputBlockedNotified {
		return
	}
	a.sendInputBlockedNotified = true
	msg := "無法從遊戲複製裝備。若《流亡黯道 2》是以系統管理員身分執行，請對 PoE2PriceChecker.exe 按右鍵，選擇「以系統管理員身分執行」後再試。也可以先在遊戲中對裝備按 Ctrl+C，再從系統托盤選擇「立即用剪貼簿查價」。"
	cx, cy := centerWindowCoords(fitOverlaySizeDPI(overlayWidth, overlayHeight, overlayDPIForWindow(a.overlayHwnd)))
	a.showOverlayAt(cx, cy, true)
	if a.overlayWV != nil {
		encoded, _ := json.Marshal(msg)
		a.overlayWV.Eval("window.__poe2DesktopShowWelcome && window.__poe2DesktopShowWelcome(" + string(encoded) + ");")
	}
}

func (a *desktopApp) checkCurrentClipboard(nearCursor bool) {
	text := readClipboardText()
	a.loadItemInOverlay(text, nearCursor)
}

func looksLikePoE2ItemGo(text string) bool {
	if len(text) < 20 || !strings.Contains(text, "--------") {
		return false
	}
	return strings.Contains(text, "稀有度:") ||
		strings.Contains(text, "稀有度：") ||
		strings.Contains(text, "Rarity:") ||
		strings.Contains(text, "物品種類:") ||
		strings.Contains(text, "物品種類：") ||
		strings.Contains(text, "Item Class:")
}

// ================================================================ Cloudflare / Login Verify Window

const verifyBridgeInitScript = `
(() => {
  if (window.__poe2pcVerifyBridge) return;
  window.__poe2pcVerifyBridge = true;

  function tradeFetchInit(method, bodyStr) {
    const verb = String(method || 'GET').toUpperCase();
    const init = {
      method: verb,
      credentials: 'include',
      headers: {
        'Accept': 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
      },
    };
    if (verb === 'POST') {
      init.headers['Content-Type'] = 'application/json';
      if (bodyStr) init.body = bodyStr;
    }
    return init;
  }

  function tradeFetchURL(path) {
    try {
      if (location.protocol === 'https:' && String(location.hostname || '').indexOf('pathofexile.com') !== -1) {
        return path;
      }
    } catch (e) { /* fall through */ }
    return 'https://www.pathofexile.com' + path;
  }

  window.__poe2pcFetch = async function(id, method, path, bodyStr) {
    try {
      const resp = await fetch(tradeFetchURL(path), tradeFetchInit(method, bodyStr));
      const text = await resp.text();
      window.chrome.webview.postMessage(JSON.stringify({
        type: 'fetchResult',
        id,
        status: resp.status,
        contentType: resp.headers.get('content-type') || 'application/json',
        body: text,
        retryAfter: resp.headers.get('retry-after') || '',
        rateLimit: resp.headers.get('x-rate-limit-ip') || '',
        rateLimitState: resp.headers.get('x-rate-limit-ip-state') || '',
        cfMitigated: resp.headers.get('cf-mitigated') || '',
        page: String(location.href || ''),
        pageChallenged: pageLooksChallenged(),
        title: String(document.title || ''),
      }));
    } catch (e) {
      window.chrome.webview.postMessage(JSON.stringify({
        type: 'fetchResult',
        id,
        status: 0,
        err: String(e && e.message || e),
      }));
    }
  };

  const BANNER_ID = 'poe2pc-verify-banner';
  const DEFAULT_PROBE_LEAGUE = 'Conquerors of Wraeclast';
  const SEARCH_PROBE_BODY = '{"query":{"status":{"option":"any"},"stats":[{"type":"and","filters":[]}]},"sort":{"price":"asc"}}';
  const PAGE_CHALLENGE_RE = /just a moment|attention required|cf-browser-verification|checking your browser|请稍候|請稍候/i;
  const RESPONSE_CHALLENGE_RE = /just a moment|attention required|cf-browser-verification|checking your browser|请稍候|請稍候/i;

  function pageLooksChallenged() {
    const html = String(document.title || '') + ' ' + String((document.body && (document.body.innerText || document.body.textContent)) || '').slice(0, 2500);
    return PAGE_CHALLENGE_RE.test(html);
  }

  function responseLooksChallenged(status, text, contentType, cfMitigated) {
    if (String(cfMitigated || '').toLowerCase() === 'challenge') return true;
    const body = String(text || '');
    const ct = String(contentType || '').toLowerCase();
    const json = ct.indexOf('json') !== -1 || (body.charAt(0) === '{' || body.charAt(0) === '[');
    if (!json && RESPONSE_CHALLENGE_RE.test(body)) return true;
    if (status === 403 || status === 503) {
      if (ct.indexOf('text/html') !== -1) return true;
      if (json) return false;
      return true;
    }
    return false;
  }

  function probeLeague() {
    const path = String(location.pathname || '');
    const m = path.match(/\/trade2\/search\/poe2\/([^/]+)/);
    if (m && m[1]) {
      try { return decodeURIComponent(m[1]); } catch (e) { return m[1]; }
    }
    return DEFAULT_PROBE_LEAGUE;
  }

  function onLeagueSearchPage(league) {
    const path = String(location.pathname || '');
    const enc = encodeURIComponent(league);
    return path.indexOf('/trade2/search/poe2/' + enc) !== -1 || path.indexOf('/trade2/search/poe2/' + league) !== -1;
  }

  async function postTradeSearch(league) {
    const path = '/api/trade2/search/poe2/' + encodeURIComponent(league);
    const resp = await fetch(tradeFetchURL(path), tradeFetchInit('POST', SEARCH_PROBE_BODY));
    const text = await resp.text();
    const ct = resp.headers.get('content-type') || '';
    return { status: resp.status, ok: !!resp.ok, text: text, contentType: ct, cfMitigated: resp.headers.get('cf-mitigated') || '' };
  }

  function bannerStyle(state) {
    const pos = 'position:fixed;top:0;left:0;right:0;z-index:2147483647;text-align:center;padding:12px 18px;font:15px/1.55 "Microsoft JhengHei",sans-serif;';
    if (state === 'success') {
      return pos + 'background:#16351f;color:#d8f5de;border-bottom:2px solid #5cb85c;';
    }
    return pos + 'background:#2a1f0d;color:#ffe6a3;border-bottom:1px solid #c79a44;';
  }

  function setVerifyBanner(state) {
    if (!location.hostname.includes('pathofexile.com')) return;
    let bar = document.getElementById(BANNER_ID);
    if (!bar) {
      bar = document.createElement('div');
      bar.id = BANNER_ID;
      document.documentElement.appendChild(bar);
    }
    bar.setAttribute('data-state', state);
    bar.style.cssText = bannerStyle(state);
    while (bar.firstChild) bar.removeChild(bar.firstChild);
    if (state === 'success') {
      const title = document.createElement('div');
      title.style.fontWeight = '700';
      title.style.fontSize = '17px';
      title.textContent = '✅ 驗證成功';
      const hint = document.createElement('div');
      hint.style.marginTop = '4px';
      hint.textContent = '國際服市集連線已可用。請關閉此視窗，返回查價浮窗繼續查價。';
      bar.appendChild(title);
      bar.appendChild(hint);
    } else if (state === 'challenged') {
      bar.textContent = '尚未通過驗證：請在此視窗完成 Cloudflare 檢查或登入國際服帳號。通過後會顯示成功提示。';
    } else if (state === 'search-blocked') {
      bar.textContent = '列表可讀取，但查價仍被攔截。請在此視窗完成檢查。不要關閉。';
    } else {
      bar.textContent = '正在以查價搜尋確認國際服市集連線…完成 Cloudflare 驗證或登入後會顯示成功提示。';
    }
    window.__poe2pcBannerState = state;
  }

  function postProbe(payload) {
    if (window.chrome && window.chrome.webview && window.chrome.webview.postMessage) {
      window.chrome.webview.postMessage(JSON.stringify(payload));
    }
  }

  function watchChallengeClear() {
    if (window.__poe2pcChallengeObs || typeof MutationObserver === 'undefined') return;
    const obs = new MutationObserver(function() {
      if (window.__poe2pcBannerState === 'success') {
        obs.disconnect();
        window.__poe2pcChallengeObs = null;
        return;
      }
      if (!pageLooksChallenged()) {
        obs.disconnect();
        window.__poe2pcChallengeObs = null;
        if (window.__poe2pcProbe) window.__poe2pcProbe();
      }
    });
    obs.observe(document.documentElement, { subtree: true, childList: true, characterData: true });
    window.__poe2pcChallengeObs = obs;
  }

  window.__poe2pcPageLooksChallenged = pageLooksChallenged;
  window.__poe2pcResponseLooksChallenged = responseLooksChallenged;
  window.__poe2pcSetVerifyBanner = setVerifyBanner;

  window.__poe2pcProbe = async function() {
    if (window.__poe2pcProbeBusy) return;
    window.__poe2pcProbeBusy = true;
    try {
      if (pageLooksChallenged()) {
        setVerifyBanner('challenged');
        postProbe({ type: 'sessionProbe', ok: false, challenged: true, status: 403, page: String(location.href || ''), title: String(document.title || '') });
        watchChallengeClear();
        return;
      }
      const league = probeLeague();
      if (!onLeagueSearchPage(league) && !window.__poe2pcLeagueNav) {
        window.__poe2pcLeagueNav = true;
        setVerifyBanner('pending');
        location.href = 'https://www.pathofexile.com/trade2/search/poe2/' + encodeURIComponent(league);
        return;
      }
      let search = await postTradeSearch(league);
      if (responseLooksChallenged(search.status, search.text, search.contentType, search.cfMitigated) || !search.ok) {
        await new Promise(function(resolve) { setTimeout(resolve, 400); });
        search = await postTradeSearch(league);
      }
      const challenged = responseLooksChallenged(search.status, search.text, search.contentType, search.cfMitigated);
      const ok = !!(search.ok && !challenged);
      if (ok) setVerifyBanner('success');
      else if (challenged) setVerifyBanner('search-blocked');
      else setVerifyBanner('pending');
      postProbe({
        type: 'sessionProbe',
        ok: ok,
        challenged: challenged,
        status: search.status,
        path: '/api/trade2/search/poe2/' + encodeURIComponent(league),
        contentType: search.contentType,
        cfMitigated: search.cfMitigated,
        page: String(location.href || ''),
        pageChallenged: pageLooksChallenged(),
        title: String(document.title || ''),
        body: String(search.text || '').slice(0, 240),
      });
      if (challenged && pageLooksChallenged()) {
        watchChallengeClear();
      }
    } catch (e) {
      setVerifyBanner('pending');
      postProbe({ type: 'sessionProbe', ok: false, err: String(e && e.message || e) });
    } finally {
      window.__poe2pcProbeBusy = false;
    }
  };

  function injectBanner() {
    if (!location.hostname.includes('pathofexile.com')) return;
    if (window.__poe2pcBannerState === 'success') return;
    if (pageLooksChallenged()) {
      setVerifyBanner('challenged');
      watchChallengeClear();
      return;
    }
    setVerifyBanner('pending');
  }
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', injectBanner);
  } else {
    injectBanner();
  }
})();
`

func (a *desktopApp) restoreVerifySession() {
	debugLog("restoreVerifySession begin dataPath=%s", a.dataPath)
	if !a.ensureVerifyWebView() {
		debugLog("restoreVerifySession aborted: verify WebView2 unavailable")
		return
	}
	if a.verifyHwnd != 0 {
		procShowWindow.Call(a.verifyHwnd, swHide)
	}
	if a.verifyWV != nil {
		_ = a.verifyWV.Hide()
	}
	debugLog("restoreVerifySession host ready (hidden); waiting for navigation/probe")
}

func (a *desktopApp) openVerifyWindow() {
	debugLog("openVerifyWindow begin verifyHwnd=%#x verifyWV=%v", a.verifyHwnd, a.verifyWV != nil)
	if !a.ensureVerifyWebView() {
		return
	}
	a.presentVerifyWindow()
	a.notifyVerifyResult(true, "")
	debugLog("openVerifyWindow done")
}

func (a *desktopApp) ensureVerifyWebView() bool {
	if a.verifyHwnd == 0 {
		className := utf16Ptr("PoE2PriceCheckerVerifyClass")
		hCursor, _, _ := procLoadCursorW.Call(0, 32512)
		wc := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   syscall.NewCallback(verifyWndProc),
			HInstance:     a.hInst,
			HIcon:         a.hIcon,
			HIconSm:       a.hIcon,
			HCursor:       hCursor,
			LpszClassName: className,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

		// WS_VISIBLE is required for WebView2 Embed(); place the host off-screen
		// so restoring a saved session does not flash the verify window at startup.
		offX, offY := int32(-32000), int32(-32000)
		hwnd, _, err := procCreateWindowExW.Call(
			wsExTopmost,
			uintptr(unsafe.Pointer(className)),
			uintptr(unsafe.Pointer(utf16Ptr("驗證／登入 PoE2 國際服市集（完成後關閉即可）"))),
			wsOverlappedWindow|wsClipChildren|wsVisible,
			uintptr(offX), uintptr(offY),
			verifyWidth, verifyHeight,
			0, 0, a.hInst, 0,
		)
		if hwnd == 0 {
			debugLog("CreateWindowExW verify failed: %v", err)
			a.notifyVerifyResult(false, "無法建立驗證視窗")
			return false
		}
		a.verifyHwnd = hwnd
		debugLog("verify hwnd created %#x off-screen", hwnd)
	}

	if a.verifyWV == nil {
		wv := edge.NewChromium()
		wv.DataPath = a.dataPath
		wv.MessageCallback = a.handleVerifyMessage
		wv.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
			debugLog("verify navigation completed")
			a.verifyNavMu.Lock()
			a.lastVerifyNav = time.Now()
			a.verifyNavMu.Unlock()
			// Register the fetch bridge so Trade2 calls use this profile instead of
			// via=direct. Do NOT tell the overlay the session is verified yet: a
			// Cloudflare interstitial also fires NavigationCompleted (see 10:29:36).
			a.activateVerifyBridge()
			a.probeVerifySession()
		}
		debugLog("embedding verify WebView2 dataPath=%s", a.dataPath)
		if !wv.Embed(a.verifyHwnd) {
			debugLog("verify WebView2 Embed failed")
			a.notifyVerifyResult(false, "驗證視窗的 WebView2 初始化失敗，詳見 debug.log")
			showInfoBox("流亡估價師", "無法初始化驗證視窗的 WebView2。\n請確認已安裝 Microsoft Edge WebView2 Runtime。\n日誌：%LOCALAPPDATA%\\PoE2PriceChecker\\debug.log")
			return false
		}
		wv.Init(verifyBridgeInitScript)
		wv.Resize()
		wv.Navigate("https://www.pathofexile.com/trade2/search/poe2/Conquerors%20of%20Wraeclast")
		a.verifyWV = wv
		debugLog("verify WebView2 embedded and navigated")
	}
	return true
}

func (a *desktopApp) presentVerifyWindow() {
	if a.verifyHwnd == 0 {
		return
	}
	cx, cy := centerWindowCoords(verifyWidth, verifyHeight)
	procShowWindow.Call(a.verifyHwnd, swRestore)
	procShowWindow.Call(a.verifyHwnd, swShow)
	procSetWindowPos.Call(
		a.verifyHwnd,
		hwndTopmost,
		uintptr(cx), uintptr(cy),
		verifyWidth, verifyHeight,
		swpShowWind,
	)
	procBringWindowToTop.Call(a.verifyHwnd)
	procSetForegroundWindow.Call(a.verifyHwnd)
	if a.verifyWV != nil {
		_ = a.verifyWV.Show()
		a.verifyWV.Resize()
	}
}

func (a *desktopApp) probeVerifySession() {
	if a.verifyWV == nil {
		return
	}
	a.dispatch(func() {
		if a.verifyWV == nil {
			return
		}
		debugLog("verify session probe start")
		a.verifyWV.Eval("window.__poe2pcProbe && window.__poe2pcProbe();")
	})
}

func (a *desktopApp) notifyVerifyResult(ok bool, msg string) {
	if a.overlayWV == nil {
		return
	}
	payload, _ := json.Marshal(map[string]any{"ok": ok, "message": msg})
	a.overlayWV.Eval("window.__poe2DesktopVerifyOpened && window.__poe2DesktopVerifyOpened(" + string(payload) + ");")
}

func (a *desktopApp) activateVerifyBridge() {
	if a.verifyWV == nil {
		return
	}
	if !a.verifyReady {
		a.verifyReady = true
		a.client.SetBridgeWithHeaders(a.executeViaVerifyWebViewWithHeaders)
		debugLog("verify fetch bridge registered (session not proven yet)")
	}
}

func (a *desktopApp) recoverBlockedSearch(kind string) {
	if kind != trade.KindCloudflare && kind != trade.KindLogin {
		return
	}
	a.searchBlockedMu.Lock()
	if !a.lastSearchBlockedAt.IsZero() && time.Since(a.lastSearchBlockedAt) < 12*time.Second {
		a.searchBlockedMu.Unlock()
		return
	}
	a.lastSearchBlockedAt = time.Now()
	pageChallenged := a.lastPageChallenged
	dropOK := a.lastClearanceDropAt.IsZero() || time.Since(a.lastClearanceDropAt) >= 45*time.Second
	if dropOK && !pageChallenged {
		a.lastClearanceDropAt = time.Now()
	}
	a.searchBlockedMu.Unlock()
	if !a.ensureVerifyWebView() {
		return
	}
	// History: 10:51:12 title 「请稍候…」 on the challenge URL, search 10:51:22
	// succeeded. 11:18:03 loaded the normal trade page (no challenge, no login);
	// later searches stayed 403. Opening that trade page does not restore
	// search. Drop cf_clearance so the next trade Navigate can be the 10:51
	// challenge document. Do not do this if the page is already 请稍候.
	if pageChallenged {
		debugLog("blocked-search kind=%s: page already challenged, showing verify window", kind)
		a.dispatch(a.presentVerifyWindow)
		a.probeVerifySession()
		return
	}
	if !dropOK {
		debugLog("blocked-search kind=%s: skip clearance drop (recent)", kind)
		a.dispatch(a.presentVerifyWindow)
		a.probeVerifySession()
		return
	}
	debugLog("blocked-search kind=%s: drop cf_clearance and open trade page as challenge document", kind)
	a.dispatch(func() {
		a.dropClearanceAndShowChallenge()
	})
}

func (a *desktopApp) dropClearanceAndShowChallenge() {
	if a.verifyWV == nil {
		return
	}
	for _, name := range []string{"cf_clearance", "__cf_bm"} {
		if err := deleteWebViewCookie(a.verifyWV, name, "https://www.pathofexile.com/"); err != nil {
			debugLog("delete cookie %s: %v", name, err)
		} else {
			debugLog("deleted cookie %s on pathofexile.com", name)
		}
	}
	a.presentVerifyWindow()
	a.verifyWV.Navigate("https://www.pathofexile.com/trade2/search/poe2")
}

func (a *desktopApp) applySessionProbe(ok bool, challenged bool, status int, errMsg string) {
	a.client.MarkSessionOK(ok)
	debugLog("verify session probe ok=%v challenged=%v status=%d err=%s sessionOK=%v", ok, challenged, status, errMsg, a.client.SessionOK())
	if ok {
		if a.overlayWV != nil {
			a.overlayWV.Eval("window.__poe2DesktopVerifyReady && window.__poe2DesktopVerifyReady(true);")
		}
		return
	}
	if a.overlayWV != nil {
		a.overlayWV.Eval("window.__poe2DesktopVerifyReady && window.__poe2DesktopVerifyReady(false);")
	}
	if challenged {
		a.dispatch(a.presentVerifyWindow)
	}
}

func (a *desktopApp) handleVerifyMessage(raw string) {
	var payload struct {
		Type           string `json:"type"`
		ID             string `json:"id"`
		Status         int    `json:"status"`
		ContentType    string `json:"contentType"`
		Body           string `json:"body"`
		Err            string `json:"err"`
		RetryAfter     string `json:"retryAfter"`
		RateLimit      string `json:"rateLimit"`
		RateLimitState string `json:"rateLimitState"`
		OK             bool   `json:"ok"`
		Challenged     bool   `json:"challenged"`
		CfMitigated    string `json:"cfMitigated"`
		Path           string `json:"path"`
		Page           string `json:"page"`
		PageChallenged bool   `json:"pageChallenged"`
		Title          string `json:"title"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return
	}
	if payload.Type == "sessionProbe" {
		debugLog("verify sessionProbe search path=%s status=%d ok=%v challenged=%v ct=%s cf-mitigated=%s page=%s title=%s body=%s err=%s",
			payload.Path, payload.Status, payload.OK, payload.Challenged, payload.ContentType, payload.CfMitigated, payload.Page, payload.Title, clipDebug(payload.Body, 240), payload.Err)
		a.applySessionProbe(payload.OK, payload.Challenged, payload.Status, payload.Err)
		return
	}
	if payload.Type != "fetchResult" || payload.ID == "" {
		return
	}
	a.bridgeMu.Lock()
	ch, ok := a.bridgePending[payload.ID]
	if ok {
		delete(a.bridgePending, payload.ID)
	}
	a.bridgeMu.Unlock()
	if ok {
		if payload.Status >= 400 {
			navAge := "unknown"
			a.verifyNavMu.Lock()
			if !a.lastVerifyNav.IsZero() {
				navAge = time.Since(a.lastVerifyNav).String()
			}
			a.verifyNavMu.Unlock()
			debugLog("verify fetch %s status=%d ct=%s cf-mitigated=%s page=%s title=%s pageChallenged=%v navAge=%s body=%s", payload.ID, payload.Status, payload.ContentType, payload.CfMitigated, payload.Page, payload.Title, payload.PageChallenged, navAge, clipDebug(payload.Body, 240))
		}
		ch <- bridgeResult{
			ID:             payload.ID,
			Status:         payload.Status,
			ContentType:    payload.ContentType,
			Body:           payload.Body,
			Err:            payload.Err,
			RetryAfter:     payload.RetryAfter,
			RateLimit:      payload.RateLimit,
			RateLimitState: payload.RateLimitState,
			CfMitigated:    payload.CfMitigated,
			Page:           payload.Page,
			PageChallenged: payload.PageChallenged,
			Title:          payload.Title,
		}
	}
}

func (a *desktopApp) executeViaVerifyWebViewWithHeaders(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, http.Header, error) {
	return a.evalVerifyFetch(ctx, method, pathWithQuery, body)
}

func (a *desktopApp) evalVerifyFetch(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, http.Header, error) {
	if a.verifyWV == nil {
		return 0, "", nil, nil, errors.New("verify webview unavailable")
	}
	reqID := fmt.Sprintf("r%d", a.bridgeSeq.Add(1))
	ch := make(chan bridgeResult, 1)

	a.bridgeMu.Lock()
	a.bridgePending[reqID] = ch
	a.bridgeMu.Unlock()

	defer func() {
		a.bridgeMu.Lock()
		delete(a.bridgePending, reqID)
		a.bridgeMu.Unlock()
	}()

	jID, _ := json.Marshal(reqID)
	jMethod, _ := json.Marshal(method)
	jPath, _ := json.Marshal(pathWithQuery)
	jBody, _ := json.Marshal(string(body))
	script := fmt.Sprintf("window.__poe2pcFetch && window.__poe2pcFetch(%s,%s,%s,%s);", jID, jMethod, jPath, jBody)

	a.dispatch(func() {
		if a.verifyWV != nil {
			a.verifyWV.Eval(script)
		}
	})

	select {
	case res := <-ch:
		if res.Err != "" {
			return 0, "", nil, nil, errors.New(res.Err)
		}
		hdr := http.Header{}
		if res.RetryAfter != "" {
			hdr.Set("Retry-After", res.RetryAfter)
		}
		if res.RateLimit != "" {
			hdr.Set("X-Rate-Limit-Ip", res.RateLimit)
		}
		if res.RateLimitState != "" {
			hdr.Set("X-Rate-Limit-Ip-State", res.RateLimitState)
		}
		if res.CfMitigated != "" {
			hdr.Set("cf-mitigated", res.CfMitigated)
		}
		if res.Page != "" {
			hdr.Set("X-Poe2-Page", res.Page)
		}
		if res.PageChallenged {
			hdr.Set("X-Poe2-Page-Challenged", "1")
		}
		if res.Title != "" {
			hdr.Set("X-Poe2-Title", res.Title)
		}
		a.searchBlockedMu.Lock()
		a.lastPageChallenged = res.PageChallenged
		a.searchBlockedMu.Unlock()
		return res.Status, res.ContentType, []byte(res.Body), hdr, nil
	case <-time.After(14 * time.Second):
		return 0, "", nil, nil, errors.New("verify webview fetch timeout")
	case <-ctx.Done():
		return 0, "", nil, nil, ctx.Err()
	}
}

// ================================================================ System Tray

func (a *desktopApp) addTrayIcon() {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = a.overlayHwnd
	nid.UID = trayIconID
	nid.UFlags = nifMessage | nifIcon | nifTip | nifInfo
	nid.UCallbackMessage = wmAppTray
	nid.HIcon = a.hIcon
	nid.DwInfoFlags = niifInfo
	hk := a.hotkeyName
	if hk == "" {
		hk = config.DefaultHotkey
	}
	copyUTF16(nid.SzTip[:], "流亡估價師（遊戲內按 "+hk+"）")
	copyUTF16(nid.SzInfoTitle[:], "流亡估價師已啟動")
	copyUTF16(nid.SzInfo[:], "已駐留系統托盤。請於《流亡黯道 2》無邊框視窗模式中按 "+hk+" 查價。")
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func (a *desktopApp) removeTrayIcon() {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = a.overlayHwnd
	nid.UID = trayIconID
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func (a *desktopApp) showTrayMenu() {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	procAppendMenuW.Call(hMenu, mfString, 0, uintptr(unsafe.Pointer(utf16Ptr("流亡估價師 — PoE2 智能查價"))))
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	procAppendMenuW.Call(hMenu, mfString, menuCheckClipboard, uintptr(unsafe.Pointer(utf16Ptr("立即用剪貼簿查價"))))
	procAppendMenuW.Call(hMenu, mfString, menuOpenVerify, uintptr(unsafe.Pointer(utf16Ptr("驗證／登入國際服市集（解決 Cloudflare）"))))
	procAppendMenuW.Call(hMenu, mfString, menuOpenTradeWeb, uintptr(unsafe.Pointer(utf16Ptr("打開國際服市集"))))
	procAppendMenuW.Call(hMenu, mfString, menuToggleOverlay, uintptr(unsafe.Pointer(utf16Ptr("顯示／隱藏查價浮窗"))))
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	procAppendMenuW.Call(hMenu, mfString, menuExit, uintptr(unsafe.Pointer(utf16Ptr("結束程式"))))

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(a.overlayHwnd)
	procTrackPopupMenu.Call(hMenu, tpmBottomAlign|tpmRightButton, uintptr(pt.X), uintptr(pt.Y), 0, a.overlayHwnd, 0)
}

// ================================================================ Win32 WndProcs

func overlayWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	a := globalApp
	if a == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
		return r
	}

	switch uMsg {
	case wmSize:
		if a.overlayWV != nil {
			a.overlayWV.Resize()
		}
		return 0
	case wmMove:
		if a.overlayWV != nil {
			_ = a.overlayWV.NotifyParentWindowPositionChanged()
		}
		return 0
	case wmTimer:
		if wParam == timerPollPoE2 {
			a.pollPoE2Foreground()
		} else if wParam == timerDrag {
			a.tickDrag()
		}
		return 0
	case wmHotKey:
		if wParam == hotkeyCtrlD {
			debugLog("WM_HOTKEY %s", a.hotkeyName)
			a.handleCtrlDHotkey()
		} else if wParam == hotkeyEsc {
			debugLog("WM_HOTKEY Esc")
			a.hideOverlay(true)
		}
		return 0
	case wmAppDispatch:
		a.drainDispatch()
		return 0
	case wmAppHide:
		debugLog("ui hide overlay")
		a.hideOverlay(true)
		return 0
	case wmAppDragStart:
		debugLog("ui drag start")
		a.beginDrag()
		return 0
	case wmAppOpenAuth:
		debugLog("ui open auth")
		a.openVerifyWindow()
		return 0
	case wmAppSetHotkey:
		a.hotkeyMu.Lock()
		name := a.pendingHotkey
		a.hotkeyMu.Unlock()
		a.applyHotkey(name)
	case wmAppSetOpacity:
		a.opacityMu.Lock()
		op := a.pendingOpacity
		a.opacityMu.Unlock()
		a.applyOpacity(op)
	case wmAppClipboard:
		a.checkCurrentClipboard(false)
		return 0
	case wmAppOpenURL:
		a.urlMu.Lock()
		u := a.pendingURL
		a.pendingURL = ""
		a.urlMu.Unlock()
		if parsed, err := url.Parse(strings.TrimSpace(u)); err == nil && (strings.EqualFold(parsed.Scheme, "https") || strings.EqualFold(parsed.Scheme, "http")) && parsed.Host != "" {
			openURLInBrowser(parsed.String())
		}
		return 0
	case wmAppTray:
		switch uint32(lParam) {
		case wmRButtonUp:
			a.showTrayMenu()
		case wmLButtonUp, wmLButtonDblClk:
			a.toggleOverlay()
		}
		return 0
	case wmCommand:
		switch uint32(wParam & 0xFFFF) {
		case menuCheckClipboard:
			a.checkCurrentClipboard(false)
		case menuOpenVerify:
			a.openVerifyWindow()
		case menuOpenTradeWeb:
			openURLInBrowser("https://www.pathofexile.com/trade2/search/poe2")
		case menuToggleOverlay:
			a.toggleOverlay()
		case menuExit:
			if a.hotkeyActive {
				procUnregisterHotKey.Call(a.overlayHwnd, hotkeyCtrlD)
				a.hotkeyActive = false
			}
			if a.escHotkeyActive {
				procUnregisterHotKey.Call(a.overlayHwnd, hotkeyEsc)
				a.escHotkeyActive = false
			}
			a.removeTrayIcon()
			if a.verifyHwnd != 0 {
				procDestroyWindow.Call(a.verifyHwnd)
			}
			procDestroyWindow.Call(a.overlayHwnd)
			procPostQuitMessage.Call(0)
		}
		return 0
	case wmClose:
		a.hideOverlay(true)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return r
}

func verifyWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	a := globalApp
	if a == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
		return r
	}
	switch uMsg {
	case wmSize:
		if a.verifyWV != nil {
			a.verifyWV.Resize()
		}
		return 0
	case wmMove:
		if a.verifyWV != nil {
			_ = a.verifyWV.NotifyParentWindowPositionChanged()
		}
		return 0
	case wmClose:
		// Keep verify WebView2 alive in background so cf_clearance / POESESSID session persists!
		if a.verifyWV != nil {
			_ = a.verifyWV.Hide()
		}
		procShowWindow.Call(hwnd, swHide)
		if a.verifyWV != nil {
			a.activateVerifyBridge()
			a.probeVerifySession()
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return r
}

func (a *desktopApp) applyOpacity(pct int) {
	if a.overlayHwnd == 0 {
		return
	}
	pct = config.ClampOpacity(pct)
	a.opacity = pct
	alpha := uintptr(pct * 255 / 100)
	if alpha < 180 {
		alpha = 180
	}
	if alpha > 255 {
		alpha = 255
	}
	procSetLayeredWindowAttributes.Call(a.overlayHwnd, 0, alpha, lwaAlpha)
}
