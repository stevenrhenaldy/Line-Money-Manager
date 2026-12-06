package repository

import (
	"context"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"gorm.io/gorm"
)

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
