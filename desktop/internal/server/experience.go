package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/experience"
)

func (s *Server) expStore() *experience.Store {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ExpStore != nil {
		return s.ExpStore
	}
	return experience.NewStore(config.Dir())
}

func (s *Server) handleExperience(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	league := strings.TrimSpace(r.URL.Query().Get("league"))
	if league == "" {
		league = "Conquerors of Wraeclast"
	}
	store := s.expStore()

	switch r.Method {
	case http.MethodGet:
		s.rememberLeague(league)
		s.maybeAutoRefreshExperience(league)
		exp, err := store.Load(league)
		if err != nil {
			writeJSONErr(w, http.StatusInternalServerError, "無法讀取市場經驗", false)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":             true,
			"experience":     exp,
			"needsRefresh":   store.NeedsMarketRefresh(league, experience.DefaultRefreshMaxAge),
			"currencyTrend":  experience.CurrencyTrendText(exp),
			"autoSyncing":    s.autoSyncing(league),
			"tradeReachable": s.tradeReachable(),
			"agentManaged":   true,
		})
	case http.MethodDelete:
		if err := store.Clear(league); err != nil {
			writeJSONErr(w, http.StatusInternalServerError, "無法清空市場經驗", false)
			return
		}
		exp, _ := store.Load(league)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":         true,
			"experience": exp,
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleExperienceRefresh(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	league := strings.TrimSpace(r.URL.Query().Get("league"))
	if r.Body != nil {
		defer r.Body.Close()
		var body struct {
			League string `json:"league"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&body) == nil && strings.TrimSpace(body.League) != "" {
			league = strings.TrimSpace(body.League)
		}
	}
	if league == "" {
		league = "Conquerors of Wraeclast"
	}
	cfg := config.LoadConfig()
	exp, err := experience.RefreshMarket(r.Context(), s.expStore(), s.AIClient, ai.FromConfig(cfg), cfg.IsAIConfigured(), s, league)
	if err != nil {
		writeJSONErr(w, http.StatusBadGateway, "刷新市場經驗失敗："+err.Error(), false)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":            true,
		"experience":    exp,
		"currencyTrend": experience.CurrencyTrendText(exp),
	})
}

func (s *Server) handleExperienceFeedback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var entry experience.FeedbackEntry
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&entry); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "回饋資料格式錯誤", false)
		return
	}
	league := strings.TrimSpace(entry.League)
	if league == "" {
		league = strings.TrimSpace(r.URL.Query().Get("league"))
	}
	if league == "" {
		league = "Conquerors of Wraeclast"
	}
	store := s.expStore()
	exp, err := store.AddFeedback(league, entry)
	if err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "無法儲存回饋", false)
		return
	}

	autoDistilling := false
	// v2.7.2: the Agent distills feedback automatically in the background, so no
	// manual button click is required. Each new feedback triggers a lightweight
	// update (LLM when a key is configured, otherwise deterministic statistics).
	if exp.PendingFeedbackCount >= 1 {
		autoDistilling = true
		s.autoDistillFeedback(league)
	}

	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":                   true,
		"pendingFeedbackCount": exp.PendingFeedbackCount,
		"autoDistilling":       autoDistilling,
		"experience":           exp,
	})
}

func (s *Server) handleExperienceDistill(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	league := strings.TrimSpace(r.URL.Query().Get("league"))
	if r.Body != nil {
		defer r.Body.Close()
		var body struct {
			League string `json:"league"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&body) == nil && strings.TrimSpace(body.League) != "" {
			league = strings.TrimSpace(body.League)
		}
	}
	if league == "" {
		league = "Conquerors of Wraeclast"
	}
	cfg := config.LoadConfig()
	exp, err := experience.DistillFeedback(r.Context(), s.expStore(), s.AIClient, ai.FromConfig(cfg), cfg.IsAIConfigured(), league)
	if err != nil {
		writeJSONErr(w, http.StatusBadGateway, "提煉賣貨經驗失敗："+err.Error(), false)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":         true,
		"experience": exp,
	})
}

func (s *Server) handleExperienceLesson(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	store := s.expStore()

	switch r.Method {
	case http.MethodPost:
		defer r.Body.Close()
		var payload struct {
			League   string `json:"league"`
			Text     string `json:"text"`
			Category string `json:"category"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&payload); err != nil {
			writeJSONErr(w, http.StatusBadRequest, "規則格式錯誤", false)
			return
		}
		league := strings.TrimSpace(payload.League)
		if league == "" {
			league = "Conquerors of Wraeclast"
		}
		exp, lesson, err := store.AddManualLesson(league, payload.Text, payload.Category)
		if err != nil {
			writeJSONErr(w, http.StatusBadRequest, err.Error(), false)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":         true,
			"lesson":     lesson,
			"experience": exp,
		})
	case http.MethodDelete:
		league := strings.TrimSpace(r.URL.Query().Get("league"))
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if league == "" {
			league = "Conquerors of Wraeclast"
		}
		if id == "" {
			writeJSONErr(w, http.StatusBadRequest, "缺少經驗 ID", false)
			return
		}
		exp, removed, err := store.DeleteLesson(league, id)
		if err != nil {
			writeJSONErr(w, http.StatusInternalServerError, "無法刪除經驗", false)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":         true,
			"removed":    removed,
			"experience": exp,
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
