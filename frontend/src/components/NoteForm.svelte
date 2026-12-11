<script lang="ts">
  import {
    ApiError,
    archiveNote,
    createNote,
    deleteNote,
    deleteNotePermanently,
    getNote,
    restoreNote,
    unarchiveNote,
    updateNote,
  } from '../lib/api';
  import { t } from '../lib/i18n';
  import {
    formatNoteDate,
    NOTE_MAX_CHARS,
    noteLength,
    noteViewOf,
    notesListHash,
    setNoteNotice,
    trashCountdown,
    validateNoteBody,
  } from '../lib/notes';
  import type { AuthUser, Note } from '../lib/types';
  import ConfirmModal from './ConfirmModal.svelte';
  import TagInput from './TagInput.svelte';

  interface Props {
    user: AuthUser;
    /** The note to view or edit; undefined for a new note. */
    noteId?: string;
    onUnauthorized: () => void;
  }

  let { user, noteId, onUnauthorized }: Props = $props();

  const isEdit = $derived(noteId !== undefined);
  const lang = $derived(user.language_code);

  let note = $state<Note | null>(null);
  let body = $state('');
  let tags = $state<string[]>([]);
  let loading = $state(false);
  let notFound = $state(false);
  let saving = $state(false);
  let busy = $state(false);
  let errorMessage = $state('');
  let successMessage = $state('');
  let confirmDelete = $state(false);

  let loadSeq = 0;

  const view = $derived(note ? noteViewOf(note) : 'active');
  const readOnly = $derived(view === 'trash');
  /** Back goes to the tab the note belongs to. */
  const backHash = $derived(isEdit && note ? notesListHash(view) : '#/notes');
  const charCount = $derived(noteLength(body.trim()));
  const countdown = $derived(note?.purge_at ? trashCountdown(note.purge_at, new Date()) : null);
  const createdText = $derived(note ? formatNoteDate(note.created_at, lang, user.timezone) : '');
  const updatedText = $derived(note ? formatNoteDate(note.updated_at, lang, user.timezone) : '');

  function handleError(err: unknown, fallbackKey: string): string {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return '';
    }
    return err instanceof Error && err.message ? err.message : t(lang, fallbackKey);
  }

  function fillForm(item: Note): void {
    note = item;
    body = item.body;
    tags = [...item.tags];
  }

  async function loadNote(id: string): Promise<void> {
    const seq = ++loadSeq;
    loading = true;
    notFound = false;
    errorMessage = '';
    try {
      const item = await getNote(id);
      if (seq === loadSeq) {
        fillForm(item);
      }
    } catch (err) {
      if (seq === loadSeq) {
        if (err instanceof ApiError && err.status === 404) {
          note = null;
          notFound = true;
        } else {
          errorMessage = handleError(err, 'notes.loadError');
        }
      }
    } finally {
      if (seq === loadSeq) {
        loading = false;
      }
    }
  }

  $effect(() => {
    const id = noteId;
    errorMessage = '';
    successMessage = '';
    if (id !== undefined) {
      void loadNote(id);
    } else {
      note = null;
      notFound = false;
      body = '';
      tags = [];
    }
  });

  /** Create a note, or save the text and tags of an existing one, then go back to its list. */
  async function handleSave(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    errorMessage = '';
    successMessage = '';
    const problem = validateNoteBody(body);
    if (problem) {
      errorMessage = t(lang, problem === 'empty' ? 'notes.valEmpty' : 'notes.valTooLong', { max: NOTE_MAX_CHARS });
      return;
    }

    saving = true;
    try {
      if (noteId !== undefined) {
        await updateNote(noteId, { body: body.trim(), tags });
        setNoteNotice(t(lang, 'notes.updated'));
        window.location.hash = backHash;
      } else {
        await createNote({ body: body.trim(), tags });
        setNoteNotice(t(lang, 'notes.saved'));
        window.location.hash = '#/notes';
      }
    } catch (err) {
      errorMessage = handleError(err, 'notes.actionError');
    } finally {
      saving = false;
    }
  }

  /** Runs a pin or archive change and keeps the note on this page. */
  async function runAction(action: () => Promise<Note>, successKey: string): Promise<void> {
    busy = true;
    errorMessage = '';
    successMessage = '';
    try {
      // Only the saved fields change; unsaved text in the form is kept.
      note = await action();
      successMessage = t(lang, successKey);
    } catch (err) {
      errorMessage = handleError(err, 'notes.actionError');
    } finally {
      busy = false;
    }
  }

  function togglePin(): void {
    if (noteId === undefined || !note) {
      return;
    }
    const id = noteId;
    const pinned = !note.pinned;
    void runAction(() => updateNote(id, { pinned }), pinned ? 'notes.pinDone' : 'notes.unpinDone');
  }

  function toggleArchive(): void {
    if (noteId === undefined || !note) {
      return;
    }
    const id = noteId;
    if (note.archived_at) {
      void runAction(() => unarchiveNote(id), 'notes.unarchived');
    } else {
      void runAction(() => archiveNote(id), 'notes.archived');
    }
  }

  /** Moves the note to Trash and returns to the Notes list. */
  async function moveToTrash(): Promise<void> {
    if (noteId === undefined) {
      return;
    }
    busy = true;
    errorMessage = '';
    try {
      await deleteNote(noteId);
      setNoteNotice(t(lang, 'notes.trashed'));
      window.location.hash = '#/notes';
    } catch (err) {
      errorMessage = handleError(err, 'notes.actionError');
    } finally {
      busy = false;
    }
  }

  async function restore(): Promise<void> {
    if (noteId === undefined) {
      return;
    }
    busy = true;
    errorMessage = '';
    try {
      const restored = await restoreNote(noteId);
      setNoteNotice(t(lang, 'notes.restored'));
      window.location.hash = notesListHash(noteViewOf(restored));
    } catch (err) {
      errorMessage = handleError(err, 'notes.actionError');
    } finally {
      busy = false;
    }
  }

  async function deleteForever(): Promise<void> {
    if (noteId === undefined) {
      return;
    }
    busy = true;
    try {
      await deleteNotePermanently(noteId);
      confirmDelete = false;
      setNoteNotice(t(lang, 'notes.deleted'));
      window.location.hash = notesListHash('trash');
    } catch (err) {
      confirmDelete = false;
      errorMessage = handleError(err, 'notes.actionError');
    } finally {
      busy = false;
    }
  }
