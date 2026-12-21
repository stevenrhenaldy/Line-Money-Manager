package bot

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"gorm.io/gorm"
)

// testNoteID is the id of the note used by the card tests.
const testNoteID = "6f1c2a4e-9b3d-4c1a-8e2f-0a1b2c3d4e5f"

// fakeNoteStore records what the chat asked of the notes service.
type fakeNoteStore struct {
	created   []string
	createTag []string
	createSrc string
	listCalls []service.NoteListFilter
	listItems []dto.NoteItem
	listNext  *string
	trashErr  error
	trashed   []uuid.UUID
	trashUser []uuid.UUID
}

func (f *fakeNoteStore) CreateNote(_ context.Context, userID uuid.UUID, body string, tags []string, source string) (*dto.NoteItem, error) {
	f.created = append(f.created, body)
	f.createTag = tags
	f.createSrc = source
	return &dto.NoteItem{ID: testNoteID, Body: body, Source: source}, nil
}

func (f *fakeNoteStore) Trash(_ context.Context, userID uuid.UUID, noteID uuid.UUID) error {
	f.trashUser = append(f.trashUser, userID)
	f.trashed = append(f.trashed, noteID)
	return f.trashErr
}

func (f *fakeNoteStore) List(_ context.Context, userID uuid.UUID, flt service.NoteListFilter) (*dto.NoteListResponse, error) {
	f.listCalls = append(f.listCalls, flt)
	return &dto.NoteListResponse{Notes: f.listItems, NextCursor: f.listNext}, nil
}

func noteTestUser(lang string) *model.User {
	return &model.User{ID: testutil.UUID(9), Language: &model.Language{Code: lang}}
}

// messageText returns the text of a TextMessage, or fails the test.
func messageText(t *testing.T, msg any) string {
	t.Helper()
	tm, ok := msg.(*messaging_api.TextMessage)
	if !ok {
		t.Fatalf("expected *messaging_api.TextMessage, got %T", msg)
	}
	return tm.Text
}

func TestNoteTextDispatch_SavesNoteWithoutTransaction(t *testing.T) {
	store := &fakeNoteStore{}
	svc := NewService(nil, nil, nil, nil, nil, nil)
	svc.SetNoteService(store)

	msgs, handled, err := svc.noteTextMessages(context.Background(), noteTestUser("en"), "note lunch with joel 150")
	if err != nil || !handled {
		t.Fatalf("handled=%v err=%v, want handled with no error", handled, err)
	}
	if len(store.created) != 1 || store.created[0] != "lunch with joel 150" {
		t.Fatalf("CreateNote bodies = %q, want one note \"lunch with joel 150\"", store.created)
	}
	if store.createSrc != model.NoteSourceChat {
		t.Errorf("source = %q, want %q", store.createSrc, model.NoteSourceChat)
	}
	if len(store.listCalls) != 0 {
		t.Errorf("list was called for a save: %+v", store.listCalls)
	}
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want 1 saved card", len(msgs))
	}
	fm, ok := msgs[0].(*messaging_api.FlexMessage)
	if !ok || fm.AltText != i18n.T("en", "note_saved") {
		t.Fatalf("expected the Note saved card, got %#v", msgs[0])
	}
}

func TestNoteTextDispatch_HashtagExpenseIsNotANote(t *testing.T) {
	store := &fakeNoteStore{}
	svc := NewService(nil, nil, nil, nil, nil, nil)
	svc.SetNoteService(store)

	for _, text := range []string{"#coffee 85", "# coffee 85"} {
		msgs, handled, err := svc.noteTextMessages(context.Background(), noteTestUser("en"), text)
		if err != nil || handled || len(msgs) != 0 {
			t.Errorf("%q: handled=%v msgs=%d err=%v, want not handled", text, handled, len(msgs), err)
		}
	}
	if len(store.created) != 0 {
		t.Fatalf("hashtag messages were saved as notes: %q", store.created)
	}

	entry, ok := ParseQuickEntry("#coffee 85")
	if !ok || entry.Amount != 85 {
		t.Fatalf("quick entry should still parse #coffee 85 as 85, got ok=%v entry=%+v", ok, entry)
	}
}

