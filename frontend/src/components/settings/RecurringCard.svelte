<script lang="ts">
  import {
    ApiError,
    createRecurringTransaction,
    deleteRecurringTransaction,
    toggleRecurringTransaction,
  } from '../../lib/api';
  import { formatNumber } from '../../lib/format';
  import { t, translateCategory } from '../../lib/i18n';
  import {
    TRANSACTION_TYPE_EXPENSE,
    TRANSACTION_TYPE_INCOME,
    type Category,
    type RecurringFrequency,
    type RecurringTransactionItem,
    type TransactionType,
  } from '../../lib/types';

  interface Props {
    lang: string;
    categories: Category[];
    recurringList: RecurringTransactionItem[];
    currencySymbol: string;
    currencyDecimals: number;
    onRecurringChange: (next: RecurringTransactionItem[]) => void;
    onUnauthorized: () => void;
  }

  let {
    lang,
    categories,
    recurringList,
    currencySymbol,
    currencyDecimals,
    onRecurringChange,
    onUnauthorized,
  }: Props = $props();

  const WEEKDAY_KEYS = [
    'analytics.sun',
    'analytics.mon',
    'analytics.tue',
    'analytics.wed',
    'analytics.thu',
    'analytics.fri',
    'analytics.sat',
  ] as const;

  let recType = $state<TransactionType>(TRANSACTION_TYPE_EXPENSE);
  let recCategoryId = $state<number | ''>('');
  let recAmount = $state('');
  let recNote = $state('');
  let recFrequency = $state<RecurringFrequency>('monthly');
  let recDayOfWeek = $state<number>(1);
  let recDayOfMonth = $state<number>(1);
  let addingRecurring = $state(false);
  let togglingRecurringId = $state<number | null>(null);
  let deletingRecurringId = $state<number | null>(null);
  let recSuccess = $state('');
  let recError = $state('');

  const recurringCategoryOptions = $derived(
    categories.filter((c) => c.type === recType),
  );

  $effect(() => {
    const firstRecCat = categories.find((c) => c.type === recType);
    if (firstRecCat && !categories.some((c) => c.id === recCategoryId && c.type === recType)) {
      recCategoryId = firstRecCat.id;
    }
  });

  function switchRecurringType(nextType: TransactionType): void {
    if (recType !== nextType) {
      recType = nextType;
      const first = categories.find((c) => c.type === nextType);
      recCategoryId = first ? first.id : '';
    }
  }

  async function handleAddRecurring(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    recSuccess = '';
    recError = '';

    if (recCategoryId === '' || Number(recCategoryId) <= 0) {
      recError = t(lang, 'tx.valCategory');
      return;
    }
    const parsedAmount = Number(recAmount);
    if (!Number.isFinite(parsedAmount) || parsedAmount <= 0) {
      recError = t(lang, 'recurring.valAmount');
      return;
    }
    const trimmedNote = recNote.trim();
    if (!trimmedNote) {
      recError = t(lang, 'recurring.valNote');
      return;
    }

    addingRecurring = true;
    try {
      const created = await createRecurringTransaction({
        type: recType,
        category_id: Number(recCategoryId),
        amount: parsedAmount,
        note: trimmedNote,
        frequency: recFrequency,
        day_of_week: recFrequency === 'weekly' ? Number(recDayOfWeek) : 0,
        day_of_month: recFrequency === 'monthly' ? Number(recDayOfMonth) : 0,
      });
      onRecurringChange([...recurringList, created]);
      recAmount = '';
      recNote = '';
      recSuccess = t(lang, 'recurring.saved');
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      recError = err instanceof Error ? err.message : t(lang, 'recurring.saveError');
    } finally {
      addingRecurring = false;
    }
  }

  async function handleToggleRecurring(item: RecurringTransactionItem): Promise<void> {
    recSuccess = '';
    recError = '';
    togglingRecurringId = item.id;
    const nextActive = !item.active;

    try {
      await toggleRecurringTransaction(item.id, nextActive);
      onRecurringChange(
        recurringList.map((entry) =>
          entry.id === item.id ? { ...entry, active: nextActive } : entry,
        ),
      );
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      recError = err instanceof Error ? err.message : t(lang, 'recurring.saveError');
    } finally {
      togglingRecurringId = null;
    }
  }

  async function handleDeleteRecurring(id: number): Promise<void> {
    recSuccess = '';
    recError = '';
    deletingRecurringId = id;

    try {
      await deleteRecurringTransaction(id);
      onRecurringChange(recurringList.filter((entry) => entry.id !== id));
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      recError = err instanceof Error ? err.message : t(lang, 'recurring.saveError');
    } finally {
      deletingRecurringId = null;
    }
  }

  function formatRecurringSchedule(item: RecurringTransactionItem): string {
    if (item.frequency === 'weekly') {
      const dayIdx = item.day_of_week ?? 0;
      const dayKey = WEEKDAY_KEYS[dayIdx] ?? WEEKDAY_KEYS[0];
      return `${t(lang, 'recurring.weekly')} · ${t(lang, dayKey)}`;
    }
    return `${t(lang, 'recurring.monthly')} · ${t(lang, 'recurring.onDay', { day: item.day_of_month ?? 1 })}`;
  }
