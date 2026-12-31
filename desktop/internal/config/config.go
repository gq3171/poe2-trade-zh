package config

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	DefaultHotkey          = "Ctrl+3"
	DefaultOpacity         = 93
	MinOpacity             = 75
	MaxOpacity             = 100
	DefaultArbWatchMinutes = 10
	MinArbWatchMinutes     = 5
)

var Presets = []string{"Ctrl+3", "F2", "F3", "F4", "3", "Ctrl+D"}

// Config holds persisted user settings stored in %LOCALAPPDATA%\PoE2PriceChecker\config.json.
type Config struct {
	Hotkey            string   `json:"hotkey"`
	Opacity           int      `json:"opacity"`
	ArbWatchMinutes   int      `json:"arbWatchMinutes,omitempty"`
	ArbCapitalExalted *float64 `json:"arbCapitalExalted"`
	ArbCapitalChaos   *float64 `json:"arbCapitalChaos"`
	ArbCapitalDivine  *float64 `json:"arbCapitalDivine"`
	AIProvider        string   `json:"aiProvider,omitempty"`
	AIBaseURL         string   `json:"aiBaseURL,omitempty"`
	AIAPIKey          string   `json:"aiAPIKey,omitempty"`
	AIModel           string   `json:"aiModel,omitempty"`
	AIAccessKey       string   `json:"aiAccessKey,omitempty"`
	AISecretKey       string   `json:"aiSecretKey,omitempty"`
	AISessionToken    string   `json:"aiSessionToken,omitempty"`
	AIRegion          string   `json:"aiRegion,omitempty"`
	AIAPIVersion      string   `json:"aiAPIVersion,omitempty"`
	AIVertexProject   string   `json:"aiVertexProject,omitempty"`
	AIVertexRegion    string   `json:"aiVertexRegion,omitempty"`
	AIVertexJSON      string   `json:"aiVertexJSON,omitempty"`
	AIReasoningEffort string   `json:"aiReasoningEffort,omitempty"`
	AIAutoSelectMods  *bool    `json:"aiAutoSelectMods,omitempty"`
	PoeLogPath        string   `json:"poeLogPath,omitempty"`
}

// File is kept as an alias for compatibility.
type File = Config

var mu sync.Mutex

func Dir() string {
	if v := os.Getenv("POE2_CONFIG_DIR"); v != "" {
		return v
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "PoE2PriceChecker")
}

func Path() string {
	return filepath.Join(Dir(), "config.json")
}

func Valid(name string) bool {
	for _, p := range Presets {
		if p == name {
			return true
		}
	}
	return false
}

func ClampOpacity(v int) int {
	if v == 0 {
		return DefaultOpacity
	}
	if v < MinOpacity {
		return MinOpacity
	}
	if v > MaxOpacity {
		return MaxOpacity
	}
	return v
}

const maxArbCapital = 1_000_000_000

func sanitizeCapital(ptr *float64) *float64 {
	if ptr == nil {
		return nil
	}
	v := *ptr
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return nil
	}
	if v > maxArbCapital {
		v = maxArbCapital
	}
	out := v
	return &out
}

func ClampArbWatchMinutes(v int) int {
	if v <= 0 {
		return DefaultArbWatchMinutes
	}
	if v < MinArbWatchMinutes {
		return MinArbWatchMinutes
	}
	return v
}

func (c Config) ArbWatchDuration() time.Duration {
	return time.Duration(ClampArbWatchMinutes(c.ArbWatchMinutes)) * time.Minute
}

func Normalize(c Config) Config {
	if !Valid(c.Hotkey) {
		c.Hotkey = DefaultHotkey
	}
	c.Opacity = ClampOpacity(c.Opacity)
	c.ArbWatchMinutes = ClampArbWatchMinutes(c.ArbWatchMinutes)
	c.ArbCapitalExalted = sanitizeCapital(c.ArbCapitalExalted)
	c.ArbCapitalChaos = sanitizeCapital(c.ArbCapitalChaos)
	c.ArbCapitalDivine = sanitizeCapital(c.ArbCapitalDivine)
	c.AIProvider = strings.TrimSpace(c.AIProvider)
	c.AIBaseURL = strings.TrimSpace(c.AIBaseURL)
	c.AIAPIKey = strings.TrimSpace(c.AIAPIKey)
	c.AIModel = strings.TrimSpace(c.AIModel)
	c.AIAccessKey = strings.TrimSpace(c.AIAccessKey)
	c.AISecretKey = strings.TrimSpace(c.AISecretKey)
	c.AISessionToken = strings.TrimSpace(c.AISessionToken)
	c.AIRegion = strings.TrimSpace(c.AIRegion)
	c.AIAPIVersion = strings.TrimSpace(c.AIAPIVersion)
	c.AIVertexProject = strings.TrimSpace(c.AIVertexProject)
	c.AIVertexRegion = strings.TrimSpace(c.AIVertexRegion)
	c.AIVertexJSON = strings.TrimSpace(c.AIVertexJSON)
	c.AIReasoningEffort = NormalizeReasoningEffort(c.AIReasoningEffort)
	c.PoeLogPath = strings.TrimSpace(c.PoeLogPath)
	return c
}

