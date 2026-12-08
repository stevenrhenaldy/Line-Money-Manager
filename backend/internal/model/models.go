package model

import (
	"encoding/json"
	"time"

	"gorm.io/datatypes"
)

type TransactionType int16

const (
	TypeIncome  TransactionType = 1
	TypeExpense TransactionType = 2
)

func (t TransactionType) Label() string {
	if t == TypeIncome {
		return "Income"
	}
	return "Expense"
}

const (
	OnboardingLanguage  int16 = 0
	OnboardingCurrency  int16 = 1
	OnboardingCompleted int16 = 2
	OnboardingTimezone  int16 = 3
)

const (
	StepSelectDate     int16 = 0
	StepSelectCategory int16 = 1
	StepEnterAmount    int16 = 2
	StepEnterNote      int16 = 3
	StepCompleteGuided int16 = 5
	StepCompleteQuick  int16 = 6
)

const (
	FrequencyWeekly  = "weekly"
	FrequencyMonthly = "monthly"
)

type Language struct {
	ID        uint64    `gorm:"primaryKey" json:"id"`
	Code      string    `gorm:"size:16;uniqueIndex;not null" json:"code"`
	Name      string    `gorm:"size:64;not null" json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Currency struct {
	ID        uint64    `gorm:"primaryKey" json:"id"`
	Code      string    `gorm:"size:16;uniqueIndex;not null" json:"code"`
	Name      string    `gorm:"size:64;not null" json:"name"`
	Symbol    string    `gorm:"size:16;not null" json:"symbol"`
	Decimals  int16     `gorm:"type:smallint;not null;default:2" json:"decimals"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Category struct {
	ID        uint64          `gorm:"primaryKey" json:"id"`
	UserID    *uint64         `gorm:"index" json:"user_id,omitempty"`
	Type      TransactionType `gorm:"type:smallint;not null;index" json:"type"`
	Name      string          `gorm:"size:64;not null" json:"name"`
	Aliases   datatypes.JSON  `gorm:"type:jsonb;default:'[]'" json:"aliases"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type User struct {
	ID             uint64    `gorm:"primaryKey" json:"id"`
	LineUserID     string    `gorm:"size:64;uniqueIndex;not null" json:"line_user_id"`
	DisplayName    string    `gorm:"size:128;not null;default:''" json:"display_name"`
	PictureURL     string    `gorm:"type:text;not null;default:''" json:"picture_url"`
	LanguageID     *uint64   `json:"language_id"`
	Language       *Language `gorm:"foreignKey:LanguageID" json:"language,omitempty"`
	CurrencyID     *uint64   `json:"currency_id"`
	Currency       *Currency `gorm:"foreignKey:CurrencyID" json:"currency,omitempty"`
	Timezone       string    `gorm:"size:64;not null;default:'UTC'" json:"timezone"`
	CarrierCode    string    `gorm:"size:16;not null;default:''" json:"carrier_code"`
	OnboardingStep int16     `gorm:"type:smallint;not null;default:0" json:"onboarding_step"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (u *User) CurrencySymbol() string {
	if u != nil && u.Currency != nil && u.Currency.Symbol != "" {
		return u.Currency.Symbol
	}
	return "$"
}

func (u *User) CurrencyCode() string {
	if u != nil && u.Currency != nil && u.Currency.Code != "" {
		return u.Currency.Code
	}
	return "USD"
}

func (u *User) CurrencyDecimals() int {
	if u != nil && u.Currency != nil {
		return int(u.Currency.Decimals)
	}
	return 2
}

func (u *User) LanguageCode() string {
	if u != nil && u.Language != nil && u.Language.Code != "" {
		return u.Language.Code
	}
	return "en"
}

func (u *User) Location() *time.Location {
	if u != nil && u.Timezone != "" {
		if loc, err := time.LoadLocation(u.Timezone); err == nil {
			return loc
		}
	}
	return time.UTC
}

func (u *User) Now() time.Time {
	return time.Now().In(u.Location())
}

type Transaction struct {
	ID            uint64          `gorm:"primaryKey" json:"id"`
	UserID        uint64          `gorm:"not null;index" json:"user_id"`
	User          *User           `gorm:"foreignKey:UserID" json:"-"`
	Type          TransactionType `gorm:"type:smallint;not null" json:"type"`
	CategoryID    *uint64         `json:"category_id"`
	Category      *Category       `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	Amount        float64         `gorm:"type:numeric(14,2);not null;default:0" json:"amount"`
	Date          *time.Time      `gorm:"type:date" json:"date"`
	Note          string          `gorm:"type:text;not null;default:''" json:"note"`
	Tags          datatypes.JSON  `gorm:"type:jsonb;not null;default:'[]'" json:"tags"`
	InvoiceNumber *string         `gorm:"size:16" json:"invoice_number,omitempty"`
	Step          int16           `gorm:"type:smallint;not null;default:0" json:"step"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

func (t *Transaction) TagList() []string {
	if t == nil || len(t.Tags) == 0 {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal(t.Tags, &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

type Budget struct {
	ID         uint64    `gorm:"primaryKey" json:"id"`
	UserID     uint64    `gorm:"not null;index" json:"user_id"`
	CategoryID *uint64   `json:"category_id"`
	Category   *Category `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	Amount     float64   `gorm:"type:numeric(14,2);not null" json:"amount"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type RecurringTransaction struct {
	ID          uint64          `gorm:"primaryKey" json:"id"`
	UserID      uint64          `gorm:"not null;index" json:"user_id"`
	User        *User           `gorm:"foreignKey:UserID" json:"-"`
	Type        TransactionType `gorm:"type:smallint;not null" json:"type"`
	CategoryID  uint64          `gorm:"not null" json:"category_id"`
	Category    *Category       `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	Amount      float64         `gorm:"type:numeric(14,2);not null" json:"amount"`
	Note        string          `gorm:"type:text;not null;default:''" json:"note"`
	Frequency   string          `gorm:"size:16;not null" json:"frequency"`
	DayOfWeek   int16           `gorm:"type:smallint;not null;default:0" json:"day_of_week"`
	DayOfMonth  int16           `gorm:"type:smallint;not null;default:1" json:"day_of_month"`
	NextRunDate time.Time       `gorm:"type:date;not null" json:"next_run_date"`
	Active      bool            `gorm:"not null;default:true" json:"active"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type InvoiceDraw struct {
	ID           uint64         `gorm:"primaryKey" json:"id"`
	Year         int            `gorm:"not null;uniqueIndex:idx_invoice_draws_year_month" json:"year"`
	StartMonth   int16          `gorm:"type:smallint;not null;uniqueIndex:idx_invoice_draws_year_month" json:"start_month"`
	SpecialPrize string         `gorm:"size:8;not null;default:''" json:"special_prize"`
	GrandPrize   string         `gorm:"size:8;not null;default:''" json:"grand_prize"`
	FirstPrizes  datatypes.JSON `gorm:"type:jsonb;default:'[]'" json:"first_prizes"`
	PublishedAt  *time.Time     `json:"published_at"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

type MerchantCategoryRule struct {
	ID             uint64    `gorm:"primaryKey" json:"id"`
	UserID         uint64    `gorm:"not null;index" json:"user_id"`
	MerchantKey    string    `gorm:"size:128;not null" json:"merchant_key"`
	DisplayPattern string    `gorm:"size:128;not null" json:"display_pattern"`
	CategoryID     uint64    `gorm:"not null" json:"category_id"`
	Category       *Category `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	HitCount       int       `gorm:"not null;default:1" json:"hit_count"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

const (
	DebtDirectionLent     = "lent"
	DebtDirectionBorrowed = "borrowed"

	DebtStatusOpen    = "open"
	DebtStatusPartial = "partial"
	DebtStatusSettled = "settled"
)

// DebtStatusFor derives an IOU status from its (2-decimal rounded) amount and paid amount.
func DebtStatusFor(amount, paid float64) string {
	switch {
	case amount-paid <= 0.0001:
		return DebtStatusSettled
	case paid > 0:
		return DebtStatusPartial
	default:
		return DebtStatusOpen
	}
}

type Debt struct {
	ID              uint64        `gorm:"primaryKey" json:"id"`
	UserID          uint64        `gorm:"not null;index" json:"user_id"`
	Direction       string        `gorm:"size:16;not null" json:"direction"`
	Counterparty    string        `gorm:"size:128;not null" json:"counterparty"`
	CounterpartyKey string        `gorm:"size:128;not null" json:"counterparty_key"`
	Amount          float64       `gorm:"type:numeric(14,2);not null" json:"amount"`
	PaidAmount      float64       `gorm:"type:numeric(14,2);not null;default:0" json:"paid_amount"`
	Date            time.Time     `gorm:"type:date;not null" json:"date"`
	DueDate         *time.Time    `gorm:"type:date" json:"due_date"`
	Note            string        `gorm:"type:text;not null;default:''" json:"note"`
	Status          string        `gorm:"size:16;not null;default:'open'" json:"status"`
	Payments        []DebtPayment `gorm:"foreignKey:DebtID" json:"payments,omitempty"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
}

type DebtPayment struct {
	ID        uint64    `gorm:"primaryKey" json:"id"`
	DebtID    uint64    `gorm:"not null;index" json:"debt_id"`
	UserID    uint64    `gorm:"not null;index" json:"user_id"`
	Amount    float64   `gorm:"type:numeric(14,2);not null" json:"amount"`
	Date      time.Time `gorm:"type:date;not null" json:"date"`
	Note      string    `gorm:"type:text;not null;default:''" json:"note"`
	CreatedAt time.Time `json:"created_at"`
}
