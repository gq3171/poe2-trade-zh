package server

import (
	"context"
	"fmt"

	"poe2-price-checker/internal/meta"
	"poe2-price-checker/internal/trade"
)

// TradeDo lets the pricing agent query Trade2 through the same client used by the overlay.
func (s *Server) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	if s.Client == nil {
		return 0, nil, fmt.Errorf("trade client unavailable")
	}
	s.syncTradeLogger()
	ctx = trade.WithRouteSrc(ctx, "agent")
	resp, err := s.Client.Do(ctx, method, path, body)
	if err != nil {
		return 0, nil, err
	}
	if resp == nil {
		return 0, nil, fmt.Errorf("empty trade response")
	}
	if resp.Status >= 200 && resp.Status < 300 && !trade.IsBackground(ctx) {
		go s.noteTradeReachable(leagueFromTradePath(path))
	}
	return resp.Status, resp.Body, nil
}

// ResearchMetaSpike implements ai.MetaResearcher for the autonomous pricing agent.
func (s *Server) ResearchMetaSpike(ctx context.Context, req meta.Request) (*meta.Result, error) {
	s.mu.Lock()
	mr := s.MetaResearcher
	if mr == nil {
		mr = meta.NewResearcher()
		s.MetaResearcher = mr
	}
	s.mu.Unlock()
	return mr.ResearchMetaSpike(ctx, req)
}
