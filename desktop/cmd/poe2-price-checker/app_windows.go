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
	overlayWidth         = 640 // logical DIPs
	overlayHeight        = 860 // logical DIPs
	verifyWidth          = 1120
	verifyHeight         = 828
	webpobWidth          = 1280
	webpobHeight         = 860
	verifyToolbarDIP     = 48
	verifyRefreshBtnWDIP = 132
	verifyRefreshBtnHDIP = 30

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
	menuOpenWebPoB     = 1006
	idVerifyRefresh    = 1101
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

	verifyHwnd       uintptr
	verifyWV         *edge.Chromium
	verifyWebHost    uintptr
	verifyRefreshBtn uintptr
	verifyHintFont   uintptr
	verifyReady      bool
	// verifyEmbedBusy is set around wv.Embed(verifyWebHost). Embed() pumps a
	// nested GetMessage loop; WM_SIZE must not SetWindowPos the host HWND
	// WebView2 is attaching to, or CreateCoreWebView2Controller never completes.
	verifyEmbedBusy bool
	// verifyLayoutPosted / verifyPosPosted coalesce WM_SIZE / WM_MOVE so
	// PutBounds / NotifyParent run after the nested SetWindowPos wndproc
	// returns. v3.1.16's hang is AFTER openVerifyWindow done (Quinn: begin
	// and done 22ms apart; Event 1002 ~26s later), so the deadlock is a
	// later UI-thread call — typically PutBounds on an already-visible
	// controller, or executeViaVerify waiting on the UI thread.
	verifyLayoutPosted bool
	verifyPosPosted    bool
	verifyShowPosted   bool
	// verifyShowPending: wmAppVerifyShown arrived while Embed() was still in
	// its nested GetMessage loop. Finish presenting once verifyEmbedBusy clears.
	verifyShowPending bool
	// verifyComBusy is set around controller PutBounds / PutIsVisible /
	// NotifyParentWindowPositionChanged. After Show(), a nested WM_SIZE that
	// calls PutBounds again deadlocks the UI thread (v3.1.16 hang is AFTER
	// openVerifyWindow done, ~26s later — not inside presentVerifyWindow).
	verifyComBusy     bool
	verifyLastHostW   int32
	verifyLastHostH   int32
	verifyPaintLogged bool

	webpobHwnd      uintptr
	webpobWV        *edge.Chromium
	webpobEmbedBusy bool
	webpobLastW     int32
	webpobLastH     int32
	// uiThreadID is the Win32 thread that owns the message loop (saved after
	// LockOSThread). Used to refuse verifyFetch waits on that thread only —
	// not a global flag that trips HTTP/learn goroutines during drainDispatch.
	uiThreadID uint32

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

	notifyMu       sync.Mutex
	pendingTitle   string
	pendingBody    string
	pendingEval    string
	pendingWarning bool

	bubbleHwnd    uintptr
	bubbleVis     bool
	bubbleMu      sync.Mutex
	bubbleTitle   string
	bubbleChanged string
	bubbleNext    string
	bubbleHint    string
	bubbleUrgent  bool
	bubbleEval    string
	bubbleClose   rect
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
		if srv.Client != nil {
			srv.Client.SetLogger(debugLog)
		}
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
	if srv.WebPoB != nil {
		srv.WebPoB.SetPushHandler(func() {
			if app.overlayHwnd != 0 {
				procPostMessageW.Call(app.overlayHwnd, wmAppWebPoBPush, 0, 0)
			}
		})
	}
	if tid, _, _ := procGetCurrentThreadId.Call(); tid != 0 {
		app.uiThreadID = uint32(tid)
	}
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
		case "open-webpob":
			procPostMessageW.Call(app.overlayHwnd, wmAppOpenWebPoB, 0, 0)
		case "check-clipboard":
			procPostMessageW.Call(app.overlayHwnd, wmAppClipboard, 0, 0)
		case "open-url":
			app.urlMu.Lock()
			app.pendingURL = rawURL
			app.urlMu.Unlock()
			procPostMessageW.Call(app.overlayHwnd, wmAppOpenURL, 0, 0)
		}
	})

	srv.SetNotifyHandler(func(title, body string, extra json.RawMessage) {
		app.notifyMu.Lock()
		app.pendingTitle = title
		app.pendingBody = body
		app.pendingEval = string(extra)
		low := title + body
		app.pendingWarning = strings.Contains(low, "停止") || strings.Contains(low, "賣出")
		app.notifyMu.Unlock()
		if app.overlayHwnd != 0 {
			procPostMessageW.Call(app.overlayHwnd, wmAppNotify, 0, 0)
		}
	})

	if err := app.initOverlayWindow(); err != nil {
		showInfoBox("流亡估價師 - 啟動失敗", err.Error())
		return
	}

	app.addTrayIcon()
	app.updateTrayTip()
	defer app.removeTrayIcon()

	// Start 200ms foreground-window poller on the UI thread for dynamic Ctrl+D registration
	procSetTimer.Call(app.overlayHwnd, timerPollPoE2, 200, 0)
	defer procKillTimer.Call(app.overlayHwnd, timerPollPoE2)

	// Show welcome overlay centered on first launch so user sees it is running.
	// Do this before restoreVerifySession(): ensureVerifyWebView -> Embed() runs a
	// nested GetMessage loop. In v3.1.14 that loop never returned, so tray/overlay
	// never appeared and the app looked stuck on the off-screen verify window.
	cx, cy := centerWindowCoords(fitOverlaySizeDPI(overlayWidth, overlayHeight, overlayDPIForWindow(app.overlayHwnd)))
	app.showOverlayAt(cx, cy, true)

	// Re-attach the built-in verify WebView2 (same %LOCALAPPDATA%\PoE2PriceChecker\WebView2Data
	// profile) without showing the window. Otherwise this process has no fetch bridge until
	// the user opens 驗證, and every Trade2 call falls through to via=direct (Cloudflare 403).
	app.restoreVerifySession()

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

