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

  interface Props {
    expenseCategories: BreakdownEntry[];
    incomeCategories?: BreakdownEntry[];
    currencySymbol: string;
    decimals: number;
    lang: string;
    allowToggle?: boolean;
    hideAmounts?: boolean;
  }

  let {
    expenseCategories,
    incomeCategories = [],
    currencySymbol,
    decimals,
    lang,
    allowToggle = false,
    hideAmounts = false,
  }: Props = $props();

  let activeTab = $state<'expense' | 'income'>('expense');

  const currentTab = $derived(allowToggle ? activeTab : 'expense');
  const activeEntries = $derived(currentTab === 'income' ? incomeCategories : expenseCategories);
  const headingKey = $derived(
    currentTab === 'income' ? 'analytics.incomeBreakdown' : 'dashboard.spendingBreakdown',
  );
</script>

{#if activeEntries.length > 0 || allowToggle}
  <div class="card bg-base-100 shadow-sm mb-4">
    <div class="p-4">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
        <h2 class="text-base font-semibold">{t(lang, headingKey)}</h2>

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
      </div>

      {#if activeEntries.length === 0}
        <p class="text-sm text-base-content/60 mb-0">
          {currentTab === 'income' ? t(lang, 'analytics.noData') : t(lang, 'analytics.noExpenses')}
        </p>
      {:else}
        <div class="flex overflow-hidden rounded-full bg-base-300 mb-4" style="height: 12px;">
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
      {/if}
    </div>
  </div>
{/if}
