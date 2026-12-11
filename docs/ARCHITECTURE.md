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
    Workers -->|"MOF Draw Syncer"| MOF
    Workers --> PG
```

### Strict Backend Layering
`routes` → `middleware` → `controller` → `service` → `repository` → `database / model`

- **Routes (`backend/internal/routes/routes.go`):** Configures CORS, security headers, request IDs, structured `slog` logging (silencing `2xx` `/health` & `/metrics` probes), body size limits (`1 MiB` JSON, `3 MiB` CSV, `9 MiB` receipt images), and Redis-backed rate limits.
- **Middleware (`backend/internal/middleware/`):** `JWTAuth` validates HS256 bearer tokens and checks live user existence via `UserExistenceChecker`; `Webhook` routes verify `X-Line-Signature` via HMAC-SHA256.
- **Controllers (`backend/internal/controller/`):** Bind/validate DTOs, extract `userID := middleware.GetAuthUserID(c)` exclusively from JWT context (never from client query/body), and map domain errors to HTTP status codes.
- **Services (`backend/internal/service/`):** Own all business logic, timezone localization (`user.Now()`), monetary rounding (`internal/money`), `#tag` parsing (`internal/textutil`), two-level merchant matching (`internal/match`), and async Meilisearch indexing.
- **Repositories (`backend/internal/repository/`):** Encapsulate GORM queries, Redis cache-aside (`user:id:*`, `user:line:*`, `categories:*`, `languages:all`, `currencies:all`), and cache invalidation on mutations.

---

## 2. Database Schema & Relations (PostgreSQL 16)

All schema changes are forward-only SQL migrations in `backend/database/migrations/` (`001` through `009`), applied via `AUTO_MIGRATE=true` or `backend/cmd/cli`.

```mermaid
erDiagram
    languages ||--o{ users : "preferred language"
    currencies ||--o{ users : "default currency"
    users ||--o{ categories : "owns custom categories"
    users ||--o{ transactions : "records"
    users ||--o{ budgets : "sets"
    users ||--o{ recurring_transactions : "schedules"
    users ||--o{ merchant_category_rules : "learns"
    categories ||--o{ transactions : "classifies"
    categories ||--o{ budgets : "scopes (nullable=overall)"
    categories ||--o{ recurring_transactions : "templates"
    categories ||--o{ merchant_category_rules : "maps to"

    languages {
        bigserial id PK
        varchar code UK "en, zh-TW, id"
        varchar name
    }

    currencies {
        bigserial id PK
        varchar code UK "USD, TWD, IDR, ..."
        varchar name
        varchar symbol
        smallint decimals "0 or 2"
    }

    users {
        bigserial id PK
        varchar line_user_id UK
        varchar display_name
        text picture_url
        bigint language_id FK "ON DELETE SET NULL"
        bigint currency_id FK "ON DELETE SET NULL"
        varchar timezone "default UTC"
        varchar carrier_code "Taiwan /XXXXXXX"
        smallint onboarding_step "0=lang,1=curr,2=done,3=tz"
    }

    categories {
        bigserial id PK
        bigint user_id FK "NULL=global, ON DELETE CASCADE"
        smallint type "1=income, 2=expense"
        varchar name
        jsonb aliases "GIN indexed"
    }

    transactions {
        bigserial id PK
        bigint user_id FK "ON DELETE CASCADE"
        smallint type "1=income, 2=expense"
        bigint category_id FK "ON DELETE SET NULL"
        numeric amount "NUMERIC(14,2)"
        date date
        text note
        jsonb tags "GIN indexed"
        varchar invoice_number "Partial index (user_id, invoice_number)"
        smallint step "0-3 guided, 5-6 completed"
    }

    budgets {
        bigserial id PK
        bigint user_id FK "ON DELETE CASCADE"
        bigint category_id FK "NULL=overall, ON DELETE CASCADE"
        numeric amount "NUMERIC(14,2) > 0"
    }

    recurring_transactions {
        bigserial id PK
        bigint user_id FK "ON DELETE CASCADE"
        smallint type "1=income, 2=expense"
        bigint category_id FK "ON DELETE RESTRICT"
        numeric amount "NUMERIC(14,2) > 0"
        text note
        varchar frequency "weekly | monthly"
        smallint day_of_week
        smallint day_of_month
        date next_run_date
        boolean active
    }

    merchant_category_rules {
        bigserial id PK
        bigint user_id FK "ON DELETE CASCADE"
        varchar merchant_key "lowercase store or tax:8digits"
        varchar display_pattern
        bigint category_id FK "ON DELETE CASCADE"
        integer hit_count
    }

    invoice_draws {
        bigserial id PK
        int year
        smallint start_month "1,3,5,7,9,11"
        varchar special_prize
        varchar grand_prize
        jsonb first_prizes
        timestamptz published_at
    }
```

