package bases

import (
	"strings"
	"testing"
	"time"
)

func TestRadarMakesZeroTrade2CallsAndDoesNotInventPrice(t *testing.T) {
	resp := BuildRadar(DefaultLeague, nil, time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))
	if !resp.OK || resp.Trade2Calls != 0 {
		t.Fatalf("radar %+v", resp)
	}
	if resp.Recommendation.ListPrice != "" || resp.Recommendation.ListAmount != 0 {
		t.Fatalf("invented radar price: %+v", resp.Recommendation)
	}
	if resp.Recommendation.Action != ActionPickupCraft {
		t.Fatalf("action = %q", resp.Recommendation.Action)
	}
	joined := resp.Recommendation.TitleTW + resp.Recommendation.SummaryTW + strings.Join(resp.Recommendation.Steps, "")
	for _, need := range []string{"符鍛", "符煉", "丟商店"} {
		if !strings.Contains(joined, need) {
			t.Errorf("missing %q in %s", need, joined)
		}
	}
	if userJudgmentPhrase(joined) {
		t.Fatalf("judgment phrase: %s", joined)
	}
	if strings.Contains(joined, "普通／魔法") {
		t.Fatal("radar must not treat normal and magic as one priced market")
	}
	if !strings.Contains(joined, "看不到地上掉落") && !strings.Contains(resp.Disclaimer, "看不到地上掉落") {
		t.Fatal("radar must say it cannot see ground drops")
	}
	if strings.Contains(joined, "這張圖地上") && !strings.Contains(joined, "不是這張圖") {
		t.Fatal("must not claim to have detected the current map")
	}
	if resp.Disclaimer != DisclaimerTW {
		t.Fatal("missing disclaimer")
	}
	if !strings.Contains(resp.LeagueTW, "瓦爾克拉斯") {
		t.Fatalf("league TW = %q", resp.LeagueTW)
	}
}

func TestRadarUsesCachedQuotesAsPickupList(t *testing.T) {
	q := Quote{
		League: DefaultLeague, BaseEN: "Heavy Belt", BaseTW: "重革腰帶",
		Rarity: "Normal", Ilvl: 82, IlvlMin: 82, Sockets: 0, SampleCount: 6, Median: 8, Lowest: 5, Currency: "exalted", CurrencyTW: "崇高石",
		FetchedAt: time.Now(),
	}
	resp := BuildRadar(DefaultLeague, []Quote{q}, time.Now())
	if resp.Recommendation.Action != ActionPickupList {
		t.Fatalf("action = %q", resp.Recommendation.Action)
	}
	if !strings.Contains(resp.Recommendation.ListPrice, "崇高石") {
		t.Fatalf("price = %q", resp.Recommendation.ListPrice)
	}
	if !strings.Contains(resp.Recommendation.TitleTW, "重革腰帶") && !strings.Contains(resp.Recommendation.SummaryTW, "重革腰帶") {
		t.Fatalf("missing official TW name: %+v", resp.Recommendation)
	}
	if strings.Contains(resp.Recommendation.TitleTW, "Heavy Belt") {
		t.Fatal("must not display English as the item name")
	}
	joined := resp.Recommendation.SummaryTW + strings.Join(resp.Recommendation.Steps, "") + strings.Join(resp.Recommendation.Reasons, "")
	if strings.Contains(joined, "普通／魔法") {
		t.Fatal("priced radar must not treat normal and magic as one market")
	}
	if !strings.Contains(joined, "普通") {
		t.Fatal("normal cached quote should name 普通")
	}
	if resp.Trade2Calls != 0 {
		t.Fatal("radar must not query Trade2")
	}
}

func TestRadarIgnoresCheapCacheAsListPrice(t *testing.T) {
	q := Quote{
		League: DefaultLeague, BaseEN: "Crude Bow", BaseTW: "粗製弓",
		SampleCount: 4, Median: 1, CurrencyTW: "崇高石", FetchedAt: time.Now(),
	}
	resp := BuildRadar(DefaultLeague, []Quote{q}, time.Now())
	if resp.Recommendation.Action == ActionPickupList {
		t.Fatal("1ex cache must not become the mapping list decision")
	}
}
