import { updateChatMenu } from './api';
import { getResolvedTheme, onThemeChange, type ResolvedTheme } from './theme';
import type { AuthUser } from './types';

/** The last app theme reported to the server in this page session. */
let lastReportedTheme: ResolvedTheme | null = null;

/**
 * Whether the app theme should be sent for this user. Only users who follow the app
 * ("auto", or a missing preference) need it, and only when the theme differs from the
 * one already reported.
 */
export function shouldReportAppTheme(
  user: Pick<AuthUser, 'chat_menu_theme'> | null,
  resolved: ResolvedTheme,
  lastReported: ResolvedTheme | null,
): boolean {
  if (!user) {
    return false;
  }
  const preference = user.chat_menu_theme ?? 'auto';
  return preference === 'auto' && resolved !== lastReported;
}

/** Records a theme that was saved through another path, such as the Settings select. */
export function rememberReportedTheme(resolved: ResolvedTheme): void {
  lastReportedTheme = resolved;
}

/** Reports the current app theme if the user's chat menu follows the app. Errors are ignored. */
export function syncChatMenuTheme(
  user: Pick<AuthUser, 'chat_menu_theme'> | null,
  resolved: ResolvedTheme = getResolvedTheme(),
): void {
  if (!shouldReportAppTheme(user, resolved, lastReportedTheme)) {
    return;
  }
  lastReportedTheme = resolved;
  updateChatMenu({ app_theme: resolved }).catch(() => {
    if (lastReportedTheme === resolved) {
      lastReportedTheme = null;
    }
  });
}

/** Re-reports the app theme whenever it changes. Returns the unsubscribe function. */
export function startChatMenuSync(getUser: () => AuthUser | null): () => void {
  return onThemeChange((_mode, resolved) => {
    syncChatMenuTheme(getUser(), resolved);
  });
}
