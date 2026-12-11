<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { ApiError, emptyNoteTrash, getNotes } from '../lib/api';
  import { t } from '../lib/i18n';
  import { takeNoteNotice, TRASH_RETENTION_DAYS, uniqueTags } from '../lib/notes';
  import type { AuthUser, Note, NoteView } from '../lib/types';
  import ConfirmModal from './ConfirmModal.svelte';
  import NoteItem from './notes/NoteItem.svelte';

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
  let loading = $state(true);
  let loadingMore = $state(false);
  let loadError = $state('');
  /** Tags offered by the filter; kept while a search or tag filter narrows the list. */
  let tagOptions = $state<string[]>([]);
  let loadSeq = 0;

  let successMessage = $state('');
  let actionError = $state('');
  let confirmEmpty = $state(false);
  let confirmBusy = $state(false);

  const hasFilters = $derived(searchText.trim() !== '' || tag !== '');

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
        <NoteItem {note} view={tab} {lang} timeZone={user.timezone} />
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
  open={confirmEmpty}
  {lang}
  title={t(lang, 'notes.emptyTrashModalTitle')}
  body={t(lang, 'notes.emptyTrashConfirm')}
  confirmLabel={t(lang, 'notes.emptyTrash')}
  busy={confirmBusy}
  onCancel={hideConfirm}
  onConfirm={emptyTrash}
/>
