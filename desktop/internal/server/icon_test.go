package server

import (
	"bytes"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"poe2-price-checker/internal/trade"
)

func TestOverlayIconIsServed(t *testing.T) {
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	indexResp, err := http.Get(srv.URL() + "/")
	if err != nil {
		t.Fatal(err)
	}
	indexBody, _ := io.ReadAll(indexResp.Body)
	indexResp.Body.Close()
	m := regexp.MustCompile(`<img[^>]*class="app-icon"[^>]*src="([^"]+)"`).FindSubmatch(indexBody)
	if m == nil {
		t.Fatal("index.html has no app-icon img")
	}
	src := string(m[1])
	if src != "/icon.png" && !strings.HasPrefix(src, "/icon.png?") {
		t.Fatalf("app icon src = %q, want /icon.png", src)
	}

	resp, err := http.Get(srv.URL() + src)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status=%d", src, resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("Content-Type=%q", ct)
	}
	if !bytes.HasPrefix(body, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("response is not a PNG, len=%d", len(body))
	}
}
