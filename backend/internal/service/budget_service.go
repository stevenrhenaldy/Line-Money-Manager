package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"math"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
)

const (
	BudgetStatusOK       = "ok"
	BudgetStatusWarning  = "warning"
	BudgetStatusExceeded = "exceeded"

	budgetWarningThreshold  = 80.0
	budgetExceededThreshold = 100.0
)

var (
	ErrInvalidBudgetAmount   = errors.New("budget amount must be greater than 0")
	ErrInvalidBudgetCategory = errors.New("budget category must be an expense category")
)

type budgetRepository interface {
	ListByLedger(ctx context.Context, userID, ledgerID uuid.UUID) ([]model.Budget, error)
	Upsert(ctx context.Context, userID, ledgerID uuid.UUID, categoryID *uuid.UUID, amount float64) (*model.Budget, error)
	DeleteOwned(ctx context.Context, userID, id uuid.UUID) error
}

type budgetTxRepository interface {
	ListCompletedByMonth(ctx context.Context, userID, ledgerID uuid.UUID, year, month int) ([]model.Transaction, error)
}

type budgetCategoryFinder interface {
	FindCategoryByID(ctx context.Context, id uuid.UUID) (*model.Category, error)
}

type budgetRecurringLister interface {
	ListByLedger(ctx context.Context, userID, ledgerID uuid.UUID) ([]model.RecurringTransaction, error)
}

type BudgetService struct {
	recurringLister budgetRecurringLister
	budgetRepo      budgetRepository
	txRepo          budgetTxRepository
	userRepo        userFinder
	refRepo         budgetCategoryFinder
}

func NewBudgetService(
	budgetRepo *repository.BudgetRepository,
	txRepo *repository.TransactionRepository,
	userRepo *repository.UserRepository,
	refRepo *repository.ReferenceRepository,
) *BudgetService {
	svc := &BudgetService{}
	if budgetRepo != nil {
		svc.budgetRepo = budgetRepo
	}
	if txRepo != nil {
		svc.txRepo = txRepo
	}
	if userRepo != nil {
		svc.userRepo = userRepo
	}
	if refRepo != nil {
		svc.refRepo = refRepo
	}
	return svc
}

// SetRecurringLister lets GetStatus subtract the bills still to come from what is safe to spend.
func (s *BudgetService) SetRecurringLister(lister budgetRecurringLister) {
	s.recurringLister = lister
}

func newBudgetServiceWithDeps(
	budgetRepo budgetRepository,
	txRepo budgetTxRepository,
	userRepo userFinder,
	refRepo budgetCategoryFinder,
) *BudgetService {
	return &BudgetService{
		budgetRepo: budgetRepo,
		txRepo:     txRepo,
		userRepo:   userRepo,
		refRepo:    refRepo,
	}
}

func (s *BudgetService) GetStatus(ctx context.Context, userID uuid.UUID, year, month int) (*dto.BudgetStatusResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	status, err := s.statusFor(ctx, user, year, month)
	if err != nil {
		return nil, err
	}

	today := dateOnly(user.Now())
	if status.Overall == nil || s.recurringLister == nil || status.Year != today.Year() || status.Month != int(today.Month()) {
		return status, nil
	}
	rules, err := s.recurringLister.ListByLedger(ctx, user.ID, user.LedgerID())
	if err != nil {
		return nil, err
	}
	status.SafeToSpend = safeToSpend(status.Overall.Remaining, rules, today, status.CurrencyDecimals)
	return status, nil
}

// statusFor reports budget use in the user's active ledger (the LINE ledger for the LINE
// view of the user, see model.User.ForLine).
func (s *BudgetService) statusFor(ctx context.Context, user *model.User, year, month int) (*dto.BudgetStatusResponse, error) {
	if year == 0 || month == 0 {
		now := user.Now()
		if year == 0 {
			year = now.Year()
		}
		if month == 0 {
			month = int(now.Month())
		}
	}

	budgets, err := s.budgetRepo.ListByLedger(ctx, user.ID, user.LedgerID())
	if err != nil {
		return nil, err
	}

	txs, err := s.txRepo.ListCompletedByMonth(ctx, user.ID, user.LedgerID(), year, month)
	if err != nil {
		return nil, err
	}

	var totalExpense money.Cents
	catSpent := make(map[uuid.UUID]money.Cents)
	for _, tx := range txs {
		if tx.Type != model.TypeExpense {
			continue
		}
		amt := money.FromFloat(tx.Amount)
		totalExpense += amt
		if tx.CategoryID != nil {
			catSpent[*tx.CategoryID] += amt
		}
	}

	var overall *dto.BudgetStatusItem
	categories := make([]dto.BudgetStatusItem, 0, len(budgets))

	for _, b := range budgets {
		limit := round2(b.Amount)
		if b.CategoryID == nil {
			item := buildBudgetStatusItem(b.ID, nil, "", limit, totalExpense.Float64())
			overall = &item
			continue
		}

		catName := ""
		if b.Category != nil {
			catName = b.Category.Name
		}
		spent := catSpent[*b.CategoryID].Float64()
		categories = append(categories, buildBudgetStatusItem(b.ID, b.CategoryID, catName, limit, spent))
	}

	return &dto.BudgetStatusResponse{
		Year:             year,
		Month:            month,
		CurrencySymbol:   user.CurrencySymbol(),
		CurrencyDecimals: user.CurrencyDecimals(),
		Overall:          overall,
		Categories:       categories,
	}, nil
}

