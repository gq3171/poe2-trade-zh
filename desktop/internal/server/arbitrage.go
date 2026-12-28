package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/arbitrage"
	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/meta"
)

func (s *Server) arbitrageSvc() *arbitrage.Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Arbitrage == nil {
		s.Arbitrage = arbitrage.NewService()
	}
	return s.Arbitrage
}

func (s *Server) arbitrageLedger() *arbitrage.LedgerStore {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ArbitrageLedger == nil {
		s.ArbitrageLedger = arbitrage.NewLedgerStore(config.Dir())
	}
	return s.ArbitrageLedger
}

func (s *Server) handleArbitrageSnapshot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	league := strings.TrimSpace(r.URL.Query().Get("league"))
	refresh := r.URL.Query().Get("refresh") == "1" || strings.EqualFold(r.URL.Query().Get("refresh"), "true")

	ctx, cancel := context.WithTimeout(r.Context(), 28*time.Second)
	defer cancel()

	snap, err := s.arbitrageSvc().Snapshot(ctx, league, refresh)
	if err != nil {
		writeJSONErr(w, http.StatusBadGateway, "無法載入通貨套利行情："+err.Error(), false)
		return
	}
	s.noteArbitrageLeague(snap.League)
	s.decorateSnapshot(snap, refresh)
	_ = json.NewEncoder(w).Encode(snap)
}

func (s *Server) handleArbitrageRecommend(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	var req struct {
		League         string                     `json:"league"`
		Recommendation *arbitrage.Recommendation  `json:"recommendation"`
		Routes         []arbitrage.ArbitrageRoute `json:"routes"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "無效的套利建議參數", false)
		return
	}

	routes := req.Routes
	rules := arbitrage.Recommendation{}
	if req.Recommendation != nil {
		rules = *req.Recommendation
	}
	if len(routes) == 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 28*time.Second)
		defer cancel()
		snap, err := s.arbitrageSvc().Snapshot(ctx, req.League, false)
		if err != nil {
			writeJSONErr(w, http.StatusBadGateway, "無法載入通貨套利行情："+err.Error(), false)
			return
		}
		routes = snap.Routes
		if rules.Action == "" {
			rules = snap.Recommendation
		}
	}
	tmp := &arbitrage.SnapshotResponse{Routes: routes, Recommendation: rules}
	arbitrage.EnsureRecommendation(tmp)
	routes = tmp.Routes
	rules = tmp.Recommendation

	out := rules
	aiAttempted := false
	aiError := ""
	cfg := config.LoadConfig()
	if cfg.IsAIConfigured() && s.AIClient != nil {
		aiAttempted = true
		sys, user := arbitrage.BuildNarrationPrompt(rules, routes)
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		narr, model, err := s.AIClient.CompleteArbitrageNarration(ctx, ai.FromConfig(cfg), sys, user)
		if err != nil {
			aiError = err.Error()
			out.FallbackNote = "AI 覆核失敗，已改用行情規則決策。"
			out.Source = arbitrage.SourceRules
			out.SourceTW = "行情規則決策"
		} else {
			out = arbitrage.MergeNarration(rules, routes, arbitrage.NarrationDraft{
				Action:     narr.Action,
				RouteID:    narr.RouteID,
				TitleTW:    narr.TitleTW,
				SummaryTW:  narr.SummaryTW,
				Reasons:    narr.Reasons,
				Steps:      narr.Steps,
				Confidence: narr.Confidence,
			}, model)
		}
	}

	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":             true,
		"recommendation": out,
		"aiAttempted":    aiAttempted,
		"aiError":        aiError,
	})
}

func (s *Server) handleArbitrageCalc(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	var req arbitrage.CalcRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "無效的艾瓦計算器參數", false)
		return
	}
	if req.BuyRate <= 0 || req.SellRate <= 0 {
		writeJSONErr(w, http.StatusBadRequest, "買入與賣出匯率必須大於 0", false)
		return
	}
	res := arbitrage.CalculateFlip(req)
	if !res.OK {
		msg := res.Error
		if msg == "" {
			msg = "無效的艾瓦計算器數值"
		}
		writeJSONErr(w, http.StatusBadRequest, msg, false)
		return
	}
	raw, err := json.Marshal(res)
	if err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "計算結果序列化失敗", false)
		return
	}
	_, _ = w.Write(raw)
}

func (s *Server) handleArbitrageRadarExplain(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	var req struct {
		ItemNameEN string `json:"itemNameEn"`
		ItemNameTW string `json:"itemNameTw"`
		League     string `json:"league"`
		Reason     string `json:"reason,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "無效的異動查詢參數", false)
		return
	}
	if strings.TrimSpace(req.ItemNameEN) == "" && strings.TrimSpace(req.ItemNameTW) == "" {
		writeJSONErr(w, http.StatusBadRequest, "缺少物品名稱", false)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	res, err := s.ResearchMetaSpike(ctx, meta.Request{
		ItemNameEN: strings.TrimSpace(req.ItemNameEN),
		ItemNameTW: strings.TrimSpace(req.ItemNameTW),
		ItemNameCN: strings.TrimSpace(req.ItemNameTW),
		League:     strings.TrimSpace(req.League),
		Reason:     strings.TrimSpace(req.Reason),
	})
	if err != nil {
		writeJSONErr(w, http.StatusBadGateway, "異動溯源查詢失敗："+err.Error(), false)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":     true,
		"result": res,
	})
}

