<script lang="ts">
  import { ApiError, createLedger, setLineLedger, updateLedger } from '../../lib/api';
  import { t } from '../../lib/i18n';
  import { LEDGER_NAME_MAX, MAX_LEDGERS, ledgerLabel } from '../../lib/ledgers';
  import type { CreateLedgerPayload, Currency, LedgerItem } from '../../lib/types';
  import HideCentsCheck from './HideCentsCheck.svelte';
  import LedgerAddForm from './LedgerAddForm.svelte';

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

  let editingId = $state<number | null>(null);
  let editName = $state('');
  let editCurrencyId = $state<number | ''>('');
  let editHideCents = $state(false);
  let busyId = $state<number | null>(null);

  let errorMessage = $state('');
  let successMessage = $state('');

  const atLimit = $derived(ledgers.length >= MAX_LEDGERS);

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

  function addLedger(payload: CreateLedgerPayload): Promise<boolean> {
    return run(
      null,
      async () => {
        await createLedger(payload);
        await onLedgersChanged();
      },
      t(lang, 'ledgers.created'),
    );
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

<div class="card bg-base-100 shadow-sm">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-1">{t(lang, 'ledgers.title')}</h2>
    <p class="text-sm text-base-content/60 mb-4">{t(lang, 'ledgers.subtitle')}</p>

    {#if errorMessage}
      <div class="alert alert-error alert-soft text-sm py-2 mb-4" role="alert">{errorMessage}</div>
    {/if}
    {#if successMessage}
      <div class="alert alert-success alert-soft text-sm py-2 mb-4" role="status">{successMessage}</div>
    {/if}

    <div class="flex flex-col mb-6">
      {#each ledgers as ledger (ledger.id)}
        <div class="px-0 py-2 border-b border-base-300 last:border-b-0">
          {#if editingId === ledger.id}
            <div class="grid grid-cols-12 gap-2 items-end">
              <div class="col-span-12 sm:col-span-5">
                <label for={`ledger-name-${ledger.id}`} class="block text-xs font-medium mb-1">
                  {t(lang, 'ledgers.nameLabel')}
                </label>
                <input
                  id={`ledger-name-${ledger.id}`}
                  type="text"
                  class="input input-sm w-full"
                  maxlength={LEDGER_NAME_MAX}
                  placeholder={ledger.currency_code}
                  bind:value={editName}
                  disabled={busyId === ledger.id}
                />
              </div>
              <div class="col-span-12 sm:col-span-4">
                <label for={`ledger-currency-${ledger.id}`} class="block text-xs font-medium mb-1">
                  {t(lang, 'ledgers.currencyLabel')}
                </label>
                <select
                  id={`ledger-currency-${ledger.id}`}
                  class="select select-sm w-full"
                  bind:value={editCurrencyId}
                  disabled={busyId === ledger.id}
                >
                  {#each currencies as currency (currency.id)}
                    <option value={currency.id}>{currency.code} · {currency.symbol}</option>
                  {/each}
                </select>
              </div>
              <div class="col-span-12 sm:col-span-3 flex gap-2">
                <button
                  type="button"
                  class="btn btn-primary btn-sm flex-1"
                  disabled={busyId === ledger.id}
                  onclick={() => saveEdit(ledger)}
                >
                  {t(lang, 'ledgers.save')}
                </button>
                <button
                  type="button"
                  class="btn btn-sm flex-1"
                  disabled={busyId === ledger.id}
                  onclick={() => (editingId = null)}
                >
                  {t(lang, 'ledgers.cancel')}
                </button>
              </div>
              <div class="col-span-12">
                <span class="block text-xs text-base-content/60">{t(lang, 'ledgers.currencyChangeHint')}</span>
              </div>
              <div class="col-span-12">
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
            <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
              <div class="min-w-0 flex items-center gap-2 flex-wrap">
                <span class="font-medium text-sm break-words {ledger.archived ? 'text-base-content/60' : ''}">
                  {ledgerLabel(lang, ledger.display_name)}
                </span>
                <span class="badge badge-ghost badge-sm">{currencyText(ledger)}</span>
                {#if ledger.active}
                  <span class="badge badge-primary badge-sm">{t(lang, 'ledgers.active')}</span>
                {/if}
                {#if ledger.line_default}
                  <span class="badge badge-success badge-sm">{t(lang, 'ledgers.lineBadge')}</span>
                {/if}
                {#if ledger.archived}
                  <span class="badge badge-ghost badge-sm border border-base-300">{t(lang, 'ledgers.archivedBadge')}</span>
                {/if}
              </div>
              <div class="flex flex-wrap gap-1 shrink-0">
                {#if !ledger.active && !ledger.archived}
                  <button
                    type="button"
                    class="btn btn-outline btn-primary btn-sm"
                    disabled={busyId !== null}
                    onclick={() => use(ledger)}
                  >
                    {t(lang, 'ledgers.use')}
                  </button>
                {/if}
                {#if !ledger.line_default && !ledger.archived}
                  <button
                    type="button"
                    class="btn btn-soft btn-success btn-sm"
                    disabled={busyId !== null}
                    onclick={() => useForLine(ledger)}
                  >
                    {t(lang, 'ledgers.useForLine')}
                  </button>
                {/if}
                <button
                  type="button"
                  class="btn btn-sm"
                  disabled={busyId !== null}
                  onclick={() => startEdit(ledger)}
                >
                  {t(lang, 'ledgers.edit')}
                </button>
                {#if !ledger.active && !ledger.line_default}
                  <button
                    type="button"
                    class="btn btn-sm"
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

    <LedgerAddForm {lang} {currencies} disabled={atLimit} onAdd={addLedger} />
  </div>
</div>
