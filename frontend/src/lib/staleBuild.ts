/**
 * Pages load their code when first opened. If the server was updated while the app was open,
 * the old files are gone and the page would stay blank, so reload to get the new version.
 */

const STORAGE_KEY = 'lmm_stale_reload_at';

/** A second failure this soon is not an old version, so reloading again wouldn't help. */
const RELOAD_PAUSE_MS = 60_000;

export function canReload(lastReloadAt: string | null, now: number): boolean {
  return now - Number(lastReloadAt ?? 0) > RELOAD_PAUSE_MS;
}

export function reloadOnStaleBuild(): void {
  window.addEventListener('vite:preloadError', () => {
    try {
      if (!canReload(sessionStorage.getItem(STORAGE_KEY), Date.now())) {
        return;
      }
      sessionStorage.setItem(STORAGE_KEY, String(Date.now()));
    } catch {
      // Without storage a reload can't be limited to one, so leave the page as it is.
      return;
    }
    window.location.reload();
  });
}
