package dto

import (
	"github.com/google/uuid"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

type LiffAuthRequest struct {
	IDToken string `json:"id_token" binding:"required"`
}

type AuthUserResponse struct {
	ID               uuid.UUID `json:"id"`
	LineUserID       string    `json:"line_user_id"`
	DisplayName      string    `json:"display_name"`
	PictureURL       string    `json:"picture_url"`
	CurrencyCode     string    `json:"currency_code"`
	CurrencySymbol   string    `json:"currency_symbol"`
	CurrencyDecimals int       `json:"currency_decimals"`
	LanguageCode     string    `json:"language_code"`
	Timezone         string    `json:"timezone"`
	CarrierCode      string    `json:"carrier_code"`
	// Email is the verified address exports are sent to; "" means none.
	Email          string    `json:"email"`
	ChatMenuTheme  string    `json:"chat_menu_theme"`
	ActiveLedgerID uuid.UUID `json:"active_ledger_id"`
	// ActiveLedgerName is the ledger's name or currency code; "" means "use a localized default".
	ActiveLedgerName string `json:"active_ledger_name"`
	// PhotosEnabled is false when the server has no place to keep photos.
	PhotosEnabled bool `json:"photos_enabled"`
	// KeepReceiptPhotos is the user's choice to keep the photos of scanned receipts.
	KeepReceiptPhotos bool `json:"keep_receipt_photos"`
	// AssistantsEnabled is false when the server does not let AI assistants connect.
	AssistantsEnabled bool `json:"assistants_enabled"`
}

// ServerFeatures reports which optional features this server offers; config.Config has them.
type ServerFeatures interface {
	PhotosEnabled() bool
	AssistantsEnabled() bool
}

// NewAuthUserResponse builds the profile returned by login and /me.
func NewAuthUserResponse(user *model.User, features ServerFeatures) AuthUserResponse {
	return AuthUserResponse{
		ID:                user.ID,
		LineUserID:        user.LineUserID,
		DisplayName:       user.DisplayName,
		PictureURL:        user.PictureURL,
		CurrencyCode:      user.CurrencyCode(),
		CurrencySymbol:    user.CurrencySymbol(),
		CurrencyDecimals:  user.CurrencyDecimals(),
		LanguageCode:      user.LanguageCode(),
		Timezone:          user.Timezone,
		CarrierCode:       user.CarrierCode,
		Email:             user.Email,
		ChatMenuTheme:     user.ChatMenuTheme,
		ActiveLedgerID:    user.LedgerID(),
		ActiveLedgerName:  user.ActiveLedger.DisplayName(),
		PhotosEnabled:     features.PhotosEnabled(),
		KeepReceiptPhotos: user.KeepReceiptPhotos,
		AssistantsEnabled: features.AssistantsEnabled(),
	}
}

// LedgerItem is one ledger as shown in the switcher and settings.
type LedgerItem struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// DisplayName is Name, or the currency code when Name is empty.
	DisplayName      string     `json:"display_name"`
	CurrencyID       *uuid.UUID `json:"currency_id"`
	CurrencyCode     string     `json:"currency_code"`
	CurrencySymbol   string     `json:"currency_symbol"`
	CurrencyDecimals int        `json:"currency_decimals"`
	Archived         bool       `json:"archived"`
	// Active marks the ledger the web app shows and saves to.
	Active bool `json:"active"`
	// LineDefault marks the ledger LINE chat saves to.
	LineDefault bool `json:"line_default"`
	// HideCents shows amounts in whole units; CurrencyDecimals is then 0.
	HideCents bool `json:"hide_cents"`
}

type LedgerListResponse struct {
	Ledgers []LedgerItem `json:"ledgers"`
}

type CreateLedgerRequest struct {
	Name       string    `json:"name"`
	CurrencyID uuid.UUID `json:"currency_id" binding:"required,gt=0"`
	HideCents  bool      `json:"hide_cents"`
}

type UpdateLedgerRequest struct {
	Name       string    `json:"name"`
	CurrencyID uuid.UUID `json:"currency_id" binding:"required,gt=0"`
	Archived   bool      `json:"archived"`
	HideCents  bool      `json:"hide_cents"`
}

type LiffAuthResponse struct {
	AccessToken string           `json:"access_token"`
	User        AuthUserResponse `json:"user"`
}