func (a *desktopApp) callingOnUIThread() bool {
	if a == nil || a.uiThreadID == 0 {
		return false
	}
	id, _, _ := procGetCurrentThreadId.Call()
	return uint32(id) == a.uiThreadID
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
	if a.overlayWV != nil && !a.verifyComBusy {
		_ = a.overlayWV.Show()
		a.overlayWV.Resize()
		if focus {
			procSetForegroundWindow.Call(a.overlayHwnd)
			a.overlayWV.Focus()
		}
	} else if focus {
		procSetForegroundWindow.Call(a.overlayHwnd)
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
	if a.overlayHwnd == 0 {
		return
	}
	if a.overlayWV != nil && !a.verifyComBusy {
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
		// Do not switch to 裝備估價 first: that would leave 底材決策 before
		// __poe2DesktopLoadItem can see the current tab and run the base decision.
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

	// Borderless PoE2 can steal z-order; keep the corner bubble above the game
	// without activating it so the player still has in-game input.
	a.raiseArbCornerBubble()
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

  window.__poe2pcFetch = async function(id, method, path, bodyStr) {
    try {
      const init = {
        method: method || 'GET',
        credentials: 'include',
        headers: {
          'Accept': 'application/json',
          'X-Requested-With': 'XMLHttpRequest',
        },
      };
      if (method === 'POST' && bodyStr) {
        init.headers['Content-Type'] = 'application/json';
        init.body = bodyStr;
      }
      const resp = await fetch('https://www.pathofexile.com' + path, init);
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
  // Visible Cloudflare copy is localized. English-only matching left the
  // Simplified/Traditional Chinese interstitial ("正在进行安全验证" /
  // "请验证您是真人") looking like a usable session.
  // Do not match bare 请稍候/請稍候 — that appears on ordinary trade UI.
  const PAGE_CHALLENGE_RE = /just a moment|attention required|cf-browser-verification|checking your browser|verify you are human|cf-turnstile|challenges\.cloudflare|challenge-running|challenge-form|challenge-platform\/h\/|orchestrate\/chl_page|_cf_chl_opt|正在进行安全验证|正在進行安全驗證|请验证您是真人|請驗證您是真人|验证您不是自动程序|驗證您不是自動程式/i;
  const RESPONSE_CHALLENGE_RE = /just a moment|attention required|cf-browser-verification|cloudflare|cf-turnstile|challenge-platform\/h\/|orchestrate\/chl_page|_cf_chl_opt|正在进行安全验证|正在進行安全驗證|请验证您是真人|請驗證您是真人/i;
  const CF_SEL = '.cf-turnstile, #challenge-running, #cf-please-wait, #challenge-form, #cf-challenge-running, iframe[src*="challenges.cloudflare"], iframe[src*="turnstile"], iframe[src*="challenge-platform/h/"], iframe[src*="orchestrate/chl_page"], script[src*="challenge-platform/h/"], script[src*="orchestrate/chl_page"]';

  function collectVisibleText(root, limit) {
    var out = '';
    function walk(node) {
      if (!node || out.length >= limit) return;
      var t = node.nodeType;
      if (t === 3 || t === 4) {
        out += String(node.nodeValue || '');
        return;
      }
      if (t && t !== 1) return;
      var tag = String(node.tagName || '').toLowerCase();
      if (tag === 'script' || tag === 'style' || tag === 'noscript') return;
      var kids = node.childNodes;
      if (kids && kids.length) {
        for (var i = 0; i < kids.length && out.length < limit; i++) walk(kids[i]);
        return;
      }
      if (node.textContent) out += String(node.textContent);
    }
    walk(root);
    return out.slice(0, limit);
  }

  function collectChallengeMarkers(root) {
    var parts = [];
    try {
      if (typeof window._cf_chl_opt !== 'undefined') parts.push('_cf_chl_opt');
    } catch (e) {}
    try {
      var nodes = (root && root.querySelectorAll) ? root.querySelectorAll('iframe[src], script[src]') : [];
      var n = Math.min(nodes.length, 80);
      for (var i = 0; i < n; i++) {
        parts.push(String(nodes[i].src || nodes[i].getAttribute && nodes[i].getAttribute('src') || ''));
      }
    } catch (e) {}
    return parts.join(' ');
  }

  function pageLooksChallenged() {
    try {
      if (typeof window._cf_chl_opt !== 'undefined') return true;
    } catch (e) {}
    try {
      if (document.querySelector && document.querySelector(CF_SEL)) return true;
    } catch (e) {}
    const title = String(document.title || '');
    // Do not read innerText (layout-forcing) and do not slice innerHTML from
    // the start: CF pages fill the first 12k with <script> so the Chinese
    // interstitial copy would be truncated away.
    const root = document.documentElement;
    const markers = collectChallengeMarkers(root);
    const text = collectVisibleText(document.body || root, 8000);
    return PAGE_CHALLENGE_RE.test(title + ' ' + markers + ' ' + text);
  }

  function responseLooksChallenged(status, text) {
    if (status === 403 || status === 503) return true;
    const s = String(text || '');
    if (RESPONSE_CHALLENGE_RE.test(s)) return true;
    const trimmed = s.replace(/^\s+/, '');
    if (trimmed.charAt(0) === '<' || /^<!doctype/i.test(trimmed)) return true;
    return false;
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
    } else {
      bar.textContent = '正在確認國際服市集驗證狀態…完成 Cloudflare 驗證或登入後會顯示成功提示。';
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
    var scheduled = false;
    function onMut() {
      if (scheduled) return;
      scheduled = true;
      setTimeout(function() {
        scheduled = false;
        if (pageLooksChallenged()) {
          if (window.__poe2pcBannerState === 'success') {
            setVerifyBanner('challenged');
            postProbe({ type: 'sessionProbe', ok: false, challenged: true, status: 403, fetched: false });
          }
          return;
        }
        if (window.__poe2pcChallengeObs) {
          window.__poe2pcChallengeObs.disconnect();
          window.__poe2pcChallengeObs = null;
        }
        if (window.__poe2pcProbe) window.__poe2pcProbe();
      }, 250);
    }
    const obs = new MutationObserver(onMut);
    obs.observe(document.documentElement, { subtree: true, childList: true });
    window.__poe2pcChallengeObs = obs;
  }

  window.__poe2pcPageLooksChallenged = pageLooksChallenged;
  window.__poe2pcResponseLooksChallenged = responseLooksChallenged;
  window.__poe2pcSetVerifyBanner = setVerifyBanner;

  window.__poe2pcProbe = async function() {
    try {
      if (pageLooksChallenged()) {
        setVerifyBanner('challenged');
        postProbe({ type: 'sessionProbe', ok: false, challenged: true, status: 403, fetched: false });
        watchChallengeClear();
        return;
      }
      const ac = (typeof AbortController !== 'undefined') ? new AbortController() : null;
      const timer = ac ? setTimeout(function() { try { ac.abort(); } catch (e) {} }, 8000) : 0;
      const init = {
        method: 'GET',
        credentials: 'include',
        headers: {
          'Accept': 'application/json',
          'X-Requested-With': 'XMLHttpRequest',
        },
      };
      if (ac) init.signal = ac.signal;
      const resp = await fetch('https://www.pathofexile.com/api/trade2/data/leagues', init);
      if (timer) clearTimeout(timer);
      const text = await resp.text();
      // A leagues GET can return HTTP 200 while the visible document is still
      // a Cloudflare interstitial (search POST stays 403). Never claim success
      // from the API status alone.
      if (pageLooksChallenged()) {
        setVerifyBanner('challenged');
        postProbe({ type: 'sessionProbe', ok: false, challenged: true, status: resp.status, fetched: true });
        watchChallengeClear();
        return;
      }
      const challenged = responseLooksChallenged(resp.status, text);
      const ok = !!(resp.ok && !challenged);
      if (ok) setVerifyBanner('success');
      else if (challenged) setVerifyBanner('challenged');
      else setVerifyBanner('pending');
      postProbe({ type: 'sessionProbe', ok: ok, challenged: challenged, status: resp.status, fetched: true });
      if (challenged) watchChallengeClear();
    } catch (e) {
      if (pageLooksChallenged()) {
        setVerifyBanner('challenged');
        postProbe({ type: 'sessionProbe', ok: false, challenged: true, err: String(e && e.message || e), fetched: false });
        watchChallengeClear();
        return;
      }
      setVerifyBanner('pending');
      postProbe({ type: 'sessionProbe', ok: false, err: String(e && e.message || e), fetched: false });
    }
  };

  function injectBanner() {
    if (!location.hostname.includes('pathofexile.com')) return;
    // A leftover success banner from an earlier leagues GET must not stick
    // on a later (or still-visible) Cloudflare challenge page.
    if (pageLooksChallenged()) {
      setVerifyBanner('challenged');
      watchChallengeClear();
      return;
    }
    if (window.__poe2pcBannerState === 'success') return;
    setVerifyBanner('pending');
  }
  window.__poe2pcInjectBanner = injectBanner;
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

func (a *desktopApp) localWebPoBURL() string {
	if a.srv == nil {
		return ""
	}
	return strings.TrimRight(a.srv.URL(), "/") + "/webpob/?lang=zh-TW"
}

func (a *desktopApp) kickWebPoBHost() {
	if a.webpobWV == nil {
		return
	}
	a.webpobWV.Eval("window.__exileValuerWebPoB && window.__exileValuerWebPoB.poll && window.__exileValuerWebPoB.poll();")
}

func (a *desktopApp) hideWebPoBWindow() {
	if a.webpobWV != nil {
		_ = a.webpobWV.Hide()
	}
	if a.webpobHwnd != 0 {
		procShowWindow.Call(a.webpobHwnd, swHide)
	}
}

func (a *desktopApp) presentWebPoBWindow() {
	if a.webpobHwnd == 0 {
		return
	}
	// Chat submit (Enter) reopens this window. Keep the user's current
	// width, height, position, and maximized state. Never apply the
	// default 1280×860 size on a window that already exists.
	iconic, _, _ := procIsIconic.Call(a.webpobHwnd)
	if iconic != 0 {
		procShowWindow.Call(a.webpobHwnd, swRestore)
	} else {
		procShowWindow.Call(a.webpobHwnd, swShow)
	}
	procSetForegroundWindow.Call(a.webpobHwnd)
	if a.webpobWV != nil {
		_ = a.webpobWV.Show()
		a.webpobWV.Resize()
		a.webpobWV.Focus()
	}
}

func (a *desktopApp) openWebPoBWindow() {
	debugLog("openWebPoBWindow begin hwnd=%#x wv=%v", a.webpobHwnd, a.webpobWV != nil)
	if a.webpobEmbedBusy {
		debugLog("openWebPoBWindow skipped: embed already in progress")
		return
	}
	if a.webpobHwnd == 0 {
		className := utf16Ptr("PoE2PriceCheckerWebPoBClass")
		hCursor, _, _ := procLoadCursorW.Call(0, 32512)
		hBrush, _, _ := procCreateSolidBrush.Call(0x000B0E14)
		wc := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   syscall.NewCallback(webpobWndProc),
			HInstance:     a.hInst,
			HIcon:         a.hIcon,
			HIconSm:       a.hIcon,
			HCursor:       hCursor,
			HbrBackground: hBrush,
			LpszClassName: className,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		fitW, fitH := fitOverlaySizeDPI(webpobWidth, webpobHeight, overlayDPIForWindow(0))
		cx, cy := centerWindowCoords(fitW, fitH)
		hwnd, _, err := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(className)),
			uintptr(unsafe.Pointer(utf16Ptr("流亡估價師 — 本機配裝視窗"))),
			wsOverlappedWindow|wsClipChildren|wsVisible,
			uintptr(cx), uintptr(cy),
			uintptr(fitW), uintptr(fitH),
			0, 0, a.hInst, 0,
		)
		if hwnd == 0 {
			debugLog("CreateWindowExW webpob failed: %v", err)
			showInfoBox("流亡估價師", "無法建立本機配裝視窗")
			return
		}
		a.webpobHwnd = hwnd
	}

	if a.webpobWV == nil {
		wv := edge.NewChromium()
		wv.DataPath = filepath.Join(a.dataPath, "WebPoB")
		setWebPoBNavDone(wv, a)
		a.webpobEmbedBusy = true
		ok := wv.Embed(a.webpobHwnd)
		a.webpobEmbedBusy = false
		if !ok {
			debugLog("webpob WebView2 Embed failed")
			showInfoBox("流亡估價師", "無法初始化本機配裝視窗的 WebView2。\n請確認已安裝 Microsoft Edge WebView2 Runtime。")
			return
		}
		a.webpobWV = wv
		wv.Resize()
		target := a.localWebPoBURL()
		if target == "" {
			showInfoBox("流亡估價師", "本機配裝視窗沒有可用的本機位址")
			return
		}
		wv.Navigate(target)
		debugLog("webpob WebView2 embedded and navigated to %s", target)
	}

	a.presentWebPoBWindow()
	debugLog("openWebPoBWindow done")
}

func webpobWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	a := globalApp
	if a == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
		return r
	}
	switch uMsg {
	case wmSize:
		if a.webpobWV != nil && !a.webpobEmbedBusy {
			var rc rect
			procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			if rc.Right != a.webpobLastW || rc.Bottom != a.webpobLastH {
				a.webpobLastW = rc.Right
				a.webpobLastH = rc.Bottom
				a.webpobWV.Resize()
			}
		}
		return 0
	case wmMove:
		if a.webpobWV != nil && !a.webpobEmbedBusy {
			_ = a.webpobWV.NotifyParentWindowPositionChanged()
		}
		return 0
	case wmClose:
		a.hideWebPoBWindow()
		return 0
	case wmDestroy:
		a.webpobHwnd = 0
		a.webpobWV = nil
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return r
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
		hBrush, _, _ := procCreateSolidBrush.Call(0x0010181D) // toolbar strip #1d1810 BGR
		wc := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   syscall.NewCallback(verifyWndProc),
			HInstance:     a.hInst,
			HIcon:         a.hIcon,
			HIconSm:       a.hIcon,
			HCursor:       hCursor,
			HbrBackground: hBrush,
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

	if !a.ensureVerifyChrome() {
		return false
	}

	if a.verifyWV == nil {
		if a.verifyEmbedBusy {
			debugLog("ensureVerifyWebView skipped: embed already in progress")
			return false
		}
		wv := edge.NewChromium()
		wv.DataPath = a.dataPath
		wv.MessageCallback = a.handleVerifyMessage
		wv.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
			debugLog("verify navigation completed")
			// Register the fetch bridge so Trade2 calls use this profile instead of
			// via=direct. Do NOT tell the overlay the session is verified yet: a
			// Cloudflare interstitial also fires NavigationCompleted (see 10:29:36).
			a.activateVerifyBridge()
			a.probeVerifySession()
		}
		debugLog("embedding verify WebView2 dataPath=%s host=%#x", a.dataPath, a.verifyWebHost)
		// Embed() pumps GetMessage until CreateCoreWebView2ControllerCompleted.
		// verifyWndProc must not SetWindowPos(verifyWebHost) from WM_SIZE during
		// that nested loop — that is the v3.1.14 startup hang.
		a.verifyEmbedBusy = true
		ok := wv.Embed(a.verifyWebHost)
		a.verifyEmbedBusy = false
		if a.verifyShowPending {
			a.verifyShowPending = false
			debugLog("verify embed finished; running pending show")
			a.postVerifyMsg(wmAppVerifyShown, &a.verifyShowPosted)
		}
		if !ok {
			debugLog("verify WebView2 Embed failed")
			a.notifyVerifyResult(false, "驗證視窗的 WebView2 初始化失敗，詳見 debug.log")
			showInfoBox("流亡估價師", "無法初始化驗證視窗的 WebView2。\n請確認已安裝 Microsoft Edge WebView2 Runtime。\n日誌：%LOCALAPPDATA%\\PoE2PriceChecker\\debug.log")
			return false
		}
		wv.Init(verifyBridgeInitScript)
		a.verifyWV = wv
		a.layoutVerifyWindow()
		wv.Navigate("https://www.pathofexile.com/trade2/search/poe2")
		debugLog("verify WebView2 embedded and navigated")
	}
	return true
}

func setWebPoBNavDone(wv *edge.Chromium, a *desktopApp) {
	wv.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
		debugLog("webpob navigation completed")
		a.kickWebPoBHost()
	}
}

func verifyHostWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return r
}

func (a *desktopApp) ensureVerifyChrome() bool {
	if a.verifyHwnd == 0 {
		return false
	}
	if a.verifyWebHost != 0 && a.verifyRefreshBtn != 0 {
		return true
	}

	hostClass := utf16Ptr("PoE2PriceCheckerVerifyHostClass")
	hCursor, _, _ := procLoadCursorW.Call(0, 32512)
	hBrush, _, _ := procCreateSolidBrush.Call(0x000A0D0F)
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(verifyHostWndProc),
		HInstance:     a.hInst,
		HCursor:       hCursor,
		HbrBackground: hBrush,
		LpszClassName: hostClass,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	host, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(hostClass)),
		0,
		wsChild|wsVisible|wsClipChildren|wsClipSiblings,
		0, 0, 1, 1,
		a.verifyHwnd, 0, a.hInst, 0,
	)
	if host == 0 {
		debugLog("CreateWindowExW verify web host failed: %v", err)
		a.notifyVerifyResult(false, "無法建立驗證視窗內容區")
		return false
	}
	a.verifyWebHost = host

	btn, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
		uintptr(unsafe.Pointer(utf16Ptr("🔄 重新整理"))),
		wsChild|wsVisible|wsTabStop|wsClipSiblings,
		0, 0, 1, 1,
		a.verifyHwnd,
		uintptr(idVerifyRefresh),
		a.hInst,
		0,
	)
	if btn == 0 {
		debugLog("CreateWindowExW verify refresh button failed: %v", err)
		a.notifyVerifyResult(false, "無法建立重新整理按鈕")
		return false
	}
	a.verifyRefreshBtn = btn
	dpi := overlayDPIForWindow(a.verifyHwnd)
	if a.verifyHintFont == 0 {
		a.verifyHintFont = createUIFont(-scaleDIP(14, dpi), fwSemibold)
	}
	if a.verifyHintFont != 0 {
		procSendMessageW.Call(btn, wmSetFont, a.verifyHintFont, 1)
	}
	a.layoutVerifyWindow()
	debugLog("verify chrome ready refreshBtn=%#x webHost=%#x", btn, host)
	return true
}

