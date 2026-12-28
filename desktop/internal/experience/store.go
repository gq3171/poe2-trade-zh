package experience

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/gamedict"
)

const (
	SourceMarketSnapshot = "market_snapshot"
	SourceUserFeedback   = "user_feedback"
	SourceManual         = "manual"
	SourceAgentObserve   = "agent_observation"
	SourceMarketCompare  = "market_compare"

	DefaultRefreshMaxAge    = 48 * time.Hour
	MaxFeedbackEntries      = 200
	MaxCurrencyPoints       = 30
	AutoDistillThreshold    = 2
	MaxAgentObservations    = 12
	MaxMarketCompareLessons = 16
	MaxPromptLessons        = 10
	MaxPromptCases          = 3
	MaxPromptRunes          = 1600
)

// Lesson is one distilled market or user-feedback experience bullet.
type Lesson struct {
	ID            string         `json:"id"`
	Text          string         `json:"text"`
	Category      string         `json:"category,omitempty"`
	UpdatedAt     time.Time      `json:"updatedAt"`
	Source        string         `json:"source"` // "market_snapshot" | "user_feedback" | "manual" | "market_compare" | "agent_observation"
	ItemClass     string         `json:"itemClass,omitempty"`
	BaseType      string         `json:"baseType,omitempty"`
	Ilvl          int            `json:"ilvl,omitempty"`
	Rarity        string         `json:"rarity,omitempty"`
	PoolKey       string         `json:"poolKey,omitempty"`
	TradeCategory string         `json:"tradeCategory,omitempty"`
	Patterns      []string       `json:"patterns,omitempty"`
	Params        []ai.ParamDiff `json:"params,omitempty"`
}

// CachedListing is a Trade2 listing kept for high/low comparison. Independent
// market samples and user price-check ingest both write here.
type CachedListing struct {
	At            time.Time         `json:"at"`
	Key           string            `json:"key"`
	TradeCategory string            `json:"tradeCategory,omitempty"`
	ItemClass     string            `json:"itemClass,omitempty"`
	BaseType      string            `json:"baseType,omitempty"`
	Amount        float64           `json:"amount"`
	Currency      string            `json:"currency"`
	Price         string            `json:"price,omitempty"`
	Account       string            `json:"account,omitempty"`
	Mods          []string          `json:"mods,omitempty"`
	RuneMods      []string          `json:"runeMods,omitempty"`
	Summary       string            `json:"summary,omitempty"`
	IsBait        bool              `json:"isBait,omitempty"`
	Params        *ai.ListingParams `json:"params,omitempty"`
}

// CurrencyPoint records a timestamped multi-currency exchange rate snapshot.
type CurrencyPoint struct {
	At              time.Time `json:"at"`
	DivineToExalted float64   `json:"divineToExalted,omitempty"`
	DivineToChaos   float64   `json:"divineToChaos,omitempty"`
	ChaosToExalted  float64   `json:"chaosToExalted,omitempty"`
}

// FeedbackEntry records one real-world valuation outcome submitted by the user.
type FeedbackEntry struct {
	ID          string    `json:"id"`
	At          time.Time `json:"at"`
	League      string    `json:"league"`
	ItemClass   string    `json:"itemClass,omitempty"`
	BaseType    string    `json:"baseType,omitempty"`
	Rarity      string    `json:"rarity,omitempty"`
	Ilvl        int       `json:"ilvl,omitempty"`
	KeyMods     []string  `json:"keyMods,omitempty"`
	AIMin       string    `json:"aiMin,omitempty"`
	AIMax       string    `json:"aiMax,omitempty"`
	AICurrency  string    `json:"aiCurrency,omitempty"`
	Verdict     string    `json:"verdict"` // "accurate" | "too_low" | "too_high"
	ActualPrice string    `json:"actualPrice,omitempty"`
	Note        string    `json:"note,omitempty"`
}

