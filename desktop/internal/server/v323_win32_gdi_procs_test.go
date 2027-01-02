package server

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Expected DLL for every LazyDLL.NewProc name in win32_windows.go.
// SetBkMode / SetTextColor MUST be gdi32.dll: binding them to user32.dll
// panics in LazyProc.Find from verifyWndProc WM_PAINT and kills -H=windowsgui
// (v3.1.17 debug.log: openVerifyWindow begin → WM_PAINT first → process exit).
var win32ProcDLL = map[string]string{
	"SetProcessDpiAwarenessContext": "user32.dll",
	"SetProcessDPIAware":            "user32.dll",
	"RegisterClassExW":              "user32.dll",
	"CreateWindowExW":               "user32.dll",
	"DefWindowProcW":                "user32.dll",
	"DestroyWindow":                 "user32.dll",
	"ShowWindow":                    "user32.dll",
	"SetWindowPos":                  "user32.dll",
	"GetWindowRect":                 "user32.dll",
	"SetLayeredWindowAttributes":    "user32.dll",
	"GetMessageW":                   "user32.dll",
	"TranslateMessage":              "user32.dll",
	"DispatchMessageW":              "user32.dll",
	"PostMessageW":                  "user32.dll",
	"SendMessageW":                  "user32.dll",
	"PostQuitMessage":               "user32.dll",
	"SetTimer":                      "user32.dll",
	"KillTimer":                     "user32.dll",
	"RegisterHotKey":                "user32.dll",
	"UnregisterHotKey":              "user32.dll",
	"GetForegroundWindow":           "user32.dll",
	"GetParent":                     "user32.dll",
	"IsWindow":                      "user32.dll",
	"IsIconic":                      "user32.dll",
	"SetForegroundWindow":           "user32.dll",
	"BringWindowToTop":              "user32.dll",
	"GetWindowTextW":                "user32.dll",
	"GetWindowThreadProcessId":      "user32.dll",
	"SendInput":                     "user32.dll",
	"GetClipboardSequenceNumber":    "user32.dll",
	"OpenClipboard":                 "user32.dll",
	"CloseClipboard":                "user32.dll",
	"GetClipboardData":              "user32.dll",
	"GetCursorPos":                  "user32.dll",
	"GetAsyncKeyState":              "user32.dll",
	"MonitorFromPoint":              "user32.dll",
	"GetMonitorInfoW":               "user32.dll",
	"ReleaseCapture":                "user32.dll",
	"CreatePopupMenu":               "user32.dll",
	"AppendMenuW":                   "user32.dll",
	"TrackPopupMenu":                "user32.dll",
	"DestroyMenu":                   "user32.dll",
	"MessageBoxW":                   "user32.dll",
	"LoadCursorW":                   "user32.dll",
	"LoadIconW":                     "user32.dll",
	"LoadImageW":                    "user32.dll",
	"CreateIconIndirect":            "user32.dll",
	"DestroyIcon":                   "user32.dll",
	"GetDC":                         "user32.dll",
	"ReleaseDC":                     "user32.dll",
	"GetSystemMetrics":              "user32.dll",
	"BeginPaint":                    "user32.dll",
	"EndPaint":                      "user32.dll",
	"GetClientRect":                 "user32.dll",
	"InvalidateRect":                "user32.dll",
	"UpdateWindow":                  "user32.dll",
	"DrawTextW":                     "user32.dll",
	"FillRect":                      "user32.dll",
	"GetDpiForSystem":               "user32.dll",
	"GetDpiForWindow":               "user32.dll",
	"SystemParametersInfoW":         "user32.dll",

	"GetModuleHandleW":           "kernel32.dll",
	"GetCurrentThreadId":         "kernel32.dll",
	"GlobalLock":                 "kernel32.dll",
	"GlobalUnlock":               "kernel32.dll",
	"GlobalSize":                 "kernel32.dll",
	"RtlMoveMemory":              "kernel32.dll",
	"CreateMutexW":               "kernel32.dll",
	"OpenProcess":                "kernel32.dll",
	"QueryFullProcessImageNameW": "kernel32.dll",
	"CloseHandle":                "kernel32.dll",

	"Shell_NotifyIconW": "shell32.dll",
	"ShellExecuteW":     "shell32.dll",

	"OleInitialize":   "ole32.dll",
	"OleUninitialize": "ole32.dll",

	"CreateDIBSection": "gdi32.dll",
	"CreateBitmap":     "gdi32.dll",
	"DeleteObject":     "gdi32.dll",
	"CreateSolidBrush": "gdi32.dll",
	"CreateFontW":      "gdi32.dll",
	"SelectObject":     "gdi32.dll",
	"SetBkMode":        "gdi32.dll",
	"SetTextColor":     "gdi32.dll",

	"DwmSetWindowAttribute": "dwmapi.dll",
}

