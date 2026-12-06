<script lang="ts">
  import { t } from '../lib/i18n';
  import type { AuthUser } from '../lib/types';

  interface Props {
    user: AuthUser;
    currentRoute: 'dashboard' | 'new' | 'edit' | 'export' | 'settings' | 'help';
    onLogout: () => void;
  }

  let { user, currentRoute, onLogout }: Props = $props();

  const lang = $derived(user.language_code);
  const initial = $derived(
    (user.display_name?.trim().charAt(0) || 'U').toUpperCase(),
  );
</script>

<nav class="navbar navbar-expand-md navbar-light bg-white border-bottom shadow-sm sticky-top">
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
