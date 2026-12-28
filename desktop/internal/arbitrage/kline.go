package arbitrage

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	KlineCacheTTL       = 15 * time.Minute
	KlineDisclaimer1hTW = "小時級成交區間（非逐筆盤口）· 開收為逐小時 VWAP，高低為該小時成交比率區間"
	KlineDisclaimer1dTW = "日線成交均價（非逐筆盤口）· 來源：poe.ninja 逐日配對歷史"
)

// KlineCandle is a single OHLCV candlestick bar.
type KlineCandle struct {
	TS        int64   `json:"ts"`
	TimeLabel string  `json:"time_label"`
	Open      float64 `json:"open"`
	High      float64 `json:"high"`
	Low       float64 `json:"low"`
	Close     float64 `json:"close"`
	Volume    float64 `json:"volume"`
	Stock     int64   `json:"stock"`
}

// KlineResponse is returned by GET /api/arbitrage/kline.
type KlineResponse struct {
	OK              bool          `json:"ok"`
	ItemID          string        `json:"item_id"`
	ItemNameZH      string        `json:"item_name_zh"`
	ItemNameEN      string        `json:"item_name_en,omitempty"`
	Quote           string        `json:"quote"`
	QuoteNameZH     string        `json:"quote_name_zh"`
	Timeframe       string        `json:"timeframe"`
	AvailableQuotes []string      `json:"available_quotes"`
	Candles         []KlineCandle `json:"candles"`
	LastPrice       float64       `json:"last_price"`
	ChangePct       float64       `json:"change_pct"`
	High24h         float64       `json:"high_24h"`
	Low24h          float64       `json:"low_24h"`
	Volume24h       float64       `json:"volume_24h"`
	Source          string        `json:"source"`
	Disclaimer      string        `json:"disclaimer"`
}

type klineCacheEntry struct {
	fetchedAt time.Time
	resp      *KlineResponse
}

type ninjaDetailsMeta struct {
	NinjaType string
	DetailsID string
	NameEN    string
}

// BuildHourlyCandles builds 1h OHLCV candles and available quotes from sorted GGG HourSnapshots.
func BuildHourlyCandles(hours []HourSnapshot, itemBaseID, quote string) ([]KlineCandle, []string) {
	if len(hours) == 0 || itemBaseID == "" {
		return nil, nil
	}
	sorted := make([]HourSnapshot, len(hours))
	copy(sorted, hours)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Epoch < sorted[j].Epoch })

	// Detect available quotes across the loaded hours.
	avail := make([]string, 0, 3)
	for _, q := range []string{"exalted", "chaos", "divine"} {
		refBase := refCodeToBase[q]
		for _, h := range sorted {
			if _, ok := getDirectional(h, itemBaseID, refBase); ok {
				avail = append(avail, q)
				break
			}
		}
	}

	refBase := refCodeToBase[normalizeRefCurrency(quote, "exalted")]
	var candles []KlineCandle
	var prevClose float64

	for _, h := range sorted {
		obs, ok := getDirectional(h, itemBaseID, refBase)
		if !ok || obs.VWAP <= 0 {
			continue
		}
		closeP := obs.VWAP
		openP := closeP
		if prevClose > 0 {
			openP = prevClose
		}
		bodyMax := math.Max(openP, closeP)
		bodyMin := math.Min(openP, closeP)

		// Clamp extreme single-unit outlier wicks sensibly while keeping real traded range.
		highP := obs.Hi
		if highP < bodyMax {
			highP = bodyMax
		}
		if bodyMax > 0 && highP > bodyMax*1.45 {
			highP = bodyMax * 1.45
		}
		lowP := obs.Lo
		if lowP <= 0 || lowP > bodyMin {
			lowP = bodyMin
		}
		if bodyMin > 0 && lowP < bodyMin*0.65 {
			lowP = bodyMin * 0.65
		}

		t := time.Unix(h.Epoch, 0).Local()
		candles = append(candles, KlineCandle{
			TS:        h.Epoch,
			TimeLabel: t.Format("01-02 15:00"),
			Open:      round4(openP),
			High:      round4(highP),
			Low:       round4(lowP),
			Close:     round4(closeP),
			Volume:    float64(obs.VolX),
			Stock:     obs.StockX,
		})
		prevClose = closeP
	}
	return candles, avail
}

