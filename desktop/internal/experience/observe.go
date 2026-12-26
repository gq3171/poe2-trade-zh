package experience

import (
	"strings"
	"time"
)

const stubLessonMarker = "尚未取得足夠高價樣本"

// IsStubLesson reports whether a lesson is the legacy "no samples" placeholder.
func IsStubLesson(l Lesson) bool {
	return strings.Contains(l.Text, stubLessonMarker)
}

func pruneStubLessons(in []Lesson) ([]Lesson, bool) {
	changed := false
	out := make([]Lesson, 0, len(in))
	for _, l := range in {
		if IsStubLesson(l) {
			changed = true
			continue
		}
		out = append(out, l)
	}
	if !changed {
		return in, false
	}
	return out, true
}

func normalizeLessonKey(text string) string {
	t := strings.TrimSpace(text)
	// ignore a leading "[MM/DD]" date tag when deduplicating
	if strings.HasPrefix(t, "[") {
		if i := strings.Index(t, "]"); i > 0 && i <= 8 {
			t = strings.TrimSpace(t[i+1:])
		}
	}
	return strings.ToLower(strings.Join(strings.Fields(t), ""))
}

// AddAgentObservation appends a lightweight lesson discovered by the AI Agent during a
// normal price check. Duplicates (same text ignoring date tag) are skipped and the
// number of agent observations per league is capped at MaxAgentObservations (oldest dropped).
func (s *Store) AddAgentObservation(league, text, category string) (*LeagueExperience, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	text = strings.TrimSpace(text)
	if text == "" || strings.Contains(text, stubLessonMarker) {
		return nil, false, nil
	}
	if len([]rune(text)) > 160 {
		text = string([]rune(text)[:160])
	}
	league = normalizeLeague(league)
	exp, err := s.loadLocked(league)
	if err != nil {
		return nil, false, err
	}
	key := normalizeLessonKey(text)
	for _, l := range exp.MarketLessons {
		if normalizeLessonKey(l.Text) == key {
			return exp, false, nil
		}
	}
	if category == "" {
		category = "查價觀察"
	}
	exp.MarketLessons = append(exp.MarketLessons, Lesson{
		ID:        newID("obs"),
		Text:      text,
		Category:  category,
		UpdatedAt: time.Now(),
		Source:    SourceAgentObserve,
	})
	count := 0
	for _, l := range exp.MarketLessons {
		if l.Source == SourceAgentObserve {
			count++
		}
	}
	for count > MaxAgentObservations {
		for i, l := range exp.MarketLessons {
			if l.Source == SourceAgentObserve {
				exp.MarketLessons = append(exp.MarketLessons[:i], exp.MarketLessons[i+1:]...)
				break
			}
		}
		count--
	}
	if err := s.saveLocked(exp); err != nil {
		return nil, false, err
	}
	return exp, true, nil
}
