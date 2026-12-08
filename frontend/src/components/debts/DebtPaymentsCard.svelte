<script lang="ts">
  import { formatDayHeader, formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import type { DebtItem } from '../../lib/types';

  interface Props {
    debt: DebtItem;
    lang: string;
    symbol: string;
    decimals: number;
    busy: boolean;
    /** amount === null settles the remaining balance in full. */
    onRecordPayment: (amount: number | null) => void;
    onRemind: () => void;
    onWriteOff: () => void;
  }

  let { debt, lang, symbol, decimals, busy, onRecordPayment, onRemind, onWriteOff }: Props = $props();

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

<div class="card card-compact border-0 shadow-sm mb-3">
  <div class="card-body p-3 p-sm-4">
    <div class="d-flex align-items-baseline justify-content-between gap-2 mb-2">
      <span class="fw-medium">{t(lang, 'debts.remainingLabel')}</span>
      <span
        class="fs-5 fw-bold"
        class:text-success={isLent && !isSettled}
        class:text-danger={!isLent && !isSettled}
        class:text-body-secondary={isSettled}
      >
        {symbol}{formatNumber(debt.remaining, decimals)}
      </span>
    </div>

    <div class="progress" style="height: 6px;" role="progressbar" aria-valuenow={pct} aria-valuemin="0" aria-valuemax="100">
      <div class="progress-bar" class:bg-success={isLent} class:bg-danger={!isLent} style="width: {pct}%;"></div>
    </div>
    <div class="form-text mb-3">
      {t(lang, 'debts.paidOf', {
        paid: `${symbol}${formatNumber(debt.paid_amount, decimals)}`,
        total: `${symbol}${formatNumber(debt.amount, decimals)}`,
      })}
    </div>

    {#if isSettled}
      <div class="alert alert-success small py-2 mb-0" role="status">{t(lang, 'debts.settledNotice')}</div>
    {:else}
      <form onsubmit={submitPartial} novalidate>
        <label for="debt-payment" class="form-label fw-medium">{t(lang, 'debts.recordPayment')}</label>
        <div class="input-group">
          <span class="input-group-text fw-semibold">{symbol}</span>
          <input
            id="debt-payment"
            type="number"
            inputmode={decimals > 0 ? 'decimal' : 'numeric'}
            min={decimals > 0 ? '0.01' : '1'}
            step={decimals > 0 ? '0.01' : '1'}
            max={debt.remaining}
            class="form-control"
            placeholder={decimals > 0 ? '0.00' : '0'}
            bind:value={paymentAmount}
            disabled={busy}
          />
          <button type="submit" class="btn btn-outline-primary" disabled={busy || !paymentValid}>
            {t(lang, 'debts.recordPaymentBtn')}
          </button>
        </div>
      </form>

      <div class="d-flex flex-wrap align-items-center gap-2 mt-3">
        <button type="button" class="btn btn-success" disabled={busy} onclick={() => onRecordPayment(null)}>
          {#if busy}
            <span class="spinner-border spinner-border-sm me-1" role="status" aria-hidden="true"></span>
          {/if}
          {t(lang, 'debts.settleFull', { amount: `${symbol}${formatNumber(debt.remaining, decimals)}` })}
        </button>
        {#if isLent}
          <button type="button" class="btn btn-outline-secondary" disabled={busy} onclick={onRemind}>
            {t(lang, 'debts.sendReminder')}
          </button>
        {/if}
      </div>
      {#if isLent}
        <button
          type="button"
          class="btn btn-link btn-sm text-body-secondary text-decoration-none px-0 mt-2"
          disabled={busy}
          onclick={onWriteOff}
        >
          {t(lang, 'debts.writeOff')}
        </button>
      {/if}
    {/if}

    {#if debt.payments.length > 0}
      <div class="mt-3 pt-3 border-top">
        <div class="small fw-medium mb-2">{t(lang, 'debts.paymentHistory', { count: debt.payments.length })}</div>
        <div class="d-flex flex-column gap-1 small text-body-secondary">
          {#each debt.payments as p (p.id)}
            <div class="d-flex justify-content-between gap-2">
              <span class="text-truncate">{formatDayHeader(p.date, lang)}{p.note ? ` · ${p.note}` : ''}</span>
              <span class="fw-medium text-nowrap">{symbol}{formatNumber(p.amount, decimals)}</span>
            </div>
          {/each}
        </div>
      </div>
    {/if}
  </div>
</div>
