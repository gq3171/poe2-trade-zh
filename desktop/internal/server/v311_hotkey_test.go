package server

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"poe2-price-checker/internal/trade"
)

func TestV311HotkeyReturnsToAppraisal(t *testing.T) {
	if os.Getenv("RUN_V311_HOTKEY") != "1" {
		t.Skip("set RUN_V311_HOTKEY=1 to run headless Chrome hotkey-mode regression")
	}
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	rootDir := filepath.Join("..", "..")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join(rootDir, "tests", "verify_v311_hotkey.mjs"), srv.URL())
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("verify_v311_hotkey.mjs failed: %v", err)
	}
}
