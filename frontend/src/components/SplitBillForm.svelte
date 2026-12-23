<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { ApiError, getCategories, getDebts, splitBill, undoSplit } from '../lib/api';
  import { parseAmountField } from '../lib/amountMath';
  import { recentPeople } from '../lib/debts';
  import { formatNumber, todayISO } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { addPeople, MAX_SPLIT_PEOPLE, splitShares, type SplitEntry } from '../lib/splitBill';
  import { TRANSACTION_TYPE_EXPENSE } from '../lib/types';
  import type { AuthUser, Category, SplitBillResponse, SplitPerson } from '../lib/types';
  import AmountField from './amount/AmountField.svelte';
  import PeopleField from './split/PeopleField.svelte';
  import SummaryCard from './SummaryCard.svelte';

  interface Props {
    user: AuthUser;
    onUnauthorized: () => void;
  }

  let { user, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);
  const decimals = $derived(user.currency_decimals ?? 2);
  const symbol = $derived(user.currency_symbol || '$');

  let total = $state('');
  let people = $state<SplitEntry[]>([]);
  let personDraft = $state('');
  let categoryId = $state('');
  let date = $state(untrack(() => todayISO(user.timezone)));
  let note = $state('');

  let categories = $state<Category[]>([]);
  let suggestions = $state<string[]>([]);
  let saved = $state<SplitBillResponse | null>(null);
  let busy = $state(false);
  let errorMessage = $state('');
  let successMessage = $state('');

  const allPeople = $derived(addPeople(people, personDraft));
  const hasSetAmounts = $derived(allPeople.some((person) => person.amount.trim() !== ''));
  const bill = $derived(readBill());
  const preview = $derived(bill.error === null && allPeople.length > 0 ? bill : null);

  /** Reads the total and the shares from the form, or returns what is wrong with them. */
  function readBill() {
    const parsedTotal = parseAmountField(total, decimals);
    if (parsedTotal.error !== null) {
      return { error: parsedTotal.error };
    }
    const sharers: SplitPerson[] = [];
    for (const { name, amount } of allPeople) {
      if (amount.trim() === '') {
        sharers.push({ name });
        continue;
      }
      const parsed = parseAmountField(amount, decimals);
      if (parsed.error !== null) {
        return { error: parsed.error };
      }
      sharers.push({ name, amount: parsed.value });
    }
    const shares = splitShares(parsedTotal.value, sharers, decimals);
    return shares.error === null ? { ...shares, total: parsedTotal.value, people: sharers } : shares;
  }

  function money(value: number): string {
    return `${symbol}${formatNumber(value, decimals)}`;
  }

  function handleError(err: unknown): void {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return;
    }
    errorMessage = err instanceof Error && err.message ? err.message : t(lang, 'split.error');
  }

  onMount(() => {
    getCategories(TRANSACTION_TYPE_EXPENSE)
      .then((items) => {
        categories = items;
        categoryId ||= items[0]?.id ?? '';
      })
      .catch(handleError);
    getDebts('all')
      .then((list) => (suggestions = recentPeople(list.debts)))
      .catch(() => {
        // Suggested names are optional; the field still works without them.
      });
  });

  /** Returns the bill, or null after showing what is wrong. */
  function validate() {
    if (bill.error !== null) {
      errorMessage = t(lang, bill.error);
    } else if (allPeople.length === 0) {
      errorMessage = t(lang, 'split.valPeople');
    } else if (allPeople.length > MAX_SPLIT_PEOPLE) {
      errorMessage = t(lang, 'split.valTooMany', { max: MAX_SPLIT_PEOPLE });
    } else if (!date) {
      errorMessage = t(lang, 'tx.valDate');
    } else {
      return bill;
    }
    return null;
  }

  async function handleSubmit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    errorMessage = '';
    successMessage = '';
    const valid = validate();
    if (valid === null || busy) {
      return;
    }
    busy = true;
    try {
      saved = await splitBill({
        total: valid.total,
        people: valid.people,
        category_id: categoryId || undefined,
        date,
        note: note.trim(),
      });
      successMessage = t(lang, 'split.saved');
    } catch (err) {
      handleError(err);
    } finally {
      busy = false;
    }
  }

  /** Takes the split back and returns to the filled form, so a mistake is quick to correct. */
  async function handleUndo(): Promise<void> {
    if (!saved || busy) {
      return;
    }
    busy = true;
    errorMessage = '';
    try {
      await undoSplit(saved.transaction_id);
      saved = null;
      successMessage = t(lang, 'split.undone');
    } catch (err) {
      handleError(err);
    } finally {
      busy = false;
    }
  }

  function startAnother(): void {
    saved = null;
    successMessage = '';
    total = '';
    people = [];
    personDraft = '';
    note = '';
  }
