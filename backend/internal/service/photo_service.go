package service

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/idgen"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/imagetool"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/photostore"
	"gorm.io/gorm"
)

const (
	// photoAddTimeout ends before the server gives up on the request, so that the app never hears
	// about a failure while the photo is saved after all.
	photoAddTimeout = 20 * time.Second
	// photoGracePeriod keeps the cleanup away from photos that are still being saved.
	photoGracePeriod = time.Hour
	photoLookupBatch = 500
	// The cleanup stops when at least this many files, and more than half of all, have no record.
	photoSafetyMinimum = 20
)

// ErrTooManyOrphanPhotos means that most photo files have no record, as after restoring an old
// database backup, so the cleanup removed nothing.
var ErrTooManyOrphanPhotos = errors.New("most photo files have no record in the database; nothing was removed")

type photoRepository interface {
	CheckRoom(ctx context.Context, userID, transactionID uuid.UUID) error
	Create(ctx context.Context, photo *model.TransactionPhoto) error
	ListByTransaction(ctx context.Context, userID, transactionID uuid.UUID) ([]model.TransactionPhoto, error)
	Find(ctx context.Context, userID, photoID uuid.UUID) (*model.TransactionPhoto, error)
	Delete(ctx context.Context, userID, photoID uuid.UUID) (int64, error)
	Existing(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error)
}

type photoConverter interface {
	ToJPEG(ctx context.Context, image []byte) (*imagetool.JPEG, error)
}

// PhotoService keeps photos with transactions. Files are written before their record and removed
// after it, so a record always had its file; files that are left over are cleaned up every hour.
type PhotoService struct {
	repo  photoRepository
	store *photostore.Store
	tools photoConverter
}

func NewPhotoService(repo photoRepository, store *photostore.Store, tools photoConverter) *PhotoService {
	return &PhotoService{repo: repo, store: store, tools: tools}
}

// Add rewrites an image and keeps it with one of the user's transactions.
func (s *PhotoService) Add(ctx context.Context, userID, transactionID uuid.UUID, image []byte) (*dto.PhotoItem, error) {
	ctx, cancel := context.WithTimeout(ctx, photoAddTimeout)
	defer cancel()
	// Checked again when the photo is recorded; this saves the work when it cannot be kept.
	if err := s.repo.CheckRoom(ctx, userID, transactionID); err != nil {
		return nil, err
	}
	converted, err := s.tools.ToJPEG(ctx, image)
	if err != nil {
		return nil, err
	}

	photo := &model.TransactionPhoto{
		ID:            idgen.New(),
		UserID:        userID,
		TransactionID: transactionID,
		SizeBytes:     len(converted.Data),
		Width:         converted.Width,
		Height:        converted.Height,
	}
	if err := s.store.Save(userID, photo.ID, converted.Data); err != nil {
		return nil, err
	}
	if err := s.repo.Create(ctx, photo); err != nil {
		s.removeFile(userID, photo.ID)
		return nil, err
	}
	item := toPhotoItem(*photo)
	return &item, nil
}

// List returns the photos of one of the user's transactions, without the images.
func (s *PhotoService) List(ctx context.Context, userID, transactionID uuid.UUID) (*dto.PhotoListResponse, error) {
	photos, err := s.repo.ListByTransaction(ctx, userID, transactionID)
	if err != nil {
		return nil, err
	}
	items := make([]dto.PhotoItem, 0, len(photos))
	for _, photo := range photos {
		items = append(items, toPhotoItem(photo))
	}
	return &dto.PhotoListResponse{Photos: items}, nil
}

// Image returns the JPEG of one of the user's photos.
func (s *PhotoService) Image(ctx context.Context, userID, photoID uuid.UUID) ([]byte, error) {
	photo, err := s.repo.Find(ctx, userID, photoID)
	if err != nil {
		return nil, err
	}
	data, err := s.store.Read(photo.UserID, photo.ID)
	if errors.Is(err, fs.ErrNotExist) {
		slog.Warn("photo file is missing", "photo_id", photoID)
		return nil, gorm.ErrRecordNotFound
	}
	return data, err
}

// Delete removes one of the user's photos.
func (s *PhotoService) Delete(ctx context.Context, userID, photoID uuid.UUID) error {
	affected, err := s.repo.Delete(ctx, userID, photoID)
	if err != nil {
		return err
	}
	if affected == 0 {
		return gorm.ErrRecordNotFound
	}
	s.removeFile(userID, photoID)
	return nil
}

// DeleteUserFiles removes the photo files of a deleted account.
func (s *PhotoService) DeleteUserFiles(userID uuid.UUID) {
	if err := s.store.DeleteUser(userID); err != nil {
		slog.Warn("photo files of a deleted account were not removed; the cleanup will try again", "user_id", userID, "error", err)
	}
}

// DeleteFiles removes the files of photos whose records are gone, so that they do not wait for the
// cleanup, which stops when too many files have no record.
func (s *PhotoService) DeleteFiles(photos []model.TransactionPhoto) {
	for _, photo := range photos {
		s.removeFile(photo.UserID, photo.ID)
	}
}

// removeFile leaves a file that cannot be removed to the cleanup.
func (s *PhotoService) removeFile(userID, photoID uuid.UUID) {
	if err := s.store.Delete(userID, photoID); err != nil {
		slog.Warn("photo file was not removed; the cleanup will try again", "photo_id", photoID, "error", err)
	}
}

// CleanUp removes the files whose photo is no longer recorded, however its transaction disappeared.
// Unless force is set, it refuses with ErrTooManyOrphanPhotos when that would remove most files.
func (s *PhotoService) CleanUp(ctx context.Context, now time.Time, force bool) (int, error) {
	cutoff := now.Add(-photoGracePeriod)
	files, err := s.store.List(cutoff)
	if err != nil {
		return 0, err
	}

	var orphans []photostore.File
	for start := 0; start < len(files); start += photoLookupBatch {
		batch := files[start:min(start+photoLookupBatch, len(files))]
		ids := make([]uuid.UUID, 0, len(batch))
		for _, file := range batch {
			ids = append(ids, file.PhotoID)
		}
		recorded, err := s.repo.Existing(ctx, ids)
		if err != nil {
			return 0, err
		}
		for _, file := range batch {
			if !recorded[file.PhotoID] && file.ModTime.Before(cutoff) {
				orphans = append(orphans, file)
			}
		}
	}
	if !force && len(orphans) >= photoSafetyMinimum && len(orphans)*2 > len(files) {
		return 0, ErrTooManyOrphanPhotos
	}

	removed := 0
	for _, file := range orphans {
		if err := s.store.Delete(file.UserID, file.PhotoID); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

func toPhotoItem(photo model.TransactionPhoto) dto.PhotoItem {
	return dto.PhotoItem{ID: photo.ID, Width: photo.Width, Height: photo.Height}
}
