package webpob

import (
	"context"
	"sync"
	"time"
)

const DefaultStepDelay = 1400 * time.Millisecond

// Hub holds the live Agent command queue that the local WebPoB window polls.
type Hub struct {
	mu      sync.Mutex
	steps   []Command
	applied int
	running bool
	cancel  context.CancelFunc
	onPush  func()
}

func NewHub() *Hub {
	return &Hub{}
}

// SetPushHandler is called after a new command is queued. It must not block.
func (h *Hub) SetPushHandler(fn func()) {
	h.mu.Lock()
	h.onPush = fn
	h.mu.Unlock()
}

func (h *Hub) snapshot() (steps []Command, applied int, running bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	steps = append([]Command(nil), h.steps...)
	return steps, h.applied, h.running
}

// Status is the JSON view for the overlay progress card.
func (h *Hub) Status() map[string]any {
	steps, applied, running := h.snapshot()
	out := make([]map[string]any, 0, len(steps))
	for _, s := range steps {
		out = append(out, map[string]any{
			"seq":      s.Seq,
			"titleTw":  s.TitleTW,
			"detailTw": s.DetailTW,
			"tab":      s.Tab,
			"applied":  s.Seq <= applied,
		})
	}
	current := ""
	for _, s := range steps {
		if s.Seq == applied {
			current = s.TitleTW
			break
		}
	}
	return map[string]any{
		"ok":          true,
		"running":     running,
		"appliedSeq":  applied,
		"total":       len(steps),
		"currentTw":   current,
		"steps":       out,
		"localWebPoB": true,
		"publicSite":  "https://webpob.pages.dev",
		"noteTw":      "本機配裝視窗執行內嵌的 WebPoB，不是公開網站。Agent 只顯示這一條配裝結果，不會請你比較方案。",
	}
}

// Pending returns commands with seq greater than after.
// If the window already applied an older run (after >= every current seq) but
// this hub has been replaced and not yet acknowledged, treat after as 0 so a
// new Agent sequence appears from the first step.
func (h *Hub) Pending(after int) []Command {
	steps, applied, _ := h.snapshot()
	maxSeq := 0
	for _, s := range steps {
		if s.Seq > maxSeq {
			maxSeq = s.Seq
		}
	}
	if after > 0 && applied == 0 && maxSeq > 0 && after >= maxSeq {
		after = 0
	}
	out := make([]Command, 0)
	for _, s := range steps {
		if s.Seq > after {
			out = append(out, s)
		}
	}
	return out
}

// Ack records that the WebPoB window applied seq.
func (h *Hub) Ack(seq int) {
	h.mu.Lock()
	if seq > h.applied {
		h.applied = seq
	}
	if h.applied >= len(h.steps) {
		h.running = false
	}
	h.mu.Unlock()
}

func (h *Hub) Replace(steps []Command) {
	h.mu.Lock()
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.steps = append([]Command(nil), steps...)
	h.applied = 0
	h.running = len(steps) > 0
	push := h.onPush
	h.mu.Unlock()
	if push != nil {
		push()
	}
}

func (h *Hub) Append(step Command) {
	h.mu.Lock()
	h.steps = append(h.steps, step)
	push := h.onPush
	h.mu.Unlock()
	if push != nil {
		push()
	}
}

// EnsureBootstrap queues a PoE2 blank build if the window has nothing to show yet.
func (h *Hub) EnsureBootstrap() {
	h.mu.Lock()
	empty := len(h.steps) == 0 && !h.running
	h.mu.Unlock()
	if empty {
		h.Replace([]Command{BootstrapCommand()})
	}
}

// StartDemo queues the judged Agent sequence one step at a time.
func (h *Hub) StartDemo(delay time.Duration) {
	if delay <= 0 {
		delay = DefaultStepDelay
	}
	seq := DemoSequence()
	if len(seq) == 0 {
		return
	}
	h.mu.Lock()
	if h.cancel != nil {
		h.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	h.steps = []Command{seq[0]}
	h.applied = 0
	h.running = true
	push := h.onPush
	h.mu.Unlock()
	if push != nil {
		push()
	}

	go func() {
		for i := 1; i < len(seq); i++ {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			h.Append(seq[i])
		}
		h.mu.Lock()
		h.running = false
		h.mu.Unlock()
	}()
}
