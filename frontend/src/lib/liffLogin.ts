/** When to ask LINE for a new login, and what in the address belongs to LINE. */

/** Two logins this close together won't help: LINE or the phone's clock is the problem. */
const LOGIN_PAUSE_MS = 30_000;
/** Leaves time to send the token before it ends. */
const EXPIRY_MARGIN_MS = 60_000;

interface LoginCheck {
  /** When LINE's ID token ends, in seconds, as written in the token. */
  tokenExpiry: number | undefined;
  /** True after our server refused the token. */
  rejected: boolean;
  lastLoginAt: string | null;
  now: number;
}

/**
 * LINE's ID token lasts about an hour, but LIFF counts as logged in for much longer and keeps
 * returning the old token. Only a new login gets another one.
 */
export function needsNewLogin({ tokenExpiry, rejected, lastLoginAt, now }: LoginCheck): boolean {
  const expired = tokenExpiry !== undefined && tokenExpiry * 1000 - EXPIRY_MARGIN_MS <= now;
  return (rejected || expired) && now - Number(lastLoginAt ?? 0) > LOGIN_PAUSE_MS;
}

/**
 * True when LINE opened this address with a page to go to or a login to finish. LIFF has to
 * handle it before the app does anything else.
 */
export function hasLiffParams(location: Pick<Location, 'search' | 'hash'>): boolean {
  const search = new URLSearchParams(location.search);
  const hash = new URLSearchParams(location.hash.replace(/^#/, ''));
  return (
    search.has('liff.state') ||
    search.has('liffClientId') ||
    search.has('liffOAuth2Error') ||
    hash.has('access_token') ||
    hash.has('context_token')
  );
}
