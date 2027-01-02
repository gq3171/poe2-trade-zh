package webpob

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"poe2-price-checker/internal/ai"
)

var einoMaxIterations = maxMCPTotalTurns

// afterCapMaxIterations is the size of one extra ReAct batch when the main
// loop hits MaxIterations while the Agent is still calling tools. It is not
// a raise of einoMaxIterations and not a whole-run end.
var afterCapMaxIterations = 12

// productionAfterCapMaxBatches is 0: keep granting afterCapMaxIterations
// until the Agent stops calling tools and speaks. Tests set afterCapMaxBatches
// to 1 so always-tools scripts can wrap up. This is not a host completeness
// rule and not a whole-run wall clock.
const productionAfterCapMaxBatches = 0

var afterCapMaxBatches = productionAfterCapMaxBatches

const leftoverMarkupSpeechNote = "上一則助手訊息只有 <invoke> / <tool_call> 標記，沒有真正的 function call。若還要改配裝請用 function call；若這輪要對玩家說明，請寫官方繁中，不要再輸出 <invoke>、<tool_call> 或 webpob_ 標記。"

// emptyLengthContinueNote is a one-shot recovery nudge after a
// finish_reason=length turn that emitted neither tool calls nor speech
// (reasoning used the whole max_tokens budget). It is not a whole-run end
// and not a host completeness gate. It must not tell the model to skip
// reasoning, and compactAgentMessages drops it from later turns so it never
// stays in persisted history after the turn recovers.
const emptyLengthContinueNote = "上一則輸出在推理時用盡了 max_tokens（finish_reason=length），還沒發出 function call。請繼續寫一小段推理（一段即可），然後立刻用 function call 發出原本要做的工具呼叫。不要省略推理。"

// emptyLengthRetryMax is how many times one stuck Generate may retry after an
// empty finish_reason=length truncation. It is not a whole-run turn cap.
const emptyLengthRetryMax = 3

// emptyLengthDirectToolNote is used on the final empty-length retry when
// reasoning_effort is temporarily set to "none" to break out of a degenerate
// thinking loop and emit the planned tool call instead of aborting mid-run.
const emptyLengthDirectToolNote = "上一則輸出在推理時連續用盡了 max_tokens（finish_reason=length），還沒發出 function call。這輪已暫時關閉長推理，請直接用 function call 發出原本要做的工具呼叫。"

// emptyLengthStepDownAttempt is the first empty-length retry that temporarily
// sends reasoning_effort=low (retry #2). Retry #1 keeps the configured effort
// with anti-repetition sampling. Retry #3 steps down to reasoning_effort=none
// so a persistent thinking loop cannot abort the Agent run mid-way.
const emptyLengthStepDownAttempt = 2

const emptyLengthStepDownEffort = "low"

const emptyLengthEscapeAttempt = 3

const emptyLengthEscapeEffort = "none"

const closingNoToolsSpeak = "這一輪工具已關閉，不能再呼叫任何工具。禁止輸出 <invoke>、<tool_call>、<function_call> 或 webpob_ 標記。必須用官方繁中寫一段根據目前視窗實際狀態的說明（裝備用 items 標籤含稀有名、天賦／昇華用已配置數字、數字用 calc／appliedWindow），不要套固定模板。"

const wrapUpSpeakGuard = "結尾禁止問「要我繼續」或請玩家再說一次。禁止簡體字（寶石不要寫成宝石、珠寶不要寫成珠宝、藥劑不要寫成药剂、等於不要寫成等于）。數值比較請用「等於」。禁止夾雜英文詞如 hammer。裝備名稱必須逐字抄自視窗標籤（例如 烏鋼鎧靴、重革腰帶），不要自己翻譯。"

// speakOnceMaxAttempts is how many ChatTurns wrap-up will ask the model to
// speak after the ReAct budget is gone. It is not a raise of
// einoMaxIterations. Tools stay off so this turn cannot eat the explanation.
const speakOnceMaxAttempts = 3

var speakOnceTurnTimeout = ai.ChatTurnTimeout

const afterCapUnfinishedNudge = "工具仍然可用。由你自己判斷這套是否已經做到這次請求的天花板；沒有固定輪次上限要你停。不要再寫同一件已裝備物品（progress=false／noop 不是進度；看 currentItem）。對玩家說明時用目前視窗 items 標籤（含稀有名）與 ascendancyTw，不要引用對話裡更早一次終局 apply 的數字，不要只唸底材官方譯名。"

func isTimeoutErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "deadline exceeded") || strings.Contains(msg, "context deadline") ||
		strings.Contains(msg, "timed out") || strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "逾時")
}

func isMaxIterationsErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, adk.ErrExceedMaxIterations) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "exceeds max iterations") || strings.Contains(msg, "max iterations")
}

func webpobGenModelInput(_ context.Context, instruction string, input *adk.AgentInput) ([]*schema.Message, error) {
	n := 0
	if instruction != "" {
		n++
	}
	if input != nil {
		n += len(input.Messages)
	}
	msgs := make([]*schema.Message, 0, n)
	if instruction != "" {
		msgs = append(msgs, schema.SystemMessage(instruction))
	}
	if input != nil {
		msgs = append(msgs, input.Messages...)
	}
	return msgs, nil
}

const recentToolResultsKeep = 8

// recentReasoningKeep is how many latest assistant turns keep their
// reasoning_content so thinking models (qwen4-35b-a3b-iq4r) stay in
// thinking mode. Older turns are cleared so prompts stay lean.
const recentReasoningKeep = recentToolResultsKeep

// maxReasoningChars caps one preserved reasoning_content blob. Extreme
// dumps are truncated; typical CoT is well under this.
const maxReasoningChars = 8000

var (
	reThinkBlock = regexp.MustCompile(`(?is)<think>.*?</think>`)
	reThinkOpen  = regexp.MustCompile(`(?is)<think>.*`)
)

func stripThinkContent(s string) string {
	s = reThinkBlock.ReplaceAllString(s, "")
	s = reThinkOpen.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

type compactingChatModel struct {
	inner model.ToolCallingChatModel
}

func wrapCompactPrompt(inner model.ToolCallingChatModel) model.ToolCallingChatModel {
	if inner == nil {
		return nil
	}
	return &compactingChatModel{inner: inner}
}

const transientModelRetryMax = 3

var transientModelBackoff = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

func isTransientModelErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr != nil {
		if netErr.Timeout() {
			return true
		}
		if netErr.Temporary() {
			return true
		}
	}
	if isTimeoutErr(err) {
		return true
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "connection reset") || strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "unexpected eof") || msg == "eof" || strings.Contains(msg, " eof") {
		return true
	}
	for _, code := range []string{
		"http 500", "http 502", "http 503", "http 504",
		"status code: 500", "status code: 502", "status code: 503", "status code: 504",
		"status 500", "status 502", "status 503", "status 504",
	} {
		if strings.Contains(msg, code) {
			return true
		}
	}
	return false
}

func isNonTransientClientErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, code := range []string{
		"http 400", "http 401", "http 403", "http 404", "http 409", "http 422",
		"status code: 400", "status code: 401", "status code: 403", "status code: 404",
		"status code: 409", "status code: 422",
	} {
		if strings.Contains(msg, code) {
			return true
		}
	}
	return false
}

func sleepModelRetry(ctx context.Context, d time.Duration) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (m *compactingChatModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if m == nil || m.inner == nil {
		return nil, errors.New("no AI client")
	}
	compacted := compactAgentMessages(input)
	var last error
	for attempt := 0; attempt <= transientModelRetryMax; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		out, err := m.inner.Generate(ctx, compacted, opts...)
		if err == nil {
			return out, nil
		}
		last = err
		if isNonTransientClientErr(err) || !isTransientModelErr(err) || ctx.Err() != nil {
			return nil, err
		}
		if attempt == transientModelRetryMax {
			break
		}
		wait := time.Duration(0)
		if attempt < len(transientModelBackoff) {
			wait = transientModelBackoff[attempt]
		}
		if waitErr := sleepModelRetry(ctx, wait); waitErr != nil {
			return nil, waitErr
		}
	}
	return nil, last
}

func (m *compactingChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if m == nil || m.inner == nil {
		return nil, errors.New("no AI client")
	}
	return m.inner.Stream(ctx, compactAgentMessages(input), opts...)
}

func (m *compactingChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	if m == nil || m.inner == nil {
		return m, nil
	}
	inner, err := m.inner.WithTools(tools)
	if err != nil {
		return nil, err
	}
	return &compactingChatModel{inner: inner}, nil
}

func isEmptyLengthContinueNote(m *schema.Message) bool {
	if m == nil || m.Role != schema.User {
		return false
	}
	c := strings.TrimSpace(m.Content)
	return c == emptyLengthContinueNote || c == emptyLengthDirectToolNote
}

// dropRecoveredEmptyLengthNudge removes the truncated empty assistant that
// preceded the one-shot empty-length recovery note (always — that dump must
// never re-enter the retry prompt) and drops the note itself once it is no
// longer the last message. The active retry keeps only the trailing nudge so
// the model can emit the tool call; recovered history must not keep it, or
// later turns collapse to reasoning_tokens=1.
func dropRecoveredEmptyLengthNudge(msgs []*schema.Message) []*schema.Message {
	if len(msgs) == 0 {
		return msgs
	}
	skip := make([]bool, len(msgs))
	dropped := false
	for i, m := range msgs {
		if !isEmptyLengthContinueNote(m) {
			continue
		}
		if i > 0 && isTruncatedEmptyLengthReply(msgs[i-1]) {
			skip[i-1] = true
			dropped = true
		}
		if i == len(msgs)-1 {
			continue
		}
		skip[i] = true
		dropped = true
	}
	if !dropped {
		return msgs
	}
	out := make([]*schema.Message, 0, len(msgs))
	for i, m := range msgs {
		if m == nil || skip[i] {
			continue
		}
		out = append(out, m)
	}
	return out
}

func compactAgentMessages(msgs []*schema.Message) []*schema.Message {
	if len(msgs) == 0 {
		return msgs
	}
	msgs = dropRecoveredEmptyLengthNudge(msgs)
	toolIdx := make([]int, 0, len(msgs))
	assistantIdx := make([]int, 0, len(msgs))
	for i, m := range msgs {
		if m == nil {
			continue
		}
		if m.Role == schema.Tool {
			toolIdx = append(toolIdx, i)
		}
		if m.Role == schema.Assistant {
			assistantIdx = append(assistantIdx, i)
		}
	}
	keepFrom := 0
	if n := len(toolIdx); n > recentToolResultsKeep {
		keepFrom = toolIdx[n-recentToolResultsKeep]
	}
	keepReasoningFrom := 0
	if n := len(assistantIdx); n > recentReasoningKeep {
		keepReasoningFrom = assistantIdx[n-recentReasoningKeep]
	}
	out := make([]*schema.Message, 0, len(msgs))
	for i, m := range msgs {
		if m == nil {
			continue
		}
		cp := *m
		if cp.Role == schema.Assistant {
			cp.Content = stripThinkContent(m.Content)
			if i < keepReasoningFrom {
				cp.ReasoningContent = ""
			} else {
				cp.ReasoningContent = capReasoningContent(m.ReasoningContent)
			}
		} else {
			cp.ReasoningContent = ""
		}
		if cp.Role == schema.Tool && i < keepFrom {
			cp.Content = summarizeToolResult(cp.ToolName, m.Content)
		}
		out = append(out, &cp)
	}
	out = collapseIdenticalFailingToolCalls(out)
	out = collapseShortFailingCycles(out)
	return ai.SeparateConsecutiveAssistantMessages(out)
}

func capReasoningContent(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) > maxReasoningChars {
		return string(r[:maxReasoningChars])
	}
	return s
}

func parseJSONObject(content string) map[string]any {
	raw := strings.TrimSpace(content)
	i := strings.Index(raw, "{")
	if i < 0 {
		return nil
	}
	obj := map[string]any{}
	dec := json.NewDecoder(strings.NewReader(raw[i:]))
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil
	}
	return obj
}

func parseToolArgsJSON(s string) map[string]any {
	args := map[string]any{}
	raw := strings.TrimSpace(s)
	if raw == "" || raw == "null" {
		return args
	}
	if err := json.Unmarshal([]byte(raw), &args); err != nil || args == nil {
		return map[string]any{}
	}
	return args
}

func assistantToolCallFingerprints(m *schema.Message) []string {
	if m == nil || m.Role != schema.Assistant || len(m.ToolCalls) == 0 {
		return nil
	}
	out := make([]string, 0, len(m.ToolCalls))
	for _, tc := range m.ToolCalls {
		name := strings.TrimSpace(tc.Function.Name)
		if name == "" {
			continue
		}
		fp := toolCallFingerprint(name, parseToolArgsJSON(tc.Function.Arguments))
		if fp != "" {
			out = append(out, fp)
		}
	}
	return out
}

