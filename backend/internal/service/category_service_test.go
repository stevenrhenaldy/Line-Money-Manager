package service

import (
	"context"
	"errors"
	"testing"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/testutil"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type fakeCategoryRepo struct {
	categories map[uuid.UUID]*model.Category
	nextID     int
}

func newFakeCategoryRepo() *fakeCategoryRepo {
	return &fakeCategoryRepo{
		categories: make(map[uuid.UUID]*model.Category),
		nextID:     100,
	}
}

func (f *fakeCategoryRepo) ListCategoriesForUser(_ context.Context, userID uuid.UUID, txType *model.TransactionType) ([]model.Category, error) {
	var out []model.Category
	for _, c := range f.categories {
		if c.UserID != nil && *c.UserID != userID {
			continue
		}
		if txType != nil && c.Type != *txType {
			continue
		}
		out = append(out, *c)
	}
	return out, nil
}

func (f *fakeCategoryRepo) FindCategoryByID(_ context.Context, id uuid.UUID) (*model.Category, error) {
	c, ok := f.categories[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	copyCat := *c
	return &copyCat, nil
}

func (f *fakeCategoryRepo) CreateUserCategory(_ context.Context, userID uuid.UUID, txType model.TransactionType, name string, _ []string) (*model.Category, error) {
	f.nextID++
	uid := userID
	c := &model.Category{
		ID:     testutil.UUID(f.nextID),
		UserID: &uid,
		Type:   txType,
		Name:   name,
	}
	f.categories[c.ID] = c
	copyCat := *c
	return &copyCat, nil
}

func (f *fakeCategoryRepo) DeleteUserCategory(_ context.Context, userID, catID uuid.UUID) (int64, error) {
	c, ok := f.categories[catID]
	if !ok || c.UserID == nil || *c.UserID != userID {
		return 0, nil
	}
	delete(f.categories, catID)
	return 1, nil
}

func TestCategoryServiceValidateForUser(t *testing.T) {
	repo := newFakeCategoryRepo()
	ownerID := testutil.UUID(1)
	otherID := testutil.UUID(2)

	repo.categories[testutil.UUID(1)] = &model.Category{ID: testutil.UUID(1), UserID: nil, Type: model.TypeExpense, Name: "food"}
	repo.categories[testutil.UUID(2)] = &model.Category{ID: testutil.UUID(2), UserID: &ownerID, Type: model.TypeExpense, Name: "boba"}
	repo.categories[testutil.UUID(3)] = &model.Category{ID: testutil.UUID(3), UserID: &otherID, Type: model.TypeIncome, Name: "bonus"}

	svc := newCategoryServiceWithRepo(repo)
	ctx := context.Background()

	// Global category access
	cat, err := svc.ValidateForUser(ctx, ownerID, testutil.UUID(1), model.TypeExpense)
	if err != nil {
		t.Fatalf("expected global category to succeed, got %v", err)
	}
	if cat.Name != "food" {
		t.Fatalf("expected food, got %q", cat.Name)
	}

	// Owned custom category access
	cat, err = svc.ValidateForUser(ctx, ownerID, testutil.UUID(2), model.TypeExpense)
	if err != nil {
		t.Fatalf("expected owned custom category to succeed, got %v", err)
	}
	if cat.Name != "boba" {
		t.Fatalf("expected boba, got %q", cat.Name)
	}

	// Cross-user IDOR
	if _, err := svc.ValidateForUser(ctx, ownerID, testutil.UUID(3), model.TypeIncome); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for other user's category, got %v", err)
	}

	// Type mismatch
	if _, err := svc.ValidateForUser(ctx, ownerID, testutil.UUID(2), model.TypeIncome); !errors.Is(err, ErrInvalidCategoryType) {
		t.Fatalf("expected ErrInvalidCategoryType, got %v", err)
	}

	// Not found
	if _, err := svc.ValidateForUser(ctx, ownerID, testutil.UUID(999), model.TypeExpense); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("expected gorm.ErrRecordNotFound, got %v", err)
	}
}

func TestCategoryServiceCRUD(t *testing.T) {
	repo := newFakeCategoryRepo()
	svc := newCategoryServiceWithRepo(repo)
	ctx := context.Background()

	created, err := svc.CreateCustom(ctx, testutil.UUID(1), dto.CreateCategoryRequest{
		Type: model.TypeExpense,
		Name: "coffee",
	})
	if err != nil {
		t.Fatalf("CreateCustom failed: %v", err)
	}

	list, err := svc.ListForUser(ctx, testutil.UUID(1), nil)
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 category in list, got %d (err=%v)", len(list), err)
	}

	if err := svc.DeleteCustom(ctx, testutil.UUID(2), created.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("expected ErrRecordNotFound when deleting another user's category, got %v", err)
	}
	if err := svc.DeleteCustom(ctx, testutil.UUID(1), created.ID); err != nil {
		t.Fatalf("DeleteCustom failed: %v", err)
	}
}
