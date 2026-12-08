<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import {
    ApiError,
    createDebt,
    deleteDebt,
    getDebts,
    recordDebtPayment,
    writeOffDebt,
  } from '../lib/api';
  import { formatDayHeader, formatNumber, todayISO } from '../lib/format';
  import { t } from '../lib/i18n';
  import { shareTextMessage } from '../lib/liff';
  import type {
    AuthUser,
    DebtDirection,
    DebtItem,
    DebtListResponse,
  } from '../lib/types';

  interface Props {
    user: AuthUser;
    onUnauthorized: () => void;
  }

  let { user, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);
  const today = $derived(todayISO(user.timezone));

  let loading = $state(true);
  let loadError = $state('');
  let actionFeedback = $state<{ type: 'success' | 'danger'; message: string } | null>(null);
  let data = $state<DebtListResponse | null>(null);

  let statusFilter = $state<'open' | 'settled' | 'all'>('open');
  let selectedPerson = $state('');

  // Add IOU form state
  let showAddForm = $state(false);
  let direction = $state<DebtDirection>('lent');
  let counterparty = $state('');
  let amount = $state('');
  let date = $state(untrack(() => todayISO(user.timezone)));
  let dueDate = $state('');
  let note = $state('');
  let saving = $state(false);

  // Inline payment & menu state
  let payingDebtId = $state<number | null>(null);
  let paymentAmount = $state('');
  let busyDebtId = $state<number | null>(null);
  let expandedHistoryIds = $state<number[]>([]);
  let openMenuDebtId = $state<number | null>(null);

  const symbol = $derived(data?.currency_symbol || user.currency_symbol || '$');
  const decimals = $derived(data?.currency_decimals ?? user.currency_decimals ?? 0);

  const visibleDebts = $derived.by(() => {
    if (!data) {
      return [] as DebtItem[];
    }
    const personLower = selectedPerson.trim().toLowerCase();
    return data.debts.filter((d) => {
      if (statusFilter === 'open' && d.status === 'settled') {
        return false;
      }
      if (statusFilter === 'settled' && d.status !== 'settled') {
        return false;
      }
      if (personLower && d.counterparty.trim().toLowerCase() !== personLower) {
        return false;
      }
      return true;
    });
  });

  async function loadDebts(): Promise<void> {
    loading = true;
    loadError = '';
    try {
      data = await getDebts();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      loadError = err instanceof Error ? err.message : t(lang, 'debts.loadError');
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    void loadDebts();
  });

  function handleWindowKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') {
      openMenuDebtId = null;
    }
  }

  function handleWindowClick(event: MouseEvent): void {
    const target = event.target as HTMLElement | null;
    if (openMenuDebtId !== null && (!target || !target.closest('.debt-menu-wrap'))) {
      openMenuDebtId = null;
    }
  }

  async function handleCreateDebt(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    actionFeedback = null;

    const cleanPerson = counterparty.trim();
    const parsedAmount = Number(amount);
    if (!cleanPerson || !Number.isFinite(parsedAmount) || parsedAmount <= 0) {
      actionFeedback = { type: 'danger', message: t(lang, 'debts.actionError') };
      return;
    }

    saving = true;
    try {
      await createDebt({
        direction,
        counterparty: cleanPerson,
        amount: parsedAmount,
        date: date || today,
        due_date: dueDate || undefined,
        note: note.trim(),
      });
      counterparty = '';
      amount = '';
      dueDate = '';
      note = '';
      showAddForm = false;
      await loadDebts();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      actionFeedback = {
        type: 'danger',
        message: err instanceof Error ? err.message : t(lang, 'debts.actionError'),
      };
    } finally {
      saving = false;
    }
  }

  async function handlePaymentSubmit(debt: DebtItem, settleAll: boolean): Promise<void> {
    actionFeedback = null;
    openMenuDebtId = null;
    const amt = settleAll ? undefined : Number(paymentAmount);
    if (!settleAll && (!Number.isFinite(amt) || (amt ?? 0) <= 0)) {
      actionFeedback = { type: 'danger', message: t(lang, 'debts.actionError') };
      return;
    }

    busyDebtId = debt.id;
    try {
      await recordDebtPayment(debt.id, settleAll ? { settle_all: true } : { amount: amt });
      payingDebtId = null;
      paymentAmount = '';
      await loadDebts();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      actionFeedback = {
        type: 'danger',
        message: err instanceof Error ? err.message : t(lang, 'debts.actionError'),
      };
    } finally {
      busyDebtId = null;
    }
  }

  async function handleWriteOff(debt: DebtItem): Promise<void> {
    actionFeedback = null;
    openMenuDebtId = null;
    busyDebtId = debt.id;
    try {
      await writeOffDebt(debt.id);
      await loadDebts();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      actionFeedback = {
        type: 'danger',
        message: err instanceof Error ? err.message : t(lang, 'debts.actionError'),
      };
    } finally {
      busyDebtId = null;
    }
  }

  async function handleDelete(debt: DebtItem): Promise<void> {
    actionFeedback = null;
    openMenuDebtId = null;
    busyDebtId = debt.id;
    try {
      await deleteDebt(debt.id);
      await loadDebts();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      actionFeedback = {
        type: 'danger',
        message: err instanceof Error ? err.message : t(lang, 'debts.actionError'),
      };
    } finally {
      busyDebtId = null;
    }
  }

  async function handleSendReminder(debt: DebtItem): Promise<void> {
    actionFeedback = null;
    openMenuDebtId = null;
    const text = t(lang, 'debts.reminderText', {
      person: debt.counterparty,
      symbol,
      amount: formatNumber(debt.remaining, decimals),
      note: debt.note || debt.date,
    });
    const outcome = await shareTextMessage(text);
    if (outcome === 'shared') {
      actionFeedback = { type: 'success', message: t(lang, 'debts.reminderSent') };
    } else if (outcome === 'copied') {
      actionFeedback = { type: 'success', message: t(lang, 'debts.reminderCopied') };
    }
  }

  function toggleHistory(id: number): void {
    if (expandedHistoryIds.includes(id)) {
      expandedHistoryIds = expandedHistoryIds.filter((item) => item !== id);
    } else {
      expandedHistoryIds = [...expandedHistoryIds, id];
    }
  }

  function personInitial(name: string): string {
    return (name.trim().charAt(0) || '?').toUpperCase();
  }
