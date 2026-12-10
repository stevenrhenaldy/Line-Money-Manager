<script lang="ts">
  import { formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import type {
    AnalyticsResponse,
    DailyAnalyticsPoint,
    WeekdayStat,
  } from '../../lib/types';

  const WEEKDAY_KEYS = [
    'analytics.sun',
    'analytics.mon',
    'analytics.tue',
    'analytics.wed',
    'analytics.thu',
    'analytics.fri',
    'analytics.sat',
  ] as const;

  const DAILY_W = 600;
  const DAILY_H = 180;
  const DAILY_PAD_X = 12;
  const DAILY_TOP = 16;
  const DAILY_BOTTOM = 148;
  const DAILY_PLOT_H = DAILY_BOTTOM - DAILY_TOP;
  const DAILY_PLOT_W = DAILY_W - DAILY_PAD_X * 2;

  interface Props {
    analyticsData: AnalyticsResponse;
    dailySeries: DailyAnalyticsPoint[];
    symbol: string;
    decimals: number;
    lang: string;
  }

  let { analyticsData, dailySeries, symbol, decimals, lang }: Props = $props();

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

  const leadingEmptyDays = $derived.by(() => {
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

  const orderedWeekdayStats = $derived.by(() => {
    const raw = analyticsData.weekday_stats ?? [];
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
</script>

<!-- Daily Spending Bar Chart -->
<div class="grid grid-cols-12 gap-4 mb-4">
  <div class="col-span-12">
    <div class="card bg-base-100 shadow-sm">
      <div class="p-4">
        <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
          <h2 class="text-base font-semibold mb-0">{t(lang, 'analytics.dailySpending')}</h2>
          {#if dailyExpenseStats?.peakDay && dailyExpenseStats.rawMaxExpense > 0}
            <span class="badge badge-soft badge-error rounded-full">
              {t(lang, 'analytics.peakDay')}: {dailyExpenseStats.peakDay.date.slice(5)} · {symbol}{formatNumber(
                dailyExpenseStats.peakDay.expense,
                decimals,
              )}
            </span>
          {/if}
        </div>

        {#if !dailyExpenseStats || dailySeries.length === 0}
          <p class="text-sm text-base-content/60 mb-0">{t(lang, 'analytics.noData')}</p>
        {:else}
          {@const count = dailySeries.length}
          {@const slotW = DAILY_PLOT_W / count}
          {@const barW = Math.max(3, slotW - 3)}
          <svg
            viewBox="0 0 {DAILY_W} {DAILY_H}"
            width="100%"
            class="block"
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
                stroke="var(--color-base-300)"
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
                    fill="var(--color-error)"
                    fill-opacity={isPeak ? '1' : '0.62'}
                  />
                {:else}
                  <rect
                    x={barX}
                    y={DAILY_BOTTOM - 1}
                    width={barW}
                    height="1"
                    fill="var(--color-base-300)"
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
                  fill={isPeak ? 'var(--color-error)' : 'color-mix(in oklab, var(--color-base-content) 60%, transparent)'}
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

<!-- Spending Calendar Heatmap + Weekday vs. Weekend Spending -->
<div class="grid grid-cols-12 gap-4 mb-4">
  <div class="col-span-12 md:col-span-6">
    <div class="card bg-base-100 shadow-sm h-full">
      <div class="p-4 flex flex-col">
        <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
          <h2 class="text-base font-semibold mb-0">{t(lang, 'analytics.calendarHeatmap')}</h2>
          <div class="flex items-center gap-1 text-sm text-base-content/60">
            <span style="font-size: 0.72rem;">{t(lang, 'analytics.less')}</span>
            {#each [0, 1, 2, 3, 4] as tier (tier)}
              <span class="heatmap-swatch heatmap-tier-{tier}"></span>
            {/each}
            <span style="font-size: 0.72rem;">{t(lang, 'analytics.more')}</span>
          </div>
        </div>

        {#if dailySeries.length === 0}
          <p class="text-sm text-base-content/60 mb-0">{t(lang, 'analytics.noData')}</p>
        {:else}
          {@const maxDailyExp = dailyExpenseStats?.rawMaxExpense ?? 0}
          <div class="heatmap-grid mb-1">
            {#each WEEKDAY_KEYS as key (key)}
              <div class="text-center text-base-content/60 font-medium" style="font-size: 0.72rem;">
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
                class="heatmap-cell heatmap-tier-{tier} border border-base-300"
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

  <div class="col-span-12 md:col-span-6">
    <div class="card bg-base-100 shadow-sm h-full">
      <div class="p-4 flex flex-col">
        <h2 class="text-base font-semibold mb-2">{t(lang, 'analytics.weekdaySpending')}</h2>

        <div class="flex flex-wrap gap-2 mb-4">
          <span class="badge badge-soft badge-primary rounded-full font-medium">
            {t(lang, 'analytics.weekdayAvg')}: {symbol}{formatNumber(
              analyticsData.weekday_avg_expense,
              decimals,
            )}
          </span>
          <span class="badge badge-soft badge-warning rounded-full font-medium">
            {t(lang, 'analytics.weekendAvg')}: {symbol}{formatNumber(
              analyticsData.weekend_avg_expense,
              decimals,
            )}
          </span>
        </div>

        <div class="flex flex-col gap-2 my-auto">
          {#each orderedWeekdayStats as st (st.weekday)}
            {@const isWeekend = st.weekday === 0 || st.weekday === 6}
            {@const widthPct = st.avg_expense > 0 ? Math.max(4, (st.avg_expense / maxWeekdayAvg) * 100) : 0}
            <div class="flex items-center gap-2 text-sm">
              <span class="text-base-content/60 font-medium" style="width: 2.4rem;">
                {t(lang, WEEKDAY_KEYS[st.weekday])}
              </span>
              <div class="flex grow overflow-hidden rounded-full bg-base-200" style="height: 10px;">
                <div
                  class="h-full rounded-full"
                  style="width: {widthPct}%; background-color: {isWeekend ? 'var(--color-accent)' : 'var(--color-primary)'};"
                ></div>
              </div>
              <span class="font-semibold whitespace-nowrap text-end" style="min-width: 4.5rem;">
                {symbol}{formatNumber(st.avg_expense, decimals)}
              </span>
            </div>
          {/each}
        </div>
      </div>
    </div>
  </div>
</div>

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
    border: 1px solid var(--color-base-300);
  }

  .heatmap-tier-0 {
    background-color: color-mix(in oklab, var(--color-base-content) 12%, transparent);
    color: color-mix(in oklab, var(--color-base-content) 60%, transparent);
  }

  .heatmap-tier-1 {
    background-color: rgba(32, 201, 151, 0.24);
    color: var(--color-base-content);
  }

  .heatmap-tier-2 {
    background-color: rgba(32, 201, 151, 0.48);
    color: var(--color-base-content);
  }

  .heatmap-tier-3 {
    background-color: color-mix(in oklab, var(--color-success) 75%, transparent);
    color: var(--color-success-content);
  }

  .heatmap-tier-4 {
    background-color: color-mix(in oklab, var(--color-success) 95%, transparent);
    color: var(--color-success-content);
  }
</style>
