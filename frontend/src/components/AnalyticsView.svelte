<script lang="ts">
  import { categoryColor } from '../lib/chartColors';
  import { untrack } from 'svelte';
  import {
    ApiError,
    getBudgets,
    getTransactionAnalytics,
    getTransactionTrends,
  } from '../lib/api';
  import { formatNumber, todayISO } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { canShareInLine } from '../lib/liff.svelte';
  import { PageData } from '../lib/pageData';
  import { toasts } from '../lib/toast.svelte';
  import type {
    AnalyticsResponse,
    AuthUser,
    BudgetStatusResponse,
    CategoryBreakdownItem,
    MonthlyTrendsResponse,
  } from '../lib/types';
  import AnalyticsKpiStrip from './analytics/AnalyticsKpiStrip.svelte';
  import CashflowChartCard from './analytics/CashflowChartCard.svelte';
  import DailySpendingSection from './analytics/DailySpendingSection.svelte';
  import ShareAnalyticsModal from './analytics/ShareAnalyticsModal.svelte';
  import BudgetStatusCard from './BudgetStatusCard.svelte';
  import MonthNav from './MonthNav.svelte';
  import SafeToSpendCard from './SafeToSpendCard.svelte';
  import SpendingBreakdown, { type BreakdownEntry } from './SpendingBreakdown.svelte';
  import TrendChart from './TrendChart.svelte';

  interface AnalyticsMonth {
    analytics: AnalyticsResponse;
    budgets: BudgetStatusResponse | null;
  }
  const analyticsMonths = new PageData<AnalyticsMonth>('analytics');
  const trendRanges = new PageData<MonthlyTrendsResponse>('trends');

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
  let trendMonths = $state<3 | 6 | 12>(6);

  let loading = $state(true);
  let errorMessage = $state('');
  let analyticsData = $state<AnalyticsResponse | null>(null);
  let trendsData = $state<MonthlyTrendsResponse | null>(null);
  let budgetsData = $state<BudgetStatusResponse | null>(null);
  let shareModalOpen = $state(false);

  const lang = $derived(user.language_code);
  const symbol = $derived(
    analyticsData?.currency_symbol || trendsData?.currency_symbol || user.currency_symbol || '$',
  );
  const decimals = $derived(
    analyticsData?.currency_decimals ?? trendsData?.currency_decimals ?? user.currency_decimals ?? 0,
  );
  const displayName = $derived(user.display_name || t(lang, 'nav.defaultUser'));

  let analyticsSeq = 0;
  let trendsSeq = 0;

  async function fetchMonth(targetYear: number, targetMonth: number): Promise<AnalyticsMonth> {
    const [analytics, budgets] = await Promise.all([
      getTransactionAnalytics(targetYear, targetMonth),
      getBudgets(targetYear, targetMonth).catch((err) => {
        if (err instanceof ApiError && err.status === 401) {
          throw err;
        }
        return null;
      }),
    ]);
    return { analytics, budgets };
  }

  function showMonth(loaded: AnalyticsMonth): void {
    analyticsData = loaded.analytics;
    budgetsData = loaded.budgets;
  }

  /** Shows the month as it was last seen, if it was, while the current one loads. */
  async function loadAnalytics(targetYear: number, targetMonth: number): Promise<void> {
    const seq = ++analyticsSeq;
    const view = `${targetYear}-${targetMonth}`;
    const last = analyticsMonths.last(user, view);
    if (last) {
      showMonth(last);
    }
    loading = !last;
    errorMessage = '';

    try {
      const loaded = await analyticsMonths.load(user, view, () => fetchMonth(targetYear, targetMonth));
      if (seq !== analyticsSeq) {
        return;
      }
      showMonth(loaded);
    } catch (err) {
      if (seq !== analyticsSeq) {
        return;
      }
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage = err instanceof Error ? err.message : t(lang, 'dashboard.loadError');
    } finally {
      if (seq === analyticsSeq) {
        loading = false;
      }
    }
  }

  async function loadTrends(monthsCount: 3 | 6 | 12): Promise<void> {
    const seq = ++trendsSeq;
    trendsData = trendRanges.last(user, monthsCount) ?? trendsData;
    try {
      const result = await trendRanges.load(user, monthsCount, () => getTransactionTrends(monthsCount));
      if (seq !== trendsSeq) {
        return;
      }
      trendsData = result;
    } catch (err) {
      if (seq !== trendsSeq) {
        return;
      }
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
      }
    }
  }

  // Both load again after an Undo, which can be tapped while this page is open.
  $effect(() => {
    void toasts.undoCount;
    const [targetYear, targetMonth] = [year, month];
    untrack(() => void loadAnalytics(targetYear, targetMonth));
  });

  $effect(() => {
    void toasts.undoCount;
    const monthsCount = trendMonths;
    untrack(() => void loadTrends(monthsCount));
  });

  function mapBreakdown(items: CategoryBreakdownItem[] | undefined): BreakdownEntry[] {
    if (!items || items.length === 0) {
      return [];
    }
    return items.map((entry, idx) => ({
      name: entry.category_name || `__uncat_${idx}`,
      label: translateCategory(lang, entry.category_name),
      amount: entry.amount,
      percentage: entry.percentage,
      color: categoryColor(idx),
    }));
  }

  const expenseBreakdown = $derived(mapBreakdown(analyticsData?.expense_categories));
  const incomeBreakdown = $derived(mapBreakdown(analyticsData?.income_categories));

  const categoryColorMap = $derived.by(() => {
    const map = new Map<string, string>();
    expenseBreakdown.forEach((entry, idx) => {
      map.set(entry.label, categoryColor(idx));
    });
    return map;
  });

  const dailySeries = $derived(analyticsData?.daily_series ?? []);

  function formatPctDelta(pct: number): string {
    return `${pct >= 0 ? '+' : ''}${pct.toFixed(1)}%`;
  }
