package bases

import (
	"strings"
	"testing"
)

func TestDecidePickupListUsesSamplePrice(t *testing.T) {
	it := Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(82)}
	st := marketStats{Count: 6, Lowest: 4, P10: 4, P25: 5, Median: 8, P75: 12, HasMedian: true, Currency: "崇高石", Fresh24h: 3, Liq: "high"}
	d := DecideFromEvidence(it, st, EvidenceFlags{TradeCalls: 1})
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
	d := DecideFromEvidence(it, marketStats{}, EvidenceFlags{})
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
	d := DecideFromEvidence(it, marketStats{}, EvidenceFlags{})
	if d.Action != ActionVendor {
		t.Fatalf("action = %q, want vendor", d.Action)
	}
	if d.ListPrice != "" {
		t.Fatalf("vendor must not quote %s", d.ListPrice)
	}
}

func TestDecideCheapStarterVendors(t *testing.T) {
	it := Item{BaseType: "拼湊背心", EnBaseType: "Patchwork Vest", Rarity: "Normal", ItemClass: "身體護甲", TradeCategory: "armour.chest", Ilvl: intPtr(20)}
	st := marketStats{Count: 5, Lowest: 1, Median: 1, HasMedian: true, Currency: "崇高石", Fresh24h: 2, Liq: "medium"}
	d := DecideFromEvidence(it, st, EvidenceFlags{TradeCalls: 1})
	if d.Action != ActionVendor {
		t.Fatalf("action = %q, want vendor", d.Action)
	}
}

