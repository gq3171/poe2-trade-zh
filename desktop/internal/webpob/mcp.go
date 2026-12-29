package webpob

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"poe2-price-checker/internal/version"
)

// MCPProtocol is the JSON-RPC protocol version this WebPoB scaffold speaks.
const MCPProtocol = "2024-11-05"

// MCP operations are separate actions, like browser ops: refresh the current
// page, open a new page, or act on the page that is already open. They are
// not one bundled Agent procedure. A new build is not a modification.
const (
	OpRefresh = "refresh"  // reload / reread the current build; do not replace it
	OpNewPage = "new_page" // create a new build (「我想做一套炸裂的bd」)
	OpLocal   = "local"    // one change on the current build (指哪打哪)
	OpInspect = "inspect"  // read a description or local calc; no edit
)

const (
	ToolReadBuild     = "webpob_read_build"
	ToolRefreshBuild  = "webpob_refresh_build"
	ToolNewBuild      = "webpob_new_build"
	ToolEditPassives  = "webpob_edit_passives"
	ToolEditSkill     = "webpob_edit_skill"
	ToolEditSupport   = "webpob_edit_support"
	ToolEditEquipment = "webpob_edit_equipment"
	ToolEditClass     = "webpob_edit_class"
	ToolReadDesc      = "webpob_read_description"
	ToolJudgePair     = "webpob_judge_pair"
	ToolCalc          = "webpob_calc"
	ToolApply         = "webpob_apply"
)

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type mcpToolCall struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// MCPSession is one model's working copy of the local WebPoB build.
type MCPSession struct {
	mu     sync.Mutex
	hub    *Hub
	snap   Snapshot
	goal   Goal
	users  []string
	calls  []string
	titles []string
}

func (h *Hub) ensureMCP() *MCPSession {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.mcp == nil {
		h.mcp = &MCPSession{hub: h, snap: BlankStart()}
		if h.lastSnap.ClassName != "" {
			h.mcp.snap = cloneSnap(h.lastSnap)
		}
	}
	return h.mcp
}

func (h *Hub) resetMCP() {
	h.mcp = nil
}

// HandleMCP answers one MCP JSON-RPC body. Notifications (no id) yield nil.
func (h *Hub) HandleMCP(raw []byte) []byte {
	return h.ensureMCP().handleRPC(raw)
}

