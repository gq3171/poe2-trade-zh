package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"poe2-price-checker/internal/trade"
)

func TestServerAssetsAndProxy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/trade2/data/leagues" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"result":[{"id":"Conquerors of Wraeclast"}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer upstream.Close()

	client := trade.NewClient()
	client.BaseURL = upstream.URL

	srv, err := Start(client)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	// 1. Embedded index.html
	resp, err := http.Get(srv.URL() + "/")
	if err != nil {
		t.Fatalf("GET / failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "流亡估價師") {
		t.Fatalf("unexpected index.html response: status=%d", resp.StatusCode)
	}

	// 2. Embedded dict_bundle.js
	resp, err = http.Get(srv.URL() + "/dict_bundle.js")
	if err != nil {
		t.Fatalf("GET /dict_bundle.js failed: %v", err)
	}
	dictBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(dictBody) < 100000 {
		t.Fatalf("unexpected dict_bundle.js response: status=%d len=%d", resp.StatusCode, len(dictBody))
	}

	// 3. /api/status
	resp, err = http.Get(srv.URL() + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status failed: %v", err)
	}
	var st map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&st)
	resp.Body.Close()
	if st["ok"] != true {
		t.Fatalf("expected ok=true, got %+v", st)
	}

	// 4. Proxied /api/trade2/data/leagues
	resp, err = http.Get(srv.URL() + "/api/trade2/data/leagues")
	if err != nil {
		t.Fatalf("GET /api/trade2/data/leagues failed: %v", err)
	}
	lgBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(lgBody), "Conquerors of Wraeclast") {
		t.Fatalf("unexpected proxy response: status=%d body=%s", resp.StatusCode, string(lgBody))
	}
}

func TestWindowActions(t *testing.T) {
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	var mu sync.Mutex
	got := []string{}
	srv.SetWindowHandler(func(action, rawURL string) {
		mu.Lock()
		got = append(got, action+"|"+rawURL)
		mu.Unlock()
	})

	for _, action := range []string{"drag-start", "hide", "open-auth", "check-clipboard"} {
		resp, err := http.Post(srv.URL()+"/api/window/"+action, "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatalf("POST %s: %v", action, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", action, resp.StatusCode, body)
		}
		if !strings.Contains(string(body), `"ok":true`) || !strings.Contains(string(body), `"handled":true`) {
			t.Fatalf("%s unexpected body %s", action, body)
		}
	}

	resp, err := http.Post(srv.URL()+"/api/window/open-url", "application/json", strings.NewReader(`{"url":"https://www.pathofexile.com/trade2/search/poe2"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("open-url status=%d", resp.StatusCode)
	}

	resp, err = http.Post(srv.URL()+"/api/window/nope", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown action status=%d", resp.StatusCode)
	}

	mu.Lock()
	defer mu.Unlock()
	joined := strings.Join(got, ",")
	for _, want := range []string{"drag-start|", "hide|", "open-auth|", "check-clipboard|", "open-url|https://www.pathofexile.com/trade2/search/poe2"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}
}

func TestSearchBlockedHandlerAndUpstreamLog(t *testing.T) {
	c := trade.NewClient()
	html := []byte(`<html><title>Just a moment...</title></html>`)
	c.SetBridge(func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		return http.StatusForbidden, "text/html; charset=utf-8", html, nil
	})
	srv, err := Start(c)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	var mu sync.Mutex
	var kind string
	var logs []string
	srv.SetSearchBlockedHandler(func(k string) {
		mu.Lock()
		kind = k
		mu.Unlock()
	})
	srv.Logf = func(format string, args ...any) {
		mu.Lock()
		logs = append(logs, fmt.Sprintf(format, args...))
		mu.Unlock()
	}

	resp, err := http.Post(srv.URL()+"/api/trade2/search/poe2/Standard", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", resp.StatusCode, body)
	}
	mu.Lock()
	defer mu.Unlock()
	if kind != trade.KindCloudflare {
		t.Fatalf("blocked kind=%q, want cloudflare", kind)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "kind=cloudflare") || !strings.Contains(joined, "Just a moment") || !strings.Contains(joined, "text/html") {
		t.Fatalf("search log must keep upstream status/ct/kind/body, got %#v", logs)
	}
}
