package server

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"poe2-price-checker/internal/trade"
)

func TestOverlayAndAgentLogEveryTradeRoute(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/trade2/data/leagues":
			_, _ = w.Write([]byte(`{"result":[{"id":"Standard"}]}`))
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/trade2/search/"):
			_, _ = w.Write([]byte(`{"id":"q1","total":1,"result":["a"]}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/trade2/fetch/"):
			_, _ = w.Write([]byte(`{"result":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	client := trade.NewClient()
	client.BaseURL = upstream.URL
	srv, err := Start(client)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	var mu sync.Mutex
	var logs []string
	srv.Logf = func(format string, args ...any) {
		mu.Lock()
		logs = append(logs, fmt.Sprintf(format, args...))
		mu.Unlock()
	}

	resp, err := http.Get(srv.URL() + "/api/trade2/data/leagues")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("leagues status=%d", resp.StatusCode)
	}

	resp, err = http.Post(srv.URL()+"/api/trade2/search/poe2/Standard", "application/json", bytes.NewReader([]byte(`{"query":{}}`)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	resp, err = http.Get(srv.URL() + "/api/trade2/fetch/abc?query=q1&realm=poe2")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if _, _, err := srv.TradeDo(context.Background(), http.MethodGet, "/api/trade2/data/leagues", nil); err != nil {
		t.Fatal(err)
	}

	resp, err = http.Get(srv.URL() + "/api/trade2/data/leagues")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	mu.Lock()
	got := append([]string(nil), logs...)
	mu.Unlock()

	joined := strings.Join(got, "\n")
	for _, secret := range []string{"Cookie", "Authorization", "POESESSID", "cf_clearance", "__cf_bm", "Bearer"} {
		if strings.Contains(joined, secret) {
			t.Errorf("logs leaked %q:\n%s", secret, joined)
		}
	}

	mustContain := []string{
		"trade src=overlay method=GET path=/api/trade2/data/leagues http=200 via=direct hops=bridge:connected=false;webview:skipped=unavailable;direct:status=200",
		"trade src=overlay method=POST path=/api/trade2/search/poe2/Standard http=200 via=direct hops=bridge:connected=false;webview:skipped=unavailable;direct:status=200",
		"trade src=overlay method=GET path=/api/trade2/fetch/abc?query=q1&realm=poe2 http=200 via=direct hops=bridge:connected=false;webview:skipped=unavailable;direct:status=200",
		"trade src=agent method=GET path=/api/trade2/data/leagues http=200 via=direct hops=bridge:connected=false;webview:skipped=unavailable;direct:status=200",
		"trade src=overlay method=GET path=/api/trade2/data/leagues http=200 via=cache hops=cache:status=200",
	}
	for _, want := range mustContain {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in logs:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "trade search http=") {
		t.Error("old status>=400-only log line must not be the only trade log format")
	}
}

func TestRouteLogDoesNotKeepPR6CookieDeletion(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, bad := range []string{"DeleteCookies", "deleteCookie", "Cookie.Delete", "ClearanceDrop"} {
		if strings.Contains(src, bad) {
			t.Errorf("PR #6 cookie deletion leaked into this branch: %s", bad)
		}
	}
}
