<script lang="ts">
  import { fitText } from '../lib/fitText';
  import { formatMonthYear, formatNumber } from '../lib/format';
  import { t } from '../lib/i18n';
  import type { MonthlyTrendPoint, MonthlyTrendsResponse } from '../lib/types';

  interface Props {
    trends: MonthlyTrendsResponse | null;
    selectedYear: number;
    selectedMonth: number;
    lang: string;
    onSelectMonth: (year: number, month: number) => void;
    monthsRange?: 3 | 6 | 12;
    onChangeRange?: (months: 3 | 6 | 12) => void;
    showAverages?: boolean;
  }

  let {
    trends,
    selectedYear,
    selectedMonth,
    lang,
    onSelectMonth,
    monthsRange = 6,
    onChangeRange,
    showAverages = false,
  }: Props = $props();

  const SVG_WIDTH = 600;
  const SVG_HEIGHT = 180;
  const PADDING_X = 12;
  const CHART_TOP = 16;
  const CHART_BOTTOM = 148;
  const CHART_HEIGHT = CHART_BOTTOM - CHART_TOP;
  const CHART_WIDTH = SVG_WIDTH - PADDING_X * 2;
  const NET_PADDING_Y = 8;
  const MIN_BAR_HEIGHT = 4;
  const GRID_STEPS = [0, 0.33, 0.67, 1];
  const RANGE_OPTIONS: (3 | 6 | 12)[] = [3, 6, 12];

  const locale = $derived(lang === 'zh-TW' ? 'zh-TW' : lang === 'id' ? 'id-ID' : 'en-US');
  const months = $derived(trends?.months ?? []);
  const symbol = $derived(trends?.currency_symbol || '$');
  const decimals = $derived(trends?.currency_decimals ?? 0);

  const maxAmount = $derived.by(() => {
    let max = 0;
    for (const pt of months) {
      if (pt.income > max) {
        max = pt.income;
      }
      if (pt.expense > max) {
        max = pt.expense;
      }
    }
    return max > 0 ? max : 1;
  });

  const netRange = $derived.by(() => {
    let min = 0;
    let max = 0;
    for (const pt of months) {
      if (pt.balance < min) {
        min = pt.balance;
      }
      if (pt.balance > max) {
        max = pt.balance;
      }
    }
    return { min, max };
  });

  function netY(balance: number): number {
    const usableHeight = CHART_HEIGHT - NET_PADDING_Y * 2;
    const bottomY = CHART_BOTTOM - NET_PADDING_Y;
    const span = netRange.max - netRange.min;
    if (span <= 0) {
      return bottomY;
    }
    const ratio = (balance - netRange.min) / span;
    return bottomY - ratio * usableHeight;
  }

  const avgIncome = $derived.by(() => {
    if (months.length === 0) {
      return 0;
    }
    return months.reduce((sum, pt) => sum + pt.income, 0) / months.length;
  });

  const avgExpense = $derived.by(() => {
    if (months.length === 0) {
      return 0;
    }
    return months.reduce((sum, pt) => sum + pt.expense, 0) / months.length;
  });

  const avgNet = $derived.by(() => {
    if (months.length === 0) {
      return 0;
    }
    return months.reduce((sum, pt) => sum + pt.balance, 0) / months.length;
  });

  const avgIncomeText = $derived(`${symbol}${formatNumber(avgIncome, decimals)}`);
  const avgExpenseText = $derived(`${symbol}${formatNumber(avgExpense, decimals)}`);
  const avgNetText = $derived(formatSignedAmount(avgNet));

  function barHeight(value: number): number {
    if (value <= 0) {
      return 0;
    }
    return Math.max(MIN_BAR_HEIGHT, (value / maxAmount) * CHART_HEIGHT);
  }

  function roundedTopBarPath(x: number, y: number, w: number, h: number, r = 4): string {
    if (h <= 0) {
      return '';
    }
    const radius = Math.min(r, w / 2, h / 2);
    return (
      `M ${x},${y + h} ` +
      `L ${x},${y + radius} ` +
      `Q ${x},${y} ${x + radius},${y} ` +
      `L ${x + w - radius},${y} ` +
      `Q ${x + w},${y} ${x + w},${y + radius} ` +
      `L ${x + w},${y + h} Z`
    );
  }

  function formatShortMonth(pt: MonthlyTrendPoint): string {
    return new Intl.DateTimeFormat(locale, { month: 'short' }).format(
      new Date(pt.year, pt.month - 1, 1),
    );
  }

  function formatSignedAmount(value: number): string {
    return `${value < 0 ? '-' : ''}${symbol}${formatNumber(Math.abs(value), decimals)}`;
  }

  function buildTooltip(pt: MonthlyTrendPoint): string {
    const title = formatMonthYear(pt.year, pt.month, lang);
    const inc = `${t(lang, 'dashboard.income')}: ${symbol}${formatNumber(pt.income, decimals)}`;
    const exp = `${t(lang, 'dashboard.expenses')}: ${symbol}${formatNumber(pt.expense, decimals)}`;
    const net = `${t(lang, 'analytics.netBalance')}: ${formatSignedAmount(pt.balance)}`;
    return `${title}\n${inc}\n${exp}\n${net}`;
  }

  function handleColumnKeydown(event: KeyboardEvent, pt: MonthlyTrendPoint): void {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      onSelectMonth(pt.year, pt.month);
    }
  }
