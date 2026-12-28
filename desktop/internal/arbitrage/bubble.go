package arbitrage

import "strings"

// CornerBubble is the Traditional Chinese copy for the screen-corner popup
// shown when a confirmed arbitrage run needs a timely reminder.
type CornerBubble struct {
	Title      string
	Changed    string
	NextAction string
	Hint       string
	Urgent     bool
}

const (
	CornerBubbleHint       = "點擊開啟執行紀錄"
	CornerBubbleHintUrgent = "點擊開啟執行紀錄，關閉請按 ×"
)

// ReminderCornerBubble builds the bottom-right bubble text from a recorded-run reminder.
func ReminderCornerBubble(rem RunReminder) CornerBubble {
	title := strings.TrimSpace(rem.BalloonTitle)
	if title == "" {
		title = strings.TrimSpace(rem.TitleTW)
	}
	if title == "" {
		name := strings.TrimSpace(rem.ItemNameTW)
		if name == "" {
			name = "套利紀錄"
		}
		title = "套利紀錄 · " + name + " · " + rem.ActionTW
	}
	changed := strings.TrimSpace(rem.ChangedTW)
	next := strings.TrimSpace(strings.Join(nonEmpty(rem.Steps), "\n"))
	if next == "" {
		next = strings.TrimSpace(rem.SummaryTW)
	}
	urgent := rem.Action == WatchSell || rem.Action == WatchStop || rem.Action == WatchWait
	hint := CornerBubbleHint
	if urgent {
		hint = CornerBubbleHintUrgent
	}
	return CornerBubble{
		Title:      title,
		Changed:    changed,
		NextAction: next,
		Hint:       hint,
		Urgent:     urgent,
	}
}

func nonEmpty(ss []string) []string {
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// BottomRightRect places a popup in the work-area bottom-right corner.
func BottomRightRect(workLeft, workTop, workRight, workBottom, width, height, margin int) (x, y int) {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	if margin < 0 {
		margin = 0
	}
	x = workRight - width - margin
	y = workBottom - height - margin
	if x < workLeft+margin {
		x = workLeft + margin
	}
	if y < workTop+margin {
		y = workTop + margin
	}
	return x, y
}
