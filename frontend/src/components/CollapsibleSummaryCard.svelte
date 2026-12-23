<script lang="ts">
  import { untrack, type Snippet } from 'svelte';
  import { slide } from 'svelte/transition';
  import { motionMs } from '../lib/motion';
  import { readPanelOpen, savePanelOpen } from '../lib/panelState';
  import CollapseChevron from './CollapseChevron.svelte';

  interface Props {
    /** Names the card in the page and in storage, so it must be unique. */
    id: string;
    title: string;
    /** The key figure, at the end of the title row. */
    value?: Snippet;
    /** Shown under the title only while the card is closed. */
    summary?: Snippet;
    /** The details, shown only while the card is open. */
    children: Snippet;
  }

  let { id, title, value, summary, children }: Props = $props();

  const storageKey = $derived(`lmm_${id}_open`);
  const panelId = $derived(`${id}-panel`);
  let open = $state(untrack(() => readPanelOpen(storageKey, false)));

  function toggle(): void {
    open = !open;
    savePanelOpen(storageKey, open);
  }
</script>

<!-- The dashboard's version of SummaryCard: starts closed, to keep the page short. -->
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

  {#if open}
    <div id={panelId} class="px-2 pt-2 pb-1" transition:slide={{ duration: motionMs() }}>
      {@render children()}
    </div>
  {:else if summary}
    <div class="px-2 pt-2 pb-1" transition:slide={{ duration: motionMs() }}>
      {@render summary()}
    </div>
  {/if}
</section>
