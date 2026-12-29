<script lang="ts">
  import ListSkeleton from './ListSkeleton.svelte';
  import PlusIcon from './PlusIcon.svelte';
  import { categoryColor } from '../lib/chartColors';
  import { untrack } from 'svelte';
  import { slide } from 'svelte/transition';
  import {
    ApiError,
    bulkRecategorizeTransactions,
    getBudgets,
    getCategories,
    getMonthlyTransactions,
    getReview,
    searchTransactions,
  } from '../lib/api';
  import {
    formatMonthYear,
    formatNumber,
    todayISO,
  } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { isInLiffClient, sendTextToChat } from '../lib/liff.svelte';
  import { motionMs } from '../lib/motion';
  import { PageData } from '../lib/pageData';
  import { toasts } from '../lib/toast.svelte';
  import { toastRecategorized } from '../lib/transactionUndo';
  import {
    TRANSACTION_TYPE_EXPENSE,
    TRANSACTION_TYPE_INCOME,
    type AuthUser,
    type BudgetStatusResponse,
    type Category,
    type DailyTransactionGroup,
    type MonthlyTransactionsResponse,
    type SearchTransactionsResponse,
    type TransactionItem,
    type TransactionType,
  } from '../lib/types';
  import { fitText } from '../lib/fitText';
  import BudgetStatusCard from './BudgetStatusCard.svelte';
  import CarrierBarcodeCard from './CarrierBarcodeCard.svelte';
  import BulkActionBar from './dashboard/BulkActionBar.svelte';
  import DeleteTransactions from './split/DeleteTransactions.svelte';
  import DashboardFilterBar from './dashboard/DashboardFilterBar.svelte';
  import ReviewBanner from './dashboard/ReviewBanner.svelte';
  import MonthNav from './MonthNav.svelte';
  import TransactionDayList from './dashboard/TransactionDayList.svelte';
  import SafeToSpendCard from './SafeToSpendCard.svelte';
  import SpendingBreakdown from './SpendingBreakdown.svelte';

  const UNCATEGORIZED_FILTER_KEY = '__uncategorized__';
  const HIDE_AMOUNTS_STORAGE_KEY = 'lmm_hide_amounts';

  interface DashboardMonth {
    transactions: MonthlyTransactionsResponse;
    budgets: BudgetStatusResponse | null;
    reviewCount: number;
  }
  const dashboardMonths = new PageData<DashboardMonth>('dashboard');

  function readInitialHideAmounts(): boolean {
    try {
      return localStorage.getItem(HIDE_AMOUNTS_STORAGE_KEY) === 'true';
    } catch {
      return false;
    }
  }

  interface Props {
    user: AuthUser;
    onUserUpdated: (user: AuthUser) => void;
    onUnauthorized: () => void;
  }

  let { user, onUserUpdated, onUnauthorized }: Props = $props();

  const [initYear, initMonth] = untrack(() => todayISO(user.timezone))
    .split('-')
    .map(Number);
  const fallbackNow = new Date();
  let year = $state(initYear || fallbackNow.getFullYear());
  let month = $state(initMonth || fallbackNow.getMonth() + 1);
  let loading = $state(true);
  let errorMessage = $state('');
  let data = $state<MonthlyTransactionsResponse | null>(null);
  let budgetsData = $state<BudgetStatusResponse | null>(null);
  let reviewCount = $state(0);

  let searchQuery = $state('');
  let filterType = $state<'all' | 'expense' | 'income'>('all');
  let filterCategory = $state('');
  let filterTag = $state('');
  let searchLoading = $state(false);
  let searchError = $state('');
  let searchResult = $state<SearchTransactionsResponse | null>(null);
  let selectMode = $state(false);
  let selectedIds = $state<string[]>([]);
  let bulkBusy = $state(false);
  let allCategories = $state<Category[]>([]);
  let liffActionBusy = $state(false);
  let liffFeedback = $state<{ type: 'success' | 'danger'; message: string } | null>(null);
  let hideAmounts = $state<boolean>(readInitialHideAmounts());
  let showCarrierWidget = $state(false);

  function toggleHideAmounts(): void {
    hideAmounts = !hideAmounts;
    try {
      localStorage.setItem(HIDE_AMOUNTS_STORAGE_KEY, String(hideAmounts));
    } catch {
      // Ignore storage errors when localStorage is unavailable
    }
  }

  const lang = $derived(user.language_code);
  const isCurrentMonth = $derived(
    todayISO(user.timezone).startsWith(`${year}-${String(month).padStart(2, '0')}`),
  );
  const monthLabel = $derived(formatMonthYear(year, month, lang));

  /** Formats a summary amount, or dots while amounts are hidden. */
  function summaryAmount(value: number): string {
    if (hideAmounts) {
      return '••••••';
    }
    return `${value < 0 ? '-' : ''}${currencySymbol}${formatNumber(Math.abs(value), decimals)}`;
  }

  const incomeText = $derived(summaryAmount(data?.summary.income ?? 0));
  const expenseText = $derived(summaryAmount(data?.summary.expense ?? 0));
  const balanceText = $derived(summaryAmount(data?.summary.balance ?? 0));
  const currencySymbol = $derived(
    data?.summary.currency_symbol || user.currency_symbol || '$',
  );
  const decimals = $derived(
    data?.summary.currency_decimals ?? user.currency_decimals ?? 0,
  );

  const categoryBreakdown = $derived.by(() => {
    if (!data || data.summary.expense <= 0) {
      return [];
    }
    const totals = new Map<string, number>();
    for (const day of data.days) {
      for (const item of day.items) {
        if (item.type === TRANSACTION_TYPE_EXPENSE) {
          const key = item.category_name || '';
          totals.set(key, (totals.get(key) ?? 0) + item.amount);
        }
      }
    }
    const sorted = Array.from(totals.entries())
      .map(([name, amount]) => ({ name, amount }))
      .sort((a, b) => b.amount - a.amount);
    const totalExpense = sorted.reduce((sum, entry) => sum + entry.amount, 0) || data.summary.expense;

    return sorted.map((entry, idx) => ({
      name: entry.name,
      label: translateCategory(lang, entry.name),
      amount: entry.amount,
      percentage: totalExpense > 0 ? (entry.amount / totalExpense) * 100 : 0,
      color: categoryColor(idx),
    }));
  });

  const distinctCategories = $derived.by(() => {
    if (!data) {
      return [];
    }
    const seen = new Map<string, string>();
    for (const day of data.days) {
      for (const item of day.items) {
        const key = item.category_name || UNCATEGORIZED_FILTER_KEY;
        if (!seen.has(key)) {
          const label = item.category_name
            ? translateCategory(lang, item.category_name)
            : t(lang, 'dashboard.uncategorized');
          seen.set(key, label);
        }
      }
    }
    return Array.from(seen.entries())
      .map(([value, label]) => ({ value, label }))
      .sort((a, b) => a.label.localeCompare(b.label));
  });

  const trimmedSearchQuery = $derived(searchQuery.trim());
  const isSearchActive = $derived(trimmedSearchQuery.length > 0);

  const filterTypeValue = $derived<TransactionType | undefined>(
    filterType === 'income'
      ? TRANSACTION_TYPE_INCOME
      : filterType === 'expense'
        ? TRANSACTION_TYPE_EXPENSE
        : undefined,
  );

  const selectedCategoryId = $derived.by<string | undefined>(() => {
    if (!filterCategory || filterCategory === UNCATEGORIZED_FILTER_KEY || !data) {
      return undefined;
    }
    for (const day of data.days) {
      for (const item of day.items) {
        if (item.category_name === filterCategory && item.category_id !== null) {
          return item.category_id;
        }
      }
    }
    return undefined;
  });

  const hasActiveFilters = $derived(
    isSearchActive || filterType !== 'all' || filterCategory !== '' || filterTag !== '',
  );

  const distinctTags = $derived.by(() => {
    const seen = new Set<string>();
    const sourceDays = isSearchActive ? searchGroupedDays : (data?.days ?? []);
    for (const day of sourceDays) {
      for (const item of day.items) {
        if (item.tags) {
          for (const tag of item.tags) {
            seen.add(tag);
          }
        }
      }
    }
    return Array.from(seen).sort((a, b) => a.localeCompare(b));
  });

  function groupItemsByDate(items: TransactionItem[]): DailyTransactionGroup[] {
    const groups = new Map<string, DailyTransactionGroup>();
    for (const item of items) {
      let group = groups.get(item.date);
      if (!group) {
        group = {
          date: item.date,
          income: 0,
          expense: 0,
          currency_symbol: item.currency_symbol,
          currency_decimals: item.currency_decimals,
          items: [],
        };
        groups.set(item.date, group);
      }
      if (item.type === TRANSACTION_TYPE_INCOME) {
        group.income += item.amount;
      } else if (item.type === TRANSACTION_TYPE_EXPENSE) {
        group.expense += item.amount;
      }
      group.items.push(item);
    }
    return Array.from(groups.values()).sort((a, b) => b.date.localeCompare(a.date));
  }

  const searchGroupedDays = $derived.by(() => {
    if (!isSearchActive || !searchResult) {
      return [];
    }
    return groupItemsByDate(searchResult.items);
  });

  const filteredDays = $derived.by(() => {
    const baseDays = isSearchActive ? searchGroupedDays : (data?.days ?? []);
    if (filterType === 'all' && filterCategory === '' && filterTag === '') {
      return baseDays;
    }

    return baseDays
      .map((group) => {
        const items = group.items.filter((item) => {
          if (!isSearchActive) {
            if (filterType === 'income' && item.type !== TRANSACTION_TYPE_INCOME) {
              return false;
            }
            if (filterType === 'expense' && item.type !== TRANSACTION_TYPE_EXPENSE) {
              return false;
            }
            const catKey = item.category_name || UNCATEGORIZED_FILTER_KEY;
            if (filterCategory && catKey !== filterCategory) {
              return false;
            }
          }
          if (filterTag && !(item.tags ?? []).includes(filterTag)) {
            return false;
          }
          return true;
        });

        const income = items
          .filter((item) => item.type === TRANSACTION_TYPE_INCOME)
          .reduce((sum, item) => sum + item.amount, 0);
        const expense = items
          .filter((item) => item.type === TRANSACTION_TYPE_EXPENSE)
          .reduce((sum, item) => sum + item.amount, 0);

        return {
          ...group,
          income,
          expense,
          items,
        };
      })
      .filter((group) => group.items.length > 0);
  });

  function clearFilters(): void {
    searchQuery = '';
    filterType = 'all';
    filterCategory = '';
    filterTag = '';
  }

  async function toggleSelectMode(): Promise<void> {
    selectMode = !selectMode;
    selectedIds = [];
    if (selectMode && allCategories.length === 0) {
      try {
        allCategories = await getCategories();
      } catch {
        // Non-fatal: dropdown will simply be empty if categories fail to load
      }
    }
  }

  function toggleSelectId(id: string): void {
    if (selectedIds.includes(id)) {
      selectedIds = selectedIds.filter((item) => item !== id);
    } else {
      selectedIds = [...selectedIds, id];
    }
  }

  function selectAllVisible(): void {
    const ids: string[] = [];
    for (const day of filteredDays) {
      for (const item of day.items) {
        ids.push(item.id);
      }
    }
    selectedIds = ids;
  }

  let deleter = $state<DeleteTransactions>();

  /**
   * Runs an action on the selected transactions, which shows its own message, then reloads.
   * An action that returns false was cancelled, and the selection stays.
   */
  async function runBulkAction(action: (ids: string[]) => Promise<boolean>): Promise<void> {
    if (selectedIds.length === 0 || bulkBusy) {
      return;
    }
    bulkBusy = true;
    try {
      if (!(await action(selectedIds))) {
        return;
      }
      selectMode = false;
      selectedIds = [];
      await reload();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      toasts.showError(err instanceof Error ? err.message : t(lang, 'bulk.actionError'));
    } finally {
      bulkBusy = false;
    }
  }

  function handleBulkRecategorize(categoryId: string): Promise<void> {
    return runBulkAction(async (ids) => {
      const res = await bulkRecategorizeTransactions(ids, categoryId);
      toastRecategorized(lang, res.affected, res.undo);
      return true;
    });
  }

  function handleBulkDelete(): Promise<void> {
    return runBulkAction(async (ids) => (await deleter?.run(ids)) ?? false);
  }

  let requestSeq = 0;
  let searchSeq = 0;

  /** Waits for data the page can do without: null when it fails to load. */
  async function optional<T>(request: Promise<T>): Promise<T | null> {
    try {
      return await request;
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        throw err;
      }
      return null;
    }
  }

  async function fetchMonth(targetYear: number, targetMonth: number): Promise<DashboardMonth> {
    const [transactions, budgets, review] = await Promise.all([
      getMonthlyTransactions(targetYear, targetMonth),
      optional(getBudgets(targetYear, targetMonth)),
      optional(getReview()),
    ]);
    return { transactions, budgets, reviewCount: review?.count ?? 0 };
  }

  function showMonth(loaded: DashboardMonth): void {
    data = loaded.transactions;
    budgetsData = loaded.budgets;
    reviewCount = loaded.reviewCount;
    if (filterCategory) {
      const stillExists = loaded.transactions.days.some((d) =>
        d.items.some((item) => (item.category_name || UNCATEGORIZED_FILTER_KEY) === filterCategory),
      );
      if (!stillExists) {
        filterCategory = '';
      }
    }
  }

  /** Shows the month as it was last seen, if it was, while the current one loads. */
  async function loadTransactions(targetYear: number, targetMonth: number): Promise<void> {
    const seq = ++requestSeq;
    const view = `${targetYear}-${targetMonth}`;
    const last = dashboardMonths.last(user, view);
    if (last) {
      showMonth(last);
    }
    loading = !last;
    errorMessage = '';
    liffFeedback = null;

    try {
      const loaded = await dashboardMonths.load(user, view, () => fetchMonth(targetYear, targetMonth));
      if (seq !== requestSeq) {
        return;
      }
      showMonth(loaded);
    } catch (err) {
      if (seq !== requestSeq) {
        return;
      }
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage =
        err instanceof Error ? err.message : t(lang, 'dashboard.loadError');
    } finally {
      if (seq === requestSeq) {
        loading = false;
      }
    }
  }

  $effect(() => {
    const [targetYear, targetMonth] = [year, month];
    untrack(() => void loadTransactions(targetYear, targetMonth));
  });

  /** Loads the month again, and the search results when a search is open. */
  async function reload(): Promise<void> {
    retrySearch();
    await loadTransactions(year, month);
  }

  let seenUndos = toasts.undoCount;
  $effect(() => {
    if (toasts.undoCount !== seenUndos) {
      seenUndos = toasts.undoCount;
      untrack(() => void reload());
    }
  });

  async function runSearch(
    seq: number,
    q: string,
    typeVal: TransactionType | undefined,
    catId: string | undefined,
  ): Promise<void> {
    try {
      const result = await searchTransactions(q, typeVal, catId);
      if (seq !== searchSeq) {
        return;
      }
      searchResult = result;
    } catch (err) {
      if (seq !== searchSeq) {
        return;
      }
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      searchError = err instanceof Error ? err.message : t(lang, 'dashboard.loadError');
    } finally {
      if (seq === searchSeq) {
        searchLoading = false;
      }
    }
  }

  function retrySearch(): void {
    const q = trimmedSearchQuery;
    if (!q) {
      return;
    }
    const seq = ++searchSeq;
    searchLoading = true;
    searchError = '';
    void runSearch(seq, q, filterTypeValue, selectedCategoryId);
  }

  $effect(() => {
    const q = trimmedSearchQuery;
    const typeVal = filterTypeValue;
    const catId = selectedCategoryId;

    if (!q) {
      searchSeq += 1;
      searchLoading = false;
      searchError = '';
      searchResult = null;
      return;
    }

    const seq = ++searchSeq;
    searchLoading = true;
    searchError = '';

    const timer = setTimeout(() => {
      void runSearch(seq, q, typeVal, catId);
    }, 250);

    return () => {
      clearTimeout(timer);
    };
  });

  function openTransaction(id: string): void {
    window.location.hash = `#/transactions/${id}`;
  }

  function buildMonthlySummaryText(): string {
    if (!data) {
      return '';
    }
    const { income, expense, balance } = data.summary;
    const balancePrefix = balance < 0 ? '-' : '';
    const lines = [
      t(lang, 'liff.summaryHeader', { month: monthLabel }),
      `${t(lang, 'dashboard.income')}: ${currencySymbol}${formatNumber(income, decimals)}`,
      `${t(lang, 'dashboard.expenses')}: ${currencySymbol}${formatNumber(expense, decimals)}`,
      `${t(lang, 'dashboard.balance')}: ${balancePrefix}${currencySymbol}${formatNumber(Math.abs(balance), decimals)}`,
    ];

    const topCategories = categoryBreakdown.slice(0, 3);
    if (topCategories.length > 0) {
      lines.push('');
      lines.push(`${t(lang, 'dashboard.spendingBreakdown')}:`);
      for (const entry of topCategories) {
        lines.push(
          `- ${entry.label}: ${currencySymbol}${formatNumber(entry.amount, decimals)} (${entry.percentage.toFixed(1)}%)`,
        );
      }
    }

    return lines.join('\n');
  }

  async function handleSendToChat(): Promise<void> {
    if (!data || liffActionBusy) {
      return;
    }
    liffActionBusy = true;
    liffFeedback = null;
    try {
      const ok = await sendTextToChat(buildMonthlySummaryText());
      liffFeedback = ok
        ? { type: 'success', message: t(lang, 'liff.sentToChatSuccess') }
        : { type: 'danger', message: t(lang, 'liff.actionFailed') };
    } catch {
      liffFeedback = { type: 'danger', message: t(lang, 'liff.actionFailed') };
    } finally {
      liffActionBusy = false;
    }
  }
