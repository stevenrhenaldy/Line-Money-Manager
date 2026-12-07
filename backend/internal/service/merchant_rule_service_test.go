package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"gorm.io/gorm"
)

type fakeMerchantRuleRepo struct {
	rules map[string]model.MerchantCategoryRule
}

func (f *fakeMerchantRuleRepo) ListByUser(_ context.Context, userID uint64) ([]model.MerchantCategoryRule, error) {
	var out []model.MerchantCategoryRule
	for _, r := range f.rules {
		if r.UserID == userID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeMerchantRuleRepo) Upsert(_ context.Context, userID uint64, key, display string, catID uint64) (*model.MerchantCategoryRule, error) {
	if f.rules == nil {
		f.rules = make(map[string]model.MerchantCategoryRule)
	}
	r, ok := f.rules[key]
	if !ok {
		r = model.MerchantCategoryRule{
			ID:             uint64(len(f.rules) + 1),
			UserID:         userID,
			MerchantKey:    key,
			DisplayPattern: display,
			CategoryID:     catID,
			Category:       &model.Category{ID: catID, Type: model.TypeExpense, Name: "food"},
			HitCount:       1,
			UpdatedAt:      time.Now().UTC(),
		}
	} else {
		r.CategoryID = catID
		r.DisplayPattern = display
		r.HitCount++
		r.UpdatedAt = time.Now().UTC()
	}
	f.rules[key] = r
	return &r, nil
}

func (f *fakeMerchantRuleRepo) DeleteByIDAndUser(_ context.Context, id, userID uint64) (int64, error) {
	for k, r := range f.rules {
		if r.ID == id && r.UserID == userID {
			delete(f.rules, k)
			return 1, nil
		}
	}
	return 0, nil
}

type fakeRuleCatFinder struct {
	cats map[uint64]*model.Category
}

func (f *fakeRuleCatFinder) FindCategoryByID(_ context.Context, id uint64) (*model.Category, error) {
	if c, ok := f.cats[id]; ok {
		return c, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func TestMerchantRuleService(t *testing.T) {
	ownerID := uint64(99)
	repo := &fakeMerchantRuleRepo{}
	cats := &fakeRuleCatFinder{
		cats: map[uint64]*model.Category{
			1: {ID: 1, Type: model.TypeExpense, Name: "food"},
			2: {ID: 2, Type: model.TypeIncome, Name: "salary"},
			3: {ID: 3, UserID: &ownerID, Type: model.TypeExpense, Name: "other_user_cat"},
		},
	}
	svc := newMerchantRuleServiceWithRepo(repo, cats)
	ctx := context.Background()

	if _, err := svc.Upsert(ctx, 1, dto.UpsertMerchantRuleRequest{Pattern: "tax:123", CategoryID: 1}); !errors.Is(err, ErrInvalidMerchantPattern) {
		t.Fatalf("expected ErrInvalidMerchantPattern, got %v", err)
	}
	if _, err := svc.Upsert(ctx, 1, dto.UpsertMerchantRuleRequest{Pattern: "統一超商", CategoryID: 2}); !errors.Is(err, ErrInvalidCategoryType) {
		t.Fatalf("expected ErrInvalidCategoryType, got %v", err)
	}
	if _, err := svc.Upsert(ctx, 1, dto.UpsertMerchantRuleRequest{Pattern: "統一超商", CategoryID: 3}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	item, err := svc.Upsert(ctx, 1, dto.UpsertMerchantRuleRequest{Pattern: "  統一超商 ", CategoryID: 1})
	if err != nil {
		t.Fatalf("Upsert valid failed: %v", err)
	}
	if item.MerchantKey != "統一超商" || item.HitCount != 1 {
		t.Fatalf("unexpected item: %+v", item)
	}

	if err := svc.Delete(ctx, 2, item.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("cross-user delete expected ErrRecordNotFound, got %v", err)
	}
	if err := svc.Delete(ctx, 1, item.ID); err != nil {
		t.Fatalf("owner delete failed: %v", err)
	}
}
