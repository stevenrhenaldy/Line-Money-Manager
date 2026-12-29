# Line Money Manager — Architecture & System Design

Line Money Manager is a self-hosted personal finance tracker built around **LINE Messaging API** (zero-push reply-token chatbot) and a **LINE LIFF Web App** (Svelte 5 SPA), backed by a **Go 1.26 / Gin / PostgreSQL / Redis** service.

---

## 1. High-Level System Architecture

```mermaid
flowchart LR
    subgraph Clients["Clients"]
        LINE["LINE App (Chat & Rich Menu)"]
        LIFF["LIFF Web App (Svelte 5 + Tailwind 4 + daisyUI 5)"]
    end

    subgraph Backend["Go Backend (backend/cmd/server)"]
        Router["Gin Router & Middleware"]
        Ctrl["Controllers"]
        Svc["Services & Bot Engine"]
        Repo["GORM Repositories"]
        Workers["Background Workers"]
    end

    subgraph Storage["Data & Search"]
        PG[("PostgreSQL 16 (Primary DB)")]
        Redis[("Redis 7 (Cache, Rate Limit, Drafts)")]
        Meili[("Meilisearch (Optional Search)")]
    end

    subgraph External["External Tools & APIs"]
        LINEAPI["LINE Messaging & Verify APIs"]
        ZBar["zbarimg CLI (Taiwan e-Invoice QR)"]
        Gemini["Gemini Vision API (Receipt OCR)"]
        MOF["Taiwan MOF RSS (Winning Numbers)"]
        SMTP["SMTP Server (Optional Email Export)"]
    end

    LINE -->|"POST /webhook (HMAC-SHA256)"| Router
    LIFF -->|"REST /api/v1/* (JWT)"| Router
    Router --> Ctrl --> Svc --> Repo
    Repo --> PG
    Repo <--> Redis
    Svc <-->|"Async Index + Search (PG fallback)"| Meili
    Svc <--> LINEAPI
    Svc -->|"Tier 1 QR"| ZBar
    Svc -->|"Tier 2 OCR"| Gemini
    Svc -->|"Export Email"| SMTP
    Workers -->|"Recurring 15m Ticker"| Svc
    Workers -->|"Hourly Trash Purge & Photo Cleanup"| Svc
    Workers -->|"MOF Draw Syncer"| MOF
    Workers --> PG
```

### Strict Backend Layering
`routes` → `middleware` → `controller` → `service` → `repository` → `database / model`

- **Routes (`backend/internal/routes/routes.go`):** Configures CORS, security headers, request IDs, structured `slog` logging (silencing `2xx` `/health` & `/metrics` probes), body size limits (`1 MiB` JSON, `3 MiB` CSV, `9 MiB` receipt images), and Redis-backed rate limits.
- **Middleware (`backend/internal/middleware/`):** `JWTAuth` validates HS256 bearer tokens and checks live user existence via `UserExistenceChecker`; `Webhook` routes verify `X-Line-Signature` via HMAC-SHA256.
- **Controllers (`backend/internal/controller/`):** Bind/validate DTOs, extract `userID := middleware.GetAuthUserID(c)` exclusively from JWT context (never from client query/body), and map domain errors to HTTP status codes.
- **Services (`backend/internal/service/`):** Own all business logic, timezone localization (`user.Now()`), monetary rounding (`internal/money`), `#tag` parsing (`internal/textutil`), two-level merchant matching (`internal/match`), and async Meilisearch indexing.
- **Repositories (`backend/internal/repository/`):** Encapsulate GORM queries, Redis cache-aside (`user:v4:id:*`, `user:v4:line:*`, `ref:categories:*`, plus language and currency lists), and cache invalidation on mutations.

---

## 2. Database Schema & Relations (PostgreSQL 16)

The schema is a forward-only baseline, `backend/database/migrations/001_schema.sql`, plus the numbered migrations after it, applied via `AUTO_MIGRATE=true` or `cli migrate up`. Every primary and foreign key is a UUID: Go creates UUIDv7 values (`internal/idgen`, time-ordered) and `gen_random_uuid()` is the database default.

