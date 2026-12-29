package webpob

import (
	"context"
	"strings"
	"sync"
	"time"
)

const DefaultStepDelay = 1400 * time.Millisecond

// Hub holds the live command queue that the local WebPoB window polls.
type Hub struct {
	mu         sync.Mutex
	steps      []Command
	applied    int
	running    bool
	generation int
	source     string
	noteTw     string
	cancel     context.CancelFunc
	onPush     func()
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

func (h *Hub) snapshot() (steps []Command, applied int, running bool, generation int, source, note string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	steps = append([]Command(nil), h.steps...)
	return steps, h.applied, h.running, h.generation, h.source, h.noteTw
}

// Status is the JSON view for the overlay progress card.
func (h *Hub) Status() map[string]any {
	steps, applied, running, generation, source, note := h.snapshot()
	out := make([]map[string]any, 0, len(steps))
	for _, s := range steps {
		out = append(out, map[string]any{
			"seq":      s.Seq,
			"titleTw":  s.TitleTW,
			"detailTw": s.DetailTW,
			"tab":      s.Tab,
			"source":   s.Source,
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
	if note == "" {
		note = "本機配裝視窗執行內嵌的 WebPoB，不是公開網站。"
	}
	return map[string]any{
		"ok":          true,
		"running":     running,
		"appliedSeq":  applied,
		"total":       len(steps),
		"currentTw":   current,
		"steps":       out,
		"source":      source,
		"generation":  generation,
		"localWebPoB": true,
		"noteTw":      note,
	}
}

// Pending returns commands with seq greater than after for this generation.
func (h *Hub) Pending(after int) []Command {
	return h.PendingFor(after, -1)
}

// PendingFor resets after when the window is on an older generation so a
// second run replays from step 1 even if sessionStorage still holds seq 7.
func (h *Hub) PendingFor(after, clientGen int) []Command {
	steps, applied, _, gen, _, _ := h.snapshot()
	maxSeq := 0
	for _, s := range steps {
		if s.Seq > maxSeq {
			maxSeq = s.Seq
		}
	}
	if clientGen >= 0 && gen > 0 && clientGen != gen {
		after = 0
	} else if after > 0 && applied == 0 && maxSeq > 0 && after >= maxSeq {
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

func (h *Hub) Generation() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.generation
}

// Ack records that the WebPoB window applied seq. Missing generation (0)
// is accepted so older clients and tests still work.
func (h *Hub) Ack(seq int) {
	h.AckGen(seq, 0)
}

// AckGen ignores acks from a previous run so a stale window cannot mark
// the new queue applied.
func (h *Hub) AckGen(seq, gen int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if gen != 0 && gen != h.generation {
		return
	}
	if seq > h.applied {
		h.applied = seq
	}
	if len(h.steps) > 0 && h.applied >= len(h.steps) {
		h.running = false
	}
}

func (h *Hub) Replace(steps []Command) {
	h.beginRun("", "", steps)
}

func (h *Hub) beginRun(source, note string, steps []Command) (push func()) {
	h.mu.Lock()
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.generation++
	h.source = source
	h.noteTw = note
	h.steps = append([]Command(nil), steps...)
	h.applied = 0
	h.running = len(steps) > 0
	push = h.onPush
	h.mu.Unlock()
	return push
}

func (h *Hub) Append(step Command) {
	h.mu.Lock()
	gen := h.generation
	h.mu.Unlock()
	h.appendFor(gen, step)
}

func (h *Hub) appendFor(gen int, step Command) {
	h.mu.Lock()
	if gen != 0 && h.generation != gen {
		h.mu.Unlock()
		return
	}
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
		c := BootstrapCommand()
		c.Source = "bootstrap"
		if push := h.beginRun("bootstrap", "本機配裝視窗執行內嵌的 WebPoB，不是公開網站。", []Command{c}); push != nil {
			push()
		}
	}
}

func (h *Hub) startTimed(source, note string, seq []Command, delay time.Duration) {
	if delay <= 0 {
		delay = DefaultStepDelay
	}
	if len(seq) == 0 {
		return
	}
	h.mu.Lock()
	if h.cancel != nil {
		h.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	h.generation++
	runGen := h.generation
	h.source = source
	h.noteTw = note
	h.steps = []Command{seq[0]}
	h.applied = 0
	h.running = true
	push := h.onPush
	h.mu.Unlock()
	if push != nil {
		push()
	}
	go func(runGen int) {
		for i := 1; i < len(seq); i++ {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			h.appendFor(runGen, seq[i])
		}
		// running stays true until AckGen of the last applied step, so the
		// overlay does not claim the run finished while the window is still applying.
	}(runGen)
}

const demoNoteTw = "這是固定示範腳本，不是 Agent。用來驗證本機配裝視窗會逐步顯示變更。"

const agentNoteTw = "Agent 依目標選擇下一步，並從敘述條件、中間效果、傷害加成能否套用、技能類型與資源等角度核對後給出一個判斷；兩邊對不上時會找中間效果銜接，條件未成立就不把加成當已成立。只顯示這一條結果，不會請你比較方案。完整市集搜裝／天賦最優化尚未接入。"

// StartDemo queues the scripted sequence. It is not the Agent.
func (h *Hub) StartDemo(delay time.Duration) {
	seq := DemoSequence()
	for i := range seq {
		seq[i].Source = "demo"
	}
	h.startTimed("demo", demoNoteTw, seq, delay)
}

// StartAgent walks a goal one chosen change at a time.
func (h *Hub) StartAgent(goal Goal, importedXML string, delay time.Duration) {
	live := BlankStart()
	if strings.TrimSpace(importedXML) != "" {
		live = ParseImported(importedXML)
	}
	seq := AgentSequence(live, goal)
	for i := range seq {
		seq[i].Source = "agent"
	}
	h.startTimed("agent", agentNoteTw, seq, delay)
}

// AgentSequence materializes the Agent's chosen path from live toward goal.
func AgentSequence(live Snapshot, goal Goal) []Command {
	if goal.ClassName == "" {
		goal = DefaultGoal()
	}
	cur := cloneSnap(live)
	if strings.TrimSpace(cur.Name) == "" {
		cur.Name = "流亡估價師配裝"
	}
	out := []Command{cmd(1, "讀取目前配裝", "Agent 從目前配裝開始，只走這一條結果。", "overview", cur)}
	out[0].Source = "agent"
	imported := live.Ascendancy != "" || len(live.Items) > 0 || (goal.SkillID != "" && hasSkill(live, goal.SkillID))
	seq := 2
	st := &walkState{}
	for seq <= 24 {
		next, title, detail, tab, done := ChooseNext(cur, goal, st)
		if done {
			if !imported {
				break
			}
			var ok bool
			next, title, detail, tab, ok = ContinueImported(cur)
			if !ok {
				break
			}
		}
		c := cmd(seq, title, detail, tab, next)
		c.Source = "agent"
		out = append(out, c)
		cur = next
		seq++
	}
	return out
}
