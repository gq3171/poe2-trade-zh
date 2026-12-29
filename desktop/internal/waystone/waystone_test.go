package waystone

import (
	"strings"
	"testing"

	"poe2-price-checker/internal/tradeq"
)

func intPtr(v int) *int { return &v }

func TestIsWaystone(t *testing.T) {
	if !IsWaystone(Item{ItemClass: "換界石", WaystoneTier: intPtr(15)}) {
		t.Fatal("want waystone")
	}
	if IsWaystone(Item{ItemClass: "碑牌"}) {
		t.Fatal("tablet is not waystone")
	}
}

func TestRerollNamesBrickMods(t *testing.T) {
	it := Item{
		BaseType: "換界石（15 階）", ItemClass: "換界石", WaystoneTier: intPtr(15),
		WaystoneBrickMods: []string{"玩家最大火焰抗性 -12%", "無法回復生命與能量護盾"},
	}
	d := DecideFromEvidence(it, tradeq.Stats{Count: 6, Median: 20, HasMedian: true, Currency: "崇高石"}, Evidence{})
	if d.Action != ActionReroll {
		t.Fatalf("action %s", d.Action)
	}
	if d.ListPrice != "" {
		t.Fatalf("reroll must not quote %s", d.ListPrice)
	}
	joined := d.SummaryTW + strings.Join(d.Reasons, "")
	if !strings.Contains(joined, "玩家最大") || !strings.Contains(joined, "無法回復") {
		t.Fatalf("must name brick mods: %s", joined)
	}
}

func TestSellWhenNoBricksAndMarket(t *testing.T) {
	it := Item{BaseType: "換界石（16 階）", ItemClass: "換界石", WaystoneTier: intPtr(16)}
	st := tradeq.Stats{Count: 5, Lowest: 8, Median: 15, HasMedian: true, Currency: "崇高石"}
	d := DecideFromEvidence(it, st, Evidence{})
	if d.Action != ActionSell {
		t.Fatalf("action %s", d.Action)
	}
	if d.ListPrice != "15 崇高石" {
		t.Fatalf("price %s", d.ListPrice)
	}
}

func TestRunWhenNoSamples(t *testing.T) {
	it := Item{BaseType: "換界石（14 階）", ItemClass: "換界石", WaystoneTier: intPtr(14)}
	d := DecideFromEvidence(it, tradeq.Stats{}, Evidence{})
	if d.Action != ActionRun {
		t.Fatalf("action %s", d.Action)
	}
	if d.ListPrice != "" {
		t.Fatalf("invented %s", d.ListPrice)
	}
}

func TestCorruptedBricksRunNotReroll(t *testing.T) {
	it := Item{
		BaseType: "換界石（15 階）", ItemClass: "換界石", WaystoneTier: intPtr(15), Corrupted: true,
		WaystoneBrickMods: []string{"玩家最大抗性 -10%", "怪物穿透元素抗性"},
	}
	d := DecideFromEvidence(it, tradeq.Stats{}, Evidence{})
	if d.Action != ActionRun {
		t.Fatalf("corrupted should run, got %s", d.Action)
	}
	if !strings.Contains(d.SummaryTW, "已汙染") {
		t.Fatalf("summary %s", d.SummaryTW)
	}
}

func TestCheapMarketRuns(t *testing.T) {
	it := Item{BaseType: "換界石（15 階）", ItemClass: "換界石", WaystoneTier: intPtr(15)}
	st := tradeq.Stats{Count: 4, Lowest: 1, Median: 1, HasMedian: true, Currency: "崇高石"}
	d := DecideFromEvidence(it, st, Evidence{})
	if d.Action != ActionRun {
		t.Fatalf("action %s", d.Action)
	}
}