</script>

{#snippet shareRow(label: string, value: number)}
  <div class="flex justify-between gap-2 text-sm">
    <span class="font-medium min-w-0 break-words">{label}</span>
    <span class="font-semibold amount shrink-0">{money(value)}</span>
  </div>
{/snippet}

<!-- Shown by the buttons, as the top of the form can be out of view on a phone. -->
{#snippet errorAlert()}
  {#if errorMessage}
    <div class="alert alert-error alert-soft mb-4" role="alert">{errorMessage}</div>
  {/if}
{/snippet}

<div class="flex items-center justify-between gap-2 mb-2">
  <h1 class="text-lg font-semibold">{t(lang, 'split.title')}</h1>
  <a href="#/debts" class="btn btn-ghost btn-sm">{t(lang, 'tx.back')}</a>
</div>
<p class="text-sm text-base-content/60 mb-4">{t(lang, 'split.intro')}</p>

{#if successMessage}
  <div class="alert alert-success alert-soft text-sm py-2 mb-4" role="status">{successMessage}</div>
{/if}

{#if saved}
  <SummaryCard title={money(saved.total)}>
    <div class="flex flex-col gap-2 mb-4">
      {@render shareRow(t(lang, 'split.yourShare'), saved.your_share)}
      {#each saved.debts as debt (debt.id)}
        {@render shareRow(t(lang, 'split.owesYou', { person: debt.counterparty }), debt.amount)}
      {/each}
    </div>
    {@render errorAlert()}
    <div class="flex flex-wrap justify-end gap-2">
      <button type="button" class="btn btn-ghost" disabled={busy} onclick={handleUndo}>
        {t(lang, 'help.cmdUndoTitle')}
      </button>
      <button type="button" class="btn" disabled={busy} onclick={startAnother}>{t(lang, 'split.another')}</button>
      <a href="#/debts" class="btn btn-primary">{t(lang, 'split.openDebts')}</a>
    </div>
  </SummaryCard>
{:else}
  <form class="card bg-base-100 shadow-sm p-4 sm:p-6" onsubmit={handleSubmit} novalidate>
    <AmountField {lang} id="split-total" label={t(lang, 'split.total')} {symbol} {decimals} bind:value={total} />

    <PeopleField
      {lang}
      {symbol}
      {decimals}
      equalShare={preview?.each ?? null}
      {suggestions}
      bind:people
      bind:draft={personDraft}
    />

    {#if preview}
      <div class="flex flex-col gap-2 rounded-box bg-base-200 p-3 mb-4" aria-live="polite">
        {@render shareRow(t(lang, 'split.yourShare'), preview.own)}
        {#if preview.each !== null}
          {@render shareRow(
            allPeople.length === 1
              ? t(lang, 'split.owesYou', { person: allPeople[0].name })
              : t(lang, hasSetAmounts ? 'split.eachOther' : 'split.each'),
            preview.each,
          )}
        {/if}
      </div>
    {/if}

    <div class="mb-4">
      <label for="split-category" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.category')}</label>
      <select id="split-category" class="select w-full" bind:value={categoryId}>
        {#each categories as category (category.id)}
          <option value={category.id}>{translateCategory(lang, category.name)}</option>
        {/each}
      </select>
    </div>

    <div class="mb-4">
      <label for="split-date" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.date')}</label>
      <input id="split-date" type="date" class="input w-full" bind:value={date} required />
    </div>

    <div class="mb-6">
      <label for="split-note" class="block text-sm font-medium mb-1.5">
        {t(lang, 'tx.note')}
        <span class="font-normal text-base-content/60">{t(lang, 'export.optional')}</span>
      </label>
      <input
        id="split-note"
        type="text"
        class="input w-full"
        maxlength="500"
        autocomplete="off"
        bind:value={note}
      />
    </div>

    {@render errorAlert()}
    <div class="flex justify-end gap-2">
      <a href="#/debts" class="btn btn-ghost">{t(lang, 'tx.cancel')}</a>
      <button type="submit" class="btn btn-primary" disabled={busy}>
        {#if busy}
          <span class="loading loading-spinner loading-sm me-1" aria-hidden="true"></span>
        {/if}
        {t(lang, 'split.save')}
      </button>
    </div>
  </form>
{/if}
