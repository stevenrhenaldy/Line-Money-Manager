package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"sort"
	"strings"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/money"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"github.com/atRestaurant/line-money-manager/backend/internal/textutil"
	"gorm.io/gorm"
)

var (
	ErrInvalidDebtDirection = errors.New("invalid direction, expected lent or borrowed")
	ErrInvalidCounterparty  = errors.New("counterparty is required")
	ErrInvalidPaymentAmount = errors.New("payment amount must be positive")
	ErrInvalidDebtAmount    = errors.New("amount must be positive")
	ErrDebtNotLent          = errors.New("only lent IOUs can be written off as an expense")
	ErrNoOpenDebtForPerson  = errors.New("no open IOU found for that person")
)

type debtRepository interface {
	ListByLedger(ctx context.Context, userID, ledgerID uuid.UUID, status string) ([]model.Debt, error)
	FindByIDAndUser(ctx context.Context, id, userID uuid.UUID) (*model.Debt, error)
	FindOpenByCounterparty(ctx context.Context, userID, ledgerID uuid.UUID, counterpartyKey string) ([]model.Debt, error)
	Create(ctx context.Context, debt *model.Debt) error
	Update(ctx context.Context, userID, debtID uuid.UUID, u repository.DebtUpdate) (*model.Debt, error)
	RecordPayment(ctx context.Context, userID, debtID uuid.UUID, amount float64, settleAll bool, date time.Time, note string) (*model.Debt, float64, error)
	DeleteByIDAndUser(ctx context.Context, id, userID uuid.UUID) (int64, error)
}

type debtTxWriter interface {
	Create(ctx context.Context, tx *model.Transaction) error
}

type DebtService struct {
	repo      debtRepository
	userRepo  userFinder
	txWriter  debtTxWriter
	catLister userCategoryLister
	searchSvc *SearchService
}

func NewDebtService(
	repo *repository.DebtRepository,
	userRepo *repository.UserRepository,
	txRepo *repository.TransactionRepository,
	catLister userCategoryLister,
) *DebtService {
	svc := &DebtService{catLister: catLister}
	if repo != nil {
		svc.repo = repo
	}
	if userRepo != nil {
		svc.userRepo = userRepo
	}
	if txRepo != nil {
		svc.txWriter = txRepo
	}
	return svc
}

func newDebtServiceWithDeps(repo debtRepository, userRepo userFinder, txWriter debtTxWriter, catLister userCategoryLister) *DebtService {
	return &DebtService{
		repo:      repo,
		userRepo:  userRepo,
		txWriter:  txWriter,
		catLister: catLister,
	}
}

func (s *DebtService) SetSearchService(searchSvc *SearchService) {
	s.searchSvc = searchSvc
}

func normalizeCounterparty(raw string) (display string, key string) {
	collapsed := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if collapsed == "" {
		return "", ""
	}
	display = textutil.TruncateRunes(collapsed, 128, false)
	return display, strings.ToLower(display)
}

func (s *DebtService) List(ctx context.Context, userID uuid.UUID, status string) (*dto.DebtListResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.ListFor(ctx, user, status)
}

