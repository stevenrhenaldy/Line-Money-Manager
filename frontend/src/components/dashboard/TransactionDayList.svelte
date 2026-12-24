<script lang="ts">
  import { formatDayHeader, formatNumber } from '../../lib/format';
  import { t, translateCategory } from '../../lib/i18n';
  import {
    TRANSACTION_TYPE_INCOME,
    type DailyTransactionGroup,
  } from '../../lib/types';
  import PhotoIcon from '../photos/PhotoIcon.svelte';

  interface Props {
    days: DailyTransactionGroup[];
    lang: string;
    currencySymbol: string;
    decimals: number;
    hideAmounts: boolean;
    selectMode: boolean;
    selectedIds: string[];
    onToggleSelect: (id: string) => void;
    onSelectTag: (tag: string) => void;
    onOpenTransaction: (id: string) => void;
  }

  let {
    days,
    lang,
    currencySymbol,
    decimals,
    hideAmounts,
    selectMode,
    selectedIds,
    onToggleSelect,
    onSelectTag,
    onOpenTransaction,
  }: Props = $props();
</script>

<div class="flex flex-col gap-4">
  {#each days as group (group.date)}
    {@const groupDecimals = group.currency_decimals ?? decimals}
    <div class="card bg-base-100 shadow-sm overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 px-4 py-2 bg-base-200/60 text-sm">
        <span class="font-semibold">{formatDayHeader(group.date, lang)}</span>
        <div class="flex items-center gap-3 amount font-medium">
          {#if group.income > 0}
            <span class="text-success">
              {hideAmounts
                ? '+••••'
                : `+${group.currency_symbol || currencySymbol}${formatNumber(group.income, groupDecimals)}`}
            </span>
          {/if}
          {#if group.expense > 0}
            <span class="text-error">
              {hideAmounts
                ? '-••••'
                : `-${group.currency_symbol || currencySymbol}${formatNumber(group.expense, groupDecimals)}`}
            </span>
          {/if}
        </div>
      </div>

      <div class="flex flex-col">
        {#each group.items as item (item.id)}
          {@const isIncome = item.type === TRANSACTION_TYPE_INCOME}
          {@const symbol = item.currency_symbol || group.currency_symbol || currencySymbol}
          {@const itemDecimals = item.currency_decimals ?? groupDecimals}
          {@const isSelected = selectMode && selectedIds.includes(item.id)}
          <div
            role="button"
            tabindex="0"
            class="flex items-center justify-between gap-2 px-4 py-2.5 border-b border-base-300 last:border-b-0 cursor-pointer hover:bg-base-200 active:bg-base-300 text-start {isSelected ? 'bg-primary/10' : ''}"
            onclick={() => (selectMode ? onToggleSelect(item.id) : onOpenTransaction(item.id))}
            onkeydown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                if (selectMode) {
                  onToggleSelect(item.id);
                } else {
                  onOpenTransaction(item.id);
                }
              }
            }}
          >
            {#if selectMode}
              <input
                type="checkbox"
                class="checkbox checkbox-sm checkbox-primary shrink-0"
                checked={isSelected}
                aria-label={`Select transaction ${item.id}`}
                onclick={(e) => e.stopPropagation()}
                onchange={() => onToggleSelect(item.id)}
              />
            {/if}

            <div class="min-w-0 grow overflow-hidden">
              <div class="flex flex-wrap items-center gap-1">
                <span
                  class="badge badge-sm"
                  class:badge-success={isIncome}
                  class:badge-neutral={!isIncome}
                >
                  {item.category_name
                    ? translateCategory(lang, item.category_name)
                    : t(lang, 'dashboard.uncategorized')}
                </span>
                {#if item.tags && item.tags.length > 0}
                  {#each item.tags as tag (tag)}
                    <button
                      type="button"
                      class="badge badge-sm badge-ghost"
                      onclick={(e) => {
                        e.stopPropagation();
                        if (!selectMode) {
                          onSelectTag(tag);
                        }
                      }}
                    >
                      #{tag}
                    </button>
                  {/each}
                {/if}
              </div>
              {#if item.note || item.has_photo}
                <div class="flex items-center gap-1 text-sm text-base-content/60 mt-1">
                  {#if item.has_photo}
                    <PhotoIcon label={t(lang, 'photos.has')} />
                  {/if}
                  <span class="min-w-0 truncate">{item.note}</span>
                </div>
              {/if}
            </div>

            <div
              class="font-semibold amount shrink-0"
              class:text-success={isIncome}
              class:text-error={!isIncome}
            >
              {hideAmounts
                ? `${isIncome ? '+' : '-'}••••`
                : `${isIncome ? '+' : '-'}${symbol}${formatNumber(item.amount, itemDecimals)}`}
            </div>
          </div>
        {/each}
      </div>
    </div>
  {/each}
</div>
