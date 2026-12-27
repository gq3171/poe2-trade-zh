package arbitrage

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"poe2-price-checker/internal/meta"
)

const (
	defaultUserAgent = "ExileAppraiser/3.1.0 (+https://github.com/gq3171/poe2-trade-zh)"
	maxBodyBytes     = 16 * 1024 * 1024
)

type cacheEntry struct {
	fetchedAt time.Time
	resp      *SnapshotResponse
}

// Service fetches, caches, and computes Currency Arbitrage and 24H Radar snapshots.
type Service struct {
	DirectClient *http.Client
	ProxyClient  *http.Client
	HasProxy     bool

	GGGBaseURL   string
	ScoutBaseURL string
	NinjaBaseURL string
	CacheTTL     time.Duration
	Dict         *DictResolver

	// Optional test hooks to override remote fetching cleanly.
	FetchOverride func(ctx context.Context, league string) (*SnapshotResponse, error)
	KlineOverride func(ctx context.Context, league, item, quote, tf string) (*KlineResponse, error)

	mu           sync.Mutex
	cache        map[string]cacheEntry
	hourCache    map[string]HourSnapshot // key: league|epoch (immutable historical hours)
	klineCache   map[string]klineCacheEntry
	metaByBase   map[string]ItemMeta
	metaByAPI    map[string]ItemMeta
	ninjaDetails map[string]ninjaDetailsMeta
	latestEpoch  int64
}

// NewService creates a Service with automatic system proxy detection.
func NewService() *Service {
	proxyURL := meta.DetectSystemProxy()
	directTransport := &http.Transport{
		Proxy:               nil,
		MaxIdleConns:        16,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 6 * time.Second,
	}
	var proxyFunc func(*http.Request) (*url.URL, error)
	if proxyURL != nil {
		proxyFunc = http.ProxyURL(proxyURL)
	} else {
		proxyFunc = http.ProxyFromEnvironment
	}
	proxyTransport := &http.Transport{
		Proxy:               proxyFunc,
		MaxIdleConns:        16,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 6 * time.Second,
	}
	return &Service{
		DirectClient: &http.Client{Transport: directTransport, Timeout: 18 * time.Second},
		ProxyClient:  &http.Client{Transport: proxyTransport, Timeout: 18 * time.Second},
		HasProxy:     proxyURL != nil,
		GGGBaseURL:   "https://web.poecdn.com",
		ScoutBaseURL: "https://api.poe2scout.com",
		NinjaBaseURL: "https://poe.ninja",
		CacheTTL:     DefaultCacheTTL,
		Dict:         DefaultDict(),
		cache:        map[string]cacheEntry{},
		hourCache:    map[string]HourSnapshot{},
		klineCache:   map[string]klineCacheEntry{},
		metaByBase:   map[string]ItemMeta{},
		metaByAPI:    map[string]ItemMeta{},
		ninjaDetails: map[string]ninjaDetailsMeta{},
	}
}

func (s *Service) ttl() time.Duration {
	if s.CacheTTL > 0 {
		return s.CacheTTL
	}
	return DefaultCacheTTL
}

func (s *Service) dict() *DictResolver {
	if s.Dict != nil {
		return s.Dict
	}
	return DefaultDict()
}

// Snapshot returns the computed Currency Arbitrage + 24H Radar snapshot for a league.
func (s *Service) Snapshot(ctx context.Context, league string, forceRefresh bool) (*SnapshotResponse, error) {
	league = normalizeLeague(league)

	if !forceRefresh {
		s.mu.Lock()
		if ce, ok := s.cache[league]; ok && ce.resp != nil && time.Since(ce.fetchedAt) < s.ttl() {
			cp := *ce.resp
			s.mu.Unlock()
			return &cp, nil
		}
		s.mu.Unlock()
	}

	var (
		resp *SnapshotResponse
		err  error
	)
	if s.FetchOverride != nil {
		resp, err = s.FetchOverride(ctx, league)
	} else {
		resp, err = s.fetchLive(ctx, league)
	}

	if err != nil {
		// Graceful stale cache fallback if available.
		s.mu.Lock()
		if ce, ok := s.cache[league]; ok && ce.resp != nil {
			cp := *ce.resp
			cp.Stale = true
			cp.Warnings = append(append([]string{}, cp.Warnings...), "即時刷新失敗，暫時顯示快取資料："+err.Error())
			s.mu.Unlock()
			return &cp, nil
		}
		s.mu.Unlock()
		return nil, err
	}

	s.mu.Lock()
	s.cache[league] = cacheEntry{fetchedAt: time.Now(), resp: resp}
	s.mu.Unlock()
	cp := *resp
	return &cp, nil
}

