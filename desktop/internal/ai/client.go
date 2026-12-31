package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/meta"
)

const RequestTimeout = 35 * time.Second

// ChatTurnTimeout is the HTTP client deadline for one Eino Generate used by
// WebPoB ReAct. A 96k-token intranet call can exceed RequestTimeout; that
// must not abort the whole build. Price-checker calls still use
// RequestTimeout via generateTurn when the caller did not set a deadline.
const ChatTurnTimeout = 3 * time.Minute

// Settings holds the effective LLM connection parameters for a single call.
type Settings struct {
	Provider        string `json:"provider"`
	BaseURL         string `json:"baseURL"`
	APIKey          string `json:"apiKey"`
	Model           string `json:"model"`
	AccessKey       string `json:"accessKey,omitempty"`
	SecretKey       string `json:"secretKey,omitempty"`
	SessionToken    string `json:"sessionToken,omitempty"`
	Region          string `json:"region,omitempty"`
	APIVersion      string `json:"apiVersion,omitempty"`
	VertexProject   string `json:"vertexProject,omitempty"`
	VertexRegion    string `json:"vertexRegion,omitempty"`
	VertexJSON      string `json:"vertexJSON,omitempty"`
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
}

func FromConfig(c config.Config) Settings {
	return Settings{
		Provider:        c.AIProvider,
		BaseURL:         c.AIBaseURL,
		APIKey:          c.AIAPIKey,
		Model:           c.AIModel,
		AccessKey:       c.AIAccessKey,
		SecretKey:       c.AISecretKey,
		SessionToken:    c.AISessionToken,
		Region:          c.AIRegion,
		APIVersion:      c.AIAPIVersion,
		VertexProject:   c.AIVertexProject,
		VertexRegion:    c.AIVertexRegion,
		VertexJSON:      c.AIVertexJSON,
		ReasoningEffort: config.NormalizeReasoningEffort(c.AIReasoningEffort),
	}
}

// TestResult is returned by /api/ai/test.
type TestResult struct {
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latencyMs"`
	Model     string `json:"model"`
	Error     string `json:"error,omitempty"`
}

// LearnedMarketHint is a stored listing-comparison regularity: which valuation
// parameters (and affix patterns) make similar listings expensive or cheap.
type LearnedMarketHint struct {
	Text          string      `json:"text,omitempty"`
	Category      string      `json:"category,omitempty"`
	TradeCategory string      `json:"tradeCategory,omitempty"`
	Patterns      []string    `json:"patterns,omitempty"`
	Params        []ParamDiff `json:"params,omitempty"`
}

// EvaluateRequest is the payload sent by the frontend to /api/ai/evaluate.
type EvaluateRequest struct {
	Item              ItemPayload         `json:"item"`
	League            string              `json:"league"`
	Stats             StatsPayload        `json:"stats"`
	Listings          []ListingPayload    `json:"listings"`
	ExperienceContext string              `json:"experienceContext,omitempty"`
	LearnedMarket     []LearnedMarketHint `json:"learnedMarket,omitempty"`
	RelaxedNote       string              `json:"relaxedNote,omitempty"`
	VendorTrashHint   bool                `json:"vendorTrashHint,omitempty"`
}

type ItemMetrics struct {
	Pdps         *float64 `json:"pdps,omitempty"`
	Edps         *float64 `json:"edps,omitempty"`
	TotalDps     *float64 `json:"totalDps,omitempty"`
	APS          *float64 `json:"aps,omitempty"`
	Crit         *float64 `json:"crit,omitempty"`
	Armour       *float64 `json:"armour,omitempty"`
	Evasion      *float64 `json:"evasion,omitempty"`
	ES           *float64 `json:"es,omitempty"`
	ChaosDps     *float64 `json:"chaosDps,omitempty"`
	Block        *float64 `json:"block,omitempty"`
	Spirit       *float64 `json:"spirit,omitempty"`
	PdpsAt20     *float64 `json:"pdpsAt20,omitempty"`
	DpsAt20      *float64 `json:"dpsAt20,omitempty"`
	ArmourAt20   *float64 `json:"armourAt20,omitempty"`
	EvasionAt20  *float64 `json:"evasionAt20,omitempty"`
	ESAt20       *float64 `json:"esAt20,omitempty"`
	PdpsAt0      *float64 `json:"pdpsAt0,omitempty"`
	ArmourAt0    *float64 `json:"armourAt0,omitempty"`
	EvasionAt0   *float64 `json:"evasionAt0,omitempty"`
	ESAt0        *float64 `json:"esAt0,omitempty"`
	OverQuality  bool     `json:"overQuality,omitempty"`
	PdpsBare     *float64 `json:"pdpsBare,omitempty"`
	EdpsBare     *float64 `json:"edpsBare,omitempty"`
	DpsBare      *float64 `json:"dpsBare,omitempty"`
	ChaosDpsBare *float64 `json:"chaosDpsBare,omitempty"`
	ArmourBare   *float64 `json:"armourBare,omitempty"`
	EvasionBare  *float64 `json:"evasionBare,omitempty"`
	ESBare       *float64 `json:"esBare,omitempty"`
}

