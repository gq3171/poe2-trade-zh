package trade

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestSearchPacerSpacing(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"q1","total":1,"result":[]}`))
	}))
	defer ts.Close()

	c := NewClient()
	c.BaseURL = ts.URL
	c.MinForegroundSpacing = 80 * time.Millisecond

	t0 := time.Now()
	if _, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte("{}")); err != nil {
		t.Fatalf("first search err: %v", err)
	}
	if _, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte("{}")); err != nil {
		t.Fatalf("second search err: %v", err)
	}
	elapsed := time.Since(t0)
	if hits.Load() != 2 {
		t.Fatalf("expected 2 hits, got %d", hits.Load())
	}
	if elapsed < 70*time.Millisecond {
		t.Fatalf("expected pacer spacing >= 70ms, got %v", elapsed)
	}
}

func TestHTTP429RetryAfterAutoBackoff(t *testing.T) {
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"Rate limit exceeded; wait 1 second"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"ok","total":5,"result":[]}`))
	}))
	defer ts.Close()

	c := NewClient()
	c.BaseURL = ts.URL
	c.MinForegroundSpacing = 10 * time.Millisecond
	c.MaxRetryAfterWait = 2 * time.Second

	resp, err := c.Do(context.Background(), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte("{}"))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 calls (initial 429 + 1 retry), got %d", calls.Load())
	}
	if resp.Status != http.StatusOK {
		t.Fatalf("expected 200 after retry, got %d", resp.Status)
	}
}

func TestBackgroundYieldsToForeground(t *testing.T) {
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ok","total":1,"result":[]}`))
	}))
	defer ts.Close()

	c := NewClient()
	c.BaseURL = ts.URL
	c.MinBackgroundSpacing = 10 * time.Millisecond
	c.ForegroundYieldWindow = 100 * time.Millisecond

	// Background works when foreground is idle
	if _, err := c.Do(WithBackground(context.Background()), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte("{}")); err != nil {
		t.Fatalf("expected background call to succeed when idle, got %v", err)
	}

	// Active foreground causes background to yield immediately
	release := c.BeginForeground()
	_, err := c.Do(WithBackground(context.Background()), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte("{}"))
	if !errors.Is(err, ErrBackgroundYielded) {
		t.Fatalf("expected ErrBackgroundYielded while foreground active, got %v", err)
	}
	release()

	// Still yields during ForegroundYieldWindow
	_, err = c.Do(WithBackground(context.Background()), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte("{}"))
	if !errors.Is(err, ErrBackgroundYielded) {
		t.Fatalf("expected ErrBackgroundYielded during yield window, got %v", err)
	}

	// After yield window passes, background resumes
	time.Sleep(120 * time.Millisecond)
	if _, err := c.Do(WithBackground(context.Background()), http.MethodPost, "/api/trade2/search/poe2/Standard", []byte("{}")); err != nil {
		t.Fatalf("expected background to resume after yield window, got %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 server calls total, got %d", calls.Load())
	}
}
