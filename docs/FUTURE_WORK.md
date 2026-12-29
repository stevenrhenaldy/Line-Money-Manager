# Future Work & Planned Improvements

Ideas and enhancements queued for future iterations:

## 1. Taiwan MOF e-Invoice Automatic 載具 Sync
- *(Smart Merchant-to-Category Learning + Auto-Category Rules UI and Taiwan Carrier Barcode `/XXXXXXX` Code 39 SVG Widget are implemented.)*
- Once MOF API credentials (`appID`) are approved, add automatic 載具 invoice syncing alongside the existing CSV import.

## 2. Model Context Protocol (MCP) Server for AI Assistants *(Implemented, read-only)*
- Users ask Claude or another AI assistant about their own spending. A `/mcp` address on the app, read-only at first, switched off by default, connected by sign-in (OAuth) or with access tokens, both revocable in Settings.
- Replaces the earlier idea of a separate local program with direct database access.
- Setup: [CONNECT_AI.md](CONNECT_AI.md). Design and decisions, and what could come later: [MCP_PLAN.md](MCP_PLAN.md).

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

## 10. Store member barcodes: uniopen, FamilyMart, Hi-Life *(Idea, on hold)*
- Show member barcodes next to the 載具 barcode, in one card with a tab per saved code. Users copy each number from the store's own app, since no public API was found for any of the three stores.
- Needs a Code 128 generator beside the existing Code 39 one. Other barcode apps list all three stores as Code 128, but the stores do not document it.
- **Check first:** the numbers in the store apps must stay the same from day to day. Leave out any store whose code changes.
- Member (points) barcodes only. Never save payment barcodes or store passwords, and keep the numbers out of logs and MCP results.
