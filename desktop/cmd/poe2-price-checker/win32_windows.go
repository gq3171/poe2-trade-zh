//go:build windows

package main

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	modShell32  = windows.NewLazySystemDLL("shell32.dll")
	modOle32    = windows.NewLazySystemDLL("ole32.dll")
	modGdi32    = windows.NewLazySystemDLL("gdi32.dll")
	modDwmapi   = windows.NewLazySystemDLL("dwmapi.dll")

	procSetProcessDpiAwarenessContext = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = modUser32.NewProc("SetProcessDPIAware")
	procRegisterClassExW              = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW               = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW                = modUser32.NewProc("DefWindowProcW")
	procDestroyWindow                 = modUser32.NewProc("DestroyWindow")
	procShowWindow                    = modUser32.NewProc("ShowWindow")
	procSetWindowPos                  = modUser32.NewProc("SetWindowPos")
	procGetWindowRect                 = modUser32.NewProc("GetWindowRect")
	procSetLayeredWindowAttributes    = modUser32.NewProc("SetLayeredWindowAttributes")
	procGetMessageW                   = modUser32.NewProc("GetMessageW")
	procTranslateMessage              = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW              = modUser32.NewProc("DispatchMessageW")
	procPostMessageW                  = modUser32.NewProc("PostMessageW")
	procSendMessageW                  = modUser32.NewProc("SendMessageW")
	procPostQuitMessage               = modUser32.NewProc("PostQuitMessage")
	procSetTimer                      = modUser32.NewProc("SetTimer")
	procKillTimer                     = modUser32.NewProc("KillTimer")
	procRegisterHotKey                = modUser32.NewProc("RegisterHotKey")
	procUnregisterHotKey              = modUser32.NewProc("UnregisterHotKey")
	procGetForegroundWindow           = modUser32.NewProc("GetForegroundWindow")
	procGetParent                     = modUser32.NewProc("GetParent")
	procIsWindow                      = modUser32.NewProc("IsWindow")
	procIsIconic                      = modUser32.NewProc("IsIconic")
	procSetForegroundWindow           = modUser32.NewProc("SetForegroundWindow")
	procBringWindowToTop              = modUser32.NewProc("BringWindowToTop")
	procGetWindowTextW                = modUser32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessId      = modUser32.NewProc("GetWindowThreadProcessId")
	procSendInput                     = modUser32.NewProc("SendInput")
	procGetClipboardSequenceNumber    = modUser32.NewProc("GetClipboardSequenceNumber")
	procOpenClipboard                 = modUser32.NewProc("OpenClipboard")
	procCloseClipboard                = modUser32.NewProc("CloseClipboard")
	procGetClipboardData              = modUser32.NewProc("GetClipboardData")
	procGetCursorPos                  = modUser32.NewProc("GetCursorPos")
	procGetAsyncKeyState              = modUser32.NewProc("GetAsyncKeyState")
	procMonitorFromPoint              = modUser32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW               = modUser32.NewProc("GetMonitorInfoW")
	procReleaseCapture                = modUser32.NewProc("ReleaseCapture")
	procCreatePopupMenu               = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW                   = modUser32.NewProc("AppendMenuW")
	procTrackPopupMenu                = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu                   = modUser32.NewProc("DestroyMenu")
	procMessageBoxW                   = modUser32.NewProc("MessageBoxW")
	procLoadCursorW                   = modUser32.NewProc("LoadCursorW")
	procLoadIconW                     = modUser32.NewProc("LoadIconW")
	procLoadImageW                    = modUser32.NewProc("LoadImageW")
	procCreateIconIndirect            = modUser32.NewProc("CreateIconIndirect")
	procDestroyIcon                   = modUser32.NewProc("DestroyIcon")
	procGetDC                         = modUser32.NewProc("GetDC")
	procReleaseDC                     = modUser32.NewProc("ReleaseDC")
	procGetSystemMetrics              = modUser32.NewProc("GetSystemMetrics")
	procBeginPaint                    = modUser32.NewProc("BeginPaint")
	procEndPaint                      = modUser32.NewProc("EndPaint")
	procGetClientRect                 = modUser32.NewProc("GetClientRect")
	procInvalidateRect                = modUser32.NewProc("InvalidateRect")
	procUpdateWindow                  = modUser32.NewProc("UpdateWindow")
	procDrawTextW                     = modUser32.NewProc("DrawTextW")
	procFillRect                      = modUser32.NewProc("FillRect")

	procGetModuleHandleW           = modKernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadId         = modKernel32.NewProc("GetCurrentThreadId")
	procGlobalLock                 = modKernel32.NewProc("GlobalLock")
	procGlobalUnlock               = modKernel32.NewProc("GlobalUnlock")
	procGlobalSize                 = modKernel32.NewProc("GlobalSize")
	procRtlMoveMemory              = modKernel32.NewProc("RtlMoveMemory")
	procCreateMutexW               = modKernel32.NewProc("CreateMutexW")
	procOpenProcess                = modKernel32.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = modKernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle                = modKernel32.NewProc("CloseHandle")

	procShellNotifyIconW = modShell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW    = modShell32.NewProc("ShellExecuteW")

	procOleInitialize   = modOle32.NewProc("OleInitialize")
	procOleUninitialize = modOle32.NewProc("OleUninitialize")

	procCreateDIBSection = modGdi32.NewProc("CreateDIBSection")
	procCreateBitmap     = modGdi32.NewProc("CreateBitmap")
	procDeleteObject     = modGdi32.NewProc("DeleteObject")
	procCreateSolidBrush = modGdi32.NewProc("CreateSolidBrush")
	procCreateFontW      = modGdi32.NewProc("CreateFontW")
	procSelectObject     = modGdi32.NewProc("SelectObject")
	// SetBkMode / SetTextColor live in gdi32.dll. Binding them to user32.dll
	// panics inside LazyProc.Find from verifyWndProc WM_PAINT and kills the
	// -H=windowsgui process (v3.1.17: openVerifyWindow → WM_PAINT first → exit).
	procSetBkMode    = modGdi32.NewProc("SetBkMode")
	procSetTextColor = modGdi32.NewProc("SetTextColor")

	procDwmSetWindowAttribute = modDwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsChild            = 0x40000000
	wsClipSiblings     = 0x04000000
	wsClipChildren     = 0x02000000
	wsVisible          = 0x10000000
	wsTabStop          = 0x00010000

	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExLayered    = 0x00080000
	wsExNoActivate = 0x08000000

	lwaAlpha = 0x00000002

	swHide       = 0
	swShowNormal = 1
	swShow       = 5
	swShowNA     = 8
	swRestore    = 9

	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010
	swpShowWind   = 0x0040

	hwndTop     = uintptr(0)
	hwndBottom  = uintptr(1)
	hwndTopmost = ^uintptr(0) // -1

	wmDestroy         = 0x0002
	wmMove            = 0x0003
	wmSize            = 0x0005
	wmSetFont         = 0x0030
	wmPaint           = 0x000F
	wmClose           = 0x0010
	wmEraseBkgnd      = 0x0014
	wmMouseActivate   = 0x0021
	wmNCLButtonDown   = 0x00A1
	wmCommand         = 0x0111
	wmTimer           = 0x0113
	wmLButtonUp       = 0x0202
	wmLButtonDblClk   = 0x0203
	wmRButtonUp       = 0x0205
	wmHotKey          = 0x0312
	wmAppTray         = 0x8000 + 1
	wmAppDispatch     = 0x8000 + 2
	wmAppHide         = 0x8000 + 3
	wmAppDragStart    = 0x8000 + 4
	wmAppOpenAuth     = 0x8000 + 5
	wmAppOpenURL      = 0x8000 + 6
	wmAppClipboard    = 0x8000 + 7
	wmAppSetHotkey    = 0x8000 + 8
	wmAppSetOpacity   = 0x8000 + 9
	wmAppNotify       = 0x8000 + 10
	wmAppVerifyLayout = 0x8000 + 11
	wmAppVerifyPos    = 0x8000 + 12
	wmAppVerifyShown  = 0x8000 + 13
	wmAppOpenWebPoB   = 0x8000 + 14
	wmAppWebPoBPush   = 0x8000 + 15

	htCaption = 2

	modControl   = 0x0002
	modNoRepeat  = 0x4000
	vkLButton    = 0x01
	vkControl    = 0x11
	vkEscape     = 0x1B
	vkC          = 0x43
	vkMenu       = 0x12
	vkLMenu      = 0xA4
	vkRMenu      = 0xA5
	scanLMenu    = 0x38
	vkD          = 0x44
	vkLControl   = 0xA2
	vkRControl   = 0xA3
	scanLControl = 0x1D
	scanC        = 0x2E
	scanD        = 0x20

	inputKeyboard     = 1
	keyeventfKeyUp    = 0x0002
	keyeventfScancode = 0x0008
	cfUnicodeText     = 13

	monitorDefaultToNearest = 2

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage  = 0x00000001
	nifIcon     = 0x00000002
	nifTip      = 0x00000004
	nifInfo     = 0x00000010
	niifInfo    = 0x00000001
	niifWarning = 0x00000002

	mfString       = 0x00000000
	mfSeparator    = 0x00000800
	tpmBottomAlign = 0x0020
	tpmRightButton = 0x0002

	processQueryLimitedInfo = 0x1000
	errorAlreadyExists      = 183

	smCXScreen = 0
	smCYScreen = 1

	dwmwaWindowCornerPreference = 33
	dwmwcpRound                 = 2

	maNoActivate     = 3
	transparent      = 1
	fwSemibold       = 600
	defaultCharset   = 1
	clearTypeQuality = 5

	dtWordBreak   = 0x00000010
	dtSingleLine  = 0x00000020
	dtEndEllipsis = 0x00008000
	dtNoprefix    = 0x00000800
	dtCenter      = 0x00000001
	dtVCenter     = 0x00000004
)

