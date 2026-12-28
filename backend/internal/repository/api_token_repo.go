package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrAPITokenLimit means the user already has the most tokens allowed.
var ErrAPITokenLimit = errors.New("api token limit reached")

type APITokenRepository struct {
	db *gorm.DB
}

func NewAPITokenRepository(db *gorm.DB) *APITokenRepository {
	return &APITokenRepository{db: db}
}

func (r *APITokenRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]model.APIToken, error) {
	var tokens []model.APIToken
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Find(&tokens).Error
	return tokens, err
}

// Create saves the token unless its user already has limit tokens. Locking the user makes
// requests sent at the same moment wait for each other, so together they cannot pass the limit.
func (r *APITokenRepository) Create(ctx context.Context, token *model.APIToken, limit int64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var owner model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			Where("id = ?", token.UserID).
			Take(&owner).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.APIToken{}).Where("user_id = ?", token.UserID).Count(&count).Error; err != nil {
			return err
		}
		if count >= limit {
			return ErrAPITokenLimit
		}
		return tx.Create(token).Error
	})
}

func (r *APITokenRepository) DeleteByIDAndUser(ctx context.Context, id, userID uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&model.APIToken{})
	return res.RowsAffected, res.Error
}

// FindActiveByHash returns gorm.ErrRecordNotFound when the token does not exist or has expired.
func (r *APITokenRepository) FindActiveByHash(ctx context.Context, tokenHash string, now time.Time) (*model.APIToken, error) {
	var token model.APIToken
	if err := r.db.WithContext(ctx).
		Where("token_hash = ? AND expires_at > ?", tokenHash, now).
		Where("access_expires_at IS NULL OR access_expires_at > ?", now).
		Take(&token).Error; err != nil {
		return nil, err
	}
	return &token, nil
}

func (r *APITokenRepository) SetLastUsed(ctx context.Context, id uuid.UUID, at time.Time) error {
	return r.db.WithContext(ctx).
		Model(&model.APIToken{}).
		Where("id = ?", id).
		Update("last_used_at", at).Error
}
