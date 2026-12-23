package repository

import (
	"context"
	"github.com/google/uuid"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type MerchantRuleRepository struct {
	db *gorm.DB
}

func NewMerchantRuleRepository(db *gorm.DB) *MerchantRuleRepository {
	return &MerchantRuleRepository{db: db}
}

func (r *MerchantRuleRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]model.MerchantCategoryRule, error) {
	var rules []model.MerchantCategoryRule
	err := r.db.WithContext(ctx).
		Preload("Category").
		Where("user_id = ?", userID).
		Order("hit_count DESC, updated_at DESC").
		Find(&rules).Error
	return rules, err
}

// CountByUser returns how many merchant rules the user has.
func (r *MerchantRuleRepository) CountByUser(ctx context.Context, userID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&model.MerchantCategoryRule{}).
		Where("user_id = ?", userID).
		Count(&count).Error
	return count, err
}

// ExistsByUserAndKey reports whether the user already has a rule for merchantKey.
func (r *MerchantRuleRepository) ExistsByUserAndKey(ctx context.Context, userID uuid.UUID, merchantKey string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&model.MerchantCategoryRule{}).
		Where("user_id = ? AND merchant_key = ?", userID, merchantKey).
		Count(&count).Error
	return count > 0, err
}

func (r *MerchantRuleRepository) Upsert(
	ctx context.Context,
	userID uuid.UUID,
	merchantKey, displayPattern string,
	categoryID uuid.UUID,
) (*model.MerchantCategoryRule, error) {
	rule := &model.MerchantCategoryRule{
		UserID:         userID,
		MerchantKey:    merchantKey,
		DisplayPattern: displayPattern,
		CategoryID:     categoryID,
		HitCount:       1,
	}

	err := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "merchant_key"}},
			DoUpdates: clause.Assignments(map[string]any{
				"category_id":     categoryID,
				"display_pattern": displayPattern,
				"hit_count":       gorm.Expr("merchant_category_rules.hit_count + 1"),
				"updated_at":      gorm.Expr("NOW()"),
			}),
		}).
		Create(rule).Error
	if err != nil {
		return nil, err
	}

	var loaded model.MerchantCategoryRule
	if err := r.db.WithContext(ctx).
		Preload("Category").
		Where("user_id = ? AND merchant_key = ?", userID, merchantKey).
		First(&loaded).Error; err != nil {
		return nil, err
	}
	return &loaded, nil
}

// DeleteByKey removes the user's rule for exactly merchantKey, if there is one.
func (r *MerchantRuleRepository) DeleteByKey(ctx context.Context, userID uuid.UUID, merchantKey string) error {
	return r.db.WithContext(ctx).
		Where("user_id = ? AND merchant_key = ?", userID, merchantKey).
		Delete(&model.MerchantCategoryRule{}).Error
}

// DeleteLongerKeys removes the user's rules whose key starts with companyKey but goes on, which
// are rules for single branches of that company.
func (r *MerchantRuleRepository) DeleteLongerKeys(ctx context.Context, userID uuid.UUID, companyKey string) error {
	return r.db.WithContext(ctx).
		Where("user_id = ? AND merchant_key <> ? AND starts_with(merchant_key, ?)", userID, companyKey, companyKey).
		Delete(&model.MerchantCategoryRule{}).Error
}

func (r *MerchantRuleRepository) DeleteByIDAndUser(ctx context.Context, id, userID uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&model.MerchantCategoryRule{})
	return res.RowsAffected, res.Error
}
