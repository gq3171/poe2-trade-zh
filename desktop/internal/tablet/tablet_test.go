package tablet

import (
	"context"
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

func TestResolveRitualTabletEnglish(t *testing.T) {
	en := ResolveEnglishBase(Item{BaseType: "儀式先驅者碑牌", EnBaseType: ""})
	if en != "Ritual Tablet" {
		t.Fatalf("old TW name = %q, want Ritual Tablet", en)
	}
	if got := ResolveEnglishBase(Item{BaseType: "祭祀碑牌"}); got != "Ritual Tablet" {
		t.Fatalf("current TW name = %q", got)
	}
	if got := ResolveEnglishBase(Item{EnBaseType: "Ritual Precursor Tablet"}); got != "Ritual Tablet" {
		t.Fatalf("old EN name = %q", got)
	}
	if got := ResolveEnglishBase(Item{EnBaseType: "Ritual Tablet"}); got != "Ritual Tablet" {
		t.Fatalf("current EN name = %q", got)
	}
	if got := ResolveEnglishBase(Item{EnBaseType: "Precursor Tablet", BaseType: "先驅者碑牌"}); got != "" {
		t.Fatalf("generic precursor must not invent a type, got %q", got)
	}
}

func TestIsTabletSimplifiedClassAndUses(t *testing.T) {
	uses := 8
	if !IsTablet(Item{ItemClass: "碑牌", TabletUses: &uses}) {
		t.Fatal("SC tablet class")
	}
	if !IsTablet(Item{BaseType: "仪式先驱者碑牌", TabletUses: &uses}) {
		t.Fatal("SC tablet name")
	}
}

func TestNoSearchDoesNotClaimNoComparables(t *testing.T) {
	it := Item{BaseType: "儀式先驅者碑牌", ItemClass: "碑牌", Rarity: "Rare", TabletUses: intPtr(10)}
	d := DecideFromEvidence(it, tradeq.Stats{}, Evidence{})
	joined := d.SummaryTW + strings.Join(d.Reasons, "")
	if strings.Contains(joined, "沒有可比的碑牌掛單") {
		t.Fatalf("claimed no comparables without search: %s", joined)
	}
}

func TestNormalRateLimitedStillCrafts(t *testing.T) {
	it := Item{BaseType: "先驅者碑牌", ItemClass: "碑牌", Rarity: "Normal", TabletUses: intPtr(8)}
	d := DecideFromEvidence(it, tradeq.Stats{}, Evidence{RateLimited: true})
	if d.Action != ActionCraft || d.CraftPath != "點金石" {
		t.Fatalf("action=%s craft=%s", d.Action, d.CraftPath)
	}
	d2 := DecideFromEvidence(it, tradeq.Stats{}, Evidence{Cloudflare: true})
	if d2.Action != ActionCraft {
		t.Fatalf("cloudflare action %s", d2.Action)
	}
}

func TestMagicCloudflareStillCrafts(t *testing.T) {
	it := Item{BaseType: "先驅者碑牌", ItemClass: "碑牌", Rarity: "Magic", TabletUses: intPtr(6)}
	d := DecideFromEvidence(it, tradeq.Stats{}, Evidence{Cloudflare: true})
	if d.Action != ActionCraft || d.CraftPath != "富豪石" {
		t.Fatalf("action=%s craft=%s", d.Action, d.CraftPath)
	}
}

func TestChineseTabletSearches(t *testing.T) {
	calls := 0
	searcher := tradeDoFunc(func(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
		calls++
		if method == "POST" {
			s := string(body)
			if !strings.Contains(s, "Ritual Tablet") {
				t.Fatalf("query missing current Ritual Tablet type: %s", s)
			}
			if strings.Contains(s, "Precursor") {
				t.Fatalf("must not search invented Precursor type: %s", s)
			}
			if !strings.Contains(s, "map.tablet") {
				t.Fatalf("missing category: %s", s)
			}
			return 200, []byte(`{"id":"q","total":0,"result":[]}`), nil
		}
		return 200, []byte(`{"result":[]}`), nil
	})
	s := NewService(t.TempDir())
	out := s.Decide(context.Background(), searcher, DecideRequest{
		Item: Item{BaseType: "儀式先驅者碑牌", ItemClass: "碑牌", Rarity: "Rare", TabletUses: intPtr(10)},
	})
	if calls == 0 {
		t.Fatal("Traditional Chinese tablet must search")
	}
	if out.Decision.Action == ActionKeep && strings.Contains(strings.Join(out.Decision.Reasons, ""), "沒有可比的碑牌掛單") && calls == 0 {
		t.Fatal("claimed no listings without searching")
	}
}

func TestBuildSearchQueryIncludesMods(t *testing.T) {
	it := Item{
		EnBaseType: "Ritual Tablet", Rarity: "Rare", TabletUses: intPtr(10),
		Mods: []string{"+40 to Spirit", "+80 to maximum Life"},
	}
	b, err := BuildSearchQuery(it)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"id"`) {
		t.Fatalf("expected stat id in query %s", s)
	}
}

func TestSimplifiedPackSizeParserOutputInRareTabletQuery(t *testing.T) {
	it := Item{
		BaseType: "驱灵仪式石板", ItemClass: "石板", Rarity: "Rare", TabletUses: intPtr(10),
		Mods: []string{"地圖內怪物群規模提高 15%"},
	}
	b, err := BuildSearchQuery(it)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "explicit.stat_2017682521") {
		t.Fatalf("parser pack-size line missing stat: %s", s)
	}
	if !strings.Contains(s, "Ritual Tablet") {
		t.Fatalf("must search Ritual Tablet: %s", s)
	}
	it.Mods = []string{"地圖 裂隙 中的怪物群落規模提高 12%"}
	b, err = BuildSearchQuery(it)
	if err != nil {
		t.Fatal(err)
	}
	s = string(b)
	if !strings.Contains(s, "explicit.stat_1210760818") {
		t.Fatalf("parser breach pack-size line missing stat: %s", s)
	}
	it.Mods = []string{"地圖內怪物群規模降低 15%"}
	b, err = BuildSearchQuery(it)
	if err != nil {
		t.Fatal(err)
	}
	s = string(b)
	if !strings.Contains(s, "explicit.stat_2017682521") {
		t.Fatalf("降低 pack-size missing stat: %s", s)
	}
	if strings.Contains(s, `"min":15`) || strings.Contains(s, `"min": 15`) {
		t.Fatalf("降低 must not use positive min: %s", s)
	}
	it.Mods = []string{"地圖 裂隙 中的怪物群落規模降低 12%"}
	b, err = BuildSearchQuery(it)
	if err != nil {
		t.Fatal(err)
	}
	s = string(b)
	if !strings.Contains(s, "explicit.stat_1210760818") {
		t.Fatalf("降低 breach pack-size missing stat: %s", s)
	}
}

func TestPropertyLinesAreNotOmittedMods(t *testing.T) {
	it := Item{
		BaseType: "祭祀碑牌", Rarity: "Rare", TabletUses: intPtr(10),
		Mods: []string{
			"剩餘次數: 10",
			"剩余次数 10",
			"Uses Remaining: 10",
			"物品等級: 80",
			"Item Level: 80",
			"增加 30% 地圖內找到的物品數量",
		},
	}
	_, omitted := modSearchFilters(it.Mods)
	if len(omitted) != 0 {
		t.Fatalf("property lines must not count as omitted: %#v", omitted)
	}
	d := DecideFromEvidence(it, tradeq.Stats{Count: 4, Median: 5, HasMedian: true, Currency: "崇高石"}, Evidence{Searched: true})
	if strings.Contains(strings.Join(d.Reasons, ""), "未納入可比搜尋") {
		t.Fatalf("must not show omitted sentence when real mods were included: %v", d.Reasons)
	}
}

func TestSimplifiedTrailingRaiseQuantityInQuery(t *testing.T) {
	for _, line := range []string{
		"地圖內的物品數量提高 30%",
		"地圖內找到的物品數量提高 30%",
	} {
		it := Item{
			BaseType: "祭祀碑牌", Rarity: "Rare", TabletUses: intPtr(10),
			Mods: []string{line},
		}
		b, err := BuildSearchQuery(it)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if !strings.Contains(s, "explicit.stat_2390685262") {
			t.Fatalf("%q missing quantity stat: %s", line, s)
		}
		plain := Item{BaseType: "祭祀碑牌", Rarity: "Rare", TabletUses: intPtr(10)}
		noMods, _ := BuildSearchQuery(plain)
		if s == string(noMods) {
			t.Fatalf("%q query must differ from uses-only", line)
		}
	}
}

func TestDecreaseModsUseNegativeMaxNotPositiveMin(t *testing.T) {
	cases := []string{
		"減少 15% 地圖內裂痕的怪物群大小",
		"減少 15% 地圖內裂痕的怪物群規模",
		"減少15%地圖內的怪物群大小",
		"減少 20% 地圖內的祭祀神壇所需的貢禮數量",
	}
	for _, line := range cases {
		it := Item{
			BaseType: "祭祀碑牌", Rarity: "Rare", TabletUses: intPtr(10),
			Mods: []string{line},
		}
		b, err := BuildSearchQuery(it)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if strings.Contains(s, `"min":15`) || strings.Contains(s, `"min": 15`) || strings.Contains(s, `"min":20`) || strings.Contains(s, `"min": 20`) {
			t.Fatalf("decrease %q must not use positive min: %s", line, s)
		}
		if !strings.Contains(s, `"max":-`) && !strings.Contains(s, `"max": -`) {
			t.Fatalf("decrease %q must use negative max or be omitted: %s", line, s)
		}
	}
}

func TestUnknownDecreaseModOmittedFromQuery(t *testing.T) {
	it := Item{
		BaseType: "祭祀碑牌", Rarity: "Rare", TabletUses: intPtr(10),
		Mods: []string{"減少 99% 不存在的虛構詞綴"},
	}
	b, err := BuildSearchQuery(it)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, `"min":99`) || strings.Contains(s, `"max":-99`) {
		t.Fatalf("unknown decrease must be omitted: %s", s)
	}
	st := tradeq.Stats{Count: 4, Lowest: 3, Median: 5, HasMedian: true, Currency: "崇高石"}
	d := DecideFromEvidence(it, st, Evidence{Searched: true})
	joined := strings.Join(d.Reasons, "")
	if !strings.Contains(joined, "未納入可比搜尋") {
		t.Fatalf("must say omitted mod: %s", joined)
	}
}

func TestSimplifiedShibanMapsToRitualTablet(t *testing.T) {
	if !IsTablet(Item{ItemClass: "石板", BaseType: "驱灵仪式石板"}) {
		t.Fatal("石板 class must be a tablet")
	}
	if got := ResolveEnglishBase(Item{BaseType: "驱灵仪式石板"}); got != "Ritual Tablet" {
		t.Fatalf("驱灵仪式石板 = %q", got)
	}
	b, err := BuildSearchQuery(Item{BaseType: "驱灵仪式石板", Rarity: "Rare", TabletUses: intPtr(10)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "Ritual Tablet") {
		t.Fatalf("must search Ritual Tablet: %s", b)
	}
}

func TestUnknownTabletKindDoesNotClaimSameBase(t *testing.T) {
	it := Item{BaseType: "未知石板", ItemClass: "石板", Rarity: "Rare", TabletUses: intPtr(10)}
	if ResolveEnglishBase(it) != "" {
		t.Fatal("unknown 石板 must not invent a type")
	}
	st := tradeq.Stats{Count: 4, Lowest: 3, Median: 5, HasMedian: true, Currency: "崇高石"}
	d := DecideFromEvidence(it, st, Evidence{Searched: true})
	joined := d.SummaryTW + strings.Join(d.Reasons, "")
	if strings.Contains(joined, "同基底") {
		t.Fatalf("must not say 同基底 when kind unknown: %s", joined)
	}
}

func TestTraditionalRareTabletQueryIncludesSpacedMods(t *testing.T) {
	withMods := Item{
		BaseType: "祭祀碑牌", Rarity: "Rare", TabletUses: intPtr(10),
		Mods: []string{"增加 30% 地圖內找到的物品數量"},
	}
	noMods := Item{BaseType: "祭祀碑牌", Rarity: "Rare", TabletUses: intPtr(10)}
	withQ, err := BuildSearchQuery(withMods)
	if err != nil {
		t.Fatal(err)
	}
	noQ, err := BuildSearchQuery(noMods)
	if err != nil {
		t.Fatal(err)
	}
	if string(withQ) == string(noQ) {
		t.Fatalf("rare tablet with mods must differ from uses-only query: %s", withQ)
	}
	if !strings.Contains(string(withQ), "explicit.stat_") {
		t.Fatalf("Traditional spaced mod must add a stat id: %s", withQ)
	}
	if !strings.Contains(string(withQ), "Ritual Tablet") {
		t.Fatalf("must search Ritual Tablet: %s", withQ)
	}
	raised := withMods
	raised.Mods = []string{"提高 30% 地圖內找到的物品數量"}
	raiseQ, err := BuildSearchQuery(raised)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raiseQ), "explicit.stat_") {
		t.Fatalf("提高 wording must add a stat id: %s", raiseQ)
	}
}

func TestDecideDoesNotAutoBatch(t *testing.T) {
	s := NewService(t.TempDir())
	it := Item{BaseType: "先驅者碑牌", EnBaseType: "Precursor Tablet", ItemClass: "碑牌", Rarity: "Rare", TabletUses: intPtr(4)}
	s.Decide(context.Background(), nil, DecideRequest{Item: it})
	if s.Batch().Count != 0 {
		t.Fatalf("auto batch %d", s.Batch().Count)
	}
	s.AddLastToBatch()
	if s.Batch().Count != 1 {
		t.Fatalf("opt-in batch %d", s.Batch().Count)
	}
	s.AddLastToBatch()
	if s.Batch().Count != 1 {
		t.Fatalf("dedupe failed %d", s.Batch().Count)
	}
}

type tradeDoFunc func(ctx context.Context, method, path string, body []byte) (int, []byte, error)

func (f tradeDoFunc) TradeDo(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	return f(ctx, method, path, body)
}
