package seeders

import (
	"encoding/json"
	"fmt"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func SeedAll(db *gorm.DB) error {
	if err := seedLanguages(db); err != nil {
		return fmt.Errorf("seed languages: %w", err)
	}
	if err := seedCurrencies(db); err != nil {
		return fmt.Errorf("seed currencies: %w", err)
	}
	if err := seedCategories(db); err != nil {
		return fmt.Errorf("seed categories: %w", err)
	}
	return nil
}

func seedLanguages(db *gorm.DB) error {
	languages := []model.Language{
		{Code: "en", Name: "English"},
		{Code: "zh-TW", Name: "繁體中文"},
		{Code: "id", Name: "Bahasa Indonesia"},
	}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoNothing: true,
	}).Create(&languages).Error
}

func seedCurrencies(db *gorm.DB) error {
	currencies := []model.Currency{
		{Code: "TWD", Name: "New Taiwan Dollar", Symbol: "NT$", Decimals: 0},
		{Code: "USD", Name: "US Dollar", Symbol: "$", Decimals: 2},
		{Code: "EUR", Name: "Euro", Symbol: "€", Decimals: 2},
		{Code: "GBP", Name: "British Pound", Symbol: "£", Decimals: 2},
		{Code: "JPY", Name: "Japanese Yen", Symbol: "¥", Decimals: 0},
		{Code: "IDR", Name: "Indonesian Rupiah", Symbol: "Rp", Decimals: 0},
		{Code: "SGD", Name: "Singapore Dollar", Symbol: "S$", Decimals: 2},
		{Code: "MYR", Name: "Malaysian Ringgit", Symbol: "RM", Decimals: 2},
		{Code: "THB", Name: "Thai Baht", Symbol: "฿", Decimals: 2},
		{Code: "KRW", Name: "South Korean Won", Symbol: "₩", Decimals: 0},
		{Code: "CNY", Name: "Chinese Yuan", Symbol: "¥", Decimals: 2},
		{Code: "HKD", Name: "Hong Kong Dollar", Symbol: "HK$", Decimals: 2},
	}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "symbol", "decimals"}),
	}).Create(&currencies).Error
}

func seedCategories(db *gorm.DB) error {
	type catSeed struct {
		Type    model.TransactionType
		Name    string
		Aliases []string
	}

	seeds := []catSeed{
		// Income
		{model.TypeIncome, "salary", []string{"gaji", "paycheck", "wage"}},
		{model.TypeIncome, "bonus", []string{"allowance", "gift", "thr"}},
		{model.TypeIncome, "investment", []string{"dividend", "stock", "interest"}},
		{model.TypeIncome, "other income", []string{"income", "refund"}},
		// Expense
		{model.TypeExpense, "food", []string{"lunch", "dinner", "breakfast", "makan", "coffee", "snack", "drink"}},
		{model.TypeExpense, "transport", []string{"mrt", "bus", "taxi", "uber", "grab", "fuel", "gas", "parking"}},
		{model.TypeExpense, "shopping", []string{"clothes", "groceries", "mart", "amazon"}},
		{model.TypeExpense, "bills", []string{"rent", "electric", "water", "internet", "phone"}},
		{model.TypeExpense, "entertainment", []string{"movie", "game", "netflix", "spotify"}},
		{model.TypeExpense, "health", []string{"doctor", "pharmacy", "medicine", "gym"}},
		{model.TypeExpense, "other expense", []string{"misc", "other"}},
	}

	categories := make([]model.Category, 0, len(seeds))
	for _, s := range seeds {
		raw, err := json.Marshal(s.Aliases)
		if err != nil {
			return err
		}
		categories = append(categories, model.Category{
			Type:    s.Type,
			Name:    s.Name,
			Aliases: datatypes.JSON(raw),
		})
	}

	return db.Clauses(clause.OnConflict{
		Columns:     []clause.Column{{Name: "type"}, {Name: "name"}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "user_id IS NULL"}}},
		DoNothing:   true,
	}).Create(&categories).Error
}
