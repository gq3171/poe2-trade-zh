package experience

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/trade"
)

// LearnTarget is one similar-equipment group the independent learner will sample.
// Comparable groups are exact base type + exact item level. Category-only
// seeds discover live (base, ilvl) pairs; they are not compared as one pool.
type LearnTarget struct {
	BaseType string
	Category string
	Rarity   string
	Name     string
	Ilvl     int
}

// ScanResult reports one independent market-learn cycle.
type ScanResult struct {
	Requests    int
	Learned     bool
	Target      LearnTarget
	Yielded     bool
	RateLimited bool
}

// independentSeeds rotate when the queue has no stale similar base to refresh.
// Category-only rows discover live English bases from Trade2 listings; typed
// rows sample one comparable base (the grouping used for pricing).
var independentSeeds = []LearnTarget{
	{Category: "armour.boots", Rarity: "rare"},
	{BaseType: "Slink Greaves", Category: "armour.boots", Rarity: "rare"},
	{Category: "armour.helmet", Rarity: "rare"},
	{Category: "armour.chest", Rarity: "rare"},
	{Category: "armour.gloves", Rarity: "rare"},
	{BaseType: "Vaal Gauntlets", Category: "armour.gloves", Rarity: "rare", Ilvl: 81},
	{Category: "accessory.ring", Rarity: "rare"},
	{Category: "accessory.amulet", Rarity: "rare"},
	{Category: "accessory.belt", Rarity: "rare"},
	{Category: "weapon.wand", Rarity: "rare"},
	{Category: "weapon.bow", Rarity: "rare"},
	{Category: "weapon.crossbow", Rarity: "rare"},
	{Category: "jewel", Rarity: "rare"},
	{Category: "map.waystone", Rarity: "rare"},
}

// SampleMarketAndLearn looks at the live market for one similar-equipment group
// (not as part of a user appraisal), caches those listings, and may store a
// reusable high-vs-low regularity. It stops immediately on HTTP 429 or when
// the shared pacer yields to a foreground price check.
func SampleMarketAndLearn(ctx context.Context, st *Store, searcher ai.MarketSearcher, league string, rates ai.CurrencyRates) (ScanResult, error) {
	out := ScanResult{}
	if st == nil {
		return out, fmt.Errorf("experience store unavailable")
	}
	if searcher == nil {
		return out, fmt.Errorf("市集檢索通道不可用")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	target, err := st.pickAndAdvanceLearnTarget(league)
	if err != nil {
		return out, err
	}
	out.Target = target
	if target.BaseType == "" && target.Category == "" && target.Name == "" {
		return out, nil
	}

	q := ai.SimilarQuery{
		BaseType: target.BaseType,
		Category: target.Category,
		Rarity:   target.Rarity,
		Name:     target.Name,
		Indexed:  "3days",
	}
	if target.Ilvl > 0 {
		q.MinIlvl = target.Ilvl
		q.MaxIlvl = target.Ilvl
	}

	var collected []ai.ListingPayload
	for _, high := range []bool{true, false} {
		if out.Requests >= Trade2LearnMaxRequests {
			break
		}
		rows, n, ferr := ai.FetchSimilarBand(ctx, searcher, league, q, high, 10)
		out.Requests += n
		if errors.Is(ferr, trade.ErrBackgroundYielded) {
			out.Yielded = true
			_, _ = st.ingestScanListings(league, target, collected, rates)
			return out, ferr
		}
		if ai.IsTrade2RateLimited(ferr, 0) {
			out.RateLimited = true
			_, _ = st.ingestScanListings(league, target, collected, rates)
			_ = st.markIndependentScan(league, time.Now())
			return out, ai.ErrTrade2RateLimited
		}
		if ferr != nil {
			_, _ = st.ingestScanListings(league, target, collected, rates)
			return out, ferr
		}
		collected = append(collected, rows...)
	}

	learned, err := st.ingestScanListings(league, target, collected, rates)
	out.Learned = learned
	if markErr := st.markIndependentScan(league, time.Now()); err == nil {
		err = markErr
	}
	return out, err
}

func (s *Store) pickAndAdvanceLearnTarget(league string) (LearnTarget, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	league = normalizeLeague(league)
	exp, err := s.loadLocked(league)
	if err != nil {
		return LearnTarget{}, err
	}
	now := time.Now()
	exp.ListingPool = pruneListingPool(exp.ListingPool, now)

	for i, b := range exp.LearnQueue {
		b = strings.TrimSpace(b)
		if b == "" {
			continue
		}
		target := parseLearnToken(b)
		if target.BaseType == "" || target.Ilvl <= 0 {
			continue
		}
		key := poolKey(target.BaseType, target.Rarity, target.Name, target.Ilvl)
		last := exp.ListingLearnAt[key]
		if !last.IsZero() && now.Sub(last) < LearnCooldown {
			continue
		}
		exp.LearnQueue = append(exp.LearnQueue[:i], exp.LearnQueue[i+1:]...)
		exp.LearnQueue = append(exp.LearnQueue, b)
		if err := s.saveLocked(exp); err != nil {
			return LearnTarget{}, err
		}
		return target, nil
	}

	if len(independentSeeds) == 0 {
		return LearnTarget{}, nil
	}
	idx := exp.LearnCursor % len(independentSeeds)
	if idx < 0 {
		idx = 0
	}
	target := independentSeeds[idx]
	exp.LearnCursor = idx + 1
	if err := s.saveLocked(exp); err != nil {
		return LearnTarget{}, err
	}
	return target, nil
}

func (s *Store) ingestScanListings(league string, target LearnTarget, listings []ai.ListingPayload, rates ai.CurrencyRates) (bool, error) {
	if len(listings) == 0 {
		return false, nil
	}
	rarity := target.Rarity
	if rarity == "" {
		rarity = "rare"
	}
	_, learned, err := s.IngestAndLearn(league, target.Category, "", target.BaseType, rarity, target.Name, listings, rates)
	return learned, err
}

func (s *Store) markIndependentScan(league string, at time.Time) error {
	if s == nil {
		return fmt.Errorf("experience store unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	league = normalizeLeague(league)
	exp, err := s.loadLocked(league)
	if err != nil {
		return err
	}
	exp.LastIndependentScan = at
	return s.saveLocked(exp)
}

// IndependentScanDue reports whether this league may start a new market sample.
func (s *Store) IndependentScanDue(league string) bool {
	if s == nil {
		return false
	}
	exp, err := s.Load(league)
	if err != nil || exp == nil {
		return true
	}
	if exp.LastIndependentScan.IsZero() {
		return true
	}
	return time.Since(exp.LastIndependentScan) >= LearnScanInterval
}
