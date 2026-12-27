package bridge

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestP1_AllowedTrade2PathStrictAllowlist(t *testing.T) {
	allowed := []struct {
		method string
		path   string
	}{
		{"POST", "/api/trade2/search/poe2/Conquerors%20of%20Wraeclast"},
		{"GET", "/api/trade2/fetch/abc123,def456?query=q1&realm=poe2"},
		{"GET", "/api/trade2/data/stats"},
		{"GET", "/api/trade2/data/leagues"},
	}
	for _, tc := range allowed {
		if !IsAllowedTrade2Path(tc.method, tc.path) {
			t.Errorf("expected allowed: %s %s", tc.method, tc.path)
		}
	}

	blocked := []struct {
		method string
		path   string
	}{
		{"POST", "/api/trade2/whisper"},
		{"GET", "/api/trade2/whisper"},
		{"POST", "/api/trade2/exchange/poe2/Standard"},
		{"POST", "/api/trade2/fetch/abc123"},
		{"GET", "/api/trade2/search/../../account"},
		{"GET", "/api/trade2/search/%2e%2e/whisper"},
		{"GET", "/api/trade2/search/poe2%2f..%2fwhisper"},
		{"GET", "/api/trade2/data/stats@evil.com"},
		{"GET", "/api/trade2//data/stats"},
		{"GET", "/api/trade2/data/stats#frag"},
		{"GET", "/api/account/profile"},
		{"DELETE", "/api/trade2/search/poe2/Standard"},
	}
	for _, tc := range blocked {
		if IsAllowedTrade2Path(tc.method, tc.path) {
			t.Errorf("expected BLOCKED: %s %s", tc.method, tc.path)
		}
	}
}

func TestP1_HandshakeRequiredAndHijackPrevented(t *testing.T) {
	srv, err := StartOn("127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("StartOn: %v", err)
	}
	defer srv.Close()

	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}

	// 1. Rogue extension sends wrong client ID -> rejected, never becomes connected.
	rogue, _, err := dialer.Dial("ws://"+srv.Addr()+"/bridge", http.Header{"Origin": []string{"chrome-extension://rogueextensionid"}})
	if err != nil {
		t.Fatalf("Dial rogue: %v", err)
	}
	_ = rogue.WriteJSON(wsHello{Type: "hello", Client: "some-other-ext", Version: "1.0.0"})
	time.Sleep(80 * time.Millisecond)
	if srv.Connected() {
		t.Fatal("rogue extension with wrong client must NOT become connected")
	}
	_ = rogue.Close()

	// 2. Legitimate local unpacked extension A authenticates.
	extA, _, err := dialer.Dial("ws://"+srv.Addr()+"/bridge", http.Header{"Origin": []string{"chrome-extension://localunpackedid"}})
	if err != nil {
		t.Fatalf("Dial extA: %v", err)
	}
	defer extA.Close()
	if err := extA.WriteJSON(wsHello{Type: "hello", Client: ExpectedClientID, Version: "1.3.0"}); err != nil {
		t.Fatalf("extA hello: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !srv.Connected() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if !srv.Connected() {
		t.Fatal("expected extA to be connected")
	}

	// 3. Another non-official extension B attempts to hijack active extA -> rejected, extA stays active.
	extB, _, err := dialer.Dial("ws://"+srv.Addr()+"/bridge", http.Header{"Origin": []string{"chrome-extension://anotherunpackedid"}})
	if err != nil {
		t.Fatalf("Dial extB: %v", err)
	}
	_ = extB.WriteJSON(wsHello{Type: "hello", Client: ExpectedClientID, Version: "1.3.0"})
	// extB should be closed by server.
	_ = extB.SetReadDeadline(time.Now().Add(1 * time.Second))
	if _, _, err := extB.ReadMessage(); err == nil {
		t.Fatal("expected hijacking extB connection to be closed by server")
	}
	_ = extB.Close()

	// Verify extA is still the active connection and forwards rate-limit headers (P2-3).
	go func() {
		_, data, err := extA.ReadMessage()
		if err != nil {
			return
		}
		var req wsRequest
		_ = json.Unmarshal(data, &req)
		if req.Type == "trade_fetch" {
			_ = extA.WriteJSON(wsResponse{
				ID:             req.ID,
				Type:           "trade_result",
				Status:         429,
				ContentType:    "application/json",
				Body:           `{"error":{"message":"Rate limit exceeded"}}`,
				RetryAfter:     "4",
				RateLimit:      "8:10:60",
				RateLimitState: "9:10:4",
			})
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, _, _, hdr, err := srv.FetchWithHeaders(ctx, "GET", "/api/trade2/data/stats", nil)
	if err != nil {
		t.Fatalf("FetchWithHeaders: %v", err)
	}
	if st != 429 || hdr.Get("Retry-After") != "4" || hdr.Get("X-Rate-Limit-Ip-State") != "9:10:4" {
		t.Fatalf("expected 429 + forwarded rate-limit headers, got status=%d hdr=%v", st, hdr)
	}
}
