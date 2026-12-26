package meta

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestYouTubeFilterPrecisionAndBDWordBoundary(t *testing.T) {
	if containsPoE2Context("Abdomen workout routine") {
		t.Fatalf("expected 'abdomen' NOT to match 'bd' PoE2 context")
	}
	if !containsPoE2Context("新版本 BD 推薦") || !containsPoE2Context("PoE2 Spark BD guide") {
		t.Fatalf("expected standalone 'BD' to match PoE2 context")
	}

	var out []Evidence
	kws := []string{"headhunter"}
	tree := map[string]any{
		"a": map[string]any{
			"videoRenderer": map[string]any{
				"videoId": "vid1",
				"title":   map[string]any{"runs": []any{map[string]any{"text": "PoE2 Best League Starter Build"}}},
			},
		},
		"b": map[string]any{
			"videoRenderer": map[string]any{
				"videoId": "vid2",
				"title":   map[string]any{"runs": []any{map[string]any{"text": "Headhunter unboxing real life"}}},
			},
		},
		"c": map[string]any{
			"videoRenderer": map[string]any{
				"videoId": "vid3",
				"title":   map[string]any{"runs": []any{map[string]any{"text": "PoE2 Headhunter Build Showcase"}}},
			},
		},
	}
	walkYTNode(tree, &out, kws)
	if len(out) != 1 || out[0].URL != "https://www.youtube.com/watch?v=vid3" {
		t.Fatalf("expected only vid3 (matching BOTH item & PoE2 context), got %+v", out)
	}
}

func TestPoeNinjaDoesNotCachePartialFailure(t *testing.T) {
	var failOne atomic.Bool
	failOne.Store(true)
	var hits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if failOne.Load() && r.URL.Query().Get("type") == "UniqueFlasks" {
			http.Error(w, "temporary error", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"lines":[{"name":"TestItem","primaryValue":10,"sparkLine":{"totalChange":50,"data":[1,2]}}],"items":[]}`))
	}))
	defer srv.Close()

	res := NewResearcher()
	res.PoeNinjaBaseURL = srv.URL

	// First call: 6/7 succeed -> must NOT be cached
	if _, err := res.getNinjaItems(context.Background(), "TestLeague"); err != nil {
		t.Fatalf("first getNinjaItems failed: %v", err)
	}
	res.mu.Lock()
	_, cached := res.ninjaCache["testleague"]
	res.mu.Unlock()
	if cached {
		t.Fatalf("partial poe.ninja result should NOT have been cached")
	}

	// Second call: 7/7 succeed -> MUST be cached
	failOne.Store(false)
	if _, err := res.getNinjaItems(context.Background(), "TestLeague"); err != nil {
		t.Fatalf("second getNinjaItems failed: %v", err)
	}
	res.mu.Lock()
	_, cached = res.ninjaCache["testleague"]
	res.mu.Unlock()
	if !cached {
		t.Fatalf("complete poe.ninja result should have been cached")
	}
}

func TestResultCacheBoundedAndEvictsExpired(t *testing.T) {
	r := NewResearcher()
	r.resultCache = map[string]resultCacheEntry{
		"expired": {fetchedAt: time.Now().Add(-ResultCacheTTL - time.Minute), result: &Result{Item: "old"}},
	}
	for i := 0; i < maxResultCacheEntries+25; i++ {
		r.storeResultCache(fmt.Sprintf("k-%d", i), &Result{Item: fmt.Sprintf("i-%d", i)})
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.resultCache["expired"]; ok {
		t.Fatalf("expected expired cache entry to be evicted")
	}
	if len(r.resultCache) > maxResultCacheEntries {
		t.Fatalf("expected resultCache <= %d entries, got %d", maxResultCacheEntries, len(r.resultCache))
	}
}