### Key Indexes & Constraints
The schema is one baseline, `backend/database/migrations/001_schema.sql`. Every primary and
foreign key is a UUID. Key constraints:

- GIN index on `categories.aliases` and `transactions.tags`; `(user_id, date DESC)` and `(user_id, step)` on `transactions`.
- `categories`: partial unique indexes on `(type, name) WHERE user_id IS NULL` (shared) and `(user_id, type, name) WHERE user_id IS NOT NULL` (custom).
- `transactions.invoice_number` with a partial index `WHERE invoice_number IS NOT NULL` for e-Invoice deduplication.
- `budgets`: unique per ledger, overall (`WHERE category_id IS NULL`) and per category.
- `invoice_draws` unique on `(year, start_month)`; `merchant_category_rules` unique on `(user_id, merchant_key)`.
- `debts`, `debt_payments`, `ledgers`, `notes` with the indexes used by their list queries.

Databases from the old integer-key migrations (001-016) are copied with `cli db:import-legacy`; see [UUID_MIGRATION.md](UUID_MIGRATION.md).

--- | :--- |
| `001_init.sql` | Core tables (`languages`, `currencies`, `categories`, `users`, `transactions`), GIN index on `categories.aliases`, `(user_id, date DESC)` and `(user_id, step)` indexes |
| `002_timezone_numeric_currencies.sql` | `users.timezone`, `currencies.decimals`, `transactions.amount` upgraded to `NUMERIC(14,2)` |
| `003_user_custom_categories.sql` | `categories.user_id` + partial unique indexes (`WHERE user_id IS NULL` vs `WHERE user_id IS NOT NULL`) |
| `004_transaction_invoice_number.sql` | `transactions.invoice_number` + partial index `WHERE invoice_number IS NOT NULL` for e-Invoice deduplication |
| `005_budgets_recurring_invoices.sql` | `budgets` (partial unique per user overall vs per category) & `recurring_transactions` (`(active, next_run_date)`) |
| `006_invoice_draws.sql` | `invoice_draws` unique on `(year, start_month)` for official Taiwan e-Invoice lottery draws |
| `007_transaction_tags.sql` | `transactions.tags` `JSONB` + GIN index `idx_transactions_tags_gin` |
| `008_user_carrier_code.sql` | `users.carrier_code` (`VARCHAR(16)`) for Taiwan Mobile Barcode Carrier `/XXXXXXX` |
| `009_merchant_category_rules.sql` | `merchant_category_rules` unique on `(user_id, merchant_key)` |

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
    L1 -->|"User category/alias or built-in item hint (e.g. 拿鐵 -> Food, USB -> Shopping)"| Matched["Assigned Category"]
    L1 -->|"No strong item match"| L2{"Level 2: Learned User Rule?"}
    L2 -->|"Exact tax:<8-digit 統編>"| Matched
    L2 -->|"Exact merchant or longest substring"| Matched
    L2 -->|"No rule"| L3["Level 3: Fuzzy Matcher -> other expense fallback"] --> Matched

    Matched --> Recat{"User recategorizes?"}
    Recat -->|"Yes (Expense)"| Learn["Upsert merchant_category_rules (hit_count++)"]
