package repository

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"strings"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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

func (r *TransactionRepository) FindByID(ctx context.Context, id uuid.UUID) (*model.Transaction, error) {
	var tx model.Transaction
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("id = ?", id).First(&tx).Error
	if err != nil {
		return nil, err
	}
	return &tx, nil
}

func (r *TransactionRepository) ListCompletedByMonth(ctx context.Context, userID, ledgerID uuid.UUID, year, month int) ([]model.Transaction, error) {
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	var items []model.Transaction
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("user_id = ? AND ledger_id = ? AND step >= ? AND date >= ? AND date < ?", userID, ledgerID, model.StepCompleteGuided, start, end).
		Order("date DESC, created_at DESC, id DESC").
		Find(&items).Error
	return items, err
}

func (r *TransactionRepository) ListCompletedByDateRange(ctx context.Context, userID, ledgerID uuid.UUID, start, end *time.Time) ([]model.Transaction, error) {
	return r.ListCompletedByDateRangeLimited(ctx, userID, ledgerID, start, end, 0)
}

func (r *TransactionRepository) ListCompletedByDateRangeLimited(ctx context.Context, userID, ledgerID uuid.UUID, start, end *time.Time, limit int) ([]model.Transaction, error) {
	return r.ListCompletedByDateRangeAndTag(ctx, userID, ledgerID, start, end, "", limit)
}

func (r *TransactionRepository) ListCompletedByDateRangeAndTag(ctx context.Context, userID, ledgerID uuid.UUID, start, end *time.Time, tag string, limit int) ([]model.Transaction, error) {
	q := r.db.WithContext(ctx).
		Preload("Category").
		Where("user_id = ? AND ledger_id = ? AND step >= ?", userID, ledgerID, model.StepCompleteGuided)

	if start != nil {
		q = q.Where("date >= ?", *start)
	}
	if end != nil {
		q = q.Where("date <= ?", *end)
	}
	if normTag := textutil.NormalizeTag(tag); normTag != "" {
		raw, _ := json.Marshal([]string{normTag})
		q = q.Where("tags @> ?::jsonb", string(raw))
	}
	if limit > 0 {
		q = q.Limit(limit)
	}

	var items []model.Transaction
	err := q.Order("date ASC, created_at ASC, id ASC").Find(&items).Error
	return items, err
}

// BulkUpdateCategory sets a category the user chose on their completed transactions among ids.
func (r *TransactionRepository) BulkUpdateCategory(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, categoryID uuid.UUID, txType model.TransactionType) (int64, []model.Transaction, error) {
	return r.bulkSetCategory(ctx, userID, ids, categoryID, txType, true)
}

// ReopenReview puts expenses back on the review list, in the given category.
func (r *TransactionRepository) ReopenReview(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, categoryID uuid.UUID) (int64, []model.Transaction, error) {
	return r.bulkSetCategory(ctx, userID, ids, categoryID, model.TypeExpense, false)
}

// ListToReview returns the ledger's newest expenses that the app left in otherCategoryID, or
// without a category, and the user has not looked at.
func (r *TransactionRepository) ListToReview(ctx context.Context, userID, ledgerID, otherCategoryID uuid.UUID, limit int) ([]model.Transaction, error) {
	var items []model.Transaction
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND ledger_id = ? AND type = ? AND step >= ? AND NOT reviewed", userID, ledgerID, model.TypeExpense, model.StepCompleteGuided).
		Where("category_id = ? OR category_id IS NULL", otherCategoryID).
		Order("date DESC, created_at DESC, id DESC").
		Limit(limit).
		Find(&items).Error
	return items, err
}

