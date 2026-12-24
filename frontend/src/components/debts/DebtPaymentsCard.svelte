<script lang="ts">
  import { expenseTextKeys } from '../../lib/debts';
  import { formatDayHeader, formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import type { DebtItem, DebtPaymentItem } from '../../lib/types';

  interface Props {
    debt: DebtItem;
    lang: string;
    symbol: string;
    decimals: number;
    busy: boolean;
    /** amount === null settles the remaining balance in full. */
    onRecordPayment: (amount: number | null) => void;
    /** Takes a payment back, which reopens a settled IOU. */
    onUndoPayment: (payment: DebtPaymentItem) => void;
    /** Omitted outside the LINE app, where a reminder can't be shared; the button is then hidden. */
    onRemind?: () => void;
    onWriteOff: () => void;
  }

  let { debt, lang, symbol, decimals, busy, onRecordPayment, onUndoPayment, onRemind, onWriteOff }: Props = $props();

  let paymentAmount = $state('');

  const isLent = $derived(debt.direction === 'lent');
  const isSettled = $derived(debt.status === 'settled');
  const pct = $derived(
    debt.amount > 0 ? Math.min(100, Math.round((debt.paid_amount / debt.amount) * 100)) : 0,
  );
  const parsedPayment = $derived(Number(paymentAmount));
  const paymentValid = $derived(
    paymentAmount !== '' &&
      Number.isFinite(parsedPayment) &&
      parsedPayment > 0 &&
      parsedPayment <= debt.remaining,
  );

  function submitPartial(event: SubmitEvent): void {
    event.preventDefault();
    if (paymentValid) {
      onRecordPayment(parsedPayment >= debt.remaining ? null : parsedPayment);
      paymentAmount = '';
    }
  }
</script>

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-4 sm:p-6">
    <div class="flex items-baseline justify-between gap-2 mb-2">
      <span class="font-medium">{t(lang, 'debts.remainingLabel')}</span>
      <span
        class="text-xl font-bold amount {isSettled ? 'text-base-content/60' : isLent ? 'text-success' : 'text-error'}"
      >
        {symbol}{formatNumber(debt.remaining, decimals)}
      </span>
    </div>

    <div class="flex w-full overflow-hidden rounded-full bg-base-300" style="height: 6px;" role="progressbar" aria-valuenow={pct} aria-valuemin="0" aria-valuemax="100">
      <div class="h-full rounded-full" class:bg-success={isLent} class:bg-error={!isLent} style="width: {pct}%;"></div>
    </div>
    <span class="block text-xs text-base-content/60 mt-1 mb-4">
      {t(lang, 'debts.paidOf', {
        paid: `${symbol}${formatNumber(debt.paid_amount, decimals)}`,
        total: `${symbol}${formatNumber(debt.amount, decimals)}`,
      })}
    </span>

    {#if isSettled}
      <div class="alert alert-success alert-soft text-sm py-2 mb-0 flex items-center justify-between gap-2" role="status">
        <span>{t(lang, 'debts.settledNotice')}</span>
        {#if debt.payments.length > 0}
          <button type="button" class="btn btn-sm" disabled={busy} onclick={() => onUndoPayment(debt.payments[0])}>
            {t(lang, 'debts.reopen')}
          </button>
        {/if}
      </div>
    {:else}
      <form onsubmit={submitPartial} novalidate>
        <label for="debt-payment" class="block text-sm font-medium mb-1.5">{t(lang, 'debts.recordPayment')}</label>
        <div class="join w-full">
          <label class="input join-item flex-1">
            <span class="font-semibold opacity-60">{symbol}</span>
            <input
              id="debt-payment"
              type="number"
              inputmode={decimals > 0 ? 'decimal' : 'numeric'}
              min={decimals > 0 ? '0.01' : '1'}
              step={decimals > 0 ? '0.01' : '1'}
              max={debt.remaining}
              class="grow"
              placeholder={decimals > 0 ? '0.00' : '0'}
              bind:value={paymentAmount}
              disabled={busy}
            />
          </label>
          <button type="submit" class="btn btn-outline btn-primary join-item" disabled={busy || !paymentValid}>
            {t(lang, 'debts.recordPaymentBtn')}
          </button>
        </div>
      </form>

      <div class="flex flex-wrap items-center gap-2 mt-4">
        <button type="button" class="btn btn-success" disabled={busy} onclick={() => onRecordPayment(null)}>
          {#if busy}
            <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
          {/if}
          {t(lang, 'debts.settleFull', { amount: `${symbol}${formatNumber(debt.remaining, decimals)}` })}
        </button>
        {#if isLent && onRemind}
          <button type="button" class="btn" disabled={busy} onclick={onRemind}>
            {t(lang, 'debts.sendReminder')}
          </button>
        {/if}
      </div>
      <button
        type="button"
        class="btn btn-link btn-sm text-base-content/60 no-underline px-0 mt-2"
        disabled={busy}
        onclick={onWriteOff}
      >
        {t(lang, expenseTextKeys(debt.direction).action)}
      </button>
    {/if}

    {#if debt.payments.length > 0}
      <div class="mt-4 pt-4 border-t border-base-300">
        <div class="text-sm font-medium mb-2 flex items-center gap-2">{t(lang, 'debts.paymentHistory')} <span class="badge badge-sm badge-ghost">{debt.payments.length}</span></div>
        <div class="flex flex-col gap-1 text-sm text-base-content/60">
          {#each debt.payments as p (p.id)}
            <div class="flex items-center justify-between gap-2">
              <span class="truncate grow">{formatDayHeader(p.date, lang)}{p.note ? ` · ${p.note}` : ''}</span>
              <span class="font-medium whitespace-nowrap amount">{symbol}{formatNumber(p.amount, decimals)}</span>
              <button type="button" class="btn btn-ghost btn-sm" disabled={busy} onclick={() => onUndoPayment(p)}>
                {t(lang, 'notes.undo')}
              </button>
            </div>
          {/each}
        </div>
      </div>
    {/if}
  </div>
</div>
