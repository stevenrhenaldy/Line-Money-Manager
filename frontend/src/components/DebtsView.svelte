<script lang="ts">
  import ListSkeleton from './ListSkeleton.svelte';
  import PlusIcon from './PlusIcon.svelte';
  import { untrack } from 'svelte';
  import { ApiError, getDebts, recordDebtPayment, undoDebtPayment, writeOffDebt } from '../lib/api';
  import { toastPaid } from '../lib/debtUndo';
  import { expenseTextKeys, groupDebtsByPerson, undoneTextKey } from '../lib/debts';
  import { fitText } from '../lib/fitText';
  import { formatNumber, todayISO } from '../lib/format';
  import { t } from '../lib/i18n';
  import { PageData } from '../lib/pageData';
  import { toasts } from '../lib/toast.svelte';
  import type { AuthUser, DebtItem, DebtListResponse } from '../lib/types';
  import ConfirmModal from './ConfirmModal.svelte';
  import DebtPersonList from './debts/DebtPersonList.svelte';

  const debtLists = new PageData<DebtListResponse>('debts');

  interface Props {
    user: AuthUser;
    onUnauthorized: () => void;
  }

  let { user, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);
  const today = $derived(todayISO(user.timezone));

  let loading = $state(true);
  let loadError = $state('');
  let data = $state<DebtListResponse | null>(null);
  let statusFilter = $state<'open' | 'settled'>('open');
  let actionError = $state('');
  /** True while a swipe action is being saved, so it cannot be sent twice. */
  let busy = $state(false);
  /** The IOU waiting for the "count as expense" confirmation. */
  let pendingExpense = $state<DebtItem | null>(null);

  const symbol = $derived(data?.currency_symbol || user.currency_symbol || '$');
  const decimals = $derived(data?.currency_decimals ?? user.currency_decimals ?? 0);
  const owedToYouText = $derived(data ? `${symbol}${formatNumber(data.total_owed_to_you, decimals)}` : '');
  const youOweText = $derived(data ? `${symbol}${formatNumber(data.total_you_owe, decimals)}` : '');
  const netBalanceText = $derived(
    data
      ? `${data.net_balance < 0 ? '-' : ''}${symbol}${formatNumber(Math.abs(data.net_balance), decimals)}`
      : '',
  );

  const settledCount = $derived(data ? data.debts.filter((d) => d.status === 'settled').length : 0);
  const groups = $derived(
    data
      ? groupDebtsByPerson(
          data.debts.filter((d) => (statusFilter === 'settled') === (d.status === 'settled')),
          today,
        )
      : [],
  );

  function handleError(err: unknown, fallbackKey: string): string {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return '';
    }
    return err instanceof Error && err.message ? err.message : t(lang, fallbackKey);
  }

  let loadSeq = 0;

  async function loadDebts(): Promise<void> {
    const seq = ++loadSeq;
    // The list on screen, or the one last seen, stays there while it is refreshed.
    data ??= debtLists.last(user) ?? null;
    loading = data === null;
    loadError = '';
    try {
      const loaded = await debtLists.load(user, '', () => getDebts('all'));
      if (seq === loadSeq) {
        data = loaded;
      }
    } catch (err) {
      if (seq === loadSeq) {
        loadError = handleError(err, 'debts.loadError');
      }
    } finally {
      if (seq === loadSeq) {
        loading = false;
      }
    }
  }

  function remainingText(debt: DebtItem): string {
    return `${symbol}${formatNumber(debt.remaining, decimals)}`;
  }

  /** Runs a swipe action, which shows its own message, then reloads the list so the totals match. */
  async function runAction(action: () => Promise<void>): Promise<void> {
    if (busy) {
      return;
    }
    busy = true;
    actionError = '';
    try {
      await action();
      await loadDebts();
    } catch (err) {
      actionError = handleError(err, 'debts.actionError');
    } finally {
      busy = false;
    }
  }

  function settle(debt: DebtItem): void {
    void runAction(async () => {
      const after = await recordDebtPayment(debt.id, { settle_all: true });
      const message = t(lang, 'debts.settledWith', { amount: remainingText(debt), person: debt.counterparty });
      toastPaid(lang, message, debt, after);
    });
  }

  function reopen(debt: DebtItem): void {
    const latest = debt.payments[0];
    void runAction(async () => {
      const result = await undoDebtPayment(debt.id, latest.id);
      toasts.show(t(lang, undoneTextKey(debt, latest, result)));
    });
  }

  async function confirmExpense(): Promise<void> {
    const debt = pendingExpense;
    if (debt) {
      await runAction(async () => {
        const after = await writeOffDebt(debt.id);
        toastPaid(lang, t(lang, expenseTextKeys(debt.direction).done), debt, after);
      });
      pendingExpense = null;
    }
  }

  // Load at first, and again after an Undo.
  $effect(() => {
    void toasts.undoCount;
    untrack(() => void loadDebts());
  });