func (a *desktopApp) layoutVerifyWindow() {
	if a.verifyHwnd == 0 || a.verifyEmbedBusy {
		// Do not SetWindowPos the host, toolbar button, or InvalidateRect while
		// Embed()'s nested GetMessage loop is creating the WebView2 controller.
		return
	}
	var rc rect
	procGetClientRect.Call(a.verifyHwnd, uintptr(unsafe.Pointer(&rc)))
	dpi := overlayDPIForWindow(a.verifyHwnd)
	barH := scaleDIP(verifyToolbarDIP, dpi)
	pad := scaleDIP(8, dpi)
	btnW := scaleDIP(verifyRefreshBtnWDIP, dpi)
	btnH := scaleDIP(verifyRefreshBtnHDIP, dpi)
	if a.verifyWebHost != 0 {
		hostH := rc.Bottom - barH
		if hostH < 1 {
			hostH = 1
		}
		procSetWindowPos.Call(
			a.verifyWebHost, hwndBottom,
			0, uintptr(barH),
			uintptr(rc.Right), uintptr(hostH),
			swpNoActivate,
		)
		a.resizeVerifyController(rc.Right, hostH)
	}
	if a.verifyRefreshBtn != 0 {
		procSetWindowPos.Call(
			a.verifyRefreshBtn, hwndTop,
			uintptr(pad), uintptr((barH-btnH)/2),
			uintptr(btnW), uintptr(btnH),
			swpNoActivate,
		)
	}
	bar := rect{Left: 0, Top: 0, Right: rc.Right, Bottom: barH}
	procInvalidateRect.Call(a.verifyHwnd, uintptr(unsafe.Pointer(&bar)), 1)
}

