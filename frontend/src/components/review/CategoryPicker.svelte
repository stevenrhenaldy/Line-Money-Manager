<script lang="ts">
  import { t, translateCategory } from '../../lib/i18n';
  import type { Category } from '../../lib/types';

  interface Props {
    lang: string;
    /** What the category is chosen for: a store or a note. */
    subject: string;
    categories: Category[];
    onPick: (category: Category) => void;
    onKeepAsOther: () => void;
    onClose: () => void;
  }

  let { lang, subject, categories, onPick, onKeepAsOther, onClose }: Props = $props();

  function focusOnOpen(node: HTMLElement): void {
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
  class="modal modal-open modal-bottom sm:modal-middle"
  tabindex="-1"
  role="dialog"
  aria-modal="true"
  aria-labelledby="category-picker-title"
  use:focusOnOpen
  onclick={(e) => {
    if (e.target === e.currentTarget) {
      onClose();
    }
  }}
  onkeydown={() => {}}
>
  <div class="modal-box">
    <div class="flex items-center justify-between gap-2 mb-3">
      <div class="min-w-0">
        <h2 class="text-lg font-semibold" id="category-picker-title">{t(lang, 'review.pickTitle')}</h2>
        <p class="mb-0 text-sm text-base-content/60 truncate">{subject}</p>
      </div>
      <button type="button" class="btn btn-ghost btn-circle text-lg" aria-label={t(lang, 'tx.close')} onclick={onClose}>
        ✕
      </button>
    </div>
    <div class="grid grid-cols-2 gap-2">
      {#each categories as category (category.id)}
        <button type="button" class="btn btn-outline border-base-300" onclick={() => onPick(category)}>
          <span class="truncate">{translateCategory(lang, category.name)}</span>
        </button>
      {/each}
    </div>
    <button type="button" class="btn btn-ghost w-full mt-3" onclick={onKeepAsOther}>
      {t(lang, 'review.keepAsOther')}
    </button>
  </div>
</div>
