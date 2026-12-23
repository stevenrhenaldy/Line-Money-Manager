package repository

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrDebtAlreadySettled      = errors.New("debt is already settled")
	ErrPaymentExceedsRemaining = errors.New("payment amount exceeds remaining balance")
	ErrSplitHasPayments        = errors.New("an IOU of this split already has a payment")
	ErrDebtAmountBelowPaid     = errors.New("amount cannot be less than what has already been paid")
)

// DebtUpdate holds the editable fields of an IOU.
type DebtUpdate struct {
	Direction       string
	Counterparty    string
	CounterpartyKey string
	Amount          float64
	Date            time.Time
	DueDate         *time.Time
	Note            string
}

type DebtRepository struct {
	db *gorm.DB
}

func NewDebtRepository(db *gorm.DB) *DebtRepository {
	return &DebtRepository{db: db}
}

// ListByLedger returns the IOUs of one of the user's ledgers, filtered by status.
func (r *DebtRepository) ListByLedger(ctx context.Context, userID, ledgerID uuid.UUID, status string) ([]model.Debt, error) {
	q := r.db.WithContext(ctx).
		Preload("Payments", func(tx *gorm.DB) *gorm.DB {
			return tx.Order("date DESC, created_at DESC, id DESC")
		}).
		Where("user_id = ? AND ledger_id = ?", userID, ledgerID)

	switch status {
	case "open":
		q = q.Where("status IN ?", []string{model.DebtStatusOpen, model.DebtStatusPartial})
	case "settled":
		q = q.Where("status = ?", model.DebtStatusSettled)
	}

	var debts []model.Debt
	err := q.Order("date DESC, created_at DESC, id DESC").Find(&debts).Error
	return debts, err
}

func (r *DebtRepository) FindByIDAndUser(ctx context.Context, id, userID uuid.UUID) (*model.Debt, error) {
	var d model.Debt
	err := r.db.WithContext(ctx).
		Preload("Payments", func(tx *gorm.DB) *gorm.DB {
			return tx.Order("date DESC, created_at DESC, id DESC")
		}).
		Where("id = ? AND user_id = ?", id, userID).
		First(&d).Error
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *DebtRepository) FindOpenByCounterparty(ctx context.Context, userID, ledgerID uuid.UUID, counterpartyKey string) ([]model.Debt, error) {
	var debts []model.Debt
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND ledger_id = ? AND counterparty_key = ? AND status IN ?", userID, ledgerID, counterpartyKey, []string{model.DebtStatusOpen, model.DebtStatusPartial}).
		Order("date ASC, created_at ASC, id ASC").
		Find(&debts).Error
	return debts, err
}

func (r *DebtRepository) Create(ctx context.Context, debt *model.Debt) error {
	return r.db.WithContext(ctx).Create(debt).Error
}

// applyPayment locks an owned IOU, adds a payment and updates its balance. It must run inside
// a transaction. It returns the IOU as it was before the payment, and the amount applied.
func applyPayment(
	tx *gorm.DB,
	userID, debtID uuid.UUID,
	amount float64,
	settleAll bool,
	date time.Time,
	note string,
) (*model.Debt, float64, error) {
	var debt model.Debt
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND user_id = ?", debtID, userID).
		First(&debt).Error; err != nil {
		return nil, 0, err
	}

	remaining := money.Round2(debt.Amount - debt.PaidAmount)
	if remaining <= 0 || debt.Status == model.DebtStatusSettled {
		return nil, 0, ErrDebtAlreadySettled
	}

	applied := remaining
	if !settleAll {
		applied = money.Round2(amount)
		if applied <= 0 || applied > remaining+0.0001 {
			return nil, 0, ErrPaymentExceedsRemaining
		}
		if applied > remaining {
			applied = remaining
		}
	}

	payment := model.DebtPayment{
		DebtID: debt.ID,
		UserID: userID,
		Amount: applied,
		Date:   date,
		Note:   note,
	}
	if err := tx.Create(&payment).Error; err != nil {
		return nil, 0, err
	}

	newPaid := money.Round2(debt.PaidAmount + applied)
	newStatus := model.DebtStatusPartial
	if money.Round2(debt.Amount-newPaid) <= 0.0001 {
		newPaid = debt.Amount
		newStatus = model.DebtStatusSettled
	}

	if err := tx.Model(&model.Debt{}).
		Where("id = ? AND user_id = ?", debt.ID, userID).
		Updates(map[string]any{
			"paid_amount": newPaid,
			"status":      newStatus,
			"updated_at":  gorm.Expr("NOW()"),
		}).Error; err != nil {
		return nil, 0, err
	}
	return &debt, applied, nil
}

