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
	ex := asString(out["excerpt"])
	if ex == "" {
		ex = formatAny(out)
	}
	if !strings.Contains(ex, "啟動時，以非捷光環攻擊擊中並擊殺感電敵人會使後續的攻擊擊中釋放雷擊，對周圍所有敵人造成攻擊傷害。") {
		t.Fatalf("閃電之捷 combined excerpt must keep the trigger sentence from descZhTw, got %q", ex)
	}
	if !strings.Contains(ex, "Cannot inflict Shock") {
		t.Fatalf("閃電之捷 combined excerpt must keep Cannot inflict Shock, got %q", ex)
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

func TestResearchChapterPenaltyUsesEnglishResistanceURL(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	urls := researchCandidateURLs("章節抗性懲罰", searchEmbeddedResearch("章節抗性懲罰"))
	if len(urls) == 0 {
		t.Fatal("rule query must produce public page candidates")
	}
	blob := strings.Join(urls, "\n")
	for _, u := range urls {
		if strings.Contains(u, "章") || strings.Contains(u, "抗") || strings.Contains(u, "%E") {
			t.Fatalf("Chinese slugs 404; got %s", u)
		}
	}
	if !strings.Contains(blob, "Resistance") {
		t.Fatalf("want Resistance page, got %v", urls)
	}

	prevGap := researchMinGap
	researchMinGap = 0
	defer func() { researchMinGap = prevGap }()
	prev := researchLiveFetch
	var fetched []string
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		fetched = append(fetched, rawURL)
		if strings.Contains(rawURL, "poe2wiki.net") && strings.Contains(rawURL, "Resistance") {
			pad := strings.Repeat("Calculation example of uncapped fire resistance and exposure. ", 220)
			html := `<html><body><h1>Resistance</h1>
<p>Characters receive a −10% penalty to elemental resistance at the start of each new act after the first. By endgame, the cumulative penalty is −60% to all elemental resistances.</p>
<p>` + pad + `</p>
<h2>Elemental resistance penalties</h2>
<p>During the campaign, each subsequent act imposes a greater penalty.</p>
<table>
<tr><th>Point of progression</th><th>Penalty</th></tr>
<tr><td>Act 2</td><td>−10%</td></tr>
<tr><td>Act 3</td><td>−20%</td></tr>
<tr><td>Act 4</td><td>−30%</td></tr>
<tr><td>Act 5</td><td>−40%</td></tr>
<tr><td>Act 6</td><td>−50%</td></tr>
<tr><td>Endgame</td><td>−60%</td></tr>
</table>
<h2>Unique items</h2>
<p>The Three Dragons related unique items with resistance affixes.</p>
</body></html>`
			return 200, []byte(html), nil
		}
		if strings.Contains(rawURL, "Resistance") {
			return 200, []byte(`<html><body><h1>Resistance</h1>
<p>Inventory icon unique items. +12% to Fire Resistance. +18% to Cold Resistance. Unique helmet dump.</p>
</body></html>`), nil
		}
		return 404, []byte("not found"), nil
	}
	defer func() { researchLiveFetch = prev }()

	dir := t.TempDir()
	prevStore := UseResearchStore(OpenResearchStore(filepath.Join(dir, "research.json")))
	defer UseResearchStore(prevStore)
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolResearch, map[string]any{"query": "章節抗性懲罰"})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["settled"]) {
		t.Fatalf("chapter penalty must not settle from a same-named node, got %#v", out)
	}
	pub := formatAny(out["public"])
	if !strings.Contains(pub, "https://www.poe2wiki.net/wiki/Resistance") {
		t.Fatalf("must return the wiki Resistance page URL, got %s fetched=%v", pub, fetched)
	}
	if strings.Contains(formatAny(out), "embedded-calc") || strings.Contains(formatAny(out), "Lv 1–15") || strings.Contains(formatAny(out), "Lv 1-15") {
		t.Fatalf("must not inject a hardcoded penalty table, got %s", formatAny(out))
	}
	blob = formatAny(out)
	ex := asString(out["excerpt"])
	if ex == "" {
		ex = pub
	}
	if !strings.Contains(ex, "Point of progression") && !strings.Contains(ex, "Act 2") {
		t.Fatalf("excerpt must include the per-act table, not only the intro sentence, got %q", ex)
	}
	if strings.HasPrefix(strings.TrimSpace(ex), "-10") || strings.HasPrefix(strings.TrimSpace(ex), "Lv 16") {
		t.Fatalf("excerpt must not start mid-table at Act 2, got %q", ex)
	}
	for _, want := range []string{"-10", "-20", "-30", "-40", "-50", "-60"} {
		if !strings.Contains(ex, want) {
			t.Fatalf("chapter penalty lookup must include the per-act amounts from the source page, missing %s in %s", want, ex)
		}
	}
	_ = blob
}

