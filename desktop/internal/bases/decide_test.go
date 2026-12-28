package bases

import (
	"strings"
	"testing"
)

func TestDecidePickupListUsesSamplePrice(t *testing.T) {
	it := Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(82)}
	st := marketStats{Count: 6, Lowest: 4, P10: 4, P25: 5, Median: 8, P75: 12, Currency: "崇高石", Fresh24h: 3, Liq: "high"}
	d := DecideFromEvidence(it, st, false, false, false, 1)
	if d.Action != ActionPickupList {
		t.Fatalf("action = %q, want pickup_list", d.Action)
	}
	if d.ListAmount != 8 || !strings.Contains(d.ListPrice, "崇高石") {
		t.Fatalf("list = %g %s", d.ListAmount, d.ListPrice)
	}
	if d.ListAmount < 4 || d.ListAmount > 12 {
		t.Fatalf("invented price outside samples: %g", d.ListAmount)
	}
	if !strings.Contains(d.TitleTW, "掛") || !strings.Contains(d.Steps[len(d.Steps)-1], d.ListPrice) {
		t.Fatalf("title/steps = %q %#v", d.TitleTW, d.Steps)
	}
	if userJudgmentPhrase(d.SummaryTW) {
		t.Fatalf("left judgment to user: %s", d.SummaryTW)
	}
}

