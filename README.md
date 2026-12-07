# Line Money Manager (V2)

Personal income & expense tracker for **LINE Official Account (OA)** with a **LINE LIFF** web dashboard.

- **Backend:** Go (Gin + GORM + `line-bot-sdk-go/v8`)
- **Database, Cache & Search:** PostgreSQL 16 + Redis 7 + Meilisearch 1.12
- **Frontend:** Svelte 5 + Vite + TypeScript + Bootstrap 5
- **Deployment:** Single multi-stage Docker container (`:8080`) designed to sit behind **Nginx Proxy Manager (NPM)**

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
   ├── PostgreSQL 16 (users, transactions, categories, currencies, languages)
   ├── Redis 7       (reference/user caching & rate limiting)
   ├── Meilisearch   (full-text transaction search index)
   └── SMTP          (in-memory Excel export via excelize + go-mail)
```

---

## Quick Start (Docker + Nginx Proxy Manager)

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

   Optional receipt OCR fallback can be enabled by setting `GEMINI_API_KEY` and `GEMINI_MODEL` (defaults to `gemini-3.5-flash-lite`).

2. **Start the stack:**
   ```bash
   docker compose up -d --build
   ```
   By default, `AUTO_MIGRATE=true` runs embedded SQL migrations automatically on server startup. Set `AUTO_MIGRATE=false` if you prefer to run migrations manually.

3. **Run database migrations (optional if `AUTO_MIGRATE=true`):**
   ```bash
   docker compose exec app /app/cli migrate up
   docker compose exec app /app/cli migrate status
   ```

4. **Seed default languages, currencies, and categories:**
   ```bash
   docker compose exec app /app/cli seed
   ```

5. **Create & upload the LINE Rich Menu:**
   ```bash
   docker compose exec app /app/cli richmenu:sync
   ```
   Copy the printed `richMenuId` into `LINE_RICH_MENU_ID` in `.env`, then restart:
   ```bash
   docker compose up -d app
   ```

6. **(Optional) Backfill existing transactions into Meilisearch & sync Taiwan e-invoice winning numbers:**
   ```bash
   docker compose exec app /app/cli search:reindex
   docker compose exec app /app/cli invoices:sync
   ```

7. **Configure Nginx Proxy Manager:**
   - Add a **Proxy Host** pointing to your Docker host / `lmm-app` on port `8080`.
   - Enable **SSL** (Let's Encrypt) + Force SSL.
   - Set your LINE Webhook URL to `https://your-domain.com/webhook`.
   - Set your LINE LIFF Endpoint URL to `https://your-domain.com/`.

---

## Local Development

1. **Start PostgreSQL, Redis & Meilisearch:**
   ```bash
   make up
   ```
   `make up` merges `docker-compose.yml` with `docker-compose.dev.yml`, binding PostgreSQL (`5432`), Redis (`6379`), and Meilisearch (`7700`) strictly to `127.0.0.1` for local development. In production (`docker compose up -d`), those backing services stay on the internal Docker network without host port bindings.

2. **Run migrations, seed data, reindex search (if needed), and start the Go backend (`:8080`):**
   ```bash
   make backend-migrate
   make backend-seed
   make backend-reindex
   make backend-run
   ```
   To inspect applied/pending SQL migrations:
   ```bash
   cd backend && go run ./cmd/cli migrate status
   ```
   (`make backend-reindex` runs `cd backend && go run ./cmd/cli search:reindex`.)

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

Available chat commands (when no guided entry is active, except `!cancel`):

- `report` / `summary` (`!report`, `/report`, `!summary`, `/summary`, `報表`, `laporan`) — show the monthly income/expense summary
- `help` (`!help`, `/help`, `幫助`, `說明`, `bantuan`) — show the Quick Entry & Commands cheat sheet
- `!cancel` — cancel an active guided transaction
- **Undo** — tap the **Undo** button on any transaction receipt card to delete that transaction

---

## API Endpoints

