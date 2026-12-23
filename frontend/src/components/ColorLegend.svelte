<script module lang="ts">
  export interface LegendEntry {
    key: string;
    label: string;
    /** Any CSS color. */
    color: string;
  }
</script>

<script lang="ts">
  let { entries }: { entries: LegendEntry[] } = $props();
</script>

<ul class="flex flex-wrap gap-x-3 gap-y-1 text-xs text-base-content/70">
  {#each entries as entry (entry.key)}
    <li class="flex min-w-0 items-center gap-1.5">
      <span class="size-2 shrink-0 rounded-full" style="background-color: {entry.color};"></span>
      <span class="truncate">{entry.label}</span>
    </li>
  {/each}
</ul>