// MCPTools is the catalog a model can call against local WebPoB.
// Each entry is one operation (browser-like), not a bundled Agent walk.
func MCPTools() []map[string]any {
	obj := func(name, kind, desc string, props map[string]any) map[string]any {
		if props == nil {
			props = map[string]any{}
		}
		return map[string]any{
			"name":        name,
			"kind":        kind,
			"description": desc,
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": props,
			},
		}
	}
	return []map[string]any{
		obj(ToolRefreshBuild, OpRefresh, "Refresh: reload the current local WebPoB build. Like refreshing a browser page. Does not create a new BD and does not replace the current one.", nil),
		obj(ToolReadBuild, OpRefresh, "Reread the current build (class, skills, supports, tree, equipment). Like looking at the open page. Does not replace it. Same family as refresh, not new-page.", nil),
		obj(ToolNewBuild, OpNewPage, "New page: create a new complete BD you chose. Use for 「我想做一套炸裂的bd」. You must pass class and skill (and optionally ascendancy, supports, nodes, equipment). Do not send only player speech. Missing fields return an error so you can choose. This is a new build, not a local modification.", map[string]any{
			"class":      map[string]any{"type": "string", "description": "Class you chose, e.g. Monk or 僧侶."},
			"ascendancy": map[string]any{"type": "string", "description": "Ascendancy you chose, e.g. Invoker."},
			"skill":      map[string]any{"type": "string", "description": "Main skill id or official name you chose."},
			"supports":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"nodes":      map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
			"equipment":  map[string]any{"type": "array", "description": "Items you chose: {slot, base, name, lines}."},
			"request":    map[string]any{"type": "string", "description": "Optional player speech for notes. Not a recipe."},
		}),
		obj(ToolEditPassives, OpLocal, "Local operation: change only the passive tree to the nodes you pass. Use for 「天赋加点有点不对」 (指哪打哪). You must pass nodes. Omitting nodes returns an error. Skills, supports, equipment, and class stay.", map[string]any{
			"nodes": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
		}),
		obj(ToolEditSkill, OpLocal, "Local operation: change only the main skill to the skill you pass. You must pass skill. Omitting it returns an error.", map[string]any{
			"skill": map[string]any{"type": "string", "description": "Skill id or official name you chose."},
		}),
		obj(ToolEditSupport, OpLocal, "Local operation: change only supports on the current main skill group. You must pass support. Omitting it returns an error.", map[string]any{
			"support": map[string]any{"type": "string"},
			"remove":  map[string]any{"type": "boolean"},
		}),
		obj(ToolEditEquipment, OpLocal, "Local operation: put the item you named into one slot. You must pass the item (slot plus base/name/lines). Slot alone returns an error.", map[string]any{
			"slot":  map[string]any{"type": "string"},
			"base":  map[string]any{"type": "string"},
			"name":  map[string]any{"type": "string"},
			"lines": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"item":  map[string]any{"type": "string", "description": "Full item paste if you prefer one block."},
		}),
		obj(ToolEditClass, OpNewPage, "New page for class/ascendancy identity you pass. You must pass class. Omitting it returns an error. Resets the tree. Not a local tree modification.", map[string]any{
			"class":      map[string]any{"type": "string"},
			"ascendancy": map[string]any{"type": "string"},
		}),
		obj(ToolReadDesc, OpInspect, "Inspect: read a skill, support, item, passive, ascendancy, or rune description. Does not edit the build.", map[string]any{
			"query": map[string]any{"type": "string"},
			"kind":  map[string]any{"type": "string"},
		}),
		obj(ToolJudgePair, OpInspect, "Inspect: judge whether two descriptions interact. Does not edit the build.", map[string]any{
			"left":  map[string]any{"type": "string"},
			"right": map[string]any{"type": "string"},
		}),
		obj(ToolCalc, OpInspect, "Inspect: read the last local WebPoB calculation when the window has reported one. Does not edit the build.", nil),
		obj(ToolApply, OpLocal, "Show the current session build in the local WebPoB window as one finished XML snapshot. Transport is a full XML; that is not a global redo.", nil),
	}
}

func (s *MCPSession) handleRPC(raw []byte) []byte {
	raw = bytesTrimSpace(raw)
	if len(raw) == 0 {
		return marshalRPC(jsonRPCResponse{
			JSONRPC: "2.0",
			Error:   &jsonRPCError{Code: -32700, Message: "parse error"},
		})
	}
	var req jsonRPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return marshalRPC(jsonRPCResponse{
			JSONRPC: "2.0",
			Error:   &jsonRPCError{Code: -32700, Message: "parse error"},
		})
	}
	if strings.TrimSpace(req.JSONRPC) == "" {
		req.JSONRPC = "2.0"
	}
	notify := len(bytesTrimSpace(req.ID)) == 0 || string(req.ID) == "null"
	result, rpcErr := s.dispatchMethod(req.Method, req.Params)
	if notify {
		return nil
	}
	resp := jsonRPCResponse{JSONRPC: "2.0", ID: req.ID}
	if rpcErr != nil {
		resp.Error = rpcErr
	} else {
		resp.Result = result
	}
	return marshalRPC(resp)
}

func (s *MCPSession) dispatchMethod(method string, params json.RawMessage) (any, *jsonRPCError) {
	switch strings.TrimSpace(method) {
	case "initialize":
		return map[string]any{
			"protocolVersion": MCPProtocol,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{
				"name":    "exile-valuer-webpob",
				"version": version.AppVersion,
			},
		}, nil
	case "notifications/initialized", "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": MCPTools()}, nil
	case "tools/call":
		var call mcpToolCall
		if len(bytesTrimSpace(params)) > 0 {
			if err := json.Unmarshal(params, &call); err != nil {
				return nil, &jsonRPCError{Code: -32602, Message: "invalid params"}
			}
		}
		out, err := s.Call(call.Name, call.Arguments)
		if err != nil {
			return map[string]any{
				"content": []map[string]any{{"type": "text", "text": err.Error()}},
				"isError": true,
			}, nil
		}
		text, _ := json.Marshal(out)
		return map[string]any{
			"content":           []map[string]any{{"type": "text", "text": string(text)}},
			"structuredContent": out,
			"isError":           false,
		}, nil
	default:
		return nil, &jsonRPCError{Code: -32601, Message: "method not found: " + method}
	}
}

