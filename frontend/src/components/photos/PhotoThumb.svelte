<!-- A small preview that opens the photo full screen, with a button to remove it. -->
<script lang="ts">
  import { t } from '../../lib/i18n';
  import PhotoViewer from './PhotoViewer.svelte';

  interface Props {
    lang: string;
    /** Address of the image; null while it loads, '' when it cannot be shown. */
    url: string | null;
    disabled?: boolean;
    onRemove: () => void;
  }

  let { lang, url, disabled = false, onRemove }: Props = $props();

  let viewing = $state(false);
</script>

<div class="relative size-20">
  {#if url === null}
    <div class="skeleton size-full" role="status"><span class="sr-only">{t(lang, 'tx.loading')}</span></div>
  {:else if url === ''}
    <div class="size-full rounded-box border border-base-300 p-1 flex items-center justify-center text-center text-xs text-base-content/60">
      {t(lang, 'photos.unavailable')}
    </div>
  {:else}
    <button
      type="button"
      class="size-full overflow-hidden rounded-box border border-base-300 cursor-pointer"
      aria-label={t(lang, 'photos.open')}
      onclick={() => (viewing = true)}
    >
      <img src={url} alt="" class="size-full object-cover" />
    </button>
  {/if}
  <!-- The button is larger than its circle, so it is easy to tap. -->
  <button
    type="button"
    class="absolute -top-3 -right-3 size-10 flex items-center justify-center cursor-pointer"
    aria-label={t(lang, 'photos.remove')}
    {disabled}
    onclick={onRemove}
  >
    <span class="flex size-6 items-center justify-center rounded-full bg-neutral text-neutral-content text-xs shadow">✕</span>
  </button>
</div>

{#if viewing && url}
  <PhotoViewer {lang} {url} onClose={() => (viewing = false)} />
{/if}
