<div align="center">

<img src="frontend/public/icon/money_manager_trans_v1.png" alt="Line Money Manager Logo" width="110" />

# Line Money Manager

**Personal income & expense tracker for LINE Official Account (OA) with a modern LINE LIFF web dashboard.**

<p align="center">
  <a href="backend/go.mod"><img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white" alt="Go" height="20" /></a>
  <a href="frontend/package.json"><img src="https://img.shields.io/badge/Svelte-5-FF3E00?logo=svelte&logoColor=white" alt="Svelte" height="20" /></a>
  <a href="docker-compose.yml"><img src="https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white" alt="PostgreSQL" height="20" /></a>
  <a href="docker-compose.yml"><img src="https://img.shields.io/badge/Redis-7-DC382D?logo=redis&logoColor=white" alt="Redis" height="20" /></a>
  <a href="docker-compose.yml"><img src="https://img.shields.io/badge/Meilisearch-1.12-FF5CAA?logo=meilisearch&logoColor=white" alt="Meilisearch" height="20" /></a>
  <a href="https://ghcr.io/stevenrhenaldy/line-money-manager"><img src="https://img.shields.io/badge/GHCR-line--money--manager-2496ED?logo=docker&logoColor=white" alt="Docker" height="20" /></a>
</p>

> **Live Demo:** Add **`@206rdgif`** on LINE

</div>

---

## Highlights

- **LINE Bot Quick Entry & Onboarding:** Natural-language chat logging (`lunch 150 beef noodles`, `+salary 45000`, `150 午餐`), guided entry, monthly report command, inline **Undo** button, and first-time **Language → Currency → Timezone** setup wizard.
- **Two-Tier Receipt Scanner (Chat + LIFF):** Send a receipt photo in LINE chat or upload directly inside the LIFF **Add Transaction** form. Uses **Taiwan e-Invoice Dual QR (`zbar`)** first and falls back to **Gemini Vision OCR**, with automatic category matching and duplicate invoice warnings.
- **Analytics & Shareable Summary Card:** 3M/6M/12M trend charts, category breakdown, cumulative cashflow, daily activity heatmap, day-of-week averages, top expenses, and a summary card you can share to a LINE chat from inside LINE.
- **Monthly Budgets & Silent Recurring Rules:** Overall and per-category monthly budgets with inline reply alerts (zero push messages) and timezone-aware recurring transactions.
- **Taiwan e-Invoice Lottery & 載具 CSV Import:** Automatic MOF draw number syncing, countdown to the next draw when unpublished, and carrier CSV import (supports official `M|`/`D|` format and standard itemized CSVs) with duplicate skipping.
- **Trash & Undo:** Deleted transactions stay in **Trash** for 30 days. Adding, editing, deleting and bulk changes show a message with **Undo**, and settled IOUs can be reopened.
- **Lending & Borrowing (IOU):** Log money you lent or borrowed from chat (`lent Alex 500 dinner`, `借出`, `pinjamkan`) or the **Debts** page, grouped by person, with partial payments, due dates, write-offs, swipe actions (right to settle, left to count it as an expense) and a **Remind** button that shares a reminder in LINE.
- **Split a Bill:** Send `split 1200 dinner with Alex Budi` in chat, or use **Split Bill** on the Debts page. Shares are equal unless you set an amount for someone. Your share becomes an expense, everyone else gets an IOU, and one **Undo** moves it all to Trash. An expense you already saved can be split from its edit page.
- **AI Assistants (MCP):** Let Claude, ChatGPT or Gemini answer questions about your spending. Read-only, off by default, and only after you sign in and allow it. See [Connect an AI assistant](docs/CONNECT_AI.md).
- **Photos on Transactions:** Keep up to 3 photos with a transaction. Scanned receipts are kept automatically, from chat too, unless you turn that off in Settings. Photos are shrunk, lose their location data, and only their owner can open them in the app.
- **Amount Calculator:** Type sums like `120+35*2`, with brackets and `%`, straight into the amount field of a transaction or IOU. Phones get an on-screen keypad and PCs a plain field by default; a toggle next to the field switches between them.
- **Smooth on Phones:** Short motions, placeholder rows while lists load, and lists that stretch and spring back at their edges without showing LINE's white backdrop. All motion turns off when the phone asks for reduced motion.
- **Safe to Spend:** The dashboard shows how much you can still spend a day this month: what is left of the overall budget, minus the recurring bills still to come. The dashboard keeps its summary cards closed to a line or a bar; tap one for the details, or see them all in Analytics.
- **Review Page:** Expenses without a clear category are grouped by store, so one tap files them all and teaches the app that store. Every branch of a Taiwanese company counts as one store, and each choice can be undone.
- **Multiple Ledgers:** Keep separate books (e.g. *Personal* and *Tokyo trip*), each with its own currency, budgets, recurring rules and IOUs. Switch ledgers from the navbar and choose which one LINE chat entries go to.
- **Notes from Chat:** Start a message with `note`, `nb`, `catatan` or `筆記` to save a note, with `#tags`, multi-line text, an inline **Undo**, and `notes` / `catatanku` to list or search. The **Notes** list opens each note on its own page (like transactions and IOUs) with pin, archive, swipe actions, tag filter, and a **Trash** that keeps deleted notes for 7 days before automatic cleanup.
- **Multi-Format Exports:** Generate and download or email **Excel (`.xlsx`)**, **CSV**, and **PDF statements** featuring the Money Manager logo, color-coded summary cards, proportional Latin + Traditional Chinese (`CJK`) fonts, and wrapped multi-line notes.
- **Multi-Language, Dark Mode & Privacy:** Full **English**, **繁體中文 (`zh-TW`)**, and **Bahasa Indonesia (`id`)** support, dark mode toggle, light and dark LINE rich menus, and a Dashboard **Hide Amounts** privacy toggle.
- **Works in LINE or any browser:** The same app runs inside LINE (LIFF) and as a normal web page. Actions that need LINE, such as **Share**, **Send to Chat** and IOU **Remind**, only appear inside the LINE app.
- **UUID keys everywhere:** Every record uses a UUID, so links, API responses and chat buttons reveal nothing about how many records exist.

