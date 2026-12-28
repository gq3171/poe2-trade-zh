package experience

import (
	"fmt"
	"strings"
	"time"

	"poe2-price-checker/internal/ai"
)

const (
	// Trade2LearnMaxRequests is how many dedicated GGG Trade2 HTTP calls the
	// listing-comparison learner may initiate. It is 0: learning only reuses
	// listings already fetched by the user's own price checks (including any
	// search_market / compare_tiers the Agent already ran for that check) and
	// the local listing cache. Background RefreshMarket remains poe.ninja-only.
	Trade2LearnMaxRequests = 0

	MaxListingPool      = 120
	MaxPoolPerKey       = 24
	ListingTTL          = 36 * time.Hour
	MinPoolForLearn     = 8
	MinDistinctAccounts = 3
	LearnCooldown       = 6 * time.Hour
)

var tradeCategoryTW = map[string]string{
	"armour.boots":     "靴子",
	"armour.helmet":    "頭盔",
	"armour.chest":     "胸甲",
	"armour.gloves":    "手套",
	"armour.shield":    "盾",
	"armour.quiver":    "箭袋",
	"accessory.ring":   "戒指",
	"accessory.amulet": "項鍊",
	"accessory.belt":   "腰帶",
	"weapon.warstaff":  "戰杖",
	"weapon.staff":     "法杖",
	"weapon.wand":      "魔杖",
	"weapon.bow":       "弓",
	"weapon.crossbow":  "十字弓",
	"weapon.spear":     "長矛",
	"jewel":            "珠寶",
}

func poolKey(tradeCategory, itemClass, baseType, rarity, name string) string {
	if strings.EqualFold(strings.TrimSpace(rarity), "unique") {
		n := strings.ToLower(strings.TrimSpace(name))
		if n == "" {
			n = strings.ToLower(strings.TrimSpace(baseType))
		}
		if n != "" {
			return "unique:" + n
		}
	}
	if t := strings.ToLower(strings.TrimSpace(tradeCategory)); t != "" {
		return t
	}
	if c := strings.ToLower(strings.TrimSpace(itemClass)); c != "" {
		return c
	}
	return strings.ToLower(strings.TrimSpace(baseType))
}

func distinctAccounts(pool []CachedListing) int {
	seen := map[string]bool{}
	empty := 0
	for _, c := range pool {
		a := strings.TrimSpace(c.Account)
		if a == "" {
			empty++
			continue
		}
		seen[a] = true
	}
	if len(seen) > 0 {
		return len(seen)
	}
	return empty
}

func categoryLabel(tradeCategory, itemClass, baseType string) string {
	if tw := tradeCategoryTW[strings.ToLower(strings.TrimSpace(tradeCategory))]; tw != "" {
		return tw
	}
	if s := strings.TrimSpace(itemClass); s != "" {
		return s
	}
	if s := strings.TrimSpace(baseType); s != "" {
		return s
	}
	if s := strings.TrimSpace(tradeCategory); s != "" {
		return s
	}
	return "裝備"
}

func listingFingerprint(amount float64, currency, account string, mods []string) string {
	return strings.ToLower(fmt.Sprintf("%g|%s|%s|%s", amount, strings.TrimSpace(currency), strings.TrimSpace(account), strings.Join(mods, ";")))
}

func cachedFromPayload(key, tradeCategory, itemClass, baseType string, l ai.ListingPayload, now time.Time) (CachedListing, bool) {
	if !ai.HasLearnableParams(l) {
		return CachedListing{}, false
	}
	mods := make([]string, 0, len(l.Mods))
	for _, m := range l.Mods {
		if s := strings.TrimSpace(m); s != "" {
			mods = append(mods, s)
		}
	}
	if len(mods) > 12 {
		mods = mods[:12]
	}
	p := ai.EffectiveListingParams(l)
	return CachedListing{
		At:            now,
		Key:           key,
		TradeCategory: tradeCategory,
		ItemClass:     itemClass,
		BaseType:      baseType,
		Amount:        l.Amount,
		Currency:      l.Currency,
		Price:         l.Price,
		Account:       l.Account,
		Mods:          mods,
		RuneMods:      append([]string(nil), l.RuneMods...),
		Summary:       l.Summary,
		IsBait:        l.IsBait,
		Params:        &p,
	}, true
}

func payloadsFromPool(pool []CachedListing) []ai.ListingPayload {
	out := make([]ai.ListingPayload, 0, len(pool))
	for _, c := range pool {
		var params *ai.ListingParams
		if c.Params != nil {
			cp := *c.Params
			params = &cp
		}
		out = append(out, ai.ListingPayload{
			Price:    c.Price,
			Amount:   c.Amount,
			Currency: c.Currency,
			Account:  c.Account,
			Mods:     append([]string(nil), c.Mods...),
			RuneMods: append([]string(nil), c.RuneMods...),
			Summary:  c.Summary,
			IsBait:   c.IsBait,
			Params:   params,
		})
	}
	return out
}

