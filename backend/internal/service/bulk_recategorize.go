package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/match"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
)

type bulkTxRepository interface {
	ListByIDs(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, txType model.TransactionType) ([]model.Transaction, error)
	BulkUpdateCategory(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, categoryID uuid.UUID, txType model.TransactionType) (int64, []model.Transaction, error)
	RestoreCategories(ctx context.Context, userID uuid.UUID, txType model.TransactionType, states []repository.CategoryState) ([]model.Transaction, error)
	BulkDeleteByUserAndIDs(ctx context.Context, userID uuid.UUID, ids, debtIDs []uuid.UUID) ([]uuid.UUID, error)
}

var errBulkUnsupported = errors.New("bulk update unsupported")

// BulkRecategorize sets a category on the selected transactions of its type and learns it for
// their stores. The response holds what UndoRecategorize needs to take it back.
func (s *TransactionService) BulkRecategorize(ctx context.Context, userID uuid.UUID, req dto.BulkRecategorizeRequest) (*dto.BulkRecategorizeResponse, error) {
	if s.catFinder == nil {
		return nil, errors.New("category lookup unavailable")
	}
	cat, err := s.catFinder.FindCategoryByID(ctx, req.CategoryID)
	if err != nil {
		return nil, err
	}
	if cat.UserID != nil && *cat.UserID != userID {
		return nil, ErrForbidden
	}
	bulkRepo, ok := s.txRepo.(bulkTxRepository)
	if !ok {
		return nil, errBulkUnsupported
	}

	before, err := bulkRepo.ListByIDs(ctx, userID, req.IDs, cat.Type)
	if err != nil {
		return nil, err
	}
	affected, updated, err := bulkRepo.BulkUpdateCategory(ctx, userID, req.IDs, req.CategoryID, cat.Type)
	if err != nil {
		return nil, err
	}
	resp := &dto.BulkRecategorizeResponse{Affected: affected}
	if len(updated) == 0 {
		return resp, nil
	}

	resp.Undo = &dto.RecategorizeUndo{
		Type:       cat.Type,
		Categories: previousCategories(before),
		Stores:     []dto.LearnedStore{},
	}
	if cat.Type == model.TypeExpense {
		resp.Undo.Stores = s.learnStores(ctx, userID, updated, req.CategoryID)
	}
	if s.searchSvc != nil {
		s.searchSvc.IndexBatchAsync(updated)
	}
	return resp, nil
}

// UndoRecategorize takes back one BulkRecategorize: the transactions return to the categories
// they had, and what was learned for their stores is undone.
func (s *TransactionService) UndoRecategorize(ctx context.Context, userID uuid.UUID, undo dto.RecategorizeUndo) (int64, error) {
	bulkRepo, ok := s.txRepo.(bulkTxRepository)
	if !ok {
		return 0, errBulkUnsupported
	}
	// The app sends the undo data back, so every category in it is checked again.
	states := make([]repository.CategoryState, 0, len(undo.Categories))
	for _, prev := range undo.Categories {
		if prev.CategoryID != nil {
			if err := s.validateCategoryForUser(ctx, userID, *prev.CategoryID, undo.Type); err != nil {
				return 0, err
			}
		}
		states = append(states, repository.CategoryState{CategoryID: prev.CategoryID, Reviewed: prev.Reviewed, IDs: prev.IDs})
	}
	for _, store := range undo.Stores {
		if store.PreviousCategoryID != nil {
			if err := s.validateCategoryForUser(ctx, userID, *store.PreviousCategoryID, model.TypeExpense); err != nil {
				return 0, err
			}
		}
	}

	updated, err := bulkRepo.RestoreCategories(ctx, userID, undo.Type, states)
	if err != nil {
		return 0, err
	}
	if s.merchantRules != nil {
		for _, store := range undo.Stores {
			if store.PreviousCategoryID != nil {
				s.merchantRules.LearnBestEffort(ctx, userID, store.Merchant, *store.PreviousCategoryID)
			} else if err := s.merchantRules.Forget(ctx, userID, store.Merchant); err != nil {
				return 0, err
			}
		}
	}
	if s.searchSvc != nil && len(updated) > 0 {
		s.searchSvc.IndexBatchAsync(updated)
	}
	return int64(len(updated)), nil
}

// learnStores learns the category for each store named in the notes. It returns the stores with
// the category learned for them before.
func (s *TransactionService) learnStores(ctx context.Context, userID uuid.UUID, txs []model.Transaction, categoryID uuid.UUID) []dto.LearnedStore {
	stores := []dto.LearnedStore{}
	if s.merchantRules == nil {
		return stores
	}
	var rules []match.MerchantRuleLookup
	if loaded, err := s.merchantRules.ListLookups(ctx, userID); err == nil {
		rules = loaded
	}
	seen := make(map[string]struct{})
	for _, tx := range txs {
		merchant := textutil.ExtractMerchantFromNote(tx.Note)
		// Learning treats all branches of a company as one store, so they are compared that way.
		company := textutil.CompanyName(merchant)
		key, _ := textutil.NormalizeMerchantKey(company)
		if merchant == "" || key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		stores = append(stores, dto.LearnedStore{Merchant: merchant, PreviousCategoryID: learnedCategory(rules, company)})
		s.merchantRules.LearnBestEffort(ctx, userID, merchant, categoryID)
	}
	return stores
}

// previousCategories groups transactions by the category they are in.
func previousCategories(txs []model.Transaction) []dto.PreviousCategory {
	type state struct {
		categoryID uuid.UUID // uuid.Nil for none
		reviewed   bool
	}
	index := make(map[state]int)
	groups := []dto.PreviousCategory{}
	for _, tx := range txs {
		key := state{reviewed: tx.Reviewed}
		if tx.CategoryID != nil {
			key.categoryID = *tx.CategoryID
		}
		i, ok := index[key]
		if !ok {
			i = len(groups)
			index[key] = i
			groups = append(groups, dto.PreviousCategory{CategoryID: tx.CategoryID, Reviewed: tx.Reviewed})
		}
		groups[i].IDs = append(groups[i].IDs, tx.ID)
	}
	return groups
}
