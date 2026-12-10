/**
 * Colours for category slices and legends. The first entries are the theme
 * colours from app.css, so the breakdown matches the rest of the UI in both
 * light and dark themes; the rest are fixed hues that daisyUI has no token for.
 * Every entry is a valid CSS colour for inline styles and SVG fills.
 */
export const CATEGORY_PALETTE = [
  'var(--color-primary)',
  'var(--color-info)',
  'var(--color-error)',
  'var(--color-warning)',
  '#8e6ad8',
  '#14b8a6',
  'color-mix(in oklab, var(--color-base-content) 45%, transparent)',
] as const;

/** Colour for the idx-th category, repeating when there are more categories than colours. */
export function categoryColor(idx: number): string {
  return CATEGORY_PALETTE[idx % CATEGORY_PALETTE.length];
}
