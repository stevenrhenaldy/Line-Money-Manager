package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
)

// MaxRecurringPerUser bounds how many recurring transactions one user can have across all ledgers.
const MaxRecurringPerUser = 100

var (
	ErrInvalidRecurringSchedule = errors.New("invalid recurring schedule")
	ErrInvalidRecurringCategory = errors.New("category type does not match recurring transaction type")
	ErrInvalidRecurringAmount   = errors.New("recurring amount must be greater than 0")
	ErrRecurringLimitReached    = errors.New("recurring transaction limit reached")
)

type recurringRepository interface {
	ListByLedger(ctx context.Context, userID, ledgerID uuid.UUID) ([]model.RecurringTransaction, error)
	CountByUser(ctx context.Context, userID uuid.UUID) (int64, error)
	Create(ctx context.Context, item *model.RecurringTransaction) error
	SetActiveOwned(ctx context.Context, userID, id uuid.UUID, active bool) error
	DeleteOwned(ctx context.Context, userID, id uuid.UUID) error
	ListDue(ctx context.Context, asOfDate time.Time) ([]model.RecurringTransaction, error)
	UpdateNextRunDate(ctx context.Context, id uuid.UUID, nextDate time.Time) error
}

type recurringTxRepository interface {
	Create(ctx context.Context, tx *model.Transaction) error
	FindByID(ctx context.Context, id uuid.UUID) (*model.Transaction, error)
}

type recurringCategoryFinder interface {
	FindCategoryByID(ctx context.Context, id uuid.UUID) (*model.Category, error)
}

type recurringAtomicProcessor interface {
	ProcessDueAtomic(
		ctx context.Context,
		maxDate time.Time,
		eval func(rule model.RecurringTransaction) (shouldRun bool, tx *model.Transaction, nextRun time.Time),
	) ([]model.Transaction, error)
}

type RecurringService struct {
	recurringRepo recurringRepository
	txRepo        recurringTxRepository
	userRepo      userFinder
	refRepo       recurringCategoryFinder
	searchSvc     *SearchService
}

