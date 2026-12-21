package repository

import (
	"context"
	"github.com/google/uuid"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
)

// ledgerListCap bounds a ledger listing; the service limits creation well below it.
const ledgerListCap = 100

type LedgerRepository struct {
	db *gorm.DB
}

func NewLedgerRepository(db *gorm.DB) *LedgerRepository {
	return &LedgerRepository{db: db}
}

// ListByUser returns the user's ledgers, oldest first, archived ones included.
func (r *LedgerRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]model.Ledger, error) {
	var items []model.Ledger
	err := r.db.WithContext(ctx).
		Preload("Currency").
		Where("user_id = ?", userID).
		Order("created_at ASC, id ASC").
		Limit(ledgerListCap).
		Find(&items).Error
	return items, err
}

// FindOwned returns a ledger only if it belongs to the user (gorm.ErrRecordNotFound otherwise).
func (r *LedgerRepository) FindOwned(ctx context.Context, userID, ledgerID uuid.UUID) (*model.Ledger, error) {
	var item model.Ledger
	err := r.db.WithContext(ctx).
		Preload("Currency").
		Where("id = ? AND user_id = ?", ledgerID, userID).
		First(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindByCurrencyCode returns the user's first unarchived ledger in a currency,
// preferring preferID (the active ledger) when it matches.
func (r *LedgerRepository) FindByCurrencyCode(ctx context.Context, userID uuid.UUID, code string, preferID uuid.UUID) (*model.Ledger, error) {
	var item model.Ledger
	err := r.db.WithContext(ctx).
		Preload("Currency").
		Joins("JOIN currencies ON currencies.id = ledgers.currency_id").
		Where("ledgers.user_id = ? AND ledgers.archived = FALSE AND currencies.code = ?", userID, code).
		Order(gorm.Expr("ledgers.id = ? DESC, ledgers.id ASC", preferID)).
		First(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// CountByUser counts all of the user's ledgers, archived ones included.
func (r *LedgerRepository) CountByUser(ctx context.Context, userID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Ledger{}).Where("user_id = ?", userID).Count(&count).Error
	return count, err
}

func (r *LedgerRepository) Create(ctx context.Context, ledger *model.Ledger) error {
	return r.db.WithContext(ctx).Create(ledger).Error
}

// LedgerUpdate holds the editable ledger fields.
type LedgerUpdate struct {
	Name       string
	CurrencyID uuid.UUID
	Archived   bool
	HideCents  bool
}

// UpdateOwned updates a ledger that belongs to the user and returns the reloaded row.
func (r *LedgerRepository) UpdateOwned(ctx context.Context, userID, ledgerID uuid.UUID, u LedgerUpdate) (*model.Ledger, error) {
	res := r.db.WithContext(ctx).Model(&model.Ledger{}).
		Where("id = ? AND user_id = ?", ledgerID, userID).
		Updates(map[string]any{
			"name":        u.Name,
			"currency_id": u.CurrencyID,
			"archived":    u.Archived,
			"hide_cents":  u.HideCents,
			"updated_at":  time.Now(),
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return r.FindOwned(ctx, userID, ledgerID)
}
