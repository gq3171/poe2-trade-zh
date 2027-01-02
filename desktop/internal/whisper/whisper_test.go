package whisper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseEnglishBuyWhisper(t *testing.T) {
	line := `2026/12/28 12:00:00 1 a [INFO Client 1] @From ExileBuyer: Hi, I would like to buy your Vaal Cuirass listed for 12 exalted in Conquerors of Wraeclast`
	in, ok := ParseLine(line)
	if !ok {
		t.Fatal("parse failed")
	}
	if in.From != "ExileBuyer" || in.Amount != 12 || in.ItemName != "Vaal Cuirass" {
		t.Fatalf("%+v", in)
	}
	if in.Currency != "崇高石" {
		t.Fatalf("currency %s", in.Currency)
	}
}

func TestParseTraditionalBuyWhisper(t *testing.T) {
	line := `@來自 買家甲：你好，我想購買 華麗胸甲 標價 8 崇高石 在 瓦爾克拉斯征服者`
	in, ok := ParseLine(line)
	if !ok {
		t.Fatal("parse failed")
	}
	if in.From != "買家甲" || in.Amount != 8 || !strings.Contains(in.ItemName, "華麗胸甲") {
		t.Fatalf("%+v", in)
	}
}

func TestIgnoreOutgoing(t *testing.T) {
	if _, ok := ParseLine(`@To Bob: hi`); ok {
		t.Fatal("outgoing should be ignored")
	}
}

func TestAcceptNearListed(t *testing.T) {
	q := Quote{ItemName: "華麗胸甲", ListAmount: 10, Currency: "崇高石", ListPrice: "10 崇高石"}
	in := Incoming{From: "A", ItemName: "華麗胸甲", Amount: 10, Currency: "崇高石", OfferTW: "10 崇高石", TradeLike: true}
	d := DecideIncoming(in, q)
	if d.Action != ActionAccept {
		t.Fatalf("action %s", d.Action)
	}
	if d.ReplyTW == "" || strings.Contains(d.ReplyTW, "Hideout Warrior") {
		t.Fatalf("reply %q", d.ReplyTW)
	}
	if !strings.Contains(strings.Join(d.Steps, ""), "不會自動") {
		t.Fatalf("must say not auto-send: %#v", d.Steps)
	}
}

func TestCounterBelowListed(t *testing.T) {
	q := Quote{ItemName: "華麗胸甲", ListAmount: 10, Currency: "崇高石", ListPrice: "10 崇高石"}
	in := Incoming{From: "A", ItemName: "華麗胸甲", Amount: 8, Currency: "崇高石", OfferTW: "8 崇高石", TradeLike: true}
	d := DecideIncoming(in, q)
	if d.Action != ActionCounter {
		t.Fatalf("action %s", d.Action)
	}
	if !strings.Contains(d.ReplyTW, "10 崇高石") {
		t.Fatalf("reply %s", d.ReplyTW)
	}
}

func TestRejectLowball(t *testing.T) {
	q := Quote{ItemName: "華麗胸甲", ListAmount: 10, Currency: "崇高石", ListPrice: "10 崇高石"}
	in := Incoming{From: "A", ItemName: "華麗胸甲", Amount: 2, Currency: "崇高石", OfferTW: "2 崇高石", TradeLike: true}
	d := DecideIncoming(in, q)
	if d.Action != ActionReject {
		t.Fatalf("action %s", d.Action)
	}
}

func TestNoQuoteSafeWait(t *testing.T) {
	in := Incoming{From: "A", ItemName: "華麗胸甲", Amount: 5, Currency: "崇高石", OfferTW: "5 崇高石", TradeLike: true}
	d := DecideIncoming(in, Quote{})
	if d.Action != ActionWait {
		t.Fatalf("action %s", d.Action)
	}
	if d.ListPrice != "" && strings.Contains(d.SummaryTW, "應該賣") {
		t.Fatal("invented")
	}
}