func (r *TransactionRepository) bulkSetCategory(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, categoryID uuid.UUID, txType model.TransactionType, reviewed bool) (int64, []model.Transaction, error) {
	var affected int64
	var updated []model.Transaction
	err := r.db.WithContext(ctx).Transaction(func(dbTx *gorm.DB) error {
		res := dbTx.Model(&model.Transaction{}).
			Where("user_id = ? AND id IN ? AND type = ? AND step >= ?", userID, ids, txType, model.StepCompleteGuided).
			Updates(map[string]any{"category_id": categoryID, "reviewed": reviewed})
		if res.Error != nil {
			return res.Error
		}
		affected = res.RowsAffected
		if affected > 0 {
			if err := dbTx.Preload("Category").
				Where("user_id = ? AND id IN ? AND type = ? AND step >= ?", userID, ids, txType, model.StepCompleteGuided).
				Find(&updated).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return affected, updated, err
}

// BulkDeleteByUserAndIDs moves the user's completed transactions among ids to Trash and returns the
// ids actually moved. The IOUs among debtIDs that were split from them go to Trash as well.
func (r *TransactionRepository) BulkDeleteByUserAndIDs(ctx context.Context, userID uuid.UUID, ids, debtIDs []uuid.UUID) ([]uuid.UUID, error) {
	var deletedIDs []uuid.UUID
	err := r.db.WithContext(ctx).Transaction(func(dbTx *gorm.DB) error {
		var deleted []model.Transaction
		if err := dbTx.Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
			Where("user_id = ? AND id IN ? AND step >= ?", userID, ids, model.StepCompleteGuided).
			Delete(&deleted).Error; err != nil {
			return err
		}
		deletedIDs = transactionIDs(deleted)
		if len(deletedIDs) == 0 || len(debtIDs) == 0 {
			return nil
		}
		return dbTx.
			Where("user_id = ? AND id IN ? AND split_transaction_id IN ?", userID, debtIDs, deletedIDs).
			Delete(&model.Debt{}).Error
	})
	return deletedIDs, err
}

func transactionIDs(txs []model.Transaction) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(txs))
	for _, tx := range txs {
		ids = append(ids, tx.ID)
	}
	return ids
}

func (r *TransactionRepository) FindRunning(ctx context.Context, userID uuid.UUID) (*model.Transaction, error) {
	var tx model.Transaction
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("user_id = ? AND step < ?", userID, model.StepCompleteGuided).
		Order("created_at DESC, id DESC").
		First(&tx).Error
	if err != nil {
		return nil, err
	}
	return &tx, nil
}

func (r *TransactionRepository) UpdateFields(ctx context.Context, id uuid.UUID, fields map[string]any) error {
	return r.db.WithContext(ctx).Model(&model.Transaction{}).Where("id = ?", id).Updates(fields).Error
}

// DeleteRunning removes the user's unfinished step-by-step entry. It never goes to Trash.
func (r *TransactionRepository) DeleteRunning(ctx context.Context, userID uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).Unscoped().
		Where("user_id = ? AND step < ?", userID, model.StepCompleteGuided).
		Delete(&model.Transaction{})
	return res.RowsAffected, res.Error
}

// DeleteByID moves a transaction to Trash.
func (r *TransactionRepository) DeleteByID(ctx context.Context, id uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).Delete(&model.Transaction{}, id)
	return res.RowsAffected, res.Error
}

func (r *TransactionRepository) ListAllCompleted(ctx context.Context) ([]model.Transaction, error) {
	var items []model.Transaction
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("step >= ?", model.StepCompleteGuided).
		Order("created_at ASC, id ASC").
		Find(&items).Error
	return items, err
}

func (r *TransactionRepository) FindInBatchesCompleted(ctx context.Context, batchSize int, fn func(batch []model.Transaction) error) error {
	if batchSize <= 0 {
		batchSize = 500
	}
	var batch []model.Transaction
	return r.db.WithContext(ctx).
		Preload("Category").
		Where("step >= ?", model.StepCompleteGuided).
		Order("created_at ASC, id ASC").
		FindInBatches(&batch, batchSize, func(_ *gorm.DB, _ int) error {
			return fn(batch)
		}).Error
}

func (r *TransactionRepository) FindExistingInvoiceNumbers(ctx context.Context, userID uuid.UUID, invoiceNumbers []string) (map[string]struct{}, error) {
	existing := make(map[string]struct{})
	if len(invoiceNumbers) == 0 {
		return existing, nil
	}
	var found []string
	if err := r.db.WithContext(ctx).
		Model(&model.Transaction{}).
		Where("user_id = ? AND step >= ? AND invoice_number IN ?", userID, model.StepCompleteGuided, invoiceNumbers).
		Pluck("invoice_number", &found).Error; err != nil {
		return nil, err
	}
	for _, inv := range found {
		existing[inv] = struct{}{}
	}
	return existing, nil
}

