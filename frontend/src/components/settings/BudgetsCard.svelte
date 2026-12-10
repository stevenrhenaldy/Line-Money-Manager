<script lang="ts">
  import { ApiError, deleteBudget, getBudgets, upsertBudget } from '../../lib/api';
  import { formatNumber } from '../../lib/format';
  import { t, translateCategory } from '../../lib/i18n';
  import {
    TRANSACTION_TYPE_EXPENSE,
    type BudgetStatusItem,
    type BudgetStatusResponse,
    type Category,
  } from '../../lib/types';

  interface Props {
    lang: string;
    categories: Category[];
    budgets: BudgetStatusResponse | null;
    currencySymbol: string;
    currencyDecimals: number;
    onBudgetsChange: (next: BudgetStatusResponse) => void;
    onUnauthorized: () => void;
  }

  let {
    lang,
    categories,
    budgets,
    currencySymbol,
    currencyDecimals,
    onBudgetsChange,
    onUnauthorized,
  }: Props = $props();

  let budgetCategoryId = $state<number | ''>('');
  let budgetAmount = $state('');
  let savingBudget = $state(false);
  let deletingBudgetId = $state<number | null>(null);
  let budgetSuccess = $state('');
  let budgetError = $state('');

  const expenseCategories = $derived(
    categories.filter((c) => c.type === TRANSACTION_TYPE_EXPENSE),
  );

  const existingBudgets = $derived.by<Array<{ label: string; item: BudgetStatusItem }>>(() => {
    const list: Array<{ label: string; item: BudgetStatusItem }> = [];
    if (budgets?.overall) {
      list.push({ label: t(lang, 'budget.overall'), item: budgets.overall });
    }
    for (const item of budgets?.categories ?? []) {
      list.push({
        label: item.category_name
          ? translateCategory(lang, item.category_name)
          : t(lang, 'dashboard.uncategorized'),
        item,
      });
    }
    return list;
  });

  async function handleSaveBudget(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    budgetSuccess = '';
    budgetError = '';

    const parsedAmount = Number(budgetAmount);
    if (!Number.isFinite(parsedAmount) || parsedAmount <= 0) {
      budgetError = t(lang, 'budget.valAmount');
      return;
    }

    savingBudget = true;
    try {
      await upsertBudget({
        category_id: budgetCategoryId === '' ? null : Number(budgetCategoryId),
        amount: parsedAmount,
      });
      onBudgetsChange(await getBudgets());
      budgetAmount = '';
      budgetSuccess = t(lang, 'budget.saved');
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      budgetError = err instanceof Error ? err.message : t(lang, 'budget.saveError');
    } finally {
      savingBudget = false;
    }
  }

  async function handleDeleteBudget(id: number): Promise<void> {
    budgetSuccess = '';
    budgetError = '';
    deletingBudgetId = id;

    try {
      await deleteBudget(id);
      onBudgetsChange(await getBudgets());
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      budgetError = err instanceof Error ? err.message : t(lang, 'budget.deleteError');
    } finally {
      deletingBudgetId = null;
    }
  }
</script>

<div id="budgets-section" class="card bg-base-100 shadow-sm">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-4">{t(lang, 'budget.title')}</h2>

    {#if budgetSuccess}
      <div class="alert alert-success alert-soft" role="alert">
        <span>{budgetSuccess}</span>
        <button
          type="button"
          class="btn btn-xs btn-ghost btn-circle ms-auto"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (budgetSuccess = '')}
        >✕</button>
      </div>
    {/if}

    {#if budgetError}
      <div class="alert alert-error alert-soft" role="alert">
        <span>{budgetError}</span>
        <button
          type="button"
          class="btn btn-xs btn-ghost btn-circle ms-auto"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (budgetError = '')}
        >✕</button>
      </div>
    {/if}

    <form onsubmit={handleSaveBudget} novalidate class="mb-6">
      <div class="mb-4">
        <label for="budget-category" class="block text-sm font-medium mb-1.5">
          {t(lang, 'budget.categoryLabel')}
        </label>
        <select
          id="budget-category"
          class="select w-full"
          bind:value={budgetCategoryId}
          disabled={savingBudget}
        >
          <option value="">{t(lang, 'budget.overall')}</option>
          {#each expenseCategories as cat (cat.id)}
            <option value={cat.id}>{translateCategory(lang, cat.name)}</option>
          {/each}
        </select>
      </div>

      <div class="mb-4">
        <label for="budget-amount" class="block text-sm font-medium mb-1.5">
          {t(lang, 'budget.amountLabel')}
        </label>
        <label class="input w-full">
          <span class="text-sm opacity-60">{currencySymbol}</span>
          <input
            id="budget-amount"
            type="number"
            class="grow"
            min="0"
            step={currencyDecimals === 0 ? '1' : '0.01'}
            placeholder="1000"
            bind:value={budgetAmount}
            disabled={savingBudget}
            required
          />
        </label>
      </div>

      <div class="grid">
        <button type="submit" class="btn btn-primary" disabled={savingBudget}>
          {#if savingBudget}
            <span class="loading loading-spinner loading-sm me-2" role="status" aria-hidden="true"></span>
            {t(lang, 'budget.saving')}
          {:else}
            {t(lang, 'budget.save')}
          {/if}
        </button>
      </div>
    </form>

    <hr class="my-4 border-base-300" />

    {#if existingBudgets.length === 0}
      <p class="text-sm text-base-content/60 mb-0">{t(lang, 'budget.empty')}</p>
    {:else}
      <div class="flex flex-col">
        {#each existingBudgets as entry (entry.item.id)}
          <div class="flex items-center justify-between gap-2 px-0 py-2 border-b border-base-300 last:border-b-0">
            <div class="min-w-0">
              <div class="font-medium truncate">{entry.label}</div>
              <div class="text-sm text-base-content/60 amount">
                {currencySymbol}{formatNumber(entry.item.limit, currencyDecimals)}
              </div>
            </div>

            <button
              type="button"
              class="btn btn-xs btn-ghost text-error shrink-0"
              disabled={deletingBudgetId === entry.item.id}
              onclick={() => handleDeleteBudget(entry.item.id)}
            >
              {#if deletingBudgetId === entry.item.id}
                <span class="loading loading-spinner loading-xs" role="status" aria-hidden="true"></span>
              {:else}
                {t(lang, 'settings.deleteCategory')}
              {/if}
            </button>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</div>
