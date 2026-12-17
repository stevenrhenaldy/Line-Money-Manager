<script lang="ts">
  import { formatMonthShort, formatMonthYear, todayISO } from '../lib/format';
  import { t } from '../lib/i18n';

  interface Props {
    lang: string;
    /** The user's timezone, for "This month". */
    timezone: string;
    year: number;
    month: number;
  }

  let { lang, timezone, year = $bindable(), month = $bindable() }: Props = $props();

  const MONTHS = Array.from({ length: 12 }, (_, i) => i + 1);

  let open = $state(false);
  // The year shown in the picker; it changes without changing the selected month.
  let pickerYear = $state(0);
  let root = $state<HTMLDivElement | null>(null);
  let labelButton = $state<HTMLButtonElement | null>(null);

  const label = $derived(formatMonthYear(year, month, lang));

  function step(delta: number): void {
    const index = year * 12 + (month - 1) + delta;
    year = Math.floor(index / 12);
    month = (index % 12) + 1;
  }

  function toggle(): void {
    pickerYear = year;
    open = !open;
  }

  function close(focusLabel = false): void {
    open = false;
    if (focusLabel) {
      labelButton?.focus();
    }
  }

  function pick(y: number, m: number): void {
    year = y;
    month = m;
    close(true);
  }

  function pickThisMonth(): void {
    const [y, m] = todayISO(timezone).split('-').map(Number);
    const now = new Date();
    pick(y || now.getFullYear(), m || now.getMonth() + 1);
  }

  $effect(() => {
    if (!open) {
      return;
    }
    const onPointerDown = (event: PointerEvent) => {
      if (root && !root.contains(event.target as Node)) {
        close();
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        close(true);
      }
    };
    document.addEventListener('pointerdown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('pointerdown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  });
</script>

<div class="relative" bind:this={root}>
  <div class="join" role="group" aria-label={t(lang, 'dashboard.monthNav')}>
    <button
      type="button"
      class="btn btn-sm btn-square join-item"
      aria-label={t(lang, 'dashboard.prevMonth')}
      onclick={() => step(-1)}
    >
      &lt;
    </button>
    <button
      bind:this={labelButton}
      type="button"
      class="btn btn-sm join-item font-semibold px-3 text-nowrap"
      aria-haspopup="dialog"
      aria-expanded={open}
      title={t(lang, 'dashboard.pickMonth')}
      onclick={toggle}
    >
      {label}
    </button>
    <button
      type="button"
      class="btn btn-sm btn-square join-item"
      aria-label={t(lang, 'dashboard.nextMonth')}
      onclick={() => step(1)}
    >
      &gt;
    </button>
  </div>

  {#if open}
    <div
      class="motion-pop absolute start-0 top-full mt-1 z-50 w-60 bg-base-100 rounded-box shadow-lg border border-base-300 p-2"
      role="dialog"
      aria-label={t(lang, 'dashboard.pickMonth')}
    >
      <div class="flex items-center justify-between mb-2">
        <button
          type="button"
          class="btn btn-sm btn-ghost btn-square"
          aria-label={t(lang, 'dashboard.prevYear')}
          onclick={() => (pickerYear -= 1)}
        >
          &lt;
        </button>
        <span class="font-semibold" aria-live="polite">{pickerYear}</span>
        <button
          type="button"
          class="btn btn-sm btn-ghost btn-square"
          aria-label={t(lang, 'dashboard.nextYear')}
          onclick={() => (pickerYear += 1)}
        >
          &gt;
        </button>
      </div>
      <div class="grid grid-cols-3 gap-1">
        {#each MONTHS as m (m)}
          {@const selected = pickerYear === year && m === month}
          <button
            type="button"
            class="btn btn-sm {selected ? 'btn-primary' : 'btn-ghost'}"
            aria-pressed={selected}
            aria-label={formatMonthYear(pickerYear, m, lang)}
            onclick={() => pick(pickerYear, m)}
          >
            {formatMonthShort(m, lang)}
          </button>
        {/each}
      </div>
      <button type="button" class="btn btn-sm btn-ghost w-full mt-1" onclick={pickThisMonth}>
        {t(lang, 'dashboard.thisMonth')}
      </button>
    </div>
  {/if}
</div>
