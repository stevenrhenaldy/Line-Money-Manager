//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"gorm.io/gorm"
)

// TestNotesOnPostgres runs the note queries that only PostgreSQL can check:
// ILIKE search with escaping, the JSONB tag filter, soft delete (Trash) and
// the cleanup of notes kept in Trash longer than NoteTrashRetention.
func TestNotesOnPostgres(t *testing.T) {
	_, db, _ := setupIntegrationEnv(t)
	ctx := context.Background()

	owner := &model.User{LineUserID: "U-notes-owner"}
	other := &model.User{LineUserID: "U-notes-other"}
	for _, u := range []*model.User{owner, other} {
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
	}

	svc := service.NewNoteService(repository.NewNoteRepository(db))

	grocery, err := svc.CreateNote(ctx, owner.ID, "Buy milk #Groceries\n100% oat please", nil, model.NoteSourceChat)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(grocery.Tags) != 1 || grocery.Tags[0] != "groceries" {
		t.Fatalf("tags = %v, want [groceries]", grocery.Tags)
	}
	plain, err := svc.CreateNote(ctx, owner.ID, "call the landlord", []string{"home"}, model.NoteSourceWeb)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.CreateNote(ctx, other.ID, "someone else's milk", nil, model.NoteSourceWeb); err != nil {
		t.Fatalf("create other: %v", err)
	}

	list := func(f service.NoteListFilter) []string {
		t.Helper()
		res, err := svc.List(ctx, owner.ID, f)
		if err != nil {
			t.Fatalf("list %+v: %v", f, err)
		}
		ids := make([]string, 0, len(res.Notes))
		for _, n := range res.Notes {
			ids = append(ids, n.ID)
		}
		return ids
	}

	// ILIKE is case-insensitive, scoped to the owner, and treats % literally.
	if got := list(service.NoteListFilter{Query: "MILK"}); len(got) != 1 || got[0] != grocery.ID {
		t.Fatalf("search MILK = %v, want [%s]", got, grocery.ID)
	}
	if got := list(service.NoteListFilter{Query: "100%"}); len(got) != 1 {
		t.Fatalf("search 100%% = %v, want the grocery note only", got)
	}
	if got := list(service.NoteListFilter{Query: "%"}); len(got) != 1 {
		t.Fatalf("search %% matched %v; %% must be literal", got)
	}
	// JSONB tag filter.
	if got := list(service.NoteListFilter{Tag: "home"}); len(got) != 1 || got[0] != plain.ID {
		t.Fatalf("tag home = %v, want [%s]", got, plain.ID)
	}

	// Archive, then Trash, then Restore goes back to Archive.
	if _, err := svc.Archive(ctx, owner.ID, uuid.MustParse(plain.ID)); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if err := svc.Trash(ctx, owner.ID, uuid.MustParse(plain.ID)); err != nil {
		t.Fatalf("trash: %v", err)
	}
	if got := list(service.NoteListFilter{View: model.NoteViewTrash}); len(got) != 1 || got[0] != plain.ID {
		t.Fatalf("trash view = %v, want [%s]", got, plain.ID)
	}
	if err := svc.Trash(ctx, owner.ID, uuid.MustParse(plain.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("second trash err = %v, want not found", err)
	}
	restored, err := svc.Restore(ctx, owner.ID, uuid.MustParse(plain.ID))
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if restored.ArchivedAt == nil {
		t.Fatalf("restored note should be back in Archive")
	}

	// Another user can't trash or delete the owner's note.
	if err := svc.Trash(ctx, other.ID, uuid.MustParse(grocery.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("other user trash err = %v, want not found", err)
	}

	// Get reads a note in any state, but only for its owner.
	if got, err := svc.Get(ctx, owner.ID, uuid.MustParse(plain.ID)); err != nil || got.DeletedAt != nil {
		t.Fatalf("get active note = %+v, err=%v", got, err)
	}
	if _, err := svc.Get(ctx, other.ID, uuid.MustParse(grocery.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("other user get err = %v, want not found", err)
	}

	// Cleanup: a note 8 days in Trash is removed, one 6 days in Trash stays.
	if err := svc.Trash(ctx, owner.ID, uuid.MustParse(grocery.ID)); err != nil {
		t.Fatalf("trash grocery: %v", err)
	}
	if err := svc.Trash(ctx, owner.ID, uuid.MustParse(plain.ID)); err != nil {
		t.Fatalf("trash plain: %v", err)
	}
	now := time.Now()
	db.Unscoped().Model(&model.Note{}).Where("id = ?", grocery.ID).Update("deleted_at", now.Add(-8*24*time.Hour))
	db.Unscoped().Model(&model.Note{}).Where("id = ?", plain.ID).Update("deleted_at", now.Add(-6*24*time.Hour))
	purged, err := svc.PurgeExpired(ctx, now)
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if purged != 1 {
		t.Fatalf("purged %d notes, want 1", purged)
	}
	if got := list(service.NoteListFilter{View: model.NoteViewTrash}); len(got) != 1 || got[0] != plain.ID {
		t.Fatalf("trash after purge = %v, want [%s]", got, plain.ID)
	}

	// A trashed note can still be read by its owner, with its purge time.
	trashed, err := svc.Get(ctx, owner.ID, uuid.MustParse(plain.ID))
	if err != nil || trashed.DeletedAt == nil || trashed.PurgeAt == nil {
		t.Fatalf("get trashed note = %+v, err=%v; want deleted_at and purge_at", trashed, err)
	}
	if _, err := svc.Get(ctx, other.ID, uuid.MustParse(plain.ID)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("other user get trashed err = %v, want not found", err)
	}

	// Empty trash removes the rest; the other user's note is untouched.
	if n, err := svc.EmptyTrash(ctx, owner.ID); err != nil || n != 1 {
		t.Fatalf("empty trash = %d, %v; want 1, nil", n, err)
	}
	var remaining int64
	db.Unscoped().Model(&model.Note{}).Count(&remaining)
	if remaining != 1 {
		t.Fatalf("%d notes left in the table, want only the other user's", remaining)
	}
}
