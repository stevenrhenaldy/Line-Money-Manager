<!--
  Plus sign for "Add" buttons. A drawn icon instead of a "+" character: Plus Jakarta Sans
  draws "+" small and below the middle of capital letters, so it looked misaligned.
  The default 12px size makes the drawn plus as tall as the button text's capital letters.
  The translate lifts it 0.5px: in the centred flex row the text's capitals sit that much above the
  middle of the button. Decorative only; the button text carries the label.
-->
<script lang="ts">
  let { size = 12 }: { size?: number } = $props();
</script>

<svg
  xmlns="http://www.w3.org/2000/svg"
  width={size}
  height={size}
  viewBox="0 0 16 16"
  fill="none"
  stroke="currentColor"
  stroke-width="2"
  stroke-linecap="round"
  aria-hidden="true"
  class="shrink-0 -translate-y-[0.5px]"
>
  <path d="M8 3v10M3 8h10" />
</svg>
