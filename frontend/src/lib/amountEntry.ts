/**
 * How amounts are entered: "keys" is the device's own keyboard with a row of math keys,
 * "keypad" is the app's calculator. Kept per device, as a phone and a computer suit
 * different ones.
 */
export type AmountEntryMode = 'keys' | 'keypad';

const STORAGE_KEY = 'lmm_amount_entry';
const TOUCH_MEDIA_QUERY = '(hover: none) and (pointer: coarse)';

/** The mode picked on this device, or the keypad on touchscreens and math keys elsewhere. */
export function readAmountEntryMode(): AmountEntryMode {
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    if (stored === 'keys' || stored === 'keypad') {
      return stored;
    }
  } catch {
    // Ignore storage access errors
  }
  const isTouch =
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia(TOUCH_MEDIA_QUERY).matches;
  return isTouch ? 'keypad' : 'keys';
}

export function saveAmountEntryMode(mode: AmountEntryMode): void {
  try {
    localStorage.setItem(STORAGE_KEY, mode);
  } catch {
    // Ignore storage access errors
  }
}
