package server

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/arbitrage"
	"poe2-price-checker/internal/bases"
	"poe2-price-checker/internal/buywatch"
	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/experience"
	"poe2-price-checker/internal/meta"
	"poe2-price-checker/internal/tablet"
	"poe2-price-checker/internal/trade"
	"poe2-price-checker/internal/version"
	"poe2-price-checker/internal/waystone"
	"poe2-price-checker/internal/webpob"
	"poe2-price-checker/internal/whisper"
	"poe2-price-checker/web"
	webpobapp "poe2-price-checker/web/webpob"
)

const leaguesCacheTTL = 30 * time.Minute

// Server serves the embedded overlay UI and proxies /api/trade2/* and /api/ai/* requests locally.
type Server struct {
	Client          *trade.Client
	AIClient        *ai.Client
	ExpStore        *experience.Store
	MetaResearcher  *meta.Researcher
	Arbitrage       *arbitrage.Service
	ArbitrageLedger *arbitrage.LedgerStore
	ArbitrageRuns   *arbitrage.RunStore
	Bases           *bases.Service
	Tablet          *tablet.Service
	Waystone        *waystone.Service
	Whisper         *whisper.Service
	BuyWatch        *buywatch.Service
	WebPoB          *webpob.Hub
	ln              net.Listener
	srv             *http.Server
	addr            string

	mu        sync.Mutex
	onWindow  func(action, rawURL string)
	onHotkey  func(hotkey string)
	onOpacity func(opacity int)
	onNotify  func(title, body string, extra json.RawMessage)
	Logf      func(format string, args ...any)

	autoExp  *autoExpState
	arbWatch *arbWatchState
	buyWatch *buyWatchState

	leaguesMu   sync.Mutex
	leaguesBody []byte
	leaguesCT   string
	leaguesAt   time.Time
}

// Start binds an ephemeral localhost TCP port and starts serving in a background goroutine.
func Start(client *trade.Client) (*Server, error) {
	return StartOn(client, "127.0.0.1:0")
}

// StartOn binds a specific localhost address (e.g. "127.0.0.1:0" or "127.0.0.1:18765").
// Non-loopback addresses are rejected to prevent exposing local APIs on the network.
func StartOn(client *trade.Client, listenAddr string) (*Server, error) {
	if !isLoopbackListenAddr(listenAddr) {
		return nil, fmt.Errorf("refusing to bind non-loopback address %q", listenAddr)
	}
	if client == nil {
		client = trade.NewClient()
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return nil, err
	}

	s := &Server{
		Client:          client,
		AIClient:        ai.NewClient(),
		ExpStore:        experience.NewStore(config.Dir()),
		MetaResearcher:  meta.NewResearcher(),
		Arbitrage:       arbitrage.NewService(),
		ArbitrageLedger: arbitrage.NewLedgerStore(config.Dir()),
		ArbitrageRuns:   arbitrage.NewRunStore(config.Dir()),
		Bases:           bases.NewService(config.Dir()),
		Tablet:          tablet.NewService(config.Dir()),
		Waystone:        waystone.NewService(),
		Whisper:         whisper.NewService(),
		BuyWatch:        buywatch.NewService(config.Dir()),
		WebPoB:          webpob.NewHub(),
		ln:              ln,
		addr:            ln.Addr().String(),
	}
	s.bindWebPoBAI()
	_ = webpob.LoadDescribedCatalogFS(webpobapp.Assets())

	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/rates", s.handleRates)
	mux.HandleFunc("/api/anoint", s.handleAnoint)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/window/opacity", s.handleWindowOpacity)
	mux.HandleFunc("/api/window/", s.handleWindowAction)
	mux.HandleFunc("/api/ai/test", s.handleAITest)
	mux.HandleFunc("/api/ai/evaluate", s.handleAIEvaluate)
	mux.HandleFunc("/api/price/decide", s.handlePriceDecide)
	mux.HandleFunc("/api/ai/select-mods", s.handleAISelectMods)
	mux.HandleFunc("/api/experience", s.handleExperience)
	mux.HandleFunc("/api/experience/refresh", s.handleExperienceRefresh)
	mux.HandleFunc("/api/experience/feedback", s.handleExperienceFeedback)
	mux.HandleFunc("/api/experience/distill", s.handleExperienceDistill)
	mux.HandleFunc("/api/experience/lesson", s.handleExperienceLesson)
	mux.HandleFunc("/api/arbitrage/snapshot", s.handleArbitrageSnapshot)
	mux.HandleFunc("/api/arbitrage/kline", s.handleArbitrageKline)
	mux.HandleFunc("/api/arbitrage/calc", s.handleArbitrageCalc)
	mux.HandleFunc("/api/arbitrage/recommend", s.handleArbitrageRecommend)
	mux.HandleFunc("/api/arbitrage/radar/explain", s.handleArbitrageRadarExplain)
	mux.HandleFunc("/api/arbitrage/ledger", s.handleArbitrageLedger)
	mux.HandleFunc("/api/arbitrage/runs", s.handleArbitrageRuns)
	mux.HandleFunc("/api/bases/radar", s.handleBasesRadar)
	mux.HandleFunc("/api/bases/decide", s.handleBasesDecide)
	mux.HandleFunc("/api/tablet/decide", s.handleTabletDecide)
	mux.HandleFunc("/api/tablet/batch", s.handleTabletBatch)
	mux.HandleFunc("/api/waystone/decide", s.handleWaystoneDecide)
	mux.HandleFunc("/api/whisper/context", s.handleWhisperContext)
	mux.HandleFunc("/api/whisper/poll", s.handleWhisperPoll)
	mux.HandleFunc("/api/buypick", s.handleBuyPick)
	mux.HandleFunc("/api/buywatch", s.handleBuyWatch)
	mux.HandleFunc("/api/trade2/", s.handleTradeProxy)
	mux.HandleFunc("/api/webpob/", s.handleWebPoBAPI)
	mux.HandleFunc("/api/webpob", s.handleWebPoBAPI)
	mux.HandleFunc("/webpob/", s.serveWebPoB)
	mux.HandleFunc("/webpob", s.serveWebPoB)
	mux.HandleFunc("/data/", s.serveWebPoBData)
	mux.Handle("/", noStoreStatic(http.FileServer(http.FS(web.Assets()))))

	s.srv = &http.Server{
		Handler:           s.securityMiddleware(mux),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		_ = s.srv.Serve(ln)
	}()
	s.startExperienceAutoWatch()
	s.startArbitrageAutoWatch()
	s.startBuyWatchLoop()

	return s, nil
}

