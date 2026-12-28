package server

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/experience"
	"poe2-price-checker/internal/trade"
)

const (
	// autoRetryInterval bounds how often a failed / empty automatic market scan is retried.
	autoRetryInterval = 10 * time.Minute
	autoWatchInterval = 30 * time.Second
	defaultLeague     = "Conquerors of Wraeclast"
)

// autoExpState tracks background market-experience automation (guarded by autoMu).
type autoExpState struct {
	mu               sync.Mutex
	league           string
	lastAttempt      map[string]time.Time
	inFlight         map[string]bool
	distillInFlight  map[string]bool
	distillPending   map[string]bool
	learnInFlight    map[string]bool
	lastLearnAttempt map[string]time.Time
	reachable        bool
	watchOnce        sync.Once
	stop             chan struct{}
}

func (s *Server) autoState() *autoExpState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.autoExp == nil {
		s.autoExp = &autoExpState{
			league:           defaultLeague,
			lastAttempt:      map[string]time.Time{},
			inFlight:         map[string]bool{},
			distillInFlight:  map[string]bool{},
			distillPending:   map[string]bool{},
			learnInFlight:    map[string]bool{},
			lastLearnAttempt: map[string]time.Time{},
			stop:             make(chan struct{}),
		}
	}
	return s.autoExp
}

func (s *Server) rememberLeague(league string) {
	league = strings.TrimSpace(league)
	if league == "" {
		return
	}
	st := s.autoState()
	st.mu.Lock()
	st.league = league
	st.mu.Unlock()
}

func (s *Server) currentLeague() string {
	st := s.autoState()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.league == "" {
		return defaultLeague
	}
	return st.league
}

// tradeReachable reports whether Trade2 can plausibly be queried right now:
// the browser extension bridge is connected, the verify WebView bridge is ready,
// or a Trade2 request already succeeded in this session.
func (s *Server) tradeReachable() bool {
	st := s.autoState()
	st.mu.Lock()
	seen := st.reachable
	st.mu.Unlock()
	if seen {
		return true
	}
	if s.Client == nil {
		return false
	}
	m := s.Client.Mode()
	return m == "extension" || m == "webview"
}

func (s *Server) autoSyncing(league string) bool {
	st := s.autoState()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.inFlight[league]
}

// noteTradeReachable records that Trade2 answered successfully and kicks off a
// background market-experience refresh when the league has never been scanned
// successfully or the last successful scan is older than 48h.
func (s *Server) noteTradeReachable(league string) {
	st := s.autoState()
	st.mu.Lock()
	st.reachable = true
	st.mu.Unlock()
	if strings.TrimSpace(league) != "" {
		s.rememberLeague(league)
	}
	s.maybeAutoRefreshExperience(s.currentLeague())
	s.maybeIndependentLearn(s.currentLeague())
}

// leagueFromTradePath extracts the league segment from /api/trade2/search/poe2/<league>.
func leagueFromTradePath(p string) string {
	const marker = "/api/trade2/search/"
	i := strings.Index(p, marker)
	if i < 0 {
		return ""
	}
	rest := p[i+len(marker):]
	if q := strings.IndexAny(rest, "?#"); q >= 0 {
		rest = rest[:q]
	}
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 {
		return ""
	}
	lg := parts[len(parts)-1]
	if dec, err := url.PathUnescape(lg); err == nil {
		lg = dec
	}
	return strings.TrimSpace(lg)
}

