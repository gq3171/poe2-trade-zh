//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const maxDebugLogBytes = 2 * 1024 * 1024 // 2 MiB rotation threshold

var debugLogMu sync.Mutex

func clipDebug(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	if n <= 0 || len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func debugLog(format string, args ...any) {
	debugLogMu.Lock()
	defer debugLogMu.Unlock()

	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "PoE2PriceChecker")
	_ = os.MkdirAll(dir, 0o755)
	logPath := filepath.Join(dir, "debug.log")
	if info, err := os.Stat(logPath); err == nil && info.Size() >= maxDebugLogBytes {
		backupPath := logPath + ".1"
		_ = os.Remove(backupPath)
		_ = os.Rename(logPath, backupPath)
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05.000"), fmt.Sprintf(format, args...))
}
