<script lang="ts">
  import { t } from '../../lib/i18n';

  interface Props {
    lang: string;
  }

  let { lang }: Props = $props();

  /** Text keys of the buttons each list shows, by swipe direction. Keep in step with NotesView and DebtPersonList. */
  const lists: { titleKey: string; right: string[]; left: string[] }[] = [
    { titleKey: 'notes.title', right: ['notes.pin'], left: ['notes.archive', 'notes.delete'] },
    { titleKey: 'notes.tabArchive', right: [], left: ['notes.unarchive', 'notes.delete'] },
    { titleKey: 'notes.tabTrash', right: [], left: ['notes.restore', 'notes.deleteForever'] },
    { titleKey: 'nav.debts', right: ['debts.swipeSettle'], left: ['debts.swipeExpense'] },
    { titleKey: 'debts.filterSettled', right: ['debts.reopen'], left: [] },
  ];

  const ARROW = { right: 'M5 12h14M13 6l6 6-6 6', left: 'M19 12H5M11 6l-6 6 6 6' } as const;
</script>

{#snippet direction(side: 'right' | 'left', actionKeys: string[])}
  {#if actionKeys.length > 0}
    <div class="flex flex-wrap items-center gap-1.5 text-sm">
      <svg class="size-4 shrink-0 text-base-content/50" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={ARROW[side]}/></svg>
      <span class="text-base-content/60 me-1">{t(lang, side === 'right' ? 'help.swipeRight' : 'help.swipeLeft')}</span>
      {#each actionKeys as key (key)}
        <span class="badge badge-ghost">{t(lang, key)}</span>
      {/each}
    </div>
  {/if}
{/snippet}

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-2">{t(lang, 'help.swipeTitle')}</h2>
    <p class="text-sm text-base-content/60 mb-2">{t(lang, 'help.swipeIntro')}</p>
    <div class="flex flex-col mb-3">
      {#each lists as list (list.titleKey)}
        <div class="flex flex-col gap-1.5 py-2.5 border-b border-base-300 last:border-b-0">
          <h3 class="text-sm font-semibold">{t(lang, list.titleKey)}</h3>
          {@render direction('right', list.right)}
          {@render direction('left', list.left)}
        </div>
      {/each}
    </div>
    <p class="text-sm text-base-content/60 mb-0">{t(lang, 'help.swipeOpenHint')}</p>
  </div>
</div>
