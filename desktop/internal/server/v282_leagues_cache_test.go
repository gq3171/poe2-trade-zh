package server

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"poe2-price-checker/internal/trade"
)

func TestLeaguesServedFromMemoryCache(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	var calls atomic.Int32
	tc := trade.NewClient()
	tc.SetExtensionBridge(func(ctx context.Context, method, path string, body []byte) (int, string, []byte, error) {
		if strings.Contains(path, "/data/leagues") {
			calls.Add(1)
			return 200, "application/json", []byte(`{"result":[{"id":"Standard"}]}`), nil
		}
		return 200, "application/json", []byte(`{"id":"q","total":0,"result":[]}`), nil
	}, func() bool { return true })
	srv, err := Start(tc)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	for i := 0; i < 3; i++ {
		resp, err := http.Get(srv.URL() + "/api/trade2/data/leagues")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || string(b) != `{"result":[{"id":"Standard"}]}` {
			t.Fatalf("leagues response %d %s", resp.StatusCode, b)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 upstream leagues call across 3 requests, got %d", calls.Load())
	}
}
