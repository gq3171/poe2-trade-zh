package webpob

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fakeStudyPoB = "eNqrVkrLz1eyUkpKLFKyUjJUslJKSi0uATKNlKwUq1WslHQU7BxCFz9HIN9gydL19HawUq5WslJKSi0sSc1MUqlWslHQU7BxCFz9HIN9gydL19HawUqwE="

func withStudyFetch(t *testing.T, fn studyFetcher) {
	t.Helper()
	prevFetch := studyLiveFetch
	prevGap := studyMinGap
	prevRender := studyRenderPage
	resetStudyStateForTest()
	studyMinGap = 0
	studyRenderPage = func(context.Context, string) ([]byte, error) {
		return nil, nil
	}
	if fn != nil {
		studyLiveFetch = fn
	}
	t.Cleanup(func() {
		studyLiveFetch = prevFetch
		studyMinGap = prevGap
		studyRenderPage = prevRender
		resetStudyStateForTest()
	})
}

func studySnapshotHTML(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "poe_ninja_witchhunter_snapshot.html"))
	if err != nil {
		t.Fatal(err)
	}
	return b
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
		if !strings.Contains(rawURL, "poe.ninja/poe2/builds") {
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

func TestStudyEmpty200ShellFallsBackToCache(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	shell := []byte(`<!doctype html><html><head>
<script src="https://challenges.cloudflare.com/turnstile/v0/api.js"></script>
<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{}}}</script>
</head><body><div id="__next"></div></body></html>`)
	if looksLikeCloudflareChallenge(200, shell) {
		t.Fatal("200 shell with an ordinary CF script is not a challenge")
	}
	if hasPublicBuildContent(shell) {
		t.Fatal("empty Next shell must not count as build content")
	}
	withStudyFetch(t, func(_ context.Context, rawURL string) (int, []byte, error) {
		if strings.Contains(rawURL, "/api/protected") {
			t.Fatalf("must not call protected API: %s", rawURL)
		}
		return 200, shell, nil
	})
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolStudyBuilds, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["reachable"]) {
		t.Fatalf("empty 200 shell must be unavailable: %#v", out)
	}
	if !asBool(out["cached"]) {
		t.Fatalf("empty 200 must return cached:true: %#v", out)
	}
	blob, _ := json.Marshal(out)
	text := strings.ToLower(string(blob))
	if !strings.Contains(text, "zensaki_cow") || !strings.Contains(text, "explosive grenade") {
		t.Fatalf("empty 200 must return recorded skill names: %s", blob)
	}
	if strings.Contains(string(blob), fakeStudyPoB) || strings.Contains(string(blob), "eNq") {
		t.Fatalf("leaked PoB: %s", blob)
	}
	if _, ok := out["xml"]; ok {
		t.Fatal("must not return xml")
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
		"skill":      "Explosive Grenade",
		"playstyle":  "projectile",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["reachable"]) {
		t.Fatalf("403 must not claim a live reachable fetch: %#v", out)
	}
	if !asBool(out["cached"]) {
		t.Fatalf("blocked Witchhunter study must return cached:true: %#v", out)
	}
	if asString(out["captured"]) != "2026-12-30" {
		t.Fatalf("captured = %q", out["captured"])
	}
	if asBool(out["importable"]) {
		t.Fatal("blocked study must not be importable")
	}
	errText := asString(out["error"])
	if !strings.Contains(errText, "poe.ninja") || !strings.Contains(errText, "擋住") {
		t.Fatalf("must say live fetch was blocked: %s", errText)
	}
	if !strings.Contains(errText, "2026-12-30") {
		t.Fatalf("must label cached date: %s", errText)
	}
	samples := studySampleMaps(out["samples"])
	if len(samples) == 0 {
		t.Fatalf("blocked Witchhunter fetch must return recorded observations, got %#v", out)
	}
	blob, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ToLower(string(blob))
	for _, want := range []string{"zensaki_cow", "explosive grenade", "elemental armament", "botiaraaaa", "permafrost bolts", "guobaoqing", "cyclone"} {
		if !strings.Contains(text, want) {
			t.Fatalf("cached observations missing %q: %s", want, blob)
		}
	}
	for _, bad := range []string{fakeStudyPoB, "eNq", `"pob"`, `"importCode"`, "pob://", "<build"} {
		if strings.Contains(text, strings.ToLower(bad)) {
			t.Fatalf("cached observations leaked importable material %q: %s", bad, blob)
		}
	}
	if _, ok := out["xml"]; ok {
		t.Fatal("must not return xml")
	}
	analysis, _ := out["analysis"].(map[string]any)
	if analysis == nil || !strings.Contains(asString(analysis["instruction"]), "不要") {
		t.Fatalf("must instruct not to copy: %#v", out["analysis"])
	}
	if !strings.Contains(asString(analysis["instruction"]), "參考") && !strings.Contains(asString(analysis["instruction"]), "分析") {
		t.Fatalf("analysis must say samples are references: %#v", analysis)
	}
	if !strings.Contains(asString(analysis["differences"]), "Zensaki") && !strings.Contains(asString(analysis["differences"]), "連擊") {
		t.Fatalf("analysis must compare samples: %#v", analysis["differences"])
	}
	unused := studyStringList(analysis["unusedInteractions"])
	if len(unused) == 0 {
		t.Fatalf("analysis must point out unused interactions: %#v", analysis)
	}
}

