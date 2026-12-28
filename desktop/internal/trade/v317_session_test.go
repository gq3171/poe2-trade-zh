package trade

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestSessionOKRequiresSuccessfulWebViewCall(t *testing.T) {
	c := NewClient()
	if c.SessionOK() || c.HasBridge() {
		t.Fatal("fresh client must not report a verified session")
	}

	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"result":[{"id":"Standard"}]}`), nil
	})
	if !c.HasBridge() {
		t.Fatal("expected HasBridge after SetBridge")
	}
	if c.SessionOK() {
		t.Fatal("registering the WebView2 bridge must not mark the session verified")
	}

	leagues, err := c.Do(context.Background(), http.MethodGet, "/api/trade2/data/leagues", nil)
	if err != nil {
		t.Fatalf("Do leagues: %v", err)
	}
	if leagues.CloudflareRequired || leagues.Status != http.StatusOK {
		t.Fatalf("expected 200 leagues via webview, cf=%v status=%d", leagues.CloudflareRequired, leagues.Status)
	}
	if c.SessionOK() {
		t.Fatal("GET /api/trade2/data/leagues must not mark SessionOK; search POST is the proof")
	}

	resp, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Conquerors%20of%20Wraeclast", []byte(`{"query":{"status":{"option":"any"}}}`))
	if err != nil {
		t.Fatalf("Do search: %v", err)
	}
	if resp.CloudflareRequired || resp.Status != http.StatusOK {
		t.Fatalf("expected 200 search via webview, cf=%v status=%d", resp.CloudflareRequired, resp.Status)
	}
	if got := c.LastVia(); got != "webview" {
		t.Fatalf("LastVia=%q, want webview", got)
	}
	if !c.SessionOK() {
		t.Fatal("successful webview Trade2 search POST should mark SessionOK")
	}
}

func TestWebViewCloudflareClearsSessionOK(t *testing.T) {
	c := NewClient()
	challenge := []byte(`<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>cloudflare</body></html>`)
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusForbidden, "text/html", challenge, nil
	})
	c.MarkSessionOK(true)
	if !c.SessionOK() {
		t.Fatal("precondition: MarkSessionOK(true) with a live bridge")
	}

	resp, err := c.Do(context.Background(), http.MethodGet, "/api/trade2/data/leagues", nil)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if !resp.CloudflareRequired || resp.Status != http.StatusForbidden {
		t.Fatalf("expected Cloudflare 403 from webview, cf=%v status=%d", resp.CloudflareRequired, resp.Status)
	}
	if got := c.LastVia(); got != "webview" {
		t.Fatalf("LastVia=%q, want webview (must not fall through to direct)", got)
	}
	if c.SessionOK() {
		t.Fatal("a Cloudflare challenge from the verify WebView2 must clear SessionOK")
	}
	if !c.HasBridge() {
		t.Fatal("the fetch bridge must stay registered so retries still use the profile")
	}
}

func TestRestartUsesWebViewBridgeWithoutOpeningWindow(t *testing.T) {
	// Simulates a new process that restored the hidden WebView2 profile and
	// registered the fetch bridge without the user clicking 驗證 this time.
	c := NewClient()
	var viaBridge bool
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		viaBridge = true
		return http.StatusOK, "application/json", []byte(`{"id":"q","total":3,"result":[]}`), nil
	})

	resp, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte("{}"))
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if !viaBridge || c.LastVia() != "webview" {
		t.Fatalf("restarted process should use restored webview bridge, via=%s called=%v", c.LastVia(), viaBridge)
	}
	if resp.CloudflareRequired {
		t.Fatal("valid restored session must not surface a Cloudflare block")
	}
	if !c.SessionOK() {
		t.Fatal("expected SessionOK after restored-bridge success")
	}
}

func TestExtensionChallengeFallsBackToRestoredWebView(t *testing.T) {
	c := NewClient()
	challenge := []byte(`<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>cloudflare</body></html>`)
	c.SetExtensionBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusForbidden, "text/html", challenge, nil
	}, func() bool { return true })
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"source":"webview"}`), nil
	})

	resp, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte(`{}`))
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if resp.CloudflareRequired || !strings.Contains(string(resp.Body), "webview") {
		t.Fatalf("linked extension challenge should use restored webview, cf=%v body=%s", resp.CloudflareRequired, resp.Body)
	}
	if c.LastVia() != "webview" {
		t.Fatalf("LastVia=%q, want webview", c.LastVia())
	}
	if !c.SessionOK() {
		t.Fatal("successful webview fallback search POST should mark SessionOK")
	}
}

func TestClearingBridgeClearsSessionOK(t *testing.T) {
	c := NewClient()
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{}`), nil
	})
	c.MarkSessionOK(true)
	c.SetBridge(nil)
	if c.HasBridge() || c.SessionOK() {
		t.Fatal("clearing the bridge must drop SessionOK")
	}
}