func TestResearchResistancePenaltyDoesNotFetchUnrelatedHits(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	hits := searchEmbeddedResearch("resistance penalty")
	urls := researchCandidateURLs("resistance penalty", hits)
	blob := strings.Join(urls, "\n")
	if strings.Contains(blob, "Minion") || strings.Contains(blob, "Cast_on") || strings.Contains(blob, "Cast_On") {
		t.Fatalf("must not build URLs from unrelated embedded hits, got %v hits=%s", urls, formatAny(hits))
	}
	if !strings.Contains(blob, "Resistance") {
		t.Fatalf("want Resistance, got %v", urls)
	}
}

func TestResearchShockChanceKeepsCanonicalSlugCase(t *testing.T) {
	if got := researchWikiSlug("shock chance"); got != "Shock_Chance" {
		t.Fatalf("slug=%q want Shock_Chance", got)
	}
	urls := researchCandidateURLs("shock chance", nil)
	found := false
	for _, u := range urls {
		if strings.Contains(u, "shock_chance") && !strings.Contains(u, "Shock_Chance") {
			t.Fatalf("lowercase slug displaced Shock_Chance: %v", urls)
		}
		if strings.Contains(u, "Shock_Chance") {
			found = true
		}
	}
	if !found {
		t.Fatalf("want Shock_Chance URL, got %v", urls)
	}

	prevGap := researchMinGap
	researchMinGap = 0
	defer func() { researchMinGap = prevGap }()
	prev := researchLiveFetch
	var fetched []string
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		fetched = append(fetched, rawURL)
		if strings.Contains(rawURL, "Shock_Chance") || strings.HasSuffix(rawURL, "Shock") {
			return 200, []byte(`<html><body>Lightning damage from Hits contributes to Shock chance. Shock bolts cannot shock.</body></html>`), nil
		}
		return 404, nil, nil
	}
	defer func() { researchLiveFetch = prev }()
	dir := t.TempDir()
	prevStore := UseResearchStore(OpenResearchStore(filepath.Join(dir, "research.json")))
	defer UseResearchStore(prevStore)
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolResearch, map[string]any{"query": "shock chance", "fetch": true})
	if err != nil {
		t.Fatal(err)
	}
	pub := formatAny(out["public"])
	if !strings.Contains(pub, "https://") || !strings.Contains(strings.ToLower(pub), "shock") {
		t.Fatalf("fetch=true must return a public page, got %s fetched=%v", pub, fetched)
	}
}