func (s *Server) bindWebPoBAI() {
	if s == nil || s.WebPoB == nil {
		return
	}
	if s.WebPoB.AI == nil && s.AIClient != nil {
		s.WebPoB.AI = s.AIClient
	}
	if s.WebPoB.AISettings == nil {
		s.WebPoB.AISettings = func() ai.Settings { return ai.FromConfig(config.LoadConfig()) }
	}
}

// URL returns the local HTTP base URL (e.g. "http://127.0.0.1:54321").
func (s *Server) URL() string {
	return "http://" + s.addr
}

// Close shuts down the local HTTP server.
func (s *Server) Close() error {
	s.stopExperienceAutoWatch()
	s.stopArbitrageAutoWatch()
	s.stopBuyWatchLoop()
	if s.srv != nil {
		return s.srv.Close()
	}
	return nil
}

// SetWindowHandler registers the callback invoked for /api/window/* actions.
// The callback must not block; on Windows it posts a message to the UI thread.
func (s *Server) SetWindowHandler(fn func(action, rawURL string)) {
	s.mu.Lock()
	s.onWindow = fn
	s.mu.Unlock()
}

// SetHotkeyHandler is called after a valid hotkey is saved.
func (s *Server) SetHotkeyHandler(fn func(hotkey string)) {
	s.mu.Lock()
	s.onHotkey = fn
	s.mu.Unlock()
}

// SetOpacityHandler is called after opacity is changed so the host updates SetLayeredWindowAttributes.
func (s *Server) SetOpacityHandler(fn func(opacity int)) {
	s.mu.Lock()
	s.onOpacity = fn
	s.mu.Unlock()
}

// SetNotifyHandler is called when a watched arbitrage record needs a desktop reminder.
// The callback must not block; on Windows it posts a message to the UI thread.
func (s *Server) SetNotifyHandler(fn func(title, body string, extra json.RawMessage)) {
	s.mu.Lock()
	s.onNotify = fn
	s.mu.Unlock()
}