func failingToolCallIdentity(m *schema.Message, callFP map[string]string) (string, bool) {
	if m == nil || m.Role != schema.Tool {
		return "", false
	}
	obj := parseJSONObject(m.Content)
	if obj != nil && asBool(obj["ok"]) {
		return "", false
	}
	if id := strings.TrimSpace(m.ToolCallID); id != "" {
		if fp := callFP[id]; fp != "" {
			return fp, true
		}
	}
	name := strings.TrimSpace(m.ToolName)
	if obj != nil {
		if name == "" {
			name = asString(obj["tool"])
		}
		args := map[string]any{}
		for _, k := range []string{"slot", "skill", "support", "base", "name", "nodeId", "replace", "remove"} {
			if v := asString(obj[k]); v != "" {
				args[k] = v
			}
		}
		if lines := asStrings(obj["prefixLines"]); len(lines) > 0 {
			args["prefixLines"] = lines
		}
		if lines := asStrings(obj["suffixLines"]); len(lines) > 0 {
			args["suffixLines"] = lines
		}
		if lines := asStrings(obj["illegalLines"]); len(lines) > 0 {
			args["illegalLines"] = lines
		}
		if line := asString(obj["illegalLine"]); line != "" {
			args["illegalLine"] = line
		}
		if name == "" {
			return "", false
		}
		if fp := toolCallFingerprint(name, args); fp != "" {
			return fp, true
		}
		return name + "|ok=false|" + asString(obj["reason"]), true
	}
	if name == "" {
		return "", false
	}
	if !strings.Contains(m.Content, "ok=false") && !strings.Contains(m.Content, " rejected") {
		return "", false
	}
	line := strings.TrimSpace(strings.ReplaceAll(m.Content, "（較早一次結果已精簡）", ""))
	return name + "|" + line, true
}

func assistantMatchesFailKey(m *schema.Message, key string) bool {
	fps := assistantToolCallFingerprints(m)
	if len(fps) == 0 {
		return false
	}
	for _, fp := range fps {
		if fp != key {
			return false
		}
	}
	return true
}

func annotateFailRepeat(m *schema.Message, n int) *schema.Message {
	if m == nil || n < 2 {
		return m
	}
	cp := *m
	note := fmt.Sprintf("同一呼叫已連續失敗 %d 次，較早 %d 次相同失敗已從上下文摺疊。", n, n-1)
	obj := parseJSONObject(m.Content)
	if obj != nil {
		obj["repeatCount"] = n
		raw, _ := json.Marshal(obj)
		cp.Content = note + "\n" + string(raw)
		return &cp
	}
	cp.Content = note + "\n" + m.Content
	return &cp
}

func collapseIdenticalFailingToolCalls(msgs []*schema.Message) []*schema.Message {
	n := len(msgs)
	if n < 2 {
		return msgs
	}
	callFP := map[string]string{}
	for _, m := range msgs {
		if m == nil || m.Role != schema.Assistant {
			continue
		}
		for _, tc := range m.ToolCalls {
			name := strings.TrimSpace(tc.Function.Name)
			if name == "" {
				continue
			}
			id := strings.TrimSpace(tc.ID)
			if id == "" {
				continue
			}
			if fp := toolCallFingerprint(name, parseToolArgsJSON(tc.Function.Arguments)); fp != "" {
				callFP[id] = fp
			}
		}
	}
	ids := make([]string, n)
	isFail := make([]bool, n)
	for i, m := range msgs {
		if key, ok := failingToolCallIdentity(m, callFP); ok {
			ids[i] = key
			isFail[i] = true
		}
	}
	drop := make([]bool, n)
	for i := 0; i < n; {
		if !isFail[i] {
			i++
			continue
		}
		key := ids[i]
		toolIdxs := []int{i}
		j := i + 1
		for j < n {
			if isFail[j] && ids[j] == key {
				toolIdxs = append(toolIdxs, j)
				j++
				continue
			}
			if msgs[j] != nil && msgs[j].Role == schema.Assistant && assistantMatchesFailKey(msgs[j], key) {
				j++
				continue
			}
			break
		}
		if len(toolIdxs) > 1 {
			last := toolIdxs[len(toolIdxs)-1]
			for _, ti := range toolIdxs[:len(toolIdxs)-1] {
				drop[ti] = true
			}
			keepAsst := -1
			if last > 0 && msgs[last-1] != nil && msgs[last-1].Role == schema.Assistant && assistantMatchesFailKey(msgs[last-1], key) {
				keepAsst = last - 1
			}
			start := i
			if i > 0 && msgs[i-1] != nil && msgs[i-1].Role == schema.Assistant && assistantMatchesFailKey(msgs[i-1], key) {
				start = i - 1
			}
			for k := start; k < last; k++ {
				if k == keepAsst {
					continue
				}
				if msgs[k] != nil && msgs[k].Role == schema.Assistant && assistantMatchesFailKey(msgs[k], key) {
					drop[k] = true
				}
			}
			msgs[last] = annotateFailRepeat(msgs[last], len(toolIdxs))
		}
		i = j
	}
	out := make([]*schema.Message, 0, n)
	for i, m := range msgs {
		if m == nil || drop[i] {
			continue
		}
		out = append(out, m)
	}
	return out
}

func failingCycleTargetKey(m *schema.Message, callFP map[string]string) string {
	if m == nil || m.Role != schema.Tool {
		return ""
	}
	obj := parseJSONObject(m.Content)
	name := strings.TrimSpace(m.ToolName)
	if name == "" && obj != nil {
		name = asString(obj["tool"])
	}
	if name == "" {
		return ""
	}
	target := ""
	if obj != nil {
		for _, k := range []string{"slot", "skill", "nodeId", "support"} {
			if v := asString(obj[k]); v != "" {
				target = k + "=" + strings.ToLower(strings.TrimSpace(v))
				break
			}
		}
	}
	if target == "" {
		if id := strings.TrimSpace(m.ToolCallID); id != "" {
			if fp := callFP[id]; fp != "" {
				if i := strings.Index(fp, "|"); i >= 0 {
					args := parseToolArgsJSON(fp[i+1:])
					for _, k := range []string{"slot", "skill", "nodeId", "support"} {
						if v := asString(args[k]); v != "" {
							target = k + "=" + strings.ToLower(strings.TrimSpace(v))
							break
						}
					}
				}
			}
		}
	}
	if target == "" {
		target = "any"
	}
	return name + "|" + target
}

