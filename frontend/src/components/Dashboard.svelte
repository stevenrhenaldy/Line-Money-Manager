<script lang="ts">
  import { untrack } from 'svelte';
  import {
    ApiError,
    bulkDeleteTransactions,
    bulkRecategorizeTransactions,
    getBudgets,
    getCategories,
    getMonthlyTransactions,
    searchTransactions,
  } from '../lib/api';
  import {
    formatMonthYear,
    formatNumber,
    todayISO,
  } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { isInLiffClient, sendTextToChat, shareTextMessage } from '../lib/liff';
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
  import BudgetStatusCard from './BudgetStatusCard.svelte';
  import CarrierBarcodeCard from './CarrierBarcodeCard.svelte';
  import BulkActionBar from './dashboard/BulkActionBar.svelte';
  import DashboardFilterBar from './dashboard/DashboardFilterBar.svelte';
  import TransactionDayList from './dashboard/TransactionDayList.svelte';
  import SpendingBreakdown from './SpendingBreakdown.svelte';

  const BREAKDOWN_PALETTE = [
    '#0d6efd',
    '#dc3545',
    '#fd7e14',
    '#198754',
    '#6f42c1',
    '#20c997',
    '#6c757d',
  ];

  const UNCATEGORIZED_FILTER_KEY = '__uncategorized__';
  const HIDE_AMOUNTS_STORAGE_KEY = 'lmm_hide_amounts';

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

  let searchQuery = $state('');
  let filterType = $state<'all' | 'expense' | 'income'>('all');
  let filterCategory = $state('');
  let filterTag = $state('');
  let searchLoading = $state(false);
  let searchError = $state('');
  let searchResult = $state<SearchTransactionsResponse | null>(null);
  let selectMode = $state(false);
  let selectedIds = $state<number[]>([]);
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
  const monthLabel = $derived(formatMonthYear(year, month, lang));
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
      color: BREAKDOWN_PALETTE[idx % BREAKDOWN_PALETTE.length],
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

  const selectedCategoryId = $derived.by<number | undefined>(() => {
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

  function toggleSelectId(id: number): void {
    if (selectedIds.includes(id)) {
      selectedIds = selectedIds.filter((item) => item !== id);
    } else {
      selectedIds = [...selectedIds, id];
    }
  }

  function selectAllVisible(): void {
    const ids: number[] = [];
    for (const day of filteredDays) {
      for (const item of day.items) {
        ids.push(item.id);
      }
    }
    selectedIds = ids;
  }

  async function handleBulkRecategorize(categoryId: number): Promise<void> {
    if (selectedIds.length === 0 || bulkBusy) {
      return;
    }
    bulkBusy = true;
    liffFeedback = null;
    try {
      const res = await bulkRecategorizeTransactions(selectedIds, categoryId);
      liffFeedback = { type: 'success', message: t(lang, 'bulk.recategorized', { count: res.affected }) };
      selectMode = false;
      selectedIds = [];
      await loadTransactions(year, month);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      liffFeedback = {
        type: 'danger',
        message: err instanceof Error ? err.message : t(lang, 'bulk.actionError'),
      };
    } finally {
      bulkBusy = false;
    }
  }

  async function handleBulkDelete(): Promise<void> {
    if (selectedIds.length === 0 || bulkBusy) {
      return;
    }
    bulkBusy = true;
    liffFeedback = null;
    try {
      const res = await bulkDeleteTransactions(selectedIds);
      liffFeedback = { type: 'success', message: t(lang, 'bulk.deleted', { count: res.affected }) };
      selectMode = false;
      selectedIds = [];
      await loadTransactions(year, month);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      liffFeedback = {
        type: 'danger',
        message: err instanceof Error ? err.message : t(lang, 'bulk.actionError'),
      };
    } finally {
      bulkBusy = false;
    }
  }

  let requestSeq = 0;
  let searchSeq = 0;

  async function loadTransactions(targetYear: number, targetMonth: number): Promise<void> {
    const seq = ++requestSeq;
    loading = true;
    errorMessage = '';
    liffFeedback = null;

    try {
      const [result, budgetsResult] = await Promise.all([
        getMonthlyTransactions(targetYear, targetMonth),
        getBudgets(targetYear, targetMonth).catch((err) => {
          if (err instanceof ApiError && err.status === 401) {
            throw err;
          }
          return null;
        }),
      ]);
      if (seq !== requestSeq) {
        return;
      }
      data = result;
      budgetsData = budgetsResult;
      if (filterCategory) {
        const stillExists = result.days.some((d) =>
          d.items.some((item) => (item.category_name || UNCATEGORIZED_FILTER_KEY) === filterCategory),
        );
        if (!stillExists) {
          filterCategory = '';
        }
      }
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
    void loadTransactions(year, month);
  });

  async function runSearch(
    seq: number,
    q: string,
    typeVal: TransactionType | undefined,
    catId: number | undefined,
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

  function prevMonth(): void {
    if (month === 1) {
      month = 12;
      year -= 1;
    } else {
      month -= 1;
    }
  }

  function nextMonth(): void {
    if (month === 12) {
      month = 1;
      year += 1;
    } else {
      month += 1;
    }
  }

  function openTransaction(id: number): void {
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

  async function handleShareSummary(): Promise<void> {
    if (!data || liffActionBusy) {
      return;
    }
    liffActionBusy = true;
    liffFeedback = null;
    try {
      const outcome = await shareTextMessage(buildMonthlySummaryText());
      if (outcome === 'shared') {
        liffFeedback = { type: 'success', message: t(lang, 'liff.sharedSuccess') };
      } else if (outcome === 'copied') {
        liffFeedback = { type: 'success', message: t(lang, 'liff.copiedSummary') };
      } else {
        liffFeedback = { type: 'danger', message: t(lang, 'liff.actionFailed') };
      }
    } catch {
      liffFeedback = { type: 'danger', message: t(lang, 'liff.actionFailed') };
    } finally {
      liffActionBusy = false;
    }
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

<div class="d-flex align-items-center justify-content-between gap-2 mb-3">
  <div class="btn-group" role="group" aria-label={t(lang, 'dashboard.monthNav')}>
    <button
      type="button"
      class="btn btn-outline-secondary btn-sm px-3"
      aria-label={t(lang, 'dashboard.prevMonth')}
      onclick={prevMonth}
    >
      &lt;
    </button>
    <span class="btn month-label border btn-sm fw-semibold px-3 pe-none">
      {monthLabel}
    </span>
    <button
      type="button"
      class="btn btn-outline-secondary btn-sm px-3"
      aria-label={t(lang, 'dashboard.nextMonth')}
      onclick={nextMonth}
    >
      &gt;
    </button>
  </div>

  <div class="d-flex align-items-center gap-2">
    <button
      id="toggle-amounts-btn"
      type="button"
      class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-1"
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
      <span class="d-none d-sm-inline">
        {t(lang, hideAmounts ? 'dashboard.showAmounts' : 'dashboard.hideAmounts')}
      </span>
    </button>

    {#if user.currency_code === 'TWD'}
      <button
        id="toggle-carrier-btn"
        type="button"
        class="btn btn-sm d-inline-flex align-items-center gap-1"
        class:btn-primary={showCarrierWidget}
        class:btn-outline-secondary={!showCarrierWidget}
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
        <span class="d-none d-sm-inline">{t(lang, 'carrier.dashboardBtn')}</span>
      </button>
    {/if}

    <button
      id="toggle-select-btn"
      type="button"
      class="btn btn-sm"
      class:btn-primary={selectMode}
      class:btn-outline-secondary={!selectMode}
      onclick={toggleSelectMode}
    >
      {t(lang, selectMode ? 'dashboard.selectDone' : 'dashboard.selectMode')}
    </button>

    <a href="#/transactions/new" class="btn btn-primary btn-sm fw-semibold px-3">
      {t(lang, 'dashboard.add')}
    </a>
  </div>
</div>

{#if showCarrierWidget && user.currency_code === 'TWD'}
  <CarrierBarcodeCard {user} compact {onUserUpdated} {onUnauthorized} />
{/if}

<div class="row g-2 mb-3">
  <div class="col-4">
    <div class="card card-compact summary-card border-0 shadow-sm h-100">
      <div class="card-body">
        <div class="text-body-secondary small">{t(lang, 'dashboard.income')}</div>
        <div class="fw-bold text-success text-truncate">
          {hideAmounts ? '••••••' : `${currencySymbol}${formatNumber(data?.summary.income ?? 0, decimals)}`}
        </div>
      </div>
    </div>
  </div>

  <div class="col-4">
    <div class="card card-compact summary-card border-0 shadow-sm h-100">
      <div class="card-body">
        <div class="text-body-secondary small">{t(lang, 'dashboard.expenses')}</div>
        <div class="fw-bold text-danger text-truncate">
          {hideAmounts ? '••••••' : `${currencySymbol}${formatNumber(data?.summary.expense ?? 0, decimals)}`}
        </div>
      </div>
    </div>
  </div>

  <div class="col-4">
    <div class="card card-compact summary-card border-0 shadow-sm h-100">
      <div class="card-body">
        <div class="text-body-secondary small">{t(lang, 'dashboard.balance')}</div>
        <div
          class="fw-bold text-truncate"
          class:text-primary={(data?.summary.balance ?? 0) >= 0}
          class:text-danger={(data?.summary.balance ?? 0) < 0}
        >
          {hideAmounts
            ? '••••••'
            : `${(data?.summary.balance ?? 0) < 0 ? '-' : ''}${currencySymbol}${formatNumber(
                Math.abs(data?.summary.balance ?? 0),
                decimals,
              )}`}
        </div>
      </div>
    </div>
  </div>
</div>

{#if !loading && data}
  <div class="d-flex flex-wrap align-items-center justify-content-end gap-2 mb-3">
    <button
      id="share-summary-btn"
      type="button"
      class="btn btn-outline-secondary btn-sm"
      disabled={liffActionBusy}
      onclick={handleShareSummary}
    >
      {t(lang, 'liff.shareSummary')}
    </button>
    {#if isInLiffClient()}
      <button
        id="send-chat-btn"
        type="button"
        class="btn btn-outline-success btn-sm"
        disabled={liffActionBusy}
        onclick={handleSendToChat}
      >
        {t(lang, 'liff.sendToChat')}
      </button>
    {/if}
  </div>

  {#if liffFeedback}
    <div
      class="alert alert-{liffFeedback.type} alert-dismissible fade show py-2 mb-3"
      role="alert"
    >
      <span>{liffFeedback.message}</span>
      <button
        type="button"
        class="btn-close"
        aria-label={t(lang, 'settings.close')}
        onclick={() => (liffFeedback = null)}
      ></button>
    </div>
  {/if}
{/if}

{#if errorMessage}
  <div class="alert alert-danger d-flex align-items-center justify-content-between gap-2" role="alert">
    <span>{errorMessage}</span>
    <button
      type="button"
      class="btn btn-outline-danger btn-sm"
      onclick={() => loadTransactions(year, month)}
    >
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading}
  <div class="card card-compact border-0 shadow-sm">
    <div class="card-body py-5 text-center text-muted">
      <div class="spinner-border spinner-border-sm text-primary me-2" role="status">
        <span class="visually-hidden">{t(lang, 'dashboard.loading')}</span>
      </div>
      <span>{t(lang, 'dashboard.loadingTransactions')}</span>
    </div>
  </div>
{:else if data}
  <BudgetStatusCard
    budgets={budgetsData}
    {lang}
    hideAmounts={hideAmounts}
    showManageLink={true}
  />

  <SpendingBreakdown
    expenseCategories={categoryBreakdown}
    currencySymbol={currencySymbol}
    decimals={decimals}
    {lang}
    {hideAmounts}
  />

  <DashboardFilterBar
    {lang}
    {searchQuery}
    {filterType}
    {filterCategory}
    {filterTag}
    {distinctCategories}
    {distinctTags}
    {hasActiveFilters}
    onSearchChange={(v) => (searchQuery = v)}
    onFilterTypeChange={(v) => (filterType = v)}
    onFilterCategoryChange={(v) => (filterCategory = v)}
    onFilterTagChange={(v) => (filterTag = v)}
    onClearFilters={clearFilters}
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
    <div class="card card-compact border-0 shadow-sm">
      <div class="card-body py-5 text-center text-muted">
        <div class="spinner-border spinner-border-sm text-primary me-2" role="status">
          <span class="visually-hidden">{t(lang, 'dashboard.searching')}</span>
        </div>
        <span>{t(lang, 'dashboard.searching')}</span>
      </div>
    </div>
  {:else if isSearchActive && searchError}
    <div class="alert alert-danger d-flex align-items-center justify-content-between gap-2" role="alert">
      <span>{searchError}</span>
      <button
        type="button"
        class="btn btn-outline-danger btn-sm"
        onclick={retrySearch}
      >
        {t(lang, 'dashboard.retry')}
      </button>
    </div>
  {:else if !isSearchActive && data.days.length === 0}
    <div class="card card-compact border-0 shadow-sm">
      <div class="card-body py-5 text-center">
        <p class="text-muted mb-3">{t(lang, 'dashboard.empty', { month: monthLabel })}</p>
        <a href="#/transactions/new" class="btn btn-primary btn-sm">
          {t(lang, 'dashboard.addTransaction')}
        </a>
      </div>
    </div>
  {:else}
    {#if isSearchActive && searchResult}
      <div
        class="bg-body-tertiary border rounded px-3 py-2 mb-3 small text-body-secondary d-flex align-items-center justify-content-between gap-2"
      >
        <span>{t(lang, 'dashboard.searchResultsBanner', { count: searchResult.total })}</span>
        <span class="badge rounded-pill bg-body-secondary text-body-secondary border fw-normal">
          {searchResult.engine}
        </span>
      </div>
    {/if}

    {#if filteredDays.length === 0}
      <div class="card card-compact border-0 shadow-sm">
        <div class="card-body py-5 text-center">
          <p class="text-muted mb-3">{t(lang, 'dashboard.noMatchingTransactions')}</p>
          <button type="button" class="btn btn-outline-secondary btn-sm" onclick={clearFilters}>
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
{/if}
