package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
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

func (f *fakeMerchantRuleRepo) CountByUser(_ context.Context, userID uuid.UUID) (int64, error) {
	var n int64
	for _, r := range f.rules {
		if r.UserID == userID {
			n++
		}
	}
	return n, nil
}

func (f *fakeMerchantRuleRepo) ExistsByUserAndKey(_ context.Context, userID uuid.UUID, key string) (bool, error) {
	r, ok := f.rules[key]
	return ok && r.UserID == userID, nil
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

func (f *fakeMerchantRuleRepo) DeleteByKey(_ context.Context, userID uuid.UUID, key string) error {
	if r, ok := f.rules[key]; ok && r.UserID == userID {
		delete(f.rules, key)
	}
	return nil
}

func (f *fakeMerchantRuleRepo) DeleteLongerKeys(_ context.Context, userID uuid.UUID, companyKey string) error {
	for key, r := range f.rules {
		if r.UserID == userID && key != companyKey && strings.HasPrefix(key, companyKey) {
			delete(f.rules, key)
		}
	}
	return nil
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

func TestMerchantRuleServiceLimit(t *testing.T) {
	userID := testutil.UUID(1)
	categoryID := testutil.UUID(1)
	repo := &fakeMerchantRuleRepo{rules: make(map[string]model.MerchantCategoryRule)}
	for i := 0; i < MaxMerchantRulesPerUser; i++ {
		key := fmt.Sprintf("shop-%03d", i)
		repo.rules[key] = model.MerchantCategoryRule{
			ID:          testutil.UUID(1000 + i),
			UserID:      userID,
			MerchantKey: key,
			CategoryID:  categoryID,
			HitCount:    1,
		}
	}
	cats := &fakeRuleCatFinder{cats: map[uuid.UUID]*model.Category{
		categoryID: {ID: categoryID, Type: model.TypeExpense, Name: "food"},
	}}
	svc := newMerchantRuleServiceWithRepo(repo, cats)
	ctx := context.Background()
	upsert := func(pattern string) error {
		_, err := svc.Upsert(ctx, userID, dto.UpsertMerchantRuleRequest{Pattern: pattern, CategoryID: categoryID})
		return err
	}

	// At the limit a new key is refused.
	if err := upsert("new-shop"); !errors.Is(err, ErrMerchantRuleLimitReached) {
		t.Fatalf("expected ErrMerchantRuleLimitReached for new key at limit, got %v", err)
	}
	if len(repo.rules) != MaxMerchantRulesPerUser {
		t.Fatalf("rules = %d after refused upsert, want %d", len(repo.rules), MaxMerchantRulesPerUser)
	}

	// An existing key keeps updating at the limit.
	item, err := svc.Upsert(ctx, userID, dto.UpsertMerchantRuleRequest{Pattern: "shop-000", CategoryID: categoryID})
	if err != nil {
		t.Fatalf("update of existing rule at limit failed: %v", err)
	}
	if item.HitCount != 2 {
		t.Fatalf("HitCount = %d, want 2", item.HitCount)
	}

	// Learning a new key at the limit is skipped silently, without adding a rule.
	svc.LearnBestEffort(ctx, userID, "learned-shop", categoryID)
	if len(repo.rules) != MaxMerchantRulesPerUser {
		t.Fatalf("learning at limit added a rule: rules = %d", len(repo.rules))
	}
	// Learning an existing key at the limit still updates it.
	svc.LearnBestEffort(ctx, userID, "shop-001", categoryID)
	if repo.rules["shop-001"].HitCount != 2 {
		t.Fatalf("learning existing key at limit: HitCount = %d, want 2", repo.rules["shop-001"].HitCount)
	}

	// Below the limit a new key is accepted.
	delete(repo.rules, "shop-499")
	if err := upsert("new-shop"); err != nil {
		t.Fatalf("new key below limit should succeed: %v", err)
	}
	if len(repo.rules) != MaxMerchantRulesPerUser {
		t.Fatalf("rules = %d, want %d", len(repo.rules), MaxMerchantRulesPerUser)
	}
}

func TestMerchantRuleServiceLearnsWholeCompany(t *testing.T) {
	ctx := context.Background()
	userID, food, shopping := testutil.UUID(1), testutil.UUID(1), testutil.UUID(2)
	const (
		company = "統一超商股份有限公司"
		branch  = company + "新竹市第一五七分公司"
	)
	repo := &fakeMerchantRuleRepo{}
	// A rule learned before branches were ignored.
	if _, err := repo.Upsert(ctx, userID, branch, branch, food); err != nil {
		t.Fatal(err)
	}
	svc := &MerchantRuleService{repo: repo}

	svc.LearnBestEffort(ctx, userID, company+"台北分公司", shopping)
	if len(repo.rules) != 1 || repo.rules[company].CategoryID != shopping {
		t.Fatalf("expected one rule for the company, got %+v", repo.rules)
	}

	if err := svc.Forget(ctx, userID, branch); err != nil {
		t.Fatal(err)
	}
	if len(repo.rules) != 0 {
		t.Fatalf("expected the company to be forgotten, got %+v", repo.rules)
	}
}
