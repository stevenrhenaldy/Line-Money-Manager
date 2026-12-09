import type { Action } from 'svelte/action';

interface FitTextParams {
  /** The texts shown; pass them so sizes are recalculated when they change. */
  text: string;
  /** Smallest font size in pixels before text is allowed to wrap. */
  minPx?: number;
}

const FIT_TEXT_SELECTOR = '[data-fit-text]';
const DEFAULT_MIN_PX = 11;
const STEP_PX = 0.5;

function overflows(el: HTMLElement): boolean {
  return el.scrollWidth > el.clientWidth;
}

/**
 * Shrinks the elements marked `data-fit-text` inside a container to one shared font
 * size until each text fits on one line, so long amounts (for example in rupiah) stay
 * readable instead of being cut off with an ellipsis, and side-by-side amounts keep
 * the same size. Below `minPx` the text wraps rather than overflowing. Re-fits when
 * the container's width or the texts change.
 */
export const fitText: Action<HTMLElement, FitTextParams> = (node, params) => {
  let minPx = params.minPx ?? DEFAULT_MIN_PX;
  let lastWidth = -1;

  function fit(): void {
    const els = Array.from(node.querySelectorAll<HTMLElement>(FIT_TEXT_SELECTOR));
    if (els.length === 0) {
      return;
    }
    for (const el of els) {
      el.style.fontSize = '';
      el.style.whiteSpace = 'nowrap';
      el.style.overflowWrap = '';
    }
    let size = Math.min(...els.map((el) => parseFloat(getComputedStyle(el).fontSize)));
    while (els.some(overflows) && size > minPx) {
      size = Math.max(minPx, size - STEP_PX);
      for (const el of els) {
        el.style.fontSize = `${size}px`;
      }
    }
    for (const el of els) {
      if (overflows(el)) {
        el.style.whiteSpace = 'normal';
        el.style.overflowWrap = 'anywhere';
      }
    }
  }

  // Only width changes matter; refitting changes the height, which must not loop.
  const observer = new ResizeObserver((entries) => {
    const width = entries[0]?.contentRect.width ?? 0;
    if (width !== lastWidth) {
      lastWidth = width;
      fit();
    }
  });
  observer.observe(node);
  fit();

  return {
    update(next: FitTextParams) {
      minPx = next.minPx ?? DEFAULT_MIN_PX;
      // Wait for the new text to render before measuring it.
      queueMicrotask(fit);
    },
    destroy() {
      observer.disconnect();
    },
  };
};
