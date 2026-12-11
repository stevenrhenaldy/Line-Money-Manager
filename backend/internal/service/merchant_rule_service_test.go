package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/testutil"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type fakeMerchantRuleRepo struct {
	rules map[string]model.MerchantCategoryRule
}

func (f *fakeMerchantRuleRepo) ListByUser(_ context.Context, userID uuid.UUID) ([]model.MerchantCategoryRule, error) {
	var out []model.MerchantCategoryRule
	for _, r := range f.rules {
		if r.UserID == userID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeMerchantRuleRepo) Upsert(_ context.Context, userID uuid.UUID, key, display string, catID uuid.UUID) (*model.MerchantCategoryRule, error) {
	if f.rules == nil {
		f.rules = make(map[string]model.MerchantCategoryRule)
	}
	r, ok := f.rules[key]
	if !ok {
		r = model.MerchantCategoryRule{
			ID:             testutil.UUID(len(f.rules) + 1),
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

func (f *fakeMerchantRuleRepo) DeleteByIDAndUser(_ context.Context, id, userID uuid.UUID) (int64, error) {
	for k, r := range f.rules {
		if r.ID == id && r.UserID == userID {
			delete(f.rules, k)
			return 1, nil
		}
	}
	return 0, nil
}

type fakeRuleCatFinder struct {
	cats map[uuid.UUID]*model.Category
}

func (f *fakeRuleCatFinder) FindCategoryByID(_ context.Context, id uuid.UUID) (*model.Category, error) {
	if c, ok := f.cats[id]; ok {
		return c, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func TestMerchantRuleService(t *testing.T) {
	ownerID := testutil.UUID(99)
	repo := &fakeMerchantRuleRepo{}
	cats := &fakeRuleCatFinder{
		cats: map[uuid.UUID]*model.Category{
			testutil.UUID(1): {ID: testutil.UUID(1), Type: model.TypeExpense, Name: "food"},
			testutil.UUID(2): {ID: testutil.UUID(2), Type: model.TypeIncome, Name: "salary"},
			testutil.UUID(3): {ID: testutil.UUID(3), UserID: &ownerID, Type: model.TypeExpense, Name: "other_user_cat"},
		},
	}
	svc := newMerchantRuleServiceWithRepo(repo, cats)
	ctx := context.Background()

	if _, err := svc.Upsert(ctx, testutil.UUID(1), dto.UpsertMerchantRuleRequest{Pattern: "tax:123", CategoryID: testutil.UUID(1)}); !errors.Is(err, ErrInvalidMerchantPattern) {
		t.Fatalf("expected ErrInvalidMerchantPattern, got %v", err)
	}
	if _, err := svc.Upsert(ctx, testutil.UUID(1), dto.UpsertMerchantRuleRequest{Pattern: "統一超商", CategoryID: testutil.UUID(2)}); !errors.Is(err, ErrInvalidCategoryType) {
		t.Fatalf("expected ErrInvalidCategoryType, got %v", err)
	}
	if _, err := svc.Upsert(ctx, testutil.UUID(1), dto.UpsertMerchantRuleRequest{Pattern: "統一超商", CategoryID: testutil.UUID(3)}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	item, err := svc.Upsert(ctx, testutil.UUID(1), dto.UpsertMerchantRuleRequest{Pattern: "  統一超商 ", CategoryID: testutil.UUID(1)})
	if err != nil {
		t.Fatalf("Upsert valid failed: %v", err)
	}
	if item.MerchantKey != "統一超商" || item.HitCount != 1 {
		t.Fatalf("unexpected item: %+v", item)
	}

	if err := svc.Delete(ctx, testutil.UUID(2), item.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("cross-user delete expected ErrRecordNotFound, got %v", err)
	}
	if err := svc.Delete(ctx, testutil.UUID(1), item.ID); err != nil {
		t.Fatalf("owner delete failed: %v", err)
	}
}
