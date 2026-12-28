package experience

import (
	"strings"
	"testing"
	"time"

	"poe2-price-checker/internal/ai"
)

func bootListing(account string, amount float64, currency string, ilvl int, mods []string) ai.ListingPayload {
	return bootListingBase(account, amount, currency, ilvl, "精細脛甲", mods)
}

func bootListingBase(account string, amount float64, currency string, ilvl int, base string, mods []string) ai.ListingPayload {
	return ai.ListingPayload{
		Amount:   amount,
		Currency: currency,
		Account:  account,
		Mods:     mods,
		Params:   &ai.ListingParams{BaseType: base, Ilvl: ilvl, Sockets: 2, Rarity: "Rare"},
	}
}

func vaalGauntlet(account string, amount float64, currency string, ilvl int, high bool) ai.ListingPayload {
	mods := []string{"+40 最大生命", "+18% 火焰抗性"}
	life, ele, skill := 40.0, 18.0, 0
	if high {
		mods = []string{
			"+156 最大生命",
			"攻擊附加 13 至 19 火焰傷害",
			"增加 36% 閃避和能量護盾",
			"+37% 火焰抗性",
			"全部近戰技能的等級 +2",
			"每個被擊殺的敵人，獲得 33 魔力",
			"+18% 冰冷抗性",
		}
		life, ele, skill = 156, 55, 2
	}
	return ai.ListingPayload{
		Amount:   amount,
		Currency: currency,
		Account:  account,
		Mods:     mods,
		RuneMods: []string{"+18% 冰冷抗性"},
		Params: &ai.ListingParams{
			BaseType:   "瓦爾裹手",
			ItemClass:  "手套",
			Rarity:     "Rare",
			Ilvl:       ilvl,
			ReqLevel:   75,
			Quality:    20,
			Sockets:    1,
			RuneCount:  1,
			Evasion:    147,
			ES:         44,
			Life:       life,
			EleRes:     ele,
			SkillLevel: skill,
			ParsedMods: true,
		},
	}
}

func TestPoolKeyUsesExactBaseAndExactIlvl(t *testing.T) {
	a := poolKey("瓦爾裹手", "Rare", "", 81)
	b := poolKey("瓦爾裹手", "Rare", "", 80)
	if a == "" || a == b {
		t.Fatalf("exact item level must split pools: %q vs %q", a, b)
	}
	if !strings.Contains(a, "81") || strings.Contains(a, "80") {
		t.Fatalf("pool must pin item level 81, got %q", a)
	}
	otherBase := poolKey("火漆裹手", "Rare", "", 81)
	if a == otherBase {
		t.Fatalf("different glove bases must not share a pool: %q", a)
	}
	if strings.Contains(a, "手套") || strings.Contains(a, "armour.gloves") {
		t.Fatalf("rare pool must not be the whole glove category: %q", a)
	}
	if strings.Contains(a, "75") {
		t.Fatalf("requirement level must not be the grouping key: %q", a)
	}
	if poolKey("瓦爾裹手", "Rare", "", 0) != "" {
		t.Fatal("unknown item level must not form a comparable pool")
	}
	if poolKey("", "Rare", "", 81) != "" {
		t.Fatal("class-only pool is not allowed")
	}
	if poolKey("瓦爾裹手", "Rare", "", 81) != poolKey("Vaal Wraps", "Rare", "", 81) {
		t.Fatalf("Chinese and English names must be one pool: %q vs %q", poolKey("瓦爾裹手", "Rare", "", 81), poolKey("Vaal Wraps", "Rare", "", 81))
	}
	if poolKey("瓦爾裹手", "Rare", "", 81) == poolKey("瓦爾裹手", "Magic", "", 81) {
		t.Fatal("rare and magic must not share a pool")
	}
	if poolKey("瓦爾裹手", "Rare", "", 81) == poolKey("瓦爾裹手", "Unique", "惡行", 81) {
		t.Fatal("rare and unique must not share a pool")
	}
	u := poolKey("Vaal Wraps", "Unique", "Headhunter", 81)
	if !strings.HasPrefix(u, "unique:") || !strings.Contains(u, "81") {
		t.Fatalf("unique pool = %q", u)
	}
}

