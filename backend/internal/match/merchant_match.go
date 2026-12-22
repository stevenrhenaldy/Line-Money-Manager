package match

import (
	"github.com/google/uuid"
	"strings"
	"unicode/utf8"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
)

// MerchantRuleLookup represents a lightweight user-learned merchant-to-category rule.
type MerchantRuleLookup struct {
	MerchantKey string
	CategoryID  uuid.UUID
}

// ExpenseCategorizeInput provides structured receipt/invoice fields for two-level categorization.
type ExpenseCategorizeInput struct {
	SellerTaxID       string
	Merchant          string
	Items             []string
	SuggestedCategory string
}

// MatchExpenseCategoryWithRules resolves an expense category using two-level priority:
//  1. Item-level keyword match first when item details are available (handles multi-purpose stores).
//  2. Learned per-user merchant rules (exact tax:<8-digit>, exact merchant key, then longest substring).
//  3. Built-in fuzzy keyword matcher across suggested category and merchant. Items are left out:
//     level 1 already compared them, and guessing typos in them only misleads ("gray" -> "grab").
//  4. Kind of business in a Taiwanese company name (e.g. 餐飲 -> food).
//  5. "other expense" fallback.
func MatchExpenseCategoryWithRules(
	in ExpenseCategorizeInput,
	categories []model.Category,
	rules []MerchantRuleLookup,
) *model.Category {
	if len(categories) == 0 {
		return nil
	}

	expenseByID := make(map[uuid.UUID]*model.Category, len(categories))
	expenseByName := make(map[string]*model.Category, len(categories))
	for i := range categories {
		cat := &categories[i]
		if cat.Type != model.TypeExpense {
			continue
		}
		expenseByID[cat.ID] = cat
		expenseByName[strings.ToLower(strings.TrimSpace(cat.Name))] = cat
	}

	// Level 1: Item-level keyword match first when item details are available.
	if cat := matchItemsOnly(in.Items, categories, expenseByName); cat != nil {
		return cat
	}

	// Level 2: Learned per-user merchant rules.
	if len(rules) > 0 {
		ruleMap := make(map[string]uuid.UUID, len(rules))
		for _, r := range rules {
			if r.MerchantKey != "" {
				ruleMap[r.MerchantKey] = r.CategoryID
			}
		}

		// 2a: Exact tax:<8-digit 統編> match.
		if taxKey, _ := textutil.NormalizeMerchantKey("tax:" + strings.TrimSpace(in.SellerTaxID)); taxKey != "" {
			if catID, ok := ruleMap[taxKey]; ok {
				if cat, exists := expenseByID[catID]; exists {
					return cat
				}
			}
		}

		// 2b: Exact normalized merchant key match.
		normMerchant, _ := textutil.NormalizeMerchantKey(in.Merchant)
		if normMerchant != "" {
			if catID, ok := ruleMap[normMerchant]; ok {
				if cat, exists := expenseByID[catID]; exists {
					return cat
				}
			}

			// 2c: Longest substring match for non-tax rules.
			var bestRuleCat *model.Category
			bestRuleLen := 0
			for _, r := range rules {
				if strings.HasPrefix(r.MerchantKey, "tax:") {
					continue
				}
				ruleLen := utf8.RuneCountInString(r.MerchantKey)
				if ruleLen < 2 || ruleLen <= bestRuleLen {
					continue
				}
				if strings.Contains(normMerchant, r.MerchantKey) {
					if cat, exists := expenseByID[r.CategoryID]; exists {
						bestRuleLen = ruleLen
						bestRuleCat = cat
					}
				}
			}
			if bestRuleCat != nil {
				return bestRuleCat
			}
		}
	}

	// Level 3: Built-in fuzzy matcher (excluding "other expense").
	candidates := buildFuzzyCandidates(in)
	bestScore := 0
	var bestCat *model.Category
	for i := range categories {
		cat := &categories[i]
		if cat.Type != model.TypeExpense || strings.EqualFold(strings.TrimSpace(cat.Name), "other expense") {
			continue
		}
		customBonus := 0
		if cat.UserID != nil {
			customBonus = 5
		}
		targets := CategoryTargets(cat)
		for _, cand := range candidates {
			for _, target := range targets {
				score := scorePrintedWord(cand, target, true)
				if score >= 40 && score+customBonus > bestScore {
					bestScore = score + customBonus
					bestCat = cat
				}
			}
		}
	}
	if bestCat != nil {
		return bestCat
	}

	// Level 4: Kind of business in the company name.
	if cat, ok := expenseByName[companyCategory(in.Merchant)]; ok {
		return cat
	}

	// Level 5: "other expense" fallback.
	if fallback, ok := expenseByName["other expense"]; ok {
		return fallback
	}
	return &categories[0]
}

func matchItemsOnly(
	items []string,
	categories []model.Category,
	expenseByName map[string]*model.Category,
) *model.Category {
	cleanItems := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(strings.ToLower(item)); trimmed != "" {
			cleanItems = append(cleanItems, trimmed)
		}
	}
	if len(cleanItems) == 0 {
		return nil
	}

	// 1a: Direct item token match against user's category names & aliases (custom categories get +5 bonus).
	tokens := make([]string, 0, len(cleanItems)*2)
	for _, item := range cleanItems {
		tokens = append(tokens, item)
		for _, tok := range strings.Fields(item) {
			tok = strings.Trim(tok, ",.;:!?\"'()[]{}")
			if tok != "" {
				tokens = append(tokens, tok)
			}
		}
	}

	bestScore := 0
	var bestCat *model.Category
	for i := range categories {
		cat := &categories[i]
		if cat.Type != model.TypeExpense || strings.EqualFold(strings.TrimSpace(cat.Name), "other expense") {
			continue
		}
		customBonus := 0
		if cat.UserID != nil {
			customBonus = 5
		}
		targets := CategoryTargets(cat)
		for _, tok := range tokens {
			for _, target := range targets {
				score := scorePrintedWord(tok, target, false)
				if score >= 65 && score+customBonus > bestScore {
					bestScore = score + customBonus
					bestCat = cat
				}
			}
		}
	}
	if bestCat != nil {
		return bestCat
	}

	// 1b: Built-in item words (e.g., 拿鐵咖啡 -> food, USB 3.1 -> shopping).
	return expenseByName[itemsCategory(cleanItems)]
}

func buildFuzzyCandidates(in ExpenseCategorizeInput) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, 8)
	addRaw := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		low := strings.ToLower(trimmed)
		if _, ok := seen[low]; !ok {
			seen[low] = struct{}{}
			out = append(out, trimmed)
		}
		for _, tok := range strings.Fields(trimmed) {
			tok = strings.Trim(tok, ",.;:!?\"'()[]{}")
			if tok == "" {
				continue
			}
			tokLow := strings.ToLower(tok)
			if _, ok := seen[tokLow]; !ok {
				seen[tokLow] = struct{}{}
				out = append(out, tok)
			}
		}
	}

	addRaw(in.SuggestedCategory)
	addRaw(in.Merchant)
	return out
}

// scorePrintedWord is ScoreKeyword for words printed on a receipt. There, one or two Latin
// letters are a size or a model ("S", "XL"), not the start of a word such as "snack".
func scorePrintedWord(word, target string, allowTypo bool) int {
	score := ScoreKeyword(word, target, allowTypo)
	if score < 100 && len(word) < 3 {
		return 0
	}
	return score
}
