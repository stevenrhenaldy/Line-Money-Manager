<script lang="ts">
  import { ApiError, createCategory, deleteCategory } from '../../lib/api';
  import { t, translateCategory } from '../../lib/i18n';
  import {
    TRANSACTION_TYPE_EXPENSE,
    TRANSACTION_TYPE_INCOME,
    type Category,
    type TransactionType,
  } from '../../lib/types';

  interface Props {
    lang: string;
    categories: Category[];
    onCategoriesChange: (next: Category[]) => void;
    onUnauthorized: () => void;
  }

  let { lang, categories, onCategoriesChange, onUnauthorized }: Props = $props();

  let catType = $state<TransactionType>(TRANSACTION_TYPE_EXPENSE);
  let catName = $state('');
  let catAliasesInput = $state('');
  let addingCategory = $state(false);
  let deletingCategoryId = $state<string | null>(null);
  let catSuccess = $state('');
  let catError = $state('');

  const customCategories = $derived(categories.filter((c) => c.user_id != null));

  async function handleAddCategory(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    catSuccess = '';
    catError = '';

    const trimmedName = catName.trim();
    if (!trimmedName) {
      catError = t(lang, 'settings.valCategoryName');
      return;
    }

    const aliases = Array.from(
      new Set(
        catAliasesInput
          .split(',')
          .map((a) => a.trim())
          .filter(Boolean),
      ),
    );

    addingCategory = true;
    try {
      const created = await createCategory({
        type: catType,
        name: trimmedName,
        aliases,
      });
      onCategoriesChange([...categories, created]);
      catName = '';
      catAliasesInput = '';
      catSuccess = t(lang, 'settings.categoryAdded');
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      catError = err instanceof Error ? err.message : t(lang, 'settings.categoryError');
    } finally {
      addingCategory = false;
    }
  }

  async function handleDeleteCategory(id: string): Promise<void> {
    catSuccess = '';
    catError = '';
    deletingCategoryId = id;

    try {
      await deleteCategory(id);
      onCategoriesChange(categories.filter((c) => c.id !== id));
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      catError = err instanceof Error ? err.message : t(lang, 'settings.categoryError');
    } finally {
      deletingCategoryId = null;
    }
  }
</script>

<div class="card bg-base-100 shadow-sm">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-4">{t(lang, 'settings.customCategoriesTitle')}</h2>

    {#if catSuccess}
      <div class="alert alert-success alert-soft" role="alert">
        <span>{catSuccess}</span>
        <button
          type="button"
          class="btn btn-xs btn-ghost btn-circle ms-auto"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (catSuccess = '')}
        >✕</button>
      </div>
    {/if}

    {#if catError}
      <div class="alert alert-error alert-soft" role="alert">
        <span>{catError}</span>
        <button
          type="button"
          class="btn btn-xs btn-ghost btn-circle ms-auto"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (catError = '')}
        >✕</button>
      </div>
    {/if}

    <form onsubmit={handleAddCategory} novalidate class="mb-6">
      <div class="mb-4">
        <label class="block text-sm font-medium mb-1.5" for="cat-type-group">{t(lang, 'tx.type')}</label>
        <div id="cat-type-group" class="join w-full" role="group" aria-label={t(lang, 'tx.typeAria')}>
          <button
            type="button"
            class="btn join-item grow"
            class:btn-error={catType === TRANSACTION_TYPE_EXPENSE}
            onclick={() => (catType = TRANSACTION_TYPE_EXPENSE)}
          >
            {t(lang, 'tx.expense')}
          </button>
          <button
            type="button"
            class="btn join-item grow"
            class:btn-success={catType === TRANSACTION_TYPE_INCOME}
            onclick={() => (catType = TRANSACTION_TYPE_INCOME)}
          >
            {t(lang, 'tx.income')}
          </button>
        </div>
      </div>

      <div class="mb-4">
        <label for="cat-name" class="block text-sm font-medium mb-1.5">
          {t(lang, 'settings.categoryNameLabel')}
        </label>
        <input
          id="cat-name"
          type="text"
          class="input w-full"
          maxlength="64"
          placeholder={t(lang, 'settings.categoryNamePlaceholder')}
          bind:value={catName}
          disabled={addingCategory}
          required
        />
      </div>

      <div class="mb-4">
        <label for="cat-aliases" class="block text-sm font-medium mb-1.5">
          {t(lang, 'settings.aliasesLabel')}
          <span class="font-normal text-base-content/60">{t(lang, 'export.optional')}</span>
        </label>
        <input
          id="cat-aliases"
          type="text"
          class="input w-full"
          placeholder={t(lang, 'settings.aliasesPlaceholder')}
          bind:value={catAliasesInput}
          disabled={addingCategory}
        />
        <div class="block text-xs text-base-content/60 mt-1">{t(lang, 'settings.aliasesHint')}</div>
      </div>

      <div class="grid">
        <button type="submit" class="btn btn-primary" disabled={addingCategory}>
          {#if addingCategory}
            <span class="loading loading-spinner loading-sm me-2" role="status" aria-hidden="true"></span>
            {t(lang, 'settings.addingCategory')}
          {:else}
            {t(lang, 'settings.addCategory')}
          {/if}
        </button>
      </div>
    </form>

    <hr class="my-4 border-base-300" />

    {#if customCategories.length === 0}
      <p class="text-sm text-base-content/60 mb-0">{t(lang, 'settings.noCustomCategories')}</p>
    {:else}
      <div class="flex flex-col">
        {#each customCategories as cat (cat.id)}
          {@const isIncome = cat.type === TRANSACTION_TYPE_INCOME}
          <div class="flex items-start justify-between gap-2 px-0 py-2 border-b border-base-300 last:border-b-0">
            <div class="min-w-0 grow">
              <div class="flex flex-wrap items-center gap-2">
                <span
                  class="badge badge-sm"
                  class:badge-success={isIncome}
                  class:badge-error={!isIncome}
                >
                  {t(lang, isIncome ? 'tx.income' : 'tx.expense')}
                </span>
                <span class="font-medium">{translateCategory(lang, cat.name)}</span>
                <span class="badge badge-sm badge-ghost">
                  {t(lang, 'settings.customBadge')}
                </span>
              </div>

              {#if cat.aliases && cat.aliases.length > 0}
                <div class="flex flex-wrap gap-1 mt-2">
                  {#each cat.aliases as alias (alias)}
                    <span class="badge badge-sm badge-ghost">
                      {alias}
                    </span>
                  {/each}
                </div>
              {/if}
            </div>

            <button
              type="button"
              class="btn btn-xs btn-ghost text-error shrink-0"
              disabled={deletingCategoryId === cat.id}
              onclick={() => handleDeleteCategory(cat.id)}
            >
              {#if deletingCategoryId === cat.id}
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
