import type {
  ApiTokenItem,
  ConnectPreview,
  ConnectRequest,
  CreatedApiToken,
  AnalyticsResponse,
  AppConfig,
  AuthUser,
  BudgetStatusResponse,
  ChatMenuTheme,
  ApplyReviewResponse,
  BulkActionResponse,
  BulkRecategorizeResponse,
  Category,
  CheckLotteryPayload,
  CheckLotteryResponse,
  CreateCategoryPayload,
  CreateDebtPayload,
  CreateLedgerPayload,
  CreateRecurringPayload,
  CreateTransactionPayload,
  DebtItem,
  DebtListResponse,
  ExportFormat,
  ExportPayload,
  ImportInvoicesResponse,
  InvoiceDrawResponse,
  InvoiceListResponse,
  LedgerItem,
  LedgerListResponse,
  LiffAuthResponse,
  MerchantRuleItem,
  MonthlyTransactionsResponse,
  MonthlyTrendsResponse,
  PhotoItem,
  CreateNotePayload,
  Note,
  NoteListResponse,
  NoteView,
  UpdateNotePayload,
  ReceiptScanResult,
  ReviewResponse,
  ReviewUndo,
  RecategorizeUndo,
  RecordDebtPaymentPayload,
  SplitBillPayload,
  SplitBillResponse,
  SplitPerson,
  UndoDebtPaymentResponse,
  UpdateDebtPayload,
  UpdateLedgerPayload,
  RecurringTransactionItem,
  SearchTransactionsResponse,
  SettingsOptions,
  TransactionItem,
  TransactionTrashResponse,
  TransactionType,
  UpdatePreferencesPayload,
  UpdateTransactionPayload,
  UpsertBudgetPayload,
  UpsertMerchantRulePayload,
} from './types';
import { forgetPageData } from './pageData';

const TOKEN_STORAGE_KEY = 'lmm_access_token';

let memoryToken: string | null = null;

export class ApiError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

export function getAuthToken(): string | null {
  if (memoryToken) {
    return memoryToken;
  }
  try {
    const stored = sessionStorage.getItem(TOKEN_STORAGE_KEY);
    if (stored) {
      memoryToken = stored;
      return stored;
    }
  } catch {
    // sessionStorage may be unavailable in restricted contexts
  }
  return null;
}

export function setAuthToken(token: string): void {
  memoryToken = token;
  try {
    sessionStorage.setItem(TOKEN_STORAGE_KEY, token);
  } catch {
    // Ignore storage write errors
  }
}

export function clearAuthToken(): void {
  memoryToken = null;
  forgetPageData();
  try {
    sessionStorage.removeItem(TOKEN_STORAGE_KEY);
  } catch {
    // Ignore storage removal errors
  }
}

interface ErrorResponseBody {
  error?: string;
  message?: string;
  detail?: string;
}

async function parseErrorMessage(response: Response): Promise<string> {
  const fallback = response.statusText || `Request failed with status ${response.status}`;
  try {
    const text = await response.text();
    if (!text) {
      return fallback;
    }
    const parsed = JSON.parse(text) as ErrorResponseBody;
    return parsed.error || parsed.message || parsed.detail || fallback;
  } catch {
    return fallback;
  }
}

let renewal: Promise<AuthUser | null> | null = null;

/**
 * Signs in again with the browser's session cookie. Returns null when there is no session, so
 * the user has to log in with LINE. Calls at the same time share one request.
 */
export function resumeSession(): Promise<AuthUser | null> {
  renewal ??= requestSession().finally(() => {
    renewal = null;
  });
  return renewal;
}

async function requestSession(): Promise<AuthUser | null> {
  const response = await fetch('/api/v1/auth/session', { method: 'POST' });
  if (response.status === 401) {
    return null;
  }
  if (!response.ok) {
    throw new ApiError(response.status, await parseErrorMessage(response));
  }
  const data = (await response.json()) as LiffAuthResponse;
  setAuthToken(data.access_token);
  return data.user;
}