```mermaid
erDiagram
    languages ||--o{ users : "preferred language"
    currencies ||--o{ users : "default currency"
    currencies ||--o{ ledgers : "ledger currency"
    users ||--o{ ledgers : "owns"
    users ||--o{ categories : "owns custom categories"
    users ||--o{ merchant_category_rules : "learns"
    users ||--o{ notes : "writes"
    ledgers ||--o{ transactions : "holds"
    ledgers ||--o{ budgets : "holds"
    ledgers ||--o{ recurring_transactions : "holds"
    ledgers ||--o{ debts : "holds"
    debts ||--o{ debt_payments : "repaid by"
    categories ||--o{ transactions : "classifies"
    categories ||--o{ budgets : "scopes (NULL = overall)"
    categories ||--o{ recurring_transactions : "templates"
    categories ||--o{ merchant_category_rules : "maps to"

    users {
        uuid id PK
        varchar line_user_id UK
        uuid language_id FK
        uuid currency_id FK
        varchar timezone
        varchar carrier_code "Taiwan /XXXXXXX"
        uuid active_ledger_id FK "ledger shown in the web app"
        uuid line_ledger_id FK "ledger chat entries go to"
        varchar chat_menu_theme "auto | light | dark"
        smallint onboarding_step
    }

    ledgers {
        uuid id PK
        uuid user_id FK
        varchar name "empty = show currency code"
        uuid currency_id FK
        boolean archived
        boolean hide_cents
    }

    categories {
        uuid id PK
        uuid user_id FK "NULL = shared"
        smallint type "1=income, 2=expense"
        varchar name
        jsonb aliases "GIN indexed"
    }

    transactions {
        uuid id PK
        uuid user_id FK
        uuid ledger_id FK
        smallint type
        uuid category_id FK "ON DELETE SET NULL"
        numeric amount "NUMERIC(14,2)"
        date date
        text note
        jsonb tags "GIN indexed"
        varchar invoice_number
        boolean reviewed "user chose the category"
        smallint step "0-3 guided, 5-6 completed"
    }

    budgets {
        uuid id PK
        uuid ledger_id FK
        uuid category_id FK "NULL = overall"
        numeric amount
    }

    recurring_transactions {
        uuid id PK
        uuid ledger_id FK
        uuid category_id FK "ON DELETE RESTRICT"
        numeric amount
        varchar frequency "weekly | monthly"
        date next_run_date
        boolean active
    }

    debts {
        uuid id PK
        uuid ledger_id FK
        varchar direction "lent | borrowed"
        varchar counterparty
        numeric amount
        numeric paid_amount
        date due_date
        varchar status "open | partial | settled"
        uuid split_transaction_id FK "nullable, set for a split bill"
    }

    debt_payments {
        uuid id PK
        uuid debt_id FK
        uuid expense_id FK "expense recorded with it, ON DELETE SET NULL"
        numeric amount
        date date
    }

    api_tokens {
        uuid id PK
        uuid user_id FK
        varchar name
        char token_hash UK "SHA-256; the token itself is not kept"
        timestamptz expires_at
        timestamptz last_used_at
    }
    transaction_photos {
        uuid id PK "also the file name in PHOTO_DIR"
        uuid user_id FK
        uuid transaction_id FK
        integer size_bytes
        integer width
        integer height
    }

    notes {
        uuid id PK
        uuid user_id FK
        text body "1-2000 chars"
        jsonb tags
        boolean pinned
        timestamptz archived_at "Archive"
        timestamptz deleted_at "Trash, purged after 7 days"
        varchar source "chat | web"
    }

    merchant_category_rules {
        uuid id PK
        uuid user_id FK
        varchar merchant_key "store name or tax:8digits"
        uuid category_id FK
        integer hit_count
    }

    invoice_draws {
        uuid id PK
        int year
        smallint start_month "1,3,5,7,9,11"
        jsonb first_prizes
    }
```

