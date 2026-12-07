<script lang="ts">
  import { t, translateCategory } from '../../lib/i18n';
  import type { Category } from '../../lib/types';

  interface Props {
    lang: string;
    selectedCount: number;
    categories: Category[];
    busy: boolean;
    onSelectAll: () => void;
    onClearSelection: () => void;
    onRecategorize: (categoryId: number) => void;
    onDeleteSelected: () => void;
  }

  let {
    lang,
    selectedCount,
    categories,
    busy,
    onSelectAll,
    onClearSelection,
    onRecategorize,
    onDeleteSelected,
  }: Props = $props();

  let targetCategoryId = $state<number | ''>('');
  let confirmingDelete = $state(false);

  $effect(() => {
    if (selectedCount === 0) {
      confirmingDelete = false;
    }
  });

  function handleApplyCategory(): void {
    if (targetCategoryId === '' || Number(targetCategoryId) <= 0 || selectedCount === 0 || busy) {
      return;
    }
    onRecategorize(Number(targetCategoryId));
  }
</script>

<div class="card card-compact border-primary border-opacity-50 shadow-sm mb-3">
  <div class="card-body p-2 p-sm-3">
    <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-2">
      <span class="fw-semibold small text-primary">
        {t(lang, 'bulk.selectedCount', { count: selectedCount })}
      </span>
      <div class="d-flex gap-2">
        <button
          type="button"
          class="btn btn-outline-secondary btn-sm"
          disabled={busy}
          onclick={onSelectAll}
        >
          {t(lang, 'bulk.selectAll')}
        </button>
        <button
          type="button"
          class="btn btn-outline-secondary btn-sm"
          disabled={busy || selectedCount === 0}
          onclick={onClearSelection}
        >
          {t(lang, 'bulk.clearSelection')}
        </button>
      </div>
    </div>

    {#if confirmingDelete}
      <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 bg-danger bg-opacity-10 rounded p-2">
        <span class="small text-danger fw-medium">
          {t(lang, 'bulk.confirmDelete', { count: selectedCount })}
        </span>
        <div class="d-flex gap-2">
          <button
            type="button"
            class="btn btn-outline-secondary btn-sm"
            disabled={busy}
            onclick={() => (confirmingDelete = false)}
          >
            {t(lang, 'tx.cancel')}
          </button>
          <button
            type="button"
            class="btn btn-danger btn-sm"
            disabled={busy}
            onclick={() => {
              confirmingDelete = false;
              onDeleteSelected();
            }}
          >
            {t(lang, 'bulk.delete')}
          </button>
        </div>
      </div>
    {:else}
      <div class="row g-2 align-items-center">
        <div class="col-12 col-sm">
          <div class="input-group input-group-sm">
            <select
              class="form-select form-select-sm"
              aria-label={t(lang, 'bulk.chooseCategory')}
              bind:value={targetCategoryId}
              disabled={busy || selectedCount === 0}
            >
              <option value="">{t(lang, 'bulk.chooseCategory')}</option>
              {#each categories as cat (cat.id)}
                <option value={cat.id}>{translateCategory(lang, cat.name)}</option>
              {/each}
            </select>
            <button
              type="button"
              class="btn btn-primary"
              disabled={busy || selectedCount === 0 || targetCategoryId === ''}
              onclick={handleApplyCategory}
            >
              {t(lang, 'bulk.recategorize')}
            </button>
          </div>
        </div>
        <div class="col-12 col-sm-auto d-grid">
          <button
            type="button"
            class="btn btn-outline-danger btn-sm"
            disabled={busy || selectedCount === 0}
            onclick={() => (confirmingDelete = true)}
          >
            {t(lang, 'bulk.delete')}
          </button>
        </div>
      </div>
    {/if}
  </div>
</div>
