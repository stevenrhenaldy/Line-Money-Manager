<script lang="ts">
  import { untrack, type Snippet } from 'svelte';
  import { fade, slide } from 'svelte/transition';
  import { motionMs } from '../lib/motion';
  import { readPanelOpen, savePanelOpen } from '../lib/panelState';
  import CollapseChevron from './CollapseChevron.svelte';

  interface Props {
    /** Names the card in the page and in storage, so it must be unique. */
    id: string;
    title: string;
    /** The key figure, at the end of the title row. */
    value?: Snippet;
    /** Slides in above `pinned` while the card is open. */
    above?: Snippet;
    /**
     * Always shown, such as the bar. Put what the closed and the open card share here, not in
     * both `summary` and `children`: two copies would slide past each other.
     */
    pinned?: Snippet;
    /** Shown only while the card is closed. */
    summary?: Snippet;
    /** The details, shown only while the card is open. */
    children: Snippet;
  }

  let { id, title, value, above, pinned, summary, children }: Props = $props();

  const storageKey = $derived(`lmm_${id}_open`);
  const panelId = $derived(`${id}-panel`);
  let open = $state(untrack(() => readPanelOpen(storageKey, false)));

  function toggle(): void {
    open = !open;
    savePanelOpen(storageKey, open);
  }
</script>

<!-- Old content fades out in the first half and new content fades in after it, so they never mix. -->
{#snippet fading(content: Snippet, padding: string)}
  <div
    class={padding}
    in:fade={{ duration: motionMs() / 2, delay: motionMs() / 2 }}
    out:fade={{ duration: motionMs() / 2 }}
  >
    {@render content()}
  </div>
{/snippet}

<!--
  The dashboard's version of SummaryCard: starts closed, to keep the page short.
  Closed: title, pinned, summary. Open: title, above, pinned, children.
-->
<section class="card bg-base-100 shadow-sm mb-4 p-2">
  <h2 class="text-base">
    <button
      type="button"
      class="flex w-full items-center justify-between gap-2 rounded-field px-2 py-1 text-start hover:bg-base-200"
      aria-expanded={open}
      aria-controls={open ? panelId : undefined}
      onclick={toggle}
    >
      <span class="truncate font-semibold">{title}</span>
      <span class="flex shrink-0 items-center gap-2 text-sm">
        {@render value?.()}
        <CollapseChevron {open} />
      </span>
    </button>
  </h2>

  {#if open && above}
    <div transition:slide={{ duration: motionMs() }}>
      {@render fading(above, 'px-2 pt-2')}
    </div>
  {/if}
  {#if pinned}
    <div class="px-2 pt-2">
      {@render pinned()}
    </div>
  {/if}
  <!-- Both share one grid cell, so the card grows out of the summary instead of pushing it away. -->
  <div class="grid items-start *:[grid-area:1/1]">
    {#if open}
      <div id={panelId} class="min-w-0" transition:slide={{ duration: motionMs() }}>
        {@render fading(children, 'px-2 pt-2 pb-1')}
      </div>
    {:else if summary}
      <div class="min-w-0">
        {@render fading(summary, 'px-2 pt-2 pb-1')}
      </div>
    {/if}
  </div>
</section>
