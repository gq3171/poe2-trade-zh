package webpob

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	outcomeBlockUncond  = "block_unconditional_bonus"
	outcomeTypeConflict = "type_conflict"
	outcomeChainOK      = "chain_confirmed"
	outcomeCalcRefute   = "calc_refute"
	angleWording        = "wording"
	angleLink           = "link"
	angleDamage         = "damage"
	angleTypes          = "types"
	angleResource       = "resource"
	angleCalc           = "calc"
)

// Lesson is a checked description pattern, not a named combo.
type Lesson struct {
	Key         string `json:"key"`
	Angle       string `json:"angle"`
	Outcome     string `json:"outcome"`
	ConditionTW string `json:"conditionTw,omitempty"`
	QuoteTW     string `json:"quoteTw,omitempty"`
	QuoteEN     string `json:"quoteEn,omitempty"`
	Checked     bool   `json:"checked"`
	ReuseCount  int    `json:"reuseCount"`
}

type LessonStore struct {
	mu    sync.Mutex
	path  string
	items map[string]Lesson
}

var (
	storeMu     sync.Mutex
	activeStore *LessonStore
	lessonOnce  sync.Once
)

func defaultLessonPath() string {
	if v := strings.TrimSpace(os.Getenv("POE2_WEBPOB_LESSONS")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("POE2_CONFIG_DIR")); v != "" {
		return filepath.Join(v, "webpob-agent-lessons.json")
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "PoE2PriceChecker", "webpob-agent-lessons.json")
}

func OpenLessonStore(path string) *LessonStore {
	s := &LessonStore{path: path, items: map[string]Lesson{}}
	s.load()
	return s
}

func (s *LessonStore) load() {
	if s == nil || strings.TrimSpace(s.path) == "" {
		return
	}
	b, err := os.ReadFile(s.path)
	if err != nil || len(b) == 0 {
		return
	}
	var list []Lesson
	if json.Unmarshal(b, &list) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range list {
		if strings.TrimSpace(l.Key) == "" {
			continue
		}
		s.items[l.Key] = l
	}
}

func (s *LessonStore) persist() {
	if s == nil || strings.TrimSpace(s.path) == "" {
		return
	}
	s.mu.Lock()
	list := make([]Lesson, 0, len(s.items))
	for _, l := range s.items {
		list = append(list, l)
	}
	path := s.path
	s.mu.Unlock()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "webpob-agent-lessons-*.tmp")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmpName)
		return
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(path)
		if err := os.Rename(tmpName, path); err != nil {
			_ = os.Remove(tmpName)
		}
	}
}

func (s *LessonStore) lookup(key string) (Lesson, bool) {
	if s == nil || key == "" {
		return Lesson{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.items[key]
	return l, ok && l.Checked
}

func (s *LessonStore) remember(l Lesson) {
	if s == nil || strings.TrimSpace(l.Key) == "" {
		return
	}
	l.Checked = true
	s.mu.Lock()
	if prev, ok := s.items[l.Key]; ok {
		l.ReuseCount = prev.ReuseCount
	}
	s.items[l.Key] = l
	s.mu.Unlock()
	s.persist()
}

func (s *LessonStore) bumpReuse(key string) {
	if s == nil || key == "" {
		return
	}
	s.mu.Lock()
	l, ok := s.items[key]
	if ok {
		l.ReuseCount++
		s.items[key] = l
	}
	s.mu.Unlock()
	if ok {
		s.persist()
	}
}

func (s *LessonStore) HasPattern(substr string) bool {
	if s == nil || substr == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.items {
		if strings.Contains(k, substr) {
			return true
		}
	}
	return false
}

func currentStore() *LessonStore {
	storeMu.Lock()
	defer storeMu.Unlock()
	if activeStore != nil {
		return activeStore
	}
	lessonOnce.Do(func() {})
	activeStore = OpenLessonStore(defaultLessonPath())
	return activeStore
}

// UseLessonStore swaps the process-wide store. Tests use a temp file.
func UseLessonStore(s *LessonStore) *LessonStore {
	storeMu.Lock()
	prev := activeStore
	activeStore = s
	storeMu.Unlock()
	return prev
}

func ResetLessonStore(path string) *LessonStore {
	s := OpenLessonStore(path)
	UseLessonStore(s)
	return s
}
