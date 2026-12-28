package meta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// EconomyCacheTTL is how long league currency rates / emotion prices are cached in memory.
const EconomyCacheTTL = 15 * time.Minute

// CurrencyQuote holds Divine/Exalted/Chaos cross rates for a league (zero GGG Trade2 quota).
// Extra maps other currency ids (regal, alchemy, …) to exalted per 1 of that currency.
type CurrencyQuote struct {
	DivineToExalted float64
	DivineToChaos   float64
	ChaosToExalted  float64
	Extra           map[string]float64
	Source          string
}

type quoteCacheEntry struct {
	at    time.Time
	quote CurrencyQuote
}

type emotionCacheEntry struct {
	at     time.Time
	prices map[string]float64 // lower-case english emotion name -> price in Exalted
}

var (
	economyOnce sync.Once
	economyDef  *Researcher

	econMu       sync.Mutex
	quoteCache   = map[string]quoteCacheEntry{}
	emotionCache = map[string]emotionCacheEntry{}
)

// DefaultEconomy returns the process-wide economy researcher (poe.ninja / poe2scout).
func DefaultEconomy() *Researcher {
	economyOnce.Do(func() { economyDef = NewResearcher() })
	return economyDef
}

func round2e(v float64) float64 { return math.Round(v*100) / 100 }

func (q CurrencyQuote) complete() CurrencyQuote {
	if q.ChaosToExalted <= 0 && q.DivineToExalted > 0 && q.DivineToChaos > 0 {
		q.ChaosToExalted = round2e(q.DivineToExalted / q.DivineToChaos)
	}
	if q.DivineToChaos <= 0 && q.DivineToExalted > 0 && q.ChaosToExalted > 0 {
		q.DivineToChaos = round2e(q.DivineToExalted / q.ChaosToExalted)
	}
	if q.DivineToExalted <= 0 && q.DivineToChaos > 0 && q.ChaosToExalted > 0 {
		q.DivineToExalted = round2e(q.DivineToChaos * q.ChaosToExalted)
	}
	return q
}

func (q CurrencyQuote) valid() bool {
	return q.DivineToExalted > 0 || q.DivineToChaos > 0 || q.ChaosToExalted > 0
}

// LeagueCurrencyRates returns live exchange rates from poe.ninja (primary) or poe2scout (fallback),
// cached for EconomyCacheTTL per league. It never calls GGG Trade2. On transient failure of both
// sources it returns the last known (possibly stale) quote, or a zero quote.
func (r *Researcher) LeagueCurrencyRates(ctx context.Context, league string) CurrencyQuote {
	league = strings.TrimSpace(league)
	if league == "" {
		return CurrencyQuote{}
	}
	key := strings.ToLower(league)
	econMu.Lock()
	if ent, ok := quoteCache[key]; ok && time.Since(ent.at) < EconomyCacheTTL {
		econMu.Unlock()
		return ent.quote
	}
	econMu.Unlock()

	q, err := r.ninjaCurrencyRates(ctx, league)
	if err != nil || !q.valid() {
		if sq, serr := r.scoutCurrencyRates(ctx, league); serr == nil && sq.valid() {
			q = sq
		}
	}
	q = q.complete()
	if q.valid() {
		econMu.Lock()
		quoteCache[key] = quoteCacheEntry{at: time.Now(), quote: q}
		econMu.Unlock()
		return q
	}
	econMu.Lock()
	defer econMu.Unlock()
	if ent, ok := quoteCache[key]; ok {
		return ent.quote
	}
	return CurrencyQuote{}
}

type ninjaCurrencyOverview struct {
	Core struct {
		Primary string             `json:"primary"`
		Rates   map[string]float64 `json:"rates"`
	} `json:"core"`
	Lines []struct {
		ID           string  `json:"id"`
		PrimaryValue float64 `json:"primaryValue"`
	} `json:"lines"`
}

