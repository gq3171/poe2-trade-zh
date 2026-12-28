package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestV321ChineseChallengeNotSuccess(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	script := extractVerifyBridgeInitScript(src)
	if script == "" {
		t.Fatal("could not extract verifyBridgeInitScript")
	}

	for _, needle := range []string{
		"正在进行安全验证",
		"正在進行安全驗證",
		"请验证您是真人",
		"請驗證您是真人",
		"请稍候",
		"請稍候",
		"cf-turnstile",
	} {
		if !strings.Contains(script, needle) {
			t.Errorf("PAGE_CHALLENGE_RE / detector missing %q", needle)
		}
	}

	looks := extractJSFunc(script, "function pageLooksChallenged()")
	if looks == "" {
		t.Fatal("missing pageLooksChallenged")
	}
	if strings.Contains(looks, ".innerText") {
		t.Error("pageLooksChallenged must not read innerText; that forces layout and can hang the UI thread on a mutating Cloudflare page")
	}
	if !strings.Contains(looks, "innerHTML") && !strings.Contains(looks, "textContent") {
		t.Error("pageLooksChallenged should scan innerHTML/textContent (including localized Cloudflare copy)")
	}

	inject := extractJSFunc(script, "function injectBanner()")
	if inject == "" {
		t.Fatal("missing injectBanner")
	}
	challengedIdx := strings.Index(inject, "pageLooksChallenged")
	successKeep := strings.Index(inject, "__poe2pcBannerState === 'success'")
	if challengedIdx < 0 {
		t.Fatal("injectBanner must inspect pageLooksChallenged")
	}
	if successKeep >= 0 && successKeep < challengedIdx {
		t.Error("injectBanner must not keep a leftover success banner before checking whether the visible page is a challenge")
	}
	if strings.Contains(inject, "setVerifyBanner('success')") {
		t.Error("injectBanner must not claim success")
	}

	probe := extractJSFunc(script, "window.__poe2pcProbe = async function()")
	if probe == "" {
		t.Fatal("missing __poe2pcProbe")
	}
	firstCheck := strings.Index(probe, "pageLooksChallenged()")
	fetchIdx := strings.Index(probe, "/api/trade2/data/leagues")
	successIdx := strings.Index(probe, "setVerifyBanner('success')")
	if firstCheck < 0 || fetchIdx < 0 || !(firstCheck < fetchIdx) {
		t.Error("probe must refuse a challenge page before fetching leagues")
	}
	// Second pageLooksChallenged after the fetch: leagues GET 200 is not enough.
	if strings.Count(probe, "pageLooksChallenged()") < 2 {
		t.Error("probe must re-check the visible page after the leagues GET (200 can accompany a CF interstitial)")
	}
	if successIdx >= 0 && firstCheck >= 0 && successIdx < firstCheck {
		t.Error("probe must not set success before the challenge-page check")
	}

	watch := extractJSFunc(script, "function watchChallengeClear()")
	if watch == "" {
		t.Fatal("missing watchChallengeClear")
	}
	if !strings.Contains(watch, "setTimeout") {
		t.Error("MutationObserver must debounce; running pageLooksChallenged on every CF DOM mutation hangs the UI")
	}
	if strings.Contains(watch, "characterData: true") {
		t.Error("do not observe characterData on the whole challenge document")
	}
}

