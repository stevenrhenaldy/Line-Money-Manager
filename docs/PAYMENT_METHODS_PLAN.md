# Payment methods: plan

Status: on hold, not started. To be picked up when users ask for it.

Let users who want it record how they paid (cash, debit card, credit card, or
their own methods). Everyone else keeps one general wallet and sees no change.

```
lunch 120            saved with the default method
lunch 120 credit     saved as Credit card
120 lunch @cash      saved as Cash
```

## Goals

- **Optional.** Off by default. While it is off, the app and the bot look and
  behave exactly as they do today.
- **Little extra typing.** A default method covers most entries.
- **Old records are never guessed.** Transactions saved before turning it on
  stay untagged until the user changes them.
- **Easy to tidy up.** Methods can be changed in bulk, a few at a time or
  hundreds at once.

## Turning it on and off

Settings gets a **Payment methods** section with one switch.

- **First time on:** Cash, Debit card and Credit card are created, named in the
  user's language, with Cash as the default. Old transactions are not touched.
- **Off:** pickers, filters and reports disappear, and new transactions are
  saved without a method. Methods and existing tags are kept.
- **On again:** everything comes back. Transactions saved while it was off are
  untagged.

## Managing methods

- Add, rename and archive methods, up to 20. Names are up to 32 characters and
  unique per user, ignoring letter case.
- A method that has been used can only be archived, so history keeps its name.
  An unused one can be deleted. The default can't be archived or deleted until
  another default is picked.
- Methods belong to the user and are shared by all ledgers.
- Changing the default affects new transactions only.

## Which method a new transaction gets

| How it is created | Method |
|---|---|
| Web form | Expenses start on the default; income starts on "No method". Either can be changed |
| LINE quick message | The method in the message, otherwise the default for an expense |
| LINE step-by-step entry and receipt photo | The default |
| Invoice import | One picker for the whole import, starting on the default |
| Recurring rule | The method set on the rule, otherwise the default for an expense |
| IOU write-off | None: no money is paid at that moment |

**Income gets no default.** A salary marked "Cash" because lunch is usually paid
in cash would be wrong. The user can still choose a method for it.

## Typing a method in LINE

Only when the feature is on. Two forms are read:

1. **Right after the amount, at the end:** `lunch 120 credit`. Nothing else may
   come between the amount and the method, apart from a currency word. Hashtags
   at the end are ignored.
2. **`@method` anywhere:** `120 lunch @cash`, for people who type the amount
   first.

Both match whole words and ignore letter case. These stay ordinary descriptions:

- `cash gift 500`
- `100 phone credit`

| Method | Words |
|---|---|
| Cash | `cash`, `tunai`, `現金` |
| Debit card | `debit`, `debit card`, `kartu debit`, `金融卡` |
| Credit card | `credit`, `credit card`, `cc`, `kredit`, `kartu kredit`, `信用卡`, `刷卡` |
| User's own | Its name, such as `LINE Pay` or `EasyCard`; with `@`, spaces are left out (`@linepay`) |

- The built-in words keep working after a method is renamed.
- The method word is removed from the note and is not used to pick a category.
- An unknown `@word` stays in the note, and the default is used.
- The saved card shows the method, so a mistake is easy to spot.

## Changing methods in bulk

**A few at a time.** The dashboard's existing **Select** mode gets a
"Change method" picker beside "Change category". A new payment method filter
includes "No method", so a user can filter, select all and apply.

**Many at once.** The dashboard shows one month at a time, which is too slow for
a year of history. Settings > Payment methods gets **Change past transactions**:

- **From:** "No method" (preselected) or any method
- **To:** any active method or "No method"
- **Which ones:** ledger (all, or one), dates (all, or a range), and expenses
  only (preselected), income only, or both
- It shows "This will change 842 transactions" before the user confirms.

There is no undo. Starting from "No method" can't overwrite a method the user
chose, but moving Cash to Credit card can't be separated again afterwards. The
confirmation says so in that case.

## In the app

- **Transaction form:** a method picker. Archived methods are offered only on a
  transaction that already uses one.