func TestNoteTextDispatch_CatatanAkuListsAndBareWordIsNotANote(t *testing.T) {
	store := &fakeNoteStore{listItems: []dto.NoteItem{{ID: testNoteID, Body: "passport renewal"}}}
	svc := NewService(nil, nil, nil, nil, nil, nil)
	svc.SetNoteService(store)

	msgs, handled, err := svc.noteTextMessages(context.Background(), noteTestUser("id"), "catatan aku")
	if err != nil || !handled {
		t.Fatalf("catatan aku: handled=%v err=%v", handled, err)
	}
	if len(store.created) != 0 {
		t.Fatalf("catatan aku must not save a note, saved %q", store.created)
	}
	if len(store.listCalls) != 1 {
		t.Fatalf("expected one list call, got %d", len(store.listCalls))
	}
	got := store.listCalls[0]
	if got.View != model.NoteViewActive || got.Query != "" || got.Tag != "" || got.Limit != noteListLimit {
		t.Errorf("list filter = %+v, want active, no query, limit %d", got, noteListLimit)
	}
	if fm, ok := msgs[0].(*messaging_api.FlexMessage); !ok || fm.AltText != i18n.T("id", "notes_list_title") {
		t.Errorf("expected the notes list card, got %#v", msgs[0])
	}
}

func TestNoteTextDispatch_CatatanAkuWithWordsIsANote(t *testing.T) {
	store := &fakeNoteStore{}
	svc := NewService(nil, nil, nil, nil, nil, nil)
	svc.SetNoteService(store)

	_, handled, err := svc.noteTextMessages(context.Background(), noteTestUser("id"), "catatan aku beli susu")
	if err != nil || !handled {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
	if len(store.created) != 1 || store.created[0] != "aku beli susu" {
		t.Fatalf("created %q, want \"aku beli susu\"", store.created)
	}
	if len(store.listCalls) != 0 {
		t.Errorf("should not list, got %+v", store.listCalls)
	}
}

func TestNoteTextDispatch_SearchAndTagFilter(t *testing.T) {
	store := &fakeNoteStore{}
	svc := NewService(nil, nil, nil, nil, nil, nil)
	svc.SetNoteService(store)
	ctx := context.Background()

	msgs, _, _ := svc.noteTextMessages(ctx, noteTestUser("en"), "notes joel")
	if store.listCalls[0].Query != "joel" || store.listCalls[0].Tag != "" {
		t.Errorf("word search filter = %+v", store.listCalls[0])
	}
	if got := messageText(t, msgs[0]); got != i18n.T("en", "notes_search_empty", "joel") {
		t.Errorf("empty search text = %q", got)
	}

	_, _, _ = svc.noteTextMessages(ctx, noteTestUser("en"), "notes #tokyo-trip")
	if got := store.listCalls[1]; got.Tag != "#tokyo-trip" || got.Query != "" {
		t.Errorf("tag search filter = %+v, want Tag #tokyo-trip and no Query", got)
	}
}

func TestNoteTextDispatch_EmptyHintAndTooLong(t *testing.T) {
	store := &fakeNoteStore{}
	svc := NewService(nil, nil, nil, nil, nil, nil)
	svc.SetNoteService(store)
	ctx := context.Background()

	msgs, handled, _ := svc.noteTextMessages(ctx, noteTestUser("en"), "note")
	if !handled || messageText(t, msgs[0]) != i18n.T("en", "note_empty_hint") {
		t.Errorf("bare note should reply with the hint, got handled=%v", handled)
	}

	long := strings.Repeat("長", service.NoteMaxRunes+1)
	msgs, handled, err := svc.noteTextMessages(ctx, noteTestUser("zh-TW"), "筆記 "+long)
	if err != nil || !handled {
		t.Fatalf("too long: handled=%v err=%v", handled, err)
	}
	if got := messageText(t, msgs[0]); got != i18n.T("zh-TW", "note_too_long", service.NoteMaxRunes) {
		t.Errorf("too long text = %q", got)
	}
	if len(store.created) != 0 {
		t.Fatalf("too long note was saved")
	}
}

func TestNoteUndoMessage(t *testing.T) {
	user := noteTestUser("zh-TW")
	data := map[string]any{"action": noteUndoAction, "note_id": testNoteID}

	store := &fakeNoteStore{}
	svc := NewService(nil, nil, nil, nil, nil, nil)
	svc.SetNoteService(store)

	msg, err := svc.noteUndoMessage(context.Background(), user, data)
	if err != nil {
		t.Fatalf("undo: %v", err)
	}
	if got := messageText(t, msg); got != i18n.T("zh-TW", "note_undone") {
		t.Errorf("success text = %q", got)
	}
	if len(store.trashed) != 1 || store.trashed[0].String() != testNoteID || store.trashUser[0] != testutil.UUID(9) {
		t.Errorf("trashed ids=%v users=%v, want note %s for user 9", store.trashed, store.trashUser, testNoteID)
	}

	// A malformed id is treated as a note that is already gone; nothing is trashed.
	store.trashed = nil
	bad := map[string]any{"action": noteUndoAction, "note_id": "42"}
	msg, err = svc.noteUndoMessage(context.Background(), user, bad)
	if err != nil || len(store.trashed) != 0 {
		t.Fatalf("malformed id: err=%v trashed=%v", err, store.trashed)
	}
	if got := messageText(t, msg); got != i18n.T("zh-TW", "note_undo_not_found") {
		t.Errorf("malformed id text = %q", got)
	}

	store.trashErr = gorm.ErrRecordNotFound
	msg, err = svc.noteUndoMessage(context.Background(), user, data)
	if err != nil {
		t.Fatalf("undo not found should not be an error, got %v", err)
	}
	if got := messageText(t, msg); got != i18n.T("zh-TW", "note_undo_not_found") {
		t.Errorf("already removed text = %q", got)
	}

	store.trashErr = errors.New("db down")
	if _, err := svc.noteUndoMessage(context.Background(), user, data); err == nil {
		t.Error("unexpected database errors should be returned")
	}
}

func TestBuildNoteSavedMessage_CardContent(t *testing.T) {
	note := &dto.NoteItem{
		ID:   testNoteID,
		Body: "call the landlord about the deposit\nsecond line that must not show",
		Tags: []string{"home", "rent", "todo", "urgent"},
	}
	msg := buildNoteSavedMessage("en", note, "https://liff.line.me/x")
	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	js := string(raw)

	for _, want := range []string{
		i18n.T("en", "note_saved"),
		"call the landlord about the deposit",
		"#home", "#rent", "#todo",
		"+1",
		`\"action\":\"undo_note\"`,
		`\"note_id\":\"` + testNoteID + `\"`,
		i18n.T("en", "btn_undo"),
		i18n.T("en", "note_open_notes"),
		"https://liff.line.me/x/#/notes/" + testNoteID,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("saved card missing %q:\n%s", want, js)
		}
	}
	if strings.Contains(js, "second line that must not show") {
		t.Errorf("saved card shows more than the first line")
	}
}