type TransactionItem struct {
	ID               uuid.UUID             `json:"id"`
	Type             model.TransactionType `json:"type"`
	CategoryID       *uuid.UUID            `json:"category_id"`
	CategoryName     string                `json:"category_name"`
	Amount           float64               `json:"amount"`
	Date             string                `json:"date"`
	Note             string                `json:"note"`
	CurrencySymbol   string                `json:"currency_symbol"`
	CurrencyDecimals int                   `json:"currency_decimals"`
	Tags             []string              `json:"tags"`
	LedgerID         uuid.UUID             `json:"ledger_id"`
	// HasPhoto is set in the monthly list and in search results.
	HasPhoto bool `json:"has_photo"`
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
	CategoryID   *uuid.UUID `json:"category_id"`
	CategoryName string     `json:"category_name"`
	Amount       float64    `json:"amount"`
	Percentage   float64    `json:"percentage"`
	Count        int        `json:"count"`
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
	CategoryID uuid.UUID             `json:"category_id" binding:"required,gt=0"`
	Amount     float64               `json:"amount" binding:"required,gt=0"`
	Note       string                `json:"note" binding:"required,min=1,max=500"`
	Tags       []string              `json:"tags,omitempty"`
	// LedgerID moves the transaction to another of the user's open ledgers when set.
	LedgerID *uuid.UUID `json:"ledger_id,omitempty" binding:"omitempty,gt=0"`
}

type CreateTransactionRequest struct {
	Type          model.TransactionType `json:"type" binding:"required,oneof=1 2"`
	Date          string                `json:"date" binding:"required"`
	CategoryID    uuid.UUID             `json:"category_id" binding:"required,gt=0"`
	Amount        float64               `json:"amount" binding:"required,gt=0"`
	Note          string                `json:"note" binding:"required,min=1,max=500"`
	InvoiceNumber string                `json:"invoice_number,omitempty" binding:"max=32"`
	Tags          []string              `json:"tags,omitempty"`
	SellerTaxID   string                `json:"seller_tax_id,omitempty" binding:"max=16"`
	LearnMerchant string                `json:"learn_merchant,omitempty" binding:"max=128"`
}

type BulkRecategorizeRequest struct {
	IDs        []uuid.UUID `json:"ids" binding:"required,min=1,max=200,dive,gt=0"`
	CategoryID uuid.UUID   `json:"category_id" binding:"required,gt=0"`
}

// ReviewGroup is one store with expenses to review. Merchant is empty when the note names none;
// such a group holds a single expense.
type ReviewGroup struct {
	Merchant string      `json:"merchant"`
	Note     string      `json:"note"`
	Total    float64     `json:"total"`
	LastDate string      `json:"last_date"`
	IDs      []uuid.UUID `json:"ids"`
}

type ReviewResponse struct {
	CurrencySymbol   string        `json:"currency_symbol"`
	CurrencyDecimals int           `json:"currency_decimals"`
	OtherCategoryID  uuid.UUID     `json:"other_category_id"`
	Count            int           `json:"count"`
	Groups           []ReviewGroup `json:"groups"`
}

type ApplyReviewRequest struct {
	IDs        []uuid.UUID `json:"ids" binding:"required,min=1,max=500,dive,gt=0"`
	CategoryID uuid.UUID   `json:"category_id" binding:"required,gt=0"`
}

// ReviewUndo is what the app needs to take back one review choice.
type ReviewUndo struct {
	IDs      []uuid.UUID `json:"ids" binding:"required,min=1,max=500,dive,gt=0"`
	Merchant string      `json:"merchant" binding:"max=128"`
	// PreviousCategoryID is the category learned for the merchant before, if any.
	PreviousCategoryID *uuid.UUID `json:"previous_category_id"`
}

type ApplyReviewResponse struct {
	Affected int64      `json:"affected"`
	Undo     ReviewUndo `json:"undo"`
}

// PreviousCategory is the category some transactions had before a bulk change; null means none.
type PreviousCategory struct {
	CategoryID *uuid.UUID  `json:"category_id"`
	Reviewed   bool        `json:"reviewed"`
	IDs        []uuid.UUID `json:"ids" binding:"required,min=1,max=200,dive,gt=0"`
}

// LearnedStore is a store whose category was learned from a bulk change.
type LearnedStore struct {
	Merchant string `json:"merchant" binding:"required,max=500"`
	// PreviousCategoryID is the category learned for the store before, if any.
	PreviousCategoryID *uuid.UUID `json:"previous_category_id"`
}

