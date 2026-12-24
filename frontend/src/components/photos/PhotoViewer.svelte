<!-- Shows a photo full screen. Tapping it switches between the whole photo and a closer look. -->
<script lang="ts">
  import { fade } from 'svelte/transition';
  import { t } from '../../lib/i18n';
  import { motionMs } from '../../lib/motion';

  interface Props {
    lang: string;
    url: string;
    onClose: () => void;
  }

  let { lang, url, onClose }: Props = $props();

  let zoomed = $state(false);

  /** Keyboard users start on the close button instead of behind the photo. */
  function focus(node: HTMLElement): void {
    node.focus();
  }
</script>

<svelte:window
  onkeydown={(e) => {
    if (e.key === 'Escape') {
      onClose();
    }
  }}
/>

<div
  class="fixed inset-0 z-[1000] bg-black/90 text-white"
  role="dialog"
  aria-modal="true"
  aria-label={t(lang, 'photos.title')}
  transition:fade={{ duration: motionMs() }}
>
  <div class="absolute inset-0 overflow-auto overscroll-contain">
    <button
      type="button"
      class={zoomed ? 'block min-w-full cursor-zoom-out' : 'flex size-full items-center justify-center cursor-zoom-in'}
      aria-label={t(lang, zoomed ? 'photos.zoomOut' : 'photos.zoomIn')}
      onclick={() => (zoomed = !zoomed)}
    >
      <img src={url} alt={t(lang, 'photos.title')} class={zoomed ? 'mx-auto w-[200vw] max-w-none sm:w-auto' : 'max-h-full max-w-full'} />
    </button>
  </div>
  <button
    type="button"
    class="btn btn-circle absolute right-3 border-0 bg-black/60 text-lg text-white"
    style:top="calc(0.75rem + env(safe-area-inset-top))"
    aria-label={t(lang, 'tx.close')}
    use:focus
    onclick={onClose}
  >✕</button>
</div>
