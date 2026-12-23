<script lang="ts">
  import { formatDayMonth, formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import { settingsHref } from '../../lib/settingsSections';
  import type { BudgetStatusResponse } from '../../lib/types';

  interface Props {
    /** The budgets of the current month. */
    budgets: BudgetStatusResponse;
    lang: string;
    hideAmounts: boolean;
  }

  let { budgets, lang, hideAmounts }: Props = $props();

  const safe = $derived(budgets.safe_to_spend);
  const isOver = $derived(safe !== null && safe.amount < 0);
  const lastDay = $derived(isoDate(budgets.year, budgets.month + 1, 0));
  const nextMonthStart = $derived(isoDate(budgets.year, budgets.month + 1, 1));

  /** month is 1-12, and may be 13; day 0 is the last day of the month before. */
  function isoDate(year: number, month: number, day: number): string {
    return new Date(Date.UTC(year, month - 1, day)).toISOString().slice(0, 10);
  }

  function money(value: number): string {
    if (hideAmounts) {
      return '••••••';
    }
    const sign = value < 0 ? '−\u00a0' : '';
    return `${sign}${budgets.currency_symbol}${formatNumber(Math.abs(value), budgets.currency_decimals)}`;
  }
</script>

{#snippet line(label: string, value: string)}
  <div class="flex justify-between gap-2 text-sm">
    <span class="text-base-content/60">{label}</span>
    <span class="amount">{value}</span>
  </div>
{/snippet}

{#if safe}
  <section class="card bg-base-100 shadow-sm mb-4 p-4" aria-labelledby="safe-to-spend-title">
    <h2 id="safe-to-spend-title" class="text-sm font-medium text-base-content/60">{t(lang, 'safe.title')}</h2>
    {#if isOver}
      <p class="mb-0 text-3xl font-bold mt-1 text-error">
        {t(lang, 'safe.over', { amount: money(-safe.amount) })}
      </p>
      <p class="mb-0 text-sm text-base-content/60 mt-1">
        {t(lang, 'safe.nothingLeft', { date: formatDayMonth(nextMonthStart, lang) })}
      </p>
    {:else}
      <p class="mb-0 text-3xl font-bold mt-1">
        {money(safe.per_day)}
        <span class="text-base font-medium text-base-content/60">{t(lang, 'safe.perDay')}</span>
      </p>
      <p class="mb-0 text-sm text-base-content/60 mt-1">
        {safe.days_left === 1
          ? t(lang, 'safe.lastDay')
          : t(lang, 'safe.daysLeft', { days: safe.days_left, date: formatDayMonth(lastDay, lang) })}
      </p>
    {/if}

    {#if safe.upcoming_bills > 0}
      <div class="mt-3 pt-3 border-t border-base-300 flex flex-col gap-1">
        {@render line(t(lang, 'safe.budgetLeft'), money(budgets.overall?.remaining ?? 0))}
        {@render line(t(lang, 'safe.bills'), money(-safe.upcoming_bills))}
        {#if !isOver}
          {@render line(t(lang, 'safe.title'), money(safe.amount))}
        {/if}
      </div>
    {/if}
  </section>
{:else if !budgets.overall}
  <section class="card bg-base-100 shadow-sm mb-4 p-4 items-start" aria-labelledby="safe-to-spend-title">
    <h2 id="safe-to-spend-title" class="text-lg font-semibold">{t(lang, 'safe.setupTitle')}</h2>
    <p class="mb-0 text-sm text-base-content/60 mt-1">{t(lang, 'safe.setupBody')}</p>
    <a href={settingsHref('budgets')} class="btn btn-sm btn-outline btn-primary mt-3">
      {t(lang, 'safe.setupBtn')}
    </a>
  </section>
{/if}