type point struct {
	X, Y int32
}

type rect struct {
	Left, Top, Right, Bottom int32
}

type paintStruct struct {
	Hdc         uintptr
	Erase       int32
	RcPaint     rect
	Restore     int32
	IncUpdate   int32
	RgbReserved [32]byte
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
}

type keybdInput struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

// inputUnion matches Windows 64-bit INPUT struct size (40 bytes).
type inputStruct struct {
	Type uint32
	_    uint32
	Ki   keybdInput
	_    [8]byte
}

type notifyIconDataW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

func utf16Ptr(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func copyUTF16(dst []uint16, s string) {
	u, _ := windows.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(dst)-1] = 0
	}
	copy(dst, u)
}

func enableDPIAwareness() {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (HANDLE)-4
	if procSetProcessDpiAwarenessContext.Find() == nil {
		procSetProcessDpiAwarenessContext.Call(^uintptr(3))
		return
	}
	if procSetProcessDPIAware.Find() == nil {
		procSetProcessDPIAware.Call()
	}
}

func acquireSingleInstanceMutex(name string) (uintptr, bool) {
	h, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(utf16Ptr(name))))
	if h == 0 {
		return 0, true
	}
	if errno, ok := err.(syscall.Errno); ok && errno == errorAlreadyExists {
		procCloseHandle.Call(h)
		return 0, false
	}
	return h, true
}

