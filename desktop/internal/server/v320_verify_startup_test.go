package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV320VerifyEmbedDoesNotResizeHostDuringNestedLoop(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)

	if !strings.Contains(src, "verifyEmbedBusy") {
		t.Fatal("must track verify WebView2 Embed() with verifyEmbedBusy")
	}

	embed := extractFunc(src, "func (a *desktopApp) ensureVerifyWebView()")
	if embed == "" {
		t.Fatal("missing ensureVerifyWebView")
	}
	busyAssign := strings.Index(embed, "a.verifyEmbedBusy = true")
	embedCall := strings.Index(embed, "wv.Embed(a.verifyWebHost)")
	busyClear := strings.Index(embed, "a.verifyEmbedBusy = false")
	if busyAssign < 0 || embedCall < 0 || busyClear < 0 {
		t.Fatal("ensureVerifyWebView must set verifyEmbedBusy around wv.Embed(verifyWebHost)")
	}
	if !(busyAssign < embedCall && embedCall < busyClear) {
		t.Error("verifyEmbedBusy must be true for the whole nested Embed() GetMessage loop")
	}
	if !strings.Contains(embed, "embed already in progress") {
		t.Error("ensureVerifyWebView must refuse re-entrant Embed while the nested loop is running")
	}

	wnd := extractFunc(src, "func verifyWndProc(")
	if wnd == "" {
		t.Fatal("missing verifyWndProc")
	}
	sizeCase := wnd
	if i := strings.Index(wnd, "case wmSize:"); i >= 0 {
		sizeCase = wnd[i:]
		if j := strings.Index(sizeCase[len("case wmSize:"):], "case "); j >= 0 {
			sizeCase = sizeCase[:len("case wmSize:")+j]
		}
	}
	if !strings.Contains(sizeCase, "verifyEmbedBusy") {
		t.Error("WM_SIZE must not layout/SetWindowPos the WebView2 host while Embed() is in its nested loop")
	}
	if !strings.Contains(sizeCase, "return 0") {
		t.Error("WM_SIZE during embed must return without calling layoutVerifyWindow")
	}

	layout := extractFunc(src, "func (a *desktopApp) layoutVerifyWindow()")
	if layout == "" {
		t.Fatal("missing layoutVerifyWindow")
	}
	if !strings.Contains(layout, "verifyEmbedBusy") {
		t.Error("layoutVerifyWindow must not SetWindowPos(verifyWebHost) while Embed() is attaching the controller")
	}
	busyRet := strings.Index(layout, "verifyEmbedBusy")
	btnPos := strings.Index(layout, "a.verifyRefreshBtn")
	hostPos := strings.Index(layout, "a.verifyWebHost")
	invalidate := strings.Index(layout, "procInvalidateRect")
	if busyRet < 0 || btnPos < 0 || hostPos < 0 || invalidate < 0 || !(busyRet < btnPos && busyRet < hostPos && busyRet < invalidate) {
		t.Error("verifyEmbedBusy must abort layout before any SetWindowPos or InvalidateRect")
	}

	paintCase := extractSwitchCase(wnd, "case wmPaint:")
	if paintCase == "" {
		t.Fatal("verifyWndProc missing WM_PAINT")
	}
	if !strings.Contains(paintCase, "verifyEmbedBusy") {
		t.Error("WM_PAINT must not run custom GDI toolbar paint during Embed() (v3.1.13 used DefWindowProc)")
	}
	moveCase := extractSwitchCase(wnd, "case wmMove:")
	if moveCase == "" || !strings.Contains(moveCase, "verifyEmbedBusy") {
		t.Error("WM_MOVE must not NotifyParentWindowPositionChanged during Embed()")
	}

	reload := extractFunc(src, "func (a *desktopApp) reloadVerifyCurrentPage()")
	if reload == "" {
		t.Fatal("missing reloadVerifyCurrentPage")
	}
	if strings.Contains(reload, "Navigate(") {
		t.Error("refresh must still reload the current page, not Navigate to a hardcoded URL")
	}
	if !strings.Contains(src, "🔄 重新整理") || !strings.Contains(src, "重新整理目前頁面以觸發 Cloudflare 驗證") {
		t.Error("visible Traditional Chinese refresh chrome must remain")
	}
}

func TestV320OverlayAppearsBeforeVerifyRestore(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	run := extractFunc(src, "func runDesktopApp()")
	if run == "" {
		t.Fatal("missing runDesktopApp")
	}
	show := strings.Index(run, "app.showOverlayAt(")
	tray := strings.Index(run, "app.addTrayIcon()")
	restore := strings.Index(run, "app.restoreVerifySession()")
	if show < 0 || tray < 0 || restore < 0 {
		t.Fatal("runDesktopApp must still show the overlay, add the tray icon, and restore the verify session")
	}
	if !(tray < restore && show < restore) {
		t.Error("restoreVerifySession must run after tray + overlay show; if Embed blocks, the app must not look stuck on the verify window")
	}
	initOverlay := strings.Index(run, "app.initOverlayWindow()")
	if initOverlay < 0 || initOverlay > restore {
		t.Error("overlay WebView2 must still be created before verify-session restore")
	}
}

func TestV320OverlayHotkeyOpacityDoNotFallThroughToClipboard(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	wnd := extractFunc(src, "func overlayWndProc(")
	if wnd == "" {
		t.Fatal("missing overlayWndProc")
	}
	hotkey := extractSwitchCase(wnd, "case wmAppSetHotkey:")
	opacity := extractSwitchCase(wnd, "case wmAppSetOpacity:")
	if hotkey == "" || opacity == "" {
		t.Fatal("overlayWndProc must handle wmAppSetHotkey and wmAppSetOpacity")
	}
	if !strings.Contains(hotkey, "return 0") {
		t.Error("wmAppSetHotkey must return; fall-through applied opacity and checked the clipboard")
	}
	if strings.Contains(hotkey, "applyOpacity") || strings.Contains(hotkey, "checkCurrentClipboard") {
		t.Error("wmAppSetHotkey must not fall through into opacity or clipboard handling")
	}
	if !strings.Contains(opacity, "return 0") {
		t.Error("wmAppSetOpacity must return; fall-through checked the clipboard")
	}
	if strings.Contains(opacity, "checkCurrentClipboard") {
		t.Error("wmAppSetOpacity must not fall through into clipboard handling")
	}
}

func TestV320DoesNotShipPR6CookieDeletion(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, bad := range []string{"DeleteCookies", "deleteCookie", "Cookie.Delete", "ClearanceDrop"} {
		if strings.Contains(src, bad) {
			t.Errorf("PR #6 cookie deletion leaked into this branch: %s", bad)
		}
	}
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
		if strings.Contains(src, bad) {
			t.Errorf("forbidden name %q", bad)
		}
	}
}

func extractSwitchCase(src, caseLabel string) string {
	i := strings.Index(src, caseLabel)
	if i < 0 {
		return ""
	}
	rest := src[i:]
	for _, next := range []string{"\n\tcase ", "\n\tdefault"} {
		if j := strings.Index(rest[len(caseLabel):], next); j >= 0 {
			return rest[:len(caseLabel)+j]
		}
	}
	return rest
}