type PseudoSummary struct {
	TotalEleRes     int  `json:"totalEleRes,omitempty"`
	TotalChaosRes   int  `json:"totalChaosRes,omitempty"`
	TotalRes        int  `json:"totalRes,omitempty"`
	TotalLife       int  `json:"totalLife,omitempty"`
	TotalAttributes int  `json:"totalAttributes,omitempty"`
	OpenPrefixes    *int `json:"openPrefixes,omitempty"`
	OpenSuffixes    *int `json:"openSuffixes,omitempty"`
}

type ItemPayload struct {
	RawText             string            `json:"rawText"`
	Name                string            `json:"name"`
	EnName              string            `json:"enName,omitempty"`
	BaseType            string            `json:"baseType"`
	EnBaseType          string            `json:"enBaseType,omitempty"`
	Rarity              string            `json:"rarity"`
	ItemClass           string            `json:"itemClass,omitempty"`
	TradeCategory       string            `json:"tradeCategory,omitempty"`
	Ilvl                *int              `json:"ilvl,omitempty"`
	ReqLevel            *int              `json:"reqLevel,omitempty"`
	Quality             *int              `json:"quality,omitempty"`
	Corrupted           bool              `json:"corrupted"`
	Properties          []PropertyPayload `json:"properties,omitempty"`
	Metrics             ItemMetrics       `json:"metrics,omitempty"`
	Mods                []ModPayload      `json:"mods,omitempty"`
	UnmappedMods        []string          `json:"unmappedMods,omitempty"`
	PrefixCount         int               `json:"prefixCount,omitempty"`
	SuffixCount         int               `json:"suffixCount,omitempty"`
	OpenPrefixes        *int              `json:"openPrefixes,omitempty"`
	OpenSuffixes        *int              `json:"openSuffixes,omitempty"`
	HasAffixInfo        bool              `json:"hasAffixInfo,omitempty"`
	Sockets             int               `json:"sockets,omitempty"`
	QualityType         string            `json:"qualityType,omitempty"`
	Fractured           bool              `json:"fractured,omitempty"`
	Sanctified          bool              `json:"sanctified,omitempty"`
	TwiceCorrupted      bool              `json:"twiceCorrupted,omitempty"`
	Desecrated          bool              `json:"desecrated,omitempty"`
	Mirrored            bool              `json:"mirrored,omitempty"`
	Unidentified        bool              `json:"unidentified,omitempty"`
	Mutated             bool              `json:"mutated,omitempty"`
	GrantedSkill        string            `json:"grantedSkill,omitempty"`
	GrantedSkillLevel   *int              `json:"grantedSkillLevel,omitempty"`
	GrantedSkillStatID  string            `json:"grantedSkillStatId,omitempty"`
	RuneMods            []string          `json:"runeMods,omitempty"`
	SocketedCount       int               `json:"socketedCount,omitempty"`
	GemLevel            *int              `json:"gemLevel,omitempty"`
	GemSockets          int               `json:"gemSockets,omitempty"`
	WaystoneTier        *int              `json:"waystoneTier,omitempty"`
	MapPackSize         *int              `json:"mapPackSize,omitempty"`
	MapIIR              *int              `json:"mapIIR,omitempty"`
	MapRareMonsters     *int              `json:"mapRareMonsters,omitempty"`
	MapRevives          *int              `json:"mapRevives,omitempty"`
	MapBonus            *int              `json:"mapBonus,omitempty"`
	TabletUses          *int              `json:"tabletUses,omitempty"`
	CharmSlots          *int              `json:"charmSlots,omitempty"`
	Pseudo              *PseudoSummary    `json:"pseudo,omitempty"`
	FracturableModCount int               `json:"fracturableModCount,omitempty"`
	CanFracture         bool              `json:"canFracture,omitempty"`
	UniqueRollPct       *int              `json:"uniqueRollPct,omitempty"`
	WaystoneDeliriumPct *int              `json:"waystoneDeliriumPct,omitempty"`
	WaystoneBrickMods   []string          `json:"waystoneBrickMods,omitempty"`
	AnointNotable       string            `json:"anointNotable,omitempty"`
	AnointSummary       string            `json:"anointSummary,omitempty"`
}