func TestResearchSameNamedNodeIsNotSettled(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	prevGap := researchMinGap
	researchMinGap = 0
	defer func() { researchMinGap = prevGap }()
	prev := researchLiveFetch
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		return 200, []byte(`<html><body>Lightning damage from Hits contributes to Shock chance. Resistances are reduced by area chapter penalties.</body></html>`), nil
	}
	defer func() { researchLiveFetch = prev }()
	dir := t.TempDir()
	prevStore := UseResearchStore(OpenResearchStore(filepath.Join(dir, "research.json")))
	defer UseResearchStore(prevStore)
	h := NewHub()
	sess := h.ensureMCP()
	for _, q := range []string{"感電機率", "Shock", "感電", "Resistance"} {
		out, err := sess.Call(ToolResearch, map[string]any{"query": q})
		if err != nil {
			t.Fatal(err)
		}
		if asBool(out["settled"]) {
			t.Fatalf("%q must not settle from a same-named node/support, got %#v", q, out)
		}
		if formatAny(out["public"]) == "" {
			t.Fatalf("%q must fetch a public page, got %#v", q, out)
		}
	}
}

func TestResearchExcerptSkipsPatchNotes(t *testing.T) {
	body := "0.3.0 Patch Notes Shock now deals less damage. Hotfix 0.3.1. Lightning damage from Hits contributes to Shock chance instead of only lightning gems."
	got := clipExcerpt(body, "Shock")
	if strings.Contains(got, "Patch Notes") || strings.HasPrefix(got, "0.3") {
		t.Fatalf("excerpt must skip patch notes, got %q", got)
	}
	if !strings.Contains(got, "contributes to Shock chance") {
		t.Fatalf("excerpt must keep the rule, got %q", got)
	}
}

func TestResearchGrowingExcerptIsNotConflict(t *testing.T) {
	dir := t.TempDir()
	store := OpenResearchStore(filepath.Join(dir, "research.json"))
	short := "Lightning damage from hits contributes to Shock chance."
	store.remember(ResearchFinding{
		Query:       "shock chance",
		QueryKey:    researchQueryKey("shock chance"),
		Finding:     "預設擊中閃電傷害累積感電。",
		Source:      "embedded",
		Excerpt:     short,
		ExcerptHash: excerptHash(short),
	})
	prevStore := UseResearchStore(store)
	defer UseResearchStore(prevStore)
	prev := researchLiveFetch
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		return 200, []byte(`<html><body>Lightning damage from hits contributes to Shock chance. All Damage from Hits Contributes to Shock Chance is an exception.</body></html>`), nil
	}
	defer func() { researchLiveFetch = prev }()
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolResearch, map[string]any{"query": "shock chance", "fetch": true})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["conflict"]) {
		t.Fatalf("adding a public page to the same conclusion is not a conflict, got %#v", out)
	}
	if !asBool(out["reused"]) {
		t.Fatalf("same conclusion must reuse the stored finding, got %#v", out)
	}
}

func TestResearchWikiTableKeepsPenaltyAmounts(t *testing.T) {
	raw := []byte(`<html><body><p>Elemental resistances are lowered as you progress.</p>
<table><tr><th>Act</th><th>Penalty</th></tr>
<tr><td>Act 1</td><td>0%</td></tr>
<tr><td>Act 2</td><td>-10%</td></tr>
<tr><td>Act 3</td><td>-20%</td></tr>
</table></body></html>`)
	got := htmlToVisibleText(raw)
	if !strings.Contains(got, "-10") || !strings.Contains(got, "Act 2") {
		t.Fatalf("table rows must stay in visible text, got %q", got)
	}
	ex := clipExcerpt(got, "章節抗性懲罰")
	if !strings.Contains(ex, "-10") {
		t.Fatalf("rule excerpt must include the penalty amounts, got %q", ex)
	}
}

func TestResearchPoe2dbShockExcerptSkipsPatchNotes(t *testing.T) {
	body := "0.3.0  0.2.0  Patch Notes Shock chance now applies later. Hotfix 0.3.1.1 changed ailment magnitude. Lightning damage from Hits contributes to Shock chance. Herald of Thunder Cannot inflict Shock."
	got := clipExcerpt(body, "shock chance")
	if strings.HasPrefix(strings.TrimSpace(got), "0.3") || strings.Contains(got[:min(40, len(got))], "Patch Notes") {
		t.Fatalf("poe2db excerpt must not start in patch notes, got %q", got)
	}
	if !strings.Contains(got, "contributes to Shock chance") {
		t.Fatalf("excerpt must keep the shock rule, got %q", got)
	}
}

