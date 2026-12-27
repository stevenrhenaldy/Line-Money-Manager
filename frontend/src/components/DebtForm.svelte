<script lang="ts">
  import { untrack } from 'svelte';
  import {
    ApiError,
    createDebt,
    deleteDebt,
    getDebt,
    getDebts,
    recordDebtPayment,
    undoDebtPayment,
    updateDebt,
    writeOffDebt,
  } from '../lib/api';
  import { parseAmountField } from '../lib/amountMath';
  import { toastPaid } from '../lib/debtUndo';
  import { expenseTextKeys, parseDebtPrefill, recentPeople, undoneTextKey } from '../lib/debts';
  import { formatDayHeader, formatNumber, todayISO } from '../lib/format';
  import { t } from '../lib/i18n';
  import { canShareInLine, shareTextMessage } from '../lib/liff.svelte';
  import { toasts } from '../lib/toast.svelte';
  import type { AuthUser, DebtDirection, DebtItem, DebtPaymentItem } from '../lib/types';
  import AmountField from './amount/AmountField.svelte';
  import ConfirmModal from './ConfirmModal.svelte';
  import DebtPaymentsCard from './debts/DebtPaymentsCard.svelte';

  interface Props {
    user: AuthUser;
    debtId?: string;
    /** Link query for a new IOU, e.g. from the split-bill app (see parseDebtPrefill). */
    prefillQuery?: string;
    onUnauthorized: () => void;
  }

  let { user, debtId, prefillQuery = '', onUnauthorized }: Props = $props();

  const isEdit = $derived(debtId !== undefined);
  const lang = $derived(user.language_code);
  const decimals = $derived(user.currency_decimals ?? 2);
  const symbol = $derived(user.currency_symbol || '$');

  let direction = $state<DebtDirection>('lent');
  let counterparty = $state('');
  let amount = $state('');
  let date = $state(untrack(() => todayISO(user.timezone)));
  let dueDate = $state('');
  let note = $state('');

  let debt = $state<DebtItem | null>(null);
  let people = $state<string[]>([]);
  let loading = $state(false);
  let saving = $state(false);
  let busy = $state(false);
  let errorMessage = $state('');
  let successMessage = $state('');
  let confirmAction = $state<'delete' | 'writeOff' | null>(null);
  /** The payment waiting for the "undo" confirmation. */
  let pendingUndo = $state<DebtPaymentItem | null>(null);

  /** From the saved IOU, not the form: unsaved edits to the type do not change what is written off. */
  const expenseKeys = $derived(expenseTextKeys(debt?.direction ?? 'lent'));
  const confirmBody = $derived(
    confirmAction === 'writeOff' && debt
      ? t(lang, expenseKeys.confirm, {
          person: debt.counterparty,
          amount: `${symbol}${formatNumber(debt.remaining, decimals)}`,
        })
      : t(lang, 'debts.deleteConfirm'),
  );

  let loadSeq = 0;

  function handleError(err: unknown, fallbackKey: string): void {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return;
    }
    errorMessage = err instanceof Error && err.message ? err.message : t(lang, fallbackKey);
  }

  function fillForm(item: DebtItem): void {
    debt = item;
    direction = item.direction;
    counterparty = item.counterparty;
    amount = String(item.amount);
    date = item.date;
    dueDate = item.due_date ?? '';
    note = item.note;
  }

  async function loadExistingDebt(id: string): Promise<void> {
    const seq = ++loadSeq;
    loading = true;
    errorMessage = '';
    try {
      const item = await getDebt(id);
      if (seq === loadSeq) {
        fillForm(item);
      }
    } catch (err) {
      if (seq === loadSeq) {
        handleError(err, 'debts.loadError');
      }
    } finally {
      if (seq === loadSeq) {
        loading = false;
      }
    }
  }

  async function loadRecentPeople(): Promise<void> {
    const seq = ++loadSeq;
    try {
      const list = await getDebts('all');
      if (seq === loadSeq) {
        people = recentPeople(list.debts);
      }
    } catch {
      // Quick-pick names are optional; the field still works without them.
    }
  }

  $effect(() => {
    const id = debtId;
    errorMessage = '';
    successMessage = '';
    if (id !== undefined) {
      void loadExistingDebt(id);
    } else {
      const prefill = parseDebtPrefill(prefillQuery);
      debt = null;
      direction = prefill.direction ?? 'lent';
      counterparty = prefill.counterparty ?? '';
      amount = prefill.amount ?? '';
      date = prefill.date ?? todayISO(user.timezone);
      dueDate = prefill.dueDate ?? '';
      note = prefill.note ?? '';
      void loadRecentPeople();
    }
  });

  // An Undo in the message at the bottom changed this IOU's payments: refresh the balances only,
  // and keep unsaved edits in the details form.
  let seenUndos = toasts.undoCount;
  $effect(() => {
    const id = debtId;
    if (toasts.undoCount === seenUndos || id === undefined) {
      return;
    }
    seenUndos = toasts.undoCount;
    getDebt(id).then(
      (item) => (debt = item),
      (err) => handleError(err, 'debts.loadError'),
    );
  });

  function validateForm(): number | null {
    if (!counterparty.trim()) {
      errorMessage = t(lang, 'debts.valPerson');
      return null;
    }
    if (!date) {
      errorMessage = t(lang, 'tx.valDate');
      return null;
    }
    const parsed = parseAmountField(amount, decimals);
    if (parsed.error !== null) {
      errorMessage = t(lang, parsed.error);
      return null;
    }
    if (debt && parsed.value < debt.paid_amount) {
      errorMessage = t(lang, 'debts.valAmountBelowPaid', {
        paid: `${symbol}${formatNumber(debt.paid_amount, decimals)}`,
      });
      return null;
    }
    return parsed.value;
  }

  async function handleSubmit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    errorMessage = '';
    successMessage = '';
    const parsedAmount = validateForm();
    if (parsedAmount === null) {
      return;
    }

    const payload = {
      direction,
      counterparty: counterparty.trim(),
      amount: parsedAmount,
      date,
      due_date: dueDate || undefined,
      note: note.trim(),
    };

    saving = true;
    try {
      if (isEdit && debtId !== undefined) {
        await updateDebt(debtId, payload);
      } else {
        await createDebt(payload);
      }
      window.location.hash = '#/debts';
    } catch (err) {
      handleError(err, 'debts.actionError');
    } finally {
      saving = false;
    }
  }

  async function runDebtAction(action: () => Promise<DebtItem>, successKey: string): Promise<void> {
    busy = true;
    errorMessage = '';
    successMessage = '';
    try {
      // Refresh balances only; keep any unsaved edits in the details form.
      const before = debt;
      const after = await action();
      debt = after;
      if (before) {
        toastPaid(lang, t(lang, successKey), before, after);
      }
    } catch (err) {
      handleError(err, 'debts.actionError');
    } finally {
      busy = false;
    }
  }

  async function confirmUndoPayment(): Promise<void> {
    const before = debt;
    const payment = pendingUndo;
    if (!before || !payment) {
      return;
    }
    busy = true;
    errorMessage = '';
    successMessage = '';
    try {
      const result = await undoDebtPayment(before.id, payment.id);
      debt = result.debt;
      toasts.show(t(lang, undoneTextKey(before, payment, result)));
    } catch (err) {
      handleError(err, 'debts.actionError');
    } finally {
      busy = false;
      pendingUndo = null;
    }
  }

  function handleRecordPayment(paymentAmount: number | null): void {
    if (debtId === undefined) {
      return;
    }
    const id = debtId;
    void runDebtAction(
      () => recordDebtPayment(id, paymentAmount === null ? { settle_all: true } : { amount: paymentAmount }),
      paymentAmount === null ? 'debts.settledSuccess' : 'debts.paymentSuccess',
    );
  }

  async function handleRemind(): Promise<void> {
    if (!debt) {
      return;
    }
    const outcome = await shareTextMessage(
      t(lang, 'debts.reminderText', {
        person: debt.counterparty,
        symbol,
        amount: formatNumber(debt.remaining, decimals),
        note: debt.note || debt.date,
      }),
    );
    if (outcome === 'shared') {
      successMessage = t(lang, 'debts.reminderSent');
    } else if (outcome === 'copied') {
      successMessage = t(lang, 'debts.reminderCopied');
    }
  }

  async function handleConfirm(): Promise<void> {
    if (debtId === undefined) {
      return;
    }
    const id = debtId;
    if (confirmAction === 'writeOff') {
      await runDebtAction(() => writeOffDebt(id), expenseKeys.done);
      confirmAction = null;
      return;
    }

    busy = true;
    errorMessage = '';
    try {
      await deleteDebt(id);
      confirmAction = null;
      window.location.hash = '#/debts';
    } catch (err) {
      confirmAction = null;
      handleError(err, 'debts.actionError');
    } finally {
      busy = false;
    }
  }
