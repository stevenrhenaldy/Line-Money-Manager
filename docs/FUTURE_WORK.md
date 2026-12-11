# Future Work & Planned Improvements

Ideas and enhancements queued for future iterations:

## 1. Taiwan MOF e-Invoice Automatic 載具 Sync
- *(Smart Merchant-to-Category Learning + Auto-Category Rules UI and Taiwan Carrier Barcode `/XXXXXXX` Code 39 SVG Widget are implemented.)*
- Once MOF API credentials (`appID`) are approved, add automatic 載具 invoice syncing alongside the existing CSV import.

## 2. Model Context Protocol (MCP) Server for AI Assistants
Expose Line Money Manager to AI assistants (Claude Desktop, Cursor, Antigravity, Gemini CLI) so users can query spending, log expenses, audit budgets, and manage auto-category rules in natural language.

### Architecture & Transport
- **Single-repo Go binary (`backend/cmd/mcp`):** Built with the official Go MCP SDK (`github.com/modelcontextprotocol/go-sdk/mcp`), reusing `internal/repository` and `internal/service` directly so business rules, timezone handling, `#tag` extraction, and merchant-rule learning stay 100% consistent with the web app and LINE bot (with **0 LINE push messages**).
- **Transports:**
  - `stdio` for local desktop/IDE MCP clients (configured via `DATABASE_URL` / `LMM_API_TOKEN` or `--user-id` in single-user self-hosted setups).
  - Optional Streamable HTTP (`/mcp`) for remote self-hosted deployments behind TLS + Bearer Personal Access Token.

### Authentication & Security (Zero-IDOR)
- **Personal Access Tokens (PATs):** Forward-only migration `010_api_tokens.sql` (`api_tokens` table storing SHA-256 token hashes, `user_id`, `name`, `scope` [`read` | `read+write`], `last_used_at`, `expires_at`), managed from a **Developer / API Tokens** card in Settings.
- **Strict Ownership:** Every MCP tool resolves `userID` exclusively from the authenticated token (never from tool arguments), enforcing existing service-level ownership checks.
- **Safety Guardrails:** `--readonly` flag disables all mutating tools; destructive actions (bulk delete) return a dry-run preview unless `confirm: true` is passed; per-token rate limiting on HTTP transport.

### Proposed MCP Surface
- **Tools — Transactions & Search:**
  - `list_transactions` (`year`, `month`, optional `type`, `category_id`, `tag`)
  - `search_transactions` (`query`, `type`, `category_id`, `limit` — uses Meilisearch/PostgreSQL)
  - `create_transaction`, `update_transaction`, `delete_transaction`
  - `bulk_recategorize_transactions` (`ids`, `category_id` — also triggers merchant-rule learning)
- **Tools — Analytics & Reporting:**
  - `get_monthly_analytics` (`year`, `month` — MoM deltas, savings rate, daily avg, top categories/expenses)
  - `get_spending_trends` (`months` 1–12)
  - `export_transactions_summary` (`start_date`, `end_date`, `tag`, `format` — returns CSV/summary text or download link; no unsolicited emails)
- **Tools — Budgets & Recurring:**
  - `get_budget_status`, `upsert_budget`, `list_recurring_transactions`, `create_recurring_transaction`
- **Tools — Categories & Auto-Category Rules:**
  - `list_categories`, `create_category`
  - `list_merchant_rules`, `upsert_merchant_rule` (`pattern` including `tax:<8-digit>`, `category_id`), `delete_merchant_rule`
- **Tools — Taiwan e-Invoices (TWD users only):**
  - `list_invoices` (`year`, `start_month`), `get_invoice_draw`, `check_invoice_lottery`
- **Resources (Read-only context):**
  - `money://profile` (currency, timezone, language, carrier code status)
  - `money://summary/current-month` (income, expense, balance, budget utilization)
  - `money://categories` and `money://merchant-rules`
- **Prompts (Reusable workflows):**
  - `monthly_review` — summarize income/expense, savings rate, and top spending drivers
  - `budget_health_check` — highlight categories at warning/exceeded thresholds
  - `categorization_audit` — find `other expense` transactions and propose `upsert_merchant_rule` rules

### Phased Rollout
1. **Phase 1 (Read-only `stdio` MVP):** `backend/cmd/mcp` with read-only tools + resources + prompts, `--readonly` default, unit & integration tests.
2. **Phase 2 (PAT Auth & Write Tools):** `010_api_tokens.sql`, `POST/GET/DELETE /api/v1/tokens`, Settings UI token manager, write/bulk tools with dry-run confirmation.
3. **Phase 3 (Remote `/mcp` + MCP Apps UI):** Streamable HTTP endpoint + optional interactive spending/budget chart widgets.

## 3. Lending & Borrowing (IOU Ledger) with LINE Bot Quick Prompts *(Implemented)*
- Dedicated `debts` + `debt_payments` ledger (`010_debts_iou_ledger.sql`), LINE bot quick prompts (`lent`/`borrowed`, `借出`/`借入`, `pinjamkan`/`pinjam`, `!debts`, `paid`/`settled`), and `#/debts` LIFF view are implemented.

## 4. Note-taking from the LINE chat *(Implemented on `v2-notetaking`)*
- Save quick notes by starting a message with `note`, `catatan` or `筆記`, then list, search, tag, pin, archive and edit them in a new `#/notes` page. Deleted notes go to a Trash that can be restored for 7 days before automatic cleanup.
- Notes never create transactions or IOUs, and `#tag 150` keeps working as a tagged expense.
- Full plan, including what it should not do: [NOTETAKING_PLAN.md](NOTETAKING_PLAN.md). Work happens on the `v2-notetaking` branch.

## 5. UUID primary keys for user records
- Notes already use random UUIDs, so their addresses (`#/notes/<uuid>`) don't show how many notes exist. Do the same for every record a user owns or can see the ID of, so neither URLs, API JSON, JWTs nor LINE postback data reveal how many users or records exist.
- **Approach: replace the primary keys** (the "hard way"), not a second `public_id` column. One ID per record keeps the code simple and means no numeric ID can leak through a field like `ledger_id` or `debt_id`. This is affordable now because there is only one user's data to move.
- **Tables:** `users`, `ledgers`, `transactions`, `debts`, `debt_payments`, `budgets`, `recurring_transactions`, `merchant_category_rules`, and user-created `categories`. Reference data (`currencies`, `languages`, built-in categories, `invoice_draws`) can keep numeric IDs, since their counts reveal nothing.
- **IDs:** UUIDv7 generated in Go (`uuid.NewV7`), which is time-ordered and keeps indexes on large tables like `transactions` compact; `gen_random_uuid()` as the database default.
- **Migration:** one transaction per run: add a UUID column to each table, fill every foreign key through a join on the old numeric key, swap primary and foreign key constraints, then drop the numeric columns. Test it on a copy of the production database first, and take a backup before running it.
- **After the switch:** everyone (only the owner today) signs in again, since the JWT carries the user ID. Buttons on old LINE cards carry numeric IDs, so they reply that the card has expired.
