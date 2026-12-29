<script lang="ts">
  import ListSkeleton from './ListSkeleton.svelte';
  import PlusIcon from './PlusIcon.svelte';
  import { onMount, untrack } from 'svelte';
  import { flip } from 'svelte/animate';
  import {
    ApiError,
    archiveNote,
    deleteNote,
    deleteNotePermanently,
    emptyNoteTrash,
    getNotes,
    restoreNote,
    unarchiveNote,
    updateNote,
  } from '../lib/api';
  import { t } from '../lib/i18n';
  import { ICON as SHARED_ICON } from '../lib/icons';
  import { motionMs } from '../lib/motion';
  import { noteViewOf, takeNoteNotice, TRASH_RETENTION_DAYS, uniqueTags } from '../lib/notes';
  import { PageData } from '../lib/pageData';
  import type { AuthUser, Note, NoteListResponse, NoteView } from '../lib/types';
  import type { SwipeAction } from '../lib/swipe';
  import ConfirmModal from './ConfirmModal.svelte';
  import SwipeRow from './SwipeRow.svelte';
  import NoteItem from './notes/NoteItem.svelte';

  /** The first page of each tab, without a search or tag. */
  const noteTabs = new PageData<NoteListResponse>('notes');

  interface Props {
    user: AuthUser;
    /** Tab to show first, from the ?tab= link parameter. */
    initialTab?: NoteView;
    onUnauthorized: () => void;
  }

  let { user, initialTab = 'active', onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);
  const PAGE_SIZE = 30;
  const TABS: { view: NoteView; labelKey: string }[] = [
    { view: 'active', labelKey: 'notes.tabNotes' },
    { view: 'archived', labelKey: 'notes.tabArchive' },
    { view: 'trash', labelKey: 'notes.tabTrash' },
  ];

  let tab = $state<NoteView>(untrack(() => initialTab));
  let searchText = $state('');
  let tag = $state('');

  let notes = $state<Note[]>([]);
  let nextCursor = $state<string | null>(null);
  /** Nothing to show yet, unlike `refreshing`, where the list last seen is on screen. */
  let loading = $state(true);
  let refreshing = $state(false);
  let loadingMore = $state(false);
  let loadError = $state('');
  /** Tags offered by the filter; kept while a search or tag filter narrows the list. */
  let tagOptions = $state<string[]>([]);
  let loadSeq = 0;

  let successMessage = $state('');
  let actionError = $state('');
  let confirmEmpty = $state(false);
  let confirmBusy = $state(false);
  /** The note just moved to Trash from this list, and where it was, so Undo can put it back. */
  let undo = $state<{ note: Note; index: number } | null>(null);
  /** The note waiting for the "Delete forever" confirmation. */
  let pendingForever = $state<Note | null>(null);
  let foreverBusy = $state(false);

  /** 24 by 24 stroke icon paths for the swipe buttons. */
  const ICON = {
    pin: 'M8 3h8l-1.5 6 2.5 3.5h-14L9.5 9zM12 12.5V21',
    archive: 'M3 7h18v4H3zM5 11v9h14v-9M10 15h4',
    unarchive: 'M3 7h18v4H3zM5 11v9h14v-9M12 16v-5M9.5 13.5 12 11l2.5 2.5',
    ...SHARED_ICON,
  } as const;

  const hasFilters = $derived(searchText.trim() !== '' || tag !== '');

  function handleError(err: unknown, fallbackKey: string): string {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return '';
    }
    return err instanceof Error && err.message ? err.message : t(lang, fallbackKey);
  }

  function showNotes(res: NoteListResponse): void {
    notes = res.notes;
    nextCursor = res.next_cursor;
  }

  /** Shows the current tab as it was last seen; false when it is not known. */
  function showLastSeen(): boolean {
    const last = noteTabs.last(user, tab);
    if (!last) {
      return false;
    }
    showNotes(last);
    tagOptions = uniqueTags(last.notes);
    return true;
  }

  /** Loads the first page for the current tab, search and tag. */
  async function loadNotes(): Promise<void> {
    const seq = ++loadSeq;
    const filtered = hasFilters;
    const params = { view: tab, q: searchText.trim(), tag, limit: PAGE_SIZE };
    loading = filtered || !showLastSeen();
    refreshing = true;
    loadError = '';
    try {
      const res = filtered
        ? await getNotes(params)
        : await noteTabs.load(user, params.view, () => getNotes(params));
      if (seq !== loadSeq) {
        return;
      }
      showNotes(res);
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
        refreshing = false;
      }
    }
  }

  async function loadMore(): Promise<void> {
    // A refresh replaces the list, so more notes can only be added after it.
    if (!nextCursor || loadingMore || refreshing) {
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

  // The load below starts a moment later; without this the placeholders would flash first.
  untrack(() => (loading = !showLastSeen()));

  /** Search text of the last scheduled load, to tell typing from other changes. */
  let lastSearchText = '';

  // Reload when the tab, tag or search text changes; only typing waits briefly for a pause.
  $effect(() => {
    void tab;
    void tag;
    const delay = searchText === lastSearchText ? 0 : 250;
    lastSearchText = searchText;
    const timer = setTimeout(() => void loadNotes(), delay);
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
    loading = !showLastSeen();
  }

  // The ?tab= link can change while this page stays mounted (for example from the navbar).
  $effect(() => {
    const next = initialTab;
    untrack(() => selectTab(next));
  });

  onMount(() => {
    // A note page that just saved or deleted a note leaves a message for this list.
    successMessage = takeNoteNotice();
  });

  function clearMessages(): void {
    successMessage = '';
    actionError = '';
    undo = null;
  }

  /** Takes a note out of the list in place; returns where it was, for Undo. */
  function removeNote(id: string): { note: Note; index: number } | null {
    const index = notes.findIndex((n) => n.id === id);
    if (index === -1) {
      return null;
    }
    const note = notes[index];
    notes = notes.filter((n) => n.id !== id);
    return { note, index };
  }

  /** Runs a note action; a failure goes to the page's error alert and returns false. */
  async function attempt(action: () => Promise<unknown>): Promise<boolean> {
    clearMessages();
    try {
      await action();
      return true;
    } catch (err) {
      actionError = handleError(err, 'notes.actionError');
      return false;
    }
  }

  async function togglePinRow(note: Note): Promise<void> {
    const pinned = !note.pinned;
    clearMessages();
    let updated: Note;
    try {
      updated = await updateNote(note.id, { pinned });
    } catch (err) {
      actionError = handleError(err, 'notes.actionError');
      return;
    }
    const rest = notes.filter((n) => n.id !== note.id);
    if (pinned) {
      // A newly pinned note goes to the top of the list.
      notes = [updated, ...rest];
    } else {
      // An unpinned note drops to the top of the unpinned notes.
      const at = rest.findIndex((n) => !n.pinned);
      const next = [...rest];
      next.splice(at === -1 ? rest.length : at, 0, updated);
      notes = next;
    }
    successMessage = t(lang, pinned ? 'notes.pinDone' : 'notes.unpinDone');
  }

  async function archiveRow(note: Note): Promise<void> {
    if (await attempt(() => archiveNote(note.id))) {
      removeNote(note.id);
      successMessage = t(lang, 'notes.archived');
    }
  }

  async function unarchiveRow(note: Note): Promise<void> {
    if (await attempt(() => unarchiveNote(note.id))) {
      removeNote(note.id);
      successMessage = t(lang, 'notes.unarchived');
    }
  }

  /** Moves a note to Trash. It needs no confirmation because Undo is offered. */
  async function trashRow(note: Note): Promise<void> {
    if (await attempt(() => deleteNote(note.id))) {
      undo = removeNote(note.id);
      successMessage = t(lang, 'notes.trashed');
    }
  }

  async function restoreRow(note: Note): Promise<void> {
    if (await attempt(() => restoreNote(note.id))) {
      removeNote(note.id);
      successMessage = t(lang, 'notes.restored');
    }
  }

  /** Puts back the note Undo refers to; it returns to the list it came from if that list is open. */
  async function undoTrash(): Promise<void> {
    const entry = undo;
    if (!entry) {
      return;
    }
    clearMessages();
    let restored: Note;
    try {
      restored = await restoreNote(entry.note.id);
    } catch (err) {
      actionError = handleError(err, 'notes.actionError');
      return;
    }
    if (noteViewOf(restored) === tab && !notes.some((n) => n.id === restored.id)) {
      const next = [...notes];
      next.splice(Math.min(entry.index, next.length), 0, restored);
      notes = next;
    }
    successMessage = t(lang, 'notes.restored');
  }

  async function deleteForever(): Promise<void> {
    const note = pendingForever;
    if (!note) {
      return;
    }
    foreverBusy = true;
    clearMessages();
    try {
      await deleteNotePermanently(note.id);
      removeNote(note.id);
      successMessage = t(lang, 'notes.deleted');
    } catch (err) {
      actionError = handleError(err, 'notes.actionError');
    } finally {
      pendingForever = null;
      foreverBusy = false;
    }
  }

  function trashAction(note: Note): SwipeAction {
    return {
      id: 'delete',
      label: t(lang, 'notes.delete'),
      tone: 'error',
      icon: ICON.trash,
      onSelect: () => void trashRow(note),
    };
  }

  /** Swipe buttons for one row, by tab. The ⋯ menu offers the same actions. */
  function rowActions(note: Note): { left: SwipeAction[]; right: SwipeAction[] } {
    switch (tab) {
      case 'archived':
        return {
          left: [],
          right: [
            {
              id: 'unarchive',
              label: t(lang, 'notes.unarchive'),
              tone: 'neutral',
              icon: ICON.unarchive,
              onSelect: () => void unarchiveRow(note),
            },
            trashAction(note),
          ],
        };
      case 'trash':
        return {
          left: [],
          right: [
            {
              id: 'restore',
              label: t(lang, 'notes.restore'),
              tone: 'primary',
              icon: ICON.restore,
              onSelect: () => void restoreRow(note),
            },
            {
              id: 'deleteForever',
              label: t(lang, 'notes.deleteForever'),
              tone: 'error',
              icon: ICON.trash,
              onSelect: () => (pendingForever = note),
            },
          ],
        };
      default:
        return {
          left: [
            {
              id: 'pin',
              label: t(lang, note.pinned ? 'notes.unpin' : 'notes.pin'),
              tone: 'info',
              icon: ICON.pin,
              onSelect: () => void togglePinRow(note),
            },
          ],
          right: [
            {
              id: 'archive',
              label: t(lang, 'notes.archive'),
              tone: 'neutral',
              icon: ICON.archive,
              onSelect: () => void archiveRow(note),
            },
            trashAction(note),
          ],
        };
    }
  }

  async function emptyTrash(): Promise<void> {
    confirmBusy = true;
    clearMessages();
    try {
      const res = await emptyNoteTrash();
      notes = [];
      nextCursor = null;
      successMessage = t(lang, 'notes.trashEmptied', { count: res.deleted });
      confirmEmpty = false;
    } catch (err) {
      confirmEmpty = false;
      actionError = handleError(err, 'notes.actionError');
    } finally {
      confirmBusy = false;
    }
  }

  function hideConfirm(): void {
    if (!confirmBusy) {
      confirmEmpty = false;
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
  <a href="#/notes/new" class="btn btn-primary btn-sm font-semibold px-3 whitespace-nowrap">
    <PlusIcon />
    {t(lang, 'notes.addBtn')}
  </a>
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
  <div class="alert alert-success alert-soft flex items-center justify-between gap-2 text-sm py-2 mb-4" role="status">
    <span>{successMessage}</span>
    {#if undo}
      <button type="button" class="btn btn-ghost btn-sm" onclick={undoTrash}>{t(lang, 'notes.undo')}</button>
    {/if}
  </div>
{/if}

{#if actionError}
  <div class="alert alert-error alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
    <span class="text-sm">{actionError}</span>
    <button type="button" class="btn btn-ghost btn-sm" onclick={() => (actionError = '')}>
      {t(lang, 'tx.close')}
    </button>
  </div>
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
      disabled={loading || notes.length === 0}
      onclick={() => (confirmEmpty = true)}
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
  <ListSkeleton {lang} variant="cards" />
{:else if notes.length === 0}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 py-12 text-center text-base-content/60 text-sm">{emptyText}</div>
  </div>
{:else}
  <ul class="motion-fade flex flex-col gap-3" aria-label={t(lang, 'notes.title')} data-swipe-list>
    {#each notes as note (note.id)}
      {@const actions = rowActions(note)}
      <!-- Rows glide to their new place when a note is pinned, removed or put back. -->
      <li animate:flip={{ duration: motionMs() }}>
        <SwipeRow leftActions={actions.left} rightActions={actions.right} moreLabel={t(lang, 'notes.moreActions')}>
          <NoteItem {note} view={tab} {lang} timeZone={user.timezone} />
        </SwipeRow>
      </li>
    {/each}
  </ul>

  {#if nextCursor}
    <div class="flex justify-center mt-4">
      <button type="button" class="btn btn-ghost" disabled={loadingMore || refreshing} onclick={loadMore}>
        {#if loadingMore}
          <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
        {/if}
        {t(lang, 'notes.loadMore')}
      </button>
    </div>
  {/if}
{/if}

<ConfirmModal
  open={confirmEmpty}
  {lang}
  title={t(lang, 'notes.emptyTrashModalTitle')}
  body={t(lang, 'notes.emptyTrashConfirm')}
  confirmLabel={t(lang, 'notes.emptyTrash')}
  busy={confirmBusy}
  onCancel={hideConfirm}
  onConfirm={emptyTrash}
/>

<ConfirmModal
  open={pendingForever !== null}
  {lang}
  title={t(lang, 'notes.permanentModalTitle')}
  body={t(lang, 'notes.permanentConfirm')}
  confirmLabel={t(lang, 'notes.deleteForever')}
  busy={foreverBusy}
  onCancel={() => {
    if (!foreverBusy) {
      pendingForever = null;
    }
  }}
  onConfirm={deleteForever}
/>
