package experience

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/gamedict"
)

const (
	// Trade2LearnMaxRequests is the cap on dedicated GGG Trade2 HTTP calls per
	// independent learn cycle (one similar group: high search+fetch and low
	// search+fetch). Cache ingest from the user's own price checks is extra
	// and does not count against this cap.
	Trade2LearnMaxRequests = 4

	// LearnScanInterval is the minimum time between independent market samples
	// for a league. The 30s watch tick only starts a scan when this elapsed.
	LearnScanInterval = 12 * time.Minute

	MaxListingPool      = 120
	MaxPoolPerKey       = 24
	ListingTTL          = 36 * time.Hour
	MinPoolForLearn     = 8
	MinDistinctAccounts = 3
	LearnCooldown       = 6 * time.Hour
	MaxLearnQueue       = 20
)

// poolKey groups listings that may be compared: exact base type (or unique
// name) and exact item level. Requirement level is not part of the key.
// Class or trade-category pools are never used — different bases stay apart.
func normalizedRarity(rarity string) string {
	r := strings.ToLower(strings.TrimSpace(rarity))
	switch r {
	case "unique", "magic", "normal", "rare":
		return r
	default:
		return "rare"
	}
}

func poolKey(baseType, rarity, name string, ilvl int) string {
	if ilvl <= 0 {
		return ""
	}
	rar := normalizedRarity(rarity)
	suffix := "|ilvl:" + strconv.Itoa(ilvl)
	if rar == "unique" {
		n := gamedict.IdentityUnique(name)
		if n == "" {
			n = gamedict.IdentityBase(baseType)
		}
		n = strings.ToLower(strings.TrimSpace(n))
		if n != "" {
			return "unique:" + n + suffix
		}
		return ""
	}
	if b := strings.ToLower(gamedict.IdentityBase(baseType)); b != "" {
		return "base:" + b + "|rarity:" + rar + suffix
	}
	return ""
}

func parseLearnToken(token string) LearnTarget {
	token = strings.TrimSpace(token)
	if token == "" {
		return LearnTarget{}
	}
	ilvl := 0
	if i := strings.LastIndex(token, "|ilvl:"); i >= 0 {
		n, err := strconv.Atoi(strings.TrimSpace(token[i+6:]))
		if err == nil {
			ilvl = n
		}
		token = strings.TrimSpace(token[:i])
	}
	if ilvl <= 0 {
		return LearnTarget{}
	}
	rarity := "rare"
	if i := strings.LastIndex(strings.ToLower(token), "|rarity:"); i >= 0 {
		rarity = normalizedRarity(token[i+len("|rarity:"):])
		token = strings.TrimSpace(token[:i])
	}
	low := strings.ToLower(token)
	if strings.HasPrefix(low, "class:") {
		return LearnTarget{}
	}
	if strings.HasPrefix(low, "unique:") {
		n := strings.TrimSpace(token[len("unique:"):])
		if n == "" {
			return LearnTarget{}
		}
		n = gamedict.IdentityUnique(n)
		return LearnTarget{BaseType: n, Name: n, Rarity: "unique", Ilvl: ilvl}
	}
	base := token
	if strings.HasPrefix(low, "base:") {
		base = strings.TrimSpace(token[len("base:"):])
	}
	if base == "" {
		return LearnTarget{}
	}
	return LearnTarget{BaseType: gamedict.IdentityBase(base), Rarity: rarity, Ilvl: ilvl}
}

