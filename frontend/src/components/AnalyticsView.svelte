<script lang="ts">
  import { untrack } from 'svelte';
  import {
    ApiError,
    getBudgets,
    getTransactionAnalytics,
    getTransactionTrends,
  } from '../lib/api';
  import { formatMonthYear, formatNumber, todayISO } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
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
  import SpendingBreakdown, { type BreakdownEntry } from './SpendingBreakdown.svelte';
  import TrendChart from './TrendChart.svelte';

  const BREAKDOWN_PALETTE = [
    '#0d6efd',
    '#dc3545',
    '#fd7e14',
    '#198754',
    '#6f42c1',
    '#20c997',
    '#6c757d',
  ];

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
  const monthLabel = $derived(formatMonthYear(year, month, lang));
  const symbol = $derived(
    analyticsData?.currency_symbol || trendsData?.currency_symbol || user.currency_symbol || '$',
  );
  const decimals = $derived(
    analyticsData?.currency_decimals ?? trendsData?.currency_decimals ?? user.currency_decimals ?? 0,
  );
  const displayName = $derived(user.display_name || t(lang, 'nav.defaultUser'));

  let analyticsSeq = 0;
  let trendsSeq = 0;

  async function loadAnalytics(targetYear: number, targetMonth: number): Promise<void> {
    const seq = ++analyticsSeq;
    loading = true;
    errorMessage = '';

    try {
      const [result, budgetsResult] = await Promise.all([
        getTransactionAnalytics(targetYear, targetMonth),
        getBudgets(targetYear, targetMonth).catch((err) => {
          if (err instanceof ApiError && err.status === 401) {
            throw err;
          }
          return null;
        }),
      ]);
      if (seq !== analyticsSeq) {
        return;
      }
      analyticsData = result;
      budgetsData = budgetsResult;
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
    try {
      const result = await getTransactionTrends(monthsCount);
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

  $effect(() => {
    void loadAnalytics(year, month);
  });

  $effect(() => {
    void loadTrends(trendMonths);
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

  function mapBreakdown(items: CategoryBreakdownItem[] | undefined): BreakdownEntry[] {
    if (!items || items.length === 0) {
      return [];
    }
    return items.map((entry, idx) => ({
      name: entry.category_name || `__uncat_${idx}`,
      label: translateCategory(lang, entry.category_name),
      amount: entry.amount,
      percentage: entry.percentage,
      color: BREAKDOWN_PALETTE[idx % BREAKDOWN_PALETTE.length],
    }));
  }

  const expenseBreakdown = $derived(mapBreakdown(analyticsData?.expense_categories));
  const incomeBreakdown = $derived(mapBreakdown(analyticsData?.income_categories));

  const categoryColorMap = $derived.by(() => {
    const map = new Map<string, string>();
    expenseBreakdown.forEach((entry, idx) => {
      map.set(entry.label, BREAKDOWN_PALETTE[idx % BREAKDOWN_PALETTE.length]);
    });
    return map;
  });

  const dailySeries = $derived(analyticsData?.daily_series ?? []);

  function formatPctDelta(pct: number): string {
    return `${pct >= 0 ? '+' : ''}${pct.toFixed(1)}%`;
  }
</script>

<div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-3">
  <div>
    <h1 class="h4 fw-bold mb-0">{t(lang, 'analytics.title')}</h1>
    <p class="small text-body-secondary mb-0">{t(lang, 'analytics.subtitle')}</p>
  </div>

  <div class="d-flex align-items-center gap-2 flex-wrap">
    <div class="btn-group" role="group" aria-label={t(lang, 'dashboard.monthNav')}>
      <button
        type="button"
        class="btn btn-outline-secondary btn-sm px-3"
        aria-label={t(lang, 'analytics.prevMonth')}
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
        aria-label={t(lang, 'analytics.nextMonth')}
        onclick={nextMonth}
      >
        &gt;
      </button>
    </div>

    <button
      id="share-analytics-btn"
      type="button"
      class="btn btn-outline-primary btn-sm text-nowrap"
      disabled={loading || !analyticsData}
      onclick={() => {
        if (analyticsData && !loading) {
          shareModalOpen = true;
        }
      }}
    >
      {t(lang, 'analytics.shareCard')}
    </button>
  </div>
</div>

{#if errorMessage}
  <div class="alert alert-danger d-flex align-items-center justify-content-between gap-2 mb-3" role="alert">
    <span>{errorMessage}</span>
    <button
      type="button"
      class="btn btn-outline-danger btn-sm"
      onclick={() => loadAnalytics(year, month)}
    >
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading && !analyticsData}
  <div class="card card-compact border-0 shadow-sm mb-3">
    <div class="card-body py-5 text-center text-body-secondary">
      <div class="spinner-border spinner-border-sm text-primary me-2" role="status">
        <span class="visually-hidden">{t(lang, 'dashboard.loading')}</span>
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

  <BudgetStatusCard
    budgets={budgetsData}
    {lang}
    hideAmounts={false}
    showManageLink={true}
  />

  <!-- 4. Cashflow Cumulative Curve -->
  <div class="row g-3 mb-3">
    <div class="col-12">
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
  <div class="row g-3 mb-3">
    <div class="col-12 col-md-6">
      <div class="card card-compact border-0 shadow-sm h-100">
        <div class="card-body p-3">
          <div class="d-flex align-items-center justify-content-between gap-2 mb-3">
            <h2 class="h6 fw-semibold mb-0">{t(lang, 'analytics.categoryTrends')}</h2>
            <span class="small text-body-secondary">{t(lang, 'analytics.vs3MoAvg')}</span>
          </div>

          {#if analyticsData.category_trends.length === 0}
            <p class="text-body-secondary small mb-0">{t(lang, 'analytics.noCategoryTrends')}</p>
          {:else}
            <div class="d-flex flex-column gap-2">
              {#each analyticsData.category_trends as item (item.category_name)}
                <div class="d-flex align-items-center justify-content-between gap-2 pb-2 border-bottom border-opacity-50 last-no-border">
                  <div class="min-w-0">
                    <div class="fw-medium small text-truncate">
                      {translateCategory(lang, item.category_name)}
                    </div>
                    <div class="text-body-secondary" style="font-size: 0.75rem;">
                      {symbol}{formatNumber(item.current_amount, decimals)} · {t(
                        lang,
                        'analytics.vs3MoAvg',
                      )}: {symbol}{formatNumber(item.three_month_avg, decimals)}
                    </div>
                  </div>
                  {#if item.change_pct !== null}
                    <span
                      class="badge rounded-pill text-nowrap {item.change_pct > 0
                        ? 'bg-danger-subtle text-danger'
                        : item.change_pct < 0
                          ? 'bg-success-subtle text-success'
                          : 'bg-secondary-subtle text-body-secondary'}"
                    >
                      {formatPctDelta(item.change_pct)}
                    </span>
                  {:else}
                    <span class="badge rounded-pill bg-secondary-subtle text-body-secondary">—</span>
                  {/if}
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>
    </div>

    <div class="col-12 col-md-6">
      <div class="card card-compact border-0 shadow-sm h-100 overflow-hidden">
        <div class="card-body p-3 pb-2">
          <h2 class="h6 fw-semibold mb-0">{t(lang, 'analytics.topExpenses')}</h2>
        </div>

        {#if analyticsData.top_expenses.length === 0}
          <div class="card-body pt-2">
            <p class="text-body-secondary small mb-0">{t(lang, 'analytics.noExpenses')}</p>
          </div>
        {:else}
          <div class="list-group list-group-flush">
            {#each analyticsData.top_expenses as tx, idx (tx.id)}
              {@const catLabel = tx.category_name
                ? translateCategory(lang, tx.category_name)
                : t(lang, 'dashboard.uncategorized')}
              {@const dotColor = categoryColorMap.get(catLabel) ?? '#dc3545'}
              {@const txSymbol = tx.currency_symbol || symbol}
              {@const txDecimals = tx.currency_decimals ?? decimals}
              <a
                href="#/transactions/{tx.id}"
                class="list-group-item list-group-item-action bg-body text-body px-3 py-2 d-flex align-items-center justify-content-between gap-2 text-decoration-none"
              >
                <div class="d-flex align-items-center gap-2 flex-grow-1" style="min-width: 0;">
                  <span class="badge rounded-pill bg-body-secondary text-body-secondary border flex-shrink-0">
                    #{idx + 1}
                  </span>
                  <div class="flex-grow-1" style="min-width: 0;">
                    <div class="d-flex align-items-center gap-1" style="min-width: 0;">
                      <span
                        class="rounded-circle flex-shrink-0"
                        style="width: 8px; height: 8px; background-color: {dotColor};"
                      ></span>
                      <span class="small fw-medium text-truncate d-block">
                        {tx.note || catLabel}
                      </span>
                    </div>
                    <div class="text-body-secondary text-truncate" style="font-size: 0.72rem;">
                      {catLabel} · {tx.date}
                    </div>
                  </div>
                </div>

                <span class="fw-semibold text-danger text-nowrap small flex-shrink-0">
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