func TestDecideDoesNotInventPriceWithoutSamples(t *testing.T) {
	it := Item{BaseType: "符鍛重革腰帶", EnBaseType: "Runeforged Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(82)}
	d := DecideFromEvidence(it, marketStats{}, false, false, false, 0)
	if d.Action != ActionPickupCraft {
		t.Fatalf("action = %q, want pickup_craft", d.Action)
	}
	if d.ListPrice != "" || d.ListAmount != 0 {
		t.Fatalf("invented price %s / %g", d.ListPrice, d.ListAmount)
	}
	if !strings.Contains(d.SummaryTW, "不報價") && !strings.Contains(d.SummaryTW, "不會發明") && !strings.Contains(d.SummaryTW, "沒有可比") {
		t.Fatalf("must say no quote: %s", d.SummaryTW)
	}
}

func TestDecideLowIlvlNoSamplesVendors(t *testing.T) {
	it := Item{BaseType: "粗製弓", EnBaseType: "Crude Bow", Rarity: "Normal", ItemClass: "弓", TradeCategory: "weapon.bow", Ilvl: intPtr(10)}
	d := DecideFromEvidence(it, marketStats{}, false, false, false, 0)
	if d.Action != ActionVendor {
		t.Fatalf("action = %q, want vendor", d.Action)
	}
	if d.ListPrice != "" {
		t.Fatalf("vendor must not quote %s", d.ListPrice)
	}
}

func TestDecideCheapStarterVendors(t *testing.T) {
	it := Item{BaseType: "拼湊背心", EnBaseType: "Patchwork Vest", Rarity: "Normal", ItemClass: "身體護甲", TradeCategory: "armour.chest", Ilvl: intPtr(20)}
	st := marketStats{Count: 5, Lowest: 1, Median: 1, Currency: "崇高石", Fresh24h: 2, Liq: "medium"}
	d := DecideFromEvidence(it, st, false, false, false, 1)
	if d.Action != ActionVendor {
		t.Fatalf("action = %q, want vendor", d.Action)
	}
}

func TestDecideCheapExpertKeepsAsCraftBase(t *testing.T) {
	it := Item{BaseType: "符鍛重革腰帶", EnBaseType: "Runeforged Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(82)}
	st := marketStats{Count: 5, Lowest: 1, Median: 1, Currency: "崇高石", Fresh24h: 2, Liq: "medium"}
	d := DecideFromEvidence(it, st, false, false, false, 1)
	if d.Action != ActionPickupCraft {
		t.Fatalf("action = %q, want pickup_craft", d.Action)
	}
	if d.ListAmount != 0 {
		t.Fatalf("should not tell user to list at 1ex: %g", d.ListAmount)
	}
}

func TestDecideUniqueRedirects(t *testing.T) {
	d := DecideFromEvidence(Item{BaseType: "重革腰帶", Rarity: "Unique", Name: "某傳奇"}, marketStats{}, false, false, false, 0)
	if d.Action != ActionNotBase {
		t.Fatalf("action = %q", d.Action)
	}
}

func TestDecideCloudflareDoesNotInventPrice(t *testing.T) {
	it := Item{BaseType: "符鍛重革腰帶", EnBaseType: "Runeforged Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", Ilvl: intPtr(82)}
	d := DecideFromEvidence(it, marketStats{}, false, false, true, 1)
	if d.Action != ActionWait {
		t.Fatalf("action = %q, want wait", d.Action)
	}
	if d.ListPrice != "" {
		t.Fatalf("invented price on cloudflare: %s", d.ListPrice)
	}
	if !d.Cloudflare {
		t.Fatal("expected cloudflare")
	}
}

func TestDecideIlliquidKeepCraftsNotLists(t *testing.T) {
	it := Item{BaseType: "符鍛重革腰帶", EnBaseType: "Runeforged Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(82)}
	st := marketStats{Count: 4, Lowest: 10, Median: 12, Currency: "崇高石", Fresh24h: 0, Stale7d: 4, Liq: "illiquid"}
	d := DecideFromEvidence(it, st, false, false, false, 1)
	if d.Action != ActionPickupCraft {
		t.Fatalf("action = %q, want pickup_craft", d.Action)
	}
	if d.ListPrice != "" || d.ListAmount != 0 {
		t.Fatalf("must not list stale illiquid sample: %s %g", d.ListPrice, d.ListAmount)
	}
}

func TestDecide429WithoutCacheDoesNotInventPrice(t *testing.T) {
	it := Item{BaseType: "符鍛重革腰帶", EnBaseType: "Runeforged Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", Ilvl: intPtr(82)}
	d := DecideFromEvidence(it, marketStats{}, false, true, false, 1)
	if d.Action != ActionWait {
		t.Fatalf("action = %q, want wait", d.Action)
	}
	if d.ListPrice != "" {
		t.Fatalf("invented price on 429: %s", d.ListPrice)
	}
	if !d.RateLimited {
		t.Fatal("expected rateLimited")
	}
}

func TestDecideNoJudgmentPhrases(t *testing.T) {
	it := Item{BaseType: "日耀項鍊", EnBaseType: "Solar Amulet", Rarity: "Normal", ItemClass: "項鍊", TradeCategory: "accessory.amulet", Ilvl: intPtr(81)}
	d := DecideFromEvidence(it, marketStats{}, false, false, false, 0)
	joined := d.TitleTW + d.SummaryTW + strings.Join(d.Reasons, "") + strings.Join(d.Steps, "")
	if userJudgmentPhrase(joined) {
		t.Fatalf("judgment phrase: %s", joined)
	}
	if forbiddenName(joined) {
		t.Fatalf("forbidden name in %s", joined)
	}
}

func TestSummarizeIgnoresUniquesAndUsesDominantCurrency(t *testing.T) {
	st := summarizeListings([]Listing{
		{Amount: 2, Currency: "exalted", Rarity: "Normal"},
		{Amount: 3, Currency: "exalted", Rarity: "Magic", ExplicitN: 2},
		{Amount: 4, Currency: "exalted", Rarity: "Rare", ExplicitN: 1},
		{Amount: 90, Currency: "divine", Rarity: "Unique"},
		{Amount: 50, Currency: "exalted", Rarity: "Rare", ExplicitN: 6},
	})
	if st.Count != 3 {
		t.Fatalf("count = %d, want 3 comparable bases", st.Count)
	}
	if st.Currency != "崇高石" {
		t.Fatalf("currency = %s", st.Currency)
	}
	if st.Median < 2 || st.Median > 4 {
		t.Fatalf("median = %g", st.Median)
	}
}
