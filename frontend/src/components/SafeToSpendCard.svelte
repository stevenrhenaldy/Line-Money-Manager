<script lang="ts">
  import { formatDayMonth, formatNumber } from '../lib/format';
  import { t } from '../lib/i18n';
  import { settingsHref } from '../lib/settingsSections';
  import type { BudgetStatusResponse } from '../lib/types';
  import CollapsibleSummaryCard from './CollapsibleSummaryCard.svelte';
  import SummaryCard from './SummaryCard.svelte';
  import SummaryCardLink from './SummaryCardLink.svelte';

  interface Props {
    /** The budgets of the current month. */
    budgets: BudgetStatusResponse;
    lang: string;
    hideAmounts?: boolean;
    /** Shows only the amount until the card is opened. */
    compact?: boolean;
  }

  let { budgets, lang, hideAmounts = false, compact = false }: Props = $props();

  /** Closed, the amount is one more row value; in full, it is the headline. */
  const amountWeight = $derived(compact ? 'font-semibold' : 'font-bold');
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
      return '••••';
    }
    const sign = value < 0 ? '−\u00a0' : '';
    return `${sign}${budgets.currency_symbol}${formatNumber(Math.abs(value), budgets.currency_decimals)}`;
  }
</script>

{#snippet line(label: string, value: string)}
  <div class="flex justify-between gap-2 text-sm">
    <span class="font-medium">{label}</span>
    <span class="font-semibold amount">{value}</span>
  </div>
{/snippet}

{#snippet headline()}
  {#if isOver && safe}
    <span class="{amountWeight} text-error">{t(lang, 'safe.over', { amount: money(-safe.amount) })}</span>
  {:else if safe}
    <span>
      <span class={amountWeight}>{money(safe.per_day)}</span>
      <span class="text-sm font-normal text-base-content/60">{t(lang, 'safe.perDay')}</span>
    </span>
  {/if}
{/snippet}

{#snippet details()}
  {#if safe}
    <p class="mb-0 text-sm text-base-content/60">
      {#if isOver}
        {t(lang, 'safe.nothingLeft', { date: formatDayMonth(nextMonthStart, lang) })}
      {:else if safe.days_left === 1}
        {t(lang, 'safe.lastDay')}
      {:else}
        {t(lang, 'safe.daysLeft', { days: safe.days_left, date: formatDayMonth(lastDay, lang) })}
      {/if}
    </p>

    {#if safe.upcoming_bills > 0}
      <div class="mt-3 flex flex-col gap-2">
        {@render line(t(lang, 'safe.budgetLeft'), money(budgets.overall?.remaining ?? 0))}
        {@render line(t(lang, 'safe.bills'), money(-safe.upcoming_bills))}
        {#if !isOver}
          {@render line(t(lang, 'safe.title'), money(safe.amount))}
        {/if}
      </div>
    {/if}
  {/if}
{/snippet}

{#snippet setBudgetLink()}
  <SummaryCardLink href={settingsHref('budgets')} label={t(lang, 'safe.setupBtn')} />
{/snippet}

{#snippet setupNote()}
  <p class="mb-0 text-sm text-base-content/60">{t(lang, 'safe.setupBody')}</p>
{/snippet}

{#if safe && compact}
  <CollapsibleSummaryCard id="safe-to-spend" title={t(lang, 'safe.title')} value={headline}>
    {@render details()}
  </CollapsibleSummaryCard>
{:else if safe}
  <SummaryCard title={t(lang, 'safe.title')}>
    <div class="text-2xl">{@render headline()}</div>
    {@render details()}
  </SummaryCard>
{:else if !budgets.overall}
  <SummaryCard title={t(lang, 'safe.title')} action={setBudgetLink} children={compact ? undefined : setupNote} />
{/if}
