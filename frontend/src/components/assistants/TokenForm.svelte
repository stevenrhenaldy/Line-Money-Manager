<script lang="ts">
  import { ApiError, createApiToken } from '../../lib/api';
  import { DEFAULT_TOKEN_LIFETIME, TOKEN_LIFETIMES, type TokenLifetime } from '../../lib/assistants';
  import { t } from '../../lib/i18n';
  import type { CreatedApiToken } from '../../lib/types';

  interface Props {
    lang: string;
    onCreated: (created: CreatedApiToken) => void;
    onUnauthorized: () => void;
  }

  let { lang, onCreated, onUnauthorized }: Props = $props();

  const warnings = [
    'assistants.warnData',
    'assistants.warnToken',
    'assistants.warnTrust',
    'assistants.warnRevoke',
  ] as const;

  let name = $state('');
  let lifetime = $state<TokenLifetime>(DEFAULT_TOKEN_LIFETIME);
  let understood = $state(false);
  let saving = $state(false);
  let errorMessage = $state('');

  const canCreate = $derived(understood && name.trim() !== '' && !saving);

  async function create(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (!canCreate) {
      return;
    }
    saving = true;
    errorMessage = '';
    try {
      onCreated(await createApiToken(name.trim(), lifetime));
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage = err instanceof Error && err.message ? err.message : t(lang, 'assistants.createError');
    } finally {
      saving = false;
    }
  }
</script>

<div class="rounded-box border border-warning/40 p-4 mb-4">
  <h3 class="text-sm font-semibold mb-2">{t(lang, 'assistants.beforeTitle')}</h3>
  <ul class="list-disc pl-5 text-sm text-base-content/70 flex flex-col gap-1.5">
    {#each warnings as warning (warning)}
      <li>{t(lang, warning)}</li>
    {/each}
  </ul>
  <label class="flex items-start gap-2 mt-3 text-sm cursor-pointer" for="assistant-consent">
    <input id="assistant-consent" type="checkbox" class="checkbox checkbox-sm" bind:checked={understood} />
    <span>{t(lang, 'assistants.consent')}</span>
  </label>
</div>

{#if errorMessage}
  <div class="alert alert-error alert-soft text-sm py-2 mb-4" role="alert">{errorMessage}</div>
{/if}

<form onsubmit={create} class="grid grid-cols-12 gap-2 items-end mb-6">
  <div class="col-span-12 sm:col-span-5">
    <label for="assistant-name" class="block text-sm font-medium mb-1">{t(lang, 'assistants.nameLabel')}</label>
    <input
      id="assistant-name"
      type="text"
      class="input w-full"
      maxlength="50"
      autocomplete="off"
      placeholder={t(lang, 'assistants.namePlaceholder')}
      bind:value={name}
      disabled={saving}
    />
  </div>
  <div class="col-span-6 sm:col-span-3">
    <label for="assistant-lifetime" class="block text-sm font-medium mb-1">{t(lang, 'assistants.lifetimeLabel')}</label>
    <select id="assistant-lifetime" class="select w-full" bind:value={lifetime} disabled={saving}>
      {#each TOKEN_LIFETIMES as days (days)}
        <option value={days}>{t(lang, 'assistants.days', { days })}</option>
      {/each}
    </select>
  </div>
  <div class="col-span-6 sm:col-span-4 grid">
    <button type="submit" class="btn btn-primary whitespace-nowrap" disabled={!canCreate}>
      {t(lang, saving ? 'assistants.creating' : 'assistants.create')}
    </button>
  </div>
</form>
