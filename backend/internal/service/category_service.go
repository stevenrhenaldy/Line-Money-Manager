package service

import (
	"context"
	"errors"
	"github.com/google/uuid"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"gorm.io/gorm"
)

// MaxCategoriesPerUser bounds how many custom categories one user can create.
const MaxCategoriesPerUser = 100

var (
	ErrInvalidCategoryType  = errors.New("category type does not match transaction type")
	ErrCategoryLimitReached = errors.New("category limit reached")
)

type categoryRepository interface {
	ListCategoriesForUser(ctx context.Context, userID uuid.UUID, txType *model.TransactionType) ([]model.Category, error)
	FindCategoryByID(ctx context.Context, id uuid.UUID) (*model.Category, error)
	CountUserCategories(ctx context.Context, userID uuid.UUID) (int64, error)
	CreateUserCategory(ctx context.Context, userID uuid.UUID, txType model.TransactionType, name string, aliases []string) (*model.Category, error)
	DeleteUserCategory(ctx context.Context, userID, catID uuid.UUID) (int64, error)
}

type CategoryService struct {
	repo categoryRepository
}

func NewCategoryService(repo *repository.ReferenceRepository) *CategoryService {
	svc := &CategoryService{}
	if repo != nil {
		svc.repo = repo
	}
	return svc
}

func newCategoryServiceWithRepo(repo categoryRepository) *CategoryService {
	return &CategoryService{repo: repo}
}

func (s *CategoryService) ListForUser(ctx context.Context, userID uuid.UUID, txType *model.TransactionType) ([]model.Category, error) {
	return s.repo.ListCategoriesForUser(ctx, userID, txType)
}

func (s *CategoryService) CreateCustom(ctx context.Context, userID uuid.UUID, req dto.CreateCategoryRequest) (*model.Category, error) {
	count, err := s.repo.CountUserCategories(ctx, userID)
	if err != nil {
		return nil, err
	}
	if count >= MaxCategoriesPerUser {
		return nil, ErrCategoryLimitReached
	}
	return s.repo.CreateUserCategory(ctx, userID, req.Type, req.Name, req.Aliases)
}

func (s *CategoryService) DeleteCustom(ctx context.Context, userID, catID uuid.UUID) error {
	rows, err := s.repo.DeleteUserCategory(ctx, userID, catID)
	if err != nil {
		return err
	}
	if rows == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *CategoryService) ValidateForUser(ctx context.Context, userID, catID uuid.UUID, expectedType model.TransactionType) (*model.Category, error) {
	cat, err := s.repo.FindCategoryByID(ctx, catID)
	if err != nil {
		return nil, err
	}
	if cat.UserID != nil && *cat.UserID != userID {
		return nil, ErrForbidden
	}
	if expectedType != 0 && cat.Type != expectedType {
		return nil, ErrInvalidCategoryType
	}
	return cat, nil
}