func (s *Server) handleWindowOpacity(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var payload struct {
		Opacity int `json:"opacity"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&payload); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "無效的透明度數值", false)
		return
	}
	clamped, err := config.SaveOpacity(payload.Opacity)
	if err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "無法儲存透明度設定", false)
		return
	}
	s.mu.Lock()
	fn := s.onOpacity
	s.mu.Unlock()
	if fn != nil {
		fn(clamped)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":      true,
		"opacity": clamped,
	})
}

func (s *Server) handleWindowAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/api/window/")
	action = strings.Trim(action, "/")
	switch action {
	case "drag-start", "hide", "open-auth", "open-url", "check-clipboard", "open-webpob":
	default:
		writeJSONErr(w, http.StatusNotFound, "未知的視窗操作", false)
		return
	}

	if action == "open-webpob" && s.WebPoB != nil {
		s.WebPoB.EnsureBootstrap()
	}

	rawURL := ""
	if r.Body != nil {
		defer r.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(r.Body, 16<<10))
		if len(body) > 0 {
			var payload struct {
				URL string `json:"url"`
			}
			if json.Unmarshal(body, &payload) == nil && payload.URL != "" {
				rawURL = payload.URL
			}
		}
	}

	s.mu.Lock()
	fn := s.onWindow
	s.mu.Unlock()
	handled := false
	if fn != nil {
		fn(action, rawURL)
		handled = true
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":      true,
		"action":  action,
		"handled": handled,
	})
}

func keepOrSetSecret(current string, incoming *string) string {
	if incoming == nil {
		return current
	}
	trimmed := strings.TrimSpace(*incoming)
	if trimmed == "" || strings.Contains(trimmed, "****") {
		return current
	}
	return trimmed
}

func maskAPIKey(key string) string {
	k := strings.TrimSpace(key)
	if k == "" {
		return ""
	}
	if len(k) <= 6 {
		return "****"
	}
	if strings.HasPrefix(k, "sk-") && len(k) >= 10 {
		return "sk-****" + k[len(k)-4:]
	}
	return k[:2] + "****" + k[len(k)-4:]
}

func isLoopbackHostname(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" || h == "127.0.0.1" || h == "::1" {
		return true
	}
	return false
}

func extractHostWithoutPort(hostport string) (string, bool) {
	hp := strings.TrimSpace(hostport)
	if hp == "" {
		return "", false
	}
	if strings.HasPrefix(hp, "[") {
		if strings.HasSuffix(hp, "]") {
			return hp[1 : len(hp)-1], true
		}
		h, _, err := net.SplitHostPort(hp)
		if err != nil {
			return "", false
		}
		return h, true
	}
	if strings.Contains(hp, ":") {
		h, _, err := net.SplitHostPort(hp)
		if err != nil {
			return "", false
		}
		return h, true
	}
	return hp, true
}

func isLoopbackHost(hostHeader string) bool {
	h, ok := extractHostWithoutPort(hostHeader)
	if !ok {
		return false
	}
	return isLoopbackHostname(h)
}

func isLoopbackListenAddr(listenAddr string) bool {
	h, _, err := net.SplitHostPort(strings.TrimSpace(listenAddr))
	if err != nil {
		return false
	}
	return isLoopbackHostname(h)
}

func (s *Server) securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 1. Strict Host header check (prevents DNS rebinding).
		if !isLoopbackHost(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}

		isAPI := strings.HasPrefix(r.URL.Path, "/api/")
		isWrite := r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete

		// 2. Origin & Sec-Fetch-Site check (prevents cross-site CSRF / exfiltration).
		if isAPI || isWrite {
			if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
				ou, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(ou.Scheme, "http") || !isLoopbackHost(ou.Host) || !strings.EqualFold(ou.Host, strings.TrimSpace(r.Host)) {
					http.Error(w, "forbidden origin", http.StatusForbidden)
					return
				}
			}
			if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" {
				if sfs != "same-origin" && sfs != "none" {
					http.Error(w, "forbidden fetch site", http.StatusForbidden)
					return
				}
			}
		}

		// 3. Require application/json on state-changing /api/* requests (blocks simple-request CSRF).
		if isAPI && isWrite {
			ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
			if idx := strings.Index(ct, ";"); idx >= 0 {
				ct = strings.TrimSpace(ct[:idx])
			}
			if ct != "application/json" {
				http.Error(w, "unsupported media type", http.StatusUnsupportedMediaType)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func optionalCapitalJSON(raw json.RawMessage) (*float64, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return nil, false
	}
	if s == "null" || s == `""` {
		return nil, true
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, false
	}
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return nil, true
	}
	out := v
	return &out, true
}

func playerCapitalFromConfig(cfg config.Config) arbitrage.PlayerCapital {
	return arbitrage.PlayerCapital{
		Exalted: cfg.ArbCapitalExalted,
		Chaos:   cfg.ArbCapitalChaos,
		Divine:  cfg.ArbCapitalDivine,
	}
}

func applyArbCapital(snap *arbitrage.SnapshotResponse) {
	if snap == nil {
		return
	}
	arbitrage.ApplyPlayerCapital(snap, playerCapitalFromConfig(config.LoadConfig()))
}

func configResponseMap(cfg config.Config, includeVersion bool) map[string]any {
	m := map[string]any{
		"ok":                       true,
		"hotkey":                   cfg.Hotkey,
		"opacity":                  cfg.Opacity,
		"aiProvider":               cfg.AIProvider,
		"aiBaseURL":                cfg.AIBaseURL,
		"aiAPIKey":                 "",
		"aiAPIKeyMasked":           maskAPIKey(cfg.AIAPIKey),
		"aiAPIKeyConfigured":       strings.TrimSpace(cfg.AIAPIKey) != "",
		"aiModel":                  cfg.AIModel,
		"aiConfigured":             cfg.IsAIConfigured(),
		"aiAccessKeyMasked":        maskAPIKey(cfg.AIAccessKey),
		"aiAccessKeyConfigured":    strings.TrimSpace(cfg.AIAccessKey) != "",
		"aiSecretKeyConfigured":    strings.TrimSpace(cfg.AISecretKey) != "",
		"aiSessionTokenConfigured": strings.TrimSpace(cfg.AISessionToken) != "",
		"aiRegion":                 cfg.AIRegion,
		"aiAPIVersion":             cfg.AIAPIVersion,
		"aiVertexProject":          cfg.AIVertexProject,
		"aiVertexRegion":           cfg.AIVertexRegion,
		"aiVertexJSONConfigured":   strings.TrimSpace(cfg.AIVertexJSON) != "",
		"aiReasoningEffort":        cfg.AIReasoningEffort,
		"aiAutoSelectMods":         cfg.AutoSelectModsEnabled(),
		"arbWatchMinutes":          config.ClampArbWatchMinutes(cfg.ArbWatchMinutes),
		"arbWatchMinMinutes":       config.MinArbWatchMinutes,
		"arbWatchDefaultMinutes":   config.DefaultArbWatchMinutes,
		"arbCapitalExalted":        cfg.ArbCapitalExalted,
		"arbCapitalChaos":          cfg.ArbCapitalChaos,
		"arbCapitalDivine":         cfg.ArbCapitalDivine,
		"poeLogPath":               cfg.PoeLogPath,
		"presets":                  config.Presets,
	}
	if includeVersion {
		m["version"] = version.AppVersion
	}
	return m
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		cfg := config.LoadConfig()
		_ = json.NewEncoder(w).Encode(configResponseMap(cfg, true))
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var payload struct {
		Hotkey            *string         `json:"hotkey"`
		Opacity           *int            `json:"opacity"`
		AIProvider        *string         `json:"aiProvider"`
		AIBaseURL         *string         `json:"aiBaseURL"`
		AIAPIKey          *string         `json:"aiAPIKey"`
		ClearAPIKey       bool            `json:"clearApiKey"`
		AIModel           *string         `json:"aiModel"`
		AIAccessKey       *string         `json:"aiAccessKey"`
		AISecretKey       *string         `json:"aiSecretKey"`
		AISessionToken    *string         `json:"aiSessionToken"`
		AIRegion          *string         `json:"aiRegion"`
		AIAPIVersion      *string         `json:"aiAPIVersion"`
		AIVertexProject   *string         `json:"aiVertexProject"`
		AIVertexRegion    *string         `json:"aiVertexRegion"`
		AIVertexJSON      *string         `json:"aiVertexJSON"`
		AIReasoningEffort *string         `json:"aiReasoningEffort"`
		AIAutoSelectMods  *bool           `json:"aiAutoSelectMods"`
		ArbWatchMinutes   *int            `json:"arbWatchMinutes"`
		PoeLogPath        *string         `json:"poeLogPath"`
		ArbCapitalExalted json.RawMessage `json:"arbCapitalExalted"`
		ArbCapitalChaos   json.RawMessage `json:"arbCapitalChaos"`
		ArbCapitalDivine  json.RawMessage `json:"arbCapitalDivine"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&payload); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "設定格式錯誤", false)
		return
	}

	cur := config.LoadConfig()
	hotkeyChanged := false
	opacityChanged := false
	watchChanged := false
	prevWatch := config.ClampArbWatchMinutes(cur.ArbWatchMinutes)

	if payload.Hotkey != nil {
		if !config.Valid(*payload.Hotkey) {
			writeJSONErr(w, http.StatusBadRequest, "不支援的熱鍵", false)
			return
		}
		hotkeyChanged = (*payload.Hotkey != cur.Hotkey)
		cur.Hotkey = *payload.Hotkey
	}
	if payload.Opacity != nil {
		clamped := config.ClampOpacity(*payload.Opacity)
		opacityChanged = (clamped != cur.Opacity)
		cur.Opacity = clamped
	}
	if payload.AIProvider != nil {
		cur.AIProvider = *payload.AIProvider
	}
	if payload.AIBaseURL != nil {
		cur.AIBaseURL = *payload.AIBaseURL
	}
	if payload.ClearAPIKey {
		cur.AIAPIKey = ""
	} else if payload.AIAPIKey != nil {
		trimmed := strings.TrimSpace(*payload.AIAPIKey)
		if trimmed != "" && !strings.Contains(trimmed, "****") {
			cur.AIAPIKey = trimmed
		}
	}
	if payload.AIModel != nil {
		cur.AIModel = *payload.AIModel
	}
	cur.AIAccessKey = keepOrSetSecret(cur.AIAccessKey, payload.AIAccessKey)
	cur.AISecretKey = keepOrSetSecret(cur.AISecretKey, payload.AISecretKey)
	cur.AISessionToken = keepOrSetSecret(cur.AISessionToken, payload.AISessionToken)
	if payload.AIRegion != nil {
		cur.AIRegion = strings.TrimSpace(*payload.AIRegion)
	}
	if payload.AIAPIVersion != nil {
		cur.AIAPIVersion = strings.TrimSpace(*payload.AIAPIVersion)
	}
	if payload.AIVertexProject != nil {
		cur.AIVertexProject = strings.TrimSpace(*payload.AIVertexProject)
	}
	if payload.AIVertexRegion != nil {
		cur.AIVertexRegion = strings.TrimSpace(*payload.AIVertexRegion)
	}
	cur.AIVertexJSON = keepOrSetSecret(cur.AIVertexJSON, payload.AIVertexJSON)
	if payload.AIReasoningEffort != nil {
		cur.AIReasoningEffort = strings.TrimSpace(*payload.AIReasoningEffort)
	}
	if payload.AIAutoSelectMods != nil {
		v := *payload.AIAutoSelectMods
		cur.AIAutoSelectMods = &v
	}
	if payload.ArbWatchMinutes != nil {
		cur.ArbWatchMinutes = config.ClampArbWatchMinutes(*payload.ArbWatchMinutes)
		watchChanged = cur.ArbWatchMinutes != prevWatch
	}
	if payload.PoeLogPath != nil {
		cur.PoeLogPath = strings.TrimSpace(*payload.PoeLogPath)
	}
	if ptr, ok := optionalCapitalJSON(payload.ArbCapitalExalted); ok {
		cur.ArbCapitalExalted = ptr
	}
	if ptr, ok := optionalCapitalJSON(payload.ArbCapitalChaos); ok {
		cur.ArbCapitalChaos = ptr
	}
	if ptr, ok := optionalCapitalJSON(payload.ArbCapitalDivine); ok {
		cur.ArbCapitalDivine = ptr
	}

	cur = config.Normalize(cur)
	if err := config.SaveConfig(cur); err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "無法儲存設定", false)
		return
	}

	s.mu.Lock()
	hkFn := s.onHotkey
	opFn := s.onOpacity
	s.mu.Unlock()
	if hotkeyChanged && hkFn != nil {
		hkFn(cur.Hotkey)
	}
	if opacityChanged && opFn != nil {
		opFn(cur.Opacity)
	}
	if watchChanged {
		s.kickArbitrageWatchInterval()
		s.kickBuyWatch()
	}

	_ = json.NewEncoder(w).Encode(configResponseMap(cur, false))
}

