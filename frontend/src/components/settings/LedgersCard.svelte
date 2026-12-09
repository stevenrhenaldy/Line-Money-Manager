<script lang="ts">
  import { ApiError, createLedger, setLineLedger, updateLedger } from '../../lib/api';
  import { t } from '../../lib/i18n';
  import { ledgerLabel } from '../../lib/ledgers';
  import type { Currency, LedgerItem } from '../../lib/types';
  import HideCentsCheck from './HideCentsCheck.svelte';

  /** Matches MaxLedgersPerUser in the backend ledger service. */
  const MAX_LEDGERS = 20;
  const NAME_MAX = 64;

  interface Props {
    lang: string;
    ledgers: LedgerItem[];
    currencies: Currency[];
    /** Reloads the shared ledger list after a change. */
    onLedgersChanged: () => Promise<void>;
    onSwitchLedger: (ledgerId: number) => Promise<void>;
    onUnauthorized: () => void;
  }

  let { lang, ledgers, currencies, onLedgersChanged, onSwitchLedger, onUnauthorized }: Props = $props();

  let newName = $state('');
  let newCurrencyId = $state<number | ''>('');
  let newHideCents = $state(false);
  let adding = $state(false);

  let editingId = $state<number | null>(null);
  let editName = $state('');
  let editCurrencyId = $state<number | ''>('');
  let editHideCents = $state(false);
  let busyId = $state<number | null>(null);

  let errorMessage = $state('');
  let successMessage = $state('');

  const atLimit = $derived(ledgers.length >= MAX_LEDGERS);

  $effect(() => {
    if (newCurrencyId === '' && currencies.length > 0) {
      newCurrencyId = currencies[0].id;
    }
  });

  function currencyText(ledger: LedgerItem): string {
    return ledger.currency_symbol
      ? `${ledger.currency_code} · ${ledger.currency_symbol}`
      : ledger.currency_code;
  }

  /** Runs a ledger action with shared busy, error and 401 handling. */
  async function run(id: number | null, action: () => Promise<void>, success: string): Promise<boolean> {
    errorMessage = '';
    successMessage = '';
    busyId = id;
    try {
      await action();
      successMessage = success;
      return true;
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return false;
      }
      errorMessage = err instanceof Error && err.message ? err.message : t(lang, 'ledgers.saveError');
      return false;
    } finally {
      busyId = null;
    }
  }

  async function handleAdd(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (newCurrencyId === '') {
      return;
    }
    adding = true;
    const ok = await run(
      null,
      async () => {
        await createLedger({
          name: newName.trim(),
          currency_id: Number(newCurrencyId),
          hide_cents: newHideCents,
        });
        await onLedgersChanged();
      },
      t(lang, 'ledgers.created'),
    );
    adding = false;
    if (ok) {
      newName = '';
      newHideCents = false;
    }
  }

  function currencyById(id: number | ''): Currency | undefined {
    return currencies.find((c) => c.id === id);
  }

  function startEdit(ledger: LedgerItem): void {
    editingId = ledger.id;
    editName = ledger.name;
    editCurrencyId = ledger.currency_id ?? '';
    editHideCents = ledger.hide_cents;
    errorMessage = '';
    successMessage = '';
  }

  async function saveEdit(ledger: LedgerItem): Promise<void> {
    if (editCurrencyId === '') {
      return;
    }
    const ok = await run(
      ledger.id,
      async () => {
        await updateLedger(ledger.id, {
          name: editName.trim(),
          currency_id: Number(editCurrencyId),
          archived: ledger.archived,
          hide_cents: editHideCents,
        });
        await onLedgersChanged();
      },
      t(lang, 'ledgers.saved'),
    );
    if (ok) {
      editingId = null;
    }
  }

  async function setArchived(ledger: LedgerItem, archived: boolean): Promise<void> {
    if (ledger.currency_id === null) {
      return;
    }
    const currencyId = ledger.currency_id;
    await run(
      ledger.id,
      async () => {
        await updateLedger(ledger.id, {
          name: ledger.name,
          currency_id: currencyId,
          archived,
          hide_cents: ledger.hide_cents,
        });
        await onLedgersChanged();
      },
      t(lang, 'ledgers.saved'),
    );
  }

  async function use(ledger: LedgerItem): Promise<void> {
    await run(
      ledger.id,
      () => onSwitchLedger(ledger.id),
      t(lang, 'ledgers.switched', { name: ledgerLabel(lang, ledger.display_name) }),
    );
  }

  async function useForLine(ledger: LedgerItem): Promise<void> {
    await run(
      ledger.id,
      async () => {
        await setLineLedger(ledger.id);
        await onLedgersChanged();
      },
      t(lang, 'ledgers.lineSet', { name: ledgerLabel(lang, ledger.display_name) }),
    );
  }
