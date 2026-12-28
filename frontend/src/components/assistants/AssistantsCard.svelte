<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, getApiTokens, revokeApiToken } from '../../lib/api';
  import { MAX_API_TOKENS, isExpired } from '../../lib/assistants';
  import { formatTimestampDate } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import type { ApiTokenItem, CreatedApiToken } from '../../lib/types';
  import ConnectSteps from './ConnectSteps.svelte';
  import SignInSteps from './SignInSteps.svelte';
  import TokenForm from './TokenForm.svelte';

  interface Props {
    lang: string;
    onUnauthorized: () => void;
  }

  let { lang, onUnauthorized }: Props = $props();

  let tokens = $state<ApiTokenItem[]>([]);
  let loadState = $state<'loading' | 'ready' | 'failed'>('loading');
  /** Holds the only copy of a new token, until the user says it is saved or leaves the page. */
  let created = $state<CreatedApiToken | null>(null);
  let confirmingId = $state<string | null>(null);
  let revokingId = $state<string | null>(null);
  let errorMessage = $state('');

  function handleError(err: unknown, fallback: string): void {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return;
    }
    errorMessage = fallback;
  }

  async function load(): Promise<void> {
    loadState = 'loading';
    errorMessage = '';
    try {
      tokens = await getApiTokens();
      loadState = 'ready';
    } catch (err) {
      loadState = 'failed';
      handleError(err, t(lang, 'assistants.loadError'));
    }
  }

  function handleCreated(token: CreatedApiToken): void {
    const { token: _secret, ...item } = token;
    tokens = [item, ...tokens];
    created = token;
  }

  async function revoke(id: string): Promise<void> {
    revokingId = id;
    errorMessage = '';
    try {
      await revokeApiToken(id);
    } catch (err) {
      // 404 means it was already revoked elsewhere.
      if (!(err instanceof ApiError && err.status === 404)) {
        handleError(err, t(lang, 'assistants.revokeError'));
        return;
      }
    } finally {
      revokingId = null;
      confirmingId = null;
    }
    tokens = tokens.filter((token) => token.id !== id);
    if (created?.id === id) {
      created = null;
    }
  }

  onMount(() => {
    void load();
  });
</script>

<div class="card bg-base-100 shadow-sm" id="ai-assistants">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-1">{t(lang, 'assistants.title')}</h2>
    <p class="text-sm text-base-content/60 mb-4">{t(lang, 'assistants.intro')}</p>

    {#if errorMessage}
      <div class="alert alert-error alert-soft text-sm py-2 mb-4 flex justify-between" role="alert">
        <span>{errorMessage}</span>
        {#if loadState === 'failed'}
          <button type="button" class="btn btn-sm btn-outline btn-error" onclick={load}>{t(lang, 'dashboard.retry')}</button>
        {/if}
      </div>
    {/if}

    {#if loadState === 'loading'}
      <span class="loading loading-spinner loading-sm text-primary" role="status" aria-label={t(lang, 'settings.loading')}></span>
    {:else if loadState === 'ready'}
      {#if created}
        <ConnectSteps {lang} {created} onDone={() => (created = null)} />
      {:else if tokens.length >= MAX_API_TOKENS}
        <p class="text-sm mb-4">{t(lang, 'assistants.limit', { max: MAX_API_TOKENS })}</p>
      {:else}
        <SignInSteps {lang} />
        <details class="mb-6">
          <summary class="text-sm font-medium cursor-pointer">{t(lang, 'connect.useToken')}</summary>
          <p class="text-sm text-base-content/60 mt-1 mb-3">{t(lang, 'connect.useTokenHint')}</p>
          <TokenForm {lang} onCreated={handleCreated} {onUnauthorized} />
        </details>
      {/if}

      <h3 class="text-sm font-semibold mb-1">{t(lang, 'assistants.tokensTitle')}</h3>
      {#each tokens as token (token.id)}
        <div class="py-2 border-b border-base-300 last:border-b-0">
          <div class="flex items-center justify-between gap-2">
            <div class="min-w-0">
              <div class="text-sm font-medium break-words">
                {token.name}
                {#if isExpired(token)}
                  <span class="badge badge-sm badge-soft badge-error">{t(lang, 'assistants.expired')}</span>
                {/if}
              </div>
              <div class="text-xs text-base-content/60">
                {token.last_used_at
                  ? t(lang, 'assistants.lastUsed', { date: formatTimestampDate(token.last_used_at, lang) })
                  : t(lang, 'assistants.neverUsed')}
                · {t(lang, 'assistants.expires', { date: formatTimestampDate(token.expires_at, lang) })}
              </div>
            </div>
            {#if confirmingId !== token.id}
              <button
                type="button"
                class="btn btn-xs btn-ghost text-error shrink-0"
                aria-label={`${t(lang, 'assistants.revoke')}: ${token.name}`}
                onclick={() => (confirmingId = token.id)}
              >
                {t(lang, 'assistants.revoke')}
              </button>
            {/if}
          </div>
          {#if confirmingId === token.id}
            <div class="alert alert-error alert-soft text-sm mt-2 flex flex-wrap items-center justify-between gap-2" role="alert">
              <span>{t(lang, 'assistants.revokeConfirm', { name: token.name })}</span>
              <span class="flex gap-2">
                <button type="button" class="btn btn-sm" disabled={revokingId !== null} onclick={() => (confirmingId = null)}>
                  {t(lang, 'assistants.cancel')}
                </button>
                <button type="button" class="btn btn-sm btn-error" disabled={revokingId !== null} onclick={() => revoke(token.id)}>
                  {t(lang, 'assistants.revoke')}
                </button>
              </span>
            </div>
          {/if}
        </div>
      {:else}
        <p class="text-sm text-base-content/60 py-1">{t(lang, 'assistants.empty')}</p>
      {/each}
    {/if}
  </div>
</div>
