package bot

import (
	"strings"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/match"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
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

		targets := match.CategoryTargets(cat)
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
				score := match.ScoreKeyword(kw, target, true)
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