func showInfoBox(title, text string) {
	procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr(text))),
		uintptr(unsafe.Pointer(utf16Ptr(title))),
		0x00000040, // MB_ICONINFORMATION
	)
}

func openURLInBrowser(rawURL string) {
	procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("open"))),
		uintptr(unsafe.Pointer(utf16Ptr(rawURL))),
		0,
		0,
		swShowNormal,
	)
}

func applyRoundedCorners(hwnd uintptr) {
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	pref := uint32(dwmwcpRound)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&pref)), unsafe.Sizeof(pref))
}

func getWindowTitle(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func getWindowProcessExe(hwnd uintptr) string {
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return ""
	}
	hProc, _, _ := procOpenProcess.Call(processQueryLimitedInfo, 0, uintptr(pid))
	if hProc == 0 {
		return ""
	}
	defer procCloseHandle.Call(hProc)

	buf := make([]uint16, 512)
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageNameW.Call(hProc, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 || size == 0 {
		return ""
	}
	return strings.ToLower(filepath.Base(windows.UTF16ToString(buf[:size])))
}

func windowProcessID(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func foregroundBelongsTo(hwnd, owner uintptr) bool {
	if hwnd == 0 || owner == 0 {
		return false
	}
	if hwnd == owner {
		return true
	}
	if windowProcessID(hwnd) != 0 && windowProcessID(hwnd) == windowProcessID(owner) {
		return true
	}
	cur := hwnd
	for i := 0; i < 8 && cur != 0; i++ {
		parent, _, _ := procGetParent.Call(cur)
		if parent == 0 || parent == cur {
			break
		}
		if parent == owner {
			return true
		}
		cur = parent
	}
	return false
}

func isPoE2Window(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	cur := hwnd
	for i := 0; i < 6 && cur != 0; i++ {
		title := strings.ToLower(getWindowTitle(cur))
		for _, needle := range []string{"path of exile 2", "流亡黯道 2", "流亡黯道2", "流放之路 2", "流放之路2"} {
			if strings.Contains(title, needle) {
				return true
			}
		}
		exe := getWindowProcessExe(cur)
		if strings.Contains(exe, "pathofexile") {
			return true
		}
		parent, _, _ := procGetParent.Call(cur)
		if parent == 0 || parent == cur {
			break
		}
		cur = parent
	}
	return false
}

func isWindowValid(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindow.Call(hwnd)
	return r != 0
}

func isKeyDown(vk uintptr) bool {
	st, _, _ := procGetAsyncKeyState.Call(vk)
	return st&0x8000 != 0
}

func sendKey(vk, scan uint16, up bool) (uint32, error) {
	flags := uint32(keyeventfScancode)
	if up {
		flags |= keyeventfKeyUp
	}
	in := inputStruct{Type: inputKeyboard, Ki: keybdInput{WVk: vk, WScan: scan, DwFlags: flags}}
	n, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	if n == 0 {
		if err == nil {
			err = errors.New("SendInput returned 0")
		}
		return 0, err
	}
	return uint32(n), nil
}

// sendCtrlC waits for D to be released, then sends stepped Ctrl+C events that
// include hardware scan codes and short delays so PoE2's input loop can see them.
func sendCtrlC(triggerVK, triggerScan uint16) (sent uint32, ctrlHeld bool, dHeld bool, err error) {
	for i := 0; i < 9; i++ {
		if !isKeyDown(uintptr(triggerVK)) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	dHeld = isKeyDown(uintptr(triggerVK))
	ctrlHeld = isKeyDown(vkLControl) || isKeyDown(vkRControl) || isKeyDown(vkControl)

	add := func(vk, scan uint16, up bool) error {
		n, e := sendKey(vk, scan, up)
		if n == 0 {
			sent = 0
			return e
		}
		sent += n
		return nil
	}

	if dHeld {
		if err = add(triggerVK, triggerScan, true); err != nil {
			return 0, ctrlHeld, dHeld, err
		}
		time.Sleep(15 * time.Millisecond)
	}

	// Always press left Ctrl. Harmless if already held, and avoids a race if the
	// user releases Ctrl just as this runs.
	if err = add(vkLControl, scanLControl, false); err != nil {
		return 0, ctrlHeld, dHeld, err
	}
	time.Sleep(20 * time.Millisecond)

	if err = add(vkC, scanC, false); err != nil {
		return 0, ctrlHeld, dHeld, err
	}
	time.Sleep(35 * time.Millisecond)

	if err = add(vkC, scanC, true); err != nil {
		return 0, ctrlHeld, dHeld, err
	}
	time.Sleep(20 * time.Millisecond)

	if !ctrlHeld {
		if err = add(vkLControl, scanLControl, true); err != nil {
			return 0, ctrlHeld, dHeld, err
		}
	}
	return sent, ctrlHeld, dHeld, nil
}

func releaseLeftCtrlIfUp() {
	if !isKeyDown(vkLControl) {
		_, _ = sendKey(vkLControl, scanLControl, true)
	}
}

func getClipboardSeq() uint32 {
	r, _, _ := procGetClipboardSequenceNumber.Call()
	return uint32(r)
}

func readClipboardText() string {
	// Retry OpenClipboard briefly in case another app holds it momentarily
	opened := false
	for i := 0; i < 6; i++ {
		r, _, _ := procOpenClipboard.Call(0)
		if r != 0 {
			opened = true
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !opened {
		return ""
	}
	defer procCloseClipboard.Call()

	hData, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if hData == 0 {
		return ""
	}
	size, _, _ := procGlobalSize.Call(hData)
	if size < 2 {
		return ""
	}
	const maxClipboardBytes = 1 << 20 // 1 MiB safety cap
	if size > maxClipboardBytes {
		size = maxClipboardBytes
	}
	ptr, _, _ := procGlobalLock.Call(hData)
	if ptr == 0 {
		return ""
	}
	defer procGlobalUnlock.Call(hData)

	n := int(size / 2)
	buf := make([]uint16, n)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), ptr, uintptr(n*2))
	return windows.UTF16ToString(buf)
}

func computeOverlayPositionNearCursor(w, h int32) (int32, int32) {
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	hMon, _, _ := procMonitorFromPoint.Call(
		uintptr(uint32(pt.X))|(uintptr(uint32(pt.Y))<<32),
		monitorDefaultToNearest,
	)
	work := rect{Left: 0, Top: 0, Right: 1920, Bottom: 1040}
	if hMon != 0 {
		var mi monitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		r, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
		if r != 0 {
			work = mi.RcWork
		}
	} else {
		sw, _, _ := procGetSystemMetrics.Call(smCXScreen)
		sh, _, _ := procGetSystemMetrics.Call(smCYScreen)
		if sw > 0 && sh > 0 {
			work.Right = int32(sw)
			work.Bottom = int32(sh)
		}
	}

	x := pt.X + 26
	y := pt.Y - 40
	if x+w > work.Right-12 {
		x = pt.X - w - 26
	}
	if x < work.Left+12 {
		x = work.Left + 12
	}
	if x+w > work.Right-12 {
		x = work.Right - w - 12
	}
	if y+h > work.Bottom-12 {
		y = work.Bottom - h - 12
	}
	if y < work.Top+12 {
		y = work.Top + 12
	}
	return x, y
}

func centerWindowCoords(w, h int32) (int32, int32) {
	sw, _, _ := procGetSystemMetrics.Call(smCXScreen)
	sh, _, _ := procGetSystemMetrics.Call(smCYScreen)
	if sw == 0 || sh == 0 {
		return 200, 120
	}
	x := (int32(sw) - w) / 2
	y := (int32(sh) - h) / 2
	if x < 20 {
		x = 20
	}
	if y < 20 {
		y = 20
	}
	return x, y
}

func overlayDPI() int32 {
	if proc := modUser32.NewProc("GetDpiForSystem"); proc.Find() == nil {
		if dpi, _, _ := proc.Call(); dpi >= 96 {
			return int32(dpi)
		}
	}
	return 96
}

func overlayDPIForWindow(hwnd uintptr) int32 {
	if hwnd != 0 {
		if proc := modUser32.NewProc("GetDpiForWindow"); proc.Find() == nil {
			if dpi, _, _ := proc.Call(hwnd); dpi >= 96 {
				return int32(dpi)
			}
		}
	}
	return overlayDPI()
}

func scaleDIP(v, dpi int32) int32 {
	if dpi <= 0 {
		dpi = 96
	}
	return (v*dpi + 48) / 96
}

func fitOverlaySize(w, h int32) (int32, int32) {
	return fitOverlaySizeDPI(w, h, overlayDPI())
}

func fitOverlaySizeDPI(w, h, dpi int32) (int32, int32) {
	w = scaleDIP(w, dpi)
	h = scaleDIP(h, dpi)
	var work rect
	const spiGetWorkArea = 0x0030
	ok, _, _ := modUser32.NewProc("SystemParametersInfoW").Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&work)), 0)
	sw := work.Right - work.Left
	sh := work.Bottom - work.Top
	if ok == 0 || sw <= 0 || sh <= 0 {
		mw, _, _ := procGetSystemMetrics.Call(smCXScreen)
		mh, _, _ := procGetSystemMetrics.Call(smCYScreen)
		sw, sh = int32(mw), int32(mh)
	}
	margin := scaleDIP(28, dpi)
	if sw > 0 {
		maxW := sw - margin
		if maxW > 320 && w > maxW {
			w = maxW
		}
	}
	if sh > 0 {
		maxH := sh - margin
		if maxH > 360 && h > maxH {
			h = maxH
		}
	}
	return w, h
}

