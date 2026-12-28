import type { ConnectRequest } from './types';

/**
 * Remembers which assistant is waiting to connect while the person signs in with LINE, which can
 * bring them back to another page.
 */
const STORAGE_KEY = 'lmm_connect_request';
const PENDING_MS = 10 * 60 * 1000;

/** Reads what the assistant asks for; the server checks it. */
export function parseConnectRequest(query: string): ConnectRequest {
  const params = new URLSearchParams(query);
  const read = (name: string) => params.get(name) ?? '';
  return {
    response_type: read('response_type'),
    client_id: read('client_id'),
    redirect_uri: read('redirect_uri'),
    state: read('state'),
    code_challenge: read('code_challenge'),
    code_challenge_method: read('code_challenge_method'),
    resource: read('resource'),
  };
}

/** Returns false when the browser does not allow storage. */
export function savePendingConnect(query: string, now = Date.now()): boolean {
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ query, expires: now + PENDING_MS }));
    return true;
  } catch {
    return false;
  }
}

/** Returns the waiting request once, or '' when there is none. */
export function takePendingConnect(now = Date.now()): string {
  try {
    const saved = JSON.parse(sessionStorage.getItem(STORAGE_KEY) ?? 'null') as { query?: unknown; expires?: unknown } | null;
    sessionStorage.removeItem(STORAGE_KEY);
    if (typeof saved?.query === 'string' && typeof saved.expires === 'number' && saved.expires > now) {
      return saved.query;
    }
  } catch {
    // Unreadable or no storage: nothing is waiting.
  }
  return '';
}
