package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"log/slog"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/match"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"github.com/atRestaurant/line-money-manager/backend/internal/textutil"
	"gorm.io/gorm"
)

var ErrInvalidMerchantPattern = errors.New("invalid merchant pattern; expected at least 2 characters or tax:<8 digits>")

type merchantRuleRepository interface {
	ListByUser(ctx context.Context, userID uuid.UUID) ([]model.MerchantCategoryRule, error)
	Upsert(ctx context.Context, userID uuid.UUID, merchantKey, displayPattern string, categoryID uuid.UUID) (*model.MerchantCategoryRule, error)
	DeleteByIDAndUser(ctx context.Context, id, userID uuid.UUID) (int64, error)
}

type MerchantRuleService struct {
	repo      merchantRuleRepository
	catFinder categoryFinder
}

func NewMerchantRuleService(repo *repository.MerchantRuleRepository, catFinder categoryFinder) *MerchantRuleService {
	svc := &MerchantRuleService{catFinder: catFinder}
	if repo != nil {
		svc.repo = repo
	}
	return svc
}

func newMerchantRuleServiceWithRepo(repo merchantRuleRepository, catFinder categoryFinder) *MerchantRuleService {
	return &MerchantRuleService{repo: repo, catFinder: catFinder}
}

func (s *MerchantRuleService) List(ctx context.Context, userID uuid.UUID) ([]dto.MerchantRuleItem, error) {
	rules, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	items := make([]dto.MerchantRuleItem, 0, len(rules))
	for _, r := range rules {
		items = append(items, toMerchantRuleItem(r))
	}
	return items, nil
}

func (s *MerchantRuleService) ListLookups(ctx context.Context, userID uuid.UUID) ([]match.MerchantRuleLookup, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	rules, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]match.MerchantRuleLookup, 0, len(rules))
	for _, r := range rules {
		out = append(out, match.MerchantRuleLookup{
			MerchantKey: r.MerchantKey,
			CategoryID:  r.CategoryID,
		})
	}
	return out, nil
}

func (s *MerchantRuleService) Upsert(ctx context.Context, userID uuid.UUID, req dto.UpsertMerchantRuleRequest) (*dto.MerchantRuleItem, error) {
	key, display := textutil.NormalizeMerchantKey(req.Pattern)
	if key == "" {
		return nil, ErrInvalidMerchantPattern
	}

	if s.catFinder != nil {
		cat, err := s.catFinder.FindCategoryByID(ctx, req.CategoryID)
		if err != nil {
			return nil, err
		}
		if cat.UserID != nil && *cat.UserID != userID {
			return nil, ErrForbidden
		}
		if cat.Type != model.TypeExpense {
			return nil, ErrInvalidCategoryType
		}
	}

	saved, err := s.repo.Upsert(ctx, userID, key, display, req.CategoryID)
	if err != nil {
		return nil, err
	}
	item := toMerchantRuleItem(*saved)
	return &item, nil
}

func (s *MerchantRuleService) Delete(ctx context.Context, userID, ruleID uuid.UUID) error {
	affected, err := s.repo.DeleteByIDAndUser(ctx, ruleID, userID)
	if err != nil {
		return err
	}
	if affected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// LearnBestEffort stores or updates a user merchant rule without failing the caller on error.
func (s *MerchantRuleService) LearnBestEffort(ctx context.Context, userID uuid.UUID, rawPattern string, categoryID uuid.UUID) {
	if s == nil || s.repo == nil || userID == uuid.Nil || categoryID == uuid.Nil {
		return
	}
	key, display := textutil.NormalizeMerchantKey(rawPattern)
	if key == "" {
		return
	}
	if _, err := s.repo.Upsert(ctx, userID, key, display, categoryID); err != nil {
		slog.Warn("failed to learn merchant rule", "user_id", userID, "merchant_key", key, "error", err)
	}
}

func toMerchantRuleItem(r model.MerchantCategoryRule) dto.MerchantRuleItem {
	catName := ""
	if r.Category != nil {
		catName = r.Category.Name
	}
	return dto.MerchantRuleItem{
		ID:             r.ID,
		MerchantKey:    r.MerchantKey,
		DisplayPattern: r.DisplayPattern,
		CategoryID:     r.CategoryID,
		CategoryName:   catName,
		HitCount:       r.HitCount,
		UpdatedAt:      r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
