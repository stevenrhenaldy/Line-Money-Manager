package service

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"gorm.io/gorm"
)

// fakeNoteRepo keeps notes in memory with the same scoping as NoteRepository: queries
// are per user, default reads skip Trash, and trash-only calls see only trashed notes.
type fakeNoteRepo struct {
	notes map[uuid.UUID]*model.Note
	now   func() time.Time
}

func (f *fakeNoteRepo) owned(userID uuid.UUID, noteID uuid.UUID) *model.Note {
	n, ok := f.notes[noteID]
	if !ok || n.UserID != userID {
		return nil
	}
	return n
}

func (f *fakeNoteRepo) List(_ context.Context, userID uuid.UUID, view, q, tag string, offset, limit int) ([]model.Note, error) {
	var out []model.Note
	for _, n := range f.notes {
		if n.UserID != userID {
			continue
		}
		trashed := n.DeletedAt.Valid
		archived := n.ArchivedAt != nil
		switch view {
		case model.NoteViewTrash:
			if !trashed {
				continue
			}
		case model.NoteViewArchived:
			if trashed || !archived {
				continue
			}
		default:
			if trashed || archived {
				continue
			}
		}
		if q != "" && !strings.Contains(strings.ToLower(n.Body), strings.ToLower(q)) {
			continue
		}
		if tag != "" && !containsString(n.TagList(), tag) {
			continue
		}
		out = append(out, *n)
	}
	sort.Slice(out, func(i, j int) bool { return fakeNoteBefore(view, &out[i], &out[j]) })

	if offset >= len(out) {
		return []model.Note{}, nil
	}
	end := min(offset+limit, len(out))
	return out[offset:end], nil
}

func fakeNoteBefore(view string, a, b *model.Note) bool {
	switch view {
	case model.NoteViewTrash:
		if !a.DeletedAt.Time.Equal(b.DeletedAt.Time) {
			return a.DeletedAt.Time.After(b.DeletedAt.Time)
		}
	case model.NoteViewArchived:
		if !a.ArchivedAt.Equal(*b.ArchivedAt) {
			return a.ArchivedAt.After(*b.ArchivedAt)
		}
	default:
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.After(b.CreatedAt)
		}
	}
	return a.ID.String() > b.ID.String()
}

