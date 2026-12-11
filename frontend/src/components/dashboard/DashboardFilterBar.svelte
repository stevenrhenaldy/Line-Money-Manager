<script lang="ts">
  import { slide } from 'svelte/transition';
  import { t } from '../../lib/i18n';

  interface CategoryOption {
    value: string;
    label: string;
  }

  interface Props {
    lang: string;
    searchQuery: string;
    filterType: 'all' | 'expense' | 'income';
    filterCategory: string;
    filterTag: string;
    distinctCategories: CategoryOption[];
    distinctTags: string[];
    hasActiveFilters: boolean;
    selectMode: boolean;
    onSearchChange: (value: string) => void;
    onFilterTypeChange: (value: 'all' | 'expense' | 'income') => void;
    onFilterCategoryChange: (value: string) => void;
    onFilterTagChange: (value: string) => void;
    onClearFilters: () => void;
    onToggleSelectMode: () => void;
  }

  let {
    lang,
    searchQuery,
    filterType,
    filterCategory,
    filterTag,
    distinctCategories,
    distinctTags,
    hasActiveFilters,
    selectMode,
    onSearchChange,
    onFilterTypeChange,
    onFilterCategoryChange,
    onFilterTagChange,
    onClearFilters,
    onToggleSelectMode,
  }: Props = $props();

  const PANEL_ID = 'dashboard-filter-panel';
  const OPEN_STORAGE_KEY = 'lmm_dashboard_filters_open';
  const DESKTOP_QUERY = '(min-width: 1024px)';

  function readInitialOpen(): boolean {
    try {
      const stored = sessionStorage.getItem(OPEN_STORAGE_KEY);
      if (stored === '1') return true;
      if (stored === '0') return false;
    } catch {
      // sessionStorage can be unavailable (private mode); fall back to the viewport default.
    }
    // Collapsed by default on phones, expanded on desktop.
    return window.matchMedia(DESKTOP_QUERY).matches;
  }

  function prefersReducedMotion(): boolean {
    return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  }

  let expanded = $state(readInitialOpen());

  /** Non-tag filters that the collapsed panel hides; the tag row stays visible, so it is not counted. */
  const activeCount = $derived(
    (searchQuery.trim() !== '' ? 1 : 0) +
      (filterType !== 'all' ? 1 : 0) +
      (filterCategory !== '' ? 1 : 0) +
      (selectMode ? 1 : 0),
  );

  // Selection mode needs the Select button visible, so it forces the panel open.
  $effect(() => {
    if (selectMode) {
      expanded = true;
    }
  });

  $effect(() => {
    try {
      sessionStorage.setItem(OPEN_STORAGE_KEY, expanded ? '1' : '0');
    } catch {
      // Ignore storage failures; the state still works for this render.
    }
  });
