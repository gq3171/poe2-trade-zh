package bridge

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	DefaultAddr             = "127.0.0.1:47821"
	OfficialEdgeExtensionID = "pghjledpbgckfelaoachdkekabfmajpi"
	ExpectedClientID        = "poe2-trade-zh-ext"
	heartbeatEvery          = 20 * time.Second
	fetchTimeout            = 15 * time.Second
	handshakeTimeout        = 3 * time.Second
)

type wsRequest struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Method string `json:"method,omitempty"`
	Path   string `json:"path,omitempty"`
	Body   string `json:"body,omitempty"`
}

type wsHello struct {
	Type    string `json:"type"`
	Client  string `json:"client"`
	Version string `json:"version"`
	Token   string `json:"token,omitempty"`
}

type wsResponse struct {
	ID             string `json:"id"`
	Type           string `json:"type"`
	Status         int    `json:"status"`
	ContentType    string `json:"contentType"`
	Body           string `json:"body"`
	Error          string `json:"error"`
	RetryAfter     string `json:"retryAfter,omitempty"`
	RateLimit      string `json:"rateLimit,omitempty"`
	RateLimitState string `json:"rateLimitState,omitempty"`
	CfMitigated    string `json:"cfMitigated,omitempty"`
	Via            string `json:"via,omitempty"`
}

// Server accepts a local WebSocket connection from the PoE2 browser extension
// and forwards read-only /api/trade2/* fetches through the user's authenticated browser session.
type Server struct {
	ln   net.Listener
	srv  *http.Server
	addr string

	// AllowedExtensionIDs, when non-empty, restricts connections to those IDs plus OfficialEdgeExtensionID.
	AllowedExtensionIDs []string
	// RequireToken, when non-empty, requires the extension hello handshake to include this shared token.
	RequireToken string

	connMu            sync.Mutex
	writeMu           sync.Mutex
	conn              *websocket.Conn
	connOrigin        string
	connAuthenticated bool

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

// Connected reports whether an authenticated extension service worker is currently connected.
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
	s.connOrigin = ""
	s.connAuthenticated = false
	s.connMu.Unlock()
	if c != nil {
		_ = c.Close()
	}
	if s.srv != nil {
		return s.srv.Close()
	}
	return nil
}

