import { prefersReducedMotion } from 'svelte/motion';

/**
 * Timing for Svelte transitions, kept short so motion never makes the user wait.
 * CSS-only motions (menus, dialogs, keypad, alerts) are in app.css under "Motion".
 */
export const MOTION_MS = 160;

/** Duration for a Svelte transition; 0 when the device asks for reduced motion. */
export function motionMs(duration: number = MOTION_MS): number {
  return prefersReducedMotion.current ? 0 : duration;
}

/** Fades in an element whose content was just replaced, such as the page area. */
export function fadeIn(node: HTMLElement): void {
  const duration = motionMs();
  if (duration > 0) {
    node.animate([{ opacity: 0 }, { opacity: 1 }], { duration, easing: 'ease-out' });
  }
}
