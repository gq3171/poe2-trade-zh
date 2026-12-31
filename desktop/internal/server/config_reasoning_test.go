package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/trade"
)

func TestAIReasoningEffortConfigAPI(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	cfg := config.LoadConfig()
	cfg.AIAPIKey = "sk-test"
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	body, _ := json.Marshal(map[string]any{"aiReasoningEffort": "xhigh"})
	req, _ := http.NewRequest(http.MethodPost, srv.URL()+"/api/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", srv.URL())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("POST status=%d body=%v", resp.StatusCode, out)
	}
	if out["aiReasoningEffort"] != "xhigh" {
		t.Fatalf("POST aiReasoningEffort=%v want xhigh", out["aiReasoningEffort"])
	}

	got, err := http.Get(srv.URL() + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	defer got.Body.Close()
	var read map[string]any
	if err := json.NewDecoder(got.Body).Decode(&read); err != nil {
		t.Fatal(err)
	}
	if read["aiReasoningEffort"] != "xhigh" {
		t.Fatalf("GET aiReasoningEffort=%v want xhigh", read["aiReasoningEffort"])
	}
	if config.LoadConfig().AIReasoningEffort != "xhigh" {
		t.Fatalf("persisted AIReasoningEffort=%q", config.LoadConfig().AIReasoningEffort)
	}
}