func TestQuinnVaalGauntletsCompareOnlySameBaseSameIlvl(t *testing.T) {
	st := NewStore(t.TempDir())
	rates := ai.CurrencyRates{DivineToExalted: 100, DivineToChaos: 50, ChaosToExalted: 2}
	var listings []ai.ListingPayload
	for i, acc := range []string{"a", "b", "c", "d"} {
		listings = append(listings, vaalGauntlet(acc, 6+float64(i), "divine", 81, true))
		listings = append(listings, vaalGauntlet(acc+"x", 12+float64(i), "exalted", 81, false))
	}
	exp, learned, err := st.IngestAndLearn("Conquerors of Wraeclast", "armour.gloves", "手套", "瓦爾裹手", "Rare", "惡行", listings, rates)
	if err != nil {
		t.Fatal(err)
	}
	if !learned {
		t.Fatalf("expected learning for 瓦爾裹手 ilvl 81, lessons=%+v pool=%d", exp.MarketLessons, len(exp.ListingPool))
	}
	var cmp Lesson
	for _, l := range exp.MarketLessons {
		if l.Source == SourceMarketCompare {
			cmp = l
			break
		}
	}
	if cmp.ID == "" {
		t.Fatal("missing market_compare lesson")
	}
	if cmp.BaseType != "瓦爾裹手" || cmp.Ilvl != 81 {
		t.Fatalf("lesson group = %s ilvl %d", cmp.BaseType, cmp.Ilvl)
	}
	if !strings.Contains(cmp.Text, "瓦爾裹手") || !strings.Contains(cmp.Text, "物品等級 81") {
		t.Fatalf("lesson should name exact base and item level, got %q", cmp.Text)
	}
	if strings.Contains(cmp.Text, "需求") || strings.Contains(cmp.Text, "物品等級（") {
		t.Fatalf("grouping fields must not be the explained attributes: %q params=%+v", cmp.Text, cmp.Params)
	}
	for _, p := range cmp.Params {
		if ai.IsGroupingParam(p.Key) || p.Key == "req_level" && p.HighAvg == p.LowAvg {
			if ai.IsGroupingParam(p.Key) {
				t.Fatalf("grouping param %s leaked into the reason", p.Key)
			}
		}
	}
	if len(cmp.Params) == 0 && len(cmp.Patterns) == 0 {
		t.Fatal("expected attribute regularities (affixes / defences / sockets / runes / quality)")
	}

	ilvl81 := 81
	req75 := 75
	same := ai.ItemPayload{
		Name: "惡行", BaseType: "瓦爾裹手", EnBaseType: "Vaal Wraps",
		ItemClass: "手套", Rarity: "Rare", TradeCategory: "armour.gloves",
		Ilvl: &ilvl81, ReqLevel: &req75,
	}
	ctx := st.BuildPromptContext("Conquerors of Wraeclast", same)
	if !strings.Contains(ctx, "市集對照") {
		t.Fatalf("later evaluation of 瓦爾裹手 ilvl 81 missing 市集對照: %q", ctx)
	}
	hints := st.LearnedHints("Conquerors of Wraeclast", same)
	if len(hints) == 0 {
		t.Fatal("hints should apply to 瓦爾裹手 at item level 81")
	}

	ilvl80 := 80
	otherIlvl := same
	otherIlvl.Ilvl = &ilvl80
	if n := st.LearnedHints("Conquerors of Wraeclast", otherIlvl); len(n) != 0 {
		t.Fatalf("item level 80 must not reuse the ilvl 81 regularity: %+v", n)
	}
	otherBase := same
	otherBase.BaseType = "火漆裹手"
	otherBase.EnBaseType = "Fireproof Gauntlets"
	if n := st.LearnedHints("Conquerors of Wraeclast", otherBase); len(n) != 0 {
		t.Fatalf("a different glove base must not reuse 瓦爾裹手: %+v", n)
	}
	classOnly := ai.ItemPayload{ItemClass: "手套", Rarity: "Rare", Ilvl: &ilvl81}
	if n := st.LearnedHints("Conquerors of Wraeclast", classOnly); len(n) != 0 {
		t.Fatalf("glove category must not reuse a 瓦爾裹手 regularity: %+v", n)
	}
}

