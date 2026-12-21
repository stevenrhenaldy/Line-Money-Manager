package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"strings"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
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
	if hit, err := r.cache.GetJSON(ctx, key, &cached); err == nil && hit && len(cached) > 0 {
		return cached, nil
	}

	var items []model.Language
	if err := r.db.WithContext(ctx).Order("created_at ASC, id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	if len(items) > 0 {
		_ = r.cache.SetJSON(ctx, key, items, referenceCacheTTL)
	}
	return items, nil
}

func (r *ReferenceRepository) FindLanguageByID(ctx context.Context, id uuid.UUID) (*model.Language, error) {
	var item model.Language
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *ReferenceRepository) ListCurrencies(ctx context.Context) ([]model.Currency, error) {
	const key = "ref:currencies:all"
	var cached []model.Currency
	if hit, err := r.cache.GetJSON(ctx, key, &cached); err == nil && hit && len(cached) > 0 {
		return cached, nil
	}

	var items []model.Currency
	if err := r.db.WithContext(ctx).Order("created_at ASC, id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	if len(items) > 0 {
		_ = r.cache.SetJSON(ctx, key, items, referenceCacheTTL)
	}
	return items, nil
}

func (r *ReferenceRepository) FindCurrencyByID(ctx context.Context, id uuid.UUID) (*model.Currency, error) {
	var item model.Currency
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&item).Error; err != nil {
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
	if hit, err := r.cache.GetJSON(ctx, key, &cached); err == nil && hit && len(cached) > 0 {
		return cached, nil
	}

	q := r.db.WithContext(ctx).Order("created_at ASC, id ASC")
	if txType != nil {
		q = q.Where("type = ?", *txType)
	}
	var items []model.Category
	if err := q.Find(&items).Error; err != nil {
		return nil, err
	}
	if len(items) > 0 {
		_ = r.cache.SetJSON(ctx, key, items, referenceCacheTTL)
	}
	return items, nil
}

func (r *ReferenceRepository) FindCategoryByID(ctx context.Context, id uuid.UUID) (*model.Category, error) {
	var item model.Category
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *ReferenceRepository) ListCategoriesForUser(ctx context.Context, userID uuid.UUID, txType *model.TransactionType) ([]model.Category, error) {
	key := fmt.Sprintf("ref:categories:u:%s:type:all", userID)
	if txType != nil {
		key = fmt.Sprintf("ref:categories:u:%s:type:%d", userID, *txType)
	}
	var cached []model.Category
	if hit, err := r.cache.GetJSON(ctx, key, &cached); err == nil && hit {
		return cached, nil
	}

	q := r.db.WithContext(ctx).
		Where("user_id IS NULL OR user_id = ?", userID).
		Order("user_id NULLS FIRST, created_at ASC, id ASC")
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
func (r *ReferenceRepository) FindNearestCategoryForUser(ctx context.Context, userID uuid.UUID, keyword string) (*model.Category, error) {
	kw := strings.TrimSpace(strings.ToLower(keyword))
	if kw == "" {
		return nil, gorm.ErrRecordNotFound
	}

	var cat model.Category
	err := r.db.WithContext(ctx).
		Where("(user_id IS NULL OR user_id = ?) AND (LOWER(name) = ? OR aliases @> to_jsonb(?::text))", userID, kw, kw).
		Order("(user_id IS NOT NULL) DESC, created_at ASC, id ASC").
		First(&cat).Error
	if err == nil {
		return &cat, nil
	}

	pattern := "%" + textutil.EscapeLike(kw) + "%"
	err = r.db.WithContext(ctx).
		Where(`(user_id IS NULL OR user_id = ?) AND (LOWER(name) LIKE ? ESCAPE '\' OR LOWER(aliases::text) LIKE ? ESCAPE '\')`, userID, pattern, pattern).
		Order("(user_id IS NOT NULL) DESC, created_at ASC, id ASC").
		First(&cat).Error
	if err != nil {
		return nil, err
	}
	return &cat, nil
}

func (r *ReferenceRepository) CreateUserCategory(ctx context.Context, userID uuid.UUID, txType model.TransactionType, name string, aliases []string) (*model.Category, error) {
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

// CountUserCategories returns how many custom categories the user owns.
func (r *ReferenceRepository) CountUserCategories(ctx context.Context, userID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&model.Category{}).
		Where("user_id = ?", userID).
		Count(&count).Error
	return count, err
}

func (r *ReferenceRepository) DeleteUserCategory(ctx context.Context, userID, catID uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", catID, userID).
		Delete(&model.Category{})
	if res.Error != nil {
		return 0, res.Error
	}
	r.invalidateUserCategoryCache(ctx, userID)
	return res.RowsAffected, nil
}

// InvalidateUserCategories clears cached category lists for a user.
func (r *ReferenceRepository) InvalidateUserCategories(ctx context.Context, userID uuid.UUID) {
	r.invalidateUserCategoryCache(ctx, userID)
}

func (r *ReferenceRepository) invalidateUserCategoryCache(ctx context.Context, userID uuid.UUID) {
	_ = r.cache.Delete(
		ctx,
		fmt.Sprintf("ref:categories:u:%s:type:all", userID),
		fmt.Sprintf("ref:categories:u:%s:type:%d", userID, model.TypeIncome),
		fmt.Sprintf("ref:categories:u:%s:type:%d", userID, model.TypeExpense),
	)
}
