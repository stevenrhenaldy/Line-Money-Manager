<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, updateChatMenu, updatePreferences } from '../../lib/api';
  import { rememberReportedTheme } from '../../lib/chatMenu';
  import { t } from '../../lib/i18n';
  import { ledgerLabel } from '../../lib/ledgers';
  import {
    getResolvedTheme,
    getThemeMode,
    onThemeChange,
    setThemeMode,
    type ThemeMode,
  } from '../../lib/theme';
  import type { AuthUser, ChatMenuTheme, SettingsOptions } from '../../lib/types';

  interface Props {
    user: AuthUser;
    options: SettingsOptions;
    onUserUpdated: (user: AuthUser) => void;
    onUnauthorized: () => void;
  }

  let { user, options, onUserUpdated, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);

  let selectedLanguageId = $state<number>(0);
  let selectedCurrencyId = $state<number>(0);
  let selectedTimezone = $state<string>('');
  let selectedTheme = $state<ThemeMode>(getThemeMode());
  let selectedChatMenu = $state<ChatMenuTheme>('auto');
  let savingChatMenu = $state(false);
  let savingPrefs = $state(false);
  let prefsSuccess = $state('');
  let prefsError = $state('');

  const timezoneOptions = $derived.by(() => {
    const list = options.timezones ?? [];
    if (user.timezone && !list.includes(user.timezone)) {
      return [user.timezone, ...list];
    }
    return list;
  });

  $effect(() => {
    const matchedLang = options.languages.find((l) => l.code === user.language_code);
    selectedLanguageId = matchedLang?.id ?? options.languages[0]?.id ?? 0;

    const matchedCurr = options.currencies.find((c) => c.code === user.currency_code);
    selectedCurrencyId = matchedCurr?.id ?? options.currencies[0]?.id ?? 0;

    if (user.timezone && (options.timezones.includes(user.timezone) || options.timezones.length === 0)) {
      selectedTimezone = user.timezone;
    } else {
      selectedTimezone = user.timezone || options.timezones[0] || 'UTC';
    }

    selectedChatMenu = user.chat_menu_theme ?? 'auto';
  });

  onMount(() => {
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

  async function handleChatMenuChange(event: Event): Promise<void> {
    const next = (event.currentTarget as HTMLSelectElement).value as ChatMenuTheme;
    const previous = selectedChatMenu;
    const resolved = getResolvedTheme();
    selectedChatMenu = next;
    prefsSuccess = '';
    prefsError = '';

    savingChatMenu = true;
    try {
      const updatedUser = await updateChatMenu({ preference: next, app_theme: resolved });
      rememberReportedTheme(resolved);
      onUserUpdated(updatedUser);
    } catch (err) {
      selectedChatMenu = previous;
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      prefsError = err instanceof Error ? err.message : t(lang, 'settings.saveError');
    } finally {
      savingChatMenu = false;
    }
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
</script>

<div class="card bg-base-100 shadow-sm">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-4">{t(lang, 'settings.preferencesTitle')}</h2>

    {#if prefsSuccess}
      <div class="alert alert-success alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
        <span>{prefsSuccess}</span>
        <button
          type="button"
          class="btn btn-sm btn-ghost btn-circle"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (prefsSuccess = '')}
        >✕</button>
      </div>
    {/if}

    {#if prefsError}
      <div class="alert alert-error alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
        <span>{prefsError}</span>
        <button
          type="button"
          class="btn btn-sm btn-ghost btn-circle"
          aria-label={t(lang, 'settings.close')}
          onclick={() => (prefsError = '')}
        >✕</button>
      </div>
    {/if}

    <form onsubmit={handleSavePreferences} novalidate>
      <div class="mb-4">
        <label for="settings-language" class="block text-sm font-medium mb-1.5">
          {t(lang, 'settings.languageLabel')}
        </label>
        <select
          id="settings-language"
          class="select w-full"
          bind:value={selectedLanguageId}
          disabled={savingPrefs}
        >
          {#each options.languages as language (language.id)}
            <option value={language.id}>{language.name}</option>
          {/each}
        </select>
      </div>

      <div class="mb-4">
        <label for="settings-currency" class="block text-sm font-medium mb-1.5">
          {t(lang, 'settings.currencyLabel')}
        </label>
        <select
          id="settings-currency"
          class="select w-full"
          bind:value={selectedCurrencyId}
          disabled={savingPrefs}
        >
          {#each options.currencies as currency (currency.id)}
            <option value={currency.id}>
              {currency.code} · {currency.name} · {currency.symbol}
            </option>
          {/each}
        </select>
        <div class="block text-xs text-base-content/60 mt-1">
          {t(lang, 'settings.currencyLedgerHint', { name: ledgerLabel(lang, user.active_ledger_name) })}
        </div>
      </div>

      <div class="mb-4">
        <label for="settings-timezone" class="block text-sm font-medium mb-1.5">
          {t(lang, 'settings.timezoneLabel')}
        </label>
        <select
          id="settings-timezone"
          class="select w-full"
          bind:value={selectedTimezone}
          disabled={savingPrefs}
        >
          {#each timezoneOptions as tz (tz)}
            <option value={tz}>{tz}</option>
          {/each}
        </select>
      </div>

      <div class="mb-4">
        <label for="pref-theme" class="block text-sm font-medium mb-1.5">
          {t(lang, 'theme.label')}
        </label>
        <select
          id="pref-theme"
          class="select w-full"
          value={selectedTheme}
          onchange={handleThemeChange}
        >
          <option value="auto">{t(lang, 'theme.auto')}</option>
          <option value="light">{t(lang, 'theme.light')}</option>
          <option value="dark">{t(lang, 'theme.dark')}</option>
        </select>
      </div>

      <div class="mb-6">
        <label for="pref-chat-menu" class="block text-sm font-medium mb-1.5">
          {t(lang, 'chatMenu.label')}
        </label>
        <select
          id="pref-chat-menu"
          class="select w-full"
          value={selectedChatMenu}
          disabled={savingChatMenu}
          onchange={handleChatMenuChange}
        >
          <option value="auto">{t(lang, 'chatMenu.auto')}</option>
          <option value="light">{t(lang, 'chatMenu.light')}</option>
          <option value="dark">{t(lang, 'chatMenu.dark')}</option>
        </select>
        <p class="text-xs text-base-content/60 mt-1.5">{t(lang, 'chatMenu.hint')}</p>
      </div>

      <div class="grid">
        <button type="submit" class="btn btn-primary" disabled={savingPrefs}>
          {#if savingPrefs}
            <span class="loading loading-spinner loading-sm me-2" role="status" aria-hidden="true"></span>
            {t(lang, 'settings.savingPreferences')}
          {:else}
            {t(lang, 'settings.savePreferences')}
          {/if}
        </button>
      </div>
    </form>
  </div>
</div>