// LeagueExperience is the persisted per-league experience & feedback store.
type LeagueExperience struct {
	League               string               `json:"league"`
	LastMarketRefresh    time.Time            `json:"lastMarketRefresh,omitempty"`
	MarketLessons        []Lesson             `json:"marketLessons"`
	CurrencySnapshot     []CurrencyPoint      `json:"currencySnapshot,omitempty"`
	FeedbackLog          []FeedbackEntry      `json:"feedbackLog,omitempty"`
	LastDistilledAt      time.Time            `json:"lastDistilledAt,omitempty"`
	PendingFeedbackCount int                  `json:"pendingFeedbackCount"`
	ListingPool          []CachedListing      `json:"listingPool,omitempty"`
	LastListingLearn     time.Time            `json:"lastListingLearn,omitempty"`
	ListingLearnAt       map[string]time.Time `json:"listingLearnAt,omitempty"`
	LastIndependentScan  time.Time            `json:"lastIndependentScan,omitempty"`
	LearnCursor          int                  `json:"learnCursor,omitempty"`
	LearnQueue           []string             `json:"learnQueue,omitempty"`
}

// Store persists LeagueExperience JSON files atomically under a directory.
type Store struct {
	dir string
	mu  sync.Mutex
}

// NewStore creates a Store backed by dir (defaults to config.Dir() if empty).
func NewStore(dir string) *Store {
	return &Store{dir: strings.TrimSpace(dir)}
}

func (s *Store) effectiveDir() string {
	if s != nil && s.dir != "" {
		return s.dir
	}
	return config.Dir()
}

var reUnsafeLeague = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// SanitizeLeague converts a league name into a safe filename token.
func SanitizeLeague(league string) string {
	l := strings.TrimSpace(league)
	if l == "" {
		l = "Conquerors of Wraeclast"
	}
	clean := reUnsafeLeague.ReplaceAllString(strings.ToLower(l), "_")
	clean = strings.Trim(clean, "_")
	if clean == "" {
		clean = "default"
	}
	return clean
}

// PathFor returns the JSON file path for a league.
func (s *Store) PathFor(league string) string {
	return filepath.Join(s.effectiveDir(), "experience_"+SanitizeLeague(league)+".json")
}

func normalizeLeague(league string) string {
	l := strings.TrimSpace(league)
	if l == "" {
		return "Conquerors of Wraeclast"
	}
	return l
}

func newID(prefix string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s_%d_%s", prefix, time.Now().UnixMilli(), hex.EncodeToString(b[:]))
}

func (s *Store) loadLocked(league string) (*LeagueExperience, error) {
	league = normalizeLeague(league)
	p := s.PathFor(league)
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return &LeagueExperience{
				League:        league,
				MarketLessons: []Lesson{},
			}, nil
		}
		return nil, err
	}
	var exp LeagueExperience
	if err := json.Unmarshal(raw, &exp); err != nil {
		// Preserve corrupted file as a timestamped backup instead of silently overwriting user data.
		backup := strings.TrimSuffix(p, ".json") + fmt.Sprintf(".corrupt-%d.json", time.Now().Unix())
		_ = os.Rename(p, backup)
		return &LeagueExperience{
			League:        league,
			MarketLessons: []Lesson{},
		}, nil
	}
	if exp.League == "" {
		exp.League = league
	}
	if exp.MarketLessons == nil {
		exp.MarketLessons = []Lesson{}
	}
	// v2.7.2: drop legacy placeholder lessons ("尚未取得足夠高價樣本…") that older
	// versions persisted when a market scan returned no high-value samples.
	if pruned, changed := pruneStubLessons(exp.MarketLessons); changed {
		exp.MarketLessons = pruned
		_ = s.saveLocked(&exp)
	}
	if sanitizeLegacyListingPool(&exp) {
		_ = s.saveLocked(&exp)
	}
	return &exp, nil
}

func sanitizeLegacyListingPool(exp *LeagueExperience) bool {
	if exp == nil || len(exp.ListingPool) == 0 {
		return false
	}
	dirty := false
	for i, c := range exp.ListingPool {
		if c.Params == nil || !c.Params.ParsedMods {
			dirty = true
		}
		mods := make([]string, 0, len(c.Mods))
		for _, m := range c.Mods {
			if s := gamedict.ListingModTW(m); s != "" {
				mods = append(mods, s)
			} else if gamedict.HasCJK(strings.TrimSpace(m)) {
				mods = append(mods, strings.TrimSpace(m))
			} else if strings.TrimSpace(m) != "" {
				dirty = true
			}
		}
		if len(mods) != len(c.Mods) {
			dirty = true
		}
		p := ai.EffectiveListingParams(ai.ListingPayload{Mods: mods, RuneMods: c.RuneMods, Params: c.Params})
		c.Mods = mods
		c.Params = &p
		exp.ListingPool[i] = c
	}
	return dirty
}

