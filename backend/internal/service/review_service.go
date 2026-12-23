package service

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/match"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
)

const (
	otherExpenseName = "other expense"
	// maxReviewItems bounds one review list, and so the ids one choice can change.
	maxReviewItems = 500
)

var errNoOtherExpense = errors.New("the other expense category is missing")

type reviewRepository interface {
	ListToReview(ctx context.Context, userID, ledgerID, otherCategoryID uuid.UUID, limit int) ([]model.Transaction, error)
	BulkUpdateCategory(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, categoryID uuid.UUID, txType model.TransactionType) (int64, []model.Transaction, error)
	ReopenReview(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, categoryID uuid.UUID) (int64, []model.Transaction, error)
}

type reviewCategories interface {
	categoryFinder
	userCategoryLister
}

type reviewRules interface {
	merchantRuleStore
	Forget(ctx context.Context, userID uuid.UUID, rawPattern string) error
}

// ReviewService lists the expenses the app could not categorize, grouped by store, and applies
// the category the user picks for each store.
type ReviewService struct {
	txRepo     reviewRepository
	userRepo   userFinder
	categories reviewCategories
	rules      reviewRules
	searchSvc  *SearchService
}

func NewReviewService(txRepo reviewRepository, userRepo userFinder, categories reviewCategories, rules reviewRules, searchSvc *SearchService) *ReviewService {
	return &ReviewService{txRepo: txRepo, userRepo: userRepo, categories: categories, rules: rules, searchSvc: searchSvc}
}

// List returns what is left to review in the user's active ledger, stores with the most
// expenses first.
func (s *ReviewService) List(ctx context.Context, userID uuid.UUID) (*dto.ReviewResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	other, err := s.otherExpenseID(ctx, userID)
	if err != nil {
		return nil, err
	}
	txs, err := s.txRepo.ListToReview(ctx, userID, user.LedgerID(), other, maxReviewItems)
	if err != nil {
		return nil, err
	}
	rules, err := s.rules.ListLookups(ctx, userID)
	if err != nil {
		return nil, err
	}

	groups := groupForReview(txs, storesKeptAsOther(rules, other))
	count := 0
	for _, group := range groups {
		count += len(group.IDs)
	}
	return &dto.ReviewResponse{
		CurrencySymbol:   user.CurrencySymbol(),
		CurrencyDecimals: user.CurrencyDecimals(),
		OtherCategoryID:  other,
		Count:            count,
		Groups:           groups,
	}, nil
}

// Apply sets the chosen category on the expenses of one store and learns it for that store.
// Choosing "other expense" itself keeps them as they are and off the list.
func (s *ReviewService) Apply(ctx context.Context, userID uuid.UUID, req dto.ApplyReviewRequest) (*dto.ApplyReviewResponse, error) {
	if err := s.checkCategory(ctx, userID, req.CategoryID); err != nil {
		return nil, err
	}
	rules, err := s.rules.ListLookups(ctx, userID)
	if err != nil {
		return nil, err
	}
	affected, updated, err := s.txRepo.BulkUpdateCategory(ctx, userID, req.IDs, req.CategoryID, model.TypeExpense)
	if err != nil {
		return nil, err
	}

	undo := dto.ReviewUndo{IDs: make([]uuid.UUID, 0, len(updated))}
	for _, tx := range updated {
		undo.IDs = append(undo.IDs, tx.ID)
	}
	if merchant := commonStore(updated); merchant != "" {
		undo.Merchant = merchant
		undo.PreviousCategoryID = learnedCategory(rules, merchant)
		s.rules.LearnBestEffort(ctx, userID, merchant, req.CategoryID)
	}
	s.reindex(updated)
	return &dto.ApplyReviewResponse{Affected: affected, Undo: undo}, nil
}

// Undo takes back one Apply: the expenses return to the list and the store is forgotten, or
// gets back the category learned before.
func (s *ReviewService) Undo(ctx context.Context, userID uuid.UUID, req dto.ReviewUndo) (int64, error) {
	other, err := s.otherExpenseID(ctx, userID)
	if err != nil {
		return 0, err
	}
	if req.PreviousCategoryID != nil {
		if err := s.checkCategory(ctx, userID, *req.PreviousCategoryID); err != nil {
			return 0, err
		}
	}

	affected, updated, err := s.txRepo.ReopenReview(ctx, userID, req.IDs, other)
	if err != nil {
		return 0, err
	}
	if req.Merchant != "" {
		if req.PreviousCategoryID != nil {
			s.rules.LearnBestEffort(ctx, userID, req.Merchant, *req.PreviousCategoryID)
		} else if err := s.rules.Forget(ctx, userID, req.Merchant); err != nil {
			return 0, err
		}
	}
	s.reindex(updated)
	return affected, nil
}

