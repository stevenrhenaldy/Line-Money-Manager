<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from '../lib/i18n';
  import {
    getResolvedTheme,
    onThemeChange,
    toggleTheme,
    type ResolvedTheme,
  } from '../lib/theme';
  import { showLedgerSwitcher } from '../lib/ledgers';
  import type { AuthUser, LedgerItem } from '../lib/types';
  import LedgerSwitcher from './ledgers/LedgerSwitcher.svelte';

  interface Props {
    user: AuthUser;
    currentRoute: 'dashboard' | 'analytics' | 'debts' | 'new' | 'edit' | 'export' | 'invoices' | 'settings' | 'help';
    ledgers: LedgerItem[];
    onSwitchLedger: (ledgerId: number) => Promise<void>;
    onLogout: () => void;
  }

  let { user, currentRoute, ledgers, onSwitchLedger, onLogout }: Props = $props();

  let resolvedTheme = $state<ResolvedTheme>(getResolvedTheme());
  let userMenuOpen = $state(false);
  let mobileMenuOpen = $state(false);
  let userMenuContainer = $state<HTMLDivElement | undefined>(undefined);

  const primaryNavItems = [
    { route: 'dashboard', href: '#/', labelKey: 'nav.dashboard' },
    { route: 'analytics', href: '#/analytics', labelKey: 'nav.analytics' },
    { route: 'debts', href: '#/debts', labelKey: 'nav.debts' },
    { route: 'export', href: '#/export', labelKey: 'nav.export' },
  ] as const;

  const secondaryNavItems = [
    { route: 'invoices', href: '#/invoices', labelKey: 'nav.invoices' },
    { route: 'settings', href: '#/settings', labelKey: 'nav.settings' },
    { route: 'help', href: '#/help', labelKey: 'nav.help' },
  ] as const;

  const isTwdUser = $derived(user.currency_code === 'TWD');
  const desktopNavItems = $derived(
    isTwdUser
      ? [
          { route: 'dashboard', href: '#/', labelKey: 'nav.dashboard' },
          { route: 'analytics', href: '#/analytics', labelKey: 'nav.analytics' },
          { route: 'debts', href: '#/debts', labelKey: 'nav.debts' },
          { route: 'invoices', href: '#/invoices', labelKey: 'nav.invoices' },
          { route: 'export', href: '#/export', labelKey: 'nav.export' },
        ]
      : [...primaryNavItems],
  );
  const mobileNavItems = $derived(
    isTwdUser
      ? [...primaryNavItems, ...secondaryNavItems]
      : [...primaryNavItems, ...secondaryNavItems.filter((item) => item.route !== 'invoices')],
  );

  function closeMenus() {
    userMenuOpen = false;
    mobileMenuOpen = false;
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (event.key === 'Escape') {
      closeMenus();
    }
  }

  function handleWindowClick(event: MouseEvent) {
    if (
      userMenuOpen &&
      userMenuContainer &&
      !userMenuContainer.contains(event.target as Node)
    ) {
      userMenuOpen = false;
    }
  }

  function handleLogoutClick() {
    closeMenus();
    onLogout();
  }

  onMount(() => {
    resolvedTheme = getResolvedTheme();
    return onThemeChange((_mode, resolved) => {
      resolvedTheme = resolved;
    });
  });

  $effect(() => {
    void currentRoute;
    userMenuOpen = false;
    mobileMenuOpen = false;
  });

  const lang = $derived(user.language_code);
  const initial = $derived(
    (user.display_name?.trim().charAt(0) || 'U').toUpperCase(),
  );
  const displayName = $derived(user.display_name || t(lang, 'nav.defaultUser'));
  const themeToggleLabel = $derived(
    t(lang, resolvedTheme === 'dark' ? 'theme.toggleLight' : 'theme.toggleDark'),
  );
</script>

<svelte:window onkeydown={handleWindowKeydown} onclick={handleWindowClick} />