type ninjaDetailsPayload struct {
	Item struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Category  string `json:"category"`
		DetailsID string `json:"detailsId"`
	} `json:"item"`
	Pairs []struct {
		ID                 string  `json:"id"`
		Rate               float64 `json:"rate"`
		VolumePrimaryValue float64 `json:"volumePrimaryValue"`
		History            []struct {
			Timestamp          string  `json:"timestamp"`
			Rate               float64 `json:"rate"`
			VolumePrimaryValue float64 `json:"volumePrimaryValue"`
		} `json:"history"`
	} `json:"pairs"`
}

// BuildDailyCandlesFromNinja parses poe.ninja details pairs history into daily candles.
func BuildDailyCandlesFromNinja(payload ninjaDetailsPayload, quote string) ([]KlineCandle, []string) {
	qNorm := normalizeRefCurrency(quote, "exalted")
	avail := make([]string, 0, 3)
	var chosenIdx = -1

	for i, p := range payload.Pairs {
		pid := strings.ToLower(strings.TrimSpace(p.ID))
		if pid != "exalted" && pid != "chaos" && pid != "divine" {
			continue
		}
		if len(p.History) > 0 {
			avail = append(avail, pid)
			if pid == qNorm {
				chosenIdx = i
			}
		}
	}
	if chosenIdx < 0 && len(avail) > 0 {
		for i, p := range payload.Pairs {
			if strings.EqualFold(p.ID, avail[0]) {
				chosenIdx = i
				break
			}
		}
	}
	if chosenIdx < 0 {
		return nil, avail
	}

	hist := make([]struct {
		ts  int64
		lbl string
		r   float64
		vol float64
	}, 0, len(payload.Pairs[chosenIdx].History))

	for _, pt := range payload.Pairs[chosenIdx].History {
		if pt.Rate <= 0 {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, pt.Timestamp)
		if err != nil {
			continue
		}
		hist = append(hist, struct {
			ts  int64
			lbl string
			r   float64
			vol float64
		}{
			ts:  parsed.Unix(),
			lbl: parsed.Format("01-02"),
			r:   pt.Rate,
			vol: pt.VolumePrimaryValue,
		})
	}
	sort.Slice(hist, func(i, j int) bool { return hist[i].ts < hist[j].ts })

	candles := make([]KlineCandle, 0, len(hist))
	var prev float64
	for _, pt := range hist {
		openP := pt.r
		if prev > 0 {
			openP = prev
		}
		closeP := pt.r
		highP := math.Max(openP, closeP)
		lowP := math.Min(openP, closeP)
		candles = append(candles, KlineCandle{
			TS:        pt.ts,
			TimeLabel: pt.lbl,
			Open:      round4(openP),
			High:      round4(highP),
			Low:       round4(lowP),
			Close:     round4(closeP),
			Volume:    round2(pt.vol),
		})
		prev = closeP
	}
	return candles, avail
}

// summarizeCandles fills LastPrice, ChangePct, High24h, Low24h, Volume24h on resp.
func summarizeCandles(resp *KlineResponse) {
	if resp == nil || len(resp.Candles) == 0 {
		return
	}
	first := resp.Candles[0]
	last := resp.Candles[len(resp.Candles)-1]
	resp.LastPrice = last.Close
	if first.Open > 0 {
		resp.ChangePct = round2((last.Close - first.Open) / first.Open * 100.0)
	}
	hi := resp.Candles[0].High
	lo := resp.Candles[0].Low
	var vol float64
	for _, c := range resp.Candles {
		if c.High > hi {
			hi = c.High
		}
		if c.Low > 0 && (lo <= 0 || c.Low < lo) {
			lo = c.Low
		}
		vol += c.Volume
	}
	resp.High24h = round4(hi)
	resp.Low24h = round4(lo)
	resp.Volume24h = round2(vol)
}

