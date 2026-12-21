# Line Money Manager — Engineering, Security & Maintainability Standards

Follow these architectural, security, and framework invariants strictly whenever adding features, refactoring, or fixing bugs in this repository. Never bypass a rule for convenience.

## 1. Architecture & Layering (Go Backend)
- **Strict layer flow**: `routes` -> `controller` -> `service` -> `repository` -> `database`/`model`. Controllers must never query GORM or repositories directly; put business rules and ownership checks in `internal/service`.
- **Dependency injection**: Wire HTTP dependencies through `routes.Dependencies` (`routes.NewRouter(deps)`). Do not introduce package-level mutable singletons (other than `slog` and `metrics.defaultRegistry`) or positional 8+ argument constructors.
- **Shared internal packages (do not duplicate helpers)**:
  - Monetary math & formatting: `internal/money` (`money.Cents`, `money.FromFloat`, `money.Round2`, `money.Format`). Never accumulate monetary totals, balances, or percentages with raw `float64` `+=`.
  - UTF-8 & SQL string safety: `internal/textutil` (`Capitalize`, `TruncateRunes`, `SanitizeHeaderValue`, `EscapeLike`). Never slice potentially non-ASCII strings by byte index (`s[:n]`); always operate on `[]rune`.
  - Category fuzzy matching: `internal/match` (`CategoryTargets`, `ScoreKeyword`).
- **Structured logging**: Use `log/slog` exclusively (`logError(c, component, op, err)` in controllers, propagating `middleware.GetRequestID(c)` and `middleware.GetAuthUserID(c)`). Never use `log.Printf` or `fmt.Println` in server code, and never log secrets, JWTs, LINE ID tokens, or raw PII payloads.

## 2. Security & Multi-Tenant Authorization Invariants
- **Tenant isolation (zero IDOR)**: Every read, create, update, delete, or postback touching `transactions`, `categories`, `budgets`, `recurring_transactions`, `invoices`, or `receipt` drafts MUST enforce ownership against the authenticated `userID` (from `middleware.GetAuthUserID(c)` or verified LINE webhook `Source`). For categories, always validate both ownership (`cat.UserID == nil || *cat.UserID == userID`) and `cat.Type` compatibility.
- **Input & transport hardening**:
  - Bind JSON through `controller.bindJSON` so `*http.MaxBytesError` consistently returns `413 Request Entity Too Large`. Keep `middleware.MaxBodyBytes` on all write/upload endpoints.
  - Apply `middleware.RateLimit` on any new auth, upload, search, analytics, OCR, or export endpoint. Preserve `RateLimit`'s fail-open contract when `cache == nil`.
  - Always parameterize SQL queries (`?`), and escape `%`, `_`, and `\` via `textutil.EscapeLike` with `ESCAPE '\'` in `LIKE`/`ILIKE` filters.
  - Sanitize all user-controlled text exported to `.csv` or `.xlsx` with `service.SanitizeCSVCell` (and `SetCellStr` in `excelize`), and sanitize email/download header values with `textutil.SanitizeHeaderValue`.
- **Auth, config & infrastructure**:
  - Keep `JWTAuth` pinned to `HS256`, required `exp`, `JWTIssuer`, and `UserExistenceChecker` (`UserRepository.UserExists`) so deleted/unfollowed accounts lose API access immediately.
  - Any new required external credential or origin setting must be validated in `Config.Validate()` when `AppEnv == "production"`. Never fall back to trusting `0.0.0.0/0` proxies on invalid `TRUSTED_PROXIES`.
  - Never expose `postgres`, `redis`, or `meilisearch` on `0.0.0.0` in `docker-compose.yml`; bind local dev ports strictly to `127.0.0.1` in `docker-compose.dev.yml`.

