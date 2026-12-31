package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino-ext/components/model/ark"
	"github.com/cloudwego/eino-ext/components/model/arkbot"
	"github.com/cloudwego/eino-ext/components/model/claude"
	"github.com/cloudwego/eino-ext/components/model/deepseek"
	einoopenai "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino-ext/components/model/qianfan"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"

	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/meta"
)

var qianfanMu sync.Mutex

type modelCallOpts struct {
	maxTokens   int
	temperature float32
}

func (c *Client) httpForEino(s Settings) *http.Client {
	base := c.HTTPClient
	if base == nil {
		base = &http.Client{
			Timeout:   ChatTurnTimeout,
			Transport: meta.NewSystemProxyTransport(10 * time.Second),
		}
	}
	rt := base.Transport
	if rt == nil {
		rt = http.DefaultTransport
	}
	if c.extra == nil {
		c.extra = newExtraStore()
	}
	timeout := ChatTurnTimeout
	if base.Timeout > 0 && base.Timeout != RequestTimeout {
		timeout = base.Timeout
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &einoTransport{
			base:            rt,
			stripAuth:       strings.TrimSpace(s.APIKey) == "",
			extra:           c.extra,
			reasoningEffort: config.NormalizeReasoningEffort(s.ReasoningEffort),
		},
	}
}

func ptrInt(v int) *int {
	if v <= 0 {
		return nil
	}
	return &v
}

func ptrF32(v float32) *float32 {
	return &v
}