// RecategorizeUndo is what the app needs to take back one bulk category change.
type RecategorizeUndo struct {
	Type       model.TransactionType `json:"type" binding:"required,oneof=1 2"`
	Categories []PreviousCategory    `json:"categories" binding:"required,min=1,max=200,dive"`
	Stores     []LearnedStore        `json:"stores" binding:"max=200,dive"`
}

type BulkRecategorizeResponse struct {
	Affected int64             `json:"affected"`
	Undo     *RecategorizeUndo `json:"undo"`
}

// TrashedTransaction is a transaction in Trash, which is removed for good at PurgeAt.
type TrashedTransaction struct {
	TransactionItem
	DeletedAt string `json:"deleted_at"`
	PurgeAt   string `json:"purge_at"`
	// DebtCount is how many IOUs of its split are in Trash with it.
	DebtCount int `json:"debt_count"`
}

type TransactionTrashResponse struct {
	Items []TrashedTransaction `json:"items"`
	// Total can be higher than the number of items, which is capped.
	Total int64 `json:"total"`
}

type RestoreTransactionsRequest struct {
	IDs []uuid.UUID `json:"ids" binding:"required,min=1,max=200,dive,gt=0"`
}

type BulkDeleteRequest struct {
	IDs []uuid.UUID `json:"ids" binding:"required,min=1,max=200,dive,gt=0"`
	// DebtIDs are IOUs split from these transactions that should go to Trash too. The others stay.
	DebtIDs []uuid.UUID `json:"debt_ids" binding:"max=4000,dive,gt=0"`
}

type BulkActionResponse struct {
	Affected int64 `json:"affected"`
}

type ReceiptScanResponse struct {
	Source          string     `json:"source"`
	Amount          float64    `json:"amount"`
	Date            string     `json:"date"`
	Note            string     `json:"note"`
	CategoryID      *uuid.UUID `json:"category_id"`
	CategoryName    string     `json:"category_name"`
	InvoiceNumber   string     `json:"invoice_number,omitempty"`
	DuplicateOfDate string     `json:"duplicate_of_date,omitempty"`
	Merchant        string     `json:"merchant,omitempty"`
	SellerTaxID     string     `json:"seller_tax_id,omitempty"`
}

// RequestEmailVerificationRequest asks for a verification link and code to be sent to Email.
type RequestEmailVerificationRequest struct {
	Email string `json:"email" binding:"required,max=254,email"`
}

type VerifyEmailCodeRequest struct {
	Code string `json:"code" binding:"required,len=6,numeric"`
}

type ConfirmEmailLinkRequest struct {
	Token string `json:"token" binding:"required,max=128"`
}

// ExportRequest has no address: exports only go to the user's own verified email.
type ExportRequest struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Format    string `json:"format"`
	Tag       string `json:"tag,omitempty"`
}

type UpdatePreferencesRequest struct {
	LanguageID uuid.UUID `json:"language_id" binding:"required,gt=0"`
	CurrencyID uuid.UUID `json:"currency_id" binding:"required,gt=0"`
	Timezone   string    `json:"timezone" binding:"required,min=1,max=64"`
}

type UpdateCarrierCodeRequest struct {
	CarrierCode string `json:"carrier_code" binding:"max=16"`
}

type UpdateReceiptPhotosRequest struct {
	Keep *bool `json:"keep" binding:"required"`
}

type PhotoItem struct {
	ID     uuid.UUID `json:"id"`
	Width  int       `json:"width"`
	Height int       `json:"height"`
}

type PhotoListResponse struct {
	Photos []PhotoItem `json:"photos"`
}

// UpdateChatMenuRequest changes the LINE chat menu choice and/or reports the web app theme.
// Both fields are optional; at least one must be set.
type UpdateChatMenuRequest struct {
	Preference string `json:"preference" binding:"omitempty,oneof=auto light dark"`
	AppTheme   string `json:"app_theme" binding:"omitempty,oneof=light dark"`
}

type SettingsOptionsResponse struct {
	Languages  []model.Language `json:"languages"`
	Currencies []model.Currency `json:"currencies"`
	Timezones  []string         `json:"timezones"`
}

type CreateCategoryRequest struct {
	Type    model.TransactionType `json:"type" binding:"required,oneof=1 2"`
	Name    string                `json:"name" binding:"required,min=1,max=64"`
	Aliases []string              `json:"aliases" binding:"max=20,dive,max=64"`
}