async function fetchWithToken(path: string, init: RequestInit, token: string | null): Promise<Response> {
  const headers = new Headers(init.headers);
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }
  try {
    return await fetch(path, { ...init, headers });
  } finally {
    // Also after a failure: the server may have saved the change before the connection broke.
    if ((init.method ?? 'GET') !== 'GET') {
      forgetPageData();
    }
  }
}

/**
 * Sends a request as the signed-in user. When the access token has expired, it gets a new one
 * and sends the request again, which is safe because the server did nothing with the first one.
 */
async function authorizedFetch(path: string, init: RequestInit = {}): Promise<Response> {
  const token = getAuthToken();
  const response = await fetchWithToken(path, init, token);
  if (response.status !== 401 || !token) {
    return response;
  }

  // Another request may have renewed the token already.
  if (getAuthToken() === token && !(await resumeSession())) {
    clearAuthToken();
    return response;
  }
  const renewed = getAuthToken();
  if (!renewed) {
    return response;
  }
  const retried = await fetchWithToken(path, init, renewed);
  if (retried.status === 401 && getAuthToken() === renewed) {
    clearAuthToken();
  }
  return retried;
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body !== undefined && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const response = await authorizedFetch(path, { ...init, headers });

  if (!response.ok) {
    const message = await parseErrorMessage(response);
    throw new ApiError(response.status, message);
  }

  if (response.status === 204) {
    return undefined as T;
  }

  const text = await response.text();
  if (!text) {
    return undefined as T;
  }
  return JSON.parse(text) as T;
}

export function getConfig(): Promise<AppConfig> {
  return request<AppConfig>('/api/v1/config');
}

export async function loginWithLiff(idToken: string): Promise<LiffAuthResponse> {
  const data = await request<LiffAuthResponse>('/api/v1/auth/liff', {
    method: 'POST',
    body: JSON.stringify({ id_token: idToken }),
  });
  setAuthToken(data.access_token);
  return data;
}

export function getMe(): Promise<AuthUser> {
  return request<AuthUser>('/api/v1/auth/me');
}

/**
 * The user this browser is still signed in as, or null when a LINE login is needed. Other
 * problems, such as no connection, are thrown: they must not sign the user out.
 */
export async function restoreUser(): Promise<AuthUser | null> {
  if (!getAuthToken()) {
    return resumeSession();
  }
  try {
    return await getMe();
  } catch (err) {
    if (err instanceof ApiError && (err.status === 401 || err.status === 404)) {
      clearAuthToken();
      return null;
    }
    throw err;
  }
}

/** Ends the session on the server too, so the next visit does not sign in by itself. */
export async function logout(): Promise<void> {
  await request<void>('/api/v1/auth/logout', { method: 'POST' });
  clearAuthToken();
}

export function getSettingsOptions(): Promise<SettingsOptions> {
  return request<SettingsOptions>('/api/v1/settings/options');
}