func detectFailCyclePeriod(ids []string) (period, cycles int) {
	for p := 2; p <= 3; p++ {
		if len(ids) < p*2 {
			continue
		}
		k := len(ids) / p
		suffix := ids[len(ids)-k*p:]
		ok := true
		for i := p; i < len(suffix); i++ {
			if suffix[i] != suffix[i-p] {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		same := true
		for i := 1; i < p && i < len(suffix); i++ {
			if suffix[i] != suffix[0] {
				same = false
				break
			}
		}
		if same {
			continue
		}
		return p, k
	}
	return 0, 0
}

func annotateFailCycle(m *schema.Message, period, n int) *schema.Message {
	if m == nil || n < 4 || period < 2 {
		return m
	}
	cp := *m
	note := fmt.Sprintf("同一工具／同一欄正在短週期交替失敗（period %d，共 %d 次）。請讀 schema／error 與 exampleArgs，改寫法，不要再在失敗呼叫之間來回。", period, n)
	obj := parseJSONObject(m.Content)
	if obj != nil {
		obj["failCyclePeriod"] = period
		obj["failCycleCount"] = n
		raw, _ := json.Marshal(obj)
		cp.Content = note + "\n" + string(raw)
		return &cp
	}
	cp.Content = note + "\n" + m.Content
	return &cp
}

func collapseShortFailingCycles(msgs []*schema.Message) []*schema.Message {
	n := len(msgs)
	if n < 4 {
		return msgs
	}
	callFP := map[string]string{}
	for _, m := range msgs {
		if m == nil || m.Role != schema.Assistant {
			continue
		}
		for _, tc := range m.ToolCalls {
			name := strings.TrimSpace(tc.Function.Name)
			id := strings.TrimSpace(tc.ID)
			if name == "" || id == "" {
				continue
			}
			if fp := toolCallFingerprint(name, parseToolArgsJSON(tc.Function.Arguments)); fp != "" {
				callFP[id] = fp
			}
		}
	}
	type failRef struct {
		idx    int
		id     string
		target string
	}
	var fails []failRef
	for i, m := range msgs {
		key, ok := failingToolCallIdentity(m, callFP)
		if !ok {
			continue
		}
		fails = append(fails, failRef{idx: i, id: key, target: failingCycleTargetKey(m, callFP)})
	}
	if len(fails) < 4 {
		return msgs
	}
	last := fails[len(fails)-1]
	runStart := len(fails) - 1
	for runStart > 0 && fails[runStart-1].target == last.target && last.target != "" {
		runStart--
	}
	run := fails[runStart:]
	if len(run) < 4 {
		return msgs
	}
	ids := make([]string, len(run))
	for i, r := range run {
		ids[i] = r.id
	}
	period, cycles := detectFailCyclePeriod(ids)
	if period < 2 || cycles < 2 {
		return msgs
	}
	keepFrom := len(run) - period
	if keepFrom < 0 {
		keepFrom = 0
	}
	drop := make([]bool, n)
	for _, r := range run[:keepFrom] {
		drop[r.idx] = true
		if r.idx > 0 && msgs[r.idx-1] != nil && msgs[r.idx-1].Role == schema.Assistant && assistantMatchesFailKey(msgs[r.idx-1], r.id) {
			drop[r.idx-1] = true
		}
	}
	lastTool := run[len(run)-1].idx
	msgs[lastTool] = annotateFailCycle(msgs[lastTool], period, len(run))
	out := make([]*schema.Message, 0, n)
	for i, m := range msgs {
		if m == nil || drop[i] {
			continue
		}
		out = append(out, m)
	}
	return out
}

func summarizeToolResult(name, content string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "tool"
	}
	raw := strings.TrimSpace(content)
	if raw == "" {
		return name + " （較早一次結果已精簡）"
	}
	obj := map[string]any{}
	parsed := false
	if i := strings.Index(raw, "{"); i >= 0 {
		dec := json.NewDecoder(strings.NewReader(raw[i:]))
		if err := dec.Decode(&obj); err == nil && obj != nil {
			parsed = true
		}
	}
	if !parsed {
		line := strings.ReplaceAll(raw, "\n", " ")
		if len([]rune(line)) > 80 {
			line = string([]rune(line)[:80]) + "…"
		}
		return name + " " + line + " （較早一次結果已精簡）"
	}
	parts := []string{name}
	if v, ok := obj["ok"]; ok {
		okv := asBool(v)
		parts = append(parts, "ok="+strconv.FormatBool(okv))
		if okv && !asBool(obj["noop"]) {
			parts = append(parts, "applied")
		} else if !okv {
			parts = append(parts, "rejected")
		}
	}
	if _, ok := obj["compliant"]; ok {
		parts = append(parts, "compliant="+strconv.FormatBool(asBool(obj["compliant"])))
	}
	if _, ok := obj["stageFitsLevel"]; ok {
		parts = append(parts, "stageFitsLevel="+strconv.FormatBool(asBool(obj["stageFitsLevel"])))
	}
	if asBool(obj["unmeasuredCurrentStage"]) {
		parts = append(parts, "unmeasuredCurrentStage=true")
	}
	if from := asInt(obj["unmeasuredLeaving"]); from > 0 {
		parts = append(parts, "unmeasuredLeaving="+strconv.Itoa(from))
	}
	if _, ok := obj["level"]; ok {
		parts = append(parts, "level="+strconv.Itoa(asInt(obj["level"])))
	} else if _, ok := obj["liveLevel"]; ok {
		parts = append(parts, "level="+strconv.Itoa(asInt(obj["liveLevel"])))
	}
	if _, ok := obj["allocatedPassives"]; ok {
		parts = append(parts, "allocatedPassives="+strconv.Itoa(asInt(obj["allocatedPassives"])))
	}
	if _, ok := obj["passiveBudget"]; ok {
		parts = append(parts, "passiveBudget="+strconv.Itoa(asInt(obj["passiveBudget"])))
	}
	if _, ok := obj["ascendancyUsed"]; ok {
		parts = append(parts, "ascendancyUsed="+strconv.Itoa(asInt(obj["ascendancyUsed"])))
	}
	if _, ok := obj["ascendancyBudget"]; ok {
		parts = append(parts, "ascendancyBudget="+strconv.Itoa(asInt(obj["ascendancyBudget"])))
	}
	if v, ok := obj["measuredLevels"]; ok {
		parts = append(parts, "measuredLevels="+fmt.Sprint(v))
	}
	if r := asString(obj["reason"]); r != "" {
		parts = append(parts, r)
	}
	if slot := asString(obj["slot"]); slot != "" {
		parts = append(parts, slot)
	}
	if probs := asStrings(obj["complianceProblems"]); len(probs) > 0 {
		if len(probs) > 3 {
			probs = probs[:3]
		}
		parts = append(parts, "complianceProblems="+strings.Join(probs, "；"))
	}
	return strings.Join(parts, " ") + " （較早一次結果已精簡）"
}

func chatHistoryToSchema(history []ChatMessage) []*schema.Message {
	if len(history) == 0 {
		return nil
	}
	if len(history) > maxChatHistoryMsgs {
		history = history[len(history)-maxChatHistoryMsgs:]
	}
	out := []*schema.Message{schema.SystemMessage(followUpHistoryPreamble)}
	for _, m := range history {
		text := strings.TrimSpace(m.Text)
		if text == "" {
			continue
		}
		if m.Role == "user" {
			out = append(out, schema.UserMessage(text))
			continue
		}
		out = append(out, schema.AssistantMessage(text, nil))
	}
	return out
}

type mcpADKTool struct {
	sess        *MCPSession
	def         ai.ToolDef
	userMessage string
}

func (t *mcpADKTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return ai.ToolInfo(t.def), nil
}

func (t *mcpADKTool) InvokableRun(_ context.Context, argumentsInJSON string, _ ...tool.Option) (string, error) {
	if t == nil || t.sess == nil {
		return "", errors.New("no MCP session")
	}
	args := map[string]any{}
	raw := strings.TrimSpace(argumentsInJSON)
	if raw != "" && raw != "null" {
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			args = map[string]any{"_parseError": err.Error(), "_raw": raw}
		}
		if args == nil {
			args = map[string]any{}
		}
	}
	return t.sess.runMCPTool(t.def.Name, args, t.userMessage), nil
}

