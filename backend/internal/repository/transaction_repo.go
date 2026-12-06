package repository

import (
	"context"
	"strings"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"gorm.io/gorm"
)

type MonthlyAggregateRow struct {
	Year  int
	Month int
	Type  model.TransactionType
	Total float64
}

type CategoryAggregateRow struct {
	CategoryName string
	Total        float64
}

type TransactionRepository struct {
	db *gorm.DB
}

func NewTransactionRepository(db *gorm.DB) *TransactionRepository {
	return &TransactionRepository{db: db}
}

func (r *TransactionRepository) Create(ctx context.Context, tx *model.Transaction) error {
	return r.db.WithContext(ctx).Create(tx).Error
}

func (r *TransactionRepository) FindByID(ctx context.Context, id uint64) (*model.Transaction, error) {
	var tx model.Transaction
	err := r.db.WithContext(ctx).
		Preload("Category").
		First(&tx, id).Error
	if err != nil {
		return nil, err
	}
	return &tx, nil
}

func (r *TransactionRepository) ListCompletedByMonth(ctx context.Context, userID uint64, year, month int) ([]model.Transaction, error) {
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	var items []model.Transaction
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("user_id = ? AND step >= ? AND date >= ? AND date < ?", userID, model.StepCompleteGuided, start, end).
		Order("date DESC, id DESC").
		Find(&items).Error
	return items, err
}

func (r *TransactionRepository) ListCompletedByDateRange(ctx context.Context, userID uint64, start, end *time.Time) ([]model.Transaction, error) {
	q := r.db.WithContext(ctx).
		Preload("Category").
		Where("user_id = ? AND step >= ?", userID, model.StepCompleteGuided)

	if start != nil {
		q = q.Where("date >= ?", *start)
	}
	if end != nil {
		q = q.Where("date <= ?", *end)
	}

	var items []model.Transaction
	err := q.Order("date ASC, id ASC").Find(&items).Error
	return items, err
}

func (r *TransactionRepository) FindRunning(ctx context.Context, userID uint64) (*model.Transaction, error) {
	var tx model.Transaction
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("user_id = ? AND step < ?", userID, model.StepCompleteGuided).
		Order("id DESC").
		First(&tx).Error
	if err != nil {
		return nil, err
	}
	return &tx, nil
}

func (r *TransactionRepository) UpdateFields(ctx context.Context, id uint64, fields map[string]any) error {
	return r.db.WithContext(ctx).Model(&model.Transaction{}).Where("id = ?", id).Updates(fields).Error
}

func (r *TransactionRepository) DeleteRunning(ctx context.Context, userID uint64) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("user_id = ? AND step < ?", userID, model.StepCompleteGuided).
		Delete(&model.Transaction{})
	return res.RowsAffected, res.Error
}

func (r *TransactionRepository) DeleteByID(ctx context.Context, id uint64) (int64, error) {
	res := r.db.WithContext(ctx).Delete(&model.Transaction{}, id)
	return res.RowsAffected, res.Error
}

func (r *TransactionRepository) ListAllCompleted(ctx context.Context) ([]model.Transaction, error) {
	var items []model.Transaction
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("step >= ?", model.StepCompleteGuided).
		Order("id ASC").
		Find(&items).Error
	return items, err
}

func (r *TransactionRepository) SearchCompleted(
	ctx context.Context,
	userID uint64,
	query string,
	txType *model.TransactionType,
	categoryID *uint64,
	limit int,
) ([]model.Transaction, error) {
	if limit <= 0 {
		limit = 50
	} else if limit > 100 {
		limit = 100
	}

	q := r.db.WithContext(ctx).
		Preload("Category").
		Joins("LEFT JOIN categories ON categories.id = transactions.category_id").
		Where("transactions.user_id = ? AND transactions.step >= ?", userID, model.StepCompleteGuided)

	if txType != nil {
		q = q.Where("transactions.type = ?", *txType)
	}
	if categoryID != nil {
		q = q.Where("transactions.category_id = ?", *categoryID)
	}
	if trimmed := strings.TrimSpace(query); trimmed != "" {
		pattern := "%" + trimmed + "%"
		q = q.Where(
			"(transactions.note ILIKE ? OR categories.name ILIKE ? OR categories.aliases::text ILIKE ?)",
			pattern, pattern, pattern,
		)
	}

	var items []model.Transaction
	err := q.Order("transactions.date DESC, transactions.id DESC").
		Limit(limit).
		Find(&items).Error
	return items, err
}

func (r *TransactionRepository) FindByUserAndInvoiceNumber(ctx context.Context, userID uint64, invoiceNumber string) (*model.Transaction, error) {
	var tx model.Transaction
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND invoice_number = ? AND step >= ?", userID, invoiceNumber, model.StepCompleteGuided).
		Order("created_at DESC").
		First(&tx).Error
	if err != nil {
		return nil, err
	}
	return &tx, nil
}

func (r *TransactionRepository) GetMonthlyAggregates(ctx context.Context, userID uint64, start, end time.Time) ([]MonthlyAggregateRow, error) {
	var rows []MonthlyAggregateRow
	err := r.db.WithContext(ctx).Raw(
		`SELECT EXTRACT(YEAR FROM date)::int AS year, EXTRACT(MONTH FROM date)::int AS month, type, COALESCE(SUM(amount), 0)::float8 AS total FROM transactions WHERE user_id = ? AND step >= ? AND date >= ? AND date < ? GROUP BY year, month, type ORDER BY year ASC, month ASC`,
		userID, model.StepCompleteGuided, start, end,
	).Scan(&rows).Error
	return rows, err
}

func (r *TransactionRepository) GetCategoryExpenseAggregates(ctx context.Context, userID uint64, start, end time.Time) ([]CategoryAggregateRow, error) {
	var rows []CategoryAggregateRow
	err := r.db.WithContext(ctx).Raw(
		`SELECT COALESCE(c.name, 'other expense') AS category_name, COALESCE(SUM(transactions.amount), 0)::float8 AS total FROM transactions LEFT JOIN categories c ON c.id = transactions.category_id WHERE transactions.user_id = ? AND transactions.step >= ? AND transactions.type = ? AND transactions.date >= ? AND transactions.date < ? GROUP BY COALESCE(c.name, 'other expense') ORDER BY total DESC`,
		userID, model.StepCompleteGuided, model.TypeExpense, start, end,
	).Scan(&rows).Error
	return rows, err
}