// maybeAutoRefreshExperience schedules a non-blocking background market scan when
// the league is stale (>48h since last success). v2.8.2: the scan reads poe.ninja /
// poe2scout only (zero GGG Trade2 quota), so it neither waits for the extension bridge
// nor competes with foreground price checks. Failed attempts are retried at most once
// every 10 minutes.
func (s *Server) maybeAutoRefreshExperience(league string) {
	league = strings.TrimSpace(league)
	if league == "" {
		league = s.currentLeague()
	}
	s.rememberLeague(league)
	store := s.expStore()
	if !store.NeedsMarketRefresh(league, experience.DefaultRefreshMaxAge) {
		return
	}
	st := s.autoState()
	st.mu.Lock()
	if st.inFlight[league] || time.Since(st.lastAttempt[league]) < autoRetryInterval {
		st.mu.Unlock()
		return
	}
	st.inFlight[league] = true
	st.lastAttempt[league] = time.Now()
	st.mu.Unlock()

	go func(lg string) {
		defer func() {
			st.mu.Lock()
			delete(st.inFlight, lg)
			st.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		cfg := config.LoadConfig()
		// RefreshMarket distills with the LLM automatically when an API key is configured
		// and real high-value samples were collected.
		exp, err := experience.RefreshMarket(ctx, store, s.AIClient, ai.FromConfig(cfg), cfg.IsAIConfigured(), s, lg)
		if err != nil {
			if s.Logf != nil {
				s.Logf("auto experience refresh failed league=%s err=%v", lg, err)
			}
			return
		}
		if s.Logf != nil && exp != nil {
			s.Logf("auto experience refresh league=%s lastSuccess=%s lessons=%d", lg, exp.LastMarketRefresh.Format(time.RFC3339), len(exp.MarketLessons))
		}
		s.maybeLearnFromCache(lg)
	}(league)
}

// startExperienceAutoWatch periodically checks whether the extension / verify bridge
// became ready (it usually connects after startup) and triggers the automatic refresh.
func (s *Server) startExperienceAutoWatch() {
	st := s.autoState()
	st.watchOnce.Do(func() {
		go func() {
			t := time.NewTicker(autoWatchInterval)
			defer t.Stop()
			s.maybeAutoRefreshExperience(s.currentLeague())
			s.maybeIndependentLearn(s.currentLeague())
			for {
				select {
				case <-st.stop:
					return
				case <-t.C:
					lg := s.currentLeague()
					s.maybeAutoRefreshExperience(lg)
					s.maybeLearnFromCache(lg)
					s.maybeIndependentLearn(lg)
				}
			}
		}()
	})
}

func (s *Server) stopExperienceAutoWatch() {
	s.mu.Lock()
	st := s.autoExp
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

// autoDistillFeedback runs feedback distillation in the background. With an LLM key it
// asks the model; without one it falls back to deterministic local statistics.
func (s *Server) autoDistillFeedback(league string) {
	lg := strings.TrimSpace(league)
	if lg == "" {
		lg = s.currentLeague()
	}
	st := s.autoState()
	st.mu.Lock()
	if st.distillInFlight[lg] {
		st.distillPending[lg] = true
		st.mu.Unlock()
		return
	}
	st.distillInFlight[lg] = true
	st.mu.Unlock()

	store := s.expStore()
	go func(targetLeague string) {
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
			cfg := config.LoadConfig()
			if _, err := experience.DistillFeedback(ctx, store, s.AIClient, ai.FromConfig(cfg), cfg.IsAIConfigured(), targetLeague); err != nil && s.Logf != nil {
				s.Logf("auto feedback distill failed league=%s err=%v", targetLeague, err)
			}
			cancel()

			st.mu.Lock()
			if st.distillPending[targetLeague] {
				delete(st.distillPending, targetLeague)
				st.mu.Unlock()
				continue
			}
			delete(st.distillInFlight, targetLeague)
			st.mu.Unlock()
			return
		}
	}(lg)
}

// maybeIndependentLearn periodically samples similar market listings (exact
// base and exact item level when known) in the background. It is not part of a user appraisal. It yields
// while a foreground price check is busy, shares the Trade2 pacer, and stops
// on HTTP 429. User-check ingest remains an extra cache source.
func (s *Server) maybeIndependentLearn(league string) {
	if s.Client == nil || s.Client.IsForegroundBusy() {
		return
	}
	if !s.tradeReachable() {
		return
	}
	league = strings.TrimSpace(league)
	if league == "" {
		league = s.currentLeague()
	}
	if !s.expStore().IndependentScanDue(league) {
		return
	}
	st := s.autoState()
	st.mu.Lock()
	if st.learnInFlight[league] || time.Since(st.lastLearnAttempt[league]) < experience.LearnScanInterval {
		st.mu.Unlock()
		return
	}
	st.learnInFlight[league] = true
	st.lastLearnAttempt[league] = time.Now()
	st.mu.Unlock()

	go func(lg string) {
		defer func() {
			st.mu.Lock()
			delete(st.learnInFlight, lg)
			st.mu.Unlock()
		}()
		if s.Client != nil && s.Client.IsForegroundBusy() {
			st.mu.Lock()
			delete(st.lastLearnAttempt, lg)
			st.mu.Unlock()
			return
		}
		ctx, cancel := context.WithTimeout(trade.WithBackground(context.Background()), 45*time.Second)
		defer cancel()
		res, err := experience.SampleMarketAndLearn(ctx, s.expStore(), s, lg, s.storedRates(lg))
		if err != nil && s.Logf != nil {
			if errors.Is(err, trade.ErrBackgroundYielded) || (res.Yielded) {
				s.Logf("independent market learn yielded league=%s requests=%d", lg, res.Requests)
			} else if errors.Is(err, ai.ErrTrade2RateLimited) || res.RateLimited {
				s.Logf("independent market learn stopped on 429 league=%s requests=%d", lg, res.Requests)
			} else {
				s.Logf("independent market learn failed league=%s err=%v requests=%d", lg, err, res.Requests)
			}
		} else if s.Logf != nil {
			s.Logf("independent market learn league=%s requests=%d/%d learned=%v base=%s ilvl=%d cat=%s",
				lg, res.Requests, experience.Trade2LearnMaxRequests, res.Learned, res.Target.BaseType, res.Target.Ilvl, res.Target.Category)
		}
		if errors.Is(err, trade.ErrBackgroundYielded) {
			st.mu.Lock()
			delete(st.lastLearnAttempt, lg)
			st.mu.Unlock()
		}
	}(league)
}

// maybeLearnFromCache compares already-cached listings in the background.
// It does not issue Trade2 requests and does not run while a foreground price
// check is using the shared pacer.
func (s *Server) maybeLearnFromCache(league string) {
	if s.Client != nil && s.Client.IsForegroundBusy() {
		return
	}
	league = strings.TrimSpace(league)
	if league == "" {
		league = s.currentLeague()
	}
	if _, _, err := s.expStore().LearnStalePools(league, s.storedRates(league)); err != nil && s.Logf != nil {
		s.Logf("listing-compare learn failed league=%s err=%v", league, err)
	}
}

func (s *Server) injectLearnedMarket(req *ai.EvaluateRequest) {
	if req == nil {
		return
	}
	if strings.TrimSpace(req.ExperienceContext) == "" {
		req.ExperienceContext = s.expStore().BuildPromptContext(req.League, req.Item)
	}
	if len(req.LearnedMarket) == 0 {
		req.LearnedMarket = s.expStore().LearnedHints(req.League, req.Item)
	}
}

func (s *Server) ingestAndLearnAsync(req ai.EvaluateRequest, adv *ai.Advice) {
	go func() {
		listings := append([]ai.ListingPayload(nil), req.Listings...)
		if adv != nil {
			for _, st := range adv.Steps {
				listings = append(listings, st.Listings...)
			}
		}
		if _, _, err := s.expStore().IngestAndLearn(req.League, req.Item.TradeCategory, req.Item.ItemClass, req.Item.BaseType, req.Item.Rarity, req.Item.Name, listings, s.storedRates(req.League)); err != nil && s.Logf != nil {
			s.Logf("ingest listing-compare cache failed: %v", err)
		}
	}()
}

// recordAgentObservation lets the experience store learn from a normal AI price check
// when the Agent reported a concrete buyer premium driver backed by >= 3 real comps
// priced at >= 1 Divine.
func (s *Server) recordAgentObservation(req ai.EvaluateRequest, adv *ai.Advice) {
	if adv == nil || adv.NoComps || adv.VendorTrash {
		return
	}
	// Auto-persist verified meta-spike findings so future valuations remember the hot build.
	if adv.MetaSpike != nil && adv.MetaSpike.IsSpiking && strings.TrimSpace(adv.MetaSpike.Cause) != "" {
		itemName := strings.TrimSpace(req.Item.Name)
		if itemName == "" {
			itemName = strings.TrimSpace(req.Item.BaseType)
		}
		spikeText := strings.TrimSpace(adv.MetaSpike.Cause)
		if itemName != "" && !strings.Contains(spikeText, itemName) {
			spikeText = "【" + itemName + "】" + spikeText
		}
		if adv.MetaSpike.TimingAdvice != "" {
			spikeText += "（" + adv.MetaSpike.TimingAdvice + "）"
		}
		spikeText = "[" + time.Now().Format("01/02") + "] " + spikeText
		if _, _, err := s.expStore().AddAgentObservation(req.League, spikeText, "異動溯源"); err != nil && s.Logf != nil {
			s.Logf("record meta spike observation failed: %v", err)
		}
	}
	driver := strings.TrimSpace(adv.BuyerDriver)
	if len([]rune(driver)) < 6 {
		return
	}
	for _, generic := range []string{"無明顯", "不明確", "無法判斷", "沒有明確", "無可比"} {
		if strings.Contains(driver, generic) {
			return
		}
	}
	rates := s.storedRates(req.League)
	high := 0
	count := func(ls []ai.ListingPayload) {
		for _, l := range ls {
			if v, ok := listingDivineValue(l, rates); ok && v >= 1 {
				high++
			}
		}
	}
	count(req.Listings)
	for _, step := range adv.Steps {
		count(step.Listings)
	}
	if high < 3 {
		return
	}
	name := strings.TrimSpace(req.Item.BaseType)
	if name == "" {
		name = strings.TrimSpace(req.Item.ItemClass)
	}
	text := driver
	if name != "" && !strings.Contains(driver, name) {
		text = "【" + name + "】" + driver
	}
	text = "[" + time.Now().Format("01/02") + "] " + text
	if _, _, err := s.expStore().AddAgentObservation(req.League, text, "查價觀察"); err != nil && s.Logf != nil {
		s.Logf("record agent observation failed: %v", err)
	}
}

func (s *Server) storedRates(league string) ai.CurrencyRates {
	var rates ai.CurrencyRates
	exp, err := s.expStore().Load(league)
	if err != nil || exp == nil {
		return rates
	}
	for i := len(exp.CurrencySnapshot) - 1; i >= 0; i-- {
		pt := exp.CurrencySnapshot[i]
		if pt.DivineToExalted > 0 || pt.DivineToChaos > 0 {
			rates.DivineToExalted = pt.DivineToExalted
			rates.DivineToChaos = pt.DivineToChaos
			break
		}
	}
	return rates
}

func listingDivineValue(l ai.ListingPayload, rates ai.CurrencyRates) (float64, bool) {
	if l.Amount <= 0 {
		return 0, false
	}
	switch strings.ToLower(strings.TrimSpace(l.Currency)) {
	case "divine":
		return l.Amount, true
	case "exalted", "exalted_orb":
		if rates.DivineToExalted > 0 {
			return l.Amount / rates.DivineToExalted, true
		}
	case "chaos":
		if rates.DivineToChaos > 0 {
			return l.Amount / rates.DivineToChaos, true
		}
	}
	if strings.Contains(l.Price, "神聖石") && l.Amount > 0 {
		return l.Amount, true
	}
	return 0, false
}
