<script lang="ts">
  import { t } from '../../lib/i18n';
  import { formatNoteDate, splitNoteTitle, trashCountdown } from '../../lib/notes';
  import type { Note, NoteView } from '../../lib/types';

  interface Props {
    note: Note;
    view: NoteView;
    lang: string;
    timeZone: string;
  }

  let { note, view, lang, timeZone }: Props = $props();

  const parts = $derived(splitNoteTitle(note.body));
  const created = $derived(formatNoteDate(note.created_at, lang, timeZone));
  const countdown = $derived(note.purge_at ? trashCountdown(note.purge_at, new Date()) : null);
</script>

<!-- The whole card is one link to the note's page, so it works with the keyboard too. Inside SwipeRow, which draws the card and the ⋯ button. -->
<a
  href="#/notes/{note.id}"
  class="block rounded-box p-4 pointer-fine:pe-12 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
  aria-labelledby="note-title-{note.id}"
>
  <div>
    <div class="flex items-start justify-between gap-2">
      <h2 id="note-title-{note.id}" class="font-semibold break-words min-w-0 line-clamp-2">{parts.title}</h2>
      {#if view === 'active' && note.pinned}
        <span class="badge badge-soft badge-warning shrink-0">{t(lang, 'notes.pinned')}</span>
      {/if}
    </div>

    {#if parts.rest}
      <p class="text-sm whitespace-pre-line break-words mt-1 line-clamp-3">{parts.rest}</p>
    {/if}

    {#if note.tags.length > 0}
      <div class="flex flex-wrap gap-1 mt-2">
        {#each note.tags as tag (tag)}
          <span class="badge badge-soft badge-primary">#{tag}</span>
        {/each}
      </div>
    {/if}

    <div class="text-xs text-base-content/60 mt-2">
      <span>{created}</span>
    </div>
    {#if countdown}
      <p class="text-xs font-medium text-error mt-1">{t(lang, countdown.key, { days: countdown.days })}</p>
    {/if}
  </div>
</a>
