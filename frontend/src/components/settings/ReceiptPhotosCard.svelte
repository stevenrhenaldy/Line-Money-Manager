<script lang="ts">
  import { ApiError, updateReceiptPhotos } from '../../lib/api';
  import { t } from '../../lib/i18n';
  import type { AuthUser } from '../../lib/types';

  interface Props {
    user: AuthUser;
    onUserUpdated: (user: AuthUser) => void;
    onUnauthorized: () => void;
  }

  let { user, onUserUpdated, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);

  let saving = $state(false);
  let errorMessage = $state('');

  async function change(event: Event & { currentTarget: HTMLInputElement }): Promise<void> {
    const input = event.currentTarget;
    saving = true;
    errorMessage = '';
    try {
      onUserUpdated(await updateReceiptPhotos(input.checked));
    } catch (err) {
      input.checked = !input.checked;
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage = err instanceof Error && err.message ? err.message : t(lang, 'settings.saveError');
    } finally {
      saving = false;
    }
  }
</script>

<div class="card bg-base-100 shadow-sm mt-4 p-4 sm:p-6">
  <h2 class="text-base font-semibold mb-3">{t(lang, 'photos.title')}</h2>
  <label class="flex items-center justify-between gap-3 cursor-pointer" for="keep-receipt-photos">
    <span class="text-sm">{t(lang, 'photos.keepReceipts')}</span>
    <input
      id="keep-receipt-photos"
      class="toggle toggle-sm toggle-primary"
      type="checkbox"
      checked={user.keep_receipt_photos}
      disabled={saving}
      onchange={change}
    />
  </label>
  <p class="text-xs text-base-content/60 mt-1.5">{t(lang, 'photos.keepReceiptsHint')}</p>
  {#if errorMessage}
    <div class="alert alert-error alert-soft text-sm mt-3" role="alert">{errorMessage}</div>
  {/if}
</div>