func (r *Researcher) ninjaCurrencyRates(ctx context.Context, league string) (CurrencyQuote, error) {
	base := strings.TrimRight(r.PoeNinjaBaseURL, "/")
	u := fmt.Sprintf("%s/poe2/api/economy/exchange/current/overview?league=%s&type=Currency", base, url.QueryEscape(league))
	status, ct, body, err := r.doGetTier1(ctx, u, map[string]string{"Accept": "application/json"}, 2<<20)
	if err != nil {
		return CurrencyQuote{}, err
	}
	if status != http.StatusOK || strings.Contains(strings.ToLower(ct), "text/html") {
		return CurrencyQuote{}, fmt.Errorf("poe.ninja currency HTTP %d", status)
	}
	var ov ninjaCurrencyOverview
	if err := json.Unmarshal(body, &ov); err != nil {
		return CurrencyQuote{}, err
	}
	q := CurrencyQuote{Source: "poe.ninja"}
	// core.rates is expressed in units of that currency per 1 primary (primary = divine).
	if ov.Core.Primary == "" || strings.EqualFold(ov.Core.Primary, "divine") {
		q.DivineToExalted = ov.Core.Rates["exalted"]
		q.DivineToChaos = ov.Core.Rates["chaos"]
	}
	if q.DivineToExalted <= 0 || q.DivineToChaos <= 0 {
		for _, ln := range ov.Lines {
			if ln.PrimaryValue <= 0 {
				continue
			}
			switch ln.ID {
			case "exalted":
				if q.DivineToExalted <= 0 {
					q.DivineToExalted = 1 / ln.PrimaryValue
				}
			case "chaos":
				if q.DivineToChaos <= 0 {
					q.DivineToChaos = 1 / ln.PrimaryValue
				}
			}
		}
	}
	q.DivineToExalted = round2e(q.DivineToExalted)
	q.DivineToChaos = round2e(q.DivineToChaos)
	q.Extra = ninjaExtraRates(ov, q.DivineToExalted)
	if !q.valid() {
		return CurrencyQuote{}, errors.New("poe.ninja currency overview has no rates")
	}
	return q, nil
}

func ninjaCurrencyID(id string) string {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "alch", "alchemy", "orb of alchemy":
		return "alchemy"
	case "regal", "regal orb":
		return "regal"
	default:
		return strings.ToLower(strings.TrimSpace(id))
	}
}

func ninjaExtraRates(ov ninjaCurrencyOverview, divineToExalted float64) map[string]float64 {
	if divineToExalted <= 0 {
		return nil
	}
	extra := map[string]float64{}
	if ov.Core.Rates != nil && (ov.Core.Primary == "" || strings.EqualFold(ov.Core.Primary, "divine")) {
		for id, perDivine := range ov.Core.Rates {
			cid := ninjaCurrencyID(id)
			if cid == "" || cid == "exalted" || cid == "divine" || cid == "chaos" {
				continue
			}
			if perDivine > 0 {
				extra[cid] = round2e(divineToExalted / perDivine)
			}
		}
	}
	for _, ln := range ov.Lines {
		if ln.PrimaryValue <= 0 {
			continue
		}
		cid := ninjaCurrencyID(ln.ID)
		if cid == "" || cid == "exalted" || cid == "divine" || cid == "chaos" {
			continue
		}
		if extra[cid] > 0 {
			continue
		}
		extra[cid] = round2e(ln.PrimaryValue * divineToExalted)
	}
	if len(extra) == 0 {
		return nil
	}
	return extra
}

func (r *Researcher) scoutCurrencyRates(ctx context.Context, league string) (CurrencyQuote, error) {
	base := strings.TrimRight(r.Poe2ScoutBaseURL, "/")
	status, ct, body, err := r.doGetTier1(ctx, base+"/poe2/Leagues", map[string]string{"Accept": "application/json"}, 2<<20)
	if err != nil {
		return CurrencyQuote{}, err
	}
	if status != http.StatusOK || strings.Contains(strings.ToLower(ct), "text/html") {
		return CurrencyQuote{}, fmt.Errorf("poe2scout leagues HTTP %d", status)
	}
	var leagues []struct {
		Value            string  `json:"Value"`
		DivinePrice      float64 `json:"DivinePrice"`
		ChaosDivinePrice float64 `json:"ChaosDivinePrice"`
	}
	if err := json.Unmarshal(body, &leagues); err != nil {
		return CurrencyQuote{}, err
	}
	for _, lg := range leagues {
		if strings.EqualFold(strings.TrimSpace(lg.Value), league) {
			q := CurrencyQuote{
				DivineToExalted: round2e(lg.DivinePrice),
				DivineToChaos:   round2e(lg.ChaosDivinePrice),
				Source:          "poe2scout",
			}
			if !q.valid() {
				return CurrencyQuote{}, errors.New("poe2scout league has no prices")
			}
			return q, nil
		}
	}
	return CurrencyQuote{}, errors.New("league not found on poe2scout")
}

