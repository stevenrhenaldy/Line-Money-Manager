<script lang="ts">
  import { formatNumber } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { settingsHref } from '../lib/settingsSections';
  import type { BudgetStatusItem, BudgetStatusResponse } from '../lib/types';
  import CollapsibleSummaryCard from './CollapsibleSummaryCard.svelte';
  import ColorLegend from './ColorLegend.svelte';
  import SummaryBar from './SummaryBar.svelte';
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

  interface BudgetEntry {
    key: string;
    label: string;
    item: BudgetStatusItem;
  }

  const items = $derived.by<BudgetEntry[]>(() => {
    if (!budgets) {
      return [];
    }
    const list: BudgetEntry[] = [];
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
  const categoryItems = $derived(overall ? items.slice(1) : items);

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

{#snippet amounts({ label, item }: BudgetEntry)}
  <div class="flex items-center justify-between gap-2 text-sm">
    <span class="font-medium truncate">{label}</span>
    <span class="font-semibold amount">
      {#if hideAmounts}
        •••• / ••••
      {:else}
        {symbol}{formatNumber(item.spent, decimals)} / {symbol}{formatNumber(item.limit, decimals)}
      {/if}
    </span>
  </div>
{/snippet}

{#snippet bar({ key, label, item }: BudgetEntry)}
  <SummaryBar segments={[{ key, label, percent: Math.max(0, item.percent), color: barColor(item.percent) }]} />
{/snippet}

{#snippet status({ item }: BudgetEntry)}
  {@const pct = Math.max(0, item.percent)}
  {@const isExceeded = pct >= 100 || item.remaining < 0}
  <div class="flex items-center justify-between gap-2 text-sm">
    <span class={isExceeded ? 'text-error' : 'text-base-content/60'}>
      {#if !hideAmounts}
        {t(lang, isExceeded ? 'budget.overBy' : 'budget.remaining', {
          amount: `${symbol}${formatNumber(Math.abs(item.remaining), decimals)}`,
        })}
      {/if}
    </span>
    <span class="badge badge-sm badge-soft {badgeClass(pct)}">
      {pct.toFixed(0)}% · {statusLabel(pct)}
    </span>
  </div>
{/snippet}

{#snippet fullEntry(entry: BudgetEntry)}
  <div class="flex flex-col gap-2">
    {@render amounts(entry)}
    {@render bar(entry)}
    {@render status(entry)}
  </div>
{/snippet}

{#snippet manageLink()}
  <SummaryCardLink href={settingsHref('budgets')} label={t(lang, 'budget.manage')} />
{/snippet}

{#snippet overallAmounts()}
  {#if overall}{@render amounts(overall)}{/if}
{/snippet}

{#snippet overallBar()}
  {#if overall}{@render bar(overall)}{/if}
{/snippet}

{#if hasBudgets && compact}
  <CollapsibleSummaryCard
    id="monthly-budgets"
    title={t(lang, 'budget.title')}
    above={overall ? overallAmounts : undefined}
    pinned={overall ? overallBar : undefined}
  >
    {#snippet summary()}
      <ColorLegend
        entries={items.map(({ key, label, item }) => ({
          key,
          label: `${label} ${Math.max(0, item.percent).toFixed(0)}%`,
          color: barColor(item.percent),
        }))}
      />
    {/snippet}
    <div class="flex flex-col gap-4">
      {#if overall}{@render status(overall)}{/if}
      {#each categoryItems as entry (entry.key)}
        {@render fullEntry(entry)}
      {/each}
    </div>
    {#if showManageLink}
      <div class="mt-2 flex justify-end">{@render manageLink()}</div>
    {/if}
  </CollapsibleSummaryCard>
{:else if hasBudgets}
  <SummaryCard title={t(lang, 'budget.title')} action={showManageLink ? manageLink : undefined}>
    <div class="flex flex-col gap-4">
      {#each items as entry (entry.key)}
        {@render fullEntry(entry)}
      {/each}
    </div>
  </SummaryCard>
{/if}
