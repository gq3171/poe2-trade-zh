package server

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"poe2-price-checker/internal/experience"
	"poe2-price-checker/internal/trade"
)

func TestBackgroundLearnWaitsForVerifiedSession(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	var searches atomic.Int32
	c := trade.NewClient()
	c.SetBridge(func(ctx context.Context, method, path string, body []byte) (int, string, []byte, error) {
		if strings.Contains(path, "/api/trade2/search/") || strings.Contains(path, "/api/trade2/fetch/") {
			searches.Add(1)
		}
		return http.StatusOK, "application/json", []byte(`{"id":"q","total":0,"result":[]}`), nil
	})
	srv, err := Start(c)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	srv.mu.Lock()
	srv.ExpStore = experience.NewStore(t.TempDir())
	srv.mu.Unlock()

	if c.Mode() != "webview" {
		t.Fatalf("mode=%q, want webview so the old Mode shortcut would have fired", c.Mode())
	}
	if c.SessionOK() {
		t.Fatal("unproven webview must not report SessionOK")
	}
	if srv.tradeReachable() {
		t.Fatal("background Trade2 must not start before verification")
	}

	srv.maybeIndependentLearn("Conquerors of Wraeclast")
	time.Sleep(80 * time.Millisecond)
	if n := searches.Load(); n != 0 {
		t.Fatalf("independent learn sent %d Trade2 calls before SessionOK", n)
	}

	c.MarkSessionOK(true)
	if !srv.tradeReachable() {
		t.Fatal("SessionOK should allow background learning")
	}
}