</script>

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-2 sm:p-4">
    <button
      id="toggle-filters-btn"
      type="button"
      class="flex w-full items-center justify-between gap-2 rounded-field px-2 py-1 text-start hover:bg-base-200"
      aria-expanded={expanded}
      aria-controls={expanded ? PANEL_ID : undefined}
      onclick={() => (expanded = !expanded)}
    >
      <!-- Same weight as the other card headings (Monthly Budgets, Spending Breakdown); a smaller icon so it doesn't outweigh the text. -->
      <span class="flex min-w-0 items-center gap-1.5 font-semibold">
        <svg
          xmlns="http://www.w3.org/2000/svg"
          width="13"
          height="13"
          fill="currentColor"
          viewBox="0 0 16 16"
          aria-hidden="true"
          class="shrink-0 opacity-70"
        >
          <path d="M11.742 10.344a6.5 6.5 0 1 0-1.397 1.398h-.001q.044.06.098.115l3.85 3.85a1 1 0 0 0 1.415-1.414l-3.85-3.85a1 1 0 0 0-.115-.1M12 6.5a5.5 5.5 0 1 1-11 0 5.5 5.5 0 0 1 11 0" />
        </svg>
        <span class="truncate">{t(lang, 'dashboard.searchFilters')}</span>
        {#if activeCount > 0}
          <span class="badge badge-primary badge-sm rounded-full shrink-0">{activeCount}</span>
        {/if}
      </span>
      <svg
        xmlns="http://www.w3.org/2000/svg"
        width="12"
        height="12"
        fill="currentColor"
        viewBox="0 0 16 16"
        aria-hidden="true"
        class="shrink-0 opacity-60 transition-transform duration-200 motion-reduce:transition-none {expanded ? 'rotate-180' : ''}"
      >
        <path
          fill-rule="evenodd"
          d="M1.646 4.646a.5.5 0 0 1 .708 0L8 10.293l5.646-5.647a.5.5 0 0 1 .708.708l-6 6a.5.5 0 0 1-.708 0l-6-6a.5.5 0 0 1 0-.708"
        />
      </svg>
    </button>

    {#if expanded}
      <div
        id={PANEL_ID}
        class="mt-2"
        transition:slide={{ duration: prefersReducedMotion() ? 0 : 200 }}
      >
        <div class="grid grid-cols-2 gap-2 sm:flex sm:items-center">
          <div class="col-span-2 sm:col-auto sm:flex-1 min-w-0">
            <input
              id="dashboard-search"
              type="search"
              class="input w-full"
              placeholder={t(lang, 'dashboard.searchAllMonthsPlaceholder')}
              aria-label={t(lang, 'dashboard.searchAllMonthsPlaceholder')}
              value={searchQuery}
              oninput={(e) => onSearchChange((e.currentTarget as HTMLInputElement).value)}
            />
          </div>
          <div>
            <select
              class="select w-full"
              aria-label={t(lang, 'dashboard.allTypes')}
              value={filterType}
              onchange={(e) =>
                onFilterTypeChange((e.currentTarget as HTMLSelectElement).value as 'all' | 'expense' | 'income')}
            >
              <option value="all">{t(lang, 'dashboard.allTypes')}</option>
              <option value="expense">{t(lang, 'tx.expense')}</option>
              <option value="income">{t(lang, 'tx.income')}</option>
            </select>
          </div>
          <div>
            <select
              class="select w-full"
              aria-label={t(lang, 'dashboard.allCategories')}
              value={filterCategory}
              onchange={(e) => onFilterCategoryChange((e.currentTarget as HTMLSelectElement).value)}
            >
              <option value="">{t(lang, 'dashboard.allCategories')}</option>
              {#each distinctCategories as cat (cat.value)}
                <option value={cat.value}>{cat.label}</option>
              {/each}
            </select>
          </div>
          {#if hasActiveFilters}
            <div class="grid">
              <button
                type="button"
                class="btn"
                onclick={onClearFilters}
              >
                {t(lang, 'dashboard.clearFilters')}
              </button>
            </div>
          {/if}
          <div class={hasActiveFilters ? 'grid' : 'col-span-2 sm:col-auto grid'}>
            <button
              id="toggle-select-btn"
              type="button"
              class="btn text-nowrap"
              class:btn-primary={selectMode}
              onclick={onToggleSelectMode}
            >
              {t(lang, selectMode ? 'dashboard.selectDone' : 'dashboard.selectMode')}
            </button>
          </div>
        </div>
      </div>
    {/if}

    {#if distinctTags.length > 0}
      <div class="flex flex-wrap items-center gap-1 mt-2 pt-2 px-2 pb-1 border-t border-base-300">
        <button
          type="button"
          class="btn btn-xs rounded-full"
          class:btn-primary={filterTag === ''}
          onclick={() => onFilterTagChange('')}
        >
          {t(lang, 'dashboard.allTags')}
        </button>
        {#each distinctTags as tag (tag)}
          <button
            type="button"
            class="btn btn-xs rounded-full"
            class:btn-primary={filterTag === tag}
            onclick={() => onFilterTagChange(filterTag === tag ? '' : tag)}
          >
            #{tag}
          </button>
        {/each}
      </div>
    {/if}
  </div>
</div>