func normalizeLeague(raw string) string {
	l := strings.TrimSpace(raw)
	if l == "" {
		return DefaultLeague
	}
	if strings.EqualFold(l, "Hardcore Conquerors of Wraeclast") {
		return "HC Conquerors of Wraeclast"
	}
	return l
}

func (s *Service) fetchLive(ctx context.Context, league string) (*SnapshotResponse, error) {
	var warnings []string

	// Step 1: Fetch poe2scout ExchangeSnapshot (latest epoch) + SnapshotPairs (metadata & fallback) concurrently.
	var (
		latestEpoch int64
		scoutPairs  []ScoutSnapshotPair
		ninjaSpark  map[string]NinjaSparkInfo
		wg          sync.WaitGroup
		scoutErr    error
	)

	wg.Add(3)
	go func() {
		defer wg.Done()
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if ep, err := s.fetchScoutEpoch(cctx, league); err == nil && ep > 0 {
			latestEpoch = ep
		}
	}()
	go func() {
		defer wg.Done()
		cctx, cancel := context.WithTimeout(ctx, 14*time.Second)
		defer cancel()
		pairs, err := s.fetchScoutPairs(cctx, league)
		if err != nil {
			scoutErr = err
			return
		}
		scoutPairs = pairs
	}()
	go func() {
		defer wg.Done()
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		ninjaSpark = s.fetchNinjaSparklines(cctx, league)
	}()
	wg.Wait()

	metaMap := buildMetaFromScout(scoutPairs, s.dict())
	if len(metaMap) > 0 {
		apiIdx := make(map[string]ItemMeta, len(metaMap))
		for _, m := range metaMap {
			if m.APIID != "" {
				apiIdx[strings.ToLower(m.APIID)] = m
			}
		}
		s.mu.Lock()
		s.metaByBase = metaMap
		s.metaByAPI = apiIdx
		if latestEpoch > 0 {
			s.latestEpoch = latestEpoch
		}
		s.mu.Unlock()
	}

	// If scout epoch failed, estimate latest completed UTC hour.
	if latestEpoch <= 0 {
		now := time.Now().UTC().Truncate(time.Hour)
		latestEpoch = now.Add(-1 * time.Hour).Unix()
	}

	// Step 2: Fetch GGG hourly digests: latest 6 hours + 24h-ago anchor (2 hours around t-24h) for 24h radar & stability.
	targetEpochs := []int64{
		latestEpoch,
		latestEpoch - 3600,
		latestEpoch - 2*3600,
		latestEpoch - 3*3600,
		latestEpoch - 4*3600,
		latestEpoch - 5*3600,
		latestEpoch - 23*3600,
		latestEpoch - 24*3600,
	}

	hours, gggErr := s.fetchGGGHours(ctx, league, targetEpochs)
	source := "GGG 官方交易所歷史 + poe2scout"

	// Graceful fallback to poe2scout SnapshotPairs if GGG CDN is unreachable or rate-limited.
	if len(hours) == 0 {
		if gggErr != nil {
			warnings = append(warnings, "GGG 官方歷史接口暫時無法連線，已自動切換為 poe2scout 即時快照備援")
		}
		if len(scoutPairs) > 0 {
			hours = []HourSnapshot{buildHourFromScoutPairs(latestEpoch, scoutPairs)}
			source = "poe2scout SnapshotPairs（備援）"
		} else {
			if scoutErr != nil {
				return nil, fmt.Errorf("無法取得交易所行情（GGG 與 poe2scout 皆失敗）：%v", scoutErr)
			}
			return nil, fmt.Errorf("無法取得交易所行情（尚無有效交易對資料）")
		}
	}

	routes, rates := ComputeArbitrage(hours, metaMap, s.dict())
	radar := ComputeRadar(hours, metaMap, ninjaSpark, s.dict(), rates)

	return &SnapshotResponse{
		OK:            true,
		League:        league,
		LeagueTW:      s.dict().ResolveLeagueTW(league),
		Source:        source,
		UpdatedAt:     time.Now().Format(time.RFC3339),
		SnapshotEpoch: latestEpoch,
		HoursLoaded:   len(hours),
		Disclaimer:    DisclaimerTW,
		Rates:         rates,
		Routes:        routes,
		Radar:         radar,
		Warnings:      warnings,
	}, nil
}