// EmotionPricesExalted returns Liquid Emotion prices (lower-case English name -> Exalted),
// from poe.ninja Delirium exchange overview, falling back to poe2scout delirium items.
// Never calls GGG Trade2. Cached for EconomyCacheTTL per league.
func (r *Researcher) EmotionPricesExalted(ctx context.Context, league string) map[string]float64 {
	league = strings.TrimSpace(league)
	if league == "" {
		return nil
	}
	key := strings.ToLower(league)
	econMu.Lock()
	if ent, ok := emotionCache[key]; ok && time.Since(ent.at) < EconomyCacheTTL {
		econMu.Unlock()
		return ent.prices
	}
	econMu.Unlock()

	prices, err := r.ninjaEmotionPrices(ctx, league)
	if err != nil || len(prices) == 0 {
		if sp, serr := r.scoutEmotionPrices(ctx, league); serr == nil && len(sp) > 0 {
			prices = sp
		}
	}
	if len(prices) > 0 {
		econMu.Lock()
		emotionCache[key] = emotionCacheEntry{at: time.Now(), prices: prices}
		econMu.Unlock()
		return prices
	}
	econMu.Lock()
	defer econMu.Unlock()
	if ent, ok := emotionCache[key]; ok {
		return ent.prices
	}
	return nil
}

func (r *Researcher) ninjaEmotionPrices(ctx context.Context, league string) (map[string]float64, error) {
	base := strings.TrimRight(r.PoeNinjaBaseURL, "/")
	u := fmt.Sprintf("%s/poe2/api/economy/exchange/current/overview?league=%s&type=Delirium", base, url.QueryEscape(league))
	status, ct, body, err := r.doGetTier1(ctx, u, map[string]string{"Accept": "application/json"}, 2<<20)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK || strings.Contains(strings.ToLower(ct), "text/html") {
		return nil, fmt.Errorf("poe.ninja delirium HTTP %d", status)
	}
	var ov struct {
		Core struct {
			Primary string             `json:"primary"`
			Rates   map[string]float64 `json:"rates"`
		} `json:"core"`
		Items []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
		Lines []struct {
			ID           string  `json:"id"`
			PrimaryValue float64 `json:"primaryValue"`
		} `json:"lines"`
	}
	if err := json.Unmarshal(body, &ov); err != nil {
		return nil, err
	}
	divToEx := ov.Core.Rates["exalted"]
	if divToEx <= 0 {
		q := r.LeagueCurrencyRates(ctx, league)
		divToEx = q.DivineToExalted
	}
	if divToEx <= 0 {
		return nil, errors.New("no divine->exalted rate for emotion conversion")
	}
	names := map[string]string{}
	for _, it := range ov.Items {
		names[it.ID] = it.Name
	}
	out := map[string]float64{}
	for _, ln := range ov.Lines {
		nm := strings.ToLower(strings.TrimSpace(names[ln.ID]))
		if nm == "" || ln.PrimaryValue <= 0 || !strings.Contains(nm, "liquid") {
			continue
		}
		out[nm] = round2e(ln.PrimaryValue * divToEx)
	}
	return out, nil
}

func (r *Researcher) scoutEmotionPrices(ctx context.Context, league string) (map[string]float64, error) {
	items, err := r.getScoutItems(ctx, league)
	if err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for _, it := range items {
		if !strings.EqualFold(it.CategoryApiID, "delirium") || it.CurrentPrice <= 0 {
			continue
		}
		nm := strings.ToLower(strings.TrimSpace(it.Text))
		if !strings.Contains(nm, "liquid") {
			continue
		}
		out[nm] = round2e(it.CurrentPrice)
	}
	return out, nil
}

// UniqueQuote is one poe.ninja unique item price snapshot.
type UniqueQuote struct {
	Category    string // 武器 / 護甲 / 飾品 / 珠寶 / 藥劑
	Name        string
	BaseType    string
	DivineValue float64
	Change7dPct float64
	Listings    int
	Mods        []string
}