// NewChatModel builds an Eino ToolCallingChatModel for the configured provider.
func (c *Client) NewChatModel(ctx context.Context, s Settings, call modelCallOpts) (model.ToolCallingChatModel, error) {
	if c == nil {
		return nil, fmt.Errorf("no AI client")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateSettings(s); err != nil {
		return nil, err
	}
	maxTok := call.maxTokens
	if maxTok <= 0 {
		maxTok = 4096
	}
	temp := call.temperature
	hc := c.httpForEino(s)
	prov := strings.ToLower(strings.TrimSpace(s.Provider))
	switch prov {
	case "deepseek":
		cfg := &deepseek.ChatModelConfig{
			APIKey:      s.APIKey,
			Model:       s.Model,
			BaseURL:     strings.TrimSpace(s.BaseURL),
			HTTPClient:  hc,
			Timeout:     ChatTurnTimeout,
			MaxTokens:   maxTok,
			Temperature: temp,
		}
		return deepseek.NewChatModel(ctx, cfg)
	case "claude":
		var base *string
		if u := strings.TrimSpace(s.BaseURL); u != "" {
			base = &u
		}
		return claude.NewChatModel(ctx, &claude.Config{
			APIKey:      s.APIKey,
			Model:       s.Model,
			BaseURL:     base,
			MaxTokens:   maxTok,
			Temperature: ptrF32(temp),
			HTTPClient:  hc,
		})
	case "claude-bedrock":
		return claude.NewChatModel(ctx, &claude.Config{
			ByBedrock:       true,
			AccessKey:       s.AccessKey,
			SecretAccessKey: s.SecretKey,
			SessionToken:    s.SessionToken,
			Region:          firstNonEmpty(s.Region, "us-west-2"),
			Model:           s.Model,
			MaxTokens:       maxTok,
			Temperature:     ptrF32(temp),
			HTTPClient:      hc,
		})
	case "claude-vertex":
		return claude.NewChatModel(ctx, &claude.Config{
			ByVertex:                 true,
			VertexProjectID:          s.VertexProject,
			VertexRegion:             firstNonEmpty(s.VertexRegion, "us-east5"),
			VertexServiceAccountJSON: []byte(s.VertexJSON),
			Model:                    s.Model,
			MaxTokens:                maxTok,
			Temperature:              ptrF32(temp),
			HTTPClient:               hc,
		})
	case "azure":
		return einoopenai.NewChatModel(ctx, &einoopenai.ChatModelConfig{
			ByAzure:     true,
			APIKey:      s.APIKey,
			BaseURL:     strings.TrimRight(strings.TrimSpace(s.BaseURL), "/"),
			APIVersion:  firstNonEmpty(s.APIVersion, "2024-06-01"),
			Model:       s.Model,
			HTTPClient:  hc,
			Timeout:     ChatTurnTimeout,
			MaxTokens:   ptrInt(maxTok),
			Temperature: ptrF32(temp),
		})
	case "ark":
		return ark.NewChatModel(ctx, &ark.ChatModelConfig{
			APIKey:      s.APIKey,
			AccessKey:   s.AccessKey,
			SecretKey:   s.SecretKey,
			BaseURL:     strings.TrimSpace(s.BaseURL),
			Region:      firstNonEmpty(s.Region, "cn-beijing"),
			Model:       s.Model,
			HTTPClient:  hc,
			MaxTokens:   ptrInt(maxTok),
			Temperature: ptrF32(temp),
		})
	case "arkbot":
		return arkbot.NewChatModel(ctx, &arkbot.Config{
			APIKey:      s.APIKey,
			AccessKey:   s.AccessKey,
			SecretKey:   s.SecretKey,
			BaseURL:     strings.TrimSpace(s.BaseURL),
			Region:      firstNonEmpty(s.Region, "cn-beijing"),
			Model:       s.Model,
			HTTPClient:  hc,
			MaxTokens:   ptrInt(maxTok),
			Temperature: ptrF32(temp),
		})
	case "qianfan":
		qianfanMu.Lock()
		cfg := qianfan.GetQianfanSingletonConfig()
		cfg.AccessKey = s.AccessKey
		cfg.SecretKey = s.SecretKey
		m, err := qianfan.NewChatModel(ctx, &qianfan.ChatModelConfig{
			Model:               s.Model,
			Temperature:         ptrF32(temp),
			MaxCompletionTokens: ptrInt(maxTok),
		})
		qianfanMu.Unlock()
		return m, err
	default:
		// openai, xai, gemini, qwen, glm, openrouter, ollama, custom
		base := strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
		return einoopenai.NewChatModel(ctx, &einoopenai.ChatModelConfig{
			APIKey:      s.APIKey,
			BaseURL:     base,
			Model:       s.Model,
			HTTPClient:  hc,
			Timeout:     ChatTurnTimeout,
			MaxTokens:   ptrInt(maxTok),
			Temperature: ptrF32(temp),
		})
	}
}

// ToolCallingModel returns an Eino ToolCallingChatModel for ADK.
// A live *Client uses the official provider component; other ChatModel
// implementations (scripted tests) are wrapped so Eino still owns ReAct.
func ToolCallingModel(ctx context.Context, inner ChatModel, s Settings) (model.ToolCallingChatModel, error) {
	if c, ok := inner.(*Client); ok && c != nil {
		return c.NewChatModel(ctx, s, modelCallOpts{maxTokens: ChatTurnTokenBudget(s), temperature: 0.3})
	}
	if inner == nil {
		return nil, fmt.Errorf("no AI client")
	}
	return NewChatTurnAdapter(inner, s), nil
}

// ToolInfo builds an Eino ToolInfo from a ToolDef.
func ToolInfo(t ToolDef) *schema.ToolInfo {
	return &schema.ToolInfo{
		Name:        t.Name,
		Desc:        t.Description,
		ParamsOneOf: schema.NewParamsOneOfByJSONSchema(jsonSchemaFromMap(t.Parameters)),
	}
}

func jsonSchemaFromMap(m map[string]any) *jsonschema.Schema {
	if m == nil {
		return &jsonschema.Schema{Type: "object"}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return &jsonschema.Schema{Type: "object"}
	}
	s := &jsonschema.Schema{}
	if json.Unmarshal(raw, s) != nil {
		return &jsonschema.Schema{Type: "object"}
	}
	return s
}