func sameOriginBaseURL(a, b string) bool {
	ua, errA := url.Parse(strings.TrimSpace(a))
	ub, errB := url.Parse(strings.TrimSpace(b))
	if errA != nil || errB != nil || ua.Host == "" || ub.Host == "" {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host)
}

func (s *Server) handleAITest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	settings := ai.FromConfig(config.LoadConfig())
	savedBaseURL := settings.BaseURL
	var override struct {
		Provider        string `json:"provider"`
		BaseURL         string `json:"baseURL"`
		APIKey          string `json:"apiKey"`
		Model           string `json:"model"`
		HasKey          bool   `json:"hasKeyOverride"`
		AccessKey       string `json:"accessKey"`
		SecretKey       string `json:"secretKey"`
		SessionToken    string `json:"sessionToken"`
		Region          string `json:"region"`
		APIVersion      string `json:"apiVersion"`
		VertexProject   string `json:"vertexProject"`
		VertexRegion    string `json:"vertexRegion"`
		VertexJSON      string `json:"vertexJSON"`
		ReasoningEffort string `json:"reasoningEffort"`
		HasAccessKey    bool   `json:"hasAccessKeyOverride"`
		HasSecretKey    bool   `json:"hasSecretKeyOverride"`
		HasSession      bool   `json:"hasSessionTokenOverride"`
		HasVertexJSON   bool   `json:"hasVertexJSONOverride"`
	}
	if r.Body != nil {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		if len(body) > 0 && json.Unmarshal(body, &override) == nil {
			if override.Provider != "" {
				settings.Provider = override.Provider
			}
			if override.BaseURL != "" {
				if !sameOriginBaseURL(savedBaseURL, override.BaseURL) && strings.TrimSpace(override.APIKey) == "" {
					settings.APIKey = ""
				}
				settings.BaseURL = override.BaseURL
			} else if override.Provider != "" {
				settings.BaseURL = strings.TrimSpace(override.BaseURL)
			}
			if override.APIKey != "" || override.HasKey {
				settings.APIKey = override.APIKey
			}
			if override.Model != "" {
				settings.Model = override.Model
			}
			if override.AccessKey != "" || override.HasAccessKey {
				settings.AccessKey = override.AccessKey
			}
			if override.SecretKey != "" || override.HasSecretKey {
				settings.SecretKey = override.SecretKey
			}
			if override.SessionToken != "" || override.HasSession {
				settings.SessionToken = override.SessionToken
			}
			if override.Region != "" {
				settings.Region = override.Region
			}
			if override.APIVersion != "" {
				settings.APIVersion = override.APIVersion
			}
			if override.VertexProject != "" {
				settings.VertexProject = override.VertexProject
			}
			if override.VertexRegion != "" {
				settings.VertexRegion = override.VertexRegion
			}
			if override.VertexJSON != "" || override.HasVertexJSON {
				settings.VertexJSON = override.VertexJSON
			}
			if override.ReasoningEffort != "" {
				settings.ReasoningEffort = override.ReasoningEffort
			}
		}
	}
	res := s.AIClient.TestConnection(r.Context(), settings)
	if !res.OK {
		w.WriteHeader(http.StatusBadGateway)
	}
	_ = json.NewEncoder(w).Encode(res)
}