func TestStudyBlockedUnrelatedClassHasNoCache(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	withStudyFetch(t, func(_ context.Context, rawURL string) (int, []byte, error) {
		if strings.Contains(rawURL, "/api/protected") {
			t.Fatalf("must not call protected API: %s", rawURL)
		}
		return 403, []byte(`<!doctype html><html><head><title>Just a moment...</title></head><body>cf-mitigated: challenge</body></html>`), nil
	})
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolStudyBuilds, map[string]any{
		"class":      "Sorceress",
		"ascendancy": "Stormweaver",
		"skill":      "Arc",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["reachable"]) {
		t.Fatalf("403 must not claim reachable: %#v", out)
	}
	if asBool(out["cached"]) {
		t.Fatalf("unrelated class must not reuse Witchhunter cache: %#v", out)
	}
	if _, ok := out["samples"]; ok {
		t.Fatalf("must not invent other-class builds: %#v", out["samples"])
	}
	errText := asString(out["error"])
	if !strings.Contains(errText, "沒有符合") && !strings.Contains(errText, "觀察快取") {
		t.Fatalf("must say cache has no matching sample: %s", errText)
	}
	blob, _ := json.Marshal(out)
	if strings.Contains(string(blob), fakeStudyPoB) || strings.Contains(string(blob), "eNq") {
		t.Fatalf("leaked PoB: %s", blob)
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
	if studyURLForbidden("https://poe.ninja/poe2/builds/conquerorsofwraeclast?class=Witchhunter") {
		t.Fatal("league list page must be allowed")
	}
	if studyURLForbidden("https://poe.ninja/poe2/builds/conquerorsofwraeclast/character/overkiller14792-6885/Zensaki_CoW") {
		t.Fatal("public character page must be allowed")
	}
	_, _, err := httpStudyFetch(context.Background(), "https://poe.ninja/api/protected/poe2/builds")
	if err == nil {
		t.Fatal("httpStudyFetch must refuse protected URLs without requesting them")
	}
}

func studySampleMaps(v any) []map[string]any {
	if rows, ok := v.([]map[string]any); ok {
		return rows
	}
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, x := range raw {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func TestStudyOrdinaryCloudflareScriptIsNotChallenge(t *testing.T) {
	page := []byte(`<!doctype html><html><head>
<script src="https://challenges.cloudflare.com/turnstile/v0/api.js"></script>
<script src="https://poe.ninja/cdn-cgi/challenge-platform/scripts/jsd/main.js"></script>
</head><body><h2>Main Skills</h2><p>Explosive Grenade</p></body></html>`)
	if looksLikeCloudflareChallenge(200, page) {
		t.Fatal("ordinary Cloudflare script tags on a 200 page with build content must not be a challenge")
	}
	if !hasPublicBuildContent(page) {
		t.Fatal("Main Skills must count as build content")
	}
	justAMoment := []byte(`<!doctype html><html><head><title>Just a moment...</title></head><body>Enable JavaScript and cookies to continue</body></html>`)
	if !looksLikeCloudflareChallenge(200, justAMoment) {
		t.Fatal("Just a moment interstitial must be a challenge")
	}
	if !looksLikeCloudflareChallenge(403, page) {
		t.Fatal("HTTP 403 must be treated as blocked")
	}
}

func TestStudyParserExtractsSkillsFromPublicSnapshot(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	html := studySnapshotHTML(t)
	if looksLikeCloudflareChallenge(200, html) {
		t.Fatal("snapshot with a Cloudflare script and build content must not be a challenge")
	}
	if !hasPublicBuildContent(html) {
		t.Fatal("snapshot must count as public build content")
	}
	rows := parsePublicBuildPage(html, "Mercenary", "Explosive Grenade")
	var hit map[string]any
	for _, row := range rows {
		blob := strings.ToLower(asString(row["coreSkill"]) + " " + strings.Join(studyStringList(row["supportLinks"]), " "))
		if strings.Contains(blob, "explosive grenade") || strings.Contains(asString(row["character"]), "Zensaki") {
			hit = row
			break
		}
	}
	if hit == nil {
		t.Fatalf("parser must extract the snapshot character, got %#v", rows)
	}
	if asString(hit["character"]) != "Zensaki_CoW" {
		t.Fatalf("character = %q", hit["character"])
	}
	if asFloat(hit["level"]) != 99 {
		t.Fatalf("level = %v", hit["level"])
	}
	if !strings.EqualFold(asString(hit["ascendancy"]), "Witchhunter") {
		t.Fatalf("ascendancy = %q", hit["ascendancy"])
	}
	core := strings.ToLower(asString(hit["coreSkill"]))
	if !strings.Contains(core, "explosive grenade") {
		t.Fatalf("coreSkill = %q", hit["coreSkill"])
	}
	sup := strings.ToLower(strings.Join(studyStringList(hit["supportLinks"]), " | "))
	for _, want := range []string{"elemental armament", "short fuse", "fire attunement"} {
		if !strings.Contains(sup, want) {
			t.Fatalf("supports missing %q: %s", want, sup)
		}
	}
}

func TestStudyLivePublicPage(t *testing.T) {
	if os.Getenv("STUDY_LIVE") != "1" {
		t.Skip("set STUDY_LIVE=1 to hit public poe.ninja pages")
	}
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	resetStudyStateForTest()
	prevGap := studyMinGap
	studyMinGap = 0
	t.Cleanup(func() {
		studyMinGap = prevGap
		resetStudyStateForTest()
	})
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolStudyBuilds, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
	})
	if err != nil {
		t.Fatal(err)
	}
	blob, _ := json.Marshal(out)
	t.Logf("live study result: %s", blob)
	if asBool(out["importable"]) {
		t.Fatal("live study must not be importable")
	}
	if strings.Contains(string(blob), fakeStudyPoB) || strings.Contains(string(blob), "eNq") {
		t.Fatalf("leaked PoB: %s", blob)
	}
	samples := studySampleMaps(out["samples"])
	if asBool(out["reachable"]) && len(samples) == 0 {
		t.Log("reachable but no samples — empty public shell")
	}
	if !asBool(out["reachable"]) {
		if !asBool(out["cached"]) {
			t.Fatalf("blocked live fetch must fall back to dated cache or say none: %#v", out)
		}
		if len(samples) == 0 {
			t.Fatalf("Witchhunter blocked fetch must return recorded samples: %#v", out)
		}
	}
}

func TestStudyCloudflareScriptWithBuildsIsReachable(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	html := studySnapshotHTML(t)
	withStudyFetch(t, func(_ context.Context, rawURL string) (int, []byte, error) {
		if strings.Contains(rawURL, "/api/protected") {
			t.Fatalf("must not call protected API: %s", rawURL)
		}
		return 200, html, nil
	})
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolStudyBuilds, map[string]any{
		"class":      "Mercenary",
		"ascendancy": "Witchhunter",
		"skill":      "Explosive Grenade",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["reachable"]) {
		t.Fatalf("CF script + builds must be reachable: %#v", out)
	}
	if asBool(out["importable"]) {
		t.Fatal("must not be importable")
	}
	samples := studySampleMaps(out["samples"])
	if len(samples) == 0 {
		t.Fatalf("must return real public samples, got %#v", out)
	}
	found := false
	for _, row := range samples {
		if strings.Contains(strings.ToLower(asString(row["coreSkill"])), "explosive grenade") {
			found = true
			if !strings.Contains(strings.ToLower(strings.Join(studyStringList(row["supportLinks"]), " ")), "short fuse") {
				t.Fatalf("sample missing Short Fuse: %#v", row)
			}
		}
	}
	if !found {
		t.Fatalf("samples missing Explosive Grenade: %#v", samples)
	}
	blob, _ := json.Marshal(out)
	if strings.Contains(string(blob), fakeStudyPoB) || strings.Contains(string(blob), "eNq") {
		t.Fatalf("leaked PoB: %s", blob)
	}
}