func extractExtensionID(origin string) (string, bool) {
	o := strings.ToLower(strings.TrimSpace(origin))
	var rest string
	switch {
	case strings.HasPrefix(o, "chrome-extension://"):
		rest = strings.TrimPrefix(o, "chrome-extension://")
	case strings.HasPrefix(o, "extension://"):
		rest = strings.TrimPrefix(o, "extension://")
	default:
		return "", false
	}
	if idx := strings.IndexAny(rest, "/:?#"); idx >= 0 {
		rest = rest[:idx]
	}
	if rest == "" || len(rest) > 64 {
		return "", false
	}
	for _, ch := range rest {
		if !((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_') {
			return "", false
		}
	}
	return rest, true
}

func isOfficialEdgeExtension(origin string) bool {
	id, ok := extractExtensionID(origin)
	return ok && id == OfficialEdgeExtensionID
}

func (s *Server) isAllowedOrigin(origin string) bool {
	id, ok := extractExtensionID(origin)
	if !ok {
		return false
	}
	if len(s.AllowedExtensionIDs) == 0 {
		return true
	}
	if id == OfficialEdgeExtensionID {
		return true
	}
	for _, allowed := range s.AllowedExtensionIDs {
		if strings.EqualFold(strings.TrimSpace(allowed), id) {
			return true
		}
	}
	return false
}

// IsAllowedTrade2Path validates that a proxied path targets ONLY read-only Trade2 API endpoints
// (/api/trade2/search/*, /api/trade2/fetch/*, /api/trade2/data/*) and blocks traversal or /whisper.
func IsAllowedTrade2Path(method, rawPath string) bool {
	if rawPath == "" || len(rawPath) > 4096 {
		return false
	}
	if !strings.HasPrefix(rawPath, "/api/trade2/") {
		return false
	}
	for _, r := range rawPath {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	low := strings.ToLower(rawPath)
	if strings.Contains(low, "..") || strings.Contains(low, "%2e") ||
		strings.Contains(low, "%2f") || strings.Contains(low, "%5c") ||
		strings.Contains(low, "\\") || strings.Contains(low, "//") ||
		strings.Contains(low, "@") || strings.Contains(low, "#") {
		return false
	}
	u, err := url.Parse(rawPath)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" {
		return false
	}
	p := u.Path
	if strings.Contains(p, "..") || strings.Contains(p, "//") || strings.Contains(p, "\\") {
		return false
	}
	switch method {
	case http.MethodPost:
		return strings.HasPrefix(p, "/api/trade2/search/") && len(p) > len("/api/trade2/search/")
	case http.MethodGet:
		return (strings.HasPrefix(p, "/api/trade2/search/") && len(p) > len("/api/trade2/search/")) ||
			(strings.HasPrefix(p, "/api/trade2/fetch/") && len(p) > len("/api/trade2/fetch/")) ||
			(strings.HasPrefix(p, "/api/trade2/data/") && len(p) > len("/api/trade2/data/"))
	default:
		return false
	}
}

// canReplaceLocked reports whether an incoming connection may replace the active one.
// Caller must hold connMu.
//
// Rules:
//   - no active connection, or the same extension origin reconnecting: allow
//   - the official Edge Store extension may replace a non-official active connection
//   - an official-store active connection is never replaced by a different origin
//   - an authenticated (v1.3.0+ hello) active connection is never replaced by a different origin
//   - an authenticated incoming connection may replace an unauthenticated legacy connection
//   - otherwise an unauthenticated legacy connection may be replaced (pre-v3.1.2 reconnect behavior)
func (s *Server) canReplaceLocked(origin string, authenticated bool) bool {
	if s.conn == nil || s.connOrigin == origin {
		return true
	}
	incomingOfficial := isOfficialEdgeExtension(origin)
	oldOfficial := isOfficialEdgeExtension(s.connOrigin)
	if oldOfficial {
		return false
	}
	if incomingOfficial {
		return true
	}
	if s.connAuthenticated {
		return false
	}
	if authenticated {
		return true
	}
	return true
}

func (s *Server) promoteLocked(conn *websocket.Conn, origin string, authenticated bool) *websocket.Conn {
	old := s.conn
	s.conn = conn
	s.connOrigin = origin
	s.connAuthenticated = authenticated
	return old
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	origin := strings.ToLower(strings.TrimSpace(r.Header.Get("Origin")))
	if !s.isAllowedOrigin(origin) {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	upgrader := websocket.Upgrader{
		CheckOrigin: func(req *http.Request) bool {
			return s.isAllowedOrigin(req.Header.Get("Origin"))
		},
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(8 << 20)

	promoted := false

	if s.RequireToken != "" {
		// Strict mode: require hello + matching client + token before promoting.
		_ = conn.SetReadDeadline(time.Now().Add(handshakeTimeout))
		_, firstMsg, err := conn.ReadMessage()
		if err != nil {
			_ = conn.Close()
			return
		}
		var hello wsHello
		if err := json.Unmarshal(firstMsg, &hello); err != nil ||
			hello.Type != "hello" ||
			hello.Client != ExpectedClientID ||
			subtle.ConstantTimeCompare([]byte(hello.Token), []byte(s.RequireToken)) != 1 {
			_ = conn.Close()
			return
		}
		_ = conn.SetReadDeadline(time.Time{})

		s.connMu.Lock()
		if !s.canReplaceLocked(origin, true) {
			s.connMu.Unlock()
			_ = conn.Close()
			return
		}
		old := s.promoteLocked(conn, origin, true)
		s.connMu.Unlock()
		if old != nil && old != conn {
			_ = old.Close()
		}
		promoted = true
	} else {
		// Default mode: accept legacy extensions (v1.2.1 sends {type:"hello", version:"1.2.1"}
		// with no client id, and may otherwise sit idle) as soon as the origin is allowed,
		// unless a different origin already holds an authenticated or official-store session.
		s.connMu.Lock()
		if !s.canReplaceLocked(origin, false) {
			s.connMu.Unlock()
			_ = conn.Close()
			return
		}
		old := s.promoteLocked(conn, origin, false)
		s.connMu.Unlock()
		if old != nil && old != conn {
			_ = old.Close()
		}
		promoted = true
	}

	if promoted && s.onStatus != nil {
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
			s.connOrigin = ""
			s.connAuthenticated = false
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
		switch resp.Type {
		case "ping":
			s.writeMu.Lock()
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			_ = conn.WriteJSON(wsRequest{Type: "pong"})
			s.writeMu.Unlock()
			continue
		case "pong":
			continue
		case "hello":
			var hello wsHello
			if err := json.Unmarshal(data, &hello); err != nil {
				continue
			}
			client := strings.TrimSpace(hello.Client)
			// Legacy v1.1.0–v1.2.2 hello has no client id. Keep the connection, but do not mark it authenticated.
			if client == "" {
				continue
			}
			if client != ExpectedClientID {
				return
			}
			if s.RequireToken != "" && subtle.ConstantTimeCompare([]byte(hello.Token), []byte(s.RequireToken)) != 1 {
				return
			}

			s.connMu.Lock()
			if s.conn == conn {
				s.connAuthenticated = true
				s.connMu.Unlock()
				continue
			}
			// This socket was not active. An authenticated v1.3.0+ client may replace
			// an unauthenticated legacy connection from another origin.
			if !s.canReplaceLocked(origin, true) {
				s.connMu.Unlock()
				return
			}
			old := s.promoteLocked(conn, origin, true)
			s.connMu.Unlock()
			if old != nil && old != conn {
				_ = old.Close()
			}
			if s.onStatus != nil {
				s.onStatus(true)
			}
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

// Fetch forwards a read-only /api/trade2/* request to the connected browser extension.
func (s *Server) Fetch(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
	st, ct, respBody, _, err := s.FetchWithHeaders(ctx, method, pathWithQuery, body)
	return st, ct, respBody, err
}

// FetchWithHeaders forwards a read-only /api/trade2/* request and returns rate-limit headers.
func (s *Server) FetchWithHeaders(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, http.Header, error) {
	if !IsAllowedTrade2Path(method, pathWithQuery) {
		return 0, "", nil, nil, errors.New("invalid trade2 path")
	}
	s.connMu.Lock()
	conn := s.conn
	s.connMu.Unlock()
	if conn == nil {
		return 0, "", nil, nil, errors.New("extension not connected")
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
		return 0, "", nil, nil, err
	}

	timer := time.NewTimer(fetchTimeout)
	defer timer.Stop()

	select {
	case resp := <-ch:
		if resp.Error != "" {
			return 0, "", nil, nil, errors.New(resp.Error)
		}
		if resp.Status <= 0 {
			return 0, "", nil, nil, errors.New("empty status from extension")
		}
		hdr := http.Header{}
		if resp.RetryAfter != "" {
			hdr.Set("Retry-After", resp.RetryAfter)
		}
		if resp.RateLimit != "" {
			hdr.Set("X-Rate-Limit-Ip", resp.RateLimit)
		}
		if resp.RateLimitState != "" {
			hdr.Set("X-Rate-Limit-Ip-State", resp.RateLimitState)
		}
		if resp.CfMitigated != "" {
			hdr.Set("cf-mitigated", resp.CfMitigated)
		}
		if resp.Via != "" {
			hdr.Set("X-Poe2-Bridge-Via", resp.Via)
		}
		return resp.Status, resp.ContentType, []byte(resp.Body), hdr, nil
	case <-timer.C:
		return 0, "", nil, nil, errors.New("extension bridge timeout")
	case <-ctx.Done():
		return 0, "", nil, nil, ctx.Err()
	}
}
