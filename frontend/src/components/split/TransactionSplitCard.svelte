<script lang="ts">
  import { untrack } from 'svelte';
  import { ApiError, getSplitDebts, mergeTransaction } from '../../lib/api';
  import { formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import type { DebtItem } from '../../lib/types';
  import ConfirmModal from '../ConfirmModal.svelte';

  interface Props {
    lang: string;
    transactionId: string;
    symbol: string;
    decimals: number;
    /** The expense has its full amount again, so the page must load it anew. */
    onMerged: () => void;
    onUnauthorized: () => void;
  }

  let { lang, transactionId, symbol, decimals, onMerged, onUnauthorized }: Props = $props();

  /** The IOUs split from this expense; null until they are loaded. */
  let debts = $state<DebtItem[] | null>(null);
  let confirming = $state(false);
  let busy = $state(false);
  let errorMessage = $state('');

  const hasPayments = $derived(debts?.some((debt) => debt.paid_amount > 0) ?? false);

  function handleError(err: unknown): void {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return;
    }
    errorMessage = err instanceof Error && err.message ? err.message : t(lang, 'split.error');
  }

  let loadSeq = 0;

  async function load(id: string): Promise<void> {
    const seq = ++loadSeq;
    try {
      const loaded = await getSplitDebts([id]);
      if (seq === loadSeq) {
        debts = loaded;
      }
    } catch (err) {
      if (seq === loadSeq) {
        handleError(err);
      }
    }
  }

  $effect(() => {
    const id = transactionId;
    untrack(() => void load(id));
  });

  async function merge(): Promise<void> {
    busy = true;
    errorMessage = '';
    try {
      await mergeTransaction(transactionId);
      debts = [];
      onMerged();
    } catch (err) {
      handleError(err);
    } finally {
      busy = false;
      confirming = false;
    }
  }
</script>

{#if debts !== null || errorMessage}
  <section class="card bg-base-100 shadow-sm p-4 sm:p-6 mt-4">
    {#if debts !== null && debts.length === 0}
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-medium">{t(lang, 'split.savedTitle')}</h2>
          <p class="text-xs text-base-content/60">{t(lang, 'split.savedHint')}</p>
        </div>
        <a href="#/transactions/{transactionId}/split" class="btn btn-outline btn-primary btn-sm">
          {t(lang, 'split.save')}
        </a>
      </div>
    {:else if debts !== null}
      <div class="flex items-center justify-between gap-2 mb-2">
        <h2 class="text-sm font-medium">{t(lang, 'split.people')}</h2>
        {#if !hasPayments}
          <button type="button" class="btn btn-ghost btn-sm" onclick={() => (confirming = true)}>
            {t(lang, 'split.merge')}
          </button>
        {/if}
      </div>
      <ul class="flex flex-col">
        {#each debts as debt (debt.id)}
          <li class="border-b border-base-300 last:border-b-0">
            <a href="#/debts/{debt.id}" class="flex items-center justify-between gap-2 min-h-11 text-sm">
              <span class="font-medium min-w-0 break-words">{debt.counterparty}</span>
              <span class="shrink-0 text-end">
                <span class="font-semibold amount">{symbol}{formatNumber(debt.amount, decimals)}</span>
                {#if debt.status === 'settled'}
                  <span class="badge badge-success badge-sm ms-1">{t(lang, 'debts.filterSettled')}</span>
                {/if}
              </span>
            </a>
          </li>
        {/each}
      </ul>
      {#if hasPayments}
        <p class="text-xs text-base-content/60 mt-2">{t(lang, 'split.mergePaidHint')}</p>
      {/if}
    {/if}
    {#if errorMessage}
      <div class="alert alert-error alert-soft text-sm mt-2" role="alert">{errorMessage}</div>
    {/if}
  </section>
{/if}

<ConfirmModal
  open={confirming}
  {lang}
  title={t(lang, 'split.merge')}
  body={t(lang, 'split.mergeConfirm')}
  confirmLabel={t(lang, 'split.merge')}
  variant="primary"
  {busy}
  onCancel={() => (confirming = false)}
  onConfirm={merge}
/>