func (s *MCPSession) adkTools(userMessage string) []tool.BaseTool {
	defs := mcpToolDefs()
	out := make([]tool.BaseTool, 0, len(defs))
	for _, def := range defs {
		out = append(out, &mcpADKTool{sess: s, def: def, userMessage: userMessage})
	}
	return out
}

func (s *MCPSession) runMCPTool(name string, args map[string]any, userMessage string) string {
	s.liveStatus(toolStatusTW(name))
	out, callErr := s.Call(name, args)
	text := ""
	if callErr != nil {
		text = callErr.Error()
	} else {
		raw, _ := json.Marshal(modelFacingToolOut(name, out))
		text = string(raw)
	}
	rejectedWrite := callErr == nil && out != nil && !asBool(out["ok"]) && toolDirtiesCalc(name)
	if out != nil && !rejectedWrite {
		if _, has := out["compliant"]; has && !asBool(out["compliant"]) {
			head := "compliant=false。ok=true 只代表這次寫入沒被擋住，不是合規，也不是這一階段做完。"
			if probs := asStrings(out["complianceProblems"]); len(probs) > 0 {
				hint := asString(out["hint"])
				var fresh []string
				for _, p := range probs {
					p = strings.TrimSpace(p)
					if p == "" || strings.Contains(hint, p) || strings.Contains(text, p) {
						continue
					}
					fresh = append(fresh, p)
				}
				if len(fresh) > 4 {
					fresh = fresh[:4]
				}
				if len(fresh) > 0 {
					head += " " + strings.Join(fresh, "；") + "。"
				}
			}
			head += " 先自己換成這個等級能用的技能／裝備，再核對。不要把不合規的階段當成已抽查，也不要對玩家說做完。"
			text = head + "\n" + text
		}
		if from := asInt(out["unmeasuredLeaving"]); from > 0 {
			head := fmt.Sprintf("離開 Lv.%d 時這個等級不在 measuredLevels。這次等級切換沒有被擋住，但 %d 不算抽查。", from, from)
			text = head + "\n" + text
		} else if extra := s.unmeasuredCurrentStageNote(); extra != "" {
			text = extra + "\n" + text
		}
	}
	if !rejectedWrite {
		if hint := requestedLevelHint(s, userMessage, s.live()); hint != "" {
			text = strings.TrimSpace(text + "\n" + hint)
		}
		if hint := campaignGearHint(s.live()); hint != "" {
			text = strings.TrimSpace(text + "\n" + hint)
		}
	}
	if out != nil && asBool(out["noop"]) {
		n := asInt(out["repeatCount"])
		head := "progress=false noop=true 這次寫入不是進度，格子沒有變。"
		if cur := asString(out["currentItem"]); cur != "" {
			head += " 目前這格是 " + cur + "。"
		}
		if n > 0 {
			head += " 同一件已重複 " + strconv.Itoa(n) + " 次，再送也不會寫入。"
		}
		head += " 目前角色等級 " + strconv.Itoa(s.live().Level) + "。這次呼叫沒有被擋住。請改其他欄或另一個底材，不要再送同一件。"
		if extra := s.parkedOffEndgameNote(); extra != "" {
			head += " " + extra
		} else if s.hasLevelingRoute() {
			head += " 1–99 路線已寫入（階段 " + joinInts(s.routeLevelList(), "／") + "）。已量測等級：" + joinInts(s.measuredLevelList(), "／") + "。"
		} else {
			head += " 1–99 路線尚未寫入。"
		}
		text = head + "\n" + text
		if h := asString(out["hint"]); h != "" {
			text = strings.TrimSpace(text + "\n" + h)
		}
	} else if out != nil && asBool(out["repeated"]) {
		if asString(out["reason"]) == "unknownBase" {
			n := asInt(out["repeatCount"])
			head := "progress=false unknownBase 底材不在資料庫，沒有寫入。"
			if cur := asString(out["currentItem"]); cur != "" {
				head += " 目前這格是 " + cur + "。"
			}
			if n > 0 {
				head += " 同一底材已重複 " + strconv.Itoa(n) + " 次，再送也不會寫入。"
			}
			head += " 這次呼叫沒有被擋住。請改用 suggestedBases 裡目前等級可穿的英文底材，不要再用戰役手套。"
			text = head + "\n" + text
		} else if asString(out["reason"]) == "unobtainableAffix" {
			n := asInt(out["repeatCount"])
			head := "progress=false unobtainableAffix 詞綴不能寫入。"
			if line := asString(out["illegalLine"]); line != "" {
				head += " 非法詞綴是「" + line + "」。"
			}
			if cur := asString(out["currentItem"]); cur != "" {
				head += " 目前這格是 " + cur + "。"
			} else if asBool(out["currentEmpty"]) {
				head += " 目前這格是空的。"
			}
			if names := legalRolledNames(out["legalRolled"]); names != "" {
				head += " 請改用 legalRolled 成品詞綴，例如 " + names + "。"
			}
			if n > 0 {
				head += " 同一條已重複 " + strconv.Itoa(n) + " 次，再送同一條也不會寫入。"
			}
			head += " 這次呼叫沒有被擋住。請改詞綴或先填 emptySlots 其他空欄、點天賦／昇華、webpob_apply 再 webpob_calc。"
			text = head + "\n" + text
		}
		if h := asString(out["hint"]); h != "" {
			text = strings.TrimSpace(text + "\n" + h)
		}
		if asString(out["note"]) != "" {
			text = strings.TrimSpace(text + "\n" + asString(out["note"]))
		}
		if name != ToolReadDesc && asString(out["reason"]) != "unknownBase" && asString(out["reason"]) != "unobtainableAffix" {
			text += "\n不要再送同一組被拒詞綴。請改成 legalRange 列出的某一層裡的單一骰值，或填 emptySlots 其他空欄、點昇華、webpob_calc。"
		}
	}
	if !rejectedWrite {
		switch name {
		case ToolReadDesc, ToolStudyBuilds, ToolResearch, ToolSetBlueprint, ToolCalc, ToolReadBuild, ToolAuditBuild, ToolBossBenchmarks:
			if work := s.inspectWorkHint(); work != "" {
				text = strings.TrimSpace(text + "\n" + work)
			}
		}
		if out != nil && toolDirtiesCalc(name) && s.calcNeedsRefresh() && !asBool(out["noop"]) {
			text = strings.TrimSpace(text + "\ncalcStale=true 這次改動後的 DPS／平均擊中／投射物還不是視窗數字。對玩家說明前先 webpob_apply 再 webpob_calc，不要引用上一次 apply 的數字。")
		}
		switch name {
		case ToolEditEquipment, ToolEditPassives, ToolEditGem, ToolNewBuild, ToolApply, ToolCalc:
			if extra := s.missingRouteWorkNote(); extra != "" {
				text = extra + "\n" + text
			}
		}
	}
	failed := callErr != nil || (out != nil && !asBool(out["ok"]))
	n := s.trackIdenticalToolFailure(name, args, failed)
	if notice := identicalFailingCallNotice(n, name, out); notice != "" {
		text = notice + "\n" + text
	}
	return text
}

