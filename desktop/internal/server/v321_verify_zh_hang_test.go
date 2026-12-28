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
		"cf-turnstile",
		"_cf_chl_opt",
		"challenge-platform",
		"collectVisibleText",
	} {
		if !strings.Contains(script, needle) {
			t.Errorf("PAGE_CHALLENGE_RE / detector missing %q", needle)
		}
	}

	pageRe := extractConstAssign(script, "const PAGE_CHALLENGE_RE")
	if pageRe == "" {
		t.Fatal("missing PAGE_CHALLENGE_RE")
	}
	for _, broad := range []string{"请稍候", "請稍候"} {
		if strings.Contains(pageRe, broad) {
			t.Errorf("PAGE_CHALLENGE_RE must not match bare %q (false positive on normal trade pages)", broad)
		}
	}
	if strings.Contains(pageRe, "cdn-cgi/challenge") && !strings.Contains(pageRe, "challenge-platform/h/") {
		t.Error("PAGE_CHALLENGE_RE must not match every /cdn-cgi/challenge-platform URL (jsd/main.js is not a challenge)")
	}
	cfSel := extractConstAssign(script, "const CF_SEL")
	if cfSel == "" {
		t.Fatal("missing CF_SEL")
	}
	for _, broad := range []string{`iframe[src*="cdn-cgi"]`, `script[src*="cdn-cgi"]`} {
		if strings.Contains(cfSel, broad) {
			t.Errorf("CF_SEL %q matches ordinary Cloudflare scripts (email-decode, rum, jsd/main.js)", broad)
		}
	}
	for _, need := range []string{`iframe[src*="challenge-platform/h/"]`, `iframe[src*="orchestrate/chl_page"]`, `script[src*="challenge-platform/h/"]`, `script[src*="orchestrate/chl_page"]`} {
		if !strings.Contains(cfSel, need) {
			t.Errorf("CF_SEL missing challenge-only selector %q", need)
		}
	}

	looks := extractJSFunc(script, "function pageLooksChallenged()")
	if looks == "" {
		t.Fatal("missing pageLooksChallenged")
	}
	if strings.Contains(looks, ".innerText") {
		t.Error("pageLooksChallenged must not read innerText; that forces layout and can hang the UI thread on a mutating Cloudflare page")
	}
	if strings.Contains(looks, "innerHTML.slice") || strings.Contains(looks, "textContent).slice") || strings.Contains(looks, "textContent.slice") {
		t.Error("do not slice innerHTML/textContent from the start; <script> fills the prefix and drops Chinese challenge copy")
	}
	if !strings.Contains(looks, "collectVisibleText") {
		t.Error("pageLooksChallenged must walk visible text nodes, skipping script/style")
	}
	if !strings.Contains(looks, "_cf_chl_opt") {
		t.Error("pageLooksChallenged must detect window._cf_chl_opt")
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
	for _, name := range []string{
		"PASS script-prefix-truncation-still-chinese-challenge",
		"PASS cdn-cgi-challenge-platform-iframe",
		"PASS cf-chl-opt-marker",
		"PASS please-wait-on-normal-page-not-challenge",
		"PASS cdn-cgi-email-decode-not-challenge",
		"PASS cdn-cgi-rum-not-challenge",
		"PASS cdn-cgi-jsd-main-not-challenge",
		"PASS cdn-cgi-challenge-platform-chl-page-still-challenge",
	} {
		if !strings.Contains(string(out), name) {
			t.Errorf("missing %s", name)
		}
	}
}