func (s *Store) saveLocked(exp *LeagueExperience) error {
	if exp == nil {
		return nil
	}
	exp.League = normalizeLeague(exp.League)
	if exp.MarketLessons == nil {
		exp.MarketLessons = []Lesson{}
	}
	dir := s.effectiveDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(exp, "", "  ")
	if err != nil {
		return err
	}
	target := s.PathFor(exp.League)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Load reads the persisted experience for a league (returns an empty struct if not found).
func (s *Store) Load(league string) (*LeagueExperience, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked(league)
}

// Save atomically persists a LeagueExperience.
func (s *Store) Save(exp *LeagueExperience) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(exp)
}

// NeedsMarketRefresh reports whether the league's market snapshot is missing or older than maxAge.
func (s *Store) NeedsMarketRefresh(league string, maxAge time.Duration) bool {
	if maxAge <= 0 {
		maxAge = DefaultRefreshMaxAge
	}
	exp, err := s.Load(league)
	if err != nil || exp == nil {
		return true
	}
	if exp.LastMarketRefresh.IsZero() {
		return true
	}
	return time.Since(exp.LastMarketRefresh) > maxAge
}

// AddFeedback appends a user real-sale feedback entry and increments PendingFeedbackCount.
func (s *Store) AddFeedback(league string, entry FeedbackEntry) (*LeagueExperience, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	league = normalizeLeague(league)
	exp, err := s.loadLocked(league)
	if err != nil {
		return nil, err
	}
	if entry.ID == "" {
		entry.ID = newID("fb")
	}
	if entry.At.IsZero() {
		entry.At = time.Now()
	}
	entry.League = league
	entry.ItemClass = strings.TrimSpace(entry.ItemClass)
	entry.BaseType = strings.TrimSpace(entry.BaseType)
	entry.Rarity = strings.TrimSpace(entry.Rarity)
	entry.ActualPrice = strings.TrimSpace(entry.ActualPrice)
	entry.Note = strings.TrimSpace(entry.Note)
	switch strings.ToLower(strings.TrimSpace(entry.Verdict)) {
	case "accurate", "too_low", "too_high":
		entry.Verdict = strings.ToLower(strings.TrimSpace(entry.Verdict))
	default:
		entry.Verdict = "accurate"
	}

	exp.FeedbackLog = append(exp.FeedbackLog, entry)
	if len(exp.FeedbackLog) > MaxFeedbackEntries {
		exp.FeedbackLog = exp.FeedbackLog[len(exp.FeedbackLog)-MaxFeedbackEntries:]
	}
	exp.PendingFeedbackCount++
	if err := s.saveLocked(exp); err != nil {
		return nil, err
	}
	return exp, nil
}

// AddManualLesson appends a user-defined manual rule.
func (s *Store) AddManualLesson(league, text, category string) (*LeagueExperience, Lesson, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	text = strings.TrimSpace(text)
	if text == "" {
		return nil, Lesson{}, fmt.Errorf("經驗內容不可為空")
	}
	if len([]rune(text)) > 200 {
		text = string([]rune(text)[:200])
	}
	category = strings.TrimSpace(category)
	if category == "" {
		category = "自訂規則"
	}

	league = normalizeLeague(league)
	exp, err := s.loadLocked(league)
	if err != nil {
		return nil, Lesson{}, err
	}
	lesson := Lesson{
		ID:        newID("man"),
		Text:      text,
		Category:  category,
		UpdatedAt: time.Now(),
		Source:    SourceManual,
	}
	exp.MarketLessons = append(exp.MarketLessons, lesson)
	if err := s.saveLocked(exp); err != nil {
		return nil, Lesson{}, err
	}
	return exp, lesson, nil
}