{#snippet userAvatar()}
  {#if user.picture_url}
    <img
      src={user.picture_url}
      alt={user.display_name || t(lang, 'nav.userAvatar')}
      class="rounded-circle avatar-img border"
    />
  {:else}
    <span
      class="rounded-circle bg-primary text-white d-inline-flex align-items-center justify-content-center avatar-img small fw-semibold"
    >
      {initial}
    </span>
  {/if}
{/snippet}

<nav class="navbar navbar-expand-md bg-body border-bottom shadow-sm sticky-top">
  <div class="container navbar-container">
    <a
      class="navbar-brand d-flex align-items-center gap-2 fw-semibold me-md-4"
      href="#/"
      onclick={closeMenus}
    >
      <img
        src="/icon/money_manager_trans_v1.png"
        alt={t(lang, 'app.title')}
        width="28"
        height="28"
        class="rounded"
      />
      <span>{t(lang, 'app.title')}</span>
    </a>

    <ul class="navbar-nav d-none d-md-flex flex-row align-items-center gap-1 me-auto">
      {#each desktopNavItems as item (item.route)}
        <li class="nav-item">
          <a
            class="nav-link nav-pill-link"
            class:active={currentRoute === item.route}
            aria-current={currentRoute === item.route ? 'page' : undefined}
            href={item.href}
            onclick={closeMenus}
          >
            {t(lang, item.labelKey)}
          </a>
        </li>
      {/each}
    </ul>

    <div class="d-flex align-items-center gap-2 ms-auto">
      {#if showLedgerSwitcher(ledgers)}
        <LedgerSwitcher {lang} {ledgers} onSwitch={onSwitchLedger} />
      {/if}

      <button
        id="theme-toggle-btn"
        type="button"
        class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center justify-content-center"
        aria-label={themeToggleLabel}
        title={themeToggleLabel}
        onclick={() => toggleTheme()}
      >
        {#if resolvedTheme === 'dark'}
          <svg
            xmlns="http://www.w3.org/2000/svg"
            width="16"
            height="16"
            fill="currentColor"
            viewBox="0 0 16 16"
            aria-hidden="true"
          >
            <path
              d="M8 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8M8 0a.5.5 0 0 1 .5.5v2a.5.5 0 0 1-1 0v-2A.5.5 0 0 1 8 0m0 13a.5.5 0 0 1 .5.5v2a.5.5 0 0 1-1 0v-2A.5.5 0 0 1 8 13m8-5a.5.5 0 0 1-.5.5h-2a.5.5 0 0 1 0-1h2a.5.5 0 0 1 .5.5M3 8a.5.5 0 0 1-.5.5h-2a.5.5 0 0 1 0-1h2A.5.5 0 0 1 3 8m10.657-5.657a.5.5 0 0 1 0 .707l-1.414 1.415a.5.5 0 1 1-.707-.708l1.414-1.414a.5.5 0 0 1 .707 0m-9.193 9.193a.5.5 0 0 1 0 .707L3.05 13.657a.5.5 0 0 1-.707-.707l1.414-1.414a.5.5 0 0 1 .707 0m9.193 2.121a.5.5 0 0 1-.707 0l-1.414-1.414a.5.5 0 0 1 .707-.707l1.414 1.414a.5.5 0 0 1 0 .707M4.464 4.465a.5.5 0 0 1-.707 0L2.343 3.05a.5.5 0 1 1 .707-.707l1.414 1.414a.5.5 0 0 1 0 .708"
            />
          </svg>
        {:else}
          <svg
            xmlns="http://www.w3.org/2000/svg"
            width="16"
            height="16"
            fill="currentColor"
            viewBox="0 0 16 16"
            aria-hidden="true"
          >
            <path
              d="M6 .278a.77.77 0 0 1 .08.858 7.2 7.2 0 0 0-.878 3.46c0 4.021 3.278 7.277 7.318 7.277q.792-.001 1.533-.16a.79.79 0 0 1 .81.316.73.73 0 0 1-.031.893A8.35 8.35 0 0 1 8.344 16C3.734 16 0 12.286 0 7.71 0 4.266 2.114 1.312 5.124.06A.75.75 0 0 1 6 .278"
            />
          </svg>
        {/if}
      </button>

      <div class="position-relative d-none d-md-block" bind:this={userMenuContainer}>
        <button
          id="user-menu-btn"
          type="button"
          class="btn btn-sm d-inline-flex align-items-center gap-1 rounded-pill border bg-body-tertiary px-2 py-1"
          aria-expanded={userMenuOpen}
          aria-haspopup="menu"
          aria-label={displayName}
          onclick={() => (userMenuOpen = !userMenuOpen)}
        >
          {@render userAvatar()}
          <svg
            xmlns="http://www.w3.org/2000/svg"
            width="12"
            height="12"
            fill="currentColor"
            viewBox="0 0 16 16"
            aria-hidden="true"
            class="text-body-secondary"
          >
            <path
              fill-rule="evenodd"
              d="M1.646 4.646a.5.5 0 0 1 .708 0L8 10.293l5.646-5.647a.5.5 0 0 1 .708.708l-6 6a.5.5 0 0 1-.708 0l-6-6a.5.5 0 0 1 0-.708"
            />
          </svg>
        </button>

        {#if userMenuOpen}
          <div
            class="dropdown-menu dropdown-menu-end show shadow-sm mt-2"
            role="menu"
            style="min-width: 200px; top: 100%; right: 0; left: auto;"
          >
            <div class="dropdown-header fw-semibold text-body text-truncate">
              {displayName}
            </div>
            <hr class="dropdown-divider my-1" />
            <a
              class="dropdown-item"
              class:active={currentRoute === 'settings'}
              href="#/settings"
              role="menuitem"
              onclick={closeMenus}
            >
              {t(lang, 'nav.settings')}
            </a>
            <a
              class="dropdown-item"
              class:active={currentRoute === 'help'}
              href="#/help"
              role="menuitem"
              onclick={closeMenus}
            >
              {t(lang, 'nav.help')}
            </a>
            <hr class="dropdown-divider my-1" />
            <button
              type="button"
              class="dropdown-item text-danger"
              role="menuitem"
              onclick={handleLogoutClick}
            >
              {t(lang, 'nav.logout')}
            </button>
          </div>
        {/if}
      </div>

      <button
        id="mobile-menu-btn"
        type="button"
        class="navbar-toggler d-md-none"
        aria-controls="mobileNavbarMenu"
        aria-expanded={mobileMenuOpen}
        aria-label={t(lang, 'nav.toggle')}
        onclick={() => (mobileMenuOpen = !mobileMenuOpen)}
      >
        <span class="navbar-toggler-icon"></span>
      </button>
    </div>

    {#if mobileMenuOpen}
      <div id="mobileNavbarMenu" class="w-100 d-md-none border-top mt-2 pt-2 pb-1">
        <ul class="navbar-nav gap-1 mb-2">
          {#each mobileNavItems as item (item.route)}
            <li class="nav-item">
              <a
                class="nav-link nav-pill-link"
                class:active={currentRoute === item.route}
                aria-current={currentRoute === item.route ? 'page' : undefined}
                href={item.href}
                onclick={closeMenus}
              >
                {t(lang, item.labelKey)}
              </a>
            </li>
          {/each}
        </ul>

        <div class="d-flex align-items-center justify-content-between gap-2 pt-2 border-top">
          <div class="d-flex align-items-center gap-2 min-w-0">
            {@render userAvatar()}
            <span class="small fw-medium text-truncate" style="max-width: 180px;">
              {displayName}
            </span>
          </div>

          <button
            type="button"
            class="btn btn-outline-danger btn-sm flex-shrink-0"
            onclick={handleLogoutClick}
          >
            {t(lang, 'nav.logout')}
          </button>
        </div>
      </div>
    {/if}
  </div>
</nav>
