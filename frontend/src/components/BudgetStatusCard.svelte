<script lang="ts">
  import { formatNumber } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import type { BudgetStatusItem, BudgetStatusResponse } from '../lib/types';

  interface Props {
    budgets: BudgetStatusResponse | null;
    lang: string;
    hideAmounts?: boolean;
    showManageLink?: boolean;
  }

  let {
    budgets,
    lang,
    hideAmounts = false,
    showManageLink = false,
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

  const symbol = $derived(budgets?.currency_symbol || '$');
  const decimals = $derived(budgets?.currency_decimals ?? 0);

  function barColorClass(pct: number): string {
    if (pct >= 100) {
      return 'bg-danger';
    }
    if (pct >= 80) {
      return 'bg-warning';
    }
    return 'bg-success';
  }

  function badgeClass(pct: number): string {
    if (pct >= 100) {
      return 'bg-danger-subtle text-danger';
    }
    if (pct >= 80) {
      return 'bg-warning-subtle text-warning';
    }
    return 'bg-success-subtle text-success';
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

{#if hasBudgets}
  <div class="card card-compact border-0 shadow-sm mb-3">
    <div class="card-body p-3">
      <div class="d-flex align-items-center justify-content-between gap-2 mb-3">
        <h2 class="h6 fw-semibold mb-0">{t(lang, 'budget.title')}</h2>
        {#if showManageLink}
          <a href="#/settings" class="btn btn-outline-secondary btn-sm py-0 px-2 small">
            {t(lang, 'budget.manage')}
          </a>
        {/if}
      </div>

      <div class="d-flex flex-column gap-3">
        {#each items as entry (entry.key)}
          {@const pct = Math.max(0, entry.item.percent)}
          {@const clampedPct = Math.min(100, pct)}
          {@const isExceeded = pct >= 100 || entry.item.remaining < 0}
          <div>
            <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-1 small">
              <div class="d-flex align-items-center gap-2 min-w-0">
                <span class="fw-medium text-truncate">{entry.label}</span>
                <span class="badge rounded-pill {badgeClass(pct)}">
                  {pct.toFixed(0)}% · {statusLabel(pct)}
                </span>
              </div>
              <span class="fw-semibold text-nowrap">
                {#if hideAmounts}
                  •••• / ••••
                {:else}
                  {symbol}{formatNumber(entry.item.spent, decimals)} / {symbol}{formatNumber(entry.item.limit, decimals)}
                {/if}
              </span>
            </div>

            <div
              class="progress"
              role="progressbar"
              aria-label={entry.label}
              aria-valuenow={Math.round(pct)}
              aria-valuemin={0}
              aria-valuemax={100}
              style="height: 8px;"
            >
              <div
                class="progress-bar {barColorClass(pct)}"
                style="width: {clampedPct}%;"
              ></div>
            </div>

            {#if !hideAmounts}
              <div class="small mt-1" class:text-danger={isExceeded} class:text-body-secondary={!isExceeded}>
                {#if isExceeded}
                  {t(lang, 'budget.overBy', {
                    amount: `${symbol}${formatNumber(Math.abs(entry.item.remaining), decimals)}`,
                  })}
                {:else}
                  {t(lang, 'budget.remaining', {
                    amount: `${symbol}${formatNumber(entry.item.remaining, decimals)}`,
                  })}
                {/if}
              </div>
            {/if}
          </div>
        {/each}
      </div>
    </div>
  </div>
{/if}