func NewRecurringService(
	recurringRepo *repository.RecurringRepository,
	txRepo *repository.TransactionRepository,
	userRepo *repository.UserRepository,
	refRepo *repository.ReferenceRepository,
) *RecurringService {
	svc := &RecurringService{}
	if recurringRepo != nil {
		svc.recurringRepo = recurringRepo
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

func newRecurringServiceWithDeps(
	recurringRepo recurringRepository,
	txRepo recurringTxRepository,
	userRepo userFinder,
	refRepo recurringCategoryFinder,
) *RecurringService {
	return &RecurringService{
		recurringRepo: recurringRepo,
		txRepo:        txRepo,
		userRepo:      userRepo,
		refRepo:       refRepo,
	}
}

// SetSearchService wires optional Meilisearch indexing for scheduled transactions.
func (s *RecurringService) SetSearchService(searchSvc *SearchService) {
	s.searchSvc = searchSvc
}

func (s *RecurringService) List(ctx context.Context, userID uuid.UUID) ([]dto.RecurringTransactionItem, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	items, err := s.recurringRepo.ListByLedger(ctx, userID, user.LedgerID())
	if err != nil {
		return nil, err
	}

	res := make([]dto.RecurringTransactionItem, 0, len(items))
	for _, item := range items {
		res = append(res, toRecurringDTO(item))
	}
	return res, nil
}

func (s *RecurringService) Create(ctx context.Context, userID uuid.UUID, req dto.CreateRecurringRequest) (*dto.RecurringTransactionItem, error) {
	if req.Amount <= 0 || math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) {
		return nil, ErrInvalidRecurringAmount
	}
	if req.Frequency != "weekly" && req.Frequency != "monthly" {
		return nil, ErrInvalidRecurringSchedule
	}
	if req.Frequency == "weekly" && (req.DayOfWeek < 0 || req.DayOfWeek > 6) {
		return nil, ErrInvalidRecurringSchedule
	}
	if req.Frequency == "monthly" && (req.DayOfMonth < 1 || req.DayOfMonth > 31) {
		return nil, ErrInvalidRecurringSchedule
	}

	cat, err := s.refRepo.FindCategoryByID(ctx, req.CategoryID)
	if err != nil {
		return nil, err
	}
	if cat.UserID != nil && *cat.UserID != userID {
		return nil, ErrForbidden
	}
	if cat.Type != req.Type {
		return nil, ErrInvalidRecurringCategory
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	count, err := s.recurringRepo.CountByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if count >= MaxRecurringPerUser {
		return nil, ErrRecurringLimitReached
	}

	dayOfMonth := req.DayOfMonth
	if req.Frequency == "weekly" && dayOfMonth == 0 {
		dayOfMonth = 1
	}

	nextRun := ComputeNextRunDate(req.Frequency, req.DayOfWeek, dayOfMonth, user.Now())
	item := &model.RecurringTransaction{
		UserID:      userID,
		LedgerID:    user.LedgerID(),
		Type:        req.Type,
		CategoryID:  req.CategoryID,
		Amount:      round2(req.Amount),
		Note:        strings.TrimSpace(req.Note),
		Frequency:   req.Frequency,
		DayOfWeek:   int16(req.DayOfWeek),
		DayOfMonth:  int16(dayOfMonth),
		NextRunDate: nextRun,
		Active:      true,
	}

	if err := s.recurringRepo.Create(ctx, item); err != nil {
		return nil, err
	}
	if item.Category == nil {
		item.Category = cat
	}

	out := toRecurringDTO(*item)
	return &out, nil
}

func (s *RecurringService) SetActive(ctx context.Context, userID, id uuid.UUID, active bool) error {
	return s.recurringRepo.SetActiveOwned(ctx, userID, id, active)
}

func (s *RecurringService) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return s.recurringRepo.DeleteOwned(ctx, userID, id)
}

// ProcessDue executes all active recurring rules whose next_run_date <= user's local today,
// logging completed transactions silently without sending LINE push messages.
func (s *RecurringService) ProcessDue(ctx context.Context, now time.Time) (int, error) {
	if atomicRepo, ok := s.recurringRepo.(recurringAtomicProcessor); ok {
		maxDate := dateOnly(now.Add(14 * time.Hour))
		createdTxs, err := atomicRepo.ProcessDueAtomic(ctx, maxDate, func(rule model.RecurringTransaction) (bool, *model.Transaction, time.Time) {
			if !isRuleDueForUser(rule, now) {
				return false, nil, time.Time{}
			}
			tx := buildRecurringTransaction(rule)
			nextRun := ComputeNextRunDate(
				rule.Frequency,
				int(rule.DayOfWeek),
				int(rule.DayOfMonth),
				rule.NextRunDate.AddDate(0, 0, 1),
			)
			return true, tx, nextRun
		})
		if err != nil {
			return 0, err
		}
		if s.searchSvc != nil && s.searchSvc.Enabled() && len(createdTxs) > 0 {
			s.searchSvc.IndexBatchAsync(createdTxs)
		}
		return len(createdTxs), nil
	}

	due, err := s.recurringRepo.ListDue(ctx, dateOnly(now))
	if err != nil {
		return 0, err
	}

	processed := 0
	for _, rule := range due {
		if !isRuleDueForUser(rule, now) {
			continue
		}
		tx := buildRecurringTransaction(rule)
		if err := s.txRepo.Create(ctx, tx); err != nil {
			slog.Warn("recurring transaction create failed", "rule_id", rule.ID, "user_id", rule.UserID, "error", err)
			continue
		}

		if s.searchSvc != nil && s.searchSvc.Enabled() {
			if loaded, loadErr := s.txRepo.FindByID(ctx, tx.ID); loadErr == nil {
				s.searchSvc.IndexTransactionAsync(loaded)
			} else {
				s.searchSvc.IndexTransactionAsync(tx)
			}
		}

		nextRun := ComputeNextRunDate(
			rule.Frequency,
			int(rule.DayOfWeek),
			int(rule.DayOfMonth),
			rule.NextRunDate.AddDate(0, 0, 1),
		)
		if err := s.recurringRepo.UpdateNextRunDate(ctx, rule.ID, nextRun); err != nil {
			slog.Warn("recurring next_run_date update failed", "rule_id", rule.ID, "error", err)
			continue
		}

		processed++
	}

	return processed, nil
}

func isRuleDueForUser(rule model.RecurringTransaction, now time.Time) bool {
	userToday := dateOnly(now)
	if rule.User != nil {
		userToday = dateOnly(now.In(rule.User.Location()))
	}
	return !dateOnly(rule.NextRunDate).After(userToday)
}

func buildRecurringTransaction(rule model.RecurringTransaction) *model.Transaction {
	txDate := dateOnly(rule.NextRunDate)
	catID := rule.CategoryID
	return &model.Transaction{
		UserID:     rule.UserID,
		LedgerID:   rule.LedgerID,
		Type:       rule.Type,
		CategoryID: &catID,
		Category:   rule.Category,
		Amount:     round2(rule.Amount),
		Date:       &txDate,
		Note:       rule.Note,
		Reviewed:   true,
		Step:       model.StepCompleteQuick,
	}
}

// ComputeNextRunDate returns the next execution date on or after afterDate.
// For weekly rules, it matches time.Weekday(dayOfWeek). For monthly rules, it clamps
// dayOfMonth (1..31) to the last day of the target month (e.g. 31 -> Feb 28/29).
func ComputeNextRunDate(freq string, dayOfWeek, dayOfMonth int, afterDate time.Time) time.Time {
	after := dateOnly(afterDate)

	switch freq {
	case "weekly":
		wd := ((dayOfWeek % 7) + 7) % 7
		delta := (wd - int(after.Weekday()) + 7) % 7
		return after.AddDate(0, 0, delta)
	case "monthly":
		if dayOfMonth < 1 {
			dayOfMonth = 1
		} else if dayOfMonth > 31 {
			dayOfMonth = 31
		}

		y, m, _ := after.Date()
		dim := daysInMonth(y, m)
		day := dayOfMonth
		if day > dim {
			day = dim
		}
		candidate := time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
		if !candidate.Before(after) {
			return candidate
		}

		nextMonth := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
		ny, nm, _ := nextMonth.Date()
		ndim := daysInMonth(ny, nm)
		nday := dayOfMonth
		if nday > ndim {
			nday = ndim
		}
		return time.Date(ny, nm, nday, 0, 0, 0, 0, time.UTC)
	default:
		return after.AddDate(0, 1, 0)
	}
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func toRecurringDTO(item model.RecurringTransaction) dto.RecurringTransactionItem {
	catName := ""
	if item.Category != nil {
		catName = item.Category.Name
	}
	return dto.RecurringTransactionItem{
		ID:           item.ID,
		Type:         item.Type,
		CategoryID:   item.CategoryID,
		CategoryName: catName,
		Amount:       round2(item.Amount),
		Note:         item.Note,
		Frequency:    item.Frequency,
		DayOfWeek:    int(item.DayOfWeek),
		DayOfMonth:   int(item.DayOfMonth),
		NextRunDate:  item.NextRunDate.Format("2006-01-02"),
		Active:       item.Active,
	}
}