func (f *fakeNoteRepo) Get(_ context.Context, userID uuid.UUID, noteID uuid.UUID) (*model.Note, error) {
	n := f.owned(userID, noteID)
	if n == nil || n.DeletedAt.Valid {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *n
	return &cp, nil
}

func (f *fakeNoteRepo) GetAny(_ context.Context, userID uuid.UUID, noteID uuid.UUID) (*model.Note, error) {
	n := f.owned(userID, noteID)
	if n == nil {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *n
	return &cp, nil
}

func (f *fakeNoteRepo) Create(_ context.Context, note *model.Note) error {
	if f.notes == nil {
		f.notes = make(map[uuid.UUID]*model.Note)
	}
	if note.ID == uuid.Nil {
		note.ID = uuid.New()
	}
	cp := *note
	f.notes[note.ID] = &cp
	return nil
}

func (f *fakeNoteRepo) Save(_ context.Context, note *model.Note) error {
	n := f.owned(note.UserID, note.ID)
	if n == nil || n.DeletedAt.Valid {
		return gorm.ErrRecordNotFound
	}
	deleted := n.DeletedAt
	*n = *note
	n.DeletedAt = deleted
	return nil
}

func (f *fakeNoteRepo) Trash(_ context.Context, userID uuid.UUID, noteID uuid.UUID) (int64, error) {
	n := f.owned(userID, noteID)
	if n == nil || n.DeletedAt.Valid {
		return 0, nil
	}
	n.DeletedAt = gorm.DeletedAt{Time: f.now(), Valid: true}
	return 1, nil
}

func (f *fakeNoteRepo) Restore(_ context.Context, userID uuid.UUID, noteID uuid.UUID) (int64, error) {
	n := f.owned(userID, noteID)
	if n == nil || !n.DeletedAt.Valid {
		return 0, nil
	}
	n.DeletedAt = gorm.DeletedAt{}
	return 1, nil
}

func (f *fakeNoteRepo) DeletePermanent(_ context.Context, userID uuid.UUID, noteID uuid.UUID) (int64, error) {
	n := f.owned(userID, noteID)
	if n == nil || !n.DeletedAt.Valid {
		return 0, nil
	}
	delete(f.notes, noteID)
	return 1, nil
}

func (f *fakeNoteRepo) EmptyTrash(_ context.Context, userID uuid.UUID) (int64, error) {
	var count int64
	for id, n := range f.notes {
		if n.UserID == userID && n.DeletedAt.Valid {
			delete(f.notes, id)
			count++
		}
	}
	return count, nil
}

func (f *fakeNoteRepo) PurgeTrashedBefore(_ context.Context, cutoff time.Time) (int64, error) {
	var count int64
	for id, n := range f.notes {
		if n.DeletedAt.Valid && n.DeletedAt.Time.Before(cutoff) {
			delete(f.notes, id)
			count++
		}
	}
	return count, nil
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// newNoteTestService returns a service with an in-memory repo and a clock the test can move.
func newNoteTestService() (*NoteService, *fakeNoteRepo, *time.Time) {
	clock := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	repo := &fakeNoteRepo{notes: make(map[uuid.UUID]*model.Note)}
	repo.now = func() time.Time { return clock }
	svc := newNoteServiceWithDeps(repo, func() time.Time { return clock })
	return svc, repo, &clock
}

func assertNoteTags(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("tags = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tags = %v, want %v", got, want)
		}
	}
}

func TestNoteService_CreateMergesHashtags(t *testing.T) {
	svc, _, _ := newNoteTestService()
	ctx := context.Background()

	item, err := svc.CreateNote(ctx, testutil.UUID(1),
		"  buy milk #Groceries and #groceries #tokyo-trip  ",
		[]string{"work", "#Work"},
		model.NoteSourceChat,
	)
	if err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}
	if item.Body != "buy milk #Groceries and #groceries #tokyo-trip" {
		t.Fatalf("body not trimmed: %q", item.Body)
	}
	assertNoteTags(t, item.Tags, []string{"work", "groceries", "tokyo-trip"})
	if item.Source != model.NoteSourceChat || item.Pinned || item.ArchivedAt != nil || item.DeletedAt != nil || item.PurgeAt != nil {
		t.Fatalf("unexpected new note state: %+v", item)
	}

	if _, err := svc.CreateNote(ctx, testutil.UUID(1), "x", nil, "email"); !errors.Is(err, ErrInvalidNoteSource) {
		t.Fatalf("expected ErrInvalidNoteSource, got %v", err)
	}
}

func TestNoteService_BodyLengthLimits(t *testing.T) {
	svc, _, _ := newNoteTestService()
	ctx := context.Background()

	if _, err := svc.CreateNote(ctx, testutil.UUID(1), strings.Repeat("a", 2000), nil, model.NoteSourceWeb); err != nil {
		t.Fatalf("2000 characters should be accepted: %v", err)
	}
	// 2000 CJK characters are 6000 bytes but still 2000 characters.
	if _, err := svc.CreateNote(ctx, testutil.UUID(1), strings.Repeat("筆", 2000), nil, model.NoteSourceWeb); err != nil {
		t.Fatalf("2000 CJK characters should be accepted: %v", err)
	}
	// Surrounding whitespace is trimmed before counting.
	if _, err := svc.CreateNote(ctx, testutil.UUID(1), "  "+strings.Repeat("a", 2000)+"\n\n", nil, model.NoteSourceWeb); err != nil {
		t.Fatalf("trimmed 2000 characters should be accepted: %v", err)
	}
	if _, err := svc.CreateNote(ctx, testutil.UUID(1), strings.Repeat("a", 2001), nil, model.NoteSourceWeb); !errors.Is(err, ErrNoteBodyTooLong) {
		t.Fatalf("2001 characters: expected ErrNoteBodyTooLong, got %v", err)
	}
	if _, err := svc.CreateNote(ctx, testutil.UUID(1), " \n\t ", nil, model.NoteSourceWeb); !errors.Is(err, ErrNoteBodyEmpty) {
		t.Fatalf("blank body: expected ErrNoteBodyEmpty, got %v", err)
	}

	created, err := svc.CreateNote(ctx, testutil.UUID(1), "short", nil, model.NoteSourceWeb)
	if err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}
	long := strings.Repeat("b", 2001)
	if _, err := svc.UpdateNote(ctx, testutil.UUID(1), uuid.MustParse(created.ID), dto.UpdateNoteRequest{Body: &long}); !errors.Is(err, ErrNoteBodyTooLong) {
		t.Fatalf("update too long: expected ErrNoteBodyTooLong, got %v", err)
	}
	empty := "  "
	if _, err := svc.UpdateNote(ctx, testutil.UUID(1), uuid.MustParse(created.ID), dto.UpdateNoteRequest{Body: &empty}); !errors.Is(err, ErrNoteBodyEmpty) {
		t.Fatalf("update blank: expected ErrNoteBodyEmpty, got %v", err)
	}
}

