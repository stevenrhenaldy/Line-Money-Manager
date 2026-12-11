# Note-taking: plan

Status: planned, not started. Branch: `v2-notetaking`.

Let users jot down quick notes in the LINE chat, the same way they log
expenses today, and find them again in the web app. Examples:

```
note call the landlord about the deposit
note: passport renewal opens on the 15th
catatan beli hadiah ultah mama
筆記 下週三 牙醫 3:30
```

## Goals

- **Fast capture from chat.** One message, one note, no follow-up questions.
- **Never confused with money.** A note must not create a transaction or an
  IOU, and an expense message must not turn into a note.
- **Findable later.** List, search, tag filter, edit and delete in the web app.
- **Same rules as the rest of the app.** Hashtags become tags, the user's
  timezone sets the date, and the user's language is used for replies.

## How a message becomes a note

### Triggers

A message is a note only when it starts with one of these, followed by a
space or a line break and some text:

| Language | Words |
|---|---|
| English | `note`, `notes:`, `!note`, `/note` |
| Indonesian | `catat`, `catatan` |
| Chinese | `筆記`, `記事`, `备忘`, `備忘` |

- Matching ignores letter case, and a colon after the word is allowed
  (`Note: ...`, `catatan: ...`).
- The trigger word is removed; the rest, trimmed, is the note.
- **No `#` trigger.** `#` keeps meaning a tag, so `#groceries 150` stays an
  expense tagged `groceries`, as it is today. A `# ` (hash and space) trigger
  was considered and dropped: it is too easy to type by accident in place of
  a `#tag`, and the mistake would silently turn an expense into a note.
- A trigger word on its own (`note`) replies with a short hint on how to
  write a note instead of saving an empty one.

### Where it sits in the parser order

Notes are checked after the fixed commands (cancel, help, report, ledger,
debts list) and **before** IOU and quick income/expense parsing. That way
`note lunch with joel 150` is saved as a note, not a 150 expense.

While a guided entry is running (Income/Expense menu buttons), messages still
go to that flow, as they do today. `!cancel` stays the way out.

### Multi-line notes

Quick entries reject messages with line breaks; notes accept them. A note may
be a pasted list or several paragraphs. The first line is the title in lists.

### Limits

- Up to 2,000 characters; longer messages get a "too long" reply, and
  nothing is saved, rather than being cut silently.
- Up to 10 tags (the same limit as transactions).

## What is stored

New migration `016_notes.sql`:

| Column | Notes |
|---|---|
| `id` | primary key |
| `user_id` | owner, indexed, deleted with the account (`ON DELETE CASCADE`) |
| `body` | the text, up to 2,000 characters |
| `tags` | JSON array, from `textutil.ExtractHashtags` (same as transactions) |
| `pinned` | boolean, for keeping a few notes at the top |
| `source` | `chat` or `web` |
| `created_at`, `updated_at` | `created_at` is shown in the user's timezone |

Notes belong to the user, not to a ledger: a note like "call the landlord"
isn't tied to the Personal or Travel ledger. If ledger-specific notes turn out
to be useful, a nullable `ledger_id` can be added later.

## Replies in the chat

After saving, reply with a small Flex card in the existing style (see
`flex_theme.go`):

- Header: "Note saved" with the first line of the note.
- Tags as pills, if any.
- Buttons: **Undo** (deletes the note) and **Open notes** (LIFF `#/notes`).
- Undo does not expire. It only deletes that one note, so it is safe at any
  time; if the note was already deleted, it replies "already removed".

New commands:

| Command | Does |
|---|---|
| `notes`, `!notes`, `/notes`, `catatan saya`, `我的筆記` | Shows the five most recent notes, pinned first, with an "Open notes" button |
| `notes <word>` | Searches notes for that word or `#tag` and shows up to five matches |

To keep the card short, each note in these lists shows only its first line,
cut to one line with "…". The full text is in the web app.

All replies are in the user's language (en, zh-TW, id), like the rest of the
bot.

## Web app

- New page `#/notes` in the navbar menu, with:
  - A list, newest first and pinned on top, with a search box and a tag filter.
  - A text box at the top to add a note.
  - Inline edit, pin/unpin and delete (with the existing confirm modal).
- API under `/api/v1/notes`: `GET` (with `q`, `tag`, `cursor`), `POST`,
  `PUT /:id`, `DELETE /:id`, `POST /:id/pin`. Every query is filtered by the
  signed-in user's ID, never by an ID from the request.
- The Help page and the bot's `help` message gain a short "Notes" section.

## What it should not do

- **No money from notes.** A note never creates a transaction or an IOU, even
  if it contains an amount (`note owe joel 50` stays a note). Turning a note
  into an expense can be a later, explicit button, not a guess.
- **No catch-all.** Messages that don't start with a trigger are not saved as
  notes. Ordinary chat ("ok thanks", "see you at 5") must still be ignored, as
  it is today; otherwise every stray message fills the notes list.
- **No change to `#tag` entries.** `#coffee 85` keeps working as an expense.
- **No reminders or to-dos in the first version.** No due dates, checkboxes or
  push messages; they bring scheduling and LINE push costs. They can be a
  separate follow-up.
- **No photos or files.** Photos keep going to the receipt scanner.
- **No AI processing.** Notes are not sent to Gemini or any other service, and
  are not summarised or categorised automatically.
- **No group chats.** The bot only handles one-on-one chats today, and notes
  stay private to their owner.
- **No sharing or public links** to notes.

## Privacy and data

- Notes are included in account deletion (cascade) and, as a separate sheet
  or file, in the data export.
- Notes are not added to the Meilisearch transaction index. Search uses
  PostgreSQL `ILIKE` on the user's own notes, which is enough at this size. A
  `pg_trgm` index can come later if needed.
- Notes are never logged in full; logs show the note ID and length only.

## Work breakdown

1. **Parser:** `ParseNoteCommand` in `internal/service/bot/note_parser.go`,
   with table tests for every trigger and language, empty notes, multi-line
   notes and the 2,000-character limit, plus tests showing `#coffee 85` and
   `# coffee 85` are not notes and `#coffee 85` still parses as an expense.
2. **Storage:** migration `016_notes.sql`, `model.Note`, `NoteRepository` with
   owner-scoped queries, and tests.
3. **Bot:** dispatch order change in `handleTextMessage`, the saved card,
   Undo, and the `notes` list and search commands, with i18n strings in en,
   zh-TW and id.
4. **API:** `NoteController` and routes, with request validation and tests
   for ownership (user A can't read or change user B's notes).
5. **Web app:** `#/notes` page, navbar entry, i18n strings and Help section.
6. **Export and docs:** notes in the export, README and the bot help message.

## Decisions

- Undo on the saved card never expires (it only deletes that note).
- No `# ` trigger; `#` always means a tag.
- Chat lists show five notes, one line each.