// Kline returns 1h (last 24h GGG hourly digests) or 1d (7-16d poe.ninja daily history) OHLCV candles.
func (s *Service) Kline(ctx context.Context, league, itemQuery, quote, tf string) (*KlineResponse, error) {
	league = normalizeLeague(league)
	quote = normalizeRefCurrency(quote, "exalted")
	tf = strings.ToLower(strings.TrimSpace(tf))
	if tf != "1d" {
		tf = "1h"
	}
	itemQuery = strings.TrimSpace(itemQuery)
	if itemQuery == "" {
		return nil, fmt.Errorf("缺少物品代碼")
	}

	if s.KlineOverride != nil {
		return s.KlineOverride(ctx, league, itemQuery, quote, tf)
	}

	cacheKey := fmt.Sprintf("%s|%s|%s|%s", league, itemQuery, quote, tf)
	s.mu.Lock()
	if ce, ok := s.klineCache[cacheKey]; ok && ce.resp != nil && time.Since(ce.fetchedAt) < KlineCacheTTL {
		cp := *ce.resp
		s.mu.Unlock()
		return &cp, nil
	}
	s.mu.Unlock()

	val, err := s.klineSF.Do(ctx, cacheKey, func() (any, error) {
		// Re-check cache in case a concurrent caller just populated it.
		s.mu.Lock()
		if ce, ok := s.klineCache[cacheKey]; ok && ce.resp != nil && time.Since(ce.fetchedAt) < KlineCacheTTL {
			s.mu.Unlock()
			return ce.resp, nil
		}
		s.mu.Unlock()

		metaItem, latestEpoch := s.resolveItemAndEpoch(ctx, league, itemQuery)

		var (
			resp *KlineResponse
			err  error
		)
		if tf == "1d" {
			resp, err = s.fetchDailyKline(ctx, league, metaItem, quote)
			if err != nil || resp == nil || len(resp.Candles) == 0 {
				resp, err = s.fetchHourlyKline(ctx, league, metaItem, quote, latestEpoch)
			}
		} else {
			resp, err = s.fetchHourlyKline(ctx, league, metaItem, quote, latestEpoch)
		}
		if err != nil {
			return nil, err
		}

		s.mu.Lock()
		if s.klineCache == nil {
			s.klineCache = map[string]klineCacheEntry{}
		}
		now := time.Now()
		// Evict expired entries first, then oldest if still above maxKlineCacheSize.
		for k, v := range s.klineCache {
			if now.Sub(v.fetchedAt) >= KlineCacheTTL {
				delete(s.klineCache, k)
			}
		}
		for len(s.klineCache) >= maxKlineCacheSize {
			var oldestKey string
			var oldestAt time.Time
			for k, v := range s.klineCache {
				if oldestKey == "" || v.fetchedAt.Before(oldestAt) {
					oldestKey = k
					oldestAt = v.fetchedAt
				}
			}
			if oldestKey == "" {
				break
			}
			delete(s.klineCache, oldestKey)
		}
		s.klineCache[cacheKey] = klineCacheEntry{fetchedAt: now, resp: resp}
		s.mu.Unlock()
		return resp, nil
	})
	if err != nil {
		return nil, err
	}
	resp := val.(*KlineResponse)
	cp := *resp
	return &cp, nil
}

func (s *Service) resolveItemAndEpoch(ctx context.Context, league, itemQuery string) (ItemMeta, int64) {
	s.mu.Lock()
	baseMap := s.metaByBase
	apiMap := s.metaByAPI
	latestEpoch := s.latestEpoch
	s.mu.Unlock()

	if len(baseMap) == 0 || latestEpoch <= 0 {
		// Populate metadata & epoch via Snapshot (cached if already fetched).
		if snap, err := s.Snapshot(ctx, league, false); err == nil && snap != nil {
			latestEpoch = snap.SnapshotEpoch
		}
		s.mu.Lock()
		baseMap = s.metaByBase
		apiMap = s.metaByAPI
		if latestEpoch <= 0 {
			latestEpoch = s.latestEpoch
		}
		s.mu.Unlock()
	}

	if m, ok := baseMap[itemQuery]; ok {
		return m, latestEpoch
	}
	if m, ok := apiMap[strings.ToLower(itemQuery)]; ok {
		return m, latestEpoch
	}
	m := ItemMeta{
		BaseItemTypeID: itemQuery,
		APIID:          itemQuery,
	}
	applyLeagueCurrencyAlias(&m)
	m.NameTW = s.dict().ResolveItemNameTW(m.BaseItemTypeID, m.APIID, m.NameEN)
	if looksLikeInternalItemID(m.NameTW) {
		m.NameTW = unknownItemNameTW
	}
	return m, latestEpoch
}

