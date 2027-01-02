package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
)

type reasoningEffortOverrideKey struct{}

// WithReasoningEffortOverride sets reasoning_effort on this request's HTTP
// body only. It does not mutate saved Settings or later turns.
func WithReasoningEffortOverride(ctx context.Context, effort string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	effort = strings.TrimSpace(effort)
	if effort == "" {
		return ctx
	}
	return context.WithValue(ctx, reasoningEffortOverrideKey{}, effort)
}

// ReasoningEffortOverride is the one-shot effort from ctx, or empty.
func ReasoningEffortOverride(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	s, _ := ctx.Value(reasoningEffortOverrideKey{}).(string)
	return strings.TrimSpace(s)
}

type samplingOverrideKey struct{}

// SamplingOverride sets per-request OpenAI-compatible sampling fields on this
// HTTP request body only. It does not mutate saved Settings or later turns.
type SamplingOverride struct {
	Temperature     *float64
	TopP            *float64
	PresencePenalty *float64
}

// WithSamplingOverride attaches a one-shot SamplingOverride to ctx.
func WithSamplingOverride(ctx context.Context, s SamplingOverride) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if s.Temperature == nil && s.TopP == nil && s.PresencePenalty == nil {
		return ctx
	}
	cp := SamplingOverride{}
	if s.Temperature != nil {
		v := *s.Temperature
		cp.Temperature = &v
	}
	if s.TopP != nil {
		v := *s.TopP
		cp.TopP = &v
	}
	if s.PresencePenalty != nil {
		v := *s.PresencePenalty
		cp.PresencePenalty = &v
	}
	return context.WithValue(ctx, samplingOverrideKey{}, cp)
}

// SamplingOverrideFrom returns the one-shot SamplingOverride from ctx, if any.
func SamplingOverrideFrom(ctx context.Context) (SamplingOverride, bool) {
	if ctx == nil {
		return SamplingOverride{}, false
	}
	s, ok := ctx.Value(samplingOverrideKey{}).(SamplingOverride)
	return s, ok
}

func isQwenThinkingModel(model, effort string) bool {
	if !strings.Contains(strings.ToLower(strings.TrimSpace(model)), "qwen") {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(effort)) {
	case "", "none", "minimal":
		return false
	default:
		return true
	}
}

// extraStore keeps Gemini-style tool_calls[].extra_content across Eino's
// OpenAI-compatible client, which does not round-trip that field itself.
type extraStore struct {
	mu   sync.Mutex
	byID map[string]json.RawMessage
}

func newExtraStore() *extraStore {
	return &extraStore{byID: map[string]json.RawMessage{}}
}

func (s *extraStore) put(id string, raw json.RawMessage) {
	id = strings.TrimSpace(id)
	raw = bytes.TrimSpace(raw)
	if s == nil || id == "" || len(raw) == 0 || string(raw) == "null" {
		return
	}
	s.mu.Lock()
	if s.byID == nil {
		s.byID = map[string]json.RawMessage{}
	}
	s.byID[id] = append(json.RawMessage(nil), raw...)
	s.mu.Unlock()
}

func (s *extraStore) get(id string) json.RawMessage {
	id = strings.TrimSpace(id)
	if s == nil || id == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if raw, ok := s.byID[id]; ok {
		return append(json.RawMessage(nil), raw...)
	}
	return nil
}

// einoTransport is the HTTP stack Eino model components use: system proxy,
// empty-Authorization stripping for Ollama, extra_content echo, and flattening
// of array message content into a string so OpenAI-compatible replies stay readable.
type einoTransport struct {
	base            http.RoundTripper
	stripAuth       bool
	extra           *extraStore
	reasoningEffort string
}

type injectOutgoingOpts struct {
	flattenContentArrays bool
	reasoningEffort      string
	sampling             *SamplingOverride
}