`languages` and `currencies` are seeded reference tables. Every user-owned table cascades on user delete.

### Key Indexes & Constraints
Key constraints:

- GIN index on `categories.aliases` and `transactions.tags`; `(user_id, date DESC)` and `(user_id, step)` on `transactions`.
- `categories`: partial unique indexes on `(type, name) WHERE user_id IS NULL` (shared) and `(user_id, type, name) WHERE user_id IS NOT NULL` (custom).
- `transactions.invoice_number` with a partial index `WHERE invoice_number IS NOT NULL` for e-Invoice deduplication.
- `transactions.deleted_at` marks a row in Trash (purged after 30 days). GORM skips these rows; raw SQL must filter them itself.
- `debts.deleted_at` marks an IOU in Trash together with its split transaction; it is restored and purged with it. IOUs deleted on their own are removed at once.
- `api_tokens` holds only the SHA-256 hash of a token. Rows go with their user.
- `transaction_photos` holds no images. A file is written before its row and removed after it, so a row always had its file. Rows go with their transaction, the files right after it, and an hourly cleanup removes files that were left without a row (`internal/service/photo_service.go`).
- `budgets`: unique per ledger, overall (`WHERE category_id IS NULL`) and per category.
- `invoice_draws` unique on `(year, start_month)`; `merchant_category_rules` unique on `(user_id, merchant_key)`.
- `debts`, `debt_payments`, `ledgers`, `notes` with the indexes used by their list queries.

Databases from the old integer-key migrations (001-016) are copied with `cli db:import-legacy`; see [UUID_MIGRATION.md](UUID_MIGRATION.md).

---

## 3. Core Feature Flows

### A. Two-Tier Receipt Scanning & Two-Level Smart Categorization
Used across **LINE Bot image uploads**, **LIFF receipt uploads**, and **Mobile Barcode Carrier CSV imports**:

```mermaid
flowchart TD
    Img["Receipt Image / Carrier CSV"] --> Tier{"Source"}
    Tier -->|"Image (TWD)"| QR["Tier 1: zbarimg Taiwan e-Invoice QR"]
    QR -->|"Decoded"| Extracted["Merchant / Tax ID (統編) / Items / Amount / Invoice #"]
    QR -->|"Not detected"| OCR["Tier 2: Gemini Vision OCR"]
    OCR --> Extracted
    Tier -->|"Carrier CSV"| Extracted

    Extracted --> L1{"Level 1: Item Keywords?"}
    L1 -->|"User category/alias or built-in item words, most items win (e.g. 拿鐵 -> Food, USB -> Shopping)"| Matched["Assigned Category"]
    L1 -->|"No strong item match"| L2{"Level 2: Learned User Rule?"}
    L2 -->|"Exact tax:<8-digit 統編>"| Matched
    L2 -->|"Exact merchant or longest substring"| Matched
    L2 -->|"No rule"| L3{"Level 3: Fuzzy Matcher?"}
    L3 -->|"Match"| Matched
    L3 -->|"No match"| L4["Level 4: Taiwanese company name (e.g. 餐飲 -> Food), else other expense"] --> Matched

    Matched --> Recat{"User recategorizes?"}
    Recat -->|"Yes (Expense)"| Learn["Upsert merchant_category_rules (hit_count++)"]
```

- **Company, not branch:** Rules are learned for the part of a Taiwanese name up to `有限公司`, so one choice covers every branch. Learning a company replaces older rules for its single branches.
- **Review list (`ReviewService`):** Lists completed expenses of the active ledger in *other expense* (or without a category) where `transactions.reviewed` is false, at most the 500 newest, grouped by store. `reviewed` turns true when the user picks a category anywhere. *Keep as Other* is a learned rule to *other expense*, and stores with such a rule stay off the list. Undo restores the category, the `reviewed` flag and the rule for that company; branch rules it replaced are not brought back.

