import { withoutStaleReload } from './staleBuild';

/** The pages people open most from the dashboard. Vite gives each one its own file. */
const PAGES: (() => Promise<unknown>)[] = [
  () => import('../components/AnalyticsView.svelte'),
  () => import('../components/DebtsView.svelte'),
  () => import('../components/NotesView.svelte'),
  () => import('../components/SettingsView.svelte'),
];

/** Long enough for the dashboard to load its own data first. */
const START_DELAY_MS = 2000;

/** Downloads the code of the main pages in the background, so they open without waiting for it. */
export function preloadPages(): () => void {
  const timer = setTimeout(() => void downloadAll(), START_DELAY_MS);
  return () => clearTimeout(timer);
}

async function downloadAll(): Promise<void> {
  for (const page of PAGES) {
    try {
      await withoutStaleReload(page);
    } catch {
      return; // Offline or just updated. The page loads as usual when it is opened.
    }
  }
}