func (r *DebtRepository) RecordPayment(
	ctx context.Context,
	userID, debtID uuid.UUID,
	amount float64,
	settleAll bool,
	date time.Time,
	note string,
) (*model.Debt, float64, error) {
	var applied float64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		_, applied, err = applyPayment(tx, userID, debtID, amount, settleAll, date, note)
		return err
	})
	if err != nil {
		return nil, 0, err
	}

	reloaded, err := r.FindByIDAndUser(ctx, debtID, userID)
	if err != nil {
		return nil, applied, err
	}
	return reloaded, applied, nil
}

// SettleAsExpense settles an owned IOU in full and saves the expense that newExpense builds
// from it and the settled amount. Both are saved together or not at all.
func (r *DebtRepository) SettleAsExpense(
	ctx context.Context,
	userID, debtID uuid.UUID,
	date time.Time,
	paymentNote string,
	newExpense func(debt *model.Debt, settled float64) *model.Transaction,
) (*model.Debt, *model.Transaction, error) {
	var expense *model.Transaction
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		debt, settled, err := applyPayment(tx, userID, debtID, 0, true, date, paymentNote)
		if err != nil {
			return err
		}
		expense = newExpense(debt, settled)
		// The category already exists; only its ID is saved.
		return tx.Omit("Category").Create(expense).Error
	})
	if err != nil {
		return nil, nil, err
	}

	reloaded, err := r.FindByIDAndUser(ctx, debtID, userID)
	if err != nil {
		return nil, nil, err
	}
	return reloaded, expense, nil
}

// Update edits an owned IOU under a row lock and recomputes its status from the new amount.
func (r *DebtRepository) Update(ctx context.Context, userID, debtID uuid.UUID, u DebtUpdate) (*model.Debt, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var debt model.Debt
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ?", debtID, userID).
			First(&debt).Error; err != nil {
			return err
		}

		amount := money.Round2(u.Amount)
		paid := money.Round2(debt.PaidAmount)
		if amount+0.0001 < paid {
			return ErrDebtAmountBelowPaid
		}

		return tx.Model(&model.Debt{}).
			Where("id = ? AND user_id = ?", debt.ID, userID).
			Updates(map[string]any{
				"direction":        u.Direction,
				"counterparty":     u.Counterparty,
				"counterparty_key": u.CounterpartyKey,
				"amount":           amount,
				"date":             u.Date,
				"due_date":         u.DueDate,
				"note":             u.Note,
				"status":           model.DebtStatusFor(amount, paid),
				"updated_at":       gorm.Expr("NOW()"),
			}).Error
	})
	if err != nil {
		return nil, err
	}
	return r.FindByIDAndUser(ctx, debtID, userID)
}

func (r *DebtRepository) DeleteByIDAndUser(ctx context.Context, id, userID uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&model.Debt{})
	return res.RowsAffected, res.Error
}

// CreateSplit saves the user's own share of a bill and the IOUs for the other shares.
// All are saved together or not at all.
func (r *DebtRepository) CreateSplit(ctx context.Context, expense *model.Transaction, debts []model.Debt) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The category already exists; only its ID is saved.
		if err := tx.Omit("Category").Create(expense).Error; err != nil {
			return err
		}
		for i := range debts {
			debts[i].SplitTransactionID = &expense.ID
		}
		return tx.Create(&debts).Error
	})
}

// DeleteSplit removes the expense of an owned split and its remaining IOUs. It refuses when
// someone has already paid, so that no payment is lost.
func (r *DebtRepository) DeleteSplit(ctx context.Context, userID, expenseID uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var expense model.Transaction
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ?", expenseID, userID).
			First(&expense).Error; err != nil {
			return err
		}

		var debts []model.Debt
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("split_transaction_id = ? AND user_id = ?", expenseID, userID).
			Find(&debts).Error; err != nil {
			return err
		}
		for _, d := range debts {
			if d.PaidAmount > 0 {
				return ErrSplitHasPayments
			}
		}

		if err := tx.Where("split_transaction_id = ? AND user_id = ?", expenseID, userID).
			Delete(&model.Debt{}).Error; err != nil {
			return err
		}
		return tx.Delete(&expense).Error
	})
}
