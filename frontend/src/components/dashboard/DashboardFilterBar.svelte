<script lang="ts">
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
</script>

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-2 sm:p-4">
    <div class="grid grid-cols-2 gap-2 sm:flex sm:items-center">
      <div class="col-span-2 sm:col-auto sm:flex-1 min-w-0">
        <input
          id="dashboard-search"
          type="search"
          class="input input-sm w-full"
          placeholder={t(lang, 'dashboard.searchAllMonthsPlaceholder')}
          aria-label={t(lang, 'dashboard.searchAllMonthsPlaceholder')}
          value={searchQuery}
          oninput={(e) => onSearchChange((e.currentTarget as HTMLInputElement).value)}
        />
      </div>
      <div>
        <select
          class="select select-sm w-full"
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
          class="select select-sm w-full"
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
            class="btn btn-sm"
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
          class="btn btn-sm text-nowrap"
          class:btn-primary={selectMode}
          onclick={onToggleSelectMode}
        >
          {t(lang, selectMode ? 'dashboard.selectDone' : 'dashboard.selectMode')}
        </button>
      </div>
    </div>

    {#if distinctTags.length > 0}
      <div class="flex flex-wrap items-center gap-1 mt-2 pt-2 border-t border-base-300">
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
