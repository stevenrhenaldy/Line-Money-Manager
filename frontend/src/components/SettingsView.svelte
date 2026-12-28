<script lang="ts" module>
  // Remembered across re-creation of the view (it is re-created when the ledger changes).
  let rememberedSection = '';
</script>

<script lang="ts">
  import { onMount } from 'svelte';
  import {
    ApiError,
    getBudgets,
    getCategories,
    getMerchantRules,
    getRecurringTransactions,
    getSettingsOptions,
  } from '../lib/api';
  import { t } from '../lib/i18n';
  import { asSettingsSection, settingsHref, type SettingsSection } from '../lib/settingsSections';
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
  import AssistantsCard from './assistants/AssistantsCard.svelte';
  import BudgetsCard from './settings/BudgetsCard.svelte';
  import CustomCategoriesCard from './settings/CustomCategoriesCard.svelte';
  import LedgersCard from './settings/LedgersCard.svelte';
  import MerchantRulesCard from './settings/MerchantRulesCard.svelte';
  import PreferencesCard from './settings/PreferencesCard.svelte';
  import ReceiptPhotosCard from './settings/ReceiptPhotosCard.svelte';
  import RecurringCard from './settings/RecurringCard.svelte';

  interface Props {
    user: AuthUser;
    /** Section from the link (#/settings?section=ledgers), if any. */
    section?: string;
    /** Opened from a link that asks for the email address (#/settings?section=account&email=edit). */
    editEmail?: boolean;
    ledgers: LedgerItem[];
    onLedgersChanged: () => Promise<void>;
    onSwitchLedger: (ledgerId: string) => Promise<void>;
    onUserUpdated: (user: AuthUser) => void;
    onAccountDeleted: () => void;
    onUnauthorized: () => void;
  }

  let {
    user,
    section = '',
    editEmail = false,
    ledgers,
    onLedgersChanged,
    onSwitchLedger,
    onUserUpdated,
    onAccountDeleted,
    onUnauthorized,
  }: Props = $props();

  const lang = $derived(user.language_code);
  const appVersion = import.meta.env.VITE_APP_VERSION || 'dev';

  // The address decides the tab, so links and tabs always agree and a reload stays put.
  const activeSection = $derived<SettingsSection>(
    asSettingsSection(section) ?? asSettingsSection(rememberedSection) ?? 'general',
  );

  $effect(() => {
    rememberedSection = activeSection;
  });

  function selectSection(id: SettingsSection): void {
    // replace: Back leaves Settings instead of going through every tab that was opened.
    window.location.replace(settingsHref(id));
  }

  let tabStrip = $state<HTMLElement | null>(null);

  // On phones the tabs scroll sideways; a link can open one that is out of view.
  $effect(() => {
    void activeSection;
    const tab = tabStrip?.querySelector('.tab-active');
    if (tabStrip && tab) {
      const strip = tabStrip.getBoundingClientRect();
      const box = tab.getBoundingClientRect();
      tabStrip.scrollLeft += box.left + box.width / 2 - (strip.left + strip.width / 2);
    }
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

<div class="mb-4 flex items-center justify-between">
  <h1 class="text-xl font-semibold">{t(lang, 'settings.title')}</h1>
  <a href="#/" class="btn btn-sm">{t(lang, 'settings.backToDashboard')}</a>
</div>

{#if loadError}
  <div class="alert alert-error alert-soft flex items-center justify-between gap-2" role="alert">
    <span>{loadError}</span>
    <button type="button" class="btn btn-outline btn-error btn-sm" onclick={() => loadSettingsData()}>
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 py-12 text-center text-base-content/60 flex items-center justify-center gap-2">
      <div class="loading loading-spinner loading-sm text-primary" role="status">
        <span class="sr-only">{t(lang, 'settings.loading')}</span>
      </div>
      <span>{t(lang, 'settings.loading')}</span>
    </div>
  </div>
{:else if options}
  <!-- Mobile horizontal tab navigation (prevents long vertical stacking) -->
  <nav class="mb-4 md:hidden" aria-label={t(lang, 'settings.title')}>
    <div bind:this={tabStrip} role="tablist" class="tabs tabs-box tabs-sm flex-nowrap overflow-x-auto whitespace-nowrap">
      {#each sections as sec (sec.id)}
        <button
          type="button"
          role="tab"
          class="tab"
          class:tab-active={activeSection === sec.id}
          aria-current={activeSection === sec.id ? 'page' : undefined}
          onclick={() => selectSection(sec.id)}
        >
          {sec.label}
        </button>
      {/each}
    </div>
  </nav>

  <!-- Two-pane Settings shell -->
  <div class="grid items-start gap-4 md:grid-cols-[14rem_minmax(0,1fr)]">
    <aside class="hidden md:block">
      <div class="card bg-base-100 shadow-sm p-2 gap-1">
        <ul class="menu w-full p-0">
          {#each sections as sec (sec.id)}
            <li>
              <button
                type="button"
                class:menu-active={activeSection === sec.id}
                aria-current={activeSection === sec.id ? 'page' : undefined}
                onclick={() => selectSection(sec.id)}
              >
                {sec.label}
              </button>
            </li>
          {/each}
        </ul>

        <hr class="my-2 border-base-300" />

        <div class="flex items-center gap-2 px-2 py-1">
          {#if user.picture_url}
            <img
              src={user.picture_url}
              alt={user.display_name}
              width="28"
              height="28"
              class="size-7 rounded-full object-cover shrink-0"
            />
          {/if}
          <div class="min-w-0">
            <div class="text-sm font-medium truncate">{user.display_name}</div>
            <div class="truncate text-base-content/60" style="font-size: 0.72rem;">
              {user.currency_code} · {user.timezone}
            </div>
          </div>
        </div>
      </div>
    </aside>

    <section class="min-w-0">
      <div class="mb-4">
        <h2 class="text-lg font-semibold">{currentSection.label}</h2>
        <p class="text-sm text-base-content/60">{currentSection.desc}</p>
      </div>

      {#if activeSection === 'general'}
        <PreferencesCard
          {user}
          {options}
          {onUserUpdated}
          {onUnauthorized}
        />
        {#if user.photos_enabled}
          <ReceiptPhotosCard {user} {onUserUpdated} {onUnauthorized} />
        {/if}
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
          {editEmail}
          {onUserUpdated}
          {onAccountDeleted}
          {onUnauthorized}
        >
          {#if user.assistants_enabled}
            <AssistantsCard {lang} {onUnauthorized} />
          {/if}
        </AccountInfoCard>
      {/if}
    </section>
  </div>
{/if}

<footer class="mt-6 text-center text-xs text-base-content/60">
  {t(lang, 'settings.version', { version: appVersion })}
</footer>