---

## Screenshots

### Dashboard
| Desktop (Light Mode) | Phone (Dark Mode) |
| :---: | :---: |
| <img src="docs/screenshots/dashboard.png" alt="Dashboard on desktop" width="520"> | <img src="docs/screenshots/dashboard-phone.png" alt="Dashboard on a phone" width="260"> |

| Summary Cards Opened | Review Page |
| :---: | :---: |
| <img src="docs/screenshots/dashboard-cards-phone.png" alt="Dashboard summary cards opened on a phone" width="260"> | <img src="docs/screenshots/review-phone.png" alt="Review page on a phone" width="260"> |

### Analytics (Light & Dark Mode)
| Light Mode | Dark Mode |
| :---: | :---: |
| ![Analytics Light](docs/screenshots/analytics-light.png) | ![Analytics Dark](docs/screenshots/analytics-dark.png) |

### Lending & Borrowing and Taiwan e-Invoice Lottery
| Lending & Borrowing (IOU) | Taiwan e-Invoice Lottery & 載具 CSV Import |
| :---: | :---: |
| ![Lending & Borrowing](docs/screenshots/debts.png) | ![Taiwan e-Invoice Lottery](docs/screenshots/invoices.png) |

### Notes, Archive & Trash
| Notes List (Light Mode) | Note Page (Dark Mode) |
| :---: | :---: |
| <img src="docs/screenshots/notes-light.png" alt="Notes list" width="320"> | <img src="docs/screenshots/notes-note-dark.png" alt="Note page" width="320"> |

---

## Architecture

```text
LINE Platform (Webhook & LIFF)
        │ HTTPS
        ▼
Nginx Proxy Manager (1 Proxy Host -> :8080)
        │
        ▼
App Container :8080 (Go Gin API + LINE Bot + Svelte dist/)
   ├── PostgreSQL 16 (UUID keys: users, ledgers, transactions, categories, budgets, recurring, debts, notes, invoice_draws)
   ├── Redis 7       (reference/user caching, receipt drafts & rate limiting)
   ├── Meilisearch   (full-text transaction search index with Postgres fallback)
   └── SMTP          (in-memory Excel/CSV/PDF exports via excelize, gopdf & go-mail)
```