</script>

<svelte:window onkeydown={handleWindowKeydown} onclick={handleWindowClick} />

<div class="d-flex align-items-center justify-content-between gap-2 mb-3">
  <div>
    <h1 class="h5 fw-semibold mb-0">{t(lang, 'debts.title')}</h1>
    <p class="text-body-secondary small mb-0">{t(lang, 'debts.subtitle')}</p>
  </div>

  <button
    type="button"
    class="btn btn-sm text-nowrap"
    class:btn-primary={!showAddForm}
    class:btn-outline-secondary={showAddForm}
    onclick={() => (showAddForm = !showAddForm)}
  >
    {showAddForm ? t(lang, 'debts.cancelAdd') : t(lang, 'debts.addBtn')}
  </button>
</div>

{#if actionFeedback}
  <div class="alert alert-{actionFeedback.type} alert-dismissible fade show small py-2 mb-3" role="alert">
    <span>{actionFeedback.message}</span>
    <button
      type="button"
      class="btn-close"
      aria-label={t(lang, 'settings.close')}
      onclick={() => (actionFeedback = null)}
    ></button>
  </div>
{/if}

{#if showAddForm}
  <div class="card card-compact border-0 shadow-sm mb-3">
    <div class="card-body p-3 p-sm-4">
      <form onsubmit={handleCreateDebt} class="row g-3">
        <div class="col-12">
          <div class="btn-group w-100" role="group" aria-label={t(lang, 'tx.type')}>
            <button
              type="button"
              class="btn btn-sm"
              class:btn-success={direction === 'lent'}
              class:btn-outline-secondary={direction !== 'lent'}
              onclick={() => (direction = 'lent')}
              disabled={saving}
            >
              {t(lang, 'debts.directionLent')}
            </button>
            <button
              type="button"
              class="btn btn-sm"
              class:btn-danger={direction === 'borrowed'}
              class:btn-outline-secondary={direction !== 'borrowed'}
              onclick={() => (direction = 'borrowed')}
              disabled={saving}
            >
              {t(lang, 'debts.directionBorrowed')}
            </button>
          </div>
        </div>

        <div class="col-12 col-sm-6">
          <label for="debt-person" class="form-label small fw-medium mb-1">
            {t(lang, 'debts.personLabel')}
          </label>
          <input
            id="debt-person"
            type="text"
            class="form-control form-control-sm"
            maxlength="128"
            placeholder={t(lang, 'debts.personPlaceholder')}
            bind:value={counterparty}
            required
            disabled={saving}
          />
        </div>

        <div class="col-12 col-sm-6">
          <label for="debt-amount" class="form-label small fw-medium mb-1">
            {t(lang, 'debts.amountLabel')} ({symbol})
          </label>
          <input
            id="debt-amount"
            type="number"
            class="form-control form-control-sm"
            step={decimals === 0 ? '1' : '0.01'}
            min={decimals === 0 ? '1' : '0.01'}
            bind:value={amount}
            required
            disabled={saving}
          />
        </div>

        <div class="col-6">
          <label for="debt-date" class="form-label small fw-medium mb-1">
            {t(lang, 'debts.dateLabel')}
          </label>
          <input
            id="debt-date"
            type="date"
            class="form-control form-control-sm"
            bind:value={date}
            disabled={saving}
          />
        </div>

        <div class="col-6">
          <label for="debt-due-date" class="form-label small fw-medium mb-1">
            {t(lang, 'debts.dueDateLabel')}
          </label>
          <input
            id="debt-due-date"
            type="date"
            class="form-control form-control-sm"
            bind:value={dueDate}
            disabled={saving}
          />
        </div>

        <div class="col-12">
          <label for="debt-note" class="form-label small fw-medium mb-1">
            {t(lang, 'debts.noteLabel')}
          </label>
          <input
            id="debt-note"
            type="text"
            class="form-control form-control-sm"
            maxlength="500"
            placeholder={t(lang, 'debts.notePlaceholder')}
            bind:value={note}
            disabled={saving}
          />
        </div>

        <div class="col-12 d-flex justify-content-end">
          <button type="submit" class="btn btn-primary btn-sm px-4" disabled={saving}>
            {saving ? t(lang, 'debts.saving') : t(lang, 'debts.save')}
          </button>
        </div>
      </form>
    </div>
  </div>
{/if}

{#if loadError}
  <div class="alert alert-danger d-flex align-items-center justify-content-between gap-2" role="alert">
    <span>{loadError}</span>
    <button type="button" class="btn btn-outline-danger btn-sm" onclick={() => loadDebts()}>
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading}
  <div class="card card-compact border-0 shadow-sm">
    <div class="card-body py-5 text-center text-muted">
      <div class="spinner-border spinner-border-sm text-primary me-2" role="status">
        <span class="visually-hidden">{t(lang, 'dashboard.loading')}</span>
      </div>
      <span>{t(lang, 'dashboard.loading')}</span>
    </div>
  </div>
{:else if data}
  <div class="row g-2 mb-3">
    <div class="col-4">
      <div class="card card-compact summary-card border-0 shadow-sm h-100">
        <div class="card-body">
          <div class="text-body-secondary small">{t(lang, 'debts.owedToYou')}</div>
          <div class="fw-bold text-success text-truncate">
            +{symbol}{formatNumber(data.total_owed_to_you, decimals)}
          </div>
        </div>
      </div>
    </div>

    <div class="col-4">
      <div class="card card-compact summary-card border-0 shadow-sm h-100">
        <div class="card-body">
          <div class="text-body-secondary small">{t(lang, 'debts.youOwe')}</div>
          <div class="fw-bold text-danger text-truncate">
            -{symbol}{formatNumber(data.total_you_owe, decimals)}
          </div>
        </div>
      </div>
    </div>

    <div class="col-4">
      <div class="card card-compact summary-card border-0 shadow-sm h-100">
        <div class="card-body">
          <div class="text-body-secondary small">{t(lang, 'debts.netBalance')}</div>
          <div
            class="fw-bold text-truncate"
            class:text-primary={data.net_balance >= 0}
            class:text-danger={data.net_balance < 0}
          >
            {data.net_balance < 0 ? '-' : ''}{symbol}{formatNumber(Math.abs(data.net_balance), decimals)}
          </div>
        </div>
      </div>
    </div>
  </div>

  <!-- Clean unboxed filter strip -->
  <div class="d-flex flex-column gap-2 mb-3">
    <div class="d-flex flex-wrap align-items-center justify-content-between gap-2">
      <div class="d-flex align-items-center gap-1">
        <button
          type="button"
          class="btn btn-sm rounded-pill px-3"
          class:btn-primary={statusFilter === 'open'}
          class:btn-outline-secondary={statusFilter !== 'open'}
          onclick={() => (statusFilter = 'open')}
        >
          {t(lang, 'debts.filterOpen')} ({data.open_count})
        </button>
        <button
          type="button"
          class="btn btn-sm rounded-pill px-3"
          class:btn-primary={statusFilter === 'settled'}
          class:btn-outline-secondary={statusFilter !== 'settled'}
          onclick={() => (statusFilter = 'settled')}
        >
          {t(lang, 'debts.filterSettled')}
        </button>
        <button
          type="button"
          class="btn btn-sm rounded-pill px-3"
          class:btn-primary={statusFilter === 'all'}
          class:btn-outline-secondary={statusFilter !== 'all'}
          onclick={() => (statusFilter = 'all')}
        >
          {t(lang, 'debts.filterAll')}
        </button>
      </div>
    </div>

    {#if data.people.length > 0}
      <div class="d-flex align-items-center gap-1 overflow-x-auto pb-1 debt-people-strip">
        <button
          type="button"
          class="btn btn-sm py-0 px-2 rounded-pill text-nowrap"
          style="font-size: 0.78rem;"
          class:btn-secondary={selectedPerson === ''}
          class:btn-outline-secondary={selectedPerson !== ''}
          onclick={() => (selectedPerson = '')}
        >
          {t(lang, 'debts.allPeople')}
        </button>
        {#each data.people as person (person.counterparty)}
          <button
            type="button"
            class="btn btn-sm py-0 px-2 rounded-pill text-nowrap"
            style="font-size: 0.78rem;"
            class:btn-secondary={selectedPerson.toLowerCase() === person.counterparty.toLowerCase()}
            class:btn-outline-secondary={selectedPerson.toLowerCase() !== person.counterparty.toLowerCase()}
            onclick={() =>
              (selectedPerson =
                selectedPerson.toLowerCase() === person.counterparty.toLowerCase()
                  ? ''
                  : person.counterparty)}
          >
            {person.counterparty} {person.net < 0 ? '-' : '+'}{symbol}{formatNumber(Math.abs(person.net), decimals)}
          </button>
        {/each}
      </div>
    {/if}
  </div>

  {#if visibleDebts.length === 0}
    <div class="card card-compact border-0 shadow-sm">
      <div class="card-body py-5 text-center text-body-secondary small">
        {t(lang, 'debts.empty')}
      </div>
    </div>
  {:else}
    <div class="d-flex flex-column gap-2">
      {#each visibleDebts as debt (debt.id)}
        {@const pct = debt.amount > 0 ? Math.min(100, Math.round((debt.paid_amount / debt.amount) * 100)) : 0}
        {@const isOverdue = Boolean(debt.due_date && debt.status !== 'settled' && debt.due_date < today)}
        {@const isBusy = busyDebtId === debt.id}
        {@const isLent = debt.direction === 'lent'}
        <div class="card card-compact border-0 shadow-sm">
          <div class="card-body p-3">
            <!-- Top Row: Avatar + Name/Meta + Amount -->
            <div class="d-flex align-items-center justify-content-between gap-3">
              <div class="d-flex align-items-center gap-3 min-w-0">
                <div
                  class="debt-avatar rounded-circle d-flex align-items-center justify-content-center fw-semibold flex-shrink-0"
                  class:debt-avatar-lent={isLent}
                  class:debt-avatar-borrowed={!isLent}
                >
                  {personInitial(debt.counterparty)}
                </div>
                <div class="min-w-0">
                  <div class="d-flex align-items-center gap-2 flex-wrap">
                    <span class="fw-semibold text-truncate">{debt.counterparty}</span>
                    {#if isOverdue}
                      <span class="badge text-bg-warning">
                        {t(lang, 'debts.overdue', { date: debt.due_date ?? '' })}
                      </span>
                    {:else if debt.due_date && debt.status !== 'settled'}
                      <span class="text-body-secondary" style="font-size: 0.75rem;">
                        {t(lang, 'debts.due', { date: debt.due_date })}
                      </span>
                    {/if}
                  </div>
                  <div class="text-body-secondary small text-truncate">
                    <span class:text-success={isLent} class:text-danger={!isLent}>
                      {t(lang, isLent ? 'debts.badgeLent' : 'debts.badgeBorrowed')}
                    </span>
                    <span> · {formatDayHeader(debt.date, lang)}</span>
                    {#if debt.note}
                      <span> · {debt.note}</span>
                    {/if}
                  </div>
                </div>
              </div>

              <div class="text-end flex-shrink-0">
                <div
                  class="fw-bold fs-6"
                  class:text-success={isLent && debt.status !== 'settled'}
                  class:text-danger={!isLent && debt.status !== 'settled'}
                  class:text-body-secondary={debt.status === 'settled'}
                >
                  {symbol}{formatNumber(debt.remaining > 0 ? debt.remaining : debt.amount, decimals)}
                </div>
                {#if debt.paid_amount > 0 && debt.remaining > 0}
                  <div class="text-body-secondary" style="font-size: 0.72rem;">
                    {t(lang, 'debts.paid')} {symbol}{formatNumber(debt.paid_amount, decimals)} / {symbol}{formatNumber(debt.amount, decimals)}
                  </div>
                {:else if debt.status === 'settled'}
                  <div class="text-body-secondary" style="font-size: 0.72rem;">
                    {t(lang, 'debts.statusSettled')}
                  </div>
                {/if}
              </div>
            </div>

            {#if debt.paid_amount > 0 && debt.status !== 'settled'}
              <div class="progress mt-2" style="height: 3px;">
                <div class="progress-bar" style="width: {pct}%;"></div>
              </div>
            {/if}

            {#if payingDebtId === debt.id}
              <form
                class="d-flex flex-wrap align-items-center gap-2 mt-2 pt-2 border-top"
                onsubmit={(e) => {
                  e.preventDefault();
                  void handlePaymentSubmit(debt, false);
                }}
              >
                <input
                  type="number"
                  class="form-control form-control-sm"
                  style="max-width: 150px;"
                  step={decimals === 0 ? '1' : '0.01'}
                  min={decimals === 0 ? '1' : '0.01'}
                  max={debt.remaining}
                  placeholder={t(lang, 'debts.paymentPlaceholder')}
                  bind:value={paymentAmount}
                  disabled={isBusy}
                  required
                />
                <button type="submit" class="btn btn-primary btn-sm" disabled={isBusy}>
                  {t(lang, 'debts.paymentSave')}
                </button>
                <button
                  type="button"
                  class="btn btn-outline-secondary btn-sm"
                  disabled={isBusy}
                  onclick={() => {
                    payingDebtId = null;
                    paymentAmount = '';
                  }}
                >
                  {t(lang, 'debts.paymentCancel')}
                </button>
              </form>
            {/if}

            <!-- Calm Single-Row Action Bar -->
            <div class="d-flex align-items-center gap-2 mt-2 pt-2 border-top">
              {#if debt.status !== 'settled'}
                <button
                  type="button"
                  class="btn btn-primary btn-sm px-2 py-1"
                  disabled={isBusy}
                  onclick={() => handlePaymentSubmit(debt, true)}
                >
                  {t(lang, 'debts.markSettled')}
                </button>
                <button
                  type="button"
                  class="btn btn-outline-secondary btn-sm px-2 py-1"
                  disabled={isBusy}
                  onclick={() => {
                    payingDebtId = payingDebtId === debt.id ? null : debt.id;
                    paymentAmount = String(debt.remaining);
                  }}
                >
                  {t(lang, 'debts.recordPayment')}
                </button>
                {#if isLent}
                  <button
                    type="button"
                    class="btn btn-link btn-sm text-decoration-none px-1"
                    disabled={isBusy}
                    onclick={() => handleSendReminder(debt)}
                  >
                    {t(lang, 'debts.sendReminder')}
                  </button>
                {/if}
              {/if}

              {#if debt.payments.length > 0}
                <button
                  type="button"
                  class="btn btn-link btn-sm text-body-secondary text-decoration-none px-1"
                  onclick={() => toggleHistory(debt.id)}
                >
                  {t(lang, 'debts.paymentHistory', { count: debt.payments.length })}
                </button>
              {/if}

              <div class="dropdown ms-auto debt-menu-wrap position-relative">
                <button
                  type="button"
                  class="btn btn-sm btn-outline-secondary border-0 px-2 py-1"
                  aria-label="More actions"
                  aria-expanded={openMenuDebtId === debt.id}
                  disabled={isBusy}
                  onclick={() => (openMenuDebtId = openMenuDebtId === debt.id ? null : debt.id)}
                >
                  ⋯
                </button>
                {#if openMenuDebtId === debt.id}
                  <div class="dropdown-menu dropdown-menu-end show shadow-sm" style="right: 0; left: auto; min-width: 11rem;">
                    {#if isLent && debt.status !== 'settled'}
                      <button
                        type="button"
                        class="dropdown-item small"
                        onclick={() => handleWriteOff(debt)}
                      >
                        {t(lang, 'debts.writeOff')}
                      </button>
                    {/if}
                    <button
                      type="button"
                      class="dropdown-item small text-danger"
                      onclick={() => handleDelete(debt)}
                    >
                      {t(lang, 'debts.delete')}
                    </button>
                  </div>
                {/if}
              </div>
            </div>

            {#if expandedHistoryIds.includes(debt.id) && debt.payments.length > 0}
              <div class="mt-2 pt-2 border-top small text-body-secondary d-flex flex-column gap-1">
                {#each debt.payments as p (p.id)}
                  <div class="d-flex justify-content-between">
                    <span>{p.date}{p.note ? ` · ${p.note}` : ''}</span>
                    <span class="fw-medium">+{symbol}{formatNumber(p.amount, decimals)}</span>
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        </div>
      {/each}
    </div>
  {/if}
{/if}

<style>
  .debt-avatar {
    width: 38px;
    height: 38px;
    font-size: 0.95rem;
  }

  .debt-avatar-lent {
    background-color: rgba(25, 135, 84, 0.14);
    color: #198754;
  }

  .debt-avatar-borrowed {
    background-color: rgba(220, 53, 69, 0.14);
    color: #dc3545;
  }

  .debt-people-strip {
    scrollbar-width: none;
  }

  .debt-people-strip::-webkit-scrollbar {
    display: none;
  }
</style>
