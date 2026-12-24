package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	MaxPhotosPerTransaction = 3
	MaxPhotosPerUser        = 500
)

var (
	ErrTransactionPhotosFull = errors.New("a transaction can have at most 3 photos")
	ErrUserPhotosFull        = errors.New("you have reached the limit of 500 photos")
)

type PhotoRepository struct {
	db *gorm.DB
}

func NewPhotoRepository(db *gorm.DB) *PhotoRepository {
	return &PhotoRepository{db: db}
}

// CheckRoom returns an error when the transaction is not the user's or cannot take another photo.
func (r *PhotoRepository) CheckRoom(ctx context.Context, userID, transactionID uuid.UUID) error {
	return checkPhotoRoom(r.db.WithContext(ctx), userID, transactionID)
}

// Create records a photo. The user's row is locked while the limits are counted, so photos sent at
// the same moment cannot slip past them.
func (r *PhotoRepository) Create(ctx context.Context, photo *model.TransactionPhoto) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
			Where("id = ?", photo.UserID).First(&user).Error; err != nil {
			return err
		}
		if err := checkPhotoRoom(tx, photo.UserID, photo.TransactionID); err != nil {
			return err
		}
		return tx.Create(photo).Error
	})
}

func checkPhotoRoom(tx *gorm.DB, userID, transactionID uuid.UUID) error {
	var owned model.Transaction
	if err := tx.Select("id").
		Where("id = ? AND user_id = ? AND step >= ?", transactionID, userID, model.StepCompleteGuided).
		First(&owned).Error; err != nil {
		return err
	}
	var ofTransaction, ofUser int64
	if err := tx.Model(&model.TransactionPhoto{}).Where("transaction_id = ?", transactionID).Count(&ofTransaction).Error; err != nil {
		return err
	}
	if ofTransaction >= MaxPhotosPerTransaction {
		return ErrTransactionPhotosFull
	}
	if err := tx.Model(&model.TransactionPhoto{}).Where("user_id = ?", userID).Count(&ofUser).Error; err != nil {
		return err
	}
	if ofUser >= MaxPhotosPerUser {
		return ErrUserPhotosFull
	}
	return nil
}

// ListByTransaction returns the photos of one of the user's transactions, oldest first.
func (r *PhotoRepository) ListByTransaction(ctx context.Context, userID, transactionID uuid.UUID) ([]model.TransactionPhoto, error) {
	var photos []model.TransactionPhoto
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND transaction_id = ?", userID, transactionID).
		Order("created_at, id").Find(&photos).Error
	return photos, err
}

// Find returns one of the user's photos.
func (r *PhotoRepository) Find(ctx context.Context, userID, photoID uuid.UUID) (*model.TransactionPhoto, error) {
	var photo model.TransactionPhoto
	if err := r.db.WithContext(ctx).Where("id = ? AND user_id = ?", photoID, userID).First(&photo).Error; err != nil {
		return nil, err
	}
	return &photo, nil
}

// Delete removes the record of one of the user's photos.
func (r *PhotoRepository) Delete(ctx context.Context, userID, photoID uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).Where("id = ? AND user_id = ?", photoID, userID).Delete(&model.TransactionPhoto{})
	return res.RowsAffected, res.Error
}

// TransactionsWithPhotos returns which of the user's transactions have a photo. There are at most
// MaxPhotosPerUser of them.
func (r *PhotoRepository) TransactionsWithPhotos(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]bool, error) {
	var ids []uuid.UUID
	err := r.db.WithContext(ctx).Model(&model.TransactionPhoto{}).
		Where("user_id = ?", userID).Distinct().Pluck("transaction_id", &ids).Error
	return idSet(ids), err
}

// Existing returns which of the photos among ids are recorded, for the cleanup of files.
func (r *PhotoRepository) Existing(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	var found []uuid.UUID
	err := r.db.WithContext(ctx).Model(&model.TransactionPhoto{}).Where("id IN ?", ids).Pluck("id", &found).Error
	return idSet(found), err
}

func idSet(ids []uuid.UUID) map[uuid.UUID]bool {
	set := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}