## 3. Concurrency, Database & Caching Best Practices
- **Schema migrations**: Add forward-only numbered SQL files in `backend/database/migrations/NNN_description.sql` (idempotent `IF NOT EXISTS` where appropriate). Never mount SQL files into `/docker-entrypoint-initdb.d`; `database.MigrateUp` (protected by `pg_advisory_lock`) is the single source of truth.
- **Atomicity & locking**:
  - Multi-step writes must run inside a GORM transaction (`db.WithContext(ctx).Transaction(...)`).
  - Upserts must use atomic PostgreSQL `ON CONFLICT ... DO UPDATE`, never `SELECT` followed by `INSERT`/`UPDATE`.
  - Background schedulers must be multi-replica safe (`FOR UPDATE SKIP LOCKED`) and evaluate dates in each user's configured IANA `Timezone` (`user.Location()`), not server UTC.
  - One-time tokens/drafts in Redis must be consumed atomically via Lua or `GETDEL`, never `GET` then `DEL`.
- **Bounded memory & tracked goroutines**:
  - Never load unbounded tables into memory; use `FindInBatches` or explicit row caps (`Limit`), and prefer batch SQL + `SearchService.IndexBatchAsync` over per-row N+1 queries/goroutines.
  - Start every goroutine outside a request with `defer safe.Recover("...")` (`internal/safe`), per run inside loops; a panic there otherwise stops the whole server.
  - Never spawn fire-and-forget goroutines. Bound concurrency with a semaphore, track in-flight work with a `sync.WaitGroup`, detach background work from short-lived HTTP request contexts with an explicit `context.WithTimeout`, and drain before closing Redis/Postgres in `cmd/server/main.go`.
- **Cache coherence**: Any mutation to `users` or `categories` must invalidate all corresponding Redis keys (both `user:id:<id>` and `user:line:<line_uid>`, and `ref:categories:u:<id>:*`).

## 4. Frontend Best Practices (Svelte 5 + TypeScript + Vite)
- **Svelte 5 Runes only**: Use `$state`, `$derived`, `$derived.by`, `$effect`, `$props`, and `{#snippet}`/`{@render}`. Do not use legacy Svelte 4 `export let`, `$:`, or `createEventDispatcher`.
- **Component modularity & bundle budget**:
  - Keep components focused and single-responsibility (< ~350 lines); place feature subcomponents under `src/components/<feature>/` and lazy-load non-landing views in `App.svelte` via dynamic `import()`.
  - Do not re-introduce `bootstrap.bundle.min.js` or heavy UI/chart dependencies; implement modals/dropdowns with accessible Svelte 5 state (`role="dialog"`, `aria-modal="true"`, Escape key & backdrop handling) and SVG/Canvas.
  - Never use `{@html}` with untrusted or user-supplied data.
- **Type safety, race safety & i18n**:
  - Route all HTTP calls through `src/lib/api.ts` (centralized `Bearer` auth, `401` token clearing, typed `ApiError`), and guard async `$effect` data loaders against stale out-of-order responses with sequence counters (`++requestSeq`).
  - Every user-facing string must exist in all 3 locales (`en`, `zh-TW`, `id`) in `src/lib/i18n.ts` (and `backend/internal/i18n/i18n.go` for bot messages).
  - Do not add unnecessary npm or Go dependencies without explicit approval.

## 5. Mandatory Verification Gate Before Completing Any Task
Every change must include unit/integration tests for new behavior and pass all applicable checks with 0 errors and 0 warnings:
1. **Backend vet, race tests & builds**:
   `cd backend && go vet ./... && CGO_ENABLED=1 go test -race ./... && go build ./cmd/server && go build ./cmd/cli`
   *(If `go` is not installed on the host, run inside `golang:1.26-alpine` with `build-base`.)*
2. **Backend integration tests** (whenever touching migrations, repos, auth, routes, or controllers):
   `cd backend && CGO_ENABLED=1 go test -tags=integration -race -v ./internal/integration/...`
3. **Frontend typecheck, unit tests & production build**:
   `cd frontend && npm run check && npm test && npm run build`
4. **Docker build** (whenever touching `Dockerfile`, `docker-compose*`, or build configs):
   `docker build .`
