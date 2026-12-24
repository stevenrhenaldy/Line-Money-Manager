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
// a transaction. It returns the IOU as it was before the payment, and the payment.
func applyPayment(
	tx *gorm.DB,
	userID, debtID uuid.UUID,
	amount float64,
	settleAll bool,
	date time.Time,
	note string,
) (*model.Debt, *model.DebtPayment, error) {
	var debt model.Debt
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND user_id = ?", debtID, userID).
		First(&debt).Error; err != nil {
		return nil, nil, err
	}

	remaining := money.Round2(debt.Amount - debt.PaidAmount)
	if remaining <= 0 || debt.Status == model.DebtStatusSettled {
		return nil, nil, ErrDebtAlreadySettled
	}

	applied := remaining
	if !settleAll {
		applied = money.Round2(amount)
		if applied <= 0 || applied > remaining+0.0001 {
			return nil, nil, ErrPaymentExceedsRemaining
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
		return nil, nil, err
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
		return nil, nil, err
	}
	return &debt, &payment, nil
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
		_, payment, err := applyPayment(tx, userID, debtID, amount, settleAll, date, note)
		if err != nil {
			return err
		}
		applied = payment.Amount
		return nil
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
		debt, payment, err := applyPayment(tx, userID, debtID, 0, true, date, paymentNote)
		if err != nil {
			return err
		}
		expense = newExpense(debt, payment.Amount)
		// The category already exists; only its ID is saved.
		if err := tx.Omit("Category").Create(expense).Error; err != nil {
			return err
		}
		return tx.Model(payment).Update("expense_id", expense.ID).Error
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

// UndoPayment removes one payment of an owned IOU and works out its balance again. An expense
// recorded with the payment moves to Trash, and its id is returned so search can drop it.
func (r *DebtRepository) UndoPayment(ctx context.Context, userID, debtID, paymentID uuid.UUID) (*model.Debt, *uuid.UUID, error) {
	var trashedExpense *uuid.UUID
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var debt model.Debt
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ?", debtID, userID).
			First(&debt).Error; err != nil {
			return err
		}
		var payment model.DebtPayment
		if err := tx.Where("id = ? AND debt_id = ? AND user_id = ?", paymentID, debt.ID, userID).
			First(&payment).Error; err != nil {
			return err
		}
		if err := tx.Delete(&payment).Error; err != nil {
			return err
		}

		paid := money.Round2(debt.PaidAmount - payment.Amount)
		if paid < 0 {
			paid = 0
		}
		if err := tx.Model(&model.Debt{}).
			Where("id = ? AND user_id = ?", debt.ID, userID).
			Updates(map[string]any{
				"paid_amount": paid,
				"status":      model.DebtStatusFor(debt.Amount, paid),
				"updated_at":  gorm.Expr("NOW()"),
			}).Error; err != nil {
			return err
		}

		if payment.ExpenseID == nil {
			return nil
		}
		res := tx.Where("id = ? AND user_id = ?", *payment.ExpenseID, userID).Delete(&model.Transaction{})
		if res.Error == nil && res.RowsAffected > 0 {
			trashedExpense = payment.ExpenseID
		}
		return res.Error
	})
	if err != nil {
		return nil, nil, err
	}

	reloaded, err := r.FindByIDAndUser(ctx, debtID, userID)
	if err != nil {
		return nil, nil, err
	}
	return reloaded, trashedExpense, nil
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

// DeleteByIDAndUser removes an owned IOU for good. One that is in Trash with its expense stays.
func (r *DebtRepository) DeleteByIDAndUser(ctx context.Context, id, userID uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).Unscoped().
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", id, userID).
		Delete(&model.Debt{})
	return res.RowsAffected, res.Error
}
