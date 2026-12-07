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
  let deletingCategoryId = $state<number | null>(null);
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

  async function handleDeleteCategory(id: number): Promise<void> {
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

<div class="card card-compact border-0 shadow-sm">
  <div class="card-body p-3 p-sm-4">
    <h2 class="h6 fw-semibold mb-3">{t(lang, 'settings.customCategoriesTitle')}</h2>

    {#if catSuccess}
      <div class="alert alert-success alert-dismissible fade show" role="alert">
        <span>{catSuccess}</span>
        <button
          type="button"
          class="btn-close"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (catSuccess = '')}
        ></button>
      </div>
    {/if}

    {#if catError}
      <div class="alert alert-danger alert-dismissible fade show" role="alert">
        <span>{catError}</span>
        <button
          type="button"
          class="btn-close"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (catError = '')}
        ></button>
      </div>
    {/if}

    <form onsubmit={handleAddCategory} novalidate class="mb-4">
      <div class="mb-3">
        <label class="form-label fw-medium" for="cat-type-group">{t(lang, 'tx.type')}</label>
        <div id="cat-type-group" class="btn-group w-100" role="group" aria-label={t(lang, 'tx.typeAria')}>
          <button
            type="button"
            class="btn"
            class:btn-danger={catType === TRANSACTION_TYPE_EXPENSE}
            class:btn-outline-secondary={catType !== TRANSACTION_TYPE_EXPENSE}
            onclick={() => (catType = TRANSACTION_TYPE_EXPENSE)}
          >
            {t(lang, 'tx.expense')}
          </button>
          <button
            type="button"
            class="btn"
            class:btn-success={catType === TRANSACTION_TYPE_INCOME}
            class:btn-outline-secondary={catType !== TRANSACTION_TYPE_INCOME}
            onclick={() => (catType = TRANSACTION_TYPE_INCOME)}
          >
            {t(lang, 'tx.income')}
          </button>
        </div>
      </div>

      <div class="mb-3">
        <label for="cat-name" class="form-label fw-medium">
          {t(lang, 'settings.categoryNameLabel')}
        </label>
        <input
          id="cat-name"
          type="text"
          class="form-control"
          maxlength="64"
          placeholder={t(lang, 'settings.categoryNamePlaceholder')}
          bind:value={catName}
          disabled={addingCategory}
          required
        />
      </div>

      <div class="mb-3">
        <label for="cat-aliases" class="form-label fw-medium">
          {t(lang, 'settings.aliasesLabel')}
          <span class="text-muted fw-normal">{t(lang, 'export.optional')}</span>
        </label>
        <input
          id="cat-aliases"
          type="text"
          class="form-control"
          placeholder={t(lang, 'settings.aliasesPlaceholder')}
          bind:value={catAliasesInput}
          disabled={addingCategory}
        />
        <div class="form-text">{t(lang, 'settings.aliasesHint')}</div>
      </div>

      <div class="d-grid">
        <button type="submit" class="btn btn-primary" disabled={addingCategory}>
          {#if addingCategory}
            <span class="spinner-border spinner-border-sm me-2" role="status" aria-hidden="true"></span>
            {t(lang, 'settings.addingCategory')}
          {:else}
            {t(lang, 'settings.addCategory')}
          {/if}
        </button>
      </div>
    </form>

    <hr class="my-3" />

    {#if customCategories.length === 0}
      <p class="text-muted small mb-0">{t(lang, 'settings.noCustomCategories')}</p>
    {:else}
      <div class="list-group list-group-flush">
        {#each customCategories as cat (cat.id)}
          {@const isIncome = cat.type === TRANSACTION_TYPE_INCOME}
          <div class="list-group-item px-0 py-2 d-flex align-items-start justify-content-between gap-2">
            <div class="min-w-0 flex-grow-1">
              <div class="d-flex flex-wrap align-items-center gap-2">
                <span
                  class="badge rounded-pill"
                  class:text-bg-success={isIncome}
                  class:text-bg-danger={!isIncome}
                >
                  {t(lang, isIncome ? 'tx.income' : 'tx.expense')}
                </span>
                <span class="fw-medium">{translateCategory(lang, cat.name)}</span>
                <span class="badge bg-body-secondary text-body border fw-normal">
                  {t(lang, 'settings.customBadge')}
                </span>
              </div>

              {#if cat.aliases && cat.aliases.length > 0}
                <div class="d-flex flex-wrap gap-1 mt-2">
                  {#each cat.aliases as alias (alias)}
                    <span class="badge rounded-pill bg-body-secondary text-body border fw-normal">
                      {alias}
                    </span>
                  {/each}
                </div>
              {/if}
            </div>

            <button
              type="button"
              class="btn btn-outline-danger btn-sm flex-shrink-0"
              disabled={deletingCategoryId === cat.id}
              onclick={() => handleDeleteCategory(cat.id)}
            >
              {#if deletingCategoryId === cat.id}
                <span class="spinner-border spinner-border-sm" role="status" aria-hidden="true"></span>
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
