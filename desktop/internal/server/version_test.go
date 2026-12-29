package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
		if out["version"] != version.AppVersion || version.AppVersion != "3.4.17" {
			t.Errorf("%s version = %v, want %s", ep, out["version"], version.AppVersion)
		}
	}
}

func TestInstallerVersionMatchesAppVersion(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "installer", "exile_appraiser.nsi"))
	if err != nil {
		t.Fatal(err)
	}
	nsi := string(b)
	v := version.AppVersion
	for _, want := range []string{
		`OutFile "../ExileAppraiser-Setup-Full-v` + v + `.exe"`,
		`OutFile "../ExileAppraiser-Setup-v` + v + `.exe"`,
		`VIProductVersion "` + v + `.0"`,
		`VIAddVersionKey "FileVersion" "` + v + `.0"`,
		`VIAddVersionKey "ProductVersion" "` + v + `.0"`,
		`"DisplayVersion" "` + v + `"`,
	} {
		if !strings.Contains(nsi, want) {
			t.Errorf("installer missing %s", want)
		}
	}
	if strings.Contains(nsi, "3.1.11") {
		t.Error("installer still pins PR #7 v3.1.11")
	}
	for _, stale := range []string{"3.1.13", "3.1.14", "3.1.15", "3.1.16", "3.1.17", "3.1.18", "3.2.0", "3.3.0", "3.4.0", "3.4.1", "3.4.2", "3.4.3", "3.4.4", "3.4.10", "3.4.11", "3.4.12", "3.4.13"} {
		if strings.HasPrefix(v, stale) {
			continue
		}
		if strings.Contains(nsi, stale) {
			t.Errorf("installer still pins published-build leftover %s; want %s", stale, v)
		}
	}
}
