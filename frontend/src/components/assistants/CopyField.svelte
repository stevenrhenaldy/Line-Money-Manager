<script lang="ts">
  import { maskToken } from '../../lib/assistants';
  import { t } from '../../lib/i18n';

  /** How long the tick stays before the copy symbol comes back. */
  const COPIED_MS = 2000;

  interface Props {
    id: string;
    lang: string;
    label: string;
    value: string;
    /** Hidden on screen, but part of the copied text. */
    token?: string;
  }

  let { id, lang, label, value, token }: Props = $props();

  let field: HTMLTextAreaElement | undefined = $state();
  let status = $state<'idle' | 'copied' | 'failed'>('idle');

  // Some in-app browsers do not allow copying; people then need the real text to copy by hand.
  const shown = $derived(status === 'failed' || !token ? value : maskToken(value, token));
  const rows = $derived(value.includes('\n') || value.length > 90 ? 5 : 1);

  async function copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(value);
      status = 'copied';
    } catch {
      status = 'failed';
    }
  }

  $effect(() => {
    if (status === 'failed') {
      field?.select();
    }
    if (status === 'copied') {
      const timer = setTimeout(() => (status = 'idle'), COPIED_MS);
      return () => clearTimeout(timer);
    }
  });
</script>

<div class="mt-1.5">
  <div class="relative">
    <textarea
      bind:this={field}
      {id}
      class="textarea w-full min-h-11 field-sizing-content resize-none border-base-300 bg-base-200 py-2.5 pr-12 font-mono text-xs leading-5 wrap-anywhere"
      aria-label={label}
      {rows}
      readonly
      value={shown}
    ></textarea>
    <button
      type="button"
      class={['btn btn-ghost btn-square btn-sm absolute top-1.5 right-1.5', status === 'copied' ? 'text-success' : 'text-base-content/70']}
      aria-label={`${t(lang, 'assistants.copy')}: ${label}`}
      title={t(lang, status === 'copied' ? 'assistants.copied' : 'assistants.copy')}
      onclick={copy}
    >
      <svg class="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        {#if status === 'copied'}
          <path d="M20 6 9 17l-5-5" />
        {:else}
          <rect x="9" y="9" width="12" height="12" rx="2" />
          <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
        {/if}
      </svg>
    </button>
    <span class="sr-only" role="status">{status === 'copied' ? t(lang, 'assistants.copied') : ''}</span>
  </div>
  {#if status === 'failed'}
    <p class="text-xs text-error mt-1" role="alert">{t(lang, 'assistants.copyFailed')}</p>
  {/if}
</div>
