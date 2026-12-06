<script lang="ts">
  import { onMount } from 'svelte';
  import {
    ApiError,
    createCategory,
    deleteCategory,
    getCategories,
    getSettingsOptions,
    updatePreferences,
  } from '../lib/api';
  import { t, translateCategory } from '../lib/i18n';
  import { closeLiffWindow, getLiffEnvironment } from '../lib/liff';
  import {
    getThemeMode,
    onThemeChange,
    setThemeMode,
    type ThemeMode,
  } from '../lib/theme';
  import {
    TRANSACTION_TYPE_EXPENSE,
    TRANSACTION_TYPE_INCOME,
    type AuthUser,
    type Category,
    type SettingsOptions,
    type TransactionType,
  } from '../lib/types';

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

  // Preferences form state
  let selectedLanguageId = $state<number>(0);
  let selectedCurrencyId = $state<number>(0);
  let selectedTimezone = $state<string>('');
  let selectedTheme = $state<ThemeMode>(getThemeMode());
  let savingPrefs = $state(false);
  let prefsSuccess = $state('');
  let prefsError = $state('');

  const liffEnv = getLiffEnvironment();

  // Custom category form state
  let catType = $state<TransactionType>(TRANSACTION_TYPE_EXPENSE);
  let catName = $state('');
  let catAliasesInput = $state('');
  let addingCategory = $state(false);
  let deletingCategoryId = $state<number | null>(null);
  let catSuccess = $state('');
  let catError = $state('');

  const customCategories = $derived(categories.filter((c) => c.user_id != null));

  const timezoneOptions = $derived.by(() => {
    const list = options?.timezones ?? [];
    if (user.timezone && !list.includes(user.timezone)) {
      return [user.timezone, ...list];
    }
    return list;
  });

  function syncFormFromUserAndOptions(opts: SettingsOptions, currentUser: AuthUser): void {
    const matchedLang = opts.languages.find((l) => l.code === currentUser.language_code);
    selectedLanguageId = matchedLang?.id ?? opts.languages[0]?.id ?? 0;

    const matchedCurr = opts.currencies.find((c) => c.code === currentUser.currency_code);
    selectedCurrencyId = matchedCurr?.id ?? opts.currencies[0]?.id ?? 0;

    if (currentUser.timezone && (opts.timezones.includes(currentUser.timezone) || opts.timezones.length === 0)) {
      selectedTimezone = currentUser.timezone;
    } else {
      selectedTimezone = currentUser.timezone || opts.timezones[0] || 'UTC';
    }
  }

  async function loadSettingsData(): Promise<void> {
    loading = true;
    loadError = '';

    try {
      const [opts, cats] = await Promise.all([getSettingsOptions(), getCategories()]);
      options = opts;
      categories = cats;
      syncFormFromUserAndOptions(opts, user);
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
    selectedTheme = getThemeMode();
    return onThemeChange((mode) => {
      selectedTheme = mode;
    });
  });

  function handleThemeChange(event: Event): void {
    const mode = (event.currentTarget as HTMLSelectElement).value as ThemeMode;
    selectedTheme = mode;
    setThemeMode(mode);
  }

  async function handleSavePreferences(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    prefsSuccess = '';
    prefsError = '';

    savingPrefs = true;
    try {
      const updatedUser = await updatePreferences({
        language_id: Number(selectedLanguageId),
        currency_id: Number(selectedCurrencyId),
        timezone: selectedTimezone,
      });
      onUserUpdated(updatedUser);
      prefsSuccess = t(updatedUser.language_code, 'settings.preferencesSaved');
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      prefsError = err instanceof Error ? err.message : t(lang, 'settings.saveError');
    } finally {
      savingPrefs = false;
    }
  }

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
      categories = [...categories, created];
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
      categories = categories.filter((c) => c.id !== id);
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
    <div class="card card-compact border-0 shadow-sm">
      <div class="card-body p-3 p-sm-4">
        <h2 class="h6 fw-semibold mb-3">{t(lang, 'settings.preferencesTitle')}</h2>

        {#if prefsSuccess}
          <div class="alert alert-success alert-dismissible fade show" role="alert">
            <span>{prefsSuccess}</span>
            <button
              type="button"
              class="btn-close"
              aria-label={t(lang, 'settings.close')}
              onclick={() => (prefsSuccess = '')}
            ></button>
          </div>
        {/if}

        {#if prefsError}
          <div class="alert alert-danger alert-dismissible fade show" role="alert">
            <span>{prefsError}</span>
            <button
              type="button"
              class="btn-close"
              aria-label={t(lang, 'settings.close')}
              onclick={() => (prefsError = '')}
            ></button>
          </div>
        {/if}

        <form onsubmit={handleSavePreferences} novalidate>
          <div class="mb-3">
            <label for="settings-language" class="form-label fw-medium">
              {t(lang, 'settings.languageLabel')}
            </label>
            <select
              id="settings-language"
              class="form-select"
              bind:value={selectedLanguageId}
              disabled={savingPrefs}
            >
              {#each options.languages as language (language.id)}
                <option value={language.id}>{language.name} ({language.code})</option>
              {/each}
            </select>
          </div>

          <div class="mb-3">
            <label for="settings-currency" class="form-label fw-medium">
              {t(lang, 'settings.currencyLabel')}
            </label>
            <select
              id="settings-currency"
              class="form-select"
              bind:value={selectedCurrencyId}
              disabled={savingPrefs}
            >
              {#each options.currencies as currency (currency.id)}
                <option value={currency.id}>
                  {currency.code} — {currency.name} ({currency.symbol})
                </option>
              {/each}
            </select>
          </div>

          <div class="mb-3">
            <label for="settings-timezone" class="form-label fw-medium">
              {t(lang, 'settings.timezoneLabel')}
            </label>
            <select
              id="settings-timezone"
              class="form-select"
              bind:value={selectedTimezone}
              disabled={savingPrefs}
            >
              {#each timezoneOptions as tz (tz)}
                <option value={tz}>{tz}</option>
              {/each}
            </select>
          </div>

          <div class="mb-4">
            <label for="pref-theme" class="form-label fw-medium">
              {t(lang, 'theme.label')}
            </label>
            <select
              id="pref-theme"
              class="form-select"
              value={selectedTheme}
              onchange={handleThemeChange}
            >
              <option value="auto">{t(lang, 'theme.auto')}</option>
              <option value="light">{t(lang, 'theme.light')}</option>
              <option value="dark">{t(lang, 'theme.dark')}</option>
            </select>
          </div>

          <div class="d-grid">
            <button type="submit" class="btn btn-primary" disabled={savingPrefs}>
              {#if savingPrefs}
                <span class="spinner-border spinner-border-sm me-2" role="status" aria-hidden="true"></span>
                {t(lang, 'settings.savingPreferences')}
              {:else}
                {t(lang, 'settings.savePreferences')}
              {/if}
            </button>
          </div>
        </form>
      </div>
    </div>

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

    <div class="card card-compact border-0 shadow-sm">
      <div class="card-body p-3 p-sm-4">
        <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-3">
          <h2 class="h6 fw-semibold mb-0">{t(lang, 'liff.envCardTitle')}</h2>
          <span
            class="badge rounded-pill"
            class:text-bg-success={liffEnv.inClient}
            class:text-bg-secondary={!liffEnv.inClient}
          >
            {t(lang, liffEnv.inClient ? 'liff.inLineApp' : 'liff.externalBrowser')}
          </span>
        </div>

        <dl class="row mb-0 small">
          <dt class="col-5 text-muted fw-medium">{t(lang, 'liff.osLabel')}</dt>
          <dd class="col-7 mb-1 text-uppercase">{liffEnv.os}</dd>

          {#if liffEnv.lineVersion}
            <dt class="col-5 text-muted fw-medium">{t(lang, 'liff.lineVersionLabel')}</dt>
            <dd class="col-7 mb-1">{liffEnv.lineVersion}</dd>
          {/if}
        </dl>

        {#if liffEnv.inClient}
          <div class="mt-3">
            <button
              type="button"
              class="btn btn-outline-secondary btn-sm"
              onclick={() => closeLiffWindow()}
            >
              {t(lang, 'liff.closeWindow')}
            </button>
          </div>
        {/if}
      </div>
    </div>
  </div>
{/if}