func TestResearchKeepRejectsFindingThatContradictsExcerpt(t *testing.T) {
	dir := t.TempDir()
	prevStore := UseResearchStore(OpenResearchStore(filepath.Join(dir, "research.json")))
	defer UseResearchStore(prevStore)
	prevGap := researchMinGap
	researchMinGap = 0
	defer func() { researchMinGap = prevGap }()
	prev := researchLiveFetch
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		return 200, []byte(`<html><body>Herald of Thunder: Cannot inflict Shock. Lightning damage from Hits contributes to Shock chance.</body></html>`), nil
	}
	defer func() { researchLiveFetch = prev }()
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolResearch, map[string]any{
		"query":   "閃電之捷 感電",
		"keep":    true,
		"finding": "閃電之捷的雷擊可以自己造成感電",
		"fetch":   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["kept"]) {
		t.Fatalf("must not store a finding that contradicts Cannot inflict Shock, got %#v", out)
	}
	if !asBool(out["contradiction"]) {
		t.Fatalf("must flag contradiction, got %#v", out)
	}
	again, err := sess.Call(ToolResearch, map[string]any{"query": "閃電之捷 感電"})
	if err != nil {
		t.Fatal(err)
	}
	mem := formatAny(again["rememberedFinding"])
	if strings.Contains(mem, "可以自己造成感電") {
		t.Fatalf("contradicting finding must not survive, got %s", mem)
	}
}

func TestResearchDifferentFindingIsNotConflictWhenSourceUnchanged(t *testing.T) {
	dir := t.TempDir()
	store := OpenResearchStore(filepath.Join(dir, "research.json"))
	src := "Lightning damage from hits contributes to Shock chance. Herald of Thunder Cannot inflict Shock."
	store.remember(ResearchFinding{
		Query:       "how does shock chance work",
		QueryKey:    researchQueryKey("how does shock chance work"),
		Finding:     "預設擊中閃電傷害累積感電；閃電之捷無法造成感電。",
		Source:      "public",
		Excerpt:     src,
		ExcerptHash: excerptHash(src),
	})
	prevStore := UseResearchStore(store)
	defer UseResearchStore(prevStore)
	prevGap := researchMinGap
	researchMinGap = 0
	defer func() { researchMinGap = prevGap }()
	prev := researchLiveFetch
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		return 200, []byte(`<html><body>` + src + `</body></html>`), nil
	}
	defer func() { researchLiveFetch = prev }()
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolResearch, map[string]any{
		"query":   "how does shock chance work",
		"finding": "閃電之捷的雷擊可以自己造成感電",
		"fetch":   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if asBool(out["conflict"]) {
		t.Fatalf("a different finding argument is not a source conflict, got %#v", out)
	}
	if !asBool(out["reused"]) {
		t.Fatalf("unchanged source must reuse the stored finding, got %#v", out)
	}
}

