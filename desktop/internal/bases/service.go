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
	supplied := len(listings) > 0
	flags := EvidenceFlags{}
	if supplied {
		listings = filterComparableListings(listings, it)
	}

	if !supplied && isBaseCandidate(it) {
		ilvl := itemIlvl(it)
		socks := it.Sockets
		if !req.Refresh && s != nil && s.cache != nil && it.EnBaseType != "" {
			if q, ok := s.cache.Get(league, it.EnBaseType, ilvl, socks, it.Rarity); ok {
				st := statsFromQuote(q)
				d := DecideFromEvidence(it, st, EvidenceFlags{UsedCache: true, TradeCalls: 0})
				return DecideResponse{OK: true, Decision: d, Quote: &q, Trade2Calls: 0}
			}
		}
		if searcher != nil && canSearch(it) {
			rates := req.Rates.withDefaults()
			res := searchBaseListingsRates(ctx, searcher, league, it, rates)
			flags.TradeCalls = res.Calls
			flags.WideMarket = res.WideMarket
			flags.EndsMissing = res.EndsMissing
			flags.RangeOnly = res.RangeOnly
			flags.MiddleSampled = res.MiddleOK
			if res.Err != nil {
				if errors.Is(res.Err, errRateLimited) {
					flags.RateLimited = true
					flags.RangeOnly = false
					flags.MiddleSampled = false
				} else if errors.Is(res.Err, errCloudflare) {
					flags.Cloudflare = true
					flags.RangeOnly = false
				} else {
					flags.QueryFailed = true
				}
			}
			listings = res.Listings
			if res.EndsMissing || flags.RangeOnly || flags.RateLimited {
				listings = nil
			}
			if flags.RateLimited && s != nil && s.cache != nil && it.EnBaseType != "" {
				if q, ok := s.cache.GetAny(league, it.EnBaseType, ilvl, socks, it.Rarity); ok {
					st := statsFromQuote(q)
					d := DecideFromEvidence(it, st, EvidenceFlags{UsedCache: true, RateLimited: true, TradeCalls: flags.TradeCalls})
					return DecideResponse{OK: true, Decision: d, Quote: &q, Trade2Calls: flags.TradeCalls}
				}
			}
			if flags.RateLimited || flags.QueryFailed || flags.Cloudflare {
				d := DecideFromEvidence(it, marketStats{}, flags)
				return DecideResponse{OK: true, Decision: d, Trade2Calls: flags.TradeCalls}
			}
			if flags.RangeOnly {
				st := marketStats{
					RangeLow: res.RangeLow, RangeHigh: res.RangeHigh,
					Currency: firstNonEmpty(res.RangeCurrency, "崇高石"),
				}
				d := DecideFromEvidence(it, st, flags)
				return DecideResponse{OK: true, Decision: d, Trade2Calls: flags.TradeCalls}
			}
			if flags.EndsMissing {
				d := DecideFromEvidence(it, marketStats{}, flags)
				return DecideResponse{OK: true, Decision: d, Trade2Calls: flags.TradeCalls}
			}
			listings = filterComparableListings(listings, it)
			if !res.WideMarket && res.Hits > 0 && len(listings) < MinComparable {
				flags.Insufficient = true
			}
			st := summarizeListingsRates(listings, rates)
			if supplied && st.Count < MinComparable {
				flags.Insufficient = true
			}
			var q *Quote
			if st.HasMedian && st.Count >= MinComparable && it.EnBaseType != "" && !flags.QueryFailed && !flags.Insufficient && !flags.EndsMissing && !flags.RangeOnly {
				qq := quoteFromStats(league, it.EnBaseType, displayBaseTW(it), it.Rarity, itemIlvl(it), it.Sockets, st, s.nowTime())
				if s != nil && s.cache != nil {
					s.cache.Put(qq)
				}
				q = &qq
			}
			d := DecideFromEvidence(it, st, flags)
			return DecideResponse{OK: true, Decision: d, Quote: q, Trade2Calls: flags.TradeCalls}
		}
	}

	st := summarizeListingsRates(listings, req.Rates.withDefaults())
	if supplied && st.Count < MinComparable {
		flags.Insufficient = true
	}
	var q *Quote
	if st.HasMedian && st.Count >= MinComparable && it.EnBaseType != "" && !flags.QueryFailed && !flags.Insufficient && !flags.EndsMissing && !flags.RangeOnly {
		qq := quoteFromStats(league, it.EnBaseType, displayBaseTW(it), it.Rarity, itemIlvl(it), it.Sockets, st, s.nowTime())
		if s != nil && s.cache != nil {
			s.cache.Put(qq)
		}
		q = &qq
	}
	d := DecideFromEvidence(it, st, flags)
	return DecideResponse{OK: true, Decision: d, Quote: q, Trade2Calls: flags.TradeCalls}
}

func (s *Service) nowTime() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}