// ListFor lists IOUs in the user's active ledger. LINE chat passes the LINE view of the
// user (model.User.ForLine) so it lists the LINE ledger.
func (s *DebtService) ListFor(ctx context.Context, user *model.User, status string) (*dto.DebtListResponse, error) {
	allDebts, err := s.repo.ListByLedger(ctx, user.ID, user.LedgerID(), "")
	if err != nil {
		return nil, err
	}

	var owedToYou, youOwe money.Cents
	openCount := 0
	type personAcc struct {
		display   string
		lent      money.Cents
		borrowed  money.Cents
		openCount int
	}
	peopleMap := make(map[string]*personAcc)

	filtered := make([]dto.DebtItem, 0, len(allDebts))
	for _, d := range allDebts {
		remaining := money.Round2(d.Amount - d.PaidAmount)
		if remaining < 0 {
			remaining = 0
		}
		if d.Status != model.DebtStatusSettled && remaining > 0 {
			openCount++
			remCents := money.FromFloat(remaining)
			acc, ok := peopleMap[d.CounterpartyKey]
			if !ok {
				acc = &personAcc{display: d.Counterparty}
				peopleMap[d.CounterpartyKey] = acc
			}
			acc.openCount++
			if d.Direction == model.DebtDirectionLent {
				owedToYou += remCents
				acc.lent += remCents
			} else {
				youOwe += remCents
				acc.borrowed += remCents
			}
		}

		switch status {
		case "open":
			if d.Status == model.DebtStatusSettled {
				continue
			}
		case "settled":
			if d.Status != model.DebtStatusSettled {
				continue
			}
		}
		filtered = append(filtered, toDebtItem(d))
	}

	people := make([]dto.DebtPersonSummary, 0, len(peopleMap))
	for _, acc := range peopleMap {
		people = append(people, dto.DebtPersonSummary{
			Counterparty: acc.display,
			LentOpen:     acc.lent.Float64(),
			BorrowedOpen: acc.borrowed.Float64(),
			Net:          (acc.lent - acc.borrowed).Float64(),
			OpenCount:    acc.openCount,
		})
	}
	sort.Slice(people, func(i, j int) bool {
		absI := people[i].Net
		if absI < 0 {
			absI = -absI
		}
		absJ := people[j].Net
		if absJ < 0 {
			absJ = -absJ
		}
		if absI != absJ {
			return absI > absJ
		}
		return people[i].Counterparty < people[j].Counterparty
	})

	return &dto.DebtListResponse{
		CurrencySymbol:   user.CurrencySymbol(),
		CurrencyDecimals: user.CurrencyDecimals(),
		TotalOwedToYou:   owedToYou.Float64(),
		TotalYouOwe:      youOwe.Float64(),
		NetBalance:       (owedToYou - youOwe).Float64(),
		OpenCount:        openCount,
		People:           people,
		Debts:            filtered,
	}, nil
}

// parseDebtFields validates and normalizes the user-editable IOU fields shared by Create and Update.
// An empty date defaults to today in the user's timezone.
func (s *DebtService) parseDebtFields(
	ctx context.Context,
	userID uuid.UUID,
	direction, counterparty string,
	amount float64,
	date, dueDate, note string,
) (repository.DebtUpdate, error) {
	dir := strings.ToLower(strings.TrimSpace(direction))
	if dir != model.DebtDirectionLent && dir != model.DebtDirectionBorrowed {
		return repository.DebtUpdate{}, ErrInvalidDebtDirection
	}

	display, key := normalizeCounterparty(counterparty)
	if display == "" {
		return repository.DebtUpdate{}, ErrInvalidCounterparty
	}

	rounded := money.Round2(amount)
	if rounded <= 0 {
		return repository.DebtUpdate{}, ErrInvalidDebtAmount
	}

	var parsedDate time.Time
	if strings.TrimSpace(date) == "" {
		user, err := s.userRepo.FindByID(ctx, userID)
		if err != nil {
			return repository.DebtUpdate{}, err
		}
		now := user.Now()
		parsedDate = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	} else {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(date))
		if err != nil {
			return repository.DebtUpdate{}, ErrInvalidDate
		}
		parsedDate = parsed
	}

	var due *time.Time
	if strings.TrimSpace(dueDate) != "" {
		parsedDue, err := time.Parse("2006-01-02", strings.TrimSpace(dueDate))
		if err != nil {
			return repository.DebtUpdate{}, ErrInvalidDate
		}
		due = &parsedDue
	}

	return repository.DebtUpdate{
		Direction:       dir,
		Counterparty:    display,
		CounterpartyKey: key,
		Amount:          rounded,
		Date:            parsedDate,
		DueDate:         due,
		Note:            textutil.TruncateRunes(strings.TrimSpace(note), 500, false),
	}, nil
}

func (s *DebtService) Get(ctx context.Context, userID, debtID uuid.UUID) (*dto.DebtItem, error) {
	debt, err := s.repo.FindByIDAndUser(ctx, debtID, userID)
	if err != nil {
		return nil, err
	}
	item := toDebtItem(*debt)
	return &item, nil
}

func (s *DebtService) Create(ctx context.Context, userID uuid.UUID, req dto.CreateDebtRequest) (*dto.DebtItem, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.CreateFor(ctx, user, req)
}