func (s *Service) fetchHourlyKline(ctx context.Context, league string, item ItemMeta, quote string, latestEpoch int64) (*KlineResponse, error) {
	if latestEpoch <= 0 {
		latestEpoch = time.Now().UTC().Truncate(time.Hour).Add(-1 * time.Hour).Unix()
	}
	epochs := make([]int64, 0, 24)
	for i := 0; i < 24; i++ {
		epochs = append(epochs, latestEpoch-int64(i)*3600)
	}
	hours, err := s.fetchGGGHours(ctx, league, epochs)
	if len(hours) == 0 {
		if err != nil {
			return nil, fmt.Errorf("無法載入小時級 K 線：%v", err)
		}
		return nil, fmt.Errorf("尚無小時級歷史資料")
	}

	candles, avail := BuildHourlyCandles(hours, item.BaseItemTypeID, quote)
	// If requested quote had 0 candles but another quote is available, switch to first available.
	usedQuote := quote
	if len(candles) == 0 && len(avail) > 0 {
		usedQuote = avail[0]
		candles, avail = BuildHourlyCandles(hours, item.BaseItemTypeID, usedQuote)
	}

	resp := &KlineResponse{
		OK:              true,
		ItemID:          item.BaseItemTypeID,
		ItemNameZH:      item.NameTW,
		ItemNameEN:      item.NameEN,
		Quote:           usedQuote,
		QuoteNameZH:     CurrencyNameTW(usedQuote),
		Timeframe:       "1h",
		AvailableQuotes: avail,
		Candles:         candles,
		Source:          "GGG 官方交易所小時級歷史",
		Disclaimer:      KlineDisclaimer1hTW,
	}
	summarizeCandles(resp)
	return resp, nil
}

func (s *Service) fetchDailyKline(ctx context.Context, league string, item ItemMeta, quote string) (*KlineResponse, error) {
	s.mu.Lock()
	nm, ok := s.ninjaDetails[strings.ToLower(item.APIID)]
	if !ok && item.NameEN != "" {
		nm, ok = s.ninjaDetails[strings.ToLower(item.NameEN)]
	}
	s.mu.Unlock()

	if !ok || nm.DetailsID == "" || nm.NinjaType == "" {
		// Best-effort guess from category & apiID.
		nm = ninjaDetailsMeta{
			NinjaType: guessNinjaType(item.CategoryID),
			DetailsID: item.APIID,
			NameEN:    item.NameEN,
		}
	}
	if nm.DetailsID == "" {
		return nil, fmt.Errorf("缺少 poe.ninja detailsId")
	}

	u := fmt.Sprintf("%s/poe2/api/economy/exchange/current/details?league=%s&type=%s&id=%s",
		strings.TrimRight(s.NinjaBaseURL, "/"),
		url.QueryEscape(league),
		url.QueryEscape(nm.NinjaType),
		url.QueryEscape(nm.DetailsID),
	)
	body, err := s.httpGet(ctx, u)
	if err != nil {
		return nil, err
	}
	var payload ninjaDetailsPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	candles, avail := BuildDailyCandlesFromNinja(payload, quote)
	if len(candles) == 0 {
		return nil, fmt.Errorf("poe.ninja 無日線歷史資料")
	}
	usedQuote := quote
	foundQ := false
	for _, q := range avail {
		if q == quote {
			foundQ = true
			break
		}
	}
	if !foundQ && len(avail) > 0 {
		usedQuote = avail[0]
	}

	resp := &KlineResponse{
		OK:              true,
		ItemID:          item.BaseItemTypeID,
		ItemNameZH:      item.NameTW,
		ItemNameEN:      item.NameEN,
		Quote:           usedQuote,
		QuoteNameZH:     CurrencyNameTW(usedQuote),
		Timeframe:       "1d",
		AvailableQuotes: avail,
		Candles:         candles,
		Source:          "poe.ninja 逐日配對歷史",
		Disclaimer:      KlineDisclaimer1dTW,
	}
	summarizeCandles(resp)
	return resp, nil
}

func guessNinjaType(catID string) string {
	switch strings.ToLower(strings.TrimSpace(catID)) {
	case "ritual", "omens":
		return "Ritual"
	case "essences":
		return "Essences"
	case "runes":
		return "Runes"
	case "soulcores", "soul_cores", "ultimatum":
		return "SoulCores"
	case "breach", "catalysts":
		return "Breach"
	case "fragments":
		return "Fragments"
	case "delirium":
		return "Delirium"
	case "expedition":
		return "Expedition"
	case "idols":
		return "Idols"
	default:
		return "Currency"
	}
}
