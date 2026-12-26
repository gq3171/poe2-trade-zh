package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
