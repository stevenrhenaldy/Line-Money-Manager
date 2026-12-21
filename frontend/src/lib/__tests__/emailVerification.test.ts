/// <reference types="node" />
import assert from 'node:assert/strict';
import { beforeEach, describe, it } from 'node:test';
import {
  clearPendingEmail,
  isEmailAddress,
  loadPendingEmail,
  PENDING_EMAIL_MS,
  savePendingEmail,
  verifyLinkToken,
} from '../emailVerification';

const store = new Map<string, string>();
globalThis.sessionStorage = {
  getItem: (key: string) => store.get(key) ?? null,
  setItem: (key: string, value: string) => void store.set(key, value),
  removeItem: (key: string) => void store.delete(key),
} as Storage;

describe('pending email', () => {
  beforeEach(() => store.clear());

  it('is remembered until the link and code expire', () => {
    savePendingEmail('me@example.com', 1000);
    assert.equal(loadPendingEmail(1000 + PENDING_EMAIL_MS - 1), 'me@example.com');
    assert.equal(loadPendingEmail(1000 + PENDING_EMAIL_MS), '');
  });

  it('is empty when cleared, missing or unreadable', () => {
    assert.equal(loadPendingEmail(), '');
    savePendingEmail('me@example.com');
    clearPendingEmail();
    assert.equal(loadPendingEmail(), '');
    store.set('lmm_pending_email', '{broken');
    assert.equal(loadPendingEmail(), '');
    store.set('lmm_pending_email', '{"email":5,"expires":9e15}');
    assert.equal(loadPendingEmail(), '');
  });
});

describe('verifyLinkToken', () => {
  it('reads the key only on the verify page', () => {
    assert.equal(verifyLinkToken('#/verify-email?token=ab_c-1'), 'ab_c-1');
    assert.equal(verifyLinkToken('#/verify-email'), '');
    assert.equal(verifyLinkToken('#/verify-email-other?token=x'), null);
    assert.equal(verifyLinkToken('#/settings?token=x'), null);
    assert.equal(verifyLinkToken(''), null);
  });
});

describe('isEmailAddress', () => {
  it('accepts plain addresses and refuses the rest', () => {
    assert.ok(isEmailAddress('a.b+c@example.co.id'));
    for (const bad of ['', 'a', 'a@b', 'a b@example.com', `${'a'.repeat(250)}@b.co`]) {
      assert.ok(!isEmailAddress(bad), bad);
    }
  });
});
