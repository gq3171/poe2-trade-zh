package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"poe2-price-checker/internal/trade"
	"poe2-price-checker/internal/version"
)

func TestStatusAndConfigReturnAppVersion(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	for _, ep := range []string{"/api/status", "/api/config"} {
		resp, err := http.Get(srv.URL() + ep)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if out["version"] != version.AppVersion || version.AppVersion != "2.7.2" {
			t.Errorf("%s version = %v, want %s", ep, out["version"], version.AppVersion)
		}
	}
}