</script>

<div id="recurring-section" class="card bg-base-100 shadow-sm">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-1">{t(lang, 'recurring.title')}</h2>
    <p class="text-sm text-base-content/60 mb-4">{t(lang, 'recurring.subtitle')}</p>

    {#if recSuccess}
      <div class="alert alert-success alert-soft" role="alert">
        <span>{recSuccess}</span>
        <button
          type="button"
          class="btn btn-xs btn-ghost btn-circle ms-auto"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (recSuccess = '')}
        >✕</button>
      </div>
    {/if}

    {#if recError}
      <div class="alert alert-error alert-soft" role="alert">
        <span>{recError}</span>
        <button
          type="button"
          class="btn btn-xs btn-ghost btn-circle ms-auto"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (recError = '')}
        >✕</button>
      </div>
    {/if}

    <form onsubmit={handleAddRecurring} novalidate class="mb-6">
      <div class="mb-4">
        <label class="block text-sm font-medium mb-1.5" for="rec-type-group">{t(lang, 'tx.type')}</label>
        <div id="rec-type-group" class="join w-full" role="group" aria-label={t(lang, 'tx.typeAria')}>
          <button
            type="button"
            class="btn join-item grow"
            class:btn-error={recType === TRANSACTION_TYPE_EXPENSE}
            onclick={() => switchRecurringType(TRANSACTION_TYPE_EXPENSE)}
          >
            {t(lang, 'tx.expense')}
          </button>
          <button
            type="button"
            class="btn join-item grow"
            class:btn-success={recType === TRANSACTION_TYPE_INCOME}
            onclick={() => switchRecurringType(TRANSACTION_TYPE_INCOME)}
          >
            {t(lang, 'tx.income')}
          </button>
        </div>
      </div>

      <div class="grid grid-cols-12 gap-4 mb-4">
        <div class="col-span-12 sm:col-span-6">
          <label for="rec-category" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.category')}</label>
          <select
            id="rec-category"
            class="select w-full"
            bind:value={recCategoryId}
            disabled={addingRecurring}
          >
            {#each recurringCategoryOptions as cat (cat.id)}
              <option value={cat.id}>{translateCategory(lang, cat.name)}</option>
            {/each}
          </select>
        </div>

        <div class="col-span-12 sm:col-span-6">
          <label for="rec-amount" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.amount')}</label>
          <label class="input w-full">
            <span class="text-sm opacity-60">{currencySymbol}</span>
            <input
              id="rec-amount"
              type="number"
              class="grow"
              min="0"
              step={currencyDecimals === 0 ? '1' : '0.01'}
              placeholder="0"
              bind:value={recAmount}
              disabled={addingRecurring}
              required
            />
          </label>
        </div>
      </div>

      <div class="mb-4">
        <label for="rec-note" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.note')}</label>
        <input
          id="rec-note"
          type="text"
          class="input w-full"
          maxlength="500"
          placeholder={t(lang, 'tx.notePlaceholder')}
          bind:value={recNote}
          disabled={addingRecurring}
          required
        />
      </div>

      <div class="grid grid-cols-12 gap-4 mb-4">
        <div class="col-span-12 sm:col-span-6">
          <label for="rec-frequency" class="block text-sm font-medium mb-1.5">
            {t(lang, 'recurring.frequency')}
          </label>
          <select
            id="rec-frequency"
            class="select w-full"
            bind:value={recFrequency}
            disabled={addingRecurring}
          >
            <option value="monthly">{t(lang, 'recurring.monthly')}</option>
            <option value="weekly">{t(lang, 'recurring.weekly')}</option>
          </select>
        </div>

        <div class="col-span-12 sm:col-span-6">
          {#if recFrequency === 'weekly'}
            <label for="rec-day-of-week" class="block text-sm font-medium mb-1.5">
              {t(lang, 'recurring.dayOfWeek')}
            </label>
            <select
              id="rec-day-of-week"
              class="select w-full"
              bind:value={recDayOfWeek}
              disabled={addingRecurring}
            >
              {#each WEEKDAY_KEYS as dayKey, idx (dayKey)}
                <option value={idx}>{t(lang, dayKey)}</option>
              {/each}
            </select>
          {:else}
            <label for="rec-day-of-month" class="block text-sm font-medium mb-1.5">
              {t(lang, 'recurring.dayOfMonth')}
            </label>
            <select
              id="rec-day-of-month"
              class="select w-full"
              bind:value={recDayOfMonth}
              disabled={addingRecurring}
            >
              {#each Array.from({ length: 31 }, (_, i) => i + 1) as dayNum (dayNum)}
                <option value={dayNum}>{dayNum}</option>
              {/each}
            </select>
          {/if}
        </div>
      </div>

      <div class="grid">
        <button type="submit" class="btn btn-primary" disabled={addingRecurring}>
          {#if addingRecurring}
            <span class="loading loading-spinner loading-sm me-2" role="status" aria-hidden="true"></span>
            {t(lang, 'recurring.adding')}
          {:else}
            {t(lang, 'recurring.addBtn')}
          {/if}
        </button>
      </div>
    </form>

    <hr class="my-4 border-base-300" />

    {#if recurringList.length === 0}
      <p class="text-sm text-base-content/60 mb-0">{t(lang, 'recurring.empty')}</p>
    {:else}
      <div class="flex flex-col">
        {#each recurringList as rule (rule.id)}
          {@const isIncome = rule.type === TRANSACTION_TYPE_INCOME}
          {@const ruleSymbol = rule.currency_symbol || currencySymbol}
          {@const ruleDecimals = rule.currency_decimals ?? currencyDecimals}
          <div class="flex flex-wrap items-start justify-between gap-2 px-0 py-2 border-b border-base-300 last:border-b-0">
            <div class="min-w-0 grow">
              <div class="flex flex-wrap items-center gap-2">
                <span
                  class="badge badge-sm"
                  class:badge-success={isIncome}
                  class:badge-error={!isIncome}
                >
                  {t(lang, isIncome ? 'tx.income' : 'tx.expense')}
                </span>
                <span class="font-medium">
                  {rule.category_name
                    ? translateCategory(lang, rule.category_name)
                    : t(lang, 'dashboard.uncategorized')}
                </span>
                <span
                  class="badge badge-sm"
                  class:badge-success={rule.active}
                  class:badge-neutral={!rule.active}
                >
                  {t(lang, rule.active ? 'recurring.active' : 'recurring.paused')}
                </span>
              </div>
              <div class="text-sm font-semibold mt-1" class:text-success={isIncome} class:text-error={!isIncome}>
                {isIncome ? '+' : '-'}<span class="amount">{ruleSymbol}{formatNumber(rule.amount, ruleDecimals)}</span>
                {#if rule.note}
                  <span class="font-normal text-base-content"> · {rule.note}</span>
                {/if}
              </div>
              <div class="text-sm text-base-content/60">
                {formatRecurringSchedule(rule)}
                {#if rule.next_run_date}
                  · {t(lang, 'recurring.nextRun', { date: rule.next_run_date })}
                {/if}
              </div>
            </div>

            <div class="flex items-center gap-1 shrink-0">
              <button
                type="button"
                class="btn btn-xs btn-ghost"
                disabled={togglingRecurringId === rule.id}
                onclick={() => handleToggleRecurring(rule)}
              >
                {#if togglingRecurringId === rule.id}
                  <span class="loading loading-spinner loading-xs" role="status" aria-hidden="true"></span>
                {:else}
                  {t(lang, rule.active ? 'recurring.pause' : 'recurring.resume')}
                {/if}
              </button>
              <button
                type="button"
                class="btn btn-xs btn-ghost text-error"
                disabled={deletingRecurringId === rule.id}
                onclick={() => handleDeleteRecurring(rule.id)}
              >
                {#if deletingRecurringId === rule.id}
                  <span class="loading loading-spinner loading-xs" role="status" aria-hidden="true"></span>
                {:else}
                  {t(lang, 'settings.deleteCategory')}
                {/if}
              </button>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</div>