func sendCtrlAltC(triggerVK, triggerScan uint16) (sent uint32, ctrlHeld bool, dHeld bool, err error) {
	for i := 0; i < 9; i++ {
		if !isKeyDown(uintptr(triggerVK)) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	dHeld = isKeyDown(uintptr(triggerVK))
	ctrlHeld = isKeyDown(vkLControl) || isKeyDown(vkRControl) || isKeyDown(vkControl)
	altHeld := isKeyDown(vkLMenu) || isKeyDown(vkRMenu) || isKeyDown(vkMenu)

	add := func(vk, scan uint16, up bool) error {
		n, e := sendKey(vk, scan, up)
		if n == 0 {
			sent = 0
			return e
		}
		sent += n
		return nil
	}

	if dHeld {
		if err = add(triggerVK, triggerScan, true); err != nil {
			return 0, ctrlHeld, dHeld, err
		}
		time.Sleep(15 * time.Millisecond)
	}

	if err = add(vkLControl, scanLControl, false); err != nil {
		return 0, ctrlHeld, dHeld, err
	}
	time.Sleep(15 * time.Millisecond)
	if err = add(vkLMenu, scanLMenu, false); err != nil {
		_, _ = sendKey(vkLControl, scanLControl, true)
		return 0, ctrlHeld, dHeld, err
	}
	time.Sleep(20 * time.Millisecond)
	if err = add(vkC, scanC, false); err != nil {
		_, _ = sendKey(vkLMenu, scanLMenu, true)
		return 0, ctrlHeld, dHeld, err
	}
	time.Sleep(35 * time.Millisecond)
	if err = add(vkC, scanC, true); err != nil {
		_, _ = sendKey(vkLMenu, scanLMenu, true)
		return 0, ctrlHeld, dHeld, err
	}
	time.Sleep(15 * time.Millisecond)
	if !altHeld {
		if err = add(vkLMenu, scanLMenu, true); err != nil {
			return 0, ctrlHeld, dHeld, err
		}
	}
	time.Sleep(15 * time.Millisecond)
	if !ctrlHeld {
		if err = add(vkLControl, scanLControl, true); err != nil {
			return 0, ctrlHeld, dHeld, err
		}
	}
	return sent, ctrlHeld, dHeld, nil
}

func releaseLeftAltIfUp() {
	if !isKeyDown(vkLMenu) {
		_, _ = sendKey(vkLMenu, scanLMenu, true)
	}
}
