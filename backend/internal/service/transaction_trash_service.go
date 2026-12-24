package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
)

const (
	// TransactionTrashRetention is how long a transaction stays in Trash before the cleanup
	// removes it. It is longer than for notes: a missing record often shows only at month end.
	TransactionTrashRetention = 30 * 24 * time.Hour
	maxTrashItems             = 500
)

type transactionTrashRepository interface {
	ListTrash(ctx context.Context, userID, ledgerID uuid.UUID, limit int) ([]model.Transaction, int64, error)
	CountTrashedDebts(ctx context.Context, userID uuid.UUID, transactionIDs []uuid.UUID) (map[uuid.UUID]int, error)
	RestoreTrashed(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) ([]model.Transaction, error)
	DeleteTrashed(ctx context.Context, userID, id uuid.UUID) (int64, []model.TransactionPhoto, error)
	EmptyTrash(ctx context.Context, userID, ledgerID uuid.UUID) (int64, []model.TransactionPhoto, error)
	PurgeTrashedBefore(ctx context.Context, cutoff time.Time) (int64, []model.TransactionPhoto, error)
}

// TransactionTrashService lists, restores and removes the transactions in Trash.
type TransactionTrashService struct {
	repo         transactionTrashRepository
	userRepo     userFinder
	searchSvc    *SearchService
	deletePhotos func(photos []model.TransactionPhoto)
}

// NewTransactionTrashService wires the service; searchSvc may be nil.
func NewTransactionTrashService(repo transactionTrashRepository, userRepo userFinder, searchSvc *SearchService) *TransactionTrashService {
	return &TransactionTrashService{repo: repo, userRepo: userRepo, searchSvc: searchSvc}
}

// SetPhotoRemover wires the removal of the photo files of transactions that are deleted for good.
func (s *TransactionTrashService) SetPhotoRemover(fn func(photos []model.TransactionPhoto)) {
	s.deletePhotos = fn
}

func (s *TransactionTrashService) removePhotoFiles(photos []model.TransactionPhoto) {
	if s.deletePhotos != nil && len(photos) > 0 {
		s.deletePhotos(photos)
	}
}

// List returns the trashed transactions of the user's active ledger, newest first.
func (s *TransactionTrashService) List(ctx context.Context, userID uuid.UUID) (*dto.TransactionTrashResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	txs, total, err := s.repo.ListTrash(ctx, userID, user.LedgerID(), maxTrashItems)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(txs))
	for _, tx := range txs {
		ids = append(ids, tx.ID)
	}
	debtCounts, err := s.repo.CountTrashedDebts(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	items := make([]dto.TrashedTransaction, 0, len(txs))
	for _, tx := range txs {
		items = append(items, dto.TrashedTransaction{
			TransactionItem: toTransactionItem(tx, user.CurrencySymbol(), user.CurrencyDecimals()),
			DeletedAt:       tx.DeletedAt.Time.UTC().Format(time.RFC3339),
			PurgeAt:         tx.DeletedAt.Time.Add(TransactionTrashRetention).UTC().Format(time.RFC3339),
			DebtCount:       debtCounts[tx.ID],
		})
	}
	return &dto.TransactionTrashResponse{Items: items, Total: total}, nil
}

// Restore puts transactions back where they were. It returns how many were restored, or
// gorm.ErrRecordNotFound when none of them is in the user's Trash.
func (s *TransactionTrashService) Restore(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) (int64, error) {
	restored, err := s.repo.RestoreTrashed(ctx, userID, ids)
	if err != nil {
		return 0, err
	}
	if len(restored) == 0 {
		return 0, gorm.ErrRecordNotFound
	}
	if s.searchSvc != nil {
		s.searchSvc.IndexBatchAsync(restored)
	}
	return int64(len(restored)), nil
}

// DeleteForever removes one transaction that is in Trash.
func (s *TransactionTrashService) DeleteForever(ctx context.Context, userID, txID uuid.UUID) error {
	affected, photos, err := s.repo.DeleteTrashed(ctx, userID, txID)
	if err != nil {
		return err
	}
	s.removePhotoFiles(photos)
	if affected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// Empty removes everything in the Trash of the user's active ledger and returns how many
// transactions that was.
func (s *TransactionTrashService) Empty(ctx context.Context, userID uuid.UUID) (int64, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return 0, err
	}
	affected, photos, err := s.repo.EmptyTrash(ctx, userID, user.LedgerID())
	s.removePhotoFiles(photos)
	return affected, err
}

// PurgeExpired removes the transactions of all users that have been in Trash for longer than
// TransactionTrashRetention.
func (s *TransactionTrashService) PurgeExpired(ctx context.Context, now time.Time) (int64, error) {
	affected, photos, err := s.repo.PurgeTrashedBefore(ctx, now.Add(-TransactionTrashRetention))
	s.removePhotoFiles(photos)
	return affected, err
}