func (s *Server) handleArbitrageLedger(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	league := strings.TrimSpace(r.URL.Query().Get("league"))
	store := s.arbitrageLedger()

	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(store.List(league))
	case http.MethodPost:
		defer r.Body.Close()
		var entry arbitrage.LedgerEntry
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&entry); err != nil {
			writeJSONErr(w, http.StatusBadRequest, "無效的倒貨紀錄內容", false)
			return
		}
		if entry.League == "" {
			entry.League = league
		}
		resp, err := store.Add(entry)
		if err != nil {
			writeJSONErr(w, http.StatusBadRequest, err.Error(), false)
			return
		}
		_ = json.NewEncoder(w).Encode(resp)
	case http.MethodDelete:
		if r.URL.Query().Get("clear") == "1" {
			resp, err := store.Clear(league)
			if err != nil {
				writeJSONErr(w, http.StatusInternalServerError, err.Error(), false)
				return
			}
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			writeJSONErr(w, http.StatusBadRequest, "缺少紀錄 ID", false)
			return
		}
		resp, err := store.Delete(id, league)
		if err != nil {
			writeJSONErr(w, http.StatusInternalServerError, err.Error(), false)
			return
		}
		_ = json.NewEncoder(w).Encode(resp)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleArbitrageKline(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	league := strings.TrimSpace(q.Get("league"))
	item := strings.TrimSpace(q.Get("item"))
	quote := strings.TrimSpace(q.Get("quote"))
	tf := strings.TrimSpace(q.Get("tf"))
	if item == "" {
		writeJSONErr(w, http.StatusBadRequest, "缺少 item 參數", false)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 28*time.Second)
	defer cancel()

	resp, err := s.arbitrageSvc().Kline(ctx, league, item, quote, tf)
	if err != nil {
		writeJSONErr(w, http.StatusBadGateway, "無法載入 K 線資料："+err.Error(), false)
		return
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleArbitrageRuns(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	league := strings.TrimSpace(r.URL.Query().Get("league"))
	store := s.arbitrageRuns()

	switch r.Method {
	case http.MethodGet:
		out := store.List(league)
		if len(store.OpenRuns(league)) > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), 28*time.Second)
			defer cancel()
			if snap, err := s.arbitrageSvc().Snapshot(ctx, league, false); err == nil && snap != nil {
				s.decorateSnapshot(snap, false)
				out.Runs = snap.Runs
				out.Reminders = snap.RunReminders
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	case http.MethodPost:
		defer r.Body.Close()
		var req struct {
			League         string                     `json:"league"`
			Recommendation *arbitrage.Recommendation  `json:"recommendation"`
			Routes         []arbitrage.ArbitrageRoute `json:"routes"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSONErr(w, http.StatusBadRequest, "無效的執行紀錄內容", false)
			return
		}
		if req.League == "" {
			req.League = league
		}
		if req.Recommendation == nil || req.Recommendation.Action == "" {
			writeJSONErr(w, http.StatusBadRequest, "缺少可確認的執行建議", false)
			return
		}
		routes := req.Routes
		leagueTW := ""
		var epoch int64
		ctx, cancel := context.WithTimeout(r.Context(), 28*time.Second)
		defer cancel()
		if snap, err := s.arbitrageSvc().Snapshot(ctx, req.League, false); err == nil && snap != nil {
			if len(routes) == 0 {
				routes = snap.Routes
			}
			leagueTW = snap.LeagueTW
			epoch = snap.SnapshotEpoch
			if req.League == "" {
				req.League = snap.League
			}
		}
		run := arbitrage.RunFromDecision(*req.Recommendation, routes, req.League, leagueTW, epoch)
		saved, list, err := store.Confirm(run)
		if err != nil {
			writeJSONErr(w, http.StatusBadRequest, err.Error(), false)
			return
		}
		s.noteArbitrageLeague(saved.League)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":   true,
			"run":  saved,
			"runs": list.Runs,
		})
	case http.MethodPatch:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		status := strings.TrimSpace(r.URL.Query().Get("status"))
		if id == "" || status == "" {
			writeJSONErr(w, http.StatusBadRequest, "缺少紀錄 ID 或狀態", false)
			return
		}
		saved, list, err := store.SetStatus(id, status, league)
		if err != nil {
			writeJSONErr(w, http.StatusBadRequest, err.Error(), false)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":   true,
			"run":  saved,
			"runs": list.Runs,
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
