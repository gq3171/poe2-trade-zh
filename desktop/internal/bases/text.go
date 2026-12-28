package bases

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func actionTW(action string) string {
	switch action {
	case ActionPickupList:
		return "撿起來掛單"
	case ActionPickupCraft:
		return "撿起來當胚子"
	case ActionVendor:
		return "丟商店"
	case ActionWait:
		return "先不要掛單"
	case ActionNotBase:
		return "改用裝備估價"
	default:
		return "不要報價"
	}
}

func sourceTW(src string) string {
	if src == SourceCache {
		return "快取市集掛單"
	}
	return "底材規則決策"
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

func formatPrice(amount float64, currency string) string {
	if currency == "" {
		currency = "崇高石"
	}
	if amount > 0 && amount < 0.1 {
		rounded := math.Round(amount*100) / 100
		if rounded < 0.01 {
			rounded = 0.01
		}
		return fmt.Sprintf("%g %s", rounded, currency)
	}
	rounded := math.Round(amount*10) / 10
	if math.Abs(rounded-math.Round(rounded)) < 0.05 {
		return fmt.Sprintf("%g %s", math.Round(rounded), currency)
	}
	return fmt.Sprintf("%g %s", rounded, currency)
}

func currencyTW(id string) string {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "exalted", "exalted orb", "崇高石":
		return "崇高石"
	case "divine", "divine orb", "神聖石":
		return "神聖石"
	case "chaos", "chaos orb", "混沌石":
		return "混沌石"
	case "regal", "regal orb", "富豪石":
		return "富豪石"
	case "alch", "alchemy", "orb of alchemy", "點金石":
		return "點金石"
	default:
		s := strings.TrimSpace(id)
		if s == "" {
			return "崇高石"
		}
		return s
	}
}

func userJudgmentPhrase(s string) bool {
	needles := []string{
		"請自行", "自行判斷", "自行比較", "你可以選擇", "可自行",
		"請比較", "請評估", "視情況", "自行挑選", "自己決定",
	}
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

func sanitizeLines(lines []string, max int) []string {
	out := make([]string, 0, len(lines))
	seen := map[string]struct{}{}
	for _, raw := range lines {
		s := strings.TrimSpace(raw)
		if s == "" || userJudgmentPhrase(s) {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
		if max > 0 && len(out) >= max {
			break
		}
	}
	return out
}

func sanitizeDecision(d Decision) Decision {
	d.OK = true
	d.TitleTW = strings.TrimSpace(d.TitleTW)
	d.SummaryTW = strings.TrimSpace(d.SummaryTW)
	d.ActionTW = strings.TrimSpace(d.ActionTW)
	if d.ActionTW == "" {
		d.ActionTW = actionTW(d.Action)
	}
	if d.SourceTW == "" {
		d.SourceTW = sourceTW(d.Source)
	}
	if d.Source == "" {
		d.Source = SourceRules
		d.SourceTW = sourceTW(SourceRules)
	}
	d.Reasons = sanitizeLines(d.Reasons, 6)
	d.Steps = sanitizeLines(d.Steps, 6)
	if d.Confidence == "" {
		d.Confidence = "中"
	}
	return d
}

func forbiddenName(s string) bool {
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
		if strings.Contains(s, bad) {
			return true
		}
	}
	return false
}
