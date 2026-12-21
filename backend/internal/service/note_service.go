package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"gorm.io/gorm"
)

const (
	// NoteMaxRunes is the longest note body, counted in Unicode characters.
	NoteMaxRunes = 2000
	// NoteTrashRetention is how long a note stays in Trash before the cleanup removes it.
	NoteTrashRetention = 7 * 24 * time.Hour

	noteDefaultPageSize = 30
	noteMaxPageSize     = 100
)

var (
	ErrNoteBodyEmpty      = errors.New("note text is required")
	ErrNoteBodyTooLong    = errors.New("note is too long, the limit is 2000 characters")
	ErrNotePinnedArchived = errors.New("archived notes cannot be pinned")
	ErrNoteNotInTrash     = errors.New("note is not in trash")
	ErrInvalidNoteView    = errors.New("invalid view, must be active, archived, or trash")
	ErrInvalidNoteCursor  = errors.New("invalid cursor")
	ErrInvalidNoteSource  = errors.New("invalid note source")
)

type noteRepository interface {
	List(ctx context.Context, userID uuid.UUID, view, q, tag string, offset, limit int) ([]model.Note, error)
	Get(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (*model.Note, error)
	GetAny(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (*model.Note, error)
	Create(ctx context.Context, note *model.Note) error
	Save(ctx context.Context, note *model.Note) error
	Trash(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (int64, error)
	Restore(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (int64, error)
	DeletePermanent(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (int64, error)
	EmptyTrash(ctx context.Context, userID uuid.UUID) (int64, error)
	PurgeTrashedBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

type NoteService struct {
	repo noteRepository
	now  func() time.Time
}

func NewNoteService(repo *repository.NoteRepository) *NoteService {
	return newNoteServiceWithDeps(repo, time.Now)
}

func newNoteServiceWithDeps(repo noteRepository, now func() time.Time) *NoteService {
	if now == nil {
		now = time.Now
	}
	return &NoteService{repo: repo, now: now}
}

// NoteListFilter selects one page of notes. Zero values mean defaults: view "active",
// no text or tag filter, the first page, and a page size of 30 (at most 100).
type NoteListFilter struct {
	View   string
	Query  string
	Tag    string
	Cursor string
	Limit  int
}

// CreateNote saves a new note. source must be model.NoteSourceWeb or model.NoteSourceChat.
// The stored tags are the given tags plus the #hashtags in body.
// Errors: ErrNoteBodyEmpty, ErrNoteBodyTooLong, ErrInvalidNoteSource.
func (s *NoteService) CreateNote(ctx context.Context, userID uuid.UUID, body string, tags []string, source string) (*dto.NoteItem, error) {
	if source != model.NoteSourceWeb && source != model.NoteSourceChat {
		return nil, ErrInvalidNoteSource
	}
	text, err := normalizeNoteBody(body)
	if err != nil {
		return nil, err
	}

	now := s.now()
	n := &model.Note{
		ID:        uuid.New(),
		UserID:    userID,
		Body:      text,
		Tags:      encodeNoteTags(textutil.MergeTags(tags, text)),
		Source:    source,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.repo.Create(ctx, n); err != nil {
		return nil, err
	}
	item := toNoteItem(n)
	return &item, nil
}

// Get returns one of the user's notes in any state: active, archived or in Trash.
// Errors: gorm.ErrRecordNotFound for a missing note or one that belongs to another user.
func (s *NoteService) Get(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (*dto.NoteItem, error) {
	n, err := s.repo.GetAny(ctx, userID, noteID)
	if err != nil {
		return nil, err
	}
	item := toNoteItem(n)
	return &item, nil
}

// UpdateNote changes an owned note that is not in Trash. A nil field is left alone.
// Tags become the given tags (or the current tags when req.Tags is nil), plus any
// #hashtag in the new body that the old body did not have. Editing the text never
// removes a tag by itself.
// Errors: ErrNoteBodyEmpty, ErrNoteBodyTooLong, ErrNotePinnedArchived, gorm.ErrRecordNotFound.
func (s *NoteService) UpdateNote(ctx context.Context, userID uuid.UUID, noteID uuid.UUID, req dto.UpdateNoteRequest) (*dto.NoteItem, error) {
	n, err := s.repo.Get(ctx, userID, noteID)
	if err != nil {
		return nil, err
	}

	if req.Pinned != nil && *req.Pinned && n.ArchivedAt != nil {
		return nil, ErrNotePinnedArchived
	}

	oldBody := n.Body
	if req.Body != nil {
		text, err := normalizeNoteBody(*req.Body)
		if err != nil {
			return nil, err
		}
		n.Body = text
	}

	base := n.TagList()
	if req.Tags != nil {
		base = *req.Tags
	}
	combined := append(append([]string{}, base...), addedHashtags(oldBody, n.Body)...)
	n.Tags = encodeNoteTags(combined)

	if req.Pinned != nil {
		n.Pinned = *req.Pinned
	}
	n.UpdatedAt = s.now()

	if err := s.repo.Save(ctx, n); err != nil {
		return nil, err
	}
	item := toNoteItem(n)
	return &item, nil
}

// Archive moves a note to the archive and unpins it. Archiving an archived note keeps its
// original archive time.
func (s *NoteService) Archive(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (*dto.NoteItem, error) {
	n, err := s.repo.Get(ctx, userID, noteID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if n.ArchivedAt == nil {
		n.ArchivedAt = &now
	}
	n.Pinned = false
	n.UpdatedAt = now
	if err := s.repo.Save(ctx, n); err != nil {
		return nil, err
	}
	item := toNoteItem(n)
	return &item, nil
}

// Unarchive moves a note back to Notes.
func (s *NoteService) Unarchive(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (*dto.NoteItem, error) {
	n, err := s.repo.Get(ctx, userID, noteID)
	if err != nil {
		return nil, err
	}
	if n.ArchivedAt != nil {
		n.ArchivedAt = nil
		n.UpdatedAt = s.now()
		if err := s.repo.Save(ctx, n); err != nil {
			return nil, err
		}
	}
	item := toNoteItem(n)
	return &item, nil
}

// Trash moves an owned note from Notes or Archive to Trash. Notes already in Trash, and
// notes that do not exist or belong to another user, return gorm.ErrRecordNotFound.
func (s *NoteService) Trash(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) error {
	affected, err := s.repo.Trash(ctx, userID, noteID)
	if err != nil {
		return err
	}
	if affected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// Restore moves a note out of Trash, back to Notes or Archive as it was.
// Errors: gorm.ErrRecordNotFound, ErrNoteNotInTrash.
func (s *NoteService) Restore(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) (*dto.NoteItem, error) {
	n, err := s.repo.GetAny(ctx, userID, noteID)
	if err != nil {
		return nil, err
	}
	if !n.DeletedAt.Valid {
		return nil, ErrNoteNotInTrash
	}
	affected, err := s.repo.Restore(ctx, userID, noteID)
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	n.DeletedAt = gorm.DeletedAt{}
	item := toNoteItem(n)
	return &item, nil
}

// DeleteForever removes a note that is in Trash. Errors: gorm.ErrRecordNotFound, ErrNoteNotInTrash.
func (s *NoteService) DeleteForever(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) error {
	n, err := s.repo.GetAny(ctx, userID, noteID)
	if err != nil {
		return err
	}
	if !n.DeletedAt.Valid {
		return ErrNoteNotInTrash
	}
	affected, err := s.repo.DeletePermanent(ctx, userID, noteID)
	if err != nil {
		return err
	}
	if affected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// EmptyTrash removes all of the user's notes in Trash and returns how many were removed.
func (s *NoteService) EmptyTrash(ctx context.Context, userID uuid.UUID) (int64, error) {
	return s.repo.EmptyTrash(ctx, userID)
}

// List returns one page of the user's notes. next_cursor is nil on the last page.
// Errors: ErrInvalidNoteView, ErrInvalidNoteCursor.
func (s *NoteService) List(ctx context.Context, userID uuid.UUID, f NoteListFilter) (*dto.NoteListResponse, error) {
	view := f.View
	if view == "" {
		view = model.NoteViewActive
	}
	switch view {
	case model.NoteViewActive, model.NoteViewArchived, model.NoteViewTrash:
	default:
		return nil, ErrInvalidNoteView
	}

	offset := 0
	if f.Cursor != "" {
		parsed, err := strconv.Atoi(f.Cursor)
		if err != nil || parsed < 0 {
			return nil, ErrInvalidNoteCursor
		}
		offset = parsed
	}

	limit := f.Limit
	if limit <= 0 {
		limit = noteDefaultPageSize
	}
	if limit > noteMaxPageSize {
		limit = noteMaxPageSize
	}

	tag := textutil.NormalizeTag(f.Tag)
	q := strings.TrimSpace(f.Query)

	// One extra row tells whether another page exists.
	rows, err := s.repo.List(ctx, userID, view, q, tag, offset, limit+1)
	if err != nil {
		return nil, err
	}

	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		c := strconv.Itoa(offset + limit)
		next = &c
	}

	items := make([]dto.NoteItem, 0, len(rows))
	for i := range rows {
		items = append(items, toNoteItem(&rows[i]))
	}
	return &dto.NoteListResponse{Notes: items, NextCursor: next}, nil
}

// PurgeExpired permanently deletes notes that have been in Trash for more than
// NoteTrashRetention before now. It returns the number of notes removed.
func (s *NoteService) PurgeExpired(ctx context.Context, now time.Time) (int64, error) {
	return s.repo.PurgeTrashedBefore(ctx, now.Add(-NoteTrashRetention))
}

func normalizeNoteBody(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return "", ErrNoteBodyEmpty
	}
	if utf8.RuneCountInString(text) > NoteMaxRunes {
		return "", ErrNoteBodyTooLong
	}
	return text, nil
}

// addedHashtags returns the #hashtags in newBody that oldBody did not have.
func addedHashtags(oldBody, newBody string) []string {
	existing := make(map[string]struct{})
	for _, tag := range textutil.ExtractHashtags(oldBody) {
		existing[tag] = struct{}{}
	}
	var added []string
	for _, tag := range textutil.ExtractHashtags(newBody) {
		if _, ok := existing[tag]; !ok {
			added = append(added, tag)
		}
	}
	return added
}

func encodeNoteTags(tags []string) []byte {
	return textutil.EncodeTagsJSON(tags)
}

func formatNoteTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func toNoteItem(n *model.Note) dto.NoteItem {
	item := dto.NoteItem{
		ID:        n.ID.String(),
		Body:      n.Body,
		Tags:      n.TagList(),
		Pinned:    n.Pinned,
		Source:    n.Source,
		CreatedAt: formatNoteTime(n.CreatedAt),
		UpdatedAt: formatNoteTime(n.UpdatedAt),
	}
	if n.ArchivedAt != nil {
		s := formatNoteTime(*n.ArchivedAt)
		item.ArchivedAt = &s
	}
	if n.DeletedAt.Valid {
		deleted := formatNoteTime(n.DeletedAt.Time)
		purge := formatNoteTime(n.DeletedAt.Time.Add(NoteTrashRetention))
		item.DeletedAt = &deleted
		item.PurgeAt = &purge
	}
	return item
}
