/**
 * Remembers which collapsible cards are open, until the app is closed.
 */
export function readPanelOpen(storageKey: string, fallback: boolean): boolean {
  try {
    const stored = sessionStorage.getItem(storageKey);
    if (stored === '1') return true;
    if (stored === '0') return false;
  } catch {
    // sessionStorage can be unavailable (private mode).
  }
  return fallback;
}

export function savePanelOpen(storageKey: string, open: boolean): void {
  try {
    sessionStorage.setItem(storageKey, open ? '1' : '0');
  } catch {
    // Ignore storage failures; the card still opens and closes.
  }
}
