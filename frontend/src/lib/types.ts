export type TransactionType = 1 | 2;

export const TRANSACTION_TYPE_INCOME: TransactionType = 1;
export const TRANSACTION_TYPE_EXPENSE: TransactionType = 2;

export interface AppConfig {
  liff_id: string;
}

export interface AuthUser {
  id: number;
  line_user_id: string;
  display_name: string;
  picture_url: string;
  currency_code: string;
  currency_symbol: string;
  currency_decimals: number;
  language_code: string;
  timezone: string;
}

export interface LiffAuthResponse {
  access_token: string;
  user: AuthUser;
}

export interface TransactionItem {
  id: number;
  type: TransactionType;
  category_id: number | null;
  category_name: string;
  amount: number;
  date: string;
  note: string;
  currency_symbol: string;
  currency_decimals: number;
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
  id: number;
  user_id?: number | null;
  type: TransactionType;
  name: string;
  aliases?: string[];
  created_at?: string;
  updated_at?: string;
}

export interface Language {
  id: number;
  code: string;
  name: string;
}

export interface Currency {
  id: number;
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
  language_id: number;
  currency_id: number;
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
  category_id: number;
  amount: number;
  note: string;
}

export interface UpdateTransactionPayload {
  type: TransactionType;
  date: string;
  category_id: number;
  amount: number;
  note: string;
}

export interface ExportPayload {
  email: string;
  start_date?: string;
  end_date?: string;
}
