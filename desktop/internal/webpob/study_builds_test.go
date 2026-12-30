package webpob

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const fakeStudyPoB = "eNqrVkrLz1eyUkpKLFKyUjJUslJKSi0uATKNlKwUq1WslHQU7BxCFz9HIN9gydL19HawUq5WslJKSi0sSc1MUqlWslHQU7BxCFz9HIN9gydL19HawUqwE="

func withStudyFetch(t *testing.T, fn studyFetcher) {
	t.Helper()
	prevFetch := studyLiveFetch
	prevGap := studyMinGap
	resetStudyStateForTest()
	studyMinGap = 0
	if fn != nil {
		studyLiveFetch = fn
	}
	t.Cleanup(func() {
		studyLiveFetch = prevFetch
		studyMinGap = prevGap
		resetStudyStateForTest()
	})
}

func TestStudyBuildsStripsImportablePoBCode(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	html := `<!doctype html><html><head></head><body><script id="__NEXT_DATA__" type="application/json">` +
		`{"props":{"pageProps":{"builds":[{"skill":"Galvanic Shards","class":"Mercenary","ascendancy":"Witchhunter","supports":["Nova Projectiles II","Lightning Penetration"],"uniques":["Stormcharger"],"dps":180000,"life":2200,"pob":"` + fakeStudyPoB + `","code":"` + fakeStudyPoB + `","importCode":"` + fakeStudyPoB + `"}]}}}` +
		`</script></body></html>`
	var fetched []string
	withStudyFetch(t, func(_ context.Context, rawURL string) (int, []byte, error) {
		fetched = append(fetched, rawURL)
		if strings.Contains(rawURL, "/api/protected") {
			t.Fatalf("must not call protected API: %s", rawURL)
		}
		if rawURL != studyPublicBuildsURL {
			t.Fatalf("must fetch public builds page, got %s", rawURL)
		}
		return 200, []byte(html), nil
	})
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolStudyBuilds, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "電能碎片",
		"url":        "https://poe.ninja/api/protected/poe2/builds",
		"code":       fakeStudyPoB,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(fetched) != 1 {
		t.Fatalf("fetch count %d urls %v", len(fetched), fetched)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("study should succeed: %#v", out)
	}
	if asBool(out["importable"]) {
		t.Fatal("study must not be importable")
	}
	blob, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	text := string(blob)
	for _, bad := range []string{fakeStudyPoB, "eNq", `"pob"`, `"code"`, `"importCode"`, "pob://", "<Build"} {
		if strings.Contains(text, bad) {
			t.Fatalf("study output leaked importable material %q: %s", bad, text)
		}
	}
	if _, ok := out["xml"]; ok {
		t.Fatal("study must not return xml")
	}
	if toolWritesBuild(ToolStudyBuilds) {
		t.Fatal("webpob_study_builds must be inspect-only")
	}
	samples, _ := out["samples"].([]any)
	if len(samples) == 0 {
		if rows, ok := out["samples"].([]map[string]any); ok {
			samples = make([]any, len(rows))
			for i, r := range rows {
				samples[i] = r
			}
		}
	}
	if len(samples) == 0 {
		t.Fatalf("expected parsed public samples, got %#v", out)
	}
}

func TestStudyBuildsCloudflareLeavesNoInventedBuilds(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	withStudyFetch(t, func(_ context.Context, rawURL string) (int, []byte, error) {
		if strings.Contains(rawURL, "/api/protected") {
			t.Fatalf("must not call protected API: %s", rawURL)
		}
		return 403, []byte(`<!doctype html><html><body>Just a moment... cf-mitigated: challenge</body></html>`), nil
	})
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolStudyBuilds, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "電能碎片",
		"playstyle":  "projectile",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["reachable"]) {
		t.Fatalf("403 must not claim reachable: %#v", out)
	}
	if _, ok := out["samples"]; ok {
		t.Fatalf("must not invent sample builds when blocked: %#v", out["samples"])
	}
	if asBool(out["importable"]) {
		t.Fatal("blocked study must not be importable")
	}
	errText := asString(out["error"])
	if !strings.Contains(errText, "poe.ninja") || !strings.Contains(errText, "無法連線") {
		t.Fatalf("must fail clearly: %s", errText)
	}
	local, _ := out["localMechanics"].(map[string]any)
	if local == nil {
		t.Fatalf("blocked fetch must still return localMechanics: %#v", out)
	}
}

func TestStudyURLForbiddenRejectsProtectedAPI(t *testing.T) {
	if !studyURLForbidden("https://poe.ninja/api/protected/poe2/builds") {
		t.Fatal("protected API must be forbidden")
	}
	if !studyURLForbidden("https://evil.example/poe2/builds") {
		t.Fatal("non-ninja host must be forbidden")
	}
	if studyURLForbidden(studyPublicBuildsURL) {
		t.Fatal("public builds page must be allowed")
	}
	_, _, err := httpStudyFetch(context.Background(), "https://poe.ninja/api/protected/poe2/builds")
	if err == nil {
		t.Fatal("httpStudyFetch must refuse protected URLs without requesting them")
	}
}