type BudgetStatusItem struct {
	ID           uuid.UUID  `json:"id"`
	CategoryID   *uuid.UUID `json:"category_id"`
	CategoryName string     `json:"category_name"`
	Limit        float64    `json:"limit"`
	Spent        float64    `json:"spent"`
	Remaining    float64    `json:"remaining"`
	Percent      float64    `json:"percent"`
	Status       string     `json:"status"`
}

type BudgetStatusResponse struct {
	Year             int                `json:"year"`
	Month            int                `json:"month"`
	CurrencySymbol   string             `json:"currency_symbol"`
	CurrencyDecimals int                `json:"currency_decimals"`
	Overall          *BudgetStatusItem  `json:"overall"`
	Categories       []BudgetStatusItem `json:"categories"`
	// SafeToSpend is set for the current month when there is an overall budget.
	SafeToSpend *SafeToSpend `json:"safe_to_spend"`
}

// SafeToSpend is what is left of the overall budget after the bills still to come this month.
type SafeToSpend struct {
	UpcomingBills float64 `json:"upcoming_bills"`
	// Amount is negative when the bills no longer fit in the budget.
	Amount float64 `json:"amount"`
	// PerDay is Amount spread over DaysLeft, rounded down; 0 when Amount is negative.
	PerDay float64 `json:"per_day"`
	// DaysLeft includes today.
	DaysLeft int `json:"days_left"`
}

type UpsertBudgetRequest struct {
	CategoryID *uuid.UUID `json:"category_id"`
	Amount     float64    `json:"amount" binding:"required,gt=0"`
}

type RecurringTransactionItem struct {
	ID           uuid.UUID             `json:"id"`
	Type         model.TransactionType `json:"type"`
	CategoryID   uuid.UUID             `json:"category_id"`
	CategoryName string                `json:"category_name"`
	Amount       float64               `json:"amount"`
	Note         string                `json:"note"`
	Frequency    string                `json:"frequency"`
	DayOfWeek    int                   `json:"day_of_week"`
	DayOfMonth   int                   `json:"day_of_month"`
	NextRunDate  string                `json:"next_run_date"`
	Active       bool                  `json:"active"`
}

type CreateRecurringRequest struct {
	Type       model.TransactionType `json:"type" binding:"required,oneof=1 2"`
	CategoryID uuid.UUID             `json:"category_id" binding:"required,gt=0"`
	Amount     float64               `json:"amount" binding:"required,gt=0"`
	Note       string                `json:"note" binding:"required,min=1,max=500"`
	Frequency  string                `json:"frequency" binding:"required,oneof=weekly monthly"`
	DayOfWeek  int                   `json:"day_of_week" binding:"min=0,max=6"`
	DayOfMonth int                   `json:"day_of_month" binding:"min=0,max=31"`
}

type ToggleRecurringRequest struct {
	Active *bool `json:"active" binding:"required"`
}

type InvoiceItem struct {
	ID            uuid.UUID `json:"id"`
	InvoiceNumber string    `json:"invoice_number"`
	Date          string    `json:"date"`
	Amount        float64   `json:"amount"`
	Note          string    `json:"note"`
	CategoryName  string    `json:"category_name"`
}

type InvoiceListResponse struct {
	Year             int           `json:"year"`
	StartMonth       int           `json:"start_month"`
	EndMonth         int           `json:"end_month"`
	CurrencySymbol   string        `json:"currency_symbol"`
	CurrencyDecimals int           `json:"currency_decimals"`
	Invoices         []InvoiceItem `json:"invoices"`
}

type CheckLotteryRequest struct {
	Year         int      `json:"year"`
	StartMonth   int      `json:"start_month"`
	SpecialPrize string   `json:"special_prize"`
	GrandPrize   string   `json:"grand_prize"`
	FirstPrizes  []string `json:"first_prizes"`
}

type InvoicePrizeResult struct {
	ID            uuid.UUID `json:"id"`
	InvoiceNumber string    `json:"invoice_number"`
	Date          string    `json:"date"`
	Amount        float64   `json:"amount"`
	Note          string    `json:"note"`
	PrizeTier     string    `json:"prize_tier"`
	PrizeAmount   float64   `json:"prize_amount"`
}

type CheckLotteryResponse struct {
	Year         int                  `json:"year"`
	StartMonth   int                  `json:"start_month"`
	EndMonth     int                  `json:"end_month"`
	TotalChecked int                  `json:"total_checked"`
	TotalPrize   float64              `json:"total_prize"`
	Winners      []InvoicePrizeResult `json:"winners"`
	Results      []InvoicePrizeResult `json:"results"`
}