func (r *TransactionRepository) CreateBatch(ctx context.Context, items []model.Transaction) error {
	if len(items) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.CreateInBatches(items, 100).Error
	})
}

func (r *TransactionRepository) SearchCompleted(
	ctx context.Context,
	userID, ledgerID uuid.UUID,
	query string,
	txType *model.TransactionType,
	categoryID *uuid.UUID,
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
		Where("transactions.user_id = ? AND transactions.ledger_id = ? AND transactions.step >= ?", userID, ledgerID, model.StepCompleteGuided)

	if txType != nil {
		q = q.Where("transactions.type = ?", *txType)
	}
	if categoryID != nil {
		q = q.Where("transactions.category_id = ?", *categoryID)
	}
	if trimmed := strings.TrimSpace(query); trimmed != "" {
		pattern := "%" + textutil.EscapeLike(trimmed) + "%"
		q = q.Where(
			`(transactions.note ILIKE ? ESCAPE '\' OR transactions.tags::text ILIKE ? ESCAPE '\' OR categories.name ILIKE ? ESCAPE '\' OR categories.aliases::text ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern, pattern,
		)
	}

	var items []model.Transaction
	err := q.Order("transactions.date DESC, transactions.created_at DESC, transactions.id DESC").
		Limit(limit).
		Find(&items).Error
	return items, err
}

func (r *TransactionRepository) FindByUserAndInvoiceNumber(ctx context.Context, userID uuid.UUID, invoiceNumber string) (*model.Transaction, error) {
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

func (r *TransactionRepository) GetMonthlyAggregates(ctx context.Context, userID, ledgerID uuid.UUID, start, end time.Time) ([]MonthlyAggregateRow, error) {
	var rows []MonthlyAggregateRow
	err := r.db.WithContext(ctx).Raw(
		`SELECT EXTRACT(YEAR FROM date)::int AS year, EXTRACT(MONTH FROM date)::int AS month, type, COALESCE(SUM(amount), 0)::float8 AS total FROM transactions WHERE deleted_at IS NULL AND user_id = ? AND ledger_id = ? AND step >= ? AND date >= ? AND date < ? GROUP BY year, month, type ORDER BY year ASC, month ASC`,
		userID, ledgerID, model.StepCompleteGuided, start, end,
	).Scan(&rows).Error
	return rows, err
}

func (r *TransactionRepository) GetCategoryExpenseAggregates(ctx context.Context, userID, ledgerID uuid.UUID, start, end time.Time) ([]CategoryAggregateRow, error) {
	var rows []CategoryAggregateRow
	err := r.db.WithContext(ctx).Raw(
		`SELECT COALESCE(c.name, 'other expense') AS category_name, COALESCE(SUM(transactions.amount), 0)::float8 AS total FROM transactions LEFT JOIN categories c ON c.id = transactions.category_id WHERE transactions.deleted_at IS NULL AND transactions.user_id = ? AND transactions.ledger_id = ? AND transactions.step >= ? AND transactions.type = ? AND transactions.date >= ? AND transactions.date < ? GROUP BY COALESCE(c.name, 'other expense') ORDER BY total DESC`,
		userID, ledgerID, model.StepCompleteGuided, model.TypeExpense, start, end,
	).Scan(&rows).Error
	return rows, err
}

func (r *TransactionRepository) ListInvoicesByDateRange(ctx context.Context, userID, ledgerID uuid.UUID, start, end time.Time) ([]model.Transaction, error) {
	var items []model.Transaction
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("user_id = ? AND ledger_id = ? AND step >= ? AND invoice_number IS NOT NULL AND invoice_number <> '' AND date >= ? AND date < ?", userID, ledgerID, model.StepCompleteGuided, start, end).
		Order("date DESC, created_at DESC, id DESC").
		Find(&items).Error
	return items, err
}
