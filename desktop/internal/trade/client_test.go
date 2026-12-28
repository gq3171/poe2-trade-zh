package trade

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPathValidation(t *testing.T) {
	c := NewClient()
	_, err := c.Do(context.Background(), http.MethodGet, "/api/other", nil)
	if err == nil {
		t.Fatal("expected error for non-/api/trade2/ path")
	}
}

func TestCloudflareDetection(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("cf-mitigated", "challenge")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("<html><title>Just a moment...</title></html>"))
	}))
	defer ts.Close()

	c := NewClient()
	c.BaseURL = ts.URL

	resp, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Conquerors%20of%20Wraeclast", []byte("{}"))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !resp.CloudflareRequired || resp.Status != http.StatusForbidden {
		t.Fatalf("expected cloudflareRequired=true & 403, got cf=%v status=%d", resp.CloudflareRequired, resp.Status)
	}
	if !strings.Contains(string(resp.Body), "cloudflareRequired") {
		t.Fatalf("expected json cloudflareRequired field, got %s", string(resp.Body))
	}
}

func TestBridgeRouting(t *testing.T) {
	c := NewClient()
	called := false
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		called = true
		return http.StatusOK, "application/json", []byte(`{"id":"abc","total":42,"result":[]}`), nil
	})
	if !c.HasBridge() {
		t.Fatal("expected HasBridge() == true")
	}
	resp, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte("{}"))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !called || resp.Status != http.StatusOK {
		t.Fatalf("expected bridge call and 200 OK, called=%v status=%d", called, resp.Status)
	}
}

func TestRateLimitParsing(t *testing.T) {
	if d := parseRateLimitBackoff("5:10:60,15:60:300", "5:10:0,2:60:0"); d != 1200*time.Millisecond {
		t.Fatalf("expected 1200ms soft pause at limit boundary, got %v", d)
	}
	if d := parseRateLimitBackoff("5:10:60", "6:10:12"); d != 12*time.Second {
		t.Fatalf("expected 12s active timeout backoff, got %v", d)
	}
	if d := parseRateLimitBackoff("5:10:60", "2:10:0"); d != 0 {
		t.Fatalf("expected 0 backoff below limit, got %v", d)
	}
}

func TestLiveTrade2API(t *testing.T) {
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	// 1. Live leagues check
	leaguesResp, err := c.Do(ctx, http.MethodGet, "/api/trade2/data/leagues", nil)
	if err != nil {
		t.Skipf("skipping live trade2 test (network error): %v", err)
	}
	if leaguesResp.CloudflareRequired {
		t.Skipf("skipping live trade2 test (Cloudflare challenge returned as expected): status=%d", leaguesResp.Status)
	}
	if leaguesResp.Status == http.StatusForbidden {
		t.Skipf("skipping live trade2 test (HTTP 403 from trade2): %s", string(leaguesResp.Body))
	}
	if leaguesResp.Status == http.StatusTooManyRequests {
		t.Skipf("skipping live trade2 test (HTTP 429 rate limited)")
	}
	if leaguesResp.Status != http.StatusOK {
		t.Fatalf("expected 200 from /api/trade2/data/leagues, got %d: %s", leaguesResp.Status, string(leaguesResp.Body))
	}

	var leaguesData struct {
		Result []struct {
			ID string `json:"id"`
		} `json:"result"`
	}
	if err := json.Unmarshal(leaguesResp.Body, &leaguesData); err != nil || len(leaguesData.Result) == 0 {
		t.Fatalf("invalid leagues JSON: err=%v len=%d", err, len(leaguesData.Result))
	}
	t.Logf("Live PoE2 leagues count=%d, first=%s", len(leaguesData.Result), leaguesData.Result[0].ID)

	// 2. Live search for The Vertex (謎容) in Conquerors of Wraeclast
	payload := `{"query":{"status":{"option":"securable"},"name":"The Vertex","type":"Tribal Mask","stats":[{"type":"and","filters":[]}]},"sort":{"price":"asc"}}`
	searchResp, err := c.Do(ctx, http.MethodPost, "/api/trade2/search/poe2/Conquerors%20of%20Wraeclast", []byte(payload))
	if err != nil {
		t.Fatalf("live search failed: %v", err)
	}
	if searchResp.CloudflareRequired {
		t.Skipf("live search hit Cloudflare challenge (handled by UI)")
	}
	if searchResp.Status == http.StatusTooManyRequests {
		t.Skipf("live search hit HTTP 429 rate limit")
	}
	if searchResp.Status != http.StatusOK {
		t.Fatalf("expected 200 from live search, got %d: %s", searchResp.Status, string(searchResp.Body))
	}
	var sr struct {
		ID     string   `json:"id"`
		Total  int      `json:"total"`
		Result []string `json:"result"`
	}
	if err := json.Unmarshal(searchResp.Body, &sr); err != nil {
		t.Fatalf("invalid search JSON: %v", err)
	}
	t.Logf("Live search The Vertex: queryId=%s total=%d returnedIds=%d", sr.ID, sr.Total, len(sr.Result))
	if sr.ID == "" || sr.Total <= 0 {
		t.Fatalf("expected positive live listings for The Vertex, got id=%q total=%d", sr.ID, sr.Total)
	}
}

func TestExtensionBridgePriorityAndFallback(t *testing.T) {
	c := NewClient()
	extOnline := true
	extShouldFail := false

	c.SetExtensionBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		if extShouldFail {
			return 0, "", nil, context.DeadlineExceeded
		}
		return http.StatusOK, "application/json", []byte(`{"source":"extension"}`), nil
	}, func() bool { return extOnline })

	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"source":"webview"}`), nil
	})

	if got := c.Mode(); got != "extension" {
		t.Fatalf("expected Mode()=extension, got %q", got)
	}
	resp, err := c.Do(context.Background(), http.MethodGet, "/api/trade2/data/leagues", nil)
	if err != nil || !strings.Contains(string(resp.Body), "extension") {
		t.Fatalf("expected extension response, err=%v body=%s", err, string(resp.Body))
	}

	// Extension errors -> automatic fallback to WebView2 bridge
	extShouldFail = true
	resp, err = c.Do(context.Background(), http.MethodGet, "/api/trade2/data/leagues", nil)
	if err != nil || !strings.Contains(string(resp.Body), "webview") {
		t.Fatalf("expected webview fallback on extension error, err=%v body=%s", err, string(resp.Body))
	}

	// Extension disconnects -> Mode() becomes webview
	extOnline = false
	if got := c.Mode(); got != "webview" {
		t.Fatalf("expected Mode()=webview when extension offline, got %q", got)
	}
}

func TestExtensionCloudflareFallsBackToVerifyWindow(t *testing.T) {
	c := NewClient()
	challenge := []byte(`<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>cloudflare</body></html>`)
	c.SetExtensionBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusForbidden, "text/html", challenge, nil
	}, func() bool { return true })
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"source":"webview"}`), nil
	})

	resp, err := c.Do(context.Background(), http.MethodGet, "/api/trade2/data/leagues", nil)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if resp.CloudflareRequired || !strings.Contains(string(resp.Body), "webview") {
		t.Fatalf("expected verify-window fallback after extension Cloudflare challenge, cf=%v status=%d body=%s", resp.CloudflareRequired, resp.Status, string(resp.Body))
	}
	if got := c.LastVia(); got != "webview" {
		t.Fatalf("LastVia = %q, want webview", got)
	}
}
