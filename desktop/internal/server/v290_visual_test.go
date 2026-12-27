package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"poe2-price-checker/internal/trade"
)

func TestV290VisualVerify(t *testing.T) {
	if os.Getenv("RUN_V290_VISUAL") != "1" {
		t.Skip("set RUN_V290_VISUAL=1 to run headless Chrome visual verification")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	mockGGG := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/data/leagues"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": []map[string]any{{"id": "Conquerors of Wraeclast", "realm": "poe2"}},
			})
		case strings.Contains(r.URL.Path, "/search/"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "q290",
				"total":  18,
				"result": []string{"b1", "b2", "b3", "r1", "r2", "r3", "r4", "r5"},
			})
		case strings.Contains(r.URL.Path, "/fetch/"):
			mkRow := func(id string, amt float64, acc string) map[string]any {
				return map[string]any{
					"id": id,
					"listing": map[string]any{
						"indexed": now,
						"method":  "psapi",
						"price":   map[string]any{"type": "~b/o", "amount": amt, "currency": "exalted"},
						"account": map[string]any{"name": acc, "lastCharacterName": acc, "online": map[string]any{"league": "Conquerors of Wraeclast"}},
					},
					"item": map[string]any{
						"name":         "雷霆 碎骨者",
						"typeLine":     "玄鐵重錘",
						"ilvl":         82,
						"extended":     map[string]any{"dps": 480},
						"explicitMods": []string{"118% increased Physical Damage", "Adds 20 to 38 Physical Damage", "15% increased Attack Speed"},
					},
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": []any{
					mkRow("b1", 1, "PriceFixerA"),
					mkRow("b2", 1, "PriceFixerB"),
					mkRow("b3", 1, "PriceFixerC"),
					mkRow("r1", 18, "ExileOne"),
					mkRow("r2", 20, "ExileTwo"),
					mkRow("r3", 22, "ExileThree"),
					mkRow("r4", 25, "ExileFour"),
					mkRow("r5", 28, "ExileFive"),
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockGGG.Close()

	client := trade.NewClient()
	client.BaseURL = mockGGG.URL
	srv, err := Start(client)
	if err != nil {
		t.Fatalf("server.New failed: %v", err)
	}
	defer srv.Close()

	rootDir := filepath.Join("..", "..")
	outDesktop := filepath.Join(rootDir, "overlay_v290_desktop.png")
	outCompact := filepath.Join(rootDir, "overlay_v290_compact.png")

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join(rootDir, "tests", "verify_v290_ui.mjs"), srv.URL(), outDesktop, outCompact)
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("verify_v290_ui.mjs failed: %v", err)
	}
}
