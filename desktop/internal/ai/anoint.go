package ai

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

//go:embed anoint_recipes.json
var anointRecipesJSON []byte

type anointEmotion struct {
	ID string `json:"id"`
	EN string `json:"en"`
	TW string `json:"tw"`
}

type anointRecipe struct {
	Slug     string   `json:"slug"`
	TW       string   `json:"tw"`
	EN       string   `json:"en"`
	Emotions []string `json:"emotions"`
}

type anointFile struct {
	Emotions map[string]anointEmotion `json:"emotions"`
	Recipes  []anointRecipe           `json:"recipes"`
}

// AnointLookup is the recipe result for one notable.
type AnointLookup struct {
	OK         bool     `json:"ok"`
	Notable    string   `json:"notable"`
	MatchedTW  string   `json:"matchedTw,omitempty"`
	MatchedEN  string   `json:"matchedEn,omitempty"`
	Ambiguous  bool     `json:"ambiguous,omitempty"`
	Emotions   []string `json:"emotions,omitempty"`
	EmotionIDs []string `json:"emotionIds,omitempty"`
	EmotionEN  []string `json:"emotionEn,omitempty"`
	CostExalted *float64 `json:"costExalted,omitempty"`
	CostText   string   `json:"costText,omitempty"`
	Summary    string   `json:"summary,omitempty"`
	RecipeCount int     `json:"recipeCount"`
}

var (
	anointOnce sync.Once
	anointData anointFile
	anointByName map[string][]anointRecipe

	emotionPriceMu sync.Mutex
	emotionPriceCache = map[string]emotionPriceEntry{}
)

type emotionPriceEntry struct {
	exalted float64
	ok      bool
	at      time.Time
}

func loadAnointRecipes() {
	anointOnce.Do(func() {
		_ = json.Unmarshal(anointRecipesJSON, &anointData)
		anointByName = map[string][]anointRecipe{}
		add := func(name string, r anointRecipe) {
			key := normalizeNotable(name)
			if key == "" {
				return
			}
			for _, prev := range anointByName[key] {
				if prev.Slug == r.Slug && strings.Join(prev.Emotions, ",") == strings.Join(r.Emotions, ",") && prev.TW == r.TW && prev.EN == r.EN {
					return
				}
			}
			anointByName[key] = append(anointByName[key], r)
		}
		for _, r := range anointData.Recipes {
			add(r.TW, r)
			add(r.EN, r)
		}
	})
}

func normalizeNotable(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "「」\"\"")
	s = strings.ReplaceAll(s, "’", "'")
	return strings.ToLower(s)
}

// AnointRecipeCount returns the number of embedded verified recipes.
func AnointRecipeCount() int {
	loadAnointRecipes()
	return len(anointData.Recipes)
}

// LookupAnoint finds the 3 liquid emotions for a Traditional Chinese or English notable.
func LookupAnoint(notable string) AnointLookup {
	loadAnointRecipes()
	out := AnointLookup{Notable: strings.TrimSpace(notable), RecipeCount: len(anointData.Recipes)}
	key := normalizeNotable(notable)
	if key == "" {
		return out
	}
	cands := anointByName[key]
	if len(cands) == 0 {
		return out
	}
	uniq := map[string]anointRecipe{}
	for _, c := range cands {
		uniq[strings.Join(c.Emotions, ",")] = c
	}
	if len(uniq) > 1 {
		out.OK = true
		out.Ambiguous = true
		out.MatchedTW = cands[0].TW
		out.MatchedEN = cands[0].EN
		out.Summary = fmt.Sprintf("塗油：%s（同名核心天賦有 %d 組不同配方，無法唯一判定）", out.Notable, len(uniq))
		return out
	}
	var chosen anointRecipe
	for _, c := range uniq {
		chosen = c
	}
	out.OK = true
	out.MatchedTW = chosen.TW
	out.MatchedEN = chosen.EN
	for _, slug := range chosen.Emotions {
		meta, ok := anointData.Emotions[slug]
		if !ok {
			continue
		}
		out.Emotions = append(out.Emotions, meta.TW)
		out.EmotionIDs = append(out.EmotionIDs, meta.ID)
		out.EmotionEN = append(out.EmotionEN, meta.EN)
	}
	out.Summary = formatAnointSummary(out)
	return out
}