func TestDecideCheapExpertKeepsAsCraftBase(t *testing.T) {
	it := Item{BaseType: "符鍛重革腰帶", EnBaseType: "Runeforged Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(82)}
	st := marketStats{Count: 5, Lowest: 1, Median: 1, HasMedian: true, Currency: "崇高石", Fresh24h: 2, Liq: "medium"}
	d := DecideFromEvidence(it, st, EvidenceFlags{TradeCalls: 1})
	if d.Action != ActionPickupCraft {
		t.Fatalf("action = %q, want pickup_craft", d.Action)
	}
	if d.ListAmount != 0 {
		t.Fatalf("should not tell user to list at 1ex: %g", d.ListAmount)
	}
}

func TestNameOfDoesNotUseEnglish(t *testing.T) {
	n := nameOf(Item{EnBaseType: "Unknown Widget", BaseType: "Unknown Widget", Rarity: "Normal"})
	if n == "Unknown Widget" || !hasHan(n) && n != "這件底材" {
		t.Fatalf("English fallback %q", n)
	}
}

func TestDecideUniqueRedirects(t *testing.T) {
	d := DecideFromEvidence(Item{BaseType: "重革腰帶", Rarity: "Unique", Name: "某傳奇"}, marketStats{}, EvidenceFlags{})
	if d.Action != ActionNotBase {
		t.Fatalf("action = %q", d.Action)
	}
}

func TestDecideRareRedirectsToAppraisal(t *testing.T) {
	it := Item{BaseType: "瓦爾裹手", EnBaseType: "Vaal Gauntlets", Rarity: "Rare", ItemClass: "手套", TradeCategory: "armour.gloves", Ilvl: intPtr(81)}
	d := DecideFromEvidence(it, marketStats{}, EvidenceFlags{})
	if d.Action != ActionNotBase {
		t.Fatalf("rare must not be a base decision: %q %s", d.Action, d.SummaryTW)
	}
	if strings.Contains(d.SummaryTW, "不夠當終局胚子") {
		t.Fatalf("rare must not be graded as a starter base: %s", d.SummaryTW)
	}
	if !strings.Contains(d.TitleTW, "裝備估價") {
		t.Fatalf("title = %q", d.TitleTW)
	}
	joined := strings.Join(d.Steps, "") + d.SummaryTW
	if strings.Contains(joined, "再按熱鍵") || strings.Contains(joined, "按熱鍵查") {
		t.Fatalf("rare handoff must not require another hotkey: %s", joined)
	}
	if !strings.Contains(joined, "切到裝備估價") {
		t.Fatalf("must tell the user to open 裝備估價: %s", joined)
	}
}

func TestDecideCloudflareDoesNotInventPrice(t *testing.T) {
	it := Item{BaseType: "符鍛重革腰帶", EnBaseType: "Runeforged Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", Ilvl: intPtr(82)}
	d := DecideFromEvidence(it, marketStats{}, EvidenceFlags{Cloudflare: true, TradeCalls: 1})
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

func TestDecideQueryFailedDoesNotVendor(t *testing.T) {
	it := Item{BaseType: "粗製弓", EnBaseType: "Crude Bow", Rarity: "Normal", ItemClass: "弓", TradeCategory: "weapon.bow", Ilvl: intPtr(12)}
	d := DecideFromEvidence(it, marketStats{}, EvidenceFlags{QueryFailed: true, TradeCalls: 1})
	if d.Action == ActionVendor {
		t.Fatal("HTTP failure must not vendor from a missing price")
	}
	if d.Action != ActionWait {
		t.Fatalf("action = %q, want wait", d.Action)
	}
	if d.ListPrice != "" {
		t.Fatalf("invented price: %s", d.ListPrice)
	}
	if !strings.Contains(d.SummaryTW, "尚未查到") && !strings.Contains(d.TitleTW, "尚未查到") {
		t.Fatalf("must say price was not checked: %s %s", d.TitleTW, d.SummaryTW)
	}
}

func TestDecideInsufficientExactListingsDoesNotInventOrVendor(t *testing.T) {
	it := Item{BaseType: "粗製弓", EnBaseType: "Crude Bow", Rarity: "Normal", ItemClass: "弓", TradeCategory: "weapon.bow", Ilvl: intPtr(12)}
	d := DecideFromEvidence(it, marketStats{Count: 1, Median: 4, Currency: "崇高石"}, EvidenceFlags{Insufficient: true, TradeCalls: 2})
	if d.ListPrice != "" {
		t.Fatalf("must not invent from 1 mixed/insufficient sample: %s", d.ListPrice)
	}
	if d.Action == ActionVendor {
		t.Fatal("insufficient exact listings must not vendor as a priced conclusion")
	}
	if d.Action != ActionNoQuote {
		t.Fatalf("action = %q, want no_quote", d.Action)
	}
}

func TestDecideIlliquidKeepCraftsNotLists(t *testing.T) {
	it := Item{BaseType: "符鍛重革腰帶", EnBaseType: "Runeforged Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(82)}
	st := marketStats{Count: 4, Lowest: 10, Median: 12, HasMedian: true, Currency: "崇高石", Fresh24h: 0, Stale7d: 4, Liq: "illiquid"}
	d := DecideFromEvidence(it, st, EvidenceFlags{TradeCalls: 1})
	if d.Action != ActionPickupCraft {
		t.Fatalf("action = %q, want pickup_craft", d.Action)
	}
	if d.ListPrice != "" || d.ListAmount != 0 {
		t.Fatalf("must not list stale illiquid sample: %s %g", d.ListPrice, d.ListAmount)
	}
}

func TestDecide429WithoutCacheDoesNotInventPrice(t *testing.T) {
	it := Item{BaseType: "符鍛重革腰帶", EnBaseType: "Runeforged Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", Ilvl: intPtr(82)}
	d := DecideFromEvidence(it, marketStats{}, EvidenceFlags{RateLimited: true, TradeCalls: 1})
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

func forbiddenName(s string) bool {
	a := "藏身" + "处" + "战神"
	b := "藏身" + "處" + "戰神"
	c := "Hideout" + " " + "Warrior"
	return strings.Contains(s, a) || strings.Contains(s, b) || strings.Contains(s, c)
}

func TestDecideNoJudgmentPhrases(t *testing.T) {
	it := Item{BaseType: "日耀項鍊", EnBaseType: "Solar Amulet", Rarity: "Normal", ItemClass: "項鍊", TradeCategory: "accessory.amulet", Ilvl: intPtr(81)}
	d := DecideFromEvidence(it, marketStats{}, EvidenceFlags{})
	joined := d.TitleTW + d.SummaryTW + strings.Join(d.Reasons, "") + strings.Join(d.Steps, "")
	if userJudgmentPhrase(joined) {
		t.Fatalf("judgment phrase: %s", joined)
	}
	if forbiddenName(joined) {
		t.Fatalf("forbidden name in %s", joined)
	}
}

func TestSummarizeIgnoresUniquesRaresAndConvertsCurrency(t *testing.T) {
	st := summarizeListings([]Listing{
		{Amount: 2, Currency: "exalted", Rarity: "Normal", Ilvl: 82},
		{Amount: 3, Currency: "exalted", Rarity: "Magic", ExplicitN: 2, Ilvl: 82},
		{Amount: 4, Currency: "exalted", Rarity: "Rare", ExplicitN: 1, Ilvl: 82},
		{Amount: 90, Currency: "divine", Rarity: "Unique", Ilvl: 82},
		{Amount: 50, Currency: "exalted", Rarity: "Rare", ExplicitN: 6, Ilvl: 82},
	})
	if st.Count != 2 {
		t.Fatalf("count = %d, want 2 comparable bases (rares excluded)", st.Count)
	}
	if st.Currency != "崇高石" {
		t.Fatalf("currency = %s", st.Currency)
	}
	if st.Median < 2 || st.Median > 3 {
		t.Fatalf("median = %g", st.Median)
	}
}

func TestFilterComparableRequiresExactIlvlAndSockets(t *testing.T) {
	it := Item{EnBaseType: "Heavy Belt", Rarity: "Normal", Ilvl: intPtr(82), Sockets: 0}
	got := filterComparableListings([]Listing{
		{Amount: 5, Currency: "exalted", Rarity: "Normal", Ilvl: 82, Sockets: 0},
		{Amount: 5.5, Currency: "exalted", Rarity: "Normal", Ilvl: 82, Sockets: 0},
		{Amount: 6, Currency: "exalted", Rarity: "Normal", Ilvl: 81, Sockets: 0},
		{Amount: 7, Currency: "exalted", Rarity: "Normal", Ilvl: 82, Sockets: 2},
		{Amount: 6.5, Currency: "exalted", Rarity: "Normal", Ilvl: 82, Sockets: 1},
		{Amount: 8, Currency: "exalted", Rarity: "Rare", Ilvl: 82, Sockets: 0, ExplicitN: 1},
		{Amount: 9, Currency: "exalted", Rarity: "Magic", Ilvl: 82, Sockets: 0},
	}, it)
	if len(got) != 2 {
		t.Fatalf("got %d, want 2 exact ilvl/socket/rarity normals (magic excluded)", len(got))
	}
}

func TestFilterComparableRejectsOtherCraftingRarity(t *testing.T) {
	it := Item{EnBaseType: "Heavy Belt", Rarity: "Magic", Ilvl: intPtr(82), Sockets: 0}
	got := filterComparableListings([]Listing{
		{Amount: 13, Currency: "exalted", Rarity: "Normal", Ilvl: 82, Sockets: 0},
		{Amount: 43, Currency: "exalted", Rarity: "Magic", Ilvl: 82, Sockets: 0},
		{Amount: 44, Currency: "exalted", Rarity: "Magic", Ilvl: 82, Sockets: 0},
	}, it)
	if len(got) != 2 {
		t.Fatalf("got %d, want 2 magic only", len(got))
	}
	if got[0].Amount < 40 {
		t.Fatalf("normal listing leaked into magic sample: %+v", got)
	}
}

func TestSummarizeConvertsDivineInsteadOfDropping(t *testing.T) {
	st := summarizeListingsRates([]Listing{
		{Amount: 1, Currency: "exalted", Rarity: "Normal", Ilvl: 82},
		{Amount: 2, Currency: "exalted", Rarity: "Normal", Ilvl: 82},
		{Amount: 1, Currency: "divine", Rarity: "Normal", Ilvl: 82},
		{Amount: 1.2, Currency: "divine", Rarity: "Normal", Ilvl: 82},
	}, CurrencyRates{DivineToExalted: 370, ChaosToExalted: 16})
	if st.Count != 4 {
		t.Fatalf("count = %d, want 4 (divine converted, not dropped)", st.Count)
	}
	if st.Median < 10 {
		t.Fatalf("median = %g; dropping divine would leave only the cheap exalted end (~1.5)", st.Median)
	}
	if !st.HasMedian {
		t.Fatal("live rates must keep HasMedian")
	}
	if st.Currency != "崇高石" {
		t.Fatalf("currency = %s, want 崇高石 after conversion", st.Currency)
	}
}

func TestSummarizeMixedWithoutLiveRatesIsNotMedian(t *testing.T) {
	st := summarizeListings([]Listing{
		{Amount: 1, Currency: "exalted", Rarity: "Normal", Ilvl: 82},
		{Amount: 2, Currency: "exalted", Rarity: "Normal", Ilvl: 82},
		{Amount: 1, Currency: "divine", Rarity: "Normal", Ilvl: 82},
		{Amount: 0.5, Currency: "chaos", Rarity: "Normal", Ilvl: 82},
	})
	if st.HasMedian {
		t.Fatalf("missing live rates must not label mixed currency as a median: %+v", st)
	}
}

func TestFormatPriceSmallNonzero(t *testing.T) {
	got := formatPrice(0.01, "崇高石")
	if got == "0 崇高石" || strings.Contains(got, " 0 ") {
		t.Fatalf("tiny price rounded to zero: %q", got)
	}
	if !strings.Contains(got, "0.01") {
		t.Fatalf("want a small nonzero price, got %q", got)
	}
	it := Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(82)}
	d := DecideFromEvidence(it, marketStats{RangeLow: 0.01, RangeHigh: 5, Currency: "崇高石"}, EvidenceFlags{WideMarket: true, RangeOnly: true, TradeCalls: 6})
	joined := d.TitleTW + d.SummaryTW + d.EvidenceNoteTW
	if strings.Contains(joined, "低價約 0 崇高石") {
		t.Fatalf("range note rounded 0.01 to 0: %s", joined)
	}
}

func TestDecideRangeOnlyIsNotAMedian(t *testing.T) {
	it := Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(82)}
	d := DecideFromEvidence(it, marketStats{RangeLow: 2, RangeHigh: 100, Currency: "崇高石"}, EvidenceFlags{WideMarket: true, RangeOnly: true, TradeCalls: 6})
	if d.ListPrice != "" || d.ListAmount != 0 {
		t.Fatalf("range-only must not invent a median: %s %g", d.ListPrice, d.ListAmount)
	}
	if d.Insufficient || d.TitleTW == "可比掛單不足，不報價" {
		t.Fatalf("large market must not be called thin: %+v", d)
	}
	joined := d.TitleTW + d.SummaryTW + d.EvidenceNoteTW
	if strings.Contains(joined, "中位 "+formatPrice(51, "崇高石")) || strings.Contains(d.TitleTW, "掛 ") {
		t.Fatalf("must not present a blended median: %s", joined)
	}
	if !strings.Contains(joined, "區間不是中位") && !strings.Contains(joined, "不是中位") {
		t.Fatalf("must say the ends are not a median: %s", joined)
	}
	if !d.RangeOnly {
		t.Fatal("expected rangeOnly")
	}
}

func TestDecideEqualRangeDoesNotSayDearMissing(t *testing.T) {
	it := Item{BaseType: "重革腰帶", EnBaseType: "Heavy Belt", Rarity: "Normal", ItemClass: "腰帶", TradeCategory: "accessory.belt", Ilvl: intPtr(82)}
	d := DecideFromEvidence(it, marketStats{RangeLow: 5, RangeHigh: 5, Currency: "崇高石"}, EvidenceFlags{WideMarket: true, RangeOnly: true, TradeCalls: 6})
	joined := d.TitleTW + d.SummaryTW + d.EvidenceNoteTW
	if strings.Contains(joined, "高價端未取到") {
		t.Fatalf("expensive end was fetched at the same price: %s", joined)
	}
	if !strings.Contains(joined, "區間不是中位") {
		t.Fatalf("must still say the number is a range: %s", joined)
	}
	if d.ListPrice != "" {
		t.Fatalf("must not quote a median: %s", d.ListPrice)
	}
}

func TestSummarizeUnconvertedCurrencyRefusesMedian(t *testing.T) {
	st := summarizeListings([]Listing{
		{Amount: 4, Currency: "exalted", Rarity: "Normal", Ilvl: 82},
		{Amount: 5, Currency: "exalted", Rarity: "Normal", Ilvl: 82},
		{Amount: 2, Currency: "regal", Rarity: "Normal", Ilvl: 82},
	})
	if st.HasMedian {
		t.Fatalf("must not call the remainder a median after dropping regal: %+v", st)
	}
	st2 := summarizeListingsRates([]Listing{
		{Amount: 4, Currency: "exalted", Rarity: "Normal", Ilvl: 82},
		{Amount: 2, Currency: "regal", Rarity: "Normal", Ilvl: 82},
		{Amount: 2, Currency: "regal", Rarity: "Normal", Ilvl: 82},
	}, CurrencyRates{DivineToExalted: 370, ChaosToExalted: 16, Extra: map[string]float64{"regal": 8}})
	if !st2.HasMedian || st2.Count != 3 {
		t.Fatalf("with a regal rate, all three should convert: %+v", st2)
	}
}
