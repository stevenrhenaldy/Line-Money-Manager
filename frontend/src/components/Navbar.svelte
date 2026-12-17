<script lang="ts">
  import { onMount } from 'svelte';
  import { slide } from 'svelte/transition';
  import { t } from '../lib/i18n';
  import {
    getResolvedTheme,
    onThemeChange,
    toggleTheme,
    type ResolvedTheme,
  } from '../lib/theme';
  import { showLedgerSwitcher } from '../lib/ledgers';
  import { motionMs } from '../lib/motion';
  import type { AuthUser, LedgerItem } from '../lib/types';
  import LedgerSwitcher from './ledgers/LedgerSwitcher.svelte';

  interface Props {
    user: AuthUser;
    currentRoute: 'dashboard' | 'analytics' | 'debts' | 'notes' | 'new' | 'edit' | 'export' | 'invoices' | 'settings' | 'help';
    ledgers: LedgerItem[];
    onSwitchLedger: (ledgerId: string) => Promise<void>;
    onLogout: () => void;
  }

  let { user, currentRoute, ledgers, onSwitchLedger, onLogout }: Props = $props();

  let resolvedTheme = $state<ResolvedTheme>(getResolvedTheme());
  let userMenuOpen = $state(false);
  let mobileMenuOpen = $state(false);
  let userMenuContainer = $state<HTMLDivElement | undefined>(undefined);

  const isTwdUser = $derived(user.currency_code === 'TWD');

  /** Main sections, left to right. Invoices (Taiwan e-invoices) only for TWD ledgers. */
  const primaryNavItems = $derived(
    [
      { route: 'dashboard', href: '#/', labelKey: 'nav.dashboard' },
      { route: 'debts', href: '#/debts', labelKey: 'nav.debts' },
      { route: 'notes', href: '#/notes', labelKey: 'nav.notes' },
      { route: 'analytics', href: '#/analytics', labelKey: 'nav.analytics' },
      { route: 'invoices', href: '#/invoices', labelKey: 'nav.invoices' },
    ].filter((item) => isTwdUser || item.route !== 'invoices'),
  );

  /** Less frequent pages: the avatar menu on desktop, below the main links on phones. */
  const secondaryNavItems = [
    { route: 'export', href: '#/export', labelKey: 'nav.export' },
    { route: 'settings', href: '#/settings', labelKey: 'nav.settings' },
    { route: 'help', href: '#/help', labelKey: 'nav.help' },
  ] as const;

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
      class="size-7 rounded-full object-cover"
    />
  {:else}
    <span
      class="size-7 rounded-full bg-primary text-primary-content inline-flex items-center justify-center text-sm font-semibold"
    >
      {initial}
    </span>
  {/if}
{/snippet}

