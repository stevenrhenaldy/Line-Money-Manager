<script module lang="ts">
  /** What the row needs from itself so another row can close it. */
  interface OpenRow {
    el: HTMLElement | null;
    close: () => void;
  }

  /** The row that is open now, if any. Opening another row closes it. */
  let openRow: OpenRow | null = null;
  /** Set when a tap outside the open row (inside its list) closed it, so that tap does not also act. */
  let swallowClick = false;

  if (typeof document !== 'undefined') {
    document.addEventListener(
      'pointerdown',
      (e) => {
        swallowClick = false;
        const row = openRow;
        if (!row?.el || row.el.contains(e.target as Node)) {
          return;
        }
        swallowClick = row.el.closest('[data-swipe-list]')?.contains(e.target as Node) ?? false;
        row.close();
      },
      true,
    );
    document.addEventListener(
      'click',
      (e) => {
        if (swallowClick) {
          swallowClick = false;
          e.preventDefault();
          e.stopPropagation();
        }
      },
      true,
    );
  }
</script>

<script lang="ts">
  import { onDestroy, type Snippet } from 'svelte';
  import { shouldSnapOpen, swipeIntent, swipeOffset, type SwipeAction, type SwipeIntent } from '../lib/swipe';

  interface Props {
    /** Buttons behind the card on the left; revealed by swiping right. */
    leftActions?: SwipeAction[];
    /** Buttons behind the card on the right; revealed by swiping left. */
    rightActions?: SwipeAction[];
    /** Accessible name of the ⋯ button, shown only with a mouse, that opens the same actions as a menu. */
    moreLabel: string;
    children: Snippet;
  }

  let { leftActions = [], rightActions = [], moreLabel, children }: Props = $props();

  type Side = 'left' | 'right';
  interface Gesture {
    pointerId: number;
    startX: number;
    startY: number;
    anchorX: number;
    anchorOffset: number;
    intent: SwipeIntent;
  }

  /** Button colours; the menu uses the text colour only. */
  const TONE: Record<SwipeAction['tone'], string> = {
    info: 'bg-info text-info-content',
    neutral: 'bg-base-300 text-base-content',
    error: 'bg-error text-error-content',
    primary: 'bg-primary text-primary-content',
  };
  const MENU_ICON_TONE: Record<SwipeAction['tone'], string> = {
    info: 'text-info',
    neutral: '',
    error: 'text-error',
    primary: 'text-primary',
  };

  /** Side that is open once the row has settled; null when closed. */
  let openSide = $state<Side | null>(null);
  /** Card offset while a finger drags it; null when the row is settled. */
  let dragOffset = $state<number | null>(null);
  let leftMeasured = $state(0);
  let rightMeasured = $state(0);
  let menuEl = $state<HTMLDetailsElement | null>(null);

  // A side without actions has no room, however wide its (absent) container was.
  const leftSpace = $derived(leftActions.length > 0 ? leftMeasured : 0);
  const rightSpace = $derived(rightActions.length > 0 ? rightMeasured : 0);
  const settledOffset = $derived(openSide === 'left' ? leftSpace : openSide === 'right' ? -rightSpace : 0);
  const offset = $derived(dragOffset ?? settledOffset);

  // Used by the module-level handlers to find and close this row.
  const handle: OpenRow = {
    el: null,
    close: () => closeRow(),
  };

  function closeRow(): void {
    openSide = null;
    dragOffset = null;
    if (openRow === handle) {
      openRow = null;
    }
  }

  function openRowAt(side: Side): void {
    if (openRow && openRow !== handle) {
      openRow.close();
    }
    openRow = handle;
    openSide = side;
    dragOffset = null;
  }

  onDestroy(() => {
    if (openRow === handle) {
      openRow = null;
    }
  });

  let gesture: Gesture | null = null;
  /** Set once a swipe has moved the card, so the click that follows the release is ignored. */
  let suppressClick = false;

  function onPointerDown(e: PointerEvent): void {
    // Primary button of a mouse, or any touch or pen contact.
    if (!e.isPrimary || e.button !== 0) {
      return;
    }
    suppressClick = false;
    gesture = {
      pointerId: e.pointerId,
      startX: e.clientX,
      startY: e.clientY,
      anchorX: e.clientX,
      anchorOffset: offset,
      intent: 'pending',
    };
  }

  function onPointerMove(e: PointerEvent, card: HTMLElement): void {
    const g = gesture;
    if (!g || e.pointerId !== g.pointerId || g.intent === 'vertical') {
      return;
    }
    // A mouse that was released off the card never sends pointerup here.
    if (e.pointerType === 'mouse' && e.buttons === 0) {
      gesture = null;
      return;
    }
    if (g.intent === 'pending') {
      const intent = swipeIntent(e.clientX - g.startX, e.clientY - g.startY);
      if (intent === 'pending') {
        return;
      }
      if (intent === 'vertical') {
        g.intent = 'vertical';
        return;
      }
      // Horizontal: start following the finger from here, so the card does not jump.
      g.intent = 'horizontal';
      g.anchorX = e.clientX;
      g.anchorOffset = offset;
      suppressClick = true;
      try {
        card.setPointerCapture(e.pointerId);
      } catch {
        // The pointer is not active any more; the drag still works without capture.
      }
    }
    const total = g.anchorOffset + (e.clientX - g.anchorX);
    dragOffset = swipeOffset(total, total >= 0 ? leftSpace : rightSpace);
  }

  function onPointerEnd(e: PointerEvent, cancelled: boolean): void {
    const g = gesture;
    if (!g || e.pointerId !== g.pointerId) {
      return;
    }
    gesture = null;
    const final = dragOffset;
    dragOffset = null;
    if (g.intent !== 'horizontal' || final === null || cancelled) {
      return;
    }
    const next: Side | null = final > 0 ? 'left' : final < 0 ? 'right' : null;
    if (next && shouldSnapOpen(final, next === 'left' ? leftSpace : rightSpace)) {
      openRowAt(next);
    } else {
      closeRow();
    }
  }

  function onCardClick(e: MouseEvent): void {
    if (suppressClick) {
      suppressClick = false;
      e.preventDefault();
      e.stopPropagation();
      return;
    }
    if (openSide === null) {
      return;
    }
    // Buttons on the card, such as the ⋯ menu, keep working; the rest of the card closes the row.
    if ((e.target as Element).closest('button, summary')) {
      return;
    }
    e.preventDefault();
    e.stopPropagation();
    closeRow();
  }

  function choose(action: SwipeAction): void {
    closeRow();
    action.onSelect();
  }

  function chooseFromMenu(action: SwipeAction): void {
    if (menuEl) {
      menuEl.open = false;
    }
    choose(action);
  }

  function onRowKeydown(e: KeyboardEvent): void {
    if (e.key !== 'Escape') {
      return;
    }
    if (menuEl?.open) {
      menuEl.open = false;
      menuEl.querySelector('summary')?.focus();
    } else if (openSide !== null) {
      closeRow();
    }
  }

  // The ⋯ menu closes when the user taps or clicks outside it.
  $effect(() => {
    const menu = menuEl;
    if (!menu) {
      return;
    }
    const closeIfOutside = (e: Event): void => {
      if (menu.open && !menu.contains(e.target as Node)) {
        menu.open = false;
      }
    };
    document.addEventListener('pointerdown', closeIfOutside, true);
    return () => document.removeEventListener('pointerdown', closeIfOutside, true);
  });
