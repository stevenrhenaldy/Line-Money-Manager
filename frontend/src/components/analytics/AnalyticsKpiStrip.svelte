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
  class="row g-3 mb-3"
  use:fitText={{
    text: `${symbol} ${summary.income} ${summary.expense} ${summary.daily_avg_expense} ${decimals}`,
  }}
>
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
        <div class="fs-5 fw-bold text-success" data-fit-text>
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
        <div class="fs-5 fw-bold text-danger" data-fit-text>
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
        <div class="fs-5 fw-bold text-body" data-fit-text>
          {symbol}{formatNumber(summary.daily_avg_expense, decimals)}
        </div>
        <div class="mt-1 text-body-secondary" style="font-size: 0.72rem;">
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