</script>

<div class="flex items-center justify-between gap-2 mb-4">
  <h1 class="text-lg font-semibold">
    {isEdit ? t(lang, 'notes.editTitle') : t(lang, 'notes.newTitle')}
  </h1>
  <a href={backHash} class="btn btn-ghost btn-sm">{t(lang, 'tx.back')}</a>
</div>

{#if errorMessage}
  <div class="alert alert-error alert-soft mb-4" role="alert">{errorMessage}</div>
{/if}
{#if successMessage}
  <div class="alert alert-success alert-soft text-sm py-2 mb-4 flex items-center justify-between gap-2" role="status">
    <span>{successMessage}</span>
    <button
      type="button"
      class="btn btn-sm btn-ghost btn-circle"
      aria-label={t(lang, 'tx.close')}
      onclick={() => (successMessage = '')}
    >✕</button>
  </div>
{/if}

{#if loading}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 py-12 text-center text-base-content/60 flex items-center justify-center gap-2" role="status">
      <span class="loading loading-spinner loading-sm text-primary"></span>
      <span>{t(lang, 'notes.loading')}</span>
    </div>
  </div>
{:else if notFound}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 py-12 text-center text-base-content/60 text-sm">{t(lang, 'notes.notFound')}</div>
  </div>
{:else if isEdit && !note}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 py-12 text-center">
      <button type="button" class="btn btn-outline btn-sm" onclick={() => noteId && loadNote(noteId)}>
        {t(lang, 'dashboard.retry')}
      </button>
    </div>
  </div>
{:else if readOnly && note}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 sm:p-6">
      <p class="text-sm text-base-content/60 mb-3">{t(lang, 'notes.trashReadOnly')}</p>
      {#if countdown}
        <p class="text-sm font-medium text-error mb-3">{t(lang, countdown.key, { days: countdown.days })}</p>
      {/if}

      <p class="whitespace-pre-wrap break-words">{note.body}</p>

      {#if note.tags.length > 0}
        <div class="flex flex-wrap gap-1 mt-3">
          {#each note.tags as tag (tag)}
            <span class="badge badge-soft badge-primary">#{tag}</span>
          {/each}
        </div>
      {/if}

      <div class="text-xs text-base-content/60 mt-3 flex flex-wrap gap-x-3 gap-y-1">
        <span>{t(lang, 'notes.createdAt', { date: createdText })}</span>
        <span>{t(lang, 'notes.updatedAt', { date: updatedText })}</span>
      </div>

      <div class="flex flex-wrap justify-end gap-2 mt-6 pt-4 border-t border-base-300">
        <button type="button" class="btn btn-primary" disabled={busy} onclick={restore}>
          {t(lang, 'notes.restore')}
        </button>
        <button
          type="button"
          class="btn btn-outline btn-error"
          disabled={busy}
          onclick={() => (confirmDelete = true)}
        >
          {t(lang, 'notes.deleteForever')}
        </button>
      </div>
    </div>
  </div>
{:else}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 sm:p-6">
      <form onsubmit={handleSave} novalidate>
        <div class="mb-4">
          <label for="note-body" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.note')}</label>
          <textarea
            id="note-body"
            class="textarea w-full"
            rows="6"
            placeholder={t(lang, 'notes.bodyPlaceholder')}
            disabled={saving}
            bind:value={body}
          ></textarea>
          <span
            class="block text-xs text-end mt-1 {charCount > NOTE_MAX_CHARS ? 'text-error' : 'text-base-content/60'}"
          >
            {t(lang, 'notes.charCount', { count: charCount, max: NOTE_MAX_CHARS })}
          </span>
        </div>

        <div class="mb-4">
          <label for="note-tags" class="block text-sm font-medium mb-1.5">
            {t(lang, 'tx.tagsLabel')}
            <span class="font-normal text-base-content/60">{t(lang, 'export.optional')}</span>
          </label>
          <TagInput
            {lang}
            id="note-tags"
            bind:tags
            placeholder={t(lang, 'tx.tagsPlaceholder')}
            hint={t(lang, 'tx.tagsHint')}
            disabled={saving}
          />
        </div>

        {#if isEdit && note}
          <div class="text-xs text-base-content/60 mb-4 flex flex-wrap gap-x-3 gap-y-1">
            <span>{t(lang, 'notes.createdAt', { date: createdText })}</span>
            <span>{t(lang, 'notes.updatedAt', { date: updatedText })}</span>
          </div>

          <div class="flex flex-wrap gap-2 mb-6">
            {#if view === 'active'}
              <button type="button" class="btn btn-outline btn-sm" disabled={busy || saving} onclick={togglePin}>
                {note.pinned ? t(lang, 'notes.unpin') : t(lang, 'notes.pin')}
              </button>
            {/if}
            <button type="button" class="btn btn-outline btn-sm" disabled={busy || saving} onclick={toggleArchive}>
              {view === 'archived' ? t(lang, 'notes.unarchive') : t(lang, 'notes.archive')}
            </button>
          </div>
        {/if}

        <div class="flex flex-wrap items-center justify-between gap-2">
          {#if isEdit}
            <button
              type="button"
              class="btn btn-outline btn-error"
              disabled={saving || busy}
              onclick={moveToTrash}
            >
              {t(lang, 'notes.delete')}
            </button>
          {:else}
            <span></span>
          {/if}

          <div class="flex items-center gap-2">
            <a href={backHash} class="btn btn-ghost">{t(lang, 'tx.cancel')}</a>
            <button type="submit" class="btn btn-primary" disabled={saving || busy}>
              {#if saving}
                <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
              {/if}
              {saving ? t(lang, 'notes.saving') : t(lang, 'notes.save')}
            </button>
          </div>
        </div>
      </form>
    </div>
  </div>
{/if}

<ConfirmModal
  open={confirmDelete}
  {lang}
  title={t(lang, 'notes.permanentModalTitle')}
  body={t(lang, 'notes.permanentConfirm')}
  confirmLabel={t(lang, 'notes.deleteForever')}
  {busy}
  onCancel={() => (confirmDelete = false)}
  onConfirm={deleteForever}
/>
