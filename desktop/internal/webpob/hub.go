package webpob

import (
	"context"
	"strings"
	"sync"
	"time"

	"poe2-price-checker/internal/ai"
)

const DefaultStepDelay = 1400 * time.Millisecond

// Hub holds the live command queue that the local WebPoB window polls.
const maxChatActivity = 8

type Hub struct {
	mu            sync.Mutex
	steps         []Command
	applied       int
	running       bool
	generation    int
	plan          int
	source        string
	noteTw        string
	cancel        context.CancelFunc
	onPush        func()
	agentGoal     Goal
	lastDPS       float64
	lastDPSValid  bool
	lastCalc      LiveCalc
	lastCalcGen   int
	lastCalcLevel int
	calcWaiters   map[int][]chan LiveCalc
	chat          []ChatMessage
	reply         string
	lastSnap      Snapshot
	mcp           *MCPSession
	AI            ai.ChatModel
	AISettings    func() ai.Settings
	windowApply   func(Command) ApplyReport
	applyTimeout  time.Duration
	applyWaiters  map[applyWaitKey]chan ApplyReport
	chatRunning   bool
	chatStartedAt int64
	chatStatusTw  string
	chatRound     int
	chatActivity  []string
	lastStudy     []map[string]any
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

func (h *Hub) snapshot() (steps []Command, applied int, running bool, generation int, source, note string, calcLive bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	steps = append([]Command(nil), h.steps...)
	return steps, h.applied, h.running, h.generation, h.source, h.noteTw, h.lastDPSValid
}

// Status is the JSON view for the overlay progress card.
func (h *Hub) Status() map[string]any {
	steps, applied, running, generation, source, note, calcLive := h.snapshot()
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
	st := map[string]any{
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
		"calcLive":    calcLive,
	}
	h.mu.Lock()
	if h.chatRunning {
		st["running"] = true
	}
	st["chatRunning"] = h.chatRunning
	st["chatStartedAt"] = h.chatStartedAt
	st["chatStatusTw"] = h.chatStatusTw
	st["chatRound"] = h.chatRound
	act := append([]string(nil), h.chatActivity...)
	if act == nil {
		act = []string{}
	}
	st["chatActivity"] = act
	if len(h.chat) > 0 {
		st["messages"] = append([]ChatMessage(nil), h.chat...)
		st["reply"] = h.reply
		st["chat"] = true
		st["done"] = !running && !h.chatRunning && applied >= len(steps) && len(steps) > 0
	}
	h.mu.Unlock()
	return st
}

func (h *Hub) beginChatLive(userText string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.chatRunning = true
	h.chatStartedAt = time.Now().UnixMilli()
	h.chatRound = 0
	h.chatStatusTw = "正在思考流派方向…"
	h.chatActivity = []string{h.chatStatusTw}
	userText = strings.TrimSpace(userText)
	if userText == "" {
		return
	}
	if n := len(h.chat); n > 0 && h.chat[n-1].Role == "user" && h.chat[n-1].Text == userText {
		return
	}
	h.chat = append(h.chat, ChatMessage{Role: "user", Text: userText})
}

func (h *Hub) noteChatRound() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.chatRound++
	h.mu.Unlock()
}

func (h *Hub) setChatStatus(status string) {
	if h == nil {
		return
	}
	status = strings.TrimSpace(status)
	if status == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.chatStatusTw = status
	if n := len(h.chatActivity); n == 0 || h.chatActivity[n-1] != status {
		h.chatActivity = append(h.chatActivity, status)
		if len(h.chatActivity) > maxChatActivity {
			h.chatActivity = append([]string(nil), h.chatActivity[len(h.chatActivity)-maxChatActivity:]...)
		}
	}
}

func (h *Hub) endChatLive() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.chatRunning = false
	h.chatStatusTw = ""
	h.mu.Unlock()
}

// Pending returns commands with seq greater than after for this generation.
func (h *Hub) Pending(after int) []Command {
	return h.PendingFor(after, -1)
}

