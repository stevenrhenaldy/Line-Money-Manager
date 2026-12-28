export type TransactionType = 1 | 2;

export const TRANSACTION_TYPE_INCOME: TransactionType = 1;
export const TRANSACTION_TYPE_EXPENSE: TransactionType = 2;

export interface AppConfig {
  liff_id: string;
}

/** LINE chat menu: follow the app's theme, or always light/dark. */
export type ChatMenuTheme = 'auto' | 'light' | 'dark';

export interface AuthUser {
  id: string;
  line_user_id: string;
  display_name: string;
  picture_url: string;
  currency_code: string;
  currency_symbol: string;
  currency_decimals: number;
  language_code: string;
  timezone: string;
  carrier_code?: string;
  /** Verified address exports are sent to; empty when there is none. */
  email?: string;
  /** The ledger the app and bot read and write; its currency is currency_code. */
  active_ledger_id: string;
  /** Ledger name or currency code; empty means "show the localized default name". */
  active_ledger_name: string;
  /** LINE chat menu: follow the app's theme, or always light/dark. */
  chat_menu_theme?: ChatMenuTheme;
  /** False when the server has no place to keep photos. */
  photos_enabled?: boolean;
  /** Keep the photo of a scanned receipt with its transaction. */
  keep_receipt_photos?: boolean;
  /** False when the server does not let AI assistants connect. */
  assistants_enabled?: boolean;
}

/** An access token for an AI assistant. The token itself is never sent again. */
export interface ApiTokenItem {
  id: string;
  name: string;
  created_at: string;
  expires_at: string;
  last_used_at: string | null;
}

export interface CreatedApiToken extends ApiTokenItem {
  token: string;
}

/** What an assistant asks for when it wants to connect, in the names of the OAuth standard. */
export interface ConnectRequest {
  response_type: string;
  client_id: string;
  redirect_uri: string;
  state: string;
  code_challenge: string;
  code_challenge_method: string;
  resource: string;
}

export interface ConnectPreview {
  name: string;
  /** An app on the person's own computer, whose name cannot be checked. */
  local: boolean;
}

export interface LiffAuthResponse {
  access_token: string;
  user: AuthUser;
}

export interface TransactionItem {
  id: string;
  type: TransactionType;
  category_id: string | null;
  category_name: string;
  amount: number;
  date: string;
  note: string;
  currency_symbol: string;
  currency_decimals: number;
  tags?: string[];
  ledger_id?: string;
  /** Set in the monthly list and in search results. */
  has_photo?: boolean;
}

/** A photo kept with a transaction; the image is loaded on its own. */
export interface PhotoItem {
  id: string;
  width: number;
  height: number;
}

export interface DailyTransactionGroup {
  date: string;
  income: number;
  expense: number;
  currency_symbol: string;
  currency_decimals: number;
  items: TransactionItem[];
}

export interface MonthlySummary {
  year: number;
  month: number;
  income: number;
  expense: number;
  balance: number;
  currency_symbol: string;
  currency_decimals: number;
  tags?: string[];
}

export interface MonthlyTransactionsResponse {
  summary: MonthlySummary;
  days: DailyTransactionGroup[];
}

export interface MonthlyTrendPoint {
  year: number;
  month: number;
  income: number;
  expense: number;
  balance: number;
}

export interface MonthlyTrendsResponse {
  currency_symbol: string;
  currency_decimals: number;
  months: MonthlyTrendPoint[];
}

export type ExportFormat = 'xlsx' | 'csv' | 'pdf';

export interface SearchTransactionsResponse {
  engine: 'meilisearch' | 'postgres' | string;
  query: string;
  total: number;
  items: TransactionItem[];
}

export interface Category {
  id: string;
  user_id?: string | null;
  type: TransactionType;
  name: string;
  aliases?: string[];
  created_at?: string;
  updated_at?: string;
}

export interface Language {
  id: string;
  code: string;
  name: string;
}