<nav class="navbar app-navbar bg-base-100 border-b border-base-300 sticky top-0 z-30">
  <div class="w-full max-w-5xl mx-auto px-4 max-[380px]:px-3">
    <!-- Its own row, as tall as the closed bar (4rem less padding), so opening the menu below does not move it. -->
    <div class="flex min-h-12 flex-wrap items-center gap-2">
      <!-- flex-1 lets the title take the leftover width on phones; md:flex-none keeps desktop unchanged. -->
      <a
        class="flex min-w-0 flex-1 items-center gap-2 font-semibold md:me-4 md:flex-none"
        href="#/"
        onclick={closeMenus}
      >
        <img
          src="/icon/money_manager_trans_v1.png"
          alt={t(lang, 'app.title')}
          width="28"
          height="28"
          class="shrink-0 rounded"
        />
        <!-- Optical nudge: the title's box is centred, but at this size Plus Jakarta Sans draws
             the lowercase letters ~2px below the logo and menu links. -->
        <span class="min-w-0 truncate max-md:text-base -translate-y-0.5">{t(lang, 'app.title')}</span>
      </a>

      <ul class="menu menu-horizontal menu-sm gap-1 hidden md:flex me-auto">
        {#each primaryNavItems as item (item.route)}
          <li>
            <a
              class:menu-active={currentRoute === item.route}
              aria-current={currentRoute === item.route ? 'page' : undefined}
              href={item.href}
              onclick={closeMenus}
            >
              {t(lang, item.labelKey)}
            </a>
          </li>
        {/each}
      </ul>

      <div class="flex shrink-0 items-center gap-0.5 sm:gap-1 ms-auto">
        {#if showLedgerSwitcher(ledgers)}
          <LedgerSwitcher {lang} {ledgers} onSwitch={onSwitchLedger} />
        {/if}

        <button
          id="theme-toggle-btn"
          type="button"
          class="btn btn-sm btn-ghost btn-square shrink-0"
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

        <div class="relative hidden md:block" bind:this={userMenuContainer}>
          <button
            id="user-menu-btn"
            type="button"
            class="btn btn-sm btn-ghost gap-1 rounded-full px-1.5"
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
              class="opacity-60"
            >
              <path
                fill-rule="evenodd"
                d="M1.646 4.646a.5.5 0 0 1 .708 0L8 10.293l5.646-5.647a.5.5 0 0 1 .708.708l-6 6a.5.5 0 0 1-.708 0l-6-6a.5.5 0 0 1 0-.708"
              />
            </svg>
          </button>

          {#if userMenuOpen}
            <div
              class="motion-pop absolute end-0 top-full mt-2 z-50 w-52 rounded-box bg-base-100 shadow-lg border border-base-300 p-1"
              role="menu"
            >
              <div class="px-3 py-1.5 text-sm font-semibold truncate">
                {displayName}
              </div>
              <hr class="my-1 border-base-300" />
              {#each secondaryNavItems as item (item.route)}
                <a
                  class="flex w-full items-center rounded-field px-3 py-2 text-sm text-start hover:bg-base-200 {currentRoute === item.route ? 'bg-primary/10 text-primary font-semibold' : ''}"
                  href={item.href}
                  role="menuitem"
                  aria-current={currentRoute === item.route ? 'page' : undefined}
                  onclick={closeMenus}
                >
                  {t(lang, item.labelKey)}
                </a>
              {/each}
              <hr class="my-1 border-base-300" />
              <button
                type="button"
                class="flex w-full items-center rounded-field px-3 py-2 text-sm text-start text-error hover:bg-base-200"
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
          class="btn btn-sm btn-ghost btn-square shrink-0 md:hidden"
          aria-controls="mobileNavbarMenu"
          aria-expanded={mobileMenuOpen}
          aria-label={t(lang, 'nav.toggle')}
          onclick={() => (mobileMenuOpen = !mobileMenuOpen)}
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            width="20"
            height="20"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            aria-hidden="true"
          >
            <path d="M4 6h16M4 12h16M4 18h16" />
          </svg>
        </button>
      </div>
    </div>

    {#if mobileMenuOpen}
      <div
        id="mobileNavbarMenu"
        class="w-full md:hidden border-t border-base-300 pt-2 pb-1"
        transition:slide={{ duration: motionMs(200) }}
      >
        <ul class="menu w-full gap-1">
          {#each primaryNavItems as item (item.route)}
            <li>
              <a
                class:menu-active={currentRoute === item.route}
                aria-current={currentRoute === item.route ? 'page' : undefined}
                href={item.href}
                onclick={closeMenus}
              >
                {t(lang, item.labelKey)}
              </a>
            </li>
          {/each}
        </ul>

        <ul class="menu w-full gap-1 mt-2 pt-2 border-t border-base-300 mb-2">
          {#each secondaryNavItems as item (item.route)}
            <li>
              <a
                class:menu-active={currentRoute === item.route}
                aria-current={currentRoute === item.route ? 'page' : undefined}
                href={item.href}
                onclick={closeMenus}
              >
                {t(lang, item.labelKey)}
              </a>
            </li>
          {/each}
        </ul>

        <div class="flex items-center justify-between gap-2 pt-2 border-t border-base-300">
          <div class="flex items-center gap-2 min-w-0">
            {@render userAvatar()}
            <span class="text-sm font-medium truncate max-w-[180px]">
              {displayName}
            </span>
          </div>

          <button
            type="button"
            class="btn btn-sm btn-outline btn-error shrink-0"
            onclick={handleLogoutClick}
          >
            {t(lang, 'nav.logout')}
          </button>
        </div>
      </div>
    {/if}
  </div>
</nav>