func (s *BudgetService) Upsert(ctx context.Context, userID uuid.UUID, req dto.UpsertBudgetRequest) (*model.Budget, error) {
	if req.Amount <= 0 || math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) {
		return nil, ErrInvalidBudgetAmount
	}

	var categoryID *uuid.UUID
	if req.CategoryID != nil {
		if *req.CategoryID == uuid.Nil {
			return nil, ErrInvalidBudgetCategory
		}
		cat, err := s.refRepo.FindCategoryByID(ctx, *req.CategoryID)
		if err != nil {
			return nil, err
		}
		if cat.UserID != nil && *cat.UserID != userID {
			return nil, ErrForbidden
		}
		if cat.Type != model.TypeExpense {
			return nil, ErrInvalidBudgetCategory
		}
		id := *req.CategoryID
		categoryID = &id
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.budgetRepo.Upsert(ctx, userID, user.LedgerID(), categoryID, round2(req.Amount))
}

func (s *BudgetService) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return s.budgetRepo.DeleteOwned(ctx, userID, id)
}

// CheckExpenseBudgetWarning evaluates whether a newly recorded expense causes a matching
// category budget or the overall monthly budget to reach >=80% or >=100%, returning a
// localized warning string for the LINE Bot reply (or "" when below threshold). It checks
// the budgets of the user's active ledger, which for the LINE view is the LINE ledger.
func (s *BudgetService) CheckExpenseBudgetWarning(
	ctx context.Context,
	user *model.User,
	categoryID *uuid.UUID,
	txDate time.Time,
	langCode string,
) string {
	status, err := s.statusFor(ctx, user, txDate.Year(), int(txDate.Month()))
	if err != nil || status == nil {
		return ""
	}

	var triggered *dto.BudgetStatusItem
	var label string

	if categoryID != nil {
		for i := range status.Categories {
			cat := &status.Categories[i]
			if cat.CategoryID != nil && *cat.CategoryID == *categoryID {
				if cat.Percent >= budgetWarningThreshold {
					triggered = cat
					if cat.CategoryName != "" {
						label = i18n.CategoryLabel(langCode, cat.CategoryName)
					} else {
						label = overallBudgetLabel(langCode)
					}
				}
				break
			}
		}
	}

	if triggered == nil && status.Overall != nil && status.Overall.Percent >= budgetWarningThreshold {
		triggered = status.Overall
		label = overallBudgetLabel(langCode)
	}

	if triggered == nil {
		return ""
	}

	currencySymbol, decimals := status.CurrencySymbol, status.CurrencyDecimals
	spentStr := money.Format(triggered.Spent, decimals)
	limitStr := money.Format(triggered.Limit, decimals)

	if triggered.Percent >= budgetExceededThreshold {
		return i18n.T(langCode, "budget_warning_over", label, triggered.Percent, currencySymbol, spentStr, currencySymbol, limitStr)
	}
	return i18n.T(langCode, "budget_warning_near", label, triggered.Percent, currencySymbol, spentStr, currencySymbol, limitStr)
}

func buildBudgetStatusItem(id uuid.UUID, categoryID *uuid.UUID, categoryName string, limit, spent float64) dto.BudgetStatusItem {
	remaining := round2(limit - spent)
	var percent float64
	if limit > 0 {
		percent = round2(spent / limit * 100)
	}
	return dto.BudgetStatusItem{
		ID:           id,
		CategoryID:   categoryID,
		CategoryName: categoryName,
		Limit:        limit,
		Spent:        spent,
		Remaining:    remaining,
		Percent:      percent,
		Status:       budgetThresholdStatus(percent),
	}
}

func budgetThresholdStatus(percent float64) string {
	if percent >= budgetExceededThreshold {
		return BudgetStatusExceeded
	}
	if percent >= budgetWarningThreshold {
		return BudgetStatusWarning
	}
	return BudgetStatusOK
}

func overallBudgetLabel(langCode string) string {
	switch langCode {
	case "zh-TW":
		return "總預算"
	case "id":
		return "Anggaran Total"
	default:
		return "Overall"
	}
}