// CreateFor adds an IOU to the user's active ledger (the LINE ledger for the LINE view).
func (s *DebtService) CreateFor(ctx context.Context, user *model.User, req dto.CreateDebtRequest) (*dto.DebtItem, error) {
	fields, err := s.parseDebtFields(ctx, user.ID, req.Direction, req.Counterparty, req.Amount, req.Date, req.DueDate, req.Note)
	if err != nil {
		return nil, err
	}

	debt := &model.Debt{
		UserID:          user.ID,
		LedgerID:        user.LedgerID(),
		Direction:       fields.Direction,
		Counterparty:    fields.Counterparty,
		CounterpartyKey: fields.CounterpartyKey,
		Amount:          fields.Amount,
		PaidAmount:      0,
		Date:            fields.Date,
		DueDate:         fields.DueDate,
		Note:            fields.Note,
		Status:          model.DebtStatusOpen,
	}

	if err := s.repo.Create(ctx, debt); err != nil {
		return nil, err
	}
	item := toDebtItem(*debt)
	return &item, nil
}

func (s *DebtService) Update(ctx context.Context, userID, debtID uuid.UUID, req dto.UpdateDebtRequest) (*dto.DebtItem, error) {
	fields, err := s.parseDebtFields(ctx, userID, req.Direction, req.Counterparty, req.Amount, req.Date, req.DueDate, req.Note)
	if err != nil {
		return nil, err
	}

	updated, err := s.repo.Update(ctx, userID, debtID, fields)
	if err != nil {
		return nil, err
	}
	item := toDebtItem(*updated)
	return &item, nil
}

func (s *DebtService) RecordPayment(ctx context.Context, userID, debtID uuid.UUID, req dto.RecordDebtPaymentRequest) (*dto.DebtItem, error) {
	if !req.SettleAll && req.Amount <= 0 {
		return nil, ErrInvalidPaymentAmount
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	var payDate time.Time
	if strings.TrimSpace(req.Date) == "" {
		now := user.Now()
		payDate = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	} else {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(req.Date))
		if err != nil {
			return nil, ErrInvalidDate
		}
		payDate = parsed
	}

	updated, _, err := s.repo.RecordPayment(
		ctx,
		userID,
		debtID,
		req.Amount,
		req.SettleAll,
		payDate,
		textutil.TruncateRunes(strings.TrimSpace(req.Note), 500, false),
	)
	if err != nil {
		return nil, err
	}
	item := toDebtItem(*updated)
	return &item, nil
}

