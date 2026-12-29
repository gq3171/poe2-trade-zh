package server

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"poe2-price-checker/internal/buywatch"
	"poe2-price-checker/internal/tablet"
	"poe2-price-checker/internal/trade"
	"poe2-price-checker/internal/version"
)

func TestV331TabletBatchAndBuyWatchPassSecurityMiddleware(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()
	base := srv.URL()

	// Missing Content-Type is still 415 (CSRF check not weakened).
	noCT, _ := http.NewRequest(http.MethodPost, base+"/api/tablet/batch", nil)
	resp, err := http.DefaultClient.Do(noCT)
	if err != nil {
		t.Fatalf("POST batch without Content-Type: %v", err)
	}
	plain, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 without Content-Type, got %d body=%s", resp.StatusCode, plain)
	}
	if !strings.Contains(string(plain), "unsupported media type") {
		t.Fatalf("expected plain-text unsupported media type, got %q", plain)
	}
	if json.Valid(plain) {
		t.Fatal("415 body must not be JSON; that is what the overlay used to parse")
	}

	doJSON := func(method, path string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp
	}

	// 加入批次
	resp = doJSON(http.MethodPost, "/api/tablet/batch")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/tablet/batch with JSON Content-Type: %d %s", resp.StatusCode, body)
	}
	var batch tablet.BatchSummary
	if err := json.Unmarshal(body, &batch); err != nil {
		t.Fatalf("POST batch JSON: %v body=%s", err, body)
	}
	if !batch.OK {
		t.Fatalf("POST batch ok=false: %+v", batch)
	}

	// 清空批次
	resp = doJSON(http.MethodDelete, "/api/tablet/batch")
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/tablet/batch with JSON Content-Type: %d %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &batch); err != nil {
		t.Fatalf("DELETE batch JSON: %v body=%s", err, body)
	}
	if !batch.OK {
		t.Fatalf("DELETE batch ok=false: %+v", batch)
	}

	// DELETE /api/buywatch through middleware (add locally so we do not kick Trade2).
	wch := srv.buyWatchSvc().Add("Conquerors of Wraeclast", "胸甲 最高 20 崇高石")
	if wch.ID == "" {
		t.Fatal("expected watch id")
	}
	resp = doJSON(http.MethodDelete, "/api/buywatch?id="+wch.ID)
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/buywatch with JSON Content-Type: %d %s", resp.StatusCode, body)
	}
	var list buywatch.ListResponse
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("DELETE buywatch JSON: %v body=%s", err, body)
	}
	if !list.OK {
		t.Fatalf("DELETE buywatch ok=false: %+v", list)
	}
	for _, w := range list.Watches {
		if w.ID == wch.ID {
			t.Fatalf("watch %s still listed after DELETE", wch.ID)
		}
	}

	// GET is not a write: opening 碑牌 would be fine even if it loaded the batch.
	resp, err = http.Get(base + "/api/tablet/batch")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !json.Valid(body) {
		t.Fatalf("GET /api/tablet/batch: %d %s", resp.StatusCode, body)
	}
}

func TestV331DecisionsJSSendsJSONAndHidesRawParseError(t *testing.T) {
	if version.AppVersion != "3.4.17" {
		t.Fatalf("AppVersion = %q, want 3.4.17", version.AppVersion)
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "decisions.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
		if strings.Contains(src, bad) {
			t.Errorf("forbidden %q", bad)
		}
	}
	if strings.Contains(src, "resp.json()") {
		t.Fatal("decisions.js must not call resp.json(); that surfaces Unexpected token on plain-text 415")
	}
	for _, need := range []string{
		"const JSON_HEADERS = { 'Content-Type': 'application/json' }",
		"async function readAPIJSON(resp)",
		"伺服器回傳不是 JSON（HTTP ' + resp.status + '）",
		"fetch('/api/tablet/batch', { method: 'POST', headers: JSON_HEADERS }",
		"fetch('/api/tablet/batch', { method: 'DELETE', headers: JSON_HEADERS }",
		"method: 'DELETE', headers: JSON_HEADERS",
		"/api/buywatch?id=",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("decisions.js missing %q", need)
		}
	}
	if strings.Contains(src, "{ method: 'POST' }") || strings.Contains(src, "{ method: 'DELETE' }") {
		t.Fatal("state-changing fetch must send JSON_HEADERS, not a bare method")
	}

	renderStart := strings.Index(src, "function renderTablet()")
	renderEnd := strings.Index(src, "function renderWaystone()")
	if renderStart < 0 || renderEnd <= renderStart {
		t.Fatal("missing renderTablet/renderWaystone")
	}
	if strings.Contains(src[renderStart:renderEnd], "fetch(") {
		t.Fatal("merely opening the 碑牌 tab (renderTablet) must not fetch")
	}
	if !strings.Contains(src, "window.__POE2_RENDER_TABLET__ = renderTablet") {
		t.Fatal("tab open must stay a local render")
	}
	if !strings.Contains(src, "window.__POE2_TABLET_LOAD_ITEM__ = loadTabletText") {
		t.Fatal("copying a tablet must go through loadTabletText")
	}
	decide := src[strings.Index(src, "async function decideTablet") : strings.Index(src, "async function addTabletBatch")]
	if !strings.Contains(decide, "headers: JSON_HEADERS") {
		t.Fatal("copying a tablet (POST /api/tablet/decide) must send application/json")
	}

	jsPath, err := filepath.Abs(filepath.Join("..", "..", "web", "assets", "decisions.js"))
	if err != nil {
		t.Fatal(err)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("node is required to execute readAPIJSON")
	}
	script := `
const fs = require('fs');
const src = fs.readFileSync(process.env.DECISIONS_JS, 'utf8');
const m = src.match(/async function readAPIJSON\(resp\) \{[\s\S]*?\n  \}\n/);
if (!m) { console.error('missing readAPIJSON'); process.exit(2); }
eval(m[0]);
(async () => {
  const fake = { status: 415, ok: false, text: async () => 'unsupported media type' };
  try {
    await readAPIJSON(fake);
    console.error('UNEXPECTED_OK');
    process.exit(1);
  } catch (e) {
    const msg = String((e && e.message) || e);
    if (/Unexpected token|unsupported media type|is not valid JSON/i.test(msg)) {
      console.error('RAW:' + msg);
      process.exit(1);
    }
    if (!msg.includes('不是 JSON')) {
      console.error('NOT_ZH:' + msg);
      process.exit(1);
    }
    process.stdout.write(msg);
  }
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd := exec.Command(node, "-e", script)
	cmd.Env = append(os.Environ(), "DECISIONS_JS="+jsPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("readAPIJSON node: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "Unexpected token") || strings.Contains(string(out), "unsupported media type") {
		t.Fatalf("non-JSON error shown raw: %s", out)
	}
	if !strings.Contains(string(out), "不是 JSON") {
		t.Fatalf("expected Traditional Chinese JSON error, got %s", out)
	}
}
