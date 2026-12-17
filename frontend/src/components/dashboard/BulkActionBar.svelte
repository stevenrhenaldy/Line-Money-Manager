<script lang="ts">
  import { slide } from 'svelte/transition';
  import { t, translateCategory } from '../../lib/i18n';
  import { motionMs } from '../../lib/motion';
  import type { Category } from '../../lib/types';

  interface Props {
    lang: string;
    selectedCount: number;
    categories: Category[];
    busy: boolean;
    onSelectAll: () => void;
    onClearSelection: () => void;
    onRecategorize: (categoryId: string) => void;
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

  let targetCategoryId = $state<string>('');
  let confirmingDelete = $state(false);

  $effect(() => {
    if (selectedCount === 0) {
      confirmingDelete = false;
    }
  });

  function handleApplyCategory(): void {
    if (targetCategoryId === '' || selectedCount === 0 || busy) {
      return;
    }
    onRecategorize(targetCategoryId);
  }
</script>

<div class="card bg-base-100 border border-primary/50 shadow-sm mb-4" transition:slide={{ duration: motionMs() }}>
  <div class="p-2 sm:p-4">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
      <span class="font-semibold text-sm text-primary">
        {t(lang, 'bulk.selectedCount', { count: selectedCount })}
      </span>
      <div class="flex gap-2">
        <button
          type="button"
          class="btn btn-sm"
          disabled={busy}
          onclick={onSelectAll}
        >
          {t(lang, 'bulk.selectAll')}
        </button>
        <button
          type="button"
          class="btn btn-sm"
          disabled={busy || selectedCount === 0}
          onclick={onClearSelection}
        >
          {t(lang, 'bulk.clearSelection')}
        </button>
      </div>
    </div>

    {#if confirmingDelete}
      <div class="flex flex-wrap items-center justify-between gap-2 bg-error/10 rounded-box p-2">
        <span class="text-sm text-error font-medium">
          {t(lang, 'bulk.confirmDelete', { count: selectedCount })}
        </span>
        <div class="flex gap-2">
          <button
            type="button"
            class="btn btn-sm"
            disabled={busy}
            onclick={() => (confirmingDelete = false)}
          >
            {t(lang, 'tx.cancel')}
          </button>
          <button
            type="button"
            class="btn btn-error btn-sm"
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
      <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
        <div class="min-w-0 sm:flex-1">
          <div class="join w-full">
            <select
              class="select select-sm join-item flex-1 min-w-0"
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
              class="btn btn-primary btn-sm join-item"
              disabled={busy || selectedCount === 0 || targetCategoryId === ''}
              onclick={handleApplyCategory}
            >
              {t(lang, 'bulk.recategorize')}
            </button>
          </div>
        </div>
        <div class="grid sm:shrink-0">
          <button
            type="button"
            class="btn btn-outline btn-error btn-sm"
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
