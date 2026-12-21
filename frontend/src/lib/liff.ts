import liff from '@line/liff';
import { getConfig } from './api';

let initialized = false;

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

export async function initLiff(): Promise<void> {
  if (initialized) {
    return;
  }
  const liffId = await resolveLiffId();
  await liff.init({ liffId });
  initialized = true;
}

/**
 * Ensures LIFF is initialized and user is logged in, then returns the LINE ID token.
 * Returns null if `liff.login()` triggered a redirect.
 */
export async function getLiffIdToken(): Promise<string | null> {
  await initLiff();

  if (!liff.isLoggedIn()) {
    liff.login({ redirectUri: window.location.href });
    return null;
  }

  const idToken = liff.getIDToken();
  if (!idToken) {
    throw new Error('Unable to retrieve LINE ID token. Ensure the openid scope is enabled in LIFF.');
  }
  return idToken;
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
 * True inside the LINE app, even before LIFF is set up (after a reload the saved session is used
 * and LIFF is not started). Use it to hide what LINE's browser cannot do, such as downloads;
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