| Method | Path | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/health` | Public | PostgreSQL & Redis health check |
| `GET` | `/metrics` | Optional Bearer (`METRICS_TOKEN`) | Prometheus text exposition metrics |
| `POST` | `/webhook` | LINE HMAC | LINE Messaging API webhook |
| `GET` | `/api/v1/config` | Public | Returns `{ liff_id }` |
| `POST` | `/api/v1/auth/liff` | Public | Verifies LIFF ID token & returns JWT |
| `GET` | `/api/v1/auth/me` | Bearer JWT | Authenticated user profile & currency |
| `GET` | `/api/v1/transactions` | Bearer JWT | Monthly summary + daily grouped transactions (`?year=&month=`) |
| `GET` | `/api/v1/transactions/analytics` | Bearer JWT | Category breakdown & daily/monthly spending analytics |
| `GET` | `/api/v1/transactions/trends` | Bearer JWT | Monthly income & expense trend series |
| `GET` | `/api/v1/transactions/search` | Bearer JWT | Search completed transactions (`?q=&type=&category_id=&limit=`) |
| `POST` | `/api/v1/transactions` | Bearer JWT | Create transaction |
| `GET` | `/api/v1/transactions/:id` | Bearer JWT | Get owned transaction |
| `PUT` | `/api/v1/transactions/:id` | Bearer JWT | Update owned transaction |
| `DELETE` | `/api/v1/transactions/:id` | Bearer JWT | Delete owned transaction |
| `GET` | `/api/v1/categories` | Bearer JWT | List categories (`?type=1\|2`) |
| `POST` | `/api/v1/categories` | Bearer JWT | Create custom category |
| `DELETE` | `/api/v1/categories/:id` | Bearer JWT | Delete custom category |
| `GET` | `/api/v1/budgets` | Bearer JWT | Get monthly budget status |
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
| `POST` | `/api/v1/export` | Bearer JWT | Generate export (`format`: `xlsx`, `csv`, or `pdf`) in memory and email via SMTP |
| `GET` | `/api/v1/export/download` | Bearer JWT | Download Excel (`.xlsx`), CSV, or PDF export directly |

---

## Security & Hardening

- **Production secret & network validation (`APP_ENV=production`):** Startup fails fast unless:
  - `JWT_SECRET` is a non-default secret of at least 32 characters
  - `LINE_CHANNEL_SECRET`, `LINE_CHANNEL_ACCESS_TOKEN`, and `LINE_CHANNEL_ID` are non-default values
  - `REDIS_PASSWORD` is non-empty
  - `MEILI_MASTER_KEY` is at least 16 characters when `MEILI_HOST` is set
  - `METRICS_TOKEN` is at least 16 characters
  - `CORS_ALLOWED_ORIGINS` is non-empty and contains no `localhost` or `127.0.0.1` origins
  - `TRUSTED_PROXIES` entries are all valid IPs or CIDR ranges
- **Network isolation:** `docker-compose.yml` keeps PostgreSQL, Redis, and Meilisearch on the internal Docker network with no published host ports. Use `docker-compose.dev.yml` (via `make up`) to bind them strictly to `127.0.0.1` for local development.
- **Structured logging:** Uses Go `log/slog` with structured JSON logs to stdout when `APP_ENV=production` (info level) and human-readable text logs in development (debug level).
- **Trusted proxies (`TRUSTED_PROXIES`):** Comma-separated IPs/CIDRs trusted for reverse-proxy headers (`X-Forwarded-For`), used by Gin for accurate client IP extraction behind Nginx Proxy Manager (default in `.env.example`: `127.0.0.1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16`).
- **Redis rate limits:**
  - `POST /api/v1/auth/liff`: `20/min` per client IP
  - `POST /api/v1/export`: `5/10min` per authenticated user (falls back to client IP if unauthenticated)

---

## Observability & Backups

- **Prometheus metrics (`GET /metrics`):** Exports HTTP request counts and duration histogram, LINE Bot event counters, Redis cache hit/miss/error counts & hit ratio, user gauges, and Go runtime metrics in Prometheus text exposition format. Set `METRICS_TOKEN` in `.env` to protect `/metrics` with `Authorization: Bearer <METRICS_TOKEN>`.
- **On-demand PostgreSQL backups:**
  ```bash
  make backup
  ```
  Writes gzipped dumps to `./backups/money_manager_<timestamp>.sql.gz` and prunes backups older than `BACKUP_RETENTION_DAYS` (default `14`). Restore with:
  ```bash
  make backup-restore FILE=backups/money_manager_YYYYMMDD_HHMMSS.sql.gz
  ```
- **Automated daily Docker backups:**
  ```bash
  docker compose --profile backup up -d
  ```
  Runs a daily `pg_dump | gzip` loop into `./backups` with automatic retention pruning.

---

## Testing & CI

- **Backend unit tests (`go vet` + unit tests):**
  ```bash
  make test-unit
  ```
- **Backend integration tests (requires PostgreSQL & Redis, e.g. via `make up`):**
  ```bash
  make test-integration
  ```
- **Frontend type-check, unit tests & build:**
  ```bash
  make frontend-check
  make frontend-test
  make frontend-build
  ```
- **GitHub Actions CI (`.github/workflows/ci.yml`):** Runs `backend-unit` (including `govulncheck`), `backend-integration` (with PostgreSQL 16 and Redis 7 service containers), `frontend` (`npm run check`, `npm test`, `npm audit --omit=dev --audit-level=high`, `npm run build`), and `docker` build verification on pushes and pull requests to `V2`, `master`, and `main`.