func (t *einoTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t == nil {
		return http.DefaultTransport.RoundTrip(req)
	}
	if t.stripAuth && strings.TrimSpace(req.Header.Get("Authorization")) == "Bearer" {
		req.Header.Del("Authorization")
	}
	if t.stripAuth {
		if v := strings.TrimSpace(req.Header.Get("Authorization")); v == "Bearer " || v == "Bearer" {
			req.Header.Del("Authorization")
		}
	}
	if req.Body != nil && req.GetBody == nil {
		raw, err := io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err == nil {
			raw = injectOutgoingJSON(raw, t.extra, outgoingOptsFor(req, t.reasoningEffort))
			req.Body = io.NopCloser(bytes.NewReader(raw))
			req.ContentLength = int64(len(raw))
			req.GetBody = func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(raw)), nil
			}
		}
	} else if req.GetBody != nil {
		rc, err := req.GetBody()
		if err == nil && rc != nil {
			raw, _ := io.ReadAll(rc)
			_ = rc.Close()
			raw = injectOutgoingJSON(raw, t.extra, outgoingOptsFor(req, t.reasoningEffort))
			req.Body = io.NopCloser(bytes.NewReader(raw))
			req.ContentLength = int64(len(raw))
			req.GetBody = func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(raw)), nil
			}
		}
	}

	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	resp, err := base.RoundTrip(req)
	if err != nil || resp == nil || resp.Body == nil {
		return resp, err
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	_ = resp.Body.Close()
	if readErr != nil {
		return resp, readErr
	}
	if !isAnthropicMessagesRequest(req) {
		body = captureExtraAndFlattenContent(body, t.extra)
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	return resp, nil
}

func isAnthropicMessagesRequest(req *http.Request) bool {
	if req == nil {
		return false
	}
	if strings.TrimSpace(req.Header.Get("anthropic-version")) != "" {
		return true
	}
	path := ""
	if req.URL != nil {
		path = req.URL.Path
	}
	if strings.Contains(path, "/messages") {
		return true
	}
	if strings.TrimSpace(req.Header.Get("x-api-key")) != "" && strings.Contains(path, "messages") {
		return true
	}
	return false
}

func outgoingOptsFor(req *http.Request, effort string) injectOutgoingOpts {
	if isAnthropicMessagesRequest(req) {
		return injectOutgoingOpts{flattenContentArrays: false}
	}
	var sampling *SamplingOverride
	if req != nil {
		if over := ReasoningEffortOverride(req.Context()); over != "" {
			effort = over
		}
		if s, ok := SamplingOverrideFrom(req.Context()); ok {
			sampling = &s
		}
	}
	return injectOutgoingOpts{
		flattenContentArrays: true,
		reasoningEffort:      strings.TrimSpace(effort),
		sampling:             sampling,
	}
}

func injectExtraContent(raw []byte, store *extraStore) []byte {
	return injectOutgoingJSON(raw, store, injectOutgoingOpts{flattenContentArrays: true})
}

func injectOutgoingJSON(raw []byte, store *extraStore, opts injectOutgoingOpts) []byte {
	if len(bytes.TrimSpace(raw)) == 0 || raw[0] != '{' {
		return raw
	}
	var root map[string]any
	if json.Unmarshal(raw, &root) != nil {
		return raw
	}
	msgs, _ := root["messages"].([]any)
	changed := false
	for _, item := range msgs {
		m, _ := item.(map[string]any)
		if m == nil {
			continue
		}
		if opts.flattenContentArrays {
			if coerceMessageContent(m) {
				changed = true
			}
		}
		calls, _ := m["tool_calls"].([]any)
		for _, c := range calls {
			tc, _ := c.(map[string]any)
			if tc == nil {
				continue
			}
			if opts.flattenContentArrays {
				if coerceToolCallArguments(tc) {
					changed = true
				}
			}
			if !opts.flattenContentArrays {
				continue
			}
			id, _ := tc["id"].(string)
			if extra := store.get(id); len(extra) > 0 {
				var v any
				if json.Unmarshal(extra, &v) == nil {
					tc["extra_content"] = v
					changed = true
				}
			}
		}
	}
	if opts.flattenContentArrays {
		if _, ok := root["messages"]; ok {
			effort := strings.TrimSpace(opts.reasoningEffort)
			if effort != "" {
				if cur, _ := root["reasoning_effort"].(string); cur != effort {
					root["reasoning_effort"] = effort
					changed = true
				}
			}
			// Qwen thinking models degenerate into 32k-token CoT repetition
			// loops at low temperature (0.3) without presence_penalty.
			modelName, _ := root["model"].(string)
			if isQwenThinkingModel(modelName, effort) {
				if curTemp, ok := root["temperature"].(float64); !ok || curTemp <= 0.4 {
					root["temperature"] = 0.6
					changed = true
				}
				if _, ok := root["top_p"]; !ok {
					root["top_p"] = 0.95
					changed = true
				}
				if _, ok := root["presence_penalty"]; !ok {
					root["presence_penalty"] = 1.5
					changed = true
				}
			}
			if opts.sampling != nil {
				if opts.sampling.Temperature != nil {
					root["temperature"] = *opts.sampling.Temperature
					changed = true
				}
				if opts.sampling.TopP != nil {
					root["top_p"] = *opts.sampling.TopP
					changed = true
				}
				if opts.sampling.PresencePenalty != nil {
					root["presence_penalty"] = *opts.sampling.PresencePenalty
					changed = true
				}
			}
		}
	}
	if !changed {
		return raw
	}
	out, err := json.Marshal(root)
	if err != nil {
		return raw
	}
	return out
}

func captureExtraAndFlattenContent(raw []byte, store *extraStore) []byte {
	trim := bytes.TrimSpace(raw)
	if len(trim) == 0 || trim[0] != '{' {
		return raw
	}
	var root map[string]any
	if json.Unmarshal(raw, &root) != nil {
		return raw
	}
	changed := false
	if id, _ := root["id"].(string); strings.TrimSpace(id) == "" {
		root["id"] = "chatcmpl-local"
		changed = true
	}
	if _, ok := root["object"].(string); !ok {
		root["object"] = "chat.completion"
		changed = true
	}
	if _, ok := root["created"]; !ok {
		root["created"] = int64(1)
		changed = true
	}
	choices, _ := root["choices"].([]any)
	for _, item := range choices {
		ch, _ := item.(map[string]any)
		if ch == nil {
			continue
		}
		msg, _ := ch["message"].(map[string]any)
		if msg == nil {
			continue
		}
		if coerceMessageContent(msg) {
			changed = true
		}
		if role, _ := msg["role"].(string); strings.TrimSpace(role) == "" {
			msg["role"] = "assistant"
			changed = true
		}
		calls, _ := msg["tool_calls"].([]any)
		for _, c := range calls {
			tc, _ := c.(map[string]any)
			if tc == nil {
				continue
			}
			if coerceToolCallArguments(tc) {
				changed = true
			}
			id, _ := tc["id"].(string)
			if extra, ok := tc["extra_content"]; ok && extra != nil {
				if rawExtra, err := json.Marshal(extra); err == nil {
					store.put(id, rawExtra)
				}
			}
		}
	}
	if !changed {
		return raw
	}
	out, err := json.Marshal(root)
	if err != nil {
		return raw
	}
	return out
}

func coerceMessageContent(m map[string]any) bool {
	if m == nil {
		return false
	}
	switch v := m["content"].(type) {
	case string:
		return false
	case nil:
		m["content"] = ""
		return true
	case []any:
		var b strings.Builder
		for _, p := range v {
			switch part := p.(type) {
			case string:
				b.WriteString(part)
			case map[string]any:
				if t, ok := part["text"].(string); ok {
					b.WriteString(t)
				}
			}
		}
		m["content"] = b.String()
		return true
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			m["content"] = ""
			return true
		}
		m["content"] = string(raw)
		return true
	}
}

func coerceToolCallArguments(tc map[string]any) bool {
	if tc == nil {
		return false
	}
	fn, _ := tc["function"].(map[string]any)
	if fn == nil {
		return false
	}
	switch args := fn["arguments"].(type) {
	case string:
		return false
	case nil:
		fn["arguments"] = "{}"
		return true
	default:
		raw, err := json.Marshal(args)
		if err != nil {
			fn["arguments"] = "{}"
			return true
		}
		fn["arguments"] = string(raw)
		return true
	}
}
