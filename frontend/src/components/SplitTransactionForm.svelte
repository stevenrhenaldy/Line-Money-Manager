<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, getDebts, getTransaction, splitTransaction } from '../lib/api';
  import { recentPeople } from '../lib/debts';
  import { formatDayMonth, formatNumber } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { addPeople, peopleError, readSplit, type SplitEntry } from '../lib/splitBill';
  import { toastSplit } from '../lib/transactionUndo';
  import type { AuthUser, TransactionItem } from '../lib/types';
  import PeopleField from './split/PeopleField.svelte';
  import SplitPreview from './split/SplitPreview.svelte';

  interface Props {
    user: AuthUser;
    transactionId: string;
    onUnauthorized: () => void;
  }

  let { user, transactionId, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);

  let transaction = $state<TransactionItem | null>(null);
  let ownAmount = $state('');
  let people = $state<SplitEntry[]>([]);
  let personDraft = $state('');
  let suggestions = $state<string[]>([]);
  let busy = $state(false);
  let errorMessage = $state('');

  const symbol = $derived(transaction?.currency_symbol ?? '');
  const decimals = $derived(transaction?.currency_decimals ?? 2);
  const allPeople = $derived(addPeople(people, personDraft));
  const split = $derived(transaction === null ? null : readSplit(transaction.amount, ownAmount, allPeople, decimals));
  const preview = $derived(split?.error === null && allPeople.length > 0 ? split : null);

  function handleError(err: unknown): void {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return;
    }
    errorMessage = err instanceof Error && err.message ? err.message : t(lang, 'split.error');
  }

  onMount(() => {
    getTransaction(transactionId)
      .then((item) => (transaction = item))
      .catch(handleError);
    getDebts('all')
      .then((list) => (suggestions = recentPeople(list.debts)))
      .catch(() => {
        // Suggested names are optional; the field still works without them.
      });
  });

  async function handleSubmit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    errorMessage = '';
    if (split === null || busy) {
      return;
    }
    const invalid = peopleError(allPeople) ?? (split.error === null ? null : { key: split.error });
    if (invalid !== null || split.error !== null) {
      errorMessage = invalid === null ? '' : t(lang, invalid.key, invalid.params);
      return;
    }
    busy = true;
    try {
      await splitTransaction(transactionId, split.people);
      toastSplit(lang, transactionId);
      window.location.hash = '#/';
    } catch (err) {
      handleError(err);
    } finally {
      busy = false;
    }
  }
</script>

<div class="flex items-center justify-between gap-2 mb-2">
  <h1 class="text-lg font-semibold">{t(lang, 'split.savedTitle')}</h1>
  <a href="#/transactions/{transactionId}" class="btn btn-ghost btn-sm">{t(lang, 'tx.back')}</a>
</div>
<p class="text-sm text-base-content/60 mb-4">{t(lang, 'split.savedIntro')}</p>

{#if transaction === null}
  {#if errorMessage}
    <div class="alert alert-error alert-soft" role="alert">{errorMessage}</div>
  {:else}
    <div class="py-12 text-center" role="status">
      <span class="loading loading-spinner loading-sm text-primary"></span>
      <span class="sr-only">{t(lang, 'tx.loadingTx')}</span>
    </div>
  {/if}
{:else}
  <form class="card bg-base-100 shadow-sm p-4 sm:p-6" onsubmit={handleSubmit} novalidate>
    <div class="flex items-start justify-between gap-3 mb-4">
      <div class="min-w-0">
        <div class="font-medium break-words">{transaction.note}</div>
        <div class="text-sm text-base-content/60">
          {transaction.category_name
            ? translateCategory(lang, transaction.category_name)
            : t(lang, 'dashboard.uncategorized')} · {formatDayMonth(transaction.date, lang, 'short')}
        </div>
      </div>
      <div class="text-lg font-semibold amount shrink-0">{symbol}{formatNumber(transaction.amount, decimals)}</div>
    </div>

    <PeopleField
      {lang}
      {symbol}
      {decimals}
      split={preview}
      {suggestions}
      bind:ownAmount
      bind:people
      bind:draft={personDraft}
    />

    {#if preview}
      <SplitPreview {lang} {symbol} {decimals} split={preview} />
    {/if}

    {#if errorMessage}
      <div class="alert alert-error alert-soft mb-4" role="alert">{errorMessage}</div>
    {/if}
    <div class="flex justify-end gap-2">
      <a href="#/transactions/{transactionId}" class="btn btn-ghost">{t(lang, 'tx.cancel')}</a>
      <button type="submit" class="btn btn-primary" disabled={busy}>
        {#if busy}
          <span class="loading loading-spinner loading-sm me-1" aria-hidden="true"></span>
        {/if}
        {t(lang, 'split.save')}
      </button>
    </div>
  </form>
{/if}
