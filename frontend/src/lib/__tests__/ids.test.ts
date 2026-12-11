/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { isUuid, UUID_PATTERN } from '../ids';
import { uuid } from './uuids';

describe('isUuid', () => {
  it('accepts UUID strings in lowercase and uppercase', () => {
    assert.equal(isUuid('0193a5f2-7c4e-7b1a-9f3e-2d4c6b8a0e11'), true);
    assert.equal(isUuid('0193A5F2-7C4E-7B1A-9F3E-2D4C6B8A0E11'), true);
    assert.equal(isUuid(uuid(42)), true);
  });

  it('rejects numeric ids, sentinels and empty values', () => {
    assert.equal(isUuid(1), false);
    assert.equal(isUuid(0), false);
    assert.equal(isUuid(-1), false);
    assert.equal(isUuid('1'), false);
    assert.equal(isUuid('0'), false);
    assert.equal(isUuid(''), false);
    assert.equal(isUuid(null), false);
    assert.equal(isUuid(undefined), false);
  });

  it('rejects malformed UUID-like text', () => {
    assert.equal(isUuid('0193a5f27c4e7b1a9f3e2d4c6b8a0e11'), false);
    assert.equal(isUuid('0193a5f2-7c4e-7b1a-9f3e-2d4c6b8a0e1'), false);
    assert.equal(isUuid('0193a5f2-7c4e-7b1a-9f3e-2d4c6b8a0e111'), false);
    assert.equal(isUuid('0193a5f2-7c4e-7b1a-9f3e-2d4c6b8a0e1g'), false);
    assert.equal(isUuid(' 0193a5f2-7c4e-7b1a-9f3e-2d4c6b8a0e11'), false);
    assert.equal(isUuid('0193a5f2-7c4e-7b1a-9f3e-2d4c6b8a0e11/..'), false);
  });

  it('matches the route pattern used in App.svelte', () => {
    const route = new RegExp(`^/transactions/(${UUID_PATTERN})$`, 'i');
    const id = '0193a5f2-7c4e-7b1a-9f3e-2d4c6b8a0e11';
    assert.equal(route.exec(`/transactions/${id}`)?.[1], id);
    assert.equal(route.exec('/transactions/12'), null);
    assert.equal(route.exec('/transactions/new'), null);
  });
});
