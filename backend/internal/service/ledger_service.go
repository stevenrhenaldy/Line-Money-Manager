package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"strings"
	"unicode/utf8"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"gorm.io/gorm"
)

// MaxLedgersPerUser bounds how many ledgers (archived ones included) one user can have.
const MaxLedgersPerUser = 20

const maxLedgerNameRunes = 64

var (
	ErrInvalidLedgerName         = errors.New("ledger name must be at most 64 characters")
	ErrInvalidLedgerCurrency     = errors.New("invalid currency_id")
	ErrLedgerLimitReached        = errors.New("ledger limit reached")
	ErrLedgerArchived            = errors.New("archived ledgers cannot be made active")
	ErrCannotArchiveActiveLedger = errors.New("the active ledger cannot be archived")
	ErrCannotArchiveLineLedger   = errors.New("the ledger LINE chat saves to cannot be archived")
)

type ledgerStore interface {
	ListByUser(ctx context.Context, userID uuid.UUID) ([]model.Ledger, error)
	FindOwned(ctx context.Context, userID, ledgerID uuid.UUID) (*model.Ledger, error)
	CountByUser(ctx context.Context, userID uuid.UUID) (int64, error)
	Create(ctx context.Context, ledger *model.Ledger) error
	UpdateOwned(ctx context.Context, userID, ledgerID uuid.UUID, u repository.LedgerUpdate) (*model.Ledger, error)
}

type ledgerUserStore interface {
	FindByID(ctx context.Context, id uuid.UUID) (*model.User, error)
	SetActiveLedger(ctx context.Context, userID, ledgerID uuid.UUID) error
	SetLineLedger(ctx context.Context, userID, ledgerID uuid.UUID) error
	Invalidate(ctx context.Context, userID uuid.UUID)
}

type ledgerCurrencyFinder interface {
	FindCurrencyByID(ctx context.Context, id uuid.UUID) (*model.Currency, error)
}

// LedgerService manages a user's ledgers: separate books, each in its own currency.
// Amounts are never converted between ledgers. The user has two current ledgers: the
// active one the web app shows, and the one LINE chat saves to, so a trip ledger can
// take quick prompts while the app browses another.
type LedgerService struct {
	ledgers    ledgerStore
	users      ledgerUserStore
	currencies ledgerCurrencyFinder
}

func NewLedgerService(
	ledgers *repository.LedgerRepository,
	users *repository.UserRepository,
	refs *repository.ReferenceRepository,
) *LedgerService {
	return newLedgerServiceWithDeps(ledgers, users, refs)
}

func newLedgerServiceWithDeps(ledgers ledgerStore, users ledgerUserStore, currencies ledgerCurrencyFinder) *LedgerService {
	return &LedgerService{ledgers: ledgers, users: users, currencies: currencies}
}

func (s *LedgerService) List(ctx context.Context, userID uuid.UUID) (*dto.LedgerListResponse, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	items, err := s.ledgers.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	resp := &dto.LedgerListResponse{Ledgers: make([]dto.LedgerItem, 0, len(items))}
	for i := range items {
		resp.Ledgers = append(resp.Ledgers, toLedgerItem(&items[i], user))
	}
	return resp, nil
}

// Create adds a ledger. It does not switch to it; call Activate for that.
func (s *LedgerService) Create(ctx context.Context, userID uuid.UUID, req dto.CreateLedgerRequest) (*dto.LedgerItem, error) {
	name, err := normalizeLedgerName(req.Name)
	if err != nil {
		return nil, err
	}
	if err := s.checkCurrency(ctx, req.CurrencyID); err != nil {
		return nil, err
	}
	count, err := s.ledgers.CountByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if count >= MaxLedgersPerUser {
		return nil, ErrLedgerLimitReached
	}

	currencyID := req.CurrencyID
	ledger := &model.Ledger{UserID: userID, Name: name, CurrencyID: &currencyID, HideCents: req.HideCents}
	if err := s.ledgers.Create(ctx, ledger); err != nil {
		return nil, err
	}
	created, err := s.ledgers.FindOwned(ctx, userID, ledger.ID)
	if err != nil {
		return nil, err
	}
	item := toLedgerItem(created, nil)
	return &item, nil
}

