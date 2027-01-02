package webpob

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestShippedCalculatorScriptsParse(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("node is required to syntax-check the shipped WebPoB calculator")
	}
	root := embeddedWebPoB()
	var scripts []string
	err = fs.WalkDir(root, "assets", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, "calc.worker-") && strings.HasSuffix(name, ".js") {
			scripts = append(scripts, path)
		}
		if strings.HasPrefix(name, "BuildCompare-") && strings.HasSuffix(name, ".js") {
			scripts = append(scripts, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk assets: %v", err)
	}
	if len(scripts) < 2 {
		t.Fatalf("expected calc.worker and BuildCompare scripts, got %v", scripts)
	}
	dir := t.TempDir()
	for _, rel := range scripts {
		raw, err := fs.ReadFile(root, rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		src := string(raw)
		if strings.Contains(src, "endgameResistPenalty===-50") {
			t.Fatalf("%s must not restore the always-endgame Campaign Penalty branch", rel)
		}
		if strings.HasPrefix(filepath.Base(rel), "calc.worker-") {
			if !strings.Contains(src, "level<16?0") || !strings.Contains(src, "level<65?-50:-60") {
				t.Fatalf("%s must keep chapter/area-level resistancePenalty fallback", rel)
			}
			if strings.Contains(src, `Lightning"}))const`) {
				t.Fatalf("%s is missing the semicolon after Campaign Quest: Lightning", rel)
			}
		}
		dst := filepath.Join(dir, filepath.Base(rel))
		if err := os.WriteFile(dst, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(node, "--check", dst)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("node --check %s: %v\n%s", rel, err, out)
		}
	}
}