func TestBuildNoteSavedMessage_NoLIFFURLHasOnlyUndo(t *testing.T) {
	msg := buildNoteSavedMessage("id", &dto.NoteItem{ID: testNoteID, Body: "beli susu"}, "")
	raw, _ := json.Marshal(msg)
	js := string(raw)
	if strings.Contains(js, `"uri"`) {
		t.Errorf("card without LIFF URL should have no link button:\n%s", js)
	}
	if !strings.Contains(js, i18n.T("id", "btn_undo")) {
		t.Errorf("card should still have Undo:\n%s", js)
	}
}

func TestBuildNoteListMessage(t *testing.T) {
	resp := &dto.NoteListResponse{Notes: []dto.NoteItem{
		{ID: testNoteID, Body: "passport renewal", Pinned: true},
		{ID: testNoteID, Body: "beli hadiah"},
	}}
	msg := buildNoteListMessage("en", NoteListCommand{}, resp, "https://liff.line.me/x")
	raw, _ := json.Marshal(msg)
	js := string(raw)
	for _, want := range []string{
		i18n.T("en", "notes_list_title"), "passport renewal", "beli hadiah",
		i18n.T("en", "note_pinned"), "https://liff.line.me/x/#/notes",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("list card missing %q:\n%s", want, js)
		}
	}

	search := buildNoteListMessage("en", NoteListCommand{Tag: "#tokyo-trip"}, resp, "")
	if fm := search.(*messaging_api.FlexMessage); fm.AltText != i18n.T("en", "notes_search_title", "#tokyo-trip") {
		t.Errorf("search alt text = %q", fm.AltText)
	}

	empty := buildNoteListMessage("en", NoteListCommand{}, &dto.NoteListResponse{}, "")
	if got := messageText(t, empty); got != i18n.T("en", "notes_list_empty") {
		t.Errorf("empty list = %q", got)
	}
	noMatch := buildNoteListMessage("en", NoteListCommand{Query: "rent"}, &dto.NoteListResponse{}, "")
	if got := messageText(t, noMatch); got != i18n.T("en", "notes_search_empty", "rent") {
		t.Errorf("no match = %q", got)
	}
}
