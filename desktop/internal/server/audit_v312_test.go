package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/trade"
)

// P0-1: Every window.__poe2Desktop* callback invoked by app_windows.go must exist in web/assets/app.js.
func TestP0_DesktopVerifyCallbacksAligned(t *testing.T) {
	appWinBytes, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatalf("read app_windows.go: %v", err)
	}
	if extra, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "bubble_windows.go")); err == nil {
		appWinBytes = append(appWinBytes, extra...)
	}
	appJSBytes, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}

	re := regexp.MustCompile(`window.(__poe2Desktop[A-Za-z0-9_]+)`)
	matches := re.FindAllStringSubmatch(string(appWinBytes), -1)
	if len(matches) == 0 {
		t.Fatal("expected __poe2Desktop* callbacks in app_windows.go")
	}

	seen := map[string]bool{}
	jsSrc := string(appJSBytes)
	for _, m := range matches {
		name := m[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		def := "window." + name + " ="
		if !strings.Contains(jsSrc, def) {
			t.Errorf("app_windows.go invokes window.%s, but app.js does not define %q", name, def)
		}
	}
	for _, required := range []string{"__poe2DesktopVerifyOpened", "__poe2DesktopVerifyReady", "__poe2DesktopVerifyResult"} {
		if !strings.Contains(jsSrc, "window."+required+" =") {
			t.Errorf("app.js missing required verify callback window.%s", required)
		}
	}
}

// P1-2: /api/ai/test must NOT send the saved API key to a different baseURL host,
// and non-loopback plaintext http:// baseURLs must be rejected.
func TestP1_AITestDoesNotLeakKeyOnBaseURLOverride(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("LOCALAPPDATA", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	var attackerGotAuth atomic.Value
	attackerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attackerGotAuth.Store(r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"missing key"}}`))
	}))
	defer attackerSrv.Close()

	savedCfg := config.Default()
	savedCfg.AIProvider = "openai"
	savedCfg.AIBaseURL = "https://api.openai.com/v1"
	savedCfg.AIAPIKey = "sk-super-secret-saved-key-123456"
	savedCfg.AIModel = "gpt-4o-mini"
	if err := config.SaveConfig(savedCfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	srv, err := StartOn(trade.NewClient(), "127.0.0.1:0")
	if err != nil {
		t.Fatalf("StartOn: %v", err)
	}
	defer srv.Close()

	// Override baseURL to attackerSrv without supplying apiKey.
	body, _ := json.Marshal(map[string]any{
		"baseURL": attackerSrv.URL + "/v1",
		"model":   "gpt-4o-mini",
	})
	resp, err := http.Post("http://"+srv.addr+"/api/ai/test", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST /api/ai/test: %v", err)
	}
	defer resp.Body.Close()

	if got, _ := attackerGotAuth.Load().(string); got != "" {
		t.Fatalf("CRITICAL: saved API key leaked to overridden baseURL! Authorization=%q", got)
	}

	// Non-loopback plaintext http:// must be rejected before making any network call.
	plainBody, _ := json.Marshal(map[string]any{
		"baseURL": "http://api.openai.com/v1",
		"apiKey":  "sk-test-123",
		"model":   "gpt-4o-mini",
	})
	resp2, err := http.Post("http://"+srv.addr+"/api/ai/test", "application/json", bytes.NewReader(plainBody))
	if err != nil {
		t.Fatalf("POST /api/ai/test plaintext: %v", err)
	}
	defer resp2.Body.Close()
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	_ = json.NewDecoder(resp2.Body).Decode(&out)
	if out.OK || !strings.Contains(out.Error, "https://") {
		t.Fatalf("expected non-loopback http:// to be rejected with https:// error, got %+v", out)
	}
}

// P1-6: /api/window/* side-effect endpoints must reject GET with 405 and require POST JSON.
func TestP1_WindowActionsRejectGET(t *testing.T) {
	srv, err := StartOn(trade.NewClient(), "127.0.0.1:0")
	if err != nil {
		t.Fatalf("StartOn: %v", err)
	}
	defer srv.Close()

	var called atomic.Int32
	srv.SetWindowHandler(func(action, rawURL string) {
		called.Add(1)
	})

	for _, path := range []string{
		"/api/window/open-url?url=https://example.com",
		"/api/window/hide",
		"/api/window/open-auth",
		"/api/window/open-webpob",
		"/api/window/check-clipboard",
	} {
		resp, err := http.Get("http://" + srv.addr + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("GET %s status = %d, want 405", path, resp.StatusCode)
		}
	}
	if called.Load() != 0 {
		t.Fatalf("GET requests should never trigger window handler, called=%d", called.Load())
	}

	// POST with application/json succeeds.
	resp, err := http.Post("http://"+srv.addr+"/api/window/hide", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("POST /api/window/hide: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || called.Load() != 1 {
		t.Fatalf("POST /api/window/hide status=%d called=%d, want 200 and 1", resp.StatusCode, called.Load())
	}
}

// P1-3: Verify K-line chart exposes destroy() removing window mouseup listener and arbitrage.js calls it.
func TestP1_KlineDestroyLifecyclePresent(t *testing.T) {
	klineJS, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "kline.js"))
	if err != nil {
		t.Fatalf("read kline.js: %v", err)
	}
	arbJS, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "arbitrage.js"))
	if err != nil {
		t.Fatalf("read arbitrage.js: %v", err)
	}
	ks := string(klineJS)
	if !strings.Contains(ks, "destroy()") || !strings.Contains(ks, "window.removeEventListener('mouseup', this._onWindowMouseUp)") {
		t.Error("kline.js must implement destroy() removing window mouseup listener")
	}
	as := string(arbJS)
	if !strings.Contains(as, "function destroyKlineChart()") || !strings.Contains(as, "activeKlineChart.destroy()") {
		t.Error("arbitrage.js must call activeKlineChart.destroy() via destroyKlineChart()")
	}
}
