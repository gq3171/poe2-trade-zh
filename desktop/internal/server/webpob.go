package server

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"poe2-price-checker/internal/webpob"
	webpobapp "poe2-price-checker/web/webpob"
)

func (s *Server) handleWebPoBAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if s.WebPoB == nil {
		s.WebPoB = webpob.NewHub()
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/webpob"), "/")
	switch {
	case r.Method == http.MethodGet && (rest == "" || rest == "session"):
		_ = json.NewEncoder(w).Encode(s.WebPoB.Status())
	case r.Method == http.MethodGet && rest == "pending":
		after := 0
		if n, err := parseNonNegInt(strings.TrimSpace(r.URL.Query().Get("after"))); err == nil {
			after = n
		}
		cmds := s.WebPoB.Pending(after)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":       true,
			"after":    after,
			"commands": cmds,
		})
	case r.Method == http.MethodPost && rest == "ack":
		defer r.Body.Close()
		var payload struct {
			Seq int `json:"seq"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&payload); err != nil || payload.Seq <= 0 {
			writeJSONErr(w, http.StatusBadRequest, "無效的步驟編號", false)
			return
		}
		s.WebPoB.Ack(payload.Seq)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "appliedSeq": payload.Seq})
	case r.Method == http.MethodPost && rest == "open":
		if r.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
			r.Body.Close()
		}
		s.WebPoB.EnsureBootstrap()
		s.fireWindow("open-webpob", "")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "action": "open-webpob"})
	case r.Method == http.MethodPost && rest == "demo":
		defer r.Body.Close()
		delay := webpob.DefaultStepDelay
		if r.Body != nil {
			var payload struct {
				DelayMs int `json:"delayMs"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&payload); err == nil && payload.DelayMs > 0 {
				if payload.DelayMs > 15_000 {
					payload.DelayMs = 15_000
				}
				delay = time.Duration(payload.DelayMs) * time.Millisecond
			}
		}
		s.WebPoB.StartDemo(delay)
		s.fireWindow("open-webpob", "")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":      true,
			"action":  "open-webpob",
			"demo":    true,
			"delayMs": int(delay / time.Millisecond),
			"total":   len(webpob.DemoSequence()),
			"noteTw":  "Agent 只走這一條配裝並逐步顯示，不會請你比較方案。這是更新路徑示範，不是完整自動配裝產生器。",
		})
	default:
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSONErr(w, http.StatusNotFound, "未知的本機配裝操作", false)
	}
}

func (s *Server) fireWindow(action, rawURL string) {
	s.mu.Lock()
	fn := s.onWindow
	s.mu.Unlock()
	if fn != nil {
		fn(action, rawURL)
	}
}

func parseNonNegInt(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errBadInt
		}
		n = n*10 + int(c-'0')
		if n > 1_000_000 {
			return 0, errBadInt
		}
	}
	return n, nil
}

type badIntError struct{}

func (badIntError) Error() string { return "invalid int" }

var errBadInt = badIntError{}

func (s *Server) serveWebPoB(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, "/webpob")
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" || strings.HasSuffix(r.URL.Path, "/") {
		rel = "index.html"
	}
	rel = path.Clean(rel)
	if rel == "." || strings.HasPrefix(rel, "..") {
		http.NotFound(w, r)
		return
	}
	root := webpobapp.Assets()
	b, err := fs.ReadFile(root, rel)
	if err != nil {
		if path.Ext(rel) == "" {
			b, err = fs.ReadFile(root, "index.html")
			rel = "index.html"
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	ctype := contentTypeForWebPoB(rel)
	if ctype != "" {
		w.Header().Set("Content-Type", ctype)
	}
	http.ServeContent(w, r, rel, time.Time{}, bytes.NewReader(b))
}

func contentTypeForWebPoB(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".webp":
		return "image/webp"
	case ".png":
		return "image/png"
	case ".woff2":
		return "font/woff2"
	case ".map":
		return "application/json"
	default:
		return ""
	}
}
