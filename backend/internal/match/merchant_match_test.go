package match

import (
	"testing"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"gorm.io/datatypes"
)

func testExpenseCategories() []model.Category {
	return []model.Category{
		{ID: testutil.UUID(1), Type: model.TypeExpense, Name: "food", Aliases: datatypes.JSON(`["餐飲","美食"]`)},
		{ID: testutil.UUID(2), Type: model.TypeExpense, Name: "shopping", Aliases: datatypes.JSON(`["購物"]`)},
		{ID: testutil.UUID(3), Type: model.TypeExpense, Name: "bills", Aliases: datatypes.JSON(`["帳單","水電"]`)},
		{ID: testutil.UUID(4), Type: model.TypeExpense, Name: "transport", Aliases: datatypes.JSON(`["交通"]`)},
		{ID: testutil.UUID(5), Type: model.TypeExpense, Name: "other expense"},
	}
}

func TestMatchExpenseCategoryWithRules_TwoLevelPriority(t *testing.T) {
	cats := testExpenseCategories()
	rules := []MerchantRuleLookup{
		{MerchantKey: "統一超商", CategoryID: testutil.UUID(2)},         // Shopping default
		{MerchantKey: "tax:22555003", CategoryID: testutil.UUID(1)}, // Food by 統編
		{MerchantKey: "台灣電力", CategoryID: testutil.UUID(3)},         // Bills
	}

	t.Run("level 1 item match beats learned merchant default (latte -> food)", func(t *testing.T) {
		got := MatchExpenseCategoryWithRules(ExpenseCategorizeInput{
			Merchant: "統一超商",
			Items:    []string{"拿鐵咖啡"},
		}, cats, rules)
		if got == nil || got.Name != "food" {
			t.Fatalf("got %+v, want food", got)
		}
	})

	t.Run("level 1 item match beats learned food default (USB 3.1 -> shopping)", func(t *testing.T) {
		foodDefaultRules := []MerchantRuleLookup{{MerchantKey: "統一超商", CategoryID: testutil.UUID(1)}}
		got := MatchExpenseCategoryWithRules(ExpenseCategorizeInput{
			Merchant: "統一超商",
			Items:    []string{"USB 3.1 傳輸線"},
		}, cats, foodDefaultRules)
		if got == nil || got.Name != "shopping" {
			t.Fatalf("got %+v, want shopping", got)
		}
	})

	t.Run("level 2 learned merchant default used when items missing or ambiguous", func(t *testing.T) {
		got := MatchExpenseCategoryWithRules(ExpenseCategorizeInput{
			Merchant: "統一超商",
			Items:    []string{"活動商品乙組"},
		}, cats, rules)
		if got == nil || got.Name != "shopping" {
			t.Fatalf("got %+v, want shopping", got)
		}
	})

	t.Run("level 2a exact tax:<8-digit> match works without merchant name", func(t *testing.T) {
		got := MatchExpenseCategoryWithRules(ExpenseCategorizeInput{
			SellerTaxID: "22555003",
			Items:       []string{"消費明細"},
		}, cats, rules)
		if got == nil || got.Name != "food" {
			t.Fatalf("got %+v, want food", got)
		}
	})

	t.Run("level 2c substring match works for branch store names", func(t *testing.T) {
		got := MatchExpenseCategoryWithRules(ExpenseCategorizeInput{
			Merchant: "統一超商股份有限公司台北門市",
		}, cats, rules)
		if got == nil || got.Name != "shopping" {
			t.Fatalf("got %+v, want shopping", got)
		}
	})

	t.Run("level 4 falls back to other expense when nothing matches", func(t *testing.T) {
		got := MatchExpenseCategoryWithRules(ExpenseCategorizeInput{
			Merchant: "未知商店",
			Items:    []string{"雜項"},
		}, cats, rules)
		if got == nil || got.Name != "other expense" {
			t.Fatalf("got %+v, want other expense", got)
		}
	})
}