</script>

<!--
  overflow-x clips the card at the row's edges; vertical overflow stays visible for the ⋯ menu.
  Touch screens have no ⋯ menu, so every action must also be on the page the row links to, for people who
  cannot swipe.
-->
<div class="swipe-row relative overflow-x-clip" bind:this={handle.el} onkeydown={onRowKeydown} role="presentation">
  {#if leftActions.length > 0}
    <div
      class="swipe-actions absolute top-0 bottom-0 left-0 flex items-stretch gap-2 p-1.5"
      bind:clientWidth={leftMeasured}
      inert={openSide !== 'left'}
    >
      {#each leftActions as action (action.id)}
        <button
          type="button"
          class="swipe-action flex w-[72px] shrink-0 flex-col items-center justify-center gap-1 rounded-2xl px-1 text-center text-xs leading-tight font-semibold shadow-sm {TONE[action.tone]}"
          aria-label={action.label}
          onclick={() => choose(action)}
        >
          <svg class="size-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d={action.icon} />
          </svg>
          <span>{action.label}</span>
        </button>
      {/each}
    </div>
  {/if}

  {#if rightActions.length > 0}
    <div
      class="swipe-actions absolute top-0 right-0 bottom-0 flex items-stretch gap-2 p-1.5"
      bind:clientWidth={rightMeasured}
      inert={openSide !== 'right'}
    >
      {#each rightActions as action (action.id)}
        <button
          type="button"
          class="swipe-action flex w-[72px] shrink-0 flex-col items-center justify-center gap-1 rounded-2xl px-1 text-center text-xs leading-tight font-semibold shadow-sm {TONE[action.tone]}"
          aria-label={action.label}
          onclick={() => choose(action)}
        >
          <svg class="size-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d={action.icon} />
          </svg>
          <span>{action.label}</span>
        </button>
      {/each}
    </div>
  {/if}

  <!-- The card slides over the actions. Its pointer handlers do the swipe; the link inside keeps working as a link. -->
  <div
    role="presentation"
    class="swipe-card relative z-[1] rounded-box bg-base-100 shadow-sm transition-shadow hover:shadow-md"
    class:swipe-card-dragging={dragOffset !== null}
    style:transform="translateX({offset}px)"
    onpointerdown={onPointerDown}
    onpointermove={(e) => onPointerMove(e, e.currentTarget)}
    onpointerup={(e) => onPointerEnd(e, false)}
    onpointercancel={(e) => onPointerEnd(e, true)}
    onclickcapture={onCardClick}
    ondragstart={(e) => e.preventDefault()}
  >
    {@render children()}

    {#if leftActions.length + rightActions.length > 0}
      <details class="dropdown dropdown-end swipe-more absolute top-2 right-2 z-[2]" bind:this={menuEl}>
        <summary class="btn btn-ghost btn-circle btn-sm" aria-label={moreLabel}>
          <svg class="size-5" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
            <circle cx="5" cy="12" r="1.8" />
            <circle cx="12" cy="12" r="1.8" />
            <circle cx="19" cy="12" r="1.8" />
          </svg>
        </summary>
        <ul class="dropdown-content menu z-[3] w-44 rounded-box border border-base-300 bg-base-100 p-2 shadow-lg">
          {#each [...leftActions, ...rightActions] as action (action.id)}
            <li>
              <button type="button" class="gap-3" onclick={() => chooseFromMenu(action)}>
                <svg class="size-4 {MENU_ICON_TONE[action.tone]}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d={action.icon} />
                </svg>
                {action.label}
              </button>
            </li>
          {/each}
        </ul>
      </details>
    {/if}
  </div>
</div>

<style>
  /* Vertical scrolling stays with the browser; horizontal drags come to the card. */
  .swipe-card {
    touch-action: pan-y;
    transition: transform 200ms ease-out;
  }

  .swipe-card-dragging {
    transition: none;
  }

  /* Each card is its own layer, so the next card would cover this one's open ⋯ menu. */
  .swipe-card:has(> .swipe-more[open]) {
    z-index: 2;
  }

  .swipe-action:focus-visible {
    outline: 2px solid var(--color-primary);
    outline-offset: 2px;
  }

  /* Phones and tablets swipe; with a mouse the ⋯ menu appears on hover. Rows make room for it with pointer-fine:pe-12. */
  .swipe-more {
    display: none;
  }

  @media (pointer: fine) {
    .swipe-more {
      display: block;
      opacity: 0;
      transition: opacity 150ms ease-out;
    }

    .swipe-row:hover .swipe-more,
    .swipe-more:focus-within,
    .swipe-more[open] {
      opacity: 1;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .swipe-card {
      transition: none;
    }
  }
</style>
