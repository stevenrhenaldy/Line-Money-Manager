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

type AnalyticsSummary struct {
	Income           float64  `json:"income"`
	Expense          float64  `json:"expense"`
	Balance          float64  `json:"balance"`
	SavingsRate      *float64 `json:"savings_rate"`
	PrevIncome       float64  `json:"prev_income"`
	PrevExpense      float64  `json:"prev_expense"`
	PrevBalance      float64  `json:"prev_balance"`
	PrevSavingsRate  *float64 `json:"prev_savings_rate"`
	IncomeMoMPct     *float64 `json:"income_mom_pct"`
	ExpenseMoMPct    *float64 `json:"expense_mom_pct"`
	DailyAvgExpense  float64  `json:"daily_avg_expense"`
	ProjectedExpense *float64 `json:"projected_expense"`
	TransactionCount int      `json:"transaction_count"`
}

type DailyAnalyticsPoint struct {
	Date              string  `json:"date"`
	Day               int     `json:"day"`
	Weekday           int     `json:"weekday"`
	Income            float64 `json:"income"`
	Expense           float64 `json:"expense"`
	Net               float64 `json:"net"`
	CumulativeBalance float64 `json:"cumulative_balance"`
}

type WeekdayStat struct {
	Weekday      int     `json:"weekday"`
	TotalExpense float64 `json:"total_expense"`
	AvgExpense   float64 `json:"avg_expense"`
	DayCount     int     `json:"day_count"`
}

type CategoryBreakdownItem struct {
	CategoryID   *uint64 `json:"category_id"`
	CategoryName string  `json:"category_name"`
	Amount       float64 `json:"amount"`
	Percentage   float64 `json:"percentage"`
	Count        int     `json:"count"`
}

type CategoryTrendItem struct {
	CategoryName  string   `json:"category_name"`
	CurrentAmount float64  `json:"current_amount"`
	ThreeMonthAvg float64  `json:"three_month_avg"`
	ChangePct     *float64 `json:"change_pct"`
}

type AnalyticsResponse struct {
	Year              int                     `json:"year"`
	Month             int                     `json:"month"`
	DaysInMonth       int                     `json:"days_in_month"`
	ElapsedDays       int                     `json:"elapsed_days"`
	IsCurrentMonth    bool                    `json:"is_current_month"`
	CurrencySymbol    string                  `json:"currency_symbol"`
	CurrencyDecimals  int                     `json:"currency_decimals"`
	Summary           AnalyticsSummary        `json:"summary"`
	DailySeries       []DailyAnalyticsPoint   `json:"daily_series"`
	WeekdayStats      []WeekdayStat           `json:"weekday_stats"`
	WeekdayAvgExpense float64                 `json:"weekday_avg_expense"`
	WeekendAvgExpense float64                 `json:"weekend_avg_expense"`
	ExpenseCategories []CategoryBreakdownItem `json:"expense_categories"`
	IncomeCategories  []CategoryBreakdownItem `json:"income_categories"`
	CategoryTrends    []CategoryTrendItem     `json:"category_trends"`
	TopExpenses       []TransactionItem       `json:"top_expenses"`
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