### B. Zero-Push LINE Bot Architecture
- **Zero Push Messages:** All bot responses use `replyToken` (strictly `0` Push API calls, preserving LINE Official Account free-tier quotas).
- **Onboarding Wizard:** Language → Currency → Timezone → sends `!help` command guide automatically upon completion.
- **Account Lifecycle:** Unfollowing the bot preserves user data (re-following restores immediately); permanent account deletion is explicitly initiated inside LIFF **Settings → Account** (`DELETE /api/v1/auth/me` with GitHub-style `DELETE` confirmation).
- **Notes & IOUs from Chat:** Messages starting with a note word (`note`, `catatan`, `筆記`, …) become notes; `lent` / `borrowed` / `paid` / `settled` messages update the IOU ledger. Neither ever creates a transaction.
- **Split a Bill from Chat:** `split` / `patungan` / `分帳` messages (`split_parser.go`) save the user's share as an expense and one IOU per other person, in one database transaction. A name can be followed by an amount; the user and everyone without one share the rest equally. The IOUs keep the expense in `debts.split_transaction_id`, so one Undo removes them together; it is refused once someone has paid. An unclear message gets a hint, never a guess.
- **Ledger Routing:** Chat entries go to the user's LINE ledger (`users.line_ledger_id`), which can differ from the ledger open in the web app.
- **Postback IDs:** Buttons on Flex messages (Undo, IOU actions) carry UUIDs; cards sent before the UUID switch carry old numbers and are treated as not found.
- **Inline Budget Alerts:** When a logged expense brings a category or overall monthly budget to `>= 80%` (warning) or `>= 100%` (exceeded), the warning is appended inline to the transaction confirmation Flex message.

---

## 4. Feature & REST API Catalog

### Authentication & User Preferences
| Method & Path | Description |
| :--- | :--- |
| `GET /api/v1/config` | Public LIFF ID configuration |
| `POST /api/v1/auth/liff` | Verify LINE ID token, upsert profile, issue HS256 JWT and a session cookie (rate-limited by IP) |
| `POST /api/v1/auth/session` | Issue a new JWT for the session cookie (rate-limited by IP) |
| `POST /api/v1/auth/logout` | End the session and clear the cookie |
| `GET /api/v1/auth/me` | Current user profile, currency, timezone, language, `carrier_code` |
| `PUT /api/v1/auth/me` | Update language, currency, and timezone |
| `PUT /api/v1/auth/me/chat-menu` | Choose the LINE rich menu theme (follow app, light, dark) |
| `PUT /api/v1/auth/me/carrier-code` | Save/validate (`/XXXXXXX`) or clear Taiwan Mobile Barcode Carrier |
| `POST /api/v1/auth/me/email` | Email a verification link and code to an address |
| `POST /api/v1/auth/me/email/verify` | Verify the address with the code |
| `POST /api/v1/auth/email/confirm` | Verify the address with the link's key; no sign-in needed |
| `DELETE /api/v1/auth/me/email` | Remove the saved address |
| `DELETE /api/v1/auth/me` | Permanently delete user account, cascade DB data, unlink Rich Menu, revoke JWT |
| `GET /api/v1/settings/options` | Available languages, currencies, and curated timezones |

