package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/buypick"
	"poe2-price-checker/internal/buywatch"
	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/tablet"
	"poe2-price-checker/internal/trade"
	"poe2-price-checker/internal/tradeq"
	"poe2-price-checker/internal/waystone"
	"poe2-price-checker/internal/whisper"
)

type buyWatchState struct {
	mu       sync.Mutex
	inFlight bool
	stop     chan struct{}
	kick     chan struct{}
	once     sync.Once
}

func (s *Server) tabletSvc() *tablet.Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Tablet == nil {
		s.Tablet = tablet.NewService(config.Dir())
	}
	return s.Tablet
}

func (s *Server) waystoneSvc() *waystone.Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Waystone == nil {
		s.Waystone = waystone.NewService()
	}
	return s.Waystone
}

func (s *Server) whisperSvc() *whisper.Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Whisper == nil {
		s.Whisper = whisper.NewService()
	}
	return s.Whisper
}

func (s *Server) buyWatchSvc() *buywatch.Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.BuyWatch == nil {
		s.BuyWatch = buywatch.NewService(config.Dir())
	}
	return s.BuyWatch
}

func (s *Server) rememberQuote(q whisper.Quote) {
	if q.ListAmount <= 0 || strings.TrimSpace(q.ListPrice) == "" {
		return
	}
	s.whisperSvc().Remember(q)
}

func (s *Server) rememberAIDecision(req ai.EvaluateRequest, d ai.PriceDecision) {
	name := strings.TrimSpace(req.Item.Name)
	if name == "" {
		name = strings.TrimSpace(req.Item.BaseType)
	}
	s.rememberQuote(whisper.Quote{
		ItemName:   name,
		ItemNameEN: strings.TrimSpace(req.Item.EnName),
		BaseType:   strings.TrimSpace(req.Item.BaseType),
		BaseTypeEN: strings.TrimSpace(req.Item.EnBaseType),
		ListAmount: d.ListAmount,
		Currency:   d.Currency,
		ListPrice:  d.ListPrice,
	})
}

func (s *Server) handleTabletDecide(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var req tablet.DecideRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "無效的碑牌決策參數", false)
		return
	}
	needSearch := len(req.Listings) == 0
	if needSearch && s.Client != nil {
		done := s.Client.BeginForeground()
		defer done()
	}
	var searcher tablet.Searcher
	if needSearch {
		searcher = s
	}
	out := s.tabletSvc().Decide(r.Context(), searcher, req)
	s.rememberQuote(whisper.Quote{
		ItemName:   out.Decision.NameTW,
		ItemNameEN: out.Decision.NameEN,
		BaseType:   strings.TrimSpace(req.Item.BaseType),
		BaseTypeEN: strings.TrimSpace(firstNonEmpty(out.Decision.BaseEN, req.Item.EnBaseType)),
		ListAmount: out.Decision.ListAmount,
		Currency:   out.Decision.Currency,
		ListPrice:  out.Decision.ListPrice,
	})
	_ = json.NewEncoder(w).Encode(out)
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func (s *Server) handleTabletBatch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(s.tabletSvc().Batch())
	case http.MethodPost:
		_ = json.NewEncoder(w).Encode(s.tabletSvc().AddLastToBatch())
	case http.MethodDelete:
		_ = json.NewEncoder(w).Encode(s.tabletSvc().ClearBatch())
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleWaystoneDecide(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var req waystone.DecideRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "無效的換界石決策參數", false)
		return
	}
	needSearch := len(req.Listings) == 0
	if needSearch && s.Client != nil {
		done := s.Client.BeginForeground()
		defer done()
	}
	var searcher waystone.Searcher
	if needSearch {
		searcher = s
	}
	if s.AIClient != nil {
		league := strings.TrimSpace(req.League)
		if league == "" {
			league = waystone.DefaultLeague
		}
		lr := s.AIClient.FetchCurrencyRatesStruct(r.Context(), s, league)
		req.Rates = tradeq.CurrencyRates{
			DivineToExalted: lr.DivineToExalted,
			ChaosToExalted:  lr.ChaosToExalted,
			Extra:           lr.Extra,
		}
	}
	out := s.waystoneSvc().Decide(r.Context(), searcher, req)
	s.rememberQuote(whisper.Quote{
		ItemName:   strings.TrimSpace(req.Item.Name),
		ItemNameEN: "",
		BaseType:   strings.TrimSpace(req.Item.BaseType),
		BaseTypeEN: strings.TrimSpace(req.Item.EnBaseType),
		ListAmount: out.Decision.ListAmount,
		Currency:   out.Decision.Currency,
		ListPrice:  out.Decision.ListPrice,
	})
	_ = json.NewEncoder(w).Encode(out)
}

