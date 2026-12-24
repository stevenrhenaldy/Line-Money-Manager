<!-- The photos of a transaction that is not saved yet. They are sent after it is saved. -->
<script lang="ts">
  import { onDestroy } from 'svelte';
  import { ApiError, addPhoto } from '../../lib/api';
  import { t } from '../../lib/i18n';
  import { MAX_PHOTOS, shrinkPhoto, type PendingPhoto } from '../../lib/photos';
  import ConfirmModal from '../ConfirmModal.svelte';
  import AddPhotoButton from './AddPhotoButton.svelte';
  import PhotoThumb from './PhotoThumb.svelte';

  interface Props {
    lang: string;
    disabled?: boolean;
  }

  let { lang, disabled = false }: Props = $props();

  let photos = $state<PendingPhoto[]>([]);
  let picking = $state(false);
  let receiptsLoading = $state(0);
  let errorMessage = $state('');
  /** Why sending stopped, while the user decides whether to try again. */
  let sendError = $state('');
  let answer = $state.raw<((retry: boolean) => void) | null>(null);

  function add(file: File, receipt: boolean): void {
    errorMessage = '';
    if (photos.length >= MAX_PHOTOS) {
      return;
    }
    photos.push({ file, url: URL.createObjectURL(file), receipt });
  }

  function remove(photo: PendingPhoto): void {
    URL.revokeObjectURL(photo.url);
    photos = photos.filter((other) => other.url !== photo.url);
  }

  /** True while a photo is made ready. Saving has to wait, or the photo would be left out. */
  export function isPreparing(): boolean {
    return picking || receiptsLoading > 0;
  }

  /** Adds the photo of a scanned receipt, in place of the one scanned before. */
  export async function addReceipt(file: File): Promise<void> {
    receiptsLoading += 1;
    const photo = await shrinkPhoto(file);
    receiptsLoading -= 1;
    photos.filter((other) => other.receipt).forEach(remove);
    if (photo !== null) {
      add(photo, true);
    }
  }

  /**
   * Sends the photos to a saved transaction. When one fails, the user can try again or go on
   * without it; the transaction is saved either way.
   */
  export async function send(transactionId: string): Promise<void> {
    while (photos.length > 0) {
      try {
        await addPhoto(transactionId, photos[0].file);
        remove(photos[0]);
        continue;
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          throw err;
        }
        sendError = err instanceof Error ? err.message : '';
      }
      const retry = await new Promise<boolean>((resolve) => (answer = resolve));
      answer = null;
      if (!retry) {
        return;
      }
    }
  }

  onDestroy(() => photos.forEach((photo) => URL.revokeObjectURL(photo.url)));
</script>

<div class="mb-4">
  <div class="flex items-center justify-between gap-2 mb-1.5">
    <span class="text-sm font-medium">
      {t(lang, 'photos.title')}
      <span class="font-normal text-base-content/60">{t(lang, 'export.optional')}</span>
    </span>
    {#if photos.length < MAX_PHOTOS}
      <AddPhotoButton
        {lang}
        {disabled}
        bind:working={picking}
        onPicked={(file) => add(file, false)}
        onError={(message) => (errorMessage = message)}
      />
    {/if}
  </div>
  {#if photos.length > 0}
    <div class="flex flex-wrap gap-4 pt-3">
      {#each photos as photo (photo.url)}
        <PhotoThumb {lang} url={photo.url} {disabled} onRemove={() => remove(photo)} />
      {/each}
    </div>
    {#if photos.some((photo) => photo.receipt)}
      <p class="text-xs text-base-content/60 mt-2">{t(lang, 'photos.receiptHint')}</p>
    {/if}
  {/if}
  {#if errorMessage}
    <p class="text-sm text-error mt-2" role="alert">{errorMessage}</p>
  {/if}
</div>

<ConfirmModal
  open={answer !== null}
  {lang}
  title={t(lang, 'photos.sendFailedTitle')}
  body={t(lang, 'photos.sendFailedBody', { reason: sendError })}
  confirmLabel={t(lang, 'photos.sendAgain')}
  cancelLabel={t(lang, 'photos.sendSkip')}
  variant="primary"
  busy={false}
  onCancel={() => answer?.(false)}
  onConfirm={() => answer?.(true)}
/>
