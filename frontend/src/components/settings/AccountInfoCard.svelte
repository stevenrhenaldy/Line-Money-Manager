<script lang="ts">
  import type { Snippet } from 'svelte';
  import { t } from '../../lib/i18n';
  import { closeLiffWindow, getLiffEnvironment } from '../../lib/liff.svelte';
  import type { AuthUser } from '../../lib/types';
  import EmailAddress from '../email/EmailAddress.svelte';
  import DeleteAccountModal from './DeleteAccountModal.svelte';

  interface Props {
    lang: string;
    user: AuthUser;
    editEmail: boolean;
    onUserUpdated: (user: AuthUser) => void;
    onAccountDeleted: () => void;
    onUnauthorized: () => void;
    /** More cards, shown above the one for deleting the account. */
    children?: Snippet;
  }

  let { lang, user, editEmail, onUserUpdated, onAccountDeleted, onUnauthorized, children }: Props = $props();

  const liffEnv = $derived(getLiffEnvironment());
  let deleteModalOpen = $state(false);
</script>

<div class="flex flex-col gap-4">
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 sm:p-6">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
        <div class="flex items-center gap-2">
          {#if user.picture_url}
            <img
              src={user.picture_url}
              alt={user.display_name}
              width="36"
              height="36"
              class="size-9 rounded-full object-cover"
            />
          {/if}
          <div>
            <div class="font-semibold text-sm">{user.display_name}</div>
            <div class="text-xs text-base-content/60">{user.currency_code} · {user.timezone}</div>
          </div>
        </div>
        <span
          class="badge badge-sm"
          class:badge-success={liffEnv.inClient}
          class:badge-neutral={!liffEnv.inClient}
        >
          {t(lang, liffEnv.inClient ? 'liff.inLineApp' : 'liff.externalBrowser')}
        </span>
      </div>

      <h2 class="text-base font-semibold mb-2">{t(lang, 'liff.envCardTitle')}</h2>
      <dl class="grid grid-cols-12 gap-x-4 text-sm">
        <dt class="col-span-5 text-base-content/60 font-medium">{t(lang, 'liff.osLabel')}</dt>
        <dd class="col-span-7 mb-1 uppercase">{liffEnv.os}</dd>

        {#if liffEnv.lineVersion}
          <dt class="col-span-5 text-base-content/60 font-medium">{t(lang, 'liff.lineVersionLabel')}</dt>
          <dd class="col-span-7 mb-1">{liffEnv.lineVersion}</dd>
        {/if}
      </dl>

      {#if liffEnv.inClient}
        <div class="mt-4">
          <button
            type="button"
            class="btn btn-sm"
            onclick={() => closeLiffWindow()}
          >
            {t(lang, 'liff.closeWindow')}
          </button>
        </div>
      {/if}
    </div>
  </div>

  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 sm:p-6">
      <h2 class="text-base font-semibold mb-1">{t(lang, 'email.cardTitle')}</h2>
      <p class="text-sm text-base-content/60 mb-4">{t(lang, 'email.cardDesc')}</p>
      <EmailAddress {user} startEditing={editEmail} {onUserUpdated} {onUnauthorized} />
    </div>
  </div>

  {@render children?.()}

  <div class="card bg-base-100 shadow-sm border border-error/30">
    <div class="p-4 sm:p-6">
      <h2 class="text-base font-semibold text-error mb-1">{t(lang, 'settings.dangerZoneTitle')}</h2>
      <p class="text-sm text-base-content/60 mb-4">{t(lang, 'settings.dangerZoneDesc')}</p>
      <button
        type="button"
        class="btn btn-sm btn-outline btn-error"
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