const identicalFailNoticeFrom = 2

func (s *MCPSession) trackIdenticalToolFailure(name string, args map[string]any, failed bool) int {
	if s == nil {
		return 0
	}
	fp := toolCallFingerprint(name, args)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !failed {
		s.identicalFailFP = ""
		s.identicalFailCount = 0
		return 0
	}
	if fp != "" && fp == s.identicalFailFP {
		s.identicalFailCount++
	} else {
		s.identicalFailFP = fp
		s.identicalFailCount = 1
	}
	return s.identicalFailCount
}

func identicalFailingCallNotice(n int, name string, out map[string]any) string {
	if n < identicalFailNoticeFrom {
		return ""
	}
	reason := asString(out["reason"])
	if reason == "" {
		reason = asString(out["error"])
	}
	var b strings.Builder
	fmt.Fprintf(&b, "同一呼叫已連續失敗 %d 次（工具 %s", n, name)
	if reason != "" {
		fmt.Fprintf(&b, "，reason=%s", reason)
	}
	b.WriteString("），參數沒有變，結果也不會變。")
	if cands := toolResultCandidateNote(out); cands != "" {
		b.WriteString(" 這次回傳裡已有可用候選：")
		b.WriteString(cands)
		b.WriteString("。")
	}
	return b.String()
}

func toolResultCandidateNote(out map[string]any) string {
	if out == nil {
		return ""
	}
	var parts []string
	add := func(label string, v any) {
		names := asStrings(v)
		if len(names) == 0 {
			return
		}
		if len(names) > 8 {
			names = names[:8]
		}
		parts = append(parts, label+"="+strings.Join(names, "、"))
	}
	add("suggestedSupports", out["suggestedSupports"])
	add("compatibleSupports", out["compatibleSupports"])
	add("closestMatches", out["closestMatches"])
	add("suggestedBases", out["suggestedBases"])
	return strings.Join(parts, "；")
}

