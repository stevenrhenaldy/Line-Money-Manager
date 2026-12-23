<script lang="ts">
  import type { Snippet } from 'svelte';

  interface Props {
    title: string;
    /** Small label after the title, such as a count. */
    badge?: Snippet;
    /** What sits at the end of the title row, such as a link. */
    action?: Snippet;
    children?: Snippet;
  }

  let { title, badge, action, children }: Props = $props();
</script>

<!--
  Frame shared by the summary cards of the dashboard and Analytics, so they read as one set.
  CollapsibleSummaryCard is the version that opens and closes.
  Titles are text-base font-semibold, and what ends the title row is text-sm.
  Inside: rows and notes are text-sm, labels font-medium, amounts font-semibold, notes
  text-base-content/60, and bars h-2.
-->
<section class="card relative bg-base-100 shadow-sm mb-4 px-4 py-3">
  <div class="flex flex-wrap items-center justify-between gap-2 min-h-6">
    <div class="flex items-center gap-2 min-w-0">
      <h2 class="text-base font-semibold">{title}</h2>
      {@render badge?.()}
    </div>
    {@render action?.()}
  </div>
  {#if children}
    <div class="mt-3">
      {@render children()}
    </div>
  {/if}
</section>