export function updatePreferences(payload: UpdatePreferencesPayload): Promise<AuthUser> {
  return request<AuthUser>('/api/v1/auth/me', {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function updateCarrierCode(carrierCode: string): Promise<AuthUser> {
  return request<AuthUser>('/api/v1/auth/me/carrier-code', {
    method: 'PUT',
    body: JSON.stringify({ carrier_code: carrierCode }),
  });
}

export function updateChatMenu(body: {
  preference?: ChatMenuTheme;
  app_theme?: 'light' | 'dark';
}): Promise<AuthUser> {
  return request<AuthUser>('/api/v1/auth/me/chat-menu', {
    method: 'PUT',
    body: JSON.stringify(body),
  });
}

export function updateReceiptPhotos(keep: boolean): Promise<AuthUser> {
  return request<AuthUser>('/api/v1/auth/me/receipt-photos', {
    method: 'PUT',
    body: JSON.stringify({ keep }),
  });
}

export async function deleteMyAccount(): Promise<void> {
  await request<{ status: string }>('/api/v1/auth/me', {
    method: 'DELETE',
  });
  clearAuthToken();
}

export function getMonthlyTransactions(
  year: number,
  month: number,
): Promise<MonthlyTransactionsResponse> {
  const params = new URLSearchParams({
    year: String(year),
    month: String(month),
  });
  return request<MonthlyTransactionsResponse>(`/api/v1/transactions?${params.toString()}`);
}

export function getTransactionTrends(months = 6): Promise<MonthlyTrendsResponse> {
  return request<MonthlyTrendsResponse>(`/api/v1/transactions/trends?months=${months}`);
}

export function getTransactionAnalytics(
  year?: number,
  month?: number,
): Promise<AnalyticsResponse> {
  const params = new URLSearchParams();
  if (year !== undefined) {
    params.set('year', String(year));
  }
  if (month !== undefined) {
    params.set('month', String(month));
  }
  const query = params.toString();
  const path = query ? `/api/v1/transactions/analytics?${query}` : '/api/v1/transactions/analytics';
  return request<AnalyticsResponse>(path);
}

export function searchTransactions(
  q: string,
  type?: TransactionType,
  categoryId?: string,
): Promise<SearchTransactionsResponse> {
  const params = new URLSearchParams({ q });
  if (type !== undefined) {
    params.set('type', String(type));
  }
  if (categoryId !== undefined) {
    params.set('category_id', String(categoryId));
  }
  return request<SearchTransactionsResponse>(`/api/v1/transactions/search?${params.toString()}`);
}

export function getTransaction(id: string): Promise<TransactionItem> {
  return request<TransactionItem>(`/api/v1/transactions/${id}`);
}

export function createTransaction(payload: CreateTransactionPayload): Promise<TransactionItem> {
  return request<TransactionItem>('/api/v1/transactions', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function updateTransaction(
  id: string,
  payload: UpdateTransactionPayload,
): Promise<void> {
  return request<void>(`/api/v1/transactions/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function bulkRecategorizeTransactions(
  ids: string[],
  categoryId: string,
): Promise<BulkRecategorizeResponse> {
  return request<BulkRecategorizeResponse>('/api/v1/transactions/bulk-recategorize', {
    method: 'POST',
    body: JSON.stringify({ ids, category_id: categoryId }),
  });
}

export function undoRecategorize(undo: RecategorizeUndo): Promise<BulkActionResponse> {
  return request<BulkActionResponse>('/api/v1/transactions/bulk-recategorize/undo', {
    method: 'POST',
    body: JSON.stringify(undo),
  });
}

/** Deleted transactions of the active ledger, newest first. */
export function getTransactionTrash(): Promise<TransactionTrashResponse> {
  return request<TransactionTrashResponse>('/api/v1/transactions/trash');
}

export function restoreTransactions(ids: string[]): Promise<BulkActionResponse> {
  return request<BulkActionResponse>('/api/v1/transactions/trash/restore', {
    method: 'POST',
    body: JSON.stringify({ ids }),
  });
}

/** Removes a transaction in Trash for good. */
export function deleteTransactionForever(id: string): Promise<void> {
  return request<void>(`/api/v1/transactions/trash/${id}`, { method: 'DELETE' });
}

/** Removes everything in the Trash of the active ledger for good. */
export function emptyTransactionTrash(): Promise<BulkActionResponse> {
  return request<BulkActionResponse>('/api/v1/transactions/trash', { method: 'DELETE' });
}

/** Expenses of the active ledger that the app could not categorize, grouped by store. */
export function getReview(): Promise<ReviewResponse> {
  return request<ReviewResponse>('/api/v1/transactions/review');
}

/** Files the expenses of one store under a category, and remembers it for that store. */
export function applyReview(ids: string[], categoryId: string): Promise<ApplyReviewResponse> {
  return request<ApplyReviewResponse>('/api/v1/transactions/review', {
    method: 'POST',
    body: JSON.stringify({ ids, category_id: categoryId }),
  });
}

export function undoReview(undo: ReviewUndo): Promise<BulkActionResponse> {
  return request<BulkActionResponse>('/api/v1/transactions/review/undo', {
    method: 'POST',
    body: JSON.stringify(undo),
  });
}

/** Moves transactions to Trash, and with them the chosen IOUs that were split from them. */
export function bulkDeleteTransactions(ids: string[], debtIds: string[] = []): Promise<BulkActionResponse> {
  return request<BulkActionResponse>('/api/v1/transactions/bulk-delete', {
    method: 'POST',
    body: JSON.stringify({ ids, debt_ids: debtIds }),
  });
}

export async function getCategories(type?: TransactionType): Promise<Category[]> {
  const query = type !== undefined ? `?type=${type}` : '';
  const data = await request<Category[] | { categories: Category[] }>(`/api/v1/categories${query}`);
  return Array.isArray(data) ? data : (data.categories ?? []);
}

export function createCategory(payload: CreateCategoryPayload): Promise<Category> {
  return request<Category>('/api/v1/categories', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function deleteCategory(id: string): Promise<void> {
  return request<void>(`/api/v1/categories/${id}`, {
    method: 'DELETE',
  });
}

/** Emails a link and a code to the address; either one verifies it. */
export function requestEmailVerification(email: string): Promise<void> {
  return request<void>('/api/v1/auth/me/email', {
    method: 'POST',
    body: JSON.stringify({ email }),
  });
}

export function verifyEmailCode(code: string): Promise<AuthUser> {
  return request<AuthUser>('/api/v1/auth/me/email/verify', {
    method: 'POST',
    body: JSON.stringify({ code }),
  });
}

/** Confirms the link from the email. Works without being signed in. */
export function confirmEmailLink(token: string): Promise<void> {
  return request<void>('/api/v1/auth/email/confirm', {
    method: 'POST',
    body: JSON.stringify({ token }),
  });
}

export function removeEmail(): Promise<AuthUser> {
  return request<AuthUser>('/api/v1/auth/me/email', { method: 'DELETE' });
}

export function exportTransactions(payload: ExportPayload): Promise<{ message?: string }> {
  return request<{ message?: string }>('/api/v1/export', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

function parseFilenameFromDisposition(
  disposition: string | null,
  fallbackFilename = 'transactions.xlsx',
): string {
  if (!disposition) {
    return fallbackFilename;
  }
  const utf8Match = /filename\*=UTF-8''([^;\s]+)/i.exec(disposition);
  if (utf8Match?.[1]) {
    try {
      return decodeURIComponent(utf8Match[1]);
    } catch {
      return utf8Match[1];
    }
  }
  const match = /filename="?([^";]+)"?/i.exec(disposition);
  if (match?.[1]) {
    return match[1].trim();
  }
  return fallbackFilename;
}

export async function downloadExport(
  startDate?: string,
  endDate?: string,
  format: ExportFormat = 'xlsx',
  tag?: string,
): Promise<void> {
  const params = new URLSearchParams();
  params.set('format', format);
  if (startDate) {
    params.set('start_date', startDate);
  }
  if (endDate) {
    params.set('end_date', endDate);
  }
  if (tag) {
    params.set('tag', tag);
  }
  const query = params.toString();
  const url = `/api/v1/export/download?${query}`;

  const response = await authorizedFetch(url);

  if (!response.ok) {
    const message = await parseErrorMessage(response);
    throw new ApiError(response.status, message);
  }

  const blob = await response.blob();
  const objectUrl = URL.createObjectURL(blob);
  try {
    const link = document.createElement('a');
    link.href = objectUrl;
    link.download = parseFilenameFromDisposition(
      response.headers.get('Content-Disposition'),
      `transactions.${format}`,
    );
    link.style.display = 'none';
    document.body.appendChild(link);
    link.click();
    link.remove();
  } finally {
    URL.revokeObjectURL(objectUrl);
  }
}

export function getBudgets(year?: number, month?: number): Promise<BudgetStatusResponse> {
  const params = new URLSearchParams();
  if (year !== undefined) {
    params.set('year', String(year));
  }
  if (month !== undefined) {
    params.set('month', String(month));
  }
  const query = params.toString();
  const path = query ? `/api/v1/budgets?${query}` : '/api/v1/budgets';
  return request<BudgetStatusResponse>(path);
}

export function upsertBudget(payload: UpsertBudgetPayload): Promise<void> {
  return request<void>('/api/v1/budgets', {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function deleteBudget(id: string): Promise<void> {
  return request<void>(`/api/v1/budgets/${id}`, {
    method: 'DELETE',
  });
}

export function getRecurringTransactions(): Promise<RecurringTransactionItem[]> {
  return request<RecurringTransactionItem[]>('/api/v1/recurring');
}

export function createRecurringTransaction(
  payload: CreateRecurringPayload,
): Promise<RecurringTransactionItem> {
  return request<RecurringTransactionItem>('/api/v1/recurring', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function toggleRecurringTransaction(id: string, active: boolean): Promise<void> {
  return request<void>(`/api/v1/recurring/${id}`, {
    method: 'PATCH',
    body: JSON.stringify({ active }),
  });
}

export function deleteRecurringTransaction(id: string): Promise<void> {
  return request<void>(`/api/v1/recurring/${id}`, {
    method: 'DELETE',
  });
}

export function getInvoices(year?: number, startMonth?: number): Promise<InvoiceListResponse> {
  const params = new URLSearchParams();
  if (year !== undefined) {
    params.set('year', String(year));
  }
  if (startMonth !== undefined) {
    params.set('start_month', String(startMonth));
  }
  const query = params.toString();
  const path = query ? `/api/v1/invoices?${query}` : '/api/v1/invoices';
  return request<InvoiceListResponse>(path);
}

export function getInvoiceDraw(year?: number, startMonth?: number): Promise<InvoiceDrawResponse> {
  const params = new URLSearchParams();
  if (year !== undefined) {
    params.set('year', String(year));
  }
  if (startMonth !== undefined) {
    params.set('start_month', String(startMonth));
  }
  const query = params.toString();
  const path = query ? `/api/v1/invoices/draws?${query}` : '/api/v1/invoices/draws';
  return request<InvoiceDrawResponse>(path);
}

export function checkInvoiceLottery(
  payload: CheckLotteryPayload,
): Promise<CheckLotteryResponse> {
  return request<CheckLotteryResponse>('/api/v1/invoices/check', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

async function uploadMultipart<T>(path: string, file: File): Promise<T> {
  const formData = new FormData();
  formData.append('file', file);

  const response = await authorizedFetch(path, { method: 'POST', body: formData });

  if (!response.ok) {
    const message = await parseErrorMessage(response);
    throw new ApiError(response.status, message);
  }

  return (await response.json()) as T;
}

export function importInvoicesCSV(file: File): Promise<ImportInvoicesResponse> {
  return uploadMultipart<ImportInvoicesResponse>('/api/v1/invoices/import-csv', file);
}

export function scanReceipt(file: File): Promise<ReceiptScanResult> {
  return uploadMultipart<ReceiptScanResult>('/api/v1/transactions/scan-receipt', file);
}

export async function getPhotos(transactionId: string): Promise<PhotoItem[]> {
  const data = await request<{ photos: PhotoItem[] }>(`/api/v1/transactions/${transactionId}/photos`);
  return data.photos;
}

export function addPhoto(transactionId: string, file: File): Promise<PhotoItem> {
  return uploadMultipart<PhotoItem>(`/api/v1/transactions/${transactionId}/photos`, file);
}

export function deletePhoto(id: string): Promise<void> {
  return request<void>(`/api/v1/photos/${id}`, { method: 'DELETE' });
}

/** Loads the image itself. An <img> cannot send the sign-in token, so its address is no use there. */
export async function getPhotoImage(id: string): Promise<Blob> {
  const response = await authorizedFetch(`/api/v1/photos/${id}`);
  if (!response.ok) {
    throw new ApiError(response.status, await parseErrorMessage(response));
  }
  return response.blob();
}

export function getApiTokens(): Promise<ApiTokenItem[]> {
  return request<ApiTokenItem[]>('/api/v1/tokens');
}

export function createApiToken(name: string, expiresInDays: number): Promise<CreatedApiToken> {
  return request<CreatedApiToken>('/api/v1/tokens', {
    method: 'POST',
    body: JSON.stringify({ name, expires_in_days: expiresInDays }),
  });
}

export function revokeApiToken(id: string): Promise<void> {
  return request<void>(`/api/v1/tokens/${id}`, { method: 'DELETE' });
}

/** Checks an assistant's request to connect and says who is asking. */
export function previewConnect(connect: ConnectRequest): Promise<ConnectPreview> {
  return request<ConnectPreview>('/api/v1/oauth/preview', { method: 'POST', body: JSON.stringify(connect) });
}

/** Returns the address that takes the person back to the assistant with the answer. */
export function decideConnect(connect: ConnectRequest, allow: boolean): Promise<{ redirect_url: string }> {
  return request<{ redirect_url: string }>('/api/v1/oauth/decision', {
    method: 'POST',
    body: JSON.stringify({ ...connect, allow }),
  });
}

export function getMerchantRules(): Promise<MerchantRuleItem[]> {
  return request<MerchantRuleItem[]>('/api/v1/merchant-rules');
}

export function upsertMerchantRule(
  payload: UpsertMerchantRulePayload,
): Promise<MerchantRuleItem> {
  return request<MerchantRuleItem>('/api/v1/merchant-rules', {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function deleteMerchantRule(id: string): Promise<void> {
  return request<void>(`/api/v1/merchant-rules/${id}`, {
    method: 'DELETE',
  });
}

export function getDebts(status?: 'open' | 'settled' | 'all'): Promise<DebtListResponse> {
  const query = status ? `?status=${status}` : '';
  return request<DebtListResponse>(`/api/v1/debts${query}`);
}

export function createDebt(payload: CreateDebtPayload): Promise<DebtItem> {
  return request<DebtItem>('/api/v1/debts', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function splitBill(payload: SplitBillPayload): Promise<SplitBillResponse> {
  return request<SplitBillResponse>('/api/v1/debts/split', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

/** Deletes the expense and the IOUs of a split. Refused once someone has paid. */
export async function undoSplit(transactionId: string): Promise<void> {
  await request<unknown>(`/api/v1/debts/split/${transactionId}`, { method: 'DELETE' });
}

/** Splits a saved expense: it keeps the user's share, and everyone else gets an IOU. */
export function splitTransaction(id: string, people: SplitPerson[]): Promise<SplitBillResponse> {
  return request<SplitBillResponse>(`/api/v1/transactions/${id}/split`, {
    method: 'POST',
    body: JSON.stringify({ people }),
  });
}

/** Takes a split back but keeps the expense, with its full amount. Refused once someone has paid. */
export async function mergeTransaction(id: string): Promise<void> {
  await request<unknown>(`/api/v1/transactions/${id}/split`, { method: 'DELETE' });
}

/** The IOUs that were split from these transactions. */
export async function getSplitDebts(transactionIds: string[]): Promise<DebtItem[]> {
  const res = await request<{ debts: DebtItem[] }>('/api/v1/debts/split/lookup', {
    method: 'POST',
    body: JSON.stringify({ transaction_ids: transactionIds }),
  });
  return res.debts;
}

export function getDebt(id: string): Promise<DebtItem> {
  return request<DebtItem>(`/api/v1/debts/${id}`);
}

export function updateDebt(id: string, payload: UpdateDebtPayload): Promise<DebtItem> {
  return request<DebtItem>(`/api/v1/debts/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function recordDebtPayment(
  id: string,
  payload: RecordDebtPaymentPayload,
): Promise<DebtItem> {
  return request<DebtItem>(`/api/v1/debts/${id}/payments`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

/** Takes back one payment, which reopens a settled IOU. */
export function undoDebtPayment(id: string, paymentId: string): Promise<UndoDebtPaymentResponse> {
  return request<UndoDebtPaymentResponse>(`/api/v1/debts/${id}/payments/${paymentId}`, {
    method: 'DELETE',
  });
}

export function writeOffDebt(id: string): Promise<DebtItem> {
  return request<DebtItem>(`/api/v1/debts/${id}/write-off`, {
    method: 'POST',
  });
}

export function deleteDebt(id: string): Promise<void> {
  return request<void>(`/api/v1/debts/${id}`, {
    method: 'DELETE',
  });
}

export function getLedgers(): Promise<LedgerListResponse> {
  return request<LedgerListResponse>('/api/v1/ledgers');
}

export function createLedger(payload: CreateLedgerPayload): Promise<LedgerItem> {
  return request<LedgerItem>('/api/v1/ledgers', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function updateLedger(id: string, payload: UpdateLedgerPayload): Promise<LedgerItem> {
  return request<LedgerItem>(`/api/v1/ledgers/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

/** Makes a ledger the active one for both the app and the LINE bot. */
export function activateLedger(id: string): Promise<LedgerItem> {
  return request<LedgerItem>(`/api/v1/ledgers/${id}/activate`, {
    method: 'POST',
  });
}

/** Makes a ledger the one LINE chat saves to; the ledger the app shows is unchanged. */
export function setLineLedger(id: string): Promise<LedgerItem> {
  return request<LedgerItem>(`/api/v1/ledgers/${id}/line-default`, {
    method: 'POST',
  });
}

export interface NoteListParams {
  view?: NoteView;
  q?: string;
  tag?: string;
  cursor?: string | null;
  limit?: number;
}

export function getNotes(params: NoteListParams = {}): Promise<NoteListResponse> {
  const query = new URLSearchParams();
  if (params.view) {
    query.set('view', params.view);
  }
  if (params.q) {
    query.set('q', params.q);
  }
  if (params.tag) {
    query.set('tag', params.tag);
  }
  if (params.cursor) {
    query.set('cursor', params.cursor);
  }
  if (params.limit !== undefined) {
    query.set('limit', String(params.limit));
  }
  const suffix = query.toString();
  return request<NoteListResponse>(suffix ? `/api/v1/notes?${suffix}` : '/api/v1/notes');
}

/** One note in any state, including Trash. */
export function getNote(id: string): Promise<Note> {
  return request<Note>(`/api/v1/notes/${id}`);
}

export function createNote(payload: CreateNotePayload): Promise<Note> {
  return request<Note>('/api/v1/notes', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function updateNote(id: string, payload: UpdateNotePayload): Promise<Note> {
  return request<Note>(`/api/v1/notes/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function archiveNote(id: string): Promise<Note> {
  return request<Note>(`/api/v1/notes/${id}/archive`, { method: 'POST' });
}

export function unarchiveNote(id: string): Promise<Note> {
  return request<Note>(`/api/v1/notes/${id}/unarchive`, { method: 'POST' });
}

/** Moves a note to Trash. */
export function deleteNote(id: string): Promise<void> {
  return request<void>(`/api/v1/notes/${id}`, { method: 'DELETE' });
}

export function restoreNote(id: string): Promise<Note> {
  return request<Note>(`/api/v1/notes/${id}/restore`, { method: 'POST' });
}

/** Removes a note in Trash for good. */
export function deleteNotePermanently(id: string): Promise<void> {
  return request<void>(`/api/v1/notes/${id}/permanent`, { method: 'DELETE' });
}

/** Removes every note in Trash for good. */
export function emptyNoteTrash(): Promise<{ deleted: number }> {
  return request<{ deleted: number }>('/api/v1/notes/trash', { method: 'DELETE' });
}
