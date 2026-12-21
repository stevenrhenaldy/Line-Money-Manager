package bot

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"gorm.io/gorm"
)

const (
	// noteListLimit is how many notes a chat list or search card shows.
	noteListLimit = 5
	// noteQueryMaxRunes caps the search text shown back and sent to the database.
	noteQueryMaxRunes = 100
	// noteUndoAction is the postback action of the Undo button on the saved card.
	noteUndoAction = "undo_note"
)

// NoteStore is the part of NoteService the LINE chat uses.
type NoteStore interface {
	CreateNote(ctx context.Context, userID uuid.UUID, body string, tags []string, source string) (*dto.NoteItem, error)
	Trash(ctx context.Context, userID uuid.UUID, noteID uuid.UUID) error
	List(ctx context.Context, userID uuid.UUID, f service.NoteListFilter) (*dto.NoteListResponse, error)
}

// SetNoteService enables notes in the chat. Without it, note messages are not handled
// here and fall through to the rest of the parser, as before notes existed.
func (s *Service) SetNoteService(ns NoteStore) {
	s.noteStore = ns
}

// noteTextMessages handles a text message as a note command: the list and search commands
// first, then saving a note. handled is false when the message is not a note command.
// It returns the messages to send and never touches transactions or IOUs.
func (s *Service) noteTextMessages(ctx context.Context, user *model.User, text string) ([]messaging_api.MessageInterface, bool, error) {
	langCode := user.LanguageCode()

	if cmd, ok := ParseNoteListCommand(text); ok {
		cmd.Query = textutil.TruncateRunes(cmd.Query, noteQueryMaxRunes, false)
		resp, err := s.noteStore.List(ctx, user.ID, service.NoteListFilter{
			View:  model.NoteViewActive,
			Query: cmd.Query,
			Tag:   cmd.Tag,
			Limit: noteListLimit,
		})
		if err != nil {
			return nil, true, err
		}
		return []messaging_api.MessageInterface{buildNoteListMessage(langCode, cmd, resp, s.liffURL())}, true, nil
	}

	body, ok, emptyHint := ParseNoteCommand(text)
	if !ok {
		return nil, false, nil
	}
	if emptyHint {
		return []messaging_api.MessageInterface{&messaging_api.TextMessage{Text: i18n.T(langCode, "note_empty_hint")}}, true, nil
	}
	if utf8.RuneCountInString(body) > service.NoteMaxRunes {
		return []messaging_api.MessageInterface{noteTooLongMessage(langCode)}, true, nil
	}

	// Chat notes never carry tags from the parser: #hashtags in the body are picked up by the service.
	item, err := s.noteStore.CreateNote(ctx, user.ID, body, nil, model.NoteSourceChat)
	if errors.Is(err, service.ErrNoteBodyTooLong) {
		return []messaging_api.MessageInterface{noteTooLongMessage(langCode)}, true, nil
	}
	if err != nil {
		return nil, true, err
	}
	return []messaging_api.MessageInterface{buildNoteSavedMessage(langCode, item, s.liffURL())}, true, nil
}

func noteTooLongMessage(langCode string) messaging_api.MessageInterface {
	return &messaging_api.TextMessage{Text: i18n.T(langCode, "note_too_long", service.NoteMaxRunes)}
}

// handleNoteUndo moves the note from the saved card to Trash and sends the result.
func (s *Service) handleNoteUndo(ctx context.Context, replyToken string, user *model.User, data map[string]any) error {
	msg, err := s.noteUndoMessage(ctx, user, data)
	if err != nil {
		return err
	}
	return s.reply(replyToken, msg)
}

// noteUndoMessage moves the note from the saved card to Trash. Undo never expires; a note
// that is already in Trash, or belongs to someone else, reports as already removed.
func (s *Service) noteUndoMessage(ctx context.Context, user *model.User, data map[string]any) (messaging_api.MessageInterface, error) {
	langCode := user.LanguageCode()
	rawID, _ := data["note_id"].(string)
	noteID, parseErr := uuid.Parse(rawID)
	if parseErr != nil {
		return &messaging_api.TextMessage{Text: i18n.T(langCode, "note_undo_not_found")}, nil
	}
	err := s.noteStore.Trash(ctx, user.ID, noteID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &messaging_api.TextMessage{Text: i18n.T(langCode, "note_undo_not_found")}, nil
	}
	if err != nil {
		return nil, err
	}
	return &messaging_api.TextMessage{Text: i18n.T(langCode, "note_undone")}, nil
}