// NormalizeReasoningEffort keeps OpenAI-compatible reasoning_effort values.
// Empty means omit the field so default users are unchanged.
func NormalizeReasoningEffort(s string) string {
	switch v := strings.ToLower(strings.TrimSpace(s)); v {
	case "", "none", "minimal", "low", "medium", "high", "xhigh":
		return v
	default:
		return ""
	}
}

// IsAIConfigured reports whether the config has enough info to invoke an LLM.
func (c Config) IsAIConfigured() bool {
	if strings.TrimSpace(c.AIModel) == "" {
		return false
	}
	p := strings.ToLower(strings.TrimSpace(c.AIProvider))
	switch p {
	case "ollama":
		return strings.TrimSpace(c.AIBaseURL) != ""
	case "qianfan":
		return strings.TrimSpace(c.AIAccessKey) != "" && strings.TrimSpace(c.AISecretKey) != ""
	case "claude":
		return strings.TrimSpace(c.AIAPIKey) != ""
	case "claude-bedrock":
		return strings.TrimSpace(c.AIAccessKey) != "" && strings.TrimSpace(c.AISecretKey) != ""
	case "claude-vertex":
		return strings.TrimSpace(c.AIVertexProject) != ""
	case "azure":
		return strings.TrimSpace(c.AIAPIKey) != "" && strings.TrimSpace(c.AIBaseURL) != ""
	case "ark", "arkbot":
		if strings.TrimSpace(c.AIAPIKey) != "" {
			return true
		}
		return strings.TrimSpace(c.AIAccessKey) != "" && strings.TrimSpace(c.AISecretKey) != ""
	default:
		if strings.TrimSpace(c.AIBaseURL) == "" {
			return false
		}
		if strings.EqualFold(c.AIProvider, "ollama") || isLocalBaseURL(c.AIBaseURL) {
			return true
		}
		return strings.TrimSpace(c.AIAPIKey) != ""
	}
}

func isLocalBaseURL(u string) bool {
	low := strings.ToLower(strings.TrimSpace(u))
	return strings.HasPrefix(low, "http://127.0.0.1") ||
		strings.HasPrefix(low, "http://localhost") ||
		strings.HasPrefix(low, "http://[::1]")
}

func Default() Config {
	return Config{
		Hotkey:          DefaultHotkey,
		Opacity:         DefaultOpacity,
		ArbWatchMinutes: DefaultArbWatchMinutes,
		AIProvider:      "deepseek",
		AIBaseURL:       "https://api.deepseek.com/v1",
		AIModel:         "deepseek-chat",
	}
}

func LoadConfig() Config {
	mu.Lock()
	defer mu.Unlock()
	return loadLocked()
}

func loadLocked() Config {
	def := Default()
	b, err := os.ReadFile(Path())
	if err != nil {
		return def
	}
	var c Config
	if json.Unmarshal(b, &c) != nil {
		p := Path()
		backup := strings.TrimSuffix(p, ".json") + fmt.Sprintf(".corrupt-%d.json", time.Now().Unix())
		_ = os.Rename(p, backup)
		return def
	}
	if c.AIProvider == "" && c.AIBaseURL == "" && c.AIModel == "" {
		c.AIProvider = def.AIProvider
		c.AIBaseURL = def.AIBaseURL
		c.AIModel = def.AIModel
	}
	return Normalize(c)
}

func SaveConfig(c Config) error {
	c = Normalize(c)
	mu.Lock()
	defer mu.Unlock()
	return saveLocked(c)
}

func saveLocked(c Config) error {
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	p := Path()
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Load returns the persisted hotkey name (legacy helper).
func Load() string {
	return LoadConfig().Hotkey
}

// Save updates only the hotkey while preserving other settings.
func Save(hotkey string) error {
	mu.Lock()
	defer mu.Unlock()
	c := loadLocked()
	if !Valid(hotkey) {
		hotkey = DefaultHotkey
	}
	c.Hotkey = hotkey
	return saveLocked(c)
}

// SaveOpacity updates only the opacity while preserving other settings.
func SaveOpacity(opacity int) (int, error) {
	mu.Lock()
	defer mu.Unlock()
	c := loadLocked()
	c.Opacity = ClampOpacity(opacity)
	if err := saveLocked(c); err != nil {
		return c.Opacity, err
	}
	return c.Opacity, nil
}

// AutoSelectModsEnabled defaults to true when the setting is omitted.
func (c Config) AutoSelectModsEnabled() bool {
	if c.AIAutoSelectMods == nil {
		return true
	}
	return *c.AIAutoSelectMods
}