type InvoiceDrawDTO struct {
	Year         int        `json:"year"`
	StartMonth   int        `json:"start_month"`
	EndMonth     int        `json:"end_month"`
	SpecialPrize string     `json:"special_prize"`
	GrandPrize   string     `json:"grand_prize"`
	FirstPrizes  []string   `json:"first_prizes"`
	PublishedAt  *time.Time `json:"published_at"`
}

type InvoiceDrawResponse struct {
	Draw *InvoiceDrawDTO `json:"draw"`
}

type ImportInvoicesResponse struct {
	Imported          int `json:"imported"`
	SkippedDuplicates int `json:"skipped_duplicates"`
	SkippedInvalid    int `json:"skipped_invalid"`
	TotalRows         int `json:"total_rows"`
}

type MerchantRuleItem struct {
	ID             uuid.UUID `json:"id"`
	MerchantKey    string    `json:"merchant_key"`
	DisplayPattern string    `json:"display_pattern"`
	CategoryID     uuid.UUID `json:"category_id"`
	CategoryName   string    `json:"category_name"`
	HitCount       int       `json:"hit_count"`
	UpdatedAt      string    `json:"updated_at"`
}

type UpsertMerchantRuleRequest struct {
	Pattern    string    `json:"pattern" binding:"required,min=2,max=128"`
	CategoryID uuid.UUID `json:"category_id" binding:"required,gt=0"`
}

type DebtPaymentItem struct {
	ID     uuid.UUID `json:"id"`
	Amount float64   `json:"amount"`
	Date   string    `json:"date"`
	Note   string    `json:"note"`
	// CountedAsExpense is true for a payment that was also recorded as an expense.
	CountedAsExpense bool `json:"counted_as_expense"`
}

type UndoDebtPaymentResponse struct {
	Debt DebtItem `json:"debt"`
	// ExpenseTrashed is true when the expense recorded with the payment moved to Trash. It is
	// false for payments made before that link was stored; their expense stays.
	ExpenseTrashed bool `json:"expense_trashed"`
}

type DebtItem struct {
	ID           uuid.UUID         `json:"id"`
	Direction    string            `json:"direction"`
	Counterparty string            `json:"counterparty"`
	Amount       float64           `json:"amount"`
	PaidAmount   float64           `json:"paid_amount"`
	Remaining    float64           `json:"remaining"`
	Date         string            `json:"date"`
	DueDate      string            `json:"due_date,omitempty"`
	Note         string            `json:"note"`
	Status       string            `json:"status"`
	Payments     []DebtPaymentItem `json:"payments"`
	// TransactionID is the expense this IOU was split from, if any.
	TransactionID *uuid.UUID `json:"transaction_id"`
}

type DebtPersonSummary struct {
	Counterparty string  `json:"counterparty"`
	LentOpen     float64 `json:"lent_open"`
	BorrowedOpen float64 `json:"borrowed_open"`
	Net          float64 `json:"net"`
	OpenCount    int     `json:"open_count"`
}

type DebtListResponse struct {
	CurrencySymbol   string              `json:"currency_symbol"`
	CurrencyDecimals int                 `json:"currency_decimals"`
	TotalOwedToYou   float64             `json:"total_owed_to_you"`
	TotalYouOwe      float64             `json:"total_you_owe"`
	NetBalance       float64             `json:"net_balance"`
	OpenCount        int                 `json:"open_count"`
	People           []DebtPersonSummary `json:"people"`
	Debts            []DebtItem          `json:"debts"`
}

type CreateDebtRequest struct {
	Direction    string  `json:"direction" binding:"required,oneof=lent borrowed"`
	Counterparty string  `json:"counterparty" binding:"required,min=1,max=128"`
	Amount       float64 `json:"amount" binding:"required,gt=0"`
	Date         string  `json:"date"`
	DueDate      string  `json:"due_date"`
	Note         string  `json:"note" binding:"max=500"`
}

// UpdateDebtRequest replaces the editable fields of an IOU. Amount must not drop below what was already paid.
type UpdateDebtRequest struct {
	Direction    string  `json:"direction" binding:"required,oneof=lent borrowed"`
	Counterparty string  `json:"counterparty" binding:"required,min=1,max=128"`
	Amount       float64 `json:"amount" binding:"required,gt=0"`
	Date         string  `json:"date"`
	DueDate      string  `json:"due_date"`
	Note         string  `json:"note" binding:"max=500"`
}

