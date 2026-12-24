package repository

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const userCacheTTL = 10 * time.Minute

type UserRepository struct {
	db    *gorm.DB
	cache *database.Cache
}

func NewUserRepository(db *gorm.DB, cache *database.Cache) *UserRepository {
	return &UserRepository{db: db, cache: cache}
}

// Cache keys carry a version so entries cached with an older User shape (before
// ledgers, before the LINE ledger, before email, before receipt photos) are never read.
func userLineCacheKey(lineUserID string) string {
	return fmt.Sprintf("user:v6:line:%s", lineUserID)
}

func userIDCacheKey(id uuid.UUID) string {
	return fmt.Sprintf("user:v6:id:%s", id)
}

// loadUser reads a user with their language and currencies, giving them an active
// ledger first if they have none, so every loaded user can read and write ledger data.
func (r *UserRepository) loadUser(ctx context.Context, where string, arg any) (*model.User, error) {
	query := func() (*model.User, error) {
		var u model.User
		err := r.db.WithContext(ctx).
			Preload("Language").
			Preload("Currency").
			Preload("ActiveLedger.Currency").
			Preload("LineLedger.Currency").
			Where(where, arg).
			First(&u).Error
		return &u, err
	}
	u, err := query()
	if err != nil || u.ActiveLedgerID != nil {
		return u, err
	}
	if err := r.EnsureActiveLedger(ctx, u.ID); err != nil {
		return nil, err
	}
	return query()
}

func (r *UserRepository) CreateOrGetByLineID(ctx context.Context, lineUserID, displayName, pictureURL string) (*model.User, error) {
	u := &model.User{
		LineUserID:  lineUserID,
		DisplayName: displayName,
		PictureURL:  pictureURL,
	}
	err := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "line_user_id"}},
		DoNothing: true,
	}).Create(u).Error
	if err != nil {
		return nil, err
	}
	_ = r.cache.Delete(ctx, userLineCacheKey(lineUserID))
	return r.FindByLineID(ctx, lineUserID)
}

// EnsureActiveLedger gives the user an active ledger if they have none: their first
// unarchived ledger, or a new default ledger in their onboarding currency.
// The user row is locked so concurrent logins cannot create two default ledgers.
func (r *UserRepository) EnsureActiveLedger(ctx context.Context, userID uuid.UUID) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", userID).First(&user).Error; err != nil {
			return err
		}
		if user.ActiveLedgerID != nil {
			return nil
		}

		var ledger model.Ledger
		err := tx.Where("user_id = ? AND archived = FALSE", userID).Order("created_at ASC, id ASC").First(&ledger).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ledger = model.Ledger{UserID: userID, CurrencyID: user.CurrencyID}
			err = tx.Create(&ledger).Error
		}
		if err != nil {
			return err
		}
		updates := map[string]any{"active_ledger_id": ledger.ID}
		if user.LineLedgerID == nil {
			updates["line_ledger_id"] = ledger.ID
		}
		return tx.Model(&model.User{}).Where("id = ?", userID).Updates(updates).Error
	})
	if err != nil {
		return err
	}
	r.Invalidate(ctx, userID)
	return nil
}

// SetActiveLedger switches the user's active ledger. The caller must have checked
// that the ledger belongs to the user and is not archived.
func (r *UserRepository) SetActiveLedger(ctx context.Context, userID, ledgerID uuid.UUID) error {
	if err := r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).
		Updates(map[string]any{"active_ledger_id": ledgerID, "updated_at": time.Now()}).Error; err != nil {
		return err
	}
	r.Invalidate(ctx, userID)
	return nil
}

// SetLineLedger sets the ledger LINE chat saves to. The caller must have checked that
// the ledger belongs to the user and is not archived.
func (r *UserRepository) SetLineLedger(ctx context.Context, userID, ledgerID uuid.UUID) error {
	if err := r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).
		Updates(map[string]any{"line_ledger_id": ledgerID, "updated_at": time.Now()}).Error; err != nil {
		return err
	}
	r.Invalidate(ctx, userID)
	return nil
}

