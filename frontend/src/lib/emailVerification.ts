/**
 * Remembers which address is waiting to be verified. Phones often reload the app after a visit to
 * the mail app; without this the person would have to ask for another email.
 */
const STORAGE_KEY = 'lmm_pending_email';

/** Matches how long the server keeps a link and code. */
export const PENDING_EMAIL_MS = 30 * 60 * 1000;

const VERIFY_ROUTE = '#/verify-email';

/** Opens Settings → Account with the email field ready to type in. */
export const EDIT_EMAIL_HREF = '#/settings?section=account&email=edit';

export function isEmailAddress(value: string): boolean {
  return value.length <= 254 && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value);
}

export function savePendingEmail(email: string, now = Date.now()): void {
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ email, expires: now + PENDING_EMAIL_MS }));
  } catch {
    // Without storage the address is only remembered while the page stays open.
  }
}

export function loadPendingEmail(now = Date.now()): string {
  try {
    const saved = JSON.parse(sessionStorage.getItem(STORAGE_KEY) ?? 'null') as { email?: unknown; expires?: unknown } | null;
    if (typeof saved?.email === 'string' && typeof saved.expires === 'number' && saved.expires > now) {
      return saved.email;
    }
  } catch {
    // Unreadable or no storage: nothing is pending.
  }
  return '';
}

export function clearPendingEmail(): void {
  try {
    sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    // Ignore storage removal errors
  }
}

/** The key from a "#/verify-email?token=..." link, "" if it has none, or null on any other page. */
export function verifyLinkToken(hash: string): string | null {
  const [path, query = ''] = hash.split('?', 2);
  if (path !== VERIFY_ROUTE) {
    return null;
  }
  return new URLSearchParams(query).get('token') ?? '';
}
