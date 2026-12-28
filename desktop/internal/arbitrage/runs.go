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

const runsFileName = "arbitrage_runs.json"
const maxStoredRuns = 200

type runsDisk struct {
	Version int            `json:"version"`
	Runs    []ExecutionRun `json:"runs"`
}

// RunStore persists confirmed execution records under the app config directory.
type RunStore struct {
	dir string
	mu  sync.Mutex
	now func() time.Time
}

// NewRunStore creates a RunStore rooted at dir.
func NewRunStore(dir string) *RunStore {
	return &RunStore{dir: dir, now: time.Now}
}

func (s *RunStore) filePath() string {
	return filepath.Join(s.dir, runsFileName)
}

func (s *RunStore) loadLocked() runsDisk {
	raw, err := os.ReadFile(s.filePath())
	if err != nil {
		return runsDisk{Version: 1, Runs: []ExecutionRun{}}
	}
	var d runsDisk
	if err := json.Unmarshal(raw, &d); err != nil {
		p := s.filePath()
		backup := strings.TrimSuffix(p, ".json") + fmt.Sprintf(".corrupt-%d.json", s.now().Unix())
		_ = os.Rename(p, backup)
		return runsDisk{Version: 1, Runs: []ExecutionRun{}}
	}
	if d.Runs == nil {
		d.Runs = []ExecutionRun{}
	}
	return d
}

func (s *RunStore) saveLocked(d runsDisk) error {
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

func matchLeague(runLeague, want string) bool {
	if strings.TrimSpace(want) == "" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(runLeague), strings.TrimSpace(want))
}

func filterRuns(all []ExecutionRun, league string) []ExecutionRun {
	out := make([]ExecutionRun, 0, len(all))
	for _, r := range all {
		if matchLeague(r.League, league) {
			out = append(out, r)
		}
	}
	return out
}

func (s *RunStore) listResponseLocked(d runsDisk, league string) RunListResponse {
	return RunListResponse{
		OK:     true,
		League: league,
		Runs:   filterRuns(d.Runs, league),
	}
}

// List returns saved runs for a league, newest first.
func (s *RunStore) List(league string) RunListResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listResponseLocked(s.loadLocked(), league)
}

// OpenRuns returns confirmed runs that are still being watched.
func (s *RunStore) OpenRuns(league string) []ExecutionRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadLocked()
	out := make([]ExecutionRun, 0)
	for _, r := range d.Runs {
		if r.Status == RunStatusOpen && matchLeague(r.League, league) {
			out = append(out, r)
		}
	}
	return out
}

// HasOpen reports whether any league still has an open execution record.
func (s *RunStore) HasOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadLocked()
	for _, r := range d.Runs {
		if r.Status == RunStatusOpen {
			return true
		}
	}
	return false
}

func sameOpenDecision(a ExecutionRun, rec Recommendation) bool {
	if a.Status != RunStatusOpen {
		return false
	}
	if rec.RouteID != "" && a.RouteID == rec.RouteID {
		return true
	}
	if officialNameTW(rec.ItemNameTW) && a.ItemNameTW == rec.ItemNameTW && a.BuyCurrency == rec.BuyCurrency && a.SellCurrency == rec.SellCurrency {
		return true
	}
	return false
}

// Confirm writes a durable record of the decision the user will execute.
// Confirming the same open route again returns the existing record.
func (s *RunStore) Confirm(run ExecutionRun) (ExecutionRun, RunListResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.TrimSpace(run.ItemNameTW) == "" && strings.TrimSpace(run.TitleTW) == "" {
		return ExecutionRun{}, RunListResponse{}, fmt.Errorf("缺少可記錄的執行內容")
	}
	if run.Action != ActionExecute && run.Action != ActionProbe {
		return ExecutionRun{}, RunListResponse{}, fmt.Errorf("只有可執行的建議才能記錄")
	}
	if strings.TrimSpace(run.League) == "" {
		run.League = DefaultLeague
	}
	now := s.now().Format(time.RFC3339)
	d := s.loadLocked()
	for _, existing := range d.Runs {
		rec := Recommendation{
			RouteID:      run.RouteID,
			ItemNameTW:   run.ItemNameTW,
			BuyCurrency:  run.BuyCurrency,
			SellCurrency: run.SellCurrency,
		}
		if sameOpenDecision(existing, rec) {
			return existing, s.listResponseLocked(d, run.League), nil
		}
	}
	if strings.TrimSpace(run.ID) == "" {
		run.ID = newRunID()
	}
	run.Status = RunStatusOpen
	run.CreatedAt = now
	run.UpdatedAt = now
	d.Runs = append([]ExecutionRun{run}, d.Runs...)
	if len(d.Runs) > maxStoredRuns {
		d.Runs = d.Runs[:maxStoredRuns]
	}
	if err := s.saveLocked(d); err != nil {
		return ExecutionRun{}, RunListResponse{}, err
	}
	return run, s.listResponseLocked(d, run.League), nil
}

// SetStatus marks a run done or abandoned.
func (s *RunStore) SetStatus(id, status, league string) (ExecutionRun, RunListResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = strings.TrimSpace(id)
	switch status {
	case RunStatusDone, RunStatusAbandoned, RunStatusOpen:
	default:
		return ExecutionRun{}, RunListResponse{}, fmt.Errorf("無效的紀錄狀態")
	}
	d := s.loadLocked()
	now := s.now().Format(time.RFC3339)
	var found ExecutionRun
	ok := false
	for i := range d.Runs {
		if d.Runs[i].ID != id {
			continue
		}
		d.Runs[i].Status = status
		d.Runs[i].UpdatedAt = now
		found = d.Runs[i]
		ok = true
		break
	}
	if !ok {
		return ExecutionRun{}, RunListResponse{}, fmt.Errorf("找不到這筆執行紀錄")
	}
	if err := s.saveLocked(d); err != nil {
		return ExecutionRun{}, RunListResponse{}, err
	}
	return found, s.listResponseLocked(d, league), nil
}

// MarkWatch stores the latest watch result on an open run.
func (s *RunStore) MarkWatch(id string, rem RunReminder) (ExecutionRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadLocked()
	now := s.now().Format(time.RFC3339)
	var found ExecutionRun
	ok := false
	cp := rem
	for i := range d.Runs {
		if d.Runs[i].ID != id {
			continue
		}
		d.Runs[i].LastWatchAction = rem.Action
		d.Runs[i].LastWatchKey = rem.Key
		d.Runs[i].LastReminder = &cp
		d.Runs[i].UpdatedAt = now
		found = d.Runs[i]
		ok = true
		break
	}
	if !ok {
		return ExecutionRun{}, fmt.Errorf("找不到這筆執行紀錄")
	}
	if err := s.saveLocked(d); err != nil {
		return ExecutionRun{}, err
	}
	return found, nil
}

// LeaguesWithOpen returns distinct leagues that still have open runs.
func (s *RunStore) LeaguesWithOpen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadLocked()
	seen := map[string]struct{}{}
	var out []string
	for _, r := range d.Runs {
		if r.Status != RunStatusOpen {
			continue
		}
		lg := strings.TrimSpace(r.League)
		if lg == "" {
			lg = DefaultLeague
		}
		if _, ok := seen[lg]; ok {
			continue
		}
		seen[lg] = struct{}{}
		out = append(out, lg)
	}
	return out
}

func newRunID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("run_%d_%s", time.Now().Unix(), hex.EncodeToString(b[:]))
}
