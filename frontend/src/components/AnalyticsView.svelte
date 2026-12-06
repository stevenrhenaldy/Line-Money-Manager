<script lang="ts">
  import { untrack } from 'svelte';
  import {
    buildAnalyticsFlexPayload,
    renderAnalyticsCardDataUrl,
  } from '../lib/analyticsCard';
  import { ApiError, getTransactionAnalytics, getTransactionTrends } from '../lib/api';
  import { formatMonthYear, formatNumber, todayISO } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { canShareTargetPicker, shareFlexMessage } from '../lib/liff';
  import { getResolvedTheme } from '../lib/theme';
  import type {
    AnalyticsResponse,
    AuthUser,
    CategoryBreakdownItem,
    DailyAnalyticsPoint,
    MonthlyTrendsResponse,
    WeekdayStat,
  } from '../lib/types';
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

  const WEEKDAY_KEYS = [
    'analytics.sun',
    'analytics.mon',
    'analytics.tue',
    'analytics.wed',
    'analytics.thu',
    'analytics.fri',
    'analytics.sat',
  ] as const;

  const CASHFLOW_W = 600;
  const CASHFLOW_H = 180;
  const CASHFLOW_PAD_X = 16;
  const CASHFLOW_TOP = 16;
  const CASHFLOW_BOTTOM = 148;
  const CASHFLOW_PLOT_H = CASHFLOW_BOTTOM - CASHFLOW_TOP;
  const CASHFLOW_PLOT_W = CASHFLOW_W - CASHFLOW_PAD_X * 2;

  const DAILY_W = 600;
  const DAILY_H = 180;
  const DAILY_PAD_X = 12;
  const DAILY_TOP = 16;
  const DAILY_BOTTOM = 148;
  const DAILY_PLOT_H = DAILY_BOTTOM - DAILY_TOP;
  const DAILY_PLOT_W = DAILY_W - DAILY_PAD_X * 2;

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

  let shareModalOpen = $state(false);
  let cardPreviewUrl = $state('');
  let shareFeedback = $state<{ type: 'success' | 'info' | 'danger'; message: string } | null>(null);
  let sharingBusy = $state(false);

  const lang = $derived(user.language_code);
  const monthLabel = $derived(formatMonthYear(year, month, lang));
  const symbol = $derived(
    analyticsData?.currency_symbol || trendsData?.currency_symbol || user.currency_symbol || '$',
  );
  const decimals = $derived(
    analyticsData?.currency_decimals ?? trendsData?.currency_decimals ?? user.currency_decimals ?? 0,
  );

  let analyticsSeq = 0;
  let trendsSeq = 0;

  async function loadAnalytics(targetYear: number, targetMonth: number): Promise<void> {
    const seq = ++analyticsSeq;
    loading = true;
    errorMessage = '';

    try {
      const result = await getTransactionAnalytics(targetYear, targetMonth);
      if (seq !== analyticsSeq) {
        return;
      }
      analyticsData = result;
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

  // Cashflow cumulative curve calculations
  const cashflowChart = $derived.by(() => {
    if (dailySeries.length === 0) {
      return null;
    }
    let minVal = 0;
    let maxVal = 0;
    for (const pt of dailySeries) {
      if (pt.cumulative_balance < minVal) {
        minVal = pt.cumulative_balance;
      }
      if (pt.cumulative_balance > maxVal) {
        maxVal = pt.cumulative_balance;
      }
    }
    if (minVal === maxVal) {
      maxVal = minVal + 1;
    }
    const span = maxVal - minVal;
    const yFor = (v: number): number =>
      CASHFLOW_TOP + ((maxVal - v) / span) * CASHFLOW_PLOT_H;
    const n = dailySeries.length;
    const xFor = (idx: number): number =>
      n <= 1 ? CASHFLOW_PAD_X + CASHFLOW_PLOT_W / 2 : CASHFLOW_PAD_X + (idx / (n - 1)) * CASHFLOW_PLOT_W;

    const yZero = yFor(0);
    const coords = dailySeries.map((pt, idx) => ({
      pt,
      x: xFor(idx),
      y: yFor(pt.cumulative_balance),
    }));

    const linePath = coords
      .map((c, idx) => `${idx === 0 ? 'M' : 'L'} ${c.x.toFixed(1)},${c.y.toFixed(1)}`)
      .join(' ');
    const areaPath =
      `${linePath} L ${coords[coords.length - 1].x.toFixed(1)},${yZero.toFixed(1)} ` +
      `L ${coords[0].x.toFixed(1)},${yZero.toFixed(1)} Z`;

    const lastBalance = dailySeries[dailySeries.length - 1].cumulative_balance;
    const isPositive = lastBalance >= 0;
    const midIdx = Math.floor((n - 1) / 2);

    return {
      coords,
      linePath,
      areaPath,
      yZero,
      isPositive,
      strokeColor: isPositive ? '#198754' : '#dc3545',
      midIdx,
    };
  });

  // Daily spending bar chart calculations
  const dailyExpenseStats = $derived.by(() => {
    if (dailySeries.length === 0) {
      return null;
    }
    let maxExpense = 0;
    let peakDay: DailyAnalyticsPoint | null = null;
    for (const pt of dailySeries) {
      if (pt.expense > maxExpense) {
        maxExpense = pt.expense;
        peakDay = pt;
      }
    }
    return {
      maxExpense: maxExpense > 0 ? maxExpense : 1,
      rawMaxExpense: maxExpense,
      peakDay,
    };
  });

  // Calendar heatmap calculations
  const leadingEmptyDays = $derived.by(() => {
    if (!analyticsData) {
      return 0;
    }
    return new Date(analyticsData.year, analyticsData.month - 1, 1).getDay();
  });

  function heatmapTier(expense: number, maxExpense: number): 0 | 1 | 2 | 3 | 4 {
    if (expense <= 0 || maxExpense <= 0) {
      return 0;
    }
    const ratio = expense / maxExpense;
    if (ratio <= 0.25) {
      return 1;
    }
    if (ratio <= 0.5) {
      return 2;
    }
    if (ratio <= 0.75) {
      return 3;
    }
    return 4;
  }

  // Weekday stats ordered Sun..Sat (0..6)
  const orderedWeekdayStats = $derived.by(() => {
    const raw = analyticsData?.weekday_stats ?? [];
    const byDay = new Map<number, WeekdayStat>();
    for (const st of raw) {
      byDay.set(((st.weekday % 7) + 7) % 7, st);
    }
    const ordered: WeekdayStat[] = [];
    for (let d = 0; d < 7; d++) {
      ordered.push(
        byDay.get(d) ?? {
          weekday: d,
          total_expense: 0,
          avg_expense: 0,
          day_count: 0,
        },
      );
    }
    return ordered;
  });

  const maxWeekdayAvg = $derived.by(() => {
    let max = 0;
    for (const st of orderedWeekdayStats) {
      if (st.avg_expense > max) {
        max = st.avg_expense;
      }
    }
    return max > 0 ? max : 1;
  });

  function formatSignedAmount(val: number): string {
    const prefix = val < 0 ? '-' : '';
    return `${prefix}${symbol}${formatNumber(Math.abs(val), decimals)}`;
  }

  function formatCompactSignedAmount(val: number): string {
    const prefix = val > 0 ? '+' : val < 0 ? '-' : '';
    return `${prefix}${symbol}${formatNumber(Math.abs(val), decimals)}`;
  }

  function formatPctDelta(pct: number): string {
    return `${pct >= 0 ? '+' : ''}${pct.toFixed(1)}%`;
  }

  function openShareModal(): void {
    if (!analyticsData || loading) {
      return;
    }
    const displayName = user.display_name || t(lang, 'nav.defaultUser');
    cardPreviewUrl = renderAnalyticsCardDataUrl(
      analyticsData,
      lang,
      displayName,
      getResolvedTheme(),
    );
    shareFeedback = null;
    shareModalOpen = true;
  }

  function closeShareModal(): void {
    shareModalOpen = false;
  }

  function downloadCardPng(): void {
    if (!cardPreviewUrl) {
      return;
    }
    const link = document.createElement('a');
    link.href = cardPreviewUrl;
    link.download = `analytics-${year}-${String(month).padStart(2, '0')}.png`;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
  }

  async function handleShareCard(): Promise<void> {
    if (!analyticsData || sharingBusy) {
      return;
    }
    sharingBusy = true;
    shareFeedback = null;
    try {
      const displayName = user.display_name || t(lang, 'nav.defaultUser');
      const { altText, contents, fallbackText } = buildAnalyticsFlexPayload(
        analyticsData,
        lang,
        displayName,
      );
      const outcome = await shareFlexMessage(altText, contents, fallbackText);
      if (outcome === 'shared') {
        shareFeedback = { type: 'success', message: t(lang, 'analytics.cardShared') };
      } else if (outcome === 'copied') {
        shareFeedback = { type: 'success', message: t(lang, 'analytics.cardCopied') };
      } else {
        shareFeedback = { type: 'info', message: t(lang, 'liff.actionFailed') };
      }
    } catch {
      shareFeedback = { type: 'danger', message: t(lang, 'liff.actionFailed') };
    } finally {
      sharingBusy = false;
    }
  }
</script>

<svelte:window
  onkeydown={(e) => {
    if (shareModalOpen && e.key === 'Escape') {
      closeShareModal();
    }
  }}
/>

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
      onclick={openShareModal}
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
  {@const summary = analyticsData.summary}
  {@const savingsDelta =
    summary.savings_rate !== null && summary.prev_savings_rate !== null
      ? summary.savings_rate - summary.prev_savings_rate
      : null}

  <!-- 1. KPI Summary Strip -->
  <div class="row g-3 mb-3">
    <div class="col-6 col-md-3">
      <div class="card card-compact border-0 shadow-sm h-100">
        <div class="card-body p-3">
          <div class="text-body-secondary small mb-1">{t(lang, 'analytics.savingsRate')}</div>
          <div
            class="fs-5 fw-bold text-truncate"
            class:text-success={summary.savings_rate !== null && summary.savings_rate >= 0}
            class:text-danger={summary.savings_rate !== null && summary.savings_rate < 0}
            class:text-body-secondary={summary.savings_rate === null}
          >
            {summary.savings_rate !== null ? `${summary.savings_rate.toFixed(1)}%` : '—'}
          </div>
          {#if savingsDelta !== null}
            <div class="mt-1 d-flex align-items-center flex-wrap gap-1">
              <span
                class="badge rounded-pill {savingsDelta >= 0
                  ? 'bg-success-subtle text-success'
                  : 'bg-danger-subtle text-danger'}"
              >
                {formatPctDelta(savingsDelta)}
              </span>
              <span class="text-body-secondary" style="font-size: 0.72rem;">
                {t(lang, 'analytics.momChange')}
              </span>
            </div>
          {/if}
        </div>
      </div>
    </div>

    <div class="col-6 col-md-3">
      <div class="card card-compact border-0 shadow-sm h-100">
        <div class="card-body p-3">
          <div class="text-body-secondary small mb-1">{t(lang, 'dashboard.income')}</div>
          <div class="fs-5 fw-bold text-success text-truncate">
            {symbol}{formatNumber(summary.income, decimals)}
          </div>
          {#if summary.income_mom_pct !== null}
            <div class="mt-1 d-flex align-items-center flex-wrap gap-1">
              <span
                class="badge rounded-pill {summary.income_mom_pct >= 0
                  ? 'bg-success-subtle text-success'
                  : 'bg-danger-subtle text-danger'}"
              >
                {formatPctDelta(summary.income_mom_pct)}
              </span>
              <span class="text-body-secondary" style="font-size: 0.72rem;">
                {t(lang, 'analytics.momChange')}
              </span>
            </div>
          {/if}
        </div>
      </div>
    </div>

    <div class="col-6 col-md-3">
      <div class="card card-compact border-0 shadow-sm h-100">
        <div class="card-body p-3">
          <div class="text-body-secondary small mb-1">{t(lang, 'dashboard.expenses')}</div>
          <div class="fs-5 fw-bold text-danger text-truncate">
            {symbol}{formatNumber(summary.expense, decimals)}
          </div>
          {#if summary.expense_mom_pct !== null}
            <div class="mt-1 d-flex align-items-center flex-wrap gap-1">
              <span
                class="badge rounded-pill {summary.expense_mom_pct <= 0
                  ? 'bg-success-subtle text-success'
                  : 'bg-danger-subtle text-danger'}"
              >
                {formatPctDelta(summary.expense_mom_pct)}
              </span>
              <span class="text-body-secondary" style="font-size: 0.72rem;">
                {t(lang, 'analytics.momChange')}
              </span>
            </div>
          {/if}
        </div>
      </div>
    </div>

    <div class="col-6 col-md-3">
      <div class="card card-compact border-0 shadow-sm h-100">
        <div class="card-body p-3">
          <div class="text-body-secondary small mb-1">{t(lang, 'analytics.dailyAvgSpend')}</div>
          <div class="fs-5 fw-bold text-body text-truncate">
            {symbol}{formatNumber(summary.daily_avg_expense, decimals)}
          </div>
          <div class="mt-1 text-body-secondary" style="font-size: 0.72rem;">
            {#if analyticsData.is_current_month && summary.projected_expense !== null}
              {t(lang, 'analytics.projectedSpend')}: {symbol}{formatNumber(summary.projected_expense, decimals)}
            {:else}
              {t(lang, 'analytics.transactionsCount', { count: summary.transaction_count })}
            {/if}
          </div>
        </div>
      </div>
    </div>
  </div>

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

  <!-- 4 & 5. Cashflow Cumulative Curve + Daily Spending Bar Chart -->
  <div class="row g-3 mb-3">
    <div class="col-12">
      <div class="card card-compact border-0 shadow-sm">
        <div class="card-body p-3">
          <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-2">
            <h2 class="h6 fw-semibold mb-0">{t(lang, 'analytics.cumulativeCashflow')}</h2>
            <span
              class="badge rounded-pill {summary.balance >= 0
                ? 'bg-success-subtle text-success'
                : 'bg-danger-subtle text-danger'}"
            >
              {t(lang, 'analytics.netBalance')}: {formatCompactSignedAmount(summary.balance)}
            </span>
          </div>

          {#if !cashflowChart}
            <p class="text-body-secondary small mb-0">{t(lang, 'analytics.noData')}</p>
          {:else}
            <svg
              viewBox="0 0 {CASHFLOW_W} {CASHFLOW_H}"
              width="100%"
              class="d-block"
              role="img"
              aria-label={t(lang, 'analytics.cumulativeCashflow')}
            >
              <defs>
                <linearGradient id="cashflowAreaGrad" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stop-color={cashflowChart.strokeColor} stop-opacity="0.28" />
                  <stop offset="100%" stop-color={cashflowChart.strokeColor} stop-opacity="0.03" />
                </linearGradient>
              </defs>

              <line
                x1={CASHFLOW_PAD_X}
                y1={cashflowChart.yZero}
                x2={CASHFLOW_W - CASHFLOW_PAD_X}
                y2={cashflowChart.yZero}
                stroke="var(--bs-border-color)"
                stroke-width="1"
                stroke-dasharray="4 3"
              />

              <path d={cashflowChart.areaPath} fill="url(#cashflowAreaGrad)" />
              <path
                d={cashflowChart.linePath}
                fill="none"
                stroke={cashflowChart.strokeColor}
                stroke-width="2.5"
                stroke-linecap="round"
                stroke-linejoin="round"
              />

              {#each cashflowChart.coords as item, idx (item.pt.date)}
                <g>
                  <title>{item.pt.date}: {formatSignedAmount(item.pt.cumulative_balance)}</title>
                  <circle
                    cx={item.x}
                    cy={item.y}
                    r={idx === cashflowChart.coords.length - 1 ? 4 : 2.5}
                    fill={cashflowChart.strokeColor}
                    stroke="var(--bs-body-bg)"
                    stroke-width="1.2"
                  />
                </g>
              {/each}

              <text
                x={cashflowChart.coords[0].x}
                y={CASHFLOW_BOTTOM + 18}
                text-anchor="start"
                font-size="11"
                fill="var(--bs-secondary-color)"
              >
                {cashflowChart.coords[0].pt.day}
              </text>
              {#if cashflowChart.coords.length > 2}
                <text
                  x={cashflowChart.coords[cashflowChart.midIdx].x}
                  y={CASHFLOW_BOTTOM + 18}
                  text-anchor="middle"
                  font-size="11"
                  fill="var(--bs-secondary-color)"
                >
                  {cashflowChart.coords[cashflowChart.midIdx].pt.day}
                </text>
              {/if}
              {#if cashflowChart.coords.length > 1}
                <text
                  x={cashflowChart.coords[cashflowChart.coords.length - 1].x}
                  y={CASHFLOW_BOTTOM + 18}
                  text-anchor="end"
                  font-size="11"
                  fill="var(--bs-secondary-color)"
                >
                  {cashflowChart.coords[cashflowChart.coords.length - 1].pt.day}
                </text>
              {/if}
            </svg>
          {/if}
        </div>
      </div>
    </div>

    <div class="col-12">
      <div class="card card-compact border-0 shadow-sm">
        <div class="card-body p-3">
          <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-2">
            <h2 class="h6 fw-semibold mb-0">{t(lang, 'analytics.dailySpending')}</h2>
            {#if dailyExpenseStats?.peakDay && dailyExpenseStats.rawMaxExpense > 0}
              <span class="badge rounded-pill bg-danger-subtle text-danger">
                {t(lang, 'analytics.peakDay')}: {dailyExpenseStats.peakDay.date.slice(5)} · {symbol}{formatNumber(
                  dailyExpenseStats.peakDay.expense,
                  decimals,
                )}
              </span>
            {/if}
          </div>

          {#if !dailyExpenseStats || dailySeries.length === 0}
            <p class="text-body-secondary small mb-0">{t(lang, 'analytics.noData')}</p>
          {:else}
            {@const count = dailySeries.length}
            {@const slotW = DAILY_PLOT_W / count}
            {@const barW = Math.max(3, slotW - 3)}
            <svg
              viewBox="0 0 {DAILY_W} {DAILY_H}"
              width="100%"
              class="d-block"
              role="img"
              aria-label={t(lang, 'analytics.dailySpending')}
            >
              {#each [0, 0.5, 1] as step (step)}
                {@const gy = DAILY_BOTTOM - step * DAILY_PLOT_H}
                <line
                  x1={DAILY_PAD_X}
                  y1={gy}
                  x2={DAILY_W - DAILY_PAD_X}
                  y2={gy}
                  stroke="var(--bs-border-color)"
                  stroke-opacity={step === 0 ? '0.8' : '0.4'}
                  stroke-dasharray={step === 0 ? undefined : '3 3'}
                  stroke-width="1"
                />
              {/each}

              {#each dailySeries as pt, idx (pt.date)}
                {@const barX = DAILY_PAD_X + idx * slotW + (slotW - barW) / 2}
                {@const barH =
                  pt.expense > 0
                    ? Math.max(3, (pt.expense / dailyExpenseStats.maxExpense) * DAILY_PLOT_H)
                    : 0}
                {@const isPeak =
                  dailyExpenseStats.rawMaxExpense > 0 &&
                  pt.day === dailyExpenseStats.peakDay?.day}
                <g>
                  <title>{pt.date}: {symbol}{formatNumber(pt.expense, decimals)}</title>
                  {#if barH > 0}
                    <rect
                      x={barX}
                      y={DAILY_BOTTOM - barH}
                      width={barW}
                      height={barH}
                      rx="2"
                      fill="#dc3545"
                      fill-opacity={isPeak ? '1' : '0.62'}
                    />
                  {:else}
                    <rect
                      x={barX}
                      y={DAILY_BOTTOM - 1}
                      width={barW}
                      height="1"
                      fill="var(--bs-border-color)"
                      fill-opacity="0.5"
                    />
                  {/if}
                </g>

                {#if pt.day === 1 || pt.day === 10 || pt.day === 20 || pt.day === count}
                  <text
                    x={barX + barW / 2}
                    y={DAILY_BOTTOM + 18}
                    text-anchor="middle"
                    font-size="11"
                    font-weight={isPeak ? '700' : '400'}
                    fill={isPeak ? '#dc3545' : 'var(--bs-secondary-color)'}
                  >
                    {pt.day}
                  </text>
                {/if}
              {/each}
            </svg>
          {/if}
        </div>
      </div>
    </div>
  </div>

  <!-- 6 & 7. Spending Calendar Heatmap + Weekday vs. Weekend Spending -->
  <div class="row g-3 mb-3">
    <div class="col-12 col-md-6">
      <div class="card card-compact border-0 shadow-sm h-100">
        <div class="card-body p-3 d-flex flex-column">
          <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-3">
            <h2 class="h6 fw-semibold mb-0">{t(lang, 'analytics.calendarHeatmap')}</h2>
            <div class="d-flex align-items-center gap-1 small text-body-secondary">
              <span style="font-size: 0.72rem;">{t(lang, 'analytics.less')}</span>
              {#each [0, 1, 2, 3, 4] as tier (tier)}
                <span class="heatmap-swatch heatmap-tier-{tier}"></span>
              {/each}
              <span style="font-size: 0.72rem;">{t(lang, 'analytics.more')}</span>
            </div>
          </div>

          {#if dailySeries.length === 0}
            <p class="text-body-secondary small mb-0">{t(lang, 'analytics.noData')}</p>
          {:else}
            {@const maxDailyExp = dailyExpenseStats?.rawMaxExpense ?? 0}
            <div class="heatmap-grid mb-1">
              {#each WEEKDAY_KEYS as key (key)}
                <div class="text-center text-body-secondary fw-medium" style="font-size: 0.72rem;">
                  {t(lang, key)}
                </div>
              {/each}
            </div>

            <div class="heatmap-grid">
              {#each Array(leadingEmptyDays) as _, idx (idx)}
                <div class="heatmap-cell heatmap-empty" aria-hidden="true"></div>
              {/each}

              {#each dailySeries as pt (pt.date)}
                {@const tier = heatmapTier(pt.expense, maxDailyExp)}
                <div
                  class="heatmap-cell heatmap-tier-{tier} border"
                  title="{pt.date}: {symbol}{formatNumber(pt.expense, decimals)}"
                  aria-label="{pt.date}: {symbol}{formatNumber(pt.expense, decimals)}"
                >
                  {pt.day}
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>
    </div>

    <div class="col-12 col-md-6">
      <div class="card card-compact border-0 shadow-sm h-100">
        <div class="card-body p-3 d-flex flex-column">
          <h2 class="h6 fw-semibold mb-2">{t(lang, 'analytics.weekdaySpending')}</h2>

          <div class="d-flex flex-wrap gap-2 mb-3">
            <span class="badge rounded-pill bg-primary-subtle text-primary fw-medium">
              {t(lang, 'analytics.weekdayAvg')}: {symbol}{formatNumber(
                analyticsData.weekday_avg_expense,
                decimals,
              )}
            </span>
            <span class="badge rounded-pill bg-warning-subtle text-warning-emphasis fw-medium">
              {t(lang, 'analytics.weekendAvg')}: {symbol}{formatNumber(
                analyticsData.weekend_avg_expense,
                decimals,
              )}
            </span>
          </div>

          <div class="d-flex flex-column gap-2 my-auto">
            {#each orderedWeekdayStats as st (st.weekday)}
              {@const isWeekend = st.weekday === 0 || st.weekday === 6}
              {@const widthPct = st.avg_expense > 0 ? Math.max(4, (st.avg_expense / maxWeekdayAvg) * 100) : 0}
              <div class="d-flex align-items-center gap-2 small">
                <span class="text-body-secondary fw-medium" style="width: 2.4rem;">
                  {t(lang, WEEKDAY_KEYS[st.weekday])}
                </span>
                <div class="progress flex-grow-1 bg-body-tertiary" style="height: 10px;">
                  <div
                    class="progress-bar"
                    style="width: {widthPct}%; background-color: {isWeekend ? '#fd7e14' : '#0d6efd'};"
                  ></div>
                </div>
                <span class="fw-semibold text-nowrap text-end" style="min-width: 4.5rem;">
                  {symbol}{formatNumber(st.avg_expense, decimals)}
                </span>
              </div>
            {/each}
          </div>
        </div>
      </div>
    </div>
  </div>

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

{#if shareModalOpen}
  <div class="modal-backdrop fade show"></div>
  <div
    id="share-card-modal"
    class="modal fade show d-block"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    aria-labelledby="shareCardModalTitle"
    onclick={(e) => {
      if (e.target === e.currentTarget) {
        closeShareModal();
      }
    }}
    onkeydown={(e) => {
      if (e.key === 'Escape') {
        closeShareModal();
      }
    }}
  >
    <div class="modal-dialog modal-dialog-centered">
      <div class="modal-content">
        <div class="modal-header">
          <h2 class="modal-title fs-5" id="shareCardModalTitle">
            {t(lang, 'analytics.shareCardTitle')}
          </h2>
          <button
            type="button"
            class="btn-close"
            aria-label={t(lang, 'tx.close')}
            onclick={closeShareModal}
          ></button>
        </div>
        <div class="modal-body">
          <img
            src={cardPreviewUrl}
            alt={t(lang, 'analytics.shareCardTitle')}
            class="img-fluid rounded-3 border shadow-sm w-100"
          />
          {#if shareFeedback}
            <div class="alert alert-{shareFeedback.type} py-2 px-3 small mt-3 mb-0" role="alert">
              {shareFeedback.message}
            </div>
          {/if}
        </div>
        <div class="modal-footer">
          <button
            id="download-card-png-btn"
            type="button"
            class="btn btn-outline-secondary btn-sm"
            disabled={!cardPreviewUrl}
            onclick={downloadCardPng}
          >
            {t(lang, 'analytics.downloadPng')}
          </button>
          <button
            id="share-card-line-btn"
            type="button"
            class="btn btn-primary btn-sm"
            disabled={sharingBusy || !analyticsData}
            onclick={handleShareCard}
          >
            {#if sharingBusy}
              <span class="spinner-border spinner-border-sm me-1" role="status" aria-hidden="true"></span>
            {/if}
            {canShareTargetPicker()
              ? t(lang, 'analytics.shareToLine')
              : t(lang, 'analytics.copySummary')}
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}

<style>
  .heatmap-grid {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 0.35rem;
  }

  .heatmap-cell {
    aspect-ratio: 1 / 1;
    border-radius: 0.35rem;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 0.75rem;
    font-weight: 500;
    user-select: none;
  }

  .heatmap-empty {
    background-color: transparent;
  }

  .heatmap-swatch {
    width: 10px;
    height: 10px;
    border-radius: 2px;
    display: inline-block;
    border: 1px solid var(--bs-border-color);
  }

  .heatmap-tier-0 {
    background-color: rgba(128, 128, 128, 0.12);
    color: var(--bs-secondary-color);
  }

  .heatmap-tier-1 {
    background-color: rgba(32, 201, 151, 0.24);
    color: var(--bs-body-color);
  }

  .heatmap-tier-2 {
    background-color: rgba(32, 201, 151, 0.48);
    color: var(--bs-body-color);
  }

  .heatmap-tier-3 {
    background-color: rgba(25, 135, 84, 0.75);
    color: #fff;
  }

  .heatmap-tier-4 {
    background-color: rgba(25, 135, 84, 0.95);
    color: #fff;
  }

  .last-no-border:last-child {
    border-bottom: none !important;
    padding-bottom: 0 !important;
  }
</style>
