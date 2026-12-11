/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { appendTag, MAX_TAGS, normalizeTag } from '../tags';

describe('normalizeTag', () => {
  it('drops leading hashes, lowercases and joins words with dashes', () => {
    assert.equal(normalizeTag('  #Tokyo Trip '), 'tokyo-trip');
    assert.equal(normalizeTag('##Food'), 'food');
    assert.equal(normalizeTag('   '), '');
  });
});

describe('appendTag', () => {
  it('adds a cleaned tag and ignores blanks and duplicates', () => {
    const tags = appendTag(['home'], '#Home');
    assert.deepEqual(tags, ['home']);
    assert.deepEqual(appendTag(['home'], ' work '), ['home', 'work']);
    assert.deepEqual(appendTag(['home'], '  '), ['home']);
  });

  it('stops at the tag limit', () => {
    const full = Array.from({ length: MAX_TAGS }, (_, i) => `t${i}`);
    assert.equal(appendTag(full, 'extra'), full);
  });
});
