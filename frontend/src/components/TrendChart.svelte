<script lang="ts">
  import { formatMonthYear, formatNumber } from '../lib/format';
  import { t } from '../lib/i18n';
  import type { MonthlyTrendPoint, MonthlyTrendsResponse } from '../lib/types';

  interface Props {
    trends: MonthlyTrendsResponse | null;
    selectedYear: number;
    selectedMonth: number;
    lang: string;
    onSelectMonth: (year: number, month: number) => void;
  }

  let { trends, selectedYear, selectedMonth, lang, onSelectMonth }: Props = $props();

  const SVG_WIDTH = 600;
  const SVG_HEIGHT = 180;
  const PADDING_X = 12;
  const CHART_TOP = 16;
  const CHART_BOTTOM = 148;
  const CHART_HEIGHT = CHART_BOTTOM - CHART_TOP;
  const CHART_WIDTH = SVG_WIDTH - PADDING_X * 2;
  const MIN_BAR_HEIGHT = 4;
  const GRID_STEPS = [0, 0.33, 0.67, 1];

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

  function buildTooltip(pt: MonthlyTrendPoint): string {
    const title = formatMonthYear(pt.year, pt.month, lang);
    const inc = `${t(lang, 'dashboard.income')}: ${symbol}${formatNumber(pt.income, decimals)}`;
    const exp = `${t(lang, 'dashboard.expenses')}: ${symbol}${formatNumber(pt.expense, decimals)}`;
    return `${title}\n${inc}\n${exp}`;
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
  <div class="card card-compact border-0 shadow-sm mb-3">
    <div class="card-body p-3">
      <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-2">
        <h2 class="h6 fw-semibold mb-0">{t(lang, 'dashboard.trendTitle')}</h2>
        <div class="d-flex align-items-center gap-3 small text-body-secondary">
          <span class="d-inline-flex align-items-center gap-1">
            <span
              class="rounded-1 d-inline-block"
              style="width: 10px; height: 10px; background-color: #198754;"
            ></span>
            <span>{t(lang, 'dashboard.income')}</span>
          </span>
          <span class="d-inline-flex align-items-center gap-1">
            <span
              class="rounded-1 d-inline-block"
              style="width: 10px; height: 10px; background-color: #dc3545;"
            ></span>
            <span>{t(lang, 'dashboard.expenses')}</span>
          </span>
        </div>
      </div>

      <svg
        viewBox="0 0 {SVG_WIDTH} {SVG_HEIGHT}"
        width="100%"
        class="d-block"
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
            stroke="var(--bs-border-color)"
            stroke-opacity={step === 0 ? '0.8' : '0.45'}
            stroke-dasharray={step === 0 ? undefined : '3 3'}
            stroke-width="1"
          />
        {/each}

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
              fill={isSelected ? 'var(--bs-primary)' : 'transparent'}
              fill-opacity={isSelected ? '0.12' : '0'}
              stroke={isSelected ? 'var(--bs-primary)' : 'none'}
              stroke-opacity={isSelected ? '0.35' : '0'}
              stroke-width="1"
            />
            {#if incH > 0}
              <path
                d={roundedTopBarPath(incX, incY, barWidth, incH)}
                fill="#198754"
              />
            {/if}
            {#if expH > 0}
              <path
                d={roundedTopBarPath(expX, expY, barWidth, expH)}
                fill="#dc3545"
              />
            {/if}
            <text
              x={centerX}
              y={CHART_BOTTOM + 18}
              text-anchor="middle"
              font-size="12"
              font-weight={isSelected ? '700' : '500'}
              fill={isSelected ? 'var(--bs-primary)' : 'var(--bs-secondary-color)'}
            >
              {formatShortMonth(pt)}
            </text>
          </g>
        {/each}
      </svg>
    </div>
  </div>
{/if}