---

## Quick Start (GHCR Docker + Nginx Proxy Manager)

1. **Configure environment:**
   ```bash
   cp .env.example .env
   # Fill in JWT_SECRET, LINE_*, REDIS_PASSWORD, MEILI_MASTER_KEY, METRICS_TOKEN, CORS_ALLOWED_ORIGINS, and SMTP_* settings
   ```
   When `APP_ENV=production`, the server enforces strict startup validation:
   - `JWT_SECRET` must be a non-default secret of at least 32 characters.
   - `LINE_CHANNEL_SECRET`, `LINE_CHANNEL_ACCESS_TOKEN`, and `LINE_CHANNEL_ID` must be set to non-default values.
   - `REDIS_PASSWORD` must be non-empty.
   - `MEILI_MASTER_KEY` must be at least 16 characters when `MEILI_HOST` is set.
   - `METRICS_TOKEN` must be at least 16 characters.
   - `CORS_ALLOWED_ORIGINS` must be non-empty and must not contain `localhost` or `127.0.0.1`.
   - `TRUSTED_PROXIES` must contain valid IPs or CIDR ranges.

   It also logs a warning, but still starts, when `DB_PASSWORD` is empty or the default `postgres`.

   Users can receive exports by email once `SMTP_*` is set. Verification emails link to `APP_BASE_URL`, the public address of the app (e.g. `https://your-domain.com`). When it is empty, the first entry of `CORS_ALLOWED_ORIGINS` is used.

   Optional receipt OCR fallback can be enabled by setting `GEMINI_API_KEY` and `GEMINI_MODEL` (defaults to `gemini-3.5-flash-lite`).

2. **Start the stack (pulls `ghcr.io/stevenrhenaldy/line-money-manager:${APP_IMAGE_TAG}`, default `latest`):**
   ```bash
   docker compose pull
   docker compose up -d
   ```
   Image tags published by CI: `latest` and `v2-latest` (the newest release), `YYYY-MM-DD`, and the release tag (e.g. `v2.3.0`). Images are published only for `v2.*` release tags; a push to `master` only runs the tests. Set `APP_IMAGE_TAG` in `.env` to pin a release. If you auto-update containers (e.g. Watchtower on `v2-latest`), pin a release tag before upgrading across a breaking change such as the UUID switch.
   By default, `AUTO_MIGRATE=true` runs embedded SQL migrations and idempotent reference seeding (`SeedAll`) automatically on server startup.

3. **Create & upload the LINE Rich Menus (light and dark):**
   ```bash
   docker compose exec app /app/cli richmenu:sync
   ```
   Put both printed IDs in `.env` as `LINE_RICH_MENU_ID` (light) and `LINE_RICH_MENU_DARK_ID` (dark), then restart `app`:
   ```bash
   docker compose up -d app
   ```
   Optionally, move existing users to the new menu:
   ```bash
   docker compose exec app /app/cli richmenu:relink
   ```
   Users choose Follow app, Light or Dark in Settings.

4. **(Optional) Backfill Meilisearch & sync Taiwan e-invoice winning numbers:**
   ```bash
   docker compose exec app /app/cli search:reindex
   docker compose exec app /app/cli invoices:sync
   ```
   `search:reindex` clears the transactions index and rebuilds it from PostgreSQL. Run it after upgrading to a version that changes search documents: the ledger upgrade (`ledger_id`) and the UUID upgrade (see `docs/UUID_MIGRATION.md`) both need it.

   Upgrading from the integer-key schema (migrations 001-016) to UUID keys is a one-time, data-copying step, not a normal upgrade. The server refuses to start on the old database. Follow [docs/UUID_MIGRATION.md](docs/UUID_MIGRATION.md).