func TestParseOfficialTraditionalWhisper(t *testing.T) {
	line := `2026/12/28 12:00:00 1 a [INFO Client 1] @來自 買家甲：你好，我想購買 災禍之殼 標價 12 崇高石 在 瓦爾克拉斯征服者`
	in, ok := ParseLine(line)
	if !ok {
		t.Fatal("official TW format must parse")
	}
	if in.From != "買家甲" || in.Amount != 12 || in.ItemName != "災禍之殼" {
		t.Fatalf("%+v", in)
	}
}

func TestParseOfficialTraditionalWhisperWithStash(t *testing.T) {
	line := `@來自 買家甲：你好，我想購買 華麗胸甲 標價 8 崇高石 在 瓦爾克拉斯征服者（倉庫頁 "Sale"; 位置: 左 1, 上 2）`
	in, ok := ParseLine(line)
	if !ok {
		t.Fatal("TW stash suffix must parse")
	}
	if in.ItemName != "華麗胸甲" || in.Amount != 8 {
		t.Fatalf("%+v", in)
	}
}

func TestParseOfficialSimplifiedWhisper(t *testing.T) {
	line := `@来自 买家乙：你好，我想购买 华丽胸甲 标价 5 崇高石 在 瓦尔克拉斯征服者（仓库页 "S"; 位置: 左 2, 上 3）`
	in, ok := ParseLine(line)
	if !ok {
		t.Fatal("official SC format must parse")
	}
	if in.Amount != 5 || !strings.Contains(in.ItemName, "华丽胸甲") {
		t.Fatalf("%+v", in)
	}
}

func TestEnglishWhisperMatchesChineseQuote(t *testing.T) {
	q := Quote{ItemName: "災禍之殼", ItemNameEN: "Doom Shell", BaseType: "瓦爾胸甲", BaseTypeEN: "Vaal Cuirass", ListAmount: 12, Currency: "崇高石", ListPrice: "12 崇高石"}
	in := Incoming{From: "A", ItemName: "Doom Shell Vaal Cuirass", Amount: 12, Currency: "崇高石", OfferTW: "12 崇高石", TradeLike: true, At: time.Now()}
	d := DecideIncoming(in, q)
	if d.Action != ActionAccept {
		t.Fatalf("action %s matched=%v summary %s", d.Action, d.Matched, d.SummaryTW)
	}
}

func TestEnglishUniqueWhisperMatchesVaalCuirassBase(t *testing.T) {
	q := Quote{ItemName: "瓦爾胸甲", BaseType: "瓦爾胸甲", BaseTypeEN: "Vaal Cuirass", ListAmount: 12, Currency: "崇高石", ListPrice: "12 崇高石"}
	in := Incoming{From: "A", ItemName: "Doom Shell Vaal Cuirass", Amount: 12, Currency: "崇高石", OfferTW: "12 崇高石", TradeLike: true, At: time.Now()}
	d := DecideIncoming(in, q)
	if d.Action != ActionAccept {
		t.Fatalf("unique EN whisper vs 瓦爾胸甲/Vaal Cuirass: action %s matched=%v %s", d.Action, d.Matched, d.SummaryTW)
	}
}

func TestEnglishMagicWhisperMatchesVaalCuirassBase(t *testing.T) {
	q := Quote{ItemName: "瓦爾胸甲", BaseType: "瓦爾胸甲", BaseTypeEN: "Vaal Cuirass", ListAmount: 12, Currency: "崇高石", ListPrice: "12 崇高石"}
	in := Incoming{From: "A", ItemName: "Gladiator's Vaal Cuirass of the Brute", Amount: 12, Currency: "崇高石", OfferTW: "12 崇高石", TradeLike: true, At: time.Now()}
	d := DecideIncoming(in, q)
	if d.Action != ActionAccept {
		t.Fatalf("magic EN whisper vs 瓦爾胸甲/Vaal Cuirass: action %s matched=%v %s", d.Action, d.Matched, d.SummaryTW)
	}
}

