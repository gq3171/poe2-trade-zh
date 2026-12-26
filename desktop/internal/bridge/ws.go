package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	DefaultAddr    = "127.0.0.1:47821"
	heartbeatEvery = 20 * time.Second
	fetchTimeout   = 15 * time.Second
)

type wsRequest struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Method string `json:"method,omitempty"`
	Path   string `json:"path,omitempty"`
	Body   string `json:"body,omitempty"`
}

type wsResponse struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Status      int    `json:"status"`
	ContentType string `json:"contentType"`
	Body        string `json:"body"`
	Error       string `json:"error"`
}

// Server accepts a local WebSocket connection from the PoE2 browser extension
// and forwards /api/trade2/* fetches through the user's authenticated browser session.
type Server struct {
	ln   net.Listener
	srv  *http.Server
	addr string

	connMu  sync.Mutex
	writeMu sync.Mutex
	conn    *websocket.Conn

	pendingMu sync.Mutex
	seq       atomic.Uint64
	pending   map[string]chan wsResponse

	onStatus func(connected bool)
}

// Start binds the default localhost bridge address (127.0.0.1:47821).
func Start(onStatus func(connected bool)) (*Server, error) {
	return StartOn(DefaultAddr, onStatus)
}

// StartOn binds the given localhost address (e.g. "127.0.0.1:0" for tests).
func StartOn(listenAddr string, onStatus func(connected bool)) (*Server, error) {
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return nil, err
	}
	s := &Server{
		ln:       ln,
		addr:     ln.Addr().String(),
		pending:  make(map[string]chan wsResponse),
		onStatus: onStatus,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/bridge", s.handleWS)
	s.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		_ = s.srv.Serve(ln)
	}()
	return s, nil
}

// Addr returns the bound host:port.
func (s *Server) Addr() string {
	return s.addr
}

// Connected reports whether an extension service worker is currently connected.
func (s *Server) Connected() bool {
	s.connMu.Lock()
	defer s.connMu.Unlock()
	return s.conn != nil
}

// Close shuts down the WebSocket bridge server and closes any active connection.
func (s *Server) Close() error {
	s.connMu.Lock()
	c := s.conn
	s.conn = nil
	s.connMu.Unlock()
	if c != nil {
		_ = c.Close()
	}
	if s.srv != nil {
		return s.srv.Close()
	}
	return nil
}

func isAllowedExtensionOrigin(origin string) bool {
	o := strings.ToLower(strings.TrimSpace(origin))
	return strings.HasPrefix(o, "chrome-extension://") || strings.HasPrefix(o, "extension://")
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if !isAllowedExtensionOrigin(r.Header.Get("Origin")) {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	upgrader := websocket.Upgrader{
		CheckOrigin: func(req *http.Request) bool {
			return isAllowedExtensionOrigin(req.Header.Get("Origin"))
		},
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(8 << 20)

	s.connMu.Lock()
	old := s.conn
	s.conn = conn
	s.connMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	if s.onStatus != nil {
		s.onStatus(true)
	}

	stopPing := make(chan struct{})
	go s.pingLoop(conn, stopPing)

	defer func() {
		close(stopPing)
		_ = conn.Close()
		s.connMu.Lock()
		changed := false
		if s.conn == conn {
			s.conn = nil
			changed = true
		}
		s.connMu.Unlock()
		if changed {
			s.failAllPending("extension disconnected")
			if s.onStatus != nil {
				s.onStatus(false)
			}
		}
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var resp wsResponse
		if err := json.Unmarshal(data, &resp); err != nil {
			continue
		}
		if resp.Type == "pong" || resp.Type == "hello" {
			continue
		}
		if resp.ID == "" {
			continue
		}
		s.pendingMu.Lock()
		ch, ok := s.pending[resp.ID]
		if ok {
			delete(s.pending, resp.ID)
		}
		s.pendingMu.Unlock()
		if ok {
			ch <- resp
		}
	}
}

func (s *Server) pingLoop(conn *websocket.Conn, stop <-chan struct{}) {
	ticker := time.NewTicker(heartbeatEvery)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			s.writeMu.Lock()
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			err := conn.WriteJSON(wsRequest{Type: "ping"})
			s.writeMu.Unlock()
			if err != nil {
				_ = conn.Close()
				return
			}
		}
	}
}

func (s *Server) failAllPending(reason string) {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	for id, ch := range s.pending {
		delete(s.pending, id)
		ch <- wsResponse{ID: id, Error: reason}
	}
}

// Fetch forwards a /api/trade2/* request to the connected browser extension.
func (s *Server) Fetch(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
	if !strings.HasPrefix(pathWithQuery, "/api/trade2/") {
		return 0, "", nil, errors.New("invalid trade2 path")
	}
	s.connMu.Lock()
	conn := s.conn
	s.connMu.Unlock()
	if conn == nil {
		return 0, "", nil, errors.New("extension not connected")
	}

	id := fmt.Sprintf("ext_%d", s.seq.Add(1))
	ch := make(chan wsResponse, 1)

	s.pendingMu.Lock()
	s.pending[id] = ch
	s.pendingMu.Unlock()

	defer func() {
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
	}()

	req := wsRequest{
		ID:     id,
		Type:   "trade_fetch",
		Method: method,
		Path:   pathWithQuery,
		Body:   string(body),
	}

	s.writeMu.Lock()
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	err := conn.WriteJSON(req)
	s.writeMu.Unlock()
	if err != nil {
		return 0, "", nil, err
	}

	timer := time.NewTimer(fetchTimeout)
	defer timer.Stop()

	select {
	case resp := <-ch:
		if resp.Error != "" {
			return 0, "", nil, errors.New(resp.Error)
		}
		if resp.Status <= 0 {
			return 0, "", nil, errors.New("empty status from extension")
		}
		return resp.Status, resp.ContentType, []byte(resp.Body), nil
	case <-timer.C:
		return 0, "", nil, errors.New("extension bridge timeout")
	case <-ctx.Done():
		return 0, "", nil, ctx.Err()
	}
}