func TestResearchAffixQueryReturnsItemModTiersNotGenericPages(t *testing.T) {
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	resetItemModCatalogForTest()
	ensureItemModCatalog()
	prev := researchLiveFetch
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		t.Fatalf("affix/tier query with a named base must not fetch %s", rawURL)
		return 0, nil, nil
	}
	defer func() { researchLiveFetch = prev }()
	dir := t.TempDir()
	prevStore := UseResearchStore(OpenResearchStore(filepath.Join(dir, "research.json")))
	defer UseResearchStore(prevStore)
	h := NewHub()
	sess := h.ensureMCP()

	cross, err := sess.Call(ToolResearch, map[string]any{
		"query": "Siege Crossbow projectile damage area damage affixes PoE2",
	})
	if err != nil {
		t.Fatal(err)
	}
	crossBlob := formatAny(cross)
	if strings.Contains(crossBlob, "Projectile_Damage") || strings.Contains(crossBlob, "Area_Damage") {
		t.Fatalf("must not return one-word passive pages, got %s", crossBlob)
	}
	if !strings.Contains(crossBlob, "Siege Crossbow") {
		t.Fatalf("must name Siege Crossbow in the catalog note, got %s", crossBlob)
	}

	mail, err := sess.Call(ToolResearch, map[string]any{
		"query": "Thane Mail maximum life affix tiers PoE2 rolled value",
	})
	if err != nil {
		t.Fatal(err)
	}
	mailBlob := formatAny(mail)
	if strings.Contains(mailBlob, "poe2db") && strings.Contains(mailBlob, "Maximum") && !strings.Contains(mailBlob, "maximum Life") {
		t.Fatalf("must not return a Maximum title page, got %s", mailBlob)
	}
	if !strings.Contains(mailBlob, "Thane Mail") || !strings.Contains(mailBlob, "T1") {
		t.Fatalf("must return Thane Mail life affix tiers, got %s", mailBlob)
	}
	mailEx := asString(mail["excerpt"])
	if mailEx == "" {
		mailEx = mailBlob
	}
	if !strings.Contains(strings.ToLower(mailEx), "to maximum life") {
		t.Fatalf("Thane Mail excerpt the agent reads must contain +maximum Life tiers, got %q blob=%s", mailEx, mailBlob)
	}
	if !strings.Contains(mailEx, "+(225-250) to maximum Life") && !strings.Contains(mailEx, "225-250") {
		t.Fatalf("Thane Mail excerpt must include IncreasedLife T1 +(225-250), got %q", mailEx)
	}
	if strings.Contains(strings.ToLower(mailEx), "flask") || strings.Contains(strings.ToLower(mailEx), "charges gained") ||
		strings.Contains(mailEx, "(63-70)") {
		t.Fatalf("Thane Mail excerpt must not be flask maximum charges, got %q", mailEx)
	}
	if strings.Contains(strings.ToLower(mailBlob), "regenerate") && !strings.Contains(strings.ToLower(mailBlob), "to maximum life") {
		t.Fatalf("must not regress to life regeneration instead of +maximum Life, got %s", mailBlob)
	}
	urls := researchCandidateURLs("Thane Mail maximum life affix tiers PoE2 rolled value", nil)
	if len(urls) != 0 {
		t.Fatalf("named-base affix query must not build public URLs, got %v", urls)
	}
	if strings.Contains(crossBlob, "CloseRange") || strings.Contains(crossBlob, "AbyssMod") ||
		strings.Contains(crossBlob, "Kurgal") || strings.Contains(crossBlob, "Ulaman") {
		t.Fatalf("ordinary Siege Crossbow affix query must not return desecrated close-range mods, got %s", crossBlob)
	}
	crossEx := asString(cross["excerpt"])
	if crossEx == "" {
		crossEx = crossBlob
	}
	lowEx := strings.ToLower(crossEx)
	if strings.Contains(lowEx, "cooldown use") || strings.Contains(lowEx, "cooldown uses") {
		t.Fatalf("Siege Crossbow excerpt must not be grenade cooldown uses, got %q", crossEx)
	}
	if !strings.Contains(lowEx, "no area-damage") && !strings.Contains(crossEx, "沒有範圍傷害") {
		t.Fatalf("Siege Crossbow area query must say the catalog has no area-damage family, got %q blob=%s", crossEx, crossBlob)
	}
	if strings.Contains(lowEx, "increased area damage") || strings.Contains(lowEx, "% increased area") {
		t.Fatalf("must not invent an area-damage affix, got %q", crossEx)
	}
	if strings.Contains(lowEx, "additional projectile") || strings.Contains(lowEx, "level of all projectile") ||
		strings.Contains(lowEx, "grenade skills fire") {
		t.Fatalf("Siege Crossbow area query must not append unrelated projectile/grenade families after the catalog note, got %q", crossEx)
	}
	if strings.Contains(crossEx, "LocalLightningDamage") || strings.Contains(crossEx, "LocalFireDamage") ||
		strings.Contains(crossEx, "LocalColdDamage") || strings.Contains(crossBlob, "LocalLightningDamage") ||
		strings.Contains(crossBlob, "LocalFireDamage") || strings.Contains(crossBlob, "LocalColdDamage") {
		t.Fatalf("Siege Crossbow area query must not keep local elemental families after saying there is no area-damage family, got %q blob=%s", crossEx, crossBlob)
	}
}

