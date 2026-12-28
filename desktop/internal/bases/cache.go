package bases

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const quotesFileName = "base_quotes.json"

type quoteDisk struct {
	Version int     `json:"version"`
	Quotes  []Quote `json:"quotes"`
}

// QuoteCache stores Trade2 base quotes in memory and optionally on disk.
type QuoteCache struct {
	dir string
	mu  sync.Mutex
	mem map[string]Quote
	now func() time.Time
}

func newQuoteCache(dir string) *QuoteCache {
	c := &QuoteCache{
		dir: dir,
		mem: map[string]Quote{},
		now: time.Now,
	}
	c.load()
	return c
}

func (c *QuoteCache) filePath() string {
	if c == nil || c.dir == "" {
		return ""
	}
	return filepath.Join(c.dir, quotesFileName)
}

func (c *QuoteCache) load() {
	p := c.filePath()
	if p == "" {
		return
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var d quoteDisk
	if json.Unmarshal(raw, &d) != nil {
		return
	}
	if d.Version < 4 {
		return
	}
	now := c.now()
	for _, q := range d.Quotes {
		if !quoteIsExact(q) {
			continue
		}
		if !q.FetchedAt.IsZero() && now.Sub(q.FetchedAt) > CacheTTL*6 {
			continue
		}
		c.mem[q.Key] = q
	}
}

func (c *QuoteCache) persistLocked() {
	p := c.filePath()
	if p == "" {
		return
	}
	_ = os.MkdirAll(c.dir, 0o755)
	d := quoteDisk{Version: 4}
	now := c.now()
	for _, q := range c.mem {
		if !quoteIsExact(q) {
			continue
		}
		if !q.FetchedAt.IsZero() && now.Sub(q.FetchedAt) > CacheTTL*6 {
			continue
		}
		d.Quotes = append(d.Quotes, q)
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, p)
}

func (c *QuoteCache) Get(league, baseEN string, ilvl, sockets int, rarity string) (Quote, bool) {
	return c.get(league, baseEN, ilvl, sockets, rarity, CacheTTL)
}

// GetAny returns a quote even if it is older than CacheTTL, for HTTP 429 fallback.
func (c *QuoteCache) GetAny(league, baseEN string, ilvl, sockets int, rarity string) (Quote, bool) {
	return c.get(league, baseEN, ilvl, sockets, rarity, CacheTTL*6)
}

func (c *QuoteCache) get(league, baseEN string, ilvl, sockets int, rarity string, ttl time.Duration) (Quote, bool) {
	if c == nil {
		return Quote{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	q, ok := c.mem[quoteKey(league, baseEN, ilvl, sockets, rarity)]
	if !ok || !quoteIsExact(q) {
		return Quote{}, false
	}
	if ttl > 0 && !q.FetchedAt.IsZero() && c.now().Sub(q.FetchedAt) > ttl {
		return Quote{}, false
	}
	return q, true
}

func (c *QuoteCache) Put(q Quote) {
	if c == nil || q.SampleCount <= 0 || strings.TrimSpace(q.BaseEN) == "" {
		return
	}
	if strings.TrimSpace(q.Rarity) == "" {
		q.Rarity = "Normal"
	}
	if q.Key == "" {
		q.Key = quoteKey(q.League, q.BaseEN, q.Ilvl, q.Sockets, q.Rarity)
	}
	if !quoteIsExact(q) {
		return
	}
	if q.FetchedAt.IsZero() {
		q.FetchedAt = c.now()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mem[q.Key] = q
	c.persistLocked()
}

func (c *QuoteCache) FreshForLeague(league string) []Quote {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	league = strings.ToLower(strings.TrimSpace(league))
	var out []Quote
	for _, q := range c.mem {
		if !quoteIsExact(q) || q.Median <= 0 {
			continue
		}
		if league != "" && strings.ToLower(q.League) != league {
			continue
		}
		if now.Sub(q.FetchedAt) > CacheTTL {
			continue
		}
		out = append(out, q)
	}
	return out
}

func (c *QuoteCache) Count(league string) int {
	return len(c.FreshForLeague(league))
}

// quoteIsExact reports a quote keyed to one base, one item level, one socket count, and one rarity.
// Old unreleased band keys and keys without rarity must not be shown as exact prices.
func quoteIsExact(q Quote) bool {
	if q.SampleCount <= 0 || strings.TrimSpace(q.BaseEN) == "" {
		return false
	}
	if q.Ilvl <= 0 {
		return false
	}
	if q.IlvlMin != 0 && q.IlvlMin != q.Ilvl {
		return false
	}
	k := q.Key
	if k == "" {
		k = quoteKey(q.League, q.BaseEN, q.Ilvl, q.Sockets, q.Rarity)
	}
	return strings.Contains(k, "|ilvl=") && strings.Contains(k, "|sock=") && strings.Contains(k, "|rarity=")
}
