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
- **Personal Access Tokens (PATs):** Forward-only migration `002_api_tokens.sql` (`api_tokens` table storing SHA-256 token hashes, `user_id`, `name`, `scope` [`read` | `read+write`], `last_used_at`, `expires_at`), managed from a **Developer / API Tokens** card in Settings.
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
2. **Phase 2 (PAT Auth & Write Tools):** `002_api_tokens.sql`, `POST/GET/DELETE /api/v1/tokens`, Settings UI token manager, write/bulk tools with dry-run confirmation.
3. **Phase 3 (Remote `/mcp` + MCP Apps UI):** Streamable HTTP endpoint + optional interactive spending/budget chart widgets.

## 3. Lending & Borrowing (IOU Ledger) with LINE Bot Quick Prompts *(Implemented)*
- Dedicated `debts` + `debt_payments` ledger (now part of `001_schema.sql`), LINE bot quick prompts (`lent`/`borrowed`, `借出`/`借入`, `pinjamkan`/`pinjam`, `!debts`, `paid`/`settled`), and `#/debts` LIFF view are implemented.

## 4. Note-taking from the LINE chat *(Implemented in v2.3.0)*
- Save quick notes by starting a message with `note`, `catatan` or `筆記`, then list, search, tag, pin, archive and edit them in the `#/notes` pages. Deleted notes go to a Trash that can be restored for 7 days before automatic cleanup.
- Notes never create transactions or IOUs, and `#tag 150` keeps working as a tagged expense.
- Full plan, including what it should not do: [NOTETAKING_PLAN.md](NOTETAKING_PLAN.md).

## 5. UUID primary keys for every record *(Implemented in v2.3.0)*
- Every primary and foreign key is a UUID (UUIDv7 from Go, `gen_random_uuid()` as the database default), so URLs, API JSON, JWTs, LINE postback data, cache keys and search documents reveal no counts.
- Done as a fresh UUID-only schema (`001_schema.sql`) plus a one-time import tool (`cli db:import-legacy`) instead of an in-place migration. The server refuses to start on an old integer-key database. Steps: [UUID_MIGRATION.md](UUID_MIGRATION.md).
- After the switch everyone signs in again, and buttons on LINE cards sent before it no longer do anything.

## 6. Payment methods (cash, debit card, credit card) *(Planned, on hold)*
- An optional tag for how each transaction was paid, off by default, with a default method and bulk changes for past transactions. Waiting until users ask for it.
- Full plan: [PAYMENT_METHODS_PLAN.md](PAYMENT_METHODS_PLAN.md).

## 7. Telegram bot, Mini App and app account *(Planned, on hold)*
- The same chat prompts and web app in Telegram, one account shared between chat apps, and browser sign-in with passkeys or a login link from the bot (no passwords). Waiting until users ask for it.
- Full plan: [TELEGRAM_PLAN.md](TELEGRAM_PLAN.md).

## 8. Photos on transactions *(Implemented)*
- Up to 3 photos per transaction, added in the app. Photos of scanned receipts are kept automatically, from LINE chat too, with a switch in Settings.
- Needs a storage volume on the server; see the Photos section of the [README](../README.md#photos).
- Design and decisions: [PHOTOS_PLAN.md](PHOTOS_PLAN.md).

## 9. Split a saved transaction *(Implemented)*
- **Split Bill** on the edit page of an expense changes that same transaction to the user's share and adds one IOU per person. **Undo Split** reverses it, unless someone has already paid.
- Decided: moving a split transaction to Trash shows a checklist of its IOUs. Ticked ones go to Trash with it, and the others stay.
