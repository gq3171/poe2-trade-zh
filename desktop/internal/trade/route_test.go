package trade

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestFormatRouteLogSuccessAndFallback(t *testing.T) {
	success := FormatRouteLog(RouteRecord{
		Src:    "overlay",
		Method: http.MethodPost,
		Path:   "/api/trade2/search/poe2/Standard",
		Status: http.StatusOK,
		Via:    "bridge",
		Hops: []Hop{
			{Via: "bridge", Connected: "true", Status: http.StatusOK},
		},
	})
	wantSuccess := "trade src=overlay method=POST path=/api/trade2/search/poe2/Standard http=200 via=bridge hops=bridge:connected=true,status=200"
	if success != wantSuccess {
		t.Fatalf("success log\n got %q\nwant %q", success, wantSuccess)
	}

	fallback := FormatRouteLog(RouteRecord{
		Src:        "agent",
		Method:     http.MethodPost,
		Path:       "/api/trade2/search/poe2/Standard",
		Status:     http.StatusOK,
		Via:        "webview",
		Cloudflare: false,
		Hops: []Hop{
			{Via: "bridge", Connected: "true", Status: http.StatusForbidden, Cloudflare: true},
			{Via: "webview", Status: http.StatusOK},
		},
	})
	wantFallback := "trade src=agent method=POST path=/api/trade2/search/poe2/Standard http=200 via=webview hops=bridge:connected=true,status=403,cloudflare;webview:status=200"
	if fallback != wantFallback {
		t.Fatalf("fallback log\n got %q\nwant %q", fallback, wantFallback)
	}
}

func TestFormatRouteLogRedactsSecrets(t *testing.T) {
	line := FormatRouteLog(RouteRecord{
		Src:    "overlay",
		Method: http.MethodGet,
		Path:   "/api/trade2/data/leagues",
		Via:    "direct",
		Hops: []Hop{{
			Via: "direct",
			Err: "cookie=POESESSID=secretvalue Authorization=Bearer tok cf_clearance=abc __cf_bm=xyz",
		}},
		Err: "cookie=POESESSID=secretvalue",
	})
	for _, secret := range []string{"secretvalue", "Bearer tok", "abc", "xyz", "POESESSID=secretvalue"} {
		if strings.Contains(line, secret) {
			t.Errorf("log leaked %q: %s", secret, line)
		}
	}
	if !strings.Contains(line, "[redacted]") {
		t.Fatalf("expected redacted marker, got %s", line)
	}
}

func TestDoLogsExtensionCloudflareFallbackHops(t *testing.T) {
	c := NewClient()
	var logs []string
	c.SetLogger(func(format string, args ...any) {
		logs = append(logs, fmt.Sprintf(format, args...))
	})
	challenge := []byte(`<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>cloudflare</body></html>`)
	c.SetExtensionBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusForbidden, "text/html", challenge, nil
	}, func() bool { return true })
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"source":"webview"}`), nil
	})

	ctx := WithRouteSrc(context.Background(), "agent")
	resp, err := c.Do(ctx, http.MethodPost, "/api/trade2/search/poe2/Standard", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != http.StatusOK || resp.CloudflareRequired {
		t.Fatalf("status=%d cf=%v", resp.Status, resp.CloudflareRequired)
	}
	if c.LastVia() != "webview" {
		t.Fatalf("LastVia=%q", c.LastVia())
	}
	rec := c.LastRoute()
	if rec.Via != "webview" || rec.Src != "agent" || rec.Method != http.MethodPost {
		t.Fatalf("LastRoute=%+v", rec)
	}
	if len(rec.Hops) != 2 || rec.Hops[0].Via != "bridge" || !rec.Hops[0].Cloudflare || rec.Hops[1].Via != "webview" {
		t.Fatalf("hops=%+v", rec.Hops)
	}
	if len(logs) != 1 {
		t.Fatalf("logs=%v", logs)
	}
	want := "trade src=agent method=POST path=/api/trade2/search/poe2/Standard http=200 via=webview hops=bridge:connected=true,status=403,cloudflare;webview:status=200"
	if logs[0] != want {
		t.Fatalf("log\n got %q\nwant %q", logs[0], want)
	}
}

func TestDoLogsExtensionDisconnectedThenWebView(t *testing.T) {
	c := NewClient()
	c.SetExtensionBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		t.Fatal("disconnected extension must not be called")
		return 0, "", nil, nil
	}, func() bool { return false })
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"ok":true}`), nil
	})
	ctx := WithRouteSrc(context.Background(), "overlay")
	if _, err := c.Do(ctx, http.MethodGet, "/api/trade2/data/leagues", nil); err != nil {
		t.Fatal(err)
	}
	line := FormatRouteLog(c.LastRoute())
	want := "trade src=overlay method=GET path=/api/trade2/data/leagues http=200 via=webview hops=bridge:connected=false;webview:status=200"
	if line != want {
		t.Fatalf("log\n got %q\nwant %q", line, want)
	}
}

func TestDoLogsSuccessfulBridgeWithoutFallthrough(t *testing.T) {
	c := NewClient()
	c.SetExtensionBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusOK, "application/json", []byte(`{"source":"extension"}`), nil
	}, func() bool { return true })
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		t.Fatal("webview must not run when extension succeeds")
		return 0, "", nil, nil
	})
	ctx := WithRouteSrc(context.Background(), "overlay")
	if _, err := c.Do(ctx, http.MethodGet, "/api/trade2/fetch/abc?query=q&realm=poe2", nil); err != nil {
		t.Fatal(err)
	}
	line := FormatRouteLog(c.LastRoute())
	want := "trade src=overlay method=GET path=/api/trade2/fetch/abc?query=q&realm=poe2 http=200 via=bridge hops=bridge:connected=true,status=200"
	if line != want {
		t.Fatalf("log\n got %q\nwant %q", line, want)
	}
}
