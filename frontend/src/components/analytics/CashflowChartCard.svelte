<script lang="ts">
  import { formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import type { DailyAnalyticsPoint } from '../../lib/types';

  const CASHFLOW_W = 600;
  const CASHFLOW_H = 180;
  const CASHFLOW_PAD_X = 16;
  const CASHFLOW_TOP = 16;
  const CASHFLOW_BOTTOM = 148;
  const CASHFLOW_PLOT_H = CASHFLOW_BOTTOM - CASHFLOW_TOP;
  const CASHFLOW_PLOT_W = CASHFLOW_W - CASHFLOW_PAD_X * 2;

  interface Props {
    dailySeries: DailyAnalyticsPoint[];
    balance: number;
    symbol: string;
    decimals: number;
    lang: string;
  }

  let { dailySeries, balance, symbol, decimals, lang }: Props = $props();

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
      strokeColor: isPositive ? 'var(--color-success)' : 'var(--color-error)',
      midIdx,
    };
  });

  function formatSignedAmount(val: number): string {
    const prefix = val < 0 ? '-' : '';
    return `${prefix}${symbol}${formatNumber(Math.abs(val), decimals)}`;
  }

  function formatCompactSignedAmount(val: number): string {
    const prefix = val > 0 ? '+' : val < 0 ? '-' : '';
    return `${prefix}${symbol}${formatNumber(Math.abs(val), decimals)}`;
  }
</script>

<div class="card bg-base-100 shadow-sm">
  <div class="p-4">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
      <h2 class="text-base font-semibold mb-0">{t(lang, 'analytics.cumulativeCashflow')}</h2>
      <span
        class="badge badge-soft rounded-full {balance >= 0
          ? 'badge-success'
          : 'badge-error'}"
      >
        {t(lang, 'analytics.netBalance')}: {formatCompactSignedAmount(balance)}
      </span>
    </div>

    {#if !cashflowChart}
      <p class="text-sm text-base-content/60 mb-0">{t(lang, 'analytics.noData')}</p>
    {:else}
      <svg
        viewBox="0 0 {CASHFLOW_W} {CASHFLOW_H}"
        width="100%"
        class="block"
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
          stroke="var(--color-base-300)"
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
              stroke="var(--color-base-100)"
              stroke-width="1.2"
            />
          </g>
        {/each}

        <text
          x={cashflowChart.coords[0].x}
          y={CASHFLOW_BOTTOM + 18}
          text-anchor="start"
          font-size="11"
          fill="color-mix(in oklab, var(--color-base-content) 60%, transparent)"
        >
          {cashflowChart.coords[0].pt.day}
        </text>
        {#if cashflowChart.coords.length > 2}
          <text
            x={cashflowChart.coords[cashflowChart.midIdx].x}
            y={CASHFLOW_BOTTOM + 18}
            text-anchor="middle"
            font-size="11"
            fill="color-mix(in oklab, var(--color-base-content) 60%, transparent)"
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
            fill="color-mix(in oklab, var(--color-base-content) 60%, transparent)"
          >
            {cashflowChart.coords[cashflowChart.coords.length - 1].pt.day}
          </text>
        {/if}
      </svg>
    {/if}
  </div>
</div>
