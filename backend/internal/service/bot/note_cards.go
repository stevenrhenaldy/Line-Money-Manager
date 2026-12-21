package bot

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
)

const (
	// noteSavedFirstLineRunes and noteListFirstLineRunes keep one note to one line on a card.
	noteSavedFirstLineRunes = 80
	noteListFirstLineRunes  = 60
	// noteSavedMaxTagPills keeps the tag row short; the rest are counted as "+N".
	noteSavedMaxTagPills = 3
	noteTagPillRunes     = 16
)

// noteFirstLine returns the first line of a note body, trimmed.
func noteFirstLine(body string) string {
	line, _, _ := strings.Cut(body, "\n")
	return strings.TrimSpace(line)
}

// notesURL is the LIFF notes page, built the same way as the debts link.
func notesURL(liffURL string) string {
	return strings.TrimRight(liffURL, "/") + "/#/notes"
}

// noteURL is the LIFF page of one note.
func noteURL(liffURL, noteID string) string {
	return notesURL(liffURL) + "/" + noteID
}

// flexPill is a small rounded label with a tinted background, sized to its text.
func flexPill(text string, tone flexTone) *messaging_api.FlexBox {
	return &messaging_api.FlexBox{
		Layout:          messaging_api.FlexBoxLAYOUT_VERTICAL,
		Flex:            0,
		BackgroundColor: tone.bg,
		CornerRadius:    "xxl",
		PaddingTop:      "xs",
		PaddingBottom:   "xs",
		PaddingStart:    "md",
		PaddingEnd:      "md",
		Contents: []messaging_api.FlexComponentInterface{
			&messaging_api.FlexText{
				Text:     text,
				Size:     "xs",
				Weight:   messaging_api.FlexTextWEIGHT_BOLD,
				Color:    tone.text,
				MaxLines: 1,
				Wrap:     false,
			},
		},
	}
}

// flexTagPills centres up to noteSavedMaxTagPills tags, then a "+N" pill for the rest.
func flexTagPills(tags []string) messaging_api.FlexComponentInterface {
	contents := []messaging_api.FlexComponentInterface{&messaging_api.FlexFiller{Flex: 1}}
	for i, tag := range tags {
		if i == noteSavedMaxTagPills {
			contents = append(contents, flexPill("+"+strconv.Itoa(len(tags)-i), flexToneInfo))
			break
		}
		label := textutil.TruncateRunes("#"+strings.TrimLeft(tag, "#"), noteTagPillRunes, true)
		contents = append(contents, flexPill(label, flexToneInfo))
	}
	contents = append(contents, &messaging_api.FlexFiller{Flex: 1})
	return &messaging_api.FlexBox{
		Layout:   messaging_api.FlexBoxLAYOUT_HORIZONTAL,
		Spacing:  "sm",
		Margin:   "md",
		Contents: contents,
	}
}

// buildNoteSavedMessage is the card sent after a note is saved: its first line, its tags,
// and Undo (moves the note to Trash) plus Open Notes, which opens this note, when the LIFF URL is set.
func buildNoteSavedMessage(langCode string, note *dto.NoteItem, liffURL string) messaging_api.MessageInterface {
	label := i18n.T(langCode, "note_saved")

	bodyContents := []messaging_api.FlexComponentInterface{
		flexBadge(label, flexToneSuccess),
		&messaging_api.FlexText{
			Text:     textutil.TruncateRunes(noteFirstLine(note.Body), noteSavedFirstLineRunes, true),
			Size:     "md",
			Weight:   messaging_api.FlexTextWEIGHT_BOLD,
			Color:    flexText,
			Align:    messaging_api.FlexTextALIGN_CENTER,
			Wrap:     false,
			MaxLines: 1,
			Margin:   "md",
		},
	}
	if len(note.Tags) > 0 {
		bodyContents = append(bodyContents, flexTagPills(note.Tags))
	}

	undoBytes, _ := json.Marshal(map[string]any{
		"action":  noteUndoAction,
		"note_id": note.ID,
	})
	undo := flexSecondaryButton(&messaging_api.PostbackAction{
		Label: textutil.TruncateRunes(i18n.T(langCode, "btn_undo"), 20, false),
		Data:  string(undoBytes),
	})
	footer := flexFooterButtons(undo)
	if liffURL != "" {
		footer = flexFooterButtons(undo, flexPrimaryButton(&messaging_api.UriAction{
			Label: textutil.TruncateRunes(i18n.T(langCode, "note_open_notes"), 20, false),
			Uri:   noteURL(liffURL, note.ID),
		}))
	}

	return &messaging_api.FlexMessage{
		AltText: label,
		Contents: &messaging_api.FlexBubble{
			Body: &messaging_api.FlexBox{
				Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
				Contents: bodyContents,
			},
			Footer: footer,
		},
	}
}