func TestIngestDoesNotWidenThinExactGroup(t *testing.T) {
	st := NewStore(t.TempDir())
	rates := ai.CurrencyRates{DivineToExalted: 100, DivineToChaos: 50, ChaosToExalted: 2}
	var listings []ai.ListingPayload
	for i, acc := range []string{"a", "b", "c", "d"} {
		listings = append(listings, vaalGauntlet(acc, 6+float64(i), "divine", 81, true))
		listings = append(listings, vaalGauntlet(acc+"x", 12+float64(i), "exalted", 80, false))
		listings = append(listings, bootListingBase(acc+"g", 5+float64(i), "divine", 81, "火漆裹手", []string{"+40 最大生命"}))
	}
	exp, learned, err := st.IngestAndLearn("Conquerors of Wraeclast", "armour.gloves", "手套", "手套胚", "Rare", "", listings, rates)
	if err != nil {
		t.Fatal(err)
	}
	if learned {
		t.Fatalf("must not widen across item levels or bases, lessons=%+v", exp.MarketLessons)
	}
	keys := map[string]int{}
	for _, c := range exp.ListingPool {
		keys[c.Key]++
		if c.Params != nil && c.Params.ReqLevel != 0 && strings.Contains(c.Key, "75") && !strings.Contains(c.Key, "ilvl:75") {
			t.Fatalf("pool key looks like it used requirement level: %q", c.Key)
		}
	}
	if len(keys) < 3 {
		t.Fatalf("expected separate pools for base+ilvl, got %v", keys)
	}
	want81 := poolKey("瓦爾裹手", "Rare", "", 81)
	if keys[want81] != 4 {
		t.Fatalf("瓦爾裹手 ilvl 81 pool = %d, keys=%v", keys[want81], keys)
	}
}

func TestIngestAndLearnDoesNotLearnFromThreeListings(t *testing.T) {
	st := NewStore(t.TempDir())
	rates := ai.CurrencyRates{DivineToExalted: 100, ChaosToExalted: 2, DivineToChaos: 50}
	listings := []ai.ListingPayload{
		vaalGauntlet("a", 6, "divine", 81, true),
		vaalGauntlet("b", 12, "exalted", 81, false),
		vaalGauntlet("c", 15, "exalted", 81, false),
	}
	_, learned, err := st.IngestAndLearn("Conquerors of Wraeclast", "armour.gloves", "手套", "瓦爾裹手", "Rare", "", listings, rates)
	if err != nil {
		t.Fatal(err)
	}
	if learned {
		t.Fatal("a one-off handful of listings must not become a market regularity")
	}
}

func TestLearnStalePoolsDoesNotCallTrade2(t *testing.T) {
	st := NewStore(t.TempDir())
	_, n, err := st.LearnStalePools("Conquerors of Wraeclast", ai.CurrencyRates{})
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("empty pool learned %d keys", n)
	}
}

func TestParseLearnTokenExactIlvl(t *testing.T) {
	got := parseLearnToken("base:瓦爾裹手|ilvl:81")
	if got.BaseType != "Vaal Wraps" || got.Ilvl != 81 || !strings.EqualFold(got.Rarity, "rare") {
		t.Fatalf("%+v, want canonical English Vaal Wraps ilvl 81", got)
	}
	if parseLearnToken("base:vaal wraps|ilvl:81").BaseType != "Vaal Wraps" {
		t.Fatalf("pool token must round-trip to Vaal Wraps, got %+v", parseLearnToken("base:vaal wraps|ilvl:81"))
	}
	if parseLearnToken("base:瓦爾裹手|82+").Ilvl != 0 {
		t.Fatal("legacy item-level band must not be treated as an exact item level")
	}
	if parseLearnToken("class:手套|ilvl:81").BaseType != "" {
		t.Fatal("class-wide tokens must be rejected")
	}
}

