//go:build !windows

package whisper

func osInstallRoots() []string { return nil }

func osSteamPath() string { return "" }