func (s *Server) handleAISelectMods(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var req ai.SelectModsRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "選詞資料格式錯誤"})
		return
	}
	cfg := config.LoadConfig()
	if !cfg.IsAIConfigured() {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "尚未設定 AI"})
		return
	}
	if strings.TrimSpace(req.ExperienceContext) == "" {
		req.ExperienceContext = s.expStore().BuildPromptContext(req.League, req.Item)
	}
	res, err := s.AIClient.SelectMods(r.Context(), ai.FromConfig(cfg), req)
	if err != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(res)
}

func (s *Server) handleAIEvaluate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var req ai.EvaluateRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "估價資料格式錯誤", false)
		return
	}
	cfg := config.LoadConfig()
	if !cfg.IsAIConfigured() {
		w.WriteHeader(http.StatusPreconditionRequired)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":          false,
			"needsConfig": true,
			"error":       "尚未設定 AI 模型 API Key，請先至設定頁完成配置。",
		})
		return
	}
	s.injectLearnedMarket(&req)
	if s.Client != nil {
		done := s.Client.BeginForeground()
		defer done()
	}
	adv, err := s.AIClient.EvaluateAgent(r.Context(), ai.FromConfig(cfg), req, s)
	if err == nil {
		s.recordAgentObservation(req, adv)
		s.ingestAndLearnAsync(req, adv)
	}
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":    false,
			"error": err.Error(),
		})
		return
	}
	decision := ai.MergePriceAdvice(ai.DecidePrice(req), adv, req)
	s.rememberAIDecision(req, decision)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":       true,
		"advice":   adv,
		"decision": decision,
	})
}