// DeleteLesson removes a single lesson by ID.
func (s *Store) DeleteLesson(league, id string) (*LeagueExperience, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	league = normalizeLeague(league)
	exp, err := s.loadLocked(league)
	if err != nil {
		return nil, false, err
	}
	out := make([]Lesson, 0, len(exp.MarketLessons))
	removed := false
	for _, l := range exp.MarketLessons {
		if l.ID == id {
			removed = true
			continue
		}
		out = append(out, l)
	}
	if removed {
		exp.MarketLessons = out
		if err := s.saveLocked(exp); err != nil {
			return nil, false, err
		}
	}
	return exp, removed, nil
}

// ReplaceLessonsBySource replaces all lessons matching source while keeping other sources intact.
func (s *Store) ReplaceLessonsBySource(league, source string, lessons []Lesson, touchMarketRefresh, touchDistill bool) (*LeagueExperience, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	league = normalizeLeague(league)
	exp, err := s.loadLocked(league)
	if err != nil {
		return nil, err
	}
	kept := make([]Lesson, 0, len(exp.MarketLessons)+len(lessons))
	for _, l := range exp.MarketLessons {
		if l.Source != source {
			kept = append(kept, l)
		}
	}
	now := time.Now()
	for _, l := range lessons {
		txt := strings.TrimSpace(l.Text)
		if txt == "" {
			continue
		}
		if l.ID == "" {
			l.ID = newID("lsn")
		}
		if l.UpdatedAt.IsZero() {
			l.UpdatedAt = now
		}
		l.Source = source
		l.Text = txt
		kept = append(kept, l)
	}
	exp.MarketLessons = kept
	if touchMarketRefresh {
		exp.LastMarketRefresh = now
	}
	if touchDistill {
		exp.LastDistilledAt = now
		exp.PendingFeedbackCount = 0
	}
	if err := s.saveLocked(exp); err != nil {
		return nil, err
	}
	return exp, nil
}

// AppendCurrencyPoint adds a live currency rate snapshot (capped at MaxCurrencyPoints).
func (s *Store) AppendCurrencyPoint(league string, pt CurrencyPoint) (*LeagueExperience, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	league = normalizeLeague(league)
	exp, err := s.loadLocked(league)
	if err != nil {
		return nil, err
	}
	if pt.At.IsZero() {
		pt.At = time.Now()
	}
	if pt.DivineToExalted > 0 || pt.DivineToChaos > 0 || pt.ChaosToExalted > 0 {
		exp.CurrencySnapshot = append(exp.CurrencySnapshot, pt)
		if len(exp.CurrencySnapshot) > MaxCurrencyPoints {
			exp.CurrencySnapshot = exp.CurrencySnapshot[len(exp.CurrencySnapshot)-MaxCurrencyPoints:]
		}
		if err := s.saveLocked(exp); err != nil {
			return nil, err
		}
	}
	return exp, nil
}

