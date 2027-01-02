//go:build windows

package whisper

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func osInstallRoots() []string {
	var roots []string
	if mask, err := windows.GetLogicalDrives(); err == nil && mask != 0 {
		for i := 0; i < 26; i++ {
			if mask&(1<<uint(i)) == 0 {
				continue
			}
			roots = append(roots, string(rune('A'+i))+`:\`)
		}
		return roots
	}
	for c := 'A'; c <= 'Z'; c++ {
		p := string(c) + `:\`
		st, err := os.Stat(p)
		if err == nil && st.IsDir() {
			roots = append(roots, p)
		}
	}
	return roots
}

func osSteamPath() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	p, _, err := k.GetStringValue("SteamPath")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(p)
}
