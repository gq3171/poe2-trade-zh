package ai

import (
	"strings"
	"testing"
)

func floatPtr(v float64) *float64 { return &v }
func intPtr(v int) *int           { return &v }

func TestV290AntiBait_OneExWallInFrontOf20E(t *testing.T) {
	rows := []fetchedListing{
		{Amount: 1, Currency: "exalted", Account: "bot1", DPS: 420},
		{Amount: 1, Currency: "exalted", Account: "bot2", DPS: 415},
		{Amount: 1, Currency: "exalted", Account: "bot3", DPS: 430},
		{Amount: 18, Currency: "exalted", Account: "legit1", DPS: 410},
		{Amount: 20, Currency: "exalted", Account: "legit2", DPS: 425},
		{Amount: 22, Currency: "exalted", Account: "legit3", DPS: 420},
		{Amount: 25, Currency: "exalted", Account: "legit4", DPS: 435},
		{Amount: 30, Currency: "exalted", Account: "legit5", DPS: 440},
	}
	dist := summarizeFetchedWithRates(rows, CurrencyRates{DivineToExalted: 100})
	if dist.FilteredBaitCount != 3 {
		t.Fatalf("FilteredBaitCount = %d, want 3 (reason=%q)", dist.FilteredBaitCount, dist.FilteredBaitReason)
	}
	if !dist.PriceFixerSuspected {
		t.Fatalf("expected PriceFixerSuspected = true when bait is filtered")
	}
	if dist.Lowest != 18 {
		t.Fatalf("clean Lowest = %g, want 18", dist.Lowest)
	}
	if dist.Median != 22 {
		t.Fatalf("clean Median = %g, want 22", dist.Median)
	}
	for i := 0; i < 3; i++ {
		if !dist.BaitFlags[i].IsBait {
			t.Errorf("row %d should be flagged as bait", i)
		}
	}
	for i := 3; i < len(rows); i++ {
		if dist.BaitFlags[i].IsBait {
			t.Errorf("row %d should NOT be flagged as bait", i)
		}
	}
}

func TestV290AntiBait_AllLegitLowPriceNotFlagged(t *testing.T) {
	rows := []fetchedListing{
		{Amount: 1, Currency: "exalted", Account: "a1"},
		{Amount: 1, Currency: "exalted", Account: "a2"},
		{Amount: 1, Currency: "exalted", Account: "a3"},
		{Amount: 2, Currency: "exalted", Account: "a4"},
		{Amount: 2, Currency: "exalted", Account: "a5"},
		{Amount: 3, Currency: "exalted", Account: "a6"},
	}
	dist := summarizeFetchedWithRates(rows, CurrencyRates{DivineToExalted: 100})
	if dist.FilteredBaitCount != 0 {
		t.Fatalf("all-legit 1E-3E items must NOT be flagged as bait, got %d (%q)", dist.FilteredBaitCount, dist.FilteredBaitReason)
	}
	if dist.Lowest != 1 {
		t.Fatalf("Lowest = %g, want 1", dist.Lowest)
	}
}

func TestV290AntiBait_SmallSampleFallback(t *testing.T) {
	rows := []fetchedListing{
		{Amount: 1, Currency: "exalted", Account: "a1"},
		{Amount: 20, Currency: "exalted", Account: "a2"},
		{Amount: 22, Currency: "exalted", Account: "a3"},
		{Amount: 25, Currency: "exalted", Account: "a4"},
	}
	dist := summarizeFetchedWithRates(rows, CurrencyRates{})
	if dist.FilteredBaitCount != 0 {
		t.Fatalf("sample size < 5 must not filter bait, got %d", dist.FilteredBaitCount)
	}
}

func TestV290AntiBait_WeakLowItemNotFlagged(t *testing.T) {
	rows := []fetchedListing{
		{Amount: 1, Currency: "exalted", Account: "weak1", DPS: 150},
		{Amount: 20, Currency: "exalted", Account: "ok1", DPS: 410},
		{Amount: 22, Currency: "exalted", Account: "ok2", DPS: 420},
		{Amount: 25, Currency: "exalted", Account: "ok3", DPS: 430},
		{Amount: 28, Currency: "exalted", Account: "ok4", DPS: 440},
	}
	dist := summarizeFetchedWithRates(rows, CurrencyRates{})
	if dist.FilteredBaitCount != 0 {
		t.Fatalf("clearly weaker item should NOT be flagged as bait, got %d", dist.FilteredBaitCount)
	}
}