func (s *Server) handleWhisperContext(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var q whisper.Quote
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "無效的估價對照", false)
		return
	}
	s.whisperSvc().Remember(q)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (s *Server) handleWhisperPoll(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	cfg := config.LoadConfig()
	out := s.whisperSvc().Poll(cfg.PoeLogPath)
	_ = json.NewEncoder(w).Encode(out)
}

func (s *Server) handleBuyPick(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var req buypick.Request
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "無效的求購需求", false)
		return
	}
	needSearch := len(req.Listings) == 0
	if needSearch && s.Client != nil {
		done := s.Client.BeginForeground()
		defer done()
	}
	var searcher buypick.Searcher
	if needSearch {
		searcher = s
	}
	out := buypick.Run(r.Context(), searcher, req)
	_ = json.NewEncoder(w).Encode(out)
}

func (s *Server) handleBuyWatch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	svc := s.buyWatchSvc()
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(svc.List())
	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id != "" {
			svc.Remove(id)
		}
		_ = json.NewEncoder(w).Encode(svc.List())
	case http.MethodPost:
		defer r.Body.Close()
		var payload struct {
			League string `json:"league"`
			Text   string `json:"text"`
			TickID string `json:"tickId,omitempty"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&payload); err != nil {
			writeJSONErr(w, http.StatusBadRequest, "無效的盯價參數", false)
			return
		}
		if payload.TickID != "" {
			tick := s.tickBuyWatchID(payload.TickID, false)
			_ = json.NewEncoder(w).Encode(tick)
			return
		}
		wch := svc.Add(payload.League, payload.Text)
		s.kickBuyWatch()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "watch": wch, "list": svc.List()})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) buyWatchState() *buyWatchState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buyWatch == nil {
		s.buyWatch = &buyWatchState{
			stop: make(chan struct{}),
			kick: make(chan struct{}, 1),
		}
	}
	return s.buyWatch
}

func (s *Server) kickBuyWatch() {
	st := s.buyWatchState()
	select {
	case st.kick <- struct{}{}:
	default:
	}
}

func (s *Server) tickBuyWatchID(id string, background bool) buywatch.TickResult {
	svc := s.buyWatchSvc()
	var release func()
	if !background && s.Client != nil {
		release = s.Client.BeginForeground()
		defer release()
	}
	var last buywatch.TickResult
	for _, w := range svc.Active() {
		if id != "" && w.ID != id {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 28*time.Second)
		if background {
			ctx = trade.WithBackground(ctx)
		}
		last = svc.TickOne(ctx, s, w)
		cancel()
		if id != "" {
			return last
		}
	}
	return last
}

func (s *Server) refreshBuyWatches() {
	st := s.buyWatchState()
	st.mu.Lock()
	if st.inFlight {
		st.mu.Unlock()
		return
	}
	st.inFlight = true
	st.mu.Unlock()
	defer func() {
		st.mu.Lock()
		st.inFlight = false
		st.mu.Unlock()
	}()
	if !s.buyWatchSvc().HasActive() {
		return
	}
	s.tickBuyWatchID("", true)
}

func (s *Server) startBuyWatchLoop() {
	st := s.buyWatchState()
	st.once.Do(func() {
		go func() {
			timer := time.NewTimer(buywatch.Interval())
			defer timer.Stop()
			for {
				select {
				case <-st.stop:
					return
				case <-st.kick:
					if !timer.Stop() {
						select {
						case <-timer.C:
						default:
						}
					}
					timer.Reset(buywatch.Interval())
					s.refreshBuyWatches()
				case <-timer.C:
					s.refreshBuyWatches()
					timer.Reset(buywatch.Interval())
				}
			}
		}()
	})
}

func (s *Server) stopBuyWatchLoop() {
	s.mu.Lock()
	st := s.buyWatch
	s.mu.Unlock()
	if st == nil {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	select {
	case <-st.stop:
	default:
		close(st.stop)
	}
}