func TestV322PostOpenHangGuards(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)

	post := extractFunc(src, "func (a *desktopApp) postVerifyMsg(")
	if post == "" {
		t.Fatal("missing postVerifyMsg")
	}
	if !strings.Contains(post, "r == 0") && !strings.Contains(post, "r==0") {
		t.Error("postVerifyMsg must check PostMessageW return value")
	}
	if !strings.Contains(post, "*flag = false") {
		t.Error("failed PostMessage must reset verifyLayoutPosted / verifyPosPosted / verifyShowPosted")
	}

	shown := extractSwitchCase(extractFunc(src, "func verifyWndProc("), "case wmAppVerifyShown:")
	if shown == "" {
		t.Fatal("missing wmAppVerifyShown")
	}
	if !strings.Contains(shown, "verifyShowPending") {
		t.Error("wmAppVerifyShown must remember a pending show when verifyEmbedBusy/verifyComBusy, not drop the message")
	}
	if !strings.Contains(shown, "debugLog") {
		t.Error("wmAppVerifyShown needs a debugLog breadcrumb")
	}

	paint := extractSwitchCase(extractFunc(src, "func verifyWndProc("), "case wmPaint:")
	if paint == "" || !strings.Contains(paint, "WM_PAINT first") {
		t.Error("first WM_PAINT must debugLog so a post-open hang can be pinned to paint vs COM")
	}
	cmd := extractSwitchCase(extractFunc(src, "func verifyWndProc("), "case wmCommand:")
	if cmd == "" || !strings.Contains(cmd, "WM_COMMAND") {
		t.Error("refresh WM_COMMAND must debugLog")
	}
	closeCase := extractSwitchCase(extractFunc(src, "func verifyWndProc("), "case wmClose:")
	if closeCase == "" || !strings.Contains(closeCase, "WM_CLOSE") {
		t.Error("WM_CLOSE must debugLog")
	}

	probe := extractFunc(src, "func (a *desktopApp) probeVerifySession()")
	if probe == "" || !strings.Contains(probe, "debugLog") {
		t.Error("probeVerifySession must debugLog")
	}
	fetch := extractFunc(src, "func (a *desktopApp) executeViaVerifyWebViewWithHeaders")
	if fetch == "" {
		t.Fatal("missing executeViaVerifyWebViewWithHeaders")
	}
	if strings.Contains(src, "uiPumping") {
		t.Error("uiPumping is a global drainDispatch flag and refuses HTTP/learn fetches that are not on the UI thread")
	}
	if !strings.Contains(fetch, "callingOnUIThread") || !strings.Contains(src, "uiThreadID") || !strings.Contains(src, "procGetCurrentThreadId") {
		t.Error("verifyFetch must refuse re-entry only when GetCurrentThreadId matches the saved UI thread ID")
	}
	if !strings.Contains(fetch, "verifyFetch") {
		t.Error("verifyFetch must debugLog begin/timeout so a later hang is attributable")
	}

	resize := extractFunc(src, "func (a *desktopApp) resizeVerifyController(")
	if resize == "" {
		t.Fatal("missing resizeVerifyController")
	}
	if !strings.Contains(resize, "verifyComBusy") {
		t.Error("PutBounds must be wrapped in verifyComBusy so a nested WM_SIZE cannot re-enter")
	}
	if !strings.Contains(resize, "verifyLastHostW") {
		t.Error("skip PutBounds when the host client size is unchanged")
	}

	if !strings.Contains(src, "verifyShowPending") {
		t.Error("must keep a pending-show flag across Embed()")
	}
	if !strings.Contains(src, "flushVerifyShowPending") {
		t.Error("pending show must run once embed/COM busy clears")
	}

	layout := extractFunc(src, "func (a *desktopApp) layoutVerifyWindow()")
	if layout == "" {
		t.Fatal("missing layoutVerifyWindow")
	}
	if !strings.Contains(layout, "hwndTop") || !strings.Contains(layout, "hwndBottom") {
		t.Error("native refresh button must be HWND_TOP and the web host HWND_BOTTOM so the toolbar is not a blank white rectangle under the WebView2 host")
	}
}

func extractConstAssign(src, sig string) string {
	i := strings.Index(src, sig)
	if i < 0 {
		return ""
	}
	rest := src[i:]
	end := strings.Index(rest, ";")
	if end < 0 {
		return rest
	}
	return rest[:end]
}
