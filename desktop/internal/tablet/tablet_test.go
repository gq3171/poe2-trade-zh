package tablet

import (
	"strings"
	"testing"

	"poe2-price-checker/internal/tradeq"
)

func intPtr(v int) *int { return &v }

func TestIsTablet(t *testing.T) {
	if !IsTablet(Item{ItemClass: "碑牌", TabletUses: intPtr(10)}) {
		t.Fatal("碑牌 should be tablet")
	}
	if IsTablet(Item{ItemClass: "胸甲", BaseType: "華麗胸甲"}) {
		t.Fatal("chest is not tablet")
	}
}

func TestDecideListUsesSamplePrice(t *testing.T) {
	it := Item{BaseType: "先驅者碑牌", EnBaseType: "Precursor Tablet", Rarity: "Rare", ItemClass: "碑牌", TradeCategory: "map.tablet", TabletUses: intPtr(10)}
	st := tradeq.Stats{Count: 5, Lowest: 8, Median: 12, HasMedian: true, Currency: "崇高石"}
	d := DecideFromEvidence(it, st, Evidence{TradeCalls: 1})
	if d.Action != ActionList {
		t.Fatalf("action = %q, want list", d.Action)
	}
	if d.ListPrice != "12 崇高石" || d.ListAmount != 12 {
		t.Fatalf("price = %s %g", d.ListPrice, d.ListAmount)
	}
	if tradeq.UserJudgmentPhrase(d.SummaryTW) {
		t.Fatalf("left judgment: %s", d.SummaryTW)
	}
	if !strings.Contains(d.Steps[0], "12 崇高石") {
		t.Fatalf("steps = %#v", d.Steps)
	}
}

func TestDecideNormalCraftsAlchemy(t *testing.T) {
	it := Item{BaseType: "先驅者碑牌", EnBaseType: "Precursor Tablet", Rarity: "Normal", ItemClass: "碑牌", TabletUses: intPtr(8)}
	st := tradeq.Stats{Count: 4, Lowest: 3, Median: 5, HasMedian: true, Currency: "崇高石"}
	d := DecideFromEvidence(it, st, Evidence{})
	if d.Action != ActionCraft || d.CraftPath != "點金石" {
		t.Fatalf("action=%s craft=%s", d.Action, d.CraftPath)
	}
	if d.ListPrice != "" {
		t.Fatalf("craft must not list at sample price %s", d.ListPrice)
	}
	if !strings.Contains(d.TitleTW, "點金石") {
		t.Fatalf("title %s", d.TitleTW)
	}
}

func TestDecideMagicCraftsRegal(t *testing.T) {
	open := 1
	it := Item{BaseType: "先驅者碑牌", Rarity: "Magic", ItemClass: "碑牌", TabletUses: intPtr(6), OpenPrefixes: &open, HasAffixInfo: true}
	d := DecideFromEvidence(it, tradeq.Stats{}, Evidence{})
	if d.Action != ActionCraft || d.CraftPath != "富豪石" {
		t.Fatalf("action=%s craft=%s", d.Action, d.CraftPath)
	}
}

func TestDecideNoSamplesKeeps(t *testing.T) {
	it := Item{BaseType: "先驅者碑牌", Rarity: "Rare", ItemClass: "碑牌", TabletUses: intPtr(4)}
	d := DecideFromEvidence(it, tradeq.Stats{}, Evidence{})
	if d.Action != ActionKeep {
		t.Fatalf("action = %q", d.Action)
	}
	if d.ListPrice != "" || d.ListAmount != 0 {
		t.Fatalf("invented %s", d.ListPrice)
	}
	if !strings.Contains(d.SummaryTW, "不會發明") && !strings.Contains(d.SummaryTW, "沒有足夠") {
		t.Fatalf("summary %s", d.SummaryTW)
	}
}

func TestDecideCloudflareWaits(t *testing.T) {
	it := Item{BaseType: "先驅者碑牌", ItemClass: "碑牌", TabletUses: intPtr(5), Rarity: "Rare"}
	d := DecideFromEvidence(it, tradeq.Stats{}, Evidence{Cloudflare: true})
	if d.Action != ActionWait {
		t.Fatalf("action %s", d.Action)
	}
	if d.ListPrice != "" {
		t.Fatalf("invented price")
	}
}

func TestBatchTotalsOnlyPriced(t *testing.T) {
	s := NewService(t.TempDir())
	s.addBatch(Decision{Action: ActionList, ActionTW: "掛市集", NameTW: "A", Uses: 10, ListAmount: 12, Currency: "崇高石", ListPrice: "12 崇高石", TitleTW: "掛 12 崇高石"})
	s.addBatch(Decision{Action: ActionKeep, ActionTW: "留給自己用", NameTW: "B", Uses: 2, TitleTW: "留給自己用"})
	b := s.Batch()
	if b.Count != 2 || b.Priced != 1 {
		t.Fatalf("count=%d priced=%d", b.Count, b.Priced)
	}
	if b.TotalTW != "12 崇高石" {
		t.Fatalf("total %s", b.TotalTW)
	}
	if strings.Contains(strings.Join([]string{b.Disclaimer}, ""), "藏身处战神") {
		t.Fatal("forbidden name")
	}
}

func TestBuildSearchQueryUsesRemaining(t *testing.T) {
	it := Item{EnBaseType: "Precursor Tablet", Rarity: "Rare", TabletUses: intPtr(10)}
	b, err := BuildSearchQuery(it)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "map.tablet") || !strings.Contains(s, "pseudo_number_of_uses_remaining") {
		t.Fatalf("query %s", s)
	}
}