func (s *Service) fetchScoutEpoch(ctx context.Context, league string) (int64, error) {
	u := fmt.Sprintf("%s/poe2/Leagues/%s/ExchangeSnapshot", strings.TrimRight(s.ScoutBaseURL, "/"), url.PathEscape(league))
	body, err := s.httpGet(ctx, u)
	if err != nil {
		return 0, err
	}
	var snap ScoutExchangeSnapshot
	if err := json.Unmarshal(body, &snap); err != nil {
		return 0, err
	}
	return snap.Epoch, nil
}

func (s *Service) fetchScoutPairs(ctx context.Context, league string) ([]ScoutSnapshotPair, error) {
	u := fmt.Sprintf("%s/poe2/Leagues/%s/SnapshotPairs", strings.TrimRight(s.ScoutBaseURL, "/"), url.PathEscape(league))
	body, err := s.httpGet(ctx, u)
	if err != nil {
		return nil, err
	}
	var pairs []ScoutSnapshotPair
	if err := json.Unmarshal(body, &pairs); err != nil {
		return nil, err
	}
	return pairs, nil
}

func (s *Service) fetchGGGHours(ctx context.Context, league string, epochs []int64) ([]HourSnapshot, error) {
	var (
		mu       sync.Mutex
		results  []HourSnapshot
		firstErr error
		wg       sync.WaitGroup
		sem      = make(chan struct{}, 4) // polite concurrency limit
	)

	for _, ep := range epochs {
		cacheKey := fmt.Sprintf("%s|%d", league, ep)
		s.mu.Lock()
		cached, ok := s.hourCache[cacheKey]
		s.mu.Unlock()
		if ok {
			mu.Lock()
			results = append(results, cached)
			mu.Unlock()
			continue
		}

		wg.Add(1)
		go func(epoch int64, key string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			cctx, cancel := context.WithTimeout(ctx, 14*time.Second)
			defer cancel()
			h, err := s.fetchSingleGGGHour(cctx, league, epoch)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			if len(h.Pairs) > 0 {
				s.mu.Lock()
				// Bound hourCache to prevent unbounded memory growth.
				if len(s.hourCache) > 120 {
					s.hourCache = map[string]HourSnapshot{}
				}
				s.hourCache[key] = h
				s.mu.Unlock()
				mu.Lock()
				results = append(results, h)
				mu.Unlock()
			}
		}(ep, cacheKey)
	}
	wg.Wait()

	sort.Slice(results, func(i, j int) bool { return results[i].Epoch < results[j].Epoch })
	return results, firstErr
}

func (s *Service) fetchSingleGGGHour(ctx context.Context, league string, epoch int64) (HourSnapshot, error) {
	u := fmt.Sprintf("%s/api/currency-exchange/poe2/%d", strings.TrimRight(s.GGGBaseURL, "/"), epoch)
	body, err := s.httpGet(ctx, u)
	if err != nil {
		return HourSnapshot{}, err
	}
	var digest GGGDigest
	if err := json.Unmarshal(body, &digest); err != nil {
		return HourSnapshot{}, err
	}
	pairs := make(map[pairKey]MarketObs, 512)
	for _, m := range digest.Markets {
		if !strings.EqualFold(strings.TrimSpace(m.League), league) {
			continue
		}
		a, b := m.MarketPair[0], m.MarketPair[1]
		if a == "" || b == "" {
			continue
		}
		va, vb := m.VolumeTraded[a], m.VolumeTraded[b]
		if va <= 0 || vb <= 0 {
			continue
		}
		pk := makePairKey(a, b)
		obs := MarketObs{
			A:          pk.A,
			B:          pk.B,
			VolA:       m.VolumeTraded[pk.A],
			VolB:       m.VolumeTraded[pk.B],
			HighStockA: m.HighestStock[pk.A],
			HighStockB: m.HighestStock[pk.B],
			LowRatA:    m.LowestRatio[pk.A],
			LowRatB:    m.LowestRatio[pk.B],
			HighRatA:   m.HighestRatio[pk.A],
			HighRatB:   m.HighestRatio[pk.B],
		}
		pairs[pk] = obs
	}
	return HourSnapshot{Epoch: epoch, Pairs: pairs}, nil
}

type ninjaOverviewPayload struct {
	Items []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		DetailsID string `json:"detailsId"`
	} `json:"items"`
	Lines []struct {
		ID        string `json:"id"`
		Sparkline struct {
			TotalChange float64   `json:"totalChange"`
			Data        []float64 `json:"data"`
		} `json:"sparkline"`
	} `json:"lines"`
}