func (s *Server) handlePriceDecide(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var req ai.EvaluateRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "估價資料格式錯誤", false)
		return
	}
	s.injectLearnedMarket(&req)
	decision := ai.DecidePrice(req)
	s.ingestAndLearnAsync(req, nil)
	s.rememberAIDecision(req, decision)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":       true,
		"decision": decision,
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	mode := s.Client.Mode()
	cfg := config.LoadConfig()
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":                 true,
		"mode":               mode,
		"extensionConnected": mode == "extension",
		"verifyReady":        s.Client.SessionOK(),
		"version":            version.AppVersion,
		"hotkey":             cfg.Hotkey,
		"opacity":            cfg.Opacity,
		"aiConfigured":       cfg.IsAIConfigured(),
	})
}

func (s *Server) handleTradeProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		defer r.Body.Close()
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeJSONErr(w, http.StatusBadRequest, "無法讀取請求內容", false)
			return
		}
	}

	pathWithQuery := r.URL.Path
	if r.URL.RawQuery != "" {
		pathWithQuery += "?" + r.URL.RawQuery
	}
	if strings.Contains(pathWithQuery, "..") {
		writeJSONErr(w, http.StatusBadRequest, "無效的請求路徑", false)
		return
	}

	pathWithQuery = normalizeTradeLeaguePath(pathWithQuery)

	// v2.8.2: serve the league list from an in-memory cache (30 min) so reopening or
	// reloading the overlay does not re-hit GGG /api/trade2/data/leagues.
	isLeagues := r.Method == http.MethodGet && strings.SplitN(pathWithQuery, "?", 2)[0] == "/api/trade2/data/leagues"
	if isLeagues {
		s.leaguesMu.Lock()
		if len(s.leaguesBody) > 0 && time.Since(s.leaguesAt) < leaguesCacheTTL {
			body, ct := s.leaguesBody, s.leaguesCT
			s.leaguesMu.Unlock()
			if ct == "" {
				ct = "application/json; charset=utf-8"
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
			s.logTradeRoute(trade.RouteRecord{
				Src:    "overlay",
				Method: http.MethodGet,
				Path:   pathWithQuery,
				Status: http.StatusOK,
				Via:    "cache",
				Hops:   []trade.Hop{{Via: "cache", Status: http.StatusOK}},
			})
			return
		}
		s.leaguesMu.Unlock()
	}

	s.syncTradeLogger()
	ctx := trade.WithRouteSrc(r.Context(), "overlay")
	if s.Client != nil {
		done := s.Client.BeginForeground()
		defer done()
	}
	resp, err := s.Client.Do(ctx, r.Method, pathWithQuery, body)
	if err != nil {
		writeJSONErr(w, http.StatusBadGateway, "無法連線至國際服市集："+err.Error(), false)
		return
	}
	if isLeagues && resp != nil && resp.Status == http.StatusOK && len(resp.Body) > 0 && !resp.CloudflareRequired {
		s.leaguesMu.Lock()
		s.leaguesBody = append([]byte(nil), resp.Body...)
		s.leaguesCT = resp.ContentType
		s.leaguesAt = time.Now()
		s.leaguesMu.Unlock()
	}
	if resp != nil && resp.Status >= 200 && resp.Status < 300 && strings.Contains(pathWithQuery, "/api/trade2/") {
		// First successful Trade2 call: the market is reachable, so let the Agent
		// refresh stale seasonal market experience in the background.
		go s.noteTradeReachable(leagueFromTradePath(pathWithQuery))
	}
	if resp != nil && strings.Contains(pathWithQuery, "/api/trade2/search/") && resp.Status == http.StatusBadRequest && strings.Contains(string(resp.Body), "Invalid query") {
		if fixed := rewriteUnknownLeague(pathWithQuery); fixed != pathWithQuery {
			if retry, rerr := s.Client.Do(ctx, r.Method, fixed, body); rerr == nil && retry != nil {
				pathWithQuery = fixed
				resp = retry
			}
		}
	}
	if resp != nil && strings.Contains(pathWithQuery, "/api/trade2/search/") && resp.Status == http.StatusBadRequest && strings.Contains(string(resp.Body), "Invalid query") && len(body) > 0 && s.Client != nil && s.Client.LastVia() != "direct" {
		if retry, rerr := s.Client.DoDirect(ctx, r.Method, pathWithQuery, body); rerr == nil && retry != nil && retry.Status >= 200 && retry.Status < 300 {
			resp = retry
		}
	}

	w.Header().Set("Content-Type", resp.ContentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(resp.Status)
	_, _ = w.Write(resp.Body)
}

func writeJSONErr(w http.ResponseWriter, status int, msg string, cf bool) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error":              map[string]string{"message": msg},
		"cloudflareRequired": cf,
	})
}

