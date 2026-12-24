package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrSplitHasPayments = errors.New("an IOU of this split already has a payment")
	ErrAlreadySplit     = errors.New("this transaction is already split")
	ErrNotAnExpense     = errors.New("only an expense can be split")
	ErrSplitChanged     = errors.New("this transaction changed too much since it was split; edit it instead")
)

// CreateSplit saves the user's own share of a bill and the IOUs for the other shares.
// All are saved together or not at all.
func (r *DebtRepository) CreateSplit(ctx context.Context, expense *model.Transaction, debts []model.Debt) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The category already exists; only its ID is saved.
		if err := tx.Omit("Category").Create(expense).Error; err != nil {
			return err
		}
		return createSplitDebts(tx, expense.ID, debts)
	})
}

func createSplitDebts(tx *gorm.DB, expenseID uuid.UUID, debts []model.Debt) error {
	for i := range debts {
		debts[i].SplitTransactionID = &expenseID
	}
	return tx.Create(&debts).Error
}

// DeleteSplit moves the expense of an owned split to Trash together with its IOUs. It refuses when
// someone has already paid, and when the expense is no longer split.
func (r *DebtRepository) DeleteSplit(ctx context.Context, userID, expenseID uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		expense, err := lockTransaction(tx, userID, expenseID)
		if err != nil {
			return err
		}
		debts, err := lockUnpaidSplitDebts(tx, expense)
		if err != nil {
			return err
		}
		if len(debts) == 0 {
			// The LINE button for this stays in the chat, long after the split was taken back.
			return gorm.ErrRecordNotFound
		}
		if err := tx.Delete(&debts).Error; err != nil {
			return err
		}
		return tx.Delete(expense).Error
	})
}

// SplitExisting turns an owned expense into the user's share of a bill. While the expense is
// locked, share returns the user's share and the IOUs for the rest.
func (r *DebtRepository) SplitExisting(
	ctx context.Context,
	userID, expenseID uuid.UUID,
	share func(expense *model.Transaction) (own float64, debts []model.Debt, err error),
) (*model.Transaction, []model.Debt, error) {
	var expense *model.Transaction
	var debts []model.Debt
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		if expense, err = lockTransaction(tx, userID, expenseID); err != nil {
			return err
		}
		if expense.Type != model.TypeExpense {
			return ErrNotAnExpense
		}
		var existing int64
		if err := tx.Model(&model.Debt{}).
			Where("split_transaction_id = ? AND user_id = ?", expenseID, userID).
			Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return ErrAlreadySplit
		}
		own, shares, err := share(expense)
		if err != nil {
			return err
		}
		debts = shares
		if err := createSplitDebts(tx, expense.ID, debts); err != nil {
			return err
		}
		return setAmount(tx, expense, own)
	})
	if err != nil {
		return nil, nil, err
	}
	return expense, debts, nil
}

// MergeSplit takes a split back but keeps its expense: the IOUs are removed and their amounts are
// added to the expense again. It refuses when someone has already paid.
func (r *DebtRepository) MergeSplit(ctx context.Context, userID, expenseID uuid.UUID) (*model.Transaction, error) {
	var expense *model.Transaction
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		if expense, err = lockTransaction(tx, userID, expenseID); err != nil {
			return err
		}
		debts, err := lockUnpaidSplitDebts(tx, expense)
		if err != nil {
			return err
		}
		if len(debts) == 0 {
			return gorm.ErrRecordNotFound
		}
		total := money.FromFloat(expense.Amount)
		for _, debt := range debts {
			// Amounts of another ledger can be in another currency, and an income or money the
			// user borrowed cannot be part of the bill.
			if expense.Type != model.TypeExpense || debt.LedgerID != expense.LedgerID || debt.Direction != model.DebtDirectionLent {
				return ErrSplitChanged
			}
			total += money.FromFloat(debt.Amount)
		}
		if err := tx.Unscoped().Delete(&debts).Error; err != nil {
			return err
		}
		return setAmount(tx, expense, total.Float64())
	})
	return expense, err
}

// setAmount saves a new amount and loads the category, which the search index needs.
func setAmount(tx *gorm.DB, expense *model.Transaction, amount float64) error {
	if err := tx.Model(expense).Update("amount", amount).Error; err != nil {
		return err
	}
	return tx.Preload("Category").First(expense).Error
}

// ListSplitDebts returns the IOUs that were split from the user's transactions among ids.
func (r *DebtRepository) ListSplitDebts(ctx context.Context, userID uuid.UUID, transactionIDs []uuid.UUID) ([]model.Debt, error) {
	var debts []model.Debt
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND split_transaction_id IN ?", userID, transactionIDs).
		Order("date DESC, split_transaction_id, id").
		Find(&debts).Error
	return debts, err
}

// lockTransaction loads an owned, completed transaction and locks it. It must run inside a
// transaction.
func lockTransaction(tx *gorm.DB, userID, id uuid.UUID) (*model.Transaction, error) {
	var expense model.Transaction
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND user_id = ? AND step >= ?", id, userID, model.StepCompleteGuided).
		First(&expense).Error
	return &expense, err
}

// lockUnpaidSplitDebts locks and returns the IOUs split from expense, or returns
// ErrSplitHasPayments when any of them has a payment.
func lockUnpaidSplitDebts(tx *gorm.DB, expense *model.Transaction) ([]model.Debt, error) {
	var debts []model.Debt
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("split_transaction_id = ? AND user_id = ?", expense.ID, expense.UserID).
		Find(&debts).Error; err != nil {
		return nil, err
	}
	for _, debt := range debts {
		if debt.PaidAmount > 0 {
			return nil, ErrSplitHasPayments
		}
	}
	return debts, nil
}
