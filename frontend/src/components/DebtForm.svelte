<script lang="ts">
  import { untrack } from 'svelte';
  import {
    ApiError,
    createDebt,
    deleteDebt,
    getDebt,
    getDebts,
    recordDebtPayment,
    updateDebt,
    writeOffDebt,
  } from '../lib/api';
  import { parseDebtPrefill, recentPeople } from '../lib/debts';
  import { formatNumber, todayISO } from '../lib/format';
  import { t } from '../lib/i18n';
  import { shareTextMessage } from '../lib/liff';
  import type { AuthUser, DebtDirection, DebtItem } from '../lib/types';
  import DebtConfirmModal from './debts/DebtConfirmModal.svelte';
  import DebtPaymentsCard from './debts/DebtPaymentsCard.svelte';

  interface Props {
    user: AuthUser;
    debtId?: number;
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

  async function loadExistingDebt(id: number): Promise<void> {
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

  function validateForm(): number | null {
    if (!counterparty.trim()) {
      errorMessage = t(lang, 'debts.valPerson');
      return null;
    }
    if (!date) {
      errorMessage = t(lang, 'tx.valDate');
      return null;
    }
    const parsed = Number(amount);
    if (!Number.isFinite(parsed) || parsed <= 0) {
      errorMessage = decimals === 0 ? t(lang, 'tx.valAmountInteger') : t(lang, 'tx.valAmountPositive');
      return null;
    }
    if (decimals === 0 && !Number.isInteger(parsed)) {
      errorMessage = t(lang, 'tx.valAmountInteger');
      return null;
    }
    const rounded = Math.round(parsed * 100) / 100;
    if (decimals > 0 && Math.abs(parsed - rounded) > 1e-9) {
      errorMessage = t(lang, 'tx.valAmountDecimals');
      return null;
    }
    if (debt && rounded < debt.paid_amount) {
      errorMessage = t(lang, 'debts.valAmountBelowPaid', {
        paid: `${symbol}${formatNumber(debt.paid_amount, decimals)}`,
      });
      return null;
    }
    return rounded;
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
      debt = await action();
      successMessage = t(lang, successKey);
    } catch (err) {
      handleError(err, 'debts.actionError');
    } finally {
      busy = false;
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
      await runDebtAction(() => writeOffDebt(id), 'debts.writeOffSuccess');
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

<div class="d-flex align-items-center justify-content-between mb-3">
  <h1 class="h5 fw-semibold mb-0">
    {isEdit ? t(lang, 'debts.editTitle') : t(lang, 'debts.newTitle')}
  </h1>
  <a href="#/debts" class="btn btn-outline-secondary btn-sm">{t(lang, 'tx.back')}</a>
</div>

{#if errorMessage}
  <div class="alert alert-danger" role="alert">{errorMessage}</div>
{/if}
{#if successMessage}
  <div class="alert alert-success alert-dismissible small py-2" role="status">
    {successMessage}
    <button type="button" class="btn-close" aria-label={t(lang, 'tx.close')} onclick={() => (successMessage = '')}></button>
  </div>
{/if}

{#if loading}
  <div class="card card-compact border-0 shadow-sm">
    <div class="card-body py-5 text-center text-muted">
      <div class="spinner-border spinner-border-sm text-primary me-2" role="status">
        <span class="visually-hidden">{t(lang, 'tx.loading')}</span>
      </div>
      <span>{t(lang, 'debts.loading')}</span>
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
      onRemind={handleRemind}
      onWriteOff={() => (confirmAction = 'writeOff')}
    />
  {/if}

  <div class="card card-compact border-0 shadow-sm">
    <div class="card-body p-3 p-sm-4">
      <form onsubmit={handleSubmit} novalidate>
        <div class="mb-3">
          <label class="form-label fw-medium" for="debt-type-group">{t(lang, 'tx.type')}</label>
          <div id="debt-type-group" class="btn-group w-100" role="group" aria-label={t(lang, 'tx.typeAria')}>
            <button
              type="button"
              class="btn"
              class:btn-success={direction === 'lent'}
              class:btn-outline-secondary={direction !== 'lent'}
              aria-pressed={direction === 'lent'}
              onclick={() => (direction = 'lent')}
            >
              {t(lang, 'debts.directionLent')}
            </button>
            <button
              type="button"
              class="btn"
              class:btn-danger={direction === 'borrowed'}
              class:btn-outline-secondary={direction !== 'borrowed'}
              aria-pressed={direction === 'borrowed'}
              onclick={() => (direction = 'borrowed')}
            >
              {t(lang, 'debts.directionBorrowed')}
            </button>
          </div>
        </div>

        <div class="mb-3">
          <label for="debt-date" class="form-label fw-medium">{t(lang, 'tx.date')}</label>
          <input id="debt-date" type="date" class="form-control" bind:value={date} required />
        </div>

        <div class="mb-3">
          <label for="debt-person" class="form-label fw-medium">{t(lang, 'debts.personLabel')}</label>
          <input
            id="debt-person"
            type="text"
            class="form-control"
            maxlength="128"
            autocomplete="off"
            placeholder={t(lang, 'debts.personPlaceholder')}
            bind:value={counterparty}
            required
          />
          {#if !isEdit && people.length > 0}
            <div class="d-flex flex-wrap gap-1 mt-2">
              {#each people as name (name)}
                <button
                  type="button"
                  class="badge rounded-pill border-0"
                  class:text-bg-primary={counterparty.trim().toLowerCase() === name.toLowerCase()}
                  class:bg-body-secondary={counterparty.trim().toLowerCase() !== name.toLowerCase()}
                  class:text-body-secondary={counterparty.trim().toLowerCase() !== name.toLowerCase()}
                  onclick={() => (counterparty = name)}
                >
                  {name}
                </button>
              {/each}
            </div>
          {/if}
        </div>

        <div class="mb-3">
          <label for="debt-amount" class="form-label fw-medium">{t(lang, 'tx.amount')}</label>
          <div class="input-group">
            <span class="input-group-text fw-semibold">{symbol}</span>
            <input
              id="debt-amount"
              type="number"
              inputmode={decimals > 0 ? 'decimal' : 'numeric'}
              min={decimals > 0 ? '0.01' : '1'}
              step={decimals > 0 ? '0.01' : '1'}
              class="form-control"
              placeholder={decimals > 0 ? '0.00' : '0'}
              bind:value={amount}
              required
            />
          </div>
        </div>

        <div class="mb-3">
          <label for="debt-due-date" class="form-label fw-medium">
            {t(lang, 'debts.dueDate')}
            <span class="text-muted fw-normal">{t(lang, 'export.optional')}</span>
          </label>
          <input id="debt-due-date" type="date" class="form-control" min={date} bind:value={dueDate} />
        </div>

        <div class="mb-4">
          <label for="debt-note" class="form-label fw-medium">
            {t(lang, 'tx.note')}
            <span class="text-muted fw-normal">{t(lang, 'export.optional')}</span>
          </label>
          <textarea
            id="debt-note"
            class="form-control"
            rows="3"
            maxlength="500"
            placeholder={t(lang, 'debts.notePlaceholder')}
            bind:value={note}
          ></textarea>
          <div class="form-text text-end">{note.trim().length}/500</div>
        </div>

        <div class="d-flex flex-wrap align-items-center justify-content-between gap-2">
          {#if isEdit}
            <button
              type="button"
              class="btn btn-outline-danger"
              disabled={saving || busy}
              onclick={() => (confirmAction = 'delete')}
            >
              {t(lang, 'tx.delete')}
            </button>
          {:else}
            <span></span>
          {/if}

          <div class="d-flex align-items-center gap-2">
            <a href="#/debts" class="btn btn-outline-secondary">{t(lang, 'tx.cancel')}</a>
            <button type="submit" class="btn btn-primary" disabled={saving || busy}>
              {#if saving}
                <span class="spinner-border spinner-border-sm me-1" role="status" aria-hidden="true"></span>
              {/if}
              {isEdit ? t(lang, 'tx.saveChanges') : t(lang, 'debts.save')}
            </button>
          </div>
        </div>
      </form>
    </div>
  </div>
{/if}

<DebtConfirmModal
  open={confirmAction !== null}
  {lang}
  title={t(lang, confirmAction === 'writeOff' ? 'debts.writeOffModalTitle' : 'debts.deleteModalTitle')}
  body={t(lang, confirmAction === 'writeOff' ? 'debts.writeOffConfirm' : 'debts.deleteConfirm')}
  confirmLabel={t(lang, confirmAction === 'writeOff' ? 'debts.writeOff' : 'tx.delete')}
  variant={confirmAction === 'writeOff' ? 'primary' : 'danger'}
  {busy}
  onCancel={() => (confirmAction = null)}
  onConfirm={handleConfirm}
/>