// Call runs one MCP tool and records the name for the chat transcript.
func (s *MCPSession) Call(name string, args map[string]any) (map[string]any, error) {
	if s == nil {
		return nil, fmt.Errorf("no MCP session")
	}
	if args == nil {
		args = map[string]any{}
	}
	s.mu.Lock()
	s.calls = append(s.calls, name)
	s.mu.Unlock()
	out, err := s.dispatchTool(name, args)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{}
	}
	out["tool"] = name
	return out, nil
}

func (s *MCPSession) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

func marshalRPC(resp jsonRPCResponse) []byte {
	b, err := json.Marshal(resp)
	if err != nil {
		return []byte(`{"jsonrpc":"2.0","error":{"code":-32603,"message":"internal error"}}`)
	}
	return b
}

func bytesTrimSpace(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

func asString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case json.Number:
		return t.String()
	case fmt.Stringer:
		return t.String()
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func asBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true" || t == "1"
	default:
		return false
	}
}

func asInt(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	case string:
		n := 0
		for _, c := range t {
			if c < '0' || c > '9' {
				return 0
			}
			n = n*10 + int(c-'0')
		}
		return n
	default:
		return 0
	}
}

func asInts(v any) []int {
	switch t := v.(type) {
	case []int:
		return append([]int(nil), t...)
	case []any:
		out := make([]int, 0, len(t))
		for _, x := range t {
			if n := asInt(x); n != 0 || fmt.Sprint(x) == "0" {
				out = append(out, n)
			}
		}
		return out
	case []float64:
		out := make([]int, 0, len(t))
		for _, x := range t {
			out = append(out, int(x))
		}
		return out
	default:
		return nil
	}
}

func asStrings(v any) []string {
	switch t := v.(type) {
	case nil:
		return nil
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return nil
		}
		return []string{s}
	case []string:
		out := make([]string, 0, len(t))
		for _, s := range t {
			s = strings.TrimSpace(s)
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			s := strings.TrimSpace(asString(x))
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		s := strings.TrimSpace(asString(t))
		if s == "" {
			return nil
		}
		return []string{s}
	}
}

func compactBuild(s Snapshot) map[string]any {
	skills := make([]string, 0)
	supports := make([]string, 0)
	for _, grp := range s.Skills {
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				supports = append(supports, g.SkillID)
			} else {
				skills = append(skills, g.SkillID)
			}
		}
	}
	items := make([]string, 0, len(s.Items))
	for _, it := range s.Items {
		label := it.Slot
		if len(it.Lines) >= 2 && strings.TrimSpace(it.Lines[1]) != "" {
			label = it.Slot + ":" + it.Lines[1]
		} else if len(it.Lines) >= 3 {
			label = it.Slot + ":" + it.Lines[2]
		}
		items = append(items, label)
	}
	return map[string]any{
		"class":      s.ClassName,
		"ascendancy": s.Ascendancy,
		"level":      s.Level,
		"skills":     skills,
		"supports":   supports,
		"nodes":      append([]int(nil), s.Nodes...),
		"items":      items,
		"xml":        RenderXML(s),
	}
}

func forbiddenName(s string) bool {
	return strings.Contains(s, "藏身处战神") || strings.Contains(s, "藏身處戰神") || strings.Contains(s, "Hideout Warrior")
}

func scrubForbidden(s string) string {
	if !forbiddenName(s) {
		return s
	}
	s = strings.ReplaceAll(s, "藏身处战神", "")
	s = strings.ReplaceAll(s, "藏身處戰神", "")
	s = strings.ReplaceAll(s, "Hideout Warrior", "")
	return s
}
