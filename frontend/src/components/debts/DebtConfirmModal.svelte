<script lang="ts">
  import { t } from '../../lib/i18n';

  interface Props {
    open: boolean;
    lang: string;
    title: string;
    body: string;
    confirmLabel: string;
    /** Bootstrap button variant for the confirm action, e.g. 'danger'. */
    variant?: 'danger' | 'primary';
    busy: boolean;
    onCancel: () => void;
    onConfirm: () => void;
  }

  let {
    open,
    lang,
    title,
    body,
    confirmLabel,
    variant = 'danger',
    busy,
    onCancel,
    onConfirm,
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

<!-- Mirrors the delete-transaction modal in TransactionForm.svelte. -->
{#if open}
  <div
    class="modal fade show d-block"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    aria-labelledby="debtConfirmModalLabel"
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
    <div class="modal-dialog modal-dialog-centered">
      <div class="modal-content">
        <div class="modal-header">
          <h2 class="modal-title fs-5" id="debtConfirmModalLabel">{title}</h2>
          <button type="button" class="btn-close" aria-label={t(lang, 'tx.close')} disabled={busy} onclick={cancel}></button>
        </div>
        <div class="modal-body">{body}</div>
        <div class="modal-footer">
          <button type="button" class="btn btn-secondary" disabled={busy} onclick={cancel}>
            {t(lang, 'tx.cancel')}
          </button>
          <button type="button" class="btn btn-{variant}" disabled={busy} onclick={onConfirm}>
            {#if busy}
              <span class="spinner-border spinner-border-sm me-1" role="status" aria-hidden="true"></span>
            {/if}
            {confirmLabel}
          </button>
        </div>
      </div>
    </div>
  </div>
  <div class="modal-backdrop fade show"></div>
{/if}