func (a *desktopApp) resizeVerifyController(hostW, hostH int32) {
	if a.verifyWV == nil || a.verifyEmbedBusy || a.verifyComBusy {
		return
	}
	if hostW == a.verifyLastHostW && hostH == a.verifyLastHostH {
		return
	}
	debugLog("verify PutBounds %dx%d (was %dx%d)", hostW, hostH, a.verifyLastHostW, a.verifyLastHostH)
	a.verifyComBusy = true
	a.verifyWV.Resize()
	a.verifyComBusy = false
	a.verifyLastHostW = hostW
	a.verifyLastHostH = hostH
	a.flushVerifyShowPending()
}

func (a *desktopApp) paintVerifyToolbar(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	dpi := overlayDPIForWindow(hwnd)
	barH := scaleDIP(verifyToolbarDIP, dpi)
	bar := rect{Left: 0, Top: 0, Right: rc.Right, Bottom: barH}
	hBrush, _, _ := procCreateSolidBrush.Call(0x0010181D)
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&bar)), hBrush)
	procDeleteObject.Call(hBrush)

	pad := scaleDIP(8, dpi)
	btnW := scaleDIP(verifyRefreshBtnWDIP, dpi)
	textR := rect{
		Left:   pad + btnW + scaleDIP(12, dpi),
		Top:    0,
		Right:  rc.Right - pad,
		Bottom: barH,
	}
	hintFont := createUIFont(-scaleDIP(13, dpi), 400)
	defer procDeleteObject.Call(hintFont)
	old, _, _ := procSelectObject.Call(hdc, hintFont)
	procSetBkMode.Call(hdc, transparent)
	procSetTextColor.Call(hdc, 0x00BCCCD4)
	drawUTF16(hdc, "重新整理目前頁面以觸發 Cloudflare 驗證", &textR, dtSingleLine|dtVCenter|dtEndEllipsis|dtNoprefix)
	procSelectObject.Call(hdc, old)
}

