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
    class="modal modal-open modal-bottom sm:modal-middle"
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
    <div class="modal-box border border-error/30 shadow">
      <div class="flex items-center justify-between gap-2 mb-3">
        <h2 id="delete-account-modal-title" class="text-lg font-semibold text-error">
          {t(lang, 'settings.deleteModalTitle')}
        </h2>
        <button
          type="button"
          class="btn btn-ghost btn-circle text-lg"
          aria-label={t(lang, 'tx.cancel')}
          disabled={deleting}
          onclick={onClose}
        >✕</button>
      </div>

      <div>
        <div class="alert alert-error alert-soft text-sm mb-4" role="alert">
          {t(lang, 'settings.deleteModalWarning')}
        </div>

        {#if errorMessage}
          <div class="alert alert-warning alert-soft text-sm py-2 mb-4" role="alert">
            {errorMessage}
          </div>
        {/if}

        <label for="delete-account-confirm-input" class="block text-sm font-medium mb-1.5">
          {t(lang, 'settings.deleteModalTypePrompt', { phrase: confirmPhrase })}
        </label>
        <input
          id="delete-account-confirm-input"
          type="text"
          class="input w-full"
          placeholder={t(lang, 'settings.deleteModalPlaceholder')}
          bind:value={typedText}
          disabled={deleting}
          autocomplete="off"
          spellcheck="false"
        />
      </div>

      <div class="modal-action">
        <button
          type="button"
          class="btn"
          disabled={deleting}
          onclick={onClose}
        >
          {t(lang, 'tx.cancel')}
        </button>
        <button
          type="button"
          class="btn btn-error"
          disabled={!canConfirm}
          onclick={handleConfirmDelete}
        >
          {#if deleting}
            <span class="loading loading-spinner loading-xs" role="status" aria-hidden="true"></span>
            {t(lang, 'settings.deleteModalDeleting')}
          {:else}
            {t(lang, 'settings.deleteModalConfirm')}
          {/if}
        </button>
      </div>
    </div>
  </div>
{/if}