</script>

<div class="flex items-center justify-between gap-2 mb-4">
  <h1 class="text-lg font-semibold">
    {isEdit ? t(lang, 'debts.editTitle') : t(lang, 'debts.newTitle')}
  </h1>
  <a href="#/debts" class="btn btn-ghost btn-sm">{t(lang, 'tx.back')}</a>
</div>

{#if errorMessage}
  <div class="alert alert-error alert-soft mb-4" role="alert">{errorMessage}</div>
{/if}
{#if successMessage}
  <div class="alert alert-success alert-soft text-sm py-2 mb-4 flex items-center justify-between gap-2" role="status">
    <span>{successMessage}</span>
    <button
      type="button"
      class="btn btn-sm btn-ghost btn-circle"
      aria-label={t(lang, 'tx.close')}
      onclick={() => (successMessage = '')}
    >✕</button>
  </div>
{/if}

{#if loading}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 py-12 text-center text-base-content/60 flex items-center justify-center gap-2" role="status">
      <span class="loading loading-spinner loading-sm text-primary"></span>
      <span>{t(lang, 'debts.loading')}</span>
      <span class="sr-only">{t(lang, 'tx.loading')}</span>
    </div>
  </div>
{:else}
  {#if debt}
    <DebtPaymentsCard
      {debt}
      {lang}
      {symbol}
      {decimals}
      {busy}
      onRecordPayment={handleRecordPayment}
      onUndoPayment={(payment) => (pendingUndo = payment)}
      onRemind={canShareInLine() ? handleRemind : undefined}
      onWriteOff={() => (confirmAction = 'writeOff')}
    />
  {/if}

  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 sm:p-6">
      <form onsubmit={handleSubmit} novalidate>
        <div class="mb-4">
          <label class="block text-sm font-medium mb-1.5" for="debt-type-group">{t(lang, 'tx.type')}</label>
          <div id="debt-type-group" class="join w-full" role="group" aria-label={t(lang, 'tx.typeAria')}>
            <button
              type="button"
              class="btn join-item flex-1 gap-2"
              class:btn-success={direction === 'lent'}
              aria-pressed={direction === 'lent'}
              onclick={() => (direction = 'lent')}
            >
              <svg class="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 17 17 7M8 7h9v9"/></svg>
              {t(lang, 'debts.directionLent')}
            </button>
            <button
              type="button"
              class="btn join-item flex-1 gap-2"
              class:btn-error={direction === 'borrowed'}
              aria-pressed={direction === 'borrowed'}
              onclick={() => (direction = 'borrowed')}
            >
              <svg class="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M17 7 7 17M16 17H7V8"/></svg>
              {t(lang, 'debts.directionBorrowed')}
            </button>
          </div>
        </div>

        <div class="mb-4">
          <label for="debt-date" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.date')}</label>
          <input id="debt-date" type="date" class="input w-full" bind:value={date} required />
        </div>

        <div class="mb-4">
          <label for="debt-person" class="block text-sm font-medium mb-1.5">{t(lang, 'debts.personLabel')}</label>
          <input
            id="debt-person"
            type="text"
            class="input w-full"
            maxlength="128"
            autocomplete="off"
            placeholder={t(lang, 'debts.personPlaceholder')}
            bind:value={counterparty}
            required
          />
          {#if !isEdit && people.length > 0}
            <div class="flex flex-wrap gap-1 mt-2">
              {#each people as name (name)}
                <button
                  type="button"
                  class="badge border-0 cursor-pointer"
                  class:badge-primary={counterparty.trim().toLowerCase() === name.toLowerCase()}
                  class:bg-base-300={counterparty.trim().toLowerCase() !== name.toLowerCase()}
                  onclick={() => (counterparty = name)}
                >
                  {name}
                </button>
              {/each}
            </div>
          {/if}
        </div>

        <AmountField {lang} id="debt-amount" {symbol} {decimals} bind:value={amount} />

        <div class="mb-4">
          <label for="debt-due-date" class="block text-sm font-medium mb-1.5">
            {t(lang, 'debts.dueDate')}
            <span class="font-normal text-base-content/60">{t(lang, 'export.optional')}</span>
          </label>
          <input id="debt-due-date" type="date" class="input w-full" min={date} bind:value={dueDate} />
        </div>

        <div class="mb-6">
          <label for="debt-note" class="block text-sm font-medium mb-1.5">
            {t(lang, 'tx.note')}
            <span class="font-normal text-base-content/60">{t(lang, 'export.optional')}</span>
          </label>
          <textarea
            id="debt-note"
            class="textarea w-full"
            rows="3"
            maxlength="500"
            placeholder={t(lang, 'debts.notePlaceholder')}
            bind:value={note}
          ></textarea>
          <span class="block text-xs text-base-content/60 text-end mt-1">{note.trim().length}/500</span>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-2">
          {#if isEdit}
            <button
              type="button"
              class="btn btn-outline btn-error"
              disabled={saving || busy}
              onclick={() => (confirmAction = 'delete')}
            >
              {t(lang, 'tx.delete')}
            </button>
          {:else}
            <span></span>
          {/if}

          <div class="flex items-center gap-2">
            <a href="#/debts" class="btn btn-ghost">{t(lang, 'tx.cancel')}</a>
            <button type="submit" class="btn btn-primary" disabled={saving || busy}>
              {#if saving}
                <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
              {/if}
              {isEdit ? t(lang, 'tx.saveChanges') : t(lang, 'debts.save')}
            </button>
          </div>
        </div>
      </form>
    </div>
  </div>
{/if}

<ConfirmModal
  open={confirmAction !== null}
  {lang}
  title={t(lang, confirmAction === 'writeOff' ? expenseKeys.title : 'debts.deleteModalTitle')}
  body={confirmBody}
  confirmLabel={t(lang, confirmAction === 'writeOff' ? expenseKeys.action : 'tx.delete')}
  variant={confirmAction === 'writeOff' ? 'primary' : 'danger'}
  {busy}
  onCancel={() => (confirmAction = null)}
  onConfirm={handleConfirm}
/>

<ConfirmModal
  open={pendingUndo !== null}
  {lang}
  title={t(lang, 'debts.undoPaymentTitle')}
  body={pendingUndo
    ? t(lang, 'debts.undoPaymentConfirm', {
        amount: `${symbol}${formatNumber(pendingUndo.amount, decimals)}`,
        date: formatDayHeader(pendingUndo.date, lang),
      })
    : ''}
  confirmLabel={t(lang, 'notes.undo')}
  variant="primary"
  {busy}
  onCancel={() => (pendingUndo = null)}
  onConfirm={confirmUndoPayment}
/>
