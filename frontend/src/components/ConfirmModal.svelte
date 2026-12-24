<script lang="ts">
  import type { Snippet } from 'svelte';
  import { t } from '../lib/i18n';

  interface Props {
    open: boolean;
    lang: string;
    title: string;
    body: string;
    confirmLabel: string;
    /** "Cancel" when left out. */
    cancelLabel?: string;
    /** Confirm button colour: 'danger' (error) or 'primary'. */
    variant?: 'danger' | 'primary';
    busy: boolean;
    onCancel: () => void;
    onConfirm: () => void;
    /** Shown under the text, such as choices to make before confirming. */
    children?: Snippet;
  }

  let {
    open,
    lang,
    title,
    body,
    confirmLabel,
    cancelLabel,
    variant = 'danger',
    busy,
    onCancel,
    onConfirm,
    children,
  }: Props = $props();

  function cancel(): void {
    if (!busy) {
      onCancel();
    }
  }
</script>

<svelte:window
  onkeydown={(e) => {
    if (open && e.key === 'Escape') {
      cancel();
    }
  }}
/>

<!-- Shared confirm dialog for destructive actions; mirrors the delete-transaction modal in TransactionForm.svelte. -->
{#if open}
  <div
    class="modal modal-open modal-bottom sm:modal-middle"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    aria-labelledby="confirmModalLabel"
    onclick={(e) => {
      if (e.target === e.currentTarget) {
        cancel();
      }
    }}
    onkeydown={(e) => {
      if (e.key === 'Escape') {
        cancel();
      }
    }}
  >
    <div class="modal-box">
      <div class="flex items-center justify-between gap-2 mb-3">
        <h2 class="text-lg font-semibold" id="confirmModalLabel">{title}</h2>
        <button
          type="button"
          class="btn btn-ghost btn-circle text-lg"
          aria-label={t(lang, 'tx.close')}
          disabled={busy}
          onclick={cancel}
        >✕</button>
      </div>
      <div class="py-3 text-sm">{body}</div>
      {@render children?.()}
      <div class="modal-action">
        <button type="button" class="btn btn-ghost" disabled={busy} onclick={cancel}>
          {cancelLabel ?? t(lang, 'tx.cancel')}
        </button>
        <button
          type="button"
          class="btn"
          class:btn-error={variant === 'danger'}
          class:btn-primary={variant === 'primary'}
          disabled={busy}
          onclick={onConfirm}
        >
          {#if busy}
            <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
          {/if}
          {confirmLabel}
        </button>
      </div>
    </div>
  </div>
{/if}
