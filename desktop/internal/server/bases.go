package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"poe2-price-checker/internal/bases"
	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/whisper"
)

func (s *Server) basesSvc() *bases.Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Bases == nil {
		s.Bases = bases.NewService(config.Dir())
	}
	return s.Bases
}

func (s *Server) handleBasesRadar(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	league := strings.TrimSpace(r.URL.Query().Get("league"))
	resp := s.basesSvc().Radar(league)
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleBasesDecide(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var req bases.DecideRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "無效的底材決策參數", false)
		return
	}

	needSearch := len(req.Listings) == 0
	if needSearch && s.Client != nil {
		done := s.Client.BeginForeground()
		defer done()
	}

	ctx := r.Context()
	var searcher bases.Searcher
	if needSearch {
		searcher = s
	}
	if s.AIClient != nil {
		league := strings.TrimSpace(req.League)
		if league == "" {
			league = bases.DefaultLeague
		}
		lr := s.AIClient.FetchCurrencyRatesStruct(ctx, s, league)
		req.Rates = bases.CurrencyRates{
			DivineToExalted: lr.DivineToExalted,
			ChaosToExalted:  lr.ChaosToExalted,
			Extra:           lr.Extra,
		}
	}
	out := s.basesSvc().Decide(ctx, searcher, req)
	d := out.Decision
	if d.ListAmount > 0 && strings.TrimSpace(d.ListPrice) != "" {
		s.whisperSvc().Remember(whisper.Quote{
			ItemName:   d.BaseNameTW,
			ItemNameEN: d.BaseNameEN,
			BaseType:   d.BaseNameTW,
			BaseTypeEN: d.BaseNameEN,
			ListAmount: d.ListAmount,
			Currency:   d.Currency,
			ListPrice:  d.ListPrice,
		})
	}
	_ = json.NewEncoder(w).Encode(out)
}