func (s *ReviewService) reindex(txs []model.Transaction) {
	if s.searchSvc != nil && len(txs) > 0 {
		s.searchSvc.IndexBatchAsync(txs)
	}
}

// checkCategory makes sure the category is an expense category the user may use.
func (s *ReviewService) checkCategory(ctx context.Context, userID, categoryID uuid.UUID) error {
	cat, err := s.categories.FindCategoryByID(ctx, categoryID)
	if err != nil {
		return err
	}
	if cat.UserID != nil && *cat.UserID != userID {
		return ErrForbidden
	}
	if cat.Type != model.TypeExpense {
		return ErrInvalidCategoryType
	}
	return nil
}

// otherExpenseID finds the built-in "other expense" category.
func (s *ReviewService) otherExpenseID(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) {
	expense := model.TypeExpense
	categories, err := s.categories.ListCategoriesForUser(ctx, userID, &expense)
	if err != nil {
		return uuid.Nil, err
	}
	for _, cat := range categories {
		if cat.UserID == nil && strings.EqualFold(cat.Name, otherExpenseName) {
			return cat.ID, nil
		}
	}
	return uuid.Nil, errNoOtherExpense
}

// storeOf returns the store named in a note without its branch, and the key stores are compared by.
func storeOf(note string) (key, name string) {
	return textutil.NormalizeMerchantKey(textutil.CompanyName(textutil.ExtractMerchantFromNote(note)))
}

// commonStore returns the store all the expenses share, or "" when they differ.
func commonStore(txs []model.Transaction) string {
	first, store := "", ""
	for i, tx := range txs {
		key, name := storeOf(tx.Note)
		if i == 0 {
			first, store = key, name
		} else if key != first {
			return ""
		}
	}
	return store
}

func learnedCategory(rules []match.MerchantRuleLookup, merchant string) *uuid.UUID {
	key, _ := textutil.NormalizeMerchantKey(merchant)
	for _, rule := range rules {
		if rule.MerchantKey == key {
			id := rule.CategoryID
			return &id
		}
	}
	return nil
}

// storesKeptAsOther returns the keys of the stores the user has filed under "other expense".
func storesKeptAsOther(rules []match.MerchantRuleLookup, other uuid.UUID) map[string]bool {
	kept := make(map[string]bool)
	for _, rule := range rules {
		if rule.CategoryID == other {
			kept[rule.MerchantKey] = true
		}
	}
	return kept
}

// groupForReview groups expenses, given newest first, by store. Expenses without a store name
// each get a group of their own, after the stores.
func groupForReview(txs []model.Transaction, keptAsOther map[string]bool) []dto.ReviewGroup {
	stores := make([]dto.ReviewGroup, 0)
	unnamed := make([]dto.ReviewGroup, 0)
	position := make(map[string]int)
	totals := make(map[string]money.Cents)

	for _, tx := range txs {
		date := ""
		if tx.Date != nil {
			date = tx.Date.Format("2006-01-02")
		}
		key, name := storeOf(tx.Note)
		if key == "" {
			unnamed = append(unnamed, dto.ReviewGroup{Note: tx.Note, Total: round2(tx.Amount), LastDate: date, IDs: []uuid.UUID{tx.ID}})
			continue
		}
		if keptAsOther[key] {
			continue
		}
		at, known := position[key]
		if !known {
			at = len(stores)
			position[key] = at
			stores = append(stores, dto.ReviewGroup{Merchant: name, LastDate: date})
		}
		stores[at].IDs = append(stores[at].IDs, tx.ID)
		totals[key] += money.FromFloat(tx.Amount)
	}
	for key, at := range position {
		stores[at].Total = totals[key].Float64()
	}

	sort.SliceStable(stores, func(i, j int) bool { return len(stores[i].IDs) > len(stores[j].IDs) })
	return append(stores, unnamed...)
}