- **Transaction list:** the method name, in small text.
- **Dashboard:** the payment method filter. It also works on search results.
- **Analytics:** a "Spending by payment method" card for the month, including
  "No method".
- **Export:** a "Payment method" column at the end of the CSV and Excel files,
  only when the feature is on. The existing "Account" column is the running
  balance and stays as it is.

## What it should not do

- **No balances, transfers or card repayments.** This records how something was
  paid, not how much is left. Full wallets would be a separate project.
- **No splitting** one transaction across two methods.
- **No budgets per method** and no guessing the method from the shop.
- **No default per ledger** in the first version. It could help on trips (Cash in
  Japan, Credit card at home) and can be added later.

## What is stored

Migration `002_payment_methods.sql`. It only adds to the database, so the update
needs no import and no manual steps.

- `payment_methods`: `id`, `user_id` (cascade), `name`, `kind` (`cash`, `debit`,
  `credit` or `other`), `archived` and timestamps. Unique on
  (`user_id`, `lower(name)`). `kind` is what the built-in LINE words match.
- `users`: `payment_methods_enabled` (default false) and
  `default_payment_method_id` (nullable).
- `transactions` and `recurring_transactions`: `payment_method_id`, nullable,
  set to NULL if the method is deleted, with an index on `transactions`.

## API

- `GET`, `POST`, `PUT /:id` and `DELETE /:id` on `/payment-methods`.
- `PUT /auth/me/payment-methods` for the switch and the default. The first time
  on creates the three starter methods in the same database transaction.
- `payment_method_id` on transactions, recurring rules and invoice import.
  - Create: left out means the default, `null` means "No method".
  - Update: left out means no change, so an app page opened before the update
    can't clear a method by accident.
- `POST /transactions/bulk-payment-method` for selected IDs, up to 200 per call
  like the other bulk actions. The app sends larger selections in batches.
- `POST /payment-methods/reassign` for "Change past transactions", with
  `dry_run` for the count. The real run sends that count back. If it no longer
  matches, nothing changes and the user sees the new number.

Every method ID is checked to belong to the signed-in user, and the bulk
endpoints are rate limited.

## Things to watch

- **User cache:** users gain two fields, so the cache key version goes up.
- **Search:** results come from Meilisearch, so `payment_method_id` is added to
  its documents and updated after bulk changes, in batches. No rebuild is needed
  at release, because every existing transaction starts untagged.
- **Existing gap:** search results leave out hashtags today, so the tag filter
  has nothing to offer while searching. Step 5 changes the same code, so it can
  be fixed there. Old documents would need one `search:reindex` to pick up tags.
- **Large files:** `Dashboard.svelte`, `TransactionForm.svelte` and
  `bot_service.go` are already over the size guideline. New code goes in its own
  files and components.

## Work breakdown

Each step can be reviewed on its own. The switch is added in step 4, so nothing
shows before then.

1. **Storage and methods API:** migration, model, repository, service, routes,
   and tests that user A can't read or use user B's methods.
2. **Saving:** one shared rule for picking the method, used by every row in the
   table above, with tests for on, off, income and archived methods.
3. **LINE bot:** parser and saved card, with table tests for all three languages
   and for descriptions that must stay unchanged.
4. **Settings and form:** the switch, the method list and the form picker.
5. **Bulk changes:** Select mode, the filter and "Change past transactions".
6. **Reports:** the Analytics card and the export column.
7. **Text and docs:** en, zh-TW and id strings, Help, the bot's help message and
   README. `FUTURE_WORK.md` reserves migration 002 for API tokens; that moves to
   the next free number.

Work happens on `v2-dev`. Production updates itself from `master`, so `master`
is pushed only after the whole feature has been tried and approved.

## Decisions

- Optional and off by default.
- Old transactions stay untagged; users change them in bulk.
- A tag on each transaction, not wallets with balances.

## To confirm

1. **Income gets no default method.** Proposed: yes, as described above.
2. **The default is one per user**, not one per ledger. Proposed: yes, for the
   first version.