func TestLongerEnglishBaseIsNotTheSameItem(t *testing.T) {
	cases := []struct {
		baseEN, whisper string
	}{
		{"Adorned Coat", "Runeforged Adorned Coat"},
		{"Adorned Coat", "Doom Shell Runemastered Adorned Coat"},
		{"Breach Ring", "Refined Breach Ring"},
	}
	for _, c := range cases {
		q := Quote{ItemName: c.baseEN, BaseTypeEN: c.baseEN, ListAmount: 12, Currency: "崇高石", ListPrice: "12 崇高石"}
		in := Incoming{From: "A", ItemName: c.whisper, Amount: 12, Currency: "崇高石", OfferTW: "12 崇高石", TradeLike: true, At: time.Now()}
		d := DecideIncoming(in, q)
		if d.Action == ActionAccept {
			t.Fatalf("%q vs %q accepted: %s", c.whisper, c.baseEN, d.SummaryTW)
		}
		if d.Matched {
			t.Fatalf("%q vs %q matched", c.whisper, c.baseEN)
		}
	}
}

func TestHyphenatedLongerEnglishBaseIsNotTheSameItem(t *testing.T) {
	cases := []struct {
		baseEN, whisper string
	}{
		{"Ring", "Doom Loop Two-Stone Ring"},
		{"Ring", "Doom Loop, Two-Stone Ring"},
		{"Ring", "Sturdy Two-Stone Ring of the Brute"},
		{"Diamond", "Doom Loop Time-Lost Diamond"},
	}
	for _, c := range cases {
		q := Quote{ItemName: c.baseEN, BaseTypeEN: c.baseEN, ListAmount: 12, Currency: "崇高石", ListPrice: "12 崇高石"}
		in := Incoming{From: "A", ItemName: c.whisper, Amount: 12, Currency: "崇高石", OfferTW: "12 崇高石", TradeLike: true, At: time.Now()}
		d := DecideIncoming(in, q)
		if d.Action == ActionAccept || d.Matched {
			t.Fatalf("%q vs %q matched action=%s %s", c.whisper, c.baseEN, d.Action, d.SummaryTW)
		}
	}
}

func TestSubstringBaseDoesNotMatch(t *testing.T) {
	q := Quote{ItemName: "戒指", BaseType: "戒指", ListAmount: 10, Currency: "崇高石", ListPrice: "10 崇高石"}
	in := Incoming{From: "A", ItemName: "雙石戒指", Amount: 10, Currency: "崇高石", OfferTW: "10 崇高石", TradeLike: true, At: time.Now()}
	d := DecideIncoming(in, q)
	if d.Action == ActionAccept {
		t.Fatalf("substring matched: %s", d.SummaryTW)
	}
	if d.Action != ActionWait {
		t.Fatalf("action %s", d.Action)
	}
}

func TestStaleWhisperWaits(t *testing.T) {
	q := Quote{ItemName: "華麗胸甲", ListAmount: 10, Currency: "崇高石", ListPrice: "10 崇高石"}
	in := Incoming{
		From: "A", ItemName: "華麗胸甲", Amount: 10, Currency: "崇高石", OfferTW: "10 崇高石", TradeLike: true,
		At: time.Now().Add(-8 * 24 * time.Hour),
	}
	d := DecideIncoming(in, q)
	if d.Action != ActionWait || !d.Stale {
		t.Fatalf("stale action=%s stale=%v %s", d.Action, d.Stale, d.SummaryTW)
	}
}

func TestMissingLogIsNotNotAWhisper(t *testing.T) {
	s := NewService()
	out := s.Poll("/no/such/Client.txt")
	if strings.Contains(out.Decision.TitleTW, "這不是交易來信") {
		t.Fatalf("missing log titled as not-a-whisper: %s", out.Decision.TitleTW)
	}
	if !strings.Contains(out.Decision.TitleTW, "日誌") && !strings.Contains(out.ErrorTW, "Client.txt") {
		t.Fatalf("title=%s err=%s", out.Decision.TitleTW, out.ErrorTW)
	}
}

