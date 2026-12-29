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
	line := `@來自 買家甲：你好，我想購買你在 瓦爾克拉斯征服者 以 8 崇高石 標價的 華麗胸甲`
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
	_, _ = f.WriteString("@來自 買家甲：我想購買你以 10 崇高石 標價的 華麗胸甲\n")
	f.Close()
	second := s.Poll(p)
	if !second.LogFound {
		t.Fatal("log not found")
	}
	if second.Decision.Action != ActionAccept {
		t.Fatalf("action %s summary %s", second.Decision.Action, second.Decision.SummaryTW)
	}
}
