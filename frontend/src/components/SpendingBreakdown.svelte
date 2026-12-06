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
  <div class="card card-compact border-0 shadow-sm mb-3">
    <div class="card-body p-3">
      <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-3">
        <h2 class="h6 fw-semibold mb-0">{t(lang, headingKey)}</h2>

        {#if allowToggle}
          <div class="btn-group btn-group-sm" role="group" aria-label={t(lang, 'tx.typeAria')}>
            <button
              type="button"
              class="btn"
              class:btn-danger={activeTab === 'expense'}
              class:btn-outline-secondary={activeTab !== 'expense'}
              aria-pressed={activeTab === 'expense'}
              onclick={() => (activeTab = 'expense')}
            >
              {t(lang, 'analytics.expenseTab')}
            </button>
            <button
              type="button"
              class="btn"
              class:btn-success={activeTab === 'income'}
              class:btn-outline-secondary={activeTab !== 'income'}
              aria-pressed={activeTab === 'income'}
              onclick={() => (activeTab = 'income')}
            >
              {t(lang, 'analytics.incomeTab')}
            </button>
          </div>
        {/if}
      </div>

      {#if activeEntries.length === 0}
        <p class="text-body-secondary small mb-0">
          {currentTab === 'income' ? t(lang, 'analytics.noData') : t(lang, 'analytics.noExpenses')}
        </p>
      {:else}
        <div class="progress-stacked mb-3" style="height: 12px;">
          {#each activeEntries as entry (entry.name)}
            <div
              class="progress"
              role="progressbar"
              aria-label={entry.label}
              aria-valuenow={Math.round(entry.percentage * 10) / 10}
              aria-valuemin={0}
              aria-valuemax={100}
              style="width: {entry.percentage}%;"
            >
              <div class="progress-bar" style="background-color: {entry.color};"></div>
            </div>
          {/each}
        </div>

        <div class="d-flex flex-column gap-2">
          {#each activeEntries as entry (entry.name)}
            <div class="d-flex align-items-center justify-content-between gap-2 small">
              <div class="d-flex align-items-center gap-2 min-w-0">
                <span
                  class="rounded-circle flex-shrink-0"
                  style="width: 10px; height: 10px; background-color: {entry.color};"
                ></span>
                <span class="text-truncate fw-medium">{entry.label}</span>
              </div>
              <div class="d-flex align-items-center gap-2 text-nowrap">
                <span class="fw-semibold">
                  {hideAmounts
                    ? '••••'
                    : `${currencySymbol}${formatNumber(entry.amount, decimals)}`}
                </span>
                <span class="text-body-secondary" style="min-width: 3.25rem; text-align: right;">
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
