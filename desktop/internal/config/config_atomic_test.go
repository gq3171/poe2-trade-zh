package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestP2_ConfigAtomicSaveAndCorruptBackup(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("LOCALAPPDATA", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	cfg := Default()
	cfg.AIAPIKey = "sk-atomic-test"
	if err := SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if _, err := os.Stat(Path() + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("expected .tmp file to be renamed away after atomic SaveConfig")
	}

	// Corrupt config.json and ensure LoadConfig backs it up before falling back to Default().
	if err := os.WriteFile(Path(), []byte("{corrupt"), 0o600); err != nil {
		t.Fatalf("write corrupt config: %v", err)
	}
	loaded := LoadConfig()
	if loaded.Hotkey != DefaultHotkey {
		t.Fatalf("expected default hotkey after corrupt config, got %q", loaded.Hotkey)
	}
	entries, err := os.ReadDir(filepath.Dir(Path()))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	found := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "config.corrupt-") && strings.HasSuffix(e.Name(), ".json") {
			found = true
		}
	}
	if !found {
		t.Fatal("expected config.corrupt-*.json backup file")
	}
}