type PropertyPayload struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type ModPayload struct {
	Index          int      `json:"index"`
	StatID         string   `json:"statId,omitempty"`
	Text           string   `json:"text"`
	Group          string   `json:"group,omitempty"`
	Checked        bool     `json:"checked"`
	Exact          bool     `json:"exact,omitempty"`
	Value          *float64 `json:"value,omitempty"`
	Min            string   `json:"min,omitempty"`
	Max            string   `json:"max,omitempty"`
	AffixType      string   `json:"affixType,omitempty"`
	Tier           int      `json:"tier,omitempty"`
	RollRange      string   `json:"rollRange,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	RollPerfection *int     `json:"rollPerfection,omitempty"`
	OverMaxRoll    bool     `json:"overMaxRoll,omitempty"`
}

type StatsPayload struct {
	Total               int                  `json:"total"`
	PriceFixerSuspected bool                 `json:"priceFixerSuspected,omitempty"`
	WeakLowOutlier      bool                 `json:"weakLowOutlier,omitempty"`
	FilteredBaitCount   int                  `json:"filteredBaitCount,omitempty"`
	FilteredBaitReason  string               `json:"filteredBaitReason,omitempty"`
	P10                 float64              `json:"p10,omitempty"`
	P25                 float64              `json:"p25,omitempty"`
	P75                 float64              `json:"p75,omitempty"`
	StaleCount7d        int                  `json:"staleCount7d,omitempty"`
	FreshCount24h       int                  `json:"freshCount24h,omitempty"`
	Liquidity           string               `json:"liquidity,omitempty"`
	Groups              []CurrencyGroupStats `json:"groups,omitempty"`
}

type CurrencyGroupStats struct {
	Currency    string  `json:"currency"`
	Name        string  `json:"name"`
	Count       int     `json:"count"`
	Lowest      float64 `json:"lowest"`
	Median      float64 `json:"median"`
	TrimmedMean float64 `json:"trimmedMean,omitempty"`
}

type ListingPayload struct {
	Price      string         `json:"price"`
	Amount     float64        `json:"amount"`
	Currency   string         `json:"currency"`
	Age        string         `json:"age"`
	Indexed    string         `json:"indexed,omitempty"`
	Account    string         `json:"account,omitempty"`
	Online     bool           `json:"online"`
	Instant    bool           `json:"instant"`
	Mods       []string       `json:"mods,omitempty"`
	RuneMods   []string       `json:"runeMods,omitempty"`
	Summary    string         `json:"summary,omitempty"`
	IsBait     bool           `json:"isBait,omitempty"`
	BaitReason string         `json:"baitReason,omitempty"`
	Params     *ListingParams `json:"params,omitempty"`
}

// Advice is the structured Traditional Chinese pricing recommendation returned to the UI.
type Advice struct {
	QuickSell          string         `json:"quickSell"`
	Recommended        string         `json:"recommended"`
	HighBall           string         `json:"highBall"`
	Confidence         string         `json:"confidence"`
	PriceFixerWarning  string         `json:"priceFixerWarning"`
	Summary            string         `json:"summary"`
	Model              string         `json:"model,omitempty"`
	LatencyMs          int64          `json:"latencyMs,omitempty"`
	NoComps            bool           `json:"noComps"`
	Steps              []SearchStep   `json:"steps,omitempty"`
	CurrencyRate       string         `json:"currencyRate,omitempty"`
	SelectedMods       []SelectedMod  `json:"selectedMods,omitempty"`
	KeyMods            []SelectedMod  `json:"-"`
	VendorTrash        bool           `json:"vendorTrash,omitempty"`
	BuyerDriver        string         `json:"buyerDriver,omitempty"`
	QuickSellPrice     string         `json:"quickSellPrice,omitempty"`
	PatientPrice       string         `json:"patientPrice,omitempty"`
	Liquidity          string         `json:"liquidity,omitempty"`
	SellStrategy       string         `json:"sellStrategy,omitempty"`
	MetaSpike          *MetaSpikeInfo `json:"metaSpike,omitempty"`
	FilteredBaitCount  int            `json:"filteredBaitCount,omitempty"`
	FilteredBaitReason string         `json:"filteredBaitReason,omitempty"`
	CraftingAdvice     string         `json:"craftingAdvice,omitempty"`
}

// MetaSpikeSource is a clickable evidence link returned in MetaSpikeInfo.
type MetaSpikeSource struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Source string `json:"source"`
}

// MetaSpikeInfo summarizes verified meta/build-driven price surge attribution.
type MetaSpikeInfo struct {
	IsSpiking    bool              `json:"isSpiking"`
	Change7dPct  float64           `json:"change7dPct,omitempty"`
	Cause        string            `json:"cause,omitempty"`
	TimingAdvice string            `json:"timingAdvice,omitempty"`
	Sources      []MetaSpikeSource `json:"sources,omitempty"`
}

// SelectedMod is a key mod the agent judged as a value driver.
type SelectedMod struct {
	Index  int      `json:"index"`
	Min    *float64 `json:"min,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

type chatMessage struct {
	Role             string         `json:"role"`
	Content          string         `json:"content"`
	ToolCalls        []chatToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string         `json:"tool_call_id,omitempty"`
	ReasoningContent string         `json:"reasoning_content,omitempty"`
}

func (m *chatMessage) UnmarshalJSON(raw []byte) error {
	type wire struct {
		Role             string          `json:"role"`
		Content          json.RawMessage `json:"content"`
		ToolCalls        []chatToolCall  `json:"tool_calls"`
		ToolCallID       string          `json:"tool_call_id"`
		ReasoningContent string          `json:"reasoning_content"`
	}
	var w wire
	if err := json.Unmarshal(raw, &w); err != nil {
		return err
	}
	m.Role = w.Role
	m.ToolCalls = w.ToolCalls
	m.ToolCallID = w.ToolCallID
	m.ReasoningContent = w.ReasoningContent
	m.Content = decodeMessageContent(w.Content)
	return nil
}

func decodeMessageContent(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	if raw[0] == '"' {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return ""
		}
		return s
	}
	if raw[0] != '[' {
		return ""
	}
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var b strings.Builder
	for _, p := range parts {
		p = bytes.TrimSpace(p)
		if len(p) == 0 || string(p) == "null" {
			continue
		}
		if p[0] == '"' {
			var s string
			if json.Unmarshal(p, &s) == nil {
				b.WriteString(s)
			}
			continue
		}
		var obj map[string]any
		if json.Unmarshal(p, &obj) != nil {
			continue
		}
		if s, ok := obj["text"].(string); ok {
			b.WriteString(s)
		}
	}
	return b.String()
}

type chatToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
	ExtraContent json.RawMessage `json:"extra_content,omitempty"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Tools       []chatToolDef `json:"tools,omitempty"`
	ToolChoice  string        `json:"tool_choice,omitempty"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
	Temperature float64       `json:"temperature,omitempty"`
}

type chatToolDef struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description,omitempty"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

type chatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

// Client invokes configured LLM providers through Eino model components.
type Client struct {
	HTTPClient *http.Client
	Logf       func(format string, args ...any)
	extra      *extraStore
}

func NewClient() *Client {
	return &Client{
		HTTPClient: &http.Client{
			Timeout:   RequestTimeout,
			Transport: meta.NewSystemProxyTransport(10 * time.Second),
		},
		extra: newExtraStore(),
	}
}

func isLocalEndpoint(provider, baseURL string) bool {
	if strings.EqualFold(strings.TrimSpace(provider), "ollama") {
		return true
	}
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return false
	}
	if !strings.EqualFold(parsed.Scheme, "http") {
		return false
	}
	return isPrivateOrLocalHostname(parsed.Hostname())
}

func isLoopbackHostname(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.Trim(h, "[]")
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

func isPrivateOrLocalHostname(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.Trim(h, "[]")
	if h == "" {
		return false
	}
	if isLoopbackHostname(h) {
		return true
	}
	for _, suf := range []string{".local", ".ts.net", ".lan", ".internal"} {
		if strings.HasSuffix(h, suf) {
			return true
		}
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
		return true
	}
	return false
}

func buildEndpoint(baseURL string) (string, error) {
	u := strings.TrimSpace(baseURL)
	if u == "" {
		return "", errors.New("請先在設定中填寫 AI Base URL")
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host == "" {
		return "", errors.New("Base URL 格式錯誤，請填寫完整網址")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("Base URL 必須以 http:// 或 https:// 開頭")
	}
	if scheme == "http" && !isPrivateOrLocalHostname(parsed.Hostname()) {
		return "", errors.New("基於憑證安全，非本機 AI 服務必須使用 https://（僅 localhost / 區網 / Tailscale 允許 http://）")
	}
	u = strings.TrimRight(u, "/")
	if strings.HasSuffix(strings.ToLower(u), "/chat/completions") {
		return u, nil
	}
	return u + "/chat/completions", nil
}

func validateSettings(s Settings) error {
	if strings.TrimSpace(s.Model) == "" {
		return errors.New("請先在設定中填寫模型名稱 (Model)")
	}
	p := strings.ToLower(strings.TrimSpace(s.Provider))
	switch p {
	case "ollama":
		if strings.TrimSpace(s.BaseURL) == "" {
			return errors.New("請先在設定中填寫 AI Base URL")
		}
		_, err := buildEndpoint(s.BaseURL)
		return err
	case "qianfan":
		if strings.TrimSpace(s.AccessKey) == "" || strings.TrimSpace(s.SecretKey) == "" {
			return errors.New("請先在設定中填寫百度千帆 Access Key 與 Secret Key")
		}
		return nil
	case "claude":
		if strings.TrimSpace(s.APIKey) == "" {
			return errors.New("請先在設定中填寫 API Key")
		}
		return nil
	case "claude-bedrock":
		if strings.TrimSpace(s.AccessKey) == "" || strings.TrimSpace(s.SecretKey) == "" {
			return errors.New("請先在設定中填寫 AWS Access Key 與 Secret Access Key")
		}
		return nil
	case "claude-vertex":
		if strings.TrimSpace(s.VertexProject) == "" {
			return errors.New("請先在設定中填寫 Google Cloud 專案 ID")
		}
		return nil
	case "azure":
		if strings.TrimSpace(s.APIKey) == "" {
			return errors.New("請先在設定中填寫 API Key")
		}
		_, err := buildAzureEndpoint(s.BaseURL)
		return err
	case "ark", "arkbot":
		if strings.TrimSpace(s.APIKey) == "" && (strings.TrimSpace(s.AccessKey) == "" || strings.TrimSpace(s.SecretKey) == "") {
			return errors.New("請先在設定中填寫 Ark API Key，或 Access Key 與 Secret Key")
		}
		return nil
	default:
		if _, err := buildEndpoint(s.BaseURL); err != nil {
			return err
		}
		if !isLocalEndpoint(s.Provider, s.BaseURL) && strings.TrimSpace(s.APIKey) == "" {
			return errors.New("請先在設定中填寫 API Key（本地 Ollama 除外）")
		}
		return nil
	}
}

func buildAzureEndpoint(baseURL string) (string, error) {
	u := strings.TrimSpace(baseURL)
	if u == "" {
		return "", errors.New("請先在設定中填寫 Azure OpenAI 端點（例如 https://your-resource.openai.azure.com）")
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host == "" {
		return "", errors.New("Base URL 格式錯誤，請填寫完整網址")
	}
	if strings.ToLower(parsed.Scheme) != "https" {
		return "", errors.New("Azure OpenAI 必須使用 https://")
	}
	return u, nil
}

type httpStatusError struct {
	code int
	msg  string
}

func (e *httpStatusError) Error() string {
	if e == nil {
		return ""
	}
	return e.msg
}

func isTransientHTTPStatus(err error) bool {
	if err == nil {
		return false
	}
	var se *httpStatusError
	if errors.As(err, &se) && se != nil {
		return se.code >= 500 && se.code <= 599
	}
	msg := err.Error()
	for _, code := range []string{
		"HTTP 500", "HTTP 502", "HTTP 503", "HTTP 504",
		"status code: 500", "status code: 502", "status code: 503", "status code: 504",
	} {
		if strings.Contains(msg, code) {
			return true
		}
	}
	return false
}

// CompleteText runs a single system+user completion for auxiliary tasks such as experience distillation.
func (c *Client) CompleteText(ctx context.Context, s Settings, systemPrompt, userPrompt string, maxTokens int) (string, error) {
	if maxTokens <= 0 {
		maxTokens = 900
	}
	content, _, _, err := c.doChat(ctx, s, chatRequest{
		Model: s.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		MaxTokens:   maxTokens,
		Temperature: 0.25,
	})
	return content, err
}

// TestConnection verifies endpoint reachability, auth, and model availability.
func (c *Client) TestConnection(ctx context.Context, s Settings) TestResult {
	_, model, latency, err := c.doChat(ctx, s, chatRequest{
		Model: s.Model,
		Messages: []chatMessage{
			{Role: "user", Content: "Reply with OK."},
		},
		MaxTokens:   16,
		Temperature: 0,
	})
	if err != nil {
		return TestResult{
			OK:        false,
			LatencyMs: latency,
			Model:     s.Model,
			Error:     err.Error(),
		}
	}
	return TestResult{
		OK:        true,
		LatencyMs: latency,
		Model:     model,
	}
}

// Evaluate asks the configured LLM to recommend optimal listing prices in Traditional Chinese.
func (c *Client) Evaluate(ctx context.Context, s Settings, req EvaluateRequest) (*Advice, error) {
	sysPrompt := strings.Join([]string{
		"你是《流亡黯道 2》(Path of Exile 2, 國際服 1.0 Conquerors of Wraeclast 賽季) 資深市集估價專家。",
		"請根據玩家提供的裝備資訊與國際服即時掛單，判斷合理掛價並識別底部壓價釣魚單（Price Fixer）。",
		"",
		"規則：",
		"1. 全部內容必須使用「繁體中文」，並使用台服／PoE2 繁中術語（如：崇高石、神聖石、混沌石、機會石、已汙染、詞綴、抗性、技能等級）。",
		"2. 特別注意「技能等級 +N」（例如所有法術技能等級 +5）、額外投射物、最大抗性、高精魂、高移速等斷層詞綴，差 1 級價差極大；已汙染裝備無法再加工也要納入考量。",
		"3. 觀察掛單的上架時間與價格落差：若最低 1～2 筆明顯低於中位數（例如低於 55%）且掛很久沒賣掉，請在 priceFixerWarning 提醒玩家勿被壓價釣魚。",
		"4. 請只輸出純 JSON（不要多餘前言），格式必須嚴格符合：",
		"{",
		"  \"quickSell\": \"快出價（例如：15 崇高石）\",",
		"  \"recommended\": \"建議掛價（例如：22 崇高石）\",",
		"  \"highBall\": \"偏高試探價（例如：30 崇高石）\",",
		"  \"confidence\": \"高 或 中 或 低\",",
		"  \"priceFixerWarning\": \"若疑有壓價釣魚單請寫一句提醒，否則留空字串\",",
		"  \"summary\": \"2～3 句精簡估價理由（指出關鍵值錢詞綴、缺點或市集行情）\"",
		"}",
	}, "\n")

	userPrompt := buildUserPrompt(req)
	content, model, latency, err := c.doChat(ctx, s, chatRequest{
		Model: s.Model,
		Messages: []chatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: userPrompt},
		},
		MaxTokens:   480,
		Temperature: 0.2,
	})
	if err != nil {
		return nil, err
	}

	adv := parseAdvice(content)
	adv.Model = model
	adv.LatencyMs = latency
	return adv, nil
}

func buildUserPrompt(req EvaluateRequest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "賽季：%s\n", fallback(req.League, "Conquerors of Wraeclast"))
	fmt.Fprintf(&b, "裝備：%s (%s) | 稀有度：%s", fallback(req.Item.Name, req.Item.BaseType), req.Item.BaseType, req.Item.Rarity)
	if req.Item.Ilvl != nil {
		fmt.Fprintf(&b, " | iLv %d", *req.Item.Ilvl)
	}
	if req.Item.Quality != nil {
		fmt.Fprintf(&b, " | 品質 +%d%%", *req.Item.Quality)
	}
	if req.Item.Corrupted {
		b.WriteString(" | 已汙染")
	}
	b.WriteString("\n")

	if len(req.Item.Properties) > 0 {
		b.WriteString("基礎屬性：")
		for i, p := range req.Item.Properties {
			if i > 0 {
				b.WriteString(" / ")
			}
			fmt.Fprintf(&b, "%s %s", p.Label, p.Value)
		}
		b.WriteString("\n")
	}

	if len(req.Item.Mods) > 0 {
		b.WriteString("\n詞綴清單：\n")
		for _, m := range req.Item.Mods {
			mark := "[ ]"
			if m.Checked {
				mark = "[已勾選]"
			}
			exact := ""
			if m.Exact {
				exact = "(精確)"
			}
			grp := ""
			if m.Group != "" {
				grp = "[" + m.Group + "]"
			}
			fmt.Fprintf(&b, "- %s %s%s %s\n", mark, grp, exact, m.Text)
		}
	} else if strings.TrimSpace(req.Item.RawText) != "" {
		b.WriteString("\n原始裝備文字：\n")
		b.WriteString(truncate(req.Item.RawText, 1200))
		b.WriteString("\n")
	}

	fmt.Fprintf(&b, "\n市集統計：共 %d 筆符合", req.Stats.Total)
	if req.Stats.PriceFixerSuspected {
		b.WriteString("（系統偵測底部可能存在壓價釣魚單）")
	}
	b.WriteString("\n")
	for _, g := range req.Stats.Groups {
		fmt.Fprintf(&b, "- %s：最低 %g、中位數 %g、去極值均價 %g（樣本 %d 筆）\n", g.Name, g.Lowest, g.Median, g.TrimmedMean, g.Count)
	}

	if len(req.Listings) > 0 {
		limit := len(req.Listings)
		if limit > 20 {
			limit = 20
		}
		b.WriteString("\n前幾筆即時掛單：\n")
		for i := 0; i < limit; i++ {
			l := req.Listings[i]
			status := "離線"
			if l.Online {
				status = "線上"
			}
			instant := ""
			if l.Instant {
				instant = "/直購"
			}
			fmt.Fprintf(&b, "%d. %s（%s%s｜%s｜賣家:%s）", i+1, l.Price, status, instant, fallback(l.Age, "未知時間"), fallback(l.Account, "-"))
			if len(l.Mods) > 0 {
				mLim := len(l.Mods)
				if mLim > 4 {
					mLim = 4
				}
				fmt.Fprintf(&b, " 詞綴: %s", strings.Join(l.Mods[:mLim], " ; "))
			}
			b.WriteString("\n")
		}
	} else {
		b.WriteString("\n市集目前無完全符合的掛單。不可依據詞綴憑空報價。\n")
	}

	return b.String()
}