func (s *DebtService) WriteOffAsExpense(ctx context.Context, userID, debtID uuid.UUID) (*dto.DebtItem, error) {
	debt, err := s.repo.FindByIDAndUser(ctx, debtID, userID)
	if err != nil {
		return nil, err
	}
	if debt.Direction != model.DebtDirectionLent {
		return nil, ErrDebtNotLent
	}
	remaining := money.Round2(debt.Amount - debt.PaidAmount)
	if remaining <= 0 || debt.Status == model.DebtStatusSettled {
		return nil, repository.ErrDebtAlreadySettled
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := user.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	updated, applied, err := s.repo.RecordPayment(ctx, userID, debtID, 0, true, today, "Write-off")
	if err != nil {
		return nil, err
	}

	if s.txWriter != nil {
		var catID *uuid.UUID
		var cat *model.Category
		if s.catLister != nil {
			expType := model.TypeExpense
			if cats, catErr := s.catLister.ListCategoriesForUser(ctx, userID, &expType); catErr == nil {
				for i := range cats {
					if strings.EqualFold(cats[i].Name, "other expense") {
						c := cats[i]
						cat = &c
						id := c.ID
						catID = &id
						break
					}
				}
				if cat == nil && len(cats) > 0 {
					c := cats[0]
					cat = &c
					id := c.ID
					catID = &id
				}
			}
		}

		note := "Write-off: " + debt.Counterparty
		if strings.TrimSpace(debt.Note) != "" {
			note += " - " + debt.Note
		}
		tx := &model.Transaction{
			UserID:     userID,
			LedgerID:   debt.LedgerID,
			Type:       model.TypeExpense,
			CategoryID: catID,
			Category:   cat,
			Amount:     money.Round2(applied),
			Date:       &today,
			Note:       textutil.TruncateRunes(note, 500, true),
			Step:       model.StepCompleteQuick,
		}
		if err := s.txWriter.Create(ctx, tx); err == nil && s.searchSvc != nil {
			s.searchSvc.IndexTransactionAsync(tx)
		}
	}

	item := toDebtItem(*updated)
	return &item, nil
}

func (s *DebtService) Delete(ctx context.Context, userID, debtID uuid.UUID) error {
	affected, err := s.repo.DeleteByIDAndUser(ctx, debtID, userID)
	if err != nil {
		return err
	}
	if affected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// ApplyBotPayment applies a repayment (full if amount == nil) across open IOUs for a
// counterparty FIFO, in the user's active ledger (the LINE ledger for the LINE view).
func (s *DebtService) ApplyBotPayment(
	ctx context.Context,
	user *model.User,
	counterparty string,
	amount *float64,
) (appliedTotal float64, settledCount int, remainingOpen float64, displayName string, err error) {
	display, key := normalizeCounterparty(counterparty)
	if key == "" {
		return 0, 0, 0, "", ErrInvalidCounterparty
	}

	userID := user.ID
	debts, err := s.repo.FindOpenByCounterparty(ctx, userID, user.LedgerID(), key)
	if err != nil {
		return 0, 0, 0, display, err
	}
	if len(debts) == 0 {
		return 0, 0, 0, display, ErrNoOpenDebtForPerson
	}

	displayName = debts[0].Counterparty
	now := user.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	settleAll := amount == nil
	leftToApply := 0.0
	if amount != nil {
		if *amount <= 0 {
			return 0, 0, 0, displayName, ErrInvalidPaymentAmount
		}
		leftToApply = money.Round2(*amount)
	}

	for _, d := range debts {
		rem := money.Round2(d.Amount - d.PaidAmount)
		if rem <= 0 {
			continue
		}
		if settleAll {
			updated, applied, payErr := s.repo.RecordPayment(ctx, userID, d.ID, 0, true, today, "LINE chat settle")
			if payErr != nil {
				return appliedTotal, settledCount, remainingOpen, displayName, payErr
			}
			appliedTotal = money.Round2(appliedTotal + applied)
			if updated.Status == model.DebtStatusSettled {
				settledCount++
			}
			continue
		}

		if leftToApply <= 0.0001 {
			remainingOpen = money.Round2(remainingOpen + rem)
			continue
		}
		toApply := leftToApply
		isFull := false
		if toApply >= rem {
			toApply = rem
			isFull = true
		}
		updated, applied, payErr := s.repo.RecordPayment(ctx, userID, d.ID, toApply, isFull, today, "LINE chat payment")
		if payErr != nil {
			return appliedTotal, settledCount, remainingOpen, displayName, payErr
		}
		appliedTotal = money.Round2(appliedTotal + applied)
		leftToApply = money.Round2(leftToApply - applied)
		if updated.Status == model.DebtStatusSettled {
			settledCount++
		} else {
			remainingOpen = money.Round2(remainingOpen + (updated.Amount - updated.PaidAmount))
		}
	}

	return appliedTotal, settledCount, remainingOpen, displayName, nil
}

func toDebtItem(d model.Debt) dto.DebtItem {
	rem := money.Round2(d.Amount - d.PaidAmount)
	if rem < 0 {
		rem = 0
	}
	dueStr := ""
	if d.DueDate != nil {
		dueStr = d.DueDate.Format("2006-01-02")
	}
	payments := make([]dto.DebtPaymentItem, 0, len(d.Payments))
	for _, p := range d.Payments {
		payments = append(payments, dto.DebtPaymentItem{
			ID:     p.ID,
			Amount: money.Round2(p.Amount),
			Date:   p.Date.Format("2006-01-02"),
			Note:   p.Note,
		})
	}
	return dto.DebtItem{
		ID:           d.ID,
		Direction:    d.Direction,
		Counterparty: d.Counterparty,
		Amount:       money.Round2(d.Amount),
		PaidAmount:   money.Round2(d.PaidAmount),
		Remaining:    rem,
		Date:         d.Date.Format("2006-01-02"),
		DueDate:      dueStr,
		Note:         d.Note,
		Status:       d.Status,
		Payments:     payments,
	}
}