func formatAnointSummary(a AnointLookup) string {
	if !a.OK {
		return ""
	}
	if a.Ambiguous {
		return a.Summary
	}
	name := a.MatchedTW
	if name == "" {
		name = a.Notable
	}
	line := "塗油：" + name
	if len(a.Emotions) > 0 {
		line += "（" + strings.Join(a.Emotions, "、") + "）"
	}
	if a.CostText != "" {
		line += "，情感成本 ≈ " + a.CostText
	}
	return line
}

func (c *Client) emotionPriceExalted(ctx context.Context, searcher MarketSearcher, league, enName string, rates CurrencyRates) (float64, bool) {
	if searcher == nil || enName == "" || league == "" {
		return 0, false
	}
	cacheKey := league + "|" + enName
	emotionPriceMu.Lock()
	if ent, ok := emotionPriceCache[cacheKey]; ok && time.Since(ent.at) < currencyTTL {
		emotionPriceMu.Unlock()
		return ent.exalted, ent.ok
	}
	emotionPriceMu.Unlock()

	payload := map[string]any{
		"query": map[string]any{
			"status": map[string]any{"option": "online"},
			"type":   enName,
		},
		"sort": map[string]any{"price": "asc"},
	}
	body, _ := json.Marshal(payload)
	status, resp, err := searcher.TradeDo(ctx, "POST", "/api/trade2/search/poe2/"+url.PathEscape(league), body)
	if err != nil || status < 200 || status >= 300 {
		return 0, false
	}
	var sr struct {
		ID     string   `json:"id"`
		Result []string `json:"result"`
	}
	if json.Unmarshal(resp, &sr) != nil || len(sr.Result) == 0 {
		return 0, false
	}
	ids := sr.Result
	if len(ids) > 10 {
		ids = ids[:10]
	}
	path := "/api/trade2/fetch/" + strings.Join(ids, ",") + "?query=" + url.QueryEscape(sr.ID) + "&realm=poe2"
	st, fb, err := searcher.TradeDo(ctx, "GET", path, nil)
	if err != nil || st < 200 || st >= 300 {
		return 0, false
	}
	rates = rates.normalizeMissing()
	vals := []float64{}
	for _, row := range parseFetchListings(fb) {
		if ex, ok := ToExalted(row.Amount, row.Currency, rates); ok {
			vals = append(vals, ex)
		} else if row.Amount > 0 && (row.Currency == "exalted" || row.Currency == "") {
			vals = append(vals, row.Amount)
		}
	}
	if len(vals) == 0 {
		return 0, false
	}
	med := medianFloat(vals)
	emotionPriceMu.Lock()
	emotionPriceCache[cacheKey] = emotionPriceEntry{exalted: med, ok: true, at: time.Now()}
	emotionPriceMu.Unlock()
	return med, true
}

// ResolveAnoint looks up the recipe and, when possible, prices the three emotions in Exalted.
func (c *Client) ResolveAnoint(ctx context.Context, searcher MarketSearcher, league, notable string) AnointLookup {
	out := LookupAnoint(notable)
	if !out.OK || out.Ambiguous || len(out.EmotionEN) == 0 || searcher == nil {
		return out
	}
	rates := c.FetchCurrencyRatesStruct(ctx, searcher, league)
	total := 0.0
	for _, en := range out.EmotionEN {
		price, ok := c.emotionPriceExalted(ctx, searcher, league, en, rates)
		if !ok {
			return out
		}
		total += price
	}
	total = round2(total)
	out.CostExalted = &total
	if rates.DivineToExalted > 0 && total >= rates.DivineToExalted {
		out.CostText = fmt.Sprintf("%g 神聖石", round2(total/rates.DivineToExalted))
	} else {
		out.CostText = fmt.Sprintf("%g 崇高石", total)
	}
	out.Summary = formatAnointSummary(out)
	return out
}

func (c *Client) attachAnointSummary(ctx context.Context, searcher MarketSearcher, league string, item *ItemPayload) {
	if item == nil || strings.TrimSpace(item.AnointNotable) == "" {
		return
	}
	if strings.TrimSpace(item.AnointSummary) != "" && searcher == nil {
		return
	}
	info := c.ResolveAnoint(ctx, searcher, league, item.AnointNotable)
	if info.Summary != "" {
		item.AnointSummary = info.Summary
	}
}
