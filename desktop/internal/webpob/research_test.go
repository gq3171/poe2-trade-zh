package webpob

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResearchFindsEmbeddedHeraldWithoutFetch(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	prev := researchLiveFetch
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		t.Fatalf("settled embedded lookup must not fetch, url=%s", rawURL)
		return 0, nil, nil
	}
	defer func() { researchLiveFetch = prev }()

	dir := t.TempDir()
	prevStore := UseResearchStore(OpenResearchStore(filepath.Join(dir, "research.json")))
	defer UseResearchStore(prevStore)

	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolResearch, map[string]any{"query": "閃電之捷"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("research must succeed, got %#v", out)
	}
	if toolWritesBuild(ToolResearch) || !toolInspectsOnly(ToolResearch) {
		t.Fatal("webpob_research must be inspect-only and must not dirty the build")
	}
	if !asBool(out["settled"]) {
		t.Fatalf("named skill with description should settle embedded, got %#v", out)
	}
	emb, _ := out["embedded"].([]map[string]any)
	if len(emb) == 0 {
		if raw, ok := out["embedded"].([]any); ok {
			if len(raw) == 0 {
				t.Fatalf("embedded hits missing, got %#v", out)
			}
		} else {
			t.Fatalf("embedded hits missing, got %#v", out)
		}
	}
	blob := strings.ToLower(strings.TrimSpace(asString(out["query"])) + formatAny(out["embedded"]))
	if !strings.Contains(blob, "shock") && !strings.Contains(formatAny(out["embedded"]), "感電") {
		t.Fatalf("embedded Herald text must mention shock, got %s", formatAny(out["embedded"]))
	}
}

func TestResearchFetchesPublicWhenUnsettledAndKeepsFinding(t *testing.T) {
	dir := t.TempDir()
	prevStore := UseResearchStore(OpenResearchStore(filepath.Join(dir, "research.json")))
	defer UseResearchStore(prevStore)

	prev := researchLiveFetch
	var fetched []string
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		fetched = append(fetched, rawURL)
		if researchURLForbidden(rawURL) {
			t.Fatalf("forbidden url %s", rawURL)
		}
		html := `<html><head><style>x{}</style></head><body><h1>Shock</h1><p>Lightning damage from hits contributes to Shock chance. All Damage from Hits Contributes to Shock Chance is an exception.</p></body></html>`
		return 200, []byte(html), nil
	}
	defer func() { researchLiveFetch = prev }()

	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolResearch, map[string]any{
		"query":   "how does shock chance work",
		"keep":    true,
		"finding": "預設擊中閃電傷害累積感電；所有傷害作用於感電機率是例外。",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) || !asBool(out["kept"]) {
		t.Fatalf("must keep finding, got %#v", out)
	}
	if len(fetched) == 0 {
		t.Fatal("unsettled question must fetch public pages")
	}
	pub := formatAny(out["public"])
	if !strings.Contains(pub, "https://") || !strings.Contains(pub, "Shock") && !strings.Contains(pub, "shock") {
		t.Fatalf("public pages must include URL and source text, got %s", pub)
	}

	again, err := sess.Call(ToolResearch, map[string]any{"query": "how does shock chance work"})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(again["reused"]) {
		t.Fatalf("later lookup must reuse stored finding, got %#v", again)
	}
	mem := formatAny(again["rememberedFinding"])
	if !strings.Contains(mem, "感電") {
		t.Fatalf("stored finding must keep the verified summary, got %s", mem)
	}

	b, err := os.ReadFile(filepath.Join(dir, "research.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "how does shock chance work") || !strings.Contains(string(b), "https://") {
		t.Fatalf("disk store must keep query, finding, and source url, got %s", b)
	}
}

func TestResearchConflictLooksAgain(t *testing.T) {
	dir := t.TempDir()
	store := OpenResearchStore(filepath.Join(dir, "research.json"))
	store.remember(ResearchFinding{
		Query:       "shock chance",
		QueryKey:    researchQueryKey("shock chance"),
		Finding:     "old memory",
		Source:      "public",
		URL:         "https://poe2db.tw/us/Shock",
		Excerpt:     "old excerpt about freeze only",
		ExcerptHash: excerptHash("old excerpt about freeze only"),
	})
	prevStore := UseResearchStore(store)
	defer UseResearchStore(prevStore)

	prev := researchLiveFetch
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		return 200, []byte(`<html><body>Lightning damage from hits contributes to Shock chance. New text.</body></html>`), nil
	}
	defer func() { researchLiveFetch = prev }()

	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolResearch, map[string]any{"query": "shock chance", "fetch": true})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["conflict"]) {
		t.Fatalf("changed public text must conflict with stored memory, got %#v", out)
	}
	if asBool(out["reused"]) {
		t.Fatal("conflict must not trust memory")
	}
	if !strings.Contains(asString(out["hint"]), "不要死記") {
		t.Fatalf("hint must tell the agent to look again, got %#v", out)
	}
}

func TestResearchRefusesUnknownHostAndDoesNotBlock(t *testing.T) {
	if researchURLForbidden("https://poe2db.tw/us/Shock") {
		t.Fatal("poe2db.tw must be allowed")
	}
	if researchURLForbidden("https://www.poe2wiki.net/wiki/Shock") {
		t.Fatal("poe2wiki.net must be allowed")
	}
	if !researchURLForbidden("https://evil.example/shock") {
		t.Fatal("unknown hosts must be refused")
	}
	h := NewHub()
	sess := h.ensureMCP()
	live := sess.live()
	out, err := sess.Call(ToolResearch, map[string]any{
		"query": "Explosive Grenade",
		"url":   "https://evil.example/shock",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("bad url must not fail the tool as a write block, got %#v", out)
	}
	if asString(out["urlRefused"]) == "" {
		t.Fatalf("must report refused url, got %#v", out)
	}
	if sess.live().Level != live.Level {
		t.Fatal("research must not edit the build")
	}
}

func TestResearchEmptyQueryListsStore(t *testing.T) {
	dir := t.TempDir()
	store := OpenResearchStore(filepath.Join(dir, "research.json"))
	store.remember(ResearchFinding{Query: "shock", QueryKey: "shock", Finding: "感電", Source: "embedded"})
	prevStore := UseResearchStore(store)
	defer UseResearchStore(prevStore)
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolResearch, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(out["ok"]) {
		t.Fatalf("empty query lists memory, got %#v", out)
	}
	if !strings.Contains(formatAny(out["remembered"]), "感電") {
		t.Fatalf("must list stored findings, got %#v", out)
	}
}

func formatAny(v any) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.Join(strings.Fields(stringify(v)), " "), "  ", " "))
}

func stringify(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []map[string]any:
		var b strings.Builder
		for _, m := range t {
			b.WriteString(stringify(m))
			b.WriteByte(' ')
		}
		return b.String()
	case []any:
		var b strings.Builder
		for _, x := range t {
			b.WriteString(stringify(x))
			b.WriteByte(' ')
		}
		return b.String()
	case map[string]any:
		var b strings.Builder
		for k, x := range t {
			b.WriteString(k)
			b.WriteByte('=')
			b.WriteString(stringify(x))
			b.WriteByte(' ')
		}
		return b.String()
	default:
		return asString(v)
	}
}
