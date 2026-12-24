# Photos on transactions

Status: implemented. This explains the design and why it was chosen.

Keep a photo with a transaction: a receipt, a warranty card, or the thing that
was bought.

## Goals

- **Receipts are kept automatically**, and one switch in Settings turns that off.
- **Private.** Only the owner can open a photo. There are no public links.
- **Location removed.** Every photo is rewritten before it is saved, which drops
  the GPS position, phone model and other hidden details.
- **Small.** Photos are shrunk to about 0.5 MB or less.
- **Safe across updates.** Photos live outside the app container and are backed
  up with the database.

## How it works for the user

### In LINE

1. The user sends a receipt photo. The bot replies with the same card as before.
2. After **Confirm & Save**, the reply says the photo was kept. There is no extra
   button. With the switch off, no photo is kept.

Nothing is stored while the bot waits for an answer. The draft holds only LINE's
message ID, and the app downloads the photo again after the user confirms. If
LINE no longer has it, the transaction is still saved and the reply says the
photo could not be kept.

The bot only replies, so this uses no push messages.

### In the app

- **Add or edit a transaction:** a **Photos** section with an add button, small
  previews and a remove button. Up to 3 photos per transaction.
- **After scanning a receipt:** the photo is already in that section and can be
  removed before saving.
- **Transaction list:** a small photo icon on transactions that have one.
- **Viewing:** tap a preview to open it full screen.

Photos are uploaded after the transaction is saved. If an upload fails, the
transaction stays saved and the user can retry only the photo, so a retry never
creates a second transaction.

## What it should not do (first version)

- **No photos in exports or emails.** Files would become large, and a private
  photo could be forwarded by accident.
- **No photos on notes or IOUs.**
- **No attaching a photo from LINE to an older transaction.** Use the app.
- **No PDFs or videos.**
- **No reading a stored photo again** with OCR, and no searching inside photos.

## Saving a photo safely

| Step | What happens |
|---|---|
| 1. Browser | Shrinks the photo and turns it into a JPEG, for a quick upload |
| 2. Size check | At most 8 MiB, the same limit as receipt scanning |
| 3. Type check | JPEG, PNG or WebP, judged by content and not by file name |
| 4. Rewrite | The server turns it upright, shrinks it to 3 megapixels (2000 x 1500), removes hidden details and writes a new JPEG |
| 5. Store | Written to a temporary file, renamed into place, then recorded in the database |

The server always does step 4 itself and never trusts the browser to have done
it. The original file is never stored. The area is limited and not the long side,
so the small print of a long receipt stays readable.

Step 4 uses ImageMagick, which the Docker image already includes for receipt
scanning, so **no new dependency** is needed. It gets the same protection as
the QR code reader (both use `internal/imagetool`): memory and size limits, a
time limit, a named input format, at most two at once, and no access to the
app's secrets.

Tried on Alpine 3.25 with those limits: a 4000 x 3000 test photo with a GPS
position went from 3.9 MB to 0.5 MB in under half a second, upright and with no
location left. Real receipts still need testing, above all long ones with small
print.

iPhone HEIC photos are not accepted by the server. The browser has to convert
them in step 1. If it can't, the user sees a clear message.

## Where photos are stored

In a folder, not in PostgreSQL. In the database they would make every daily dump
carry every photo again.

```
/data/photos/<user id>/<photo id>.jpg
```

Both parts of the path are IDs made by the server. Nothing the user typed, such
as a file name, is ever used in a path.

**The feature is off until `PHOTO_DIR` is set.** While it is off, the buttons
are hidden. This matters because Watchtower replaces the container on every
release: without a volume, the next update would delete every photo.

`docker-compose.yml` gets a `photo_data` volume mounted at `/data/photos`, and
the Dockerfile creates the folder for `appuser` with a fixed user ID, so the
files stay readable after an image rebuild. At startup the app checks that it
can write there and logs an error if it can't. **The Portainer stack needs the
same two lines added by hand.**

### Limits

- 3 photos per transaction and 500 per user, at most about 250 MB for one user.
- Uploads are refused when the disk has less than 1 GB free. A full disk would
  also stop PostgreSQL, so photos have to give way first.

### Not encrypted

