<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from '../lib/i18n';
  import {
    getResolvedTheme,
    onThemeChange,
    toggleTheme,
    type ResolvedTheme,
  } from '../lib/theme';
  import type { AuthUser } from '../lib/types';

  interface Props {
    user: AuthUser;
    currentRoute: 'dashboard' | 'new' | 'edit' | 'export' | 'settings' | 'help';
    onLogout: () => void;
  }

  let { user, currentRoute, onLogout }: Props = $props();

  let resolvedTheme = $state<ResolvedTheme>(getResolvedTheme());

  onMount(() => {
    resolvedTheme = getResolvedTheme();
    return onThemeChange((_mode, resolved) => {
      resolvedTheme = resolved;
    });
  });

  const lang = $derived(user.language_code);
  const initial = $derived(
    (user.display_name?.trim().charAt(0) || 'U').toUpperCase(),
  );
  const themeToggleLabel = $derived(
    t(lang, resolvedTheme === 'dark' ? 'theme.toggleLight' : 'theme.toggleDark'),
  );
</script>

<nav class="navbar navbar-expand-md bg-body border-bottom shadow-sm sticky-top">
  <div class="container app-container">
    <a class="navbar-brand d-flex align-items-center gap-2 fw-semibold" href="#/">
      <img
        src="/icon/money_manager_trans_v1.png"
        alt={t(lang, 'app.title')}
        width="28"
        height="28"
        class="rounded"
      />
      <span>{t(lang, 'app.title')}</span>
    </a>

    <div class="d-flex align-items-center gap-2 order-md-last ms-auto ms-md-2">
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

      <button
        class="navbar-toggler"
        type="button"
        data-bs-toggle="collapse"
        data-bs-target="#mainNavbar"
        aria-controls="mainNavbar"
        aria-expanded="false"
        aria-label={t(lang, 'nav.toggle')}
      >
        <span class="navbar-toggler-icon"></span>
      </button>
    </div>

    <div class="collapse navbar-collapse" id="mainNavbar">
      <ul class="navbar-nav me-auto mb-2 mb-md-0">
        <li class="nav-item">
          <a
            class="nav-link"
            class:active={currentRoute === 'dashboard'}
            aria-current={currentRoute === 'dashboard' ? 'page' : undefined}
            href="#/"
          >
            {t(lang, 'nav.dashboard')}
          </a>
        </li>
        <li class="nav-item">
          <a
            class="nav-link"
            class:active={currentRoute === 'export'}
            aria-current={currentRoute === 'export' ? 'page' : undefined}
            href="#/export"
          >
            {t(lang, 'nav.export')}
          </a>
        </li>
        <li class="nav-item">
          <a
            class="nav-link"
            class:active={currentRoute === 'settings'}
            aria-current={currentRoute === 'settings' ? 'page' : undefined}
            href="#/settings"
          >
            {t(lang, 'nav.settings')}
          </a>
        </li>
        <li class="nav-item">
          <a
            class="nav-link"
            class:active={currentRoute === 'help'}
            aria-current={currentRoute === 'help' ? 'page' : undefined}
            href="#/help"
          >
            {t(lang, 'nav.help')}
          </a>
        </li>
      </ul>

      <div class="d-flex align-items-center justify-content-between gap-2 pt-2 pt-md-0 border-top border-md-0">
        <div class="d-flex align-items-center gap-2">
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
          <span class="small fw-medium text-truncate" style="max-width: 150px;">
            {user.display_name || t(lang, 'nav.defaultUser')}
          </span>
        </div>

        <button type="button" class="btn btn-outline-danger btn-sm" onclick={onLogout}>
          {t(lang, 'nav.logout')}
        </button>
      </div>
    </div>
  </div>
</nav>