// PendingFor resets after when the window is on an older generation so a
// second run replays from step 1 even if sessionStorage still holds seq 7.
func (h *Hub) PendingFor(after, clientGen int) []Command {
	steps, applied, _, gen, _, _, _ := h.snapshot()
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

func (h *Hub) liveCalcLevel() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.lastCalcLevel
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

func (h *Hub) updateCommandDetail(seq int, detail string) {
	h.updateCommandBanner(seq, "", detail)
}

func (h *Hub) updateCommandBanner(seq int, title, detail string) {
	h.mu.Lock()
	for i := range h.steps {
		if h.steps[i].Seq == seq {
			if strings.TrimSpace(title) != "" {
				h.steps[i].TitleTW = title
			}
			h.steps[i].DetailTW = detail
			break
		}
	}
	push := h.onPush
	h.mu.Unlock()
	if push != nil {
		push()
	}
}

func (h *Hub) beginRun(source, note string, steps []Command) (push func()) {
	h.mu.Lock()
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.generation++
	h.plan++
	h.source = source
	h.noteTw = note
	h.steps = append([]Command(nil), steps...)
	h.applied = 0
	h.running = len(steps) > 0
	h.lastDPS = 0
	h.lastDPSValid = false
	push = h.onPush
	h.mu.Unlock()
	return push
}

func (h *Hub) Append(step Command) {
	h.mu.Lock()
	gen := h.generation
	plan := h.plan
	h.mu.Unlock()
	h.appendFor(gen, plan, step)
}

func (h *Hub) appendFor(gen, plan int, step Command) {
	h.mu.Lock()
	if gen != 0 && h.generation != gen {
		h.mu.Unlock()
		return
	}
	if plan != 0 && h.plan != plan {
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
	h.plan++
	runGen := h.generation
	runPlan := h.plan
	h.source = source
	h.noteTw = note
	h.steps = []Command{seq[0]}
	h.applied = 0
	h.running = true
	h.lastDPS = 0
	h.lastDPSValid = false
	push := h.onPush
	h.mu.Unlock()
	if push != nil {
		push()
	}
	go func(runGen, runPlan int) {
		for i := 1; i < len(seq); i++ {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			h.appendFor(runGen, runPlan, seq[i])
		}
		// running stays true until AckGen of the last applied step, so the
		// overlay does not claim the run finished while the window is still applying.
	}(runGen, runPlan)
}

const demoNoteTw = "這是固定示範腳本，不是 Agent。用來驗證本機配裝視窗會逐步顯示變更。"

// AgentNoteTW is the live overlay note. It does not claim the description
// judgment already checked a local calculation.
const AgentNoteTW = "Agent 依目標選擇下一步，並從敘述條件、中間效果、傷害加成能否套用、技能類型與資源等角度核對後給出一個判斷；核對過的敘述模式會在之後相似敘述上先用來決定能否接受加成。兩邊對不上時會找中間效果銜接，條件未成立就不把加成當已成立。套用傷害加成後，若本機計算已產出數字且未支持該加成，會撤回；敘述判斷當下不把計算當已核對。只顯示這一條結果，不會請你比較方案。完整市集搜裝／天賦最優化尚未接入。"

const agentNoteTw = AgentNoteTW

// StartDemo queues the scripted sequence. It is not the Agent.
func (h *Hub) StartDemo(delay time.Duration) {
	h.mu.Lock()
	h.chat = nil
	h.reply = ""
	h.lastSnap = Snapshot{}
	h.resetMCP()
	h.mu.Unlock()
	seq := DemoSequence()
	for i := range seq {
		seq[i].Source = "demo"
	}
	h.startTimed("demo", demoNoteTw, seq, delay)
}

// StartAgent walks a goal one chosen change at a time.
func (h *Hub) StartAgent(goal Goal, importedXML string, delay time.Duration) {
	h.mu.Lock()
	h.chat = nil
	h.reply = ""
	h.lastSnap = Snapshot{}
	h.resetMCP()
	h.mu.Unlock()
	live := BlankStart()
	if strings.TrimSpace(importedXML) != "" {
		live = ParseImported(importedXML)
	}
	seq := AgentSequence(live, goal)
	for i := range seq {
		seq[i].Source = "agent"
	}
	h.mu.Lock()
	h.agentGoal = goal
	h.mu.Unlock()
	h.startTimed("agent", agentNoteTw, seq, delay)
}

func isDamageBonusStep(c Command) bool {
	return strings.HasPrefix(c.TitleTW, "互動：") && strings.Contains(c.TitleTW, "傷害加成")
}

func bonusPairTitle(title string) string {
	t := strings.TrimPrefix(title, "互動：")
	if i := strings.Index(t, "　"); i >= 0 {
		t = t[:i]
	}
	return strings.TrimSpace(t)
}

// ReportCalc records a number from the local window after a step was applied.
// If that step claimed a damage bonus and the numbers do not support it, the
// bonus is withdrawn and later queued steps are rebuilt from the reverted build.
func (h *Hub) ReportCalc(gen, seq int, available bool, dps float64) {
	h.ReportLiveCalc(gen, seq, LiveCalc{Available: available, DPS: dps})
}

// ReportLiveCalc stores DPS plus defence/res numbers from the local window.
func (h *Hub) ReportLiveCalc(gen, seq int, calc LiveCalc) {
	if h == nil || seq <= 0 {
		return
	}
	h.mu.Lock()
	if gen != 0 && gen != h.generation {
		h.mu.Unlock()
		return
	}
	available := calc.Available
	dps := calc.DPS
	if h.source != "agent" {
		if available {
			calc.Available = true
			waiters := h.storeLiveCalcLocked(calc)
			h.mu.Unlock()
			notifyCalcWaiters(waiters, calc)
			return
		}
		h.mu.Unlock()
		return
	}
	prev := h.lastDPS
	prevOK := h.lastDPSValid
	if available {
		calc.Available = true
		waiters := h.storeLiveCalcLocked(calc)
		h.mu.Unlock()
		notifyCalcWaiters(waiters, calc)
		h.mu.Lock()
	} else {
		h.mu.Unlock()
		return
	}
	var bonus Command
	prevXML := ""
	found := false
	keep := 0
	for i, s := range h.steps {
		if s.Seq == seq {
			bonus = s
			found = true
			keep = i + 1
			if i > 0 {
				prevXML = h.steps[i-1].XML
			}
			break
		}
	}
	if !found || !isDamageBonusStep(bonus) || !prevOK {
		h.mu.Unlock()
		return
	}
	if dps > prev*1.001 {
		h.mu.Unlock()
		return
	}
	goal := h.agentGoal
	h.plan++
	h.steps = h.steps[:keep]
	h.running = true
	runGen := h.generation
	h.mu.Unlock()

	live := BlankStart()
	if strings.TrimSpace(prevXML) != "" {
		live = ParseSnapshot(prevXML)
	}
	pair := bonusPairTitle(bonus.TitleTW)
	rejectTitle := "不互動：" + pair + "　計算未支持此傷害加成"
	rejectDetail := "Agent 套用後讀本機計算，數字未支持此傷害加成，因此撤回。敘述判斷當下沒有這筆計算。"
	live = appendNote(live, bonus.TitleTW)
	live = appendNote(live, rejectTitle)
	withdraw := cmd(seq+1, rejectTitle, rejectDetail, firstNonEmpty(bonus.Tab, "calcs"), live)
	withdraw.Source = "agent"
	rest := AgentContinue(live, goal, seq+2)
	h.mu.Lock()
	if h.generation != runGen {
		h.mu.Unlock()
		return
	}
	h.steps = append(h.steps, withdraw)
	h.steps = append(h.steps, rest...)
	h.running = true
	push := h.onPush
	h.mu.Unlock()
	if push != nil {
		push()
	}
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

const defaultCalcWait = 8 * time.Second
const simCalcWait = 80 * time.Millisecond

func (h *Hub) storeLiveCalcLocked(calc LiveCalc) []chan LiveCalc {
	h.lastDPS = calc.DPS
	h.lastDPSValid = true
	calc.Available = true
	h.lastCalc = calc
	h.lastCalcGen = h.generation
	if h.lastSnap.Level > 0 {
		h.lastCalcLevel = h.lastSnap.Level
	}
	if h.calcWaiters == nil {
		return nil
	}
	waiters := h.calcWaiters[h.generation]
	delete(h.calcWaiters, h.generation)
	return waiters
}

func notifyCalcWaiters(waiters []chan LiveCalc, calc LiveCalc) {
	for _, ch := range waiters {
		if ch == nil {
			continue
		}
		select {
		case ch <- calc:
		default:
		}
	}
}

func calcLooksLive(c LiveCalc) bool {
	if !c.Available {
		return false
	}
	return c.DPS != 0 || c.Life != 0 || c.EnergyShield != 0 || c.EffectiveHP != 0 ||
		c.Armour != 0 || c.Evasion != 0 || c.Block != 0 ||
		c.FireRes != 0 || c.ColdRes != 0 || c.LightningRes != 0 || c.ChaosRes != 0 ||
		c.Speed != 0 || c.Cooldown != 0 || c.Projectiles != 0 || c.HitDPS != 0 || c.AverageHit != 0
}

func (h *Hub) waitFreshCalc(timeout time.Duration) LiveCalc {
	if h == nil {
		return LiveCalc{}
	}
	h.mu.Lock()
	gen := h.generation
	if h.lastCalcGen == gen && calcLooksLive(h.lastCalc) {
		c := h.lastCalc
		h.mu.Unlock()
		return c
	}
	// A calc from a previous generation is the blank/pre-apply snapshot.
	// After apply, wait for this generation; do not quote the old 29 DPS.
	pending := h.lastCalcGen != gen
	if !pending {
		c := h.lastCalc
		h.mu.Unlock()
		if calcLooksLive(c) {
			return c
		}
		return LiveCalc{}
	}
	if timeout <= 0 {
		timeout = defaultCalcWait
		if h.windowApply != nil {
			timeout = simCalcWait
		}
	}
	ch := make(chan LiveCalc, 1)
	if h.calcWaiters == nil {
		h.calcWaiters = map[int][]chan LiveCalc{}
	}
	h.calcWaiters[gen] = append(h.calcWaiters[gen], ch)
	h.mu.Unlock()

	select {
	case c := <-ch:
		if calcLooksLive(c) {
			return c
		}
	case <-time.After(timeout):
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lastCalcGen == gen && calcLooksLive(h.lastCalc) {
		return h.lastCalc
	}
	return LiveCalc{}
}

// AgentContinue continues from a live snapshot without repeating 「讀取目前配裝」.
func AgentContinue(live Snapshot, goal Goal, startSeq int) []Command {
	if goal.ClassName == "" {
		goal = DefaultGoal()
	}
	if startSeq < 1 {
		startSeq = 1
	}
	cur := cloneSnap(live)
	if strings.TrimSpace(cur.Name) == "" {
		cur.Name = "流亡估價師配裝"
	}
	imported := live.Ascendancy != "" || len(live.Items) > 0 || (goal.SkillID != "" && hasSkill(live, goal.SkillID))
	st := &walkState{}
	var out []Command
	seq := startSeq
	for seq <= startSeq+22 {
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
