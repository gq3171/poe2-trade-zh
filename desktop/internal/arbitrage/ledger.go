package arbitrage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const ledgerFileName = "arbitrage_ledger.json"

type ledgerDisk struct {
	Version int           `json:"version"`
	Entries []LedgerEntry `json:"entries"`
}

// LedgerStore persists local flip records atomically under the app's config directory.
type LedgerStore struct {
	dir string
	mu  sync.Mutex
	now func() time.Time
}

// NewLedgerStore creates a LedgerStore rooted at dir.
func NewLedgerStore(dir string) *LedgerStore {
	return &LedgerStore{
		dir: dir,
		now: time.Now,
	}
}

func (s *LedgerStore) filePath() string {
	return filepath.Join(s.dir, ledgerFileName)
}

func (s *LedgerStore) loadLocked() ledgerDisk {
	raw, err := os.ReadFile(s.filePath())
	if err != nil {
		return ledgerDisk{Version: 1, Entries: []LedgerEntry{}}
	}
	var d ledgerDisk
	if err := json.Unmarshal(raw, &d); err != nil {
		p := s.filePath()
		backup := strings.TrimSuffix(p, ".json") + fmt.Sprintf(".corrupt-%d.json", s.now().Unix())
		_ = os.Rename(p, backup)
		return ledgerDisk{Version: 1, Entries: []LedgerEntry{}}
	}
	if d.Entries == nil {
		d.Entries = []LedgerEntry{}
	}
	return d
}

func (s *LedgerStore) saveLocked(d ledgerDisk) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	d.Version = 1
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := s.filePath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.filePath())
}

// List returns ledger entries (newest first) and summary KPIs for the requested league.
func (s *LedgerStore) List(league string) LedgerResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadLocked()
	return s.buildResponseLocked(d.Entries, league)
}

// Add appends a new flip record and persists it atomically.
func (s *LedgerStore) Add(entry LedgerEntry) (LedgerResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.TrimSpace(entry.ItemNameTW) == "" {
		return LedgerResponse{}, fmt.Errorf("請填寫物品名稱")
	}
	if strings.TrimSpace(entry.League) == "" {
		entry.League = DefaultLeague
	}
	if strings.TrimSpace(entry.ID) == "" {
		entry.ID = newLedgerID()
	}
	if strings.TrimSpace(entry.Timestamp) == "" {
		entry.Timestamp = s.now().Format(time.RFC3339)
	}
	entry.BuyCurrency = normalizeRefCurrency(entry.BuyCurrency, "exalted")
	entry.SellCurrency = normalizeRefCurrency(entry.SellCurrency, "chaos")
	if entry.Quantity < 1 {
		entry.Quantity = 1
	}
	if entry.GoldSpent < 0 {
		entry.GoldSpent = 0
	}

	d := s.loadLocked()
	// Prepend newest first; cap at 500 entries to keep file compact.
	d.Entries = append([]LedgerEntry{entry}, d.Entries...)
	if len(d.Entries) > 500 {
		d.Entries = d.Entries[:500]
	}
	if err := s.saveLocked(d); err != nil {
		return LedgerResponse{}, err
	}
	return s.buildResponseLocked(d.Entries, entry.League), nil
}

// Delete removes one entry by ID.
func (s *LedgerStore) Delete(id, league string) (LedgerResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id = strings.TrimSpace(id)
	d := s.loadLocked()
	kept := make([]LedgerEntry, 0, len(d.Entries))
	for _, e := range d.Entries {
		if e.ID == id {
			continue
		}
		kept = append(kept, e)
	}
	d.Entries = kept
	if err := s.saveLocked(d); err != nil {
		return LedgerResponse{}, err
	}
	return s.buildResponseLocked(d.Entries, league), nil
}

// Clear removes all entries for the given league (or all leagues if league is empty).
func (s *LedgerStore) Clear(league string) (LedgerResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	league = strings.TrimSpace(league)
	d := s.loadLocked()
	if league == "" {
		d.Entries = []LedgerEntry{}
	} else {
		kept := make([]LedgerEntry, 0, len(d.Entries))
		for _, e := range d.Entries {
			if !strings.EqualFold(strings.TrimSpace(e.League), league) {
				kept = append(kept, e)
			}
		}
		d.Entries = kept
	}
	if err := s.saveLocked(d); err != nil {
		return LedgerResponse{}, err
	}
	return s.buildResponseLocked(d.Entries, league), nil
}

func (s *LedgerStore) buildResponseLocked(all []LedgerEntry, league string) LedgerResponse {
	league = strings.TrimSpace(league)
	filtered := make([]LedgerEntry, 0, len(all))
	for _, e := range all {
		if league == "" || strings.EqualFold(strings.TrimSpace(e.League), league) {
			filtered = append(filtered, e)
		}
	}

	nowTime := s.now()
	todayStr := nowTime.Format("2006-01-02")

	var sum LedgerSummary
	sum.TotalTrades = len(filtered)
	for _, e := range filtered {
		sum.TotalProfitExalted += e.ProfitExalted
		sum.TotalProfitDivine += e.ProfitDivine
		sum.TotalGoldSpent += e.GoldSpent
		if ts, err := time.Parse(time.RFC3339, e.Timestamp); err == nil {
			if ts.In(nowTime.Location()).Format("2006-01-02") == todayStr {
				sum.TodayTrades++
				sum.TodayProfitExalted += e.ProfitExalted
				sum.TodayProfitDivine += e.ProfitDivine
			}
		}
	}
	sum.TodayProfitExalted = round2(sum.TodayProfitExalted)
	sum.TodayProfitDivine = round3(sum.TodayProfitDivine)
	sum.TotalProfitExalted = round2(sum.TotalProfitExalted)
	sum.TotalProfitDivine = round3(sum.TotalProfitDivine)
	if sum.TotalGoldSpent > 0 {
		sum.AvgProfitPer1kGold = round2(sum.TotalProfitExalted / float64(sum.TotalGoldSpent) * 1000.0)
	}

	return LedgerResponse{
		OK:      true,
		League:  league,
		Summary: sum,
		Entries: filtered,
	}
}

func newLedgerID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("flip_%d_%s", time.Now().Unix(), hex.EncodeToString(b[:]))
}