func (a *desktopApp) reloadVerifyCurrentPage() {
	if a.verifyWV == nil {
		return
	}
	debugLog("verify reload current page (browser refresh; cookies kept)")
	// Reload the document currently shown, like the browser refresh button / F5.
	// That is what lets Cloudflare show its challenge in this window.
	// Do not Navigate to a hardcoded trade URL (user may be on login or a challenge).
	// Do not delete cf_clearance / __cf_bm / POESESSID.
	if reloadWebView2(a.verifyWV) {
		return
	}
	a.verifyWV.Eval("location.reload();")
}

// reloadWebView2 calls ICoreWebView2.Reload on the current document. Same profile
// cookies (including cf_clearance) are kept; this is not a cookie-clearing Navigate.
func reloadWebView2(wv *edge.Chromium) bool {
	if wv == nil {
		return false
	}
	ctrl := wv.GetController()
	if ctrl == nil {
		return false
	}
	type comVtbl struct {
		slots [32]uintptr
	}
	type comObj struct {
		vtbl *comVtbl
	}
	c := (*comObj)(unsafe.Pointer(ctrl))
	if c == nil || c.vtbl == nil {
		return false
	}
	var core uintptr
	const getCoreWebView2Slot = 25 // IUnknown(3) + 22 controller methods
	hr, _, _ := syscall.SyscallN(c.vtbl.slots[getCoreWebView2Slot], uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(&core)))
	if hr != 0 || core == 0 {
		return false
	}
	w := (*comObj)(unsafe.Pointer(core))
	if w == nil || w.vtbl == nil {
		return false
	}
	const reloadSlot = 31 // IUnknown(3) + 28 ICoreWebView2 methods before Reload
	hr, _, _ = syscall.SyscallN(w.vtbl.slots[reloadSlot], core)
	return hr == 0
}

func (a *desktopApp) postVerifyMsg(msg uint32, flag *bool) bool {
	if a.verifyHwnd == 0 {
		if flag != nil {
			*flag = false
		}
		return false
	}
	if flag != nil {
		if *flag {
			return true
		}
		*flag = true
	}
	r, _, err := procPostMessageW.Call(a.verifyHwnd, uintptr(msg), 0, 0)
	if r == 0 {
		debugLog("PostMessage verify msg=%#x failed: %v", msg, err)
		if flag != nil {
			*flag = false
		}
		return false
	}
	return true
}

func (a *desktopApp) flushVerifyShowPending() {
	if !a.verifyShowPending || a.verifyEmbedBusy || a.verifyComBusy {
		return
	}
	a.verifyShowPending = false
	debugLog("verify flush pending show")
	a.postVerifyMsg(wmAppVerifyShown, &a.verifyShowPosted)
}

func (a *desktopApp) scheduleVerifyLayout() {
	if a.verifyHwnd == 0 || a.verifyEmbedBusy {
		return
	}
	a.postVerifyMsg(wmAppVerifyLayout, &a.verifyLayoutPosted)
}

func (a *desktopApp) scheduleVerifyPosNotify() {
	if a.verifyHwnd == 0 || a.verifyEmbedBusy {
		return
	}
	a.postVerifyMsg(wmAppVerifyPos, &a.verifyPosPosted)
}

