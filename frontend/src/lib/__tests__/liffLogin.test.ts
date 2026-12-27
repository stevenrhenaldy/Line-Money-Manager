import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { hasLiffParams, needsNewLogin } from '../liffLogin';

const now = Date.UTC(2026, 11, 27, 12);
const inMinutes = (minutes: number) => now / 1000 + minutes * 60;

describe('needsNewLogin', () => {
  const check = { tokenExpiry: inMinutes(30), rejected: false, lastLoginAt: null, now };

  it('keeps a token that still works', () => {
    assert.equal(needsNewLogin(check), false);
    assert.equal(needsNewLogin({ ...check, tokenExpiry: undefined }), false);
  });

  it('asks for a new login when the token has ended or is about to', () => {
    assert.equal(needsNewLogin({ ...check, tokenExpiry: inMinutes(-5) }), true);
    assert.equal(needsNewLogin({ ...check, tokenExpiry: inMinutes(0.5) }), true);
  });

  it('asks for a new login when the server refused the token', () => {
    assert.equal(needsNewLogin({ ...check, rejected: true }), true);
  });

  it('does not log in over and over', () => {
    const justNow = { ...check, rejected: true, tokenExpiry: inMinutes(-5) };
    assert.equal(needsNewLogin({ ...justNow, lastLoginAt: String(now - 5_000) }), false);
    assert.equal(needsNewLogin({ ...justNow, lastLoginAt: String(now - 60_000) }), true);
  });
});

describe('hasLiffParams', () => {
  it('sees when LINE opened the page', () => {
    assert.equal(hasLiffParams({ search: '?liff.state=%23%2Fdebts', hash: '' }), true);
    assert.equal(hasLiffParams({ search: '?code=a&state=b&liffClientId=1', hash: '' }), true);
    assert.equal(hasLiffParams({ search: '', hash: '#access_token=a&context_token=b' }), true);
  });

  it('ignores the pages of the app', () => {
    assert.equal(hasLiffParams({ search: '', hash: '' }), false);
    assert.equal(hasLiffParams({ search: '', hash: '#/settings?section=account&email=edit' }), false);
  });
});