func TestV290AntiBait_SameSellerRepeatedUltraLow(t *testing.T) {
	rows := []fetchedListing{
		{Amount: 5, Currency: "exalted", Account: "FixerKing"},
		{Amount: 5, Currency: "exalted", Account: "FixerKing"},
		{Amount: 18, Currency: "exalted", Account: "p1"},
		{Amount: 20, Currency: "exalted", Account: "p2"},
		{Amount: 22, Currency: "exalted", Account: "p3"},
		{Amount: 25, Currency: "exalted", Account: "p4"},
	}
	dist := summarizeFetchedWithRates(rows, CurrencyRates{})
	if dist.FilteredBaitCount != 2 {
		t.Fatalf("same-seller repeated low listings should be flagged, got %d", dist.FilteredBaitCount)
	}
	if !strings.Contains(dist.BaitFlags[0].Reason, "同賣家") {
		t.Fatalf("expected same-seller bait reason, got %q", dist.BaitFlags[0].Reason)
	}
}

func TestV290PotentialCalculator_WeaponArmourCorruptedAndNonEquip(t *testing.T) {
	// 1. Uncorrupted physical weapon with 0% quality + 2 empty rune sockets
	wep := ItemPayload{
		Rarity:        "Rare",
		ItemClass:     "雙手錘",
		TradeCategory: "weapon.twomace",
		Quality:       intPtr(0),
		Sockets:       2,
		SocketedCount: 0,
		Metrics: ItemMetrics{
			Pdps:     floatPtr(400),
			Edps:     floatPtr(50),
			TotalDps: floatPtr(450),
		},
		Mods: []ModPayload{
			{Text: "增加 100% 物理傷害", Group: "explicit"},
		},
	}
	potWep := ComputeItemPotential(wep)
	if !potWep.Show || potWep.Category != "weapon" {
		t.Fatalf("expected weapon potential, got %+v", potWep)
	}
	if !strings.Contains(potWep.Headline, "滿 20% 品 ~530") {
		t.Fatalf("unexpected weapon headline: %q", potWep.Headline)
	}
	if len(potWep.Details) == 0 || !strings.Contains(potWep.Details[0], "鐵符文") {
		t.Fatalf("expected iron rune potential detail, got %+v", potWep.Details)
	}

	// 2. Corrupted weapon -> must show corrupted lock note, no 20% quality upgrade projection
	wepCorr := wep
	wepCorr.Corrupted = true
	potCorr := ComputeItemPotential(wepCorr)
	if !potCorr.Show || !strings.Contains(potCorr.CorruptedNote, "已汙染") {
		t.Fatalf("expected corrupted note, got %+v", potCorr)
	}
	if strings.Contains(potCorr.Headline, "滿 20% 品") {
		t.Fatalf("corrupted weapon should not project 20%% quality upgrade: %q", potCorr.Headline)
	}

	// 3. Armour with 0% quality + total ele res + chaos res
	arm := ItemPayload{
		Rarity:        "Rare",
		ItemClass:     "胸甲",
		TradeCategory: "armour.chest",
		Quality:       intPtr(0),
		Sockets:       2,
		SocketedCount: 1,
		Metrics: ItemMetrics{
			Armour: floatPtr(500),
			ES:     floatPtr(200),
		},
		Pseudo: &PseudoSummary{
			TotalEleRes:   96,
			TotalChaosRes: 23,
			TotalLife:     112,
		},
	}
	potArm := ComputeItemPotential(arm)
	if !potArm.Show || potArm.Category != "armour" {
		t.Fatalf("expected armour potential, got %+v", potArm)
	}
	if !strings.Contains(potArm.Headline, "護甲 500 → 滿品 ~600") {
		t.Fatalf("unexpected armour headline: %q", potArm.Headline)
	}
	if len(potArm.Details) == 0 || !strings.Contains(potArm.Details[0], "總元素抗性 +96%") {
		t.Fatalf("expected total ele res in armour details, got %+v", potArm.Details)
	}

	// 4. Currency / Waystone -> Show must be false
	curr := ItemPayload{Rarity: "Currency", ItemClass: "通貨"}
	if ComputeItemPotential(curr).Show {
		t.Fatalf("currency should not show potential strip")
	}
	ws := ItemPayload{Rarity: "Rare", ItemClass: "換界石", WaystoneTier: intPtr(15)}
	if ComputeItemPotential(ws).Show {
		t.Fatalf("waystone should not show potential strip")
	}
}