func TestResearchShockExcerptSkipsThreeDragonsAndCJKPatchNotes(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	prevGap := researchMinGap
	researchMinGap = 0
	defer func() { researchMinGap = prevGap }()
	prev := researchLiveFetch
	researchLiveFetch = func(ctx context.Context, rawURL string) (int, []byte, error) {
		if strings.Contains(rawURL, "Limit") || strings.Contains(rawURL, "Blood") {
			return 200, []byte(`<html><body><h1>Limit</h1><p>Blood Explosion kills can inflict shock in a radius. Unique dump.</p></body></html>`), nil
		}
		if strings.Contains(rawURL, "poe2wiki.net") && strings.Contains(rawURL, "Shock") {
			pad := strings.Repeat("Mechanics discussion of ailment magnitude. ", 180)
			return 200, []byte(`<html><body>
<h2>Related unique items</h2>
<p>The Three Dragons: Lightning Damage from Hits Contributes to Freeze Buildup instead of Shock Chance. Inventory icon unique dump.</p>
<p>` + pad + `</p>
<h1>Shock</h1>
<p>Shock is an ailment. Lightning damage from hits contributes to Shock chance.</p>
</body></html>`), nil
		}
		if strings.Contains(rawURL, "poe2db.tw/us/") && strings.Contains(rawURL, "Shock") {
			return 200, []byte(`<html><body>Lightning damage from hits contributes to Shock chance. Herald of Thunder Cannot inflict Shock.</body></html>`), nil
		}
		if strings.Contains(rawURL, "poe2db.tw/tw/") {
			return 200, []byte(`<html><body>版本歷史 0.3.0 熱修：感電現已改為較低幅度。0.2.1 更新說明。</body></html>`), nil
		}
		return 404, nil, nil
	}
	defer func() { researchLiveFetch = prev }()
	dir := t.TempDir()
	prevStore := UseResearchStore(OpenResearchStore(filepath.Join(dir, "research.json")))
	defer UseResearchStore(prevStore)
	h := NewHub()
	sess := h.ensureMCP()
	out, err := sess.Call(ToolResearch, map[string]any{"query": "shock chance", "fetch": true})
	if err != nil {
		t.Fatal(err)
	}
	blob := formatAny(out)
	ex := asString(out["excerpt"])
	if ex == "" {
		ex = blob
	}
	headRunes := []rune(strings.TrimSpace(ex))
	if len(headRunes) > 120 {
		headRunes = headRunes[:120]
	}
	head := string(headRunes)
	if strings.Contains(head, "The Three Dragons") || strings.Contains(strings.ToLower(head), "related unique") ||
		strings.Contains(strings.ToLower(head), "freeze buildup") || strings.Contains(strings.ToLower(head), "instead of shock") {
		t.Fatalf("combined excerpt must not start on The Three Dragons unique dump, got %q", head)
	}
	if strings.Contains(ex, "現已") || strings.Contains(ex, "版本歷史") {
		t.Fatalf("combined excerpt must not start on CJK patch notes, got %q", ex)
	}
	lowExRule := strings.ToLower(ex)
	if !strings.Contains(lowExRule, "shock is an ailment") &&
		!strings.Contains(lowExRule, "contributes to chance to shock") &&
		!(strings.Contains(lowExRule, "lightning damage from hits contributes") && strings.Contains(lowExRule, "shock chance") && !strings.Contains(lowExRule, "instead of")) {
		t.Fatalf("excerpt must keep the public shock rule from the source page, got %q public=%s", ex, formatAny(out["public"]))
	}
	gan, err := sess.Call(ToolResearch, map[string]any{"query": "感電", "fetch": true})
	if err != nil {
		t.Fatal(err)
	}
	ganEx := asString(gan["excerpt"])
	if ganEx == "" {
		ganEx = formatAny(gan)
	}
	if strings.Contains(ganEx, "Blood Explosion") || strings.Contains(ganEx, "Limit") {
		t.Fatalf("感電 excerpt must not land on Limit/Blood Explosion, got %q", ganEx)
	}
	if !strings.Contains(strings.ToLower(ganEx), "lightning damage from hits contributes") &&
		!strings.Contains(strings.ToLower(ganEx), "is an ailment") {
		t.Fatalf("感電 excerpt must be the shock rule, got %q", ganEx)
	}
	for _, q := range []string{"Shock", "感電", "感電機率", "shock chance"} {
		got, err := sess.Call(ToolResearch, map[string]any{"query": q, "fetch": true})
		if err != nil {
			t.Fatal(err)
		}
		ex := asString(got["excerpt"])
		if ex == "" {
			ex = formatAny(got)
		}
		headRunes := []rune(strings.TrimSpace(ex))
		if len(headRunes) > 80 {
			headRunes = headRunes[:80]
		}
		head := string(headRunes)
		if strings.Contains(head, "The Three Dragons") || strings.Contains(strings.ToLower(head), "related unique") ||
			strings.Contains(strings.ToLower(head), "freeze buildup") || strings.Contains(strings.ToLower(head), "instead of shock") {
			t.Fatalf("%q excerpt must not start on The Three Dragons, got %q", q, head)
		}
		low := strings.ToLower(ex)
		if !strings.Contains(low, "shock is an ailment") &&
			!strings.Contains(low, "contributes to chance to shock") &&
			!(strings.Contains(low, "lightning damage from hits contributes") && strings.Contains(low, "shock chance") && !strings.Contains(low, "instead of")) {
			t.Fatalf("%q excerpt must state the public shock rule, got %q", q, ex)
		}
	}
}