func TestNoteService_UpdateTagRules(t *testing.T) {
	svc, _, _ := newNoteTestService()
	ctx := context.Background()

	created, err := svc.CreateNote(ctx, testutil.UUID(1), "call the landlord #home", nil, model.NoteSourceWeb)
	if err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}
	assertNoteTags(t, created.Tags, []string{"home"})
	id := uuid.MustParse(created.ID)

	// Removing a tag by hand.
	none := []string{}
	item, err := svc.UpdateNote(ctx, testutil.UUID(1), id, dto.UpdateNoteRequest{Tags: &none})
	if err != nil {
		t.Fatalf("remove tag failed: %v", err)
	}
	assertNoteTags(t, item.Tags, []string{})

	// Editing the text keeps the hand-removed tag removed, because #home was already in the text.
	text := "call the landlord about the deposit #home"
	item, err = svc.UpdateNote(ctx, testutil.UUID(1), id, dto.UpdateNoteRequest{Body: &text})
	if err != nil {
		t.Fatalf("edit text failed: %v", err)
	}
	assertNoteTags(t, item.Tags, []string{})

	// A NEW hashtag typed in the text is added.
	text += " #tokyo"
	item, err = svc.UpdateNote(ctx, testutil.UUID(1), id, dto.UpdateNoteRequest{Body: &text})
	if err != nil {
		t.Fatalf("add hashtag failed: %v", err)
	}
	assertNoteTags(t, item.Tags, []string{"tokyo"})

	// Tags given by hand replace the list; the text is not touched.
	trip := []string{"trip"}
	item, err = svc.UpdateNote(ctx, testutil.UUID(1), id, dto.UpdateNoteRequest{Tags: &trip})
	if err != nil {
		t.Fatalf("set tags failed: %v", err)
	}
	assertNoteTags(t, item.Tags, []string{"trip"})

	// An update with no fields changes nothing.
	item, err = svc.UpdateNote(ctx, testutil.UUID(1), id, dto.UpdateNoteRequest{})
	if err != nil {
		t.Fatalf("empty update failed: %v", err)
	}
	assertNoteTags(t, item.Tags, []string{"trip"})
	if item.Body != text {
		t.Fatalf("body changed by empty update: %q", item.Body)
	}
}

func TestNoteService_ArchiveUnpinsAndPinningArchivedFails(t *testing.T) {
	svc, _, _ := newNoteTestService()
	ctx := context.Background()

	created, err := svc.CreateNote(ctx, testutil.UUID(1), "packing list", nil, model.NoteSourceWeb)
	if err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}
	pin := true
	pinned, err := svc.UpdateNote(ctx, testutil.UUID(1), uuid.MustParse(created.ID), dto.UpdateNoteRequest{Pinned: &pin})
	if err != nil || !pinned.Pinned {
		t.Fatalf("pin failed: %+v, err=%v", pinned, err)
	}

	archived, err := svc.Archive(ctx, testutil.UUID(1), uuid.MustParse(created.ID))
	if err != nil {
		t.Fatalf("Archive failed: %v", err)
	}
	if archived.Pinned || archived.ArchivedAt == nil {
		t.Fatalf("archive should unpin and set archived_at: %+v", archived)
	}

	if _, err := svc.UpdateNote(ctx, testutil.UUID(1), uuid.MustParse(created.ID), dto.UpdateNoteRequest{Pinned: &pin}); !errors.Is(err, ErrNotePinnedArchived) {
		t.Fatalf("pinning archived note: expected ErrNotePinnedArchived, got %v", err)
	}

	unarchived, err := svc.Unarchive(ctx, testutil.UUID(1), uuid.MustParse(created.ID))
	if err != nil || unarchived.ArchivedAt != nil || unarchived.Pinned {
		t.Fatalf("Unarchive = %+v, err=%v", unarchived, err)
	}
}