// Invalidate drops the cached copies of a user, e.g. after their active ledger changed.
func (r *UserRepository) Invalidate(ctx context.Context, userID uuid.UUID) {
	var lineUserID string
	_ = r.db.WithContext(ctx).Model(&model.User{}).Select("line_user_id").Where("id = ?", userID).Take(&lineUserID).Error
	keys := []string{userIDCacheKey(userID)}
	if lineUserID != "" {
		keys = append(keys, userLineCacheKey(lineUserID))
	}
	_ = r.cache.Delete(ctx, keys...)
}

func (r *UserRepository) FindByLineID(ctx context.Context, lineUserID string) (*model.User, error) {
	var cached model.User
	if hit, err := r.cache.GetJSON(ctx, userLineCacheKey(lineUserID), &cached); err == nil && hit {
		return &cached, nil
	}

	u, err := r.loadUser(ctx, "line_user_id = ?", lineUserID)
	if err != nil {
		return nil, err
	}

	_ = r.cache.SetJSON(ctx, userLineCacheKey(lineUserID), u, userCacheTTL)
	_ = r.cache.SetJSON(ctx, userIDCacheKey(u.ID), u, userCacheTTL)
	return u, nil
}

func (r *UserRepository) FindByID(ctx context.Context, id uuid.UUID) (*model.User, error) {
	var cached model.User
	if hit, err := r.cache.GetJSON(ctx, userIDCacheKey(id), &cached); err == nil && hit {
		return &cached, nil
	}

	u, err := r.loadUser(ctx, "id = ?", id)
	if err != nil {
		return nil, err
	}
	_ = r.cache.SetJSON(ctx, userIDCacheKey(u.ID), u, userCacheTTL)
	return u, nil
}

func (r *UserRepository) UserExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var cached model.User
	if hit, err := r.cache.GetJSON(ctx, userIDCacheKey(id), &cached); err == nil && hit {
		return true, nil
	}

	var count int64
	if err := r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", id).Limit(1).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *UserRepository) invalidateByLineUserID(ctx context.Context, lineUserID string, userID uuid.UUID) {
	keys := []string{userLineCacheKey(lineUserID)}
	if userID != uuid.Nil {
		keys = append(keys, userIDCacheKey(userID))
	}
	_ = r.cache.Delete(ctx, keys...)
}

func (r *UserRepository) lookupUserIDByLineID(ctx context.Context, lineUserID string) uuid.UUID {
	var cached model.User
	if hit, err := r.cache.GetJSON(ctx, userLineCacheKey(lineUserID), &cached); err == nil && hit && cached.ID != uuid.Nil {
		return cached.ID
	}
	var id uuid.UUID
	_ = r.db.WithContext(ctx).Model(&model.User{}).Select("id").Where("line_user_id = ?", lineUserID).Limit(1).Row().Scan(&id)
	return id
}

// UpdateFields updates user columns. Amounts are shown in the active ledger's
// currency, so setting "currency_id" also changes the active ledger's currency
// (as changing the currency did before ledgers existed).
// ListOnboarded returns every user who finished onboarding, for bulk jobs such as relinking rich menus.
func (r *UserRepository) ListOnboarded(ctx context.Context) ([]model.User, error) {
	var users []model.User
	if err := r.db.WithContext(ctx).
		Where("onboarding_step = ?", model.OnboardingCompleted).
		Order("created_at ASC, id ASC").
		Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func (r *UserRepository) UpdateFields(ctx context.Context, lineUserID string, fields map[string]any) error {
	userID := r.lookupUserIDByLineID(ctx, lineUserID)
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("line_user_id = ?", lineUserID).Updates(fields).Error; err != nil {
			return err
		}
		currencyID, ok := fields["currency_id"]
		if !ok {
			return nil
		}
		return tx.Exec(
			`UPDATE ledgers SET currency_id = ?, updated_at = NOW()
			 WHERE id = (SELECT active_ledger_id FROM users WHERE line_user_id = ?)`,
			currencyID, lineUserID,
		).Error
	})
	if err != nil {
		return err
	}
	r.invalidateByLineUserID(ctx, lineUserID, userID)
	return nil
}

func (r *UserRepository) DeleteByLineID(ctx context.Context, lineUserID string) error {
	userID := r.lookupUserIDByLineID(ctx, lineUserID)
	if err := r.db.WithContext(ctx).Where("line_user_id = ?", lineUserID).Delete(&model.User{}).Error; err != nil {
		return err
	}
	r.invalidateByLineUserID(ctx, lineUserID, userID)
	return nil
}
