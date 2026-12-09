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

<div class="position-relative" bind:this={root}>
  <div class="btn-group" role="group" aria-label={t(lang, 'dashboard.monthNav')}>
    <button
      type="button"
      class="btn btn-outline-secondary btn-sm px-3"
      aria-label={t(lang, 'dashboard.prevMonth')}
      onclick={() => step(-1)}
    >
      &lt;
    </button>
    <button
      bind:this={labelButton}
      type="button"
      class="btn btn-outline-secondary month-label btn-sm fw-semibold px-3 text-nowrap"
      aria-haspopup="dialog"
      aria-expanded={open}
      title={t(lang, 'dashboard.pickMonth')}
      onclick={toggle}
    >
      {label}
    </button>
    <button
      type="button"
      class="btn btn-outline-secondary btn-sm px-3"
      aria-label={t(lang, 'dashboard.nextMonth')}
      onclick={() => step(1)}
    >
      &gt;
    </button>
  </div>

  {#if open}
    <div class="dropdown-menu show shadow p-2 month-picker" role="dialog" aria-label={t(lang, 'dashboard.pickMonth')}>
      <div class="d-flex align-items-center justify-content-between mb-2">
        <button
          type="button"
          class="btn btn-sm btn-link text-body-secondary text-decoration-none px-2"
          aria-label={t(lang, 'dashboard.prevYear')}
          onclick={() => (pickerYear -= 1)}
        >
          &lt;
        </button>
        <span class="fw-semibold" aria-live="polite">{pickerYear}</span>
        <button
          type="button"
          class="btn btn-sm btn-link text-body-secondary text-decoration-none px-2"
          aria-label={t(lang, 'dashboard.nextYear')}
          onclick={() => (pickerYear += 1)}
        >
          &gt;
        </button>
      </div>
      <div class="month-picker-grid">
        {#each MONTHS as m (m)}
          {@const selected = pickerYear === year && m === month}
          <button
            type="button"
            class="btn btn-sm {selected ? 'btn-primary' : 'month-picker-item'}"
            aria-pressed={selected}
            aria-label={formatMonthYear(pickerYear, m, lang)}
            onclick={() => pick(pickerYear, m)}
          >
            {formatMonthShort(m, lang)}
          </button>
        {/each}
      </div>
      <button type="button" class="btn btn-sm btn-link w-100 mt-1 text-decoration-none" onclick={pickThisMonth}>
        {t(lang, 'dashboard.thisMonth')}
      </button>
    </div>
  {/if}
</div>

<style>
  .month-picker {
    top: 100%;
    left: 0;
    margin-top: 0.25rem;
    width: 15rem;
    z-index: 1050;
  }

  .month-picker-item {
    color: var(--bs-body-color);
  }

  .month-picker-item:hover,
  .month-picker-item:focus-visible {
    background-color: var(--bs-tertiary-bg);
  }

  .month-picker-grid {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 0.25rem;
  }
</style>
