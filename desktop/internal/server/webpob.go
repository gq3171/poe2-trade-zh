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
	s.bindWebPoBAI()
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/webpob"), "/")
	switch {
	case r.Method == http.MethodGet && (rest == "" || rest == "session"):
		_ = json.NewEncoder(w).Encode(s.WebPoB.Status())
	case r.Method == http.MethodGet && rest == "pending":
		after := 0
		if n, err := parseNonNegInt(strings.TrimSpace(r.URL.Query().Get("after"))); err == nil {
			after = n
		}
		clientGen := -1
		if raw := strings.TrimSpace(r.URL.Query().Get("generation")); raw != "" {
			if n, err := parseNonNegInt(raw); err == nil {
				clientGen = n
			}
		}
		cmds := s.WebPoB.PendingFor(after, clientGen)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":         true,
			"after":      after,
			"generation": s.WebPoB.Generation(),
			"reset":      clientGen >= 0 && clientGen != s.WebPoB.Generation() && s.WebPoB.Generation() > 0,
			"commands":   cmds,
		})
	case r.Method == http.MethodPost && rest == "ack":
		defer r.Body.Close()
		var payload struct {
			Seq        int `json:"seq"`
			Generation int `json:"generation"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&payload); err != nil || payload.Seq <= 0 {
			writeJSONErr(w, http.StatusBadRequest, "無效的步驟編號", false)
			return
		}
		s.WebPoB.AckGen(payload.Seq, payload.Generation)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "appliedSeq": payload.Seq})
	case r.Method == http.MethodPost && rest == "calc":
		defer r.Body.Close()
		var payload struct {
			Seq                 int     `json:"seq"`
			Generation          int     `json:"generation"`
			Available           bool    `json:"available"`
			DPS                 float64 `json:"dps"`
			Life                float64 `json:"life"`
			EnergyShield        float64 `json:"energyShield"`
			EffectiveHP         float64 `json:"effectiveHP"`
			FireRes             float64 `json:"fireRes"`
			ColdRes             float64 `json:"coldRes"`
			LightningRes        float64 `json:"lightningRes"`
			ChaosRes            float64 `json:"chaosRes"`
			Armour              float64 `json:"armour"`
			Evasion             float64 `json:"evasion"`
			Block               float64 `json:"block"`
			Speed               float64 `json:"speed"`
			Cooldown            float64 `json:"cooldown"`
			Projectiles         float64 `json:"projectiles"`
			HitDPS              float64 `json:"hitDps"`
			AverageHit          float64 `json:"averageHit"`
			HitChance           float64 `json:"hitChance"`
			Spirit              float64 `json:"spirit"`
			UnreservedSpirit    float64 `json:"spiritUnreserved"`
			Str                 int     `json:"str"`
			Dex                 int     `json:"dex"`
			Int                 int     `json:"int"`
			FireResOverCap      float64 `json:"fireResOverCap"`
			ColdResOverCap      float64 `json:"coldResOverCap"`
			LightningResOverCap float64 `json:"lightningResOverCap"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&payload); err != nil || payload.Seq <= 0 {
			writeJSONErr(w, http.StatusBadRequest, "無效的計算回報", false)
			return
		}
		s.WebPoB.ReportLiveCalc(payload.Generation, payload.Seq, webpob.LiveCalc{
			Available:           payload.Available,
			DPS:                 payload.DPS,
			Life:                payload.Life,
			EnergyShield:        payload.EnergyShield,
			EffectiveHP:         payload.EffectiveHP,
			FireRes:             payload.FireRes,
			ColdRes:             payload.ColdRes,
			LightningRes:        payload.LightningRes,
			ChaosRes:            payload.ChaosRes,
			Armour:              payload.Armour,
			Evasion:             payload.Evasion,
			Block:               payload.Block,
			Speed:               payload.Speed,
			Cooldown:            payload.Cooldown,
			Projectiles:         payload.Projectiles,
			HitDPS:              payload.HitDPS,
			AverageHit:          payload.AverageHit,
			HitChance:           payload.HitChance,
			Spirit:              payload.Spirit,
			UnreservedSpirit:    payload.UnreservedSpirit,
			Str:                 payload.Str,
			Dex:                 payload.Dex,
			Int:                 payload.Int,
			FireResOverCap:      payload.FireResOverCap,
			ColdResOverCap:      payload.ColdResOverCap,
			LightningResOverCap: payload.LightningResOverCap,
			ResOverCapKnown:     true,
		})
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "seq": payload.Seq, "available": payload.Available})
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
			"agent":   false,
			"delayMs": int(delay / time.Millisecond),
			"total":   len(webpob.DemoSequence()),
			"noteTw":  "這是固定示範腳本，不是 Agent。用來驗證本機配裝視窗會逐步顯示變更。",
		})
	case r.Method == http.MethodPost && rest == "agent":
		defer r.Body.Close()
		delay := webpob.DefaultStepDelay
		var payload struct {
			DelayMs int    `json:"delayMs"`
			GoalTw  string `json:"goalTw"`
			XML     string `json:"xml"`
		}
		if r.Body != nil {
			if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&payload); err == nil {
				if payload.DelayMs > 0 {
					if payload.DelayMs > 15_000 {
						payload.DelayMs = 15_000
					}
					delay = time.Duration(payload.DelayMs) * time.Millisecond
				}
			}
		}
		// Legacy POST /api/webpob/agent runs StartAgent's fixed recipe. It is
		// not the autonomous chat loop (POST /api/webpob/chat / StartChat).
		goal := webpob.ParseGoal(payload.GoalTw)
		s.WebPoB.StartAgent(goal, payload.XML, delay)
		s.fireWindow("open-webpob", "")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":             true,
			"action":         "open-webpob",
			"demo":           false,
			"agent":          true,
			"legacyRecipe":   true,
			"legacyEndpoint": true,
			"delayMs":        int(delay / time.Millisecond),
			"goalTw":         payload.GoalTw,
			"class":          goal.ClassName,
			"ascend":         goal.Ascendancy,
			"skill":          goal.SkillID,
			"noteTw":         "這是固定舊版 /agent 食譜腳本（legacyRecipe），不是聊天配裝 Agent。聊天配裝走 POST /api/webpob/chat。",
		})
	case rest == "mcp":
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":       true,
				"mcp":      true,
				"protocol": webpob.MCPProtocol,
				"tools":    webpob.MCPTools(),
			})
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		defer r.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeJSONErr(w, http.StatusBadRequest, "無效的 MCP 請求", false)
			return
		}
		out := s.WebPoB.HandleMCP(raw)
		if len(out) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write(out)
	case r.Method == http.MethodPost && rest == "apply-result":
		defer r.Body.Close()
		var payload struct {
			Seq        int             `json:"seq"`
			Generation int             `json:"generation"`
			OK         bool            `json:"ok"`
			Error      string          `json:"error"`
			XML        string          `json:"xml"`
			Store      json.RawMessage `json:"store"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&payload); err != nil || payload.Seq <= 0 {
			writeJSONErr(w, http.StatusBadRequest, "無效的套用回報", false)
			return
		}
		s.WebPoB.ReportApply(webpob.ApplyReport{
			Seq:        payload.Seq,
			Generation: payload.Generation,
			OK:         payload.OK,
			Error:      payload.Error,
			XML:        payload.XML,
			Store:      payload.Store,
		})
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "seq": payload.Seq, "applied": payload.OK})
	case r.Method == http.MethodPost && rest == "chat":
		defer r.Body.Close()
		var payload struct {
			Message string `json:"message"`
			XML     string `json:"xml"`
		}
		if r.Body != nil {
			if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&payload); err != nil && err != io.EOF {
				writeJSONErr(w, http.StatusBadRequest, "請先說你想玩的配裝", false)
				return
			}
		}
		if strings.TrimSpace(payload.Message) == "" {
			writeJSONErr(w, http.StatusBadRequest, "請先說你想玩的配裝", false)
			return
		}
		s.fireWindow("open-webpob", "")
		result := s.WebPoB.StartChat(payload.Message, payload.XML)
		_ = json.NewEncoder(w).Encode(result)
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

func (s *Server) serveWebPoBData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, "/data")
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" || strings.HasPrefix(rel, "..") {
		http.NotFound(w, r)
		return
	}
	s.writeWebPoBFile(w, r, path.Join("data", path.Clean(rel)))
}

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
	if rel == "index.html" {
		if s.WebPoB == nil {
			s.WebPoB = webpob.NewHub()
		}
		s.WebPoB.EnsureBootstrap()
	}
	s.writeWebPoBFile(w, r, rel)
}

func (s *Server) writeWebPoBFile(w http.ResponseWriter, r *http.Request, rel string) {
	root := webpobapp.Assets()
	b, err := fs.ReadFile(root, rel)
	if err != nil {
		if !strings.HasPrefix(rel, "data/") && path.Ext(rel) == "" {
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
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".woff2":
		return "font/woff2"
	case ".map":
		return "application/json"
	default:
		return ""
	}
}
