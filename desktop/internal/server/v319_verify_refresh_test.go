package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV319VerifyRefreshButtonPolicy(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)

	if !strings.Contains(src, `"BUTTON"`) {
		t.Error("verify window must create a native BUTTON, not only a hidden shortcut")
	}
	if !strings.Contains(src, "🔄 重新整理") {
		t.Error("refresh control must be a visible Traditional Chinese 重新整理 button")
	}
	if strings.Contains(src, `"刷新"`) {
		t.Error("desktop UI text stays Traditional Chinese; do not label the button 刷新")
	}
	if !strings.Contains(src, "重新整理目前頁面以觸發 Cloudflare 驗證") {
		t.Error("toolbar must tell the user that reloading the current page can trigger Cloudflare")
	}
	if !strings.Contains(src, "idVerifyRefresh") {
		t.Error("verify window must handle a dedicated refresh control id")
	}

	chrome := extractFunc(src, "func (a *desktopApp) ensureVerifyChrome()")
	if chrome == "" {
		t.Fatal("missing ensureVerifyChrome")
	}
	if !strings.Contains(chrome, `"BUTTON"`) || !strings.Contains(chrome, "🔄 重新整理") {
		t.Error("ensureVerifyChrome must create the visible 重新整理 button")
	}

	reload := extractFunc(src, "func (a *desktopApp) reloadVerifyCurrentPage()")
	if reload == "" {
		t.Fatal("missing reloadVerifyCurrentPage")
	}
	if !strings.Contains(reload, "reloadWebView2") && !strings.Contains(reload, "location.reload") {
		t.Error("refresh must reload the current document (ICoreWebView2.Reload or location.reload)")
	}
	if strings.Contains(reload, "Navigate(") {
		t.Error("refresh must reload the current page, not Navigate to a hardcoded URL")
	}
	if strings.Contains(reload, "__poe2pcFetch") || strings.Contains(reload, "probeVerifySession") {
		t.Error("refresh must not only retry a background API request")
	}
	for _, bad := range []string{"DeleteCookies", "deleteCookie", "Cookie.Delete", "ClearanceDrop", "cf_clearance=", "__cf_bm="} {
		if strings.Contains(reload, bad) {
			t.Errorf("reload must not clear cookies (%s)", bad)
		}
	}

	comReload := extractFunc(src, "func reloadWebView2(wv *edge.Chromium) bool")
	if comReload == "" {
		t.Fatal("missing reloadWebView2")
	}
	if !strings.Contains(comReload, "reloadSlot") {
		t.Error("reloadWebView2 must call ICoreWebView2.Reload so Cloudflare can show its interstitial")
	}

	open := extractFunc(src, "func (a *desktopApp) openVerifyWindow()")
	if open == "" {
		t.Fatal("missing openVerifyWindow")
	}
	if strings.Contains(open, "reloadVerifyCurrentPage") || strings.Contains(open, "location.reload") {
		t.Error("opening the verify window must not auto-reload; the user clicks 重新整理")
	}

	nav := extractCallback(src, "NavigationCompletedCallback")
	if strings.Contains(nav, "reloadVerifyCurrentPage") || strings.Contains(nav, "location.reload") {
		t.Error("NavigationCompleted must not auto-reload the page")
	}

	wnd := extractFunc(src, "func verifyWndProc(")
	if wnd == "" {
		t.Fatal("missing verifyWndProc")
	}
	if !strings.Contains(wnd, "idVerifyRefresh") || !strings.Contains(wnd, "reloadVerifyCurrentPage") {
		t.Error("verifyWndProc must wire the refresh button click to reloadVerifyCurrentPage")
	}

	embed := extractFunc(src, "func (a *desktopApp) ensureVerifyWebView()")
	if embed == "" {
		t.Fatal("missing ensureVerifyWebView")
	}
	if !strings.Contains(embed, "ensureVerifyChrome") {
		t.Error("verify WebView2 setup must create the toolbar chrome")
	}
	if !strings.Contains(embed, "a.verifyWebHost") {
		t.Error("WebView2 must embed below the toolbar so the refresh button stays visible on a Cloudflare page")
	}
}

func TestV319VerifyRefreshDoesNotKeepPR6CookieDeletion(t *testing.T) {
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
}
