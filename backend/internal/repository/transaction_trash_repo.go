package repository

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Trash for transactions. Default GORM queries skip transactions in Trash (deleted_at IS NOT
// NULL). The methods below use Unscoped() and filter on deleted_at explicitly; raw SQL on the
// transactions table must do the same.

// ListTrash returns the newest trashed transactions of one of the user's ledgers, and how many
// there are in all.
func (r *TransactionRepository) ListTrash(ctx context.Context, userID, ledgerID uuid.UUID, limit int) ([]model.Transaction, int64, error) {
	inTrash := func() *gorm.DB {
		return r.db.WithContext(ctx).Unscoped().Model(&model.Transaction{}).
			Where("user_id = ? AND ledger_id = ? AND deleted_at IS NOT NULL", userID, ledgerID)
	}

	var total int64
	if err := inTrash().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.Transaction
	err := inTrash().Preload("Category").Order("deleted_at DESC, id DESC").Limit(limit).Find(&items).Error
	return items, total, err
}

// RestoreTrashed takes the user's transactions among ids out of Trash, with the IOUs that went to
// Trash with them, and returns the transactions.
func (r *TransactionRepository) RestoreTrashed(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) ([]model.Transaction, error) {
	var restored []model.Transaction
	err := r.db.WithContext(ctx).Transaction(func(dbTx *gorm.DB) error {
		var rows []model.Transaction
		if err := dbTx.Unscoped().Model(&rows).
			Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
			Where("user_id = ? AND id IN ? AND deleted_at IS NOT NULL", userID, ids).
			Update("deleted_at", nil).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		restoredIDs := transactionIDs(rows)
		if err := dbTx.Unscoped().Model(&model.Debt{}).
			Where("user_id = ? AND split_transaction_id IN ? AND deleted_at IS NOT NULL", userID, restoredIDs).
			Update("deleted_at", nil).Error; err != nil {
			return err
		}
		return dbTx.Preload("Category").Where("id IN ?", restoredIDs).Find(&restored).Error
	})
	return restored, err
}

// CountTrashedDebts returns how many IOUs went to Trash with each of the user's transactions.
func (r *TransactionRepository) CountTrashedDebts(ctx context.Context, userID uuid.UUID, transactionIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	var rows []struct {
		SplitTransactionID uuid.UUID
		Total              int
	}
	err := r.db.WithContext(ctx).Unscoped().Model(&model.Debt{}).
		Select("split_transaction_id, COUNT(*) AS total").
		Where("user_id = ? AND split_transaction_id IN ? AND deleted_at IS NOT NULL", userID, transactionIDs).
		Group("split_transaction_id").
		Scan(&rows).Error
	counts := make(map[uuid.UUID]int, len(rows))
	for _, row := range rows {
		counts[row.SplitTransactionID] = row.Total
	}
	return counts, err
}

// DeleteTrashed removes one of the user's transactions for good, but only if it is in Trash.
func (r *TransactionRepository) DeleteTrashed(ctx context.Context, userID, id uuid.UUID) (int64, []model.TransactionPhoto, error) {
	return r.removeForever(ctx, "id = ? AND user_id = ? AND deleted_at IS NOT NULL", id, userID)
}

// EmptyTrash removes every trashed transaction of one of the user's ledgers for good.
func (r *TransactionRepository) EmptyTrash(ctx context.Context, userID, ledgerID uuid.UUID) (int64, []model.TransactionPhoto, error) {
	return r.removeForever(ctx, "user_id = ? AND ledger_id = ? AND deleted_at IS NOT NULL", userID, ledgerID)
}

// PurgeTrashedBefore removes the transactions of all users that were moved to Trash before
// cutoff. Several servers can run it at once.
func (r *TransactionRepository) PurgeTrashedBefore(ctx context.Context, cutoff time.Time) (int64, []model.TransactionPhoto, error) {
	return r.removeForever(ctx, "deleted_at IS NOT NULL AND deleted_at < ?", cutoff)
}

// removeForever deletes the matching trashed transactions and the IOUs that went to Trash with
// them. Deleting a transaction clears split_transaction_id on its IOUs, so a trashed IOU without
// one has nothing left to come back with. IOUs that are not in Trash always stay.
//
// It returns how many transactions were deleted, and their photos, whose files are still there.
func (r *TransactionRepository) removeForever(ctx context.Context, trashed string, args ...any) (int64, []model.TransactionPhoto, error) {
	var deleted []model.Transaction
	var photos []model.TransactionPhoto
	err := r.db.WithContext(ctx).Transaction(func(dbTx *gorm.DB) error {
		matching := dbTx.Unscoped().Model(&model.Transaction{}).Select("id").Where(trashed, args...)
		if err := dbTx.Where("transaction_id IN (?)", matching).Find(&photos).Error; err != nil {
			return err
		}
		if err := dbTx.Unscoped().Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
			Where(trashed, args...).Delete(&deleted).Error; err != nil {
			return err
		}
		return dbTx.Unscoped().
			Where("deleted_at IS NOT NULL AND split_transaction_id IS NULL").
			Delete(&model.Debt{}).Error
	})
	if err != nil {
		return 0, nil, err
	}
	// A transaction can be restored between the two queries, and must keep its photos.
	gone := idSet(transactionIDs(deleted))
	photos = slices.DeleteFunc(photos, func(photo model.TransactionPhoto) bool { return !gone[photo.TransactionID] })
	return int64(len(deleted)), photos, nil
}

// CategoryState is the category some transactions had before a bulk change.
type CategoryState struct {
	CategoryID *uuid.UUID
	Reviewed   bool
	IDs        []uuid.UUID
}

// ListByIDs returns the user's completed transactions of one type among ids.
func (r *TransactionRepository) ListByIDs(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, txType model.TransactionType) ([]model.Transaction, error) {
	var items []model.Transaction
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND id IN ? AND type = ? AND step >= ?", userID, ids, txType, model.StepCompleteGuided).
		Find(&items).Error
	return items, err
}

// RestoreCategories puts the user's transactions of one type back in the categories they had.
// All are changed together or not at all.
func (r *TransactionRepository) RestoreCategories(ctx context.Context, userID uuid.UUID, txType model.TransactionType, states []CategoryState) ([]model.Transaction, error) {
	var updated []model.Transaction
	err := r.db.WithContext(ctx).Transaction(func(dbTx *gorm.DB) error {
		var all []uuid.UUID
		for _, state := range states {
			if err := dbTx.Model(&model.Transaction{}).
				Where("user_id = ? AND id IN ? AND type = ?", userID, state.IDs, txType).
				Updates(map[string]any{"category_id": state.CategoryID, "reviewed": state.Reviewed}).Error; err != nil {
				return err
			}
			all = append(all, state.IDs...)
		}
		return dbTx.Preload("Category").
			Where("user_id = ? AND id IN ? AND type = ?", userID, all, txType).
			Find(&updated).Error
	})
	return updated, err
}