export interface Currency {
  id: string;
  code: string;
  name: string;
  symbol: string;
  decimals: number;
}

export interface SettingsOptions {
  languages: Language[];
  currencies: Currency[];
  timezones: string[];
}

export interface UpdatePreferencesPayload {
  language_id: string;
  currency_id: string;
  timezone: string;
}

export interface CreateCategoryPayload {
  type: TransactionType;
  name: string;
  aliases: string[];
}

export interface CreateTransactionPayload {
  type: TransactionType;
  date: string;
  category_id: string;
  amount: number;
  note: string;
  invoice_number?: string;
  tags?: string[];
  seller_tax_id?: string;
  learn_merchant?: string;
}

export interface BulkActionResponse {
  affected: number;
}

/** What the server needs to take back one bulk category change. */
export interface RecategorizeUndo {
  type: TransactionType;
  categories: { category_id: string | null; reviewed: boolean; ids: string[] }[];
  stores: { merchant: string; previous_category_id: string | null }[];
}

export interface BulkRecategorizeResponse {
  affected: number;
  /** Null when nothing was changed. */
  undo: RecategorizeUndo | null;
}

/** Days a deleted transaction stays in Trash; TransactionTrashRetention in the backend. */
export const TRANSACTION_TRASH_DAYS = 30;

export interface TrashedTransaction extends TransactionItem {
  /** RFC3339. */
  deleted_at: string;
  /** RFC3339; when it is removed for good. */
  purge_at: string;
  /** How many IOUs of its split are in Trash with it. */
  debt_count: number;
}

export interface TransactionTrashResponse {
  items: TrashedTransaction[];
  /** Can be higher than the number of items, which is capped. */
  total: number;
}

export interface ReceiptScanResult {
  source: string;
  amount: number;
  date: string;
  note: string;
  category_id: string | null;
  category_name: string;
  invoice_number?: string;
  duplicate_of_date?: string;
  merchant?: string;
  seller_tax_id?: string;
}

export interface UpdateTransactionPayload {
  type: TransactionType;
  date: string;
  category_id: string;
  amount: number;
  note: string;
  tags?: string[];
  /** Moves the transaction to another of the user's open ledgers. */
  ledger_id?: string;
}

export interface ExportPayload {
  start_date?: string;
  end_date?: string;
  format?: ExportFormat;
  tag?: string;
}

export interface AnalyticsSummary {
  income: number;
  expense: number;
  balance: number;
  savings_rate: number | null;
  prev_income: number;
  prev_expense: number;
  prev_balance: number;
  prev_savings_rate: number | null;
  income_mom_pct: number | null;
  expense_mom_pct: number | null;
  daily_avg_expense: number;
  projected_expense: number | null;
  transaction_count: number;
}

export interface DailyAnalyticsPoint {
  date: string;
  day: number;
  weekday: number;
  income: number;
  expense: number;
  net: number;
  cumulative_balance: number;
}

export interface WeekdayStat {
  weekday: number;
  total_expense: number;
  avg_expense: number;
  day_count: number;
}

export interface CategoryBreakdownItem {
  category_id: string | null;
  category_name: string;
  amount: number;
  percentage: number;
  count: number;
}

export interface CategoryTrendItem {
  category_name: string;
  current_amount: number;
  three_month_avg: number;
  change_pct: number | null;
}

export interface AnalyticsResponse {
  year: number;
  month: number;
  days_in_month: number;
  elapsed_days: number;
  is_current_month: boolean;
  currency_symbol: string;
  currency_decimals: number;
  summary: AnalyticsSummary;
  daily_series: DailyAnalyticsPoint[];
  weekday_stats: WeekdayStat[];
  weekday_avg_expense: number;
  weekend_avg_expense: number;
  expense_categories: CategoryBreakdownItem[];
  income_categories: CategoryBreakdownItem[];
  category_trends: CategoryTrendItem[];
  top_expenses: TransactionItem[];
}

