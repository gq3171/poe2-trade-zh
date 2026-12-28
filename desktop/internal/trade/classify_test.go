package trade

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestClassifyJSON403IsNotCloudflare(t *testing.T) {
	kind := ClassifyTradeResponse(http.StatusForbidden, "application/json", []byte(`{"error":{"code":2,"message":"Forbidden"}}`), "")
	if kind != KindForbidden {
		t.Fatalf("GGG JSON 403 kind=%q, want forbidden (not Cloudflare)", kind)
	}
	if isCloudflareChallenge(http.StatusForbidden, "application/json", []byte(`{"error":{"code":2,"message":"Forbidden"}}`), "") {
		t.Fatal("JSON 403 must not be classified as Cloudflare")
	}
	rewritten := []byte(`{"error":{"message":"國際服市集要求通過 Cloudflare 安全驗證"},"cloudflareRequired":true}`)
	if isCloudflareChallenge(http.StatusForbidden, "application/json; charset=utf-8", rewritten, "") {
		t.Fatal("rewritten JSON mentioning Cloudflare must not re-classify as a challenge")
	}
}

func TestClassifyHTML403IsCloudflare(t *testing.T) {
	html := []byte(`<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>Checking your browser</body></html>`)
	if !isCloudflareChallenge(http.StatusForbidden, "text/html", html, "") {
		t.Fatal("challenge HTML 403 must be Cloudflare")
	}
	if !isCloudflareChallenge(http.StatusForbidden, "application/json", []byte(`{}`), "challenge") {
		t.Fatal("cf-mitigated: challenge must win even on JSON")
	}
}

func TestClassifyLoginJSON(t *testing.T) {
	kind := ClassifyTradeResponse(http.StatusForbidden, "application/json", []byte(`{"error":{"message":"Not logged in"}}`), "")
	if kind != KindLogin {
		t.Fatalf("kind=%q, want login", kind)
	}
}

func TestNormalizePreservesUpstreamOnCloudflare(t *testing.T) {
	c := NewClient()
	html := []byte(`<!DOCTYPE html><html><title>Just a moment...</title></html>`)
	resp := c.normalizeResponse(http.StatusForbidden, "text/html; charset=utf-8", html, "challenge")
	if !resp.CloudflareRequired || resp.Kind != KindCloudflare {
		t.Fatalf("cf=%v kind=%q", resp.CloudflareRequired, resp.Kind)
	}
	if resp.UpstreamStatus != http.StatusForbidden || !strings.Contains(resp.UpstreamContentType, "text/html") {
		t.Fatalf("upstream status/ct lost: %d %s", resp.UpstreamStatus, resp.UpstreamContentType)
	}
	if resp.UpstreamCfMitigated != "challenge" {
		t.Fatalf("cf-mitigated=%q", resp.UpstreamCfMitigated)
	}
	if !strings.Contains(resp.UpstreamSnippet, "Just a moment") {
		t.Fatalf("upstream snippet missing challenge html: %q", resp.UpstreamSnippet)
	}
	if strings.Contains(string(resp.Body), "Just a moment") {
		t.Fatal("normalized body should be the overlay JSON, not the HTML")
	}
}

func TestExtensionHopLogsThenFallsBack(t *testing.T) {
	c := NewClient()
	var logs []string
	c.Logf = func(format string, args ...any) {
		logs = append(logs, format)
	}
	challenge := []byte(`<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>Checking your browser</body></html>`)
	c.SetExtensionBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusForbidden, "text/html", challenge, nil
	}, func() bool { return true })
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"id":"q","total":1}`), nil
	})
	resp, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.CloudflareRequired || resp.Status != http.StatusOK {
		t.Fatalf("webview fallback should succeed, cf=%v status=%d", resp.CloudflareRequired, resp.Status)
	}
	if len(logs) < 2 {
		t.Fatalf("expected hop logs for extension and webview, got %d: %#v", len(logs), logs)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "trade hop via=%s") {
		t.Fatalf("expected trade hop log format, got %#v", logs)
	}
}

func TestExtensionJSON403FallsBackToWebView(t *testing.T) {
	c := NewClient()
	c.SetExtensionBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusForbidden, "application/json", []byte(`{"error":{"code":2,"message":"Forbidden"}}`), nil
	}, func() bool { return true })
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"source":"webview"}`), nil
	})
	resp, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.CloudflareRequired || !strings.Contains(string(resp.Body), "webview") {
		t.Fatalf("non-Cloudflare extension 403 must try webview, cf=%v body=%s", resp.CloudflareRequired, resp.Body)
	}
	if c.LastVia() != "webview" {
		t.Fatalf("LastVia=%q, want webview (11:32 via=webview means this hop ran)", c.LastVia())
	}
}

func TestExtensionJSON403UnusedLog(t *testing.T) {
	c := NewClient()
	var logs []string
	c.Logf = func(format string, args ...any) {
		logs = append(logs, fmt.Sprintf(format, args...))
	}
	c.SetExtensionBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusForbidden, "application/json", []byte(`{"error":{"code":2,"message":"Forbidden"}}`), nil
	}, func() bool { return true })
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"source":"webview"}`), nil
	})
	if _, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "via=extension unused") {
		t.Fatalf("must log unused extension hop, got %#v", logs)
	}
	if !strings.Contains(joined, "via=webview") {
		t.Fatalf("must still log the webview hop, got %#v", logs)
	}
}

func TestExtension2xxIsNotOverriddenByWebView(t *testing.T) {
	c := NewClient()
	c.SetExtensionBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"source":"extension"}`), nil
	}, func() bool { return true })
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		t.Fatal("webview must not run when extension returned 2xx")
		return 0, "", nil, nil
	})
	resp, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.LastVia() != "bridge" || !strings.Contains(string(resp.Body), "extension") {
		t.Fatalf("via=%s body=%s", c.LastVia(), resp.Body)
	}
}