// SplitPerson is someone who shares a bill. Without an amount they get an equal share of what is
// left after the set amounts.
type SplitPerson struct {
	Name   string   `json:"name" binding:"required,max=128"`
	Amount *float64 `json:"amount" binding:"omitempty,gt=0"`
}

// SplitBillRequest splits a bill the user paid. The user always shares what is left equally with
// the people who have no amount.
type SplitBillRequest struct {
	Total      float64       `json:"total" binding:"required,gt=0"`
	People     []SplitPerson `json:"people" binding:"required,min=1,max=20,dive"`
	CategoryID *uuid.UUID    `json:"category_id"`
	Date       string        `json:"date"`
	Note       string        `json:"note" binding:"max=500"`
	// GuessedCategory is true when the app picked CategoryID, so the expense can still show up
	// for review. Set by the LINE bot only.
	GuessedCategory bool `json:"-"`
}

// SplitTransactionRequest splits a saved expense. Its amount, date, category and note stay the bill's.
type SplitTransactionRequest struct {
	People []SplitPerson `json:"people" binding:"required,min=1,max=20,dive"`
}

// SplitDebtsRequest asks for the IOUs that were split from some transactions.
type SplitDebtsRequest struct {
	TransactionIDs []uuid.UUID `json:"transaction_ids" binding:"required,min=1,max=200,dive,gt=0"`
}

type SplitDebtsResponse struct {
	Debts []DebtItem `json:"debts"`
}

// SplitBillResponse is the saved split: the user's share as an expense, the rest as IOUs.
type SplitBillResponse struct {
	TransactionID uuid.UUID  `json:"transaction_id"`
	Total         float64    `json:"total"`
	YourShare     float64    `json:"your_share"`
	Debts         []DebtItem `json:"debts"`
	// Expense is for the LINE bot, which shows its category and checks the budgets.
	Expense *model.Transaction `json:"-"`
}

type RecordDebtPaymentRequest struct {
	Amount    float64 `json:"amount"`
	SettleAll bool    `json:"settle_all"`
	Date      string  `json:"date"`
	Note      string  `json:"note" binding:"max=500"`
}

type NoteItem struct {
	ID         string   `json:"id"`
	Body       string   `json:"body"`
	Tags       []string `json:"tags"`
	Pinned     bool     `json:"pinned"`
	ArchivedAt *string  `json:"archived_at"`
	DeletedAt  *string  `json:"deleted_at"`
	PurgeAt    *string  `json:"purge_at"`
	Source     string   `json:"source"`
	CreatedAt  string   `json:"created_at"`
	UpdatedAt  string   `json:"updated_at"`
}

type NoteListResponse struct {
	Notes      []NoteItem `json:"notes"`
	NextCursor *string    `json:"next_cursor"`
}

type CreateNoteRequest struct {
	Body string   `json:"body"`
	Tags []string `json:"tags"`
}

// UpdateNoteRequest uses pointers so a missing field is told apart from an empty one.
type UpdateNoteRequest struct {
	Body   *string   `json:"body"`
	Tags   *[]string `json:"tags"`
	Pinned *bool     `json:"pinned"`
}

type CreateAPITokenRequest struct {
	Name string `json:"name" binding:"required"`
	// ExpiresInDays is one of service.APITokenLifetimes.
	ExpiresInDays int `json:"expires_in_days" binding:"required"`
}

type APITokenItem struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

// CreatedAPITokenResponse is the only answer that ever contains the token.
type CreatedAPITokenResponse struct {
	APITokenItem
	Token string `json:"token"`
}

// OAuthConnectRequest is what an assistant asks for when someone connects it by sign-in. The
// names are those of the OAuth standard; the web app passes them on unchanged.
type OAuthConnectRequest struct {
	ResponseType        string `json:"response_type"`
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	State               string `json:"state"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	Resource            string `json:"resource"`
}

type OAuthDecisionRequest struct {
	OAuthConnectRequest
	Allow bool `json:"allow"`
}

// OAuthPreviewResponse tells people who is asking.
type OAuthPreviewResponse struct {
	Name string `json:"name"`
	// Local means an app on the user's own computer, whose name cannot be checked.
	Local bool `json:"local"`
}

type OAuthDecisionResponse struct {
	RedirectURL string `json:"redirect_url"`
}

type OAuthRegisterRequest struct {
	ClientName   string   `json:"client_name"`
	RedirectURIs []string `json:"redirect_uris"`
}

type OAuthRegisterResponse struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name,omitempty"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	Scope                   string   `json:"scope"`
}

type OAuthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}
