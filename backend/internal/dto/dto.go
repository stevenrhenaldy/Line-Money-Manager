package dto

import "github.com/atRestaurant/line-money-manager/backend/internal/model"

type LiffAuthRequest struct {
	IDToken string `json:"id_token" binding:"required"`
}

type AuthUserResponse struct {
	ID               uint64 `json:"id"`
	LineUserID       string `json:"line_user_id"`
	DisplayName      string `json:"display_name"`
	PictureURL       string `json:"picture_url"`
	CurrencyCode     string `json:"currency_code"`
	CurrencySymbol   string `json:"currency_symbol"`
	CurrencyDecimals int    `json:"currency_decimals"`
	LanguageCode     string `json:"language_code"`
	Timezone         string `json:"timezone"`
}

type LiffAuthResponse struct {
	AccessToken string           `json:"access_token"`
	User        AuthUserResponse `json:"user"`
}

type TransactionItem struct {
	ID               uint64                `json:"id"`
	Type             model.TransactionType `json:"type"`
	CategoryID       *uint64               `json:"category_id"`
	CategoryName     string                `json:"category_name"`
	Amount           float64               `json:"amount"`
	Date             string                `json:"date"`
	Note             string                `json:"note"`
	CurrencySymbol   string                `json:"currency_symbol"`
	CurrencyDecimals int                   `json:"currency_decimals"`
}

type DailyTransactionGroup struct {
	Date             string            `json:"date"`
	Income           float64           `json:"income"`
	Expense          float64           `json:"expense"`
	CurrencySymbol   string            `json:"currency_symbol"`
	CurrencyDecimals int               `json:"currency_decimals"`
	Items            []TransactionItem `json:"items"`
}

type MonthlySummary struct {
	Year             int     `json:"year"`
	Month            int     `json:"month"`
	Income           float64 `json:"income"`
	Expense          float64 `json:"expense"`
	Balance          float64 `json:"balance"`
	CurrencySymbol   string  `json:"currency_symbol"`
	CurrencyDecimals int     `json:"currency_decimals"`
}

type MonthlyTransactionsResponse struct {
	Summary MonthlySummary          `json:"summary"`
	Days    []DailyTransactionGroup `json:"days"`
}

type MonthlyTrendPoint struct {
	Year    int     `json:"year"`
	Month   int     `json:"month"`
	Income  float64 `json:"income"`
	Expense float64 `json:"expense"`
	Balance float64 `json:"balance"`
}

type MonthlyTrendsResponse struct {
	CurrencySymbol   string              `json:"currency_symbol"`
	CurrencyDecimals int                 `json:"currency_decimals"`
	Months           []MonthlyTrendPoint `json:"months"`
}

type SearchTransactionsResponse struct {
	Engine string            `json:"engine"`
	Query  string            `json:"query"`
	Total  int               `json:"total"`
	Items  []TransactionItem `json:"items"`
}

type UpdateTransactionRequest struct {
	Type       model.TransactionType `json:"type" binding:"required,oneof=1 2"`
	Date       string                `json:"date" binding:"required"`
	CategoryID uint64                `json:"category_id" binding:"required,gt=0"`
	Amount     float64               `json:"amount" binding:"required,gt=0"`
	Note       string                `json:"note" binding:"required,min=1,max=500"`
}

type CreateTransactionRequest struct {
	Type       model.TransactionType `json:"type" binding:"required,oneof=1 2"`
	Date       string                `json:"date" binding:"required"`
	CategoryID uint64                `json:"category_id" binding:"required,gt=0"`
	Amount     float64               `json:"amount" binding:"required,gt=0"`
	Note       string                `json:"note" binding:"required,min=1,max=500"`
}

type ExportRequest struct {
	Email     string `json:"email" binding:"required,email"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

type UpdatePreferencesRequest struct {
	LanguageID uint64 `json:"language_id" binding:"required,gt=0"`
	CurrencyID uint64 `json:"currency_id" binding:"required,gt=0"`
	Timezone   string `json:"timezone" binding:"required,min=1,max=64"`
}

type SettingsOptionsResponse struct {
	Languages  []model.Language `json:"languages"`
	Currencies []model.Currency `json:"currencies"`
	Timezones  []string         `json:"timezones"`
}

type CreateCategoryRequest struct {
	Type    model.TransactionType `json:"type" binding:"required,oneof=1 2"`
	Name    string                `json:"name" binding:"required,min=1,max=64"`
	Aliases []string              `json:"aliases"`
}
