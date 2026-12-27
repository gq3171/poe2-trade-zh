package bridge

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func dialExt(t *testing.T, srv *Server, origin string) *websocket.Conn {
	t.Helper()
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	conn, _, err := dialer.Dial("ws://"+srv.Addr()+"/bridge", http.Header{"Origin": []string{origin}})
	if err != nil {
		t.Fatalf("Dial %s: %v", origin, err)
	}
	return conn
}

func waitConnected(t *testing.T, srv *Server, want bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if srv.Connected() == want {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("Connected()=%v, want %v", srv.Connected(), want)
}

func serveOneFetch(conn *websocket.Conn, body string) {
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var req wsRequest
			_ = json.Unmarshal(data, &req)
			if req.Type == "ping" {
				_ = conn.WriteJSON(map[string]string{"type": "pong"})
				continue
			}
			if req.Type == "trade_fetch" {
				_ = conn.WriteJSON(wsResponse{
					ID:          req.ID,
					Type:        "trade_result",
					Status:      200,
					ContentType: "application/json",
					Body:        body,
				})
				return
			}
		}
	}()
}

func fetchOK(t *testing.T, srv *Server) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, _, body, _, err := srv.FetchWithHeaders(ctx, "GET", "/api/trade2/data/stats", nil)
	if err != nil {
		t.Fatalf("FetchWithHeaders: %v", err)
	}
	if st != 200 || string(body) != `{"ok":true}` {
		t.Fatalf("unexpected fetch status=%d body=%s", st, body)
	}
}

// Legacy v1.2.1 sends {type:"hello", version:"1.2.1"} without a client id, then answers fetches.
func TestLegacyV121HelloWithoutClientConnectsAndFetches(t *testing.T) {
	srv, err := StartOn("127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("StartOn: %v", err)
	}
	defer srv.Close()

	conn := dialExt(t, srv, "chrome-extension://legacyv121extensionid")
	defer conn.Close()
	if err := conn.WriteJSON(map[string]string{"type": "hello", "version": "1.2.1"}); err != nil {
		t.Fatalf("legacy hello: %v", err)
	}
	waitConnected(t, srv, true)
	serveOneFetch(conn, `{"ok":true}`)
	fetchOK(t, srv)
}

// Legacy client that sends no hello and only replies to ping / waits for fetch.
func TestLegacyIdleOrPingOnlyConnectsAndFetches(t *testing.T) {
	srv, err := StartOn("127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("StartOn: %v", err)
	}
	defer srv.Close()

	conn := dialExt(t, srv, "chrome-extension://legacyidleextensionid")
	defer conn.Close()
	waitConnected(t, srv, true)

	if err := conn.WriteJSON(map[string]string{"type": "ping"}); err != nil {
		t.Fatalf("ping: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("expected pong: %v", err)
	}
	var msg wsRequest
	_ = json.Unmarshal(data, &msg)
	if msg.Type != "pong" {
		t.Fatalf("expected pong reply, got %s", data)
	}

	serveOneFetch(conn, `{"ok":true}`)
	fetchOK(t, srv)
}

func TestV130HelloAuthenticatesAndLegacyCannotHijack(t *testing.T) {
	srv, err := StartOn("127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("StartOn: %v", err)
	}
	defer srv.Close()

	modern := dialExt(t, srv, "chrome-extension://modernv130extensionid")
	defer modern.Close()
	if err := modern.WriteJSON(wsHello{Type: "hello", Client: ExpectedClientID, Version: "1.3.0"}); err != nil {
		t.Fatalf("hello: %v", err)
	}
	waitConnected(t, srv, true)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		srv.connMu.Lock()
		auth := srv.connAuthenticated
		srv.connMu.Unlock()
		if auth {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	srv.connMu.Lock()
	auth := srv.connAuthenticated
	srv.connMu.Unlock()
	if !auth {
		t.Fatal("expected v1.3.0 hello to mark connection authenticated")
	}

	legacy := dialExt(t, srv, "chrome-extension://unrelatedlegacyextid")
	defer legacy.Close()
	_ = legacy.WriteJSON(map[string]string{"type": "hello", "version": "1.2.1"})
	_ = legacy.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
	if _, _, err := legacy.ReadMessage(); err == nil {
		t.Fatal("unauthenticated legacy extension must not stay connected after trying to hijack authenticated session")
	}

	serveOneFetch(modern, `{"ok":true}`)
	fetchOK(t, srv)
}

func TestAuthenticatedClientReplacesLegacy(t *testing.T) {
	srv, err := StartOn("127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("StartOn: %v", err)
	}
	defer srv.Close()

	legacy := dialExt(t, srv, "chrome-extension://legacyfirstextension")
	defer legacy.Close()
	_ = legacy.WriteJSON(map[string]string{"type": "hello", "version": "1.2.1"})
	waitConnected(t, srv, true)

	modern := dialExt(t, srv, "chrome-extension://modernlaterextension")
	defer modern.Close()
	if err := modern.WriteJSON(wsHello{Type: "hello", Client: ExpectedClientID, Version: "1.3.0"}); err != nil {
		t.Fatalf("modern hello: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		srv.connMu.Lock()
		ok := srv.connOrigin == "chrome-extension://modernlaterextension" && srv.connAuthenticated
		srv.connMu.Unlock()
		if ok {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	srv.connMu.Lock()
	ok := srv.connOrigin == "chrome-extension://modernlaterextension" && srv.connAuthenticated
	srv.connMu.Unlock()
	if !ok {
		t.Fatal("authenticated v1.3.0 connection should replace unauthenticated legacy connection")
	}

	serveOneFetch(modern, `{"ok":true}`)
	fetchOK(t, srv)
}

func TestWrongClientHelloRejected(t *testing.T) {
	srv, err := StartOn("127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("StartOn: %v", err)
	}
	defer srv.Close()

	rogue := dialExt(t, srv, "chrome-extension://rogueextensionid")
	defer rogue.Close()
	_ = rogue.WriteJSON(wsHello{Type: "hello", Client: "some-other-ext", Version: "1.0.0"})
	waitConnected(t, srv, false)
}

func TestRequireTokenRejectsLegacyWithoutHelloToken(t *testing.T) {
	srv, err := StartOn("127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("StartOn: %v", err)
	}
	defer srv.Close()
	srv.RequireToken = "shared-secret"

	legacy := dialExt(t, srv, "chrome-extension://legacytokenextension")
	defer legacy.Close()
	_ = legacy.WriteJSON(map[string]string{"type": "hello", "version": "1.2.1"})
	waitConnected(t, srv, false)

	idle := dialExt(t, srv, "chrome-extension://idletokenextension")
	defer idle.Close()
	time.Sleep(handshakeTimeout + 400*time.Millisecond)
	if srv.Connected() {
		t.Fatal("legacy client without hello+token must be rejected when RequireToken is set")
	}

	good := dialExt(t, srv, "chrome-extension://goodtokenextension")
	defer good.Close()
	if err := good.WriteJSON(wsHello{Type: "hello", Client: ExpectedClientID, Version: "1.3.0", Token: "shared-secret"}); err != nil {
		t.Fatalf("token hello: %v", err)
	}
	waitConnected(t, srv, true)
}