func itemGroupingIlvl(item ai.ItemPayload) int {
	if item.Ilvl == nil || *item.Ilvl <= 0 {
		return 0
	}
	return *item.Ilvl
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

func similarLabel(baseType string, ilvl int) string {
	core := gamedict.BaseTW(baseType)
	if core == "" {
		core = strings.TrimSpace(baseType)
	}
	if core == "" {
		core = "裝備"
	}
	if ilvl > 0 {
		return fmt.Sprintf("%s · 物品等級 %d", core, ilvl)
	}
	return core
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
		if s := gamedict.ListingModTW(strings.TrimSpace(m)); s != "" {
			mods = append(mods, s)
		}
	}
	if len(mods) > 12 {
		mods = mods[:12]
	}
	p := ai.EffectiveListingParams(l)
	p.BaseType = gamedict.IdentityBase(p.BaseType)
	if p.BaseType == "" {
		p.BaseType = gamedict.IdentityBase(baseType)
	}
	display := gamedict.BaseTW(baseType)
	if display == "" {
		display = baseType
	}
	return CachedListing{
		At:            now,
		Key:           key,
		TradeCategory: tradeCategory,
		ItemClass:     itemClass,
		BaseType:      display,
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

func lessonsFromComparison(key, label, itemClass, baseType, tradeCategory string, ilvl int, cmp ai.TierComparison) []Lesson {
	if cmp.High.Count < 3 || cmp.Low.Count < 3 {
		return nil
	}
	parts := make([]string, 0, 6)
	patterns := make([]string, 0, 3)
	for i, d := range cmp.DiffParams {
		if i >= 6 {
			break
		}
		if ai.IsGroupingParam(d.Key) {
			continue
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
		pat := gamedict.ModPatternTW(strings.TrimSpace(d.Pattern))
		if pat == "" || !gamedict.HasCJK(pat) {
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
	text := fmt.Sprintf("[%s] 【%s】市集規律：同基底同物品等級高價檔中位 %g %s（%d筆）相對低價檔中位 %g %s（%d筆）。高價檔屬性較突出：%s。同基底同物品等級裝備具備這些屬性通常較貴，缺少則較便宜。",
		now.Format("01/02"), label,
		cmp.High.Median, cmp.High.Currency, cmp.High.Count,
		cmp.Low.Median, cmp.Low.Currency, cmp.Low.Count,
		strings.Join(parts, "；"))
	text = clipLessonText(text, 400)
	attrs := make([]ai.ParamDiff, 0, len(cmp.DiffParams))
	for _, d := range cmp.DiffParams {
		if ai.IsGroupingParam(d.Key) {
			continue
		}
		attrs = append(attrs, d)
	}
	return []Lesson{{
		ID:            newID("cmp"),
		Text:          text,
		Category:      label,
		UpdatedAt:     now,
		Source:        SourceMarketCompare,
		ItemClass:     itemClass,
		BaseType:      firstNonEmpty(gamedict.BaseTW(baseType), baseType),
		Ilvl:          ilvl,
		Rarity:        rarityFromPoolKey(key),
		PoolKey:       key,
		TradeCategory: tradeCategory,
		Patterns:      patterns,
		Params:        attrs,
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
		if l.Source == SourceMarketCompare && lessonPoolKey(l) == key {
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
	wantIlvl := ilvlFromPoolKey(key)
	if wantIlvl <= 0 {
		return false
	}
	var subset []CachedListing
	var label, itemClass, baseType, tradeCat string
	for _, c := range exp.ListingPool {
		if c.Key != key {
			continue
		}
		gotIlvl := 0
		gotBase := strings.TrimSpace(c.BaseType)
		if c.Params != nil {
			gotIlvl = c.Params.Ilvl
			if b := strings.TrimSpace(c.Params.BaseType); b != "" {
				gotBase = b
			}
		}
		if gotIlvl != wantIlvl {
			continue
		}
		subset = append(subset, c)
		if label == "" {
			label = similarLabel(gotBase, wantIlvl)
			itemClass = c.ItemClass
			baseType = gotBase
			tradeCat = c.TradeCategory
		} else if !strings.EqualFold(gamedict.IdentityBase(gotBase), gamedict.IdentityBase(baseType)) {
			return false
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
	lessons := lessonsFromComparison(key, label, itemClass, baseType, tradeCat, wantIlvl, cmp)
	if len(lessons) == 0 {
		return false
	}
	upsertCompareLessonsLocked(exp, key, lessons)
	return true
}

func clipLessonText(text string, max int) string {
	if max <= 0 {
		return text
	}
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	cut := runes[:max]
	for i := len(cut) - 1; i > max/3; i-- {
		switch cut[i] {
		case '。', '；', '、', '）':
			return string(cut[:i+1])
		}
	}
	i := len(cut) - 1
	for i > 0 && isLessonWordRune(cut[i]) {
		i--
	}
	if i > max/3 {
		return string(cut[:i+1])
	}
	return string(cut)
}

func isLessonWordRune(r rune) bool {
	if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
		return true
	}
	if r >= 0x3400 && r <= 0x9FFF {
		return true
	}
	return false
}

func rarityFromPoolKey(key string) string {
	low := strings.ToLower(key)
	if strings.HasPrefix(low, "unique:") {
		return "unique"
	}
	if i := strings.Index(low, "|rarity:"); i >= 0 {
		rest := key[i+len("|rarity:"):]
		if j := strings.Index(rest, "|"); j >= 0 {
			rest = rest[:j]
		}
		return normalizedRarity(rest)
	}
	return "rare"
}

func lessonPoolKey(l Lesson) string {
	if k := strings.TrimSpace(l.PoolKey); k != "" {
		return k
	}
	return poolKey(l.BaseType, l.Rarity, "", l.Ilvl)
}

func ilvlFromPoolKey(key string) int {
	i := strings.LastIndex(key, "|ilvl:")
	if i < 0 {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(key[i+6:]))
	if err != nil {
		return 0
	}
	return n
}

func listingPoolIdentity(fallbackCat, fallbackClass, fallbackBase, rarity, name string, l ai.ListingPayload) (key, base, class, cat, rar string, ilvl int) {
	p := ai.EffectiveListingParams(l)
	base = gamedict.IdentityBase(p.BaseType)
	if base == "" {
		base = gamedict.IdentityBase(fallbackBase)
	}
	class = strings.TrimSpace(p.ItemClass)
	if class == "" {
		class = strings.TrimSpace(fallbackClass)
	}
	cat = strings.TrimSpace(fallbackCat)
	rar = strings.TrimSpace(p.Rarity)
	if rar == "" {
		rar = rarity
	}
	ilvl = p.Ilvl
	name = gamedict.IdentityUnique(name)
	key = poolKey(base, rar, name, ilvl)
	return key, base, class, cat, rar, ilvl
}

func enqueueLearnTargetLocked(exp *LeagueExperience, base, rarity, name string, ilvl int) {
	if exp == nil {
		return
	}
	token := poolKey(base, rarity, name, ilvl)
	if token == "" {
		return
	}
	low := strings.ToLower(token)
	for _, existing := range exp.LearnQueue {
		if strings.ToLower(strings.TrimSpace(existing)) == low {
			return
		}
	}
	exp.LearnQueue = append(exp.LearnQueue, token)
	if len(exp.LearnQueue) > MaxLearnQueue {
		exp.LearnQueue = exp.LearnQueue[len(exp.LearnQueue)-MaxLearnQueue:]
	}
}

// IngestAndLearn caches already-fetched Trade2 listings (an extra source, not
// the only one) grouped by each listing's own exact base type and exact item
// level, then distills reusable high-vs-low attribute regularities for those
// groups. It never widens a thin group to another base or another item level.
func (s *Store) IngestAndLearn(league, tradeCategory, itemClass, baseType, rarity, name string, listings []ai.ListingPayload, rates ai.CurrencyRates) (*LeagueExperience, bool, error) {
	if s == nil {
		return nil, false, fmt.Errorf("experience store unavailable")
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
	touched := map[string]bool{}
	for _, l := range listings {
		lKey, lBase, lClass, lCat, lRar, lIlvl := listingPoolIdentity(tradeCategory, itemClass, baseType, rarity, name, l)
		if lKey == "" || lBase == "" || lIlvl <= 0 {
			continue
		}
		c, ok := cachedFromPayload(lKey, lCat, lClass, lBase, l, now)
		if !ok {
			continue
		}
		fp := listingFingerprint(c.Amount, c.Currency, c.Account, c.Mods)
		if seen[fp] {
			continue
		}
		seen[fp] = true
		exp.ListingPool = append(exp.ListingPool, c)
		touched[lKey] = true
		enqueueLearnTargetLocked(exp, lBase, lRar, name, lIlvl)
		added++
	}
	if added > 0 {
		exp.ListingPool = pruneListingPool(exp.ListingPool, now)
	}
	learned := false
	for k := range touched {
		if learnKeyFromPoolLocked(exp, k, rates, false) {
			learned = true
		}
	}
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
