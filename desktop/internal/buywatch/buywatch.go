package buywatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"poe2-price-checker/internal/buypick"
	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/trade"
	"poe2-price-checker/internal/tradeq"
)

const (
	ActionBuy  = "buy"
	ActionWait = "wait"
	ActionStop = "stop"
	MaxWatches = 8
)

type Searcher = tradeq.Searcher

type Watch struct {
	ID           string    `json:"id"`
	League       string    `json:"league"`
	Text         string    `json:"text"`
	MaxAmount    float64   `json:"maxAmount,omitempty"`
	MaxCurrency  string    `json:"maxCurrency,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	LastCheck    time.Time `json:"lastCheck,omitempty"`
	LastLowest   float64   `json:"lastLowest,omitempty"`
	LastCurrency string    `json:"lastCurrency,omitempty"`
	LastPriceTW  string    `json:"lastPriceTw,omitempty"`
	LastAction   string    `json:"lastAction,omitempty"`
	LastActionTW string    `json:"lastActionTw,omitempty"`
	LastTitleTW  string    `json:"lastTitleTw,omitempty"`
	LastDecision *Decision `json:"lastDecision,omitempty"`
	Active       bool      `json:"active"`
}

type Decision struct {
	OK          bool     `json:"ok"`
	WatchID     string   `json:"watchId,omitempty"`
	Action      string   `json:"action"`
	ActionTW    string   `json:"actionTw"`
	Confidence  string   `json:"confidence"`
	TitleTW     string   `json:"titleTw"`
	SummaryTW   string   `json:"summaryTw"`
	Reasons     []string `json:"reasons"`
	Steps       []string `json:"steps"`
	PriceTW     string   `json:"priceTw,omitempty"`
	Account     string   `json:"account,omitempty"`
	ItemNameTW  string   `json:"itemNameTw,omitempty"`
	Whisper     string   `json:"whisper,omitempty"`
	SampleCount int      `json:"sampleCount,omitempty"`
	SourceTW    string   `json:"sourceTw"`
	Yielded     bool     `json:"yielded,omitempty"`
	RateLimited bool     `json:"rateLimited,omitempty"`
}

type TickResult struct {
	OK         bool     `json:"ok"`
	Watch      Watch    `json:"watch"`
	Decision   Decision `json:"decision"`
	QueryCount int      `json:"queryCount"`
}

type ListResponse struct {
	OK         bool    `json:"ok"`
	Watches    []Watch `json:"watches"`
	IntervalM  int     `json:"intervalMinutes"`
	Disclaimer string  `json:"disclaimer"`
}

type Service struct {
	mu      sync.Mutex
	dir     string
	watches []Watch
}

func NewService(dir string) *Service {
	s := &Service{dir: dir}
	s.load()
	return s
}

func Interval() time.Duration {
	d := config.LoadConfig().ArbWatchDuration()
	if d < time.Duration(config.MinArbWatchMinutes)*time.Minute {
		d = time.Duration(config.MinArbWatchMinutes) * time.Minute
	}
	return d
}

func (s *Service) path() string {
	return filepath.Join(s.dir, "buy_watches.json")
}

func (s *Service) load() {
	if s.dir == "" {
		return
	}
	b, err := os.ReadFile(s.path())
	if err != nil {
		return
	}
	var w []Watch
	if json.Unmarshal(b, &w) == nil {
		s.watches = w
	}
}

func (s *Service) saveLocked() {
	if s.dir == "" {
		return
	}
	_ = os.MkdirAll(s.dir, 0o755)
	b, err := json.MarshalIndent(s.watches, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(s.path(), append(b, '\n'), 0o600)
}

func (s *Service) List() ListResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Watch{}, s.watches...)
	return ListResponse{
		OK: true, Watches: out,
		IntervalM:  config.ClampArbWatchMinutes(config.LoadConfig().ArbWatchMinutes),
		Disclaimer: "背景盯價會讓路給前景查價，並遵守 Trade2 限流。預設每 10 分鐘查一次，最短 5 分鐘。不會代你購買。",
	}
}

func (s *Service) Add(league, text string) Watch {
	p := buypick.ParseNeed(text)
	w := Watch{
		ID:          fmt.Sprintf("%d", time.Now().UnixNano()),
		League:      strings.TrimSpace(league),
		Text:        strings.TrimSpace(text),
		MaxAmount:   p.MaxAmount,
		MaxCurrency: p.MaxCurrency,
		CreatedAt:   time.Now(),
		Active:      true,
	}
	if w.League == "" {
		w.League = buypick.DefaultLeague
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watches = append([]Watch{w}, s.watches...)
	if len(s.watches) > MaxWatches {
		s.watches = s.watches[:MaxWatches]
	}
	s.saveLocked()
	return w
}

func (s *Service) Remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.watches[:0]
	for _, w := range s.watches {
		if w.ID != id {
			out = append(out, w)
		}
	}
	s.watches = out
	s.saveLocked()
}

func (s *Service) Active() []Watch {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Watch
	for _, w := range s.watches {
		if w.Active {
			out = append(out, w)
		}
	}
	return out
}

func (s *Service) HasActive() bool {
	return len(s.Active()) > 0
}

func DecideFromPick(w Watch, pick buypick.Pick, yielded bool) Decision {
	d := Decision{
		OK: true, WatchID: w.ID, SourceTW: "求購盯價決策",
		Confidence: pick.Confidence, SampleCount: pick.SampleCount,
		Yielded: yielded, RateLimited: pick.RateLimited,
	}
	if yielded {
		d.Action = ActionWait
		d.TitleTW = "前景正在查價，這輪盯價讓路"
		d.SummaryTW = "背景盯價讓路給你正在做的查價。不會插隊打 Trade2。"
		d.Reasons = []string{"前景查價進行中。"}
		d.Steps = []string{"等前景查價結束。下一輪間隔到了會再盯。"}
		return finish(d)
	}
	if pick.RateLimited {
		d.Action = ActionWait
		d.TitleTW = "市集限流，這一輪跳過"
		d.SummaryTW = "Trade2 限流。盯價會等到下一個間隔再查。"
		d.Steps = []string{"不要連查。等下一輪。"}
		return finish(d)
	}
	if pick.Action == buypick.ActionBuy && pick.Amount > 0 {
		if w.MaxAmount > 0 && tradeq.CurrencyTW(pick.Currency) == w.MaxCurrency && pick.Amount <= w.MaxAmount {
			return buyNow(d, pick, fmt.Sprintf("這一單 %s，沒超過你設的上限 %s。", pick.PriceTW, tradeq.FormatPrice(w.MaxAmount, w.MaxCurrency)))
		}
		if w.LastLowest > 0 && tradeq.CurrencyTW(pick.Currency) == w.LastCurrency && pick.Amount <= w.LastLowest*0.85 {
			return buyNow(d, pick, fmt.Sprintf("這一單 %s，比上一輪最低價低了至少 15%%。", pick.PriceTW))
		}
		if w.MaxAmount > 0 && pick.Amount > w.MaxAmount {
			d.Action = ActionWait
			d.TitleTW = "繼續等，還沒到你的上限"
			d.SummaryTW = fmt.Sprintf("目前最低 %s，高於上限 %s。繼續盯，不要買。", pick.PriceTW, tradeq.FormatPrice(w.MaxAmount, w.MaxCurrency))
			d.PriceTW = pick.PriceTW
			d.Reasons = []string{"還沒有符合上限的掛單。"}
			d.Steps = []string{"不要密賣家。等下一輪。"}
			return finish(d)
		}
		if w.LastLowest == 0 {
			d.Action = ActionWait
			d.TitleTW = "先記下目前最低價，繼續等"
			d.SummaryTW = fmt.Sprintf("第一輪看到最低 %s。還沒有你的上限可對，先記下這個底，下一輪更低再買。", pick.PriceTW)
			d.PriceTW = pick.PriceTW
			d.Reasons = []string{"第一輪只記底價，避免一看到就追。"}
			d.Steps = []string{"現在不要買。等下一輪。"}
			return finish(d)
		}
		d.Action = ActionWait
		d.TitleTW = "繼續等"
		d.SummaryTW = fmt.Sprintf("目前最低 %s，沒有低到值得現在下手。繼續盯。", pick.PriceTW)
		d.PriceTW = pick.PriceTW
		d.Reasons = []string{fmt.Sprintf("上一輪最低 %s。", tradeq.FormatPrice(w.LastLowest, w.LastCurrency))}
		d.Steps = []string{"不要買。等下一輪。"}
		return finish(d)
	}
	d.Action = ActionWait
	d.TitleTW = pick.TitleTW
	if d.TitleTW == "" {
		d.TitleTW = "繼續等"
	}
	d.SummaryTW = pick.SummaryTW
	d.Reasons = pick.Reasons
	d.Steps = pick.Steps
	return finish(d)
}

func buyNow(d Decision, pick buypick.Pick, why string) Decision {
	d.Action = ActionBuy
	d.TitleTW = "現在買這一單：" + pick.PriceTW
	d.SummaryTW = fmt.Sprintf("買「%s」，%s。%s", pick.ItemNameTW, pick.PriceTW, why)
	d.PriceTW = pick.PriceTW
	d.Account = pick.Account
	d.ItemNameTW = pick.ItemNameTW
	d.Whisper = pick.Whisper
	d.Reasons = append([]string{why}, pick.Reasons...)
	d.Steps = []string{
		"到遊戲密語賣家「" + pick.Account + "」，買 " + pick.PriceTW + " 這一單。",
		"本程式不會代你購買。",
	}
	return finish(d)
}

func finish(d Decision) Decision {
	if d.Action == ActionBuy {
		d.ActionTW = "現在買"
	} else if d.Action == ActionStop {
		d.ActionTW = "停止盯價"
	} else {
		d.ActionTW = "繼續等"
	}
	d.Reasons = tradeq.SanitizeLines(d.Reasons, 6)
	d.Steps = tradeq.SanitizeLines(d.Steps, 6)
	if d.Confidence == "" {
		d.Confidence = "中"
	}
	return d
}

func (s *Service) TickOne(ctx context.Context, searcher Searcher, w Watch) TickResult {
	yielded := false
	pick := buypick.Run(ctx, searcher, buypick.Request{League: w.League, Text: w.Text})
	yielded = pick.Yielded || errors.Is(ctx.Err(), trade.ErrBackgroundYielded)
	d := DecideFromPick(w, pick, yielded)
	w.LastCheck = time.Now()
	w.LastAction = d.Action
	w.LastActionTW = d.ActionTW
	w.LastTitleTW = d.TitleTW
	cp := d
	w.LastDecision = &cp
	if pick.Amount > 0 {
		w.LastLowest = pick.Amount
		w.LastCurrency = pick.Currency
		w.LastPriceTW = tradeq.FormatPrice(pick.Amount, pick.Currency)
	} else if d.PriceTW != "" {
		w.LastPriceTW = d.PriceTW
	}
	s.mu.Lock()
	for i := range s.watches {
		if s.watches[i].ID == w.ID {
			s.watches[i] = w
			break
		}
	}
	s.saveLocked()
	s.mu.Unlock()
	return TickResult{OK: true, Watch: w, Decision: d, QueryCount: pick.QueryCount}
}
