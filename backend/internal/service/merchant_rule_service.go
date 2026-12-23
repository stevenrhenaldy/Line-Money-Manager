package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"log/slog"
	"strings"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/match"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"gorm.io/gorm"
)

// MaxMerchantRulesPerUser bounds how many distinct merchant keys one user can learn or save.
const MaxMerchantRulesPerUser = 500

var (
	ErrInvalidMerchantPattern   = errors.New("invalid merchant pattern; expected at least 2 characters or tax:<8 digits>")
	ErrMerchantRuleLimitReached = errors.New("merchant rule limit reached")
)

type merchantRuleRepository interface {
	ListByUser(ctx context.Context, userID uuid.UUID) ([]model.MerchantCategoryRule, error)
	CountByUser(ctx context.Context, userID uuid.UUID) (int64, error)
	ExistsByUserAndKey(ctx context.Context, userID uuid.UUID, merchantKey string) (bool, error)
	Upsert(ctx context.Context, userID uuid.UUID, merchantKey, displayPattern string, categoryID uuid.UUID) (*model.MerchantCategoryRule, error)
	DeleteByIDAndUser(ctx context.Context, id, userID uuid.UUID) (int64, error)
	DeleteByKey(ctx context.Context, userID uuid.UUID, merchantKey string) error
	DeleteLongerKeys(ctx context.Context, userID uuid.UUID, companyKey string) error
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

	if err := s.ensureRuleCapacity(ctx, userID, key); err != nil {
		return nil, err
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

// ensureRuleCapacity refuses a NEW merchant key once the user is at MaxMerchantRulesPerUser.
// Updating an existing key is always allowed.
func (s *MerchantRuleService) ensureRuleCapacity(ctx context.Context, userID uuid.UUID, key string) error {
	exists, err := s.repo.ExistsByUserAndKey(ctx, userID, key)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	count, err := s.repo.CountByUser(ctx, userID)
	if err != nil {
		return err
	}
	if count >= MaxMerchantRulesPerUser {
		return ErrMerchantRuleLimitReached
	}
	return nil
}

// LearnBestEffort stores or updates a user merchant rule without failing the caller on error.
// Learning a new rule at the per-user limit is skipped silently. A Taiwanese company is learned
// as a whole: what is learned at one branch counts for all of them.
func (s *MerchantRuleService) LearnBestEffort(ctx context.Context, userID uuid.UUID, rawPattern string, categoryID uuid.UUID) {
	if s == nil || s.repo == nil || userID == uuid.Nil || categoryID == uuid.Nil {
		return
	}
	company := textutil.CompanyName(rawPattern)
	key, display := textutil.NormalizeMerchantKey(company)
	if key == "" {
		return
	}
	if err := s.ensureRuleCapacity(ctx, userID, key); err != nil {
		if !errors.Is(err, ErrMerchantRuleLimitReached) {
			slog.Warn("failed to learn merchant rule", "user_id", userID, "merchant_key", key, "error", err)
		}
		return
	}
	if _, err := s.repo.Upsert(ctx, userID, key, display, categoryID); err != nil {
		slog.Warn("failed to learn merchant rule", "user_id", userID, "merchant_key", key, "error", err)
		return
	}
	// Older rules for one branch would win over the new one for the company.
	if strings.HasSuffix(key, textutil.CompanySuffix) {
		if err := s.repo.DeleteLongerKeys(ctx, userID, key); err != nil {
			slog.Warn("failed to replace branch rules", "user_id", userID, "merchant_key", key, "error", err)
		}
	}
}

// Forget removes what LearnBestEffort learned for a merchant.
func (s *MerchantRuleService) Forget(ctx context.Context, userID uuid.UUID, rawPattern string) error {
	key, _ := textutil.NormalizeMerchantKey(textutil.CompanyName(rawPattern))
	if key == "" {
		return nil
	}
	return s.repo.DeleteByKey(ctx, userID, key)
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
