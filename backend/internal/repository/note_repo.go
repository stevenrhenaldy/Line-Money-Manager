package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"gorm.io/gorm"
)

// NoteRepository stores notes. Every method except PurgeTrashedBefore is scoped to
// one user ID, which the caller must take from the signed-in user.
//
// Default GORM queries skip notes in Trash (deleted_at IS NOT NULL). Trash-only
// methods use Unscoped() and filter on deleted_at explicitly.
type NoteRepository struct {
	db *gorm.DB
}

func NewNoteRepository(db *gorm.DB) *NoteRepository {
	return &NoteRepository{db: db}
}

// List returns one page of a user's notes. view is model.NoteViewActive, NoteViewArchived
// or NoteViewTrash. q is a case-insensitive substring of the body; tag is a normalized tag.
func (r *NoteRepository) List(ctx context.Context, userID uuid.UUID, view, q, tag string, offset, limit int) ([]model.Note, error) {
	tx := r.db.WithContext(ctx).Where("user_id = ?", userID)

	var order string
	switch view {
	case model.NoteViewArchived:
		tx = tx.Where("archived_at IS NOT NULL")
		order = "archived_at DESC, created_at DESC, id DESC"
	case model.NoteViewTrash:
		tx = tx.Unscoped().Where("deleted_at IS NOT NULL")
		order = "deleted_at DESC, created_at DESC, id DESC"
	default:
		tx = tx.Where("archived_at IS NULL")
		order = "pinned DESC, created_at DESC, id DESC"
	}

	if q != "" {
		tx = tx.Where("body ILIKE ? ESCAPE '\\'", "%"+textutil.EscapeLike(q)+"%")
	}
	if tag != "" {
		raw := textutil.EncodeTagsJSON([]string{tag})
		tx = tx.Where("tags @> ?::jsonb", string(raw))
	}

	var notes []model.Note
	err := tx.Order(order).Offset(offset).Limit(limit).Find(&notes).Error
	return notes, err
}

// Get returns a note that is not in Trash (active or archived).
func (r *NoteRepository) Get(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (*model.Note, error) {
	var n model.Note
	err := r.db.WithContext(ctx).Where("id = ? AND user_id = ?", noteID, userID).First(&n).Error
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// GetAny returns a note in any state, including Trash.
func (r *NoteRepository) GetAny(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (*model.Note, error) {
	var n model.Note
	err := r.db.WithContext(ctx).Unscoped().Where("id = ? AND user_id = ?", noteID, userID).First(&n).Error
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (r *NoteRepository) Create(ctx context.Context, note *model.Note) error {
	return r.db.WithContext(ctx).Create(note).Error
}

// Save writes the editable fields of a note that is not in Trash. The note's owner is
// part of the WHERE clause, so a note from another user is never changed.
func (r *NoteRepository) Save(ctx context.Context, note *model.Note) error {
	var archivedAt any
	if note.ArchivedAt != nil {
		archivedAt = *note.ArchivedAt
	}
	res := r.db.WithContext(ctx).Model(&model.Note{}).
		Where("id = ? AND user_id = ?", note.ID, note.UserID).
		Updates(map[string]any{
			"body":        note.Body,
			"tags":        string(note.Tags),
			"pinned":      note.Pinned,
			"archived_at": archivedAt,
			"updated_at":  note.UpdatedAt,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// Trash moves an owned note that is not already in Trash into Trash (soft delete).
// It returns the number of rows changed.
func (r *NoteRepository) Trash(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", noteID, userID).
		Delete(&model.Note{})
	return res.RowsAffected, res.Error
}

// Restore clears deleted_at on an owned note in Trash. It returns the number of rows changed.
func (r *NoteRepository) Restore(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).Unscoped().Model(&model.Note{}).
		Where("id = ? AND user_id = ? AND deleted_at IS NOT NULL", noteID, userID).
		Update("deleted_at", nil)
	return res.RowsAffected, res.Error
}

// DeletePermanent removes an owned note, but only if it is in Trash.
func (r *NoteRepository) DeletePermanent(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).Unscoped().
		Where("id = ? AND user_id = ? AND deleted_at IS NOT NULL", noteID, userID).
		Delete(&model.Note{})
	return res.RowsAffected, res.Error
}

// EmptyTrash removes every note of one user that is in Trash.
func (r *NoteRepository) EmptyTrash(ctx context.Context, userID uuid.UUID) (int64, error) {
	res := r.db.WithContext(ctx).Unscoped().
		Where("user_id = ? AND deleted_at IS NOT NULL", userID).
		Delete(&model.Note{})
	return res.RowsAffected, res.Error
}

// PurgeTrashedBefore permanently deletes notes of all users that were moved to Trash
// before cutoff. It is one DELETE statement, so several servers can run it at once:
// a row already deleted by another run is simply not matched.
func (r *NoteRepository) PurgeTrashedBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	res := r.db.WithContext(ctx).Unscoped().
		Where("deleted_at IS NOT NULL AND deleted_at < ?", cutoff).
		Delete(&model.Note{})
	return res.RowsAffected, res.Error
}