type ninjaUniqueOverview struct {
	Core struct {
		Primary string             `json:"primary"`
		Rates   map[string]float64 `json:"rates"`
	} `json:"core"`
	Lines []struct {
		Name              string  `json:"name"`
		BaseType          string  `json:"baseType"`
		PrimaryValue      float64 `json:"primaryValue"`
		ListingCount      int     `json:"listingCount"`
		ExplicitModifiers []struct {
			Text string `json:"text"`
		} `json:"explicitModifiers"`
		SparkLine struct {
			TotalChange float64 `json:"totalChange"`
		} `json:"sparkLine"`
	} `json:"lines"`
}

func cleanNinjaMod(s string) string {
	// "[Rune|Runes]" -> "Runes", "[Lightning]" -> "Lightning"
	var b strings.Builder
	for {
		i := strings.Index(s, "[")
		j := strings.Index(s, "]")
		if i < 0 || j < i {
			break
		}
		inner := s[i+1 : j]
		if k := strings.Index(inner, "|"); k >= 0 {
			inner = inner[k+1:]
		}
		b.WriteString(s[:i])
		b.WriteString(inner)
		s = s[j+1:]
	}
	b.WriteString(s)
	return strings.TrimSpace(b.String())
}

// MarketUniqueSnapshot pulls unique item prices from poe.ninja (zero GGG Trade2 quota).
func (r *Researcher) MarketUniqueSnapshot(ctx context.Context, league string) ([]UniqueQuote, error) {
	base := strings.TrimRight(r.PoeNinjaBaseURL, "/")
	types := []struct{ Type, Label string }{
		{"UniqueWeapons", "武器"},
		{"UniqueArmours", "護甲"},
		{"UniqueAccessories", "飾品"},
		{"UniqueJewels", "珠寶"},
		{"UniqueFlasks", "藥劑"},
	}
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out []UniqueQuote
		ok  int
	)
	for _, t := range types {
		t := t
		wg.Add(1)
		go func() {
			defer wg.Done()
			u := fmt.Sprintf("%s/poe2/api/economy/stash/current/item/overview?league=%s&type=%s", base, url.QueryEscape(league), t.Type)
			status, ct, body, err := r.doGetTier1(ctx, u, map[string]string{"Accept": "application/json"}, 6<<20)
			if err != nil || status != http.StatusOK || strings.Contains(strings.ToLower(ct), "text/html") {
				return
			}
			var ov ninjaUniqueOverview
			if json.Unmarshal(body, &ov) != nil {
				return
			}
			divToEx := ov.Core.Rates["exalted"]
			var local []UniqueQuote
			for _, ln := range ov.Lines {
				if ln.PrimaryValue <= 0 || strings.TrimSpace(ln.Name) == "" {
					continue
				}
				dv := ln.PrimaryValue
				if strings.EqualFold(ov.Core.Primary, "exalted") && divToEx > 0 {
					dv = ln.PrimaryValue / divToEx
				}
				mods := make([]string, 0, 4)
				for _, m := range ln.ExplicitModifiers {
					if c := cleanNinjaMod(m.Text); c != "" {
						mods = append(mods, c)
					}
					if len(mods) >= 4 {
						break
					}
				}
				local = append(local, UniqueQuote{
					Category:    t.Label,
					Name:        ln.Name,
					BaseType:    ln.BaseType,
					DivineValue: math.Round(dv*100) / 100,
					Change7dPct: math.Round(ln.SparkLine.TotalChange*10) / 10,
					Listings:    ln.ListingCount,
					Mods:        mods,
				})
			}
			mu.Lock()
			ok++
			out = append(out, local...)
			mu.Unlock()
		}()
	}
	wg.Wait()
	if ok == 0 {
		return nil, errors.New("poe.ninja unique overview unavailable")
	}
	return out, nil
}

// TopValued returns the n most expensive uniques.
func TopValued(items []UniqueQuote, n int) []UniqueQuote {
	cp := append([]UniqueQuote(nil), items...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].DivineValue > cp[j].DivineValue })
	if len(cp) > n {
		cp = cp[:n]
	}
	return cp
}

// TopSurging returns up to n uniques with the largest positive 7d change (worth >= minDivine).
func TopSurging(items []UniqueQuote, n int, minDivine float64) []UniqueQuote {
	var cp []UniqueQuote
	for _, it := range items {
		if it.Change7dPct >= 25 && it.DivineValue >= minDivine {
			cp = append(cp, it)
		}
	}
	sort.Slice(cp, func(i, j int) bool { return cp[i].Change7dPct > cp[j].Change7dPct })
	if len(cp) > n {
		cp = cp[:n]
	}
	return cp
}