func TestEnglishAndChineseBasesShareOnePoolAndDisplayTW(t *testing.T) {
	st := NewStore(t.TempDir())
	rates := ai.CurrencyRates{DivineToExalted: 100, DivineToChaos: 50, ChaosToExalted: 2}
	var listings []ai.ListingPayload
	enMods := []string{"+150 to maximum Life", "+37% to Fire Resistance", "+2 to Level of all Melee Skills", "36% increased Evasion and Energy Shield"}
	twMods := []string{"+40 最大生命", "+18% 火焰抗性"}
	for i, acc := range []string{"a", "b", "c", "d"} {
		listings = append(listings, ai.ListingPayload{
			Amount: 6 + float64(i), Currency: "divine", Account: acc, Mods: enMods,
			Params: &ai.ListingParams{BaseType: "Vaal Wraps", ItemClass: "Gloves", Rarity: "Rare", Ilvl: 81},
		})
		listings = append(listings, ai.ListingPayload{
			Amount: 12 + float64(i), Currency: "exalted", Account: acc + "x", Mods: twMods,
			Params: &ai.ListingParams{BaseType: "瓦爾裹手", ItemClass: "手套", Rarity: "Rare", Ilvl: 81},
		})
	}
	exp, learned, err := st.IngestAndLearn("Conquerors of Wraeclast", "armour.gloves", "手套", "瓦爾裹手", "Rare", "", listings, rates)
	if err != nil {
		t.Fatal(err)
	}
	if !learned {
		t.Fatalf("EN+TW names must form one comparable group, lessons=%+v pool=%d keys=%v", exp.MarketLessons, len(exp.ListingPool), poolKeys(exp))
	}
	keys := map[string]int{}
	for _, c := range exp.ListingPool {
		keys[c.Key]++
	}
	if len(keys) != 1 {
		t.Fatalf("expected one canonical pool, got %v", keys)
	}
	var cmp Lesson
	for _, l := range exp.MarketLessons {
		if l.Source == SourceMarketCompare {
			cmp = l
			break
		}
	}
	if cmp.BaseType != "瓦爾裹手" {
		t.Fatalf("lesson base display = %q, want 瓦爾裹手", cmp.BaseType)
	}
	if strings.Contains(cmp.Text, "Vaal") || strings.Contains(cmp.Text, "maximum Life") || strings.Contains(cmp.Text, "Evasion and Energy Shield") || strings.Contains(cmp.Text, "Fire Resistance") {
		t.Fatalf("lesson text must be Traditional Chinese, got %q", cmp.Text)
	}
	if !strings.Contains(cmp.Text, "瓦爾裹手") || !strings.Contains(cmp.Text, "物品等級 81") {
		t.Fatalf("lesson should name exact TW base and item level, got %q", cmp.Text)
	}

	ilvl81 := 81
	item := ai.ItemPayload{
		Name: "惡行", BaseType: "瓦爾裹手", EnBaseType: "Vaal Wraps",
		ItemClass: "手套", Rarity: "Rare", Ilvl: &ilvl81,
		Mods: []ai.ModPayload{
			{Text: "+156 最大生命"},
			{Text: "增加 36% 閃避和能量護盾"},
			{Text: "+37% 火焰抗性"},
			{Text: "全部近戰技能的等級 +2"},
		},
	}
	hints := st.LearnedHints("Conquerors of Wraeclast", item)
	if len(hints) == 0 {
		t.Fatal("later eval of 瓦爾裹手 ilvl 81 must find the lesson")
	}
	for _, h := range hints {
		for _, p := range h.Patterns {
			if strings.Contains(p, "increased") || strings.Contains(p, "maximum Life") {
				t.Fatalf("stored pattern still English: %q", p)
			}
			if !ai.ItemHasAffixPattern(item, p) {
				t.Fatalf("later match missed affix the item has: %q", p)
			}
		}
	}
}

func poolKeys(exp *LeagueExperience) map[string]int {
	keys := map[string]int{}
	if exp == nil {
		return keys
	}
	for _, c := range exp.ListingPool {
		keys[c.Key]++
	}
	return keys
}

