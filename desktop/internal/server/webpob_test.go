package server

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"poe2-price-checker/internal/trade"
)

func TestWebPoBStaticIsLocalAndNotPublicSite(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	resp, err := http.Get(srv.URL() + "/webpob/?lang=zh-TW")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /webpob/ status %d", resp.StatusCode)
	}
	html := string(body)
	if !strings.Contains(html, "流亡估價師") {
		t.Fatal("local window must brand 流亡估價師")
	}
	if !strings.Contains(html, "/webpob/assets/") {
		t.Fatal("index must load assets from /webpob/, not the public site")
	}
	if strings.Contains(html, "https://webpob.pages.dev") {
		t.Fatal("local index must not point at the public WebPoB site")
	}
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
		if strings.Contains(html, bad) {
			t.Errorf("forbidden name %q", bad)
		}
	}

	man, err := http.Get(srv.URL() + "/webpob/data/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(man.Body)
	man.Body.Close()
	if man.StatusCode != http.StatusOK {
		t.Fatalf("GET manifest status %d", man.StatusCode)
	}
	if !strings.Contains(string(raw), `"poe2"`) || !strings.Contains(string(raw), "poe2-tree-1_0.json") {
		t.Fatal("embedded manifest must include PoE2 1.0 tree data")
	}
}

func TestWebPoBDemoPushesSequentialAgentSteps(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	var mu sync.Mutex
	var actions []string
	srv.SetWindowHandler(func(action, rawURL string) {
		mu.Lock()
		actions = append(actions, action)
		mu.Unlock()
	})

	resp, err := http.Post(srv.URL()+"/api/webpob/demo", "application/json", strings.NewReader(`{"delayMs":5}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("demo status %d body %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"demo":true`) || !strings.Contains(string(body), "完整自動配裝產生器") {
		t.Fatalf("demo response missing honesty note: %s", body)
	}

	deadline := time.Now().Add(2 * time.Second)
	var pending struct {
		OK       bool `json:"ok"`
		Commands []struct {
			Seq     int    `json:"seq"`
			Kind    string `json:"kind"`
			TitleTW string `json:"titleTw"`
			XML     string `json:"xml"`
			Tab     string `json:"tab"`
		} `json:"commands"`
	}
	for {
		pr, err := http.Get(srv.URL() + "/api/webpob/pending?after=0")
		if err != nil {
			t.Fatal(err)
		}
		_ = json.NewDecoder(pr.Body).Decode(&pending)
		pr.Body.Close()
		if len(pending.Commands) == 7 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pending commands=%d want 7", len(pending.Commands))
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pending.Commands[0].Kind != "import_xml" || !strings.Contains(pending.Commands[0].XML, `className="Witch"`) {
		t.Fatalf("first command %+v", pending.Commands[0])
	}
	last := pending.Commands[6]
	if last.Tab != "items" || !strings.Contains(last.XML, `skillId="SparkPlayer"`) || !strings.Contains(last.XML, `name="Weapon 1"`) {
		t.Fatalf("last command %+v", last)
	}

	ack, err := http.Post(srv.URL()+"/api/webpob/ack", "application/json", strings.NewReader(`{"seq":3}`))
	if err != nil {
		t.Fatal(err)
	}
	ack.Body.Close()
	st, err := http.Get(srv.URL() + "/api/webpob/session")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(st.Body)
	st.Body.Close()
	if !strings.Contains(string(raw), `"appliedSeq":3`) {
		t.Fatalf("session after ack: %s", raw)
	}

	mu.Lock()
	defer mu.Unlock()
	joined := strings.Join(actions, ",")
	if !strings.Contains(joined, "open-webpob") {
		t.Fatalf("demo should open the local window, got %s", joined)
	}
}

func TestWebPoBOpenWindowAction(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	got := ""
	srv.SetWindowHandler(func(action, rawURL string) { got = action })
	resp, err := http.Post(srv.URL()+"/api/window/open-webpob", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || got != "open-webpob" {
		t.Fatalf("status=%d action=%q", resp.StatusCode, got)
	}
	pending, err := http.Get(srv.URL() + "/api/webpob/pending?after=0")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(pending.Body)
	pending.Body.Close()
	if !strings.Contains(string(raw), "Witch") || !strings.Contains(string(raw), "PathOfBuilding2") {
		t.Fatalf("opening the window should bootstrap a PoE2 build: %s", raw)
	}
}

func TestWebPoBLicenseFilesAndHostPatch(t *testing.T) {
	root := filepath.Join("..", "..", "third_party", "webpob")
	for _, name := range []string{"LICENSE", "NOTICE", "MODIFICATIONS.md", "UPSTREAM.txt"} {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
		text := string(b)
		if name == "LICENSE" && !strings.Contains(text, "Apache License") {
			t.Fatal("LICENSE is not Apache-2.0")
		}
		if name == "NOTICE" && !strings.Contains(text, "Grinding Gear Games") {
			t.Fatal("NOTICE must keep the GGG artwork disclaimer")
		}
		if name == "UPSTREAM.txt" && !strings.Contains(text, "6936e0a4ba5c44c6387a4b074752597247dc3e01") {
			t.Fatal("UPSTREAM.txt must pin the WebPoB commit")
		}
	}
	host, err := os.ReadFile(filepath.Join(root, "patches", "apps", "web", "src", "host", "exileValuerHost.ts"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(host)
	for _, want := range []string{"/api/webpob/pending", "replaceBuild", "importBuildInWorker", "流亡估價師", "zh-TW"} {
		if !strings.Contains(src, want) {
			t.Errorf("host patch missing %q", want)
		}
	}
	if strings.Contains(src, "location.href") && strings.Contains(src, "webpob.pages.dev") {
		t.Error("host patch must not navigate to the public site")
	}
	matches, err := filepath.Glob(filepath.Join("..", "..", "web", "webpob", "app", "assets", "index-*.js"))
	if err != nil || len(matches) == 0 {
		t.Fatalf("embedded WebPoB index bundle missing: %v %v", matches, err)
	}
	bundle, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	js := string(bundle)
	for _, want := range []string{"/api/webpob/pending", "__exileValuerWebPoB", "replaceBuild", "流亡估價師"} {
		if !strings.Contains(js, want) {
			t.Errorf("embedded WebPoB bundle missing host bridge %q", want)
		}
	}
	if strings.Contains(js, "location.href") && strings.Contains(js, "webpob.pages.dev") {
		t.Error("embedded bundle must not navigate to the public site")
	}
}

func TestOverlayMentionsLocalWebPoBWindow(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	for _, want := range []string{"/api/webpob/open", "/api/webpob/demo", "開啟本機配裝視窗", "讓 Agent 逐步配裝", "完整自動配裝產生器尚未接入"} {
		if !strings.Contains(src, want) {
			t.Errorf("app.js missing %q", want)
		}
	}
	win, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	wsrc := string(win)
	for _, want := range []string{"openWebPoBWindow", "/webpob/?lang=zh-TW", "kickWebPoBHost", "本機配裝視窗"} {
		if !strings.Contains(wsrc, want) {
			t.Errorf("app_windows.go missing %q", want)
		}
	}
	if strings.Contains(wsrc, "https://webpob.pages.dev") {
		t.Error("Windows host must not open the public WebPoB website")
	}
}