var win32ModDLL = map[string]string{
	"modUser32":   "user32.dll",
	"modKernel32": "kernel32.dll",
	"modShell32":  "shell32.dll",
	"modOle32":    "ole32.dll",
	"modGdi32":    "gdi32.dll",
	"modDwmapi":   "dwmapi.dll",
}

var win32NewProcRe = regexp.MustCompile(`(\w+)\.NewProc\("([^"]+)"\)`)

func TestWin32NewProcBoundToCorrectDLL(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "win32_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)

	seen := map[string]string{}
	for _, m := range win32NewProcRe.FindAllStringSubmatch(src, -1) {
		mod, proc := m[1], m[2]
		dll, ok := win32ModDLL[mod]
		if !ok {
			t.Errorf("unknown LazyDLL %s.NewProc(%q); add it to win32ModDLL", mod, proc)
			continue
		}
		want, ok := win32ProcDLL[proc]
		if !ok {
			t.Errorf("unclassified NewProc %q on %s (%s); add it to win32ProcDLL", proc, mod, dll)
			continue
		}
		if dll != want {
			t.Errorf("%s bound to %s via %s; want %s (wrong DLL panics LazyProc.Find in a wndproc and kills -H=windowsgui)", proc, dll, mod, want)
		}
		if prev, dup := seen[proc]; dup && prev != dll {
			t.Errorf("%s bound to both %s and %s", proc, prev, dll)
		}
		seen[proc] = dll
	}

	for _, proc := range []string{"SetBkMode", "SetTextColor"} {
		if seen[proc] != "gdi32.dll" {
			t.Errorf("%s must be modGdi32.NewProc (gdi32.dll); got %q — user32.dll binding is the v3.1.17 WM_PAINT crash", proc, seen[proc])
		}
		if strings.Contains(src, `modUser32.NewProc("`+proc+`")`) {
			t.Errorf("%s still bound through modUser32", proc)
		}
	}
	if !strings.Contains(src, `modGdi32.NewProc("SetBkMode")`) || !strings.Contains(src, `modGdi32.NewProc("SetTextColor")`) {
		t.Error("SetBkMode and SetTextColor must be created with modGdi32.NewProc")
	}
	if len(seen) < len(win32ProcDLL) {
		for proc := range win32ProcDLL {
			if _, ok := seen[proc]; !ok {
				t.Errorf("win32ProcDLL lists %q but win32_windows.go has no NewProc for it", proc)
			}
		}
	}
}

func TestVerifyWndProcLogsPaintPanics(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	wnd := extractFunc(src, "func verifyWndProc(")
	if wnd == "" {
		t.Fatal("missing verifyWndProc")
	}
	if !strings.Contains(wnd, "recover()") || !strings.Contains(wnd, "verifyWndProc panic") {
		t.Error("verifyWndProc must debugLog a recover() so a GDI/COM panic in WM_PAINT is not a silent -H=windowsgui exit")
	}
	paint := extractFunc(src, "func (a *desktopApp) paintVerifyToolbar(")
	if paint == "" {
		t.Fatal("missing paintVerifyToolbar")
	}
	if !strings.Contains(paint, "procSetBkMode") || !strings.Contains(paint, "procSetTextColor") {
		t.Error("paintVerifyToolbar still needs SetBkMode/SetTextColor (now from gdi32)")
	}
}