```

### B. Zero-Push LINE Bot Architecture
- **Zero Push Messages:** All bot responses use `replyToken` (strictly `0` Push API calls, preserving LINE Official Account free-tier quotas).
- **Onboarding Wizard:** Language → Currency → Timezone → sends `!help` command guide automatically upon completion.
- **Account Lifecycle:** Unfollowing the bot preserves user data (re-following restores immediately); permanent account deletion is explicitly initiated inside LIFF **Settings → Account** (`DELETE /api/v1/auth/me` with GitHub-style `DELETE` confirmation).
- **Inline Budget Alerts:** When a logged expense brings a category or overall monthly budget to `>= 80%` (warning) or `>= 100%` (exceeded), the warning is appended inline to the transaction confirmation Flex message.

---

## 4. Feature & REST API Catalog

### Authentication & User Preferences
| Method & Path | Description |
| :--- | :--- |
| `GET /api/v1/config` | Public LIFF ID configuration |
| `POST /api/v1/auth/liff` | Verify LINE ID token, upsert profile, issue HS256 JWT (rate-limited by IP) |
| `GET /api/v1/auth/me` | Current user profile, currency, timezone, language, `carrier_code` |
| `PUT /api/v1/auth/me` | Update language, currency, and timezone |
| `PUT /api/v1/auth/me/carrier-code` | Save/validate (`/XXXXXXX`) or clear Taiwan Mobile Barcode Carrier |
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
| `PUT /api/v1/transactions/:id` | Update owned transaction (auto-learns merchant rule when expense category changes) |
| `DELETE /api/v1/transactions/:id` | Delete owned transaction |
| `POST /api/v1/transactions/bulk-recategorize` | Bulk update category for up to 200 owned transactions + auto-learn merchant rules |
| `POST /api/v1/transactions/bulk-delete` | Bulk delete up to 200 owned transactions |
| `POST /api/v1/transactions/scan-receipt` | Upload receipt photo (`<= 8 MiB`) → Taiwan QR / Gemini OCR + duplicate invoice check |

### Categories, Auto-Category Rules, Budgets & Recurring
| Method & Path | Description |
| :--- | :--- |
| `GET / POST / DELETE /api/v1/categories` | List global + custom categories; create/delete user custom categories & aliases |
| `GET / PUT / DELETE /api/v1/merchant-rules` | Inspect, add/update, or delete learned merchant & `tax:<8-digit>` rules |
| `GET / PUT / DELETE /api/v1/budgets` | Overall & per-category monthly spending budgets + utilization status |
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

- **Hash Routing (`frontend/src/App.svelte`):**
  - `#/` — `Dashboard.svelte`: Month switcher, privacy amount mask, Mobile Barcode Carrier toggle (`TWD`), summary cards, LIFF Share / Send to Chat, Budget & Spending Breakdown, `DashboardFilterBar` (search, type, category, `#tag` pills, `Select` toggle), `BulkActionBar`, and `TransactionDayList`.
  - `#/transactions/new` & `#/transactions/:id` — `TransactionForm.svelte` + `ReceiptScannerCard.svelte` + `#tag` chips.
  - `#/analytics` — `AnalyticsView.svelte`: KPI cards, daily/cumulative/weekday SVG charts, activity heatmap, and PNG shareable summary card (`ShareCardModal`).
  - `#/invoices` — `InvoicesView.svelte`: `CarrierBarcodeCard` (zero-dependency **Code 39 SVG** on pure `#ffffff` scanning surface + tap-to-enlarge modal), Carrier CSV import, official MOF draw auto-fetch + countdown, and prize checker.
  - `#/export` — `ExportView.svelte`: Excel / CSV / PDF download or email export with optional `#tag` filter.
  - `#/settings` — `SettingsView.svelte`: Antigravity-style 2-pane desktop sidebar + mobile horizontal pill tabs (`General`, `Categories`, `Auto-Category Rules`, `Budgets`, `Recurring`, `Account` with GitHub-style `DELETE` account modal).
  - `#/help` — `HelpView.svelte`: Bot command cheat sheet & LIFF environment info.

---

## 6. Deployment, Security & CI/CD

- **Container Image (`Dockerfile`):** Multi-stage build (Node 22 builds `frontend/dist` → Go 1.26 builds static `server` & `cli` binaries → Alpine runtime with `tzdata`, `zbar`, `font-droid`, `font-droid-nonlatin`, non-root user).
- **CI/CD (`.github/workflows/ci.yml`):**
  - **PRs & pushes:** Frontend `svelte-check --fail-on-warnings`, `tsc --noEmit`, unit tests, `vite build`; Backend `go vet`, `-race` unit tests, PostgreSQL 16 + Redis 7 integration tests, and binary builds.
  - **Releases (`master` pushes & `v*` tags):** Automated multi-arch (`linux/amd64` + `linux/arm64`) Docker builds published to `ghcr.io` (`:latest`, `:v2-latest`, `:<YYYYMMDD>`).
- **Security Posture:** Strict user-ID scoping from JWT (`0` IDOR), HMAC webhook verification, Redis rate limiting, security headers (`X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`), and no `{@html}` usage in Svelte components.
