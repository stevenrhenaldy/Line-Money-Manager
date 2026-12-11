<script lang="ts">
  import { ApiError, archiveNote, createNote, deleteNote, deleteNotePermanently, emptyNoteTrash, getNotes, restoreNote, unarchiveNote, updateNote } from '../lib/api';
  import { t } from '../lib/i18n';
  import {
    type NoteAction,
    NOTE_MAX_CHARS,
    noteLength,
    TRASH_RETENTION_DAYS,
    uniqueTags,
    validateNoteBody,
  } from '../lib/notes';
  import type { AuthUser, Note, NoteView } from '../lib/types';
  import ConfirmModal from './ConfirmModal.svelte';
  import NoteItem from './notes/NoteItem.svelte';
  import TagInput from './TagInput.svelte';

  interface Props {
    user: AuthUser;
    onUnauthorized: () => void;
  }

  let { user, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);
  const PAGE_SIZE = 30;
  const TABS: { view: NoteView; labelKey: string }[] = [
    { view: 'active', labelKey: 'notes.tabNotes' },
    { view: 'archived', labelKey: 'notes.tabArchive' },
    { view: 'trash', labelKey: 'notes.tabTrash' },
  ];

  let tab = $state<NoteView>('active');
  let searchText = $state('');
  let tag = $state('');

  let notes = $state<Note[]>([]);
  let nextCursor = $state<string | null>(null);
  let loading = $state(true);
  let loadingMore = $state(false);
  let loadError = $state('');
  /** Tags offered by the filter; kept while a search or tag filter narrows the list. */
  let tagOptions = $state<string[]>([]);
  let loadSeq = 0;

  let composerBody = $state('');
  let composerTags = $state<string[]>([]);
  let composerError = $state('');
  let creating = $state(false);

  let successMessage = $state('');
  let actionError = $state('');
  let busyId = $state<number | null>(null);

  type ConfirmState = { kind: 'permanent'; note: Note } | { kind: 'emptyTrash' };
  let confirm = $state<ConfirmState | null>(null);
  let confirmBusy = $state(false);

  const hasFilters = $derived(searchText.trim() !== '' || tag !== '');
  const charCount = $derived(noteLength(composerBody.trim()));

  function handleError(err: unknown, fallbackKey: string): string {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return '';
    }
    return err instanceof Error && err.message ? err.message : t(lang, fallbackKey);
  }

  /** Loads the first page for the current tab, search and tag. */
  async function loadNotes(): Promise<void> {
    const seq = ++loadSeq;
    const filtered = hasFilters;
    loading = true;
    loadError = '';
    try {
      const res = await getNotes({
        view: tab,
        q: searchText.trim(),
        tag,
        limit: PAGE_SIZE,
      });
      if (seq !== loadSeq) {
        return;
      }
      notes = res.notes;
      nextCursor = res.next_cursor;
      if (!filtered) {
        tagOptions = uniqueTags(res.notes);
      }
    } catch (err) {
      if (seq === loadSeq) {
        loadError = handleError(err, 'notes.loadError');
      }
    } finally {
      if (seq === loadSeq) {
        loading = false;
      }
    }
  }

  async function loadMore(): Promise<void> {
    if (!nextCursor || loadingMore) {
      return;
    }
    const seq = loadSeq;
    const cursor = nextCursor;
    loadingMore = true;
    try {
      const res = await getNotes({
        view: tab,
        q: searchText.trim(),
        tag,
        cursor,
        limit: PAGE_SIZE,
      });
      if (seq !== loadSeq) {
        return;
      }
      notes = [...notes, ...res.notes];
      nextCursor = res.next_cursor;
      if (!hasFilters) {
        tagOptions = uniqueTags(notes);
      }
    } catch (err) {
      if (seq === loadSeq) {
        actionError = handleError(err, 'notes.loadError');
      }
    } finally {
      loadingMore = false;
    }
  }

  // Reload when the tab, tag or search text changes; search waits briefly for typing to pause.
  $effect(() => {
    void tab;
    void tag;
    void searchText;
    const timer = setTimeout(() => void loadNotes(), 250);
    return () => clearTimeout(timer);
  });

  function selectTab(next: NoteView): void {
    if (tab === next) {
      return;
    }
    tab = next;
    searchText = '';
    tag = '';
    successMessage = '';
    actionError = '';
    notes = [];
    nextCursor = null;
    loading = true;
  }

  function clearMessages(): void {
    successMessage = '';
    actionError = '';
  }

  /** Puts an updated note back in place; on Notes, pinned notes stay on top. */
  function replaceNote(updated: Note): void {
    const next = notes.map((n) => (n.id === updated.id ? updated : n));
    notes = tab === 'active'
      ? [...next.filter((n) => n.pinned), ...next.filter((n) => !n.pinned)]
      : next;
  }

  function removeNote(id: number): void {
    notes = notes.filter((n) => n.id !== id);
  }

  async function createFromComposer(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    clearMessages();
    composerError = '';
    const problem = validateNoteBody(composerBody);
    if (problem) {
      composerError = t(lang, problem === 'empty' ? 'notes.valEmpty' : 'notes.valTooLong', { max: NOTE_MAX_CHARS });
      return;
    }
    creating = true;
    try {
      await createNote({ body: composerBody.trim(), tags: composerTags });
      composerBody = '';
      composerTags = [];
      successMessage = t(lang, 'notes.saved');
      await loadNotes();
    } catch (err) {
      composerError = handleError(err, 'notes.actionError');
    } finally {
      creating = false;
    }
  }

  /** Saves edited text and tags; resolves to an error message, or null on success. */
  async function saveEdit(note: Note, body: string, tags: string[]): Promise<string | null> {
    clearMessages();
    busyId = note.id;
    try {
      replaceNote(await updateNote(note.id, { body, tags }));
      successMessage = t(lang, 'notes.updated');
      return null;
    } catch (err) {
      return handleError(err, 'notes.actionError');
    } finally {
      busyId = null;
    }
  }

  async function performAction(note: Note, action: NoteAction): Promise<void> {
    if (action === 'deleteForever') {
      confirm = { kind: 'permanent', note };
      return;
    }
    clearMessages();
    busyId = note.id;
    try {
      switch (action) {
        case 'pin':
          replaceNote(await updateNote(note.id, { pinned: !note.pinned }));
          break;
        case 'archive':
          await archiveNote(note.id);
          removeNote(note.id);
          successMessage = t(lang, 'notes.archived');
          break;
        case 'unarchive':
          await unarchiveNote(note.id);
          removeNote(note.id);
          successMessage = t(lang, 'notes.unarchived');
          break;
        case 'delete':
          await deleteNote(note.id);
          removeNote(note.id);
          successMessage = t(lang, 'notes.trashed');
          break;
        case 'restore':
          await restoreNote(note.id);
          removeNote(note.id);
          successMessage = t(lang, 'notes.restored');
          break;
      }
    } catch (err) {
      actionError = handleError(err, 'notes.actionError');
    } finally {
      busyId = null;
    }
  }

  function hideConfirm(): void {
    if (!confirmBusy) {
      confirm = null;
    }
  }

  async function confirmAction(): Promise<void> {
    if (!confirm) {
      return;
    }
    const current = confirm;
    confirmBusy = true;
    clearMessages();
    try {
      if (current.kind === 'permanent') {
        await deleteNotePermanently(current.note.id);
        removeNote(current.note.id);
        successMessage = t(lang, 'notes.deleted');
      } else {
        const res = await emptyNoteTrash();
        notes = [];
        nextCursor = null;
        successMessage = t(lang, 'notes.trashEmptied', { count: res.deleted });
      }
      confirm = null;
    } catch (err) {
      confirm = null;
      actionError = handleError(err, 'notes.actionError');
    } finally {
      confirmBusy = false;
    }
  }

  const emptyText = $derived.by(() => {
    if (hasFilters) {
      return t(lang, 'notes.noMatches');
    }
    if (tab === 'archived') {
      return t(lang, 'notes.emptyArchive');
    }
    if (tab === 'trash') {
      return t(lang, 'notes.emptyTrashHint', { days: TRASH_RETENTION_DAYS });
    }
    return t(lang, 'notes.emptyActive');
  });
