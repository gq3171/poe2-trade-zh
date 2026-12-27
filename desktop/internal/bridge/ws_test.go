package bridge

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestOriginRejection(t *testing.T) {
	srv, err := StartOn("127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("StartOn failed: %v", err)
	}
	defer srv.Close()

	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	hdr := http.Header{"Origin": []string{"https://evil.example"}}
	_, resp, err := dialer.Dial("ws://"+srv.Addr()+"/bridge", hdr)
	if err == nil {
		t.Fatal("expected non-extension origin to be rejected")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden, got resp=%v err=%v", resp, err)
	}
}

func TestExtensionTradeFetchRoundTrip(t *testing.T) {
	statusCh := make(chan bool, 4)
	srv, err := StartOn("127.0.0.1:0", func(connected bool) {
		statusCh <- connected
	})
	if err != nil {
		t.Fatalf("StartOn failed: %v", err)
	}
	defer srv.Close()

	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	hdr := http.Header{"Origin": []string{"chrome-extension://abcdefghijklmnop"}}
	conn, _, err := dialer.Dial("ws://"+srv.Addr()+"/bridge", hdr)
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}
	defer conn.Close()

	if err := conn.WriteJSON(wsHello{Type: "hello", Client: ExpectedClientID, Version: "1.3.0"}); err != nil {
		t.Fatalf("hello failed: %v", err)
	}

	select {
	case st := <-statusCh:
		if !st {
			t.Fatal("expected connected=true")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for connected status")
	}

	// Simulate extension service worker replying to trade_fetch
	go func() {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var req wsRequest
		_ = json.Unmarshal(data, &req)
		if req.Type == "trade_fetch" {
			_ = conn.WriteJSON(wsResponse{
				ID:          req.ID,
				Type:        "trade_result",
				Status:      200,
				ContentType: "application/json",
				Body:        `{"id":"ext123","total":99,"result":[]}`,
			})
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	status, ct, body, err := srv.Fetch(ctx, "POST", "/api/trade2/search/poe2/Conquerors%20of%20Wraeclast", []byte("{}"))
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if status != 200 || ct != "application/json" || string(body) != `{"id":"ext123","total":99,"result":[]}` {
		t.Fatalf("unexpected result: status=%d ct=%q body=%s", status, ct, string(body))
	}
}
