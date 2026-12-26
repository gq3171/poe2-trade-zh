package experience

import (
	"context"
	"encoding/json"

	"os"
	"poe2-price-checker/internal/ai"
	"errors"
	"poe2-price-checker/internal/meta"
	"strings"
	"testing"
	"time"
)

type emptyMarket struct{}

func (m *emptyMarket) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	return 200, []byte(`{"id":"q","total":0,"result":[]}`), nil
}

func TestPruneStubLessonOnLoad(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)
	league := "Conquerors of Wraeclast"
	legacy := LeagueExperience{
		League:            league,
		LastMarketRefresh: time.Now(),
		MarketLessons: []Lesson{
			{ID: "a", Text: "市場[12/27] 尚未取得足夠高價樣本，估價時請以即時 Trade2 市集掛單與 P10-P25 區間為準.", Source: SourceMarketSnapshot},
			{ID: "b", Text: "手動規則", Source: SourceManual},
		},
	}
	raw, _ := json.Marshal(legacy)
	if err := os.WriteFile(st.PathFor(league), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	exp, err := st.Load(league)
	if err != nil {
		t.Fatal(err)
	}
	if len(exp.MarketLessons) != 1 || exp.MarketLessons[0].ID != "b" {
		t.Fatalf("stub lesson not pruned: %+v", exp.MarketLessons)
	}
	again, _ := os.ReadFile(st.PathFor(league))
	if strings.Contains(string(again), "尚未取得足夠高價樣本") {
		t.Fatal("stub lesson still persisted on disk")
	}
}

func TestRefreshMarketZeroSamplesSavesNoStub(t *testing.T) {
	SetMarketIntelSource(stubIntel{err: errOffline})
	ai.SetEconomySource(stubEconomy{empty: true})
	defer func() {
		ai.SetEconomySource(stubEconomy{})
		SetMarketIntelSource(stubIntel{items: []meta.UniqueQuote{{Category: "武器", Name: "X", DivineValue: 3}}})
	}()
	st := NewStore(t.TempDir())
	league := "Conquerors of Wraeclast"
	exp, err := RefreshMarket(context.Background(), st, nil, ai.Settings{}, false, &emptyMarket{}, league)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range exp.MarketLessons {
		if strings.Contains(l.Text, "尚未取得足夠高價樣本") {
			t.Fatalf("placeholder lesson saved: %+v", l)
		}
	}
	if !exp.LastMarketRefresh.IsZero() {
		t.Fatal("empty scan must not be marked as a successful market refresh")
	}
}

var errOffline = errors.New("offline")
