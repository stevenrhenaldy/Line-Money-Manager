package repository

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RecurringRepository struct {
	db *gorm.DB
}

func NewRecurringRepository(db *gorm.DB) *RecurringRepository {
	return &RecurringRepository{db: db}
}

// ListByLedger returns the recurring transactions of one of the user's ledgers.
func (r *RecurringRepository) ListByLedger(ctx context.Context, userID, ledgerID uuid.UUID) ([]model.RecurringTransaction, error) {
	var items []model.RecurringTransaction
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("user_id = ? AND ledger_id = ?", userID, ledgerID).
		Order("active DESC, next_run_date ASC, created_at DESC, id DESC").
		Find(&items).Error
	return items, err
}

// CountByUser returns how many recurring transactions the user has across all ledgers, active or not.
func (r *RecurringRepository) CountByUser(ctx context.Context, userID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&model.RecurringTransaction{}).
		Where("user_id = ?", userID).
		Count(&count).Error
	return count, err
}

func (r *RecurringRepository) Create(ctx context.Context, item *model.RecurringTransaction) error {
	if err := r.db.WithContext(ctx).Create(item).Error; err != nil {
		return err
	}
	return r.db.WithContext(ctx).Preload("Category").First(item, item.ID).Error
}

func (r *RecurringRepository) FindOwnedByID(ctx context.Context, userID, id uuid.UUID) (*model.RecurringTransaction, error) {
	var item model.RecurringTransaction
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("id = ? AND user_id = ?", id, userID).
		First(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *RecurringRepository) SetActiveOwned(ctx context.Context, userID, id uuid.UUID, active bool) error {
	res := r.db.WithContext(ctx).
		Model(&model.RecurringTransaction{}).
		Where("id = ? AND user_id = ?", id, userID).
		Updates(map[string]any{
			"active":     active,
			"updated_at": time.Now(),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *RecurringRepository) DeleteOwned(ctx context.Context, userID, id uuid.UUID) error {
	res := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&model.RecurringTransaction{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *RecurringRepository) ListDue(ctx context.Context, asOfDate time.Time) ([]model.RecurringTransaction, error) {
	var items []model.RecurringTransaction
	err := r.db.WithContext(ctx).
		Preload("User").
		Preload("User.Currency").
		Preload("Category").
		Where("active = ? AND next_run_date <= ?", true, asOfDate).
		Order("next_run_date ASC, created_at ASC, id ASC").
		Find(&items).Error
	return items, err
}

func (r *RecurringRepository) UpdateNextRunDate(ctx context.Context, id uuid.UUID, nextDate time.Time) error {
	return r.db.WithContext(ctx).
		Model(&model.RecurringTransaction{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"next_run_date": nextDate,
			"updated_at":    time.Now(),
		}).Error
}

func (r *RecurringRepository) ProcessDueAtomic(
	ctx context.Context,
	maxDate time.Time,
	eval func(rule model.RecurringTransaction) (shouldRun bool, tx *model.Transaction, nextRun time.Time),
) ([]model.Transaction, error) {
	var created []model.Transaction
	err := r.db.WithContext(ctx).Transaction(func(txDB *gorm.DB) error {
		var rules []model.RecurringTransaction
		if err := txDB.
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Preload("User").
			Preload("User.Currency").
			Preload("Category").
			Where("active = ? AND next_run_date <= ?", true, maxDate).
			Order("next_run_date ASC, created_at ASC, id ASC").
			Find(&rules).Error; err != nil {
			return err
		}

		for i, rule := range rules {
			shouldRun, newTx, nextRun := eval(rule)
			if !shouldRun {
				continue
			}

			sp := fmt.Sprintf("sp_recurring_%d", i)
			if err := txDB.SavePoint(sp).Error; err != nil {
				return err
			}

			if newTx != nil {
				if err := txDB.Create(newTx).Error; err != nil {
					_ = txDB.RollbackTo(sp).Error
					continue
				}
			}

			if err := txDB.Model(&model.RecurringTransaction{}).
				Where("id = ?", rule.ID).
				Updates(map[string]any{
					"next_run_date": nextRun,
					"updated_at":    time.Now(),
				}).Error; err != nil {
				_ = txDB.RollbackTo(sp).Error
				continue
			}

			if newTx != nil {
				created = append(created, *newTx)
			}
		}
		return nil
	})
	return created, err
}
