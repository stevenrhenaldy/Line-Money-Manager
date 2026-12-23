<script module lang="ts">
  export interface BreakdownEntry {
    name: string;
    label: string;
    amount: number;
    percentage: number;
    color: string;
  }
</script>

<script lang="ts">
  import { formatNumber } from '../lib/format';
  import { t } from '../lib/i18n';
  import CollapsibleSummaryCard from './CollapsibleSummaryCard.svelte';
  import ColorLegend from './ColorLegend.svelte';
  import SummaryCard from './SummaryCard.svelte';

  interface Props {
    expenseCategories: BreakdownEntry[];
    incomeCategories?: BreakdownEntry[];
    currencySymbol: string;
    decimals: number;
    lang: string;
    allowToggle?: boolean;
    hideAmounts?: boolean;
    /** Shows only the bar and its colors until the card is opened. */
    compact?: boolean;
  }

  let {
    expenseCategories,
    incomeCategories = [],
    currencySymbol,
    decimals,
    lang,
    allowToggle = false,
    hideAmounts = false,
    compact = false,
  }: Props = $props();

  let activeTab = $state<'expense' | 'income'>('expense');

  const currentTab = $derived(allowToggle ? activeTab : 'expense');
  const activeEntries = $derived(currentTab === 'income' ? incomeCategories : expenseCategories);
  const headingKey = $derived(
    currentTab === 'income' ? 'analytics.incomeBreakdown' : 'dashboard.spendingBreakdown',
  );
</script>

{#snippet bar()}
  <div class="flex h-2 overflow-hidden rounded-full bg-base-300">
    {#each activeEntries as entry (entry.name)}
      <div
        class="h-full"
        role="progressbar"
        aria-label={entry.label}
        aria-valuenow={Math.round(entry.percentage * 10) / 10}
        aria-valuemin={0}
        aria-valuemax={100}
        style="width: {entry.percentage}%; background-color: {entry.color};"
      ></div>
    {/each}
  </div>
{/snippet}

{#snippet rows()}
  <div class="flex flex-col gap-2">
    {#each activeEntries as entry (entry.name)}
      <div class="flex items-center justify-between gap-2 text-sm">
        <div class="flex items-center gap-2 min-w-0">
          <span
            class="size-2.5 rounded-full shrink-0"
            style="background-color: {entry.color};"
          ></span>
          <span class="truncate font-medium">{entry.label}</span>
        </div>
        <div class="flex items-center gap-2 whitespace-nowrap">
          <span class="font-semibold amount">
            {hideAmounts
              ? '••••'
              : `${currencySymbol}${formatNumber(entry.amount, decimals)}`}
          </span>
          <span class="text-base-content/60 min-w-[3.25rem] text-right">
            {entry.percentage.toFixed(1)}%
          </span>
        </div>
      </div>
    {/each}
  </div>
{/snippet}

{#if compact && activeEntries.length > 0}
  <CollapsibleSummaryCard id="spending-breakdown" title={t(lang, headingKey)}>
    {#snippet summary()}
      <div class="flex flex-col gap-2">
        {@render bar()}
        <ColorLegend
          entries={activeEntries.map(({ name, label, color }) => ({ key: name, label, color }))}
        />
      </div>
    {/snippet}
    <div class="flex flex-col gap-3">
      {@render bar()}
      {@render rows()}
    </div>
  </CollapsibleSummaryCard>
{:else if activeEntries.length > 0 || allowToggle}
  <SummaryCard title={t(lang, headingKey)}>
    {#snippet action()}
      {#if allowToggle}
        <div class="join" role="group" aria-label={t(lang, 'tx.typeAria')}>
          <button
            type="button"
            class="btn btn-sm join-item"
            class:btn-error={activeTab === 'expense'}
            aria-pressed={activeTab === 'expense'}
            onclick={() => (activeTab = 'expense')}
          >
            {t(lang, 'analytics.expenseTab')}
          </button>
          <button
            type="button"
            class="btn btn-sm join-item"
            class:btn-success={activeTab === 'income'}
            aria-pressed={activeTab === 'income'}
            onclick={() => (activeTab = 'income')}
          >
            {t(lang, 'analytics.incomeTab')}
          </button>
        </div>
      {/if}
    {/snippet}

    {#if activeEntries.length === 0}
      <p class="text-sm text-base-content/60 mb-0">
        {currentTab === 'income' ? t(lang, 'analytics.noData') : t(lang, 'analytics.noExpenses')}
      </p>
    {:else}
      <div class="flex flex-col gap-3">
        {@render bar()}
        {@render rows()}
      </div>
    {/if}
  </SummaryCard>
{/if}
