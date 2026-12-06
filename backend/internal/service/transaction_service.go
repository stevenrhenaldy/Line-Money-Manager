package service

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
)

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

var (
	ErrForbidden   = errors.New("forbidden")
	ErrInvalidDate = errors.New("invalid date format, expected YYYY-MM-DD")
)

type TransactionService struct {
	txRepo   *repository.TransactionRepository
	userRepo *repository.UserRepository
}

func NewTransactionService(txRepo *repository.TransactionRepository, userRepo *repository.UserRepository) *TransactionService {
	return &TransactionService{txRepo: txRepo, userRepo: userRepo}
}

func (s *TransactionService) ListMonthly(ctx context.Context, userID uint64, year, month int) (*dto.MonthlyTransactionsResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if year == 0 || month == 0 {
		now := user.Now()
		if year == 0 {
			year = now.Year()
		}
		if month == 0 {
			month = int(now.Month())
		}
	}
	symbol := user.CurrencySymbol()
	decimals := user.CurrencyDecimals()

	items, err := s.txRepo.ListCompletedByMonth(ctx, userID, year, month)
	if err != nil {
		return nil, err
	}

	var totalIncome, totalExpense float64
	dayIndex := make(map[string]int)
	days := make([]dto.DailyTransactionGroup, 0)

	for _, tx := range items {
		dateStr := ""
		if tx.Date != nil {
			dateStr = tx.Date.Format("2006-01-02")
		}
		catName := ""
		if tx.Category != nil {
			catName = tx.Category.Name
		}

		idx, exists := dayIndex[dateStr]
		if !exists {
			idx = len(days)
			dayIndex[dateStr] = idx
			days = append(days, dto.DailyTransactionGroup{
				Date:             dateStr,
				CurrencySymbol:   symbol,
				CurrencyDecimals: decimals,
				Items:            make([]dto.TransactionItem, 0),
			})
		}

		if tx.Type == model.TypeIncome {
			totalIncome += tx.Amount
			days[idx].Income += tx.Amount
		} else {
			totalExpense += tx.Amount
			days[idx].Expense += tx.Amount
		}

		days[idx].Items = append(days[idx].Items, dto.TransactionItem{
			ID:               tx.ID,
			Type:             tx.Type,
			CategoryID:       tx.CategoryID,
			CategoryName:     catName,
			Amount:           round2(tx.Amount),
			Date:             dateStr,
			Note:             tx.Note,
			CurrencySymbol:   symbol,
			CurrencyDecimals: decimals,
		})
	}

	for i := range days {
		days[i].Income = round2(days[i].Income)
		days[i].Expense = round2(days[i].Expense)
	}

	return &dto.MonthlyTransactionsResponse{
		Summary: dto.MonthlySummary{
			Year:             year,
			Month:            month,
			Income:           round2(totalIncome),
			Expense:          round2(totalExpense),
			Balance:          round2(totalIncome - totalExpense),
			CurrencySymbol:   symbol,
			CurrencyDecimals: decimals,
		},
		Days: days,
	}, nil
}

func (s *TransactionService) GetOwned(ctx context.Context, userID, txID uint64) (*dto.TransactionItem, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	tx, err := s.txRepo.FindByID(ctx, txID)
	if err != nil {
		return nil, err
	}
	if tx.UserID != userID {
		return nil, ErrForbidden
	}

	dateStr := ""
	if tx.Date != nil {
		dateStr = tx.Date.Format("2006-01-02")
	}
	catName := ""
	if tx.Category != nil {
		catName = tx.Category.Name
	}

	return &dto.TransactionItem{
		ID:               tx.ID,
		Type:             tx.Type,
		CategoryID:       tx.CategoryID,
		CategoryName:     catName,
		Amount:           round2(tx.Amount),
		Date:             dateStr,
		Note:             tx.Note,
		CurrencySymbol:   user.CurrencySymbol(),
		CurrencyDecimals: user.CurrencyDecimals(),
	}, nil
}

func (s *TransactionService) Create(ctx context.Context, userID uint64, req dto.CreateTransactionRequest) (*model.Transaction, error) {
	parsedDate, err := time.Parse("2006-01-02", req.Date)
	if err != nil {
		return nil, ErrInvalidDate
	}
	catID := req.CategoryID
	tx := &model.Transaction{
		UserID:     userID,
		Type:       req.Type,
		CategoryID: &catID,
		Amount:     round2(req.Amount),
		Date:       &parsedDate,
		Note:       req.Note,
		Step:       model.StepCompleteQuick,
	}
	if err := s.txRepo.Create(ctx, tx); err != nil {
		return nil, err
	}
	return tx, nil
}

func (s *TransactionService) UpdateOwned(ctx context.Context, userID, txID uint64, req dto.UpdateTransactionRequest) error {
	tx, err := s.txRepo.FindByID(ctx, txID)
	if err != nil {
		return err
	}
	if tx.UserID != userID {
		return ErrForbidden
	}
	parsedDate, err := time.Parse("2006-01-02", req.Date)
	if err != nil {
		return ErrInvalidDate
	}

	return s.txRepo.UpdateFields(ctx, txID, map[string]any{
		"type":        req.Type,
		"date":        parsedDate,
		"category_id": req.CategoryID,
		"amount":      round2(req.Amount),
		"note":        req.Note,
	})
}

func (s *TransactionService) DeleteOwned(ctx context.Context, userID, txID uint64) error {
	tx, err := s.txRepo.FindByID(ctx, txID)
	if err != nil {
		return err
	}
	if tx.UserID != userID {
		return ErrForbidden
	}
	_, err = s.txRepo.DeleteByID(ctx, txID)
	return err
}
