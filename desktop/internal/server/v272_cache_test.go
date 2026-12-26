package server

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"poe2-price-checker/internal/trade"
	"poe2-price-checker/internal/version"
)

func TestStaticAssetsAreNotCached(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	for _, p := range []string{"/", "/overlay.css", "/overlay.css?v=2.8.0", "/app.js", "/icon.png"} {
		resp, err := http.Get(srv.URL() + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Errorf("GET %s status %d", p, resp.StatusCode)
		}
		cc := resp.Header.Get("Cache-Control")
		if !strings.HasPrefix(cc, "no-store") || !strings.Contains(cc, "no-cache") || !strings.Contains(cc, "must-revalidate") {
			t.Errorf("GET %s Cache-Control = %q, want no-store, no-cache, must-revalidate", p, cc)
		}
		if resp.Header.Get("Pragma") != "no-cache" || resp.Header.Get("Expires") != "0" {
			t.Errorf("GET %s missing Pragma/Expires no-cache headers", p)
		}
	}
}

func TestIndexCacheBustingMatchesVersion(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	for _, asset := range []string{"/overlay.css", "/parser.js", "/app.js", "/icon.png"} {
		want := asset + "?v=" + version.AppVersion
		if !strings.Contains(html, `"`+want+`"`) {
			t.Errorf("index.html missing cache-busting reference %s", want)
		}
	}
	if !regexp.MustCompile(`<img class="app-icon"[^>]*width="22" height="22"`).MatchString(html) {
		t.Error("app-icon img must carry explicit width/height 22 attributes")
	}
	if !strings.Contains(html, `<details class="exp-advanced">`) {
		t.Error("manual experience controls should be inside collapsed exp-advanced details")
	}
}

func TestOverlayCSSBracesBalancedAndRulesTopLevel(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "overlay.css"))
	if err != nil {
		t.Fatal(err)
	}
	css := regexp.MustCompile("(?s)/[*].*?[*]/").ReplaceAllString(string(b), "")
	depth := 0
	for i, ch := range css {
		switch ch {
		case '{':
			depth++
		case '}':
			depth--
		}
		if depth < 0 {
			t.Fatalf("unexpected closing brace at byte %d", i)
		}
		if depth > 1 {
			t.Fatalf("unexpected nesting (unclosed rule?) at byte %d", i)
		}
	}
	if depth != 0 {
		t.Fatalf("unbalanced braces in overlay.css: depth %d", depth)
	}
}