func TestV290CraftingSuggestions(t *testing.T) {
	// Rare weapon with 0% quality, 1 empty socket, 4 explicit mods
	wep := ItemPayload{
		Rarity:        "Rare",
		ItemClass:     "雙手錘",
		TradeCategory: "weapon.twomace",
		Quality:       intPtr(0),
		Sockets:       2,
		SocketedCount: 1,
		Metrics:       ItemMetrics{Pdps: floatPtr(412), TotalDps: floatPtr(412)},
		Mods: []ModPayload{
			{Text: "m1", Group: "explicit"},
			{Text: "m2", Group: "explicit"},
			{Text: "m3", Group: "explicit"},
			{Text: "m4", Group: "explicit"},
		},
	}
	guide := ComputeCraftingSuggestions(wep)
	if !guide.Show || len(guide.Tips) < 3 {
		t.Fatalf("expected >=3 crafting tips for rare weapon, got %+v", guide)
	}
	joined := strings.Join(guide.Tips, "\n")
	if !strings.Contains(joined, "20% 品質") || !strings.Contains(joined, "空符文插槽") || !strings.Contains(joined, "詞綴空位") {
		t.Fatalf("missing expected crafting tips: %s", joined)
	}

	// Un-anointed amulet
	amu := ItemPayload{
		Rarity:        "Rare",
		ItemClass:     "項鍊",
		TradeCategory: "accessory.amulet",
		Mods:          []ModPayload{{Text: "m1", Group: "explicit"}},
	}
	guideAmu := ComputeCraftingSuggestions(amu)
	if !strings.Contains(strings.Join(guideAmu.Tips, "\n"), "尚未塗油") {
		t.Fatalf("expected anoint tip for un-anointed amulet, got %+v", guideAmu.Tips)
	}

	// Corrupted item -> single lock tip
	wep.Corrupted = true
	guideCorr := ComputeCraftingSuggestions(wep)
	if !guideCorr.Show || len(guideCorr.Tips) != 1 || !strings.Contains(guideCorr.Tips[0], "已汙染") {
		t.Fatalf("expected single corrupted tip, got %+v", guideCorr)
	}
}

func TestV290AgentParsingAndPromptContext(t *testing.T) {
	act, ok := parseAgentAction(`{"action":"final_verdict","quickSell":"18 崇高石","recommended":"22 崇高石","highBall":"28 崇高石","confidence":"高","summary":"已剔除 3 筆 1E 假單","craftingAdvice":"建議先打滿 20% 品質並插鐵符文再掛 25 崇高石"}`)
	if !ok {
		t.Fatalf("parseAgentAction failed")
	}
	if !strings.Contains(act.CraftingAdvice, "20% 品質") {
		t.Fatalf("CraftingAdvice not parsed: %q", act.CraftingAdvice)
	}

	req := EvaluateRequest{
		League: "Conquerors of Wraeclast",
		Item: ItemPayload{
			Name:          "測試重錘",
			BaseType:      "玄鐵重錘",
			Rarity:        "Rare",
			ItemClass:     "雙手錘",
			TradeCategory: "weapon.twomace",
			Quality:       intPtr(0),
			Sockets:       2,
			Metrics:       ItemMetrics{Pdps: floatPtr(400), TotalDps: floatPtr(400)},
		},
		Stats: StatsPayload{
			Total:              20,
			FilteredBaitCount:  3,
			FilteredBaitReason: "已自動剔除 3 筆 1 崇高石疑似釣魚單",
		},
	}
	prompt := itemContextPrompt(req, "1 神聖石 ≈ 100 崇高石")
	if !strings.Contains(prompt, "反釣魚過濾：已自動剔除 3 筆 1 崇高石疑似釣魚單") {
		t.Fatalf("itemContextPrompt missing anti-bait summary")
	}
	if !strings.Contains(prompt, "本地潛力預估") || !strings.Contains(prompt, "本地加工空間") {
		t.Fatalf("itemContextPrompt missing local potential/crafting context")
	}

	fb := formatStepFeedback(SearchStep{
		Round:              1,
		Strategy:           "核心詞綴檢索",
		Total:              12,
		Lowest:             18,
		Median:             22,
		Currency:           "崇高石",
		FilteredBaitCount:  2,
		FilteredBaitReason: "已自動剔除 2 筆 1 崇高石疑似釣魚單",
	})
	if !strings.Contains(fb, "反釣魚過濾") {
		t.Fatalf("formatStepFeedback missing anti-bait notice: %s", fb)
	}
}
