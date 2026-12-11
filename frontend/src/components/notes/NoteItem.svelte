<script lang="ts">
  import { t } from '../../lib/i18n';
  import {
    daysUntilPurge,
    formatNoteDate,
    isLongNote,
    NOTE_MAX_CHARS,
    noteLength,
    type NoteAction,
    splitNoteTitle,
    validateNoteBody,
  } from '../../lib/notes';
  import type { Note, NoteView } from '../../lib/types';
  import TagInput from '../TagInput.svelte';

  interface Props {
    note: Note;
    view: NoteView;
    lang: string;
    timeZone: string;
    /** True while an action on this note is running. */
    busy: boolean;
    /** Saves the edited text and tags; resolves to an error message, or null on success. */
    onSaveEdit: (body: string, tags: string[]) => Promise<string | null>;
    onAction: (action: NoteAction) => void;
  }

  let { note, view, lang, timeZone, busy, onSaveEdit, onAction }: Props = $props();

  let editing = $state(false);
  let saving = $state(false);
  let editBody = $state('');
  let editTags = $state<string[]>([]);
  let editError = $state('');
  let expanded = $state(false);

  const parts = $derived(splitNoteTitle(note.body));
  const longText = $derived(isLongNote(note.body));
  const created = $derived(formatNoteDate(note.created_at, lang, timeZone));
  const trashLabel = $derived.by(() => {
    if (!note.purge_at) {
      return '';
    }
    const days = daysUntilPurge(note.purge_at, new Date());
    if (days === 0) {
      return t(lang, 'notes.deletesToday');
    }
    return days === 1
      ? t(lang, 'notes.deletesInOne')
      : t(lang, 'notes.deletesInDays', { days });
  });

  function startEdit(): void {
    editBody = note.body;
    editTags = [...note.tags];
    editError = '';
    editing = true;
  }

  function cancelEdit(): void {
    editing = false;
    editError = '';
  }

  async function saveEdit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    const problem = validateNoteBody(editBody);
    if (problem) {
      editError = t(lang, problem === 'empty' ? 'notes.valEmpty' : 'notes.valTooLong', { max: NOTE_MAX_CHARS });
      return;
    }
    saving = true;
    editError = '';
    try {
      const error = await onSaveEdit(editBody.trim(), editTags);
      if (error) {
        editError = error;
      } else {
        editing = false;
      }
    } finally {
      saving = false;
    }
  }
</script>

<article class="card bg-base-100 shadow-sm" aria-labelledby="note-title-{note.id}">
  <div class="p-4">
    {#if editing}
      <form onsubmit={saveEdit} novalidate>
        <label class="block text-sm font-medium mb-1.5" for="note-edit-{note.id}">{t(lang, 'tx.note')}</label>
        <textarea
          id="note-edit-{note.id}"
          class="textarea w-full"
          rows="5"
          disabled={saving}
          bind:value={editBody}
        ></textarea>
        <span class="block text-xs text-base-content/60 text-end mt-1">
          {t(lang, 'notes.charCount', { count: noteLength(editBody.trim()), max: NOTE_MAX_CHARS })}
        </span>

        <div class="mt-3">
          <label class="block text-sm font-medium mb-1.5" for="note-edit-tags-{note.id}">{t(lang, 'tx.tagsLabel')}</label>
          <TagInput
            {lang}
            id="note-edit-tags-{note.id}"
            bind:tags={editTags}
            placeholder={t(lang, 'tx.tagsPlaceholder')}
            hint={t(lang, 'tx.tagsHint')}
            disabled={saving}
          />
        </div>

        {#if editError}
          <div class="alert alert-error alert-soft text-sm py-2 mt-3" role="alert">{editError}</div>
        {/if}

        <div class="flex justify-end gap-2 mt-4">
          <button type="button" class="btn btn-ghost" disabled={saving} onclick={cancelEdit}>
            {t(lang, 'tx.cancel')}
          </button>
          <button type="submit" class="btn btn-primary" disabled={saving}>
            {#if saving}
              <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
            {/if}
            {t(lang, 'notes.saveEdit')}
          </button>
        </div>
      </form>
    {:else}
      <div class="flex items-start justify-between gap-2">
        <h2 id="note-title-{note.id}" class="font-semibold break-words min-w-0">{parts.title}</h2>
        {#if view === 'active' && note.pinned}
          <span class="badge badge-soft badge-warning shrink-0">{t(lang, 'notes.pinned')}</span>
        {/if}
      </div>

      {#if parts.rest}
        <p class="text-sm whitespace-pre-line break-words mt-1 {expanded ? '' : 'line-clamp-4'}">{parts.rest}</p>
        {#if longText}
          <button
            type="button"
            class="btn btn-link btn-xs px-0 no-underline mt-1"
            aria-expanded={expanded}
            onclick={() => (expanded = !expanded)}
          >
            {expanded ? t(lang, 'notes.showLess') : t(lang, 'notes.showMore')}
          </button>
        {/if}
      {/if}

      {#if note.tags.length > 0}
        <div class="flex flex-wrap gap-1 mt-2">
          {#each note.tags as tag (tag)}
            <span class="badge badge-soft badge-primary">#{tag}</span>
          {/each}
        </div>
      {/if}

      <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-base-content/60 mt-2">
        {#if view === 'trash'}
          <span class="font-medium text-error">{trashLabel}</span>
        {:else}
          <span>{created}</span>
        {/if}
      </div>

      <div class="flex flex-wrap gap-1 mt-3 pt-3 border-t border-base-300">
        {#if view === 'active'}
          <button type="button" class="btn btn-ghost btn-sm" disabled={busy} onclick={startEdit}>
            {t(lang, 'notes.edit')}
          </button>
          <button type="button" class="btn btn-ghost btn-sm" disabled={busy} onclick={() => onAction('pin')}>
            {note.pinned ? t(lang, 'notes.unpin') : t(lang, 'notes.pin')}
          </button>
          <button type="button" class="btn btn-ghost btn-sm" disabled={busy} onclick={() => onAction('archive')}>
            {t(lang, 'notes.archive')}
          </button>
          <button type="button" class="btn btn-ghost btn-sm text-error" disabled={busy} onclick={() => onAction('delete')}>
            {t(lang, 'notes.delete')}
          </button>
        {:else if view === 'archived'}
          <button type="button" class="btn btn-ghost btn-sm" disabled={busy} onclick={() => onAction('unarchive')}>
            {t(lang, 'notes.unarchive')}
          </button>
          <button type="button" class="btn btn-ghost btn-sm text-error" disabled={busy} onclick={() => onAction('delete')}>
            {t(lang, 'notes.delete')}
          </button>
        {:else}
          <button type="button" class="btn btn-ghost btn-sm" disabled={busy} onclick={() => onAction('restore')}>
            {t(lang, 'notes.restore')}
          </button>
          <button type="button" class="btn btn-ghost btn-sm text-error" disabled={busy} onclick={() => onAction('deleteForever')}>
            {t(lang, 'notes.deleteForever')}
          </button>
        {/if}
        {#if busy}
          <span class="loading loading-spinner loading-sm text-primary self-center ms-1" role="status">
            <span class="sr-only">{t(lang, 'notes.saving')}</span>
          </span>
        {/if}
      </div>
    {/if}
  </div>
</article>