func TestResearchUnicodeMinusPenaltyTableIsLookedUp(t *testing.T) {
	raw := []byte(`<html><body>
<h2>Elemental resistance penalties</h2>
<p>Characters receive a −10% penalty to their elemental resistances at the start of each new act after the first. By endgame, the cumulative penalty is −60%.</p>
<table><tr><th>Point of progression</th><th>Penalty</th></tr>
<tr><td>Act 2</td><td>−10%</td></tr>
<tr><td>Act 3</td><td>−20%</td></tr>
<tr><td>Act 4</td><td>−30%</td></tr>
<tr><td>Act 5</td><td>−40%</td></tr>
<tr><td>Act 6</td><td>−50%</td></tr>
<tr><td>Endgame</td><td>−60%</td></tr>
</table>
<p>Unique items: The Three Dragons inventory icon.</p>
</body></html>`)
	got := htmlToVisibleText(raw)
	if strings.Contains(got, "\u2212") {
		t.Fatalf("unicode minus must normalize to ASCII hyphen, got %q", got)
	}
	ex := clipExcerpt(got, "章節抗性懲罰")
	if !strings.Contains(ex, "after the first") || !strings.Contains(ex, "Elemental resistance penalties") {
		t.Fatalf("excerpt must start at the penalty section, got %q", ex)
	}
	for _, want := range []string{"-10", "-20", "-30", "-40", "-50", "-60"} {
		if !strings.Contains(ex, want) {
			t.Fatalf("source excerpt must include %s, got %q", want, ex)
		}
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
