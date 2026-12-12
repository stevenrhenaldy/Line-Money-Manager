# Note-taking: plan

Status: implemented in v2.3.0 (merged into `v2-dev` and `master`). This page is the original plan; where the code differs, the code and the README are current.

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
| English | `note`, `notes:`, `!note`, `/note`, `nb` |
| Indonesian | `catat`, `catet`, `catatan`, `catetan` |
| Chinese | `筆記`, `記事`, `备忘`, `備忘` |

- Matching ignores letter case, and a colon after the word is allowed
  (`Note: ...`, `catatan: ...`, `NB: ...`).
- The trigger word is removed; the rest, trimmed, is the note.
- Chinese words also need a space, a colon or a line break after them, so
  compounds stay expenses: `筆記本 150` (a notebook) and `筆記型電腦` (a
  laptop) are not notes.
- Triggers must be the whole first word: `nb` matches `nb beli susu` and
  `NB: ...`, but not `nbc` or `nbsp`; `catet` doesn't match `catetin`.
- The list commands (`catatanku`, `catatan aku`, `catatan saya` and the same
  with `catetan`) are exact messages and are checked first, so they list notes
  instead of saving "aku" or "saya" as a note. `catatanku`/`catetanku` are one
  word, so they are not note triggers either.
- `catatan aku` and `catatan saya` list notes only when sent on their own.
  With more words after them they are a normal note: `catatan aku beli susu`
  saves "aku beli susu".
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
| `id` | UUID primary key, random (`gen_random_uuid()`), so the number of notes is not exposed |
| `user_id` | owner, indexed, deleted with the account (`ON DELETE CASCADE`) |
| `body` | the text, up to 2,000 characters |
| `tags` | JSON array: `#hashtags` from the text plus tags added by hand (see Tags) |
| `pinned` | boolean, for keeping a few notes at the top |
| `archived_at` | set when archived, empty otherwise |
| `deleted_at` | set when moved to Trash (GORM soft delete), empty otherwise |
| `source` | `chat` or `web` |
| `created_at`, `updated_at` | `created_at` is shown in the user's timezone |

Index on `(user_id, deleted_at, archived_at)` so the three views (Notes,
Archive, Trash) stay fast.

Notes belong to the user, not to a ledger: a note like "call the landlord"
isn't tied to the Personal or Travel ledger. If ledger-specific notes turn out
to be useful, a nullable `ledger_id` can be added later.

## Replies in the chat

After saving, reply with a small Flex card in the existing style (see
`flex_theme.go`):