func schemaAssistantText(msg *schema.Message) string {
	if msg == nil {
		return ""
	}
	if strings.TrimSpace(msg.Content) != "" {
		return msg.Content
	}
	var b strings.Builder
	for _, p := range msg.AssistantGenMultiContent {
		if p.Type == schema.ChatMessagePartTypeText {
			b.WriteString(p.Text)
		}
	}
	if b.Len() > 0 {
		return b.String()
	}
	for _, p := range msg.MultiContent {
		if p.Type == schema.ChatMessagePartTypeText {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

func (s *MCPSession) playWithEinoADK(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string) mcpPlayResult {
	return s.runEinoAgent(ctx, model, settings, history, message, einoMaxIterations, false)
}

// unfinishedSpeechModel strips leaked <invoke> markup from speech-without-tools
// and retries a single Generate that truncated at max_tokens with empty
// content and no tool calls. It does not insert leftover user notes or skip
// the Agent's next real tool call.
type unfinishedSpeechModel struct {
	inner model.ToolCallingChatModel
	sess  *MCPSession
}

func wrapUnfinishedSpeech(inner model.ToolCallingChatModel, sess *MCPSession) model.ToolCallingChatModel {
	if inner == nil {
		return nil
	}
	return &unfinishedSpeechModel{inner: inner, sess: sess}
}

func (m *unfinishedSpeechModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if m == nil || m.inner == nil {
		return nil, errors.New("no AI client")
	}
	cur := input
	var last *schema.Message
	for attempt := 0; attempt <= emptyLengthRetryMax; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		genCtx := ctx
		if attempt >= 1 {
			// Perturb sampling on every empty-length retry so the model never
			// deterministically repeats the same degenerate CoT loop.
			temp := 0.7
			if attempt >= emptyLengthStepDownAttempt {
				temp = 0.75
			}
			if attempt >= emptyLengthEscapeAttempt {
				temp = 0.6
			}
			topP := 0.95
			pp := 1.5
			genCtx = ai.WithSamplingOverride(genCtx, ai.SamplingOverride{
				Temperature:     &temp,
				TopP:            &topP,
				PresencePenalty: &pp,
			})
		}
		if attempt >= emptyLengthEscapeAttempt {
			// Last-resort escape hatch: disable thinking for this single retry
			// so a stuck <think> loop emits the tool call instead of aborting.
			genCtx = ai.WithReasoningEffortOverride(genCtx, emptyLengthEscapeEffort)
		} else if attempt >= emptyLengthStepDownAttempt {
			// One-shot on this HTTP/Generate only. Do not mutate saved settings.
			genCtx = ai.WithReasoningEffortOverride(genCtx, emptyLengthStepDownEffort)
		}
		msg, err := m.inner.Generate(genCtx, cur, opts...)
		if err != nil || msg == nil {
			return msg, err
		}
		last = msg
		if len(msg.ToolCalls) > 0 {
			return msg, nil
		}
		if !isTruncatedEmptyLengthReply(msg) {
			msg = stripDegenerateSpeech(msg)
			if len(msg.ToolCalls) > 0 {
				return msg, nil
			}
			return m.stripInvokeContent(msg), nil
		}
		if attempt == emptyLengthRetryMax {
			break
		}
		// Retry from the original ADK input plus one recovery nudge.
		// Never re-feed the truncated assistant or its ReasoningContent —
		// that 100k+ dump traps the model in the same unfinished chain.
		// Do not stack earlier nudges, and do not mutate the caller's slice.
		note := emptyLengthContinueNote
		if attempt+1 >= emptyLengthEscapeAttempt {
			note = emptyLengthDirectToolNote
		}
		retry := make([]*schema.Message, 0, len(input)+1)
		retry = append(retry, input...)
		retry = append(retry, schema.UserMessage(note))
		cur = retry
	}
	last = stripDegenerateSpeech(last)
	return m.stripInvokeContent(last), nil
}

func (m *unfinishedSpeechModel) stripInvokeContent(msg *schema.Message) *schema.Message {
	if msg == nil {
		return nil
	}
	text := schemaAssistantText(msg)
	if !containsToolMarkup(text) {
		return msg
	}
	cp := *msg
	out, _ := cleanSpeak(text)
	cp.Content = out
	cp.MultiContent = nil
	return &cp
}

func (m *unfinishedSpeechModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func (m *unfinishedSpeechModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	if m == nil || m.inner == nil {
		return m, nil
	}
	inner, err := m.inner.WithTools(tools)
	if err != nil {
		return nil, err
	}
	return &unfinishedSpeechModel{inner: inner, sess: m.sess}, nil
}

func (s *MCPSession) runEinoAgent(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string, maxIter int, afterCap bool) mcpPlayResult {
	cm, err := ai.ToolCallingModel(ctx, model, settings)
	if err != nil {
		return mcpPlayResult{
			model:  true,
			titles: s.Titles(),
			calls:  s.Calls(),
			reply:  "模型呼叫失敗：" + err.Error() + "。這不是本機規則配裝，也沒有假裝模型已經判斷。",
		}
	}
	cm = wrapCompactPrompt(cm)
	cm = wrapUnfinishedSpeech(cm, s)
	if maxIter <= 0 {
		maxIter = einoMaxIterations
	}
	agent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:        "webpob",
		Description: "本機 WebPoB 配裝 Agent",
		Instruction: modelSystemPrompt,
		Model:       cm,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools:               s.adkTools(message),
				UnknownToolsHandler: s.unknownToolHandler(message),
				ExecuteSequentially: true,
			},
		},
		GenModelInput: webpobGenModelInput,
		MaxIterations: maxIter,
		Middlewares: []adk.AgentMiddleware{{
			BeforeChatModel: func(context.Context, *adk.ChatModelAgentState) error {
				s.liveRound()
				s.liveStatus("正在思考流派方向…")
				return nil
			},
		}},
	})
	if err != nil {
		return mcpPlayResult{
			model:  true,
			titles: s.Titles(),
			calls:  s.Calls(),
			reply:  "模型呼叫失敗：" + err.Error() + "。這不是本機規則配裝，也沒有假裝模型已經判斷。",
		}
	}

	in := make([]*schema.Message, 0, 8)
	if ctxJSON := s.buildContextJSON(); ctxJSON != "" {
		in = append(in, schema.SystemMessage("目前本機視窗裡的配裝（請接續這套與這段對話，不要重來）："+ctxJSON))
	}
	in = append(in, chatHistoryToSchema(history)...)
	in = append(in, schema.UserMessage(message))

	s.liveStatus("正在思考流派方向…")
	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: agent})
	iter := runner.Run(ctx, in)

	var reply string
	var lastSpoken string
	var runErr error
	sawMarkup := false
	hadFinalSpeech := false
	for {
		ev, ok := iter.Next()
		if !ok {
			break
		}
		if ev == nil {
			continue
		}
		if ev.Err != nil {
			runErr = ev.Err
			continue
		}
		if ev.Output == nil || ev.Output.MessageOutput == nil {
			continue
		}
		msg, msgErr := ev.Output.MessageOutput.GetMessage()
		if msgErr != nil || msg == nil || msg.Role != schema.Assistant {
			continue
		}
		content, marked := cleanSpeak(schemaAssistantText(msg))
		if marked {
			sawMarkup = true
		}
		if len(msg.ToolCalls) == 0 && isDegenerateLengthReply(content, messageFinishReason(msg)) {
			content = ""
		}
		if spokenText(content) != "" {
			lastSpoken = content
			if len(msg.ToolCalls) == 0 {
				reply = content
				hadFinalSpeech = true
			}
		}
	}
	playDead := ctx != nil && ctx.Err() != nil && isTimeoutErr(ctx.Err())
	if playDead {
		err := ctx.Err()
		if isTimeoutErr(runErr) {
			err = runErr
		}
		kind, part := kindFromCalls(s.Calls())
		out := mcpPlayResult{
			kind:        kind,
			part:        part,
			titles:      s.Titles(),
			calls:       s.Calls(),
			model:       true,
			err:         err,
			finalSpeech: hadFinalSpeech,
		}
		if hadFinalSpeech && spokenText(reply) != "" {
			out.reply = tradify(stripInternalFlags(scrubForbidden(reply)))
		}
		return out
	}
	singleReqTimeout := isTimeoutErr(runErr)
	if spokenText(reply) == "" && !isDegenerateLengthReply(lastSpoken, "") {
		reply = lastSpoken
	}
	reply, marked := cleanSpeak(reply)
	if marked {
		sawMarkup = true
	}
	if isDegenerateLengthReply(reply, "") {
		reply = ""
	}
	if sawMarkup && spokenText(reply) == "" && !isDegenerateLengthReply(lastSpoken, "") {
		reply = lastSpoken
	}
	reply = stripInternalFlags(scrubForbidden(reply))
	if !afterCap && ctx.Err() == nil {
		batches := 0
		for ctx.Err() == nil && (isMaxIterationsErr(runErr) || (singleReqTimeout && !hadFinalSpeech)) {
			if afterCapMaxBatches > 0 && batches >= afterCapMaxBatches {
				break
			}
			batches++
			extra := s.runEinoAgent(ctx, model, settings, history, strings.TrimSpace(message+"\n"+s.afterCapWorkNote()), afterCapMaxIterations, true)
			if spokenText(extra.reply) != "" {
				reply = extra.reply
			}
			if extra.finalSpeech {
				hadFinalSpeech = true
				runErr = extra.err
				break
			}
			runErr = extra.err
			singleReqTimeout = isTimeoutErr(runErr)
			if !isMaxIterationsErr(runErr) && !singleReqTimeout {
				if spokenText(extra.reply) != "" {
					hadFinalSpeech = true
				}
				break
			}
		}
	}
	if spokenText(reply) == "" && runErr != nil && !isMaxIterationsErr(runErr) && !singleReqTimeout {
		reply = "模型呼叫失敗：" + runErr.Error() + "。這不是本機規則配裝，也沒有假裝模型已經判斷。"
	}
	if !afterCap && ctx.Err() == nil && (runErr == nil || isMaxIterationsErr(runErr) || singleReqTimeout) {
		if !hadFinalSpeech {
			s.prepareEndgameWrapUp()
			if out := s.speakOnceAboutLiveWindow(ctx, model, settings, history, message); spokenText(out) != "" {
				reply = out
			}
		}
	}
	kind, part := kindFromCalls(s.Calls())
	out := mcpPlayResult{
		kind:        kind,
		part:        part,
		titles:      s.Titles(),
		calls:       s.Calls(),
		reply:       tradify(stripInternalFlags(scrubForbidden(reply))),
		model:       true,
		finalSpeech: hadFinalSpeech,
	}
	if isMaxIterationsErr(runErr) || isTimeoutErr(runErr) {
		out.err = runErr
	}
	return out
}

