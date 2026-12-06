<script lang="ts">
  import { untrack } from 'svelte';
  import { ApiError, getMonthlyTransactions } from '../lib/api';
  import {
    formatDayHeader,
    formatMonthYear,
    formatNumber,
    todayISO,
  } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import {
    TRANSACTION_TYPE_EXPENSE,
    TRANSACTION_TYPE_INCOME,
    type AuthUser,
    type MonthlyTransactionsResponse,
  } from '../lib/types';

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

  interface Props {
    user: AuthUser;
    onUnauthorized: () => void;
  }

  let { user, onUnauthorized }: Props = $props();

  const [initYear, initMonth] = untrack(() => todayISO(user.timezone))
    .split('-')
    .map(Number);
  const fallbackNow = new Date();
  let year = $state(initYear || fallbackNow.getFullYear());
  let month = $state(initMonth || fallbackNow.getMonth() + 1);
  let loading = $state(true);
  let errorMessage = $state('');
  let data = $state<MonthlyTransactionsResponse | null>(null);

  let searchQuery = $state('');
  let filterType = $state<'all' | 'expense' | 'income'>('all');
  let filterCategory = $state('');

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

  const hasActiveFilters = $derived(
    searchQuery.trim() !== '' || filterType !== 'all' || filterCategory !== '',
  );

  const filteredDays = $derived.by(() => {
    if (!data) {
      return [];
    }
    if (!hasActiveFilters) {
      return data.days;
    }
    const q = searchQuery.trim().toLowerCase();

    return data.days
      .map((group) => {
        const items = group.items.filter((item) => {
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
          if (q) {
            const translatedCat = (
              item.category_name
                ? translateCategory(lang, item.category_name)
                : t(lang, 'dashboard.uncategorized')
            ).toLowerCase();
            const matchesNote = item.note.toLowerCase().includes(q);
            const matchesRawCat = item.category_name.toLowerCase().includes(q);
            const matchesTranslatedCat = translatedCat.includes(q);
            if (!matchesNote && !matchesRawCat && !matchesTranslatedCat) {
              return false;
            }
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
  }

  let requestSeq = 0;

  async function loadTransactions(targetYear: number, targetMonth: number): Promise<void> {
    const seq = ++requestSeq;
    loading = true;
    errorMessage = '';

    try {
      const result = await getMonthlyTransactions(targetYear, targetMonth);
      if (seq !== requestSeq) {
        return;
      }
      data = result;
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
    <span class="btn btn-white bg-white border border-secondary-subtle btn-sm fw-semibold px-3 pe-none">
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

  <a href="#/transactions/new" class="btn btn-primary btn-sm fw-semibold px-3">
    {t(lang, 'dashboard.add')}
  </a>
</div>

<div class="row g-2 mb-3">
  <div class="col-4">
    <div class="card card-compact summary-card border-0 shadow-sm h-100">
      <div class="card-body">
        <div class="text-muted small">{t(lang, 'dashboard.income')}</div>
        <div class="fw-bold text-success text-truncate">
          {currencySymbol}{formatNumber(data?.summary.income ?? 0, decimals)}
        </div>
      </div>
    </div>
  </div>

  <div class="col-4">
    <div class="card card-compact summary-card border-0 shadow-sm h-100">
      <div class="card-body">
        <div class="text-muted small">{t(lang, 'dashboard.expenses')}</div>
        <div class="fw-bold text-danger text-truncate">
          {currencySymbol}{formatNumber(data?.summary.expense ?? 0, decimals)}
        </div>
      </div>
    </div>
  </div>

  <div class="col-4">
    <div class="card card-compact summary-card border-0 shadow-sm h-100">
      <div class="card-body">
        <div class="text-muted small">{t(lang, 'dashboard.balance')}</div>
        <div
          class="fw-bold text-truncate"
          class:text-primary={(data?.summary.balance ?? 0) >= 0}
          class:text-danger={(data?.summary.balance ?? 0) < 0}
        >
          {(data?.summary.balance ?? 0) < 0 ? '-' : ''}{currencySymbol}{formatNumber(
            Math.abs(data?.summary.balance ?? 0),
            decimals,
          )}
        </div>
      </div>
    </div>
  </div>
</div>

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
{:else if data && data.days.length === 0}
  <div class="card card-compact border-0 shadow-sm">
    <div class="card-body py-5 text-center">
      <p class="text-muted mb-3">{t(lang, 'dashboard.empty', { month: monthLabel })}</p>
      <a href="#/transactions/new" class="btn btn-primary btn-sm">
        {t(lang, 'dashboard.addTransaction')}
      </a>
    </div>
  </div>
{:else if data}
  {#if data.summary.expense > 0 && categoryBreakdown.length > 0}
    <div class="card card-compact border-0 shadow-sm mb-3">
      <div class="card-body p-3">
        <h2 class="h6 fw-semibold mb-3">{t(lang, 'dashboard.spendingBreakdown')}</h2>

        <div class="progress-stacked mb-3" style="height: 12px;">
          {#each categoryBreakdown as entry (entry.name)}
            <div
              class="progress"
              role="progressbar"
              aria-label={entry.label}
              aria-valuenow={Math.round(entry.percentage * 10) / 10}
              aria-valuemin={0}
              aria-valuemax={100}
              style="width: {entry.percentage}%;"
            >
              <div class="progress-bar" style="background-color: {entry.color};"></div>
            </div>
          {/each}
        </div>

        <div class="d-flex flex-column gap-2">
          {#each categoryBreakdown as entry (entry.name)}
            <div class="d-flex align-items-center justify-content-between gap-2 small">
              <div class="d-flex align-items-center gap-2 min-w-0">
                <span
                  class="rounded-circle flex-shrink-0"
                  style="width: 10px; height: 10px; background-color: {entry.color};"
                ></span>
                <span class="text-truncate fw-medium">{entry.label}</span>
              </div>
              <div class="d-flex align-items-center gap-2 text-nowrap">
                <span class="fw-semibold">
                  {currencySymbol}{formatNumber(entry.amount, decimals)}
                </span>
                <span class="text-muted" style="min-width: 3.25rem; text-align: right;">
                  {entry.percentage.toFixed(1)}%
                </span>
              </div>
            </div>
          {/each}
        </div>
      </div>
    </div>
  {/if}

  {#if data.days.length > 0}
    <div class="card card-compact border-0 shadow-sm mb-3">
      <div class="card-body p-2 p-sm-3">
        <div class="row g-2 align-items-center">
          <div class="col-12 col-sm">
            <input
              id="dashboard-search"
              type="search"
              class="form-control form-control-sm"
              placeholder={t(lang, 'dashboard.searchPlaceholder')}
              aria-label={t(lang, 'dashboard.searchPlaceholder')}
              bind:value={searchQuery}
            />
          </div>
          <div class="col-6 col-sm-auto">
            <select
              class="form-select form-select-sm"
              aria-label={t(lang, 'dashboard.allTypes')}
              bind:value={filterType}
            >
              <option value="all">{t(lang, 'dashboard.allTypes')}</option>
              <option value="expense">{t(lang, 'tx.expense')}</option>
              <option value="income">{t(lang, 'tx.income')}</option>
            </select>
          </div>
          <div class="col-6 col-sm-auto">
            <select
              class="form-select form-select-sm"
              aria-label={t(lang, 'dashboard.allCategories')}
              bind:value={filterCategory}
            >
              <option value="">{t(lang, 'dashboard.allCategories')}</option>
              {#each distinctCategories as cat (cat.value)}
                <option value={cat.value}>{cat.label}</option>
              {/each}
            </select>
          </div>
          {#if hasActiveFilters}
            <div class="col-12 col-sm-auto d-grid">
              <button
                type="button"
                class="btn btn-outline-secondary btn-sm"
                onclick={clearFilters}
              >
                {t(lang, 'dashboard.clearFilters')}
              </button>
            </div>
          {/if}
        </div>
      </div>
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
    <div class="d-flex flex-column gap-3">
      {#each filteredDays as group (group.date)}
      <div class="card card-compact border-0 shadow-sm overflow-hidden">
        <div class="card-header bg-white border-bottom py-2 px-3 d-flex flex-wrap align-items-center justify-content-between gap-2">
          <span class="fw-semibold small">{formatDayHeader(group.date, lang)}</span>
          <div class="d-flex align-items-center gap-3 small">
            {#if group.income > 0}
              <span class="text-success fw-medium">
                +{group.currency_symbol || currencySymbol}{formatNumber(group.income, decimals)}
              </span>
            {/if}
            {#if group.expense > 0}
              <span class="text-danger fw-medium">
                -{group.currency_symbol || currencySymbol}{formatNumber(group.expense, decimals)}
              </span>
            {/if}
          </div>
        </div>

        <div class="list-group list-group-flush">
          {#each group.items as item (item.id)}
            {@const isIncome = item.type === TRANSACTION_TYPE_INCOME}
            {@const symbol = item.currency_symbol || group.currency_symbol || currencySymbol}
            <button
              type="button"
              class="list-group-item list-group-item-action tx-row px-3 py-2 d-flex align-items-center justify-content-between gap-2 text-start"
              onclick={() => openTransaction(item.id)}
            >
              <div class="min-w-0 flex-grow-1">
                <div class="d-flex align-items-center gap-2">
                  <span
                    class="badge rounded-pill"
                    class:text-bg-success={isIncome}
                    class:text-bg-secondary={!isIncome}
                  >
                    {item.category_name
                      ? translateCategory(lang, item.category_name)
                      : t(lang, 'dashboard.uncategorized')}
                  </span>
                </div>
                {#if item.note}
                  <div class="small text-muted text-truncate mt-1">{item.note}</div>
                {/if}
              </div>

              <div
                class="fw-semibold text-nowrap"
                class:text-success={isIncome}
                class:text-danger={!isIncome}
              >
                {isIncome ? '+' : '-'}{symbol}{formatNumber(item.amount, decimals)}
              </div>
            </button>
          {/each}
        </div>
      </div>
    {/each}
  </div>
  {/if}
{/if}