</script>

<div class="flex flex-col gap-3 mb-4 sm:flex-row sm:items-center sm:justify-between">
  <div class="min-w-0">
    <h1 class="text-lg font-semibold">{t(lang, 'debts.title')}</h1>
    <p class="text-sm text-base-content/60 mb-0">{t(lang, 'debts.subtitle')}</p>
  </div>
  <div class="flex shrink-0 gap-2">
    <a href="#/debts/split" class="btn btn-sm btn-outline border-base-300 bg-base-100 font-semibold px-3 whitespace-nowrap">{t(lang, 'split.title')}</a>
    <a href="#/debts/new" class="btn btn-primary btn-sm font-semibold px-3 whitespace-nowrap">
      <PlusIcon />
      {t(lang, 'debts.addBtn')}
    </a>
  </div>
</div>

{#if actionError}
  <div class="alert alert-error alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
    <span class="text-sm">{actionError}</span>
    <button type="button" class="btn btn-ghost btn-sm" onclick={() => (actionError = '')}>
      {t(lang, 'tx.close')}
    </button>
  </div>
{/if}

{#if loadError}
  <div class="alert alert-error alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
    <span>{loadError}</span>
    <button type="button" class="btn btn-outline btn-error btn-sm" onclick={() => loadDebts()}>
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading}
  <ListSkeleton {lang} variant="cards" totals />
{:else if data}
  <div class="motion-fade">
    <div
      class="grid grid-cols-3 gap-2 mb-4"
      use:fitText={{ text: `${owedToYouText} ${youOweText} ${netBalanceText}` }}
    >
      <div class="card bg-base-100 shadow-sm h-full text-center">
        <div class="px-4 py-3.5">
          <div class="text-xs text-base-content/60">{t(lang, 'debts.owedToYou')}</div>
          <div class="font-bold text-success amount" data-fit-text>
            {owedToYouText}
          </div>
        </div>
      </div>
      <div class="card bg-base-100 shadow-sm h-full text-center">
        <div class="px-4 py-3.5">
          <div class="text-xs text-base-content/60">{t(lang, 'debts.youOwe')}</div>
          <div class="font-bold text-error amount" data-fit-text>
            {youOweText}
          </div>
        </div>
      </div>
      <div class="card bg-base-100 shadow-sm h-full text-center">
        <div class="px-4 py-3.5">
          <div class="text-xs text-base-content/60">{t(lang, 'debts.netBalance')}</div>
          <div
            class="font-bold amount"
            data-fit-text
            class:text-primary={data.net_balance >= 0}
            class:text-error={data.net_balance < 0}
          >
            {netBalanceText}
          </div>
        </div>
      </div>
    </div>

    <div class="join w-full mb-4" role="group" aria-label={t(lang, 'debts.filterAria')}>
      <button
        type="button"
        class="btn btn-sm join-item flex-1 gap-2"
        class:btn-primary={statusFilter === 'open'}
        aria-pressed={statusFilter === 'open'}
        onclick={() => (statusFilter = 'open')}
      >
        {t(lang, 'debts.filterOpen')} <span class="badge badge-sm">{data.open_count}</span>
      </button>
      <button
        type="button"
        class="btn btn-sm join-item flex-1 gap-2"
        class:btn-primary={statusFilter === 'settled'}
        aria-pressed={statusFilter === 'settled'}
        onclick={() => (statusFilter = 'settled')}
      >
        {t(lang, 'debts.filterSettled')} <span class="badge badge-sm">{settledCount}</span>
      </button>
    </div>

    {#if groups.length === 0}
      <div class="card bg-base-100 shadow-sm">
        <div class="p-4 py-12 text-center text-base-content/60 text-sm">
          {statusFilter === 'open' ? t(lang, 'debts.empty') : t(lang, 'debts.emptySettled')}
        </div>
      </div>
    {:else}
      <DebtPersonList
        {groups}
        {lang}
        {symbol}
        {decimals}
        {today}
        onSettle={settle}
        onCountAsExpense={(debt) => (pendingExpense = debt)}
        onReopen={reopen}
      />
    {/if}
  </div>
{/if}

<ConfirmModal
  open={pendingExpense !== null}
  {lang}
  title={pendingExpense ? t(lang, expenseTextKeys(pendingExpense.direction).title) : ''}
  body={pendingExpense
    ? t(lang, expenseTextKeys(pendingExpense.direction).confirm, {
        person: pendingExpense.counterparty,
        amount: remainingText(pendingExpense),
      })
    : ''}
  confirmLabel={t(lang, 'debts.swipeExpense')}
  variant="primary"
  {busy}
  onCancel={() => (pendingExpense = null)}
  onConfirm={confirmExpense}
/>
