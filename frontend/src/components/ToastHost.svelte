<!-- Shows the current message of lib/toast.svelte.ts. Mounted once, outside the page area. -->
<script lang="ts">
  import { fly } from 'svelte/transition';
  import { ApiError } from '../lib/api';
  import { t } from '../lib/i18n';
  import { motionMs } from '../lib/motion';
  import { toasts } from '../lib/toast.svelte';

  interface Props {
    lang: string;
    onUnauthorized: () => void;
  }

  let { lang, onUnauthorized }: Props = $props();

  let busy = $state(false);

  async function runUndo(): Promise<void> {
    const undo = toasts.current?.undo;
    if (!undo || busy) {
      return;
    }
    busy = true;
    toasts.hold();
    try {
      const message = await undo();
      toasts.undoCount += 1;
      toasts.show(message);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        toasts.dismiss();
        onUnauthorized();
      } else {
        toasts.showError(t(lang, 'toast.undoFailed'));
      }
    } finally {
      busy = false;
    }
  }
</script>

{#if toasts.current}
  <!-- Room to scroll the end of the page, such as a Save button, out from under the message. -->
  <div class="h-20" aria-hidden="true"></div>
{/if}

<div
  class="fixed inset-x-4 z-20 mx-auto max-w-lg pointer-events-none"
  style:bottom="calc(1rem + env(safe-area-inset-bottom))"
  aria-live="polite"
>
  {#if toasts.current}
    <div
      class="alert shadow-lg flex items-center justify-between gap-2 py-2.5 pointer-events-auto {toasts.current.tone === 'error'
        ? 'alert-error'
        : 'bg-neutral text-neutral-content border-0'}"
      role="status"
      transition:fly={{ y: 24, duration: motionMs() }}
    >
      <span class="text-sm min-w-0 break-words">{toasts.current.message}</span>
      <span class="flex shrink-0 items-center">
        {#if toasts.current.undo}
          <button
            type="button"
            class="btn btn-sm btn-ghost text-inherit font-semibold hover:bg-transparent hover:underline"
            disabled={busy}
            onclick={runUndo}
          >
            {t(lang, 'notes.undo')}
          </button>
        {/if}
        <button
          type="button"
          class="btn btn-sm btn-ghost btn-circle text-inherit hover:bg-transparent"
          aria-label={t(lang, 'tx.close')}
          onclick={() => toasts.dismiss()}
        >✕</button>
      </span>
    </div>
  {/if}
</div>
