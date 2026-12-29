package whisper

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// installClientLogs is the install-directory lookup used after Documents defaults.
// Tests replace it; production uses discoverInstallClientTxt.
var installClientLogs = discoverInstallClientTxt

var steamLibraryPathRe = regexp.MustCompile(`(?i)"path"\s+"([^"]+)"`)

func fileExists(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func firstPath(paths []string) string {
	for _, p := range paths {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func isClientTxt(path string) bool {
	return strings.EqualFold(filepath.Base(path), "Client.txt")
}

func existingClientTxt(paths []string) []string {
	type hit struct {
		path string
		mod  time.Time
	}
	var hits []hit
	seen := map[string]struct{}{}
	for _, p := range paths {
		if !isClientTxt(p) {
			continue
		}
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			continue
		}
		key := strings.ToLower(filepath.Clean(p))
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		hits = append(hits, hit{path: p, mod: st.ModTime()})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		return hits[i].mod.After(hits[j].mod)
	})
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.path
	}
	return out
}

func clientTxtUnder(gameRoot string) string {
	return filepath.Join(gameRoot, "logs", "Client.txt")
}

func gameFolderRelatives() [][]string {
	return [][]string{
		{"Path of Exile 2"},
		{"Games", "Path of Exile 2"},
		{"SteamLibrary", "steamapps", "common", "Path of Exile 2"},
		{"Steam", "steamapps", "common", "Path of Exile 2"},
		{"Program Files", "Grinding Gear Games", "Path of Exile 2"},
		{"Program Files (x86)", "Grinding Gear Games", "Path of Exile 2"},
		{"Program Files (x86)", "Steam", "steamapps", "common", "Path of Exile 2"},
		{"Program Files", "Epic Games", "Path of Exile 2"},
		{"Program Files", "Epic Games", "PathOfExile2"},
		{"Epic Games", "Path of Exile 2"},
		{"Epic Games", "PathOfExile2"},
	}
}

func installLogCandidatesFromRoots(roots []string) []string {
	var out []string
	seen := map[string]struct{}{}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" || !isClientTxt(p) {
			return
		}
		p = filepath.Clean(p)
		key := strings.ToLower(p)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, p)
	}
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		add(clientTxtUnder(root))
		add(clientTxtUnder(filepath.Join(root, "steamapps", "common", "Path of Exile 2")))
		for _, rel := range gameFolderRelatives() {
			add(clientTxtUnder(filepath.Join(root, filepath.Join(rel...))))
		}
	}
	return out
}

func parseSteamLibraryFolders(vdf []byte) []string {
	var out []string
	for _, m := range steamLibraryPathRe.FindAllSubmatch(vdf, -1) {
		p := string(m[1])
		p = strings.ReplaceAll(p, `\\`, `\`)
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, filepath.Clean(p))
		}
	}
	return out
}

func collectSteamLibraries(seeds []string) []string {
	var libs []string
	seen := map[string]struct{}{}
	addDir := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		key := strings.ToLower(p)
		if _, ok := seen[key]; ok {
			return
		}
		st, err := os.Stat(p)
		if err != nil || !st.IsDir() {
			return
		}
		seen[key] = struct{}{}
		libs = append(libs, p)
	}
	for _, seed := range seeds {
		addDir(seed)
		b, err := os.ReadFile(filepath.Join(seed, "steamapps", "libraryfolders.vdf"))
		if err != nil {
			continue
		}
		for _, p := range parseSteamLibraryFolders(b) {
			addDir(p)
		}
	}
	return libs
}

func steamSeedPaths(driveRoots []string) []string {
	var seeds []string
	if p := strings.TrimSpace(osSteamPath()); p != "" {
		seeds = append(seeds, p)
	}
	for _, root := range driveRoots {
		seeds = append(seeds,
			filepath.Join(root, "Program Files (x86)", "Steam"),
			filepath.Join(root, "Program Files", "Steam"),
			filepath.Join(root, "Steam"),
			filepath.Join(root, "SteamLibrary"),
		)
	}
	return seeds
}

func discoverInstallClientTxt() []string {
	roots := osInstallRoots()
	libs := collectSteamLibraries(steamSeedPaths(roots))
	all := append([]string{}, roots...)
	all = append(all, libs...)
	return existingClientTxt(installLogCandidatesFromRoots(all))
}