// Update renames a ledger, changes its currency (a relabel: amounts are not converted)
// or archives it. The active ledger and the LINE ledger cannot be archived.
func (s *LedgerService) Update(ctx context.Context, userID, ledgerID uuid.UUID, req dto.UpdateLedgerRequest) (*dto.LedgerItem, error) {
	name, err := normalizeLedgerName(req.Name)
	if err != nil {
		return nil, err
	}
	if err := s.checkCurrency(ctx, req.CurrencyID); err != nil {
		return nil, err
	}
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	activeID, lineID := user.LedgerID(), user.LineLedgerIDOrActive()
	if req.Archived && ledgerID == activeID {
		return nil, ErrCannotArchiveActiveLedger
	}
	if req.Archived && ledgerID == lineID {
		return nil, ErrCannotArchiveLineLedger
	}

	updated, err := s.ledgers.UpdateOwned(ctx, userID, ledgerID, repository.LedgerUpdate{
		Name:       name,
		CurrencyID: req.CurrencyID,
		Archived:   req.Archived,
		HideCents:  req.HideCents,
	})
	if err != nil {
		return nil, err
	}
	if ledgerID == activeID || ledgerID == lineID {
		// The cached profile carries these ledgers' names and currencies.
		s.users.Invalidate(ctx, userID)
	}
	item := toLedgerItem(updated, user)
	return &item, nil
}

// Activate makes one of the user's unarchived ledgers the one the web app shows and
// saves to. Where LINE chat saves is unchanged.
func (s *LedgerService) Activate(ctx context.Context, userID, ledgerID uuid.UUID) (*dto.LedgerItem, error) {
	return s.setCurrent(ctx, userID, ledgerID, s.users.SetActiveLedger)
}

// SetLineDefault makes one of the user's unarchived ledgers the one LINE chat saves to.
// The ledger the web app shows is unchanged.
func (s *LedgerService) SetLineDefault(ctx context.Context, userID, ledgerID uuid.UUID) (*dto.LedgerItem, error) {
	return s.setCurrent(ctx, userID, ledgerID, s.users.SetLineLedger)
}

func (s *LedgerService) setCurrent(
	ctx context.Context,
	userID, ledgerID uuid.UUID,
	set func(ctx context.Context, userID, ledgerID uuid.UUID) error,
) (*dto.LedgerItem, error) {
	ledger, err := s.ledgers.FindOwned(ctx, userID, ledgerID)
	if err != nil {
		return nil, err
	}
	if ledger.Archived {
		return nil, ErrLedgerArchived
	}
	if err := set(ctx, userID, ledgerID); err != nil {
		return nil, err
	}
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	item := toLedgerItem(ledger, user)
	return &item, nil
}

func (s *LedgerService) checkCurrency(ctx context.Context, currencyID uuid.UUID) error {
	if currencyID == uuid.Nil {
		return ErrInvalidLedgerCurrency
	}
	if _, err := s.currencies.FindCurrencyByID(ctx, currencyID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidLedgerCurrency
		}
		return err
	}
	return nil
}

// normalizeLedgerName trims a name; an empty name is allowed and shows the currency code.
func normalizeLedgerName(raw string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if utf8.RuneCountInString(name) > maxLedgerNameRunes {
		return "", ErrInvalidLedgerName
	}
	return name, nil
}

// toLedgerItem maps a ledger for the API; user (may be nil) marks whether it is the
// active ledger and the LINE ledger.
func toLedgerItem(ledger *model.Ledger, user *model.User) dto.LedgerItem {
	item := dto.LedgerItem{
		ID:          ledger.ID,
		Name:        ledger.Name,
		DisplayName: ledger.DisplayName(),
		CurrencyID:  ledger.CurrencyID,
		Archived:    ledger.Archived,
		HideCents:   ledger.HideCents,
	}
	if user != nil {
		item.Active = ledger.ID == user.LedgerID()
		item.LineDefault = ledger.ID == user.LineLedgerIDOrActive()
	}
	if ledger.Currency != nil {
		item.CurrencyCode = ledger.Currency.Code
		item.CurrencySymbol = ledger.Currency.Symbol
		item.CurrencyDecimals = ledger.ShownDecimals()
	}
	return item
}
