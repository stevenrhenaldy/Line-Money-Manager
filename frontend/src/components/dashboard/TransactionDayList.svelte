<script lang="ts">
  import { formatDayHeader, formatNumber } from '../../lib/format';
  import { t, translateCategory } from '../../lib/i18n';
  import {
    TRANSACTION_TYPE_INCOME,
    type DailyTransactionGroup,
  } from '../../lib/types';

  interface Props {
    days: DailyTransactionGroup[];
    lang: string;
    currencySymbol: string;
    decimals: number;
    hideAmounts: boolean;
    onOpenTransaction: (id: number) => void;
  }

  let {
    days,
    lang,
    currencySymbol,
    decimals,
    hideAmounts,
    onOpenTransaction,
  }: Props = $props();
</script>

<div class="d-flex flex-column gap-3">
  {#each days as group (group.date)}
    {@const groupDecimals = group.currency_decimals ?? decimals}
    <div class="card card-compact border-0 shadow-sm overflow-hidden">
      <div class="card-header bg-body-tertiary border-bottom py-2 px-3 d-flex flex-wrap align-items-center justify-content-between gap-2">
        <span class="fw-semibold small">{formatDayHeader(group.date, lang)}</span>
        <div class="d-flex align-items-center gap-3 small">
          {#if group.income > 0}
            <span class="text-success fw-medium">
              {hideAmounts
                ? '+••••'
                : `+${group.currency_symbol || currencySymbol}${formatNumber(group.income, groupDecimals)}`}
            </span>
          {/if}
          {#if group.expense > 0}
            <span class="text-danger fw-medium">
              {hideAmounts
                ? '-••••'
                : `-${group.currency_symbol || currencySymbol}${formatNumber(group.expense, groupDecimals)}`}
            </span>
          {/if}
        </div>
      </div>

      <div class="list-group list-group-flush">
        {#each group.items as item (item.id)}
          {@const isIncome = item.type === TRANSACTION_TYPE_INCOME}
          {@const symbol = item.currency_symbol || group.currency_symbol || currencySymbol}
          {@const itemDecimals = item.currency_decimals ?? groupDecimals}
          <button
            type="button"
            class="list-group-item list-group-item-action bg-body text-body tx-row px-3 py-2 d-flex align-items-center justify-content-between gap-2 text-start"
            onclick={() => onOpenTransaction(item.id)}
          >
            <div class="min-w-0 flex-grow-1 overflow-hidden">
              <div class="d-flex align-items-center gap-2">
                <span
                  class="badge rounded-pill"
                  class:text-bg-success={isIncome}
                  class:text-bg-secondary={!isIncome}
                >
                  {item.category_name
                    ? translateCategory(lang, item.category_name)
                    : t(lang, 'dashboard.uncategorized')}
                </span>
              </div>
              {#if item.note}
                <div class="small text-body-secondary text-truncate mt-1">{item.note}</div>
              {/if}
            </div>

            <div
              class="fw-semibold text-nowrap flex-shrink-0"
              class:text-success={isIncome}
              class:text-danger={!isIncome}
            >
              {hideAmounts
                ? `${isIncome ? '+' : '-'}••••`
                : `${isIncome ? '+' : '-'}${symbol}${formatNumber(item.amount, itemDecimals)}`}
            </div>
          </button>
        {/each}
      </div>
    </div>
  {/each}
</div>