func TestV321VerifyWindowShowDoesNotHangUIThread(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	win32, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "win32_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	win32Src := string(win32)

	for _, needle := range []string{"wmAppVerifyLayout", "wmAppVerifyPos", "wmAppVerifyShown"} {
		if !strings.Contains(src, needle) || !strings.Contains(win32Src, needle) {
			t.Errorf("missing deferred verify message %s", needle)
		}
	}

	wnd := extractFunc(src, "func verifyWndProc(")
	if wnd == "" {
		t.Fatal("missing verifyWndProc")
	}
	sizeCase := extractSwitchCase(wnd, "case wmSize:")
	if sizeCase == "" {
		t.Fatal("missing WM_SIZE")
	}
	if strings.Contains(sizeCase, "layoutVerifyWindow") || strings.Contains(sizeCase, "Resize()") || strings.Contains(sizeCase, "SetWindowPos") {
		t.Error("WM_SIZE must not layout/Resize/SetWindowPos the WebView2 host (nested COM hang)")
	}
	if !strings.Contains(sizeCase, "scheduleVerifyLayout") || !strings.Contains(sizeCase, "verifyEmbedBusy") {
		t.Error("WM_SIZE must post layout and still bail during Embed()")
	}

	moveCase := extractSwitchCase(wnd, "case wmMove:")
	if moveCase == "" {
		t.Fatal("missing WM_MOVE")
	}
	if strings.Contains(moveCase, "NotifyParentWindowPositionChanged") {
		t.Error("WM_MOVE must not call NotifyParentWindowPositionChanged inline")
	}
	if !strings.Contains(moveCase, "scheduleVerifyPosNotify") || !strings.Contains(moveCase, "verifyEmbedBusy") {
		t.Error("WM_MOVE must post position notify and still bail during Embed()")
	}

	present := extractFunc(src, "func (a *desktopApp) presentVerifyWindow()")
	if present == "" {
		t.Fatal("missing presentVerifyWindow")
	}
	if strings.Contains(present, "layoutVerifyWindow") || strings.Contains(present, "Resize()") {
		t.Error("presentVerifyWindow must not layout/Resize inside SetWindowPos")
	}
	if strings.Contains(present, "verifyWV.Show") || strings.Contains(present, "a.verifyWV.Show") {
		t.Error("presentVerifyWindow must not Show() the WebView2 controller from inside the show/SetWindowPos path")
	}
	if !strings.Contains(present, "wmAppVerifyShown") {
		t.Error("presentVerifyWindow must post wmAppVerifyShown so the UI thread stays responsive")
	}
	if !strings.Contains(present, "UpdateWindow") {
		t.Error("presentVerifyWindow must paint the native 重新整理 chrome before WebView2 Show/Resize")
	}

	finish := extractFunc(src, "func (a *desktopApp) finishPresentVerifyWindow()")
	if finish == "" {
		t.Fatal("missing finishPresentVerifyWindow")
	}
	if !strings.Contains(finish, "layoutVerifyWindow") || !strings.Contains(finish, "probeVerifySession") {
		t.Error("finishPresentVerifyWindow should layout then re-probe so a leftover success banner cannot stick")
	}

	probeGo := extractFunc(src, "func (a *desktopApp) probeVerifySession()")
	if probeGo == "" {
		t.Fatal("missing probeVerifySession")
	}
	if !strings.Contains(probeGo, "void (window.__poe2pcProbe") {
		t.Error("probe Eval must void the async call so ExecuteScript does not wait on a hung leagues fetch")
	}

	fetchGo := extractFunc(src, "func (a *desktopApp) executeViaVerifyWebViewWithHeaders")
	if fetchGo == "" {
		t.Fatal("missing executeViaVerifyWebViewWithHeaders")
	}
	if !strings.Contains(fetchGo, "void (window.__poe2pcFetch") {
		t.Error("webview fetch Eval must void the Promise so a stalled Cloudflare fetch cannot freeze the UI thread")
	}

	embed := extractFunc(src, "func (a *desktopApp) ensureVerifyWebView()")
	if embed == "" {
		t.Fatal("missing ensureVerifyWebView")
	}
	if !strings.Contains(embed, "a.verifyEmbedBusy = true") || !strings.Contains(embed, "wv.Embed(a.verifyWebHost)") {
		t.Error("must keep the v3.1.14 Embed hang guard")
	}

	reload := extractFunc(src, "func (a *desktopApp) reloadVerifyCurrentPage()")
	if reload == "" {
		t.Fatal("missing reloadVerifyCurrentPage")
	}
	if strings.Contains(reload, "Navigate(") {
		t.Error("refresh must still reload the current page, not Navigate")
	}
	for _, bad := range []string{"DeleteCookies", "deleteCookie", "Cookie.Delete", "ClearanceDrop"} {
		if strings.Contains(src, bad) {
			t.Errorf("must not delete cookies (%s)", bad)
		}
	}
	if !strings.Contains(src, "🔄 重新整理") || !strings.Contains(src, "重新整理目前頁面以觸發 Cloudflare 驗證") {
		t.Error("refresh button and hint must remain visible Traditional Chinese chrome")
	}
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
		if strings.Contains(src, bad) {
			t.Errorf("forbidden name %q", bad)
		}
	}
}

func TestV321ChineseChallengeBannerLogic(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	rootDir := filepath.Join("..", "..")
	cmd := exec.Command("node", filepath.Join(rootDir, "tests", "verify_v318_success_banner.mjs"))
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("verify_v318_success_banner.mjs failed: %v", err)
	}
	if !strings.Contains(string(out), "PASS simplified-chinese-challenge-no-false-success") {
		t.Error("missing Simplified Chinese challenge case")
	}
	if !strings.Contains(string(out), "PASS leftover-success-overridden-by-chinese-challenge") {
		t.Error("missing leftover-success override case")
	}
	if !strings.Contains(string(out), "PASS no-innerText-layout-force") {
		t.Error("missing innerText hang-guard case")
	}
}
