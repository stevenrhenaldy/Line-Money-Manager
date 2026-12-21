package bot

import (
	"strings"
	"unicode"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
)

// noteWords start a note when they are the whole first word, followed by a space,
// a line break or the end of the message. A colon right after the word is allowed.
var noteWords = map[string]bool{
	"note": true, "!note": true, "/note": true, "nb": true,
	"catat": true, "catet": true, "catatan": true, "catetan": true,
}

// noteColonWords start a note only with a colon ("notes: x"). Bare "notes" lists notes.
var noteColonWords = map[string]bool{"notes": true}

// noteCJKWords are matched by prefix, because Chinese text has no spaces between
// words. They still need a space, a colon or a line break after them (see
// cutNoteCJKWord), so 筆記本 150 (a notebook) or 筆記型電腦 (a laptop) stay expenses.
var noteCJKWords = []string{"筆記", "記事", "备忘", "備忘"}

// ParseNoteCommand reads a chat message that saves a note, such as "note call the
// landlord" or "catatan beli hadiah". It returns the note body (trimmed, may hold
// line breaks). ok is false when the message is not a note. emptyHint is true when
// only the trigger word was sent, so the caller can reply with how to write a note.
// Expenses such as "#coffee 85" and near-misses such as "nbc" or "catetin" are not notes.
func ParseNoteCommand(text string) (body string, ok bool, emptyHint bool) {
	s := strings.TrimSpace(text)
	if _, isList := ParseNoteListCommand(s); isList {
		// "catatan aku" lists notes; it is never a note, even if sent to this parser directly.
		return "", false, false
	}

	for _, word := range noteCJKWords {
		if rest, found := cutNoteCJKWord(s, word); found {
			return noteBodyOrHint(rest)
		}
	}

	first, rest := splitFirstWord(s)
	word, hasColon := cutNoteColon(first)
	lower := strings.ToLower(word)
	if noteColonWords[lower] {
		if !hasColon {
			return "", false, false
		}
	} else if !noteWords[lower] {
		return "", false, false
	}
	return noteBodyOrHint(rest)
}

// NoteListCommand is a request to list or search the user's active notes. A search for a
// single #tag sets Tag and leaves Query empty; any other search sets Query. Both empty
// means the plain list of the most recent notes.
type NoteListCommand struct {
	Query string
	Tag   string
}

// noteListWords are the command words. With nothing after them they list notes,
// and with words after them they search.
var noteListWords = map[string]bool{
	"notes": true, "!notes": true, "/notes": true, "catatanku": true, "catetanku": true,
}

// noteListPhrases are two-word or single-word commands that only list when sent alone.
// "catatan aku beli susu" is a note, not a list command.
var noteListPhrases = map[string]bool{
	"catatan aku": true, "catetan aku": true, "catatan saya": true, "catetan saya": true,
	"我的筆記": true,
}

// ParseNoteListCommand reads the list and search commands:
//
//	notes, !notes, /notes, catatanku, catetanku, catatan aku, catetan aku,
//	catatan saya, catetan saya, 我的筆記            -> list
//	notes <words>, catatanku <words>, catetanku <words> -> search (or #tag filter)
func ParseNoteListCommand(text string) (NoteListCommand, bool) {
	s := strings.TrimSpace(text)
	first, rest := splitFirstWord(s)
	query := strings.TrimSpace(rest)

	if noteListWords[strings.ToLower(first)] {
		if query == "" {
			return NoteListCommand{}, true
		}
		return newNoteSearch(query), true
	}

	phrase := strings.ToLower(strings.Join(strings.Fields(s), " "))
	if noteListPhrases[phrase] {
		return NoteListCommand{}, true
	}
	return NoteListCommand{}, false
}

func newNoteSearch(query string) NoteListCommand {
	if strings.HasPrefix(query, "#") && !strings.ContainsFunc(query, unicode.IsSpace) &&
		textutil.NormalizeTag(query) != "" {
		return NoteListCommand{Tag: query}
	}
	return NoteListCommand{Query: query}
}

// splitFirstWord returns the text up to the first whitespace and the rest after it.
func splitFirstWord(s string) (first, rest string) {
	i := strings.IndexFunc(s, unicode.IsSpace)
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}

// cutNoteColon removes one colon (":" or the full-width "：") from the end of a word.
func cutNoteColon(word string) (string, bool) {
	if trimmed, found := strings.CutSuffix(word, ":"); found {
		return trimmed, true
	}
	if trimmed, found := strings.CutSuffix(word, "："); found {
		return trimmed, true
	}
	return word, false
}

// cutNoteCJKWord removes a CJK trigger word from the start of s. The word must be
// followed by the end of the message, whitespace or a colon (":" or "："), so
// compounds such as 筆記本 (notebook) or 備忘錄 are not treated as notes.
func cutNoteCJKWord(s, word string) (rest string, ok bool) {
	rest, found := strings.CutPrefix(s, word)
	if !found {
		return "", false
	}
	if rest == "" {
		return "", true
	}
	if trimmed, found := strings.CutPrefix(rest, ":"); found {
		return trimmed, true
	}
	if trimmed, found := strings.CutPrefix(rest, "："); found {
		return trimmed, true
	}
	if r := []rune(rest)[0]; unicode.IsSpace(r) {
		return rest, true
	}
	return "", false
}

func noteBodyOrHint(rest string) (body string, ok bool, emptyHint bool) {
	body = strings.TrimSpace(rest)
	if body == "" {
		return "", true, true
	}
	return body, true, false
}