func TestQuinnClipboardNotClassedCheapAndRarityStaysRare(t *testing.T) {
	st := NewStore(t.TempDir())
	rates := ai.CurrencyRates{DivineToExalted: 100, DivineToChaos: 50, ChaosToExalted: 2}
	var listings []ai.ListingPayload
	for i, acc := range []string{"a", "b", "c", "d"} {
		listings = append(listings, ai.ListingPayload{
			Amount: 6 + float64(i), Currency: "divine", Account: acc,
			Mods:   []string{"+150 to maximum Life", "+37% to Fire Resistance", "+2 to Level of all Melee Skills"},
			Params: &ai.ListingParams{BaseType: "Vaal Wraps", Rarity: "Rare", Ilvl: 81, Life: 150, EleRes: 37, SkillLevel: 2, ExplicitCount: 3, ParsedMods: true},
		})
		listings = append(listings, ai.ListingPayload{
			Amount: 12 + float64(i), Currency: "exalted", Account: acc + "x",
			Mods:   []string{"+40 to maximum Life", "+12% to Fire Resistance"},
			Params: &ai.ListingParams{BaseType: "Vaal Wraps", Rarity: "Rare", Ilvl: 81, Life: 40, EleRes: 12, ExplicitCount: 2, ParsedMods: true},
		})
	}
	exp, learned, err := st.IngestAndLearn("Conquerors of Wraeclast", "armour.gloves", "手套", "瓦爾裹手", "Rare", "", listings, rates)
	if err != nil {
		t.Fatal(err)
	}
	if !learned {
		t.Fatalf("expected learn, lessons=%+v", exp.MarketLessons)
	}
	var cmp Lesson
	for _, l := range exp.MarketLessons {
		if l.Source == SourceMarketCompare {
			cmp = l
			break
		}
	}
	for _, p := range cmp.Params {
		if p.Key == "life" && p.HighAvg > 200 {
			t.Fatalf("Life was accumulated on reuse: high %g vs low %g", p.HighAvg, p.LowAvg)
		}
		if p.Key == "ele_res" && p.HighAvg > 80 {
			t.Fatalf("EleRes was accumulated on reuse: high %g vs low %g", p.HighAvg, p.LowAvg)
		}
		if p.Key == "granted_skill" {
			t.Fatalf("melee +2 skill level must not be 賦予技能: %+v", p)
		}
	}
	if strings.Contains(cmp.Text, "Regenerate") || strings.Contains(cmp.Text, "Allocates") && !strings.Contains(cmp.Text, "配置") {
		t.Fatalf("lesson presented English: %q", cmp.Text)
	}

	ilvl81 := 81
	item := ai.ItemPayload{
		Name: "惡行", BaseType: "瓦爾裹手", EnBaseType: "Vaal Wraps",
		ItemClass: "手套", Rarity: "Rare", Ilvl: &ilvl81,
		Mods: []ai.ModPayload{
			{Text: "+156 最大生命"},
			{Text: "+37% 火焰抗性"},
			{Text: "全部近戰技能的等級+2"},
		},
		Pseudo: &ai.PseudoSummary{TotalLife: 156, TotalEleRes: 37},
	}
	hints := st.LearnedHints("Conquerors of Wraeclast", item)
	if len(hints) == 0 {
		t.Fatal("rare 瓦爾裹手 ilvl 81 must receive the rare lesson")
	}
	uniqueItem := item
	uniqueItem.Rarity = "Unique"
	if n := st.LearnedHints("Conquerors of Wraeclast", uniqueItem); len(n) != 0 {
		t.Fatalf("unique item must not reuse a rare lesson: %+v", n)
	}
	magicItem := item
	magicItem.Rarity = "Magic"
	if n := st.LearnedHints("Conquerors of Wraeclast", magicItem); len(n) != 0 {
		t.Fatalf("magic item must not reuse a rare lesson: %+v", n)
	}

	req := ai.EvaluateRequest{
		Item: item,
		Stats: ai.StatsPayload{
			Total: 8, P10: 8, P25: 12, P75: 18, FreshCount24h: 3, Liquidity: ai.LiquidityHigh,
			Groups: []ai.CurrencyGroupStats{{Currency: "exalted", Name: "崇高石", Count: 8, Lowest: 7, Median: 14}},
		},
		Listings: []ai.ListingPayload{
			{Amount: 7, Currency: "exalted"},
			{Amount: 10, Currency: "exalted"},
			{Amount: 14, Currency: "exalted"},
		},
		LearnedMarket: hints,
	}
	d := ai.DecidePrice(req)
	joined := strings.Join(d.Reasons, " ")
	if strings.Contains(joined, "這件沒有") {
		t.Fatalf("Quinn gloves have the premium attributes; must not say they lack them: %v list=%g", d.Reasons, d.ListAmount)
	}
	if d.ListAmount == 12 && strings.Contains(joined, "偏低側") {
		t.Fatalf("must not lower 14 to P25 12 for a false missing-attribute reason: %v", d.Reasons)
	}
}