func TestNoteService_TrashAndRestoreReturnsToArchive(t *testing.T) {
	svc, _, clock := newNoteTestService()
	ctx := context.Background()

	created, err := svc.CreateNote(ctx, testutil.UUID(1), "old trip list", nil, model.NoteSourceWeb)
	if err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}
	if _, err := svc.Archive(ctx, testutil.UUID(1), uuid.MustParse(created.ID)); err != nil {
		t.Fatalf("Archive failed: %v", err)
	}

	if err := svc.Trash(ctx, testutil.UUID(1), uuid.MustParse(created.ID)); err != nil {
		t.Fatalf("Trash failed: %v", err)
	}
	trashed, err := svc.List(ctx, testutil.UUID(1), NoteListFilter{View: model.NoteViewTrash})
	if err != nil || len(trashed.Notes) != 1 {
		t.Fatalf("trash list = %+v, err=%v", trashed, err)
	}
	note := trashed.Notes[0]
	if note.DeletedAt == nil || note.PurgeAt == nil || *note.PurgeAt != formatNoteTime(clock.Add(7*24*time.Hour)) {
		t.Fatalf("trash item should show deleted_at and purge_at 7 days later: %+v", note)
	}

	if list, _ := svc.List(ctx, testutil.UUID(1), NoteListFilter{View: model.NoteViewArchived}); len(list.Notes) != 0 {
		t.Fatalf("trashed note should leave Archive: %+v", list.Notes)
	}
	if list, _ := svc.List(ctx, testutil.UUID(1), NoteListFilter{}); len(list.Notes) != 0 {
		t.Fatalf("trashed note should not be in Notes: %+v", list.Notes)
	}

	// Trashed notes can only be restored or deleted forever.
	text := "changed"
	if _, err := svc.UpdateNote(ctx, testutil.UUID(1), uuid.MustParse(created.ID), dto.UpdateNoteRequest{Body: &text}); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("update trashed: expected not found, got %v", err)
	}
	if _, err := svc.Archive(ctx, testutil.UUID(1), uuid.MustParse(created.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("archive trashed: expected not found, got %v", err)
	}
	if err := svc.Trash(ctx, testutil.UUID(1), uuid.MustParse(created.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("trash twice: expected not found, got %v", err)
	}

	restored, err := svc.Restore(ctx, testutil.UUID(1), uuid.MustParse(created.ID))
	if err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	if restored.DeletedAt != nil || restored.PurgeAt != nil || restored.ArchivedAt == nil {
		t.Fatalf("restore should go back to Archive: %+v", restored)
	}
	if list, _ := svc.List(ctx, testutil.UUID(1), NoteListFilter{View: model.NoteViewArchived}); len(list.Notes) != 1 {
		t.Fatalf("restored note should be in Archive again: %+v", list.Notes)
	}
	if _, err := svc.Restore(ctx, testutil.UUID(1), uuid.MustParse(created.ID)); !errors.Is(err, ErrNoteNotInTrash) {
		t.Fatalf("restore of a non-trashed note: expected ErrNoteNotInTrash, got %v", err)
	}
}

func TestNoteService_DeleteForeverOnlyFromTrash(t *testing.T) {
	svc, _, _ := newNoteTestService()
	ctx := context.Background()

	a, err := svc.CreateNote(ctx, testutil.UUID(1), "a", nil, model.NoteSourceWeb)
	if err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}
	if err := svc.DeleteForever(ctx, testutil.UUID(1), uuid.MustParse(a.ID)); !errors.Is(err, ErrNoteNotInTrash) {
		t.Fatalf("delete forever of an active note: expected ErrNoteNotInTrash, got %v", err)
	}

	if err := svc.Trash(ctx, testutil.UUID(1), uuid.MustParse(a.ID)); err != nil {
		t.Fatalf("Trash failed: %v", err)
	}
	if err := svc.DeleteForever(ctx, testutil.UUID(1), uuid.MustParse(a.ID)); err != nil {
		t.Fatalf("DeleteForever from trash failed: %v", err)
	}
	if _, err := svc.Restore(ctx, testutil.UUID(1), uuid.MustParse(a.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("restore after delete forever: expected not found, got %v", err)
	}

	for _, body := range []string{"b", "c"} {
		note, err := svc.CreateNote(ctx, testutil.UUID(1), body, nil, model.NoteSourceWeb)
		if err != nil {
			t.Fatalf("CreateNote failed: %v", err)
		}
		if err := svc.Trash(ctx, testutil.UUID(1), uuid.MustParse(note.ID)); err != nil {
			t.Fatalf("Trash failed: %v", err)
		}
	}
	removed, err := svc.EmptyTrash(ctx, testutil.UUID(1))
	if err != nil || removed != 2 {
		t.Fatalf("EmptyTrash = %d, err=%v; want 2", removed, err)
	}
	if removed, _ := svc.EmptyTrash(ctx, testutil.UUID(1)); removed != 0 {
		t.Fatalf("second EmptyTrash = %d, want 0", removed)
	}
}

func TestNoteService_PurgeRemovesOnlyNotesTrashedOverSevenDays(t *testing.T) {
	svc, _, clock := newNoteTestService()
	ctx := context.Background()
	today := *clock

	*clock = today.Add(-8 * 24 * time.Hour)
	old, err := svc.CreateNote(ctx, testutil.UUID(1), "eight days in trash", nil, model.NoteSourceWeb)
	if err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}
	if err := svc.Trash(ctx, testutil.UUID(1), uuid.MustParse(old.ID)); err != nil {
		t.Fatalf("Trash failed: %v", err)
	}

	*clock = today.Add(-6 * 24 * time.Hour)
	recent, err := svc.CreateNote(ctx, testutil.UUID(1), "six days in trash", nil, model.NoteSourceWeb)
	if err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}
	if err := svc.Trash(ctx, testutil.UUID(1), uuid.MustParse(recent.ID)); err != nil {
		t.Fatalf("Trash failed: %v", err)
	}

	*clock = today
	removed, err := svc.PurgeExpired(ctx, *clock)
	if err != nil || removed != 1 {
		t.Fatalf("PurgeExpired = %d, err=%v; want 1", removed, err)
	}

	left, err := svc.List(ctx, testutil.UUID(1), NoteListFilter{View: model.NoteViewTrash})
	if err != nil || len(left.Notes) != 1 || left.Notes[0].ID != recent.ID {
		t.Fatalf("only the six-day-old note should remain in trash: %+v, err=%v", left, err)
	}
}

