package arbitrage

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// P1-5: CalculateFlip guards NaN/Inf and integer overflow.
func TestP1_AlvaCalculateFlipBoundsAndNaN(t *testing.T) {
	badReqs := []CalcRequest{
		{BuyRate: math.NaN(), SellRate: 10},
		{BuyRate: 10, SellRate: math.Inf(1)},
		{BuyRate: 10, SellRate: 12, Budget: math.Inf(-1)},
		{BuyRate: 1e12, SellRate: 10},
	}
	for i, req := range badReqs {
		res := CalculateFlip(req)
		if res.OK {
			t.Errorf("case %d: expected OK=false, got OK=true", i)
		}
		if _, err := json.Marshal(res); err != nil {
			t.Errorf("case %d: json.Marshal failed: %v", i, err)
		}
	}

	// Huge valid-range inputs must NOT overflow gold fees to negative.
	huge := CalculateFlip(CalcRequest{
		BuyCurrency:   "exalted",
		SellCurrency:  "chaos",
		BuyRate:       0.001,
		SellRate:      1e6,
		Budget:        1e9,
		IncludeReturn: true,
	})
	if !huge.OK {
		t.Fatalf("expected huge bounded request to succeed, got err=%q", huge.Error)
	}
	if huge.GoldCostSellLeg < 0 || huge.GoldCostReturnLeg < 0 || huge.GoldCostTotal < 0 {
		t.Fatalf("gold cost overflowed negative: %+v", huge)
	}
	if _, err := json.Marshal(huge); err != nil {
		t.Fatalf("json.Marshal huge failed: %v", err)
	}
}

// P1-7: Corrupt ledger JSON is backed up before initializing fresh ledger.
func TestP1_LedgerCorruptBackup(t *testing.T) {
	dir := t.TempDir()
	corruptData := "{not valid json!!!"
	if err := os.WriteFile(filepath.Join(dir, ledgerFileName), []byte(corruptData), 0o600); err != nil {
		t.Fatalf("write corrupt ledger: %v", err)
	}

	store := NewLedgerStore(dir)
	resp, err := store.Add(LedgerEntry{
		ItemNameTW:   "完美混沌石",
		BuyCurrency:  "exalted",
		BuyAmount:    100,
		SellCurrency: "chaos",
		SellAmount:   10,
		Quantity:     1,
	})
	if err != nil {
		t.Fatalf("Add after corrupt: %v", err)
	}
	if len(resp.Entries) != 1 {
		t.Fatalf("expected 1 new entry, got %d", len(resp.Entries))
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	foundBackup := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "arbitrage_ledger.corrupt-") && strings.HasSuffix(e.Name(), ".json") {
			b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
			if string(b) == corruptData {
				foundBackup = true
			}
		}
	}
	if !foundBackup {
		t.Fatalf("expected corrupt ledger backup file preserving original data")
	}
}

// P2-1: httpGet must NOT fallback to DirectClient on upstream 404 from ProxyClient,
// and must honor 429 Retry-After backoff.
func TestP2_HTTPGetNoDirectFallbackOnUpstream404And429Retry(t *testing.T) {
	var proxyHits, directHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := proxyHits.Add(1)
		if r.URL.Path == "/404" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("not found"))
			return
		}
		if r.URL.Path == "/429" {
			if n == 1 {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte("slow down"))
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer proxySrv.Close()

	directSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		directHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer directSrv.Close()

	svc := NewService()
	svc.HasProxy = true
	svc.ProxyClient = proxySrv.Client()
	svc.DirectClient = directSrv.Client()

	// 1. 429 with Retry-After: 1 -> retries once and succeeds.
	b, err := svc.httpGet(context.Background(), proxySrv.URL+"/429")
	if err != nil || !strings.Contains(string(b), "true") {
		t.Fatalf("expected 429 retry to succeed, err=%v body=%q", err, string(b))
	}
	if proxyHits.Load() != 2 || directHits.Load() != 0 {
		t.Fatalf("expected 2 proxy hits and 0 direct hits, got proxy=%d direct=%d", proxyHits.Load(), directHits.Load())
	}

	// 2. 404 from proxy -> returns error immediately without hitting DirectClient.
	if _, err := svc.httpGet(context.Background(), proxySrv.URL+"/404"); err == nil {
		t.Fatal("expected 404 error")
	}
	if directHits.Load() != 0 {
		t.Fatalf("must NOT hit DirectClient when proxy returned valid HTTP 404, directHits=%d", directHits.Load())
	}
}

// P2-2: Concurrent Snapshot calls are deduplicated via singleflight.
func TestP2_SnapshotSingleflight(t *testing.T) {
	svc := NewService()
	var calls atomic.Int32
	svc.FetchOverride = func(ctx context.Context, league string) (*SnapshotResponse, error) {
		calls.Add(1)
		time.Sleep(60 * time.Millisecond)
		return &SnapshotResponse{OK: true, League: league}, nil
	}

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.Snapshot(context.Background(), "Standard", false); err != nil {
				t.Errorf("Snapshot: %v", err)
			}
		}()
	}
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("expected singleflight to deduplicate 6 concurrent calls into 1, got %d", calls.Load())
	}
}
