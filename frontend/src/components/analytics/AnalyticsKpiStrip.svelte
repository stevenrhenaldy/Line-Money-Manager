<script lang="ts">
  import { fitText } from '../../lib/fitText';
  import { formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import type { AnalyticsSummary } from '../../lib/types';

  interface Props {
    summary: AnalyticsSummary;
    isCurrentMonth: boolean;
    symbol: string;
    decimals: number;
    lang: string;
  }

  let { summary, isCurrentMonth, symbol, decimals, lang }: Props = $props();

  const savingsDelta = $derived(
    summary.savings_rate !== null && summary.prev_savings_rate !== null
      ? summary.savings_rate - summary.prev_savings_rate
      : null,
  );

  function formatPctDelta(pct: number): string {
    return `${pct >= 0 ? '+' : ''}${pct.toFixed(1)}%`;
  }
</script>

<div
  class="grid grid-cols-12 gap-4 mb-4"
  use:fitText={{
    text: `${symbol} ${summary.income} ${summary.expense} ${summary.daily_avg_expense} ${summary.savings_rate} ${decimals}`,
  }}
>
  <div class="col-span-6 md:col-span-3">
    <div class="card bg-base-100 shadow-sm h-full text-center">
      <div class="p-4">
        <div class="text-xs text-base-content/60 mb-1">{t(lang, 'analytics.savingsRate')}</div>
        <div
          class="text-xl font-bold amount {summary.savings_rate === null
            ? 'text-base-content/60'
            : summary.savings_rate >= 0
              ? 'text-success'
              : 'text-error'}"
          data-fit-text
        >
          {summary.savings_rate !== null ? `${summary.savings_rate.toFixed(1)}%` : '—'}
        </div>
        {#if savingsDelta !== null}
          <div class="mt-1 flex items-center justify-center flex-wrap gap-1">
            <span
              class="badge badge-soft rounded-full {savingsDelta >= 0
                ? 'badge-success'
                : 'badge-error'}"
            >
              {formatPctDelta(savingsDelta)}
            </span>
            <span class="text-base-content/60 text-[0.72rem]">
              {t(lang, 'analytics.momChange')}
            </span>
          </div>
        {/if}
      </div>
    </div>
  </div>

  <div class="col-span-6 md:col-span-3">
    <div class="card bg-base-100 shadow-sm h-full text-center">
      <div class="p-4">
        <div class="text-xs text-base-content/60 mb-1">{t(lang, 'dashboard.income')}</div>
        <div class="text-xl font-bold amount text-success" data-fit-text>
          {symbol}{formatNumber(summary.income, decimals)}
        </div>
        {#if summary.income_mom_pct !== null}
          <div class="mt-1 flex items-center justify-center flex-wrap gap-1">
            <span
              class="badge badge-soft rounded-full {summary.income_mom_pct >= 0
                ? 'badge-success'
                : 'badge-error'}"
            >
              {formatPctDelta(summary.income_mom_pct)}
            </span>
            <span class="text-base-content/60 text-[0.72rem]">
              {t(lang, 'analytics.momChange')}
            </span>
          </div>
        {/if}
      </div>
    </div>
  </div>

  <div class="col-span-6 md:col-span-3">
    <div class="card bg-base-100 shadow-sm h-full text-center">
      <div class="p-4">
        <div class="text-xs text-base-content/60 mb-1">{t(lang, 'dashboard.expenses')}</div>
        <div class="text-xl font-bold amount text-error" data-fit-text>
          {symbol}{formatNumber(summary.expense, decimals)}
        </div>
        {#if summary.expense_mom_pct !== null}
          <div class="mt-1 flex items-center justify-center flex-wrap gap-1">
            <span
              class="badge badge-soft rounded-full {summary.expense_mom_pct <= 0
                ? 'badge-success'
                : 'badge-error'}"
            >
              {formatPctDelta(summary.expense_mom_pct)}
            </span>
            <span class="text-base-content/60 text-[0.72rem]">
              {t(lang, 'analytics.momChange')}
            </span>
          </div>
        {/if}
      </div>
    </div>
  </div>

  <div class="col-span-6 md:col-span-3">
    <div class="card bg-base-100 shadow-sm h-full text-center">
      <div class="p-4">
        <div class="text-xs text-base-content/60 mb-1">{t(lang, 'analytics.dailyAvgSpend')}</div>
        <div class="text-xl font-bold amount text-base-content" data-fit-text>
          {symbol}{formatNumber(summary.daily_avg_expense, decimals)}
        </div>
        <div class="mt-1 text-base-content/60 text-[0.72rem]">
          {#if isCurrentMonth && summary.projected_expense !== null}
            {t(lang, 'analytics.projectedSpend')}: {symbol}{formatNumber(summary.projected_expense, decimals)}
          {:else}
            {t(lang, 'analytics.transactionsCount', { count: summary.transaction_count })}
          {/if}
        </div>
      </div>
    </div>
  </div>
</div>
