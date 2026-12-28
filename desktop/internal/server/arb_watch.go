package server

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"poe2-price-checker/internal/arbitrage"
	"poe2-price-checker/internal/config"
)

type arbWatchState struct {
	mu       sync.Mutex
	league   string
	live     bool
	inFlight bool
	stop     chan struct{}
	kick     chan struct{}
	once     sync.Once
}

func (s *Server) arbWatchState() *arbWatchState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.arbWatch == nil {
		s.arbWatch = &arbWatchState{
			stop: make(chan struct{}),
			kick: make(chan struct{}, 1),
		}
	}
	return s.arbWatch
}

func (s *Server) arbitrageRuns() *arbitrage.RunStore {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ArbitrageRuns == nil {
		s.ArbitrageRuns = arbitrage.NewRunStore(config.Dir())
	}
	return s.ArbitrageRuns
}

func (s *Server) noteArbitrageLeague(league string) {
	league = strings.TrimSpace(league)
	st := s.arbWatchState()
	st.mu.Lock()
	st.live = true
	if league != "" {
		st.league = league
	}
	st.mu.Unlock()
}

func (s *Server) emitArbitrageNotify(rem arbitrage.RunReminder) {
	s.mu.Lock()
	fn := s.onNotify
	s.mu.Unlock()
	if fn == nil {
		return
	}
	raw, err := json.Marshal(rem)
	if err != nil {
		raw = nil
	}
	fn(rem.BalloonTitle, rem.BalloonBody, raw)
}

func (s *Server) arbWatchInterval() time.Duration {
	d := config.LoadConfig().ArbWatchDuration()
	if d < config.MinArbWatchMinutes*time.Minute {
		d = time.Duration(config.MinArbWatchMinutes) * time.Minute
	}
	return d
}

func (s *Server) kickArbitrageWatchInterval() {
	st := s.arbWatchState()
	select {
	case st.kick <- struct{}{}:
	default:
	}
}

func (s *Server) decorateSnapshot(snap *arbitrage.SnapshotResponse, notify bool) {
	if snap == nil {
		return
	}
	applyArbCapital(snap)
	snap.WatchIntervalMinutes = config.ClampArbWatchMinutes(config.LoadConfig().ArbWatchMinutes)
	store := s.arbitrageRuns()
	league := snap.League
	if league == "" {
		league = arbitrage.DefaultLeague
	}
	open := store.OpenRuns(league)
	reminders := make([]arbitrage.RunReminder, 0, len(open))
	for _, run := range open {
		rem := arbitrage.WatchRecordedRun(run, snap)
		if rem.Action == "" {
			continue
		}
		fire := notify && arbitrage.ReminderShouldNotify(run, rem)
		if fire || run.LastWatchKey != rem.Key || run.LastReminder == nil {
			if _, err := store.MarkWatch(run.ID, rem); err == nil {
				run.LastWatchAction = rem.Action
				run.LastWatchKey = rem.Key
				cp := rem
				run.LastReminder = &cp
			}
		}
		silentFirstContinue := rem.Action == arbitrage.WatchContinue &&
			rem.Key == arbitrage.ReminderKey(arbitrage.WatchContinue, run.BuyRatio, run.SellRatio, run.SuggestedQty) &&
			!fire
		if !silentFirstContinue {
			reminders = append(reminders, rem)
		}
		if fire {
			s.emitArbitrageNotify(rem)
		}
	}
	snap.Runs = store.List(league).Runs
	snap.RunReminders = reminders
}

func (s *Server) refreshArbitrageWatch() {
	st := s.arbWatchState()
	store := s.arbitrageRuns()
	st.mu.Lock()
	if st.inFlight {
		st.mu.Unlock()
		return
	}
	leagues := store.LeaguesWithOpen()
	live := st.live
	liveLeague := st.league
	if !live && len(leagues) == 0 {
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

	seen := map[string]struct{}{}
	for _, lg := range leagues {
		seen[lg] = struct{}{}
	}
	if live {
		if liveLeague == "" {
			liveLeague = arbitrage.DefaultLeague
		}
		if _, ok := seen[liveLeague]; !ok {
			leagues = append(leagues, liveLeague)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 28*time.Second)
	defer cancel()
	for _, lg := range leagues {
		snap, err := s.arbitrageSvc().Snapshot(ctx, lg, true)
		if err != nil {
			if s.Logf != nil {
				s.Logf("arbitrage auto-refresh failed league=%s err=%v", lg, err)
			}
			continue
		}
		s.decorateSnapshot(snap, true)
	}
}

func (s *Server) startArbitrageAutoWatch() {
	st := s.arbWatchState()
	st.once.Do(func() {
		if s.arbitrageRuns().HasOpen() {
			st.mu.Lock()
			st.live = true
			st.mu.Unlock()
			go s.refreshArbitrageWatch()
		}
		go func() {
			timer := time.NewTimer(s.arbWatchInterval())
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
					timer.Reset(s.arbWatchInterval())
				case <-timer.C:
					s.refreshArbitrageWatch()
					timer.Reset(s.arbWatchInterval())
				}
			}
		}()
	})
}

func (s *Server) stopArbitrageAutoWatch() {
	s.mu.Lock()
	st := s.arbWatch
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