// Clear resets all stored experience for a league and removes its file.
func (s *Store) Clear(league string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.PathFor(normalizeLeague(league))
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// CurrencyTrendText summarizes the Divine->Exalted trend when >= 2 snapshots exist.
func CurrencyTrendText(exp *LeagueExperience) string {
	if exp == nil || len(exp.CurrencySnapshot) < 2 {
		return ""
	}
	var first, last CurrencyPoint
	foundFirst := false
	for _, pt := range exp.CurrencySnapshot {
		if pt.DivineToExalted > 0 {
			if !foundFirst {
				first = pt
				foundFirst = true
			}
			last = pt
		}
	}
	if !foundFirst || first.DivineToExalted <= 0 || last.DivineToExalted <= 0 || first.At.Equal(last.At) {
		return ""
	}
	pct := ((last.DivineToExalted - first.DivineToExalted) / first.DivineToExalted) * 100
	dir := "持平"
	if pct >= 5 {
		dir = fmt.Sprintf("上漲 +%.1f%%（崇高石貶值，高階裝備建議改以神聖石定價）", pct)
	} else if pct <= -5 {
		dir = fmt.Sprintf("回落 %.1f%%", pct)
	} else {
		dir = fmt.Sprintf("小幅波動 %+.1f%%", pct)
	}
	return fmt.Sprintf("神聖石匯率趨勢：近期由 %g 變動至 %g 崇高石（%s）",
		math.Round(first.DivineToExalted*100)/100, math.Round(last.DivineToExalted*100)/100, dir)
}

func verdictTW(v string) string {
	switch v {
	case "too_low":
		return "上次估低了"
	case "too_high":
		return "上次估高了"
	default:
		return "估價準確"
	}
}

// FindSimilarFeedback returns up to limit most recent feedback entries matching baseType or itemClass.
func FindSimilarFeedback(exp *LeagueExperience, itemClass, baseType string, limit int) []FeedbackEntry {
	if exp == nil || len(exp.FeedbackLog) == 0 || limit <= 0 {
		return nil
	}
	baseLow := strings.ToLower(strings.TrimSpace(baseType))
	classLow := strings.ToLower(strings.TrimSpace(itemClass))
	if baseLow == "" && classLow == "" {
		return nil
	}

	var exactBase []FeedbackEntry
	var sameClass []FeedbackEntry
	for i := len(exp.FeedbackLog) - 1; i >= 0; i-- {
		fb := exp.FeedbackLog[i]
		fbBase := strings.ToLower(strings.TrimSpace(fb.BaseType))
		fbClass := strings.ToLower(strings.TrimSpace(fb.ItemClass))
		if baseLow != "" && fbBase != "" && (fbBase == baseLow || strings.Contains(fbBase, baseLow) || strings.Contains(baseLow, fbBase)) {
			exactBase = append(exactBase, fb)
		} else if classLow != "" && fbClass != "" && (fbClass == classLow || strings.Contains(fbClass, classLow) || strings.Contains(classLow, fbClass)) {
			sameClass = append(sameClass, fb)
		}
	}
	out := make([]FeedbackEntry, 0, limit)
	for _, fb := range exactBase {
		if len(out) >= limit {
			break
		}
		out = append(out, fb)
	}
	for _, fb := range sameClass {
		if len(out) >= limit {
			break
		}
		out = append(out, fb)
	}
	return out
}

// BuildPromptContext formats a compact, token-budgeted experience block for SelectMods / EvaluateAgent.
func (s *Store) BuildPromptContext(league string, item ai.ItemPayload) string {
	if s == nil {
		return ""
	}
	exp, err := s.Load(league)
	if err != nil || exp == nil {
		return ""
	}
	return FormatPromptContext(exp, item)
}

// FormatPromptContext builds the prompt block from an in-memory LeagueExperience.
func FormatPromptContext(exp *LeagueExperience, item ai.ItemPayload) string {
	if exp == nil {
		return ""
	}
	itemClass := item.ItemClass
	baseType := item.BaseType
	trend := CurrencyTrendText(exp)
	similar := FindSimilarFeedback(exp, itemClass, baseType, MaxPromptCases)

	var manual, fbLessons, compareMatch, compareOther, market []Lesson
	for _, l := range exp.MarketLessons {
		if strings.TrimSpace(l.Text) == "" {
			continue
		}
		switch l.Source {
		case SourceManual:
			manual = append(manual, l)
		case SourceUserFeedback:
			fbLessons = append(fbLessons, l)
		case SourceMarketCompare:
			if lessonMatchesItem(l, item) {
				compareMatch = append(compareMatch, l)
			} else {
				compareOther = append(compareOther, l)
			}
		default:
			market = append(market, l)
		}
	}
	selected := make([]Lesson, 0, MaxPromptLessons)
	appendCapped := func(src []Lesson) {
		for _, l := range src {
			if len(selected) >= MaxPromptLessons {
				return
			}
			selected = append(selected, l)
		}
	}
	appendCapped(manual)
	appendCapped(fbLessons)
	appendCapped(compareMatch)
	appendCapped(market)
	_ = compareOther

	if trend == "" && len(selected) == 0 && len(similar) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("【賽季市場經驗與本地實戰紀錄（僅作背景提示；若與本輪即時 Trade2 掛單結果衝突，一律以即時掛單為準。「市集對照」是先前從真實高低價掛單歸納的可重用屬性規律，只適用於同基底同物品等級；請用那些屬性原因判斷這件的價格，禁止據此捏造未出現的價格或詞綴）】\n")
	if trend != "" {
		b.WriteString("- " + trend + "\n")
	}
	for _, l := range selected {
		tag := "市場"
		switch l.Source {
		case SourceManual:
			tag = "自訂"
		case SourceUserFeedback:
			tag = "實戰"
		case SourceMarketCompare:
			tag = "市集對照"
		}
		line := fmt.Sprintf("- [%s] %s\n", tag, l.Text)
		if len([]rune(b.String()))+len([]rune(line)) > MaxPromptRunes-260 {
			break
		}
		b.WriteString(line)
	}
	if len(similar) > 0 {
		b.WriteString("【近期同類／同基底實戰賣貨參考】：\n")
		for _, fb := range similar {
			name := fb.BaseType
			if name == "" {
				name = fb.ItemClass
			}
			aiRange := strings.TrimSpace(fb.AIMin)
			if fb.AIMax != "" && fb.AIMax != fb.AIMin {
				aiRange = aiRange + "~" + fb.AIMax
			}
			line := fmt.Sprintf("- %s (iLv %d)｜AI原估 %s｜回饋：%s", name, fb.Ilvl, aiRange, verdictTW(fb.Verdict))
			if fb.ActualPrice != "" {
				line += "｜實際成交 " + fb.ActualPrice
			}
			if len(fb.KeyMods) > 0 {
				mods := fb.KeyMods
				if len(mods) > 3 {
					mods = mods[:3]
				}
				line += "｜詞綴：" + strings.Join(mods, "；")
			}
			line += "\n"
			if len([]rune(b.String()))+len([]rune(line)) > MaxPromptRunes {
				break
			}
			b.WriteString(line)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func itemPoolKeys(item ai.ItemPayload) []string {
	ilvl := itemGroupingIlvl(item)
	seen := map[string]bool{}
	var out []string
	add := func(base, name string) {
		k := poolKey(base, item.Rarity, name, ilvl)
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		out = append(out, k)
	}
	for _, base := range []string{item.BaseType, item.EnBaseType} {
		for _, name := range []string{item.Name, item.EnName} {
			add(base, name)
		}
	}
	return out
}

func lessonMatchesItem(l Lesson, item ai.ItemPayload) bool {
	got := lessonPoolKey(l)
	if got == "" {
		return false
	}
	for _, want := range itemPoolKeys(item) {
		if got == want {
			return true
		}
	}
	ilvl := itemGroupingIlvl(item)
	if l.Ilvl <= 0 || ilvl <= 0 || l.Ilvl != ilvl {
		return false
	}
	lb := strings.TrimSpace(l.BaseType)
	if lb == "" {
		return false
	}
	if normalizedRarity(l.Rarity) != normalizedRarity(item.Rarity) {
		return false
	}
	id := gamedict.IdentityBase(lb)
	return strings.EqualFold(lb, strings.TrimSpace(item.BaseType)) ||
		strings.EqualFold(lb, strings.TrimSpace(item.EnBaseType)) ||
		(id != "" && (strings.EqualFold(id, gamedict.IdentityBase(item.BaseType)) ||
			strings.EqualFold(id, gamedict.IdentityBase(item.EnBaseType))))
}

// LearnedHints returns stored market-compare lessons for this exact base and
// exact item level. Other bases or other item levels are not reused.
func (s *Store) LearnedHints(league string, item ai.ItemPayload) []ai.LearnedMarketHint {
	if s == nil {
		return nil
	}
	exp, err := s.Load(league)
	if err != nil || exp == nil {
		return nil
	}
	return learnedHintsFromExp(exp, item)
}

func learnedHintsFromExp(exp *LeagueExperience, item ai.ItemPayload) []ai.LearnedMarketHint {
	if exp == nil {
		return nil
	}
	out := make([]ai.LearnedMarketHint, 0, 8)
	for _, l := range exp.MarketLessons {
		if l.Source != SourceMarketCompare || strings.TrimSpace(l.Text) == "" {
			continue
		}
		if !lessonMatchesItem(l, item) {
			continue
		}
		params := make([]ai.ParamDiff, 0, len(l.Params))
		for _, d := range l.Params {
			if ai.IsGroupingParam(d.Key) {
				continue
			}
			params = append(params, d)
		}
		out = append(out, ai.LearnedMarketHint{
			Text:          l.Text,
			Category:      firstNonEmpty(l.Category, l.ItemClass),
			TradeCategory: l.TradeCategory,
			Patterns:      append([]string(nil), l.Patterns...),
			Params:        params,
		})
	}
	return out
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
