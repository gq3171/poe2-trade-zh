package bases

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Service owns the in-memory/disk quote cache used by radar and decide.
type Service struct {
	cache *QuoteCache
	now   func() time.Time
}

// NewService stores quotes under dir (typically the app config directory).
func NewService(dir string) *Service {
	s := &Service{
		cache: newQuoteCache(dir),
		now:   time.Now,
	}
	s.cache.now = func() time.Time {
		if s.now != nil {
			return s.now()
		}
		return time.Now()
	}
	return s
}

// Radar never queries Trade2.
func (s *Service) Radar(league string) RadarResponse {
	if strings.TrimSpace(league) == "" {
		league = DefaultLeague
	}
	var quotes []Quote
	if s != nil && s.cache != nil {
		quotes = s.cache.FreshForLeague(league)
	}
	now := time.Now()
	if s != nil && s.now != nil {
		now = s.now()
	}
	return BuildRadar(league, quotes, now)
}

// Decide returns the action for one copied item. Trade2 is queried only when
// the caller did not supply listings, refresh is needed, and no fresh cache exists.
func (s *Service) Decide(ctx context.Context, searcher Searcher, req DecideRequest) DecideResponse {
	league := strings.TrimSpace(req.League)
	if league == "" {
		league = DefaultLeague
	}
	it := req.Item
	if it.BaseType != "" && looksLikeInternalID(it.BaseType) {
		it.BaseType = ""
	}
	if tw := resolveBaseTW(it.EnBaseType, it.BaseType); tw != "" {
		it.BaseType = tw
	}

	listings := req.Listings
	calls := 0
	usedCache := false
	rateLimited := false
	cloudflare := false

	if len(listings) == 0 && isBaseCandidate(it) {
		band := ilvlBand(itemIlvl(it))
		if !req.Refresh && s != nil && s.cache != nil && it.EnBaseType != "" {
			if q, ok := s.cache.Get(league, it.EnBaseType, band); ok {
				st := statsFromQuote(q)
				d := DecideFromEvidence(it, st, true, false, false, 0)
				return DecideResponse{OK: true, Decision: d, Quote: &q, Trade2Calls: 0}
			}
		}
		if searcher != nil && canSearch(it) {
			res := searchBaseListings(ctx, searcher, league, it)
			calls = res.Calls
			if res.Err != nil {
				if errors.Is(res.Err, errRateLimited) {
					rateLimited = true
				}
				if errors.Is(res.Err, errCloudflare) {
					cloudflare = true
				}
			}
			listings = res.Listings
			if rateLimited && s != nil && s.cache != nil && it.EnBaseType != "" {
				if q, ok := s.cache.GetAny(league, it.EnBaseType, band); ok {
					st := statsFromQuote(q)
					d := DecideFromEvidence(it, st, true, true, false, calls)
					return DecideResponse{OK: true, Decision: d, Quote: &q, Trade2Calls: calls}
				}
			}
		}
	} else if len(listings) > 0 {
		usedCache = false
	}

	st := summarizeListings(listings)
	var q *Quote
	if st.Count > 0 && it.EnBaseType != "" {
		qq := quoteFromStats(league, it.EnBaseType, displayBaseTW(it), ilvlBand(itemIlvl(it)), st, s.nowTime())
		if s != nil && s.cache != nil {
			s.cache.Put(qq)
		}
		q = &qq
	}
	d := DecideFromEvidence(it, st, usedCache, rateLimited, cloudflare, calls)
	return DecideResponse{OK: true, Decision: d, Quote: q, Trade2Calls: calls}
}

func (s *Service) nowTime() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}
