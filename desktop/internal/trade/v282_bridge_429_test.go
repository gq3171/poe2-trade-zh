package trade

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestBridge429RetriesOnceTransparently(t *testing.T) {
	var calls atomic.Int32
	c := NewClient()
	c.MinForegroundSpacing = time.Millisecond
	c.SetExtensionBridge(func(ctx context.Context, method, path string, body []byte) (int, string, []byte, error) {
		if calls.Add(1) == 1 {
			return http.StatusTooManyRequests, "application/json", []byte(`{"error":{"code":3,"message":"Rate limit exceeded; Please wait 1 seconds before trying again."}}`), nil
		}
		return http.StatusOK, "application/json", []byte(`{"id":"ok","result":[]}`), nil
	}, func() bool { return true })
	resp, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != http.StatusOK || calls.Load() != 2 {
		t.Fatalf("expected transparent retry success, status=%d calls=%d", resp.Status, calls.Load())
	}
}

func TestForeground429LongWaitIsNotRetriedEarly(t *testing.T) {
	var calls atomic.Int32
	c := NewClient()
	c.MinForegroundSpacing = time.Millisecond
	c.SetExtensionBridge(func(ctx context.Context, method, path string, body []byte) (int, string, []byte, error) {
		calls.Add(1)
		return http.StatusTooManyRequests, "application/json", []byte(`{"error":{"message":"Rate limit exceeded; Please wait 60 seconds before trying again."}}`), nil
	}, func() bool { return true })
	start := time.Now()
	resp, err := c.Do(context.Background(), http.MethodGet, "/api/trade2/fetch/abc?realm=poe2", nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != http.StatusTooManyRequests || calls.Load() != 1 {
		t.Fatalf("expected single 429 without early retry, status=%d calls=%d", resp.Status, calls.Load())
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("long cooldown should be surfaced immediately")
	}
}
