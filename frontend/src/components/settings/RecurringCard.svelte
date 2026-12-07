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
      return `${t(lang, 'recurring.weekly')} (${t(lang, dayKey)})`;
    }
    return `${t(lang, 'recurring.monthly')} (${item.day_of_month ?? 1})`;
  }
</script>

<div id="recurring-section" class="card card-compact border-0 shadow-sm">
  <div class="card-body p-3 p-sm-4">
    <h2 class="h6 fw-semibold mb-1">{t(lang, 'recurring.title')}</h2>
    <p class="text-body-secondary small mb-3">{t(lang, 'recurring.subtitle')}</p>

    {#if recSuccess}
      <div class="alert alert-success alert-dismissible fade show" role="alert">
        <span>{recSuccess}</span>
        <button
          type="button"
          class="btn-close"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (recSuccess = '')}
        ></button>
      </div>
    {/if}

    {#if recError}
      <div class="alert alert-danger alert-dismissible fade show" role="alert">
        <span>{recError}</span>
        <button
          type="button"
          class="btn-close"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (recError = '')}
        ></button>
      </div>
    {/if}

    <form onsubmit={handleAddRecurring} novalidate class="mb-4">
      <div class="mb-3">
        <label class="form-label fw-medium" for="rec-type-group">{t(lang, 'tx.type')}</label>
        <div id="rec-type-group" class="btn-group w-100" role="group" aria-label={t(lang, 'tx.typeAria')}>
          <button
            type="button"
            class="btn"
            class:btn-danger={recType === TRANSACTION_TYPE_EXPENSE}
            class:btn-outline-secondary={recType !== TRANSACTION_TYPE_EXPENSE}
            onclick={() => switchRecurringType(TRANSACTION_TYPE_EXPENSE)}
          >
            {t(lang, 'tx.expense')}
          </button>
          <button
            type="button"
            class="btn"
            class:btn-success={recType === TRANSACTION_TYPE_INCOME}
            class:btn-outline-secondary={recType !== TRANSACTION_TYPE_INCOME}
            onclick={() => switchRecurringType(TRANSACTION_TYPE_INCOME)}
          >
            {t(lang, 'tx.income')}
          </button>
        </div>
      </div>

      <div class="row g-3 mb-3">
        <div class="col-12 col-sm-6">
          <label for="rec-category" class="form-label fw-medium">{t(lang, 'tx.category')}</label>
          <select
            id="rec-category"
            class="form-select"
            bind:value={recCategoryId}
            disabled={addingRecurring}
          >
            {#each recurringCategoryOptions as cat (cat.id)}
              <option value={cat.id}>{translateCategory(lang, cat.name)}</option>
            {/each}
          </select>
        </div>

        <div class="col-12 col-sm-6">
          <label for="rec-amount" class="form-label fw-medium">{t(lang, 'tx.amount')}</label>
          <div class="input-group">
            <span class="input-group-text">{currencySymbol}</span>
            <input
              id="rec-amount"
              type="number"
              class="form-control"
              min="0"
              step={currencyDecimals === 0 ? '1' : '0.01'}
              placeholder="0"
              bind:value={recAmount}
              disabled={addingRecurring}
              required
            />
          </div>
        </div>
      </div>

      <div class="mb-3">
        <label for="rec-note" class="form-label fw-medium">{t(lang, 'tx.note')}</label>
        <input
          id="rec-note"
          type="text"
          class="form-control"
          maxlength="500"
          placeholder={t(lang, 'tx.notePlaceholder')}
          bind:value={recNote}
          disabled={addingRecurring}
          required
        />
      </div>

      <div class="row g-3 mb-3">
        <div class="col-12 col-sm-6">
          <label for="rec-frequency" class="form-label fw-medium">
            {t(lang, 'recurring.frequency')}
          </label>
          <select
            id="rec-frequency"
            class="form-select"
            bind:value={recFrequency}
            disabled={addingRecurring}
          >
            <option value="monthly">{t(lang, 'recurring.monthly')}</option>
            <option value="weekly">{t(lang, 'recurring.weekly')}</option>
          </select>
        </div>

        <div class="col-12 col-sm-6">
          {#if recFrequency === 'weekly'}
            <label for="rec-day-of-week" class="form-label fw-medium">
              {t(lang, 'recurring.dayOfWeek')}
            </label>
            <select
              id="rec-day-of-week"
              class="form-select"
              bind:value={recDayOfWeek}
              disabled={addingRecurring}
            >
              {#each WEEKDAY_KEYS as dayKey, idx (dayKey)}
                <option value={idx}>{t(lang, dayKey)}</option>
              {/each}
            </select>
          {:else}
            <label for="rec-day-of-month" class="form-label fw-medium">
              {t(lang, 'recurring.dayOfMonth')}
            </label>
            <select
              id="rec-day-of-month"
              class="form-select"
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

      <div class="d-grid">
        <button type="submit" class="btn btn-primary" disabled={addingRecurring}>
          {#if addingRecurring}
            <span class="spinner-border spinner-border-sm me-2" role="status" aria-hidden="true"></span>
            {t(lang, 'recurring.adding')}
          {:else}
            {t(lang, 'recurring.addBtn')}
          {/if}
        </button>
      </div>
    </form>

    <hr class="my-3" />

    {#if recurringList.length === 0}
      <p class="text-muted small mb-0">{t(lang, 'recurring.empty')}</p>
    {:else}
      <div class="list-group list-group-flush">
        {#each recurringList as rule (rule.id)}
          {@const isIncome = rule.type === TRANSACTION_TYPE_INCOME}
          {@const ruleSymbol = rule.currency_symbol || currencySymbol}
          {@const ruleDecimals = rule.currency_decimals ?? currencyDecimals}
          <div class="list-group-item px-0 py-2 d-flex flex-wrap align-items-start justify-content-between gap-2">
            <div class="min-w-0 flex-grow-1">
              <div class="d-flex flex-wrap align-items-center gap-2">
                <span
                  class="badge rounded-pill"
                  class:text-bg-success={isIncome}
                  class:text-bg-danger={!isIncome}
                >
                  {t(lang, isIncome ? 'tx.income' : 'tx.expense')}
                </span>
                <span class="fw-medium">
                  {rule.category_name
                    ? translateCategory(lang, rule.category_name)
                    : t(lang, 'dashboard.uncategorized')}
                </span>
                <span
                  class="badge rounded-pill"
                  class:text-bg-success={rule.active}
                  class:text-bg-secondary={!rule.active}
                >
                  {t(lang, rule.active ? 'recurring.active' : 'recurring.paused')}
                </span>
              </div>
              <div class="small fw-semibold mt-1" class:text-success={isIncome} class:text-danger={!isIncome}>
                {isIncome ? '+' : '-'}{ruleSymbol}{formatNumber(rule.amount, ruleDecimals)}
                {#if rule.note}
                  <span class="text-body fw-normal"> · {rule.note}</span>
                {/if}
              </div>
              <div class="small text-body-secondary">
                {formatRecurringSchedule(rule)}
                {#if rule.next_run_date}
                  · {t(lang, 'recurring.nextRun', { date: rule.next_run_date })}
                {/if}
              </div>
            </div>

            <div class="d-flex align-items-center gap-1 flex-shrink-0">
              <button
                type="button"
                class="btn btn-outline-secondary btn-sm"
                disabled={togglingRecurringId === rule.id}
                onclick={() => handleToggleRecurring(rule)}
              >
                {#if togglingRecurringId === rule.id}
                  <span class="spinner-border spinner-border-sm" role="status" aria-hidden="true"></span>
                {:else}
                  {t(lang, rule.active ? 'recurring.pause' : 'recurring.resume')}
                {/if}
              </button>
              <button
                type="button"
                class="btn btn-outline-danger btn-sm"
                disabled={deletingRecurringId === rule.id}
                onclick={() => handleDeleteRecurring(rule.id)}
              >
                {#if deletingRecurringId === rule.id}
                  <span class="spinner-border spinner-border-sm" role="status" aria-hidden="true"></span>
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