</script>

<div class="flex items-center justify-between gap-2 mb-4">
  <div class="min-w-0">
    <h1 class="text-lg font-semibold">{t(lang, 'notes.title')}</h1>
    <p class="text-sm text-base-content/60">{t(lang, 'notes.subtitle')}</p>
  </div>
</div>

<div role="tablist" aria-label={t(lang, 'notes.tabsAria')} class="tabs tabs-box mb-4">
  {#each TABS as item (item.view)}
    <button
      type="button"
      role="tab"
      id="notes-tab-{item.view}"
      class="tab"
      class:tab-active={tab === item.view}
      aria-selected={tab === item.view}
      onclick={() => selectTab(item.view)}
    >
      {t(lang, item.labelKey)}
    </button>
  {/each}
</div>

{#if successMessage}
  <div class="alert alert-success alert-soft text-sm py-2 mb-4" role="status">{successMessage}</div>
{/if}

{#if actionError}
  <div class="alert alert-error alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
    <span class="text-sm">{actionError}</span>
    <button type="button" class="btn btn-ghost btn-sm" onclick={() => (actionError = '')}>
      {t(lang, 'tx.close')}
    </button>
  </div>
{/if}

{#if tab === 'active'}
  <form class="card bg-base-100 shadow-sm mb-4" onsubmit={createFromComposer} novalidate>
    <div class="p-4 sm:p-6">
      <label for="note-body" class="block text-sm font-medium mb-1.5">{t(lang, 'notes.addLabel')}</label>
      <textarea
        id="note-body"
        class="textarea w-full"
        rows="3"
        placeholder={t(lang, 'notes.addPlaceholder')}
        disabled={creating}
        bind:value={composerBody}
      ></textarea>
      <span class="block text-xs text-base-content/60 text-end mt-1">
        {t(lang, 'notes.charCount', { count: charCount, max: NOTE_MAX_CHARS })}
      </span>

      <div class="mt-3">
        <label for="note-tags" class="block text-sm font-medium mb-1.5">
          {t(lang, 'tx.tagsLabel')}
          <span class="font-normal text-base-content/60">{t(lang, 'export.optional')}</span>
        </label>
        <TagInput
          {lang}
          id="note-tags"
          bind:tags={composerTags}
          placeholder={t(lang, 'tx.tagsPlaceholder')}
          hint={t(lang, 'tx.tagsHint')}
          disabled={creating}
        />
      </div>

      {#if composerError}
        <div class="alert alert-error alert-soft text-sm py-2 mt-3" role="alert">{composerError}</div>
      {/if}

      <div class="flex justify-end mt-4">
        <button type="submit" class="btn btn-primary" disabled={creating}>
          {#if creating}
            <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
          {/if}
          {creating ? t(lang, 'notes.saving') : t(lang, 'notes.addBtn')}
        </button>
      </div>
    </div>
  </form>
{/if}

{#if tab !== 'trash'}
  <div class="flex flex-col sm:flex-row gap-2 mb-4">
    <label class="input w-full sm:flex-1">
      <svg class="size-4 opacity-60" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>
      <input
        type="search"
        class="grow"
        placeholder={t(lang, 'notes.searchPlaceholder')}
        aria-label={t(lang, 'notes.searchAria')}
        bind:value={searchText}
      />
    </label>
    {#if tagOptions.length > 0}
      <select class="select w-full sm:w-48" aria-label={t(lang, 'notes.tagFilterAria')} bind:value={tag}>
        <option value="">{t(lang, 'notes.allTags')}</option>
        {#each tagOptions as option (option)}
          <option value={option}>#{option}</option>
        {/each}
      </select>
    {/if}
  </div>
{:else}
  <div class="flex justify-end mb-3">
    <button
      type="button"
      class="btn btn-outline btn-error btn-sm"
      disabled={loading || notes.length === 0 || busyId !== null}
      onclick={() => (confirm = { kind: 'emptyTrash' })}
    >
      {t(lang, 'notes.emptyTrash')}
    </button>
  </div>
{/if}

{#if loadError}
  <div class="alert alert-error alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
    <span>{loadError}</span>
    <button type="button" class="btn btn-outline btn-error btn-sm" onclick={() => loadNotes()}>
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading && notes.length === 0}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 py-12 text-center text-base-content/60 flex items-center justify-center gap-2" role="status">
      <span class="loading loading-spinner loading-sm text-primary"></span>
      <span>{t(lang, 'dashboard.loading')}</span>
    </div>
  </div>
{:else if notes.length === 0}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 py-12 text-center text-base-content/60 text-sm">{emptyText}</div>
  </div>
{:else}
  <ul class="flex flex-col gap-3" aria-label={t(lang, 'notes.title')}>
    {#each notes as note (note.id)}
      <li>
        <NoteItem
          {note}
          view={tab}
          {lang}
          timeZone={user.timezone}
          busy={busyId === note.id}
          onSaveEdit={(body, tags) => saveEdit(note, body, tags)}
          onAction={(action) => performAction(note, action)}
        />
      </li>
    {/each}
  </ul>

  {#if nextCursor}
    <div class="flex justify-center mt-4">
      <button type="button" class="btn btn-ghost" disabled={loadingMore} onclick={loadMore}>
        {#if loadingMore}
          <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
        {/if}
        {t(lang, 'notes.loadMore')}
      </button>
    </div>
  {/if}
{/if}

<ConfirmModal
  open={confirm !== null}
  {lang}
  title={confirm?.kind === 'emptyTrash' ? t(lang, 'notes.emptyTrashModalTitle') : t(lang, 'notes.permanentModalTitle')}
  body={confirm?.kind === 'emptyTrash' ? t(lang, 'notes.emptyTrashConfirm') : t(lang, 'notes.permanentConfirm')}
  confirmLabel={confirm?.kind === 'emptyTrash' ? t(lang, 'notes.emptyTrash') : t(lang, 'notes.deleteForever')}
  busy={confirmBusy}
  onCancel={hideConfirm}
  onConfirm={confirmAction}
/>
