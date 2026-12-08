<script lang="ts" module>
  // Remembered across re-creation of the view (it is re-created when the ledger changes).
  let rememberedSection = '';
</script>

<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import {
    ApiError,
    getBudgets,
    getCategories,
    getMerchantRules,
    getRecurringTransactions,
    getSettingsOptions,
  } from '../lib/api';
  import { t } from '../lib/i18n';
  import type {
    AuthUser,
    BudgetStatusResponse,
    Category,
    LedgerItem,
    MerchantRuleItem,
    RecurringTransactionItem,
    SettingsOptions,
  } from '../lib/types';
  import AccountInfoCard from './settings/AccountInfoCard.svelte';
  import BudgetsCard from './settings/BudgetsCard.svelte';
  import CustomCategoriesCard from './settings/CustomCategoriesCard.svelte';
  import LedgersCard from './settings/LedgersCard.svelte';
  import MerchantRulesCard from './settings/MerchantRulesCard.svelte';
  import PreferencesCard from './settings/PreferencesCard.svelte';
  import RecurringCard from './settings/RecurringCard.svelte';

  type SettingsSection = 'general' | 'ledgers' | 'categories' | 'rules' | 'budgets' | 'recurring' | 'account';

  const SECTION_IDS: readonly SettingsSection[] = ['general', 'ledgers', 'categories', 'rules', 'budgets', 'recurring', 'account'];

  function asSection(value: string): SettingsSection | null {
    return (SECTION_IDS as readonly string[]).includes(value) ? (value as SettingsSection) : null;
  }

  interface Props {
    user: AuthUser;
    /** Section from the link (#/settings?section=ledgers), if any. */
    section?: string;
    ledgers: LedgerItem[];
    onLedgersChanged: () => Promise<void>;
    onSwitchLedger: (ledgerId: number) => Promise<void>;
    onUserUpdated: (user: AuthUser) => void;
    onAccountDeleted: () => void;
    onUnauthorized: () => void;
  }

  let {
    user,
    section = '',
    ledgers,
    onLedgersChanged,
    onSwitchLedger,
    onUserUpdated,
    onAccountDeleted,
    onUnauthorized,
  }: Props = $props();

  const lang = $derived(user.language_code);

  let activeSection = $state<SettingsSection>(
    asSection(untrack(() => section)) ?? asSection(rememberedSection) ?? 'general',
  );

  $effect(() => {
    const fromLink = asSection(section);
    if (fromLink) {
      activeSection = fromLink;
    }
  });

  $effect(() => {
    rememberedSection = activeSection;
  });
  let loading = $state(true);
  let loadError = $state('');
  let options = $state<SettingsOptions | null>(null);
  let categories = $state<Category[]>([]);
  let merchantRules = $state<MerchantRuleItem[]>([]);
  let budgets = $state<BudgetStatusResponse | null>(null);
  let recurringList = $state<RecurringTransactionItem[]>([]);

  const currencySymbol = $derived(budgets?.currency_symbol || user.currency_symbol || '$');
  const currencyDecimals = $derived(budgets?.currency_decimals ?? user.currency_decimals ?? 0);

  const sections = $derived<Array<{ id: SettingsSection; label: string; desc: string }>>([
    { id: 'general', label: t(lang, 'settings.navGeneral'), desc: t(lang, 'settings.navGeneralDesc') },
    { id: 'ledgers', label: t(lang, 'settings.navLedgers'), desc: t(lang, 'settings.navLedgersDesc') },
    { id: 'categories', label: t(lang, 'settings.navCategories'), desc: t(lang, 'settings.navCategoriesDesc') },
    { id: 'rules', label: t(lang, 'settings.navRules'), desc: t(lang, 'settings.navRulesDesc') },
    { id: 'budgets', label: t(lang, 'settings.navBudgets'), desc: t(lang, 'settings.navBudgetsDesc') },
    { id: 'recurring', label: t(lang, 'settings.navRecurring'), desc: t(lang, 'settings.navRecurringDesc') },
    { id: 'account', label: t(lang, 'settings.navAccount'), desc: t(lang, 'settings.navAccountDesc') },
  ]);

  const currentSection = $derived(sections.find((s) => s.id === activeSection) ?? sections[0]);

  async function loadSettingsData(): Promise<void> {
    loading = true;
    loadError = '';

    try {
      const [opts, cats, rulesRes, budgetRes, recurringRes] = await Promise.all([
        getSettingsOptions(),
        getCategories(),
        getMerchantRules().catch((err) => {
          if (err instanceof ApiError && err.status === 401) {
            throw err;
          }
          return [] as MerchantRuleItem[];
        }),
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
      merchantRules = Array.isArray(rulesRes) ? rulesRes : [];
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
  <!-- Mobile horizontal pill navigation (prevents long vertical stacking) -->
  <nav class="d-md-none mb-3 settings-mobile-tabs" aria-label={t(lang, 'settings.title')}>
    <div class="d-flex gap-2 overflow-x-auto pb-1">
      {#each sections as sec (sec.id)}
        <button
          type="button"
          class="btn btn-sm text-nowrap rounded-pill px-3"
          class:btn-primary={activeSection === sec.id}
          class:btn-outline-secondary={activeSection !== sec.id}
          aria-current={activeSection === sec.id ? 'page' : undefined}
          onclick={() => (activeSection = sec.id)}
        >
          {sec.label}
        </button>
      {/each}
    </div>
  </nav>

  <!-- Antigravity-inspired 2-pane Settings shell -->
  <div class="settings-shell row g-3 align-items-start">
    <aside class="col-md-4 col-lg-3 d-none d-md-block">
      <div class="card card-compact border-0 shadow-sm settings-sidebar">
        <div class="card-body p-2 d-flex flex-column gap-1">
          {#each sections as sec (sec.id)}
            <button
              type="button"
              class="settings-nav-btn text-start border-0 rounded-2 px-3 py-2 w-100"
              class:active={activeSection === sec.id}
              aria-current={activeSection === sec.id ? 'page' : undefined}
              onclick={() => (activeSection = sec.id)}
            >
              {sec.label}
            </button>
          {/each}

          <hr class="my-2 opacity-25" />

          <div class="d-flex align-items-center gap-2 px-2 py-1">
            {#if user.picture_url}
              <img
                src={user.picture_url}
                alt={user.display_name}
                width="28"
                height="28"
                class="rounded-circle object-fit-cover flex-shrink-0"
              />
            {/if}
            <div class="min-w-0">
              <div class="small fw-medium text-truncate">{user.display_name}</div>
              <div class="text-muted text-truncate" style="font-size: 0.72rem;">
                {user.currency_code} · {user.timezone}
              </div>
            </div>
          </div>
        </div>
      </div>
    </aside>

    <section class="col-12 col-md-8 col-lg-9">
      <div class="mb-3">
        <h2 class="h5 fw-semibold mb-1">{currentSection.label}</h2>
        <p class="text-muted small mb-0">{currentSection.desc}</p>
      </div>

      {#if activeSection === 'general'}
        <PreferencesCard
          {user}
          {options}
          {onUserUpdated}
          {onUnauthorized}
        />
      {:else if activeSection === 'ledgers'}
        <LedgersCard
          {lang}
          {ledgers}
          currencies={options.currencies}
          {onLedgersChanged}
          {onSwitchLedger}
          {onUnauthorized}
        />
      {:else if activeSection === 'categories'}
        <CustomCategoriesCard
          {lang}
          {categories}
          onCategoriesChange={(next) => (categories = next)}
          {onUnauthorized}
        />
      {:else if activeSection === 'rules'}
        <MerchantRulesCard
          {lang}
          {categories}
          rules={merchantRules}
          onRulesChange={(next) => (merchantRules = next)}
          {onUnauthorized}
        />
      {:else if activeSection === 'budgets'}
        <BudgetsCard
          {lang}
          {categories}
          {budgets}
          {currencySymbol}
          {currencyDecimals}
          onBudgetsChange={(next) => (budgets = next)}
          {onUnauthorized}
        />
      {:else if activeSection === 'recurring'}
        <RecurringCard
          {lang}
          {categories}
          {recurringList}
          {currencySymbol}
          {currencyDecimals}
          onRecurringChange={(next) => (recurringList = next)}
          {onUnauthorized}
        />
      {:else if activeSection === 'account'}
        <AccountInfoCard
          {lang}
          {user}
          {onAccountDeleted}
          {onUnauthorized}
        />
      {/if}
    </section>
  </div>
{/if}

<style>
  .settings-nav-btn {
    background: transparent;
    color: var(--bs-body-color);
    font-size: 0.9rem;
    font-weight: 500;
    transition: background-color 0.15s ease, color 0.15s ease;
  }

  .settings-nav-btn:hover {
    background: var(--bs-tertiary-bg);
  }

  .settings-nav-btn.active {
    background: var(--bs-primary-bg-subtle);
    color: var(--bs-primary-text-emphasis);
    font-weight: 600;
  }

  .settings-mobile-tabs > div {
    scrollbar-width: none;
  }

  .settings-mobile-tabs > div::-webkit-scrollbar {
    display: none;
  }
</style>