func (s *Server) syncTradeLogger() {
	if s.Client == nil {
		return
	}
	s.Client.SetLogger(s.Logf)
}

func (s *Server) logTradeRoute(rec trade.RouteRecord) {
	if s.Logf == nil {
		return
	}
	s.Logf("%s", trade.FormatRouteLog(rec))
}

func normalizeTradeLeaguePath(pathWithQuery string) string {
	const prefix = "/api/trade2/search/poe2/"
	if !strings.HasPrefix(pathWithQuery, prefix) {
		return pathWithQuery
	}
	rest := strings.TrimPrefix(pathWithQuery, prefix)
	league, query := rest, ""
	if i := strings.Index(rest, "?"); i >= 0 {
		league, query = rest[:i], rest[i:]
	}
	decoded, err := url.PathUnescape(league)
	if err != nil {
		decoded = league
	}
	decoded = strings.TrimSpace(decoded)
	switch decoded {
	case "Hardcore Conquerors of Wraeclast", "Hardcore Conquerors of Wraeclast ":
		decoded = "HC Conquerors of Wraeclast"
	}
	return prefix + url.PathEscape(decoded) + query
}

func rewriteUnknownLeague(pathWithQuery string) string {
	const prefix = "/api/trade2/search/poe2/"
	if !strings.HasPrefix(pathWithQuery, prefix) {
		return pathWithQuery
	}
	rest := strings.TrimPrefix(pathWithQuery, prefix)
	league := rest
	if i := strings.Index(rest, "?"); i >= 0 {
		league = rest[:i]
	}
	decoded, err := url.PathUnescape(league)
	if err != nil {
		decoded = league
	}
	switch strings.TrimSpace(decoded) {
	case "Conquerors of Wraeclast", "HC Conquerors of Wraeclast", "Standard", "Hardcore":
		return pathWithQuery
	default:
		return prefix + url.PathEscape("Conquerors of Wraeclast")
	}
}

func (s *Server) handleRates(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	league := strings.TrimSpace(r.URL.Query().Get("league"))
	if league == "" {
		league = "Conquerors of Wraeclast"
	}
	rates := s.AIClient.FetchCurrencyRatesStruct(r.Context(), s, league)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":              rates.Text != "",
		"league":          league,
		"divineToExalted": rates.DivineToExalted,
		"divineToChaos":   rates.DivineToChaos,
		"chaosToExalted":  rates.ChaosToExalted,
		"text":            rates.Text,
	})
}

func (s *Server) handleAnoint(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	league := strings.TrimSpace(r.URL.Query().Get("league"))
	if league == "" {
		league = "Conquerors of Wraeclast"
	}
	notable := strings.TrimSpace(r.URL.Query().Get("notable"))
	info := s.AIClient.ResolveAnoint(r.Context(), s, league, notable)
	_ = json.NewEncoder(w).Encode(info)
}

// noStoreStatic wraps the embedded static file handler so WebView2's persistent
// disk cache never serves a stale overlay.css / app.js after an upgrade
// (embed.FS files have a zero modification time, so conditional caching is unreliable).
func noStoreStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		next.ServeHTTP(w, r)
	})
}