</script>

{#if trends && months.length > 0}
  {@const count = months.length}
  {@const colWidth = CHART_WIDTH / count}
  {@const barWidth = Math.min(22, Math.max(10, (colWidth - 28) / 2))}
  {@const barGap = 4}
  {@const netPoints = months.map((pt, idx) => ({
    key: `${pt.year}-${pt.month}`,
    x: PADDING_X + idx * colWidth + colWidth / 2,
    y: netY(pt.balance),
  }))}
  {@const polylinePoints = netPoints.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ')}
  <div class="card bg-base-100 shadow-sm mb-4">
    <div class="p-4">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
        <h2 class="text-base font-semibold mb-0">{t(lang, 'dashboard.trendTitle')}</h2>

        <div class="flex flex-wrap items-center gap-4">
          <div class="flex flex-wrap items-center gap-4 text-sm text-base-content/60">
            <span class="inline-flex items-center gap-1">
              <span
                class="rounded-sm inline-block"
                style="width: 10px; height: 10px; background-color: var(--color-success);"
              ></span>
              <span>{t(lang, 'dashboard.income')}</span>
            </span>
            <span class="inline-flex items-center gap-1">
              <span
                class="rounded-sm inline-block"
                style="width: 10px; height: 10px; background-color: var(--color-error);"
              ></span>
              <span>{t(lang, 'dashboard.expenses')}</span>
            </span>
            <span class="inline-flex items-center gap-1">
              <span
                class="rounded-full inline-block"
                style="width: 8px; height: 8px; background-color: var(--color-primary);"
              ></span>
              <span>{t(lang, 'analytics.netBalance')}</span>
            </span>
          </div>

          {#if onChangeRange}
            <div class="join" role="group" aria-label={t(lang, 'dashboard.trendTitle')}>
              {#each RANGE_OPTIONS as option (option)}
                <button
                  type="button"
                  class="btn btn-sm join-item"
                  class:btn-primary={monthsRange === option}
                  aria-pressed={monthsRange === option}
                  onclick={() => onChangeRange(option)}
                >
                  {t(lang, `analytics.range${option}m`)}
                </button>
              {/each}
            </div>
          {/if}
        </div>
      </div>

      <svg
        viewBox="0 0 {SVG_WIDTH} {SVG_HEIGHT}"
        width="100%"
        class="block"
        role="img"
        aria-label={t(lang, 'dashboard.trendTitle')}
      >
        {#each GRID_STEPS as step (step)}
          {@const lineY = CHART_BOTTOM - step * CHART_HEIGHT}
          <line
            x1={PADDING_X}
            y1={lineY}
            x2={SVG_WIDTH - PADDING_X}
            y2={lineY}
            stroke="var(--color-base-300)"
            stroke-opacity={step === 0 ? '0.8' : '0.45'}
            stroke-dasharray={step === 0 ? undefined : '3 3'}
            stroke-width="1"
          />
        {/each}

        {#if netRange.min < 0 && netRange.max > 0}
          {@const zeroY = netY(0)}
          <line
            x1={PADDING_X}
            y1={zeroY}
            x2={SVG_WIDTH - PADDING_X}
            y2={zeroY}
            stroke="var(--color-primary)"
            stroke-opacity="0.3"
            stroke-dasharray="2 3"
            stroke-width="1"
          />
        {/if}

        {#each months as pt, idx (`${pt.year}-${pt.month}`)}
          {@const colX = PADDING_X + idx * colWidth}
          {@const centerX = colX + colWidth / 2}
          {@const isSelected = pt.year === selectedYear && pt.month === selectedMonth}
          {@const incH = barHeight(pt.income)}
          {@const expH = barHeight(pt.expense)}
          {@const incX = centerX - barWidth - barGap / 2}
          {@const expX = centerX + barGap / 2}
          {@const incY = CHART_BOTTOM - incH}
          {@const expY = CHART_BOTTOM - expH}
          <g
            role="button"
            tabindex="0"
            aria-label={formatMonthYear(pt.year, pt.month, lang)}
            aria-pressed={isSelected}
            style="cursor: pointer;"
            onclick={() => onSelectMonth(pt.year, pt.month)}
            onkeydown={(event) => handleColumnKeydown(event, pt)}
          >
            <title>{buildTooltip(pt)}</title>
            <rect
              x={colX + 4}
              y={CHART_TOP - 8}
              width={Math.max(0, colWidth - 8)}
              height={CHART_HEIGHT + 34}
              rx="8"
              fill={isSelected ? 'var(--color-primary)' : 'transparent'}
              fill-opacity={isSelected ? '0.12' : '0'}
              stroke={isSelected ? 'var(--color-primary)' : 'none'}
              stroke-opacity={isSelected ? '0.35' : '0'}
              stroke-width="1"
            />
            {#if incH > 0}
              <path
                d={roundedTopBarPath(incX, incY, barWidth, incH)}
                fill="var(--color-success)"
              />
            {/if}
            {#if expH > 0}
              <path
                d={roundedTopBarPath(expX, expY, barWidth, expH)}
                fill="var(--color-error)"
              />
            {/if}
            <text
              x={centerX}
              y={CHART_BOTTOM + 18}
              text-anchor="middle"
              font-size={count > 8 ? '11' : '12'}
              font-weight={isSelected ? '700' : '500'}
              fill={isSelected ? 'var(--color-primary)' : 'color-mix(in oklab, var(--color-base-content) 60%, transparent)'}
            >
              {formatShortMonth(pt)}
            </text>
          </g>
        {/each}

        {#if netPoints.length > 1}
          <polyline
            fill="none"
            stroke="var(--color-primary)"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            points={polylinePoints}
            style="pointer-events: none;"
          />
        {/if}

        {#each netPoints as pt (pt.key)}
          <circle
            cx={pt.x}
            cy={pt.y}
            r="3.5"
            fill="var(--color-primary)"
            stroke="var(--color-base-100)"
            stroke-width="1.5"
            style="pointer-events: none;"
          />
        {/each}
      </svg>

      {#if showAverages}
        <div
          class="grid grid-cols-12 gap-2 text-center border-t border-base-300 pt-2 mt-2"
          use:fitText={{ text: `${avgIncomeText} ${avgExpenseText} ${avgNetText}` }}
        >
          <div class="col-span-4 min-w-0">
            <div class="text-xs text-base-content/60">{t(lang, 'analytics.avgIncome')}</div>
            <div class="font-semibold text-success text-sm amount" data-fit-text>
              {avgIncomeText}
            </div>
          </div>
          <div class="col-span-4 min-w-0">
            <div class="text-xs text-base-content/60">{t(lang, 'analytics.avgExpense')}</div>
            <div class="font-semibold text-error text-sm amount" data-fit-text>
              {avgExpenseText}
            </div>
          </div>
          <div class="col-span-4 min-w-0">
            <div class="text-xs text-base-content/60">{t(lang, 'analytics.avgNet')}</div>
            <div
              class="font-semibold text-sm amount"
              class:text-primary={avgNet >= 0}
              class:text-error={avgNet < 0}
              data-fit-text
            >
              {avgNetText}
            </div>
          </div>
        </div>
      {/if}
    </div>
  </div>
{/if}
