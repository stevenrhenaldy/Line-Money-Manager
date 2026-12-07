package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/database"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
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

func userLineCacheKey(lineUserID string) string {
	return fmt.Sprintf("user:line:%s", lineUserID)
}

func userIDCacheKey(id uint64) string {
	return fmt.Sprintf("user:id:%d", id)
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

func (r *UserRepository) FindByLineID(ctx context.Context, lineUserID string) (*model.User, error) {
	var cached model.User
	if hit, err := r.cache.GetJSON(ctx, userLineCacheKey(lineUserID), &cached); err == nil && hit {
		return &cached, nil
	}

	var u model.User
	err := r.db.WithContext(ctx).
		Preload("Language").
		Preload("Currency").
		Where("line_user_id = ?", lineUserID).
		First(&u).Error
	if err != nil {
		return nil, err
	}

	_ = r.cache.SetJSON(ctx, userLineCacheKey(lineUserID), &u, userCacheTTL)
	_ = r.cache.SetJSON(ctx, userIDCacheKey(u.ID), &u, userCacheTTL)
	return &u, nil
}

func (r *UserRepository) FindByID(ctx context.Context, id uint64) (*model.User, error) {
	var cached model.User
	if hit, err := r.cache.GetJSON(ctx, userIDCacheKey(id), &cached); err == nil && hit {
		return &cached, nil
	}

	var u model.User
	err := r.db.WithContext(ctx).
		Preload("Language").
		Preload("Currency").
		First(&u, id).Error
	if err != nil {
		return nil, err
	}
	_ = r.cache.SetJSON(ctx, userIDCacheKey(u.ID), &u, userCacheTTL)
	return &u, nil
}

func (r *UserRepository) UserExists(ctx context.Context, id uint64) (bool, error) {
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

func (r *UserRepository) invalidateByLineUserID(ctx context.Context, lineUserID string, userID uint64) {
	keys := []string{userLineCacheKey(lineUserID)}
	if userID > 0 {
		keys = append(keys, userIDCacheKey(userID))
	}
	_ = r.cache.Delete(ctx, keys...)
}

func (r *UserRepository) lookupUserIDByLineID(ctx context.Context, lineUserID string) uint64 {
	var cached model.User
	if hit, err := r.cache.GetJSON(ctx, userLineCacheKey(lineUserID), &cached); err == nil && hit && cached.ID > 0 {
		return cached.ID
	}
	var id uint64
	_ = r.db.WithContext(ctx).Model(&model.User{}).Select("id").Where("line_user_id = ?", lineUserID).Take(&id).Error
	return id
}

func (r *UserRepository) UpdateFields(ctx context.Context, lineUserID string, fields map[string]any) error {
	userID := r.lookupUserIDByLineID(ctx, lineUserID)
	if err := r.db.WithContext(ctx).Model(&model.User{}).Where("line_user_id = ?", lineUserID).Updates(fields).Error; err != nil {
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
