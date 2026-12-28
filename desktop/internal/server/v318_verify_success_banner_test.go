package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestV318VerifySuccessBannerPolicy(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	script := extractVerifyBridgeInitScript(src)
	if script == "" {
		t.Fatal("could not extract verifyBridgeInitScript")
	}

	if strings.Contains(script, "若已完成 Cloudflare 驗證") {
		t.Error("injected banner must not tell the user they are done before the session is proven")
	}
	if !strings.Contains(script, "驗證成功") {
		t.Error("injected script must include a Traditional Chinese 驗證成功 prompt")
	}
	if !strings.Contains(script, "關閉此視窗") || !strings.Contains(script, "繼續查價") {
		t.Error("success prompt must tell the user to close the window and continue the price check")
	}
	if !strings.Contains(script, "setVerifyBanner('success')") {
		t.Error("success banner must be set through setVerifyBanner('success')")
	}

	inject := extractJSFunc(script, "function injectBanner()")
	if inject == "" {
		t.Fatal("missing injectBanner")
	}
	if strings.Contains(inject, "setVerifyBanner('success')") || strings.Contains(inject, "驗證成功") {
		t.Error("injectBanner must not claim success merely because the page loaded")
	}
	if !strings.Contains(inject, "pageLooksChallenged") || !strings.Contains(inject, "setVerifyBanner('challenged')") {
		t.Error("injectBanner should mark a Cloudflare interstitial as challenged, not success")
	}

	probe := extractJSFunc(script, "window.__poe2pcProbe = async function()")
	if probe == "" {
		t.Fatal("missing __poe2pcProbe")
	}
	if !strings.Contains(probe, "pageLooksChallenged") {
		t.Error("probe must refuse a Cloudflare interstitial before posting search")
	}
	if strings.Contains(probe, "/api/trade2/data/leagues") && !strings.Contains(probe, "/api/trade2/search/poe2/") {
		t.Error("usable session must not be defined by GET /api/trade2/data/leagues alone")
	}
	if !strings.Contains(probe, "/api/trade2/search/poe2/") || !strings.Contains(probe, "postTradeSearch") {
		t.Error("usable session is defined by POST /api/trade2/search/poe2/{league} inside the verify WebView2")
	}
	successIdx := strings.Index(probe, "setVerifyBanner('success')")
	okIdx := strings.Index(probe, "if (ok)")
	if successIdx < 0 || okIdx < 0 || successIdx < okIdx {
		t.Error("setVerifyBanner('success') must be gated on the search POST ok flag")
	}
	if strings.Contains(probe, "setVerifyBanner('success')") && strings.Contains(probe, "pageLooksChallenged()") {
		challengedReturn := extractJSFunc(probe, "if (pageLooksChallenged())")
		if strings.Contains(challengedReturn, "setVerifyBanner('success')") {
			t.Error("probe must not set the success banner on a challenge page")
		}
	}

	open := extractFunc(src, "func (a *desktopApp) openVerifyWindow()")
	if open == "" {
		t.Fatal("missing openVerifyWindow")
	}
	if strings.Contains(open, "驗證成功") {
		t.Error("opening the verify window must not itself claim verification succeeded")
	}

	nav := extractCallback(src, "NavigationCompletedCallback")
	if strings.Contains(nav, "VerifyReady(true)") || strings.Contains(nav, "setVerifyBanner('success')") {
		t.Error("NavigationCompleted must not claim success; a Cloudflare interstitial also completes navigation")
	}
	if !strings.Contains(nav, "probeVerifySession") {
		t.Error("NavigationCompleted should probe the session rather than assume it is usable")
	}
}

func TestOverlayClearsCloudflareOnlyAfterSearch(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	fn := extractJSFunc(src, "window.__poe2DesktopVerifyResult = (ok) =>")
	if fn == "" {
		t.Fatal("missing __poe2DesktopVerifyResult")
	}
	if strings.Contains(fn, "state.verifyReady = !!ok") {
		t.Error("overlay must not mark verifyReady from the host callback alone")
	}
	if !strings.Contains(fn, "doSearch()") || !strings.Contains(fn, "proveSearchSession") {
		t.Error("after verification the overlay must retry the price search (or a search POST) before clearing Cloudflare")
	}

	prove := extractJSFunc(src, "async function proveSearchSession()")
	if prove == "" {
		t.Fatal("missing proveSearchSession")
	}
	if !strings.Contains(prove, "/api/trade2/search/poe2/") {
		t.Error("proveSearchSession must POST /api/trade2/search/poe2/{league}")
	}
	if strings.Contains(prove, "/api/trade2/data/leagues") {
		t.Error("proveSearchSession must not treat leagues GET as proof")
	}
}

func TestBlockedSearchAutoRecoversWithoutAskingUserToGuess(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	if !strings.Contains(src, "func (a *desktopApp) recoverBlockedSearch(") {
		t.Fatal("missing recoverBlockedSearch")
	}
	if !strings.Contains(src, "SetSearchBlockedHandler") {
		t.Error("desktop must auto-present the verify window when a search POST is blocked")
	}
	if !strings.Contains(src, "presentVerifyWindow()") || !strings.Contains(src, "probeVerifySession()") {
		t.Error("recovery must open the verify window and probe search itself")
	}
	script := extractVerifyBridgeInitScript(src)
	if !strings.Contains(script, "watchUntilSearchWorks") {
		t.Error("verify window must keep POSTing search until it works instead of waiting for a guess")
	}
	if strings.Contains(script, "請點「") {
		t.Error("verify window must not tell the user to click around to recover")
	}

	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), "已自動開啟驗證視窗") {
		t.Error("overlay must say recovery already opened the verify window")
	}
	if strings.Contains(string(js), "再點「我已驗證，重新查價」") {
		t.Error("overlay must not ask the user to guess a second button")
	}
}

func TestV318VerifySuccessBannerLogic(t *testing.T) {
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
}

func extractVerifyBridgeInitScript(src string) string {
	const marker = "const verifyBridgeInitScript = `"
	i := strings.Index(src, marker)
	if i < 0 {
		return ""
	}
	rest := src[i+len(marker):]
	end := strings.Index(rest, "\n`\n")
	if end < 0 {
		return ""
	}
	return rest[:end]
}

func extractJSFunc(src, sig string) string {
	i := strings.Index(src, sig)
	if i < 0 {
		return ""
	}
	return extractCallback(src[i:], "{")
}
