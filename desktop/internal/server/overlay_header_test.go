package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestOverlayBrandTitleDoesNotWrap(t *testing.T) {
	cssB, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "overlay.css"))
	if err != nil {
		t.Fatal(err)
	}
	htmlB, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	css, html := string(cssB), string(htmlB)

	titleRule := cssBlock(t, css, ".brand-title")
	if !strings.Contains(titleRule, "white-space: nowrap") {
		t.Fatalf(".brand-title must not wrap, rule=%s", titleRule)
	}
	if !strings.Contains(titleRule, "flex-shrink: 0") {
		t.Fatalf(".brand-title must not shrink, rule=%s", titleRule)
	}

	leftRule := cssBlock(t, css, ".topbar-left")
	if strings.Contains(leftRule, "min-width: 0") {
		t.Fatalf(".topbar-left must not shrink under the brand, rule=%s", leftRule)
	}

	switchRule := cssBlock(t, css, ".mode-switch")
	if strings.Contains(switchRule, "flex-wrap: wrap") {
		t.Fatalf(".mode-switch must not wrap onto the title row, rule=%s", switchRule)
	}

	if !strings.Contains(html, `class="brand-title">流亡估價師<`) {
		t.Fatal("brand title text must stay 流亡估價師")
	}
	for _, need := range []string{
		"mode-tab-price", "裝備估價",
		"mode-tab-bases", "底材決策",
		"mode-tab-tablet", "碑牌",
		"mode-tab-waystone", "換界石",
		"mode-tab-buy", "求購",
		"mode-tab-whisper", "來信",
		"mode-tab-arbitrage", "通貨套利",
		`id="btn-settings"`,
		`id="btn-webpob"`, "📖 配裝",
		`id="btn-verify"`, "🔐 驗證",
		`id="btn-close"`,
	} {
		if !strings.Contains(html, need) {
			t.Errorf("header missing %q", need)
		}
	}
}

func TestOverlayBrandTitleOneLineAt640(t *testing.T) {
	if findChrome() == "" {
		t.Skip("chrome not on PATH")
	}
	assets := filepath.Join("..", "..", "web", "assets")
	srv := httptest.NewServer(http.FileServer(http.Dir(assets)))
	defer srv.Close()

	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(root, "tests", "verify_overlay_header.mjs")
	shot := filepath.Join(t.TempDir(), "overlay_header_640.png")
	cmd := exec.Command("node", script, srv.URL, shot)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("verify_overlay_header.mjs: %v\n%s", err, out)
	}
	if _, err := os.Stat(shot); err != nil {
		t.Fatalf("missing header screenshot: %v", err)
	}
}

func cssBlock(t *testing.T, css, selector string) string {
	t.Helper()
	i := strings.Index(css, selector+"{")
	if i < 0 {
		i = strings.Index(css, selector+" {")
	}
	if i < 0 {
		t.Fatalf("missing %s rule", selector)
	}
	end := strings.Index(css[i:], "}")
	if end < 0 {
		t.Fatalf("unterminated %s rule", selector)
	}
	return css[i : i+end]
}

func findChrome() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	for _, n := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}
