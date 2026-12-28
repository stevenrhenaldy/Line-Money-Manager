package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/idgen"
	"gorm.io/datatypes"
	"gorm.io/gorm"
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

// Chat menu choices for LINE. Auto follows the web app theme.
const (
	ChatMenuAuto  = "auto"
	ChatMenuLight = "light"
	ChatMenuDark  = "dark"
)

type Language struct {
	ID        uuid.UUID `gorm:"primaryKey" json:"id"`
	Code      string    `gorm:"size:16;uniqueIndex;not null" json:"code"`
	Name      string    `gorm:"size:64;not null" json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Currency struct {
	ID     uuid.UUID `gorm:"primaryKey" json:"id"`
	Code   string    `gorm:"size:16;uniqueIndex;not null" json:"code"`
	Name   string    `gorm:"size:64;not null" json:"name"`
	Symbol string    `gorm:"size:16;not null" json:"symbol"`
	// Decimals has no GORM default on purpose: with one, GORM leaves a zero value out of
	// inserts, so the seeder's upsert would reset whole-unit currencies (TWD, IDR, ...)
	// to the column default of 2. The column default lives in migration 002.
	Decimals  int16     `gorm:"type:smallint;not null" json:"decimals"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Category struct {
	ID        uuid.UUID       `gorm:"primaryKey" json:"id"`
	UserID    *uuid.UUID      `gorm:"index" json:"user_id,omitempty"`
	Type      TransactionType `gorm:"type:smallint;not null;index" json:"type"`
	Name      string          `gorm:"size:64;not null" json:"name"`
	Aliases   datatypes.JSON  `gorm:"type:jsonb;default:'[]'" json:"aliases"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// Ledger is a separate book with its own currency. Amounts are never converted
// between ledgers; every user always has one active ledger.
type Ledger struct {
	ID     uuid.UUID `gorm:"primaryKey" json:"id"`
	UserID uuid.UUID `gorm:"not null;index" json:"user_id"`
	// Name is empty for the default ledger; see DisplayName.
	Name       string     `gorm:"size:64;not null;default:''" json:"name"`
	CurrencyID *uuid.UUID `json:"currency_id"`
	Currency   *Currency  `gorm:"foreignKey:CurrencyID" json:"currency,omitempty"`
	Archived   bool       `gorm:"not null;default:false" json:"archived"`
	// HideCents shows this ledger's amounts in whole units even if its currency has cents.
	HideCents bool      `gorm:"not null" json:"hide_cents"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ShownDecimals is how many decimal places the ledger's amounts are shown and entered
// with: none when cents are hidden, else its currency's (2 when it has no currency yet).
func (l *Ledger) ShownDecimals() int {
	if l == nil {
		return 2
	}
	if l.HideCents {
		return 0
	}
	if l.Currency != nil {
		return int(l.Currency.Decimals)
	}
	return 2
}

// DisplayName is the ledger's name, or its currency code when it has none.
// It returns "" when neither is set; callers supply a localized fallback.
func (l *Ledger) DisplayName() string {
	if l == nil {
		return ""
	}
	if l.Name != "" {
		return l.Name
	}
	if l.Currency != nil {
		return l.Currency.Code
	}
	return ""
}

type User struct {
	ID          uuid.UUID  `gorm:"primaryKey" json:"id"`
	LineUserID  string     `gorm:"size:64;uniqueIndex;not null" json:"line_user_id"`
	DisplayName string     `gorm:"size:128;not null;default:''" json:"display_name"`
	PictureURL  string     `gorm:"type:text;not null;default:''" json:"picture_url"`
	LanguageID  *uuid.UUID `json:"language_id"`
	Language    *Language  `gorm:"foreignKey:LanguageID" json:"language,omitempty"`
	// CurrencyID is the currency picked at onboarding, used for new ledgers.
	// Amounts are shown in the active ledger's currency (see CurrencySymbol).
	CurrencyID *uuid.UUID `json:"currency_id"`
	Currency   *Currency  `gorm:"foreignKey:CurrencyID" json:"currency,omitempty"`
	// ActiveLedgerID is the ledger the web app shows and saves to.
	ActiveLedgerID *uuid.UUID `json:"active_ledger_id"`
	ActiveLedger   *Ledger    `gorm:"foreignKey:ActiveLedgerID" json:"active_ledger,omitempty"`
	// LineLedgerID is the ledger LINE chat saves to, chosen separately so browsing
	// another ledger in the app does not move where quick prompts go. NULL follows
	// the active ledger.
	LineLedgerID *uuid.UUID `json:"line_ledger_id"`
	LineLedger   *Ledger    `gorm:"foreignKey:LineLedgerID" json:"line_ledger,omitempty"`
	Timezone     string     `gorm:"size:64;not null;default:'UTC'" json:"timezone"`
	CarrierCode  string     `gorm:"size:16;not null;default:''" json:"carrier_code"`
	// Email is where exports are sent. Only a verified address is ever stored; "" means none.
	Email          string `gorm:"size:254;not null;default:''" json:"email"`
	OnboardingStep int16  `gorm:"type:smallint;not null;default:0" json:"onboarding_step"`
	// ChatMenuTheme is the LINE chat menu the user picked: auto (follow the web app), light or dark.
	ChatMenuTheme string `gorm:"size:8;not null;default:'auto'" json:"chat_menu_theme"`
	// ChatMenuAppTheme is the web app theme last reported (light or dark), used when ChatMenuTheme is auto.
	ChatMenuAppTheme string `gorm:"size:8;not null;default:''" json:"-"`
	// RichMenuID is the rich menu last linked to the user in LINE, to skip relinking the same menu.
	RichMenuID string `gorm:"size:64;not null;default:''" json:"-"`
	// KeepReceiptPhotos keeps the photo of a scanned receipt with its transaction.
	KeepReceiptPhotos bool      `gorm:"not null;default:true" json:"keep_receipt_photos"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// LedgerID returns the active ledger's ID, or uuid.Nil if the user has none yet.
func (u *User) LedgerID() uuid.UUID {
	if u != nil && u.ActiveLedgerID != nil {
		return *u.ActiveLedgerID
	}
	return uuid.Nil
}

// LineLedgerIDOrActive returns the ledger LINE chat saves to: the LINE ledger if set,
// else the active ledger.
func (u *User) LineLedgerIDOrActive() uuid.UUID {
	if u != nil && u.LineLedgerID != nil {
		return *u.LineLedgerID
	}
	return u.LedgerID()
}

// ForLine returns a copy of the user whose active ledger is the LINE ledger, so code
// serving LINE chat reads and writes that ledger and shows its currency. It returns the
// user itself when no separate LINE ledger is loaded.
func (u *User) ForLine() *User {
	if u == nil || u.LineLedgerID == nil || u.LineLedger == nil {
		return u
	}
	c := *u
	c.ActiveLedgerID = u.LineLedgerID
	c.ActiveLedger = u.LineLedger
	return &c
}

// activeCurrency is the active ledger's currency, falling back to the onboarding currency.
func (u *User) activeCurrency() *Currency {
	if u == nil {
		return nil
	}
	if u.ActiveLedger != nil && u.ActiveLedger.Currency != nil {
		return u.ActiveLedger.Currency
	}
	return u.Currency
}

func (u *User) CurrencySymbol() string {
	if c := u.activeCurrency(); c != nil && c.Symbol != "" {
		return c.Symbol
	}
	return "$"
}

func (u *User) CurrencyCode() string {
	if c := u.activeCurrency(); c != nil && c.Code != "" {
		return c.Code
	}
	return "USD"
}

func (u *User) CurrencyDecimals() int {
	if u != nil && u.ActiveLedger != nil && u.ActiveLedger.HideCents {
		return 0
	}
	if c := u.activeCurrency(); c != nil {
		return int(c.Decimals)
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
	ID            uuid.UUID       `gorm:"primaryKey" json:"id"`
	UserID        uuid.UUID       `gorm:"not null;index" json:"user_id"`
	User          *User           `gorm:"foreignKey:UserID" json:"-"`
	LedgerID      uuid.UUID       `gorm:"not null" json:"ledger_id"`
	Type          TransactionType `gorm:"type:smallint;not null" json:"type"`
	CategoryID    *uuid.UUID      `json:"category_id"`
	Category      *Category       `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	Amount        float64         `gorm:"type:numeric(14,2);not null;default:0" json:"amount"`
	Date          *time.Time      `gorm:"type:date" json:"date"`
	Note          string          `gorm:"type:text;not null;default:''" json:"note"`
	Tags          datatypes.JSON  `gorm:"type:jsonb;not null;default:'[]'" json:"tags"`
	InvoiceNumber *string         `gorm:"size:16" json:"invoice_number,omitempty"`
	// Reviewed is true when the user chose the category, false when the app guessed it.
	Reviewed  bool      `gorm:"not null;default:false" json:"-"`
	Step      int16     `gorm:"type:smallint;not null;default:0" json:"step"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// DeletedAt is set while the transaction is in Trash (GORM soft delete, so default queries skip it).
	DeletedAt gorm.DeletedAt `json:"-"`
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

// TransactionPhoto is a photo kept with a transaction. The image is a file; see photostore.
type TransactionPhoto struct {
	ID            uuid.UUID `gorm:"primaryKey"`
	UserID        uuid.UUID `gorm:"not null;index"`
	TransactionID uuid.UUID `gorm:"not null;index"`
	SizeBytes     int       `gorm:"not null"`
	Width         int       `gorm:"not null"`
	Height        int       `gorm:"not null"`
	CreatedAt     time.Time
}

// APIToken lets an AI assistant read its owner's data through /mcp. The token itself is not kept.
type APIToken struct {
	ID         uuid.UUID `gorm:"primaryKey"`
	UserID     uuid.UUID `gorm:"not null;index"`
	Name       string    `gorm:"size:50;not null"`
	TokenHash  string    `gorm:"size:64;not null;uniqueIndex"`
	CreatedAt  time.Time
	ExpiresAt  time.Time `gorm:"not null"`
	LastUsedAt *time.Time

	// The rest is only set for an assistant that connected by sign-in (OAuth). Its TokenHash
	// stops working at AccessExpiresAt and is renewed until ExpiresAt.
	ClientHash          *string `gorm:"size:64"`
	AccessExpiresAt     *time.Time
	RefreshHash         *string `gorm:"size:64;uniqueIndex"`
	PreviousRefreshHash *string `gorm:"size:64;index"`
	RefreshedAt         *time.Time
}

// OAuthCode is the one-time code an assistant gets after its user allowed it to connect.
type OAuthCode struct {
	CodeHash      string    `gorm:"primaryKey;size:64"`
	UserID        uuid.UUID `gorm:"not null;index"`
	ClientHash    string    `gorm:"size:64;not null"`
	ClientName    string    `gorm:"size:50;not null"`
	RedirectURI   string    `gorm:"not null"`
	CodeChallenge string    `gorm:"size:43;not null"`
	ExpiresAt     time.Time `gorm:"not null;index"`
}

func (OAuthCode) TableName() string { return "oauth_codes" }

type Budget struct {
	ID         uuid.UUID  `gorm:"primaryKey" json:"id"`
	UserID     uuid.UUID  `gorm:"not null;index" json:"user_id"`
	LedgerID   uuid.UUID  `gorm:"not null" json:"ledger_id"`
	CategoryID *uuid.UUID `json:"category_id"`
	Category   *Category  `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	Amount     float64    `gorm:"type:numeric(14,2);not null" json:"amount"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type RecurringTransaction struct {
	ID          uuid.UUID       `gorm:"primaryKey" json:"id"`
	UserID      uuid.UUID       `gorm:"not null;index" json:"user_id"`
	User        *User           `gorm:"foreignKey:UserID" json:"-"`
	LedgerID    uuid.UUID       `gorm:"not null" json:"ledger_id"`
	Type        TransactionType `gorm:"type:smallint;not null" json:"type"`
	CategoryID  uuid.UUID       `gorm:"not null" json:"category_id"`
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
	ID           uuid.UUID      `gorm:"primaryKey" json:"id"`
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
	ID             uuid.UUID `gorm:"primaryKey" json:"id"`
	UserID         uuid.UUID `gorm:"not null;index" json:"user_id"`
	MerchantKey    string    `gorm:"size:128;not null" json:"merchant_key"`
	DisplayPattern string    `gorm:"size:128;not null" json:"display_pattern"`
	CategoryID     uuid.UUID `gorm:"not null" json:"category_id"`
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
	ID              uuid.UUID  `gorm:"primaryKey" json:"id"`
	UserID          uuid.UUID  `gorm:"not null;index" json:"user_id"`
	LedgerID        uuid.UUID  `gorm:"not null" json:"ledger_id"`
	Direction       string     `gorm:"size:16;not null" json:"direction"`
	Counterparty    string     `gorm:"size:128;not null" json:"counterparty"`
	CounterpartyKey string     `gorm:"size:128;not null" json:"counterparty_key"`
	Amount          float64    `gorm:"type:numeric(14,2);not null" json:"amount"`
	PaidAmount      float64    `gorm:"type:numeric(14,2);not null;default:0" json:"paid_amount"`
	Date            time.Time  `gorm:"type:date;not null" json:"date"`
	DueDate         *time.Time `gorm:"type:date" json:"due_date"`
	Note            string     `gorm:"type:text;not null;default:''" json:"note"`
	Status          string     `gorm:"size:16;not null;default:'open'" json:"status"`
	// SplitTransactionID is the expense this IOU was split from, if any.
	SplitTransactionID *uuid.UUID    `json:"-"`
	Payments           []DebtPayment `gorm:"foreignKey:DebtID" json:"payments,omitempty"`
	CreatedAt          time.Time     `json:"created_at"`
	UpdatedAt          time.Time     `json:"updated_at"`
	// DeletedAt is set while the IOU is in Trash together with the expense it was split from.
	DeletedAt gorm.DeletedAt `json:"-"`
}

type DebtPayment struct {
	ID     uuid.UUID `gorm:"primaryKey" json:"id"`
	DebtID uuid.UUID `gorm:"not null;index" json:"debt_id"`
	UserID uuid.UUID `gorm:"not null;index" json:"user_id"`
	Amount float64   `gorm:"type:numeric(14,2);not null" json:"amount"`
	Date   time.Time `gorm:"type:date;not null" json:"date"`
	Note   string    `gorm:"type:text;not null;default:''" json:"note"`
	// ExpenseID is the expense recorded with this payment by "Count as expense", if any.
	ExpenseID *uuid.UUID `json:"-"`
	CreatedAt time.Time  `json:"created_at"`
}

const (
	NoteSourceWeb  = "web"
	NoteSourceChat = "chat"

	NoteViewActive   = "active"
	NoteViewArchived = "archived"
	NoteViewTrash    = "trash"
)

// Note is a short personal note. Archived notes have ArchivedAt set; notes in
// Trash have DeletedAt set (GORM soft delete, so default queries skip them).
type Note struct {
	ID         uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	UserID     uuid.UUID      `gorm:"not null" json:"user_id"`
	Body       string         `gorm:"type:text;not null" json:"body"`
	Tags       datatypes.JSON `gorm:"type:jsonb;not null;default:'[]'" json:"tags"`
	Pinned     bool           `gorm:"not null;default:false" json:"pinned"`
	ArchivedAt *time.Time     `json:"archived_at"`
	DeletedAt  gorm.DeletedAt `json:"deleted_at"`
	Source     string         `gorm:"size:8;not null;default:'web'" json:"source"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

func (n *Note) TagList() []string {
	if n == nil || len(n.Tags) == 0 {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal(n.Tags, &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

// ensureID gives a new row a UUIDv7 when the caller did not set one.
func ensureID(id *uuid.UUID) error {
	if *id == uuid.Nil {
		*id = idgen.New()
	}
	return nil
}

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *Language) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *Currency) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *Category) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *APIToken) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *User) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *Ledger) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *Transaction) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *Budget) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *RecurringTransaction) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *InvoiceDraw) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *MerchantCategoryRule) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *Debt) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *DebtPayment) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *Note) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }

// BeforeCreate assigns the UUIDv7 primary key when the caller did not set one.
func (m *TransactionPhoto) BeforeCreate(_ *gorm.DB) error { return ensureID(&m.ID) }
