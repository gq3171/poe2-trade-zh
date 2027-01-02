package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHotkeyPersist(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("POE2_CONFIG_DIR", dir)
	if got := Load(); got != DefaultHotkey {
		t.Fatalf("default = %q", got)
	}
	if err := Save("F3"); err != nil {
		t.Fatal(err)
	}
	if got := Load(); got != "F3" {
		t.Fatalf("loaded %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Fatal(err)
	}
	if err := Save("not-a-hotkey"); err != nil {
		t.Fatal(err)
	}
	if got := Load(); got != DefaultHotkey {
		t.Fatalf("invalid saved as %q", got)
	}
}

func TestFullConfigPersistAndOpacityClamp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("POE2_CONFIG_DIR", dir)

	cfg := Config{
		Hotkey:     "F2",
		Opacity:    88,
		AIProvider: "openai",
		AIBaseURL:  "https://api.openai.com/v1",
		AIAPIKey:   "sk-test-secret-1234",
		AIModel:    "gpt-4o-mini",
	}
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got := LoadConfig()
	if got.Hotkey != "F2" || got.Opacity != 88 || got.AIProvider != "openai" || got.AIAPIKey != "sk-test-secret-1234" || !got.IsAIConfigured() {
		t.Fatalf("unexpected loaded config: %+v", got)
	}

	// Updating hotkey preserves AI settings and opacity
	if err := Save("Ctrl+3"); err != nil {
		t.Fatal(err)
	}
	got2 := LoadConfig()
	if got2.Hotkey != "Ctrl+3" || got2.Opacity != 88 || got2.AIAPIKey != "sk-test-secret-1234" {
		t.Fatalf("Save(hotkey) clobbered other fields: %+v", got2)
	}

	// Opacity clamping
	clamped, err := SaveOpacity(40)
	if err != nil {
		t.Fatal(err)
	}
	if clamped != MinOpacity {
		t.Fatalf("expected %d got %d", MinOpacity, clamped)
	}

	// Ollama works without API key
	ollama := Config{
		Hotkey:     "Ctrl+3",
		Opacity:    93,
		AIProvider: "ollama",
		AIBaseURL:  "http://127.0.0.1:11434/v1",
		AIAPIKey:   "",
		AIModel:    "qwen2.5:7b",
	}
	if !ollama.IsAIConfigured() {
		t.Fatal("ollama without API key should count as configured")
	}

	qianfan := Config{
		Hotkey:      "Ctrl+3",
		Opacity:     93,
		AIProvider:  "qianfan",
		AIModel:     "ernie-4.0-8k",
		AIAccessKey: "ak",
		AISecretKey: "sk",
	}
	if !qianfan.IsAIConfigured() {
		t.Fatal("qianfan with access/secret and no base URL should count as configured")
	}
	deepseek := Default()
	deepseek.AIAPIKey = "sk-keep"
	if !deepseek.IsAIConfigured() {
		t.Fatal("default DeepSeek with API key must stay configured")
	}

	// File permission check (0600)
	info, err := os.Stat(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("config.json should not be group/world readable, mode=%o", info.Mode().Perm())
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	if !strings.Contains(string(raw), "sk-test-secret-1234") {
		t.Fatal("expected saved api key in config.json")
	}
}

func TestClampArbWatchMinutes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("POE2_CONFIG_DIR", dir)

	if got := ClampArbWatchMinutes(0); got != DefaultArbWatchMinutes {
		t.Fatalf("unset = %d, want default %d", got, DefaultArbWatchMinutes)
	}
	if got := ClampArbWatchMinutes(3); got != MinArbWatchMinutes {
		t.Fatalf("below min = %d, want %d", got, MinArbWatchMinutes)
	}
	if got := ClampArbWatchMinutes(5); got != 5 {
		t.Fatalf("min = %d, want 5", got)
	}
	if got := ClampArbWatchMinutes(10); got != 10 {
		t.Fatalf("default = %d, want 10", got)
	}
	if got := ClampArbWatchMinutes(15); got != 15 {
		t.Fatalf("custom = %d, want 15", got)
	}
	if DefaultArbWatchMinutes != 10 || MinArbWatchMinutes != 5 {
		t.Fatalf("want default 10 min 5, got default %d min %d", DefaultArbWatchMinutes, MinArbWatchMinutes)
	}

	cfg := Default()
	if cfg.ArbWatchMinutes != 10 {
		t.Fatalf("Default ArbWatchMinutes = %d, want 10", cfg.ArbWatchMinutes)
	}
	cfg.ArbWatchMinutes = 2
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got := LoadConfig()
	if got.ArbWatchMinutes != 5 {
		t.Fatalf("saved 2 minutes loaded as %d, want 5", got.ArbWatchMinutes)
	}
	if got.ArbWatchDuration() != 5*time.Minute {
		t.Fatalf("duration = %s, want 5m", got.ArbWatchDuration())
	}
}

func TestArbCapitalPersistAndUnknown(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("POE2_CONFIG_DIR", dir)

	cfg := Default()
	if cfg.ArbCapitalExalted != nil || cfg.ArbCapitalChaos != nil || cfg.ArbCapitalDivine != nil {
		t.Fatalf("default capital should be unknown, got %+v", cfg)
	}
	ex := 500.0
	cfg.ArbCapitalExalted = &ex
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got := LoadConfig()
	if got.ArbCapitalExalted == nil || *got.ArbCapitalExalted != 500 {
		t.Fatalf("exalted capital = %v", got.ArbCapitalExalted)
	}
	if got.ArbCapitalChaos != nil {
		t.Fatalf("chaos should stay unknown, got %v", *got.ArbCapitalChaos)
	}

	cfg = LoadConfig()
	cfg.ArbCapitalExalted = nil
	zero := 0.0
	cfg.ArbCapitalChaos = &zero
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got = LoadConfig()
	if got.ArbCapitalExalted != nil {
		t.Fatalf("cleared exalted still %v", *got.ArbCapitalExalted)
	}
	if got.ArbCapitalChaos == nil || *got.ArbCapitalChaos != 0 {
		t.Fatalf("chaos 0 should persist, got %v", got.ArbCapitalChaos)
	}

	neg := -8.0
	cfg = LoadConfig()
	cfg.ArbCapitalDivine = &neg
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got = LoadConfig()
	if got.ArbCapitalDivine != nil {
		t.Fatalf("negative capital should sanitize to unknown, got %v", *got.ArbCapitalDivine)
	}
}

func TestNormalizeReasoningEffort(t *testing.T) {
	if got := NormalizeReasoningEffort(" HIGH "); got != "high" {
		t.Fatalf("got %q", got)
	}
	if got := NormalizeReasoningEffort("xhigh"); got != "xhigh" {
		t.Fatalf("got %q", got)
	}
	if got := NormalizeReasoningEffort(""); got != "" {
		t.Fatalf("empty must stay empty, got %q", got)
	}
	if got := NormalizeReasoningEffort("bogus"); got != "" {
		t.Fatalf("unknown effort must omit, got %q", got)
	}
}

func TestAIReasoningEffortPersists(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("POE2_CONFIG_DIR", dir)
	cfg := Default()
	cfg.AIReasoningEffort = "xhigh"
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got := LoadConfig()
	if got.AIReasoningEffort != "xhigh" {
		t.Fatalf("AIReasoningEffort=%q want xhigh", got.AIReasoningEffort)
	}
}
