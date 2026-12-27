import assert from 'node:assert/strict';
import { afterEach, beforeEach, describe, it } from 'node:test';
import { ApiError, clearAuthToken, getAuthToken, getMe, logout, restoreUser, setAuthToken } from '../api';

const SESSION = '/api/v1/auth/session';
const originalFetch = globalThis.fetch;

let calls: string[] = [];

/** Accepts only the token "new"; the session cookie gives "new" while hasSession is true. */
function serve({ hasSession, sessionStatus = 200 }: { hasSession: boolean; sessionStatus?: number }): void {
  globalThis.fetch = async (input, init) => {
    const path = String(input);
    calls.push(path);
    if (path === SESSION) {
      if (sessionStatus !== 200) {
        return new Response('{}', { status: sessionStatus });
      }
      return hasSession
        ? new Response(JSON.stringify({ access_token: 'new', user: { id: 'u1' } }))
        : new Response('{}', { status: 401 });
    }
    if (path === '/api/v1/auth/logout') {
      return new Response(null, { status: 204 });
    }
    return new Headers(init?.headers).get('Authorization') === 'Bearer new'
      ? new Response(JSON.stringify({ id: 'u1' }))
      : new Response('{}', { status: 401 });
  };
}

beforeEach(() => {
  calls = [];
  clearAuthToken();
});

afterEach(() => {
  clearAuthToken();
  globalThis.fetch = originalFetch;
});

describe('expired access token', () => {
  it('is renewed once for requests that fail together, and they succeed', async () => {
    serve({ hasSession: true });
    setAuthToken('old');
    const users = await Promise.all([getMe(), getMe(), getMe()]);
    assert.deepEqual(users.map((u) => u.id), ['u1', 'u1', 'u1']);
    assert.equal(calls.filter((path) => path === SESSION).length, 1);
    assert.equal(getAuthToken(), 'new');
  });

  it('signs out when the session has ended', async () => {
    serve({ hasSession: false });
    setAuthToken('old');
    await assert.rejects(() => getMe(), (err: unknown) => err instanceof ApiError && err.status === 401);
    assert.equal(getAuthToken(), null);
  });

  it('is kept when the server cannot answer now', async () => {
    serve({ hasSession: true, sessionStatus: 503 });
    setAuthToken('old');
    await assert.rejects(() => getMe(), (err: unknown) => err instanceof ApiError && err.status === 503);
    assert.equal(getAuthToken(), 'old');
  });
});

describe('restoreUser', () => {
  it('uses the session in a new tab', async () => {
    serve({ hasSession: true });
    assert.equal((await restoreUser())?.id, 'u1');
    assert.deepEqual(calls, [SESSION]);
  });

  it('returns null when a LINE login is needed', async () => {
    serve({ hasSession: false });
    assert.equal(await restoreUser(), null);
    setAuthToken('old');
    assert.equal(await restoreUser(), null);
  });

  it('does not sign out when there is no connection', async () => {
    globalThis.fetch = async () => {
      throw new TypeError('Failed to fetch');
    };
    setAuthToken('new');
    await assert.rejects(() => restoreUser(), TypeError);
    assert.equal(getAuthToken(), 'new');
  });
});

describe('logout', () => {
  it('ends the session on the server and forgets the token', async () => {
    serve({ hasSession: true });
    setAuthToken('new');
    await logout();
    assert.deepEqual(calls, ['/api/v1/auth/logout']);
    assert.equal(getAuthToken(), null);
  });
});
