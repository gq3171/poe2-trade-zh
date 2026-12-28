package server

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"poe2-price-checker/internal/trade"
)

func TestVerifyButtonVisibilityPolicy(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	start := strings.Index(src, "function updateVerifyButtonVisibility")
	if start < 0 {
		t.Fatal("missing updateVerifyButtonVisibility")
	}
	rest := src[start:]
	end := strings.Index(rest, "\n  function ")
	if end < 0 {
		t.Fatal("could not bound updateVerifyButtonVisibility")
	}
	fn := rest[:end]

	if strings.Contains(fn, "extConnected ? 'none'") || strings.Contains(fn, `extConnected ? "none"`) {
		t.Error("must not hide verify controls solely because the extension is linked")
	}
	if !strings.Contains(fn, "verifyReady") {
		t.Error("must hide based on built-in verify window ready state")
	}
	if strings.Contains(fn, "mode === 'webview'") {
		t.Error("must not treat mode===webview as verified; NavigationCompleted on a CF interstitial used to set that")
	}
	if !strings.Contains(fn, "cloudflareRequired") {
		t.Error("must re-show verify controls when Cloudflare is required")
	}
	if !strings.Contains(fn, "hide ? 'none' : ''") {
		t.Error("must hide header/in-page verify CTAs when verified and not challenged")
	}
	if strings.Count(fn, "el.style.display = '';") > 0 && !strings.Contains(fn, "hide") {
		t.Error("must not always show #btn-verify / .verify-action")
	}
}

func TestV316VerifyButtonUI(t *testing.T) {
	if os.Getenv("SKIP_V316_VERIFY_BTN") == "1" {
		t.Skip("SKIP_V316_VERIFY_BTN=1")
	}
	if _, err := os.Stat("/usr/bin/google-chrome"); err != nil {
		t.Skip("google-chrome not installed")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}

	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	rootDir := filepath.Join("..", "..")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join(rootDir, "tests", "verify_v316_verify_btn.mjs"), srv.URL())
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("verify_v316_verify_btn.mjs failed: %v", err)
	}
}
