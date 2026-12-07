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
    distinctCategories: CategoryOption[];
    hasActiveFilters: boolean;
    onSearchChange: (value: string) => void;
    onFilterTypeChange: (value: 'all' | 'expense' | 'income') => void;
    onFilterCategoryChange: (value: string) => void;
    onClearFilters: () => void;
  }

  let {
    lang,
    searchQuery,
    filterType,
    filterCategory,
    distinctCategories,
    hasActiveFilters,
    onSearchChange,
    onFilterTypeChange,
    onFilterCategoryChange,
    onClearFilters,
  }: Props = $props();
</script>

<div class="card card-compact border-0 shadow-sm mb-3">
  <div class="card-body p-2 p-sm-3">
    <div class="row g-2 align-items-center">
      <div class="col-12 col-sm">
        <input
          id="dashboard-search"
          type="search"
          class="form-control form-control-sm"
          placeholder={t(lang, 'dashboard.searchAllMonthsPlaceholder')}
          aria-label={t(lang, 'dashboard.searchAllMonthsPlaceholder')}
          value={searchQuery}
          oninput={(e) => onSearchChange((e.currentTarget as HTMLInputElement).value)}
        />
      </div>
      <div class="col-6 col-sm-auto">
        <select
          class="form-select form-select-sm"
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
      <div class="col-6 col-sm-auto">
        <select
          class="form-select form-select-sm"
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
        <div class="col-12 col-sm-auto d-grid">
          <button
            type="button"
            class="btn btn-outline-secondary btn-sm"
            onclick={onClearFilters}
          >
            {t(lang, 'dashboard.clearFilters')}
          </button>
        </div>
      {/if}
    </div>
  </div>
</div>