export interface BudgetStatusItem {
  id: string;
  category_id: string | null;
  category_name: string;
  limit: number;
  spent: number;
  remaining: number;
  percent: number;
  status: 'ok' | 'warning' | 'exceeded' | string;
}

export interface BudgetStatusResponse {
  year: number;
  month: number;
  currency_symbol: string;
  currency_decimals: number;
  overall: BudgetStatusItem | null;
  categories: BudgetStatusItem[];
  /** Only for the current month, and only with an overall budget. */
  safe_to_spend: SafeToSpend | null;
}

export interface SafeToSpend {
  upcoming_bills: number;
  /** Negative when the bills no longer fit in the budget. */
  amount: number;
  per_day: number;
  /** Includes today. */
  days_left: number;
}

/** One store with expenses to review; without a merchant it is a single expense. */
export interface ReviewGroup {
  merchant: string;
  note: string;
  total: number;
  last_date: string;
  ids: string[];
}

export interface ReviewResponse {
  currency_symbol: string;
  currency_decimals: number;
  other_category_id: string;
  count: number;
  groups: ReviewGroup[];
}

/** What the server needs to take back one review choice. */
export interface ReviewUndo {
  ids: string[];
  merchant: string;
  previous_category_id: string | null;
}

export interface ApplyReviewResponse {
  affected: number;
  undo: ReviewUndo;
}

export interface UpsertBudgetPayload {
  category_id: string | null;
  amount: number;
}

export type RecurringFrequency = 'weekly' | 'monthly';

export interface RecurringTransactionItem {
  id: string;
  type: TransactionType;
  category_id: string;
  category_name: string;
  amount: number;
  note: string;
  frequency: RecurringFrequency;
  day_of_week: number;
  day_of_month: number;
  next_run_date: string;
  active: boolean;
  currency_symbol?: string;
  currency_decimals?: number;
}

export interface CreateRecurringPayload {
  type: TransactionType;
  category_id: string;
  amount: number;
  note: string;
  frequency: RecurringFrequency;
  day_of_week: number;
  day_of_month: number;
}

export interface InvoiceItem {
  id: string;
  invoice_number: string;
  date: string;
  amount: number;
  note: string;
  category_name: string;
  currency_symbol?: string;
  currency_decimals?: number;
}

export interface InvoiceListResponse {
  year: number;
  start_month: number;
  end_month: number;
  currency_symbol: string;
  currency_decimals: number;
  invoices: InvoiceItem[];
}

export interface CheckLotteryPayload {
  year: number;
  start_month: number;
  special_prize: string;
  grand_prize: string;
  first_prizes: string[];
}

export interface InvoicePrizeResult {
  id: string;
  invoice_number: string;
  date: string;
  amount: number;
  note: string;
  prize_tier: string;
  prize_amount: number;
}

export interface CheckLotteryResponse {
  year: number;
  start_month: number;
  end_month: number;
  total_checked: number;
  total_prize: number;
  winners: InvoicePrizeResult[];
  results: InvoicePrizeResult[];
}

export interface InvoiceDrawDTO {
  year: number;
  start_month: number;
  end_month: number;
  special_prize: string;
  grand_prize: string;
  first_prizes: string[];
  published_at?: string | null;
}

export interface InvoiceDrawResponse {
  draw: InvoiceDrawDTO | null;
}

export interface ImportInvoicesResponse {
  imported: number;
  skipped_duplicates: number;
  skipped_invalid: number;
  total_rows: number;
}

export interface MerchantRuleItem {
  id: string;
  merchant_key: string;
  display_pattern: string;
  category_id: string;
  category_name: string;
  hit_count: number;
  updated_at: string;
}

export interface UpsertMerchantRulePayload {
  pattern: string;
  category_id: string;
}

export type DebtDirection = 'lent' | 'borrowed';
export type DebtStatus = 'open' | 'partial' | 'settled';

