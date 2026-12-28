/// <reference types="node" />
import assert from 'node:assert/strict';
import { beforeEach, describe, it } from 'node:test';
import { parseConnectRequest, savePendingConnect, takePendingConnect } from '../connectRequest';

describe('connect request', () => {
  beforeEach(() => {
    const items = new Map<string, string>();
    Object.defineProperty(globalThis, 'sessionStorage', {
      configurable: true,
      value: {
        getItem: (key: string) => items.get(key) ?? null,
        setItem: (key: string, value: string) => items.set(key, value),
        removeItem: (key: string) => items.delete(key),
      },
    });
  });

  it('reads the parts the server needs', () => {
    const request = parseConnectRequest('client_id=abc.def&state=a%26b%2Bc&redirect_uri=https%3A%2F%2Fclaude.ai%2Fx&scope=other');
    assert.equal(request.client_id, 'abc.def');
    assert.equal(request.state, 'a&b+c');
    assert.equal(request.redirect_uri, 'https://claude.ai/x');
    assert.equal(request.code_challenge, '');
    assert.ok(!('scope' in request));
  });

  it('gives a waiting request back once', () => {
    assert.equal(savePendingConnect('client_id=a'), true);
    assert.equal(takePendingConnect(), 'client_id=a');
    assert.equal(takePendingConnect(), '');
  });

  it('forgets an old request', () => {
    savePendingConnect('client_id=a', 0);
    assert.equal(takePendingConnect(10 * 60 * 1000), '');
  });
});