func TestLessonSkipsUntranslatedEnglishAndKeepsAllocatesTW(t *testing.T) {
	st := NewStore(t.TempDir())
	rates := ai.CurrencyRates{DivineToExalted: 100, DivineToChaos: 50, ChaosToExalted: 2}
	var listings []ai.ListingPayload
	for i, acc := range []string{"a", "b", "c", "d"} {
		listings = append(listings, ai.ListingPayload{
			Amount: 6 + float64(i), Currency: "divine", Account: acc,
			Mods: []string{
				"+150 to maximum Life",
				"Allocates Stormcharged",
				"Regenerate 5.2 Life per second",
			},
			Params: &ai.ListingParams{BaseType: "Vaal Wraps", Rarity: "Rare", Ilvl: 81, Life: 150, ParsedMods: true},
		})
		listings = append(listings, ai.ListingPayload{
			Amount: 12 + float64(i), Currency: "exalted", Account: acc + "x",
			Mods:   []string{"+40 to maximum Life"},
			Params: &ai.ListingParams{BaseType: "Vaal Wraps", Rarity: "Rare", Ilvl: 81, Life: 40, ParsedMods: true},
		})
	}
	exp, learned, err := st.IngestAndLearn("Conquerors of Wraeclast", "armour.gloves", "手套", "瓦爾裹手", "Rare", "", listings, rates)
	if err != nil {
		t.Fatal(err)
	}
	if !learned {
		t.Fatalf("expected learn, lessons=%+v", exp.MarketLessons)
	}
	var cmp Lesson
	for _, l := range exp.MarketLessons {
		if l.Source == SourceMarketCompare {
			cmp = l
			break
		}
	}
	if strings.Contains(cmp.Text, "Regenerate") {
		t.Fatalf("untranslated English must not be a learned reason: %q", cmp.Text)
	}
	if strings.Contains(cmp.Text, "Allocates") && !strings.Contains(cmp.Text, "配置") {
		t.Fatalf("Allocates must be shown in Traditional Chinese: %q", cmp.Text)
	}
	for _, c := range exp.ListingPool {
		for _, m := range c.Mods {
			if strings.Contains(m, "Regenerate") {
				t.Fatalf("untranslated English must not stay in stored listing mods: %q", m)
			}
		}
	}
}

func TestClipLessonTextDoesNotCutInsideAWord(t *testing.T) {
	long := "【瓦爾裹手 · 物品等級 81】市集規律：同基底同物品等級高價檔中位 6 divine（4筆）相對低價檔中位 12 exalted（4筆）。高價檔屬性較突出：最大生命（高價均值 150 vs 低價 40）；總元素抗性（高價均值 37 vs 低價 12）；「全部近戰技能的等級+#」（4/4 vs 0/4）。同基底同物品等級裝備具備這些屬性通常較貴，缺少則較便宜。"
	got := clipLessonText(long, 120)
	if strings.HasSuffix(got, "全部近戰") {
		t.Fatalf("truncated inside a phrase: %q", got)
	}
	if strings.Contains(got, "全部近戰") && !strings.Contains(got, "全部近戰技能") {
		t.Fatalf("cut inside 全部近戰技能: %q", got)
	}
	runes := []rune(got)
	if len(runes) > 120 {
		t.Fatalf("len %d > 120", len(runes))
	}
	last := runes[len(runes)-1]
	if last != '。' && last != '；' && last != '、' && last != '）' && last != ' ' {
		if last >= 'A' && last <= 'Z' || last >= 'a' && last <= 'z' {
			t.Fatalf("ended mid English word: %q", got)
		}
	}
}

func TestLegacyPoolLoadDoesNotDoubleCountLife(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)
	exp := &LeagueExperience{
		League: "Conquerors of Wraeclast",
		ListingPool: []CachedListing{{
			At:       time.Now(),
			Key:      poolKey("Vaal Wraps", "Rare", "", 81),
			BaseType: "瓦爾裹手",
			Amount:   6,
			Currency: "divine",
			Account:  "legacy",
			Mods:     []string{"+150 to maximum Life", "+37% to Fire Resistance"},
			Params:   &ai.ListingParams{BaseType: "Vaal Wraps", Rarity: "Rare", Ilvl: 81, Life: 150, EleRes: 37},
		}},
	}
	if err := st.Save(exp); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.Load("Conquerors of Wraeclast")
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.ListingPool) != 1 {
		t.Fatal(loaded.ListingPool)
	}
	p := loaded.ListingPool[0].Params
	if p == nil || p.Life != 150 || p.EleRes != 37 {
		t.Fatalf("loaded legacy Life/EleRes = %+v, want 150/37", p)
	}
	payloads := payloadsFromPool(loaded.ListingPool)
	again := ai.EffectiveListingParams(payloads[0])
	if again.Life != 150 || again.EleRes != 37 {
		t.Fatalf("reuse after load = %g/%g", again.Life, again.EleRes)
	}
}
