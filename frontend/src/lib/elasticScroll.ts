import type { Action } from 'svelte/action';
import { prefersReducedMotion } from 'svelte/motion';
import { swipeIntent } from './swipe';

/**
 * Springy pull at the top and bottom of the page.
 *
 * The browser's own bounce is off (see overscroll-behavior in app.css) because LINE shows
 * white behind the page. This moves only the page's content, so the app's background shows.
 */

/** How closely the content follows the finger at first; it stiffens as the pull grows. */
const STIFFNESS = 0.55;
const RELEASE_MS = 350;
/** A flick must reach the edge at least this fast, in px per ms, to bounce. */
const MIN_BOUNCE_SPEED = 0.5;
const MAX_BOUNCE_PX = 36;
/** A longer pause between scroll events means the flick has ended. */
const FLICK_GAP_MS = 100;

/** Distance the content moves for a finger pull past the edge; never reaches `viewport`. */
export function elasticOffset(pull: number, viewport: number): number {
  if (viewport <= 0) {
    return 0;
  }
  const distance = Math.abs(pull);
  return Math.sign(pull) * (1 - 1 / ((distance * STIFFNESS) / viewport + 1)) * viewport;
}

/** Height of the bounce for a flick that hits the edge at `speed` px per ms; 0 for a slow one. */
export function bounceHeight(speed: number): number {
  const size = Math.abs(speed);
  return size < MIN_BOUNCE_SPEED ? 0 : Math.min(size * 12, MAX_BOUNCE_PX);
}

function atTop(): boolean {
  return window.scrollY <= 0;
}

function atBottom(): boolean {
  return window.scrollY >= document.documentElement.scrollHeight - window.innerHeight - 1;
}

/** Whether the touched element, or one around it inside the page, scrolls by itself. */
function scrollsItself(target: Element, page: HTMLElement): boolean {
  for (let el: Element | null = target; el && el !== page; el = el.parentElement) {
    if (el.scrollHeight > el.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(el).overflowY)) {
      return true;
    }
  }
  return false;
}

/**
 * Use on the page's content. A moving element carries its fixed children along, so the page
 * stays still while a panel marked data-fixed-panel (the amount keypad) is open in it.
 */
export const elasticScroll: Action<HTMLElement> = (node) => {
  /** The finger being followed; null when there is none, or it is not scrolling the page. */
  let touch: { startX: number; startY: number; lastY: number; vertical: boolean } | null = null;
  /** Finger travel past the edge: positive at the top, negative at the bottom. */
  let pull = 0;
  let flick: { y: number; time: number; speed: number } | null = null;
  let animation: Animation | null = null;

  function release(): void {
    if (pull === 0) {
      return;
    }
    const from = node.style.transform;
    pull = 0;
    node.style.transform = '';
    animation = node.animate([{ transform: from }, { transform: 'translateY(0)' }], {
      duration: RELEASE_MS,
      easing: 'cubic-bezier(0.2, 0.8, 0.2, 1)',
    });
  }

  function onTouchStart(e: TouchEvent): void {
    flick = null;
    release();
    touch = null;
    const target = e.target as Element;
    if (
      e.touches.length !== 1 ||
      prefersReducedMotion.current ||
      target.closest('nav, .modal') ||
      node.querySelector('[data-fixed-panel]') ||
      scrollsItself(target, node)
    ) {
      return;
    }
    const { clientX, clientY } = e.touches[0];
    touch = { startX: clientX, startY: clientY, lastY: clientY, vertical: false };
  }

  function onTouchMove(e: TouchEvent): void {
    if (!touch) {
      return;
    }
    const { clientX, clientY } = e.touches[0];
    if (!touch.vertical) {
      const intent = swipeIntent(clientX - touch.startX, clientY - touch.startY);
      if (intent === 'horizontal') {
        // A row is being swiped.
        touch = null;
      } else if (intent === 'vertical') {
        touch.vertical = true;
        touch.lastY = clientY;
      }
      return;
    }

    const step = clientY - touch.lastY;
    touch.lastY = clientY;
    if (pull === 0) {
      if ((step > 0 && atTop()) || (step < 0 && atBottom())) {
        animation?.cancel();
        pull = step;
      }
    } else if (pull > 0 ? !atTop() || pull + step <= 0 : !atBottom() || pull + step >= 0) {
      // The finger turned back and the page is scrolling again.
      release();
    } else {
      pull += step;
    }
    if (pull !== 0) {
      node.style.transform = `translateY(${elasticOffset(pull, window.innerHeight)}px)`;
    }
  }

  function onTouchEnd(e: TouchEvent): void {
    if (touch?.vertical && pull === 0 && e.type === 'touchend') {
      flick = { y: window.scrollY, time: e.timeStamp, speed: 0 };
    }
    touch = null;
    release();
  }

  /** Bounces when a flick carries the page to its edge after the finger has left. */
  function onScroll(e: Event): void {
    if (!flick) {
      return;
    }
    const y = window.scrollY;
    const elapsed = e.timeStamp - flick.time;
    if (elapsed > FLICK_GAP_MS) {
      flick = null;
      return;
    }
    const current = elapsed > 0 ? (y - flick.y) / elapsed : 0;
    // The edge cuts the last step short, so the step before it may show the real speed.
    const speed = Math.abs(flick.speed) > Math.abs(current) ? flick.speed : current;
    flick = { y, time: e.timeStamp, speed: current };
    if ((speed < 0 && atTop()) || (speed > 0 && atBottom())) {
      flick = null;
      const height = bounceHeight(speed) * -Math.sign(speed);
      if (height !== 0) {
        animation = node.animate(
          [
            { transform: 'translateY(0)', easing: 'ease-out' },
            { transform: `translateY(${height}px)`, offset: 0.3, easing: 'ease-in-out' },
            { transform: 'translateY(0)' },
          ],
          { duration: RELEASE_MS },
        );
      }
    }
  }

  const passive = { passive: true } as const;
  window.addEventListener('touchstart', onTouchStart, passive);
  window.addEventListener('touchmove', onTouchMove, passive);
  window.addEventListener('touchend', onTouchEnd, passive);
  window.addEventListener('touchcancel', onTouchEnd, passive);
  window.addEventListener('scroll', onScroll, passive);

  return {
    destroy() {
      window.removeEventListener('touchstart', onTouchStart);
      window.removeEventListener('touchmove', onTouchMove);
      window.removeEventListener('touchend', onTouchEnd);
      window.removeEventListener('touchcancel', onTouchEnd);
      window.removeEventListener('scroll', onScroll);
    },
  };
};