### Transactions, `#tags`, Bulk Edit & Receipt OCR
| Method & Path | Description |
| :--- | :--- |
| `GET /api/v1/transactions` | Monthly grouped transactions + income/expense/balance summary |
| `GET /api/v1/transactions/analytics` | MoM comparison, savings rate, daily avg, projected spend, weekday/weekend split, category trends |
| `GET /api/v1/transactions/trends` | 3M / 6M / 12M cashflow trends |
| `GET /api/v1/transactions/search` | Full-text search via Meilisearch (automatic PostgreSQL fallback) |
| `POST /api/v1/transactions` | Create transaction (`#tags` merged from `tags` + `note`; optional receipt merchant/tax ID learning) |
| `GET /api/v1/transactions/:id` | Get owned transaction |
| `PUT /api/v1/transactions/:id` | Update owned transaction (auto-learns merchant rule when expense category changes) |
| `DELETE /api/v1/transactions/:id` | Move an owned transaction to Trash |
| `GET / POST /api/v1/transactions/review` | List expenses without a clear category by store; file one store under a category and learn it |
| `POST /api/v1/transactions/review/undo` | Take back one review choice |
| `POST /api/v1/transactions/bulk-recategorize` | Bulk update category for up to 200 owned transactions + auto-learn merchant rules; returns what undo needs |
| `POST /api/v1/transactions/bulk-recategorize/undo` | Take back one bulk category change, including what was learned from it |
| `POST /api/v1/transactions/bulk-delete` | Move up to 200 owned transactions to Trash, with the IOUs of split ones listed in `debt_ids` |
| `GET / DELETE /api/v1/transactions/trash` | List (newest 500) or empty the Trash of the active ledger |
| `POST /api/v1/transactions/trash/restore`, `DELETE /api/v1/transactions/trash/:id` | Restore transactions, or remove one for good |
| `POST /api/v1/transactions/scan-receipt` | Upload receipt photo (`<= 8 MiB`) → Taiwan QR / Gemini OCR + duplicate invoice check |

### Photos
Present only when `PHOTO_DIR` is set.

| Method & Path | Description |
| :--- | :--- |
| `GET / POST /api/v1/transactions/:id/photos` | List a transaction's photos, or add one (`<= 8 MiB`, 3 per transaction, 500 per user) |
| `GET / DELETE /api/v1/photos/:id` | The image itself (`private, no-store`), or delete it |
| `PUT /api/v1/auth/me/receipt-photos` | Keep the photos of scanned receipts, or not |

Everything that opens a user's image goes through `internal/imagetool`: a named input format, memory and time limits, two at once, and no access to the app's secrets.

### AI Assistants (MCP)
Present only when `MCP_ENABLED=true`. Design: [MCP_PLAN.md](MCP_PLAN.md).

| Endpoint | Description |
| --- | --- |
| `GET / POST /api/v1/tokens` | List access tokens, or create one (5 per user; the token is returned only once) |
| `DELETE /api/v1/tokens/:id` | Revoke a token |
| `POST /mcp` | Seven read-only tools (`internal/mcpserver`), with an access token only |
| `/.well-known/oauth-protected-resource`, `/.well-known/oauth-authorization-server` | Tell an assistant where and how to sign in |
| `POST /oauth/register`, `GET /oauth/authorize`, `POST /oauth/token` | OAuth 2.1 with PKCE (`service.OAuthService`); only known return addresses |
| `POST /api/v1/oauth/preview`, `POST /api/v1/oauth/decision` | Behind the page `#/connect`, where the signed-in user allows or refuses |

- Each request gets its own MCP server bound to the token's owner, so no tool takes a user or ledger ID.
- Answers use their own types, so a field added to the web API is never sent to an assistant by accident.