func (a *desktopApp) finishPresentVerifyWindow() {
	if a.verifyHwnd == 0 {
		return
	}
	if a.verifyEmbedBusy || a.verifyComBusy {
		a.verifyShowPending = true
		debugLog("finishPresentVerifyWindow deferred embedBusy=%v comBusy=%v", a.verifyEmbedBusy, a.verifyComBusy)
		return
	}
	debugLog("finishPresentVerifyWindow begin")
	a.layoutVerifyWindow()
	if a.verifyWV != nil {
		debugLog("verify Show begin")
		a.verifyComBusy = true
		err := a.verifyWV.Show()
		a.verifyComBusy = false
		debugLog("verify Show done err=%v", err)
	}
	if a.verifyRefreshBtn != 0 {
		procShowWindow.Call(a.verifyRefreshBtn, swShow)
	}
	// Re-evaluate the visible page. A leftover leagues GET 200 must not keep
	// the green 驗證成功 banner on a Cloudflare interstitial.
	a.probeVerifySession()
	debugLog("finishPresentVerifyWindow done")
	a.flushVerifyShowPending()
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
	if a.verifyRefreshBtn != 0 {
		procShowWindow.Call(a.verifyRefreshBtn, swShow)
	}
	// Paint native toolbar/button before any WebView2 COM. WM_PAINT is
	// low-priority; if Show/Resize later stalls, a blank white button is
	// what the user sees (v3.1.16 Application Hang screenshot).
	var rc rect
	procGetClientRect.Call(a.verifyHwnd, uintptr(unsafe.Pointer(&rc)))
	dpi := overlayDPIForWindow(a.verifyHwnd)
	barH := scaleDIP(verifyToolbarDIP, dpi)
	bar := rect{Left: 0, Top: 0, Right: rc.Right, Bottom: barH}
	procInvalidateRect.Call(a.verifyHwnd, uintptr(unsafe.Pointer(&bar)), 1)
	if a.verifyRefreshBtn != 0 {
		procInvalidateRect.Call(a.verifyRefreshBtn, 0, 1)
		procUpdateWindow.Call(a.verifyRefreshBtn)
	}
	procUpdateWindow.Call(a.verifyHwnd)
	// Do not Resize/Show the WebView2 controller from inside SetWindowPos's
	// nested WM_SIZE/WM_MOVE. Post the rest so the UI thread stays responsive.
	a.verifyPaintLogged = false
	a.scheduleVerifyLayout()
	a.postVerifyMsg(wmAppVerifyShown, &a.verifyShowPosted)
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
		// void: ExecuteScript must not take the async probe Promise as its
		// completion value (a hung leagues fetch would freeze the UI thread).
		a.verifyWV.Eval("void (window.__poe2pcProbe && window.__poe2pcProbe());")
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

func (a *desktopApp) applySessionProbe(ok bool, challenged bool, status int, errMsg string, fetched bool) {
	a.client.MarkSessionOK(ok)
	hop := trade.Hop{Via: "webview", Status: status, Cloudflare: challenged}
	if !fetched && challenged {
		hop.Skipped = "page_challenged"
	}
	if errMsg != "" {
		hop.Err = errMsg
	}
	debugLog("%s sessionOK=%v", trade.FormatRouteLog(trade.RouteRecord{
		Src:        "probe",
		Method:     "GET",
		Path:       "/api/trade2/data/leagues",
		Status:     status,
		Via:        "webview",
		Hops:       []trade.Hop{hop},
		Cloudflare: challenged,
		Err:        errMsg,
	}), a.client.SessionOK())
	if a.overlayWV == nil {
		return
	}
	if ok {
		a.overlayWV.Eval("window.__poe2DesktopVerifyReady && window.__poe2DesktopVerifyReady(true);")
		return
	}
	a.overlayWV.Eval("window.__poe2DesktopVerifyReady && window.__poe2DesktopVerifyReady(false);")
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
		Fetched        bool   `json:"fetched"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return
	}
	if payload.Type == "sessionProbe" {
		a.applySessionProbe(payload.OK, payload.Challenged, payload.Status, payload.Err, payload.Fetched)
		return
	}
	if payload.Type != "fetchResult" || payload.ID == "" {
		return
	}
	debugLog("verifyFetch result id=%s status=%d err=%q", payload.ID, payload.Status, payload.Err)
	a.bridgeMu.Lock()
	ch, ok := a.bridgePending[payload.ID]
	if ok {
		delete(a.bridgePending, payload.ID)
	}
	a.bridgeMu.Unlock()
	if ok {
		ch <- bridgeResult{
			ID:             payload.ID,
			Status:         payload.Status,
			ContentType:    payload.ContentType,
			Body:           payload.Body,
			Err:            payload.Err,
			RetryAfter:     payload.RetryAfter,
			RateLimit:      payload.RateLimit,
			RateLimitState: payload.RateLimitState,
		}
	}
}

func (a *desktopApp) executeViaVerifyWebViewWithHeaders(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, http.Header, error) {
	if a.verifyWV == nil {
		return 0, "", nil, nil, errors.New("verify webview unavailable")
	}
	// Never wait on the fetch channel from the Win32 UI thread.
	// drainDispatch / verifyWndProc cannot run the queued Eval (or
	// WebMessageReceived) while blocked here. Do not use a global
	// "dispatch is running" flag: HTTP and market-learn goroutines call
	// this while drainDispatch happens to be pumping, and refusing them
	// falls through to via=direct (Cloudflare 403).
	if a.callingOnUIThread() {
		debugLog("verifyFetch refused on UI thread %s %s", method, pathWithQuery)
		return 0, "", nil, nil, errors.New("verify webview fetch refused on UI thread")
	}
	reqID := fmt.Sprintf("r%d", a.bridgeSeq.Add(1))
	ch := make(chan bridgeResult, 1)
	debugLog("verifyFetch begin id=%s %s %s", reqID, method, pathWithQuery)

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
	script := fmt.Sprintf("void (window.__poe2pcFetch && window.__poe2pcFetch(%s,%s,%s,%s));", jID, jMethod, jPath, jBody)

	a.dispatch(func() {
		if a.verifyWV != nil {
			a.verifyWV.Eval(script)
		}
	})

	select {
	case res := <-ch:
		debugLog("verifyFetch done id=%s status=%d err=%q", reqID, res.Status, res.Err)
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
		return res.Status, res.ContentType, []byte(res.Body), hdr, nil
	case <-time.After(14 * time.Second):
		debugLog("verifyFetch timeout id=%s %s %s", reqID, method, pathWithQuery)
		return 0, "", nil, nil, errors.New("verify webview fetch timeout")
	case <-ctx.Done():
		debugLog("verifyFetch canceled id=%s err=%v", reqID, ctx.Err())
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

func (a *desktopApp) flushArbitrageNotify() {
	a.notifyMu.Lock()
	title := a.pendingTitle
	body := a.pendingBody
	eval := a.pendingEval
	warning := a.pendingWarning
	a.pendingTitle = ""
	a.pendingBody = ""
	a.pendingEval = ""
	a.notifyMu.Unlock()
	if title != "" || body != "" {
		a.showTrayBalloon(title, body, warning)
	}
	if title != "" || body != "" || eval != "" {
		a.showArbCornerBubble(title, body, eval, warning)
	}
	if eval != "" && a.overlayWV != nil {
		a.overlayWV.Eval("window.__poe2ArbRunReminder && window.__poe2ArbRunReminder(" + eval + ");")
	}
}

func (a *desktopApp) showTrayBalloon(title, body string, warning bool) {
	if a.overlayHwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = a.overlayHwnd
	nid.UID = trayIconID
	nid.UFlags = nifInfo
	nid.DwInfoFlags = niifInfo
	if warning {
		nid.DwInfoFlags = niifWarning
	}
	copyUTF16(nid.SzInfoTitle[:], title)
	copyUTF16(nid.SzInfo[:], body)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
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
	procAppendMenuW.Call(hMenu, mfString, menuOpenWebPoB, uintptr(unsafe.Pointer(utf16Ptr("本機配裝視窗"))))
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
		if a.overlayWV != nil && !a.verifyComBusy {
			a.overlayWV.Resize()
		}
		return 0
	case wmMove:
		if a.overlayWV != nil && !a.verifyComBusy {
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
	case wmAppOpenWebPoB:
		debugLog("ui open local webpob")
		a.openWebPoBWindow()
		return 0
	case wmAppWebPoBPush:
		a.kickWebPoBHost()
		return 0
	case wmAppSetHotkey:
		a.hotkeyMu.Lock()
		name := a.pendingHotkey
		a.hotkeyMu.Unlock()
		a.applyHotkey(name)
		return 0
	case wmAppSetOpacity:
		a.opacityMu.Lock()
		op := a.pendingOpacity
		a.opacityMu.Unlock()
		a.applyOpacity(op)
		return 0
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
	case wmAppNotify:
		a.flushArbitrageNotify()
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
		case menuOpenWebPoB:
			a.openWebPoBWindow()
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
			a.destroyArbCornerBubble()
			if a.verifyHwnd != 0 {
				procDestroyWindow.Call(a.verifyHwnd)
			}
			if a.webpobHwnd != 0 {
				procDestroyWindow.Call(a.webpobHwnd)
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

func verifyWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) (ret uintptr) {
	defer func() {
		if rec := recover(); rec != nil {
			debugLog("verifyWndProc panic uMsg=%#x: %v", uMsg, rec)
			r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
			ret = r
		}
	}()
	a := globalApp
	if a == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
		return r
	}
	switch uMsg {
	case wmSize:
		if a.verifyEmbedBusy {
			// CreateCoreWebView2Controller is attaching to verifyWebHost inside
			// Embed()'s nested message loop. Resizing that host here deadlocks it.
			return 0
		}
		a.scheduleVerifyLayout()
		return 0
	case wmPaint:
		if !a.verifyPaintLogged {
			a.verifyPaintLogged = true
			debugLog("verify WM_PAINT first embedBusy=%v", a.verifyEmbedBusy)
		}
		if a.verifyEmbedBusy {
			// Custom GDI paint is new in v3.1.14. During Embed(), let DefWindowProc
			// validate the update region the same way the working v3.1.13 path did.
			break
		}
		a.paintVerifyToolbar(hwnd)
		return 0
	case wmCommand:
		if a.verifyEmbedBusy {
			return 0
		}
		if uint32(wParam&0xFFFF) == idVerifyRefresh && uint32(wParam>>16) == 0 {
			debugLog("verify WM_COMMAND refresh")
			a.reloadVerifyCurrentPage()
			return 0
		}
	case wmMove:
		if a.verifyEmbedBusy {
			return 0
		}
		a.scheduleVerifyPosNotify()
		return 0
	case wmAppVerifyLayout:
		a.verifyLayoutPosted = false
		debugLog("wmAppVerifyLayout embedBusy=%v comBusy=%v", a.verifyEmbedBusy, a.verifyComBusy)
		if a.verifyEmbedBusy {
			return 0
		}
		a.layoutVerifyWindow()
		return 0
	case wmAppVerifyPos:
		a.verifyPosPosted = false
		if a.verifyEmbedBusy {
			return 0
		}
		if a.verifyWV != nil && !a.verifyComBusy {
			debugLog("verify NotifyParent begin")
			a.verifyComBusy = true
			err := a.verifyWV.NotifyParentWindowPositionChanged()
			a.verifyComBusy = false
			debugLog("verify NotifyParent done err=%v", err)
			a.flushVerifyShowPending()
		}
		return 0
	case wmAppVerifyShown:
		a.verifyShowPosted = false
		debugLog("wmAppVerifyShown embedBusy=%v comBusy=%v", a.verifyEmbedBusy, a.verifyComBusy)
		if a.verifyEmbedBusy || a.verifyComBusy {
			a.verifyShowPending = true
			return 0
		}
		a.finishPresentVerifyWindow()
		return 0
	case wmClose:
		debugLog("verify WM_CLOSE")
		// Keep verify WebView2 alive in background so cf_clearance / POESESSID session persists!
		if a.verifyWV != nil && !a.verifyComBusy {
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
