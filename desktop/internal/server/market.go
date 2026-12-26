package server

import (
	"context"
	"fmt"
)

// TradeDo lets the pricing agent query Trade2 through the same client used by the overlay.
func (s *Server) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	if s.Client == nil {
		return 0, nil, fmt.Errorf("trade client unavailable")
	}
	resp, err := s.Client.Do(ctx, method, path, body)
	if err != nil {
		return 0, nil, err
	}
	if resp == nil {
		return 0, nil, fmt.Errorf("empty trade response")
	}
	if resp.Status >= 200 && resp.Status < 300 {
		go s.noteTradeReachable(leagueFromTradePath(path))
	}
	return resp.Status, resp.Body, nil
}
