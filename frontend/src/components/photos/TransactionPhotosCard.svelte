<!-- The photos of a saved transaction. Adding and removing takes effect at once, without Save. -->
<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import { ApiError, addPhoto, deletePhoto, getPhotoImage, getPhotos } from '../../lib/api';
  import { t } from '../../lib/i18n';
  import { MAX_PHOTOS } from '../../lib/photos';
  import ConfirmModal from '../ConfirmModal.svelte';
  import AddPhotoButton from './AddPhotoButton.svelte';
  import PhotoThumb from './PhotoThumb.svelte';

  interface Props {
    lang: string;
    transactionId: string;
    onUnauthorized: () => void;
  }

  interface ShownPhoto {
    id: string;
    /** As PhotoThumb takes it. */
    url: string | null;
  }

  let { lang, transactionId, onUnauthorized }: Props = $props();

  /** Null until the list is loaded. */
  let photos = $state<ShownPhoto[] | null>(null);
  let removingId = $state<string | null>(null);
  let busy = $state(false);
  let errorMessage = $state('');

  let destroyed = false;

  function handleError(err: unknown): void {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return;
    }
    errorMessage = err instanceof Error && err.message ? err.message : t(lang, 'photos.error');
  }

  function release(shown: ShownPhoto[] | null): void {
    shown?.forEach((photo) => photo.url && URL.revokeObjectURL(photo.url));
  }

  async function loadImage(photo: ShownPhoto): Promise<void> {
    try {
      const url = URL.createObjectURL(await getPhotoImage(photo.id));
      if (destroyed) {
        URL.revokeObjectURL(url);
        return;
      }
      photo.url = url;
    } catch (err) {
      photo.url = '';
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
      }
    }
  }

  let loadSeq = 0;

  async function load(id: string): Promise<void> {
    const seq = ++loadSeq;
    release(photos);
    photos = null;
    errorMessage = '';
    try {
      const loaded = await getPhotos(id);
      if (seq === loadSeq && !destroyed) {
        photos = loaded.map((photo) => ({ id: photo.id, url: null }));
        photos.forEach((photo) => void loadImage(photo));
      }
    } catch (err) {
      if (seq === loadSeq) {
        handleError(err);
      }
    }
  }

  $effect(() => {
    const id = transactionId;
    untrack(() => void load(id));
  });

  onDestroy(() => {
    destroyed = true;
    release(photos);
  });

  async function add(file: File): Promise<void> {
    busy = true;
    errorMessage = '';
    try {
      const added = await addPhoto(transactionId, file);
      photos?.push({ id: added.id, url: URL.createObjectURL(file) });
    } catch (err) {
      handleError(err);
    } finally {
      busy = false;
    }
  }

  async function remove(): Promise<void> {
    const id = removingId;
    if (id === null) {
      return;
    }
    busy = true;
    errorMessage = '';
    try {
      await deletePhoto(id);
      release(photos?.filter((photo) => photo.id === id) ?? null);
      photos = photos?.filter((photo) => photo.id !== id) ?? null;
    } catch (err) {
      handleError(err);
    } finally {
      busy = false;
      removingId = null;
    }
  }
</script>

<section class="card bg-base-100 shadow-sm p-4 sm:p-6 mt-4">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <div>
      <h2 class="text-sm font-medium">{t(lang, 'photos.title')}</h2>
      {#if photos?.length === 0}
        <p class="text-xs text-base-content/60">{t(lang, 'photos.savedHint', { max: MAX_PHOTOS })}</p>
      {/if}
    </div>
    {#if photos !== null && photos.length < MAX_PHOTOS}
      <AddPhotoButton {lang} disabled={busy} onPicked={add} onError={(message) => (errorMessage = message)} />
    {/if}
  </div>
  {#if photos !== null && photos.length > 0}
    <div class="flex flex-wrap gap-4 pt-4">
      {#each photos as photo (photo.id)}
        <PhotoThumb {lang} url={photo.url} disabled={busy} onRemove={() => (removingId = photo.id)} />
      {/each}
    </div>
  {/if}
  {#if errorMessage}
    <div class="alert alert-error alert-soft text-sm mt-3" role="alert">{errorMessage}</div>
  {/if}
</section>

<ConfirmModal
  open={removingId !== null}
  {lang}
  title={t(lang, 'photos.removeTitle')}
  body={t(lang, 'photos.removeBody')}
  confirmLabel={t(lang, 'tx.delete')}
  {busy}
  onCancel={() => (removingId = null)}
  onConfirm={remove}
/>