func TestInstallDirectoryClientTxtIsFound(t *testing.T) {
	drive := t.TempDir()
	want := filepath.Join(drive, "Path of Exile 2", "logs", "Client.txt")
	if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(want, []byte("boot\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(want), "LatestClient.txt"), []byte("latest\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cands := installLogCandidatesFromRoots([]string{drive})
	found := existingClientTxt(cands)
	if len(found) != 1 || found[0] != want {
		t.Fatalf("install Client.txt = %v, want only %s", found, want)
	}

	origDef, origInst := defaultLogPathsHook, installClientLogs
	t.Cleanup(func() {
		defaultLogPathsHook = origDef
		installClientLogs = origInst
	})
	defaultLogPathsHook = func() []string { return nil }
	installClientLogs = func() []string { return found }

	got := ResolveLogPath("")
	if got != want {
		t.Fatalf("ResolveLogPath empty configured = %q, want install %q", got, want)
	}
	out := NewService().Poll("")
	if !out.LogFound || out.LogPath != want {
		t.Fatalf("Poll without configured path: found=%v path=%q", out.LogFound, out.LogPath)
	}
}

func TestConfiguredPathWinsOverInstallDir(t *testing.T) {
	dir := t.TempDir()
	configured := filepath.Join(dir, "manual", "Client.txt")
	install := filepath.Join(dir, "Path of Exile 2", "logs", "Client.txt")
	if err := os.MkdirAll(filepath.Dir(configured), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(install), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configured, []byte("configured\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(install, []byte("install\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	origDef, origInst := defaultLogPathsHook, installClientLogs
	t.Cleanup(func() {
		defaultLogPathsHook = origDef
		installClientLogs = origInst
	})
	defaultLogPathsHook = func() []string { return nil }
	installClientLogs = func() []string { return []string{install} }

	got := ResolveLogPath(configured)
	if got != configured {
		t.Fatalf("configured path should win, got %q want %q", got, configured)
	}
	out := NewService().Poll(configured)
	if !out.LogFound || out.LogPath != configured {
		t.Fatalf("Poll configured: found=%v path=%q", out.LogFound, out.LogPath)
	}
}

func TestMissingConfiguredFallsBackToInstallDir(t *testing.T) {
	dir := t.TempDir()
	install := filepath.Join(dir, "Path of Exile 2", "logs", "Client.txt")
	if err := os.MkdirAll(filepath.Dir(install), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(install, []byte("install\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	origDef, origInst := defaultLogPathsHook, installClientLogs
	t.Cleanup(func() {
		defaultLogPathsHook = origDef
		installClientLogs = origInst
	})
	defaultLogPathsHook = func() []string { return nil }
	installClientLogs = func() []string { return []string{install} }

	missing := filepath.Join(dir, "gone", "Client.txt")
	got := ResolveLogPath(missing)
	if got != install {
		t.Fatalf("missing configured should fall back to install, got %q", got)
	}
}

func TestParseSteamLibraryFolders(t *testing.T) {
	vdf := []byte(`"libraryfolders"
{
	"0"
	{
		"path"		"C:\\Program Files (x86)\\Steam"
	}
	"1"
	{
		"path"		"G:\\SteamLibrary"
	}
}`)
	got := parseSteamLibraryFolders(vdf)
	if len(got) != 2 {
		t.Fatalf("libs=%v", got)
	}
	if !strings.Contains(strings.ToLower(got[1]), "steamlibrary") {
		t.Fatalf("second library %q", got[1])
	}
}

func TestPollReadsNewLines(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "Client.txt")
	if err := os.WriteFile(p, []byte("boot\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewService()
	s.Remember(Quote{ItemName: "華麗胸甲", ListAmount: 10, Currency: "崇高石", ListPrice: "10 崇高石", At: time.Now()})
	first := s.Poll(p)
	if first.Decision.Action == ActionAccept {
		t.Fatal("empty log should not accept")
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(time.Now().Format("2006/01/02 15:04:05") + " 1 a [INFO Client 1] @來自 買家甲：你好，我想購買 華麗胸甲 標價 10 崇高石 在 瓦爾克拉斯征服者\n")
	f.Close()
	second := s.Poll(p)
	if !second.LogFound {
		t.Fatal("log not found")
	}
	if second.Decision.Action != ActionAccept {
		t.Fatalf("action %s summary %s", second.Decision.Action, second.Decision.SummaryTW)
	}
}
