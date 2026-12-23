<script lang="ts">
  import { formatNumber } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { settingsHref } from '../lib/settingsSections';
  import type { BudgetStatusItem, BudgetStatusResponse } from '../lib/types';
  import CollapsibleSummaryCard from './CollapsibleSummaryCard.svelte';
  import ColorLegend from './ColorLegend.svelte';
  import SummaryCard from './SummaryCard.svelte';
  import SummaryCardLink from './SummaryCardLink.svelte';

  interface Props {
    budgets: BudgetStatusResponse | null;
    lang: string;
    hideAmounts?: boolean;
    showManageLink?: boolean;
    /** Shows only one bar and the percentages until the card is opened. */
    compact?: boolean;
  }

  let {
    budgets,
    lang,
    hideAmounts = false,
    showManageLink = false,
    compact = false,
  }: Props = $props();

  const hasBudgets = $derived(
    Boolean(budgets && (budgets.overall || budgets.categories.length > 0)),
  );

  const items = $derived.by<Array<{ key: string; label: string; item: BudgetStatusItem }>>(() => {
    if (!budgets) {
      return [];
    }
    const list: Array<{ key: string; label: string; item: BudgetStatusItem }> = [];
    if (budgets.overall) {
      list.push({
        key: `overall-${budgets.overall.id}`,
        label: t(lang, 'budget.overall'),
        item: budgets.overall,
      });
    }
    for (const cat of budgets.categories) {
      list.push({
        key: `cat-${cat.id}`,
        label: cat.category_name
          ? translateCategory(lang, cat.category_name)
          : t(lang, 'dashboard.uncategorized'),
        item: cat,
      });
    }
    return list;
  });

  /** The overall budget comes first; without one, the closed card has only the percentages. */
  const overall = $derived(budgets?.overall ? items[0] : null);

  const symbol = $derived(budgets?.currency_symbol || '$');
  const decimals = $derived(budgets?.currency_decimals ?? 0);

  function barColor(pct: number): string {
    if (pct >= 100) {
      return 'var(--color-error)';
    }
    if (pct >= 80) {
      return 'var(--color-warning)';
    }
    return 'var(--color-success)';
  }

  function badgeClass(pct: number): string {
    if (pct >= 100) {
      return 'badge-error';
    }
    if (pct >= 80) {
      return 'badge-warning';
    }
    return 'badge-success';
  }

  function statusLabel(pct: number): string {
    if (pct >= 100) {
      return t(lang, 'budget.statusExceeded');
    }
    if (pct >= 80) {
      return t(lang, 'budget.statusWarning');
    }
    return t(lang, 'budget.statusOk');
  }
</script>

{#snippet bar(label: string, pct: number)}
  <div
    class="h-2 overflow-hidden rounded-full bg-base-300"
    role="progressbar"
    aria-label={label}
    aria-valuenow={Math.round(pct)}
    aria-valuemin={0}
    aria-valuemax={100}
  >
    <div class="h-full rounded-full" style="width: {Math.min(100, pct)}%; background-color: {barColor(pct)};"></div>
  </div>
{/snippet}

{#snippet manageLink()}
  <SummaryCardLink href={settingsHref('budgets')} label={t(lang, 'budget.manage')} />
{/snippet}

{#snippet details()}
  <div class="flex flex-col gap-4">
    {#each items as entry (entry.key)}
      {@const pct = Math.max(0, entry.item.percent)}
      {@const isExceeded = pct >= 100 || entry.item.remaining < 0}
      <div class="flex flex-col gap-2 text-sm">
        <div class="flex items-center justify-between gap-2">
          <span class="font-medium truncate">{entry.label}</span>
          <span class="font-semibold amount">
            {#if hideAmounts}
              •••• / ••••
            {:else}
              {symbol}{formatNumber(entry.item.spent, decimals)} / {symbol}{formatNumber(entry.item.limit, decimals)}
            {/if}
          </span>
        </div>

        {@render bar(entry.label, pct)}

        <div class="flex items-center justify-between gap-2">
          <span class={isExceeded ? 'text-error' : 'text-base-content/60'}>
            {#if !hideAmounts}
              {t(lang, isExceeded ? 'budget.overBy' : 'budget.remaining', {
                amount: `${symbol}${formatNumber(Math.abs(entry.item.remaining), decimals)}`,
              })}
            {/if}
          </span>
          <span class="badge badge-sm badge-soft {badgeClass(pct)}">
            {pct.toFixed(0)}% · {statusLabel(pct)}
          </span>
        </div>
      </div>
    {/each}
  </div>
{/snippet}

{#if hasBudgets && compact}
  <CollapsibleSummaryCard id="monthly-budgets" title={t(lang, 'budget.title')}>
    {#snippet summary()}
      <div class="flex flex-col gap-2">
        {#if overall}
          {@render bar(overall.label, Math.max(0, overall.item.percent))}
        {/if}
        <ColorLegend
          entries={items.map(({ key, label, item }) => ({
            key,
            label: `${label} ${Math.max(0, item.percent).toFixed(0)}%`,
            color: barColor(item.percent),
          }))}
        />
      </div>
    {/snippet}
    {@render details()}
    {#if showManageLink}
      <div class="mt-2 flex justify-end">{@render manageLink()}</div>
    {/if}
  </CollapsibleSummaryCard>
{:else if hasBudgets}
  <SummaryCard title={t(lang, 'budget.title')} action={showManageLink ? manageLink : undefined}>
    {@render details()}
  </SummaryCard>
{/if}
