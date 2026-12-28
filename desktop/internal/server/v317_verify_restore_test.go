package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"poe2-price-checker/internal/trade"
)

func TestStatusVerifyReadyFollowsSessionOKNotHasBridge(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	c := trade.NewClient()
	srv, err := Start(c)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	got := statusJSON(t, srv.URL())
	if got["verifyReady"] != false {
		t.Fatalf("fresh process verifyReady=%v, want false", got["verifyReady"])
	}

	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"ok":true}`), nil
	})
	got = statusJSON(t, srv.URL())
	if got["verifyReady"] != false {
		t.Fatalf("bridge registered but unproven verifyReady=%v, want false", got["verifyReady"])
	}
	if got["mode"] != "webview" {
		t.Fatalf("mode=%v, want webview once the restored bridge is registered", got["mode"])
	}

	c.MarkSessionOK(true)
	got = statusJSON(t, srv.URL())
	if got["verifyReady"] != true {
		t.Fatalf("proven session verifyReady=%v, want true", got["verifyReady"])
	}

	c.MarkSessionOK(false)
	got = statusJSON(t, srv.URL())
	if got["verifyReady"] != false {
		t.Fatalf("challenged session verifyReady=%v, want false so the 驗證 buttons reappear", got["verifyReady"])
	}
}

func TestV317RestoreVerifyWindowPolicy(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, needle := range []string{
		"restoreVerifySession",
		"ensureVerifyWebView",
		"probeVerifySession",
		"sessionProbe",
		"verify session probe",
		`Src:        "probe"`,
		`Path:       "/api/trade2/data/leagues"`,
		`Via:        "webview"`,
	} {
		if !strings.Contains(src, needle) {
			t.Errorf("app_windows.go missing %q", needle)
		}
	}

	nav := extractCallback(src, "NavigationCompletedCallback")
	if nav == "" {
		t.Fatal("could not find NavigationCompletedCallback body")
	}
	if strings.Contains(nav, "VerifyReady(true)") || strings.Contains(nav, "__poe2DesktopVerifyReady(true)") {
		t.Error("NavigationCompleted must not mark the overlay verified; a CF interstitial also completes navigation")
	}
	if !strings.Contains(nav, "activateVerifyBridge") || !strings.Contains(nav, "probeVerifySession") {
		t.Error("NavigationCompleted should register the fetch bridge then probe the saved session")
	}

	activate := extractFunc(src, "func (a *desktopApp) activateVerifyBridge()")
	if activate == "" {
		t.Fatal("could not find activateVerifyBridge")
	}
	if strings.Contains(activate, "VerifyReady(true)") || strings.Contains(activate, "__poe2DesktopVerifyReady(true)") {
		t.Error("activateVerifyBridge must only register the fetch bridge, not claim the session is verified")
	}
}

func TestV317VerifyRestoreUI(t *testing.T) {
	if os.Getenv("SKIP_V317_VERIFY_RESTORE") == "1" {
		t.Skip("SKIP_V317_VERIFY_RESTORE=1")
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
	cmd := exec.CommandContext(ctx, "node", filepath.Join(rootDir, "tests", "verify_v317_session_restore.mjs"), srv.URL())
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("verify_v317_session_restore.mjs failed: %v", err)
	}
}

func statusJSON(t *testing.T, base string) map[string]any {
	t.Helper()
	resp, err := http.Get(base + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func extractCallback(src, name string) string {
	i := strings.Index(src, name)
	if i < 0 {
		return ""
	}
	rest := src[i:]
	brace := strings.Index(rest, "{")
	if brace < 0 {
		return ""
	}
	depth := 0
	for j := brace; j < len(rest); j++ {
		switch rest[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return rest[brace : j+1]
			}
		}
	}
	return rest
}

func extractFunc(src, sig string) string {
	i := strings.Index(src, sig)
	if i < 0 {
		return ""
	}
	return extractCallback(src[i:], "{")
}