func pruneListingPool(pool []CachedListing, now time.Time) []CachedListing {
	if len(pool) == 0 {
		return pool
	}
	out := make([]CachedListing, 0, len(pool))
	perKey := map[string]int{}
	for i := len(pool) - 1; i >= 0; i-- {
		c := pool[i]
		if now.Sub(c.At) > ListingTTL {
			continue
		}
		if c.Key == "" || c.Amount <= 0 || c.IsBait {
			continue
		}
		if len(c.Mods) == 0 && c.Params == nil {
			continue
		}
		if perKey[c.Key] >= MaxPoolPerKey {
			continue
		}
		perKey[c.Key]++
		out = append(out, c)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	if len(out) > MaxListingPool {
		out = out[len(out)-MaxListingPool:]
	}
	return out
}

func lessonsFromComparison(label, itemClass, baseType, tradeCategory string, cmp ai.TierComparison) []Lesson {
	if cmp.High.Count < 3 || cmp.Low.Count < 3 {
		return nil
	}
	parts := make([]string, 0, 6)
	patterns := make([]string, 0, 3)
	for i, d := range cmp.DiffParams {
		if i >= 6 {
			break
		}
		if d.Kind == "rate" {
			parts = append(parts, fmt.Sprintf("%s（高價檔 %.0f%% vs 低價檔 %.0f%%）", d.LabelTW, d.HighAvg*100, d.LowAvg*100))
		} else {
			parts = append(parts, fmt.Sprintf("%s（高價均值 %g vs 低價 %g）", d.LabelTW, d.HighAvg, d.LowAvg))
		}
	}
	for i, d := range cmp.DiffMods {
		if i >= 3 {
			break
		}
		pat := strings.TrimSpace(d.Pattern)
		if pat == "" {
			continue
		}
		part := fmt.Sprintf("「%s」（%d/%d vs %d/%d）", pat, d.HighCount, d.HighTotal, d.LowCount, d.LowTotal)
		if d.HighAvgVal > 0 && d.LowAvgVal > 0 && d.HighAvgVal > d.LowAvgVal {
			part += fmt.Sprintf("，高價均值 %.0f vs 低價 %.0f", d.HighAvgVal, d.LowAvgVal)
		}
		parts = append(parts, part)
		patterns = append(patterns, pat)
	}
	if len(parts) == 0 {
		return nil
	}
	now := time.Now()
	text := fmt.Sprintf("[%s] 【%s】市集規律：同類高價檔中位 %g %s（%d筆）相對低價檔中位 %g %s（%d筆）。高價檔較突出：%s。同類裝備具備這些參數／詞綴通常較貴，缺少則較便宜。",
		now.Format("01/02"), label,
		cmp.High.Median, cmp.High.Currency, cmp.High.Count,
		cmp.Low.Median, cmp.Low.Currency, cmp.Low.Count,
		strings.Join(parts, "；"))
	if n := len([]rune(text)); n > 240 {
		text = string([]rune(text)[:240])
	}
	_ = baseType
	return []Lesson{{
		ID:            newID("cmp"),
		Text:          text,
		Category:      label,
		UpdatedAt:     now,
		Source:        SourceMarketCompare,
		ItemClass:     itemClass,
		TradeCategory: tradeCategory,
		Patterns:      patterns,
		Params:        append([]ai.ParamDiff(nil), cmp.DiffParams...),
	}}
}

func capCompareLessons(lessons []Lesson) []Lesson {
	count := 0
	for _, l := range lessons {
		if l.Source == SourceMarketCompare {
			count++
		}
	}
	for count > MaxMarketCompareLessons {
		for i, l := range lessons {
			if l.Source == SourceMarketCompare {
				lessons = append(lessons[:i], lessons[i+1:]...)
				break
			}
		}
		count--
	}
	return lessons
}

func upsertCompareLessonsLocked(exp *LeagueExperience, key string, lessons []Lesson) {
	if exp == nil || len(lessons) == 0 {
		return
	}
	kept := make([]Lesson, 0, len(exp.MarketLessons)+len(lessons))
	for _, l := range exp.MarketLessons {
		if l.Source == SourceMarketCompare && poolKey(l.TradeCategory, l.ItemClass, l.BaseType, "", "") == key {
			continue
		}
		kept = append(kept, l)
	}
	now := time.Now()
	for _, l := range lessons {
		txt := strings.TrimSpace(l.Text)
		if txt == "" || IsStubLesson(l) {
			continue
		}
		if l.ID == "" {
			l.ID = newID("cmp")
		}
		if l.UpdatedAt.IsZero() {
			l.UpdatedAt = now
		}
		l.Source = SourceMarketCompare
		l.Text = txt
		kept = append(kept, l)
	}
	exp.MarketLessons = capCompareLessons(kept)
	if exp.ListingLearnAt == nil {
		exp.ListingLearnAt = map[string]time.Time{}
	}
	exp.ListingLearnAt[key] = now
	exp.LastListingLearn = now
}

func learnKeyFromPoolLocked(exp *LeagueExperience, key string, rates ai.CurrencyRates, force bool) bool {
	if exp == nil || key == "" {
		return false
	}
	now := time.Now()
	exp.ListingPool = pruneListingPool(exp.ListingPool, now)
	if !force {
		if last, ok := exp.ListingLearnAt[key]; ok && now.Sub(last) < LearnCooldown {
			return false
		}
	}
	var subset []CachedListing
	var label, itemClass, baseType, tradeCat string
	for _, c := range exp.ListingPool {
		if c.Key != key {
			continue
		}
		subset = append(subset, c)
		if label == "" {
			label = categoryLabel(c.TradeCategory, c.ItemClass, c.BaseType)
			itemClass = c.ItemClass
			baseType = c.BaseType
			tradeCat = c.TradeCategory
		}
	}
	if len(subset) < MinPoolForLearn {
		return false
	}
	if distinctAccounts(subset) < MinDistinctAccounts {
		return false
	}
	high, low, ok := ai.SplitPriceTiers(payloadsFromPool(subset), rates)
	if !ok {
		return false
	}
	cmp := ai.CompareListingPayloads(high, low, rates)
	lessons := lessonsFromComparison(label, itemClass, baseType, tradeCat, cmp)
	if len(lessons) == 0 {
		return false
	}
	upsertCompareLessonsLocked(exp, key, lessons)
	return true
}

// IngestAndLearn caches already-fetched Trade2 listings (zero extra queries)
// and, when a category pool is wide enough, distills reusable high-vs-low
// affix regularities. It is not a one-off note about the item just appraised.
func (s *Store) IngestAndLearn(league, tradeCategory, itemClass, baseType, rarity, name string, listings []ai.ListingPayload, rates ai.CurrencyRates) (*LeagueExperience, bool, error) {
	if s == nil {
		return nil, false, fmt.Errorf("experience store unavailable")
	}
	key := poolKey(tradeCategory, itemClass, baseType, rarity, name)
	if key == "" {
		exp, err := s.Load(league)
		return exp, false, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	league = normalizeLeague(league)
	exp, err := s.loadLocked(league)
	if err != nil {
		return nil, false, err
	}
	now := time.Now()
	exp.ListingPool = pruneListingPool(exp.ListingPool, now)

	seen := map[string]bool{}
	for _, c := range exp.ListingPool {
		seen[listingFingerprint(c.Amount, c.Currency, c.Account, c.Mods)] = true
	}
	added := 0
	for _, l := range listings {
		c, ok := cachedFromPayload(key, tradeCategory, itemClass, baseType, l, now)
		if !ok {
			continue
		}
		fp := listingFingerprint(c.Amount, c.Currency, c.Account, c.Mods)
		if seen[fp] {
			continue
		}
		seen[fp] = true
		exp.ListingPool = append(exp.ListingPool, c)
		added++
	}
	if added > 0 {
		exp.ListingPool = pruneListingPool(exp.ListingPool, now)
	}
	learned := learnKeyFromPoolLocked(exp, key, rates, false)
	if added == 0 && !learned {
		return exp, false, nil
	}
	if err := s.saveLocked(exp); err != nil {
		return nil, false, err
	}
	return exp, learned, nil
}

// LearnStalePools re-runs local high/low comparison on cached listings whose
// category cooldown has elapsed. It never calls Trade2.
func (s *Store) LearnStalePools(league string, rates ai.CurrencyRates) (*LeagueExperience, int, error) {
	if s == nil {
		return nil, 0, fmt.Errorf("experience store unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	league = normalizeLeague(league)
	exp, err := s.loadLocked(league)
	if err != nil {
		return nil, 0, err
	}
	exp.ListingPool = pruneListingPool(exp.ListingPool, time.Now())
	keys := map[string]bool{}
	for _, c := range exp.ListingPool {
		if c.Key != "" {
			keys[c.Key] = true
		}
	}
	n := 0
	for key := range keys {
		if learnKeyFromPoolLocked(exp, key, rates, false) {
			n++
		}
	}
	if n == 0 {
		return exp, 0, nil
	}
	if err := s.saveLocked(exp); err != nil {
		return nil, 0, err
	}
	return exp, n, nil
}