### Ledgers, IOUs & Notes
| Method & Path | Description |
| :--- | :--- |
| `GET / POST /api/v1/ledgers`, `PUT /api/v1/ledgers/:id` | List, create, rename, archive or set `hide_cents` on ledgers |
| `POST /api/v1/ledgers/:id/activate` | Switch the ledger shown in the web app |
| `POST /api/v1/ledgers/:id/line-default` | Choose the ledger LINE chat entries go to |
| `GET / POST /api/v1/debts`, `GET / PUT / DELETE /api/v1/debts/:id` | IOU ledger grouped by person, with owed/owing totals |
| `POST /api/v1/debts/split`, `DELETE /api/v1/debts/split/:id` | Split a paid bill into an expense and IOUs (at most 20 people), and move both to Trash by the expense's ID |
| `POST / DELETE /api/v1/transactions/:id/split` | Split a saved expense in place (it keeps the user's share), and put the full amount back unless someone has paid |
| `POST /api/v1/debts/split/lookup` | The IOUs of split transactions, for the checklist shown before deleting them |
| `POST /api/v1/debts/:id/payments`, `POST /api/v1/debts/:id/write-off` | Record a (partial) payment, or settle the rest and record it as an expense in one database transaction (lent: write-off, borrowed: repaid) |
| `DELETE /api/v1/debts/:id/payments/:paymentId` | Undo one payment, which reopens a settled IOU; an expense recorded with it moves to Trash |
| `GET / POST /api/v1/notes`, `GET / PUT / DELETE /api/v1/notes/:id` | Notes with `view=active\|archived\|trash`, search, tag filter and cursor paging; delete moves to Trash |
| `POST /api/v1/notes/:id/archive \| unarchive \| restore`, `DELETE /api/v1/notes/:id/permanent`, `DELETE /api/v1/notes/trash` | Archive, restore and permanent delete |

### Categories, Auto-Category Rules, Budgets & Recurring
| Method & Path | Description |
| :--- | :--- |
| `GET / POST / DELETE /api/v1/categories` | List global + custom categories; create/delete user custom categories & aliases |
| `GET / PUT / DELETE /api/v1/merchant-rules` | Inspect, add/update, or delete learned merchant & `tax:<8-digit>` rules |
| `GET / PUT / DELETE /api/v1/budgets` | Overall & per-category monthly spending budgets + utilization status. For the current month with an overall budget, `safe_to_spend` holds what is left after active recurring expenses still due, and per day |
| `GET / POST / PATCH / DELETE /api/v1/recurring` | Weekly/monthly recurring transaction templates (processed every 15m in user timezone) |

### Exports & Taiwan e-Invoices (TWD)
| Method & Path | Description |
| :--- | :--- |
| `POST /api/v1/export` & `GET /api/v1/export/download` | Export Excel (`.xlsx`), CSV (`.csv`), or CJK-capable PDF (`.pdf`) with optional date range & `#tag` filter |
| `GET /api/v1/invoices` | List bi-monthly TWD transactions that carry an `invoice_number` |
| `GET /api/v1/invoices/draws` | Fetch synced official Taiwan MOF winning numbers for a bi-monthly period |
| `POST /api/v1/invoices/check` | Check bi-monthly invoices against official/manual winning numbers |
| `POST /api/v1/invoices/import-csv` | Import Taiwan MOF Mobile Barcode Carrier CSV (Pipe `M\|/D\|` & Comma formats, Big5/UTF-8, dedupe, two-level auto-categorize) |

### Operations & Webhook
- `POST /webhook` — LINE Messaging API webhook (`follow`, `unfollow`, `message`, `postback`).
- `GET /health` — PostgreSQL, Redis, and Meilisearch readiness check.
- `GET /metrics` — Prometheus metrics (optional bearer token protection via `METRICS_TOKEN`).

---

## 5. Frontend Architecture (LIFF SPA)

Built with **Svelte 5 (Runes)**, **TypeScript**, **Vite 6**, and **Tailwind CSS 4** with **daisyUI 5** (LINE-green `lmm-light`/`lmm-dark` themes with light/dark/auto support and 3-locale parity across `en`, `zh-TW`, `id`).

- **Hash Routing (`frontend/src/App.svelte`):** Record routes match UUIDs with the shared pattern in `lib/ids.ts`.
  - `#/` — `Dashboard.svelte`: Month switcher, privacy amount mask, Mobile Barcode Carrier toggle (`TWD`), summary cards, Send to Chat (inside LINE only), `SafeToSpendCard` (current month), Budget & Spending Breakdown (these and `SafeToSpendCard` are `compact` here: closed until tapped, with full versions in Analytics), `ReviewBanner` (when there is something to review), `DashboardFilterBar` (collapsible search, type and category filters below `lg`, with `#tag` pills always visible and a `Select` toggle), `BulkActionBar`, and `TransactionDayList`.
  - `#/transactions/new` & `#/transactions/:id` — `TransactionForm.svelte` + `ReceiptScannerCard.svelte` + `#tag` chips. Amounts use `amount/AmountField.svelte`, which works out sums (`+ - * /`, brackets, `%`) with `lib/amountMath.ts` and offers `AmountKeypad.svelte` on phones.
  - `#/transactions/trash` — `TransactionTrashView.svelte`: deleted transactions of the active ledger, restored or removed for good by swiping.
  - `#/debts`, `#/debts/new`, `#/debts/split`, `#/debts/:id` — `DebtsView.svelte` (IOUs grouped by person, Open/Settled tabs, swipe right to settle, left to settle and count it as an expense, right on a settled one to reopen it, via `SwipeRow.svelte`) and `DebtForm.svelte` (payments and undoing them, write-off, and a LINE-only **Remind** share). `SplitBillForm.svelte` splits a bill.
  - `#/notes`, `#/notes/new`, `#/notes/:id` — `NotesView.svelte` (Notes/Archive/Trash tabs, search, tag filter, LINE-style swipe actions via `SwipeRow.svelte`) and `NoteForm.svelte`.
  - `#/analytics` — `AnalyticsView.svelte`: KPI cards, daily/cumulative/weekday SVG charts, activity heatmap, and a shareable summary card (`ShareAnalyticsModal`, inside LINE only).
  - `#/invoices` — `InvoicesView.svelte`: `CarrierBarcodeCard` (zero-dependency **Code 39 SVG** on pure `#ffffff` scanning surface + tap-to-enlarge modal), Carrier CSV import, official MOF draw auto-fetch + countdown, and prize checker.
  - `#/export` — `ExportView.svelte`: Excel / CSV / PDF download or email export with optional `#tag` filter.
  - `#/review` — `ReviewView.svelte`: One card per store with quick category buttons, single rows for expenses without a store name, and Undo for the last choice.
  - `#/settings` — `SettingsView.svelte`: Antigravity-style 2-pane desktop sidebar + mobile horizontal pill tabs (`General`, `Ledgers`, `Categories`, `Auto-Category Rules`, `Budgets`, `Recurring`, `Account` with GitHub-style `DELETE` account modal).
  - `#/help` — `HelpView.svelte`: quick entry guide, bot commands, notes and swipe actions (`help/SwipeHelpCard.svelte`).
  - List pages show `ListSkeleton.svelte` while loading. Every page bounces at its edges on touch (`lib/elasticScroll.ts`), except while a panel marked `data-fixed-panel` is open in it.
  - Short messages, most with **Undo**, go through `lib/toast.svelte.ts` and are shown by `ToastHost.svelte`. Pages reload when `toasts.undoCount` changes.
- **Motion:** Short CSS motions live under *Motion* in `app.css` inside `prefers-reduced-motion: no-preference`; script timings go through `lib/motion.ts`. Row swipes (`SwipeRow.svelte`) show a ⋯ menu only with a mouse (`pointer: fine`).
- **Navbar:** Ledger switcher, theme toggle and account menu; the app title stays visible on phones.
- **LINE-only actions:** `lib/liff.ts` exposes `isInLiffClient()` and `canShareInLine()`. Share, Send to Chat, IOU Remind and the Close window button render only inside the LINE app, so the same build works as a plain web app. The export page does the opposite: it hides the download there, because LINE's browser cannot save files.
- **Caching (`backend/internal/routes/spa.go`):** Files under `/assets` have a content hash in their name and are cached for a year; `index.html` and everything else is checked with the server on each load, so a new release shows the next time the app is opened. If the server is updated while the app is open, `lib/staleBuild.ts` reloads once when a page's old file is gone.
- **Page data in memory (`lib/pageData.ts`):** The dashboard, analytics, IOUs and notes show what they last loaded at once, then refresh it. Any change sent through `lib/api.ts`, and signing out, forgets all of it. Nothing is saved on the device. `lib/preloadPages.ts` downloads the code of the main pages shortly after sign-in.
- **LINE webview:** `overscroll-behavior-y: none` on `html, body` stops LINE's white backdrop showing on overscroll; pages get their own bounce from `lib/elasticScroll.ts` instead.

---

## 6. Deployment, Security & CI/CD

- **Container Image (`Dockerfile`):** Multi-stage build (Node 22 builds `frontend/dist` → Go 1.26 builds static `server` & `cli` binaries → Alpine runtime with `tzdata`, `zbar`, ImageMagick with JPEG/WebP readers, `font-droid`, `font-droid-nonlatin`, non-root user).
- **CI/CD (`.github/workflows/ci.yml`):**
  - **PRs & pushes:** Frontend `svelte-check --fail-on-warnings`, `tsc --noEmit`, unit tests, `vite build`; Backend `go vet`, `-race` unit tests, PostgreSQL 16 + Redis 7 integration tests, and binary builds.
  - **Releases (`v2.*` tags only; `master` pushes just run the checks):** Multi-arch (`linux/amd64` + `linux/arm64`) Docker images published to `ghcr.io` as `:latest`, `:v2-latest`, `:<YYYY-MM-DD>`, plus the tag name (e.g. `:v2.3.0`). The build argument `APP_VERSION` (the tag name) is shown at the bottom of every Settings tab. `docker-compose.yml` uses `APP_IMAGE_TAG` (default `latest`).
- **Startup guard:** The server and `cli migrate` refuse a database that still has the old integer-key schema (`database.ErrLegacySchema`); copy it with `cli db:import-legacy` first ([UUID_MIGRATION.md](UUID_MIGRATION.md)).
- **Security Posture:** Strict user-ID scoping from JWT (`0` IDOR), HMAC webhook verification, Redis rate limiting, security headers (`X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`), and no `{@html}` usage in Svelte components.
- **Sign-in (`session.go`, `lib/api.ts`, `lib/liff.svelte.ts`):** A LINE login gives a short-lived JWT (`JWT_TTL_HOURS`, kept per tab) and a session of 30 days that use does not extend. The session token is random, sits in an `HttpOnly`, `SameSite=Strict` cookie limited to `/api/v1/auth`, and is stored hashed in Redis, so losing Redis only means logging in with LINE again. When a request gets a 401, the web app renews the JWT with the session and repeats it once.
- **LINE ID tokens:** They end after about an hour, but LIFF counts as logged in for longer and keeps returning the old one. `lib/liffLogin.ts` decides when to log in again, at most once every 30 seconds. LIFF also starts after a saved session is restored, because the share and chat buttons need it. Inside LINE, a session of another LINE account is dropped.
- **Abuse limits:** Every signed-in request counts toward a per-user limit (`300/min`), on top of tighter limits on expensive endpoints. Custom categories, recurring transactions, merchant rules and ledgers have per-user caps in their services.
- **Email (`email_service.go`):** Exports go only to the user's own verified address; `users.email` never holds an unverified one. Verification sends a link and a 6-digit code to the address. Both are stored hashed in Redis for 30 minutes, five wrong codes end them, and using one ends the other. The link opens a page outside the signed-in app (`VerifyEmailPage.svelte`) because it often lands in a browser without a LINE session. Its key follows the `#`, so it is not sent to servers or logged, and a tap is required because mail scanners open links by themselves. Emails contain no user-written text.
- **Untrusted images:** `zbarimg` opens receipt photos through ImageMagick, so `zbar_decoder.go` caps its memory and image size, runs at most two at once, names the format explicitly, and does not pass the app's environment on.
- **Background work:** Every goroutine outside a request uses `defer safe.Recover("...")` (`internal/safe`), because Gin's recovery does not cover them and one panic would stop the server. Loops recover per run, so they continue at the next tick.
- **Logs:** Outside development, GORM logs SQL with placeholders instead of values, and email addresses are masked (`textutil.MaskEmail`).
