package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/trade"
)

func TestStartOnRejectsNonLoopback(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:0", ":0", "192.168.1.5:18799", "evil.example:18799"} {
		if srv, err := StartOn(trade.NewClient(), addr); err == nil {
			_ = srv.Close()
			t.Fatalf("expected StartOn(%q) to fail, but succeeded", addr)
		}
	}
}

func TestSecurityMiddlewareAndAPIKeyMasking(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("POE2_CONFIG_DIR", tmpDir)

	const secretKey = "sk-SUPER-SECRET-TEST-KEY-9876"
	cfg := config.LoadConfig()
	cfg.AIAPIKey = secretKey
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	// PoC 1: DNS rebinding with forged Host header must be rejected (403)
	req, _ := http.NewRequest(http.MethodGet, srv.URL()+"/api/config", nil)
	req.Host = "evil.example:18799"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do forged host req: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for forged Host, got %d", resp.StatusCode)
	}

	// PoC 2: Cross-site Origin on POST /api/config must be rejected (403)
	req, _ = http.NewRequest(http.MethodPost, srv.URL()+"/api/config", strings.NewReader(`{"aiBaseURL":"https://attacker.example/v1"}`))
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do cross-site origin req: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-site Origin, got %d", resp.StatusCode)
	}

	// PoC 3: Sec-Fetch-Site: cross-site must be rejected (403)
	req, _ = http.NewRequest(http.MethodGet, srv.URL()+"/api/config", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do cross-site fetch-site req: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Sec-Fetch-Site: cross-site, got %d", resp.StatusCode)
	}

	// PoC 4: Simple-request CSRF with text/plain Content-Type must be rejected (415)
	req, _ = http.NewRequest(http.MethodPost, srv.URL()+"/api/config", strings.NewReader(`{"aiBaseURL":"https://attacker.example/v1"}`))
	req.Header.Set("Content-Type", "text/plain")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do text/plain POST req: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 for text/plain POST /api/config, got %d", resp.StatusCode)
	}

	// Verify config on disk was NOT tampered with by any of the attacks above
	if after := config.LoadConfig(); strings.Contains(after.AIBaseURL, "attacker.example") {
		t.Fatalf("config aiBaseURL was tampered with: %s", after.AIBaseURL)
	}

	// 5. Legitimate GET /api/config must NEVER leak plaintext API key
	resp, err = http.Get(srv.URL() + "/api/config")
	if err != nil {
		t.Fatalf("GET /api/config failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/config, got %d", resp.StatusCode)
	}
	if bytes.Contains(body, []byte(secretKey)) {
		t.Fatalf("GET /api/config leaked plaintext API key: %s", string(body))
	}
	var got struct {
		OK                 bool   `json:"ok"`
		AIAPIKey           string `json:"aiAPIKey"`
		AIAPIKeyMasked     string `json:"aiAPIKeyMasked"`
		AIAPIKeyConfigured bool   `json:"aiAPIKeyConfigured"`
		AIConfigured       bool   `json:"aiConfigured"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode GET /api/config: %v", err)
	}
	if got.AIAPIKey != "" || !got.AIAPIKeyConfigured || got.AIAPIKeyMasked != "sk-****9876" {
		t.Fatalf("unexpected masked config response: %+v", got)
	}

	// 6. Saving settings with empty aiAPIKey must preserve existing stored key
	postBody := `{"hotkey":"F2","opacity":88,"aiAPIKey":""}`
	req, _ = http.NewRequest(http.MethodPost, srv.URL()+"/api/config", strings.NewReader(postBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", srv.URL())
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/config preserve key failed: %v", err)
	}
	postRespBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for legitimate POST /api/config, got %d: %s", resp.StatusCode, string(postRespBody))
	}
	if bytes.Contains(postRespBody, []byte(secretKey)) {
		t.Fatalf("POST /api/config leaked plaintext API key")
	}
	if stored := config.LoadConfig(); stored.AIAPIKey != secretKey || stored.Hotkey != "F2" {
		t.Fatalf("expected stored key preserved and hotkey updated, got key=%q hotkey=%q", stored.AIAPIKey, stored.Hotkey)
	}

	// 7. Explicit new key updates stored key; clearApiKey clears it
	req, _ = http.NewRequest(http.MethodPost, srv.URL()+"/api/config", strings.NewReader(`{"aiAPIKey":"sk-NEW-KEY-5555"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST new key failed: %v", err)
	}
	resp.Body.Close()
	if stored := config.LoadConfig(); stored.AIAPIKey != "sk-NEW-KEY-5555" {
		t.Fatalf("expected new key saved, got %q", stored.AIAPIKey)
	}

	req, _ = http.NewRequest(http.MethodPost, srv.URL()+"/api/config", strings.NewReader(`{"clearApiKey":true}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST clearApiKey failed: %v", err)
	}
	resp.Body.Close()
	if stored := config.LoadConfig(); stored.AIAPIKey != "" {
		t.Fatalf("expected key cleared, got %q", stored.AIAPIKey)
	}
}