var (
	reThinkBlock = regexp.MustCompile("(?is)<think>.*?</think>")
	reCodeFence  = regexp.MustCompile("(?is)```(?:json)?\\s*(\\{.*?\\})\\s*```")
)

func parseAdvice(content string) *Advice {
	cleaned := strings.TrimSpace(reThinkBlock.ReplaceAllString(content, ""))
	candidate := ""
	if m := reCodeFence.FindStringSubmatch(cleaned); len(m) >= 2 {
		candidate = strings.TrimSpace(m[1])
	} else if start := strings.Index(cleaned, "{"); start >= 0 {
		if end := strings.LastIndex(cleaned, "}"); end > start {
			candidate = strings.TrimSpace(cleaned[start : end+1])
		}
	}

	if candidate != "" {
		var adv Advice
		if err := json.Unmarshal([]byte(candidate), &adv); err == nil {
			if adv.Recommended != "" || adv.Summary != "" || adv.QuickSell != "" {
				if adv.Confidence == "" {
					adv.Confidence = "中"
				}
				return &adv
			}
		}
	}

	return &Advice{
		QuickSell:   "—",
		Recommended: "見分析說明",
		HighBall:    "—",
		Confidence:  "中",
		Summary:     truncate(cleaned, 450),
	}
}

func fallback(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

func truncate(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}

func sanitizeString(s, secret string) string {
	sec := strings.TrimSpace(secret)
	if sec != "" && strings.Contains(s, sec) {
		return strings.ReplaceAll(s, sec, "[REDACTED]")
	}
	return s
}

func sanitizeErr(err error, secret string) string {
	if err == nil {
		return ""
	}
	return sanitizeString(err.Error(), secret)
}