</script>

<div class="card card-compact border-0 shadow-sm">
  <div class="card-body p-3 p-sm-4">
    <h2 class="h6 fw-semibold mb-1">{t(lang, 'ledgers.title')}</h2>
    <p class="text-body-secondary small mb-3">{t(lang, 'ledgers.subtitle')}</p>

    {#if errorMessage}
      <div class="alert alert-danger small py-2 mb-3" role="alert">{errorMessage}</div>
    {/if}
    {#if successMessage}
      <div class="alert alert-success small py-2 mb-3" role="status">{successMessage}</div>
    {/if}

    <div class="list-group list-group-flush mb-4">
      {#each ledgers as ledger (ledger.id)}
        <div class="list-group-item px-0 py-2">
          {#if editingId === ledger.id}
            <div class="row g-2 align-items-end">
              <div class="col-12 col-sm-5">
                <label for={`ledger-name-${ledger.id}`} class="form-label small fw-medium mb-1">
                  {t(lang, 'ledgers.nameLabel')}
                </label>
                <input
                  id={`ledger-name-${ledger.id}`}
                  type="text"
                  class="form-control form-control-sm"
                  maxlength={NAME_MAX}
                  placeholder={ledger.currency_code}
                  bind:value={editName}
                  disabled={busyId === ledger.id}
                />
              </div>
              <div class="col-12 col-sm-4">
                <label for={`ledger-currency-${ledger.id}`} class="form-label small fw-medium mb-1">
                  {t(lang, 'ledgers.currencyLabel')}
                </label>
                <select
                  id={`ledger-currency-${ledger.id}`}
                  class="form-select form-select-sm"
                  bind:value={editCurrencyId}
                  disabled={busyId === ledger.id}
                >
                  {#each currencies as currency (currency.id)}
                    <option value={currency.id}>{currency.code} ({currency.symbol})</option>
                  {/each}
                </select>
              </div>
              <div class="col-12 col-sm-3 d-flex gap-2">
                <button
                  type="button"
                  class="btn btn-primary btn-sm flex-fill"
                  disabled={busyId === ledger.id}
                  onclick={() => saveEdit(ledger)}
                >
                  {t(lang, 'ledgers.save')}
                </button>
                <button
                  type="button"
                  class="btn btn-outline-secondary btn-sm flex-fill"
                  disabled={busyId === ledger.id}
                  onclick={() => (editingId = null)}
                >
                  {t(lang, 'ledgers.cancel')}
                </button>
              </div>
              <div class="col-12">
                <div class="form-text small mt-0">{t(lang, 'ledgers.currencyChangeHint')}</div>
              </div>
              <div class="col-12">
                <HideCentsCheck
                  {lang}
                  id={`ledger-hide-cents-${ledger.id}`}
                  currency={currencyById(editCurrencyId)}
                  bind:checked={editHideCents}
                  disabled={busyId === ledger.id}
                />
              </div>
            </div>
          {:else}
            <div
              class="d-flex flex-column flex-sm-row align-items-sm-center justify-content-between gap-2"
            >
              <div class="min-w-0 d-flex align-items-center gap-2 flex-wrap">
                <span class="fw-medium small text-break" class:text-body-secondary={ledger.archived}>
                  {ledgerLabel(lang, ledger.display_name)}
                </span>
                <span class="badge text-bg-secondary-subtle text-secondary-emphasis">{currencyText(ledger)}</span>
                {#if ledger.active}
                  <span class="badge text-bg-primary">{t(lang, 'ledgers.active')}</span>
                {/if}
                {#if ledger.line_default}
                  <span class="badge text-bg-success">{t(lang, 'ledgers.lineBadge')}</span>
                {/if}
                {#if ledger.archived}
                  <span class="badge text-bg-light border">{t(lang, 'ledgers.archivedBadge')}</span>
                {/if}
              </div>
              <div class="d-flex flex-wrap gap-1 flex-shrink-0">
                {#if !ledger.active && !ledger.archived}
                  <button
                    type="button"
                    class="btn btn-outline-primary btn-sm"
                    disabled={busyId !== null}
                    onclick={() => use(ledger)}
                  >
                    {t(lang, 'ledgers.use')}
                  </button>
                {/if}
                {#if !ledger.line_default && !ledger.archived}
                  <button
                    type="button"
                    class="btn btn-outline-success btn-sm"
                    disabled={busyId !== null}
                    onclick={() => useForLine(ledger)}
                  >
                    {t(lang, 'ledgers.useForLine')}
                  </button>
                {/if}
                <button
                  type="button"
                  class="btn btn-outline-secondary btn-sm"
                  disabled={busyId !== null}
                  onclick={() => startEdit(ledger)}
                >
                  {t(lang, 'ledgers.edit')}
                </button>
                {#if !ledger.active && !ledger.line_default}
                  <button
                    type="button"
                    class="btn btn-outline-secondary btn-sm"
                    disabled={busyId !== null}
                    onclick={() => setArchived(ledger, !ledger.archived)}
                  >
                    {ledger.archived ? t(lang, 'ledgers.unarchive') : t(lang, 'ledgers.archive')}
                  </button>
                {/if}
              </div>
            </div>
          {/if}
        </div>
      {/each}
    </div>

    <form onsubmit={handleAdd} class="row g-2 align-items-end">
      <div class="col-12 col-sm-5">
        <label for="ledger-new-name" class="form-label small fw-medium mb-1">{t(lang, 'ledgers.nameLabel')}</label>
        <input
          id="ledger-new-name"
          type="text"
          class="form-control form-control-sm"
          maxlength={NAME_MAX}
          placeholder={t(lang, 'ledgers.namePlaceholder')}
          bind:value={newName}
          disabled={adding || atLimit}
        />
      </div>
      <div class="col-12 col-sm-4">
        <label for="ledger-new-currency" class="form-label small fw-medium mb-1">
          {t(lang, 'ledgers.currencyLabel')}
        </label>
        <select
          id="ledger-new-currency"
          class="form-select form-select-sm"
          bind:value={newCurrencyId}
          disabled={adding || atLimit}
        >
          {#each currencies as currency (currency.id)}
            <option value={currency.id}>{currency.code} — {currency.name} ({currency.symbol})</option>
          {/each}
        </select>
      </div>
      <div class="col-12 col-sm-3 d-grid">
        <button type="submit" class="btn btn-primary btn-sm" disabled={adding || atLimit}>
          {adding ? t(lang, 'ledgers.adding') : t(lang, 'ledgers.add')}
        </button>
      </div>
      <div class="col-12">
        <HideCentsCheck
          {lang}
          id="ledger-new-hide-cents"
          currency={currencyById(newCurrencyId)}
          bind:checked={newHideCents}
          disabled={adding || atLimit}
        />
      </div>
      <div class="col-12">
        <div class="form-text small mt-0">
          {t(lang, 'ledgers.nameHint')}
          {t(lang, 'ledgers.limitHint', { max: MAX_LEDGERS })}
        </div>
      </div>
    </form>
  </div>
</div>
