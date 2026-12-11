export type ThemeMode = 'auto' | 'light' | 'dark';
export type ResolvedTheme = 'light' | 'dark';

const STORAGE_KEY = 'lmm_theme';
const DARK_MEDIA_QUERY = '(prefers-color-scheme: dark)';

type ThemeChangeListener = (mode: ThemeMode, resolved: ResolvedTheme) => void;

const listeners = new Set<ThemeChangeListener>();
let currentMode: ThemeMode = readStoredMode();
let mediaListenerAttached = false;

function isValidThemeMode(value: string | null): value is ThemeMode {
  return value === 'auto' || value === 'light' || value === 'dark';
}

function readStoredMode(): ThemeMode {
  try {
    if (typeof localStorage !== 'undefined') {
      const stored = localStorage.getItem(STORAGE_KEY);
      if (isValidThemeMode(stored)) {
        return stored;
      }
    }
  } catch {
    // Ignore storage access errors
  }
  return 'auto';
}

function writeStoredMode(mode: ThemeMode): void {
  try {
    if (typeof localStorage !== 'undefined') {
      localStorage.setItem(STORAGE_KEY, mode);
    }
  } catch {
    // Ignore storage access errors
  }
}

function resolveTheme(mode: ThemeMode): ResolvedTheme {
  if (mode === 'light' || mode === 'dark') {
    return mode;
  }
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    return window.matchMedia(DARK_MEDIA_QUERY).matches ? 'dark' : 'light';
  }
  return 'light';
}

/** daisyUI theme names defined in app.css. */
const DAISY_THEMES: Record<ResolvedTheme, string> = {
  light: 'lmm-light',
  dark: 'lmm-dark',
};

/**
 * Top bar colour per theme, used for the browser and phone status bar
 * (<meta name="theme-color">). Keep in step with .app-navbar in app.css.
 */
const TOP_BAR_COLORS: Record<ResolvedTheme, string> = {
  light: '#ffffff',
  dark: '#000000',
};

function applyTheme(resolved: ResolvedTheme): void {
  if (typeof document === 'undefined') {
    return;
  }
  document.documentElement.setAttribute('data-theme', DAISY_THEMES[resolved]);

  let themeColor = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (!themeColor) {
    themeColor = document.createElement('meta');
    themeColor.name = 'theme-color';
    document.head.appendChild(themeColor);
  }
  themeColor.content = TOP_BAR_COLORS[resolved];
}

function notifyListeners(mode: ThemeMode, resolved: ResolvedTheme): void {
  for (const listener of listeners) {
    listener(mode, resolved);
  }
}

export function initTheme(): void {
  currentMode = readStoredMode();
  applyTheme(resolveTheme(currentMode));

  if (
    !mediaListenerAttached &&
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function'
  ) {
    const mediaQuery = window.matchMedia(DARK_MEDIA_QUERY);
    mediaQuery.addEventListener('change', () => {
      if (currentMode === 'auto') {
        const resolved = resolveTheme('auto');
        applyTheme(resolved);
        notifyListeners(currentMode, resolved);
      }
    });
    mediaListenerAttached = true;
  }
}

export function getThemeMode(): ThemeMode {
  return currentMode;
}

export function getResolvedTheme(): ResolvedTheme {
  return resolveTheme(currentMode);
}

export function setThemeMode(mode: ThemeMode): void {
  currentMode = mode;
  writeStoredMode(mode);
  const resolved = resolveTheme(mode);
  applyTheme(resolved);
  notifyListeners(mode, resolved);
}

export function toggleTheme(): ResolvedTheme {
  const next: ResolvedTheme = getResolvedTheme() === 'dark' ? 'light' : 'dark';
  setThemeMode(next);
  return next;
}

export function onThemeChange(cb: ThemeChangeListener): () => void {
  listeners.add(cb);
  return () => {
    listeners.delete(cb);
  };
}