func TestNoteService_OtherUserCannotSeeOrChangeNotes(t *testing.T) {
	svc, _, _ := newNoteTestService()
	ctx := context.Background()

	mine, err := svc.CreateNote(ctx, testutil.UUID(1), "mine only", nil, model.NoteSourceWeb)
	if err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}

	if list, _ := svc.List(ctx, testutil.UUID(2), NoteListFilter{}); len(list.Notes) != 0 {
		t.Fatalf("user 2 sees notes: %+v", list.Notes)
	}

	text := "hijacked"
	if _, err := svc.UpdateNote(ctx, testutil.UUID(2), uuid.MustParse(mine.ID), dto.UpdateNoteRequest{Body: &text}); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("user 2 update: expected not found, got %v", err)
	}
	if _, err := svc.Archive(ctx, testutil.UUID(2), uuid.MustParse(mine.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("user 2 archive: expected not found, got %v", err)
	}
	if err := svc.Trash(ctx, testutil.UUID(2), uuid.MustParse(mine.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("user 2 trash: expected not found, got %v", err)
	}

	// Trash it as its owner, then try the trash-only actions as user 2.
	if err := svc.Trash(ctx, testutil.UUID(1), uuid.MustParse(mine.ID)); err != nil {
		t.Fatalf("owner Trash failed: %v", err)
	}
	if _, err := svc.Restore(ctx, testutil.UUID(2), uuid.MustParse(mine.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("user 2 restore: expected not found, got %v", err)
	}
	if err := svc.DeleteForever(ctx, testutil.UUID(2), uuid.MustParse(mine.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("user 2 delete forever: expected not found, got %v", err)
	}
	if removed, _ := svc.EmptyTrash(ctx, testutil.UUID(2)); removed != 0 {
		t.Fatalf("user 2 emptied %d notes", removed)
	}

	owner, err := svc.List(ctx, testutil.UUID(1), NoteListFilter{View: model.NoteViewTrash})
	if err != nil || len(owner.Notes) != 1 || owner.Notes[0].Body != "mine only" {
		t.Fatalf("owner's note was changed: %+v, err=%v", owner, err)
	}
}

func TestNoteService_ListOrderSearchTagAndPages(t *testing.T) {
	svc, _, clock := newNoteTestService()
	ctx := context.Background()
	start := *clock

	_, _ = svc.CreateNote(ctx, testutil.UUID(1), "buy milk", nil, model.NoteSourceWeb)
	*clock = start.Add(time.Minute)
	_, _ = svc.CreateNote(ctx, testutil.UUID(1), "Call mom #family", nil, model.NoteSourceWeb)
	*clock = start.Add(2 * time.Minute)
	pinnedNote, _ := svc.CreateNote(ctx, testutil.UUID(1), "pinned memo", nil, model.NoteSourceWeb)
	*clock = start.Add(3 * time.Minute)
	_, _ = svc.CreateNote(ctx, testutil.UUID(1), "tokyo packing #tokyo-trip", nil, model.NoteSourceWeb)
	pin := true
	if _, err := svc.UpdateNote(ctx, testutil.UUID(1), uuid.MustParse(pinnedNote.ID), dto.UpdateNoteRequest{Pinned: &pin}); err != nil {
		t.Fatalf("pin failed: %v", err)
	}

	page1, err := svc.List(ctx, testutil.UUID(1), NoteListFilter{Limit: 2})
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(page1.Notes) != 2 || page1.Notes[0].Body != "pinned memo" || page1.Notes[1].Body != "tokyo packing #tokyo-trip" {
		t.Fatalf("page 1 order wrong: %+v", page1.Notes)
	}
	if page1.NextCursor == nil || *page1.NextCursor != "2" {
		t.Fatalf("page 1 next_cursor = %v, want \"2\"", page1.NextCursor)
	}

	page2, err := svc.List(ctx, testutil.UUID(1), NoteListFilter{Limit: 2, Cursor: *page1.NextCursor})
	if err != nil || len(page2.Notes) != 2 || page2.NextCursor != nil {
		t.Fatalf("page 2 = %+v, err=%v; want 2 notes and no next cursor", page2, err)
	}

	if search, _ := svc.List(ctx, testutil.UUID(1), NoteListFilter{Query: "MILK"}); len(search.Notes) != 1 || search.Notes[0].Body != "buy milk" {
		t.Fatalf("search MILK = %+v", search.Notes)
	}
	if byTag, _ := svc.List(ctx, testutil.UUID(1), NoteListFilter{Tag: "Family"}); len(byTag.Notes) != 1 || byTag.Notes[0].Body != "Call mom #family" {
		t.Fatalf("tag family = %+v", byTag.Notes)
	}
	if byTag, _ := svc.List(ctx, testutil.UUID(1), NoteListFilter{Tag: "#tokyo-trip"}); len(byTag.Notes) != 1 {
		t.Fatalf("tag tokyo-trip = %+v", byTag.Notes)
	}

	if _, err := svc.List(ctx, testutil.UUID(1), NoteListFilter{View: "inbox"}); !errors.Is(err, ErrInvalidNoteView) {
		t.Fatalf("invalid view: expected ErrInvalidNoteView, got %v", err)
	}
	for _, cursor := range []string{"abc", "-1"} {
		if _, err := svc.List(ctx, testutil.UUID(1), NoteListFilter{Cursor: cursor}); !errors.Is(err, ErrInvalidNoteCursor) {
			t.Fatalf("cursor %q: expected ErrInvalidNoteCursor, got %v", cursor, err)
		}
	}
}

func TestNoteService_GetReturnsOwnedNoteInAnyState(t *testing.T) {
	svc, _, _ := newNoteTestService()
	ctx := context.Background()

	created, err := svc.CreateNote(ctx, testutil.UUID(1), "passport copy", []string{"travel"}, model.NoteSourceWeb)
	if err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}

	got, err := svc.Get(ctx, testutil.UUID(1), uuid.MustParse(created.ID))
	if err != nil || got.Body != "passport copy" || got.DeletedAt != nil {
		t.Fatalf("Get active = %+v, err=%v", got, err)
	}

	if err := svc.Trash(ctx, testutil.UUID(1), uuid.MustParse(created.ID)); err != nil {
		t.Fatalf("Trash failed: %v", err)
	}
	trashed, err := svc.Get(ctx, testutil.UUID(1), uuid.MustParse(created.ID))
	if err != nil {
		t.Fatalf("Get trashed failed: %v", err)
	}
	if trashed.DeletedAt == nil || trashed.PurgeAt == nil || trashed.ID != created.ID {
		t.Fatalf("trashed note should include deleted_at and purge_at: %+v", trashed)
	}

	if _, err := svc.Get(ctx, testutil.UUID(2), uuid.MustParse(created.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("another user's note: expected not found, got %v", err)
	}
	if _, err := svc.Get(ctx, testutil.UUID(1), uuid.New()); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("missing note: expected not found, got %v", err)
	}
}
