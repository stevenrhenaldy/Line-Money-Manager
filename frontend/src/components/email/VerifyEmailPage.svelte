<script lang="ts">
  // Opened from the link in the email, often in a browser that is not signed in to LINE, so it
  // stands alone. It asks for a tap because mail scanners open links without the person.
  import { ApiError, confirmEmailLink } from '../../lib/api';
  import { detectBrowserLang, t } from '../../lib/i18n';

  interface Props {
    token: string;
  }

  let { token }: Props = $props();

  const lang = detectBrowserLang();
  let status = $state<'ask' | 'busy' | 'done' | 'invalid' | 'error'>('ask');
  const linkBroken = $derived(!token || status === 'invalid');

  async function confirm(): Promise<void> {
    status = 'busy';
    try {
      await confirmEmailLink(token);
      status = 'done';
    } catch (err) {
      status = err instanceof ApiError && err.status === 400 ? 'invalid' : 'error';
    }
  }
</script>

<main class="app-container min-h-screen flex items-center justify-center py-4">
  <div class="card bg-base-100 shadow-sm w-full" style="max-width: 420px;">
    <div class="p-6 text-center">
      <img
        src="/icon/money_manager_trans_v1.png"
        alt=""
        width="56"
        height="56"
        class="mx-auto mb-4"
      />
      <h1 class="text-lg font-semibold mb-2">{t(lang, 'email.linkTitle')}</h1>

      {#if status === 'done'}
        <div class="alert alert-success alert-soft text-start text-sm" role="status">
          {t(lang, 'email.linkDone')}
        </div>
      {:else if linkBroken}
        <div class="alert alert-error alert-soft text-start text-sm" role="alert">
          {t(lang, 'email.linkInvalid')}
        </div>
      {:else}
        <p class="text-sm text-base-content/60 mb-4">{t(lang, 'email.linkAsk')}</p>
        {#if status === 'error'}
          <div class="alert alert-error alert-soft text-start text-sm mb-4" role="alert">
            {t(lang, 'email.unavailable')}
          </div>
        {/if}
        <button type="button" class="btn btn-primary w-full" disabled={status === 'busy'} onclick={confirm}>
          {t(lang, status === 'busy' ? 'email.checking' : 'email.linkConfirm')}
        </button>
      {/if}
    </div>
  </div>
</main>