export interface DebtPaymentItem {
  id: string;
  amount: number;
  date: string;
  note: string;
  /** The payment was also recorded as an expense. */
  counted_as_expense: boolean;
}

export interface UndoDebtPaymentResponse {
  debt: DebtItem;
  /** The expense recorded with the payment moved to Trash. */
  expense_trashed: boolean;
}

export interface DebtItem {
  id: string;
  direction: DebtDirection;
  counterparty: string;
  amount: number;
  paid_amount: number;
  remaining: number;
  date: string;
  due_date?: string;
  note: string;
  status: DebtStatus;
  payments: DebtPaymentItem[];
  /** The expense this IOU was split from, if any. */
  transaction_id: string | null;
}

export interface DebtPersonSummary {
  counterparty: string;
  lent_open: number;
  borrowed_open: number;
  net: number;
  open_count: number;
}

export interface DebtListResponse {
  currency_symbol: string;
  currency_decimals: number;
  total_owed_to_you: number;
  total_you_owe: number;
  net_balance: number;
  open_count: number;
  people: DebtPersonSummary[];
  debts: DebtItem[];
}

export interface CreateDebtPayload {
  direction: DebtDirection;
  counterparty: string;
  amount: number;
  date?: string;
  due_date?: string;
  note?: string;
}

/** PUT /debts/:id replaces the same fields that are set on create. */
export type UpdateDebtPayload = CreateDebtPayload;

export interface SplitPerson {
  name: string;
  /** Left out for an equal share of what the set amounts leave. */
  amount?: number;
}

/** A bill the user paid. The user shares what is left equally with the people without an amount. */
export interface SplitBillPayload {
  total: number;
  people: SplitPerson[];
  category_id?: string;
  date?: string;
  note?: string;
}

export interface SplitBillResponse {
  /** The expense with the user's own share; it also identifies the split for Undo. */
  transaction_id: string;
  total: number;
  your_share: number;
  debts: DebtItem[];
}

export interface RecordDebtPaymentPayload {
  amount?: number;
  settle_all?: boolean;
  date?: string;
  note?: string;
}

/** A separate book with its own currency. Amounts are never converted between ledgers. */
export interface LedgerItem {
  id: string;
  name: string;
  /** name, or the currency code when name is empty. */
  display_name: string;
  currency_id: string | null;
  currency_code: string;
  currency_symbol: string;
  currency_decimals: number;
  archived: boolean;
  /** The ledger the web app shows and saves to. */
  active: boolean;
  /** The ledger LINE chat saves to. */
  line_default: boolean;
  /** Amounts are shown in whole units; currency_decimals is then 0. */
  hide_cents: boolean;
}

export interface LedgerListResponse {
  ledgers: LedgerItem[];
}

export interface CreateLedgerPayload {
  name: string;
  currency_id: string;
  hide_cents: boolean;
}

export interface UpdateLedgerPayload {
  name: string;
  currency_id: string;
  archived: boolean;
  hide_cents: boolean;
}

/** A note: free text with tags, kept in Notes, Archive or Trash. */
export interface Note {
  /** UUID, random, so the number of notes is not exposed. */
  id: string;
  body: string;
  tags: string[];
  pinned: boolean;
  /** RFC3339; set when the note is archived. */
  archived_at: string | null;
  /** RFC3339; set while the note is in Trash. */
  deleted_at: string | null;
  /** deleted_at + 7 days while in Trash; null otherwise. */
  purge_at: string | null;
  source: 'chat' | 'web';
  created_at: string;
  updated_at: string;
}

/** The three places a note can be: Notes (active), Archive and Trash. */
export type NoteView = 'active' | 'archived' | 'trash';

export interface NoteListResponse {
  notes: Note[];
  next_cursor: string | null;
}

export interface CreateNotePayload {
  body: string;
  tags?: string[];
}

export interface UpdateNotePayload {
  body?: string;
  tags?: string[];
  pinned?: boolean;
}