func (s *MCPSession) speakOnceAboutLiveWindow(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string) string {
	if model == nil {
		return ""
	}
	s.refreshWrapUpNotes()
	if ctx == nil {
		ctx = context.Background()
	}
	msgs := []ai.TurnMessage{{Role: "system", Content: modelSystemPrompt}}
	msgs = appendChatHistory(msgs, history)
	if strings.TrimSpace(message) != "" {
		msgs = append(msgs, ai.TurnMessage{Role: "user", Content: message})
	}
	speak := closingNoToolsSpeak + " " + wrapUpSpeakGuard + " 這是給玩家的完整配裝說明，不是「抽查完成／回終局還原」這種進度句。請用官方繁中寫機制、主技能與輔助、裝備（含藥劑／符咒的官方繁中底材名）、天賦／昇華數字，以及目前視窗最終數字與已抽查的等級。視窗數字與警告是事實，由你判斷這套是否已到天花板。不要套固定模板。不要唸內部英文欄位名。"
	if s.hasLevelingRoute() {
		speak += " 並講實際抽查過的 1–99。"
		if extra := s.missingLevel1RouteNote(); extra != "" {
			speak += " " + extra
		}
	} else {
		speak += " 1–99 路線尚未寫入。對玩家說明用目前視窗這一套，不要唸內部欄位名。"
	}
	parked, _, _ := s.parkedOffEndgame()
	if extra := s.parkedOffEndgameNote(); extra != "" {
		speak += " " + extra
	}
	if note := s.closingWindowSpeakNote(); note != "" {
		speak += " " + note
	}
	if s.calcNeedsRefresh() || parked {
		speak += " 對話裡更早一次終局 apply 不是目前視窗。不要報那次 DPS／抗性／裝備。對玩家說明用目前視窗最終數字。"
	}
	msgs = append(msgs, ai.TurnMessage{Role: "user", Content: speak})
	shortSpeak := closingNoToolsSpeak + " " + wrapUpSpeakGuard + " 請用官方繁中對玩家說明目前本機視窗最後一次寫入後這一套。裝備名稱用物品視窗標籤，天賦／昇華用已配置數字。不要套固定模板。不要唸內部英文欄位名。"
	if note := s.closingWindowSpeakNote(); note != "" {
		shortSpeak += " " + note
	}
	short := []ai.TurnMessage{
		{Role: "system", Content: modelSystemPrompt},
		{Role: "user", Content: shortSpeak},
	}
	attempts := [][]ai.TurnMessage{msgs, short}
	for i := 0; i < speakOnceMaxAttempts; i++ {
		ask := msgs
		if i < len(attempts) {
			ask = attempts[i]
		}
		callCtx := ctx
		var cancel context.CancelFunc
		if _, hasDeadline := callCtx.Deadline(); !hasDeadline && speakOnceTurnTimeout > 0 {
			callCtx, cancel = context.WithTimeout(callCtx, speakOnceTurnTimeout)
		}
		turn, err := model.ChatTurn(callCtx, settings, ask, nil)
		if cancel != nil {
			cancel()
		}
		if blankModelTurn(err) {
			continue
		}
		if err != nil {
			if isTransientModelErr(err) && ctx.Err() == nil {
				continue
			}
			return ""
		}
		if len(turn.ToolCalls) > 0 && strings.TrimSpace(turn.Content) == "" {
			continue
		}
		out, _ := cleanSpeak(turn.Content)
		out = scrubForbidden(out)
		if containsToolMarkup(out) {
			continue
		}
		if isDegenerateLengthReply(out, turn.FinishReason) {
			continue
		}
		if spokenText(out) != "" {
			return tradify(out)
		}
	}
	return ""
}

func (s *MCPSession) unknownToolHandler(message string) func(ctx context.Context, name, input string) (string, error) {
	tools := s.adkTools(message)
	available := make([]string, 0, len(tools))
	for _, t := range tools {
		if t == nil {
			continue
		}
		info, err := t.Info(context.Background())
		if err == nil && info != nil && strings.TrimSpace(info.Name) != "" {
			available = append(available, info.Name)
		}
	}
	return func(_ context.Context, name, _ string) (string, error) {
		req := strings.TrimSpace(name)
		suggested := suggestClosestTool(req, available)
		hint := fmt.Sprintf("工具名稱「%s」不存在，本機 WebPoB 工具都以 webpob_ 開頭。", req)
		if suggested != "" {
			hint = fmt.Sprintf("工具名稱「%s」不存在，本機 WebPoB 工具都以 webpob_ 開頭；你大概想呼叫「%s」。請改用正確工具名稱重試，不需要重頭來過。", req, suggested)
		}
		out := map[string]any{
			"ok":             false,
			"error":          "unknown tool: " + req,
			"requestedTool":  req,
			"availableTools": available,
			"hint":           hint,
		}
		if suggested != "" {
			out["suggestedTool"] = suggested
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":"unknown tool: %s","suggestedTool":%q}`, req, suggested), nil
		}
		return string(raw), nil
	}
}

func suggestClosestTool(name string, available []string) string {
	req := strings.ToLower(strings.TrimSpace(name))
	if req == "" || len(available) == 0 {
		return ""
	}
	prefixed := "webpob_" + strings.TrimPrefix(req, "webpob_")
	for _, cand := range available {
		if strings.ToLower(cand) == prefixed {
			return cand
		}
	}
	reqBare := strings.TrimPrefix(req, "webpob_")
	best := ""
	bestDist := 999
	for _, cand := range available {
		cl := strings.ToLower(cand)
		cbare := strings.TrimPrefix(cl, "webpob_")
		if cbare == reqBare {
			return cand
		}
		if strings.Contains(cbare, reqBare) || strings.Contains(reqBare, cbare) {
			d := len(cbare) - len(reqBare)
			if d < 0 {
				d = -d
			}
			if d < bestDist {
				bestDist = d
				best = cand
			}
			continue
		}
		d := toolEditDistance(reqBare, cbare)
		if d < bestDist {
			bestDist = d
			best = cand
		}
	}
	if best != "" && bestDist <= 6 {
		return best
	}
	return ""
}

func toolEditDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	na, nb := len(ra), len(rb)
	if na == 0 {
		return nb
	}
	if nb == 0 {
		return na
	}
	prev := make([]int, nb+1)
	curr := make([]int, nb+1)
	for j := 0; j <= nb; j++ {
		prev[j] = j
	}
	for i := 1; i <= na; i++ {
		curr[0] = i
		for j := 1; j <= nb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	return prev[nb]
}
