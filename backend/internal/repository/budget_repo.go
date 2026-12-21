package repository

import (
	"context"
	"github.com/google/uuid"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/idgen"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
)

type BudgetRepository struct {
	db *gorm.DB
}

func NewBudgetRepository(db *gorm.DB) *BudgetRepository {
	return &BudgetRepository{db: db}
}

// ListByLedger returns the budgets of one of the user's ledgers.
func (r *BudgetRepository) ListByLedger(ctx context.Context, userID, ledgerID uuid.UUID) ([]model.Budget, error) {
	var items []model.Budget
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("user_id = ? AND ledger_id = ?", userID, ledgerID).
		Order("category_id NULLS FIRST, created_at ASC, id ASC").
		Find(&items).Error
	return items, err
}

func (r *BudgetRepository) Upsert(ctx context.Context, userID, ledgerID uuid.UUID, categoryID *uuid.UUID, amount float64) (*model.Budget, error) {
	var id uuid.UUID
	newID := idgen.New()
	if categoryID == nil {
		if err := r.db.WithContext(ctx).Raw(
			`INSERT INTO budgets (id, user_id, ledger_id, category_id, amount, created_at, updated_at)
			 VALUES (?, ?, ?, NULL, ?, NOW(), NOW())
			 ON CONFLICT (ledger_id) WHERE category_id IS NULL
			 DO UPDATE SET amount = EXCLUDED.amount, updated_at = NOW()
			 RETURNING id`,
			newID, userID, ledgerID, amount,
		).Row().Scan(&id); err != nil {
			return nil, err
		}
	} else {
		if err := r.db.WithContext(ctx).Raw(
			`INSERT INTO budgets (id, user_id, ledger_id, category_id, amount, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, NOW(), NOW())
			 ON CONFLICT (ledger_id, category_id) WHERE category_id IS NOT NULL
			 DO UPDATE SET amount = EXCLUDED.amount, updated_at = NOW()
			 RETURNING id`,
			newID, userID, ledgerID, *categoryID, amount,
		).Row().Scan(&id); err != nil {
			return nil, err
		}
	}

	var item model.Budget
	if err := r.db.WithContext(ctx).Preload("Category").Where("id = ?", id).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *BudgetRepository) DeleteOwned(ctx context.Context, userID, id uuid.UUID) error {
	res := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&model.Budget{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