// buildNoteListMessage is the reply to "notes" and "notes <search>": up to five active
// notes, pinned first, one line each. With no notes it replies with a short text instead.
func buildNoteListMessage(langCode string, cmd NoteListCommand, resp *dto.NoteListResponse, liffURL string) messaging_api.MessageInterface {
	label := cmd.Query
	if cmd.Tag != "" {
		label = cmd.Tag
	}
	isSearch := label != ""

	if resp == nil || len(resp.Notes) == 0 {
		if isSearch {
			return &messaging_api.TextMessage{Text: i18n.T(langCode, "notes_search_empty", label)}
		}
		return &messaging_api.TextMessage{Text: i18n.T(langCode, "notes_list_empty")}
	}

	title := i18n.T(langCode, "notes_list_title")
	if isSearch {
		title = i18n.T(langCode, "notes_search_title", textutil.TruncateRunes(label, 40, true))
	}

	bodyContents := []messaging_api.FlexComponentInterface{
		&messaging_api.FlexText{
			Text:   title,
			Size:   "md",
			Weight: messaging_api.FlexTextWEIGHT_BOLD,
			Color:  flexText,
			Wrap:   true,
		},
	}
	for i, note := range resp.Notes {
		if i > 0 {
			bodyContents = append(bodyContents, &messaging_api.FlexSeparator{Margin: "sm", Color: flexBorder})
		}
		bodyContents = append(bodyContents, flexNoteRow(langCode, note))
	}
	if resp.NextCursor != nil {
		bodyContents = append(bodyContents, &messaging_api.FlexText{
			Text:   i18n.T(langCode, "notes_list_more"),
			Size:   "xs",
			Color:  flexMuted,
			Wrap:   true,
			Margin: "md",
		})
	}

	bubble := &messaging_api.FlexBubble{
		Body: &messaging_api.FlexBox{
			Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
			Contents: bodyContents,
		},
	}
	if liffURL != "" {
		bubble.Footer = flexFooterButtons(flexPrimaryButton(&messaging_api.UriAction{
			Label: textutil.TruncateRunes(i18n.T(langCode, "note_open_notes"), 20, false),
			Uri:   notesURL(liffURL),
		}))
	}

	return &messaging_api.FlexMessage{
		AltText:  title,
		Contents: bubble,
	}
}

// flexNoteRow is one note in a list: its first line cut to one line, and a Pinned pill.
func flexNoteRow(langCode string, note dto.NoteItem) messaging_api.FlexComponentInterface {
	row := []messaging_api.FlexComponentInterface{
		&messaging_api.FlexText{
			Text:     textutil.TruncateRunes(noteFirstLine(note.Body), noteListFirstLineRunes, true),
			Size:     "sm",
			Color:    flexText,
			Flex:     1,
			Wrap:     false,
			MaxLines: 1,
		},
	}
	if note.Pinned {
		row = append(row, flexPill(i18n.T(langCode, "note_pinned"), flexToneWarning))
	}
	return &messaging_api.FlexBox{
		Layout:        messaging_api.FlexBoxLAYOUT_HORIZONTAL,
		Spacing:       "sm",
		PaddingTop:    "sm",
		PaddingBottom: "sm",
		Contents:      row,
	}
}
