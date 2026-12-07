<script lang="ts">
  import { t } from '../../lib/i18n';
  import { closeLiffWindow, getLiffEnvironment } from '../../lib/liff';
  import type { AuthUser } from '../../lib/types';
  import DeleteAccountModal from './DeleteAccountModal.svelte';

  interface Props {
    lang: string;
    user: AuthUser;
    onAccountDeleted: () => void;
    onUnauthorized: () => void;
  }

  let { lang, user, onAccountDeleted, onUnauthorized }: Props = $props();

  const liffEnv = getLiffEnvironment();
  let deleteModalOpen = $state(false);
</script>

<div class="d-flex flex-column gap-3">
  <div class="card card-compact border-0 shadow-sm">
    <div class="card-body p-3 p-sm-4">
      <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-3">
        <div class="d-flex align-items-center gap-2">
          {#if user.picture_url}
            <img
              src={user.picture_url}
              alt={user.display_name}
              width="36"
              height="36"
              class="rounded-circle object-fit-cover"
            />
          {/if}
          <div>
            <div class="fw-semibold small">{user.display_name}</div>
            <div class="text-muted" style="font-size: 0.75rem;">{user.currency_code} · {user.timezone}</div>
          </div>
        </div>
        <span
          class="badge rounded-pill"
          class:text-bg-success={liffEnv.inClient}
          class:text-bg-secondary={!liffEnv.inClient}
        >
          {t(lang, liffEnv.inClient ? 'liff.inLineApp' : 'liff.externalBrowser')}
        </span>
      </div>

      <h2 class="h6 fw-semibold mb-2">{t(lang, 'liff.envCardTitle')}</h2>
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

  <div class="card card-compact border border-danger border-opacity-50 shadow-sm">
    <div class="card-body p-3 p-sm-4">
      <h2 class="h6 fw-semibold text-danger mb-1">{t(lang, 'settings.dangerZoneTitle')}</h2>
      <p class="text-muted small mb-3">{t(lang, 'settings.dangerZoneDesc')}</p>
      <button
        type="button"
        class="btn btn-outline-danger btn-sm"
        onclick={() => (deleteModalOpen = true)}
      >
        {t(lang, 'settings.deleteAccountBtn')}
      </button>
    </div>
  </div>
</div>

<DeleteAccountModal
  open={deleteModalOpen}
  {lang}
  onClose={() => (deleteModalOpen = false)}
  onDeleted={() => {
    deleteModalOpen = false;
    onAccountDeleted();
  }}
  {onUnauthorized}
/>
