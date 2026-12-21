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

type itemCategoryHint struct {
	keyword  string
	category string
}

var defaultItemHints = []itemCategoryHint{
	// Food & drinks
	{keyword: "拿鐵", category: "food"},
	{keyword: "咖啡", category: "food"},
	{keyword: "便當", category: "food"},
	{keyword: "飯糰", category: "food"},
	{keyword: "茶葉蛋", category: "food"},
	{keyword: "奶茶", category: "food"},
	{keyword: "飲料", category: "food"},
	{keyword: "麵包", category: "food"},
	{keyword: "三明治", category: "food"},
	{keyword: "牛奶", category: "food"},
	{keyword: "豆漿", category: "food"},
	{keyword: "latte", category: "food"},
	{keyword: "coffee", category: "food"},
	{keyword: "bento", category: "food"},
	{keyword: "sandwich", category: "food"},
	{keyword: "milk", category: "food"},
	{keyword: "tea", category: "food"},
	// Shopping / electronics / household goods
	{keyword: "usb", category: "shopping"},
	{keyword: "充電線", category: "shopping"},
	{keyword: "傳輸線", category: "shopping"},
	{keyword: "線材", category: "shopping"},
	{keyword: "電池", category: "shopping"},
	{keyword: "耳機", category: "shopping"},
	{keyword: "雨傘", category: "shopping"},
	{keyword: "衛生紙", category: "shopping"},
	{keyword: "文具", category: "shopping"},
	{keyword: "cable", category: "shopping"},
	{keyword: "charger", category: "shopping"},
	{keyword: "battery", category: "shopping"},
	// Transport
	{keyword: "悠遊卡", category: "transport"},
	{keyword: "高鐵", category: "transport"},
	{keyword: "捷運", category: "transport"},
	{keyword: "停車", category: "transport"},
	{keyword: "加油", category: "transport"},
	{keyword: "uber", category: "transport"},
	{keyword: "taxi", category: "transport"},
	{keyword: "mrt", category: "transport"},
	// Health
	{keyword: "維他命", category: "health"},
	{keyword: "口罩", category: "health"},
	{keyword: "藥", category: "health"},
	{keyword: "pharmacy", category: "health"},
	{keyword: "medicine", category: "health"},
}

// MatchExpenseCategoryWithRules resolves an expense category using two-level priority:
//  1. Item-level keyword match first when item details are available (handles multi-purpose stores).
//  2. Learned per-user merchant rules (exact tax:<8-digit>, exact merchant key, then longest substring).
//  3. Built-in fuzzy keyword matcher across suggested category, merchant, and items.
//  4. "other expense" fallback.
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
				score := ScoreKeyword(cand, target, true)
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

	// Level 4: "other expense" fallback.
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
				score := ScoreKeyword(tok, target, false)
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

	// 1b: Built-in item hints for multi-purpose stores (e.g., 拿鐵咖啡 -> food, USB 3.1 -> shopping).
	for _, item := range cleanItems {
		for _, hint := range defaultItemHints {
			if strings.Contains(item, hint.keyword) {
				if cat, ok := expenseByName[hint.category]; ok {
					return cat
				}
			}
		}
	}
	return nil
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
	for _, item := range in.Items {
		addRaw(item)
	}
	return out
}