5. **Configure Nginx Proxy Manager (NPM):**
   - Add a **Proxy Host** pointing to `lmm-app` on port `8080`, with the proxy on the same Docker network as the app.
   - The app's port is published on `127.0.0.1` only, so nobody can go around the proxy. If your proxy reaches the app through the host's IP instead, set `APP_BIND_ADDRESS` in `.env` to that IP.
   - Enable **SSL** (Let's Encrypt) + **Force SSL**.
   - In **Advanced → Custom Nginx Configuration**, add `client_max_body_size 10m;` to allow LIFF receipt photo uploads (up to 8 MiB).
   - Set your LINE Webhook URL to `https://your-domain.com/webhook`.
   - Set your LINE LIFF Endpoint URL to `https://your-domain.com/`.

---

## Local Development

1. **Start PostgreSQL, Redis & Meilisearch:**
   ```bash
   make up
   ```
   `make up` merges `docker-compose.yml` with `docker-compose.dev.yml`, binding PostgreSQL (`5432`), Redis (`6379`), and Meilisearch (`7700`) strictly to `127.0.0.1` for local development.

2. **Run migrations, seed data, reindex search, and start the Go backend (`:8080`):**
   ```bash
   make backend-migrate
   make backend-seed
   make backend-reindex
   make backend-run
   ```

3. **Run the Svelte frontend (`:5173`, proxies `/api` to `:8080`):**
   ```bash
   cd frontend && npm install
   make frontend-dev
   ```

---

## LINE Bot Quick Entry & Commands

Log transactions directly in chat using `<category or alias> <amount> [note]`:

```text
lunch 150 beef noodles
coffee 12.50 oat latte
mrt 45
salary 45000
```

### IOUs

```text
lent Alex 500 dinner
borrowed Jamie 800 taxi
paid Alex 200
settled Jamie
```

- Lend: `lent`, `lend`, `借出`, `借給`, `pinjamkan`, `pinjemin`, `kasih pinjam`, … Borrow: `borrowed`, `borrow`, `借入`, `欠`, `pinjam`, `utang`, `kasbon`, … The amount can come before or after the name.
- `paid <name> <amount>` (`收款`, `還款`, `bayar`) records a repayment; `settled <name>` (`還清`, `結清`, `lunas`) settles everything with that person.
- `!debts` (`!iou`, `/debts`, `借還`, `欠款`) lists open IOUs. Edit, record payments or write off an IOU on the **Debts** page.

### Split a Bill

For a bill you paid. Shares are equal, yours included, and yours takes any leftover. For a different share, put an amount after the name; the rest is split equally:

```text
split 1200 dinner with Alex Budi
split 1200 dinner with Alex 300 Budi
split 1200 karaoke with Alex Tan, Budi
分帳 1200 晚餐 跟 小明 小華
patungan 120000 makan dengan Alex Budi
```

- Your share is saved as an expense, and each person gets an IOU. The card's **Undo** removes them together, unless someone has already paid back.
- To split an expense you already saved, open it in the app and choose **Split Bill**. The same transaction keeps your share, so nothing is counted twice. **Undo Split** puts the full amount back.
- In the app you can also set your own share in the **Me** row. The others then share the rest.
- When you delete a split transaction, a checklist asks which of its IOUs to delete too.
- Separate names with spaces, or with commas when a name has spaces in it.
- `with` (`dengan`, `bareng`, `跟`) can be left out when the bill's purpose is a category name or alias, as in `split 1200 dinner Alex Budi`. If the message is unclear, the bot asks instead of guessing.

### Commands

Available chat commands:

- `report` / `summary` (`!report`, `/report`, `!summary`, `/summary`, `報表`, `laporan`) — show the monthly income/expense summary
- `help` (`!help`, `/help`, `幫助`, `說明`, `bantuan`) — show the Quick Entry & Commands cheat sheet
- `!cancel` — cancel an active guided transaction
- **Undo** — tap the **Undo** button on any transaction receipt card to delete that transaction

### Notes

Start a message with a note word to save it as a note instead of a transaction:

```text
note call the landlord about the deposit #home
NB: passport renewal opens on the 15th
catatan beli hadiah ultah mama
筆記 下週三 牙醫 3:30
```

- Note words (whole first word, any case, optional `:`): `note`, `!note`, `/note`, `notes:`, `nb`, `catat`, `catet`, `catatan`, `catetan`, `筆記`, `記事`, `備忘`, `备忘`. Chinese words need a space, colon or line break after them, so `筆記本 150` (a notebook) is still an expense.
- Notes can span several lines (up to 2,000 characters). `#tags` in the text become tags.
- A note never creates a transaction or IOU, even with an amount in it, and `#coffee 85` is still a tagged expense.
- `notes`, `catatanku`, `catetanku`, `catatan aku`, `catatan saya`, `我的筆記` — list the 5 most recent notes (pinned first).
- `notes <words>` / `catatanku <words>` — search notes; `notes #tag` filters by tag. `catatan aku beli susu` with more words is saved as a note.
- **Undo** on the "Note saved" card moves the note to Trash. Deleted notes can be restored from the **Notes** page for 7 days, then are removed automatically.

---

## API Endpoints

All `:id` values are UUIDs; a malformed one returns `404`.

| Method | Path | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/health` | Public | PostgreSQL & Redis health check |
| `GET` | `/metrics` | Optional Bearer (`METRICS_TOKEN`) | Prometheus text exposition metrics |
| `POST` | `/webhook` | LINE HMAC | LINE Messaging API webhook |
| `GET` | `/api/v1/config` | Public | Returns `{ liff_id }` |
| `POST` | `/api/v1/auth/liff` | Public | Verifies LIFF ID token, returns JWT & starts a 30-day session cookie |
| `POST` | `/api/v1/auth/session` | Session cookie | Returns a new JWT without a LINE login |
| `POST` | `/api/v1/auth/logout` | Session cookie | Ends the session |
| `GET` | `/api/v1/auth/me` | Bearer JWT | Authenticated user profile & preferences |
| `PUT` | `/api/v1/auth/me` | Bearer JWT | Update language, currency, or timezone |
| `PUT` | `/api/v1/auth/me/carrier-code` | Bearer JWT | Save or clear the Taiwan mobile barcode carrier |
| `PUT` | `/api/v1/auth/me/chat-menu` | Bearer JWT | Choose the LINE rich menu theme (follow app, light, dark) |
| `PUT` | `/api/v1/auth/me/receipt-photos` | Bearer JWT | Keep the photos of scanned receipts, or not |
| `POST` | `/api/v1/auth/me/email` | Bearer JWT | Email a verification link and code to an address |
| `POST` | `/api/v1/auth/me/email/verify` | Bearer JWT | Verify the address with the 6-digit code |
| `POST` | `/api/v1/auth/email/confirm` | Key from the link | Verify the address with the link; works in any browser |
| `DELETE` | `/api/v1/auth/me/email` | Bearer JWT | Remove the saved email address |
| `DELETE` | `/api/v1/auth/me` | Bearer JWT | Permanently delete the account and all its data |
| `GET` | `/api/v1/settings/options` | Bearer JWT | Available languages, currencies & timezones |
| `GET` | `/api/v1/transactions` | Bearer JWT | Monthly summary + daily grouped transactions (`?year=&month=`) |
| `GET` | `/api/v1/transactions/analytics` | Bearer JWT | Category breakdown & daily/monthly spending analytics |
| `GET` | `/api/v1/transactions/trends` | Bearer JWT | Monthly income & expense trend series |
| `GET` | `/api/v1/transactions/search` | Bearer JWT | Search completed transactions (`?q=&type=&category_id=&limit=`) |
| `POST` | `/api/v1/transactions` | Bearer JWT | Create transaction |
| `POST` | `/api/v1/transactions/bulk-recategorize` | Bearer JWT | Change the category of up to 200 transactions |
| `POST` | `/api/v1/transactions/bulk-recategorize/undo` | Bearer JWT | Undo a bulk category change |
| `POST` | `/api/v1/transactions/bulk-delete` | Bearer JWT | Move up to 200 transactions to Trash |
| `GET` | `/api/v1/transactions/trash` | Bearer JWT | List deleted transactions (kept 30 days) |
| `POST` | `/api/v1/transactions/trash/restore` | Bearer JWT | Restore deleted transactions |
| `DELETE` | `/api/v1/transactions/trash/:id` | Bearer JWT | Delete one for good |
| `DELETE` | `/api/v1/transactions/trash` | Bearer JWT | Empty Trash |
| `POST` | `/api/v1/transactions/scan-receipt` | Bearer JWT | Scan uploaded receipt image (`zbar` QR / Gemini OCR) |
| `GET` | `/api/v1/transactions/:id` | Bearer JWT | Get owned transaction |
| `POST` | `/api/v1/transactions/:id/split` | Bearer JWT | Split a saved expense: it keeps your share, the others get IOUs |
| `DELETE` | `/api/v1/transactions/:id/split` | Bearer JWT | Undo that split and restore the full amount |
| `GET` | `/api/v1/transactions/:id/photos` | Bearer JWT | List a transaction's photos, without the images |
| `POST` | `/api/v1/transactions/:id/photos` | Bearer JWT | Add a photo (JPEG, PNG or WebP, up to 8 MiB) |
| `GET` | `/api/v1/photos/:id` | Bearer JWT | The photo itself |
| `DELETE` | `/api/v1/photos/:id` | Bearer JWT | Delete a photo |
| `GET` / `POST` | `/api/v1/tokens` | Bearer JWT | List or create access tokens for AI assistants (when `MCP_ENABLED`) |
| `DELETE` | `/api/v1/tokens/:id` | Bearer JWT | Revoke an access token |
| `POST` | `/mcp` | Access token | Read-only MCP server for AI assistants (when `MCP_ENABLED`) |
| `GET` / `POST` | `/.well-known/oauth-*`, `/oauth/*` | Public | OAuth sign-in for AI assistants (when `MCP_ENABLED`) |
| `POST` | `/api/v1/oauth/preview`, `/api/v1/oauth/decision` | Bearer JWT | The page where a user allows or refuses an assistant |
| `PUT` | `/api/v1/transactions/:id` | Bearer JWT | Update owned transaction |
| `DELETE` | `/api/v1/transactions/:id` | Bearer JWT | Move owned transaction to Trash |
| `GET` | `/api/v1/categories` | Bearer JWT | List categories (`?type=1\|2`) |
| `POST` | `/api/v1/categories` | Bearer JWT | Create custom category |
| `DELETE` | `/api/v1/categories/:id` | Bearer JWT | Delete custom category |
| `GET` | `/api/v1/transactions/review` | Bearer JWT | List expenses without a clear category, grouped by store |
| `POST` | `/api/v1/transactions/review` | Bearer JWT | Set the category of one store's expenses and learn it |
| `POST` | `/api/v1/transactions/review/undo` | Bearer JWT | Take back one review choice |
| `GET` | `/api/v1/merchant-rules` | Bearer JWT | List learned merchant → category rules |
| `PUT` | `/api/v1/merchant-rules` | Bearer JWT | Create or update a merchant rule |
| `DELETE` | `/api/v1/merchant-rules/:id` | Bearer JWT | Delete a merchant rule |
| `GET` | `/api/v1/budgets` | Bearer JWT | Get monthly budget status, with what is safe to spend this month |
| `PUT` | `/api/v1/budgets` | Bearer JWT | Create or update category/overall budget |
| `DELETE` | `/api/v1/budgets/:id` | Bearer JWT | Delete budget |
| `GET` | `/api/v1/recurring` | Bearer JWT | List recurring transaction rules |
| `POST` | `/api/v1/recurring` | Bearer JWT | Create recurring transaction rule |
| `PATCH` | `/api/v1/recurring/:id` | Bearer JWT | Toggle recurring rule active state |
| `DELETE` | `/api/v1/recurring/:id` | Bearer JWT | Delete recurring rule |
| `GET` | `/api/v1/invoices` | Bearer JWT | List scanned/imported Taiwan e-invoices |
| `GET` | `/api/v1/invoices/draws` | Bearer JWT | Get Taiwan e-invoice winning draw numbers |
| `POST` | `/api/v1/invoices/check` | Bearer JWT | Check invoices against winning draw numbers |
| `POST` | `/api/v1/invoices/import-csv` | Bearer JWT | Import Taiwan e-invoice CSV |
| `GET` | `/api/v1/ledgers` | Bearer JWT | List ledgers |
| `POST` | `/api/v1/ledgers` | Bearer JWT | Create ledger |
| `PUT` | `/api/v1/ledgers/:id` | Bearer JWT | Rename, archive or change a ledger's settings |
| `POST` | `/api/v1/ledgers/:id/activate` | Bearer JWT | Switch the active ledger |
| `POST` | `/api/v1/ledgers/:id/line-default` | Bearer JWT | Choose the ledger LINE chat entries go to |
| `GET` | `/api/v1/debts` | Bearer JWT | List IOUs with totals |
| `POST` | `/api/v1/debts` | Bearer JWT | Create IOU |
| `POST` | `/api/v1/debts/split/lookup` | Bearer JWT | List the IOUs of split transactions |
| `POST` | `/api/v1/debts/split` | Bearer JWT | Split a bill into an expense and IOUs |
| `DELETE` | `/api/v1/debts/split/:id` | Bearer JWT | Undo a split by its expense ID: the expense and its IOUs move to Trash |
| `GET` | `/api/v1/debts/:id` | Bearer JWT | Get IOU with payments |
| `PUT` | `/api/v1/debts/:id` | Bearer JWT | Update IOU |
| `POST` | `/api/v1/debts/:id/payments` | Bearer JWT | Record a payment |
| `DELETE` | `/api/v1/debts/:id/payments/:paymentId` | Bearer JWT | Undo a payment (reopens a settled IOU) |
| `POST` | `/api/v1/debts/:id/write-off` | Bearer JWT | Settle the rest and record it as an expense |
| `DELETE` | `/api/v1/debts/:id` | Bearer JWT | Delete IOU |
| `GET` | `/api/v1/notes` | Bearer JWT | List notes (`?view=active\|archived\|trash&q=&tag=&cursor=&limit=`) |
| `GET` | `/api/v1/notes/:id` | Bearer JWT | Get one note by UUID (any state, including Trash) |
| `POST` | `/api/v1/notes` | Bearer JWT | Create note |
| `PUT` | `/api/v1/notes/:id` | Bearer JWT | Update note text, tags or pin |
| `POST` | `/api/v1/notes/:id/archive` | Bearer JWT | Archive note |
| `POST` | `/api/v1/notes/:id/unarchive` | Bearer JWT | Move note back from Archive |
| `DELETE` | `/api/v1/notes/:id` | Bearer JWT | Move note to Trash (kept 7 days) |
| `POST` | `/api/v1/notes/:id/restore` | Bearer JWT | Restore note from Trash |
| `DELETE` | `/api/v1/notes/:id/permanent` | Bearer JWT | Delete a note in Trash forever |
| `DELETE` | `/api/v1/notes/trash` | Bearer JWT | Empty Trash |
| `POST` | `/api/v1/export` | Bearer JWT | Generate export (`format`: `xlsx`, `csv`, or `pdf`) in memory and email it to the user's verified address via SMTP; Excel includes a Notes sheet |
| `GET` | `/api/v1/export/download` | Bearer JWT | Download Excel (`.xlsx`), CSV, or PDF export directly |

---

## Security & Hardening

- **Production secret & network validation (`APP_ENV=production`):** Startup fails fast unless `JWT_SECRET`, `LINE_CHANNEL_*`, `REDIS_PASSWORD`, `MEILI_MASTER_KEY`, `METRICS_TOKEN`, `CORS_ALLOWED_ORIGINS`, and `TRUSTED_PROXIES` pass strict validation.
- **Sessions:** A browser stays signed in for 30 days after a LINE login. The session token is in a cookie that scripts cannot read, Redis stores only its hash, and signing out ends it on the server.
- **Network isolation:** `docker-compose.yml` keeps PostgreSQL, Redis, and Meilisearch on the internal Docker network with no published host ports.
- **Structured logging:** Uses Go `log/slog` with JSON logs in production and quiet probe filtering for healthy `/health` and `/metrics` checks.
- **Redis rate limits:** Applied across auth (`POST /api/v1/auth/liff`), search, analytics, receipt scanning (`10/min`), CSV import (`5/min`), exports by email (`3/15min` and `10/day`), verification emails (`5/15min` and `10/day`), and all signed-in requests together (`300/min` per user).
- **Per-user limits:** 20 ledgers, 100 custom categories (20 aliases each), 100 recurring transactions, 500 merchant rules, and 500 photos (3 per transaction).
- **AI assistants:** `/mcp` is off unless `MCP_ENABLED=true`. Its tokens can only read, expire, can be revoked, are stored as hashes and do not work on the web API. Email, LINE ID, barcode carrier, photos, notes and IOUs are never sent. What an assistant does read goes to the company that runs it.
- **Photos:** Rewritten by the server with memory, size and time limits before they are stored, so the location and other hidden details are gone. They are not encrypted: whoever runs the server can open the files.

---

## Observability & Backups

- **Prometheus metrics (`GET /metrics`):** Exports HTTP request counts/latency histograms, LINE Bot event counters, Redis cache hit/miss/error metrics, user gauges, and Go runtime metrics (protected by `METRICS_TOKEN`).
- **On-demand PostgreSQL backups:**
  ```bash
  make backup
  make backup-restore FILE=backups/money_manager_YYYYMMDD_HHMMSS.sql.gz
  ```
- **Automated daily Docker backups:**
  ```bash
  docker compose --profile backup up -d
  ```
  A failed dump is logged as `Backup failed` and never replaces or prunes older backups. Backup files are readable by their owner only and are not encrypted, so keep a copy somewhere safe off the server.

### Photos

Photos are files in `PHOTO_DIR`. While that is empty, photos are switched off. `docker-compose.yml` sets it to a volume. **If you run your own stack file (e.g. in Portainer), add both parts yourself:**

```yaml
  app:
    environment:
      PHOTO_DIR: /data/photos
    volumes:
      - photo_data:/data/photos

volumes:
  photo_data:
```

Never set `PHOTO_DIR` without the volume: every update replaces the container, and the photos inside it would be lost.

- **Backups:** the `backup` service also copies photos to `backups/photos`, which needs the volume on that service too (`photo_data:/photos:ro`). Photos deleted in the app leave the backup after `BACKUP_RETENTION_DAYS`. `make backup` writes a `photos_*.tar.gz` next to the database dump.
- **Restore:** stop the app, restore the photos, restore the database, then start the app.
  ```bash
  docker compose stop app
  make backup-restore-photos FILE=backups/photos
  make backup-restore FILE=backups/money_manager_YYYYMMDD_HHMMSS.sql.gz
  docker compose start app
  ```
- **Cleanup:** deleting a transaction for good deletes its photos. Every hour the server also removes files that were left behind. If that would be most of the files, as after restoring an old database, it removes nothing and logs `photo cleanup failed`. Check that the right database is running, then run `docker compose exec app /app/cli photos:cleanup --force`.

### Upgrading Meilisearch

The compose file sets `MEILI_UPGRADE_DB=true`, so a newer Meilisearch upgrades the old index when it starts. Without it, the new version refuses to open the old data. The index is only a copy of PostgreSQL: if an upgrade ever fails, start Meilisearch on an empty volume and run `docker compose exec app /app/cli search:reindex`.

---

## Testing & CI

- **Backend unit & race tests:** `make test-unit`
- **Backend integration tests (requires PostgreSQL & Redis):** `make test-integration`
- **Frontend typecheck, unit tests & build:** `make frontend-check && make frontend-test && make frontend-build`
- **GitHub Actions CI (`.github/workflows/ci.yml`):** Runs `backend-unit` (including `govulncheck`), `backend-integration`, `frontend`, and `docker` build checks on pushes and pull requests to `V2`, `master`, and `main`. Only `v2.*` release tags also publish the Docker image to GHCR.