</script>

<div class="mb-4">
  <h1 class="text-xl font-bold mb-0">{t(lang, 'analytics.title')}</h1>
  <p class="text-sm text-base-content/60 mb-0">{t(lang, 'analytics.subtitle')}</p>
</div>

<div class="flex items-center justify-between gap-2 mb-4">
  <MonthNav {lang} timezone={user.timezone} bind:year bind:month />

  {#if canShareInLine()}
    <button
      id="share-analytics-btn"
      type="button"
      class="btn btn-sm btn-ghost text-nowrap"
      disabled={loading || !analyticsData}
      onclick={() => {
        if (analyticsData && !loading) {
          shareModalOpen = true;
        }
      }}
    >
      {t(lang, 'analytics.shareCard')}
    </button>
  {/if}
</div>

{#if errorMessage}
  <div class="alert alert-error alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
    <span>{errorMessage}</span>
    <button
      type="button"
      class="btn btn-outline btn-error btn-sm"
      onclick={() => loadAnalytics(year, month)}
    >
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading && !analyticsData}
  <div class="card bg-base-100 shadow-sm mb-4">
    <div class="p-6 py-12 text-center text-base-content/60 flex items-center justify-center gap-2">
      <div class="loading loading-spinner loading-sm text-primary" role="status">
        <span class="sr-only">{t(lang, 'dashboard.loading')}</span>
      </div>
      <span>{t(lang, 'dashboard.loading')}</span>
    </div>
  </div>
{:else if analyticsData}
  <!-- 1. KPI Summary Strip -->
  <AnalyticsKpiStrip
    summary={analyticsData.summary}
    isCurrentMonth={analyticsData.is_current_month}
    {symbol}
    {decimals}
    {lang}
  />

  <!-- 2. Multi-Month Trend Chart -->
  <TrendChart
    trends={trendsData}
    selectedYear={year}
    selectedMonth={month}
    {lang}
    monthsRange={trendMonths}
    onChangeRange={(m) => (trendMonths = m)}
    showAverages={true}
    onSelectMonth={(y, m) => {
      year = y;
      month = m;
    }}
  />

  <!-- 3. Category Breakdown -->
  <SpendingBreakdown
    expenseCategories={expenseBreakdown}
    incomeCategories={incomeBreakdown}
    currencySymbol={symbol}
    decimals={decimals}
    {lang}
    allowToggle={true}
  />

  {#if analyticsData.is_current_month && budgetsData}
    <SafeToSpendCard budgets={budgetsData} {lang} />
  {/if}

  <BudgetStatusCard
    budgets={budgetsData}
    {lang}
    hideAmounts={false}
    showManageLink={true}
  />

  <!-- 4. Cashflow Cumulative Curve -->
  <div class="grid grid-cols-12 gap-4 mb-4">
    <div class="col-span-12">
      <CashflowChartCard
        {dailySeries}
        balance={analyticsData.summary.balance}
        {symbol}
        {decimals}
        {lang}
      />
    </div>
  </div>

  <!-- 5, 6 & 7. Daily Spending Bar Chart + Calendar Heatmap + Weekday vs. Weekend Spending -->
  <DailySpendingSection
    {analyticsData}
    {dailySeries}
    {symbol}
    {decimals}
    {lang}
  />

  <!-- 8 & 9. Category Trend Comparison + Top 5 Largest Expenses -->
  <div class="grid grid-cols-12 gap-4 mb-4">
    <div class="col-span-12 md:col-span-6">
      <div class="card bg-base-100 shadow-sm h-full">
        <div class="p-4">
          <div class="flex items-center justify-between gap-2 mb-4">
            <h2 class="text-base font-semibold mb-0">{t(lang, 'analytics.categoryTrends')}</h2>
            <span class="text-sm text-base-content/60">{t(lang, 'analytics.vs3MoAvg')}</span>
          </div>

          {#if analyticsData.category_trends.length === 0}
            <p class="text-sm text-base-content/60 mb-0">{t(lang, 'analytics.noCategoryTrends')}</p>
          {:else}
            <div class="flex flex-col gap-2">
              {#each analyticsData.category_trends as item (item.category_name)}
                <div class="flex items-center justify-between gap-2 pb-2 border-b border-base-300 last-no-border">
                  <div class="min-w-0">
                    <div class="font-medium text-sm truncate">
                      {translateCategory(lang, item.category_name)}
                    </div>
                    <div class="text-base-content/60 text-xs">
                      {symbol}{formatNumber(item.current_amount, decimals)} · {t(
                        lang,
                        'analytics.vs3MoAvg',
                      )}: {symbol}{formatNumber(item.three_month_avg, decimals)}
                    </div>
                  </div>
                  {#if item.change_pct !== null}
                    <span
                      class="badge badge-soft rounded-full text-nowrap {item.change_pct > 0
                        ? 'badge-error'
                        : item.change_pct < 0
                          ? 'badge-success'
                          : 'badge-ghost'}"
                    >
                      {formatPctDelta(item.change_pct)}
                    </span>
                  {:else}
                    <span class="badge badge-soft badge-ghost rounded-full">—</span>
                  {/if}
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>
    </div>

    <div class="col-span-12 md:col-span-6">
      <div class="card bg-base-100 shadow-sm h-full overflow-hidden">
        <div class="px-4 pt-4 pb-2">
          <h2 class="text-base font-semibold mb-0">{t(lang, 'analytics.topExpenses')}</h2>
        </div>

        {#if analyticsData.top_expenses.length === 0}
          <div class="px-4 pb-4 pt-2">
            <p class="text-sm text-base-content/60 mb-0">{t(lang, 'analytics.noExpenses')}</p>
          </div>
        {:else}
          <div class="flex flex-col">
            {#each analyticsData.top_expenses as tx, idx (tx.id)}
              {@const catLabel = tx.category_name
                ? translateCategory(lang, tx.category_name)
                : t(lang, 'dashboard.uncategorized')}
              {@const dotColor = categoryColorMap.get(catLabel) ?? 'var(--color-error)'}
              {@const txSymbol = tx.currency_symbol || symbol}
              {@const txDecimals = tx.currency_decimals ?? decimals}
              <a
                href="#/transactions/{tx.id}"
                class="flex w-full items-center justify-between gap-2 px-4 py-3 border-b border-base-300 last:border-b-0 bg-base-100 text-base-content hover:bg-base-200 cursor-pointer transition-colors no-underline"
              >
                <div class="flex min-w-0 grow items-center gap-2">
                  <span class="badge badge-sm badge-ghost rounded-full border border-base-300 shrink-0">
                    #{idx + 1}
                  </span>
                  <div class="min-w-0 grow">
                    <div class="flex min-w-0 items-center gap-1">
                      <span
                        class="size-2 rounded-full shrink-0"
                        style="background-color: {dotColor};"
                      ></span>
                      <span class="text-sm font-medium truncate block">
                        {tx.note || catLabel}
                      </span>
                    </div>
                    <div class="text-base-content/60 truncate text-[0.72rem]">
                      {catLabel} · {tx.date}
                    </div>
                  </div>
                </div>

                <span class="font-semibold text-error whitespace-nowrap text-sm shrink-0">
                  -{txSymbol}{formatNumber(tx.amount, txDecimals)}
                </span>
              </a>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  </div>
{/if}

<ShareAnalyticsModal
  open={shareModalOpen}
  {analyticsData}
  {year}
  {month}
  {lang}
  {displayName}
  onClose={() => (shareModalOpen = false)}
/>

<style>
  .last-no-border:last-child {
    border-bottom: none !important;
    padding-bottom: 0 !important;
  }
</style>
