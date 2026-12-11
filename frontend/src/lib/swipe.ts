/** Pure helpers for swipe-to-reveal rows (see components/SwipeRow.svelte). */

/** Finger movement before a gesture is treated as a swipe or a scroll. */
export const SWIPE_LOCK_PX = 10;
/** Share of the actions' width the finger must pass to snap the row open. */
export const SWIPE_SNAP_RATIO = 0.4;
/** How much of each extra pixel beyond the actions still moves the card. */
const SWIPE_RESISTANCE = 0.3;
/** Most the card may travel past the actions, as a share of their width. */
const SWIPE_MAX_OVERSHOOT_RATIO = 0.25;

/** A row's buttons: what they show and what they do. */
export interface SwipeAction {
  id: string;
  label: string;
  tone: 'info' | 'neutral' | 'error' | 'primary';
  /** SVG path data for a 24 by 24 stroke icon. */
  icon: string;
  onSelect: () => void;
}

export type SwipeIntent = 'pending' | 'horizontal' | 'vertical';

/**
 * Decides what a gesture is from the finger's movement since it started.
 * It is a swipe only once the finger has moved more than SWIPE_LOCK_PX and
 * mostly sideways; mostly vertical movement is a scroll and is left alone.
 */
export function swipeIntent(dx: number, dy: number): SwipeIntent {
  const absX = Math.abs(dx);
  const absY = Math.abs(dy);
  if (absX > SWIPE_LOCK_PX && absX > absY) {
    return 'horizontal';
  }
  if (absY > SWIPE_LOCK_PX && absY >= absX) {
    return 'vertical';
  }
  return 'pending';
}

/**
 * Where the card sits for a total translation `dx` (positive moves right).
 * Inside the actions it follows the finger exactly; beyond them it moves
 * with resistance, capped so it cannot be dragged far off the row.
 * A side with no actions (width 0) cannot move at all.
 */
export function swipeOffset(dx: number, actionsWidth: number): number {
  if (actionsWidth <= 0) {
    return 0;
  }
  const distance = Math.abs(dx);
  if (distance <= actionsWidth) {
    return dx;
  }
  const overshoot = Math.min(
    (distance - actionsWidth) * SWIPE_RESISTANCE,
    actionsWidth * SWIPE_MAX_OVERSHOOT_RATIO,
  );
  return Math.sign(dx) * (actionsWidth + overshoot);
}

/** On release: true when the card has moved past the snap point, so it stays open. */
export function shouldSnapOpen(offset: number, actionsWidth: number): boolean {
  if (actionsWidth <= 0) {
    return false;
  }
  return Math.abs(offset) > actionsWidth * SWIPE_SNAP_RATIO;
}
