<script lang="ts">
  import { bulkDeleteTransactions, getSplitDebts } from '../../lib/api';
  import { formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import { toastTrashed } from '../../lib/transactionUndo';
  import type { DebtItem } from '../../lib/types';
  import ConfirmModal from '../ConfirmModal.svelte';

  interface Props {
    lang: string;
    symbol: string;
    decimals: number;
  }

  let { lang, symbol, decimals }: Props = $props();

  /** The IOUs to choose from while the checklist is open. */
  let debts = $state<DebtItem[]>([]);
  let checkedIds = $state<string[]>([]);
  /** Answers the open checklist: the chosen IOUs, or null when it was cancelled. */
  let answer = $state.raw<((debtIds: string[] | null) => void) | null>(null);

  const allChecked = $derived(checkedIds.length === debts.length);

  /**
   * Moves transactions to Trash and shows a message with Undo. When some of them were split, it
   * first asks which of their IOUs to delete as well. Returns false when the user cancelled.
   */
  export async function run(ids: string[]): Promise<boolean> {
    debts = await getSplitDebts(ids);
    checkedIds = [];
    const debtIds =
      debts.length === 0 ? [] : await new Promise<string[] | null>((resolve) => (answer = resolve));
    answer = null;
    if (debtIds === null) {
      return false;
    }
    await bulkDeleteTransactions(ids, debtIds);
    toastTrashed(lang, ids);
    return true;
  }
</script>

<ConfirmModal
  open={answer !== null}
  {lang}
  title={t(lang, 'split.deleteTitle')}
  body={t(lang, 'split.deleteBody')}
  confirmLabel={t(lang, 'tx.delete')}
  busy={false}
  onCancel={() => answer?.(null)}
  onConfirm={() => answer?.([...checkedIds])}
>
  <fieldset class="max-h-72 overflow-y-auto">
    <legend class="sr-only">{t(lang, 'split.deleteTitle')}</legend>
    {#if debts.length > 1}
      <label class="flex items-center gap-3 min-h-11 text-sm font-medium cursor-pointer border-b border-base-300">
        <input
          type="checkbox"
          class="checkbox checkbox-sm checkbox-error"
          checked={allChecked}
          onchange={() => (checkedIds = allChecked ? [] : debts.map((debt) => debt.id))}
        />
        {t(lang, 'split.deleteAll')}
      </label>
    {/if}
    {#each debts as debt (debt.id)}
      <label class="flex items-center gap-3 min-h-11 py-1 text-sm cursor-pointer border-b border-base-300 last:border-b-0">
        <input
          type="checkbox"
          class="checkbox checkbox-sm checkbox-error"
          value={debt.id}
          bind:group={checkedIds}
        />
        <span class="min-w-0 grow">
          <span class="block font-medium break-words">{debt.counterparty}</span>
          {#if debt.note}
            <span class="block text-xs text-base-content/60 truncate">{debt.note}</span>
          {/if}
        </span>
        <span class="shrink-0 text-end">
          <span class="block font-semibold amount">{symbol}{formatNumber(debt.amount, decimals)}</span>
          {#if debt.paid_amount > 0}
            <span class="block text-xs text-base-content/60">
              {t(lang, 'split.paidSoFar', { amount: `${symbol}${formatNumber(debt.paid_amount, decimals)}` })}
            </span>
          {/if}
        </span>
      </label>
    {/each}
  </fieldset>
</ConfirmModal>