</script>

<div class="flex items-center justify-between gap-2 mb-4">
  <MonthNav {lang} timezone={user.timezone} bind:year bind:month />

  <div class="flex items-center gap-2">
    <button
      id="toggle-amounts-btn"
      type="button"
      class="btn btn-sm btn-ghost gap-1"
      aria-pressed={hideAmounts}
      aria-label={t(lang, hideAmounts ? 'dashboard.showAmounts' : 'dashboard.hideAmounts')}
      title={t(lang, hideAmounts ? 'dashboard.showAmounts' : 'dashboard.hideAmounts')}
      onclick={toggleHideAmounts}
    >
      {#if hideAmounts}
        <svg
          xmlns="http://www.w3.org/2000/svg"
          width="16"
          height="16"
          fill="currentColor"
          viewBox="0 0 16 16"
          aria-hidden="true"
        >
          <path d="M13.359 11.238C15.06 9.72 16 8 16 8s-3-5.5-8-5.5a7 7 0 0 0-2.79.588l.77.771A6 6 0 0 1 8 3.5c2.12 0 3.879 1.168 5.168 2.457A13 13 0 0 1 14.828 8q-.086.13-.195.288c-.335.48-.83 1.12-1.465 1.755q-.247.248-.517.486z" />
          <path d="M11.297 9.176a3.5 3.5 0 0 0-4.474-4.474l.823.823a2.5 2.5 0 0 1 2.829 2.829zm-2.943 1.299.822.822a3.5 3.5 0 0 1-4.474-4.474l.823.823a2.5 2.5 0 0 0 2.829 2.829" />
          <path d="M3.35 5.47q-.27.24-.518.487A13 13 0 0 0 1.172 8l.195.288c.335.48.83 1.12 1.465 1.755C4.121 11.332 5.881 12.5 8 12.5c.716 0 1.39-.133 2.02-.36l.77.772A7 7 0 0 1 8 13.5C3 13.5 0 8 0 8s.939-1.721 2.641-3.238l.708.709zm10.296 8.884-12-12 .708-.708 12 12z" />
        </svg>
      {:else}
        <svg
          xmlns="http://www.w3.org/2000/svg"
          width="16"
          height="16"
          fill="currentColor"
          viewBox="0 0 16 16"
          aria-hidden="true"
        >
          <path d="M16 8s-3-5.5-8-5.5S0 8 0 8s3 5.5 8 5.5S16 8 16 8M1.173 8a13 13 0 0 1 1.66-2.043C4.12 4.668 5.88 3.5 8 3.5s3.879 1.168 5.168 2.457A13 13 0 0 1 14.828 8q-.086.13-.195.288c-.335.48-.83 1.12-1.465 1.755C11.879 11.332 10.119 12.5 8 12.5s-3.879-1.168-5.168-2.457A13 13 0 0 1 1.172 8z" />
          <path d="M8 5.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5M4.5 8a3.5 3.5 0 1 1 7 0 3.5 3.5 0 0 1-7 0" />
        </svg>
      {/if}
      <span class="hidden sm:inline">
        {t(lang, hideAmounts ? 'dashboard.showAmounts' : 'dashboard.hideAmounts')}
      </span>
    </button>

    <a href="#/transactions/new" class="btn btn-primary btn-sm font-semibold px-4 whitespace-nowrap">
      <PlusIcon />
      {t(lang, 'dashboard.add')}
    </a>
  </div>
</div>

<div
  class="grid grid-cols-3 gap-2 mb-4"
  use:fitText={{ text: `${incomeText} ${expenseText} ${balanceText}` }}
>
  <div class="card bg-base-100 shadow-sm h-full text-center">
    <div class="px-4 py-3.5">
      <div class="text-xs text-base-content/60">{t(lang, 'dashboard.income')}</div>
      <div class="font-bold amount text-success" data-fit-text>{incomeText}</div>
    </div>
  </div>

  <div class="card bg-base-100 shadow-sm h-full text-center">
    <div class="px-4 py-3.5">
      <div class="text-xs text-base-content/60">{t(lang, 'dashboard.expenses')}</div>
      <div class="font-bold amount text-error" data-fit-text>{expenseText}</div>
    </div>
  </div>

  <div class="card bg-base-100 shadow-sm h-full text-center">
    <div class="px-4 py-3.5">
      <div class="text-xs text-base-content/60">{t(lang, 'dashboard.balance')}</div>
      <div
        class="font-bold amount"
        class:text-primary={(data?.summary.balance ?? 0) >= 0}
        class:text-error={(data?.summary.balance ?? 0) < 0}
        data-fit-text
      >
        {balanceText}
      </div>
    </div>
  </div>
</div>

{#if user.currency_code === 'TWD' || (data && isInLiffClient())}
  <div class="flex flex-wrap items-center justify-end gap-2 mb-4">
    {#if user.currency_code === 'TWD'}
      <button
        id="toggle-carrier-btn"
        type="button"
        class="btn btn-xs gap-1 me-auto"
        class:btn-soft={showCarrierWidget}
        class:btn-primary={showCarrierWidget}
        class:btn-ghost={!showCarrierWidget}
        aria-pressed={showCarrierWidget}
        onclick={() => (showCarrierWidget = !showCarrierWidget)}
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          width="15"
          height="15"
          fill="currentColor"
          viewBox="0 0 16 16"
          aria-hidden="true"
        >
          <path d="M1.5 1a.5.5 0 0 0-.5.5v3a.5.5 0 0 1-1 0v-3A1.5 1.5 0 0 1 1.5 0h3a.5.5 0 0 1 0 1zM11 .5a.5.5 0 0 1 .5-.5h3A1.5 1.5 0 0 1 16 1.5v3a.5.5 0 0 1-1 0v-3a.5.5 0 0 0-.5-.5h-3a.5.5 0 0 1-.5-.5M.5 11a.5.5 0 0 1 .5.5v3a.5.5 0 0 0 .5.5h3a.5.5 0 0 1 0 1h-3A1.5 1.5 0 0 1 0 14.5v-3a.5.5 0 0 1 .5-.5m15 0a.5.5 0 0 1 .5.5v3a1.5 1.5 0 0 1-1.5 1.5h-3a.5.5 0 0 1 0-1h3a.5.5 0 0 0 .5-.5v-3a.5.5 0 0 1 .5-.5M3 4.5a.5.5 0 0 1 1 0v7a.5.5 0 0 1-1 0zm2 0a.5.5 0 0 1 1 0v7a.5.5 0 0 1-1 0zm2 0a.5.5 0 0 1 1 0v7a.5.5 0 0 1-1 0zm2 0a.5.5 0 0 1 .5-.5h1a.5.5 0 0 1 .5.5v7a.5.5 0 0 1-.5.5h-1a.5.5 0 0 1-.5-.5zm3 0a.5.5 0 0 1 1 0v7a.5.5 0 0 1-1 0z" />
        </svg>
        <span>{t(lang, 'carrier.dashboardBtn')}</span>
      </button>
    {/if}
    {#if data && isInLiffClient()}
      <button
        id="send-chat-btn"
        type="button"
        class="btn btn-xs btn-soft btn-success"
        disabled={liffActionBusy || loading}
        onclick={handleSendToChat}
      >
        {t(lang, 'liff.sendToChat')}
      </button>
    {/if}
  </div>
{/if}

{#if showCarrierWidget && user.currency_code === 'TWD'}
  <div transition:slide={{ duration: motionMs() }}>
    <CarrierBarcodeCard {user} compact {onUserUpdated} {onUnauthorized} />
  </div>
{/if}

{#if !loading && data && liffFeedback}
  <div
    class="alert alert-soft py-2 mb-4 {liffFeedback.type === 'danger' ? 'alert-error' : 'alert-success'}"
    role="alert"
  >
    <span>{liffFeedback.message}</span>
    <button
      type="button"
      class="btn btn-sm btn-ghost btn-circle"
      aria-label={t(lang, 'settings.close')}
      onclick={() => (liffFeedback = null)}
    >✕</button>
  </div>
{/if}

{#if errorMessage}
  <div class="alert alert-error alert-soft flex items-center justify-between gap-2" role="alert">
    <span>{errorMessage}</span>
    <button
      type="button"
      class="btn btn-outline btn-error btn-sm"
      onclick={() => loadTransactions(year, month)}
    >
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading}
  <!-- The spending breakdown's place. -->
  <div class="card motion-late bg-base-100 shadow-sm mb-4 gap-3 p-4" aria-hidden="true">
    <div class="skeleton h-4 w-36"></div>
    <div class="skeleton h-2 w-full"></div>
    <div class="skeleton h-3 w-3/5"></div>
  </div>
  <ListSkeleton {lang} variant="groups" />
{:else if data}
  <div class="motion-fade">
    {#if isCurrentMonth && budgetsData}
      <SafeToSpendCard budgets={budgetsData} {lang} {hideAmounts} compact />
    {/if}

    <BudgetStatusCard
      budgets={budgetsData}
      {lang}
      hideAmounts={hideAmounts}
      showManageLink={true}
      compact
    />

    <SpendingBreakdown
      expenseCategories={categoryBreakdown}
      currencySymbol={currencySymbol}
      decimals={decimals}
      {lang}
      {hideAmounts}
      compact
    />

    {#if reviewCount > 0}
      <ReviewBanner {lang} count={reviewCount} />
    {/if}

    <DashboardFilterBar
      {lang}
      {searchQuery}
      {filterType}
      {filterCategory}
      {filterTag}
      {distinctCategories}
      {distinctTags}
      {hasActiveFilters}
      {selectMode}
      onSearchChange={(v) => (searchQuery = v)}
      onFilterTypeChange={(v) => (filterType = v)}
      onFilterCategoryChange={(v) => (filterCategory = v)}
      onFilterTagChange={(v) => (filterTag = v)}
      onClearFilters={clearFilters}
      onToggleSelectMode={toggleSelectMode}
    />

    {#if selectMode}
      <BulkActionBar
        {lang}
        selectedCount={selectedIds.length}
        categories={allCategories}
        busy={bulkBusy}
        onSelectAll={selectAllVisible}
        onClearSelection={() => (selectedIds = [])}
        onRecategorize={handleBulkRecategorize}
        onDeleteSelected={handleBulkDelete}
      />
    {/if}

    {#if isSearchActive && searchLoading}
      <ListSkeleton {lang} variant="groups" />
    {:else if isSearchActive && searchError}
      <div class="alert alert-error alert-soft flex items-center justify-between gap-2" role="alert">
        <span>{searchError}</span>
        <button
          type="button"
          class="btn btn-outline btn-error btn-sm"
          onclick={retrySearch}
        >
          {t(lang, 'dashboard.retry')}
        </button>
      </div>
    {:else if !isSearchActive && data.days.length === 0}
      <div class="card bg-base-100 shadow-sm">
        <div class="px-4 py-12 text-center">
          <p class="text-base-content/60 mb-4">{t(lang, 'dashboard.empty', { month: monthLabel })}</p>
          <a href="#/transactions/new" class="btn btn-primary btn-sm">
            <PlusIcon />
            {t(lang, 'dashboard.addTransaction')}
          </a>
        </div>
      </div>
    {:else}
      {#if isSearchActive && searchResult}
        <div
          class="bg-base-200 border border-base-300 rounded-box px-4 py-2 mb-4 text-sm text-base-content/60 flex items-center justify-between gap-2"
        >
          <span>{t(lang, 'dashboard.searchResultsBanner', { count: searchResult.total })}</span>
          <span class="badge badge-ghost font-normal">
            {searchResult.engine}
          </span>
        </div>
      {/if}

      {#if filteredDays.length === 0}
        <div class="card bg-base-100 shadow-sm">
          <div class="px-4 py-12 text-center">
            <p class="text-base-content/60 mb-4">{t(lang, 'dashboard.noMatchingTransactions')}</p>
            <button type="button" class="btn btn-sm" onclick={clearFilters}>
              {t(lang, 'dashboard.clearFilters')}
            </button>
          </div>
        </div>
      {:else}
        <TransactionDayList
          days={filteredDays}
          {lang}
          {currencySymbol}
          {decimals}
          {hideAmounts}
          {selectMode}
          {selectedIds}
          onToggleSelect={toggleSelectId}
          onSelectTag={(tag) => (filterTag = filterTag === tag ? '' : tag)}
          onOpenTransaction={openTransaction}
        />
      {/if}
    {/if}

    <div class="text-center mt-4">
      <a href="#/transactions/trash" class="btn btn-ghost btn-sm font-normal text-base-content/60">
        {t(lang, 'trash.title')}
      </a>
    </div>
  </div>
{/if}

<DeleteTransactions bind:this={deleter} {lang} symbol={user.currency_symbol || '$'} decimals={user.currency_decimals ?? 2} />
