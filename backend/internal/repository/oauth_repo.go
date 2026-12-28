package repository

import (
	"context"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OAuthRepository keeps what assistants need to connect by sign-in.
type OAuthRepository struct {
	db *gorm.DB
}

func NewOAuthRepository(db *gorm.DB) *OAuthRepository {
	return &OAuthRepository{db: db}
}

// CreateCode also clears out codes nobody used in time.
func (r *OAuthRepository) CreateCode(ctx context.Context, code *model.OAuthCode, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("expires_at <= ?", now).Delete(&model.OAuthCode{}).Error; err != nil {
			return err
		}
		return tx.Create(code).Error
	})
}

// TakeCode returns a code and removes it in one step, so it works only once. It returns
// gorm.ErrRecordNotFound when there is no such code.
func (r *OAuthRepository) TakeCode(ctx context.Context, codeHash string) (*model.OAuthCode, error) {
	var codes []model.OAuthCode
	if err := r.db.WithContext(ctx).
		Clauses(clause.Returning{}).
		Where("code_hash = ?", codeHash).
		Delete(&codes).Error; err != nil {
		return nil, err
	}
	if len(codes) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &codes[0], nil
}

// RenewConnection finds the connection with this current or previous refresh token and locks it, so
// that renewals sent together wait for each other. renew changes it, or returns false to end it.
func (r *OAuthRepository) RenewConnection(
	ctx context.Context, refreshHash string, renew func(*model.APIToken) bool,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var token model.APIToken
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("refresh_hash = ? OR previous_refresh_hash = ?", refreshHash, refreshHash).
			Take(&token).Error; err != nil {
			return err
		}
		if !renew(&token) {
			return tx.Delete(&token).Error
		}
		return tx.Model(&token).
			Select("TokenHash", "AccessExpiresAt", "RefreshHash", "PreviousRefreshHash", "RefreshedAt").
			Updates(&token).Error
	})
}
