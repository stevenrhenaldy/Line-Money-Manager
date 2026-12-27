import liff from '@line/liff';
import { getConfig } from './api';
import { needsNewLogin } from './liffLogin';

const LAST_LOGIN_KEY = 'lmm_line_login_at';

let initialized = $state(false);
let starting: Promise<void> | null = null;

async function resolveLiffId(): Promise<string> {
  try {
    const config = await getConfig();
    if (config.liff_id?.trim()) {
      return config.liff_id.trim();
    }
  } catch {
    // Fall back to Vite env variable when /api/v1/config is unavailable
  }

  const envLiffId = import.meta.env.VITE_LIFF_ID?.trim();
  if (envLiffId) {
    return envLiffId;
  }

  throw new Error('LIFF ID is not configured. Set LINE_LIFF_ID on the server or VITE_LIFF_ID.');
}

async function startLiff(): Promise<void> {
  const liffId = await resolveLiffId();
  await liff.init({ liffId });
  initialized = true;
}

/** Starts LIFF once. Pages that show LINE buttons update when it is ready. */
export function initLiff(): Promise<void> {
  starting ??= startLiff().catch((err: unknown) => {
    starting = null;
    throw err;
  });
  return starting;
}

/**
 * Returns the LINE ID token, or null when the page is leaving for LINE Login.
 * Pass rejected when the server refused the last token.
 */
export async function getLiffIdToken(rejected = false): Promise<string | null> {
  await initLiff();

  if (!liff.isLoggedIn()) {
    liff.login({ redirectUri: window.location.href });
    return null;
  }
  if (startNewLogin(rejected)) {
    return null;
  }

  const idToken = liff.getIDToken();
  if (!idToken) {
    throw new Error('Unable to retrieve LINE ID token. Ensure the openid scope is enabled in LIFF.');
  }
  return idToken;
}

/** Leaves for LINE Login when the current ID token is no use any more. */
function startNewLogin(rejected: boolean): boolean {
  try {
    const now = Date.now();
    const tokenExpiry = liff.getDecodedIDToken()?.exp;
    const lastLoginAt = sessionStorage.getItem(LAST_LOGIN_KEY);
    if (!needsNewLogin({ tokenExpiry, rejected, lastLoginAt, now })) {
      return false;
    }
    sessionStorage.setItem(LAST_LOGIN_KEY, String(now));
  } catch {
    // Without storage, repeated logins can't be stopped, so let the server decide.
    return false;
  }
  liff.logout();
  liff.login({ redirectUri: window.location.href });
  return true;
}

/** The LINE account using the LINE app; null in a browser or until LIFF is ready. */
export function getLineAppUserId(): string | null {
  return isInLiffClient() ? (liff.getDecodedIDToken()?.sub ?? null) : null;
}

export function closeLiffWindow(): void {
  try {
    if (initialized && liff.isInClient()) {
      liff.closeWindow();
      return;
    }
    if (initialized && liff.isLoggedIn()) {
      liff.logout();
    }
  } catch {
    // Ignore LIFF errors outside LINE client
  }
}

export function isInLiffClient(): boolean {
  try {
    return initialized && liff.isInClient();
  } catch {
    return false;
  }
}

/**
 * True inside the LINE app, even before LIFF is ready. Use it to hide what LINE's browser cannot do, such as downloads;
 * use isInLiffClient() before calling a LIFF feature.
 */
export function isLineAppBrowser(): boolean {
  try {
    return liff.isInClient();
  } catch {
    return false;
  }
}

export function canShareTargetPicker(): boolean {
  try {
    return initialized && liff.isApiAvailable('shareTargetPicker');
  } catch {
    return false;
  }
}

/**
 * True only inside the LINE app with the share picker available. Share and
 * chat buttons are hidden everywhere else (a normal browser or the home-screen
 * app), where LINE can't send anything for the user.
 */
export function canShareInLine(): boolean {
  return isInLiffClient() && canShareTargetPicker();
}

export function getLiffEnvironment(): {
  inClient: boolean;
  os: string;
  lineVersion: string | null;
  liffVersion: string;
} {
  try {
    return {
      inClient: initialized ? liff.isInClient() : false,
      os: (initialized ? liff.getOS() : undefined) ?? 'web',
      lineVersion: initialized ? liff.getLineVersion() : null,
      liffVersion: liff.getVersion(),
    };
  } catch {
    return {
      inClient: false,
      os: 'web',
      lineVersion: null,
      liffVersion: '',
    };
  }
}

export async function sendTextToChat(text: string): Promise<boolean> {
  if (!isInLiffClient()) {
    return false;
  }
  try {
    await liff.sendMessages([{ type: 'text', text }]);
    return true;
  } catch {
    return false;
  }
}

export async function shareTextMessage(
  text: string,
): Promise<'shared' | 'copied' | 'cancelled'> {
  if (canShareTargetPicker()) {
    try {
      const res = await liff.shareTargetPicker([{ type: 'text', text }]);
      return res ? 'shared' : 'cancelled';
    } catch {
      return 'cancelled';
    }
  }
  try {
    await navigator.clipboard.writeText(text);
    return 'copied';
  } catch {
    return 'cancelled';
  }
}

export async function shareFlexMessage(
  altText: string,
  contents: Record<string, unknown>,
  fallbackText: string,
): Promise<'shared' | 'copied' | 'cancelled'> {
  if (canShareTargetPicker()) {
    try {
      const res = await liff.shareTargetPicker([
        { type: 'flex', altText, contents } as Parameters<typeof liff.shareTargetPicker>[0][number],
      ]);
      return res ? 'shared' : 'cancelled';
    } catch {
      return 'cancelled';
    }
  }
  try {
    await navigator.clipboard.writeText(fallbackText);
    return 'copied';
  } catch {
    return 'cancelled';
  }
}
