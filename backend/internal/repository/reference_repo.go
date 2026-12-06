package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/database"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const referenceCacheTTL = 1 * time.Hour

type ReferenceRepository struct {
	db    *gorm.DB
	cache *database.Cache
}

func NewReferenceRepository(db *gorm.DB, cache *database.Cache) *ReferenceRepository {
	return &ReferenceRepository{db: db, cache: cache}
}

func (r *ReferenceRepository) ListLanguages(ctx context.Context) ([]model.Language, error) {
	const key = "ref:languages:all"
	var cached []model.Language
	if hit, err := r.cache.GetJSON(ctx, key, &cached); err == nil && hit {
		return cached, nil
	}

	var items []model.Language
	if err := r.db.WithContext(ctx).Order("id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	_ = r.cache.SetJSON(ctx, key, items, referenceCacheTTL)
	return items, nil
}

func (r *ReferenceRepository) FindLanguageByID(ctx context.Context, id uint64) (*model.Language, error) {
	var item model.Language
	if err := r.db.WithContext(ctx).First(&item, id).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *ReferenceRepository) ListCurrencies(ctx context.Context) ([]model.Currency, error) {
	const key = "ref:currencies:all"
	var cached []model.Currency
	if hit, err := r.cache.GetJSON(ctx, key, &cached); err == nil && hit {
		return cached, nil
	}

	var items []model.Currency
	if err := r.db.WithContext(ctx).Order("id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	_ = r.cache.SetJSON(ctx, key, items, referenceCacheTTL)
	return items, nil
}

func (r *ReferenceRepository) FindCurrencyByID(ctx context.Context, id uint64) (*model.Currency, error) {
	var item model.Currency
	if err := r.db.WithContext(ctx).First(&item, id).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *ReferenceRepository) ListCategories(ctx context.Context, txType *model.TransactionType) ([]model.Category, error) {
	key := "ref:categories:all"
	if txType != nil {
		key = fmt.Sprintf("ref:categories:type:%d", *txType)
	}
	var cached []model.Category
	if hit, err := r.cache.GetJSON(ctx, key, &cached); err == nil && hit {
		return cached, nil
	}

	q := r.db.WithContext(ctx).Order("id ASC")
	if txType != nil {
		q = q.Where("type = ?", *txType)
	}
	var items []model.Category
	if err := q.Find(&items).Error; err != nil {
		return nil, err
	}
	_ = r.cache.SetJSON(ctx, key, items, referenceCacheTTL)
	return items, nil
}

func (r *ReferenceRepository) FindCategoryByID(ctx context.Context, id uint64) (*model.Category, error) {
	var item model.Category
	if err := r.db.WithContext(ctx).First(&item, id).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// FindNearestCategory matches a keyword against category name or JSONB aliases (case-insensitive).
func (r *ReferenceRepository) FindNearestCategory(ctx context.Context, keyword string) (*model.Category, error) {
	kw := strings.TrimSpace(strings.ToLower(keyword))
	if kw == "" {
		return nil, gorm.ErrRecordNotFound
	}

	var cat model.Category
	// Exact name or alias match first, then prefix/substring fallback
	err := r.db.WithContext(ctx).
		Where("LOWER(name) = ? OR aliases @> to_jsonb(?::text)", kw, kw).
		First(&cat).Error
	if err == nil {
		return &cat, nil
	}

	pattern := "%" + kw + "%"
	err = r.db.WithContext(ctx).
		Where("LOWER(name) LIKE ? OR LOWER(aliases::text) LIKE ?", pattern, pattern).
		First(&cat).Error
	if err != nil {
		return nil, err
	}
	return &cat, nil
}

func (r *ReferenceRepository) ListCategoriesForUser(ctx context.Context, userID uint64, txType *model.TransactionType) ([]model.Category, error) {
	key := fmt.Sprintf("ref:categories:u:%d:type:all", userID)
	if txType != nil {
		key = fmt.Sprintf("ref:categories:u:%d:type:%d", userID, *txType)
	}
	var cached []model.Category
	if hit, err := r.cache.GetJSON(ctx, key, &cached); err == nil && hit {
		return cached, nil
	}

	q := r.db.WithContext(ctx).
		Where("user_id IS NULL OR user_id = ?", userID).
		Order("user_id NULLS FIRST, id ASC")
	if txType != nil {
		q = q.Where("type = ?", *txType)
	}
	var items []model.Category
	if err := q.Find(&items).Error; err != nil {
		return nil, err
	}
	_ = r.cache.SetJSON(ctx, key, items, referenceCacheTTL)
	return items, nil
}

// FindNearestCategoryForUser matches a keyword against global or user-owned categories,
// preferring user-owned categories on exact match and LIKE fallback.
func (r *ReferenceRepository) FindNearestCategoryForUser(ctx context.Context, userID uint64, keyword string) (*model.Category, error) {
	kw := strings.TrimSpace(strings.ToLower(keyword))
	if kw == "" {
		return nil, gorm.ErrRecordNotFound
	}

	var cat model.Category
	err := r.db.WithContext(ctx).
		Where("(user_id IS NULL OR user_id = ?) AND (LOWER(name) = ? OR aliases @> to_jsonb(?::text))", userID, kw, kw).
		Order("(user_id IS NOT NULL) DESC, id ASC").
		First(&cat).Error
	if err == nil {
		return &cat, nil
	}

	pattern := "%" + kw + "%"
	err = r.db.WithContext(ctx).
		Where("(user_id IS NULL OR user_id = ?) AND (LOWER(name) LIKE ? OR LOWER(aliases::text) LIKE ?)", userID, pattern, pattern).
		Order("(user_id IS NOT NULL) DESC, id ASC").
		First(&cat).Error
	if err != nil {
		return nil, err
	}
	return &cat, nil
}

func (r *ReferenceRepository) CreateUserCategory(ctx context.Context, userID uint64, txType model.TransactionType, name string, aliases []string) (*model.Category, error) {
	cleanName := strings.TrimSpace(strings.ToLower(name))
	if cleanName == "" {
		return nil, fmt.Errorf("category name cannot be empty")
	}

	normAliases := make([]string, 0, len(aliases))
	for _, a := range aliases {
		trimmed := strings.TrimSpace(strings.ToLower(a))
		if trimmed != "" {
			normAliases = append(normAliases, trimmed)
		}
	}
	rawAliases, err := json.Marshal(normAliases)
	if err != nil {
		return nil, err
	}

	uid := userID
	cat := &model.Category{
		UserID:  &uid,
		Type:    txType,
		Name:    cleanName,
		Aliases: datatypes.JSON(rawAliases),
	}
	if err := r.db.WithContext(ctx).Create(cat).Error; err != nil {
		return nil, err
	}
	r.invalidateUserCategoryCache(ctx, userID)
	return cat, nil
}

func (r *ReferenceRepository) DeleteUserCategory(ctx context.Context, userID, catID uint64) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", catID, userID).
		Delete(&model.Category{})
	if res.Error != nil {
		return 0, res.Error
	}
	r.invalidateUserCategoryCache(ctx, userID)
	return res.RowsAffected, nil
}

func (r *ReferenceRepository) invalidateUserCategoryCache(ctx context.Context, userID uint64) {
	_ = r.cache.Delete(
		ctx,
		fmt.Sprintf("ref:categories:u:%d:type:all", userID),
		fmt.Sprintf("ref:categories:u:%d:type:%d", userID, model.TypeIncome),
		fmt.Sprintf("ref:categories:u:%d:type:%d", userID, model.TypeExpense),
	)
}
