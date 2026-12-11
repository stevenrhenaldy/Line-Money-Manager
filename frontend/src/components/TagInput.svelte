<script lang="ts">
  import { t } from '../lib/i18n';
  import { appendTag, MAX_TAG_LENGTH, MAX_TAGS } from '../lib/tags';

  interface Props {
    lang: string;
    /** id of the text field, so a <label for> can point at it. */
    id: string;
    tags?: string[];
    placeholder?: string;
    /** Shown under the tags; omit for no hint. */
    hint?: string;
    disabled?: boolean;
  }

  let { lang, id, tags = $bindable([]), placeholder = '', hint, disabled = false }: Props = $props();

  let tagInput = $state('');

  function addTagFromInput(): void {
    tags = appendTag(tags, tagInput);
    tagInput = '';
  }

  function handleTagKeydown(event: KeyboardEvent): void {
    if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault();
      addTagFromInput();
    }
  }

  function removeTag(tag: string): void {
    tags = tags.filter((item) => item !== tag);
  }
</script>

<div>
  <div class="join w-full">
    <label class="input join-item flex-1">
      <span class="opacity-60">#</span>
      <input
        {id}
        type="text"
        class="grow"
        maxlength={MAX_TAG_LENGTH}
        {placeholder}
        {disabled}
        bind:value={tagInput}
        onkeydown={handleTagKeydown}
      />
    </label>
    <button
      type="button"
      class="btn join-item"
      onclick={addTagFromInput}
      disabled={disabled || !tagInput.trim() || tags.length >= MAX_TAGS}
    >
      {t(lang, 'tx.tagsAdd')}
    </button>
  </div>
  {#if tags.length > 0}
    <div class="flex flex-wrap gap-1 mt-2">
      {#each tags as tag (tag)}
        <span class="badge badge-soft badge-primary gap-1">
          #{tag}
          <button
            type="button"
            class="btn btn-ghost btn-xs btn-circle min-h-0 h-5 w-5 p-0"
            aria-label={t(lang, 'tags.removeAria', { tag })}
            {disabled}
            onclick={() => removeTag(tag)}
          >✕</button>
        </span>
      {/each}
    </div>
  {/if}
  {#if hint}
    <span class="block text-xs text-base-content/60 mt-1">{hint}</span>
  {/if}
</div>