func (s *Service) fetchNinjaSparklines(ctx context.Context, league string) map[string]NinjaSparkInfo {
	types := []string{"Currency", "Ritual", "Essences", "Runes", "SoulCores", "Breach", "Fragments", "Delirium"}
	out := map[string]NinjaSparkInfo{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)

	for _, t := range types {
		wg.Add(1)
		go func(typ string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			u := fmt.Sprintf("%s/poe2/api/economy/exchange/current/overview?league=%s&type=%s",
				strings.TrimRight(s.NinjaBaseURL, "/"), url.QueryEscape(league), url.QueryEscape(typ))
			body, err := s.httpGet(ctx, u)
			if err != nil {
				return
			}
			var ov ninjaOverviewPayload
			if err := json.Unmarshal(body, &ov); err != nil {
				return
			}
			nameByID := make(map[string]string, len(ov.Items))
			s.mu.Lock()
			if s.ninjaDetails == nil {
				s.ninjaDetails = map[string]ninjaDetailsMeta{}
			}
			for _, it := range ov.Items {
				nameByID[it.ID] = it.Name
				detID := it.DetailsID
				if detID == "" {
					detID = it.ID
				}
				dm := ninjaDetailsMeta{NinjaType: typ, DetailsID: detID, NameEN: it.Name}
				s.ninjaDetails[strings.ToLower(it.ID)] = dm
				if it.Name != "" {
					s.ninjaDetails[strings.ToLower(it.Name)] = dm
				}
			}
			s.mu.Unlock()
			mu.Lock()
			for _, ln := range ov.Lines {
				info := NinjaSparkInfo{
					Change7dPct: ln.Sparkline.TotalChange,
					Sparkline7d: ln.Sparkline.Data,
				}
				out[ln.ID] = info
				if name := nameByID[ln.ID]; name != "" {
					out[strings.ToLower(name)] = info
				}
			}
			mu.Unlock()
		}(t)
	}
	wg.Wait()
	return out
}

func buildMetaFromScout(pairs []ScoutSnapshotPair, resolver *DictResolver) map[string]ItemMeta {
	out := make(map[string]ItemMeta, 700)
	add := func(c ScoutCurrencyMeta) {
		if c.BaseItemTypeID == "" {
			return
		}
		if _, exists := out[c.BaseItemTypeID]; exists {
			return
		}
		out[c.BaseItemTypeID] = ItemMeta{
			BaseItemTypeID: c.BaseItemTypeID,
			APIID:          c.ApiID,
			NameEN:         c.Text,
			NameTW:         resolver.ResolveItemNameTW(c.BaseItemTypeID, c.ApiID, c.Text),
			CategoryID:     c.CategoryApiID,
			CategoryTW:     resolver.ResolveCategoryTW(c.CategoryApiID),
			IconURL:        c.IconURL,
		}
	}
	for _, p := range pairs {
		add(p.CurrencyOne)
		add(p.CurrencyTwo)
	}
	return out
}

func buildHourFromScoutPairs(epoch int64, pairs []ScoutSnapshotPair) HourSnapshot {
	m := make(map[pairKey]MarketObs, len(pairs))
	for _, p := range pairs {
		a := p.CurrencyOne.BaseItemTypeID
		b := p.CurrencyTwo.BaseItemTypeID
		if a == "" || b == "" {
			continue
		}
		va := p.CurrencyOneData.VolumeTraded
		vb := p.CurrencyTwoData.VolumeTraded
		if va <= 0 || vb <= 0 {
			continue
		}
		pk := makePairKey(a, b)
		if pk.A == a {
			m[pk] = MarketObs{
				A: pk.A, B: pk.B,
				VolA: va, VolB: vb,
				HighStockA: p.CurrencyOneData.HighestStock,
				HighStockB: p.CurrencyTwoData.HighestStock,
			}
		} else {
			m[pk] = MarketObs{
				A: pk.A, B: pk.B,
				VolA: vb, VolB: va,
				HighStockA: p.CurrencyTwoData.HighestStock,
				HighStockB: p.CurrencyOneData.HighestStock,
			}
		}
	}
	return HourSnapshot{Epoch: epoch, Pairs: m}
}

func (s *Service) httpGet(ctx context.Context, rawURL string) ([]byte, error) {
	do := func(client *http.Client) ([]byte, error) {
		if client == nil {
			client = http.DefaultClient
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", defaultUserAgent)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	}

	if s.HasProxy && s.ProxyClient != nil {
		if b, err := do(s.ProxyClient); err == nil {
			return b, nil
		}
	}
	return do(s.DirectClient)
}
