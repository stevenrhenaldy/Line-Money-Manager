<script lang="ts">
  import { ApiError, decideConnect, previewConnect } from '../../lib/api';
  import { parseConnectRequest } from '../../lib/connectRequest';
  import { t } from '../../lib/i18n';
  import { settingsHref } from '../../lib/settingsSections';
  import type { AuthUser, ConnectPreview } from '../../lib/types';

  interface Props {
    user: AuthUser;
    /** What the assistant asks for, as in the address. */
    query: string;
    onUnauthorized: () => void;
  }

  let { user, query, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);
  const request = $derived(parseConnectRequest(query));

  let preview = $state<ConnectPreview | null>(null);
  let errorMessage = $state('');
  let atLimit = $state(false);
  let deciding = $state(false);

  const warnings = ['connect.warnStarted', 'assistants.warnData', 'assistants.warnTrust', 'connect.warnRevoke'] as const;

  function handleError(err: unknown): void {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return;
    }
    atLimit = err instanceof ApiError && err.status === 409;
    const refused = err instanceof ApiError && err.status === 400;
    errorMessage = t(lang, atLimit ? 'connect.limit' : refused ? 'connect.invalid' : 'connect.failed');
  }

  $effect(() => {
    let current = true;
    preview = null;
    errorMessage = '';
    previewConnect(request).then(
      (result) => {
        if (current) preview = result;
      },
      (err: unknown) => {
        if (current) handleError(err);
      },
    );
    return () => {
      current = false;
    };
  });

  async function decide(allow: boolean): Promise<void> {
    deciding = true;
    errorMessage = '';
    try {
      const { redirect_url } = await decideConnect(request, allow);
      window.location.assign(redirect_url);
    } catch (err) {
      deciding = false;
      handleError(err);
    }
  }
</script>

<div class="card bg-base-100 shadow-sm mx-auto max-w-lg">
  <div class="p-4 sm:p-6">
    {#if preview}
      <h1 class="text-lg font-semibold mb-1 wrap-anywhere">{t(lang, 'connect.title', { name: preview.name })}</h1>
      <p class="text-sm text-base-content/70 mb-4">{t(lang, 'connect.intro')}</p>
      {#if preview.local}
        <div class="alert alert-warning alert-soft text-base-content text-sm py-2 mb-4">{t(lang, 'connect.local')}</div>
      {/if}
      <div class="rounded-box border border-warning/40 p-4 mb-4">
        <h2 class="text-sm font-semibold mb-2">{t(lang, 'assistants.beforeTitle')}</h2>
        <ul class="list-disc pl-5 text-sm text-base-content/70 flex flex-col gap-1.5">
          {#each warnings as warning (warning)}
            <li>{t(lang, warning)}</li>
          {/each}
        </ul>
      </div>
    {:else if !errorMessage}
      <div class="py-8 text-center">
        <span class="loading loading-spinner text-primary" role="status" aria-label={t(lang, 'settings.loading')}></span>
      </div>
    {/if}

    {#if errorMessage}
      <div class="alert alert-error alert-soft text-sm py-2 mb-4" role="alert">{errorMessage}</div>
    {/if}

    {#if preview && !atLimit}
      <div class="grid grid-cols-2 gap-2">
        <button type="button" class="btn" disabled={deciding} onclick={() => decide(false)}>{t(lang, 'assistants.cancel')}</button>
        <button type="button" class="btn btn-primary" disabled={deciding} onclick={() => decide(true)}>{t(lang, 'connect.allow')}</button>
      </div>
    {:else if errorMessage}
      <a class="btn w-full" href={settingsHref('account')}>{t(lang, 'assistants.helpLink')}</a>
    {/if}
  </div>
</div>
