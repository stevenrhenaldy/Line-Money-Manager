<script lang="ts">
  import { onMount } from 'svelte';
  import {
    ApiError,
    getBudgets,
    getCategories,
    getRecurringTransactions,
    getSettingsOptions,
  } from '../lib/api';
  import { t } from '../lib/i18n';
  import type {
    AuthUser,
    BudgetStatusResponse,
    Category,
    RecurringTransactionItem,
    SettingsOptions,
  } from '../lib/types';
  import AccountInfoCard from './settings/AccountInfoCard.svelte';
  import BudgetsCard from './settings/BudgetsCard.svelte';
  import CustomCategoriesCard from './settings/CustomCategoriesCard.svelte';
  import PreferencesCard from './settings/PreferencesCard.svelte';
  import RecurringCard from './settings/RecurringCard.svelte';

  interface Props {
    user: AuthUser;
    onUserUpdated: (user: AuthUser) => void;
    onUnauthorized: () => void;
  }

  let { user, onUserUpdated, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);

  let loading = $state(true);
  let loadError = $state('');
  let options = $state<SettingsOptions | null>(null);
  let categories = $state<Category[]>([]);
  let budgets = $state<BudgetStatusResponse | null>(null);
  let recurringList = $state<RecurringTransactionItem[]>([]);

  const currencySymbol = $derived(budgets?.currency_symbol || user.currency_symbol || '$');
  const currencyDecimals = $derived(budgets?.currency_decimals ?? user.currency_decimals ?? 0);

  async function loadSettingsData(): Promise<void> {
    loading = true;
    loadError = '';

    try {
      const [opts, cats, budgetRes, recurringRes] = await Promise.all([
        getSettingsOptions(),
        getCategories(),
        getBudgets().catch((err) => {
          if (err instanceof ApiError && err.status === 401) {
            throw err;
          }
          return null;
        }),
        getRecurringTransactions().catch((err) => {
          if (err instanceof ApiError && err.status === 401) {
            throw err;
          }
          return [] as RecurringTransactionItem[];
        }),
      ]);
      options = opts;
      categories = cats;
      budgets = budgetRes;
      recurringList = Array.isArray(recurringRes) ? recurringRes : [];
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      loadError = err instanceof Error ? err.message : t(lang, 'settings.loadError');
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    void loadSettingsData();
  });
</script>

<div class="d-flex align-items-center justify-content-between mb-3">
  <h1 class="h5 fw-semibold mb-0">{t(lang, 'settings.title')}</h1>
  <a href="#/" class="btn btn-outline-secondary btn-sm">{t(lang, 'settings.backToDashboard')}</a>
</div>

{#if loadError}
  <div class="alert alert-danger d-flex align-items-center justify-content-between gap-2" role="alert">
    <span>{loadError}</span>
    <button type="button" class="btn btn-outline-danger btn-sm" onclick={() => loadSettingsData()}>
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading}
  <div class="card card-compact border-0 shadow-sm">
    <div class="card-body py-5 text-center text-muted">
      <div class="spinner-border spinner-border-sm text-primary me-2" role="status">
        <span class="visually-hidden">{t(lang, 'settings.loading')}</span>
      </div>
      <span>{t(lang, 'settings.loading')}</span>
    </div>
  </div>
{:else if options}
  <div class="d-flex flex-column gap-3">
    <PreferencesCard
      {user}
      {options}
      {onUserUpdated}
      {onUnauthorized}
    />

    <CustomCategoriesCard
      {lang}
      {categories}
      onCategoriesChange={(next) => (categories = next)}
      {onUnauthorized}
    />

    <BudgetsCard
      {lang}
      {categories}
      {budgets}
      {currencySymbol}
      {currencyDecimals}
      onBudgetsChange={(next) => (budgets = next)}
      {onUnauthorized}
    />

    <RecurringCard
      {lang}
      {categories}
      {recurringList}
      {currencySymbol}
      {currencyDecimals}
      onRecurringChange={(next) => (recurringList = next)}
      {onUnauthorized}
    />

    <AccountInfoCard {lang} />
  </div>
{/if}