- Header: "Note saved" with the first line of the note.
- Tags as pills, if any.
- Buttons: **Undo** (moves the note to Trash) and **Open notes** (LIFF
  `#/notes/<id>`, the note's own page).
- Undo does not expire. It only moves that one note to Trash, where it can
  still be restored for 7 days; if the note is already in Trash or gone, it
  replies "already removed".

New commands:

| Command | Does |
|---|---|
| `notes`, `!notes`, `/notes`, `catatanku`, `catetanku`, `catatan aku`, `catetan aku`, `catatan saya`, `catetan saya`, `我的筆記` | Shows the five most recent notes, pinned first, with an "Open notes" button |
| `notes <word>`, `catatanku <word>`, `catetanku <word>` | Searches notes for that word or `#tag` and shows up to five matches |

To keep the card short, each note in these lists shows only its first line,
cut to one line with "…". The full text is in the web app. Chat lists and
search only show active notes, never archived or trashed ones.

All replies are in the user's language (en, zh-TW, id), like the rest of the
bot.

## Archive and Trash

A note can be in one of three places:

| Place | Shown where | How it gets there | How it leaves |
|---|---|---|---|
| **Notes** | Web list, chat lists and search | New notes, Unarchive, Restore | Archive, Delete |
| **Archive** | Web "Archive" tab only | Archive | Unarchive, Delete |
| **Trash** | Web "Trash" tab only | Delete, chat Undo | Restore, Delete forever, automatic cleanup after 7 days |

### Archive

For notes that are done but worth keeping, such as an old trip packing list:
they stay out of the way without the 7-day clock of Trash. Archiving also
unpins the note. Archived notes are kept until the user deletes them, and are
included in the export.

### Trash

- **Delete** never removes a note straight away: it moves it to Trash. Each
  note in Trash shows "Deletes in N days" and a **Restore** button.
- Restore puts the note back where it came from (Notes or Archive), with its
  tags, pin and dates unchanged.
- **Delete forever** (one note) and **Empty trash** (all of them) remove notes
  immediately. Both ask for confirmation in the existing confirm modal and say
  the action can't be undone.
- **Automatic cleanup:** a background loop in `cmd/server/main.go`, like the
  existing recurring-transactions loop, runs every hour and permanently
  deletes notes that have been in Trash for more than 7 days. The 7 days are
  a constant in one place (`NoteTrashRetention`), and the query is safe to
  run on several servers at once.
- Trashed notes are not in the export, and are removed with the account.

## Tags

- Tags come from two places: `#hashtags` in the text (as today for
  transactions), and tags added or removed by hand in the web app.
- Editing the note text adds any new `#hashtags` to its tags but never removes
  tags on its own; tags are only removed by hand. This keeps one simple tag
  list per note.
- The web note editor uses the same tag input as the transaction form, with
  the same rules (up to 10 tags, 32 characters each) and suggestions from the
  user's existing tags, so a tag like `#tokyo-trip` can group both the trip's
  expenses and its notes.
- The Notes page has a tag filter, and `notes #tokyo-trip` in the chat lists
  notes with that tag.

## Web app

- New page `#/notes` in the navbar menu, with three tabs: **Notes**,
  **Archive** and **Trash** (`#/notes?tab=archive` and `?tab=trash` open them).
  - Notes: newest first and pinned on top, with a search box and a tag filter.
  - A **+ New note** button opens `#/notes/new`.
  - Each note is a card that links to its own page `#/notes/<id>`.
  - The note page (`NoteForm`) edits the text and tags, pins/unpins, archives
    and moves the note to Trash. Back returns to the tab the note is in.
  - Archive: unarchive and delete, from the note page.
  - Trash: the note page is read-only, with restore and delete forever; the
    list has Empty trash and the days left shown.
- API under `/api/v1/notes`:
  - `GET` with `view` (`active`, `archived`, `trash`), `q`, `tag`, `cursor`
  - `GET /:id` (any state, including Trash; a malformed or foreign id is a 404)
  - `POST`, `PUT /:id` (text, tags, pinned)
  - `POST /:id/archive`, `POST /:id/unarchive`
  - `DELETE /:id` (to Trash), `POST /:id/restore`
  - `DELETE /:id/permanent`, `DELETE /trash` (Empty trash)

  Every query is filtered by the signed-in user's ID, never by an ID from the
  request.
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

- Notes, including archived and trashed ones, are removed with the account
  (cascade). The export includes active and archived notes, as a separate
  sheet or file.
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
   owner-scoped queries for the three views, and tests.
3. **Archive, Trash and cleanup:** archive/restore/delete-forever service
   methods, the hourly cleanup loop, and tests that a note in Trash for 6 days
   stays and one for 8 days is removed.
4. **Bot:** dispatch order change in `handleTextMessage`, the saved card,
   Undo, and the `notes` list and search commands, with i18n strings in en,
   zh-TW and id.
5. **API:** `NoteController` and routes, with request validation and tests
   for ownership (user A can't read or change user B's notes).
6. **Web app:** `#/notes` page with the three tabs and tag input, navbar
   entry, i18n strings and Help section.
7. **Export and docs:** notes in the export, README and the bot help message.

## Decisions

- Undo on the saved card never expires; it moves that note to Trash.
- Deleting moves notes to Trash, restorable for 7 days, then removed
  automatically. Users can also delete forever or empty Trash themselves.
- Archive is included, for notes that are done but worth keeping.
- Tags can be added and removed by hand, not only through `#hashtags`.
- No `# ` trigger; `#` always means a tag.
- Chat lists show five notes, one line each.