Photos are plain files on the server, like the database and its backups. Whoever
runs the server can open them. Help should say so in one sentence.

## Database

Migration `007_transaction_photos.sql` adds a table and the setting
`users.keep_receipt_photos`. The update needs no manual database steps.

`transaction_photos`:

- `id`
- `user_id` and `transaction_id`, both removed with their parent (cascade)
- `size_bytes`, `width`, `height`
- `created_at`

Indexes on `transaction_id` and on `user_id`.

## API

| Endpoint | Purpose |
|---|---|
| `POST /api/v1/transactions/:id/photos` | Add one photo |
| `GET /api/v1/transactions/:id/photos` | List a transaction's photos, without the images |
| `GET /api/v1/photos/:id` | The image itself |
| `DELETE /api/v1/photos/:id` | Remove one photo |

- Every call checks that the photo or transaction belongs to the signed-in user.
  Someone else's ID gives the same "not found" as an ID that doesn't exist.
- Uploads are rate limited, and get the 9 MiB request limit receipt scanning has.
- The limits are counted while holding a lock on the user's row, so uploads sent
  at the same moment can't slip past them.
- Images are sent with `Cache-Control: private, no-store`, and the address has no
  `.jpg` ending. Cloudflare caches by file ending, and a private photo must never
  sit in a shared cache.
- An `<img>` tag can't send the sign-in token, so the app fetches the image and
  shows it from memory (`blob:`, already allowed by the security policy). The
  token never goes into a URL.
- `/auth/me` tells the app whether photos are switched on, and the user's setting.

## Deleting

Transactions disappear in several ways: one at a time, in bulk, with Undo, with
a split bill, or with the whole account. Removing files in each of those places
would be easy to forget, so a cleanup catches everything:

1. Moving a transaction to Trash keeps its photos, so restoring it brings them
   back. The photo's database row goes when the transaction is removed for good.
   From then on nobody can open the photo, and its file is removed right after.
2. An hourly cleanup, next to the one for expired notes, removes files that still
   have no row. It skips files younger than one hour, which may still be in the middle
   of being saved.

Two additions:

- **Deleting the account** removes that user's folder straight away. The cleanup
  catches it if that fails.
- **Safety stop:** if more than half of all files, and at least 20, have no row,
  the cleanup removes nothing and logs an error. That happens when an old
  database backup is restored, not in normal use, because emptying Trash removes
  its files itself. The README explains how to run the cleanup by hand
  (`cli photos:cleanup --force`).

## Backups

The current backup covers only PostgreSQL. A database restored without its photos
would show previews that can't be opened.

- The `backup` service also mounts the photo volume, **read-only**.
- It dumps the database first and copies photos second, so every photo in the
  dump has its file.
- Photos never change after saving, so only new ones are copied. There is one
  copy, not one per day.
- Photos deleted in the app stay in the backup for `BACKUP_RETENTION_DAYS`
  (14 by default), then go too. Otherwise a deleted photo would live forever.
- `make backup` and `make backup-restore` do the same. The restore guide covers
  both parts and their order: stop the app, photos, database, start the app.

The backup service is optional today (`--profile backup`). Production should have
it running before photos are switched on.

If a file is missing, the app shows "Photo not available" and the rest of the
transaction works normally.

## Things to watch

- **Search results** come from Meilisearch. The photo icon is looked up in
  PostgreSQL for the rows on screen, in one query, so no search rebuild is needed.
- **Memory:** scanning and rewriting must share the same "two at once" limit, or
  the two features together could use twice the memory.
- **LINE's in-app browser:** picking, shrinking and showing a photo must be tried
  on a real iPhone and a real Android phone.
- **NPMplus:** `client_max_body_size 10m`, already in the README, is enough.

## Release

1. Add the volume and `PHOTO_DIR` to the Portainer stack, and make sure the
   backup is running.
2. Release. Watchtower updates the app.
3. Add a photo, recreate the container once, and check that it is still there.

If step 1 is skipped, the app runs as before with photos switched off.

## Decisions

- Photos go in their own folder, with their own backup.
- Location and other hidden details are always removed.
- Photos are shrunk, and the original is not kept.
- Only the owner can open a photo.
- Scanned receipts are kept automatically, with one switch to turn it off.
- 3 photos per transaction and 500 per user.
