<script lang="ts">
  import { ApiError, deleteMyAccount } from '../../lib/api';
  import { t } from '../../lib/i18n';

  interface Props {
    open: boolean;
    lang: string;
    onClose: () => void;
    onDeleted: () => void;
    onUnauthorized: () => void;
  }

  let { open, lang, onClose, onDeleted, onUnauthorized }: Props = $props();

  const confirmPhrase = 'DELETE';

  let typedText = $state('');
  let deleting = $state(false);
  let errorMessage = $state('');

  const canConfirm = $derived(typedText.trim() === confirmPhrase && !deleting);

  $effect(() => {
    if (!open) {
      typedText = '';
      errorMessage = '';
    }
  });

  function handleBackdropClick(e: MouseEvent): void {
    if (e.target === e.currentTarget && !deleting) {
      onClose();
    }
  }

  async function handleConfirmDelete(): Promise<void> {
    if (!canConfirm) {
      return;
    }
    deleting = true;
    errorMessage = '';
    try {
      await deleteMyAccount();
      onDeleted();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage =
        err instanceof Error && err.message ? err.message : t(lang, 'settings.deleteModalError');
    } finally {
      deleting = false;
    }
  }
</script>

<svelte:window
  onkeydown={(e) => {
    if (open && e.key === 'Escape' && !deleting) {
      onClose();
    }
  }}
/>

{#if open}
  <div
    class="modal d-block"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    aria-labelledby="delete-account-modal-title"
    style="background: rgba(0, 0, 0, 0.55);"
    onclick={handleBackdropClick}
    onkeydown={(e) => {
      if (e.key === 'Escape' && !deleting) {
        onClose();
      }
    }}
  >
    <div class="modal-dialog modal-dialog-centered">
      <div class="modal-content border-danger border-opacity-50 shadow">
        <div class="modal-header">
          <h2 id="delete-account-modal-title" class="modal-title h6 fw-semibold text-danger">
            {t(lang, 'settings.deleteModalTitle')}
          </h2>
          <button
            type="button"
            class="btn-close"
            aria-label={t(lang, 'tx.cancel')}
            disabled={deleting}
            onclick={onClose}
          ></button>
        </div>

        <div class="modal-body">
          <div class="alert alert-danger small mb-3" role="alert">
            {t(lang, 'settings.deleteModalWarning')}
          </div>

          {#if errorMessage}
            <div class="alert alert-warning small py-2 mb-3" role="alert">
              {errorMessage}
            </div>
          {/if}

          <label for="delete-account-confirm-input" class="form-label small fw-medium">
            {t(lang, 'settings.deleteModalTypePrompt', { phrase: confirmPhrase })}
          </label>
          <input
            id="delete-account-confirm-input"
            type="text"
            class="form-control"
            placeholder={t(lang, 'settings.deleteModalPlaceholder')}
            bind:value={typedText}
            disabled={deleting}
            autocomplete="off"
            spellcheck="false"
          />
        </div>

        <div class="modal-footer">
          <button
            type="button"
            class="btn btn-outline-secondary btn-sm"
            disabled={deleting}
            onclick={onClose}
          >
            {t(lang, 'tx.cancel')}
          </button>
          <button
            type="button"
            class="btn btn-danger btn-sm"
            disabled={!canConfirm}
            onclick={handleConfirmDelete}
          >
            {#if deleting}
              <span class="spinner-border spinner-border-sm me-1" role="status" aria-hidden="true"></span>
              {t(lang, 'settings.deleteModalDeleting')}
            {:else}
              {t(lang, 'settings.deleteModalConfirm')}
            {/if}
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}
