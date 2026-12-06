package bot

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/atRestaurant/line-money-manager/backend/internal/model"
)

// MatchBestCategory selects the closest matching category (including custom user categories)
// for a parsed QuickEntry, respecting any explicit +/- income/expense hint.
func MatchBestCategory(entry *QuickEntry, categories []model.Category) *model.Category {
	if entry == nil || len(categories) == 0 {
		return nil
	}

	bestScore := 0
	var bestCat *model.Category

	for i := range categories {
		cat := &categories[i]
		if entry.ExplicitType != nil && cat.Type != *entry.ExplicitType {
			continue
		}

		targets := categoryTargets(cat)
		customBonus := 0
		if cat.UserID != nil {
			customBonus = 5
		}

		for kwIdx, kw := range entry.CandidateKeywords {
			if kw == "" {
				continue
			}
			// Slight preference for earlier/longer candidate keywords
			orderBonus := 0
			if kwIdx == 0 {
				orderBonus = 2
			}
			for _, target := range targets {
				score := scoreKeywordMatch(kw, target)
				if score > 0 {
					total := score + customBonus + orderBonus
					if total > bestScore {
						bestScore = total
						bestCat = cat
					}
				}
			}
		}
	}

	if bestCat != nil {
		return bestCat
	}

	// Fallback to "other income" / "other expense" only when the user explicitly
	// signaled a financial transaction (+/-/currency symbol).
	if entry.ExplicitType == nil && !entry.HasCurrencySymbol {
		return nil
	}

	fallbackName := "other expense"
	fallbackType := model.TypeExpense
	if entry.ExplicitType != nil && *entry.ExplicitType == model.TypeIncome {
		fallbackName = "other income"
		fallbackType = model.TypeIncome
	}

	for i := range categories {
		cat := &categories[i]
		if cat.Type == fallbackType && strings.EqualFold(cat.Name, fallbackName) {
			return cat
		}
	}
	return nil
}

func categoryTargets(cat *model.Category) []string {
	targets := make([]string, 0, 8)
	if name := strings.TrimSpace(strings.ToLower(cat.Name)); name != "" {
		targets = append(targets, name)
	}
	if len(cat.Aliases) > 0 {
		var aliases []string
		if err := json.Unmarshal(cat.Aliases, &aliases); err == nil {
			for _, a := range aliases {
				if trimmed := strings.TrimSpace(strings.ToLower(a)); trimmed != "" {
					targets = append(targets, trimmed)
				}
			}
		}
	}
	return targets
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 128 {
			return false
		}
	}
	return true
}

func scoreKeywordMatch(kw, target string) int {
	if kw == target {
		return 100
	}

	kwRunes := utf8.RuneCountInString(kw)
	targetRunes := utf8.RuneCountInString(target)
	minPartialRunes := 3
	if !isASCII(kw) {
		minPartialRunes = 2
	}

	if kwRunes >= minPartialRunes && targetRunes >= minPartialRunes {
		if strings.HasPrefix(target, kw) || strings.HasPrefix(kw, target) {
			return 80
		}
		if strings.Contains(target, kw) || strings.Contains(kw, target) {
			return 65
		}
	}

	if kwRunes >= 4 && targetRunes >= 4 {
		dist := levenshteinRunes(kw, target)
		if dist == 1 || (dist == 2 && kwRunes >= 7 && targetRunes >= 7) {
			return 50 - dist*10
		}
	}

	return 0
}

func levenshteinRunes(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}
