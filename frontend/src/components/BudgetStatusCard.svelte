<script lang="ts">
  import { formatNumber } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { settingsHref } from '../lib/settingsSections';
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
      return 'bg-error';
    }
    if (pct >= 80) {
      return 'bg-warning';
    }
    return 'bg-success';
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

{#if hasBudgets}
  <div class="card bg-base-100 shadow-sm mb-4">
    <div class="p-4">
      <div class="flex items-center justify-between gap-2 mb-4">
        <h2 class="text-base font-semibold">{t(lang, 'budget.title')}</h2>
        {#if showManageLink}
          <a href={settingsHref('budgets')} class="btn btn-xs btn-ghost">
            {t(lang, 'budget.manage')}
          </a>
        {/if}
      </div>

      <div class="flex flex-col gap-4">
        {#each items as entry (entry.key)}
          {@const pct = Math.max(0, entry.item.percent)}
          {@const clampedPct = Math.min(100, pct)}
          {@const isExceeded = pct >= 100 || entry.item.remaining < 0}
          <div>
            <div class="flex flex-wrap items-center justify-between gap-2 mb-1 text-sm">
              <div class="flex items-center gap-2 min-w-0">
                <span class="font-medium truncate">{entry.label}</span>
                <span class="badge badge-sm badge-soft {badgeClass(pct)}">
                  {pct.toFixed(0)}% · {statusLabel(pct)}
                </span>
              </div>
              <span class="font-semibold amount">
                {#if hideAmounts}
                  •••• / ••••
                {:else}
                  {symbol}{formatNumber(entry.item.spent, decimals)} / {symbol}{formatNumber(entry.item.limit, decimals)}
                {/if}
              </span>
            </div>

            <div
              class="flex h-2 w-full overflow-hidden rounded-full bg-base-300"
              role="progressbar"
              aria-label={entry.label}
              aria-valuenow={Math.round(pct)}
              aria-valuemin={0}
              aria-valuemax={100}
              style="height: 8px;"
            >
              <div
                class="h-full rounded-full {barColorClass(pct)}"
                style="width: {clampedPct}%;"
              ></div>
            </div>

            {#if !hideAmounts}
              <div class="text-sm mt-1 {isExceeded ? 'text-error' : 'text-base-content/60'}">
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
