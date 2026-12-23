<script module lang="ts">
  export interface BarSegment {
    key: string;
    label: string;
    /** Share of the bar, 0-100. Anything above 100 fills it. */
    percent: number;
    /** Any CSS color. */
    color: string;
  }
</script>

<script lang="ts">
  let { segments }: { segments: BarSegment[] } = $props();
</script>

<!-- The thin bar of the summary cards, with one or more colored parts. -->
<div class="flex h-2 overflow-hidden rounded-full bg-base-300">
  {#each segments as segment (segment.key)}
    <div
      class="h-full last:rounded-e-full"
      role="progressbar"
      aria-label={segment.label}
      aria-valuenow={Math.round(segment.percent * 10) / 10}
      aria-valuemin={0}
      aria-valuemax={100}
      style="width: {Math.min(100, segment.percent)}%; background-color: {segment.color};"
    ></div>
  {/each}
</div>
